package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestCall: why the preset holds the bot out of its farming phase, in the order of
// the present partyCall.
func TestCall(t *testing.T) {
	huntFoe := int32(0x30000300)
	tests := []struct {
		name  string
		setup func(r *rig)
		want  string
	}{
		{"farming", func(*rig) {}, ""},
		{"a store left open", func(r *rig) { r.w.Self.StoreType = 1 }, "store"},
		{"a store opening", func(r *rig) { r.p.Hooks().StoreOpen = func() bool { return true } }, "store"},
		{"a workshop's town spell", func(r *rig) { r.p.Hooks().WorkshopCall = func(time.Time) bool { return true } }, "town spell"},
		{"an arena trip", func(r *rig) { r.p.Hooks().ArenaTrip = func() bool { return true } }, "arena"},
		{"store before arena", func(r *rig) {
			r.w.Self.StoreType = 1
			r.p.Hooks().ArenaTrip = func() bool { return true }
		}, "store"},
		{"a hunt, its foe the target", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.w.Target = huntFoe
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, 0 }
		}, "hunt"},
		{"a hunt, its foe attacked", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, huntFoe }
		}, "hunt"},
		{"a hunt, its foe out of sight", func(r *rig) {
			r.w.Target = huntFoe
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, huntFoe }
		}, ""},
		{"a hunt, its foe dead", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.w.Object(huntFoe).Dead = true
			r.w.Target = huntFoe
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, 0 }
		}, ""},
		{"a hunt with another target", func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: huntFoe, Name: "Foe"}, t0)
			r.p.Hooks().Hunted = func() (int32, int32) { return huntFoe, 0 }
		}, ""},
		{"nobody hunted", func(r *rig) { r.p.Hooks().Hunted = func() (int32, int32) { return 0, 0 } }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.setup(r)
			if got := r.p.Call(at(time.Second)); got != tt.want {
				t.Errorf("Call = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestCarryTripOff: without a trip under way, a leader of bots carrying nobody and a
// bot in no party carry no trip; the trip's own state is trip's.
func TestCarryTripOff(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel"))
	r.w.Apply(window(selfID, abelID), t0)
	if r.p.CarryTrip() {
		t.Error("a leader with no trip carries one")
	}
}

// TestCallDuel: a duel in any phase holds the bot out of its farming phase, a bot with
// no pvp never is in one.
func TestCallDuel(t *testing.T) {
	r := newRig(t)
	pv := pvp.New(pvp.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	p := New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Pvp: pv})
	if got := p.Call(at(time.Second)); got != "" {
		t.Fatalf("Call = %q before a duel, want none", got)
	}
	for _, ev := range []botclient.Event{botclient.ExDuelReady{}, botclient.ExDuelStart{}} {
		r.w.Apply(ev, at(2*time.Second))
		pv.Keep(ev, at(2*time.Second))
	}
	if pv.Duel(at(2*time.Second)).Phase == pvp.DuelIdle {
		t.Fatal("the duel did not start")
	}
	if got := p.Call(at(2 * time.Second)); got != "duel" {
		t.Errorf("Call = %q in a duel, want duel", got)
	}
}
