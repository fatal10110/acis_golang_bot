package party

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestInvitesOneAtATime: a lead bot invites its listed members one at a time, in
// list order, the next only after the answer.
func TestInvitesOneAtATime(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel Beth"))
	r.wantInvited("before the answer", []string{"Abel"}, 0, 2*time.Second, 5*time.Second, 10*time.Second)
	r.feedAll(at(11*time.Second), added(abelID)...)
	r.wantInvited("after the answer", []string{"Beth"}, 12*time.Second, 14*time.Second)
}

// TestInviteLoot: a Keepers lead's invitations carry the finders-keepers rule, any
// other lead's by turn (D27, #1008).
func TestInviteLoot(t *testing.T) {
	for _, tt := range []struct {
		keepers bool
		want    int32
	}{{false, byTurn}, {true, 0}} {
		r := newRig(t)
		c := leadSlot("Abel")
		c.Keepers = tt.keepers
		r.slot(c)
		a, ok := r.rule(0)
		if !ok || !isFrame(a, botclient.ActInviteParty, botwire.EncodeRequestJoinParty("Abel", tt.want)) {
			t.Errorf("keepers %v: frame %v % x, want an invitation under loot %d", tt.keepers, a.Kind(), a.Payload(), tt.want)
		}
	}
}

// TestInviteTimeout: no answer within InviteWait (17 s) invites the next at once
// and the silent member 30 s later; a 164 (the bot's own window open) the same
// member 17 s later; a 153 or 185 that member 30 s later.
func TestInviteTimeout(t *testing.T) {
	s := time.Second
	t.Run("silent, next at once", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel Beth"))
		r.wantInvited("at 15 s", []string{"Abel"}, 0, 15*s)
		r.wantInvited("at 17 s", []string{"Beth"}, 17*s)
		r.feedAll(at(18*s), added(bethID)...)
		r.wantInvited("at 46 s", nil, 20*s, 46*s)
		r.wantInvited("at 47 s", []string{"Abel"}, 47*s)
	})
	t.Run("silent, alone", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		r.wantInvited("at 34 s", []string{"Abel"}, 0, 17*s, 34*s)
		r.wantInvited("at 47 s", []string{"Abel"}, 47*s)
	})
	t.Run("164, the same member 17 s later", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel Beth"))
		r.wantInvited("at 0", []string{"Abel"}, 0)
		r.feed(botclient.SystemMessage{ID: botclient.MsgWaitingForReply}, at(s))
		r.wantInvited("before 18 s", nil, 2*s, 17*s)
		r.wantInvited("at 18 s", []string{"Abel"}, 18*s)
	})
	for _, m := range []botclient.SystemMessage{
		{ID: botclient.MsgS1IsBusyTryLater, Text: [2]string{"Abel"}},
		{ID: botclient.MsgNoSuchInvitee},
	} {
		t.Run(strconv.Itoa(int(m.ID)), func(t *testing.T) {
			r := newRig(t)
			r.slot(leadSlot("Abel"))
			r.wantInvited("at 0", []string{"Abel"}, 0)
			r.feed(m, at(s))
			r.wantInvited("at 30 s", nil, 2*s, 18*s, 30*s)
			r.wantInvited("at 31 s", []string{"Abel"}, 31*s)
		})
	}
}

// TestInviteRefusals: the refusals the bot reads end the invitation, the member
// invited again 30 s later and the next at once; a like message about anyone else
// does not.
func TestInviteRefusals(t *testing.T) {
	tests := []struct {
		name string
		msg  botclient.SystemMessage
		ends bool
	}{
		{"ignored by", botclient.SystemMessage{ID: botclient.MsgIgnoredBy, Text: [2]string{"Abel"}}, true},
		{"blocks everyone", botclient.SystemMessage{ID: botclient.MsgBlockedEverything, Text: [2]string{"Abel"}}, true},
		{"detached", botclient.SystemMessage{ID: botclient.MsgS1, Text: [2]string{botclient.InviteDetachedText}}, true},
		{"jailed", botclient.SystemMessage{ID: botclient.MsgS1, Text: [2]string{botclient.InviteJailedText}}, true},
		{"in a party", botclient.SystemMessage{ID: botclient.MsgAlreadyInParty, Text: [2]string{"Abel"}}, true},
		{"wrong target", botclient.SystemMessage{ID: botclient.MsgWrongTarget}, true},
		{"not the leader", botclient.SystemMessage{ID: botclient.MsgOnlyLeaderInvites}, true},
		{"full", botclient.SystemMessage{ID: botclient.MsgPartyFull}, true},
		{"another 1987", botclient.SystemMessage{ID: botclient.MsgS1, Text: [2]string{"something else"}}, false},
		{"someone else busy", botclient.SystemMessage{ID: botclient.MsgS1IsBusyTryLater, Text: [2]string{"Zed"}}, false},
	}
	s := time.Second
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.slot(leadSlot("Abel Beth"))
			r.wantInvited("at 0", []string{"Abel"}, 0)
			r.feed(tt.msg, at(s))
			if !tt.ends {
				r.wantInvited("in flight", nil, 2*s)
				return
			}
			r.wantInvited("the next at once", []string{"Beth"}, 2*s)
			r.feedAll(at(3*s), added(bethID)...)
			r.wantInvited("at 30 s", nil, 4*s, 30*s)
			r.wantInvited("at 31 s", []string{"Abel"}, 31*s)
		})
	}
}

// TestInviteDeclined: a declined invitation ends at once: the next member at once,
// the one who declined 30 s later.
func TestInviteDeclined(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel Beth"))
	r.wantInvited("at 0", []string{"Abel"}, 0)
	r.feed(botclient.JoinParty{Response: 0}, at(time.Second))
	r.wantInvited("after the decline", []string{"Beth"}, 2*time.Second)
	r.feedAll(at(3*time.Second), added(bethID)...)
	r.wantInvited("at 30 s", nil, 4*time.Second, 30*time.Second)
	r.wantInvited("at 31 s", []string{"Abel"}, 31*time.Second)
}

// TestRejoinWait: a listed member who left the party, or every member of a party of
// two that dispersed, is invited again only 30 s later.
func TestRejoinWait(t *testing.T) {
	tests := []struct {
		name string
		slot Command
		ids  []int32
		left []botclient.Event
	}{
		{"left", leadSlot("Abel Beth"), []int32{abelID, bethID}, []botclient.Event{
			botclient.SystemMessage{ID: botclient.MsgLeftParty, Text: [2]string{"Abel"}},
			botclient.PartySmallWindowDelete{ObjectID: abelID, Name: "Abel"},
		}},
		{"dispersed", leadSlot("Abel"), []int32{abelID}, []botclient.Event{botclient.PartySmallWindowDeleteAll{}, botclient.SystemMessage{ID: 203}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.slot(tt.slot)
			r.feed(window(selfID, tt.ids...), t0)
			r.feedAll(at(time.Second), tt.left...)
			r.wantInvited("at 30 s", nil, 2*time.Second, 16*time.Second, 30*time.Second)
			r.wantInvited("at 31 s", []string{"Abel"}, 31*time.Second)
		})
	}
}

// TestInviteInsideOtherParty: a lead bot in a player's party invites nobody: the
// window clears its slot.
func TestInviteInsideOtherParty(t *testing.T) {
	r := newRig(t)
	r.cfg.Persona.JoinParty = func(*botclient.World, string, time.Time) bool { return true }
	r.slot(leadSlot("Abel"))
	r.feed(window(talbotID, talbotID), at(time.Second))
	r.wantInvited("in a player's party", nil, 2*time.Second, 20*time.Second, 40*time.Second)
	if got := r.cfg.Link().Party(); got != (Command{}) {
		t.Fatalf("slot %q, want empty", got)
	}
}

// TestInviteWaitsAfterOwnWindow: a lead bot leading a party with a full list invites
// nobody, and one with a free place waits InviteWait after a 164.
func TestInviteFullParty(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel Beth Cole Mate"))
	ids := []int32{abelID, bethID, coleID, mateID, talbotID, zedID, 1, 2}
	r.feed(window(selfID, ids...), t0)
	r.wantInvited("a full party", nil, time.Second, 40*time.Second)
}

// TestOustsDropped: a member a lead dropped is expelled, one per decision and once,
// and a player no lead listed never is.
func TestOustsDropped(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel Beth Cole"))
	r.feed(window(selfID, abelID, bethID, coleID, talbotID), t0)
	ousts := func(ds ...time.Duration) (got []string) {
		for _, d := range ds {
			a, ok := r.rule(d)
			if !ok {
				continue
			}
			for _, n := range []string{"Abel", "Beth", "Cole", "Talbot"} {
				if isFrame(a, botclient.ActOustParty, botwire.EncodeRequestOustPartyMember(n)) {
					got = append(got, n)
				}
			}
		}
		return got
	}
	if got := ousts(time.Second); len(got) != 0 {
		t.Fatalf("ousted %q while listed, want none", got)
	}
	r.slot(leadSlot("Abel"))
	if got := ousts(2 * time.Second); len(got) != 1 || got[0] != "Beth" {
		t.Fatalf("ousted %q, want Beth alone", got)
	}
	if got := ousts(3*time.Second, 4*time.Second, 5*time.Second); len(got) != 1 || got[0] != "Cole" {
		t.Fatalf("ousted %q, want Cole alone, once", got)
	}
	r.feed(botclient.PartySmallWindowDelete{ObjectID: bethID, Name: "Beth"}, at(6*time.Second))
	if _, dropped := r.p.lead.ousted["Beth"]; dropped {
		t.Error("Beth's window left her in the ousted")
	}
}

// TestHandover: a join member the server made leader keeps its slot and waits for no
// lost leader; with only bots its slot names it withdraws at once, else it hands the
// party to its players, the lowest object id first whatever the window order, the
// next each 5 s and the lowest after the last, and withdraws at 2.5 minutes or on
// an unparty; a window naming a player leader ends it, and a bot with no slot sends
// neither.
func TestHandover(t *testing.T) {
	asked := func(a botclient.Action, ok bool) string {
		for _, n := range []string{"Abel", "Talbot", "Zed", "Mate"} {
			if ok && isFrame(a, botclient.ActChangeLeader, botwire.EncodeRequestChangePartyLeader(n)) {
				return n
			}
		}
		return ""
	}
	tests := []struct {
		name     string
		slot     Command
		ids      []int32
		withdraw bool
		asked    string
	}{
		{"bots only", joinSlot("Leader Mate"), []int32{mateID}, true, ""},
		{"with a player", joinSlot("Leader Mate"), []int32{mateID, talbotID}, false, "Talbot"},
		{"no slot", Command{}, []int32{talbotID}, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.slot.Kind != 0 {
				r.slot(tt.slot)
			}
			r.feed(window(selfID, tt.ids...), t0)
			a, ok := r.rule(2 * time.Second)
			if got := asked(a, ok); got != tt.asked {
				t.Errorf("asked %q, want %q", got, tt.asked)
			}
			if got := ok && a.Kind() == botclient.ActLeaveParty; got != tt.withdraw {
				t.Errorf("withdrew %v (%v), want %v", got, a.Kind(), tt.withdraw)
			}
			if got := r.cfg.Link().Party(); got != tt.slot {
				t.Errorf("slot %q, want %q kept", got, tt.slot)
			}
		})
	}
	t.Run("turns and timeout", func(t *testing.T) {
		r := newRig(t)
		r.slot(joinSlot("Leader Mate"))
		r.feed(window(selfID, mateID, zedID, talbotID), t0)
		var got []string
		for _, d := range []time.Duration{2, 4, 7, 9, 12} {
			if a, ok := r.rule(d * time.Second); ok {
				got = append(got, asked(a, ok))
			}
		}
		if want := []string{"Talbot", "Zed", "Talbot"}; len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Fatalf("asked %q, want %q", got, want)
		}
		for d := 15 * time.Second; d < 150*time.Second; d += 5 * time.Second {
			if a, ok := r.rule(d); ok && a.Kind() == botclient.ActLeaveParty {
				t.Fatalf("withdrew at %v, before 2.5 minutes", d)
			}
		}
		a, ok := r.rule(153 * time.Second)
		if !ok || a.Kind() != botclient.ActLeaveParty {
			t.Fatalf("at 2.5 minutes: %v %v, want the withdrawal", ok, a.Kind())
		}
		// The handover ends with the withdrawal asked of the orders, whose rule
		// "command" sends it until Sent: the party's rule has nothing more.
		if a, ok := r.rule(160 * time.Second); ok || !r.o.Withdrawing() {
			t.Errorf("after the withdrawal: %v %v, withdrawing %v, want the party silent and the withdrawal waiting", ok, a.Kind(), r.o.Withdrawing())
		}
		if r.cfg.Link().Party() != joinSlot("Leader Mate") {
			t.Error("the handover's end cleared the slot")
		}
	})
	t.Run("unparty", func(t *testing.T) {
		r := newRig(t)
		r.slot(joinSlot("Leader Mate"))
		r.feed(window(selfID, talbotID), t0)
		if a, ok := r.rule(2 * time.Second); asked(a, ok) != "Talbot" {
			t.Fatalf("first frame %v, want the ask to Talbot", a.Kind())
		}
		r.p.Unparty()
		if a, ok := r.rule(3 * time.Second); ok {
			t.Errorf("after unparty the party's rule sent %v, want the handover ended", a.Kind())
		}
		if a, ok := r.o.Rule(at(3 * time.Second)); !ok || a.Kind() != botclient.ActLeaveParty || !r.o.Withdrawing() {
			t.Fatalf("after unparty: %v %v, want the orders' withdrawal", ok, a.Kind())
		}
		if r.cfg.Link().Party() != (Command{}) {
			t.Error("the slot is kept after the unparty")
		}
	})
	t.Run("player made leader", func(t *testing.T) {
		r := newRig(t)
		r.cfg.Persona.JoinParty = func(*botclient.World, string, time.Time) bool { return true }
		r.slot(joinSlot("Leader Mate"))
		r.feed(window(selfID, talbotID), t0)
		r.rule(2 * time.Second)
		r.feedAll(at(3*time.Second), botclient.PartySmallWindowDeleteAll{}, window(talbotID, talbotID))
		for _, d := range []time.Duration{4 * time.Second, 9 * time.Second, 3 * time.Minute} {
			if a, ok := r.rule(d); ok {
				t.Fatalf("at %v: %v, want nothing more sent", d, a.Kind())
			}
		}
		if r.cfg.Link().Party() != (Command{}) || r.o.Withdrawing() {
			t.Errorf("slot %q, withdrawing %v, want the slot cleared and no withdrawal", r.cfg.Link().Party(), r.o.Withdrawing())
		}
	})
}

// TestRuleWithOrdersOff: with the orders off the handover's withdrawal is never
// sent, and a stale handover ends without a frame (the hand-off of
// docs/new-brain/party.md).
func TestRuleWithOrdersOff(t *testing.T) {
	r := newRig(t)
	p := New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	p.SetSlot(joinSlot("Leader Mate"))
	r.feed(window(selfID, mateID), t0)
	if a, ok := p.Rule(at(time.Second)); ok {
		t.Errorf("a bots-only handover with the orders off sent %v", a.Kind())
	}
}

// TestRetryPruned: the invitation waits are dropped once they end, so a bot that never
// leads does not keep every member it saw.
func TestRetryPruned(t *testing.T) {
	r := newRig(t)
	r.feed(window(talbotID, talbotID, mateID), t0)
	r.feed(botclient.PartySmallWindowDeleteAll{}, at(time.Second))
	if _, ok := r.p.lead.retry["Talbot"]; !ok {
		t.Fatalf("retry %v, want the former members waiting", r.p.lead.retry)
	}
	r.feed(botclient.SystemMessage{ID: botclient.MsgLeftParty, Text: [2]string{"Zed"}}, at(time.Minute))
	if _, ok := r.p.lead.retry["Zed"]; !ok || len(r.p.lead.retry) != 1 {
		t.Fatalf("retry %v, want only Zed", r.p.lead.retry)
	}
}

// TestNoReformAfterLeave: after a leave the leader invites nobody; a member who left
// (its invite me) is invited 30 s after it left, and after its decline 30 s later
// again.
func TestNoReformAfterLeave(t *testing.T) {
	t.Run("leave", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Mate"))
		r.feed(window(selfID, mateID), t0)
		if !r.p.ClearSlot() {
			t.Fatal("no slot to clear")
		}
		r.feedAll(at(3*time.Second), botclient.PartySmallWindowDeleteAll{}, botclient.SystemMessage{ID: 203})
		for d := 4 * time.Second; d < 2*time.Minute; d += 5 * time.Second {
			if a, ok := r.rule(d); ok {
				t.Fatalf("at %v: %v, want no invitation", d, a.Kind())
			}
		}
	})
	t.Run("member's invite me", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Mate"))
		r.feed(window(selfID, mateID), t0)
		r.feedAll(at(time.Second), botclient.PartySmallWindowDeleteAll{}, botclient.SystemMessage{ID: 203})
		r.wantInvited("before 31 s", nil, 2*time.Second, 30*time.Second)
		r.wantInvited("at 31 s", []string{"Mate"}, 31*time.Second)
		r.feed(botclient.JoinParty{Response: 0}, at(32*time.Second))
		r.wantInvited("before 62 s", nil, 33*time.Second, 61*time.Second)
		r.wantInvited("at 62 s", []string{"Mate"}, 62*time.Second)
	})
}

// TestPacing: a frame the pacer holds back is not sent and changes no state: the
// invitation goes out the moment the pacer lets it.
func TestPacing(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel Beth"))
	r.allow = false
	r.wantInvited("held", nil, 0, time.Second)
	r.allow = true
	r.wantInvited("let", []string{"Abel"}, 2*time.Second)
	// An oust held back is asked again, not marked done.
	r2 := newRig(t)
	r2.slot(leadSlot("Abel Beth"))
	r2.slot(leadSlot("Abel"))
	r2.feed(window(selfID, abelID, bethID), t0)
	r2.allow = false
	if _, ok := r2.rule(time.Second); ok {
		t.Fatal("an oust went out through a closed pacer")
	}
	r2.allow = true
	if a, ok := r2.rule(2 * time.Second); !ok || !isFrame(a, botclient.ActOustParty, botwire.EncodeRequestOustPartyMember("Beth")) {
		t.Errorf("after the pacer opened: %v %v, want the oust of Beth", ok, a.Kind())
	}
}
