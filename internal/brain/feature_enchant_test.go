package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/enchant"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestEnchantEntry holds the entry to its form: the feature Enchant at the place enchant
// with the tag enchant; on, the row "enchant", the counted town errand, the two handlers and
// the sent hook are supplied and the hook the store sets is there to set; off, none of it.
// With the combat and the gear off the entry still wires.
func TestEnchantEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "enchant" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureEnchant || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"enchant"}) {
		t.Fatalf("the table holds %+v for enchant, want the Enchant feature with a wire and the tag enchant", entry)
	}
	places := []string{"combat", "gear", "enchant"}
	handlers := []string{"enchantChosen", "enchantResult"}
	on := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureGear, botclient.FeatureEnchant)
	e := peek[*enchant.Enchant](on.b, "enchant")
	if e == nil || e.Hooks() == nil {
		t.Fatal("the persona names enchant and the brain holds none")
	}
	if _, ok := on.b.rules.play["enchant"]; !ok {
		t.Error("no row enchant is supplied")
	}
	if i := slices.IndexFunc(on.b.errands, func(x errand.Errand) bool { return x.Name() == "enchant" }); i < 0 {
		t.Errorf("errands %v, want enchant among them", on.b.errands)
	}
	if i := slices.IndexFunc(errandOrder, func(s errandSlot) bool { return s.name == "enchant" }); i < 0 || errandOrder[i].kind != errandCounted {
		t.Error("enchant is no counted errand of the kernel's list")
	}
	if h, ok := on.b.sends.hooks["enchSent"]; !ok || len(h.kinds) != 2 {
		t.Errorf("the sent hook enchSent is %+v, want the UseItem and the request", h)
	}
	for _, name := range handlers {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	if e.Hooks().StoreActive != nil {
		t.Error("the entry sets the store's hook")
	}
	if on.b.statusErrandName() != "" {
		t.Error("the status names the enchant errand")
	}

	off := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureGear)
	if peek[*enchant.Enchant](off.b, "enchant") != nil {
		t.Error("a brain whose set lacks enchant holds one")
	}
	if _, ok := off.b.rules.play["enchant"]; ok {
		t.Error("the row enchant is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(x errand.Errand) bool { return x.Name() == "enchant" }) {
		t.Error("the errand enchant is held with the feature off")
	}
	if _, ok := off.b.sends.hooks["enchSent"]; ok {
		t.Error("the sent hook enchSent is supplied with the feature off")
	}
	for _, name := range handlers {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}

	// With the combat and the gear off the entry wires on and the exchange reads their off
	// answers.
	bare := entryRig(t, []string{"enchant"}, botclient.FeatureEnchant)
	if peek[*enchant.Enchant](bare.b, "enchant") == nil {
		t.Error("enchant with the combat and the gear off holds no value")
	}
}
