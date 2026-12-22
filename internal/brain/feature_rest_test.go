package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
)

// restRig is a brain with the combat and rest features and the metrics the
// causes are counted into: a damage dealer with the levels of the rest specs.
func restRig(t *testing.T, fs ...botclient.Feature) (*rig, *botmetrics.Registry) {
	t.Helper()
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{
		Rules: botclient.RuleNames(), Presets: []string{"pvp"}, RestCauses: botclient.RestCauseNames(),
	})
	var cfg botclient.BrainConfig
	cfg.Metrics = reg.NewBot()
	cfg.Persona.Role = botclient.RoleDamage
	cfg.Persona.SitHP, cfg.Persona.SitMP, cfg.Persona.MPReserve, cfg.Persona.StandHP, cfg.Persona.StandMP = 40, 30, 50, 90, 90
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	var table []featureEntry
	for _, e := range features() {
		if e.place == "combat" || e.place == "rest" {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 20, 10
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r, reg
}

// TestRestEntry holds the entry to its form: the feature Rest at the place
// rest with the tag rest; on, the row "rest" and combat's RestWithheld are
// supplied, and the value is read by the layers above through peek; off, none
// of them is.
func TestRestEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "rest" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureRest || entry.wire == nil || !slices.Equal(entry.tags, []string{"rest"}) {
		t.Fatalf("the table holds %+v for rest, want the Rest feature with a wire and the tag rest", entry)
	}
	on, _ := restRig(t, botclient.FeatureCombat, botclient.FeatureRest)
	if peek[*rest.Rest](on.b, "rest") == nil {
		t.Fatal("the persona names rest and the brain holds none")
	}
	if _, ok := on.b.rules.play["rest"]; !ok {
		t.Error("no row rest is supplied")
	}
	if h := peek[*combat.Combat](on.b, "combat").Hooks(); h.RestWithheld == nil {
		t.Error("combat's RestWithheld is not set by the rest")
	}

	off, _ := restRig(t, botclient.FeatureCombat)
	if peek[*rest.Rest](off.b, "rest") != nil {
		t.Error("a brain whose set lacks rest holds one")
	}
	if _, ok := off.b.rules.play["rest"]; ok {
		t.Error("the row rest is supplied with the feature off")
	}
	if h := peek[*combat.Combat](off.b, "combat").Hooks(); h.RestWithheld != nil {
		t.Error("RestWithheld is set with rest off")
	}
}

// TestRestCausesAddUp holds the count of the causes to the rule's count: each
// decision of the row is counted once by its cause, under the preset the bot
// plays, and the causes of the preset add up to its "preset/rest".
func TestRestCausesAddUp(t *testing.T) {
	r, reg := restRig(t, botclient.FeatureCombat, botclient.FeatureRest)
	self := &r.b.world.Self
	r.b.publishBuild()
	for i, mp := range []int32{100, 20, 60, 95} {
		self.MP, self.Sitting = mp, i > 1
		r.b.publishBuild()
		r.b.decide(at(time.Duration(i) * 10 * time.Second))
	}
	snap := reg.Collect(at(time.Minute))
	var causes, decisions uint64
	for _, n := range snap.RestCausesByPreset {
		causes += n
	}
	for key, n := range snap.RulesByPreset {
		if len(key) > 5 && key[len(key)-5:] == "/rest" {
			decisions += n
		}
	}
	if causes == 0 || causes != decisions {
		t.Errorf("causes %v add up to %d, the decisions of rule rest to %d (%v)", snap.RestCausesByPreset, causes, decisions, snap.RulesByPreset)
	}
}
