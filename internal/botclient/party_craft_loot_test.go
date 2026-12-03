package botclient

import (
	"bytes"
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The crafting loot fixture's ground items (#1008): the hunt recipe's
// scroll, its ore (an ingredient) and its product, Full Plate Armor, which
// no recipe takes.
var (
	scrollOnGround = GroundItem{ObjectID: 0x40000010, TemplateID: huntPlateScroll, Pos: Point{X: 900}, Count: 1}
	oreOnGround    = GroundItem{ObjectID: 0x40000011, TemplateID: wsOre, Pos: Point{X: 920}, Stackable: true, Count: 3}
	plateOnGround  = GroundItem{ObjectID: 0x40000012, TemplateID: huntPlate, Pos: Point{X: 940}, Count: 1}
)

// craftLootPair is a workshop (object id pcID) and a bot mate (selfID) of
// one finders keepers party, the workshop leading it, sharing claims, the
// hunt recipes on their travel maps.
func craftLootPair(t *testing.T) (ws, mate *Brain) {
	t.Helper()
	claims := NewGroundClaims()
	ws, _ = newTestBrain(t, lootPersona())
	ws.persona.Workshop = wsPolicy(time.Hour, time.Hour)
	ws.world.Self.ObjectID = pcID
	ws.world.Party = Party{LeaderID: pcID, Loot: partyLootFindersKeepers, Members: map[int32]*PartyMate{selfID: {}}}
	mate, _ = newTestBrain(t, lootPersona())
	lootParty(partyLootFindersKeepers)(mate)
	for _, b := range []*Brain{ws, mate} {
		b.cfg.Ground = claims
		b.cfg.Travel = &TravelMap{recipes: huntRecipes}
	}
	return ws, mate
}

// selfKill is bot mate selfID's swing at npcID, its death and its drop of
// items, as the workshop sees them.
func selfKill(items ...GroundItem) []timed {
	evs := []timed{{0, Attack{AttackerID: selfID, Hits: []AttackHit{{TargetID: npcID, Damage: 30}}}}, {0, Die{ObjectID: npcID}}}
	for _, it := range items {
		evs = append(evs, timed{0, DropItem{DropperID: npcID, Item: it}})
	}
	return evs
}

// TestCraftLootMember checks a bot mate of a workshop's finders keepers
// party (#1008): it leaves a recipe scroll and a recipe ingredient on the
// ground and picks up every other drop as before, a recipe's product
// among them; with no workshop keeping, one that gave the item up, or one
// dead, out of sight or away from the drop, it picks the crafting drop up
// too.
func TestCraftLootMember(t *testing.T) {
	click := func(it GroundItem) []byte { return botwire.EncodeAction(it.ObjectID, Point{}) }
	tests := []struct {
		name  string
		drops []GroundItem
		edit  func(ws, mate *Brain)
		seen  func(mate *Brain) // after the kill, which places the workshop
		want  []byte            // nil: no pickup
	}{
		{name: "leaves the scroll, takes the adena", drops: []GroundItem{scrollOnGround, adenaOnGround}, want: click(adenaOnGround)},
		{name: "leaves an ingredient", drops: []GroundItem{oreOnGround}},
		{name: "takes a product no recipe uses", drops: []GroundItem{plateOnGround}, want: click(plateOnGround)},
		{name: "no workshop keeps: takes the scroll", drops: []GroundItem{scrollOnGround}, edit: func(ws, _ *Brain) {
			ws.persona.Workshop = WorkshopPolicy{}
		}, want: click(scrollOnGround)},
		{name: "a by-turn party: takes the scroll", drops: []GroundItem{scrollOnGround}, edit: func(ws, mate *Brain) {
			ws.world.Party.Loot, mate.world.Party.Loot = lootByTurn, lootByTurn
		}, want: click(scrollOnGround)},
		{name: "the workshop gave it up: takes the scroll", drops: []GroundItem{scrollOnGround}, edit: func(ws, _ *Brain) {
			ws.cfg.Ground.leave(scrollOnGround.ObjectID, at(time.Second))
		}, want: click(scrollOnGround)},
		{name: "a dead workshop: takes the scroll", drops: []GroundItem{scrollOnGround}, seen: func(mate *Brain) {
			mate.world.Objects[pcID].Dead = true
		}, want: click(scrollOnGround)},
		{name: "the workshop out of sight: takes the scroll", drops: []GroundItem{scrollOnGround}, seen: func(mate *Brain) {
			delete(mate.world.Objects, pcID)
		}, want: click(scrollOnGround)},
		{name: "the workshop away from the drop: takes the scroll", drops: []GroundItem{scrollOnGround}, seen: func(mate *Brain) {
			mate.world.Objects[pcID].move = motion{from: Point{X: 5000}, to: Point{X: 5000}}
		}, want: click(scrollOnGround)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws, mate := craftLootPair(t)
			if tt.edit != nil {
				tt.edit(ws, mate)
			}
			ws.keeperTick(t0)
			handleAll(t, mate, mateKill(tt.drops...))
			if tt.seen != nil {
				tt.seen(mate)
			}
			rule, a := mate.decide(at(time.Second))
			switch {
			case tt.want == nil && rule == "loot":
				t.Fatalf("decide = loot % x, want no pickup", a.payload)
			case tt.want != nil && (rule != "loot" || !bytes.Equal(a.payload, tt.want)):
				t.Fatalf("decide = %q % x, want loot % x", rule, a.payload, tt.want)
			}
		})
	}
}

// TestCraftLootWorkshop checks the workshop's side (#1008): it picks up the
// crafting drop of its mate's kill; one that would take it past the
// half-speed band it gives up, and its mate, which left it, picks it up.
func TestCraftLootWorkshop(t *testing.T) {
	ws, mate := craftLootPair(t)
	ws.keeperTick(t0)
	handleAll(t, ws, selfKill(scrollOnGround))
	handleAll(t, mate, mateKill(scrollOnGround))
	if a, ok := ws.ruleLoot(at(time.Second)); !ok || a.kind != actPickup || a.object != scrollOnGround.ObjectID {
		t.Fatalf("workshop ruleLoot = %+v %v, want the scroll's pickup", a, ok)
	}
	if rule, _ := mate.decide(at(time.Second)); rule == "loot" {
		t.Fatal("the mate loots the scroll the workshop is after")
	}

	ws, mate = craftLootPair(t)
	ws.cfg.Travel.weights = map[int32]int32{huntPlateScroll: 100}
	ws.world.Self.Load, ws.world.Self.MaxLoad = 600, 1000
	ws.keeperTick(t0)
	handleAll(t, ws, selfKill(scrollOnGround))
	handleAll(t, mate, mateKill(scrollOnGround))
	if rule, _ := mate.decide(at(time.Second)); rule == "loot" {
		t.Fatal("the mate loots the scroll before the workshop gave it up")
	}
	if a, ok := ws.ruleLoot(at(2 * time.Second)); ok && a.kind == actPickup {
		t.Fatalf("workshop at 70 %% after the pickup clicks %+v", a)
	}
	if !ws.cfg.Ground.left(scrollOnGround.ObjectID, at(2*time.Second)) {
		t.Fatal("the workshop did not give the scroll up")
	}
	if rule, a := mate.decide(at(3 * time.Second)); rule != "loot" || a.object != scrollOnGround.ObjectID {
		t.Fatalf("mate decide = %q %+v, want the scroll's pickup", rule, a)
	}
}

// TestCraftLootHandover checks the hand-over of the crafting items a
// member gained in its workshop's party (#1008): once the party ends it
// asks the workshop to trade, adds the scroll it picked up (not the ore it
// held before the workshop joined), confirms, and the workshop accepts its
// request, takes the scroll, confirms after it and refuses any other item.
func TestCraftLootHandover(t *testing.T) {
	ws, mate := craftLootPair(t)
	ws.keeperTick(t0)
	mate.world.Apply(ItemList{Items: []Item{{ObjectID: 0x30000020, TemplateID: wsOre, Count: 5}}}, t0)
	mate.keeperTick(t0)
	if mate.ploot.keeper != pcID {
		t.Fatalf("keeper %d, want the workshop", mate.ploot.keeper)
	}
	scroll := Item{ObjectID: 0x30000021, TemplateID: huntPlateScroll, Count: 1}
	mate.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: scroll}}}, at(time.Second))
	mate.world.Party = Party{}
	mate.world.Objects[pcID] = &Object{Kind: KindPlayer}
	ws.world.Objects[selfID] = &Object{Kind: KindPlayer}

	rule, a := mate.decide(at(2 * time.Second))
	if rule != "craftgive" || !bytes.Equal(a.payload, botwire.EncodeTradeRequest(pcID)) {
		t.Fatalf("decide = %q % x, want craftgive's trade request", rule, a.payload)
	}
	mate.tradeSent(a, at(2*time.Second))

	handleAt(t, ws, at(2*time.Second), SendTradeRequest{SenderID: selfID})
	if a, ok := ws.ruleTrade(at(2 * time.Second)); !ok || !bytes.Equal(a.payload, answerTradeAction(true, selfID).payload) {
		t.Fatalf("workshop answer %+v %v, want an accept", a, ok)
	}

	rows := []TradeItem{{ObjectID: 0x30000020, TemplateID: wsOre, Count: 5}, {ObjectID: scroll.ObjectID, TemplateID: huntPlateScroll, Count: 1}}
	handleAt(t, mate, at(3*time.Second), TradeStart{PartnerID: pcID, Items: rows})
	a, _ = mate.ruleTrade(at(3 * time.Second))
	if !bytes.Equal(a.payload, botwire.EncodeAddTradeItem(scroll.ObjectID, 1)) {
		t.Fatalf("mate adds % x, want the scroll only", a.payload)
	}
	mate.tradeSent(a, at(3*time.Second))
	handleAt(t, mate, at(4*time.Second), TradeOwnAdd{Item: rows[1]})
	if a, _ := mate.ruleTrade(at(4 * time.Second)); a.kind != actTradeConfirm {
		t.Fatalf("mate after its add: %+v, want a confirm", a)
	}

	handleAt(t, ws, at(3*time.Second), TradeStart{PartnerID: selfID})
	handleAt(t, ws, at(4*time.Second), TradeOtherAdd{Item: rows[1]}, TradePressOtherOk{})
	if a, _ := ws.ruleTrade(at(4 * time.Second)); a.kind != actTradeConfirm {
		t.Fatalf("workshop after the mate's confirm: %+v, want a confirm", a)
	}

	handleAt(t, mate, at(5*time.Second), TradePressOwnOk{}, TradePressOtherOk{}, SendTradeDone{Success: true})
	if mate.ploot.to != 0 || mate.cfg.Ground.giving(selfID, at(5*time.Second)) != 0 {
		t.Fatalf("hand-over still open after the trade: to %d", mate.ploot.to)
	}

	other, _ := craftLootPair(t)
	other.cfg.Ground.give(selfID, pcID, nil, at(time.Minute))
	other.world.Objects[selfID] = &Object{Kind: KindPlayer}
	handleAt(t, other, at(time.Second), TradeStart{PartnerID: selfID})
	handleAt(t, other, at(2*time.Second), TradeOtherAdd{Item: TradeItem{ObjectID: 9, TemplateID: adenaID, Count: 10}}, TradePressOtherOk{})
	if a, _ := other.ruleTrade(at(2 * time.Second)); a.kind != actTradeCancel {
		t.Fatalf("workshop offered adena: %+v, want a cancel", a)
	}
}

// TestCraftOwedSupplies checks that a member owes its workshop none of its
// own supplies (#1008 review): recipes.xml takes Soulshot D
// (mk_comp_soulshot_d) and the like as ingredients, and a member that
// restocks them while in the party holds more than when it met the
// workshop, yet hands over only the crafting items it gained otherwise.
func TestCraftOwedSupplies(t *testing.T) {
	const ssD = 1463
	tests := []struct {
		name string
		item int32
		edit func(mate *Brain)
	}{
		{name: "Soulshot D, a shot", item: ssD},
		{name: "the ore, an Extra supply", item: wsOre, edit: func(mate *Brain) {
			mate.persona.Supply.Extra = func(*World) map[int32]int32 { return map[int32]int32{wsOre: 50} }
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws, mate := craftLootPair(t)
			if tt.edit != nil {
				tt.edit(mate)
			}
			mate.craftItem(0)
			mate.ploot.items[ssD] = true
			ws.keeperTick(t0)
			mate.world.Apply(ItemList{Items: []Item{{ObjectID: 0x30000030, TemplateID: tt.item, Count: 10}}}, t0)
			mate.keeperTick(t0)
			if mate.ploot.keeper != pcID {
				t.Fatalf("keeper %d, want the workshop", mate.ploot.keeper)
			}
			mate.world.Apply(ItemList{Items: []Item{
				{ObjectID: 0x30000030, TemplateID: tt.item, Count: 500},
				{ObjectID: 0x30000021, TemplateID: huntPlateScroll, Count: 1},
			}}, at(time.Second))
			if got, want := mate.craftOwed(), map[int32]int32{huntPlateScroll: 1}; !maps.Equal(got, want) {
				t.Fatalf("owed %v, want %v", got, want)
			}
		})
	}
}
