package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
)

// workshopPlaces are the packages the workshop's entry reads or sets hooks on; the rest of the
// brain is not needed to hold the entry to its form.
var workshopPlaces = []string{
	"orders", "status", "warehouse", "shop", "multisell", "rest", "crafting", "gear", "spots", "party",
	"supplytrip", "market", "trade", "inspect", "workshop", "store",
}

func workshopFeatures() []botclient.Feature {
	var fs []botclient.Feature
	for _, e := range features() {
		if slices.Contains(workshopPlaces, e.place) && e.feature != 0 {
			fs = append(fs, e.feature)
		}
	}
	return fs
}

// TestWorkshopEntry holds the entry to its form: the Workshop feature at the place workshop with
// the tag workshop, a wire and no always part. On, the row "workshop" is in the play table only
// (it has no stop), the handler noteShopGear is, the session's start is, and every hook of the
// packages around it that the workshop answers is set; off, none of it is, and the packages'
// hooks stay nil.
func TestWorkshopEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "workshop" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureWorkshop || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"workshop"}) {
		t.Fatalf("the table holds %+v for workshop, want the Workshop feature with a wire and the tag workshop", entry)
	}
	on := placesRig(t, workshopPlaces, workshopFeatures()...)
	w := peek[*workshop.Workshop](on.b, "workshop")
	if w == nil || w.Hooks() == nil {
		t.Fatal("the persona names the workshop and the brain holds none")
	}
	if r, ok := on.b.rules.play["workshop"]; !ok || r.stop != nil {
		t.Errorf("the play table's row workshop is %+v %v, want a row with no stop", r, ok)
	}
	if _, ok := on.b.rules.store["workshop"]; ok {
		t.Error("the store table holds the row workshop")
	}
	if _, ok := on.b.lists.handlers["noteShopGear"]; !ok {
		t.Error("no handler noteShopGear")
	}
	off := placesRig(t, workshopPlaces, withoutFeature(workshopFeatures(), botclient.FeatureWorkshop)...)
	if len(on.b.starts) != len(off.b.starts)+1 {
		t.Errorf("%d starts of the session with the workshop and %d without, want one more", len(on.b.starts), len(off.b.starts))
	}
	cr := peek[*crafting.Crafting](on.b, "crafting").Hooks()
	if cr.WorkshopLearn == nil || cr.OwnReplan == nil || cr.OwnTrip == nil || cr.OwnEnd == nil || cr.Workshop.Unwanted == nil {
		t.Errorf("crafting's hooks %+v, want the workshop's learn, own cycle and reads", cr)
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h == nil || h.WorkshopGear == nil || h.WorkshopRotate == nil || h.Shelf == nil {
		t.Error("the spots lack the workshop's gear, rotation and shelf")
	}
	if h := peek[*party.Party](on.b, "party").Hooks(); h == nil || h.WorkshopCall == nil {
		t.Error("the party lacks the workshop's call")
	}
	if h := peek[*supplytrip.SupplyTrip](on.b, "supplytrip").Hooks(); h == nil || h.HuntOver == nil {
		t.Error("the supply trip lacks HuntOver")
	}
	if h := peek[*market.Market](on.b, "market").Hooks(); h == nil || h.WorkshopGear == nil || h.HuntScrolls == nil || h.HuntShortfall == nil || h.WorkshopFinds == nil {
		t.Error("the market lacks the workshop's reads")
	}
	if h := peek[*trade.Trade](on.b, "trade").Hooks(); h == nil || h.WorkshopSessions == nil || h.ScrollRefused == nil || h.ForceWorkshop == nil || h.Learnable == nil || h.BuysScroll == nil {
		t.Error("the trade lacks the workshop's reads")
	}
	if h := peek[*inspect.Inspect](on.b, "inspect").Hooks(); h == nil || h.Workshop == nil {
		t.Error("the inspect lacks the workshop's figures")
	}
	// The hooks onto the store, which sits above the workshop, are closures that find its value
	// when they run; the sessions' four are the store's wire's (TestStoreSessionsEntry).
	h := w.Hooks()
	if h.Active == nil || h.Called == nil || h.Products == nil || h.Kind == nil || h.Figures == nil {
		t.Errorf("the workshop's reads of the store %+v, want the five of the store's own", h)
	}
	if h.Ready == nil || h.Pick == nil || h.BuyListable == nil || h.BuyNeeds == nil {
		t.Error("the store sessions' hooks are not set by the store's wire")
	}
	if peek[*store.Store](on.b, "store") != nil && (h.Active() || h.Called() || h.Products() || h.Kind() != workshop.Sell) {
		t.Error("a store that is not open answers as open, or of another kind than the loot sell store")
	}
	if f := h.Figures(); f != (workshop.Figures{}) {
		t.Errorf("figures %+v of a store that sold nothing, want none", f)
	}

	if peek[*workshop.Workshop](off.b, "workshop") != nil {
		t.Error("a brain whose set lacks the workshop holds one")
	}
	if _, ok := off.b.rules.play["workshop"]; ok {
		t.Error("the row workshop is supplied with the feature off")
	}
	if _, ok := off.b.lists.handlers["noteShopGear"]; ok {
		t.Error("the handler noteShopGear is supplied with the feature off")
	}
	cr = peek[*crafting.Crafting](off.b, "crafting").Hooks()
	if cr.WorkshopLearn != nil || cr.OwnReplan != nil || cr.OwnTrip != nil || cr.OwnEnd != nil || cr.Workshop.Unwanted != nil {
		t.Errorf("crafting's hooks %+v with the workshop off, want none of the workshop's", cr)
	}
	if h := peek[*spots.Spots](off.b, "spots").Hooks(); h == nil || h.WorkshopGear != nil || h.WorkshopRotate != nil {
		t.Error("the spots hold the workshop's hooks with the feature off")
	}
	if h := peek[*trade.Trade](off.b, "trade").Hooks(); h == nil || h.WorkshopSessions != nil || h.BuysScroll != nil {
		t.Error("the trade holds the workshop's hooks with the feature off")
	}
}

func withoutFeature(fs []botclient.Feature, f botclient.Feature) []botclient.Feature {
	return slices.DeleteFunc(slices.Clone(fs), func(g botclient.Feature) bool { return g == f })
}

// TestWorkshopKindsMatchStore holds the workshop's session kinds to the store's: the workshop sits
// below the store and cannot import it, so its Kind is its own, and the hook that reads the store's
// converts the number.
func TestWorkshopKindsMatchStore(t *testing.T) {
	for name, pair := range map[string][2]int{
		"Sell":        {int(workshop.Sell), int(store.Sell)},
		"Buy":         {int(workshop.Buy), int(store.Buy)},
		"Manufacture": {int(workshop.Manufacture), int(store.Manufacture)},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s is %d in the workshop and %d in the store", name, pair[0], pair[1])
		}
	}
}

// TestWorkshopNeedsOrder holds the order of the workshop tier (#981): the D-grade gear to
// crystallize that crafting's provider asks for comes before the ore the market's layer holds,
// in the brain's needs list of a workshop lacking Crystal D; the workshop's own place is above
// the market's and below the store's.
func TestWorkshopNeedsOrder(t *testing.T) {
	m, w, s := slices.Index(layerOrder, "market"), slices.Index(layerOrder, "workshop"), slices.Index(layerOrder, "store")
	if !(m < w && w < s) {
		t.Fatalf("layer order market %d, workshop %d, store %d, want the workshop between the market and the store", m, w, s)
	}
	r := gearRig(t)
	// The market's own ore is planned on a visit; a row at its layer stands for it.
	r.b.needsAdd("market", needs.Provider{Wants: func() []needs.Want {
		return []needs.Want{{Row: needs.Row{Item: gearOre, Count: 4}, Tier: needs.TierWorkshop}}
	}})
	var got []string
	for _, w := range r.b.needsList().Wants() {
		if w.Tier == needs.TierWorkshop {
			got = append(got, w.Feature)
		}
	}
	if !slices.Equal(got, []string{"crafting", "market"}) {
		t.Fatalf("the workshop tier's wants come from %v, want the crystal gear (crafting) before the ore (market)", got)
	}
}

// TestWorkshopWrapsHolds: with town spells the workshop wraps the persona's keep hook, without
// them it leaves it alone.
func TestWorkshopWrapsHolds(t *testing.T) {
	rig := func(townMax int) *rig {
		var cfg botclient.BrainConfig
		for _, f := range workshopFeatures() {
			cfg.Persona.Features |= 1 << f
		}
		cfg.Persona.Workshop.TownMax = time.Duration(townMax)
		var table []featureEntry
		for _, e := range features() {
			if slices.Contains(workshopPlaces, e.place) {
				table = append(table, e)
			}
		}
		w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
		r := &rig{clock: newFakeClock(t0), out: newRecorder()}
		r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
		return r
	}
	if rig(1).b.cfg.Persona.Holds == nil {
		t.Error("the persona with town spells keeps the hook it was given, want the workshop's wrap")
	}
	if rig(0).b.cfg.Persona.Holds != nil {
		t.Error("the persona with no town spells was wrapped")
	}
}
