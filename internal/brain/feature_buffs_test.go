package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestBuffsEntry holds the entry to its form: the feature Buffs at the place
// buffs with the tag buffs; on, the rows "rebuff" and "buffpotion" and the hook
// "buffSent" are supplied; off, none of them is.
func TestBuffsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "buffs" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureBuffs || entry.wire == nil || !slices.Equal(entry.tags, []string{"buffs"}) {
		t.Fatalf("the table holds %+v for buffs, want the Buffs feature with a wire and the tag buffs", entry)
	}
	places := []string{"combat", "spots", "rest", "servitor", "usemeter", "outcome", "buffs"}
	on := placesRig(t, places, botclient.FeatureCombat, botclient.FeatureBuffs)
	if peek[*buffs.Buffs](on.b, "buffs") == nil {
		t.Fatal("the persona names buffs and the brain holds none")
	}
	for _, name := range []string{"rebuff", "buffpotion"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %s is supplied", name)
		}
	}
	if _, ok := on.b.sends.hooks["buffSent"]; !ok {
		t.Error("no hook buffSent is supplied")
	}

	off := placesRig(t, places, botclient.FeatureCombat)
	if peek[*buffs.Buffs](off.b, "buffs") != nil {
		t.Error("a brain whose set lacks buffs holds one")
	}
	for _, name := range []string{"rebuff", "buffpotion"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %s is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.sends.hooks["buffSent"]; ok {
		t.Error("the hook buffSent is supplied with the feature off")
	}
}

// TestBuffsPvPHooks holds pvp's part of the entry: with both on, buffs' Sighted
// cast is pvp's and pvp retries by buffs' record; with buffs off pvp's BuffedAt
// stays unset (never cast).
func TestBuffsPvPHooks(t *testing.T) {
	places := []string{"combat", "spots", "rest", "servitor", "usemeter", "outcome", "buffs", "pvp"}
	both := placesRig(t, places, botclient.FeatureCombat, botclient.FeaturePvPGuards, botclient.FeatureBuffs)
	if h := peek[*buffs.Buffs](both.b, "buffs").Hooks(); h == nil || h.Sighted == nil {
		t.Error("buffs has no Sighted cast with pvp on")
	}
	if h := peek[*pvp.Pvp](both.b, "pvp").Hooks(); h == nil || h.BuffedAt == nil {
		t.Error("pvp has no record of the buffs cast with buffs on")
	}

	noBuffs := placesRig(t, places, botclient.FeatureCombat, botclient.FeaturePvPGuards)
	if h := peek[*pvp.Pvp](noBuffs.b, "pvp").Hooks(); h == nil || h.BuffedAt != nil {
		t.Error("pvp has a record of the buffs cast with buffs off")
	}

	noPvP := placesRig(t, places, botclient.FeatureCombat, botclient.FeatureBuffs)
	if h := peek[*buffs.Buffs](noPvP.b, "buffs").Hooks(); h == nil || h.Sighted != nil {
		t.Error("buffs has a Sighted cast with pvp off")
	}
}
