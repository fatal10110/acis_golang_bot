package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/olympiad"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestOlympiadEntry holds the entry to its form: the feature Olympiad at the place olympiad with the
// tag olympiad; on, the rows "olympiad", "olympiad wait" and "olympiad entry", the sent hook of the
// manager's clicks and links and every hook it owns of combat, pvp and the class change are set, and
// pvp's events reach it; off, none of them is.
func TestOlympiadEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "olympiad" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureOlympiad || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"olympiad"}) {
		t.Fatalf("the table holds %+v for olympiad, want the Olympiad feature, no always part, a wire and the tag olympiad", entry)
	}
	on := placesRig(t, everyPlace(), namesAll(t)...)
	o := peek[*olympiad.Olympiad](on.b, "olympiad")
	if o == nil {
		t.Fatal("the persona names olympiad and the brain holds none")
	}
	for _, name := range []string{"olympiad", "olympiad wait", "olympiad entry"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %q is supplied", name)
		}
	}
	hook, ok := on.b.sends.hooks["olympiadSent"]
	if !ok || !hook.reads(botclient.ActBypass) || !hook.reads(botclient.ActTalk) || !hook.reads(botclient.ActSelect) || hook.reads(botclient.ActCast) {
		t.Errorf("the hook \"olympiadSent\" is %+v, want one reading the clicks and the bypasses", hook)
	}
	ch, ph := peek[*combat.Combat](on.b, "combat").Hooks(), peek[*pvp.Pvp](on.b, "pvp").Hooks()
	if ch.InOlympiad == nil || ch.OlympiadFoe == nil || ph.InOlympiad == nil || ph.OlympiadFoe == nil {
		t.Errorf("InOlympiad and OlympiadFoe of combat and pvp are not all set: %v %v %v %v",
			ch.InOlympiad != nil, ch.OlympiadFoe != nil, ph.InOlympiad != nil, ph.OlympiadFoe != nil)
	}
	if peek[*classchange.ClassChange](on.b, "classchange").Hooks().NobleDue == nil {
		t.Error("the class change's NobleDue is not set")
	}
	// pvp's world model keeps the Olympiad's events: a call to a stadium puts the bot in the match
	// combat and pvp ask about.
	now := t0.Add(time.Second)
	peek[*pvp.Pvp](on.b, "pvp").Keep(botclient.SystemMessage{ID: 1492, Number: 30}, now)
	if !o.InOlympiad(now) || !ch.InOlympiad(now) || !ph.InOlympiad(now) {
		t.Error("a call to a stadium is not seen by the Olympiad, combat and pvp")
	}

	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureOlympiad)...)
	if peek[*olympiad.Olympiad](off.b, "olympiad") != nil {
		t.Error("a brain whose set lacks olympiad holds one")
	}
	for _, name := range []string{"olympiad", "olympiad wait", "olympiad entry"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %q is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.sends.hooks["olympiadSent"]; ok {
		t.Error("the hook \"olympiadSent\" is supplied with the feature off")
	}
	ch, ph = peek[*combat.Combat](off.b, "combat").Hooks(), peek[*pvp.Pvp](off.b, "pvp").Hooks()
	if ch.InOlympiad != nil || ch.OlympiadFoe != nil || ph.InOlympiad != nil || ph.OlympiadFoe != nil {
		t.Error("an Olympiad hook of combat or pvp is set with the feature off")
	}
	if peek[*classchange.ClassChange](off.b, "classchange").Hooks().NobleDue != nil {
		t.Error("the class change's NobleDue is set with the feature off")
	}
}
