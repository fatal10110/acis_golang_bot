package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestValuablesEntry holds the entry to its form: the Valuables feature at the place valuables with
// the tag valuables; on, the row valuables is supplied, the round is an errand, the Bot's value is
// there and every package that reads the valuables has its hook set; off, none of it.
func TestValuablesEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "valuables" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureValuables || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"valuables"}) {
		t.Fatalf("the table holds %+v for valuables, want the Valuables feature with a wire and the tag valuables", entry)
	}
	places := []string{"orders", "status", "inspect", "loot", "shop", "warehouse", "trade", "clan", "valuables"}
	fs := []botclient.Feature{botclient.FeatureLoot, botclient.FeatureShop, botclient.FeatureWarehouse, botclient.FeatureTrade, botclient.FeatureClanMember, botclient.FeaturePanelOrders}
	on := placesRig(t, places, append(fs, botclient.FeatureValuables)...)
	v := peek[*valuables.Valuables](on.b, "valuables")
	if v == nil || v.Hooks() == nil {
		t.Fatal("the persona names the valuables and the brain holds none")
	}
	if _, ok := on.b.rules.play["valuables"]; !ok {
		t.Error("no row valuables in the play table")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == "valuables" && e.Town() }) {
		t.Error("the round is no town errand")
	}
	if on.b.cfg.Valuables() == nil {
		t.Error("the brain has no valuables value of the Bot")
	}
	if h := peek[*loot.Loot](on.b, "loot").Hooks(); h == nil || h.Valuable == nil {
		t.Error("loot has no Valuable")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h == nil || h.Valuable == nil || h.ValuableFees == nil {
		t.Error("the shop has no Valuable or ValuableFees")
	}
	if h := peek[*warehouse.Warehouse](on.b, "warehouse").Hooks(); h == nil || h.Valuable == nil || h.ValuableFees == nil || h.MarkDeposited == nil {
		t.Error("the warehouse has no Valuable, ValuableFees or MarkDeposited")
	}
	if h := peek[*clan.Clan](on.b, "clan").Hooks(); h == nil || h.Valuable == nil || h.ValuableUnworn == nil {
		t.Error("the clan has no Valuable or ValuableUnworn")
	}
	h := peek[*trade.Trade](on.b, "trade").Hooks()
	if h == nil || h.Valuable == nil || h.ValuableGoods == nil || h.ValuableUnit == nil || h.AgreedDeal == nil || h.RoundSettle == nil || h.InviteSent == nil {
		t.Error("trade lacks a valuables hook")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.Ledger == nil {
		t.Error("the status has no Ledger")
	}
	if h := peek[*inspect.Inspect](on.b, "inspect").Hooks(); h == nil || h.Valuables == nil {
		t.Error("inspect has no Valuables")
	}
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h == nil || h.WhisperHeard == nil {
		t.Error("the orders have no WhisperHeard")
	}

	off := placesRig(t, places, fs...)
	if peek[*valuables.Valuables](off.b, "valuables") != nil {
		t.Error("a brain whose set lacks the valuables holds one")
	}
	if _, ok := off.b.rules.play["valuables"]; ok {
		t.Error("the row valuables is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == "valuables" }) {
		t.Error("the valuables off holds an errand")
	}
	if h := peek[*loot.Loot](off.b, "loot").Hooks(); h == nil || h.Valuable != nil {
		t.Error("loot has Valuable with the valuables off")
	}
	if h := peek[*shop.Shop](off.b, "shop").Hooks(); h == nil || h.Valuable != nil || h.ValuableFees != nil {
		t.Error("the shop has a valuables hook with the valuables off")
	}
	if h := peek[*warehouse.Warehouse](off.b, "warehouse").Hooks(); h == nil || h.Valuable != nil || h.MarkDeposited != nil {
		t.Error("the warehouse has a valuables hook with the valuables off")
	}
	if h := peek[*trade.Trade](off.b, "trade").Hooks(); h == nil || h.Valuable != nil || h.ValuableGoods != nil || h.RoundSettle != nil {
		t.Error("trade has a valuables hook with the valuables off")
	}
	if h := peek[*status.Status](off.b, "status").Hooks(); h == nil || h.Ledger != nil {
		t.Error("the status has a Ledger with the valuables off")
	}
	if h := peek[*orders.Orders](off.b, "orders").Hooks(); h == nil || h.WhisperHeard != nil {
		t.Error("the orders have WhisperHeard with the valuables off")
	}
}

// valuablesRig is a brain of the places over the Bot's config cfg, the sword in its bag, in a
// registry town at the origin: a merchant of the valuables option with the features fs and the
// datapack dp (its travel map).
func valuablesRig(t *testing.T, places []string, dp *datapack.Datapack, mod func(cfg *botclient.BrainConfig), fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
	cfg.Persona.Valuables.MaxRounds = 1
	cfg.Travel = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	cfg.Stores = botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg.Ads = botclient.NewAdBoard(botclient.DefaultAdRegionGap, botclient.DefaultAdProcessPerHour)
	if mod != nil {
		mod(&cfg)
	}
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(places, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Merchant"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: self, Name: "Merchant", Level: 20, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Apply(botclient.TeleportToLocation{ObjectID: self, Fast: true}, t0)
	w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000001, TemplateID: valuablesSword, Count: 1, BodySlot: 1 << 7}}}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

const (
	valuablesSword = int32(7001)
	valuablesWand  = int32(7002)
	valuablesBuyer = int32(0x10000007)
)

// valuablesData is the datapack of the sword (136000 over the price floor) and a fighter's class and
// monster for the gear's model.
func valuablesData() *datapack.Datapack {
	class := datapack.Class{ID: 0, Parent: -1, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 11, MEN: 25, PAtk: 4, PDef: 80, MAtk: 6, MDef: 41, RunSpeed: 120}
	for range 80 {
		class.HPTable, class.MPTable = append(class.HPTable, 500), append(class.MPTable, 40)
	}
	return &datapack.Datapack{
		Restarts: &restart.Table{Points: []restart.Point{{MapRegions: []location.Point{{X: 20, Y: 18}}}}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
			{NPCID: 30001, Positions: []datapack.Position{{X: 300}}},
		}}}},
		NPCs: map[int32]datapack.NPC{30001: {ID: 30001, Type: "WarehouseKeeper"}, 1: {Type: "Monster", Level: 20, RunSpeed: 92, Combat: datapack.Combat{
			HP: 540, PAtk: 57, PDef: 97, MAtk: 24, MDef: 79, AtkSpd: 272, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
		}}},
		Items: map[int32]datapack.Item{
			valuablesSword: {ID: valuablesSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 272000, Stats: datapack.Stats{PAtk: 80}},
		},
		Prices:  map[int32]int32{valuablesSword: 136000},
		Names:   map[int32]string{valuablesSword: "Sword of Watershadow"},
		Classes: map[int32]datapack.Class{0: class},
	}
}

// TestValuablesStaleRound holds the kernel's calls of the valuables: the first decision of a session
// derives the ledger and ends a round an earlier session left open as a cut-off (docs/new-brain/
// valuables.md): cut after its first line, its entries step and its cap waits for the session's look.
func TestValuablesStaleRound(t *testing.T) {
	book := botclient.NewValuables()
	book.OpenRound(botclient.Point{}, t0)
	book.Round().SetAds(1)
	book.Round().SetFirst(t0)
	r := valuablesRig(t, []string{"warehouse", "valuables"}, valuablesData(), func(cfg *botclient.BrainConfig) { cfg.SetValuables(book) },
		botclient.FeatureWarehouse, botclient.FeatureValuables)
	r.b.decide(t0)
	if book.Round().Open() {
		t.Error("the stale round is still open after the first decision")
	}
	e := book.Entry(botclient.NewValuableKey(valuablesSword, 0))
	if e == nil || e.Rounds() != 1 || e.Released() || !book.CapDue() {
		t.Errorf("sword %+v cap due %v, want one unsold round, not released, the cap waiting for the look", e, book.CapDue())
	}
}

// TestValuablesInviteAnswered holds the handler invite: the round's sent trade request is answered
// by a trade window opening or by a refusal, which end the wait for it.
func TestValuablesInviteAnswered(t *testing.T) {
	for _, tt := range []struct {
		name string
		ev   botclient.Event
	}{
		{"a refusal", botclient.SystemMessage{ID: 119}},
		{"the window", botclient.TradeStart{PartnerID: valuablesBuyer}},
		{"another message", botclient.SystemMessage{ID: 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := valuablesRig(t, []string{"warehouse", "valuables"}, valuablesData(), nil, botclient.FeatureWarehouse, botclient.FeatureValuables)
			book := r.b.cfg.Valuables()
			book.OpenRound(botclient.Point{}, t0)
			book.Round().SetInvite(botclient.NewValuableInvite(valuablesBuyer, botclient.Point{}))
			peek[*valuables.Valuables](r.b, "valuables").InviteSent(valuablesBuyer, t0)
			if book.Round().Invite().Sent() != t0 {
				t.Fatal("the invite is not marked sent")
			}
			if err := r.b.events([]botclient.Event{tt.ev}, t0.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			answered := tt.name != "another message"
			if got := book.Round().Invite().Partner() == 0; got != answered {
				t.Errorf("invite ended %v, want %v", got, answered)
			}
		})
	}
}

// TestValuablesKeptAndWorn holds what the valuable test leaves out through the brain: a template the
// shop keeps and a piece the gear errand would wear are no valuables.
func TestValuablesKeptAndWorn(t *testing.T) {
	sword := botclient.Item{ObjectID: 0x30000001, TemplateID: valuablesSword, Count: 1, BodySlot: 1 << 7}
	places := []string{"warehouse", "shop", "gear", "valuables"}
	fs := []botclient.Feature{botclient.FeatureWarehouse, botclient.FeatureShop, botclient.FeatureGear, botclient.FeatureValuables}
	rigOf := func(mod func(cfg *botclient.BrainConfig)) *valuables.Valuables {
		r := valuablesRig(t, places, valuablesData(), mod, fs...)
		r.b.built = facts.Build{Build: botclient.Build{Role: botclient.RoleDamage, Kit: botclient.ClassKit{Gear: botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}}}}}
		r.b.world.Apply(botclient.ItemList{Items: []botclient.Item{sword}}, t0)
		return peek[*valuables.Valuables](r.b, "valuables")
	}
	if !rigOf(nil).Valuable(sword) {
		t.Fatal("a priced sword nothing keeps or wears is no valuable")
	}
	if rigOf(func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.Keep = []int32{valuablesSword} }).Valuable(sword) {
		t.Error("a template the shop keeps is a valuable")
	}
	if rigOf(func(cfg *botclient.BrainConfig) { cfg.Persona.Gear = botclient.GearPolicy{Equip: true, MaxGrade: 5} }).Valuable(sword) {
		t.Error("a piece the gear errand wears next is a valuable")
	}
}
