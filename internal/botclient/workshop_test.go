package botclient

import (
	"bytes"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The workshop fixture's templates: a sword made of two ore (its recipe in
// the book), a helm made of three gems (its recipe in the book), a shield
// whose recipe is level 5 (out of reach of Create Item 1, its scroll not
// registrable), and a stone no recipe uses.
const (
	wsSword, wsHelm, wsShield                   int32 = 9101, 9102, 9103
	wsOre, wsGem, wsStone                       int32 = 9111, 9112, 9113
	wsSwordRcp, wsHelmRcp, wsShieldRcp          int32 = 9121, 9122, 9123
	wsSwordScroll, wsHelmScroll, wsShieldScroll int32 = 9131, 9132, 9133
)

// wsRecipes are the workshop fixture's recipes.
var wsRecipes = map[int32]datapack.Recipe{
	wsSwordRcp: {
		ID: wsSwordRcp, ScrollID: wsSwordScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: wsSword, Count: 1},
	},
	wsHelmRcp: {
		ID: wsHelmRcp, ScrollID: wsHelmScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsGem, Count: 3}}, Product: datapack.Ingredient{ItemID: wsHelm, Count: 1},
	},
	wsShieldRcp: {
		ID: wsShieldRcp, ScrollID: wsShieldScroll, Level: 5, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 9}}, Product: datapack.Ingredient{ItemID: wsShield, Count: 1},
	},
}

// wsPolicy is a workshop policy whose spells are fixed.
func wsPolicy(hunt, town time.Duration) WorkshopPolicy {
	return WorkshopPolicy{HuntMin: hunt, HuntMax: hunt, TownMin: town, TownMax: town, Reach: 8000}
}

// newWorkshopBrain is newTripBrain playing the workshop: Create Item 1, the
// sword and helm recipes in its book, the fixture's recipes and gear on its
// travel map, its keep hook wired.
func newWorkshopBrain(t *testing.T, hunt, town time.Duration, items ...Item) *Brain {
	t.Helper()
	b := newTripBrain(t, items...)
	b.persona.Workshop = wsPolicy(hunt, town)
	m := b.cfg.Travel
	m.recipes, m.craftItems = wsRecipes, indexCraftItems(wsRecipes)
	m.gear = map[int32]gearItem{wsSword: {}, wsHelm: {}, wsShield: {}}
	m.prices = map[int32]int32{wsSword: 5000, wsHelm: 3000, wsShield: 9000, wsOre: 10, wsGem: 20, wsStone: 5}
	// A private keeper in town (the trip fixture's, at X 4000) serves the
	// town spell's requests.
	m.keepers, m.spawns = map[int32]bool{keeperNPC: true}, map[int32][]Point{keeperNPC: {{X: 4300}}}
	b.world.Recipes = RecipeBook{Dwarven: []int32{wsSwordRcp, wsHelmRcp}, DwarvenKnown: true, CommonKnown: true}
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 1}
	b.wireWorkshop()
	return b
}

// TestWorkshopPersona: the workshop is a Dwarven crafter on the crafter
// line with valuables off, its spells at the D57 defaults, and declines
// every clan invitation.
func TestWorkshopPersona(t *testing.T) {
	p := WorkshopPersona()
	w := p.Workshop
	if p.Role != RoleCrafter || p.JoinClan != nil || p.Valuables.Enabled || p.Crafter.CheckEvery != 0 {
		t.Fatalf("persona role %d join %v valuables %v crafter %+v: want a clanless Crafter, valuables and clan cycle off", p.Role, p.JoinClan != nil, p.Valuables.Enabled, p.Crafter)
	}
	if w.HuntMin != 30*time.Minute || w.HuntMax != 60*time.Minute || w.TownMin != 20*time.Minute || w.TownMax != 40*time.Minute || w.Reach <= 0 {
		t.Fatalf("Workshop = %+v, want hunting 30-60 min, town 20-40 min", w)
	}
	if p.ClassChange.Builds[DwarvenFighter.ID] != classArtisan || !slices.Equal(p.LearnSkills[classArtisan], []int32{skillCreateItem}) {
		t.Fatalf("class change %v skills %v, want the crafter line", p.ClassChange.Builds, p.LearnSkills)
	}
	for _, inClan := range []bool{false, true} {
		b, _ := newTestBrain(t, NewAuthority(AuthorityConfig{Commanders: []int32{gmID}}).Hooks(WorkshopPersona()))
		b.persona.IdleChance = 0
		b.world.Apply(CharInfo{ObjectID: pcID, Name: "player"}, t0)
		if inClan {
			b.world.Apply(JoinPledge{ClanID: otherClan}, t0)
		}
		evs := []Event{SystemMessage{ID: msgInvitedToClan, Text: [2]string{"player", "Crafters"}}, AskJoinPledge{RequesterID: pcID, Clan: "Crafters"}}
		if err := b.handle(evs, at(100*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if _, a := b.decide(at(time.Second)); a.kind != actAnswerClan || !bytes.Equal(a.payload, botwire.EncodeRequestAnswerJoinPledge(false)) {
			t.Fatalf("in clan %v: answer %d % x, want a decline", inClan, a.kind, a.payload)
		}
	}
}

// TestWorkshopValuablesOff: the workshop's valuables policy classifies no
// item, where the merchant's finds the same rare graded blade valuable.
func TestWorkshopValuablesOff(t *testing.T) {
	b := newMeterBrain(t, classHumanFight)
	m := b.cfg.Travel
	m.prices = map[int32]int32{dBlade: 250000}
	m.supply = map[int32]itemSupply{dBlade: {perHour: 1}}
	for _, tt := range []struct {
		name   string
		policy ValuablePolicy
		want   bool
	}{
		{"merchant", DefaultValuablePolicy(), true},
		{"workshop", WorkshopPersona().Valuables, false},
	} {
		b.persona.Valuables = tt.policy
		if got := b.valuableTemplate(dBlade, 0); got != tt.want {
			t.Fatalf("%s: valuable = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestWorkshopRotation walks a workshop through one rotation: the hunting
// spell over at its spot sends it home on a supply trip with the workshop
// cause; landed in town, the town spell queues the look, then the stock
// request, which runs and ends; the spell over, the hunting spell starts and
// the bot walks back to a spot (the return leg).
func TestWorkshopRotation(t *testing.T) {
	const hunt, townSpell = 30 * time.Minute, 20 * time.Minute
	b := newWorkshopBrain(t, hunt, townSpell, soeStack(2))
	start := at(time.Second)

	b.ruleSpot(start)
	if b.ws.town || b.ws.until != start.Add(hunt) {
		t.Fatalf("first decision at the spot: cycle %+v, want the hunting spell until %v", b.ws, start.Add(hunt))
	}
	b.spot.arrived = true
	if c := b.supplyDue(start.Add(hunt - time.Second)); c != causeNone {
		t.Fatalf("before the spell's end: cause %d, want none", c)
	}
	b.supplyTrip.checkAt = time.Time{}
	over := start.Add(hunt)
	if c := b.supplyDue(over); c != causeWorkshop {
		t.Fatalf("hunting spell over at the spot: cause %d, want causeWorkshop", c)
	}
	b.supplyTrip.checkAt = time.Time{}
	if rule, a := decideSend(t, b, over); rule != "supply" || a.kind != actUseItem || a.item != scrollOfEscape {
		t.Fatalf("decide = rule %q action %d, want supply reading the scroll", rule, a.kind)
	}
	if b.supplyTrip.cause != causeWorkshop || b.spot.held {
		t.Fatalf("trip cause %d, spot held %v: want the workshop cause with the spot released", b.supplyTrip.cause, b.spot.held)
	}
	b.world.Apply(MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2013, HitTime: 20 * time.Second}, over.Add(300*time.Millisecond))
	land := over.Add(21 * time.Second)
	b.world.Objects = map[int32]*Object{}
	if err := b.handle([]Event{TeleportToLocation{ObjectID: selfID, Pos: town}}, land); err != nil {
		t.Fatal(err)
	}
	b.prep = townPrep{}

	spell := land.Add(time.Second)
	if _, ok := b.ruleWorkshop(spell); ok {
		t.Fatal("ruleWorkshop held the turn, want the queue to run its requests")
	}
	if !b.ws.town || b.ws.until != spell.Add(townSpell) || b.ws.step != wsLook {
		t.Fatalf("landed in town: cycle %+v, want the town spell's look until %v", b.ws, spell.Add(townSpell))
	}
	look := WarehouseRequest{Look: true, Private: true, Anchor: town, Reach: 8000}
	if got := b.wh.queue[sourceWorkshop]; !equalRequest(got, look) {
		t.Fatalf("queued %+v, want the look %+v", got, look)
	}
	if _, ok := b.ruleSpot(spell); ok || b.spot.held {
		t.Fatalf("town spell: ruleSpot %v, spot held %v, want no spot", ok, b.spot.held)
	}
	if b.planHop(spell) {
		t.Fatal("hop planned in the town spell")
	}

	b.wh.queue.take()
	b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 5}}}
	b.ruleWorkshop(spell.Add(time.Minute))
	stock := WarehouseRequest{Withdraw: []WarehouseRow{{TemplateID: wsOre, Count: 2}}, Private: true, Anchor: town, Reach: 8000}
	if got := b.wh.queue[sourceWorkshop]; b.ws.step != wsStock || !equalRequest(got, stock) {
		t.Fatalf("looked: step %d queued %+v, want the stock request %+v", b.ws.step, got, stock)
	}
	req, src, _ := b.wh.queue.take()
	b.wh.req, b.wh.from, b.wh.running = req, src, true
	b.ruleWorkshop(spell.Add(2 * time.Minute))
	if b.ws.step != wsStock {
		t.Fatalf("stock request running: step %d, want it awaited", b.ws.step)
	}
	b.wh.running = false
	b.ruleWorkshop(spell.Add(3 * time.Minute))
	if b.ws.step != wsSessions || !b.wh.queue[sourceWorkshop].empty() {
		t.Fatalf("stock request ended: step %d queued %+v, want the sessions step", b.ws.step, b.wh.queue[sourceWorkshop])
	}

	back := spell.Add(townSpell)
	a, ok := b.ruleSpot(back)
	if b.ws.town || b.ws.until != back.Add(hunt) || !b.spot.held {
		t.Fatalf("town spell over: cycle %+v, spot held %v, want the hunting spell with a spot", b.ws, b.spot.held)
	}
	if !ok || a.kind != actMove || !a.walk || b.walk.dest != b.spot.at {
		t.Fatalf("return leg: ruleSpot %v action %d walk %v to %+v, want a walk to the spot %+v", ok, a.kind, a.walk, b.walk.dest, b.spot.at)
	}
}

// equalRequest compares two warehouse requests.
func equalRequest(a, b WarehouseRequest) bool {
	return a.Look == b.Look && a.Private == b.Private && a.Anchor == b.Anchor && a.Reach == b.Reach &&
		slices.Equal(a.Withdraw, b.Withdraw) && slices.Equal(a.Deposit, b.Deposit)
}

// TestWorkshopNoHop: a workshop plans no gatekeeper hop and takes no town
// rotation, even with a town policy that hops; the same brain without its
// workshop policy hops.
func TestWorkshopNoHop(t *testing.T) {
	now := at(time.Hour)
	for _, tt := range []struct {
		name     string
		workshop bool
		want     bool
	}{{"town bot", false, true}, {"workshop", true, false}} {
		t.Run(tt.name, func(t *testing.T) {
			b := newTownBrain(t, 5000)
			b.persona.Town.StayMin, b.persona.Town.StayMax = 10*time.Minute, 10*time.Minute
			// A spot of its level by the hop's town (hopFarms).
			b.world.Self.Level = 5
			b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("by the hop", 95000, 0, 4, 6, 9)}, 1)
			if tt.workshop {
				b.persona.Workshop = wsPolicy(30*time.Minute, 20*time.Minute)
			}
			b.trip.hopAt = now
			if got := b.planHop(now.Add(time.Second)); got != tt.want {
				t.Fatalf("planHop = %v, want %v", got, tt.want)
			}
			if b.rotates() == tt.workshop {
				t.Fatalf("rotates = %v, want %v", b.rotates(), !tt.workshop)
			}
		})
	}
}

// TestWorkshopHolds: the keep hook keeps a target's material, every recipe
// scroll (one it cannot register too: stock to sell), a target's product
// and Crystal D and C no target takes (products to list, never junk), and
// releases a material no target needs.
func TestWorkshopHolds(t *testing.T) {
	b := newWorkshopBrain(t, time.Hour, time.Hour)
	for _, tt := range []struct {
		name string
		item int32
		want bool
	}{
		{"target material", wsOre, true},
		{"unregistrable scroll", wsShieldScroll, true},
		{"target product", wsSword, true},
		{"Crystal C no target takes", crystalC, true},
		{"Crystal D no target takes", crystalD, true},
		{"material of a recipe not in the book", wsStone, false},
	} {
		if got := b.hold(Item{ObjectID: 1, TemplateID: tt.item, Count: 1}).Keep; got != tt.want {
			t.Errorf("%s: keep = %v, want %v", tt.name, got, tt.want)
		}
	}
	if k := b.workshopKeep(); k.materials[crystalC] {
		t.Fatal("fixture: a target's chain takes Crystal C, want none")
	}
	crystals := Item{ObjectID: 2, TemplateID: crystalC, Count: 10}
	b.world.Apply(ItemList{Items: []Item{crystals}}, t0)
	if !b.keepsItem(crystals) {
		t.Error("keepsItem(Crystal C) = false, want kept")
	}
	if _, ok := b.junk()[crystals.ObjectID]; ok {
		t.Error("Crystal C is junk, want it kept for the sell store")
	}
	b.world.Recipes.Dwarven = []int32{wsHelmRcp}
	if b.hold(Item{ObjectID: 1, TemplateID: wsOre, Count: 1}).Keep {
		t.Error("ore kept with the sword recipe gone from the book, want it released")
	}
}

// TestWorkshopStock checks the town spell's stock request: withdraw what
// the best covered chains take, keep one unit of every base material
// carried, deposit the rest of the keep hook's materials.
func TestWorkshopStock(t *testing.T) {
	tests := []struct {
		name         string
		carried      []Item
		stored       []WarehouseItem
		wantWithdraw []WarehouseRow
		wantDeposit  []WarehouseRow
	}{
		{
			name:         "chain covered by the warehouse",
			stored:       []WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 5}},
			wantWithdraw: []WarehouseRow{{TemplateID: wsOre, Count: 2}},
		},
		{
			name:         "chain short: one unit to list",
			stored:       []WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 1}, {ObjectID: 701, TemplateID: wsGem, Count: 2}},
			wantWithdraw: []WarehouseRow{{TemplateID: wsOre, Count: 1}, {TemplateID: wsGem, Count: 1}},
		},
		{
			name:        "carried past the chain's take",
			carried:     []Item{{ObjectID: 200, TemplateID: wsOre, Count: 7}},
			wantDeposit: []WarehouseRow{{TemplateID: wsOre, Count: 5}},
		},
		{
			name:        "short chain's material: one unit kept",
			carried:     []Item{{ObjectID: 201, TemplateID: wsGem, Count: 2}, {ObjectID: 202, TemplateID: wsStone, Count: 4}, {ObjectID: 203, TemplateID: wsShieldScroll, Count: 1}},
			wantDeposit: []WarehouseRow{{TemplateID: wsGem, Count: 1}},
		},
		{name: "nothing to stock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newWorkshopBrain(t, time.Hour, time.Hour, tt.carried...)
			b.wh.private = WarehouseStatus{Known: true, Contents: tt.stored}
			got := b.workshopStock()
			if !slices.Equal(got.Withdraw, tt.wantWithdraw) || !slices.Equal(got.Deposit, tt.wantDeposit) {
				t.Fatalf("stock = withdraw %v deposit %v, want withdraw %v deposit %v", got.Withdraw, got.Deposit, tt.wantWithdraw, tt.wantDeposit)
			}
		})
	}
}

// TestWorkshopStockShared: two picked crafts never count the same
// material. Three learned crafts take 2 ore each and the warehouse holds 2:
// the first takes them, the next two are short, and the helm (3 gem) is the
// spell's second craft, its gems withdrawn in full.
func TestWorkshopStockShared(t *testing.T) {
	const (
		axe, bow           int32 = 9104, 9105
		axeRcp, bowRcp     int32 = 9124, 9125
		axeScroll, bowScrl int32 = 9134, 9135
	)
	recipes := maps.Clone(wsRecipes)
	recipes[axeRcp] = datapack.Recipe{
		ID: axeRcp, ScrollID: axeScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: axe, Count: 1},
	}
	recipes[bowRcp] = datapack.Recipe{
		ID: bowRcp, ScrollID: bowScrl, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: bow, Count: 1},
	}
	b := newWorkshopBrain(t, time.Hour, time.Hour)
	m := b.cfg.Travel
	m.recipes, m.craftItems = recipes, indexCraftItems(recipes)
	m.gear[axe], m.gear[bow] = gearItem{}, gearItem{}
	m.prices[axe], m.prices[bow] = 4500, 4000
	b.world.Recipes.Dwarven = []int32{wsSwordRcp, wsHelmRcp, axeRcp, bowRcp}
	b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 2}, {ObjectID: 701, TemplateID: wsGem, Count: 3}}}
	got := b.workshopStock()
	want := []WarehouseRow{{TemplateID: wsOre, Count: 2}, {TemplateID: wsGem, Count: 3}}
	if !slices.Equal(got.Withdraw, want) || len(got.Deposit) != 0 {
		t.Fatalf("stock = withdraw %v deposit %v, want withdraw %v", got.Withdraw, got.Deposit, want)
	}
}

// TestWorkshopLearn: the workshop hands rule "recipe" a carried scroll of a
// recipe it can register; none out of its Create Item's reach, already in
// the book, with its page full (ExStorageMaxCount), or refused this
// session.
func TestWorkshopLearn(t *testing.T) {
	scroll := func(id int32) Item { return Item{ObjectID: 300 + id%100, TemplateID: id, Count: 1} }
	tests := []struct {
		name  string
		items []Item
		book  []int32
		room  int32
		last  LearnResult
		want  int32
	}{
		{name: "registrable", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, want: wsHelmScroll},
		{name: "above Create Item", items: []Item{scroll(wsShieldScroll)}, book: []int32{wsSwordRcp}},
		{name: "already known", items: []Item{scroll(wsSwordScroll)}, book: []int32{wsSwordRcp}},
		{name: "page full", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, room: 1},
		{name: "room left", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, room: 2, want: wsHelmScroll},
		{name: "refused", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: LearnResult{Scroll: wsHelmScroll, Outcome: LearnRefused, Msg: msgCreateLvlTooLowToRegister}},
		{name: "refused, already registered", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: LearnResult{Scroll: wsHelmScroll, Outcome: LearnRefused, Msg: msgRecipeAlreadyRegistered}},
		{name: "store open, retried", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: LearnResult{Scroll: wsHelmScroll, Outcome: LearnRefused, Msg: msgCantAlterRecipeBook}, want: wsHelmScroll},
		{name: "casting, retried", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: LearnResult{Scroll: wsHelmScroll, Outcome: LearnRefused, Msg: msgNoRecipeBookWhileCasting}, want: wsHelmScroll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newWorkshopBrain(t, time.Hour, time.Hour, tt.items...)
			b.world.Recipes.Dwarven = tt.book
			b.world.Self.StorageLimits.DwarfRecipe = tt.room
			if got := b.workshopLearn(tt.last); got != tt.want {
				t.Fatalf("workshopLearn = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestSessionSelector checks the store session's kind with fake
// predicates: sell, buy, then manufacture in order; never the last kind
// again while another has work; the forced workshop session.
func TestSessionSelector(t *testing.T) {
	type pick struct {
		work   [3]bool
		force  bool
		want   storeKind
		wantOK bool
	}
	tests := []struct {
		name       string
		registered []storeKind
		picks      []pick
	}{
		{name: "none registered", picks: []pick{{work: [3]bool{true, true, true}}}},
		{
			name: "order", registered: []storeKind{storeSell, storeBuy, storeManufacture},
			picks: []pick{
				{work: [3]bool{true, true, true}, want: storeSell, wantOK: true},
				{work: [3]bool{false, true, true}, want: storeBuy, wantOK: true},
				{work: [3]bool{false, false, true}, want: storeManufacture, wantOK: true},
				{work: [3]bool{false, false, false}},
			},
		},
		{
			name: "no repeat while another has work", registered: []storeKind{storeSell, storeBuy, storeManufacture},
			picks: []pick{
				{work: [3]bool{true, false, true}, want: storeSell, wantOK: true},
				{work: [3]bool{true, false, true}, want: storeManufacture, wantOK: true},
				{work: [3]bool{true, false, true}, want: storeSell, wantOK: true},
				{work: [3]bool{true, false, false}, want: storeSell, wantOK: true},
			},
		},
		{
			name: "every kind in turn while all have work", registered: []storeKind{storeSell, storeBuy, storeManufacture},
			picks: []pick{
				{work: [3]bool{true, true, true}, want: storeSell, wantOK: true},
				{work: [3]bool{true, true, true}, want: storeBuy, wantOK: true},
				{work: [3]bool{true, true, true}, want: storeManufacture, wantOK: true},
				{work: [3]bool{true, true, true}, want: storeSell, wantOK: true},
				{work: [3]bool{false, true, true}, want: storeBuy, wantOK: true},
				{work: [3]bool{true, false, true}, want: storeManufacture, wantOK: true},
			},
		},
		{
			name: "forced workshop", registered: []storeKind{storeSell, storeManufacture},
			picks: []pick{
				{work: [3]bool{true, false, false}, force: true, want: storeManufacture, wantOK: true},
				{work: [3]bool{true, false, true}, want: storeSell, wantOK: true},
			},
		},
		{
			name: "forced without the manufacture kind", registered: []storeKind{storeSell},
			picks: []pick{{work: [3]bool{true, false, false}, force: true, want: storeSell, wantOK: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s sessionSelector
			var work [3]bool
			for _, k := range tt.registered {
				s.register(k, func() bool { return work[k] })
			}
			for i, p := range tt.picks {
				work = p.work
				if p.force {
					s.forceWorkshop()
				}
				if k, ok := s.next(); ok != p.wantOK || ok && k != p.want {
					t.Fatalf("pick %d: next = %d, %v, want %d, %v", i, k, ok, p.want, p.wantOK)
				}
			}
		})
	}
}
