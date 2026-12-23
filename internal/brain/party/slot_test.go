package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSetSlot: a join's leader and a lead's listed members are known for the rest of the
// run, the slot replaces the last and the reason it was cleared; the standing order
// is the orders' to drop, so SetSlot leaves it (#1157).
func TestSetSlot(t *testing.T) {
	r := newRig(t)
	l := r.cfg.Link()
	l.Stand(botclient.Command{Kind: botclient.CommandFollow, Arg: "Talbot"}, talbotID)
	l.SetPartyLeft("left")
	r.p.SetSlot(joinSlot("Leader Mate"))
	if l.Party() != joinSlot("Leader Mate") || l.PartyLeft() != "" || !l.Leaders()["Leader"] || len(l.Listed()) != 0 {
		t.Fatalf("join: slot %q, left %q, leaders %v, listed %v", l.Party(), l.PartyLeft(), l.Leaders(), l.Listed())
	}
	if got := l.Order().Cmd(); got.Kind != botclient.CommandFollow {
		t.Errorf("the standing order is %q after SetSlot, want it kept for the orders to drop", got)
	}
	r.p.SetSlot(joinSlot("Other"))
	r.p.SetSlot(leadSlot("Abel Beth"))
	r.p.SetSlot(leadSlot("Cole"))
	if !l.Leaders()["Leader"] || !l.Leaders()["Other"] {
		t.Errorf("leaders %v, want every leader a join of this run named", l.Leaders())
	}
	if got := l.Listed(); len(got) != 3 || !got["Abel"] || !got["Beth"] || !got["Cole"] {
		t.Errorf("listed %v, want Abel, Beth and Cole", got)
	}
	if got := l.Party(); got != leadSlot("Cole") {
		t.Errorf("slot %q, want the latest", got)
	}
}

// TestSetSlotWithoutLink: a brain with no panel link has no slot to set.
func TestSetSlotWithoutLink(t *testing.T) {
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona()}
	p := New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	p.SetSlot(joinSlot("Leader"))
	p.Unparty()
	p.ClearJoin(joinSlot("Leader"))
	if p.ClearSlot() {
		t.Error("a brain with no link cleared a slot")
	}
	p.InviteMe(botclient.Tell{}, t0)
	if _, ok := p.Rule(t0); ok {
		t.Error("a brain with no link has a rule")
	}
}

// TestSetSlotReweighs: a leader's spot weighs its party at once.
func TestSetSlotReweighs(t *testing.T) {
	r := newRig(t)
	if _, err := r.spots.GoTo("near", t0); err != nil {
		t.Fatal(err)
	}
	r.w.Apply(window(selfID, abelID, bethID), t0)
	if got := r.spots.Farm().Weight; got != 1 {
		t.Fatalf("weight %d before the slot, want 1", got)
	}
	r.p.SetSlot(leadSlot("Abel Beth"))
	if got := r.spots.Farm().Weight; got != 3 {
		t.Errorf("weight %d after the lead, want the party's 3", got)
	}
	r.p.Unparty()
	if got := r.spots.Farm().Weight; got != 1 {
		t.Errorf("weight %d after the unparty, want 1", got)
	}
}

// TestClearing: every clearing writes the reason and leaves the party as the slot
// says: a withdrawal from the bot party the slot names, the leader watch reset in no
// party, nothing from a player's.
func TestClearing(t *testing.T) {
	tests := []struct {
		name     string
		slot     Command
		window   *botclient.PartySmallWindowAll
		clear    func(*rig) bool
		left     string
		withdraw bool
	}{
		{"unparty from the slot's party", joinSlot("Abel Mate"), ptr(window(abelID, abelID, mateID)), func(r *rig) bool { r.p.Unparty(); return true }, "", true},
		{"clear from the slot's party", leadSlot("Abel"), ptr(window(selfID, abelID)), func(r *rig) bool { return r.p.ClearSlot() }, "left", true},
		{"clear in no party", joinSlot("Abel"), nil, func(r *rig) bool { return r.p.ClearSlot() }, "left", false},
		{"clear from a player's party", joinSlot("Abel"), ptr(window(talbotID, talbotID)), func(r *rig) bool { return r.p.ClearSlot() }, "left", false},
		{"join timeout", joinSlot("Abel"), nil, func(r *rig) bool { r.p.ClearJoin(joinSlot("Abel")); return true }, "timeout", false},
		{"join leader made leader", joinSlot("Abel"), ptr(window(selfID, abelID)), func(r *rig) bool { r.p.Unparty(); return true }, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.p.SetSlot(tt.slot)
			if tt.window != nil {
				r.w.Apply(*tt.window, t0)
			}
			r.death.MarkBroke()
			if !tt.clear(r) {
				t.Fatal("nothing was cleared")
			}
			if got := r.cfg.Link().Party(); got != (Command{}) {
				t.Errorf("slot %q, want cleared", got)
			}
			if got := r.cfg.Link().PartyLeft(); got != tt.left {
				t.Errorf("left %q, want %q", got, tt.left)
			}
			if got := r.o.Withdrawing(); got != tt.withdraw {
				t.Errorf("withdrawing %v, want %v", got, tt.withdraw)
			}
			// Broke is the watch's flag the test set: a bot in no party loses it.
			if got := r.death.Watch().Broke; got != (tt.window != nil) {
				t.Errorf("watch kept %v, want it reset in no party only", got)
			}
		})
	}
	t.Run("no slot", func(t *testing.T) {
		r := newRig(t)
		r.p.Unparty()
		if r.p.ClearSlot() || r.o.Withdrawing() || r.cfg.Link().PartyLeft() != "" {
			t.Error("a bot with no slot cleared one")
		}
	})
	t.Run("a lead's queue goes with its slot", func(t *testing.T) {
		r := newRig(t)
		r.p.SetSlot(leadSlot("Abel"))
		r.p.lead.queue, r.p.lead.player = []string{"Talbot"}, true
		r.p.ClearSlot()
		if len(r.p.lead.queue) != 0 || r.p.lead.player {
			t.Errorf("queue %q kept after the lead slot cleared", r.p.lead.queue)
		}
	})
}

func ptr[T any](v T) *T { return &v }

// TestSlotEvent: a bot in a party led by anyone its slot does not name clears its slot;
// a window with no invitation answer of its own is a handover to a player (the party
// hook keeps it, else it withdraws); a join member made leader keeps its slot, and a
// leader whose name no window gave yet is no stranger.
func TestSlotEvent(t *testing.T) {
	accept := func(*botclient.World, string, time.Time) bool { return true }
	refuse := func(*botclient.World, string, time.Time) bool { return false }
	tests := []struct {
		name     string
		slot     Command
		join     func(*botclient.World, string, time.Time) bool
		answered bool
		win      botclient.PartySmallWindowAll
		cleared  bool
		withdraw bool
	}{
		{"join, a player leads", joinSlot("Abel Mate"), refuse, false, window(talbotID, talbotID, abelID), true, true},
		{"join, a player leads and the hook keeps it", joinSlot("Abel Mate"), accept, false, window(talbotID, talbotID, abelID), true, false},
		{"join, our answer led here", joinSlot("Abel Mate"), refuse, true, window(talbotID, talbotID, abelID), true, false},
		{"join, its leader leads", joinSlot("Abel Mate"), refuse, false, window(abelID, abelID), false, false},
		{"join, its listed member leads", joinSlot("Abel Mate"), refuse, false, window(mateID, abelID, mateID), false, false},
		{"join, made leader", joinSlot("Abel Mate"), refuse, false, window(selfID, talbotID), false, false},
		{"join, an unnamed leader", joinSlot("Abel Mate"), refuse, false, botclient.PartySmallWindowAll{LeaderID: talbotID}, false, false},
		{"lead, in a player's party", leadSlot("Abel"), refuse, false, window(talbotID, talbotID), true, true},
		{"lead, leading", leadSlot("Abel"), refuse, false, window(selfID, talbotID), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.cfg.Persona.JoinParty = tt.join
			r.p.SetSlot(tt.slot)
			if tt.answered {
				r.p.AnswerSent(botclient.AnswerPartyAction(true))
			}
			r.feed(tt.win, at(time.Second))
			if got := r.cfg.Link().Party() == (Command{}); got != tt.cleared {
				t.Errorf("slot cleared %v, want %v", got, tt.cleared)
			}
			if got := r.o.Withdrawing(); got != tt.withdraw {
				t.Errorf("withdrawing %v, want %v", got, tt.withdraw)
			}
			if r.p.answered {
				t.Error("the answer outlived the window")
			}
		})
	}
}

// TestAnswerSent: only the answer to an invitation marks the next window as the one it
// led to.
func TestAnswerSent(t *testing.T) {
	r := newRig(t)
	r.p.AnswerSent(botclient.LeavePartyAction())
	if r.p.answered {
		t.Error("a withdrawal marked an answer")
	}
	r.p.AnswerSent(botclient.AnswerPartyAction(true))
	if !r.p.answered {
		t.Error("an answer to an invitation marked none")
	}
}

// TestSpotJoin: a bot joining a party it does not lead gives its spot back; a leader's
// keeps it, as does a bot already in a party (a leader change).
func TestSpotJoin(t *testing.T) {
	tests := []struct {
		name string
		in   bool
		win  botclient.PartySmallWindowAll
		held bool
	}{
		{"joins a player's party", false, window(talbotID, talbotID), false},
		{"leads the party", false, window(selfID, talbotID), true},
		{"was in a party", true, window(talbotID, talbotID), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if _, err := r.spots.GoTo("near", t0); err != nil {
				t.Fatal(err)
			}
			if !r.spots.Farm().Held {
				t.Fatal("the spot is not held")
			}
			r.w.Apply(tt.win, t0)
			r.p.SpotJoin(tt.win, tt.in)
			if got := r.spots.Farm().Held; got != tt.held {
				t.Errorf("held %v, want %v", got, tt.held)
			}
		})
	}
	t.Run("no spot", func(t *testing.T) {
		r := newRig(t)
		r.w.Apply(window(talbotID, talbotID), t0)
		r.p.SpotJoin(window(talbotID, talbotID), false)
	})
}
