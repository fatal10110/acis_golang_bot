package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDuelAnswerSent: the first answer closes the open challenge; a decline of a
// challenge the bot did not make drops its duel record, an acceptance keeps it,
// and a challenge of the bot's own stays (its answer is the other side's).
func TestDuelAnswerSent(t *testing.T) {
	var yes, no Action
	yes.SetYes(true)
	for _, tt := range []struct {
		name      string
		answer    Action
		challenge bool
		want      DuelPhase
	}{
		{"a decline", no, false, DuelIdle},
		{"an acceptance", yes, false, DuelAsked},
		{"a decline while the bot's own challenge is out", no, true, DuelAsked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
			r.feed(botclient.ExDuelAskStart{Requester: foeName}, t0)
			r.p.DuelRef(t0).Challenged = tt.challenge
			r.p.DuelAnswerSent(tt.answer, at(time.Second))
			if got, _, _ := r.p.Asked(); !got.IsZero() {
				t.Error("the challenge is open after the answer")
			}
			if d := r.p.Duel(at(time.Second)); d.Phase != tt.want {
				t.Errorf("the duel is %v after the answer, want %v", d.Phase, tt.want)
			}
		})
	}
}

// TestFreshFight: a player's layer record starts afresh; an object out of sight is
// no one's.
func TestFreshFight(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	rec := r.p.Opponent(foeID)
	rec.fight.resists = map[int32]int{windStrike: 2}
	r.p.FreshFight(foeID)
	if len(rec.fight.resists) != 0 {
		t.Error("the fight record kept its resists")
	}
	r.p.FreshFight(thirdID)
}

// TestArenaTripActive: the trip is the arena feature's hook; none is no trip.
func TestArenaTripActive(t *testing.T) {
	if r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{}); r.p.ArenaTripActive() {
		t.Error("a trip is under way with no arena hook")
	}
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{ArenaActive: func() bool { return true }})
	if !r.p.ArenaTripActive() {
		t.Error("no trip with the arena hook set")
	}
}

// TestDuelGroundAt: a duellist may stand anywhere but in a peace, town, Derby,
// arena or no-restart zone, in the water, or in the battlefield of a running
// siege; with no travel map only the siege holds.
func TestDuelGroundAt(t *testing.T) {
	in := box(-100, 100, -100, 100)
	pt := Point{}
	for _, tt := range []struct {
		name  string
		z     zones
		field bool
		want  bool
	}{
		{"open ground", zones{}, false, true},
		{"a peace zone", zones{peace: []datapack.Zone{in}}, false, false},
		{"a town", zones{towns: []datapack.Zone{in}}, false, false},
		{"a Derby track", zones{derby: []datapack.Zone{in}}, false, false},
		{"an arena", zones{arenas: []datapack.Zone{in}}, false, false},
		{"a siege zone the bot saw no siege in", zones{sieges: []datapack.Zone{in}}, false, true},
		{"the zone of a siege the bot saw run", zones{}, true, false},
		{"a zone beside", zones{peace: []datapack.Zone{box(500, 600, 500, 600)}}, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{}, tt.z, Hooks{FieldSeen: func(Point, time.Time) bool { return tt.field }})
			if got := r.p.DuelGroundAt(pt, t0); got != tt.want {
				t.Errorf("DuelGroundAt = %v, want %v", got, tt.want)
			}
		})
	}
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.cfg.Travel = nil
	if !r.p.DuelGroundAt(pt, t0) {
		t.Error("no travel map and no siege forbids ground")
	}
}

// TestAskOpen holds the window of an open challenge to the one the duel record
// drops it at.
func TestAskOpen(t *testing.T) {
	if AskOpen != duelAskOpen {
		t.Errorf("AskOpen = %v, want %v", AskOpen, duelAskOpen)
	}
}
