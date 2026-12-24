package arena

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestFirstLook: the first look arms the first trip arenaFirst later, or, with no delay set, arenaEvery
// give or take arenaJitter; no frame goes, and a bot out of Arenas mode, or with no travel map, never arms one.
func TestFirstLook(t *testing.T) {
	r := newRig(t, 10*time.Minute)
	if _, ok := r.a.Rule(t0); ok || !r.a.t.due.Equal(at(10*time.Minute)) {
		t.Errorf("the first look armed %v, want 10 minutes", r.a.t.due.Sub(t0))
	}
	for i := range 20 {
		r := newRig(t, 0)
		now := at(time.Duration(i) * time.Second)
		r.a.Rule(now)
		if d := r.a.t.due.Sub(now); d < arenaEvery-arenaJitter || d > arenaEvery+arenaJitter {
			t.Fatalf("a drawn trip is %v away, want %v give or take %v", d, arenaEvery, arenaJitter)
		}
	}
	off := newRig(t, 10*time.Minute)
	off.persona.PvP.Arenas = false
	off.a.Rule(t0)
	none := newRig(t, 10*time.Minute)
	none.cfg.Travel = nil
	none.a.Rule(t0)
	if !off.a.t.due.IsZero() || !none.a.t.due.IsZero() {
		t.Error("a bot that may not go to an arena armed a trip")
	}
}

// TestNeedsTheBotFree: a due trip does not start for a bot that holds no spot (nothing is farmed), however
// long it waits; the rules of an idle arena match nothing.
func TestNeedsTheBotFree(t *testing.T) {
	r := newRig(t, time.Minute)
	r.a.Rule(t0)
	if _, ok := r.a.Rule(at(time.Hour)); ok || r.a.Active() {
		t.Error("a trip started for a bot that farms no spot")
	}
	if _, ok := r.a.LeaveRule(at(time.Hour)); ok {
		t.Error("the leave rule matches on no trip")
	}
	if _, ok := r.a.FightRule(at(time.Hour)); ok {
		t.Error("the fight rule matches on no trip")
	}
}

// TestWarped: the bot's own loading-screen teleport ends the trip and arms the next, unless it is the
// gatekeeper trip's landing, the restart after a death that keeps the trip, or a correction in place.
func TestWarped(t *testing.T) {
	started := func() *rig {
		r := newRig(t, time.Minute)
		r.a.t = tripState{due: at(time.Hour), since: t0, arena: 1}
		return r
	}
	now := at(time.Minute)

	r := started()
	r.a.Warped(true, now, false)
	if !r.a.Active() {
		t.Error("a correction in place ended the trip")
	}

	r = started()
	r.a.t.gate = true
	r.a.Warped(false, now, true)
	if !r.a.Active() || !r.a.t.gate {
		t.Error("the gatekeeper trip's landing ended the trip")
	}

	r = started()
	r.a.Warped(false, now, false)
	if r.a.Active() || r.a.t.due.Before(now.Add(arenaEvery-arenaJitter)) {
		t.Errorf("a restart left the trip on or its next due at %v", r.a.t.due.Sub(now))
	}

	r = started()
	r.a.Died()
	r.a.t.gate, r.a.t.gated, r.a.t.leaving, r.a.t.stopAt, r.a.t.alone = true, true, true, t0, t0
	r.a.Warped(false, now, false)
	if !r.a.Active() || r.a.t.died || r.a.t.gate || r.a.t.gated || r.a.t.leaving || !r.a.t.stopAt.IsZero() || !r.a.t.alone.IsZero() {
		t.Errorf("the restart after a death that keeps the trip left %+v", r.a.t)
	}

	r = newRig(t, time.Minute)
	r.a.Warped(false, now, false)
	if !r.a.t.due.IsZero() {
		t.Error("a teleport of a bot on no trip armed one")
	}
}

// TestOver: the stay is over after arenaStay inside, or arenaAlone alone there, and never before the bot
// got inside.
func TestOver(t *testing.T) {
	for _, tt := range []struct {
		name         string
		inside, solo time.Time
		now          time.Duration
		want         bool
	}{
		{"not inside yet", time.Time{}, time.Time{}, time.Hour, false},
		{"just inside", t0, time.Time{}, time.Minute, false},
		{"the whole stay", t0, time.Time{}, arenaStay, true},
		{"alone a short while", t0, at(time.Minute), 2 * time.Minute, false},
		{"alone long enough", t0, at(time.Minute), time.Minute + arenaAlone, true},
	} {
		r := newRig(t, time.Minute)
		r.a.t = tripState{since: t0, arena: 1, inside: tt.inside, alone: tt.solo}
		if got := r.a.over(at(tt.now)); got != tt.want {
			t.Errorf("%s: over = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestPicks: the nearest arena is the one whose middle lies nearest; the deepest the one farthest from its
// edge.
func TestPicks(t *testing.T) {
	small, big := box(3000, 4000), box(8000, 12000)
	r := newRig(t, time.Minute, small, big)
	if i, mid := r.a.nearest(botclient.Point{X: 5000}); i != 1 || mid.X != 3500 {
		t.Errorf("nearest = %d at %v, want arena 1 at 3500", i, mid)
	}
	if i, mid := r.a.nearest(botclient.Point{X: 9000}); i != 2 || mid.X != 10000 {
		t.Errorf("nearest = %d at %v, want arena 2 at 10000", i, mid)
	}
	if i, mid := r.a.deepest(7); i != 2 || mid.X != 10000 || mid.Z != 7 {
		t.Errorf("deepest = %d at %v, want arena 2 at 10000, height 7", i, mid)
	}
}
