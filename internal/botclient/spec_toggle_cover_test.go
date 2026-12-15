package botclient_test

// A draining combat toggle goes on at engage only where the class's
// regeneration covers its drain (#1240): a toggle that does not is left off,
// so the fight does not burn the pool down to the toggle's MPAbove for the
// rest to refill. A warrior's Accuracy drains 0.96 MP a second, which a
// standing warrior regenerates from level 31; its Vicious Stance drains 2.9 at
// level 39, which no level of its row covers (toggle_cover_table.go).

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: toggles.
//
// At engage the bot turns on the toggles its regeneration covers, and only
// those; one already on stays on in the fight.
func TestSpecToggleCover(t *testing.T) {
	const accuracy, vicious = botclient.SkillAccuracy, botclient.SkillViciousStance
	on := func(id int32) botclient.AbnormalStatusUpdate {
		return botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: id, Level: 1, Permanent: true}}}
	}
	for _, tc := range []struct {
		name  string
		level int32
		burst []botclient.Event
		casts []int32
	}{
		{"neither is covered at level 30", 30, nil, nil},
		{"Accuracy is covered from level 31", 31, nil, []int32{accuracy}},
		{"Vicious Stance is covered at no level", 39, nil, []int32{accuracy}},
		{"a toggle on stays on", 30, []botclient.Event{on(accuracy)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Role = botclient.RoleDamage
			cfg.Nav = botclient.FixtureNav(t)
			s := newSpec(t, cfg)
			s.enter(append([]botclient.Event{me(botclient.ClassWarrior, tc.level, 0), knows(accuracy, vicious), restWolfAt(50)}, tc.burst...)...)
			s.feed(vitals(100, 100))
			s.feed(append(hitBy(restWolf), botclient.MyTargetSelected{ObjectID: restWolf})...)
			var casts []int32
			for range 4 {
				for _, p := range s.framesFor(time.Second) {
					p, ok := p.(botwire.ClientRequestMagicSkillUse)
					if !ok || slices.Contains(casts, p.SkillID) {
						continue
					}
					casts = append(casts, p.SkillID)
					// The server takes the cast, which frees the next one.
					s.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: p.SkillID, Level: 1}, on(p.SkillID))
				}
			}
			if !slices.Equal(casts, tc.casts) {
				t.Fatalf("casts %v, want %v", casts, tc.casts)
			}
		})
	}
}
