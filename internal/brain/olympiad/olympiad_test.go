package olympiad

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// withPvp gives the rig the pvp whose reaction time the Olympiad's events ask for.
func (r *rig) withPvp() {
	r.t.Helper()
	cfg := &botclient.BrainConfig{PvPReactMin: 200 * time.Millisecond, PvPReactMax: 600 * time.Millisecond}
	r.o.d.Pvp = pvp.New(pvp.Deps{World: r.w, Persona: r.persona, Cfg: cfg})
}

// TestMatch plays a match from its call to its end: the call (1492) makes the bot in the
// Olympiad, its side and its opponent's gauges name the drawn foe, 1496 starts the fight,
// the result and the release end it, and each step that moves the fight asks for the PvP
// reaction (pvp's React).
func TestMatch(t *testing.T) {
	r := newRig(t, cardinal, true)
	r.withPvp()
	type step struct {
		name       string
		ev         botclient.Event
		at         time.Duration
		react      bool
		in         bool
		foe        int32
		stillAfter time.Duration // the state a later time reads, 0 for none
	}
	steps := []step{
		{"nothing yet", botclient.ExOlympiadMatchEnd{}, 0, false, false, 0, 0},
		{"the call", botclient.SystemMessage{ID: msgStadiumInS1Seconds, Number: 30}, time.Second, true, true, 0, 0},
		{"the stadium", botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide1}, 31 * time.Second, true, true, 0, 0},
		{"the foe's gauges", botclient.ExOlympiadUserInfo{Side: 2, ObjectID: foeID}, 32 * time.Second, false, true, 0, 0},
		{"the bot's own gauges", botclient.ExOlympiadUserInfo{Side: 1, ObjectID: selfID}, 32 * time.Second, false, true, 0, 0},
		{"the fight starts", botclient.SystemMessage{ID: msgGameStarted}, 90 * time.Second, true, true, foeID, 0},
		{"the result", botclient.SystemMessage{ID: msgS1WonTheGame}, 3 * time.Minute, false, true, 0, 0},
		{"the end", botclient.ExOlympiadMatchEnd{}, 4 * time.Minute, true, false, 0, 0},
	}
	for _, s := range steps {
		got := r.feed(s.ev, at(s.at))
		if (!got.IsZero()) != s.react {
			t.Errorf("%s: reaction %v, want one: %v", s.name, got, s.react)
		}
		if s.react && (got.Before(at(s.at).Add(200*time.Millisecond)) || got.After(at(s.at).Add(600*time.Millisecond))) {
			t.Errorf("%s: reaction at %v, want 200 to 600 ms after the event", s.name, got.Sub(at(s.at)))
		}
		if in := r.o.InOlympiad(at(s.at)); in != s.in {
			t.Errorf("%s: InOlympiad = %v, want %v", s.name, in, s.in)
		}
		if foe := r.o.OlympiadFoe(at(s.at)); foe != s.foe {
			t.Errorf("%s: OlympiadFoe = %d, want %d", s.name, foe, s.foe)
		}
	}
}

// TestMatchStale: a call that no stadium followed lapses after the call limit, a match
// after the match limit, and a cancelled call (1493, 1494) at once.
func TestMatchStale(t *testing.T) {
	for _, tt := range []struct {
		name   string
		events []botclient.Event
		at     time.Duration
		in     bool
	}{
		{"a call, a minute on", []botclient.Event{botclient.SystemMessage{ID: msgStadiumInS1Seconds}}, time.Minute, true},
		{"a call past the limit", []botclient.Event{botclient.SystemMessage{ID: msgStadiumInS1Seconds}}, callLimit + time.Second, false},
		{"a match past the call limit", []botclient.Event{botclient.SystemMessage{ID: msgStadiumInS1Seconds}, botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide2}}, callLimit + time.Second, true},
		{"a match past the match limit", []botclient.Event{botclient.SystemMessage{ID: msgStadiumInS1Seconds}, botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide2}}, matchLimit + time.Second, false},
		{"a call cancelled", []botclient.Event{botclient.SystemMessage{ID: msgStadiumInS1Seconds}, botclient.SystemMessage{ID: msgOpponentUnfit}}, time.Second, false},
		{"a match whose opponent left", []botclient.Event{botclient.SystemMessage{ID: msgStadiumInS1Seconds}, botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide1}, botclient.SystemMessage{ID: msgOpponentEndedGame}}, time.Second, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, cardinal, true)
			for _, ev := range tt.events {
				r.feed(ev, t0)
			}
			if got := r.o.InOlympiad(at(tt.at)); got != tt.in {
				t.Errorf("InOlympiad = %v, want %v", got, tt.in)
			}
		})
	}
}

// TestNobleDue: the class master gives noblesse to a bot whose mode is on, that is no
// noble yet, and whose class the policy lets play: the third profession by default, never
// when ThirdClass is off. A bot that was not asked yet has it due.
func TestNobleDue(t *testing.T) {
	for _, tt := range []struct {
		name  string
		class int32
		noble bool
		mode  bool
		third bool
		want  bool
	}{
		{"mode on, not noble", bishop, false, true, true, true},
		{"already noble", bishop, true, true, true, false},
		{"mode off", bishop, false, false, true, false},
		{"third profession, played by default", cardinal, false, true, true, true},
		{"third profession, kept out of it", cardinal, false, true, false, false},
		{"second profession, third kept out", 16, false, true, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, tt.noble)
			r.persona.PvP.Olympiad, r.persona.Olympiad.ThirdClass = tt.mode, tt.third
			if got := r.o.NobleDue(); got != tt.want {
				t.Errorf("NobleDue = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWaitRule: the rule holds the rules after it in a match and while the bot waits on
// the list in town for the policy's Wait, and not otherwise.
func TestWaitRule(t *testing.T) {
	r := registered(t)
	wait := r.persona.Olympiad.Wait
	for _, tt := range []struct {
		name string
		at   time.Duration
		want bool
	}{
		{"just registered", 2 * time.Second, true},
		{"just short of the wait", time.Second + wait - time.Millisecond, true},
		{"the wait over", time.Second + wait, false},
	} {
		if _, ok := r.o.WaitRule(at(tt.at)); ok != tt.want {
			t.Errorf("%s: WaitRule = %v, want %v", tt.name, ok, tt.want)
		}
	}
	r = newRig(t, cardinal, true)
	if _, ok := r.o.WaitRule(t0); ok {
		t.Error("a bot on no list and in no match is held")
	}
	r.feed(botclient.SystemMessage{ID: msgStadiumInS1Seconds}, t0)
	if _, ok := r.o.WaitRule(t0); !ok {
		t.Error("a bot in a match is not held")
	}
	r = registered(t)
	r.persona.PvP.Olympiad = false
	if _, ok := r.o.WaitRule(at(2 * time.Second)); ok {
		t.Error("a bot that does not play Olympiad waits on the list")
	}
}

// TestDrawnEndsTheWait: a bot drawn for a match is off the server's waiting list, so the
// wait on it is over and the visit it had dropped.
func TestDrawnEndsTheWait(t *testing.T) {
	r := registered(t)
	r.feed(botclient.SystemMessage{ID: msgStadiumInS1Seconds}, at(time.Minute))
	r.feed(botclient.ExOlympiadMatchEnd{}, at(5*time.Minute))
	if _, ok := r.o.WaitRule(at(6 * time.Minute)); ok {
		t.Error("the wait goes on after a match")
	}
}

// TestRegistration walks the visit: a click, a talk, the page's link to the registration, and
// the answer; nothing goes out while the answer is awaited.
func TestRegistration(t *testing.T) {
	r := registered(t)
	if r.o.tries != 1 || r.o.registered.IsZero() {
		t.Fatalf("tries %d, registered %v after the answer, want 1 try and the list", r.o.tries, r.o.registered)
	}
	if a, ok := r.entry(at(2 * time.Second)); ok || a.Kind() != 0 {
		t.Errorf("a decision on the list = %v %v, want none while the wait runs", a.Kind(), ok)
	}
}

// TestUnregistration: when the wait is over the bot goes back to the manager and sends
// OlympiadNoble 1; the answer 1505 takes it off the list and has it farm a Wait.
func TestUnregistration(t *testing.T) {
	r := registered(t)
	later := at(time.Second + r.persona.Olympiad.Wait)
	// The manager is still selected: one click talks to it.
	if a, ok := r.entry(later); !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("frame = %v %v, want a talk to the manager", a.Kind(), ok)
	}
	r.page(later, "OlympiadNoble 1", "OlympiadNoble 5")
	a, ok := r.entry(later)
	if !ok || a.Kind() != botclient.ActBypass || a.Object() != managerID {
		t.Fatalf("frame = %v %v, want the unregistration's bypass", a.Kind(), ok)
	}
	if string(a.Payload()) != string(botwire.EncodeRequestBypassToServer(link("OlympiadNoble 1"))) {
		t.Error("the bypass is not OlympiadNoble 1")
	}
	r.feed(botclient.SystemMessage{ID: msgUnregistered}, later.Add(time.Second))
	if !r.o.registered.IsZero() || !r.o.retryAt.Equal(later.Add(time.Second+r.persona.Olympiad.Wait)) {
		t.Errorf("registered %v, retryAt %v after 1505, want off the list and a Wait farmed", r.o.registered, r.o.retryAt)
	}
	if r.o.tries != 1 {
		t.Errorf("tries = %d, want the one registration counted, not the unregistration", r.o.tries)
	}
}

// TestRefusals: a refusing system message, a refusing page, a page without a link and no
// answer each stop the registrations for the day, and the next day tries again.
func TestRefusals(t *testing.T) {
	registerFrame := func(t *testing.T) *rig {
		r := atPage(t, cardinal)
		r.page(t0, "OlympiadNoble 5")
		if a, ok := r.entry(t0); !ok || a.Kind() != botclient.ActBypass {
			t.Fatalf("frame = %v %v, want the registration's bypass", a.Kind(), ok)
		}
		return r
	}
	for _, id := range []int32{
		msgOlympiadNotRunning, msgRequestCannotBeMade, msgOnlyNoblesJoin, msgCantJoinOnSubclass,
		msgCantJoinCursed, msgInventoryTooFull, msgAlreadyInEventList,
	} {
		t.Run("message", func(t *testing.T) {
			r := registerFrame(t)
			r.feed(botclient.SystemMessage{ID: id}, at(time.Second))
			if !r.o.stopped || !r.o.registered.IsZero() {
				t.Errorf("after %d stopped %v registered %v, want stopped and off the list", id, r.o.stopped, r.o.registered)
			}
		})
	}
	t.Run("a message that answers nothing", func(t *testing.T) {
		r := registerFrame(t)
		r.feed(botclient.SystemMessage{ID: 1}, at(time.Second))
		if r.o.asked == "" || r.o.stopped {
			t.Error("an unrelated message ended the wait for the answer")
		}
	})
	t.Run("a refusing page", func(t *testing.T) {
		r := registerFrame(t)
		r.page(at(time.Second))
		if !r.o.stopped || r.o.asked != "" {
			t.Errorf("stopped %v asked %q, want a refusal", r.o.stopped, r.o.asked)
		}
	})
	t.Run("no answer", func(t *testing.T) {
		r := registerFrame(t)
		if _, ok := r.entry(at(2 * time.Second)); !ok {
			t.Error("the wait for the answer does not hold")
		}
		if _, ok := r.entry(at(10 * time.Second)); ok || !r.o.stopped {
			t.Errorf("stopped %v after the answer's time, want it stopped", r.o.stopped)
		}
	})
	t.Run("a page with no link", func(t *testing.T) {
		r := atPage(t, cardinal)
		r.page(t0, "Chat 1")
		if _, ok := r.entry(t0); ok || !r.o.stopped {
			t.Errorf("stopped %v, want a page without the link to stop the day", r.o.stopped)
		}
	})
	t.Run("the next day", func(t *testing.T) {
		r := registerFrame(t)
		r.feed(botclient.SystemMessage{ID: msgOlympiadNotRunning}, at(time.Second))
		r.entry(at(2 * time.Second))
		if !r.o.stopped {
			t.Fatal("not stopped")
		}
		r.entry(at(24 * time.Hour))
		if r.o.stopped || r.o.tries != 0 {
			t.Errorf("stopped %v tries %d the day after, want a fresh day", r.o.stopped, r.o.tries)
		}
	})
}

// TestMayRegister: the registration goes only where the server takes it: a noble of a third
// profession on its base class, not overweight, alive, in no party, inside the window and its
// tries.
func TestMayRegister(t *testing.T) {
	for _, tt := range []struct {
		name string
		set  func(r *rig)
		at   time.Duration
		want bool
	}{
		{"everything passes", func(*rig) {}, 0, true},
		{"not noble", func(r *rig) { r.w.Self.Noble = false }, 0, false},
		{"a second profession", func(r *rig) { r.w.Self.ClassID = bishop; r.w.Self.BaseClass = bishop }, 0, false},
		{"a subclass", func(r *rig) { r.w.Self.BaseClass = bishop }, 0, false},
		{"dead", func(r *rig) { r.w.Self.Dead = true }, 0, false},
		{"overweight", func(r *rig) { r.w.Self.Load, r.w.Self.MaxLoad = 90, 100 }, 0, false},
		{"outside the window", func(*rig) {}, 7 * time.Hour, false},
		{"the closing minutes", func(*rig) {}, 4*time.Hour + 55*time.Minute, false},
		{"out of tries", func(r *rig) { r.o.tries = r.persona.Olympiad.Tries }, 0, false},
		{"stopped", func(r *rig) { r.o.stopped = true }, 0, false},
		{"inventory 80 % full", func(r *rig) {
			r.w.Self.InvLimit = 5
			r.w.Inventory.Items = map[int32]botclient.Item{1: {}, 2: {}, 3: {}, 4: {}}
		}, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, cardinal, true)
			tt.set(r)
			if got := r.o.mayRegister(at(tt.at)); got != tt.want {
				t.Errorf("mayRegister = %v, want %v", got, tt.want)
			}
		})
	}
}
