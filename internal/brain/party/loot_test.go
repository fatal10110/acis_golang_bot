package party

import (
	"bytes"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The crafting loot of a workshop's party (#1008, #1020) and the receiver of a demand party (DH6): the
// member's side, the keeper's side and what a failed hand-over keeps aside. The specs of the loot
// (spec_party_loot_test.go) wait for the crafting, workshop and market features on the new brain; these
// are the party's own cases, ported from the present brain's white-box tests.

const (
	wsID       = int32(0x100000c1) // the workshop, the keeper of the party
	lootScroll = int32(1001)       // the recipe's scroll
	lootOre    = int32(1002)       // an ingredient of the recipe
	lootPlate  = int32(1003)       // its product, no other recipe's ingredient
	ssD        = int32(1463)       // Soulshot D, a recipe's ingredient and a shot
	lootAdena  = int32(57)
)

// lootTravel is a travel map whose one recipe takes the ore and Soulshot D and writes the plate.
func lootTravel() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		Recipes: map[int32]datapack.Recipe{1: {
			ID: 1, ScrollID: lootScroll, Materials: []datapack.Ingredient{{ItemID: lootOre, Count: 2}, {ItemID: ssD, Count: 1}},
			Product: datapack.Ingredient{ItemID: lootPlate, Count: 1},
		}},
	}, botclient.SupplyConfig{})
}

// lootRig is the bot as a member of the finders keepers party of the workshop wsID, over the claims
// the workshop's lease is on, with the hunt's recipe on its travel map and a recorder.
type lootRig struct {
	*frig
	claims *botclient.GroundClaims
	logs   *bytes.Buffer
}

func newLootRig(t *testing.T, claims *botclient.GroundClaims, persona func(*botclient.Persona)) *lootRig {
	t.Helper()
	f := newFrig(t, frigOpts{nav: true, travel: lootTravel()})
	r := &lootRig{frig: f, claims: claims, logs: &bytes.Buffer{}}
	f.cfg.Ground = claims
	if persona != nil {
		persona(&f.cfg.Persona)
	}
	f.p.fare.d.Recorder = errand.NewRecorder(f.w, slog.New(slog.NewJSONHandler(r.logs, nil)), botmetrics.NewRegistry().NewBot())
	f.p.Hooks().Trading = true
	f.w.Self.Name = "Mate"
	f.feed(botclient.PartySmallWindowAll{LeaderID: wsID, Loot: lootFindersKeepers, Members: []botclient.PartyMember{
		{ObjectID: wsID, Name: "Wsh", HP: 100, MaxHP: 100, Level: 20},
	}}, t0)
	f.w.Apply(botclient.CharInfo{ObjectID: wsID, Name: "Wsh", Pos: Point{X: home.X + 20, Y: home.Y}, RunSpeed: 100, Running: true}, t0)
	return r
}

// asWorkshop makes the persona a workshop's.
func asWorkshop(p *botclient.Persona) {
	*p = botclient.WorkshopPersona()
	p.Features |= 1 << botclient.FeatureWorkshop
}

// drop puts item on the ground, a drop of a kill at origin.
func (r *lootRig) drop(it botclient.GroundItem) {
	r.w.Apply(botclient.DropItem{DropperID: 0x20000001, Item: it}, t0)
}

// gain adds count of template to the bag.
func (r *lootRig) gain(obj, template, count int32, now time.Time) {
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemAdded, Item: botclient.Item{ObjectID: obj, TemplateID: template, Count: count},
	}}}, now)
}

// TestKeptForKeeper: a member of a workshop's finders keepers party leaves a recipe scroll and an ingredient
// on the ground and picks every other drop up; with no keeper, one that gave the item up, or one dead, out
// of sight or away from the drop, it picks the crafting drop up too.
func TestKeptForKeeper(t *testing.T) {
	scroll := botclient.GroundItem{ObjectID: 0x40000010, TemplateID: lootScroll, Pos: Point{X: home.X + 30, Y: home.Y}, Count: 1}
	ore := botclient.GroundItem{ObjectID: 0x40000011, TemplateID: lootOre, Pos: Point{X: home.X + 40, Y: home.Y}, Count: 3}
	plate := botclient.GroundItem{ObjectID: 0x40000012, TemplateID: lootPlate, Pos: Point{X: home.X + 50, Y: home.Y}, Count: 1}
	tests := []struct {
		name string
		drop botclient.GroundItem
		edit func(r *lootRig)
		want bool
	}{
		{name: "leaves the scroll", drop: scroll, want: true},
		{name: "leaves an ingredient", drop: ore, want: true},
		{name: "takes a product no recipe uses", drop: plate},
		{name: "no keeper", drop: scroll, edit: func(r *lootRig) { r.claims.Unkeep(wsID) }},
		{name: "a by-turn party", drop: scroll, edit: func(r *lootRig) { r.w.Party.Loot = 1 }},
		{name: "the keeper gave it up", drop: scroll, edit: func(r *lootRig) { r.claims.Leave(scroll.ObjectID, at(time.Second)) }},
		{name: "a dead keeper", drop: scroll, edit: func(r *lootRig) { r.w.Objects[wsID].Dead = true }},
		{name: "the keeper out of sight", drop: scroll, edit: func(r *lootRig) { delete(r.w.Objects, wsID) }},
		{name: "the keeper away from the drop", drop: scroll, edit: func(r *lootRig) {
			r.w.Apply(botclient.CharInfo{ObjectID: wsID, Name: "Wsh", Pos: Point{X: home.X + 90000, Y: home.Y}}, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewGroundClaims()
			claims.Keep(wsID, t0)
			r := newLootRig(t, claims, nil)
			r.drop(tt.drop)
			r.p.KeeperTick(t0)
			if tt.edit != nil {
				tt.edit(r)
				r.p.KeeperTick(at(time.Second / 2))
			}
			if got := r.p.KeptForKeeper(tt.drop.ObjectID, at(time.Second)); got != tt.want {
				t.Fatalf("KeptForKeeper = %v, want %v", got, tt.want)
			}
			if r.p.KeeperTakes(tt.drop) {
				t.Fatal("a member keeps crafting items for itself")
			}
		})
	}
}

// TestKeeperTakes: a workshop keeping its party's loot takes every crafting item, and no other.
func TestKeeperTakes(t *testing.T) {
	r := newLootRig(t, botclient.NewGroundClaims(), asWorkshop)
	for it, want := range map[int32]bool{lootScroll: true, lootOre: true, lootPlate: false, 0: false} {
		if got := r.p.KeeperTakes(botclient.GroundItem{TemplateID: it}); got != want {
			t.Errorf("KeeperTakes(%d) = %v, want %v", it, got, want)
		}
	}
	r.p.KeeperTick(t0)
	if !r.claims.Keeper(selfID, t0) {
		t.Fatal("the workshop holds no keeper lease")
	}
	r.w.Party.Loot = 1
	r.p.KeeperTick(at(time.Second))
	if r.claims.Keeper(selfID, at(time.Second)) || r.p.KeeperTakes(botclient.GroundItem{TemplateID: lootScroll}) {
		t.Fatal("the workshop keeps the loot of a by-turn party")
	}
}

// TestCraftHandover: once the party ends, a member asks the workshop to trade, adds the scroll it picked
// up (not the ore it held before the workshop joined), confirms, and the workshop accepts its request,
// takes the scroll and refuses any other item; a settled trade ends the hand-over.
func TestCraftHandover(t *testing.T) {
	claims := botclient.NewGroundClaims()
	claims.Keep(wsID, t0)
	r := newLootRig(t, claims, nil)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000020, TemplateID: lootOre, Count: 5}}}, t0)
	r.p.KeeperTick(t0)
	if r.p.fare.loot.keeper != wsID {
		t.Fatalf("keeper %d, want the workshop", r.p.fare.loot.keeper)
	}
	scrollObj := int32(0x30000021)
	r.gain(scrollObj, lootScroll, 1, at(time.Second))
	r.feed(botclient.PartySmallWindowDeleteAll{}, at(2*time.Second))
	claims.Unkeep(wsID)
	r.p.KeeperTick(at(2 * time.Second))
	if c := &r.p.fare.loot; c.to != wsID || !maps.Equal(c.owed, map[int32]int32{lootScroll: 1}) {
		t.Fatalf("hand-over to %d of %v, want the scroll to the workshop", c.to, c.owed)
	}

	a, ok := r.p.CraftGiveRule(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActTradeRequest || a.Object() != wsID {
		t.Fatalf("CraftGiveRule = %v for %d (%v), want the trade request to the workshop", a.Kind(), a.Object(), ok)
	}
	r.p.TradeSent(wsID, at(2*time.Second))
	if _, ok := r.p.CraftGiveRule(at(3 * time.Second)); !ok {
		t.Fatal("the turn is not held while the request waits")
	}

	rows := []botclient.TradeItem{{ObjectID: 0x30000020, TemplateID: lootOre, Count: 5}, {ObjectID: scrollObj, TemplateID: lootScroll, Count: 1}}
	r.w.Apply(botclient.TradeStart{PartnerID: wsID, Items: rows}, at(3*time.Second))
	a, ok = r.p.TradeStep(at(3 * time.Second))
	if !ok || a.Kind() != botclient.ActTradeAdd || !bytes.Equal(a.Payload(), botwire.EncodeAddTradeItem(scrollObj, 1)) {
		t.Fatalf("the member adds %v % x (%v), want the scroll only", a.Kind(), a.Payload(), ok)
	}
	r.w.Trade.SetAdded(1)
	r.w.Apply(botclient.TradeOwnAdd{Item: rows[1]}, at(4*time.Second))
	if a, _ := r.p.TradeStep(at(4 * time.Second)); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("the member after its add = %v, want a confirm", a.Kind())
	}
	r.p.CraftGiveEvent(botclient.SendTradeDone{Success: true}, at(5*time.Second))
	if r.p.fare.loot.to != 0 || claims.Giving(selfID, at(5*time.Second)) != 0 {
		t.Fatalf("the hand-over is open after the settled trade: to %d", r.p.fare.loot.to)
	}
	if len(r.p.fare.loot.aside) != 0 {
		t.Fatalf("a settled hand-over kept %v aside", r.p.fare.loot.aside)
	}
}

// TestCraftKeeperSide: the workshop accepts the request of the member handing it items, takes crafting
// items only and confirms after the member did; adena is cancelled.
func TestCraftKeeperSide(t *testing.T) {
	claims := botclient.NewGroundClaims()
	r := newLootRig(t, claims, asWorkshop)
	r.p.KeeperTick(t0)
	r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: home.X + 10, Y: home.Y}, RunSpeed: 100, Running: true}, t0)
	if r.p.PartnerTaken(abelID, t0) {
		t.Error("the request of a member with no hand-over is accepted")
	}
	claims.Give(abelID, selfID, []int32{lootScroll}, at(time.Minute))
	if !r.p.PartnerTaken(abelID, t0) {
		t.Fatal("the request of the member handing items over is not accepted")
	}
	scroll := botclient.TradeItem{ObjectID: 0x30000021, TemplateID: lootScroll, Count: 1}
	r.w.Apply(botclient.TradeStart{PartnerID: abelID}, at(time.Second))
	r.w.Apply(botclient.TradeOtherAdd{Item: scroll}, at(time.Second))
	if a, ok := r.p.TradeStep(at(2 * time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("keeper before the member's confirm = %v %v, want a wait", a.Kind(), ok)
	}
	r.w.Apply(botclient.TradePressOtherOk{}, at(2*time.Second))
	if a, _ := r.p.TradeStep(at(3 * time.Second)); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("keeper after the member's confirm = %v, want a confirm", a.Kind())
	}
	r.w.Apply(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 9, TemplateID: lootAdena, Count: 10}}, at(3*time.Second))
	if a, _ := r.p.TradeStep(at(4 * time.Second)); a.Kind() != botclient.ActTradeCancel {
		t.Fatalf("keeper offered adena = %v, want a cancel", a.Kind())
	}
}

// TestCraftOwedSupplies: a member owes its keeper none of its own supplies: Soulshot D is a recipe's
// ingredient and a shot, which a restock adds to while the member is in the party; it hands over only the
// crafting items it gained otherwise.
func TestCraftOwedSupplies(t *testing.T) {
	claims := botclient.NewGroundClaims()
	claims.Keep(wsID, t0)
	r := newLootRig(t, claims, nil)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000030, TemplateID: ssD, Count: 10}}}, t0)
	r.p.KeeperTick(t0)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 0x30000030, TemplateID: ssD, Count: 500},
		{ObjectID: 0x30000021, TemplateID: lootScroll, Count: 1},
	}}, at(time.Second))
	if got, want := r.p.craftOwed(), map[int32]int32{lootScroll: 1}; !maps.Equal(got, want) {
		t.Fatalf("owed %v, want %v", got, want)
	}
}

// TestCraftGiveGiveUp: a hand-over that runs past its wait ends with its give-up and keeps what it still
// owes aside, which no sale takes (CraftAside) until the keep's bounds end it: nothing left to carry, the
// wait, or the posts.
func TestCraftGiveGiveUp(t *testing.T) {
	claims := botclient.NewGroundClaims()
	claims.Keep(wsID, t0)
	r := newLootRig(t, claims, nil)
	r.p.KeeperTick(t0)
	r.gain(0x30000021, lootScroll, 2, at(time.Second))
	r.feed(botclient.PartySmallWindowDeleteAll{}, at(2*time.Second))
	claims.Unkeep(wsID)
	r.p.KeeperTick(at(2 * time.Second))
	if r.p.fare.loot.to != wsID {
		t.Fatal("no hand-over started")
	}
	if _, ok := r.p.CraftGiveRule(at(2*time.Second + craftGiveWait)); ok {
		t.Fatal("a hand-over past its wait holds the turn")
	}
	if got := (&fareRig{frig: r.frig, logs: r.logs}).gaveUps(); len(got) != 1 || got[0] != "craftgive/walk/timeout" {
		t.Fatalf("give-ups %v, want craftgive/walk/timeout", got)
	}
	if !r.p.CraftAside(lootScroll) || r.p.CraftAside(lootOre) {
		t.Fatalf("aside %v, want the scroll kept and nothing else", r.p.fare.loot.aside)
	}

	// Within the bounds the keep stays, and a board hand-over that is live holds it past them.
	r.p.KeeperTick(at(time.Hour))
	if !r.p.CraftAside(lootScroll) {
		t.Fatal("the keep ended within its wait")
	}
	r.p.Hooks().HandLive = func() bool { return true }
	r.p.KeeperTick(at(3 * time.Hour))
	if !r.p.CraftAside(lootScroll) {
		t.Fatal("the keep ended past its wait with a board hand-over live")
	}
	r.p.Hooks().HandLive = nil
	r.p.KeeperTick(at(3 * time.Hour))
	if r.p.CraftAside(lootScroll) {
		t.Fatal("the keep outlasted its wait")
	}
	if got := (&fareRig{frig: r.frig, logs: r.logs}).gaveUps(); len(got) != 2 || got[1] != "crafthandover/post/timeout" {
		t.Fatalf("give-ups %v, want the crafthandover's timeout after the hand-over's", got)
	}
}

// TestCraftSetAside: a failed hand-over toward the same workshop sums the counts and restarts the posts
// and the wait; one toward another workshop releases the earlier keep, whose items go back to the member's
// own policy.
func TestCraftSetAside(t *testing.T) {
	const other int32 = 0x20000003
	r := newLootRig(t, botclient.NewGroundClaims(), nil)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 1, TemplateID: lootOre, Count: 5}, {ObjectID: 2, TemplateID: lootScroll, Count: 2}}}, t0)
	c := &r.p.fare.loot
	r.p.craftSetAside(wsID, map[int32]int32{lootOre: 5, lootScroll: 2}, t0)
	c.posts = 1
	r.p.craftSetAside(wsID, map[int32]int32{lootOre: 1}, at(time.Minute))
	if c.asideTo != wsID || !maps.Equal(c.aside, map[int32]int32{lootOre: 6, lootScroll: 2}) || c.posts != 0 || !c.asideUntil.Equal(at(time.Minute+craftAsideWait)) {
		t.Fatalf("same workshop: aside %v for %d posts %d until %v, want summed, posts and wait restarted", c.aside, c.asideTo, c.posts, c.asideUntil)
	}
	r.p.craftSetAside(other, map[int32]int32{lootScroll: 2}, at(2*time.Minute))
	if c.asideTo != other || !maps.Equal(c.aside, map[int32]int32{lootScroll: 2}) || r.p.CraftAside(lootOre) {
		t.Fatalf("other workshop: aside %v for %d, want only its items", c.aside, c.asideTo)
	}
	r.p.craftSetAside(other, nil, at(3*time.Minute))
	if len(c.aside) != 1 {
		t.Fatal("an empty set-aside changed the keep")
	}
}

// TestPostCraftHandoverGate: the board hand-over of what a member keeps aside is posted where the
// workshop has a listing in the member's town, within the posts and the wait, once.
func TestPostCraftHandoverGate(t *testing.T) {
	listing := func(owner int32) botclient.MarketListing {
		var l botclient.MarketListing
		l.SetOwner(owner)
		return l
	}
	tests := []struct {
		name     string
		listings []botclient.MarketListing
		town     int
		edit     func(c *craftLoot)
		want     bool
	}{
		{name: "listed in its town", listings: []botclient.MarketListing{listing(wsID)}, want: true},
		{name: "no listing", want: false},
		{name: "another workshop's listing", listings: []botclient.MarketListing{listing(abelID)}},
		{name: "listed in another town", listings: []botclient.MarketListing{listing(wsID)}, town: 1},
		{name: "posts spent", listings: []botclient.MarketListing{listing(wsID)}, edit: func(c *craftLoot) { c.posts = craftAsidePosts }},
		{name: "wait past", listings: []botclient.MarketListing{listing(wsID)}, edit: func(c *craftLoot) { c.asideUntil = at(time.Second) }},
		{name: "nothing aside", listings: []botclient.MarketListing{listing(wsID)}, edit: func(c *craftLoot) { c.asideTo = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newLootRig(t, botclient.NewGroundClaims(), nil)
			r.cfg.Market = botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 4, 0)
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 1, TemplateID: lootOre, Count: 5}}}, t0)
			r.p.craftSetAside(wsID, map[int32]int32{lootOre: 5}, t0)
			if tt.edit != nil {
				tt.edit(&r.p.fare.loot)
			}
			posts := r.p.fare.loot.posts
			_, rows, posted := r.p.PostCraftHandover(tt.town, tt.listings, at(time.Minute))
			if posted != tt.want || (len(rows) == 1) != tt.want {
				t.Fatalf("posted %v with rows %v, want %v", posted, rows, tt.want)
			}
			if want := posts + map[bool]int{true: 1}[tt.want]; r.p.fare.loot.posts != want {
				t.Fatalf("posts %d, want %d", r.p.fare.loot.posts, want)
			}
		})
	}
}

// TestCraftHandSteps: the member's side of a crafting hand-over's board trade adds its rows one at a time,
// cancels on any offer of the workshop's and confirms after the workshop did, in range; the workshop's side
// takes no item or count past the claim's rows and confirms once every row is in.
func TestCraftHandSteps(t *testing.T) {
	r := newLootRig(t, botclient.NewGroundClaims(), nil)
	rows := []botwire.BuyRow{{Item: lootOre, Count: 5}}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 1, TemplateID: lootOre, Count: 5}}}, t0)
	r.w.Apply(botclient.TradeStart{PartnerID: wsID, Items: []botclient.TradeItem{{ObjectID: 1, TemplateID: lootOre, Count: 5}}}, t0)
	if a := r.p.CraftHandStep(rows, at(time.Second)); a.Kind() != botclient.ActTradeAdd || !bytes.Equal(a.Payload(), botwire.EncodeAddTradeItem(1, 5)) {
		t.Fatalf("customer step = %v % x, want the add of the ore", a.Kind(), a.Payload())
	}
	r.w.Trade.SetAdded(1)
	r.w.Apply(botclient.TradeOwnAdd{Item: botclient.TradeItem{ObjectID: 1, TemplateID: lootOre, Count: 5}}, at(time.Second))
	if a := r.p.CraftHandStep(rows, at(2*time.Second)); a.Kind() != 0 {
		t.Fatalf("customer before the workshop confirmed = %v, want a wait", a.Kind())
	}
	r.w.Apply(botclient.TradePressOtherOk{}, at(2*time.Second))
	if a := r.p.CraftHandStep(rows, at(3*time.Second)); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("customer after it = %v, want a confirm", a.Kind())
	}
	r.w.Apply(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 7, TemplateID: lootOre, Count: 1}}, at(3*time.Second))
	if a := r.p.CraftHandStep(rows, at(4*time.Second)); a.Kind() != botclient.ActTradeCancel {
		t.Fatalf("customer offered an item = %v, want a cancel", a.Kind())
	}

	w := newLootRig(t, botclient.NewGroundClaims(), asWorkshop)
	w.w.Apply(botclient.TradeStart{PartnerID: wsID}, t0)
	if a := w.p.CraftTakeStep(rows, at(time.Second)); a.Kind() != 0 {
		t.Fatalf("workshop with no row in = %v, want a wait", a.Kind())
	}
	w.w.Apply(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 1, TemplateID: lootOre, Count: 5}}, at(time.Second))
	w.w.Apply(botclient.TradePressOtherOk{}, at(time.Second))
	if a := w.p.CraftTakeStep(rows, at(2*time.Second)); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("workshop with every row in = %v, want a confirm", a.Kind())
	}
	if a := w.p.CraftTakeStep([]botwire.BuyRow{{Item: lootOre, Count: 4}}, at(3*time.Second)); a.Kind() != botclient.ActTradeCancel {
		t.Fatalf("workshop offered a count past the claim = %v, want a cancel", a.Kind())
	}
	if !w.p.TakesCraft(rows) || w.p.TakesCraft([]botwire.BuyRow{{Item: lootPlate, Count: 1}}) {
		t.Error("the workshop takes crafting items only")
	}
}

// TestCraftAsideStandsAndDone: a crafting hand-over stands while it names the workshop the items are kept
// for and the member carries every row; the board's handing takes its rows off the keep and ends it once
// nothing is left.
func TestCraftAsideStandsAndDone(t *testing.T) {
	r := newLootRig(t, botclient.NewGroundClaims(), nil)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 1, TemplateID: lootOre, Count: 5}}}, t0)
	var e botclient.MarketHandover
	rows := []botwire.BuyRow{{Item: lootOre, Count: 5}}
	if r.p.CraftAsideStands(e, rows) {
		t.Fatal("a hand-over stands with nothing kept aside")
	}
	r.p.craftSetAside(wsID, map[int32]int32{lootOre: 5}, t0)
	if r.p.CraftAsideStands(e, rows) {
		t.Fatal("a hand-over that names no crafter stands")
	}
	// A hand-over of the board that names the workshop stands while every row is carried, and no longer
	// once one is not.
	r.cfg.Market = botclient.NewStoreRegistry([]Point{{}}, nil, 4, 0)
	r.cfg.Market.PostCraftHandover(selfID, wsID, 0, rows, t0)
	view, _ := r.cfg.Market.Snapshot(0, t0)
	if len(view.Handovers()) != 1 {
		t.Fatalf("%d hand-overs on the board, want 1", len(view.Handovers()))
	}
	posted := view.Handovers()[0]
	if !r.p.CraftAsideStands(posted, rows) {
		t.Error("a hand-over naming the workshop does not stand with every row carried")
	}
	if r.p.CraftAsideStands(posted, []botwire.BuyRow{{Item: lootOre, Count: 6}}) {
		t.Error("a hand-over stands with a row no longer carried")
	}
	r.p.craftSetAside(abelID, map[int32]int32{lootOre: 5}, t0)
	if r.p.CraftAsideStands(posted, rows) {
		t.Error("a hand-over of another workshop stands")
	}
	r.p.craftSetAside(wsID, map[int32]int32{lootOre: 5}, t0)
	r.p.CraftAsideDone([]botwire.BuyRow{{Item: lootOre, Count: 2}})
	if got := r.p.fare.loot.aside[lootOre]; got != 3 {
		t.Fatalf("aside %d after handing 2, want 3", got)
	}
	r.p.CraftAsideDone([]botwire.BuyRow{{Item: lootOre, Count: 3}})
	if r.p.fare.loot.asideTo != 0 || r.p.CraftAside(lootOre) {
		t.Fatalf("the keep outlasted its last row: %+v", r.p.fare.loot.aside)
	}
}

// TestRequeueKept: an item set aside for the keeper that the member no longer leaves is queued again
// (with whether it was an own drop), one gone from the ground is forgotten, one still left stays.
func TestRequeueKept(t *testing.T) {
	claims := botclient.NewGroundClaims()
	claims.Keep(wsID, t0)
	r := newLootRig(t, claims, nil)
	scroll := botclient.GroundItem{ObjectID: 0x40000010, TemplateID: lootScroll, Pos: Point{X: home.X + 30, Y: home.Y}, Count: 1}
	r.drop(scroll)
	r.p.KeeperTick(t0)
	r.p.KeepForKeeper(scroll.ObjectID, true)
	r.p.KeepForKeeper(0x40000099, false)
	r.p.RequeueKept(at(time.Second))
	if _, ok := r.p.fare.loot.kept[scroll.ObjectID]; !ok {
		t.Fatal("an item the keeper still takes is no longer set aside")
	}
	if _, ok := r.p.fare.loot.kept[0x40000099]; ok {
		t.Fatal("an item gone from the ground is still set aside")
	}
	r.claims.Leave(scroll.ObjectID, at(2*time.Second))
	r.p.RequeueKept(at(2 * time.Second))
	if len(r.p.fare.loot.kept) != 0 {
		t.Fatalf("an item the keeper gave up is still set aside: %v", r.p.fare.loot.kept)
	}
}

// TestKeeperFits: a workshop keeper's item the bot cannot carry (no room, or past the load band) is given up for
// the party (GroundClaims.Leave) and answered false; one it can carry, and every item that is no keeper's,
// answer true.
func TestKeeperFits(t *testing.T) {
	ore := botclient.GroundItem{ObjectID: 0x40000011, TemplateID: lootOre, Pos: Point{X: home.X + 40, Y: home.Y}, Count: 3}
	plate := botclient.GroundItem{ObjectID: 0x40000012, TemplateID: lootPlate, Pos: Point{X: home.X + 50, Y: home.Y}, Count: 1}
	tests := []struct {
		name  string
		drop  botclient.GroundItem
		room  bool
		want  bool
		after bool // the item is left to the party afterwards
	}{
		{name: "room for a keeper's item", drop: ore, room: true, want: true},
		{name: "no room for a keeper's item", drop: ore, want: false, after: true},
		{name: "an item no keeper keeps needs no room", drop: plate, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewGroundClaims()
			r := newLootRig(t, claims, asWorkshop)
			r.p.KeeperTick(t0)
			if tt.room {
				r.p.fare.d.Loot = loot.New(loot.Deps{
					World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Log: slog.New(slog.NewJSONHandler(r.logs, nil)), Walker: r.wk, Stand: r.stand,
				})
			}
			r.drop(tt.drop)
			if got := r.p.KeeperFits(tt.drop.ObjectID, at(time.Second)); got != tt.want {
				t.Fatalf("KeeperFits = %v, want %v", got, tt.want)
			}
			if got := claims.Left(tt.drop.ObjectID, at(time.Second)); got != tt.after {
				t.Fatalf("left for the party = %v, want %v", got, tt.after)
			}
		})
	}
	if !newLootRig(t, botclient.NewGroundClaims(), nil).p.KeeperFits(0x4fffffff, t0) {
		t.Error("an item off the ground is not answered true")
	}
}
