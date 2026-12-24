package olympiad

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// unregistering is a rig whose bot sent OlympiadNoble 1 once its wait was over, and
// awaits the answer; later is the time it sent it.
func unregistering(t *testing.T) (r *rig, later time.Time) {
	t.Helper()
	r = registered(t)
	later = at(time.Second + r.persona.Olympiad.Wait)
	if a, ok := r.entry(later); !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("frame = %v %v, want a talk to the manager", a.Kind(), ok)
	}
	r.page(later, "OlympiadNoble 1", "OlympiadNoble 5")
	if a, ok := r.entry(later); !ok || a.Kind() != botclient.ActBypass {
		t.Fatalf("frame = %v %v, want the unregistration's bypass", a.Kind(), ok)
	}
	return r, later
}

// TestUnregistrationFailures: a refusal of OlympiadNoble 1 (1651, 1674), a refusing page
// to it and no answer to it each take the bot off the list and have it farm a Wait, and none
// stops the day's registrations, which only the registration's own failures do.
func TestUnregistrationFailures(t *testing.T) {
	for _, tt := range []struct {
		name string
		fail func(r *rig, later time.Time)
	}{
		{"1651", func(r *rig, later time.Time) {
			r.feed(botclient.SystemMessage{ID: msgOlympiadNotRunning}, later.Add(time.Second))
		}},
		{"1674", func(r *rig, later time.Time) {
			r.feed(botclient.SystemMessage{ID: msgOlympiadNoblesse}, later.Add(time.Second))
		}},
		{"a page", func(r *rig, later time.Time) { r.page(later.Add(time.Second)) }},
		{"no answer", func(r *rig, later time.Time) {
			if _, ok := r.entry(later.Add(time.Second)); !ok {
				t.Error("the wait for the answer does not hold")
			}
			if _, ok := r.entry(later.Add(10 * time.Second)); ok {
				t.Error("a decision with no answer")
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, later := unregistering(t)
			tt.fail(r, later)
			if !r.o.registered.IsZero() || r.o.stopped || r.o.asked != "" {
				t.Errorf("registered %v stopped %v asked %q, want off the list, not stopped and nothing awaited", r.o.registered, r.o.stopped, r.o.asked)
			}
		})
	}
	t.Run("1651 starts the Wait", func(t *testing.T) {
		r, later := unregistering(t)
		r.feed(botclient.SystemMessage{ID: msgOlympiadNotRunning}, later.Add(time.Second))
		if want := later.Add(time.Second + r.persona.Olympiad.Wait); !r.o.retryAt.Equal(want) {
			t.Errorf("retryAt = %v, want %v", r.o.retryAt, want)
		}
	})
}

// TestNoManager: with no manager in reach the bot decides nothing and shuns the errand for
// errand.ShunFor.
func TestNoManager(t *testing.T) {
	r := newRig(t, cardinal, true)
	r.w.Apply(botclient.DeleteObject{ObjectID: managerID}, t0)
	if a, ok := r.entry(t0); ok || a.Kind() != 0 {
		t.Errorf("entry = %v %v with no manager, want none", a.Kind(), ok)
	}
	if want := t0.Add(errand.ShunFor); !r.o.retryAt.Equal(want) {
		t.Errorf("retryAt = %v, want %v", r.o.retryAt, want)
	}
}

// TestModeWithoutCall: the stadium's mode with no call seen starts the match all the same.
func TestModeWithoutCall(t *testing.T) {
	r := newRig(t, cardinal, true)
	r.feed(botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide2}, t0)
	if !r.o.InOlympiad(at(time.Second)) || !r.o.match.called.Equal(t0) {
		t.Errorf("InOlympiad = %v after the mode alone, want the match called at %v", r.o.InOlympiad(at(time.Second)), t0)
	}
}

// TestRuleSitting: called to fight while sitting, the bot stands up first, and fights once
// it stands.
func TestRuleSitting(t *testing.T) {
	r := newRig(t, cardinal, true)
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	stand := &kit.SitStand{}
	r.persona.PvP.FightFlagged = true
	r.o.d.Stand = stand
	r.o.d.Combat = combat.New(combat.Deps{
		World: r.w, Persona: r.persona, Build: func() facts.Build { return facts.Build{} },
		Walker: wk, Stand: stand, Rand: rand.New(rand.NewPCG(1, 2)),
		Hooks: combat.Hooks{OlympiadFoe: r.o.OlympiadFoe},
	})
	if a, ok := r.o.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule with no match = %v %v, want none", a.Kind(), ok)
	}
	r.w.Apply(botclient.CharInfo{ObjectID: foeID, Name: "foe", Pos: botclient.Point{X: 50}, PvPFlag: 1}, t0)
	for _, ev := range []botclient.Event{
		botclient.SystemMessage{ID: msgStadiumInS1Seconds},
		botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide1},
		botclient.ExOlympiadUserInfo{Side: 2, ObjectID: foeID},
		botclient.SystemMessage{ID: msgGameStarted},
	} {
		r.feed(ev, t0)
	}
	r.w.Self.Sitting = true
	if a, ok := r.o.Rule(at(time.Second)); !ok || a.Kind() != botclient.ActSitStand {
		t.Errorf("Rule sitting = %v %v, want the stand toggle", a.Kind(), ok)
	}
	r.w.Self.Sitting = false
	if a, ok := r.o.Rule(at(2 * time.Second)); !ok || a.Kind() == botclient.ActSitStand {
		t.Errorf("Rule standing = %v %v, want the fight", a.Kind(), ok)
	}
	r.w.Apply(botclient.DeleteObject{ObjectID: foeID}, at(3*time.Second))
	if a, ok := r.o.Rule(at(3 * time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("Rule with the foe gone = %v %v, want a hold", a.Kind(), ok)
	}
}
