package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The hunter has no gear feature, so what it holds for the swing of its own weapon is
// the world's, not the gear errand's (TestSpecSwingLastsByHeldWeapon plays the errand).

func init() {
	registerSpecs(TestSpecHunterWaitsOutTheHeldSwing)
}

// Features: spots.
//
// A hunter that swings does not walk until the swing is over, and the swing is the
// weapon it holds: a single hit and a bow's take the attack time, a dual's three quarters
// of it, whether the bot has the gear feature or not. At attack speed 50 the attack time
// is 10 s.
func TestSpecHunterWaitsOutTheHeldSwing(t *testing.T) {
	const (
		weaponObj int32 = 0x30000201
		targetID  int32 = 0x20000001
		spotX     int32 = 700
	)
	// late is how long after the swing's end the walk may take to start.
	const late = time.Second
	for _, tt := range []struct {
		name   string
		weapon int32
		part   int32
		swing  time.Duration
	}{
		{name: "a sword", weapon: botclient.SwingSword, part: botclient.RightHandSlot, swing: 10 * time.Second},
		{name: "a dual sword", weapon: botclient.DualSwordTemplate, part: botclient.BothHandsSlot, swing: 7500 * time.Millisecond},
		{name: "dual fists", weapon: botclient.SwingDualFists, part: botclient.BothHandsSlot, swing: 7500 * time.Millisecond},
		{name: "a bow", weapon: botclient.ShortBowTemplate, part: botclient.BothHandsSlot, swing: 10 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := onSpots(t, spotAt("near", spotX, 18, 22))
			cfg.Travel = botclient.SwingFixtureTravel()
			s := newSpec(t, cfg)
			ui := hunter()
			ui.PAtkSpd = 50
			s.enter(ui, botclient.ItemList{Items: []botclient.Item{
				{ObjectID: weaponObj, TemplateID: tt.weapon, Count: 1, Equipped: true, BodySlot: tt.part},
			}})
			s.feed(botclient.Attack{AttackerID: selfID, Hits: []botclient.AttackHit{{TargetID: targetID}}})
			swung := s.now
			for {
				rule, p := s.next(tt.swing + late)
				took := s.now.Sub(swung)
				if _, ok := p.(botwire.ClientMoveBackwardToLocation); !ok || rule != "spot" {
					if took >= tt.swing+late {
						t.Fatalf("no walk to the spot %s after the swing started, want within %s of %s", took, late, tt.swing)
					}
					continue
				}
				if took < tt.swing || took >= tt.swing+late {
					t.Fatalf("walked to the spot %s after the swing started, want within %s of %s", took, late, tt.swing)
				}
				return
			}
		})
	}
}
