package sevensigns

import (
	"bytes"
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The items and rows of the stop: the Greater CP Potion row (id 34) for 600
// Ancient Adena and 50 adena of castle tax, the CP Potion row (id 33) for 240 and
// 20, as multisell.Entry.prepare shows them at a 10 % tax.
const (
	soulPacks   int32 = 1835
	greaterRow  int32 = 34
	cpRow       int32 = 33
	redStone    int32 = itemRedSealStone
	ancientObj  int32 = 802
	adenaObj    int32 = 803
	productObj  int32 = 804
	productObj2 int32 = 805
)

// shopPage is multisell 500 on the list id id.
func shopPage(id int32) botclient.MultiSellList {
	row := func(row, product, count, ancient, tax int32) botclient.MultiSellEntry {
		e := botclient.MultiSellEntry{
			ID: row, Stackable: true,
			Products:    []botclient.MultiSellItem{{ItemID: product, Count: count}},
			Ingredients: []botclient.MultiSellItem{{ItemID: itemAncientAdena, Count: ancient}},
		}
		if tax > 0 {
			e.Ingredients = append(e.Ingredients, botclient.MultiSellItem{ItemID: adenaID, Count: tax})
		}
		return e
	}
	return botclient.MultiSellList{ListID: id, Page: 1, Finished: true, PageSize: 40, Entries: []botclient.MultiSellEntry{
		row(1, soulPacks, 100, 10, 0), row(cpRow, itemCPPotion, 1, 240, 20), row(greaterRow, itemGreaterCPPotion, 1, 600, 50),
	}}
}

// choose is the frame of the choice of row entry, amount units, on multisell 500.
func choose(entry, amount int32) []byte {
	return botwire.EncodeMultiSellChoose(priestListID, entry, amount)
}

// stopRig is a member of a validation Dusk won, read at t0, holding items, at the
// priestess's greeting 2a.
func stopRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	r := newRig(t)
	for _, it := range items {
		r.carry(it.ObjectID, it.TemplateID, it.Count)
	}
	r.s.member, r.s.period, r.s.readAt, r.s.gnosis = true, validation, t0, true
	r.open()
	r.page(validation2a, t0)
	return r
}

func stack(obj, id, count int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: count}
}

// answer tells the world and the errand an inventory update that changes items.
func (r *rig) answer(items ...botclient.Item) {
	var ev botclient.InventoryUpdate
	for _, it := range items {
		ev.Changes = append(ev.Changes, botclient.ItemChange{State: botclient.ItemModified, Item: it})
	}
	r.world.Apply(ev, t0)
	r.s.Inventory(ev)
}

// TestPriestStop holds the stop of a validation Dusk won: 2700 Ancient Adena buys 4
// Greater CP Potions of the 10 the stock lacks, and then 1 CP Potion for the 300
// left, one choice an answer, the list named by its wire id, each at its row; then
// the stop is over, and not due again within its rest.
func TestPriestStop(t *testing.T) {
	r := stopRig(t, stack(ancientObj, itemAncientAdena, 2700), stack(adenaObj, adenaID, 10000))
	now := t0
	step := func(want botclient.ActionKind) Action {
		t.Helper()
		now = now.Add(time.Second)
		a, ok := r.rule(now)
		if !ok || a.Kind() != want {
			t.Fatalf("rule = %v %v, want %v", a.Kind(), ok, want)
		}
		return a
	}
	if a := step(botclient.ActBypass); !bytes.Equal(a.Payload(), bypassOf(priestShop).Payload()) {
		t.Fatalf("the first link is not multisell 500: % x", a.Payload())
	}
	// The raw number 500 is not the priest's list.
	r.list(shopPage(500), now)
	if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("a list named 500 was taken: rule = %v %v", a.Kind(), ok)
	}
	r.list(shopPage(priestListID), now)
	if a := step(botclient.ActMultiSellChoose); !bytes.Equal(a.Payload(), choose(greaterRow, 4)) || a.Object() != priestObj {
		t.Fatalf("the first choice = % x, want the Greater CP row for 4", a.Payload())
	}
	// Another item's change is no answer.
	r.answer(stack(adenaObj, adenaID, 9000))
	if a, ok := r.rule(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("a second choice before the first was answered: %v %v", a.Kind(), ok)
	}
	r.answer(stack(productObj, itemGreaterCPPotion, 4), stack(ancientObj, itemAncientAdena, 300), stack(adenaObj, adenaID, 9800))
	if a := step(botclient.ActMultiSellChoose); !bytes.Equal(a.Payload(), choose(cpRow, 1)) {
		t.Fatalf("the second choice = % x, want the CP Potion row for 1", a.Payload())
	}
	r.answer(stack(productObj2, itemCPPotion, 1), stack(ancientObj, itemAncientAdena, 60))
	now = now.Add(time.Second)
	if _, ok := r.rule(now); ok || r.s.Active() {
		t.Fatal("the stop went on after both rows")
	}
	if r.s.priestDue(now.Add(signsFresh - time.Hour)) {
		t.Error("the stop is due again within its rest")
	}
}

// TestPriestStopStones holds the stone exchange before the shop: a member holding
// seal stones follows the exchange page's links, and talks to the priestess again
// for the greeting that links multisell 500.
func TestPriestStopStones(t *testing.T) {
	r := stopRig(t, stack(801, redStone, 30), stack(ancientObj, itemAncientAdena, 0), stack(adenaObj, adenaID, 10000))
	exchangePage := `<html>Exchange<br>` + link(priestAllStone) + `</html>`
	now := t0
	link := func(cmd string) {
		t.Helper()
		a, ok := r.rule(now)
		if !ok || a.Kind() != botclient.ActBypass || !bytes.Equal(a.Payload(), bypassOf(cmd).Payload()) {
			t.Fatalf("rule = %v %v % x, want the link %q", a.Kind(), ok, a.Payload(), cmd)
		}
	}
	link(priestExchange)
	r.page(exchangePage, now)
	link(priestAllStone)
	// The answer awaits; the next frame is a talk to the priestess, who must be the
	// target the server selected.
	r.world.Apply(botclient.MyTargetSelected{ObjectID: priestObj}, now)
	r.s.v.Reopen(true)
	if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActTalk || a.Object() != priestObj {
		t.Fatalf("rule = %v %v, want a talk to the priestess", a.Kind(), ok)
	}
	if r.s.step != priestGreet {
		t.Fatalf("step %d after the talk, want the greeting awaited", r.s.step)
	}
	r.page(validation2a, now)
	link(priestShop)
}

// TestPriestStopLost holds a talk to a priestess who is not the target any more:
// the stop is given up as lost.
func TestPriestStopLost(t *testing.T) {
	r := stopRig(t, stack(801, redStone, 30), stack(adenaObj, adenaID, 10000))
	if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActBypass {
		t.Fatalf("rule = %v %v, want the exchange link", a.Kind(), ok)
	}
	r.page(`<html>`+link(priestAllStone)+`</html>`, t0)
	if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActBypass {
		t.Fatalf("rule = %v %v, want the exchange-all link", a.Kind(), ok)
	}
	r.s.v.Reopen(true)
	if _, ok := r.rule(t0); ok || r.s.Active() {
		t.Fatal("a talk to a priestess who is not the target")
	}
	if got, want := r.giveUps(t0), map[string]uint64{"signs/talk/lost": 1}; !maps.Equal(got, want) {
		t.Errorf("give-ups = %v, want %v", got, want)
	}
}

// TestPriestStopRefused holds a refusal answering the choice (the weight limit):
// the stop ends at once, with no re-open and no second choice, given up as refused,
// and is not due within its rest.
func TestPriestStopRefused(t *testing.T) {
	r := stopRig(t, stack(ancientObj, itemAncientAdena, 6000), stack(adenaObj, adenaID, 10000))
	if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActBypass {
		t.Fatalf("rule = %v %v, want the shop link", a.Kind(), ok)
	}
	r.list(shopPage(priestListID), t0)
	if a, ok := r.rule(t0.Add(time.Second)); !ok || a.Kind() != botclient.ActMultiSellChoose {
		t.Fatalf("rule = %v %v, want a choice", a.Kind(), ok)
	}
	r.s.Message(422)
	if _, ok := r.rule(t0.Add(2 * time.Second)); ok || r.s.Active() {
		t.Fatal("the stop went on after a refusal")
	}
	if got, want := r.giveUps(t0), map[string]uint64{"signs/request/refused": 1}; !maps.Equal(got, want) {
		t.Errorf("give-ups = %v, want %v", got, want)
	}
	if r.s.priestDue(t0.Add(time.Hour)) {
		t.Error("the stop is due again within its rest")
	}
}

// TestPriestStopSilentDrop holds a choice the server drops in silence: the list is
// re-opened once through a talk and the choice is made again; a second drop ends
// the stop.
func TestPriestStopSilentDrop(t *testing.T) {
	r := stopRig(t, stack(ancientObj, itemAncientAdena, 6000), stack(adenaObj, adenaID, 10000))
	now := t0
	next := func(want botclient.ActionKind) {
		t.Helper()
		a, ok := r.rule(now)
		if !ok || a.Kind() != want {
			t.Fatalf("rule = %v %v, want %v", a.Kind(), ok, want)
		}
	}
	next(botclient.ActBypass)
	r.list(shopPage(priestListID), now)
	now = now.Add(time.Second)
	next(botclient.ActMultiSellChoose)
	now = now.Add(5 * time.Second)
	r.world.Apply(botclient.MyTargetSelected{ObjectID: priestObj}, now)
	next(botclient.ActTalk)
	r.page(validation2a, now)
	next(botclient.ActBypass)
	r.list(shopPage(priestListID), now)
	now = now.Add(time.Second)
	next(botclient.ActMultiSellChoose)
	now = now.Add(5 * time.Second)
	if _, ok := r.rule(now); ok || r.s.Active() {
		t.Fatal("the stop went on after a second silent drop")
	}
}

// TestPriestStopPages holds which pages and which bag start the stop: only a
// greeting linking both multisell 500 and the stone exchange, for a member short of
// CP Potions holding stones or Ancient Adena.
func TestPriestStopPages(t *testing.T) {
	stones, ancient := stack(801, redStone, 3), stack(ancientObj, itemAncientAdena, 600)
	full := stack(804, itemGreaterCPPotion, 10)
	tests := []struct {
		name  string
		html  string
		items []botclient.Item
		link  string // "" when the visit ends with none
	}{
		{"2a with stones", validation2a, []botclient.Item{stones}, priestExchange},
		{"2c with stones", validation2c, []botclient.Item{stones}, priestExchange},
		{"2c with Ancient Adena only", validation2c, []botclient.Item{ancient}, priestShop},
		{"2a with neither", validation2a, []botclient.Item{stack(adenaObj, adenaID, 1000)}, ""},
		{"2a, the stock full", validation2a, []botclient.Item{stones, full}, ""},
		{"a page with no shop link", `<html>The seal validation period is underway. The Revolutionaries of Dusk have vanquished.` + link(priestExchange) + `</html>`, []botclient.Item{stones}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := stopRig(t, tt.items...)
			r.page(tt.html, t0)
			a, ok := r.rule(t0)
			if tt.link == "" {
				if ok {
					t.Fatalf("a link %v on a page that starts no stop", a.Kind())
				}
				return
			}
			if !ok || !bytes.Equal(a.Payload(), bypassOf(tt.link).Payload()) {
				t.Fatalf("rule = %v %v, want the link %q", a.Kind(), ok, tt.link)
			}
		})
	}
	// With the pvp feature off there is no stock to fill, whatever the bag holds.
	r := stopRig(t, stones)
	r.s.d.Pvp = nil
	r.page(validation2a, t0)
	if _, ok := r.rule(t0); ok {
		t.Error("a stop for a bot with no CP stock")
	}
}
