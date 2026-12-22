package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// inReaction reports whether due is a PvP reaction to an event at now: the
// reaction delay PvPReactMin to PvPReactMax later.
func inReaction(due, now time.Time) bool {
	return !due.Before(now.Add(200*time.Millisecond)) && !due.After(now.Add(600*time.Millisecond))
}

// TestDuelFlow: a duel's phases from the challenge to its end, what each
// packet and message moves, and when the bot may attack its opponent.
func TestDuelFlow(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)

	due := r.feed(botclient.ExDuelAskStart{Requester: foeName}, t0)
	if !inReaction(due, t0) {
		t.Errorf("the reaction to a challenge is due at %v, want %v to %v", due, at(200*time.Millisecond), at(600*time.Millisecond))
	}
	askedAt, askedDue, party := r.p.Asked()
	if !askedAt.Equal(t0) || !askedDue.Equal(due) || party {
		t.Errorf("Asked = %v %v %v, want the challenge's time, its reaction, a duel for one", askedAt, askedDue, party)
	}
	if d := r.p.Duel(t0); d.Phase != DuelAsked || d.Name != foeName || r.p.InDuel(t0) {
		t.Errorf("duel %+v after a challenge, want asked by %s and not in a duel", d, foeName)
	}
	if d := r.p.Duel(at(duelAskOpen + time.Second)); d.Phase != DuelIdle {
		t.Errorf("a challenge unanswered for %v is %v, want dropped", duelAskOpen, d.Phase)
	}

	// The acceptance starts the countdown, the start and the opponent's first
	// window start the fight, and the bot attacks it a reaction later.
	r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, at(time.Second))
	if d := r.p.Duel(at(time.Second)); d.Phase != DuelCountdown || !r.p.InDuel(at(time.Second)) {
		t.Fatalf("duel %+v after the acceptance, want the countdown", d)
	}
	if got := r.p.DuelOpponent(at(time.Second)); got != foeID {
		t.Errorf("DuelOpponent by name = %d, want %d", got, foeID)
	}
	if !r.p.DuelFoeOf(foeID, at(time.Second)) || r.p.DuelFoeOf(thirdID, at(time.Second)) || r.p.DuelFoeOf(0, at(time.Second)) {
		t.Error("DuelFoeOf does not name the opponent alone")
	}
	if got := r.p.DuelFoe(at(time.Second)); got != 0 {
		t.Errorf("DuelFoe in the countdown = %d, want none", got)
	}
	r.feed(botclient.ExDuelReady{}, at(6*time.Second))
	due = r.feed(botclient.ExDuelStart{}, at(6*time.Second))
	if !inReaction(due, at(6*time.Second)) || r.p.Duel(at(6*time.Second)).Phase != DuelStarted {
		t.Errorf("start: reaction %v, phase %v", due, r.p.Duel(at(6*time.Second)).Phase)
	}
	// The window of the bot itself and the countdown's windows start nothing.
	if due := r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: selfID, HP: 100, MaxHP: 100}, at(6*time.Second)); !due.IsZero() {
		t.Errorf("the bot's own window woke the bot at %v", due)
	}
	due = r.feed(botclient.ExDuelUpdateUserInfo{Name: foeName, ObjectID: foeID, HP: 90, MaxHP: 100, CP: 30, MaxCP: 40}, at(7*time.Second))
	d := r.p.Duel(at(7 * time.Second))
	if d.Phase != DuelFighting || d.Opponent != foeID || !d.FightFrom.Equal(due) || !inReaction(due, at(7*time.Second)) {
		t.Errorf("duel %+v after the first window, want fighting %d from %v", d, foeID, due)
	}
	if rec := r.p.Opponent(foeID); rec.HP != 90 || rec.MaxHP != 100 || rec.CP != 30 || rec.MaxCP != 40 {
		t.Errorf("the window left the record at %+v", rec)
	}
	if got := r.p.DuelFoe(at(7 * time.Second)); got != 0 {
		t.Errorf("DuelFoe before the reaction delay = %d, want none", got)
	}
	if got := r.p.DuelFoe(due); got != foeID {
		t.Errorf("DuelFoe = %d, want %d", got, foeID)
	}

	// The result, the end and the result that outlives it.
	r.feed(botclient.SystemMessage{ID: botclient.MsgS1WonTheDuel, Text: [2]string{"bot7"}}, at(30*time.Second))
	if d := r.p.Duel(at(30 * time.Second)); d.Phase != DuelOver || d.Result != DuelWon {
		t.Errorf("duel %+v after a win, want over and won", d)
	}
	if got := r.p.DuelFoe(at(30 * time.Second)); got != 0 {
		t.Errorf("DuelFoe once over = %d, want none", got)
	}
	r.feed(botclient.ExDuelEnd{}, at(31*time.Second))
	if d := r.p.Duel(at(31 * time.Second)); d.Phase != DuelIdle || d.Result != DuelWon || r.p.InDuel(at(31*time.Second)) {
		t.Errorf("duel %+v after its end, want idle with the result kept", d)
	}
}

// TestDuelResults: the messages that decide a duel, the result each gives
// and what is counted of it.
func TestDuelResults(t *testing.T) {
	for _, tt := range []struct {
		name string
		msg  botclient.SystemMessage
		want DuelResult
	}{
		{"the opponent won", botclient.SystemMessage{ID: botclient.MsgS1WonTheDuel, Text: [2]string{foeName}}, DuelLost},
		{"the bot won", botclient.SystemMessage{ID: botclient.MsgS1WonTheDuel, Text: [2]string{"bot7"}}, DuelWon},
		{"a tie", botclient.SystemMessage{ID: botclient.MsgDuelEndedInTie}, DuelTie},
		{"the opponent withdrew", botclient.SystemMessage{ID: botclient.MsgS1WithdrewS2Won, Text: [2]string{foeName, "bot7"}}, DuelNoResult},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var counted []DuelResult
			r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{DuelDecided: func(r DuelResult) { counted = append(counted, r) }})
			r.duelFighting()
			due := r.feed(tt.msg, at(8*time.Second))
			d := r.p.Duel(at(8 * time.Second))
			if d.Phase != DuelOver || d.Result != tt.want || !inReaction(due, at(8*time.Second)) {
				t.Errorf("duel %+v, reaction %v: want over with result %d", d, due, tt.want)
			}
			if (tt.want != DuelNoResult) != (len(counted) == 1) || len(counted) == 1 && counted[0] != tt.want {
				t.Errorf("counted %v, want the result %d once", counted, tt.want)
			}
			if r.p.InDuel(at(8*time.Second+duelOverLimit+time.Second)) || r.p.Duel(at(8*time.Second+duelOverLimit+time.Second)).Phase != DuelIdle {
				t.Error("a duel over for longer than duelOverLimit is still on")
			}
		})
	}
}

// TestDuelStale: a duel whose ExDuelEnd was lost is dropped past duelLimit
// from its countdown, its result kept.
func TestDuelStale(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.feed(botclient.SystemMessage{ID: botclient.MsgS1AcceptedYourDuel, Text: [2]string{foeName}}, at(time.Minute))
	r.p.DuelRef(at(time.Minute)).Result = DuelLost
	if !r.p.InDuel(at(time.Minute + duelLimit)) {
		t.Error("a duel is over at its limit")
	}
	if r.p.InDuel(at(time.Minute + duelLimit + time.Second)) {
		t.Error("a duel past its limit is on")
	}
	if got := r.p.Duel(at(time.Minute + duelLimit + time.Second)).Result; got != DuelLost {
		t.Errorf("result after the drop = %d, want the earlier %d", got, DuelLost)
	}
}

// TestDuelRefused: a refusal or decline of the bot's own challenge is held
// against the player; one of another's or none open is not.
func TestDuelRefused(t *testing.T) {
	for _, tt := range []struct {
		name       string
		msg        int32
		challenged bool
		open       bool
		held       bool
		wakes      bool
	}{
		{"declined", botclient.MsgS1DeclinedYourDuel, true, true, true, true},
		{"busy", botclient.MsgS1IsBusyTryLater, true, true, true, true},
		{"refused with a reason", botclient.MsgS1CannotDuelPrivateStore, true, true, true, true},
		{"unable to request", botclient.MsgUnableToRequestDuel, true, true, false, true},
		{"a challenge that is not the bot's", botclient.MsgS1DeclinedYourDuel, false, true, false, true},
		{"no challenge open", botclient.MsgS1DeclinedYourDuel, false, false, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var held []string
			var unable int
			r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{
				DuelRefused:  func(name string, _ time.Time) { held = append(held, name) },
				UnableToDuel: func(time.Time) { unable++ },
			})
			if tt.open {
				r.feed(botclient.ExDuelAskStart{Requester: foeName}, t0)
				r.p.DuelRef(t0).Challenged = tt.challenged
			}
			due := r.feed(botclient.SystemMessage{ID: tt.msg, Text: [2]string{foeName}}, at(time.Second))
			if (len(held) == 1) != tt.held || tt.held && held[0] != foeName {
				t.Errorf("held %v, want %v", held, tt.held)
			}
			if !due.IsZero() != tt.wakes {
				t.Errorf("reaction %v, want one: %v", due, tt.wakes)
			}
			if tt.open && r.p.Duel(at(time.Second)).Phase != DuelIdle {
				t.Error("the challenge is still open")
			}
			if (unable == 1) != (tt.msg == botclient.MsgUnableToRequestDuel) {
				t.Errorf("unable to request told %d times", unable)
			}
		})
	}
}

// TestPartyDuel: every window of the other side names a foe, one at 1 HP a
// defeated one; the bot's click on a frozen foe is told by 692.
func TestPartyDuel(t *testing.T) {
	var clicked int32
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{GuardClicked: func() int32 { return clicked }})
	r.feed(botclient.SystemMessage{ID: botclient.MsgTransportedToDuelSite}, t0)
	if d := r.p.Duel(t0); d.Phase != DuelCountdown || !d.Party {
		t.Fatalf("duel %+v after the transport, want a party duel's countdown", d)
	}
	r.feed(botclient.ExDuelStart{}, at(5*time.Second))
	r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: foeID, HP: 100, MaxHP: 100}, at(5*time.Second))
	r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: thirdID, HP: 1, MaxHP: 100}, at(6*time.Second))
	d := r.p.Duel(at(6 * time.Second))
	if d.Phase != DuelFighting || len(d.Foes) != 2 || d.Foes[foeID] || !d.Foes[thirdID] {
		t.Errorf("duel %+v, want fighting with the foes %d on its feet and %d defeated", d, foeID, thirdID)
	}
	if !r.p.DuelFoeOf(thirdID, at(6*time.Second)) || !r.p.DuelFoeOf(foeID, at(6*time.Second)) {
		t.Error("a foe of the other side is none")
	}
	if got := r.p.DuelFoe(at(7 * time.Second)); got != 0 {
		t.Errorf("DuelFoe = %d: the duels feature picks the foe of a party duel", got)
	}
	r.p.DuelRef(at(7 * time.Second)).Opponent = thirdID
	r.p.Hooks().PartyDuelLive = func(id int32, _ time.Time) bool { return id == thirdID }
	if got := r.p.DuelFoe(at(7 * time.Second)); got != thirdID {
		t.Errorf("DuelFoe = %d, want the live foe %d", got, thirdID)
	}
	clicked = thirdID
	if due := r.feed(botclient.SystemMessage{ID: botclient.MsgOtherPartyIsFrozen}, at(8*time.Second)); !inReaction(due, at(8*time.Second)) {
		t.Errorf("692 woke the bot at %v", due)
	}
	if d := r.p.Duel(at(8 * time.Second)); d.Phase != DuelFighting || d.Opponent != 0 || !d.Foes[thirdID] {
		t.Errorf("duel %+v after a click on a frozen foe, want it still fighting with no foe picked", d)
	}
	// Out of a party duel the same message ends the duel.
	one := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	one.duelFighting()
	one.feed(botclient.SystemMessage{ID: botclient.MsgOtherPartyIsFrozen}, at(8*time.Second))
	if got := one.p.Duel(at(8 * time.Second)).Phase; got != DuelOver {
		t.Errorf("692 in a duel for one left the phase %v, want over", got)
	}
}

// TestDuelDamageDealt: the damage the bot dealt its target is taken off its
// record, CP first, then HP.
func TestDuelDamageDealt(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, CP: 300, MaxCP: 300}, t0)
	r.feed(botclient.StatusUpdate{ObjectID: foeID, Set: botclient.StatusHP | botclient.StatusMaxHP, HP: 500, MaxHP: 1000}, t0)
	r.w.Target = foeID
	r.feed(botclient.SystemMessage{ID: botclient.MsgYouDidS1Dmg, Number: 400}, at(time.Second))
	if rec := r.p.Opponent(foeID); rec.CP != 0 || rec.HP != 400 {
		t.Errorf("record CP %d HP %d after 400 damage, want 0 and 400", rec.CP, rec.HP)
	}
	r.feed(botclient.SystemMessage{ID: botclient.MsgYouDidS1Dmg, Number: 1000}, at(time.Second))
	if rec := r.p.Opponent(foeID); rec.HP != 0 {
		t.Errorf("HP %d after more damage than it had, want 0", rec.HP)
	}
}

// TestCombatZoneMessages: the siege hears of the zone the bot enters or
// leaves, unless an Olympiad match is on (the stadium's notice).
func TestCombatZoneMessages(t *testing.T) {
	var entered []bool
	olympiad := false
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{
		CombatZone: func(e bool, _ time.Time) { entered = append(entered, e) },
		InOlympiad: func(time.Time) bool { return olympiad },
	})
	r.feed(botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}, t0)
	r.feed(botclient.SystemMessage{ID: botclient.MsgLeftCombatZone}, t0)
	olympiad = true
	r.feed(botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}, t0)
	if len(entered) != 2 || !entered[0] || entered[1] {
		t.Errorf("zone notices %v, want entered then left, none in a match", entered)
	}
}
