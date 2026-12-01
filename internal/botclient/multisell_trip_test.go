package botclient

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// msRow is a stackable row of a test list: its id, one unit of one
// product, and its ingredients.
func msRow(id, product int32, ingredients ...MultiSellItem) MultiSellEntry {
	return MultiSellEntry{ID: id, Stackable: true, Products: []MultiSellItem{{ItemID: product, Count: 1}}, Ingredients: ingredients}
}

func msIn(item, count int32) MultiSellItem { return MultiSellItem{ItemID: item, Count: count} }

// msListing is a trip at the priestess whose link to multisell 500 went
// out at t0: it awaits the list's pages.
func msListing() *multisellTrip {
	t := &multisellTrip{}
	t.start(priestObj, priestListID, []string{priestShop})
	t.sent(bypassTo(priestObj, npcBypass(priestObj, priestShop)), t0)
	return t
}

// TestMultisellTripPages checks which MultiSellList pages make up the
// list the trip asked for: those of its wire id, numbered from 1 in order,
// their row ids rising across pages, until the last (Finished); any other
// page is left out, and a list missing a page is never listed.
func TestMultisellTripPages(t *testing.T) {
	p1 := MultiSellList{ListID: priestListID, Page: 1, PageSize: 2, Entries: []MultiSellEntry{msRow(1, 1835), msRow(2, 1463)}}
	p2 := MultiSellList{ListID: priestListID, Page: 2, Finished: true, PageSize: 2, Entries: []MultiSellEntry{msRow(3, itemCPPotion)}}
	other := p1
	other.ListID = botwire.MultiSellListID("1001")
	backwards := p2
	backwards.Entries = []MultiSellEntry{msRow(2, itemCPPotion)}
	tests := []struct {
		name    string
		pages   []MultiSellList
		want    msStep
		wantIDs []int32
	}{
		{name: "one page", pages: []MultiSellList{{ListID: priestListID, Page: 1, Finished: true, Entries: p1.Entries}}, want: msListed, wantIDs: []int32{1, 2}},
		{name: "two pages", pages: []MultiSellList{p1, p2}, want: msListed, wantIDs: []int32{1, 2, 3}},
		{name: "the first page only", pages: []MultiSellList{p1}, want: msList, wantIDs: []int32{1, 2}},
		{name: "another list", pages: []MultiSellList{other, p2}, want: msList},
		{name: "the last page first", pages: []MultiSellList{p2, p1}, want: msList, wantIDs: []int32{1, 2}},
		{name: "a page twice", pages: []MultiSellList{p1, p1, p2}, want: msListed, wantIDs: []int32{1, 2, 3}},
		{name: "row ids going back", pages: []MultiSellList{p1, backwards}, want: msList, wantIDs: []int32{1, 2}},
		{name: "the raw number 500", pages: []MultiSellList{{ListID: 500, Page: 1, Finished: true, Entries: p1.Entries}}, want: msList},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := msListing()
			for _, p := range tt.pages {
				tr.page(p)
			}
			var ids []int32
			for _, e := range tr.list {
				ids = append(ids, e.ID)
			}
			if tr.step != tt.want || !slices.Equal(ids, tt.wantIDs) {
				t.Fatalf("step %d, rows %v, want %d, %v", tr.step, ids, tt.want, tt.wantIDs)
			}
		})
	}
	// A page with no trip listing is left out.
	var idle multisellTrip
	if idle.page(p1); idle.list != nil {
		t.Fatal("a page taken with no trip")
	}
}

// TestMultisellTripEntry checks that a row is matched by its products and
// ingredients as sets of templates, the adena (the castle tax, none at a
// rate of 0) aside, never by its number.
func TestMultisellTripEntry(t *testing.T) {
	tr := msListing()
	tr.page(MultiSellList{ListID: priestListID, Page: 1, Finished: true, Entries: []MultiSellEntry{
		msRow(1, itemCPPotion, msIn(itemRedSealStone, 3)),
		msRow(2, itemCPPotion, msIn(itemAncientAdena, 240), msIn(adenaID, 20)),
		msRow(3, itemGreaterCPPotion, msIn(itemAncientAdena, 600)),
		{ID: 4, Products: []MultiSellItem{{ItemID: itemCPPotion, Count: 1}, {ItemID: itemGreaterCPPotion, Count: 1}}, Ingredients: []MultiSellItem{msIn(itemAncientAdena, 900)}},
	}})
	tests := []struct {
		name                  string
		products, ingredients []int32
		want                  int32
	}{
		{name: "taxed", products: []int32{itemCPPotion}, ingredients: []int32{itemAncientAdena}, want: 2},
		{name: "taxed, adena named", products: []int32{itemCPPotion}, ingredients: []int32{itemAncientAdena, adenaID}, want: 2},
		{name: "untaxed", products: []int32{itemGreaterCPPotion}, ingredients: []int32{itemAncientAdena, adenaID}, want: 3},
		{name: "same product, other ingredients", products: []int32{itemCPPotion}, ingredients: []int32{itemRedSealStone}, want: 1},
		{name: "two products", products: []int32{itemGreaterCPPotion, itemCPPotion}, ingredients: []int32{itemAncientAdena}, want: 4},
		{name: "no such ingredients", products: []int32{itemGreaterCPPotion}, ingredients: []int32{itemRedSealStone}},
		{name: "no such product", products: []int32{1835}, ingredients: []int32{itemAncientAdena}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got int32
			if e := tr.entry(tt.products, tt.ingredients); e != nil {
				got = e.ID
			}
			if got != tt.want {
				t.Fatalf("entry = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestMultisellTripChoose checks the MultiSellChoose a trip lets out: only
// on a whole list, a row of it, within the server's amount bounds (one
// unit of a non-stackable row), the bot holding every ingredient unworn,
// named by the list's wire id.
func TestMultisellTripChoose(t *testing.T) {
	sword := MultiSellEntry{ID: 7, Products: []MultiSellItem{{ItemID: 124, Count: 1}}, Ingredients: []MultiSellItem{msIn(itemAncientAdena, 100), msIn(adenaID, 50)}}
	potion := msRow(8, itemCPPotion, msIn(itemAncientAdena, 10), msIn(itemAncientAdena, 5))
	worn := Item{ObjectID: 810, TemplateID: itemAncientAdena, Count: 1000, Equipped: true}
	tests := []struct {
		name  string
		items []Item
		step  msStep
		e     MultiSellEntry
		n     int32
		want  bool
	}{
		{name: "a gear row, one unit", items: []Item{ancientAA(100), priestAdena(50)}, e: sword, n: 1, want: true},
		{name: "a gear row, two units", items: []Item{ancientAA(1000), priestAdena(1000)}, e: sword, n: 2},
		{name: "no units", items: []Item{ancientAA(1000)}, e: potion, n: 0},
		{name: "past the server's cap", items: []Item{ancientAA(1 << 30)}, e: potion, n: multiSellMaxAmount + 1},
		{name: "the server's cap", items: []Item{ancientAA(1 << 30)}, e: potion, n: multiSellMaxAmount, want: true},
		{name: "adena short", items: []Item{ancientAA(100), priestAdena(49)}, e: sword, n: 1},
		{name: "a twice-named ingredient summed", items: []Item{ancientAA(29)}, e: potion, n: 2},
		{name: "a twice-named ingredient held", items: []Item{ancientAA(30)}, e: potion, n: 2, want: true},
		{name: "the ingredient worn", items: []Item{worn, priestAdena(50)}, e: sword, n: 1},
		{name: "a row not in the list", items: []Item{ancientAA(1000), priestAdena(1000)}, e: MultiSellEntry{ID: 9, Stackable: true}, n: 1},
		{name: "the list not all in", items: []Item{ancientAA(100), priestAdena(50)}, step: msList, e: sword, n: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := priestBrain(t, tt.items...)
			tr := msListing()
			tr.page(MultiSellList{ListID: priestListID, Page: 1, Finished: true, Entries: []MultiSellEntry{sword, potion}})
			if tt.step != msNone {
				tr.step = tt.step
			}
			a, ok := b.tripChoose(tr, &tt.e, tt.n)
			if ok != tt.want {
				t.Fatalf("tripChoose = %v, want %v", ok, tt.want)
			}
			if ok && (a.kind != actMultiSellChoose || a.object != priestObj || a.item != tt.e.ID ||
				!bytes.Equal(a.payload, botwire.EncodeMultiSellChoose(priestListID, tt.e.ID, tt.n))) {
				t.Fatalf("tripChoose = %+v, want MultiSellChoose(%d, %d, %d)", a, priestListID, tt.e.ID, tt.n)
			}
		})
	}
}

// TestMultisellTripAnswer checks how a trip takes the answer to its
// MultiSellChoose, sent at t0 with multisellAnswerWait to answer: the
// inventory change of a product confirms it; a refusal message ends the
// trip; "Successfully traded" without the change counts once the wait is
// over; no answer re-opens the list through the NPC's first page once,
// and refuses the trip the second time.
func TestMultisellTripAnswer(t *testing.T) {
	product := changed(cpOf(itemGreaterCPPotion, 3))
	msg := func(id int32) func(*multisellTrip) { return func(tr *multisellTrip) { tr.message(id) } }
	inv := func(ev Event) func(*multisellTrip) {
		return func(tr *multisellTrip) { tr.inventory(ev.(InventoryUpdate)) }
	}
	tests := []struct {
		name     string
		reopened bool
		events   []func(*multisellTrip)
		at       time.Duration
		want     msStep
	}{
		{name: "awaited", at: time.Second, want: msChose},
		{name: "the product", events: []func(*multisellTrip){inv(product)}, at: time.Second, want: msListed},
		{name: "another item", events: []func(*multisellTrip){inv(changed(ancientAA(5)))}, at: time.Second, want: msChose},
		{name: "traded, the change awaited", events: []func(*multisellTrip){msg(msgTradedWithNpc)}, at: time.Second, want: msChose},
		{name: "traded, the change missed", events: []func(*multisellTrip){msg(msgTradedWithNpc)}, at: multisellAnswerWait, want: msListed},
		{name: "weight", events: []func(*multisellTrip){msg(msgWeightLimit)}, at: time.Second, want: msRefused},
		{name: "slots", events: []func(*multisellTrip){msg(msgSlotsFull)}, at: time.Second, want: msRefused},
		{name: "quantity", events: []func(*multisellTrip){msg(msgOverCapacity)}, at: time.Second, want: msRefused},
		{name: "not enough items", events: []func(*multisellTrip){msg(msgNotEnoughItems)}, at: time.Second, want: msRefused},
		{name: "clan reputation", events: []func(*multisellTrip){msg(msgClanRepScoreLow)}, at: time.Second, want: msRefused},
		{name: "another message", events: []func(*multisellTrip){msg(msgOnlyNoblesJoin)}, at: time.Second, want: msChose},
		{name: "a silent drop", at: multisellAnswerWait, want: msTalk},
		{name: "a second silent drop", reopened: true, at: multisellAnswerWait, want: msRefused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := msListing()
			tr.page(priestShopPage)
			tr.reopened = tt.reopened
			tr.sent(Action{kind: actMultiSellChoose, object: priestObj, item: priestGreaterRow.ID}, t0)
			if tr.step != msChose || tr.chooses != 1 {
				t.Fatalf("after the choice: step %d, chooses %d", tr.step, tr.chooses)
			}
			for _, ev := range tt.events {
				ev(tr)
			}
			waiting := tr.waiting(at(tt.at))
			if tr.step != tt.want || waiting != (tt.want == msChose) {
				t.Fatalf("step %d, waiting %v, want %d", tr.step, waiting, tt.want)
			}
			if tt.want == msTalk && (tr.list != nil || tr.link(Dialog{}) != "" || tr.chooses != 0) {
				t.Fatalf("a re-opening trip kept its list, linked off no page or counted the dropped choice (%d)", tr.chooses)
			}
		})
	}
}

// TestSevenSignsPriestRefusal checks that a refusal message answering the
// stop's MultiSellChoose (here the weight limit) ends the stop at once,
// with no re-open and no second choice, and none due within signsFresh.
func TestSevenSignsPriestRefusal(t *testing.T) {
	b := priestBrain(t, ancientAA(6000), priestAdena(10000))
	s := &b.signs
	validated(s)
	s.v = npcVisit{npcID: 31085, at: Point{X: 200}, obj: priestObj}
	b.handleOne(t, NpcHtmlMessage{ObjectID: priestObj, HTML: duskPriest2a}, t0)
	for i, want := range []actionKind{actBypass, actMultiSellChoose} {
		now := at(time.Duration(i+1) * time.Second)
		if want == actMultiSellChoose {
			b.handleOne(t, priestShopPage, now)
		}
		a, ok := b.ruleSigns(now)
		if !ok || a.kind != want {
			t.Fatalf("ruleSigns = %d %v, want %d", a.kind, ok, want)
		}
		if sent, err := b.send(a, now); err != nil || !sent {
			t.Fatalf("send = %v, %v", sent, err)
		}
	}
	b.handleOne(t, SystemMessage{ID: msgWeightLimit}, at(2500*time.Millisecond))
	if a, ok := b.ruleSigns(at(3 * time.Second)); ok || s.v.active() {
		t.Fatalf("after a refusal: ruleSigns = %d %v, visit %+v, want the stop over", a.kind, ok, s.v)
	}
	if b.priestDue(at(time.Hour)) {
		t.Fatal("a priest stop due again within signsFresh after a refusal")
	}
}

// TestSevenSignsPriestMultiPage checks the stop on multisell 500 shown on
// two pages: no choice before the last page, then the Greater CP row of
// the second page by the id the server numbered it.
func TestSevenSignsPriestMultiPage(t *testing.T) {
	b := priestBrain(t, ancientAA(6000), priestAdena(10000))
	s := &b.signs
	validated(s)
	s.v = npcVisit{npcID: 31085, at: Point{X: 200}, obj: priestObj}
	b.handleOne(t, NpcHtmlMessage{ObjectID: priestObj, HTML: duskPriest2a}, t0)
	a, ok := b.ruleSigns(at(time.Second))
	if !ok || a.kind != actBypass {
		t.Fatalf("ruleSigns = %d %v, want the multisell bypass", a.kind, ok)
	}
	if sent, err := b.send(a, at(time.Second)); err != nil || !sent {
		t.Fatalf("send = %v, %v", sent, err)
	}
	first := MultiSellList{ListID: priestListID, Page: 1, PageSize: 2, Entries: []MultiSellEntry{priestSoulRow, priestCPRow}}
	second := MultiSellList{ListID: priestListID, Page: 2, Finished: true, PageSize: 2, Entries: []MultiSellEntry{priestGreaterRow}}
	b.handleOne(t, first, at(1500*time.Millisecond))
	if a, ok := b.ruleSigns(at(1500 * time.Millisecond)); !ok || a.kind != actHold {
		t.Fatalf("on the first page: ruleSigns = %d %v, want a hold", a.kind, ok)
	}
	b.handleOne(t, second, at(1600*time.Millisecond))
	if a, ok := b.ruleSigns(at(1600 * time.Millisecond)); !ok || !bytes.Equal(a.payload, choose(priestGreaterRow.ID, 10)) {
		t.Fatalf("on the last page: ruleSigns = %d %v % x, want the Greater CP row for 10", a.kind, ok, a.payload)
	}
}

// TestSevenSignsPriestDropRow checks a silent drop of either choice of the
// priest stop (2700 Ancient Adena: 4 Greater CP Potions, then 1 CP Potion
// for the 300 left): the dropped choice is not counted against
// priestChooses and its row is offered again on the re-opened list, so the
// stop still trades both rows, each once, then ends.
func TestSevenSignsPriestDropRow(t *testing.T) {
	greater := []Event{changed(cpOf(itemGreaterCPPotion, 4)), changed(ancientAA(300)), changed(priestAdena(9800))}
	plain := []Event{changed(cpOf(itemCPPotion, 1)), changed(ancientAA(60))}
	choices := []struct {
		payload []byte
		answer  []Event
	}{{choose(34, 4), greater}, {choose(33, 1), plain}}
	for drop := range choices {
		t.Run(fmt.Sprintf("choice %d dropped", drop+1), func(t *testing.T) {
			b := priestBrain(t, ancientAA(2700), priestAdena(10000))
			s := &b.signs
			validated(s)
			s.v = npcVisit{npcID: 31085, at: Point{X: 200}, obj: priestObj}
			now := t0
			step := func() time.Time { now = now.Add(time.Second); return now }
			b.handleOne(t, NpcHtmlMessage{ObjectID: priestObj, HTML: duskPriest2a}, now)
			send := func(want actionKind, payload []byte) {
				t.Helper()
				a, ok := b.ruleSigns(now)
				if !ok || a.kind != want || (payload != nil && !bytes.Equal(a.payload, payload)) {
					t.Fatalf("ruleSigns = %d % x %v, want %d % x", a.kind, a.payload, ok, want, payload)
				}
				if sent, err := b.send(a, now); err != nil || !sent {
					t.Fatalf("send = %v, %v", sent, err)
				}
			}
			step()
			send(actBypass, priestBypass(priestShop))
			b.handleOne(t, priestShopPage, step())
			for i, c := range choices {
				send(actMultiSellChoose, c.payload)
				if i == drop {
					now = now.Add(multisellAnswerWait + time.Second)
					send(actTalk, nil)
					b.handleOne(t, NpcHtmlMessage{ObjectID: priestObj, HTML: duskPriest2a}, step())
					send(actBypass, priestBypass(priestShop))
					b.handleOne(t, priestShopPage, step())
					send(actMultiSellChoose, c.payload)
				}
				if err := b.handle(c.answer, step()); err != nil {
					t.Fatal(err)
				}
				step()
			}
			if rule, _ := b.decide(now); rule == "signs" || s.v.active() || s.trip.chooses != 0 {
				t.Fatalf("after both rows: rule %q visit %+v, want the stop over", rule, s.v)
			}
		})
	}
}
