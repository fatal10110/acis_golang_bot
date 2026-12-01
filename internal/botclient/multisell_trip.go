package botclient

import (
	"bytes"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The multisell trip driver (docs/multisell.md section 5, MS2): from an
// NPC's open page, the links down to a list, every MultiSellList page of
// the list's wire id, then MultiSellChoose of rows matched by product and
// ingredients, each confirmed before the next. The errand running it (the
// priest stop today) walks to the NPC, talks and picks the rows and their
// amounts; the driver owns the wire side of the trip.
//
// Pacing: the talk goes through the errand's interact path; the links
// through the bypass gate (gateBypass, bypassGap); a MultiSellChoose
// through the multisell gate (gateMultiSell, multiSellGap above the
// server's MultisellDelay), one per answer. A silent drop re-opens the
// list once: a handful of packets per visit.

// Messages that answer a MultiSellChoose besides the inventory change
// (server network/multisell.go requestMultiSellChoose): the refusals,
// which trade nothing and leave the list open, and the success.
const (
	msgNotClanMember    = 212
	msgOnlyClanLeader   = 236
	msgTradedWithNpc    = 1656
	msgClanRepScoreLow  = 1860
	multisellAnswerWait = trainerReplyTimeout
)

// multisellRefusals are the SystemMessage ids the server refuses a
// MultiSellChoose with: the weight limit, no free slot, a quantity over
// what an item can hold, the clan checks, and too few ingredients.
var multisellRefusals = []int32{
	msgWeightLimit, msgSlotsFull, msgOverCapacity,
	msgNotClanMember, msgOnlyClanLeader, msgClanRepScoreLow, msgNotEnoughItems,
}

// msStep is where a multisell trip is. The zero msStep is no trip.
type msStep uint8

const (
	msNone msStep = iota
	// msTalk: the list was dropped in silence; a talk to the NPC is due
	// to re-open it through its first page.
	msTalk
	// msPath: the trip follows its links on the NPC's pages; hop is the
	// next one.
	msPath
	// msList: the link opening the list went out; its pages are awaited
	// until waitUntil.
	msList
	// msListed: every page of the list came; a choice may go out.
	msListed
	// msChose: a MultiSellChoose went out; its answer is awaited until
	// waitUntil.
	msChose
	// msRefused: the server refused a choice, or dropped the list again
	// after the one re-open: the trip is over and its source refused.
	msRefused
)

// multisellTrip is one trip to a multisell list. It is owned by the
// goroutine of the errand that runs it (the brain's). The zero
// multisellTrip is no trip.
type multisellTrip struct {
	// obj is the NPC object the trip trades at, id the wire id of the list
	// it asked for (botwire.MultiSellListID of its name), and path the
	// links from the NPC's first chat page to the list, the last opening
	// it (multisellReach.bypasses).
	obj, id int32
	path    []string
	step    msStep
	hop     int
	// pages is how many pages of the list came, list their rows.
	pages int32
	list  []MultiSellEntry
	// waitUntil is when the list's pages, or the answer to a choice, are
	// given up on.
	waitUntil time.Time
	// chosen are the product templates of the choice awaiting its answer,
	// traded set once "Successfully traded" answered it.
	chosen []int32
	traded bool
	// reopened is set once the trip re-opened the list after a silent
	// drop; chooses counts the MultiSellChoose that went out, less one a
	// silent drop lost.
	reopened bool
	chooses  int
}

// start starts a trip at NPC obj to the list of wire id id along path, its
// first link on the NPC's open page.
func (t *multisellTrip) start(obj, id int32, path []string) {
	*t = multisellTrip{obj: obj, id: id, path: path, step: msPath}
}

// link is the trip's next link when the NPC's open page d links it, ""
// otherwise: the server takes a bypass only as a link of the last page it
// sent (network/bypass.go).
func (t *multisellTrip) link(d Dialog) string {
	if t.step != msPath || t.hop >= len(t.path) || !d.Has(npcBypass(t.obj, t.path[t.hop])) {
		return ""
	}
	return t.path[t.hop]
}

// sent moves the trip on with a packet that went out at now to its NPC: a
// talk restarts the path on the first page, the path's next link passes
// it (the last awaits the list), and a MultiSellChoose awaits its answer.
func (t *multisellTrip) sent(a Action, now time.Time) {
	if t.step == msNone || a.object != t.obj {
		return
	}
	switch {
	case a.kind == actTalk && (t.step == msTalk || t.step == msPath):
		t.step, t.hop = msPath, 0
	case a.kind == actBypass && t.step == msPath && t.hop < len(t.path) &&
		bytes.Equal(a.payload, botwire.EncodeRequestBypassToServer(npcBypass(t.obj, t.path[t.hop]))):
		if t.hop++; t.hop == len(t.path) {
			t.step, t.pages, t.list, t.waitUntil = msList, 0, nil, now.Add(multisellAnswerWait)
		}
	case a.kind == actMultiSellChoose && t.step == msListed:
		t.step, t.waitUntil, t.traded, t.chosen = msChose, now.Add(multisellAnswerWait), false, t.products(a.item)
		t.chooses++
	}
}

// products are the product templates of the received row id.
func (t *multisellTrip) products(id int32) []int32 {
	for _, e := range t.list {
		if e.ID == id {
			out := make([]int32, 0, len(e.Products))
			for _, p := range e.Products {
				out = append(out, p.ItemID)
			}
			return out
		}
	}
	return nil
}

// page takes a page of the list the trip awaits: its wire id, the next
// page number, its row ids rising past the last page's (the server
// numbers rows from 1 across the whole list). Any other page is left out,
// so a list missing a page is never traded and its wait runs out.
func (t *multisellTrip) page(ev MultiSellList) {
	if t.step != msList || ev.ListID != t.id || ev.Page != t.pages+1 {
		return
	}
	last := int32(0)
	if n := len(t.list); n > 0 {
		last = t.list[n-1].ID
	}
	for _, e := range ev.Entries {
		if e.ID <= last {
			return
		}
		last = e.ID
	}
	t.pages++
	t.list = append(t.list, ev.Entries...)
	if ev.Finished {
		t.step, t.waitUntil = msListed, time.Time{}
	}
}

// inventory confirms the choice awaiting its answer with an
// InventoryUpdate reporting one of its products: the holdings the next
// choice counts on are the server's again.
func (t *multisellTrip) inventory(ev InventoryUpdate) {
	if t.step != msChose {
		return
	}
	for _, c := range ev.Changes {
		if slices.Contains(t.chosen, c.Item.TemplateID) {
			t.step, t.waitUntil = msListed, time.Time{}
			return
		}
	}
}

// message takes a SystemMessage answering the choice: a refusal ends the
// trip, "Successfully traded" marks the choice traded.
func (t *multisellTrip) message(id int32) {
	if t.step != msChose {
		return
	}
	switch {
	case id == msgTradedWithNpc:
		t.traded = true
	case slices.Contains(multisellRefusals, id):
		t.step = msRefused
	}
}

// waiting reports whether the trip awaits the server at now: the list's
// pages or the answer to its choice. Past the wait, a traded choice whose
// inventory change did not come counts as confirmed; anything else is a
// silent drop (the server forgets the list without a word,
// multisell.Choose), which re-opens the list through the NPC's first page
// once (msTalk), the dropped choice no longer counted in chooses, and the
// second refuses the trip.
func (t *multisellTrip) waiting(now time.Time) bool {
	if t.step != msList && t.step != msChose {
		return false
	}
	if now.Before(t.waitUntil) {
		return true
	}
	switch {
	case t.step == msChose && t.traded:
		t.step = msListed
	case !t.reopened:
		if t.step == msChose {
			// The dropped choice traded nothing: it is not one of the
			// trip's choices, and its row is due again.
			t.chooses--
		}
		t.step, t.reopened, t.hop, t.pages, t.list = msTalk, true, 0, 0, nil
	default:
		t.step = msRefused
	}
	t.waitUntil = time.Time{}
	return false
}

// entry is the received row giving exactly the products and taking
// exactly the ingredients named (as sets of templates), nil when the list
// has none: a row is matched by what it trades, never by a stored number.
// Adena is left out of the ingredient match: a list applying taxes shows
// the castle tax as adena, none when the rate is 0 (multisell
// Entry.prepare); its count is checked against the holdings (tripChoose).
func (t *multisellTrip) entry(products, ingredients []int32) *MultiSellEntry {
	for i := range t.list {
		if e := &t.list[i]; sameItems(e.Products, products, false) && sameItems(e.Ingredients, ingredients, true) {
			return e
		}
	}
	return nil
}

// sameItems reports whether items hold exactly the templates want, adena
// left out when noAdena is set.
func sameItems(items []MultiSellItem, want []int32, noAdena bool) bool {
	got := make([]int32, 0, len(items))
	for _, it := range items {
		got = append(got, it.ItemID)
	}
	w := slices.Clone(want)
	if noAdena {
		adena := func(id int32) bool { return id == adenaID }
		got, w = slices.DeleteFunc(got, adena), slices.DeleteFunc(w, adena)
	}
	slices.Sort(got)
	slices.Sort(w)
	return slices.Equal(slices.Compact(got), slices.Compact(w))
}

// tripChoose is the MultiSellChoose of n units of row e of the trip's
// received list, reporting whether it may go out: the whole list came, e
// is one of its rows, n is within the server's bounds (1 to
// multiSellMaxAmount, one unit of a non-stackable row, which the server
// drops the list for), and the bot holds every ingredient n units take,
// unworn: a worn ingredient is never traded. It passes the multisell gate
// (gateMultiSell).
func (b *Brain) tripChoose(t *multisellTrip, e *MultiSellEntry, n int32) (Action, bool) {
	if t.step != msListed || e == nil || n < 1 || n > multiSellMaxAmount || (!e.Stackable && n > 1) ||
		!slices.ContainsFunc(t.list, func(r MultiSellEntry) bool { return r.ID == e.ID }) {
		return Action{}, false
	}
	need := make(map[int32]int64, len(e.Ingredients))
	for _, in := range e.Ingredients {
		need[in.ItemID] += int64(in.Count) * int64(n)
	}
	for id, c := range need {
		if c > b.carriedLoose(id) {
			return Action{}, false
		}
	}
	return Action{kind: actMultiSellChoose, payload: botwire.EncodeMultiSellChoose(t.id, e.ID, n), object: t.obj, item: e.ID}, true
}
