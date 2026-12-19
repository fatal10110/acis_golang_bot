package botclient

import (
	"slices"
	"time"
)

// The tally of the C-grade recipe scrolls' demand hunt (#901, owner decision
// of 2026-12-17: run the demand hunt on them and measure). A C scroll drops
// at 0.02 to 0.1 % a kill, a thousand kills and more for one, so a run can
// only say how the hunt did from counts: how many hunts were started for
// each scroll, how many times a demand party's leader claimed it for its
// receiver (the organizer's "party demand formed" counts the parties) and
// how many copies were found. The brains note them (noteScroll) and the board's
// registry holds them, served by StoreRegistry.MarketReport and the market
// gauges. It adds no send: nothing here paces a packet.

const (
	// scrollTallyGrade is the product grade (crystal_type: D 1, C 2) whose
	// recipe scrolls the registry keeps a tally of: the C-grade ones.
	scrollTallyGrade = 2
	// scrollLogGap is how often the swarm logs a started hunt of one scroll
	// (hunt: scroll): a hunt claim comes every few minutes from hundreds of
	// bots, so the line is paced for the swarm and not for a bot. A party
	// formed or a find always logs.
	scrollLogGap = 10 * time.Minute
)

// scrollKind is what a bot noted of a tracked scroll's hunt.
type scrollKind uint8

// The kinds of ScrollHuntCount.
const (
	// scrollHunted is a want claim taken at a spot that holds a source of
	// the scroll (claimWantsAt).
	scrollHunted scrollKind = iota
	// scrollParty is a demand party's leader claiming the scroll's want for
	// its receiver at the hunt's spot (partyClaims): a party formed for the
	// scroll that reached its spot, not every one formed.
	scrollParty
	// scrollFound is a copy found: a hunter's found claim (wantChecks), or a
	// workshop's own scroll looted (workshopFinds).
	scrollFound
)

// ScrollHuntCount is the demand hunt's tally of one recipe scroll: the hunts
// started (spot claims for it), the demand parties whose leader reached the
// hunt's spot and claimed it for the receiver (Parties), and the copies
// found, since the registry was built.
type ScrollHuntCount struct {
	Item                  int32
	Name                  string
	Hunts, Parties, Found uint64
}

// scrollTally is the registry's tally, by scroll. names is read-only after
// newScrollTally; counts and logNext are StoreRegistry.mu's.
type scrollTally struct {
	// names are the tracked scrolls: those of a recipe whose product is of
	// scrollTallyGrade.
	names   map[int32]string
	counts  map[int32]*ScrollHuntCount
	logNext map[int32]time.Time
}

// newScrollTally tracks the scrolls of m's recipes of a product graded
// scrollTallyGrade.
func newScrollTally(m *TravelMap) scrollTally {
	t := scrollTally{names: make(map[int32]string), counts: make(map[int32]*ScrollHuntCount), logNext: make(map[int32]time.Time)}
	if m == nil {
		return t
	}
	for _, r := range m.recipes {
		if g, ok := m.grades[r.Product.ItemID]; ok && g == scrollTallyGrade && r.ScrollID != 0 {
			t.names[r.ScrollID] = m.itemNames[r.ScrollID]
		}
	}
	return t
}

// ScrollTracked reports whether the registry keeps the hunt tally of item.
func (r *StoreRegistry) ScrollTracked(item int32) bool {
	_, ok := r.tally.names[item]
	return ok
}

// noteScroll adds one of kind to the tally of item and returns the tally
// after it; false for a scroll the registry does not track.
func (r *StoreRegistry) noteScroll(item int32, kind scrollKind) (ScrollHuntCount, bool) {
	name, ok := r.tally.names[item]
	if !ok {
		return ScrollHuntCount{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.tally.counts[item]
	if c == nil {
		c = &ScrollHuntCount{Item: item, Name: name}
		r.tally.counts[item] = c
	}
	switch kind {
	case scrollHunted:
		c.Hunts++
	case scrollParty:
		c.Parties++
	case scrollFound:
		c.Found++
	}
	return *c, true
}

// scrollLogDue reports whether a started hunt of item may log at now, and
// holds the next one off for scrollLogGap: one line a gap for the swarm.
func (r *StoreRegistry) scrollLogDue(item int32, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Before(r.tally.logNext[item]) {
		return false
	}
	r.tally.logNext[item] = now.Add(scrollLogGap)
	return true
}

// ScrollHunts is the tally of every tracked scroll hunted, formed or found
// at least once, sorted by scroll.
func (r *StoreRegistry) ScrollHunts() []ScrollHuntCount {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ScrollHuntCount
	for _, c := range r.tally.counts {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b ScrollHuntCount) int { return int(a.Item) - int(b.Item) })
	return out
}

// noteScroll tallies a hunt event of a tracked scroll and logs it, at worth
// adena a unit: a started hunt at most once a scrollLogGap for the swarm, a
// party formed or a find every time. The line says whether the bot leads a
// demand party (partyHunt) and whether the event is a find.
func (b *Brain) noteScroll(item int32, kind scrollKind, worth int64, now time.Time) {
	r := b.cfg.Market
	if r == nil || !r.ScrollTracked(item) {
		return
	}
	c, _ := r.noteScroll(item, kind)
	if kind == scrollHunted && !r.scrollLogDue(item, now) {
		return
	}
	b.cfg.log.Info("hunt: scroll", "item", item, "name", c.Name, "worth", worth,
		"party", kind == scrollParty || b.partyHunt() != nil, "found", kind == scrollFound,
		"hunts", c.Hunts, "parties", c.Parties, "founds", c.Found)
}

// workshopFinds notes the tracked scrolls a workshop looted itself: its
// carried and warehoused count of one rising with no hand-over of its own
// claimed, nor one within demandGap (a hand-over's scroll is the seller's
// find, noted by the seller's claim). A non-workshop's finds are its found
// claims (wantChecks).
func (b *Brain) workshopFinds(now time.Time) {
	r, d := b.cfg.Market, &b.dem
	if !b.workshops() || r == nil {
		return
	}
	// The private warehouse counts: a withdrawal is no find.
	held := make(map[int32]int32)
	for _, it := range b.world.Inventory.Items {
		if it.Count > 0 && r.ScrollTracked(it.TemplateID) {
			held[it.TemplateID] += it.Count
		}
	}
	// The private warehouse counts only once its contents are known; the
	// tick it becomes known is a new baseline, or a scroll stored from an
	// earlier session would read as a rise.
	known := b.wh.private.Known
	if known {
		for _, it := range b.wh.private.Contents {
			if it.Count > 0 && r.ScrollTracked(it.TemplateID) {
				held[it.TemplateID] += int32(it.Count)
			}
		}
	}
	if known != d.wsWhKnown {
		d.wsSeen = false
	}
	d.wsWhKnown = known
	if b.hand.claim != 0 {
		d.wsHandUntil = now.Add(demandGap)
	}
	if d.wsSeen && !now.Before(d.wsHandUntil) {
		for item, n := range held {
			if n > d.wsHeld[item] {
				b.noteScroll(item, scrollFound, r.ledgerWorth(item), now)
			}
		}
	}
	d.wsHeld, d.wsSeen = held, true
}

// ledgerWorth is the demand ledger's hunt worth of item a unit.
func (r *StoreRegistry) ledgerWorth(item int32) int64 { return r.Ledger().HuntWorth(item) }
