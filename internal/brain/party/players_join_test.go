package party

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// joinFrom is player i's whispered join: players who are in no window and have
// no name in the cast.
func joinFrom(t testing.TB, i int) botclient.Tell {
	t.Helper()
	id := int32(0x30000400 + i)
	name := string(rune('P'+i)) + "ia"
	tl, ok := botclient.ParseTell(id, name, "join")
	if !ok {
		t.Fatal("join is no command")
	}
	return tl
}

func playerName(i int) string { return string(rune('P'+i)) + "ia" }

// invitedNames runs rule "party" at each offset and returns the names it invites,
// in order; it fails on a frame that is no invitation.
func (r *rig) invitedNames(ds ...time.Duration) []string {
	r.t.Helper()
	var got []string
	for _, d := range ds {
		a, ok := r.rule(d)
		if !ok {
			continue
		}
		if a.Kind() != botclient.ActInviteParty {
			r.t.Fatalf("at %v: frame %v, want an invitation", d, a.Kind())
		}
		for _, n := range []string{"Abel", "Beth", "Cole", "Mate", "Talbot", playerName(0), playerName(1), playerName(2), "Cara", "Quin"} {
			if isFrame(a, botclient.ActInviteParty, inviteAction(n, byTurn).Payload()) {
				got = append(got, n)
			}
		}
	}
	return got
}

// TestJoinQueue: the join queue's cases of the present TestPartyJoinWhisper that
// the table of TestHeardJoin does not carry: how a player's answer, a 164, a
// full party, a listed member's place and the slot's end move the queue.
func TestJoinQueue(t *testing.T) {
	s := time.Second
	wait := botclient.LeadPolicy{}.WithDefaults().InviteWait
	retry := botclient.LeadPolicy{}.WithDefaults().InviteRetry
	guests := func(n int) []int32 {
		ids := []int32{abelID}
		for i := range n {
			ids = append(ids, int32(i+1))
		}
		return ids
	}
	t.Run("after a listed member's invitation", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel Beth"))
		if got := r.invitedNames(0); !slices.Equal(got, []string{"Abel"}) {
			t.Fatalf("invited %q, want Abel in flight", got)
		}
		r.p.HeardJoin(joinFrom(t, 0), at(s))
		// Abel declines: its InviteRetry starts, and the player goes next.
		r.feed(botclient.JoinParty{Response: 0}, at(3*s))
		if got := r.invitedNames(4 * s); !slices.Equal(got, []string{playerName(0)}) {
			t.Fatalf("invited %q after Abel, want the player", got)
		}
		// The player declines: off the queue, no InviteRetry of his own.
		r.feed(botclient.JoinParty{Response: 0}, at(5*s))
		if _, held := r.p.lead.retry[playerName(0)]; held {
			t.Error("a declining join player waits an InviteRetry")
		}
		if got := r.invitedNames(6 * s); !slices.Equal(got, []string{"Beth"}) {
			t.Fatalf("invited %q after the player, want Beth", got)
		}
		r.feedAll(at(7*s), added(bethID)...)
		if got := r.invitedNames(8*s, 3*s+retry-time.Millisecond); got != nil {
			t.Fatalf("invited %q inside Abel's retry, want none", got)
		}
		if got := r.invitedNames(3*s + retry); !slices.Equal(got, []string{"Abel"}) {
			t.Errorf("invited %q at Abel's retry, want Abel again", got)
		}
	})
	t.Run("164 on the player", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		r.feed(window(selfID, abelID), t0)
		r.p.HeardJoin(joinFrom(t, 0), at(s))
		if got := r.invitedNames(2 * s); !slices.Equal(got, []string{playerName(0)}) {
			t.Fatalf("invited %q, want the player", got)
		}
		r.feed(botclient.SystemMessage{ID: botclient.MsgWaitingForReply}, at(3*s))
		if got := r.invitedNames(4*s, 3*s+wait-time.Millisecond); got != nil {
			t.Fatalf("invited %q inside InviteWait, want none", got)
		}
		if got := r.invitedNames(3*s + wait); !slices.Equal(got, []string{playerName(0)}) {
			t.Errorf("invited %q after InviteWait, want the player again", got)
		}
	})
	t.Run("every place queued", func(t *testing.T) {
		// Seven members, the bot the eighth: one place, the first player's.
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		r.feed(window(selfID, guests(6)...), t0)
		r.p.HeardJoin(joinFrom(t, 0), at(s))
		r.p.HeardJoin(joinFrom(t, 1), at(s))
		if got := r.reply(at(s)); !isTell(got, playerName(1), botclient.ReplyJoinPartyFull) {
			t.Errorf("reply %v % x, want the second player told the party is full", got.Kind(), got.Payload())
		}
		if got := r.invitedNames(2 * s); !slices.Equal(got, []string{playerName(0)}) {
			t.Fatalf("invited %q, want the first player", got)
		}
		// The first player's invitation is in flight: his place counts still.
		r.o.Sent(r.reply(at(2*s)), at(2*s))
		r.p.HeardJoin(joinFrom(t, 2), at(3*s))
		if got := r.reply(at(3 * s)); !isTell(got, playerName(2), botclient.ReplyJoinPartyFull) {
			t.Errorf("reply %v % x, want the third player told the party is full while the first is invited", got.Kind(), got.Payload())
		}
	})
	t.Run("a queued player in the party is dropped", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		r.feed(window(selfID), t0)
		r.p.HeardJoin(joinFrom(t, 0), at(s))
		r.feed(botclient.PartySmallWindowAdd{LeaderID: selfID, Loot: byTurn, Member: botclient.PartyMember{ObjectID: int32(0x30000400), Name: playerName(0)}}, at(s))
		if got := r.invitedNames(2 * s); !slices.Equal(got, []string{"Abel"}) {
			t.Errorf("invited %q, want Abel: the player is a member already", got)
		}
		if len(r.p.lead.queue) != 0 {
			t.Errorf("queue %q, want it empty", r.p.lead.queue)
		}
	})
	t.Run("a listed member's place", func(t *testing.T) {
		// Abel in and six players: seven members and one free place, which the
		// first player's join takes before the slot lists Beth.
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		r.feed(window(selfID, guests(6)...), t0)
		r.p.HeardJoin(joinFrom(t, 0), at(s))
		r.slot(leadSlot("Abel Beth"))
		// 9 - 8 - 1 = 0: full, and Beth, not the player, gets the place.
		r.p.HeardJoin(joinFrom(t, 1), at(2*s))
		if got := r.reply(at(2 * s)); !isTell(got, playerName(1), botclient.ReplyJoinPartyFull) {
			t.Errorf("reply %v % x, want the second player told the party is full", got.Kind(), got.Payload())
		}
		if got := r.invitedNames(3 * s); !slices.Equal(got, []string{"Beth"}) {
			t.Fatalf("invited %q, want Beth", got)
		}
		r.feedAll(at(4*s), added(bethID)...)
		if got := r.invitedNames(5*s, 25*s); got != nil {
			t.Fatalf("invited %q with nine members, want none", got)
		}
		if !slices.Equal(r.p.lead.queue, []string{playerName(0)}) {
			t.Fatalf("queue %q, want the first player waiting", r.p.lead.queue)
		}
		// Beth leaves: her place stays hers, so the player still waits.
		r.feedAll(at(26*s), botclient.SystemMessage{ID: botclient.MsgLeftParty, Text: [2]string{"Beth"}}, botclient.PartySmallWindowDelete{ObjectID: bethID, Name: "Beth"})
		if got := r.invitedNames(27*s, 26*s+retry-time.Millisecond); got != nil {
			t.Fatalf("invited %q after Beth left, want none", got)
		}
		if got := r.invitedNames(26*s + retry); !slices.Equal(got, []string{"Beth"}) {
			t.Errorf("invited %q, want Beth back before the player", got)
		}
	})
	t.Run("queue cleared with the slot", func(t *testing.T) {
		r := newRig(t)
		r.slot(leadSlot("Abel"))
		if got := r.invitedNames(0); !slices.Equal(got, []string{"Abel"}) {
			t.Fatalf("invited %q, want Abel", got)
		}
		// The first player waits behind Abel's invitation.
		r.p.HeardJoin(joinFrom(t, 0), at(s))
		r.p.ClearSlot()
		r.feed(botclient.JoinParty{Response: 0}, at(2*s))
		r.slot(leadSlot("Beth"))
		if got := r.invitedNames(3 * s); !slices.Equal(got, []string{"Beth"}) {
			t.Fatalf("invited %q after the new slot, want Beth: the cleared queue is gone", got)
		}
		// The second player is invited, his slot is cleared, a 164 follows: he
		// is not queued again for the lead slot after it.
		r.feed(botclient.JoinParty{Response: 0}, at(4*s))
		r.p.HeardJoin(joinFrom(t, 1), at(4*s))
		if got := r.invitedNames(5 * s); !slices.Equal(got, []string{playerName(1)}) {
			t.Fatalf("invited %q, want the second player", got)
		}
		r.p.ClearSlot()
		r.feed(botclient.SystemMessage{ID: botclient.MsgWaitingForReply}, at(6*s))
		r.slot(leadSlot("Cara"))
		if got := r.invitedNames(7*s, 6*s+wait); !slices.Equal(got, []string{"Cara"}) {
			t.Errorf("invited %q, want Cara alone", got)
		}
		if len(r.p.lead.queue) != 0 {
			t.Errorf("queue %q, want it empty", r.p.lead.queue)
		}
	})
}
