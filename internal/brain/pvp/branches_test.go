package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestOwnWakeBeatsALaterSource: the reaction of the model's own, when it is
// earlier than every wake source's, is the one that comes back.
func TestOwnWakeBeatsALaterSource(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.p.AddWake(func(botclient.Event, time.Time) time.Time { return at(time.Hour) })
	if due := r.feed(botclient.ExDuelEnd{}, at(time.Second)); !inReaction(due, at(time.Second)) {
		t.Errorf("reaction at %v, want the model's own, a reaction delay after the event", due)
	}
	// An event the model does not react to takes the source's time.
	if due := r.feed(botclient.StopMove{ObjectID: foeID}, at(time.Second)); !due.Equal(at(time.Hour)) {
		t.Errorf("reaction at %v, want the source's %v", due, at(time.Hour))
	}
}

// TestChallengeDuringADuel: a challenge that comes while a duel is on is kept
// as the latest challenge but does not reset the duel.
func TestChallengeDuringADuel(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	now := r.duelFighting()
	before := r.p.Duel(now)
	r.feed(botclient.ExDuelAskStart{Requester: "stranger"}, now)
	got := r.p.Duel(now)
	if got.Phase != DuelFighting || got.Name != before.Name || got.Opponent != before.Opponent {
		t.Errorf("duel %+v after a challenge in a duel, want it unchanged: %+v", got, before)
	}
	if askedAt, _, _ := r.p.Asked(); !askedAt.Equal(now) {
		t.Errorf("the challenge was kept at %v, want %v", askedAt, now)
	}
}

// TestDeclineHoldIsProcessWide: a decline of the bot's own challenge holds the
// player's name in the process-wide table, a refusal that is not a decline
// (unable to request) does not, nor does a challenge that is not the bot's.
func TestDeclineHoldIsProcessWide(t *testing.T) {
	for _, tt := range []struct {
		name       string
		msg        int32
		challenged bool
		held       bool
	}{
		{"declined", botclient.MsgS1DeclinedYourDuel, true, true},
		{"busy", botclient.MsgS1IsBusyTryLater, true, true},
		{"unable to request", botclient.MsgUnableToRequestDuel, true, false},
		{"not the bot's challenge", botclient.MsgS1DeclinedYourDuel, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
			holds := botclient.NewChallengeHolds()
			r.cfg.Challenges = holds
			r.feed(botclient.ExDuelAskStart{Requester: foeName}, t0)
			r.p.DuelRef(t0).Challenged = tt.challenged
			r.feed(botclient.SystemMessage{ID: tt.msg, Text: [2]string{foeName}}, at(time.Second))
			// Another bot of the process may not challenge the name.
			if got := holds.Claim(foeName, 99, at(2*time.Second)); got == tt.held {
				t.Errorf("another bot's claim = %v, want %v", got, !tt.held)
			}
			if !holds.Claim("someone else", 99, at(2*time.Second)) {
				t.Error("a decline held a name that did not decline")
			}
		})
	}
}

// TestPartyDuelResult: a party duel's win names the winning side's leader; it
// is the bot's win when it names the bot or a party member, else a loss. A
// single duel's win naming a party member is no win of the bot's.
func TestPartyDuelResult(t *testing.T) {
	for _, tt := range []struct {
		name string
		msg  botclient.SystemMessage
		want DuelResult
	}{
		{"the party won, named by a member", botclient.SystemMessage{ID: botclient.MsgS1PartyWonTheDuel, Text: [2]string{"mate"}}, DuelWon},
		{"the party won, named by the bot", botclient.SystemMessage{ID: botclient.MsgS1PartyWonTheDuel, Text: [2]string{"bot7"}}, DuelWon},
		{"the other party won", botclient.SystemMessage{ID: botclient.MsgS1PartyWonTheDuel, Text: [2]string{foeName}}, DuelLost},
		{"a member won a single duel", botclient.SystemMessage{ID: botclient.MsgS1WonTheDuel, Text: [2]string{"mate"}}, DuelLost},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
			r.w.Party = botclient.Party{LeaderID: thirdID, Members: map[int32]*botclient.PartyMate{thirdID: {PartyMember: botclient.PartyMember{Name: "mate"}}}}
			r.feed(botclient.SystemMessage{ID: botclient.MsgTransportedToDuelSite}, t0)
			r.feed(botclient.ExDuelStart{}, at(5*time.Second))
			r.feed(tt.msg, at(8*time.Second))
			if got := r.p.Duel(at(8 * time.Second)).Result; got != tt.want {
				t.Errorf("result = %d, want %d", got, tt.want)
			}
		})
	}
}
