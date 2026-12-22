package botclient_test

import (
	"errors"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the party claims: how the bots of one process keep to one bot
// per party leader. The claim table (botclient.PartyClaims) is the process's
// own state; a spec reads it through its exported methods and, above all,
// through what the bots do with an invitation.

// errPartyClaimLost is the loss of a connection.
var errPartyClaimLost = errors.New("connection lost")

// pcSecondID is the second bot of the process, pcOtherID a third bot of the
// process that holds a claim, and pcGM a game master whose authority the
// bots obey.
const (
	pcSecondID int32 = 0x100000a1
	pcOtherID  int32 = 0x100000a2
	pcGM       int32 = 0x100000a3
)

// pcBot is the bot of object id id and name name, one of the bots of claims,
// entered beside the player Leader. tweak changes its configuration before
// the claim table is applied, as a persona is composed before it.
func pcBot(t *testing.T, claims *botclient.PartyClaims, id int32, name string, tweak ...func(*botclient.BrainConfig)) *spec {
	t.Helper()
	cfg := specConfig()
	for _, f := range tweak {
		f(&cfg)
	}
	claims.Apply(&cfg)
	if cfg.Authority != nil {
		// After the claim table, as cmd/bots does: a known GM is accepted
		// ahead of the claim.
		cfg.Persona = cfg.Authority.Hooks(cfg.Persona)
	}
	s := newSpec(t, cfg)
	ui := me(0, 20, 0)
	ui.ObjectID, ui.Name = id, name
	s.d.Enter(s.now, botclient.Self{ObjectID: id, Name: name}, ui, leader)
	s.sent = append(s.sent, s.d.Sent()...)
	return s
}

// pcBots is two bots of one process and the table they share.
func pcBots(t *testing.T, tweak ...func(*botclient.BrainConfig)) (a, b *spec, claims *botclient.PartyClaims) {
	t.Helper()
	claims = botclient.NewPartyClaims()
	return pcBot(t, claims, selfID, "bot1", tweak...), pcBot(t, claims, pcSecondID, "bot2", tweak...), claims
}

// answers is the party invitation of requester handed to s: whether the bot
// accepts it, as the frame of rule prompt says.
func (s *spec) answers(requester string) bool {
	s.t.Helper()
	s.feed(botclient.AskJoinParty{Requester: requester})
	rule, p := s.next(10 * time.Second)
	a, ok := p.(botwire.ClientRequestAnswerJoinParty)
	if rule != "prompt" || !ok {
		s.t.Fatalf("next frame = rule %q %#v, want the answer of rule prompt", rule, p)
	}
	return a.Accept
}

// wantsAnswer fails the spec unless requester's invitation is accepted by s
// exactly when accept.
func (s *spec) wantsAnswer(requester string, accept bool) {
	s.t.Helper()
	if got := s.answers(requester); got != accept {
		s.t.Fatalf("the invitation of %s answered accept = %v, want %v", requester, got, accept)
	}
}

// pcPlay plays each of the bots on for d, their clocks together.
func pcPlay(d time.Duration, bots ...*spec) {
	for _, s := range bots {
		s.played(d)
	}
}

// pcHolds reports the leader that the bot of object id holds in claims.
func pcHolds(claims *botclient.PartyClaims, id int32) string {
	leader, _, _ := claims.HeldBy(id)
	return leader
}

// Features: partyclaim, prompts.
//
// A leader one bot of the process holds is declined by the others, and the
// bot that holds it keeps it for its party.
func TestSpecPartyClaimRefusesHeldLeader(t *testing.T) {
	a, b, claims := pcBots(t)
	a.wantsAnswer(leaderName, true)
	b.wantsAnswer(leaderName, false)
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("the accepting bot holds %q, want %q", got, leaderName)
	}
	if got := pcHolds(claims, pcSecondID); got != "" {
		t.Errorf("the declining bot holds %q, want none", got)
	}
	if got := claims.Held(); got != 1 {
		t.Errorf("%d leaders held, want 1", got)
	}
}

// Features: partyclaim, prompts.
//
// Whichever bot answers an invitation first takes the leader: the claim is the
// first come's, not the first bot's.
func TestSpecPartyClaimFirstAnswerWins(t *testing.T) {
	for _, tc := range []struct {
		name string
		// firstIsB makes the second bot of the table answer first.
		firstIsB bool
	}{{"first bot", false}, {"second bot", true}} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, claims := pcBots(t)
			first, second := a, b
			if tc.firstIsB {
				first, second = b, a
			}
			first.wantsAnswer(leaderName, true)
			second.wantsAnswer(leaderName, false)
			want := selfID
			if tc.firstIsB {
				want = pcSecondID
			}
			if got, _, ok := claims.HeldBy(want); !ok || got != leaderName {
				t.Errorf("the first bot holds %q, %v, want %q", got, ok, leaderName)
			}
		})
	}
}

// Features: partyclaim, party.
//
// A claim lives as long as the party it won: the party's end (the server's
// PartySmallWindowDeleteAll) gives the leader back to the other bots.
func TestSpecPartyClaimReleasedWhenPartyEnds(t *testing.T) {
	a, b, claims := pcBots(t)
	a.wantsAnswer(leaderName, true)
	a.joined(botclient.Point{X: 50})
	b.wantsAnswer(leaderName, false)
	a.feed(botclient.PartySmallWindowDeleteAll{})
	if got := claims.Held(); got != 0 {
		t.Errorf("%d leaders held after the party ended, want 0", got)
	}
	b.wantsAnswer(leaderName, true)
	if got := pcHolds(claims, pcSecondID); got != leaderName {
		t.Errorf("the second bot holds %q, want %q", got, leaderName)
	}
}

// Features: partyclaim, party.
//
// A bot in its party keeps the claim for as long as the party lasts, however
// long that is.
func TestSpecPartyClaimKeptInParty(t *testing.T) {
	a, b, claims := pcBots(t)
	a.wantsAnswer(leaderName, true)
	a.joined(botclient.Point{X: 50})
	pcPlay(2*time.Minute, a, b)
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("the member holds %q two minutes on, want %q", got, leaderName)
	}
	b.wantsAnswer(leaderName, false)
}

// Features: partyclaim, prompts.
//
// An accepted invitation the server never answers with a party window gives
// its claim back once 15 s have passed (the brain checks about every 1.5 s at
// most, so the spec looks at 14 s and 17 s), so no claim outlives its
// invitation.
func TestSpecPartyClaimLapsesWithoutParty(t *testing.T) {
	a, b, claims := pcBots(t)
	a.wantsAnswer(leaderName, true)
	pcPlay(14*time.Second, a, b)
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("14 s on, the bot holds %q, want %q", got, leaderName)
	}
	b.wantsAnswer(leaderName, false)
	pcPlay(3*time.Second, a, b)
	if got := pcHolds(claims, selfID); got != "" {
		t.Errorf("17 s on, the bot still holds %q", got)
	}
	b.wantsAnswer(leaderName, true)
}

// Features: partyclaim, prompts.
//
// The leader that invites a bot again renews its claim: the 15 s count from
// the last invitation it accepted.
func TestSpecPartyClaimRenewedByHolder(t *testing.T) {
	a, b, claims := pcBots(t)
	a.wantsAnswer(leaderName, true)
	pcPlay(10*time.Second, a, b)
	a.wantsAnswer(leaderName, true)
	pcPlay(10*time.Second, a, b)
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("20 s after the first invitation, 10 s after the second, the bot holds %q, want %q", got, leaderName)
	}
	pcPlay(7*time.Second, a, b)
	if got := pcHolds(claims, selfID); got != "" {
		t.Errorf("17 s after the second invitation, the bot still holds %q", got)
	}
}

// Features: partyclaim, party.
//
// A bot holds one leader at a time: accepting another's invitation gives the
// first leader back to the bots that wait for it.
func TestSpecPartyClaimOneLeaderPerBot(t *testing.T) {
	a, b, claims := pcBots(t)
	a.wantsAnswer(leaderName, true)
	a.wantsAnswer(strangerName, true)
	if got := pcHolds(claims, selfID); got != strangerName {
		t.Errorf("the bot holds %q, want %q", got, strangerName)
	}
	if got := claims.Held(); got != 1 {
		t.Errorf("%d leaders held, want 1", got)
	}
	b.wantsAnswer(leaderName, true)
}

// Features: partyclaim, party.
//
// A leader change reaches a member as the party's window deleted and drawn
// again: the claim does not follow the new leader. The bot stays in the party,
// unclaimed, and another bot may take the party's new leader.
func TestSpecPartyClaimLeaderChange(t *testing.T) {
	a, b, claims := pcBots(t)
	a.wantsAnswer(leaderName, true)
	a.joined(botclient.Point{X: 50})
	a.feed(botclient.PartySmallWindowDeleteAll{})
	a.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	if got := claims.Held(); got != 0 {
		t.Errorf("%d leaders held after the leader changed, want 0", got)
	}
	for _, f := range a.played(10 * time.Second) {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if _, left := p.(botwire.ClientRequestWithdrawParty); err == nil && left {
			t.Errorf("rule %q left the party after its leader changed", f.Rule)
		}
	}
	b.wantsAnswer(leaderName, true)
}

// Features: partyclaim, prompts.
//
// An invitation the bot's persona does not accept takes no claim: a persona
// with no JoinParty declines every one, and one that declines this leader
// leaves it to the bots that accept it.
func TestSpecPartyClaimDeclinedTakesNone(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tweak func(*botclient.BrainConfig)
	}{
		{"no JoinParty", func(cfg *botclient.BrainConfig) { cfg.Persona.JoinParty = nil }},
		{"persona declines", func(cfg *botclient.BrainConfig) {
			cfg.Persona.JoinParty = func(*botclient.World, string, time.Time) bool { return false }
		}},
		{"no party feature", func(cfg *botclient.BrainConfig) {
			cfg.Persona.Features &^= botclient.FeatureSet(1) << botclient.FeatureParty
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := botclient.NewPartyClaims()
			declining := pcBot(t, claims, selfID, "bot1", tc.tweak)
			declining.wantsAnswer(leaderName, false)
			if got := claims.Held(); got != 0 {
				t.Errorf("%d leaders held after the declined invitation, want 0", got)
			}
			pcBot(t, claims, pcSecondID, "bot2").wantsAnswer(leaderName, true)
		})
	}
}

// Features: partyclaim, prompts, kernel.
//
// A GM the bots know takes no claim: every bot of the process takes its
// invitation, and the table holds none.
func TestSpecPartyClaimGMTakesNone(t *testing.T) {
	gm := func(cfg *botclient.BrainConfig) {
		cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{pcGM}, Clock: botclient.NewFakeClock(specStart)})
	}
	a, b, claims := pcBots(t, gm)
	seen := botclient.CharInfo{ObjectID: pcGM, Name: "GM", Pos: botclient.Point{X: 50}}
	a.feed(seen)
	b.feed(seen)
	a.wantsAnswer("GM", true)
	b.wantsAnswer("GM", true)
	if got := claims.Held(); got != 0 {
		t.Errorf("%d leaders held for a GM, want 0", got)
	}
}

// Features: partyclaim, prompts.
//
// A bot that stops gives its claim back, whether its session ends or the
// connection is lost, so the leader waits for no bot that is gone.
func TestSpecPartyClaimReleasedOnStop(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(s *spec)
	}{
		{"session ends", func(s *spec) { s.d.End(s.now) }},
		{"connection lost", func(s *spec) {
			if err := s.d.Lost(s.now, errPartyClaimLost); err == nil {
				s.t.Fatal("a lost connection ended the session with no error")
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, claims := pcBots(t)
			a.wantsAnswer(leaderName, true)
			a.joined(botclient.Point{X: 50})
			b.wantsAnswer(leaderName, false)
			tc.stop(a)
			if got := claims.Held(); got != 0 {
				t.Errorf("%d leaders held after the bot stopped, want 0", got)
			}
			b.wantsAnswer(leaderName, true)
		})
	}
}

// pcMember is a Support bot of the claim table that joined the bot party of
// Leader (a join slot), the second member of it.
func pcMember(t *testing.T, claims *botclient.PartyClaims, id int32, name string) *spec {
	t.Helper()
	s := pcBot(t, claims, id, name, func(cfg *botclient.BrainConfig) { cfg.Persona.Role = botclient.RoleSupport })
	s.slot(botclient.CommandJoin, leaderName)
	s.wantsAnswer(leaderName, true)
	s.joined(botclient.Point{X: 50})
	return s
}

// pcInviteMe is the whisper of the player Stranger.
var pcInviteMe = botclient.CreatureSay{ObjectID: strangerID, Type: botclient.ChatTell, Name: strangerName, Text: "invite me"}

// Features: partyclaim, party.
//
// A player's invite me is obeyed by one member of the bot party that hears
// it: it claims the player, withdraws and whispers invite me back; the other
// members, who find the player claimed, stay. The window that answers the
// withdrawal keeps the claim, and it lapses unless the player's invitation
// comes.
func TestSpecPartyClaimInviteMe(t *testing.T) {
	claims := botclient.NewPartyClaims()
	a := pcMember(t, claims, selfID, "bot1")
	b := pcMember(t, claims, pcSecondID, "bot2")
	a.feed(pcInviteMe)
	b.feed(pcInviteMe)
	a.want(10*time.Second, "command", botwire.ClientRequestWithdrawParty{})
	a.want(10*time.Second, "command", botwire.ClientSay2{Target: strangerName, Text: "invite me", Channel: botwire.ChatTell})
	if got := pcHolds(claims, selfID); got != strangerName {
		t.Errorf("the obeying bot holds %q, want %q", got, strangerName)
	}
	for _, f := range b.played(10 * time.Second) {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil {
			if _, left := p.(botwire.ClientRequestWithdrawParty); left {
				t.Errorf("rule %q: the second bot left too", f.Rule)
			}
		}
	}
	if got := pcHolds(claims, pcSecondID); got != "" {
		t.Errorf("the second bot holds %q, want none", got)
	}
	a.feed(botclient.PartySmallWindowDeleteAll{})
	if got := pcHolds(claims, selfID); got != strangerName {
		t.Errorf("after its withdrawal the bot holds %q, want %q", got, strangerName)
	}
	pcPlay(17*time.Second, a, b)
	if got := pcHolds(claims, selfID); got != "" {
		t.Errorf("17 s with no invitation, the bot still holds %q", got)
	}
}

// Features: partyclaim, party.
//
// The player's invitation after an invite me is accepted by the bot that
// obeyed it, not by another bot of the process, and the party it joins keeps
// the claim. A member of a bot party holds no claim for the leader of its
// slot: that join is accepted ahead of the persona.
func TestSpecPartyClaimInviteMeInvitation(t *testing.T) {
	claims := botclient.NewPartyClaims()
	a := pcMember(t, claims, selfID, "bot1")
	b := pcMember(t, claims, pcSecondID, "bot2")
	a.feed(pcInviteMe)
	a.want(10*time.Second, "command", botwire.ClientRequestWithdrawParty{})
	a.want(10*time.Second, "command", botwire.ClientSay2{Target: strangerName, Text: "invite me", Channel: botwire.ChatTell})
	a.feed(botclient.PartySmallWindowDeleteAll{})
	b.wantsAnswer(strangerName, false)
	a.wantsAnswer(strangerName, true)
	a.feed(botclient.PartySmallWindowAll{LeaderID: strangerID, Members: []botclient.PartyMember{{ObjectID: strangerID, Name: strangerName, HP: 100, MaxHP: 100, Level: 20}}})
	pcPlay(30*time.Second, a, b)
	if got := pcHolds(claims, selfID); got != strangerName {
		t.Errorf("30 s after the invitation the member holds %q, want %q", got, strangerName)
	}
	// The player's party ends: the claim goes with it.
	a.feed(botclient.PartySmallWindowDeleteAll{})
	if got := claims.Held(); got != 0 {
		t.Errorf("%d leaders held after the party ended, want 0", got)
	}
}

// The specs below hold the claim table itself, with no invitation: the claim a
// bot took is seeded through the table's exported Claim, as the answer to an
// invitation does (Persona.JoinParty, wrapped by Apply), so the rules of the
// claim (its lapse, its end with the party, its release when the bot stops)
// stand apart from the rule that answers the invitation (prompts).

// pcSeed is the bot a, one of the bots of claims, holding leader as if it had
// accepted that leader's invitation at the bot's clock.
func pcSeed(t *testing.T, claims *botclient.PartyClaims, a *spec, leader string) {
	t.Helper()
	if !claims.Claim(leader, selfID, a.now) {
		t.Fatalf("the table refused %s's claim for the bot", leader)
	}
}

// pcTaken reports whether a bot of object id pcOtherID may claim leader now:
// whether the table holds it for no bot.
func pcTaken(claims *botclient.PartyClaims, a *spec, leader string) bool {
	return !claims.Claim(leader, pcOtherID, a.now)
}

// Features: partyclaim.
//
// A claim the server never answers with a party window is given back once 15 s
// have passed since it was taken (the brain checks about every 1.5 s at most,
// so the spec looks at 14 s and 17 s).
func TestSpecPartyClaimTakenLapses(t *testing.T) {
	claims := botclient.NewPartyClaims()
	a := pcBot(t, claims, selfID, "bot1")
	pcSeed(t, claims, a, leaderName)
	pcPlay(14*time.Second, a)
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("14 s on, the bot holds %q, want %q", got, leaderName)
	}
	pcPlay(3*time.Second, a)
	if got := claims.Held(); got != 0 {
		t.Errorf("17 s on, %d leaders held, want 0", got)
	}
	if pcTaken(claims, a, leaderName) {
		t.Error("the leader stays held after its claim lapsed")
	}
}

// Features: partyclaim.
//
// A claim the bot joined a party with is kept for as long as the party lasts,
// however long that is.
func TestSpecPartyClaimTakenKeptInParty(t *testing.T) {
	claims := botclient.NewPartyClaims()
	a := pcBot(t, claims, selfID, "bot1")
	pcSeed(t, claims, a, leaderName)
	a.joined(botclient.Point{X: 50})
	pcPlay(2*time.Minute, a)
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("the member holds %q two minutes on, want %q", got, leaderName)
	}
}

// Features: partyclaim.
//
// The party's end (the server's PartySmallWindowDeleteAll) gives the leader
// back at once, and a leader change reaches the member as the window deleted
// and drawn again: the claim does not follow the new leader.
func TestSpecPartyClaimTakenEndsWithParty(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after []botclient.Event
	}{
		{"party ended", nil},
		{"leader changed", []botclient.Event{botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := botclient.NewPartyClaims()
			a := pcBot(t, claims, selfID, "bot1")
			pcSeed(t, claims, a, leaderName)
			a.joined(botclient.Point{X: 50})
			a.feed(botclient.PartySmallWindowDeleteAll{})
			a.feed(tc.after...)
			if got := claims.Held(); got != 0 {
				t.Errorf("%d leaders held after the party's window was deleted, want 0", got)
			}
			if pcTaken(claims, a, leaderName) {
				t.Error("the leader stays held after its party's window was deleted")
			}
		})
	}
}

// Features: partyclaim.
//
// A claim pending the bot's own withdrawal (an invite me) survives the window
// that answers the withdrawal, and then lapses like any claim unless the
// player's invitation comes.
func TestSpecPartyClaimPendingSurvivesTheWindow(t *testing.T) {
	claims := botclient.NewPartyClaims()
	a := pcBot(t, claims, selfID, "bot1")
	if !claims.ClaimPending(strangerName, selfID, a.now) {
		t.Fatal("the table refused the pending claim")
	}
	a.joined(botclient.Point{X: 50})
	a.feed(botclient.PartySmallWindowDeleteAll{})
	if got := pcHolds(claims, selfID); got != strangerName {
		t.Errorf("after the window the bot holds %q, want %q", got, strangerName)
	}
	pcPlay(17*time.Second, a)
	if got := claims.Held(); got != 0 {
		t.Errorf("17 s with no invitation, %d leaders held, want 0", got)
	}
}

// Features: partyclaim.
//
// A bot that stops gives its claim back, whether its session ends or the
// connection is lost, so the leader waits for no bot that is gone.
func TestSpecPartyClaimTakenReleasedOnStop(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(s *spec)
	}{
		{"session ends", func(s *spec) { s.d.End(s.now) }},
		{"connection lost", func(s *spec) {
			if err := s.d.Lost(s.now, errPartyClaimLost); err == nil {
				s.t.Fatal("a lost connection ended the session with no error")
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := botclient.NewPartyClaims()
			a := pcBot(t, claims, selfID, "bot1")
			pcSeed(t, claims, a, leaderName)
			a.joined(botclient.Point{X: 50})
			tc.stop(a)
			if got := claims.Held(); got != 0 {
				t.Errorf("%d leaders held after the bot stopped, want 0", got)
			}
			if pcTaken(claims, a, leaderName) {
				t.Error("the leader stays held after its bot stopped")
			}
		})
	}
}
