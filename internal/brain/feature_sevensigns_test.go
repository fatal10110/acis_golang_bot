package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/sevensigns"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// TestSevenSignsEntry holds the entry to its form: the feature SevenSigns at the
// place sevensigns with the tag sevensigns; on, the row "signs", the four handlers
// of the priestess's page, the list pages, the inventory changes and the system
// messages, and the sent hook are supplied, named as the kernel's list has them;
// off, none of them is. It holds no errand of the kernel's list.
func TestSevenSignsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "sevensigns" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureSevenSigns || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"sevensigns"}) {
		t.Fatalf("the table holds %+v for sevensigns, want the SevenSigns feature, no always part, a wire and the tag sevensigns", entry)
	}
	places := []string{"errand", "orders", "spots", "trip", "sevensigns"}
	on := placesRig(t, places, botclient.FeatureSevenSigns, botclient.FeatureGatekeeperTrip, botclient.FeatureSpots)
	if peek[*sevensigns.SevenSigns](on.b, "sevensigns") == nil {
		t.Fatal("the persona names sevensigns and the brain holds none")
	}
	if _, ok := on.b.rules.play["signs"]; !ok {
		t.Error("no row signs is supplied")
	}
	for _, name := range []string{"signsPage", "signsList", "signsMessage", "signsInventory"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("the handler %s is not registered", name)
		}
	}
	if _, ok := on.b.sends.hooks["signsSent"]; !ok {
		t.Error("the sent hook signsSent is not supplied")
	}
	for _, e := range on.b.errands {
		if e.Name() == "signs" {
			t.Error("the errand list holds the visit: the present brain counts it in no errand list")
		}
	}
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h.SignsEnters == nil || h.SignsRefused == nil {
		t.Errorf("the trip's dungeon hooks are not set: %+v", h)
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h.SignsFarms == nil {
		t.Error("the spots' SignsFarms hook is not set")
	}

	off := placesRig(t, places, botclient.FeatureGatekeeperTrip, botclient.FeatureSpots)
	if peek[*sevensigns.SevenSigns](off.b, "sevensigns") != nil {
		t.Error("a brain whose set lacks sevensigns holds one")
	}
	if _, ok := off.b.rules.play["signs"]; ok {
		t.Error("a row signs is supplied with the feature off")
	}
	if _, ok := off.b.sends.hooks["signsSent"]; ok {
		t.Error("a hook signsSent is supplied with the feature off")
	}
	if h := peek[*trip.Trip](off.b, "trip").Hooks(); h.SignsEnters != nil || h.SignsRefused != nil {
		t.Errorf("the trip's dungeon hooks are set with the feature off: %+v", h)
	}
	if h := peek[*spots.Spots](off.b, "spots").Hooks(); h.SignsFarms != nil {
		t.Error("the spots' SignsFarms hook is set with the feature off")
	}
}

// TestSevenSignsHooksAnswerFromTheVisit holds the hooks to the value the entry
// builds: what the errand has read answers through the hooks the packages below
// call.
func TestSevenSignsHooksAnswerFromTheVisit(t *testing.T) {
	r := placesRig(t, []string{"errand", "orders", "spots", "trip", "sevensigns"}, botclient.FeatureSevenSigns, botclient.FeatureGatekeeperTrip, botclient.FeatureSpots)
	r.b.cfg.Persona.SevenSigns = botclient.SevenSignsPolicy{Members: []string{"Bot"}, MaxMembers: 1}
	th, sh := peek[*trip.Trip](r.b, "trip").Hooks(), peek[*spots.Spots](r.b, "spots").Hooks()
	if th.SignsEnters(botclient.SealAvarice, t0) || sh.SignsFarms("ssq_event", t0) {
		t.Fatal("a bot that has read no priestess enters or farms")
	}
	th.SignsRefused(botclient.SealGnosis, t0)
	if th.SignsEnters(botclient.SealGnosis, t0) {
		t.Error("a refused seal is entered")
	}
}
