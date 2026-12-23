// Package multisell is the multisell feature of the new brain (docs/new-brain.md
// sections 1 and 5; #1161, docs/new-brain/multisell.md): the shadow weapon rental
// and the gear exchange, two rules and two errands of one Multisell (multisell.go,
// shadow.go, exchange.go, blocker.go, town.go), over the trip driver (this file).
//
// The trip driver is the port of botclient's
// multisell_trip.go (docs/multisell.md section 5, MS2). From an NPC's open page
// it takes the links down to a list, every MultiSellList page of the list's wire
// id, then MultiSellChoose of rows matched by product and ingredients, each
// confirmed before the next. The errand that runs it walks to the NPC, talks and
// picks the rows and their amounts; the driver owns the wire side of the trip.
//
// The Seven Signs errand (the priest stop) and the multisell feature (the shadow
// rental and the exchange errands, multisell.go) run it; the entries and the
// handlers that feed it are theirs. It reads only lower layers (view, errand) and
// writes nothing of the brain.
//
// Pacing: the talk goes through the errand's interact path; the links through the
// bypass gate (bypassGap above the server's ServerBypassTime); a MultiSellChoose
// through the multisell gate (multiSellGap above the server's MultisellDelay),
// one per answer. A silent drop re-opens the list once: a handful of packets per
// visit. A Trip belongs to the goroutine of the errand that runs it (the
// brain's); the package starts none. Every exported method is safe on a nil
// receiver and answers as a trip that is not under way.
package multisell

import (
	"bytes"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Messages that answer a MultiSellChoose besides the inventory change (server
// network/multisell.go requestMultiSellChoose): the refusals, which trade nothing
// and leave the list open, and the success. Each is a copy of botclient's
// (warehouse.go, henna.go, multisell_trip.go).
const (
	msgSlotsFull       = 129
	msgNotClanMember   = 212
	msgOnlyClanLeader  = 236
	msgNotEnoughItems  = 351
	msgWeightLimit     = 422
	msgOverCapacity    = 1036
	msgTradedWithNpc   = 1656
	msgClanRepScoreLow = 1860
)

const (
	// AnswerWait is how long the list's pages and the answer to a choice are
	// awaited before the trip calls them dropped (botclient's
	// multisellAnswerWait, trainerReplyTimeout).
	AnswerWait = errand.ReplyWait
	// MaxAmount is the most units one MultiSellChoose may ask for: the server
	// forgets the list in silence past it (multisell.go maxAmount).
	MaxAmount = 9999
)

// refusals are the SystemMessage ids the server refuses a MultiSellChoose with:
// the weight limit, no free slot, a quantity over what an item can hold, the clan
// checks, and too few ingredients.
var refusals = []int32{
	msgWeightLimit, msgSlotsFull, msgOverCapacity,
	msgNotClanMember, msgOnlyClanLeader, msgClanRepScoreLow, msgNotEnoughItems,
}

// Step is where a multisell trip is. The zero Step is no trip.
type Step uint8

const (
	None Step = iota
	// Talk: the list was dropped in silence; a talk to the NPC is due to re-open
	// it through its first page.
	Talk
	// Path: the trip follows its links on the NPC's pages; the next one is
	// Link.
	Path
	// List: the link opening the list went out; its pages are awaited until the
	// wait runs out.
	List
	// Listed: every page of the list came; a choice may go out.
	Listed
	// Chose: a MultiSellChoose went out; its answer is awaited until the wait
	// runs out.
	Chose
	// Refused: the server refused a choice, or dropped the list again after the
	// one re-open: the trip is over and its source refused.
	Refused
)

// Trip is one trip to a multisell list. The zero Trip is no trip.
type Trip struct {
	// obj is the NPC object the trip trades at, id the wire id of the list it
	// asked for (botwire.MultiSellListID of its name), and path the links from the
	// NPC's first chat page to the list, the last opening it.
	obj, id int32
	path    []string
	step    Step
	hop     int
	// pages is how many pages of the list came, list their rows.
	pages int32
	list  []botclient.MultiSellEntry
	// waitUntil is when the list's pages, or the answer to a choice, are given up
	// on.
	waitUntil time.Time
	// chosen are the product templates of the choice awaiting its answer, traded
	// set once "Successfully traded" answered it.
	chosen []int32
	traded bool
	// reopened is set once the trip re-opened the list after a silent drop;
	// chooses counts the MultiSellChoose that went out, less one a silent drop
	// lost.
	reopened bool
	chooses  int
}

// Start starts a trip at NPC obj to the list of wire id id along path, its first
// link on the NPC's open page.
func (t *Trip) Start(obj, id int32, path []string) {
	if t != nil {
		*t = Trip{obj: obj, id: id, path: path, step: Path}
	}
}

// Step is where the trip is: None for a nil one.
func (t *Trip) Step() Step {
	if t == nil {
		return None
	}
	return t.step
}

// Chooses is how many MultiSellChoose went out, less one a silent drop lost.
func (t *Trip) Chooses() int {
	if t == nil {
		return 0
	}
	return t.chooses
}

// Link is the trip's next link when the NPC's open page d links it, "" otherwise:
// the server takes a bypass only as a link of the last page it sent
// (network/bypass.go).
func (t *Trip) Link(d botclient.Dialog) string {
	if t == nil || t.step != Path || t.hop >= len(t.path) || !d.Has(errand.NPCBypass(t.obj, t.path[t.hop])) {
		return ""
	}
	return t.path[t.hop]
}

// Sent moves the trip on with a packet that went out at now to its NPC: a talk
// restarts the path on the first page, the path's next link passes it (the last
// awaits the list), and a MultiSellChoose awaits its answer.
func (t *Trip) Sent(a botclient.Action, now time.Time) {
	if t == nil || t.step == None || a.Object() != t.obj {
		return
	}
	switch {
	case a.Kind() == botclient.ActTalk && (t.step == Talk || t.step == Path):
		t.step, t.hop = Path, 0
	case a.Kind() == botclient.ActBypass && t.step == Path && t.hop < len(t.path) &&
		bytes.Equal(a.Payload(), botwire.EncodeRequestBypassToServer(errand.NPCBypass(t.obj, t.path[t.hop]))):
		if t.hop++; t.hop == len(t.path) {
			t.step, t.pages, t.list, t.waitUntil = List, 0, nil, now.Add(AnswerWait)
		}
	case a.Kind() == botclient.ActMultiSellChoose && t.step == Listed:
		t.step, t.waitUntil, t.traded, t.chosen = Chose, now.Add(AnswerWait), false, t.products(a.Item())
		t.chooses++
	}
}

// products are the product templates of the received row id.
func (t *Trip) products(id int32) []int32 {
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

// Page takes a page of the list the trip awaits: its wire id, the next page
// number, its row ids rising past the last page's (the server numbers rows from 1
// across the whole list). Any other page is left out, so a list missing a page is
// never traded and its wait runs out.
func (t *Trip) Page(ev botclient.MultiSellList) {
	if t == nil || t.step != List || ev.ListID != t.id || ev.Page != t.pages+1 {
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
		t.step, t.waitUntil = Listed, time.Time{}
	}
}

// Inventory confirms the choice awaiting its answer with an InventoryUpdate
// reporting one of its products: the holdings the next choice counts on are the
// server's again.
func (t *Trip) Inventory(ev botclient.InventoryUpdate) {
	if t == nil || t.step != Chose {
		return
	}
	for _, c := range ev.Changes {
		if slices.Contains(t.chosen, c.Item.TemplateID) {
			t.step, t.waitUntil = Listed, time.Time{}
			return
		}
	}
}

// Message takes a SystemMessage answering the choice: a refusal ends the trip,
// "Successfully traded" marks the choice traded.
func (t *Trip) Message(id int32) {
	if t == nil || t.step != Chose {
		return
	}
	switch {
	case id == msgTradedWithNpc:
		t.traded = true
	case slices.Contains(refusals, id):
		t.step = Refused
	}
}

// Waiting reports whether the trip awaits the server at now: the list's pages or
// the answer to its choice. Past the wait, a traded choice whose inventory change
// did not come counts as confirmed; anything else is a silent drop (the server
// forgets the list without a word, multisell.Choose), which re-opens the list
// through the NPC's first page once (Talk), the dropped choice no longer counted
// in Chooses, and the second refuses the trip.
func (t *Trip) Waiting(now time.Time) bool {
	if t == nil || (t.step != List && t.step != Chose) {
		return false
	}
	if now.Before(t.waitUntil) {
		return true
	}
	switch {
	case t.step == Chose && t.traded:
		t.step = Listed
	case !t.reopened:
		if t.step == Chose {
			// The dropped choice traded nothing: it is not one of the trip's
			// choices, and its row is due again.
			t.chooses--
		}
		t.step, t.reopened, t.hop, t.pages, t.list = Talk, true, 0, 0, nil
	default:
		t.step = Refused
	}
	t.waitUntil = time.Time{}
	return false
}

// Entry is the received row giving exactly the products and taking exactly the
// ingredients named (as sets of templates), nil when the list has none: a row is
// matched by what it trades, never by a stored number. Adena is left out of the
// ingredient match: a list applying taxes shows the castle tax as adena, none
// when the rate is 0 (multisell Entry.prepare); its count is checked against the
// holdings (Choose).
func (t *Trip) Entry(products, ingredients []int32) *botclient.MultiSellEntry {
	if t == nil {
		return nil
	}
	for i := range t.list {
		if e := &t.list[i]; sameItems(e.Products, products, false) && sameItems(e.Ingredients, ingredients, true) {
			return e
		}
	}
	return nil
}

// adenaID is the template id of adena, as botclient's adenaID.
const adenaID int32 = 57

// sameItems reports whether items hold exactly the templates want, adena left
// out when noAdena is set.
func sameItems(items []botclient.MultiSellItem, want []int32, noAdena bool) bool {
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

// Choose is the MultiSellChoose of n units of row e of the trip's received list,
// reporting whether it may go out: the whole list came, e is one of its rows, n is
// within the server's bounds (1 to MaxAmount, one unit of a non-stackable row,
// which the server drops the list for), and the bot holds every ingredient n
// units take, unworn: a worn ingredient is never traded. It passes the multisell
// gate. It replaces Brain.tripChoose.
func (t *Trip) Choose(w *botclient.World, e *botclient.MultiSellEntry, n int32) (botclient.Action, bool) {
	if t == nil || w == nil || t.step != Listed || e == nil || n < 1 || n > MaxAmount || (!e.Stackable && n > 1) ||
		!slices.ContainsFunc(t.list, func(r botclient.MultiSellEntry) bool { return r.ID == e.ID }) {
		return botclient.Action{}, false
	}
	need := make(map[int32]int64, len(e.Ingredients))
	for _, in := range e.Ingredients {
		need[in.ItemID] += int64(in.Count) * int64(n)
	}
	for id, c := range need {
		if c > view.CarriedLoose(w, id) {
			return botclient.Action{}, false
		}
	}
	var a botclient.Action
	a.SetKind(botclient.ActMultiSellChoose)
	a.SetPayload(botwire.EncodeMultiSellChoose(t.id, e.ID, n))
	a.SetObject(t.obj)
	a.SetItem(e.ID)
	return a, true
}
