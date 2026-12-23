package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/dyes"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
)

// TestDyesEntry holds the entry to its form: the feature Dyes at the place dyes with the
// tag dyes; on, the row "dyes", the named town errand, the handlers, the sent hook and the
// wants of the gear tier are supplied and the shop's PlannedDye is the dyes'; off, none of
// it. With the shop off the entry still wires, and sets no hook.
func TestDyesEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "dyes" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureDyes || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"dyes"}) {
		t.Fatalf("the table holds %+v for dyes, want the Dyes feature with a wire and the tag dyes", entry)
	}
	places := []string{"orders", "shop", "gear", "dyes"}
	handlers := []string{"dyePage", "dyeList", "dyeAnswered", "dyeRefused", "dyeSettled", "dyesWarp"}
	on := entryRig(t, places, botclient.FeatureShop, botclient.FeatureGear, botclient.FeatureDyes)
	d := peek[*dyes.Dyes](on.b, "dyes")
	if d == nil {
		t.Fatal("the persona names dyes and the brain holds none")
	}
	if _, ok := on.b.rules.play["dyes"]; !ok {
		t.Error("no row dyes is supplied")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == "dyes" }) {
		t.Errorf("errands %v, want dyes among them", on.b.errands)
	}
	if i := slices.IndexFunc(errandOrder, func(s errandSlot) bool { return s.name == "dyes" }); i < 0 || errandOrder[i].kind != errandNamed {
		t.Error("dyes is no named errand of the kernel's list")
	}
	if h, ok := on.b.sends.hooks["dyesSent"]; !ok || len(h.kinds) != 5 {
		t.Errorf("the sent hook dyesSent is %+v, want the select, talk, bypass, draw and removal", h)
	}
	for _, name := range handlers {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h.PlannedDye == nil {
		t.Error("the shop's PlannedDye is not set")
	}

	off := entryRig(t, places, botclient.FeatureShop, botclient.FeatureGear)
	if peek[*dyes.Dyes](off.b, "dyes") != nil {
		t.Error("a brain whose set lacks dyes holds one")
	}
	if _, ok := off.b.rules.play["dyes"]; ok {
		t.Error("the row dyes is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == "dyes" }) {
		t.Error("the errand dyes is held with the feature off")
	}
	if _, ok := off.b.sends.hooks["dyesSent"]; ok {
		t.Error("the sent hook dyesSent is supplied with the feature off")
	}
	for _, name := range handlers {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}
	if peek[*shop.Shop](off.b, "shop").Hooks().PlannedDye != nil {
		t.Error("the shop's PlannedDye is set with the feature off")
	}

	// With the shop off the entry wires on and the hook has nothing to set.
	noShop := entryRig(t, places, botclient.FeatureDyes)
	if peek[*dyes.Dyes](noShop.b, "dyes") == nil {
		t.Error("dyes with the shop off holds no value")
	}
}
