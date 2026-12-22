package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// killedBy has the bot die to monster id of template npc at now.
func (r *rig) killedBy(id, npc int32, now time.Time) {
	r.t.Helper()
	r.monster(id, npc, 50, now)
	r.die(now)
	r.w.Apply(botclient.Revive{ObjectID: selfID}, now.Add(time.Second))
}

// TestBreaker holds the repeated-death breaker (#773): DeathRun deaths within
// DeathWindow, or one at a death penalty of DeathPenalty or more, and a bot
// with no death in the window or no window is never held.
func TestBreaker(t *testing.T) {
	for _, tt := range []struct {
		name     string
		window   time.Duration
		run      int
		penalty  int32
		deaths   []time.Duration
		penalty0 int32
		now      time.Duration
		want     bool
	}{
		{"no window", 0, 2, 0, []time.Duration{0, time.Minute}, 0, 2 * time.Minute, false},
		{"no death", time.Hour, 2, 0, nil, 0, time.Minute, false},
		{"one death below the run", time.Hour, 2, 0, []time.Duration{0}, 0, time.Minute, false},
		{"the run", time.Hour, 2, 0, []time.Duration{0, 10 * time.Minute}, 0, 20 * time.Minute, true},
		{"the run's first aged out", time.Hour, 2, 0, []time.Duration{0, 50 * time.Minute}, 0, 70 * time.Minute, false},
		{"a penalty at one death", time.Hour, 3, 2, []time.Duration{0}, 2, time.Minute, true},
		{"a penalty under the bound", time.Hour, 3, 2, []time.Duration{0}, 1, time.Minute, false},
		{"a penalty with no death", time.Hour, 3, 2, nil, 5, time.Minute, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.persona.Spots.DeathWindow, r.persona.Spots.DeathRun, r.persona.Spots.DeathPenalty = tt.window, tt.run, tt.penalty
			r.settle()
			for _, at := range tt.deaths {
				r.killedBy(wolfID, wolfNPC, t0.Add(at))
			}
			r.w.Self.DeathPenalty = tt.penalty0
			if got := r.d.Broke(t0.Add(tt.now)); got != tt.want {
				t.Errorf("Broke = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBreakerSkipsEntry holds the breaker to the bot's own deaths of the
// session: a death it entered the world with is none, nor is one of a Die for
// a bot already dead.
func TestBreakerSkipsEntry(t *testing.T) {
	r := newRig(t)
	r.persona.Spots.DeathRun = 1
	r.die(t0) // before the first decision: the bot entered dead
	if r.d.Broke(at(time.Second)) {
		t.Fatal("the death the bot entered the world with is counted")
	}
	r.w.Apply(botclient.Revive{ObjectID: selfID}, at(time.Second))
	r.settle()
	r.die(at(time.Minute))
	r.die(at(time.Minute + time.Second)) // a Die for a bot already dead
	if !r.d.Broke(at(2 * time.Minute)) {
		t.Fatal("a death after the first decision is not counted")
	}
	if n := len(r.d.deaths); n != 1 {
		t.Errorf("%d deaths kept, want one", n)
	}
}

// TestBreakerWindow holds the record to a window's deaths at most.
func TestBreakerWindow(t *testing.T) {
	r := newRig(t)
	r.settle()
	r.persona.Spots.DeathWindow = 10 * time.Minute
	for i := range 5 {
		r.killedBy(wolfID, wolfNPC, at(time.Duration(i)*8*time.Minute))
	}
	if n := len(r.d.deaths); n != 2 {
		t.Errorf("%d deaths kept, want the window's two", n)
	}
}

// TestShuns holds the monster the bot is kept off: one that killed it within
// the window while the breaker holds, and no other.
func TestShuns(t *testing.T) {
	r := newRig(t)
	r.persona.Spots.DeathRun = 2
	r.settle()
	r.killedBy(wolfID, wolfNPC, t0)
	if r.d.Shuns(wolfNPC, at(time.Minute)) {
		t.Error("shunned with the breaker not broken")
	}
	r.killedBy(boarID, boarNPC, at(2*time.Minute))
	for _, tt := range []struct {
		npc  int32
		now  time.Duration
		want bool
	}{
		{wolfNPC, 3 * time.Minute, true},
		{boarNPC, 3 * time.Minute, true},
		{20003, 3 * time.Minute, false},
		{0, 3 * time.Minute, false},
		{wolfNPC, 2 * time.Hour, false},
	} {
		if got := r.d.Shuns(tt.npc, at(tt.now)); got != tt.want {
			t.Errorf("Shuns(%d, %s) = %v, want %v", tt.npc, tt.now, got, tt.want)
		}
	}
}

// TestBars holds the spots the breaker bars: with it not broken none; broken,
// a spot that spawns a monster that killed the bot in its Monsters or its
// Mobs, and every other spot too while nothing judges that the bot clears it
// (no spots feature, or one that cannot price the fight).
func TestBars(t *testing.T) {
	r := newRig(t)
	r.persona.Spots.DeathRun = 1
	r.settle()
	wolves := &datapack.Spot{Maker: "wolves", Monsters: []datapack.Mob{{NPCID: wolfNPC}}}
	boars := &datapack.Spot{Maker: "boars", Mobs: []datapack.Mob{{NPCID: boarNPC}}}
	if r.d.Bars(wolves, t0) {
		t.Error("a spot is barred with no death")
	}
	r.killedBy(wolfID, wolfNPC, t0)
	now := at(time.Minute)
	if !r.d.Bars(wolves, now) {
		t.Error("the spot of the monster that killed the bot is not barred")
	}
	if !r.d.Bars(boars, now) {
		t.Error("a spot the bot cannot be judged to clear is not barred")
	}
	if r.d.Bars(nil, now) {
		t.Error("no spot is barred")
	}
	if r.d.Bars(wolves, at(2*time.Hour)) {
		t.Error("a spot is barred once the window passed")
	}
}
