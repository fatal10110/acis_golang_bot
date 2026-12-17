package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: gear, combat.
//
// The bot holds what the server defers during an attack for as long as its
// held weapon's swing lasts: the attack time for a single hit, three
// quarters of it for a dual, and the attack time for a bow, whose reuse the
// server only holds the next attack for. At attack speed 50 the attack time
// is 10 s.
func TestSpecSwingLastsByHeldWeapon(t *testing.T) {
	const (
		weaponObj int32 = 0x30000201
		shirtObj  int32 = 0x30000202
		targetID  int32 = 0x20000001
	)
	// late is how long after the swing's end the timer may take to act.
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
		{name: "a bow, not its reuse", weapon: botclient.ShortBowTemplate, part: botclient.BothHandsSlot, swing: 10 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Travel = botclient.SwingTravel()
			s := newSpec(t, cfg)
			ui := me(0, 20, 0)
			ui.PAtkSpd = 50
			s.enter(ui, botclient.ItemList{Items: []botclient.Item{
				{ObjectID: weaponObj, TemplateID: tt.weapon, Count: 1, Equipped: true, BodySlot: tt.part},
			}})
			s.played(5 * time.Second)

			swung := s.now
			s.feed(
				botclient.Attack{AttackerID: selfID, Hits: []botclient.AttackHit{{TargetID: targetID}}},
				botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{
					ObjectID: shirtObj, TemplateID: botclient.SwingShirt, Count: 1, BodySlot: botclient.ChestSlot,
				}}}},
			)
			for {
				_, p := s.next(tt.swing + late)
				if p != (botwire.ClientUseItem{ObjectID: shirtObj}) {
					continue
				}
				if took := s.now.Sub(swung); took < tt.swing || took >= tt.swing+late {
					t.Fatalf("put the shirt on %s after the swing started, want within %s of %s", took, late, tt.swing)
				}
				return
			}
		})
	}
}
