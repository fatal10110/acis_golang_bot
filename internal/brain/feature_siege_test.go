package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/siege"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// TestSiegeEntry holds the entry to its form: the feature Siege at the place siege with the tag
// siege, an always part and a wire. The row "siege leave" and every hook of the memory of the
// battlefields (pvp's, combat's, spots' and the walker's) are present whatever the persona names, as
// the present brain's always row and its method calls are; the rows "siege" and "siege fight", the
// handler "siegeWarp" and the sent hook "siegeSent" are the named feature's only.
func TestSiegeEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "siege" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureSiege || entry.always == nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"siege"}) {
		t.Fatalf("the table holds %+v for siege, want the Siege feature with an always part, a wire and the tag siege", entry)
	}
	hooks := func(r *rig) (set, unset []string) {
		ph, ch, sh := peek[*pvp.Pvp](r.b, "pvp").Hooks(), peek[*combat.Combat](r.b, "combat").Hooks(), peek[*spots.Spots](r.b, "spots").Hooks()
		for name, ok := range map[string]bool{
			"pvp.FieldHolds": ph.FieldHolds != nil, "pvp.FieldSeen": ph.FieldSeen != nil, "pvp.SameField": ph.SameField != nil,
			"pvp.SiegeAlly": ph.SiegeAlly != nil, "pvp.SiegeFoe": ph.SiegeFoe != nil, "pvp.CombatZone": ph.CombatZone != nil,
			"pvp.SiegeDied": ph.SiegeDied != nil, "combat.SameField": ch.SameField != nil, "combat.SiegeAlly": ch.SiegeAlly != nil,
			"spots.SiegeBlocks": sh.SiegeBlocks != nil, "walker.SiegeArea": r.b.walkHooks().SiegeArea != nil,
		} {
			if ok {
				set = append(set, name)
			} else {
				unset = append(unset, name)
			}
		}
		return set, unset
	}

	on := placesRig(t, everyPlace(), namesAll(t)...)
	if peek[*siege.Siege](on.b, "siege") == nil {
		t.Fatal("the persona names siege and the brain holds none")
	}
	for _, name := range []string{"siege leave", "siege", "siege fight"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %q is supplied", name)
		}
	}
	if _, ok := on.b.lists.handlers["siegeWarp"]; !ok {
		t.Error("no handler siegeWarp")
	}
	hook, ok := on.b.sends.hooks["siegeSent"]
	if !ok || !hook.reads(botclient.ActSiegeList) || hook.reads(botclient.ActBypass) {
		t.Errorf("the hook \"siegeSent\" is %+v, want one reading the list requests only", hook)
	}
	if _, unset := hooks(on); len(unset) != 0 {
		t.Errorf("hooks of the siege not set: %v", unset)
	}

	// The always part: the row and the field hooks are there with the feature off, the value is not.
	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureSiege)...)
	if peek[*siege.Siege](off.b, "siege") != nil {
		t.Error("a brain whose set lacks siege holds one")
	}
	if _, ok := off.b.rules.play["siege leave"]; !ok {
		t.Error("the row \"siege leave\" is not supplied with the feature off (it is always on)")
	}
	for _, name := range []string{"siege", "siege fight"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %q is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.lists.handlers["siegeWarp"]; ok {
		t.Error("the handler siegeWarp is supplied with the feature off")
	}
	if _, ok := off.b.sends.hooks["siegeSent"]; ok {
		t.Error("the hook \"siegeSent\" is supplied with the feature off")
	}
	if _, unset := hooks(off); len(unset) != 0 {
		t.Errorf("hooks of the memory of the battlefields not set with the feature off: %v", unset)
	}
}

// TestSiegeMemoryOfASetThatDoesNotNameIt: a set that does not name the siege still keeps the
// battlefields a combat-zone notice showed running (pvp's world model calls the always part's hook),
// so the fight rule and the duel ground read them, and the bot takes no part in one.
func TestSiegeMemoryOfASetThatDoesNotNameIt(t *testing.T) {
	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureSiege)...)
	p := peek[*pvp.Pvp](off.b, "pvp")
	now := t0.Add(time.Second)
	// No travel map: no zone to be inside, so the notice is ignored and nothing is blocked.
	p.Keep(botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}, now)
	if p.Hooks().FieldSeen(botclient.Point{}, now) || p.Hooks().FieldHolds(botclient.Point{}, now) || p.Hooks().SiegeFoe(1, now) {
		t.Error("a set with no travel map keeps a battlefield")
	}
}
