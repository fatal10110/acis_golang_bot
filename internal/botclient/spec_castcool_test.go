package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: combat, gear.
//
// The bot is casting through its cast's cool time as well as to its hit: the
// server holds a player caster for it, answers an action sent in it
// ActionFailed and runs it at its end (cast/controller.go buildPlan,
// CastingNow). It waits the cool out only for a cast whose hit time is over
// 410 ms, scales it by attack speed as it does the hit time unless the
// skill's hit time is static, and acts at once after one with no cool time.
func TestSpecCastCoolHoldsTheBot(t *testing.T) {
	const shirtObj int32 = 0x30000202
	// late is how long after the cast's end the timer may take to act.
	const late = 2 * time.Second
	for _, tt := range []struct {
		name      string
		hit, cool time.Duration // the skill's template times
		static    bool
		atkSpd    int32
		sent      time.Duration // the hit time the MagicSkillUse carries
		busy      time.Duration // how long the bot is casting
	}{
		{name: "a cool time after a long hit", hit: 2 * time.Second, cool: 10 * time.Second, atkSpd: 333, sent: 2 * time.Second, busy: 12 * time.Second},
		{name: "a cool time scaled by attack speed", hit: 4 * time.Second, cool: 20 * time.Second, atkSpd: 666, sent: 2 * time.Second, busy: 12 * time.Second},
		{name: "a static cast stays as it is", hit: 2 * time.Second, cool: 10 * time.Second, static: true, atkSpd: 666, sent: 2 * time.Second, busy: 12 * time.Second},
		{name: "no cool time after a short hit", hit: 300 * time.Millisecond, cool: 10 * time.Second, atkSpd: 333, sent: 300 * time.Millisecond, busy: 300 * time.Millisecond},
		{name: "a long hit with no cool time", hit: 2 * time.Second, atkSpd: 333, sent: 2 * time.Second, busy: 2 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Travel = botclient.CastCoolTravel(tt.hit, tt.cool, tt.static)
			s := newSpec(t, cfg)
			ui := me(0, 20, 0)
			ui.PAtkSpd = tt.atkSpd
			s.enter(ui, botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.CoolSkill, Level: 1}}})
			s.played(5 * time.Second)

			cast := s.now
			s.feed(
				botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: botclient.CoolSkill, Level: 1, HitTime: tt.sent},
				botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{
					ObjectID: shirtObj, TemplateID: botclient.CoolShirt, Count: 1, BodySlot: botclient.ChestSlot,
				}}}},
			)
			for {
				_, p := s.next(tt.busy + late)
				if p != (botwire.ClientUseItem{ObjectID: shirtObj}) {
					continue
				}
				if took := s.now.Sub(cast); took < tt.busy || took >= tt.busy+late {
					t.Fatalf("put the shirt on %s after the cast started, want within %s of %s", took, late, tt.busy)
				}
				return
			}
		})
	}
}
