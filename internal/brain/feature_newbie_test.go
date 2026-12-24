package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/newbie"
)

// TestNewbieEntry holds the entry to its form: the feature NewbieGuide at the
// place newbie with the tag newbie; on, the row "newbie", the handler of the
// guide's page, the sent hook and a counted errand are supplied, named as the
// kernel's list has it; off, none of them is. The feature sets no hook.
func TestNewbieEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "newbie" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureNewbieGuide || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"newbie"}) {
		t.Fatalf("the table holds %+v for newbie, want the NewbieGuide feature, no always part, a wire and the tag newbie", entry)
	}
	places := []string{"errand", "orders", "newbie"}
	on := placesRig(t, places, botclient.FeatureNewbieGuide)
	n := peek[*newbie.Newbie](on.b, "newbie")
	if n == nil {
		t.Fatal("the persona names newbie and the brain holds none")
	}
	if _, ok := on.b.rules.play["newbie"]; !ok {
		t.Error("no row newbie is supplied")
	}
	if _, ok := on.b.lists.handlers["newbiePage"]; !ok {
		t.Error("the handler newbiePage is not registered")
	}
	if _, ok := on.b.sends.hooks["newbieSent"]; !ok {
		t.Error("the sent hook newbieSent is not supplied")
	}
	if len(on.b.errands) != 1 || on.b.errands[0].Name() != "newbie" || on.b.errands[0].Active() {
		t.Fatalf("the errand list holds %v, want the idle newbie errand", on.b.errands)
	}
	if f := on.b.errandFact(); f.Active || f.Town {
		t.Errorf("fact %+v before a visit", f)
	}
	if on.b.statusErrandName() != "" {
		t.Error("the status names the newbie errand")
	}

	off := placesRig(t, places, botclient.FeatureCombat)
	if peek[*newbie.Newbie](off.b, "newbie") != nil || len(off.b.errands) != 0 {
		t.Error("a brain whose set lacks newbie holds one")
	}
	if _, ok := off.b.rules.play["newbie"]; ok {
		t.Error("a row newbie is supplied with the feature off")
	}
	if _, ok := off.b.sends.hooks["newbieSent"]; ok {
		t.Error("a hook newbieSent is supplied with the feature off")
	}
}

// TestNewbieVisitCountsAsAnErrand holds the visit as the kernel reads it: a
// visit under way is an errand that counts and is a town errand (#1519), and Drop of
// the kernel's list ends it.
func TestNewbieVisitCountsAsAnErrand(t *testing.T) {
	r := placesRig(t, []string{"errand", "orders", "newbie"}, botclient.FeatureNewbieGuide)
	r.b.cfg.Persona.Newbie = botclient.NewbiePolicy{MinLevel: 1, MaxLevel: 30, Guides: []int32{30598}}
	r.b.world.Self.Level = 10
	r.b.world.Apply(botclient.NPCInfo{ObjectID: 0x20000001, NPCID: 30598, Pos: botclient.Point{X: 100}}, t0)
	n := peek[*newbie.Newbie](r.b, "newbie")
	if _, ok := n.Rule(t0); !ok {
		t.Fatal("no frame for a guide in sight")
	}
	if f := r.b.errandFact(); !f.Active || f.Name != "newbie" || !f.Town || !slices.Equal(f.Visits, []int32{30598}) {
		t.Errorf("fact %+v, want an active newbie visit that is a town errand", f)
	}
	if r.b.statusErrandName() != "" {
		t.Error("the status names the newbie errand")
	}
	r.b.errands[0].Drop()
	if n.Active() || r.b.errandFact().Active {
		t.Error("Drop left the visit under way")
	}
}
