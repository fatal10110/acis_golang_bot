package botclient_test

// A song or dance is recast with SongRebuffBefore (10 s) left, any other buff
// with RebuffBefore (1 min): a 2 minute song recast every minute doubled its
// MP (#1239). Rule "rebuff" renews it out of combat.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Features: rebuff.
//
// A song with more than the margin left is not recast, and is recast once it
// has less; a buff that is not a song is recast with under a minute left, and
// the margin is the persona's.
func TestSpecRebuffSongMargin(t *testing.T) {
	const song = botclient.SkillSongOfWarding
	for _, tc := range []struct {
		name  string
		dance bool
		left  time.Duration
		set   func(p *botclient.Persona)
		// wait is how long the bot holds the cast back: it goes out then.
		wait time.Duration
	}{
		{"a song with 40 s left", true, 40 * time.Second, nil, 30 * time.Second},
		{"a song with 11 s left", true, 11 * time.Second, nil, time.Second},
		{"a song with 9 s left", true, 9 * time.Second, nil, 0},
		{"a song with the margin of the persona", true, 40 * time.Second, func(p *botclient.Persona) { p.SongRebuffBefore = 45 * time.Second }, 0},
		{"a song with no margin ends first", true, 40 * time.Second, func(p *botclient.Persona) { p.SongRebuffBefore = 0 }, 40 * time.Second},
		{"another buff with 40 s left", false, 40 * time.Second, nil, 0},
		{"another buff with 70 s left", false, 70 * time.Second, nil, 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Role = botclient.RoleSupport
			cfg.Travel = botclient.RebuffTravel(map[int32]datapack.Skill{song: {Target: "PARTY", MPConsume: 10, Dance: tc.dance}})
			if tc.set != nil {
				tc.set(&cfg.Persona)
			}
			s := newSpec(t, cfg)
			s.enter(me(botclient.ClassSwordSinger, 50, 0), knows(song),
				botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: song, Level: 1, Left: tc.left}}})
			// The cast is not before the wait, less a second the bot's decisions
			// are apart, and is by it.
			if tc.wait > time.Second && s.says(tc.wait-time.Second, castOf(song)) {
				t.Fatalf("recast within %s of %s left", tc.wait-time.Second, tc.left)
			}
			s.castWithin(2*time.Second+time.Second, song)
		})
	}
}
