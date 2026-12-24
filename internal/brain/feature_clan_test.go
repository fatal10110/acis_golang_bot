package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
)

// TestClanEntry holds the entry to its form: the ClanMember feature at the place clan with the tag clan;
// on, the row member is supplied and the persona's hooks are wrapped, the member's visit is an errand,
// and crafting's ShotGrades and the shop's MemberFees are set; off, none of it.
func TestClanEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "clan" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureClanMember || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"clan"}) {
		t.Fatalf("the table holds %+v for clan, want the ClanMember feature with a wire and the tag clan", entry)
	}
	places := []string{"shop", "crafting", "clan"}
	on := placesRig(t, places, botclient.FeatureShop, botclient.FeatureCrafting, botclient.FeatureClanMember)
	c := peek[*clan.Clan](on.b, "clan")
	if c == nil || c.Hooks() == nil {
		t.Fatal("the persona names the clan member and the brain holds none")
	}
	if _, ok := on.b.rules.play["member"]; !ok {
		t.Error("no row member in the play table")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == "member" }) {
		t.Error("the member's visit is no errand")
	}
	if on.b.cfg.Persona.Holds == nil || on.b.cfg.Persona.Supply.Extra == nil || on.b.cfg.Persona.Supply.InTown == nil ||
		on.b.cfg.Persona.Supply.HandOff == nil || on.b.cfg.Persona.Warehouse.Want == nil {
		t.Error("the persona's hooks are not wrapped")
	}
	if h := peek[*crafting.Crafting](on.b, "crafting").Hooks(); h == nil || h.ShotGrades == nil {
		t.Error("crafting has no ShotGrades")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h == nil || h.MemberFees == nil {
		t.Error("the shop has no MemberFees")
	}
	off := placesRig(t, places, botclient.FeatureShop, botclient.FeatureCrafting)
	if peek[*clan.Clan](off.b, "clan") != nil {
		t.Error("a brain whose set lacks the clan member holds one")
	}
	if _, ok := off.b.rules.play["member"]; ok {
		t.Error("the row member is supplied with the feature off")
	}
	if off.b.cfg.Persona.Holds != nil || off.b.cfg.Persona.Supply.Extra != nil || off.b.cfg.Persona.Supply.InTown != nil {
		t.Error("the persona's hooks are wrapped with the feature off")
	}
	if h := peek[*crafting.Crafting](off.b, "crafting").Hooks(); h == nil || h.ShotGrades != nil {
		t.Error("crafting has ShotGrades with the clan member off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == "member" }) {
		t.Error("the clan off holds an errand")
	}
}
