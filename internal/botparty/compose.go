package botparty

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// group is a party being formed or filled this pass.
type group struct {
	// pt is the short party filled, nil for a new one.
	pt   *Party
	lead *Candidate
	// accounts are the bot members, the leader first, and levels those with a live run.
	accounts []string
	levels   []int32
	added    []*Candidate
	// take is how many members the group may still take this pass.
	take int
}

func (g *group) add(c *Candidate) {
	g.accounts = append(g.accounts, c.Account)
	g.levels = append(g.levels, c.Level)
	g.added = append(g.added, c)
	g.take--
}

// size is the party size grouping fills to.
func (pl *planner) size() int { return min(max(pl.p.Size, 2), MaxSize) }

// carries reports c a stranded candidate (#946) below g's leader: g carries it out, and takes it
// first.
func carries(g *group, c *Candidate) bool { return c.Stranded && c.Level < g.lead.Level }

// fits reports c a member of g: in its leader's town within MaxTravel, and one g takes (joins).
func (pl *planner) fits(g *group, c *Candidate) bool {
	if c.Town == nil || g.lead.Town == nil || *c.Town != *g.lead.Town {
		return false
	}
	reach := int64(pl.p.MaxTravel) * int64(pl.p.MaxTravel)
	if dist2(c.Position, g.lead.Position) > reach {
		return false
	}
	return pl.joins(g, c)
}

// joins reports c a member g takes wherever c stands: within Band of every bot member
// (MaxSpread for one g carries: the party's exp band), banned with none, and counted in a kill's
// share by the XPCutoff with every bot member of g, as each of them stays (#1007). A workshop
// joins a new group or a party formed with loot rule 0 only (Party.Keepers, #1008). A stranded
// candidate joins no group whose leader is on a town errand (Candidate.Errand) or holds no spot
// it can leave for one (Candidate.NoWayOut, #1045): it would wait where that leader stands, its
// party breaking on no spot, so a leader that farms or can take the carry trip takes it. Nor does
// a group take a candidate of the other half of a split run (Candidate.NewBrain) than any bot
// member's: the halves stay out of each other's parties.
func (pl *planner) joins(g *group, c *Candidate) bool {
	if c.KeepersOnly && g.pt != nil && !g.pt.Keepers {
		return false
	}
	if c.Stranded && (g.lead.Errand != "" || g.lead.NoWayOut) {
		return false
	}
	band := pl.p.Band
	if carries(g, c) {
		band = max(band, pl.p.MaxSpread)
	}
	for _, l := range g.levels {
		if d := l - c.Level; d > band || -d > band {
			return false
		}
	}
	for _, a := range g.accounts {
		if _, ok := pl.st.PairBans[pairKey(a, c.Account)]; ok {
			return false
		}
		// A member with no candidate this pass is offline: it holds no half to compare.
		if m := pl.by[a]; m != nil && m.NewBrain != c.NewBrain {
			return false
		}
	}
	return pl.p.XPCutoff.Counts(append(slices.Clone(g.levels), c.Level))
}

// nearest is the candidate of pool that is unused, wanted and fits g, nil for none: one g carries
// (carries, #946) before any other, then a workshop whose hunt target g's spot drops (spotDrops,
// #1019), then the heaviest (Policy.Weights, #1008), then a Support preset's before another's,
// then the nearest g's leader.
func (pl *planner) nearest(g *group, pool []*Candidate, used map[string]bool, want func(*Candidate) bool) *Candidate {
	type rank struct {
		carried, spot, support bool
		weight                 float64
		d                      int64
	}
	var best *Candidate
	var bestR rank
	for _, c := range pool {
		if used[c.Account] || !want(c) || !pl.fits(g, c) {
			continue
		}
		r := rank{carries(g, c), spotDrops(g, c), c.PlaysSupport, pl.p.Weights.Of(c), dist2(c.Position, g.lead.Position)}
		if best == nil || cmp.Or(compareBool(r.carried, bestR.carried), compareBool(r.spot, bestR.spot),
			cmp.Compare(r.weight, bestR.weight), compareBool(r.support, bestR.support), cmp.Compare(bestR.d, r.d),
			strings.Compare(best.Account, c.Account)) > 0 {
			best, bestR = c, r
		}
	}
	return best
}

// spotDrops reports c a workshop whose hunt target the spot of g's leader drops, or spoils when c
// spoils (#1019): g is a live party, so its leader farms a spot; a new group picks its spot once
// formed. Rule 0 stays joins': a workshop fits a Keepers party only.
func spotDrops(g *group, c *Candidate) bool {
	if g.pt == nil || !c.ReceivesByTargets {
		return false
	}
	return slices.ContainsFunc(c.HuntTargets, func(t int32) bool {
		return slices.Contains(g.lead.SpotDrops, t) || c.HuntSpoils && slices.Contains(g.lead.SpotSpoils, t)
	})
}

// spotHeld are the free workshops that some filler with room, which wants them, fits them and
// whose spot drops their hunt target, takes first this pass (spotDrops, #1019). No other filler
// takes such a workshop this pass.
func (pl *planner) spotHeld(fillers []*group, free []*Candidate, size int, want func(*group, *Candidate) bool) map[string]bool {
	var held map[string]bool
	for _, c := range free {
		if !c.ReceivesByTargets || len(c.HuntTargets) == 0 {
			continue
		}
		if slices.ContainsFunc(fillers, func(g *group) bool {
			return g.take > 0 && len(g.accounts) < size && spotDrops(g, c) && want(g, c) && pl.fits(g, c)
		}) {
			if held == nil {
				held = make(map[string]bool)
			}
			held[c.Account] = true
		}
	}
	return held
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// group forms new parties and fills short ones (composition.md, "Grouping") from the eligible
// bots with a known name in no party, holding no slot, with no order pending and none refused
// (never resent), not cooling down, weighing more than 0 and in their preset's farming phase
// (offOnPurpose, #1008). First, each auto party below MaxSize with no healer member (holdsHealer)
// takes a free healer of its town, in the order below (#1718): it is that pass's member. Then Damage
// candidates from the heaviest down (Policy.Weights), of a weight from the highest level down, but a
// stranded one, each take the heaviest then nearest free healer, else are healerless; the first
// FormPerPass groups and the short auto parties then, in the same order, take the free stranded
// candidate below their leader (carries, #946), a group whose leader farms a spot first (#1045),
// else the heaviest of the free Support candidates and the healerless Damage ones, a Support one
// first of a weight, then the nearest. A candidate a group carries comes first at every pick and may
// stand MaxSpread below. A waiting group's members are neither; a short party takes one member a
// pass. A workshop whose hunt target the spot of a short party that wants it drops comes next
// after a carried one, and no other group takes it this pass (spotHeld, #1019). Last, the same
// groups and the auto parties at Size, in the same order, each seat the heaviest then nearest
// free healer still left up to MaxSize, a fourth member and a second healer (#977); a free healer
// no party of its town takes then joins a live party without a healer in another town its adena
// pays the trip to and back, else leads, in a new party within FormPerPass, with a healerless
// Damage candidate left free in one (crossTown, #995, #1720); and every free healer left out gets
// its reason in State.Unseated (unseated). A new party that seats a workshop is formed with loot
// rule 0 (Party.Keepers).
func (pl *planner) group() {
	if pl.st.AutoOff {
		return
	}
	free := pl.free()
	w := func(c *Candidate) float64 { return pl.p.Weights.Of(c) }
	size := pl.size()
	used := make(map[string]bool)
	var live []*group
	for i := range pl.st.Parties {
		pt := &pl.st.Parties[i]
		if 1+len(pt.Members) >= MaxSize {
			continue
		}
		if g := pl.autoGroup(pt); g != nil {
			live = append(live, g)
		}
	}
	order := func(a, b *group) int {
		return cmp.Or(cmp.Compare(w(b.lead), w(a.lead)), cmp.Compare(b.lead.Level, a.lead.Level), cmp.Compare(a.lead.Account, b.lead.Account))
	}
	slices.SortStableFunc(live, order)
	// A live party that holds no healer takes one before a new group does (#1718): a group
	// past FormPerPass keeps its healer from every pick below, pass after pass.
	for _, g := range live {
		if pl.holdsHealer(g.pt) {
			continue
		}
		if h := pl.nearest(g, free, used, (*Candidate).healer); h != nil {
			used[h.Account] = true
			g.add(h)
		}
	}
	var groups []*group
	var healerless []*Candidate
	for _, d := range free {
		// Damage leads; a stranded candidate leads none: it waits for a party above it to carry it.
		if d.Role() != RoleDamage || d.Stranded {
			continue
		}
		g := solo(d)
		h := pl.nearest(g, free, used, (*Candidate).healer)
		if h == nil {
			healerless = append(healerless, d)
			continue
		}
		used[d.Account], used[h.Account] = true, true
		g.add(h)
		groups = append(groups, g)
	}
	formed := min(len(groups), max(pl.p.FormPerPass, 0))
	fillers := append(groups[:formed], live...)
	slices.SortStableFunc(fillers, order)
	damage := make(map[string]bool, len(healerless))
	for _, d := range healerless {
		damage[d.Account] = true
	}
	wants := func(g *group, c *Candidate) bool {
		return carries(g, c) || c.PlaysSupport || damage[c.Account]
	}
	held := pl.spotHeld(fillers, free, size, wants)
	// A group whose leader farms a spot takes a stranded candidate first (#1045): it carries it
	// out from the spot it farms, where a leader with none may be bound for its own errand.
	for _, g := range fillers {
		if g.lead.Spot == "" || g.take <= 0 || len(g.accounts) >= size {
			continue
		}
		if c := pl.nearest(g, free, used, func(c *Candidate) bool { return carries(g, c) && (!held[c.Account] || spotDrops(g, c)) }); c != nil {
			used[c.Account] = true
			g.add(c)
		}
	}
	for progress := true; progress; {
		progress = false
		for _, g := range fillers {
			if g.take <= 0 || len(g.accounts) >= size {
				continue
			}
			c := pl.nearest(g, free, used, func(c *Candidate) bool {
				return wants(g, c) && (!held[c.Account] || spotDrops(g, c))
			})
			if c == nil {
				continue
			}
			used[c.Account] = true
			g.add(c)
			progress = true
		}
	}
	// Surplus healers (#977): a group at Size seats one more, up to MaxSize.
	for progress := true; progress; {
		progress = false
		for _, g := range fillers {
			if g.take <= 0 || len(g.accounts) >= MaxSize {
				continue
			}
			if h := pl.nearest(g, free, used, (*Candidate).healer); h != nil {
				used[h.Account] = true
				g.add(h)
				progress = true
			}
		}
	}
	fillers = pl.crossTown(free, healerless, fillers, used, max(pl.p.FormPerPass, 0)-formed)
	pl.unseated(free, healerless, fillers, used)
	// Fills first: a new party's append moves the parties the fills point into.
	for _, g := range fillers {
		if g.pt != nil {
			g.pt.Members = append(g.pt.Members, members(g.added)...)
		}
	}
	for _, g := range fillers {
		if g.pt == nil {
			pl.st.Parties = append(pl.st.Parties, Party{
				ID:          pl.st.NextID,
				Leader:      Member{Account: g.lead.Account, Character: g.lead.Character},
				Members:     members(g.added),
				Keepers:     g.lead.KeepersOnly || slices.ContainsFunc(g.added, func(c *Candidate) bool { return c.KeepersOnly }),
				FormedAt:    pl.now,
				Since:       pl.now,
				GoneSince:   map[string]time.Time{},
				BehindSince: map[string]time.Time{},
				Ordered:     map[string]bool{},
			})
			pl.st.NextID++
		}
	}
}

// free are the candidates group and demand take from: eligible bots with a known name in no
// party, holding no slot, with no order pending and none refused, not cooling down, weighing
// more than 0 (a stranded one whatever it weighs, #1045) and in their preset's farming phase
// (offOnPurpose), the heaviest first, of a weight from the highest level down.
func (pl *planner) free() []*Candidate {
	live := pl.live()
	var free []*Candidate
	for i := range pl.cands {
		c := &pl.cands[i]
		if c.Online && c.Character != "" && !pl.offOnPurpose(c) && c.Town != nil && c.Group == "" && c.Leader == "" &&
			c.Slot == "" && !pending(c) && sent(c).Answer != AnswerBadCommand && !live[c.Account] &&
			!pl.cooling(c.Account) {
			free = append(free, c)
		}
	}
	w := func(c *Candidate) float64 { return pl.p.Weights.Of(c) }
	slices.SortStableFunc(free, func(a, b *Candidate) int {
		return cmp.Or(cmp.Compare(w(b), w(a)), cmp.Compare(b.Level, a.Level), cmp.Compare(a.Account, b.Account))
	})
	return free
}

// autoGroup is pt as a group to fill, taking one member a pass; nil for a party grouping leaves
// alone: broken, pinned, changed this pass, or its leader offline or out of town.
func (pl *planner) autoGroup(pt *Party) *group {
	// A demand party is formed whole for its order (demand): grouping fills none.
	if pt.State == Broken || pt.Pinned || pl.changed[pt.ID] || pt.Hunt != nil {
		return nil
	}
	lead := pl.online(pt.Leader.Account)
	if lead == nil || lead.Town == nil {
		return nil
	}
	g := &group{pt: pt, lead: lead, accounts: pt.accounts(), take: 1}
	for _, a := range g.accounts {
		if c := pl.by[a]; c != nil {
			g.levels = append(g.levels, c.Level)
		}
	}
	return g
}

// holdsHealer reports a healer among pt's members: dead, out of range or offline (no live run
// included), it holds its seat until pt drops it.
func (pl *planner) holdsHealer(pt *Party) bool {
	return slices.ContainsFunc(pt.Members, func(m Member) bool {
		return pt.healerMember(m.Account, pl.by[m.Account])
	})
}

// members are cs as party members.
func members(cs []*Candidate) []Member {
	out := make([]Member, 0, len(cs))
	for _, c := range cs {
		out = append(out, Member{Account: c.Account, Character: c.Character})
	}
	return out
}

// pins adds the candidates of a pin's group to its live party and forms the pins whose leader
// has a live run and a member: whatever band and composition say.
func (pl *planner) pins() {
	live := pl.live()
	// A bot that left its pin this run waits for the supervisor to clear its rows.
	pinnable := func(c *Candidate) bool {
		return c.Group != "" && c.Character != "" && !live[c.Account] && c.Mode != ModeOff && pl.partyBot(c) &&
			(c.Slot != "" || c.PartyLeft != LeftLeft)
	}
	byGroup := make(map[string]int)
	for i := range pl.st.Parties {
		if pt := &pl.st.Parties[i]; pt.Pinned && pt.State != Broken {
			byGroup[pt.Group] = i
		}
	}
	for i := range pl.cands {
		c := &pl.cands[i]
		if j, ok := byGroup[c.Group]; ok && pinnable(c) {
			if pt := &pl.st.Parties[j]; c.KeepersOnly && !pt.Keepers && pt.Ordered[pt.Leader.Account] {
				// The live pin was formed by turn: a workshop joins none such (#1008).
				continue
			}
			pl.st.Parties[j].Members = append(pl.st.Parties[j].Members, Member{Account: c.Account, Character: c.Character})
			live[c.Account] = true
		}
	}
	for i := range pl.cands {
		l := &pl.cands[i]
		if _, ok := byGroup[l.Group]; ok || !l.Lead || !pinnable(l) {
			continue
		}
		pt := Party{
			ID:          pl.st.NextID,
			Leader:      Member{Account: l.Account, Character: l.Character},
			FormedAt:    pl.now,
			Since:       pl.now,
			Pinned:      true,
			Group:       l.Group,
			GoneSince:   map[string]time.Time{},
			BehindSince: map[string]time.Time{},
			Ordered:     map[string]bool{},
		}
		for j := range pl.cands {
			if c := &pl.cands[j]; c != l && c.Group == l.Group && pinnable(c) {
				pt.Members = append(pt.Members, Member{Account: c.Account, Character: c.Character})
			}
		}
		if len(pt.Members) == 0 {
			continue
		}
		pl.st.NextID++
		pl.st.Parties = append(pl.st.Parties, pt)
		byGroup[pt.Group] = len(pl.st.Parties) - 1
		for _, a := range pt.accounts() {
			live[a] = true
		}
	}
}

// solo is d as a group of its own, a new party's leader.
func solo(d *Candidate) *group {
	return &group{lead: d, accounts: []string{d.Account}, levels: []int32{d.Level}, take: MaxSize - 1}
}

// away reports h, a healer, a member g's new party takes from another town (#995): g's leader
// stands in a town other than h's that h's adena pays the trip to and back (paysTrip), and g takes
// h there (joins: band, pair bans, XPCutoff; MaxTravel and the town not asked).
func (pl *planner) away(g *group, h *Candidate) bool {
	t := g.lead.Town
	return t != nil && h.Town != nil && *t != *h.Town && paysTrip(h, *t) && pl.joins(g, h)
}

// paysTrip reports whether c's adena pays the gatekeeper trip to town and its way back
// (Candidate.PaidTowns). A stranded candidate pays none: it would join carried (#946), which
// takes no trip to its leader.
func paysTrip(c *Candidate, town Point) bool {
	return !c.Stranded && slices.Contains(c.PaidTowns, town)
}

// crossTown seats each free healer that no party of its town takes (WhySeatNone) in another town
// its adena pays the trip to and back from (away, #977 rule 3, #995): first with a live party that
// holds no healer and took no member this pass (#1720), in the order of the leaders, each with the
// first such healer in grouping's order, whatever FormPerPass; then with a healerless Damage
// candidate grouping left free, the Damage candidates from the heaviest down, each pair a new party
// the Damage candidate leads, at most room of them (what FormPerPass leaves). The healer joins from
// where it stands and takes the gatekeeper trip to its leader's town (docs/parties/members.md,
// "Joining from another town"). It returns fillers with the new groups.
func (pl *planner) crossTown(free, healerless []*Candidate, fillers []*group, used map[string]bool, room int) []*group {
	groups := pl.seatGroups(fillers)
	sends := func(g *group) bool {
		for _, h := range free {
			if !used[h.Account] && h.healer() && pl.away(g, h) && pl.townWhy(h, groups) == WhySeatNone {
				used[h.Account] = true
				g.add(h)
				return true
			}
		}
		return false
	}
	for _, g := range fillers {
		if pl.wantsHealer(g) && g.take > 0 && len(g.accounts) < MaxSize {
			sends(g)
		}
	}
	for _, d := range healerless {
		if room <= 0 {
			break
		}
		if used[d.Account] {
			continue
		}
		if g := solo(d); sends(g) {
			used[d.Account] = true
			fillers = append(fillers, g)
			room--
		}
	}
	return fillers
}

// wantsHealer reports g a live party that holds no healer and takes none this pass yet.
func (pl *planner) wantsHealer(g *group) bool {
	return g.pt != nil && !pl.holdsHealer(g.pt) && !slices.ContainsFunc(g.added, (*Candidate).healer)
}

// seatGroups are the groups a free healer may be seated in this pass: fillers and the auto
// parties at MaxSize.
func (pl *planner) seatGroups(fillers []*group) []*group {
	groups := slices.Clone(fillers)
	for i := range pl.st.Parties {
		if pt := &pl.st.Parties[i]; 1+len(pt.Members) >= MaxSize {
			if g := pl.autoGroup(pt); g != nil {
				groups = append(groups, g)
			}
		}
	}
	return groups
}

// townWhy is why grouping left c, a free healer it did not use, out of every party of its town:
// a party it fits takes no more this pass (one member a pass); every party it fits is at MaxSize;
// or none takes it (reach, band, pair bans).
func (pl *planner) townWhy(c *Candidate, groups []*group) string {
	why := WhySeatNone
	for _, g := range groups {
		if !pl.fits(g, c) {
			continue
		}
		if len(g.accounts) < MaxSize {
			return WhySeatNextPass
		}
		why = WhySeatFull
	}
	return why
}

// awayWhy is why h, a healer no party of its town takes, is left out of crossTown. A live party of
// another town that wants a healer and takes h: it took a member this pass (WhySeatNextPass) when
// h's adena pays the trip. Else a healerless Damage candidate still free in another town that takes
// h and whose trip h's adena pays waits for FormPerPass. A party or a candidate whose trip it does
// not pay leaves it WhySeatNoTrip; with neither, WhySeatNone.
func (pl *planner) awayWhy(h *Candidate, healerless []*Candidate, fillers []*group, used map[string]bool) string {
	why := WhySeatNone
	for _, g := range fillers {
		if !pl.wantsHealer(g) || *g.lead.Town == *h.Town || !pl.joins(g, h) {
			continue
		}
		if paysTrip(h, *g.lead.Town) {
			return WhySeatNextPass
		}
		why = WhySeatNoTrip
	}
	for _, d := range healerless {
		if used[d.Account] || d.Town == nil || *d.Town == *h.Town || !pl.joins(solo(d), h) {
			continue
		}
		if paysTrip(h, *d.Town) {
			return WhySeatWaits
		}
		why = WhySeatNoTrip
	}
	return why
}

// unseated records in State.Unseated why each free healer grouping left in no party (#977): its
// group waits for FormPerPass; a party it fits takes no more this pass (one member a pass); every
// party it fits is at MaxSize; or no party of its town takes it (reach, band, pair bans), and then
// a party or a healerless Damage candidate elsewhere takes it (awayWhy).
func (pl *planner) unseated(free, healerless []*Candidate, fillers []*group, used map[string]bool) {
	seated := make(map[string]bool)
	for _, g := range fillers {
		seated[g.lead.Account] = true
		for _, c := range g.added {
			seated[c.Account] = true
		}
	}
	groups := pl.seatGroups(fillers)
	for _, c := range free {
		if !c.healer() || seated[c.Account] {
			continue
		}
		why := WhySeatWaits
		if !used[c.Account] {
			if why = pl.townWhy(c, groups); why == WhySeatNone {
				why = pl.awayWhy(c, healerless, fillers, used)
			}
		}
		if pl.st.Unseated == nil {
			pl.st.Unseated = make(map[string]string)
		}
		pl.st.Unseated[c.Account] = why
	}
}
