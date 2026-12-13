package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of what the hunter does with nothing to do: the persona's goal
// and the idle drift.

// waveEmote is the emote id the specs let the hunter play.
const waveEmote int32 = 2

// Features: goal.
//
// A goal set on the hunter's persona, which has none of its own, acts when no
// other rule wants to, and not in a fight.
func TestSpecHunterGoal(t *testing.T) {
	for _, tt := range []struct {
		name  string
		goal  bool
		fight bool
	}{
		{name: "a goal", goal: true},
		{name: "a goal in a fight", goal: true, fight: true},
		{name: "none"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := hunterConfig(t)
			if tt.goal {
				cfg.Persona.Goal = botclient.GoalEmote(waveEmote)
			}
			s := newSpec(t, cfg)
			s.enter(hunter(), wolf(wolfID, 30))
			if tt.fight {
				s.played(time.Second)
				s.feed(hitBy(wolfID)...)
				s.sent = nil
			}
			emotes := countFrames[botwire.ClientRequestSocialAction](s.framesFor(10 * time.Second))
			if want := tt.goal && !tt.fight; (emotes > 0) != want {
				t.Fatalf("%d emotes, want some: %t", emotes, want)
			}
		})
	}
}

// idleRadius is the radius of the hunter's persona, which it drifts within.
const idleRadius int32 = 250

// idler is a hunter that idles at every chance it gets.
func idler(t *testing.T) *spec {
	t.Helper()
	cfg := hunterConfig(t)
	cfg.Persona.IdleChance = 1
	cfg.Persona.Emotes = []int32{waveEmote}
	return newHunter(t, cfg)
}

// Features: idle.
//
// Sitting with nothing to do, an idle hunter stands up.
func TestSpecHunterIdleStandsUp(t *testing.T) {
	s := idler(t)
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botwire.WaitSitting})
	s.want(10*time.Second, "idle", sitToggle)
}

// Features: idle.
//
// With nothing to do the hunter strolls, turns, emotes or sits, near where it
// is; with no chance to idle it does nothing.
func TestSpecHunterIdle(t *testing.T) {
	t.Run("idles", func(t *testing.T) {
		s := idler(t)
		var moves, emotes, sits int
		for range 30 {
			rule, p := s.next(30 * time.Second)
			if rule != "idle" {
				t.Fatalf("frame = rule %q %#v, want rule idle", rule, p)
			}
			switch f := p.(type) {
			case botwire.ClientMoveBackwardToLocation:
				moves++
				slack := idleRadius + 50
				if f.To.X < -slack || f.To.X > slack || f.To.Y < -slack || f.To.Y > slack {
					t.Fatalf("stroll to %+v, want one within %d of where it logged in", f.To, idleRadius)
				}
			case botwire.ClientRequestSocialAction:
				emotes++
				if f.ID != waveEmote {
					t.Fatalf("emote %d, want %d", f.ID, waveEmote)
				}
			case botwire.ClientRequestActionUse:
				sits++
				if f != sitToggle {
					t.Fatalf("frame %#v, want the sit toggle", f)
				}
				s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botwire.WaitSitting})
				s.want(30*time.Second, "idle", sitToggle)
				s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botwire.WaitStanding})
			default:
				t.Fatalf("frame %#v of rule idle", p)
			}
		}
		if moves == 0 || emotes == 0 || sits == 0 {
			t.Fatalf("%d moves, %d emotes, %d sits in 30 idle acts, want some of each", moves, emotes, sits)
		}
	})
	t.Run("never", func(t *testing.T) {
		newHunter(t, hunterConfig(t)).quiet(2 * time.Minute)
	})
}
