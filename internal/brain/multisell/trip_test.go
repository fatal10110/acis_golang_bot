package multisell

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

const (
	npcObj  int32 = 0x20000001
	selfID  int32 = 0x10000001
	cpPot   int32 = 5591
	greater int32 = 5592
	ancient int32 = 5575
	stone   int32 = 6362
)

// listID is the wire id of multisell 500, as the priest stop names it.
var listID = botwire.MultiSellListID("500")

// row is a stackable row of a test list: its id, one unit of one product, and its
// ingredients.
func row(id, product int32, ingredients ...botclient.MultiSellItem) botclient.MultiSellEntry {
	return botclient.MultiSellEntry{ID: id, Stackable: true, Products: []botclient.MultiSellItem{{ItemID: product, Count: 1}}, Ingredients: ingredients}
}

func in(item, count int32) botclient.MultiSellItem {
	return botclient.MultiSellItem{ItemID: item, Count: count}
}

// bypass is the action that sends command cmd on the NPC's page.
func bypass(cmd string) botclient.Action {
	return errand.BypassTo(npcObj, errand.NPCBypass(npcObj, cmd))
}

func choice(entry int32) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActMultiSellChoose)
	a.SetObject(npcObj)
	a.SetItem(entry)
	return a
}

// listing is a trip at the NPC whose link to multisell 500 went out at t0: it
// awaits the list's pages.
func listing() *Trip {
	t := &Trip{}
	t.Start(npcObj, listID, []string{"multisell 500"})
	t.Sent(bypass("multisell 500"), t0)
	return t
}

// tradeList is the list the answer tests trade on.
var tradeList = botclient.MultiSellList{ListID: listID, Page: 1, Finished: true, Entries: []botclient.MultiSellEntry{
	row(33, cpPot, in(ancient, 240)), row(34, greater, in(ancient, 600)),
}}

// world is a bot carrying items.
func world(items ...botclient.Item) *botclient.World {
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Inventory.Items = make(map[int32]botclient.Item)
	for i, it := range items {
		it.ObjectID = int32(800 + i)
		w.Inventory.Items[it.ObjectID] = it
	}
	return w
}

func item(id, count int32) botclient.Item { return botclient.Item{TemplateID: id, Count: count} }

// TestPages checks which MultiSellList pages make up the list the trip asked for:
// those of its wire id, numbered from 1 in order, their row ids rising across
// pages, until the last (Finished); any other page is left out, and a list missing
// a page is never listed.
func TestPages(t *testing.T) {
	p1 := botclient.MultiSellList{ListID: listID, Page: 1, PageSize: 2, Entries: []botclient.MultiSellEntry{row(1, 1835), row(2, 1463)}}
	p2 := botclient.MultiSellList{ListID: listID, Page: 2, Finished: true, PageSize: 2, Entries: []botclient.MultiSellEntry{row(3, cpPot)}}
	other := p1
	other.ListID = botwire.MultiSellListID("1001")
	backwards := p2
	backwards.Entries = []botclient.MultiSellEntry{row(2, cpPot)}
	tests := []struct {
		name    string
		pages   []botclient.MultiSellList
		want    Step
		wantIDs []int32
	}{
		{name: "one page", pages: []botclient.MultiSellList{{ListID: listID, Page: 1, Finished: true, Entries: p1.Entries}}, want: Listed, wantIDs: []int32{1, 2}},
		{name: "two pages", pages: []botclient.MultiSellList{p1, p2}, want: Listed, wantIDs: []int32{1, 2, 3}},
		{name: "the first page only", pages: []botclient.MultiSellList{p1}, want: List, wantIDs: []int32{1, 2}},
		{name: "another list", pages: []botclient.MultiSellList{other, p2}, want: List},
		{name: "the last page first", pages: []botclient.MultiSellList{p2, p1}, want: List, wantIDs: []int32{1, 2}},
		{name: "a page twice", pages: []botclient.MultiSellList{p1, p1, p2}, want: Listed, wantIDs: []int32{1, 2, 3}},
		{name: "row ids going back", pages: []botclient.MultiSellList{p1, backwards}, want: List, wantIDs: []int32{1, 2}},
		{name: "the raw number 500", pages: []botclient.MultiSellList{{ListID: 500, Page: 1, Finished: true, Entries: p1.Entries}}, want: List},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := listing()
			for _, p := range tt.pages {
				tr.Page(p)
			}
			var ids []int32
			for _, e := range tr.list {
				ids = append(ids, e.ID)
			}
			if tr.Step() != tt.want || !slices.Equal(ids, tt.wantIDs) {
				t.Fatalf("step %d, rows %v, want %d, %v", tr.Step(), ids, tt.want, tt.wantIDs)
			}
		})
	}
	// A page with no trip listing is left out.
	var idle Trip
	if idle.Page(p1); idle.list != nil {
		t.Fatal("a page taken with no trip")
	}
}

// TestEntry checks that a row is matched by its products and ingredients as sets of
// templates, the adena (the castle tax, none at a rate of 0) aside, never by its
// number.
func TestEntry(t *testing.T) {
	tr := listing()
	tr.Page(botclient.MultiSellList{ListID: listID, Page: 1, Finished: true, Entries: []botclient.MultiSellEntry{
		row(1, cpPot, in(stone, 3)),
		row(2, cpPot, in(ancient, 240), in(adenaID, 20)),
		row(3, greater, in(ancient, 600)),
		{ID: 4, Products: []botclient.MultiSellItem{{ItemID: cpPot, Count: 1}, {ItemID: greater, Count: 1}}, Ingredients: []botclient.MultiSellItem{in(ancient, 900)}},
	}})
	tests := []struct {
		name                  string
		products, ingredients []int32
		want                  int32
	}{
		{name: "taxed", products: []int32{cpPot}, ingredients: []int32{ancient}, want: 2},
		{name: "taxed, adena named", products: []int32{cpPot}, ingredients: []int32{ancient, adenaID}, want: 2},
		{name: "untaxed", products: []int32{greater}, ingredients: []int32{ancient, adenaID}, want: 3},
		{name: "same product, other ingredients", products: []int32{cpPot}, ingredients: []int32{stone}, want: 1},
		{name: "two products", products: []int32{greater, cpPot}, ingredients: []int32{ancient}, want: 4},
		{name: "no such ingredients", products: []int32{greater}, ingredients: []int32{stone}},
		{name: "no such product", products: []int32{1835}, ingredients: []int32{ancient}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got int32
			if e := tr.Entry(tt.products, tt.ingredients); e != nil {
				got = e.ID
			}
			if got != tt.want {
				t.Fatalf("Entry = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestChoose checks the MultiSellChoose a trip lets out: only on a whole list, a row
// of it, within the server's amount bounds (one unit of a non-stackable row), the
// bot holding every ingredient unworn, named by the list's wire id.
func TestChoose(t *testing.T) {
	sword := botclient.MultiSellEntry{ID: 7, Products: []botclient.MultiSellItem{{ItemID: 124, Count: 1}}, Ingredients: []botclient.MultiSellItem{in(ancient, 100), in(adenaID, 50)}}
	potion := row(8, cpPot, in(ancient, 10), in(ancient, 5))
	worn := botclient.Item{TemplateID: ancient, Count: 1000, Equipped: true}
	tests := []struct {
		name  string
		items []botclient.Item
		step  Step
		e     botclient.MultiSellEntry
		n     int32
		want  bool
	}{
		{name: "a gear row, one unit", items: []botclient.Item{item(ancient, 100), item(adenaID, 50)}, e: sword, n: 1, want: true},
		{name: "a gear row, two units", items: []botclient.Item{item(ancient, 1000), item(adenaID, 1000)}, e: sword, n: 2},
		{name: "no units", items: []botclient.Item{item(ancient, 1000)}, e: potion, n: 0},
		{name: "past the server's cap", items: []botclient.Item{item(ancient, 1<<30)}, e: potion, n: MaxAmount + 1},
		{name: "the server's cap", items: []botclient.Item{item(ancient, 1<<30)}, e: potion, n: MaxAmount, want: true},
		{name: "adena short", items: []botclient.Item{item(ancient, 100), item(adenaID, 49)}, e: sword, n: 1},
		{name: "a twice-named ingredient summed", items: []botclient.Item{item(ancient, 29)}, e: potion, n: 2},
		{name: "a twice-named ingredient held", items: []botclient.Item{item(ancient, 30)}, e: potion, n: 2, want: true},
		{name: "the ingredient worn", items: []botclient.Item{worn, item(adenaID, 50)}, e: sword, n: 1},
		{name: "a row not in the list", items: []botclient.Item{item(ancient, 1000), item(adenaID, 1000)}, e: botclient.MultiSellEntry{ID: 9, Stackable: true}, n: 1},
		{name: "the list not all in", items: []botclient.Item{item(ancient, 100), item(adenaID, 50)}, step: List, e: sword, n: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := listing()
			tr.Page(botclient.MultiSellList{ListID: listID, Page: 1, Finished: true, Entries: []botclient.MultiSellEntry{sword, potion}})
			if tt.step != None {
				tr.step = tt.step
			}
			a, ok := tr.Choose(world(tt.items...), &tt.e, tt.n)
			if ok != tt.want {
				t.Fatalf("Choose = %v, want %v", ok, tt.want)
			}
			if ok && (a.Kind() != botclient.ActMultiSellChoose || a.Object() != npcObj || a.Item() != tt.e.ID ||
				!bytes.Equal(a.Payload(), botwire.EncodeMultiSellChoose(listID, tt.e.ID, tt.n))) {
				t.Fatalf("Choose = %+v, want MultiSellChoose(%d, %d, %d)", a, listID, tt.e.ID, tt.n)
			}
		})
	}
}

// TestAnswer checks how a trip takes the answer to its MultiSellChoose, sent at t0
// with AnswerWait to answer: the inventory change of a product confirms it; a
// refusal message ends the trip; "Successfully traded" without the change counts
// once the wait is over; no answer re-opens the list through the NPC's first page
// once, and refuses the trip the second time.
func TestAnswer(t *testing.T) {
	product := botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: item(greater, 3)}}}
	another := botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: item(ancient, 5)}}}
	msg := func(id int32) func(*Trip) { return func(tr *Trip) { tr.Message(id) } }
	inv := func(ev botclient.InventoryUpdate) func(*Trip) { return func(tr *Trip) { tr.Inventory(ev) } }
	tests := []struct {
		name     string
		reopened bool
		events   []func(*Trip)
		at       time.Duration
		want     Step
	}{
		{name: "awaited", at: time.Second, want: Chose},
		{name: "the product", events: []func(*Trip){inv(product)}, at: time.Second, want: Listed},
		{name: "another item", events: []func(*Trip){inv(another)}, at: time.Second, want: Chose},
		{name: "traded, the change awaited", events: []func(*Trip){msg(msgTradedWithNpc)}, at: time.Second, want: Chose},
		{name: "traded, the change missed", events: []func(*Trip){msg(msgTradedWithNpc)}, at: AnswerWait, want: Listed},
		{name: "weight", events: []func(*Trip){msg(msgWeightLimit)}, at: time.Second, want: Refused},
		{name: "slots", events: []func(*Trip){msg(msgSlotsFull)}, at: time.Second, want: Refused},
		{name: "quantity", events: []func(*Trip){msg(msgOverCapacity)}, at: time.Second, want: Refused},
		{name: "not enough items", events: []func(*Trip){msg(msgNotEnoughItems)}, at: time.Second, want: Refused},
		{name: "not a clan member", events: []func(*Trip){msg(msgNotClanMember)}, at: time.Second, want: Refused},
		{name: "clan leader only", events: []func(*Trip){msg(msgOnlyClanLeader)}, at: time.Second, want: Refused},
		{name: "clan reputation", events: []func(*Trip){msg(msgClanRepScoreLow)}, at: time.Second, want: Refused},
		{name: "another message", events: []func(*Trip){msg(1)}, at: time.Second, want: Chose},
		{name: "a silent drop", at: AnswerWait, want: Talk},
		{name: "a second silent drop", reopened: true, at: AnswerWait, want: Refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := listing()
			tr.Page(tradeList)
			tr.reopened = tt.reopened
			tr.Sent(choice(34), t0)
			if tr.Step() != Chose || tr.Chooses() != 1 {
				t.Fatalf("after the choice: step %d, chooses %d", tr.Step(), tr.Chooses())
			}
			for _, ev := range tt.events {
				ev(tr)
			}
			waiting := tr.Waiting(t0.Add(tt.at))
			if tr.Step() != tt.want || waiting != (tt.want == Chose) {
				t.Fatalf("step %d, waiting %v, want %d", tr.Step(), waiting, tt.want)
			}
			if tt.want == Talk && (tr.list != nil || tr.Link(botclient.Dialog{}) != "" || tr.Chooses() != 0) {
				t.Fatalf("a re-opening trip kept its list, linked off no page or counted the dropped choice (%d)", tr.Chooses())
			}
		})
	}
}

// TestPath checks the links to the list: the next link only on a page that holds it,
// a talk restarting the path on the first page, the last link awaiting the list.
func TestPath(t *testing.T) {
	var tr Trip
	tr.Start(npcObj, listID, []string{"Chat 0", "multisell 500"})
	page := botclient.Dialog{Links: []string{errand.NPCBypass(npcObj, "Chat 0")}}
	if got := tr.Link(page); got != "Chat 0" {
		t.Fatalf("first link = %q, want Chat 0", got)
	}
	if got := tr.Link(botclient.Dialog{}); got != "" {
		t.Fatalf("a link off a page that lacks it = %q", got)
	}
	tr.Sent(bypass("Chat 0"), t0)
	if tr.Step() != Path || tr.Link(page) != "" {
		t.Fatalf("after the first link: step %d, link %q, want the second awaited on its page", tr.Step(), tr.Link(page))
	}
	tr.Sent(bypass("multisell 500"), t0)
	if tr.Step() != List || !tr.Waiting(t0.Add(time.Second)) {
		t.Fatalf("after the last link: step %d, want the list awaited", tr.Step())
	}
	// A packet to another NPC moves nothing.
	other := bypass("x")
	other.SetObject(npcObj + 1)
	tr.Sent(other, t0)
	if tr.Step() != List {
		t.Fatalf("a packet to another NPC moved the trip to %d", tr.Step())
	}
}

// TestNilReceivers calls each exported method of Trip on a nil receiver, with the
// zero value of every argument: none panics, and the answers are those of a trip
// that is not under way (docs/new-brain.md section 1, "A feature that is off").
func TestNilReceivers(t *testing.T) {
	var tr *Trip
	v := reflect.ValueOf(tr)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Trip panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if tr.Step() != None || tr.Chooses() != 0 || tr.Waiting(t0) || tr.Link(botclient.Dialog{}) != "" || tr.Entry(nil, nil) != nil {
		t.Error("a nil Trip is under way")
	}
	if _, ok := tr.Choose(world(), &botclient.MultiSellEntry{}, 1); ok {
		t.Error("a nil Trip chooses")
	}
}
