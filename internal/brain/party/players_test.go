package party

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
)

// tell is the whisper text from player id.
func tell(t testing.TB, id int32, text string) botclient.Tell {
	t.Helper()
	tl, ok := botclient.ParseTell(id, names[id], text)
	if !ok {
		t.Fatalf("%q is no command", text)
	}
	return tl
}

// reply is the whisper the orders hold to send at now, and its text as the frame
// the party asked for, "" for none.
func (r *rig) reply(now time.Time) botclient.Action {
	r.t.Helper()
	a, ok := r.o.Rule(now)
	if !ok {
		return botclient.Action{}
	}
	return a
}

// isTell reports whether a whispers text to name.
func isTell(a botclient.Action, name, text string) bool {
	want := botclient.TellAction(name, text)
	return a.Kind() == botclient.ActTell && slices.Equal(a.Payload(), want.Payload())
}

// TestHeardJoin: a lead bot queues a player who whispered join while a place is free
// and invites him ahead of its listed members; a join member answers "ask <leader>";
// a full party answers "party is full"; each sender gets one answer per InviteRetry.
func TestHeardJoin(t *testing.T) {
	s := time.Second
	t.Run("lead queues, then invites", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		r.p.HeardJoin(tell(t, talbotID, "join"), t0)
		if r.reacts != 1 || r.o.Replying() {
			t.Fatalf("%d reactions, replying %v, want the player queued and no reply", r.reacts, r.o.Replying())
		}
		r.p.HeardJoin(tell(t, talbotID, "join"), at(s))
		if r.reacts != 1 || len(r.p.lead.queue) != 1 {
			t.Errorf("a second join in the retry window queued again: %d reactions, queue %q", r.reacts, r.p.lead.queue)
		}
		r.wantInvited("the player first", []string{"Talbot"}, 2*s)
		r.feedAll(at(3*s), added(talbotID)...)
		r.wantInvited("then the member", []string{"Abel"}, 4*s)
	})
	t.Run("lead, full", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		r.w.Apply(window(selfID, bethID, coleID, mateID, zedID, 1, 2, 3), t0)
		// Eight members and Abel's own place: no place is free.
		r.p.HeardJoin(tell(t, talbotID, "join"), at(s))
		if got := r.reply(at(s)); !isTell(got, "Talbot", botclient.ReplyJoinPartyFull) {
			t.Errorf("reply %v % x, want party is full", got.Kind(), got.Payload())
		}
		if len(r.p.lead.queue) != 0 {
			t.Errorf("queue %q, want none", r.p.lead.queue)
		}
	})
	t.Run("join, ask the leader", func(t *testing.T) {
		r := newRig(t)
		r.slot(joinSlot("Abel Mate"))
		r.p.HeardJoin(tell(t, talbotID, "join"), t0)
		if got := r.reply(t0); !isTell(got, "Talbot", botclient.ReplyJoinAskPrefix+"Abel") {
			t.Errorf("reply %v % x, want ask Abel", got.Kind(), got.Payload())
		}
		r.o.Sent(r.reply(t0), t0)
		r.p.HeardJoin(tell(t, talbotID, "join"), at(10*s))
		if r.o.Replying() {
			t.Error("a join inside the retry window got a second answer")
		}
		r.p.HeardJoin(tell(t, talbotID, "join"), at(31*s))
		if !r.o.Replying() {
			t.Error("a join after the retry window got none")
		}
	})
	t.Run("no slot, a member, one invited, a marked name", func(t *testing.T) {
		r := newRig(t)
		r.p.HeardJoin(tell(t, talbotID, "join"), t0)
		r.slot(leadSlot("Abel"))
		r.w.Apply(window(selfID, mateID), t0)
		r.p.HeardJoin(tell(t, mateID, "join"), t0)
		r.p.lead.invitee, r.p.lead.player = "Zed", true
		r.p.HeardJoin(tell(t, zedID, "join"), t0)
		if r.o.Replying() || len(r.p.lead.queue) != 0 {
			t.Errorf("replying %v, queue %q, want nothing for no slot, a member or the one invited", r.o.Replying(), r.p.lead.queue)
		}
	})
	t.Run("a bot's name gets no reply", func(t *testing.T) {
		r := newRig(t)
		r.cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
		r.slot(joinSlot("Abel Mate"))
		name := "ZedBot"
		tl, _ := botclient.ParseTell(talbotID, name, "join")
		r.p.HeardJoin(tl, t0)
		if r.o.Replying() {
			t.Errorf("a reply to the bot name %q", name)
		}
	})
	t.Run("one reply waits, the hour's cap", func(t *testing.T) {
		r := newRig(t)
		r.cfg.Persona.Lead.JoinReplies = 2
		r.slot(joinSlot("Abel Mate"))
		r.p.HeardJoin(tell(t, talbotID, "join"), t0)
		r.p.HeardJoin(tell(t, zedID, "join"), at(s))
		got := r.reply(at(s))
		if !isTell(got, "Talbot", botclient.ReplyJoinAskPrefix+"Abel") {
			t.Fatalf("the waiting reply was replaced: %v % x", got.Kind(), got.Payload())
		}
		r.o.Sent(got, at(s))
		r.p.HeardJoin(tell(t, zedID, "join"), at(31*s))
		r.o.Sent(r.reply(at(31*s)), at(31*s))
		r.p.HeardJoin(tell(t, bethID, "join"), at(62*s))
		if r.o.Replying() {
			t.Error("a third reply within the hour went past JoinReplies 2")
		}
	})
}

// TestInviteMe: only a Support member of its bot party that claims the player first
// clears its slot, withdraws and whispers "invite me" back.
func TestInviteMe(t *testing.T) {
	setup := func(t *testing.T, role botclient.Role, slot Command, inParty bool) *rig {
		r := newRig(t)
		r.cfg.Persona.Role = role
		r.slot(slot)
		if inParty {
			r.w.Apply(window(abelID, abelID, mateID), t0)
		}
		return r
	}
	t.Run("support in its bot party", func(t *testing.T) {
		r := setup(t, botclient.RoleSupport, joinSlot("Abel Mate"), true)
		r.p.InviteMe(tell(t, talbotID, "invite me"), at(time.Second))
		if r.cfg.Link().Party() != (Command{}) || r.cfg.Link().PartyLeft() != "left" || !r.o.Withdrawing() || r.reacts != 1 {
			t.Errorf("slot %q, left %q, withdrawing %v, %d reactions", r.cfg.Link().Party(), r.cfg.Link().PartyLeft(), r.o.Withdrawing(), r.reacts)
		}
		r.o.Sent(botclient.LeavePartyAction(), at(2*time.Second))
		if got := r.reply(at(2 * time.Second)); !isTell(got, "Talbot", botclient.InviteMeText) {
			t.Errorf("reply %v % x, want invite me", got.Kind(), got.Payload())
		}
	})
	t.Run("another bot claimed the player", func(t *testing.T) {
		r := setup(t, botclient.RoleSupport, joinSlot("Abel Mate"), true)
		r.cfg.PartyClaims.Claim("Talbot", 999, t0)
		r.p.InviteMe(tell(t, talbotID, "invite me"), at(time.Second))
		if r.cfg.Link().Party().Kind == 0 || r.o.Withdrawing() {
			t.Error("a bot obeyed a player another bot claimed")
		}
	})
	for _, tt := range []struct {
		name    string
		role    botclient.Role
		slot    Command
		inParty bool
	}{
		{"a damage member", botclient.RoleDamage, joinSlot("Abel Mate"), true},
		{"a lead", botclient.RoleSupport, leadSlot("Abel"), true},
		{"in no party", botclient.RoleSupport, joinSlot("Abel Mate"), false},
		{"no slot", botclient.RoleSupport, Command{}, true},
	} {
		t.Run(tt.name+" ignores it", func(t *testing.T) {
			r := setup(t, tt.role, tt.slot, tt.inParty)
			r.p.InviteMe(tell(t, talbotID, "invite me"), at(time.Second))
			if r.o.Withdrawing() || r.o.Replying() || r.cfg.Link().Party() != tt.slot {
				t.Errorf("acted on it: withdrawing %v, replying %v, slot %q", r.o.Withdrawing(), r.o.Replying(), r.cfg.Link().Party())
			}
		})
	}
	t.Run("no claim table", func(t *testing.T) {
		r := setup(t, botclient.RoleSupport, joinSlot("Abel Mate"), true)
		r.cfg.PartyClaims = nil
		r.p.InviteMe(tell(t, talbotID, "invite me"), at(time.Second))
		if r.o.Withdrawing() {
			t.Error("acted with no claim table")
		}
	})
}
