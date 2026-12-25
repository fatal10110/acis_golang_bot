package brain

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The sessions' fixture: a sword made of two ore (its recipe in the book) and a helm of three gems.
const (
	ssSword, ssHelm       = int32(9101), int32(9102)
	ssOre, ssGem          = int32(9111), int32(9112)
	ssSwordRcp, ssHelmRcp = int32(9121), int32(9122)
	ssCreateItem          = int32(172)
)

// sessionsPlaces are the packages the store's sessions read or set hooks on.
var sessionsPlaces = append(slices.Clone(workshopPlaces), "valuables")

func sessionsFeatures(off ...botclient.Feature) []botclient.Feature {
	fs := append(workshopFeatures(), botclient.FeatureValuables)
	return slices.DeleteFunc(fs, func(f botclient.Feature) bool { return slices.Contains(off, f) })
}

// sessionsRig is a brain of the places above, a workshop carrying a sword, an ore and a gem in a
// store town with its book and Create Item: the sessions have work of each kind.
func sessionsRig(t *testing.T, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = botclient.WorkshopPersona()
	cfg.Persona.Features = 0
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Valuables.Enabled = true
	cfg.Persona.Gear.KeepAdena = 500
	dp := &datapack.Datapack{Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}}
	dp.Recipes = map[int32]datapack.Recipe{
		ssSwordRcp: {ID: ssSwordRcp, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 40, Materials: []datapack.Ingredient{{ItemID: ssOre, Count: 2}}, Product: datapack.Ingredient{ItemID: ssSword, Count: 1}},
		ssHelmRcp:  {ID: ssHelmRcp, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 30, Materials: []datapack.Ingredient{{ItemID: ssGem, Count: 3}}, Product: datapack.Ingredient{ItemID: ssHelm, Count: 1}},
	}
	dp.Items = map[int32]datapack.Item{
		ssSword: {ID: ssSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 50000},
		ssHelm:  {ID: ssHelm, Type: "Armor", BodyPart: "head", Price: 3000},
	}
	dp.Prices = map[int32]int32{ssSword: 50000, ssHelm: 3000, ssOre: 300, ssGem: 400}
	dp.Stackable = map[int32]bool{ssOre: true, ssGem: true}
	cfg.Travel = botclient.NewTravelMap(dp, botclient.SupplyConfig{})
	cfg.Stores = botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(sessionsPlaces, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: self, Name: "Bot", Level: 30, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 300, 300
	w.Recipes = botclient.RecipeBook{Dwarven: []int32{ssSwordRcp, ssHelmRcp}, DwarvenKnown: true, CommonKnown: true}
	w.Skills[ssCreateItem] = botclient.KnownSkill{ID: ssCreateItem, Level: 1}
	w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 5001, TemplateID: 57, Count: 100000, SubCategory: 5},
		{ObjectID: 5002, TemplateID: ssSword, Count: 1},
		{ObjectID: 5003, TemplateID: ssOre, Count: 1},
		{ObjectID: 5004, TemplateID: ssGem, Count: 1},
	}}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// nilFields lists the names of the func fields of the struct pointed to by p that are nil.
func nilFields(p any) []string {
	v := reflect.ValueOf(p).Elem()
	var out []string
	for i := range v.NumField() {
		if f := v.Field(i); f.Kind() == reflect.Func && f.IsNil() {
			out = append(out, v.Type().Field(i).Name)
		}
	}
	return out
}

// TestStoreSessionsEntry holds each seam of the store's sessions to be set when its features are on,
// and unset (the feature off) when not (the store's wire runs for a set that names the store or the workshop): every field of store.Hooks, the four seams of the workshop's
// Hooks that were nil, the valuables' three reads of the store and the trade readiness, and
// multisell's free crystals; the handlers of the buy store and the workshop; and the three kinds
// registered with the session selector.
func TestStoreSessionsEntry(t *testing.T) {
	valuableGroup := []string{"Valuable", "Released", "ValuablesLeft", "ValuableRows", "ValuablesSold", "Held"}
	sessionGroup := []string{"Start", "Packets", "Idle", "Deadline", "Listed", "Counted", "Ended", "Publish"}
	handlers := []string{"buyManageList", "workshopManageList", "workshopOrder", "buyInventory"}

	on := sessionsRig(t, sessionsFeatures()...)
	s := peek[*store.Store](on.b, "store")
	if got := nilFields(s.Hooks()); len(got) != 0 {
		t.Errorf("store hooks unset with every feature on: %v", got)
	}
	w := peek[*workshop.Workshop](on.b, "workshop")
	if got := nilFields(w.Hooks()); len(got) != 0 {
		t.Errorf("workshop hooks unset with the store on: %v", got)
	}
	if got := nilFields(peek[*valuables.Valuables](on.b, "valuables").Hooks()); !slices.Equal(got, []string{"ProjectKeeps", "SaleWanted"}) {
		t.Errorf("valuables hooks unset %v, want the project's two", got)
	}
	if h := peek[*multisell.Multisell](on.b, "multisell").Hooks(); h.FreeCrystals == nil {
		t.Error("multisell's FreeCrystals is not set")
	}
	for _, name := range handlers {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	// The kinds are registered: each has work, and the selector goes round them from the sell kind.
	sel := w.Sessions()
	var order []workshop.Kind
	for range 3 {
		k, ok := sel.Next()
		if !ok {
			t.Fatalf("the selector picked %v, then none: a kind is not registered or has no work", order)
		}
		order = append(order, k)
	}
	if want := []workshop.Kind{workshop.Sell, workshop.Buy, workshop.Manufacture}; !slices.Equal(order, want) {
		t.Errorf("the selector picked %v, want %v", order, want)
	}

	noVal := sessionsRig(t, sessionsFeatures(botclient.FeatureValuables)...)
	h := peek[*store.Store](noVal.b, "store").Hooks()
	if got := nilFields(h); !slices.Equal(got, valuableGroup) {
		t.Errorf("store hooks unset with the valuables off: %v, want the valuables' %v", got, valuableGroup)
	}
	noWs := sessionsRig(t, sessionsFeatures(botclient.FeatureWorkshop)...)
	h = peek[*store.Store](noWs.b, "store").Hooks()
	if got := nilFields(h); !slices.Equal(got, sessionGroup) {
		t.Errorf("store hooks unset with the workshop off: %v, want the sessions' %v", got, sessionGroup)
	}
	if v := peek[*valuables.Valuables](noWs.b, "valuables").Hooks(); v.StoreActive == nil || v.StorePrice == nil || v.StoreListed == nil || v.TradeReady == nil {
		t.Errorf("valuables' reads of the store %+v, want them set without the workshop", v)
	}
	if peek[*multisell.Multisell](noWs.b, "multisell").Hooks().FreeCrystals != nil {
		t.Error("multisell's FreeCrystals is set with the workshop off")
	}
	for _, name := range handlers {
		if _, ok := noWs.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the workshop off", name)
		}
	}
	// The store switch gates the loot sell store alone (#1531): the workshop's stores are the store's
	// whatever the set holds of it, as on the present brain, so the store's wire runs for the workshop.
	noStore := sessionsRig(t, sessionsFeatures(botclient.FeatureStore)...)
	if got := nilFields(peek[*store.Store](noStore.b, "store").Hooks()); len(got) != 0 {
		t.Errorf("store hooks unset with the store off and the workshop on: %v", got)
	}
	if got := nilFields(peek[*workshop.Workshop](noStore.b, "workshop").Hooks()); len(got) != 0 {
		t.Errorf("workshop hooks unset with the store off: %v", got)
	}
	if peek[*multisell.Multisell](noStore.b, "multisell").Hooks().FreeCrystals == nil {
		t.Error("multisell's FreeCrystals is not set with the store off and the workshop on")
	}
	for _, name := range handlers {
		if _, ok := noStore.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s with the store off and the workshop on", name)
		}
	}
	// With both off nothing of the store is wired: the valuables read none of it.
	neither := sessionsRig(t, sessionsFeatures(botclient.FeatureStore, botclient.FeatureWorkshop)...)
	if peek[*store.Store](neither.b, "store") != nil {
		t.Error("the store is wired with the store and the workshop off")
	}
	if v := peek[*valuables.Valuables](neither.b, "valuables").Hooks(); v.StoreActive != nil || v.StorePrice != nil || v.StoreListed != nil || v.TradeReady != nil {
		t.Errorf("valuables' reads of the store %+v with the store and the workshop off, want none", v)
	}
}

// TestStoreSessionsPick: the workshop's Ready and Pick are the store's: ready when idle, the pick
// sets the kind of the next opening and the sell kind is the sell store of the products; a store that
// is open is not ready.
func TestStoreSessionsPick(t *testing.T) {
	r := sessionsRig(t, sessionsFeatures()...)
	s, h := peek[*store.Store](r.b, "store"), peek[*workshop.Workshop](r.b, "workshop").Hooks()
	if !h.Ready(t0) {
		t.Fatal("an idle store is not ready for a pick")
	}
	for _, c := range []struct {
		k        workshop.Kind
		products bool
	}{{workshop.Buy, false}, {workshop.Manufacture, false}, {workshop.Sell, true}} {
		h.Pick(c.k, t0)
		if s.Kind() != store.Kind(c.k) || s.Products() != c.products {
			t.Errorf("Pick(%d): kind %d products %v, want products %v", c.k, s.Kind(), s.Products(), c.products)
		}
		if h.Ready(t0) {
			t.Errorf("a store with the kind %d picked is ready for another pick", c.k)
		}
		if h.Kind() != c.k || h.Products() != c.products {
			t.Errorf("the workshop reads kind %d products %v, want %d %v", h.Kind(), h.Products(), c.k, c.products)
		}
	}
	if !h.BuyListable(ssOre) || h.BuyListable(1) {
		t.Error("BuyListable is not the buy store's")
	}
	if need := h.BuyNeeds(); need[ssOre] != 1 || need[ssGem] != 2 || len(need) != 2 {
		t.Errorf("BuyNeeds = %v, want the ore 1 and the gem 2 the book's targets lack", need)
	}
}

// storeAction is a frame of the store's kind, as the kernel's send hook tells it.
func storeAction(k botclient.ActionKind) botclient.Action {
	var a botclient.Action
	a.SetKind(k)
	return a
}

// TestWorkshopFigures (#1523): the workshop's Active closure follows the store, and its Figures are
// the store's totals: the sales of the loot and of the products, the open store's gain, the orders and
// fees of the workshops, the units the buy stores took in and what they cost.
func TestWorkshopFigures(t *testing.T) {
	r := sessionsRig(t, sessionsFeatures()...)
	s, h := peek[*store.Store](r.b, "store"), peek[*workshop.Workshop](r.b, "workshop").Hooks()
	if h.Active() || h.Called() || h.Figures() != (workshop.Figures{}) {
		t.Fatalf("an idle store: active %v called %v figures %+v, want none", h.Active(), h.Called(), h.Figures())
	}
	order := r.b.lists.handlers["workshopOrder"]
	made := botclient.SystemMessage{ID: botclient.MsgS2CreatedForS1ForS3Adena}

	// A workshop listed with 100000 adena, paid 700 and 2 orders taken.
	h.Pick(workshop.Manufacture, t0)
	s.Sent(storeAction(botclient.ActStoreManage), t0)
	if !h.Active() {
		t.Error("a store opening is not active")
	}
	s.Sent(storeAction(botclient.ActStoreList), t0)
	order.fn(made, after(r, time.Minute))
	order.fn(botclient.SystemMessage{ID: botclient.MsgCreationOfS2ForS1AtS3AdenaFail}, after(r, time.Minute))
	r.b.world.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 5001, TemplateID: 57, Count: 100700, SubCategory: 5}}}, t0)
	if f := h.Figures(); f.Gain != 700 || f.Orders != 2 || f.Fees != 0 {
		t.Errorf("an open workshop's figures %+v, want its gain 700 and 2 orders, no fees yet", f)
	}
	s.CloseStore(after(r, 2*time.Minute))
	if f := h.Figures(); f.Fees != 700 || f.Orders != 2 || f.Gain != 0 || f.Sales != 0 {
		t.Errorf("a closed workshop's figures %+v, want 700 fees and 2 orders, no sales", f)
	}

	// A buy store of the ore: 1 unit bought at the markup (70 % of 300).
	r.b.cfg.Persona.Workshop.BuyMarkupMin, r.b.cfg.Persona.Workshop.BuyMarkupMax = 70, 70
	carry := func(adena, ores int32) {
		r.b.world.Apply(botclient.ItemList{Items: []botclient.Item{
			{ObjectID: 5001, TemplateID: 57, Count: adena, SubCategory: 5}, {ObjectID: 5003, TemplateID: ssOre, Count: ores}, {ObjectID: 5004, TemplateID: ssGem, Count: 1},
		}}, t0)
	}
	carry(100000, 1)
	h.Pick(workshop.Buy, t0)
	s.Sent(storeAction(botclient.ActStoreManage), t0)
	r.b.lists.handlers["buyManageList"].fn(botclient.PrivateStoreManageListBuy{OwnerID: self, Candidates: []botwire.BuyStoreItem{{TemplateID: ssOre, Count: 1}}}, t0)
	if list := s.Hooks().Packets(store.Buy, false).List(); list == nil {
		t.Fatal("the buy store lists nothing")
	}
	s.Sent(storeAction(botclient.ActStoreList), t0)
	carry(100000, 2)
	s.CloseStore(after(r, 3*time.Minute))
	if f := h.Figures(); f.Bought != 1 || f.Spent != 210 || f.Fees != 700 || f.Orders != 2 {
		t.Errorf("figures %+v after a buy store took one ore in for 210, want it bought and the workshops' totals kept", f)
	}

	// The sales of the sell stores of the products (5000) and of the loot (3000), the gain of the open one.
	for _, c := range []struct {
		pick     workshop.Kind
		products bool
		gain     int32
	}{{workshop.Sell, true, 5000}, {workshop.Sell, false, 3000}} {
		carry(100000, 2)
		if c.products {
			h.Pick(workshop.Sell, t0)
		}
		s.Sent(storeAction(botclient.ActStoreManage), t0)
		s.Sent(storeAction(botclient.ActStoreList), t0)
		carry(100000+c.gain, 2)
		if f := h.Figures(); f.Gain != int64(c.gain) {
			t.Errorf("the open sell store's gain %d, want %d", f.Gain, c.gain)
		}
		s.CloseStore(after(r, 4*time.Minute))
	}
	if f := h.Figures(); f.Sales != 8000 || f.Gain != 0 {
		t.Errorf("sales %d gain %d, want the 8000 both sell stores brought in", f.Sales, f.Gain)
	}
}

func after(r *rig, d time.Duration) time.Time { return r.clock.Now().Add(d) }

// TestValuablesTradeReadyIsTheStores (D71 row 32): the valuables' trade readiness is the store's own:
// with the panel orders off a party leader other than the bot calls it away for the store, and so for
// the valuables' errands, whether the store is on or not (the present brain has the one function):
// with the store the readiness is the store's own through the hook, without it the valuables' copy
// reads the leader itself (Deps.LeaderCalls).
func TestValuablesTradeReadyIsTheStores(t *testing.T) {
	const leader = int32(0x10000009)
	for _, c := range []struct {
		name string
		fs   []botclient.Feature
		want bool
	}{
		{"with the store, the leader calls the bot away", sessionsFeatures(botclient.FeaturePanelOrders), false},
		{"with no store the valuables' own copy counts the leader too", sessionsFeatures(botclient.FeaturePanelOrders, botclient.FeatureStore), false},
	} {
		r := sessionsRig(t, c.fs...)
		v := peek[*valuables.Valuables](r.b, "valuables")
		if !v.TradeReady(t0) {
			t.Fatalf("%s: a bot standing in town is not ready", c.name)
		}
		r.b.world.Party.LeaderID = leader
		if got := v.TradeReady(t0); got != c.want {
			t.Errorf("%s: TradeReady = %v, want %v", c.name, got, c.want)
		}
		if s := peek[*store.Store](r.b, "store"); s != nil && s.TradeReady(t0) != c.want {
			t.Errorf("%s: the store's TradeReady = %v, want %v", c.name, !c.want, c.want)
		}
	}
}
