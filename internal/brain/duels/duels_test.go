package duels

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestDeclinesWhatItDoesNotTake: a persona that takes no duels declines the open
// challenge of either kind at once, until it lapses; an answer sent closes it.
func TestDeclinesWhatItDoesNotTake(t *testing.T) {
	for _, party := range []bool{false, true} {
		r := newRig(t, false)
		r.player(foeID, foeName, botclient.Point{X: 30})
		r.feed(botclient.ExDuelAskStart{Requester: foeName, Party: party}, t0)
		a, ok := r.d.Rule(t0)
		if !ok || !isAnswer(a, party, false) {
			t.Fatalf("party %v: Rule = %v %v, want the decline", party, a.Kind(), ok)
		}
		if _, ok := r.d.Rule(at(pvp.AskOpen + time.Second)); ok {
			t.Errorf("party %v: a challenge open past its time is declined", party)
		}
		r.p.DuelAnswerSent(a, t0)
		if _, ok := r.d.Rule(t0); ok {
			t.Errorf("party %v: the challenge is declined twice", party)
		}
	}
}

// TestAnswerer: a persona that takes duels leaves the answer to the player hunting's
// answerer; with none it declines at once.
func TestAnswerer(t *testing.T) {
	r := newRig(t, true)
	r.player(foeID, foeName, botclient.Point{X: 30})
	if _, ok := r.d.Rule(t0); ok {
		t.Error("the row matches with no challenge and no duel")
	}
	r.feed(botclient.ExDuelAskStart{Requester: foeName}, t0)
	a, ok := r.d.Rule(t0)
	if !ok || !isAnswer(a, false, false) {
		t.Fatalf("with no answerer Rule = %v %v, want the decline", a.Kind(), ok)
	}

	var yes botclient.Action
	yes.SetKind(botclient.ActDuelAnswer)
	yes.SetYes(true)
	asked := 0
	r.d.Hooks().Answer = func(time.Time) (botclient.Action, bool) { asked++; return yes, true }
	if got, ok := r.d.Rule(t0); !ok || !got.Yes() || asked != 1 {
		t.Errorf("Rule = yes %v, %v after %d asks, want the answerer's yes", got.Yes(), ok, asked)
	}
	r.d.Hooks().Answer = func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false }
	if _, ok := r.d.Rule(t0); ok {
		t.Error("the row matches while the answerer waits for its reaction")
	}
}

// TestFightsTheOpponent: from the first window the row attacks the opponent after
// the PvP reaction, holds in the countdown and with no opponent, and sits up the
// bot first.
func TestFightsTheOpponent(t *testing.T) {
	r := newRig(t, true)
	r.player(foeID, foeName, botclient.Point{X: 30})
	if _, ok := r.d.Rule(t0); ok {
		t.Fatal("the row matches outside a duel")
	}
	r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, t0)
	if a, ok := r.d.Rule(at(time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("in the countdown Rule = %v %v, want a hold", a.Kind(), ok)
	}
	fight := r.duelFighting()
	a, ok := r.d.Rule(fight)
	if !ok || a.Kind() != botclient.ActAttack && a.Kind() != botclient.ActSelect || a.Object() != foeID {
		t.Errorf("in the fight Rule = %v on %d (%v), want an attack on %d", a.Kind(), a.Object(), ok, foeID)
	}
	r.w.Self.Sitting = true
	if a, ok := r.d.Rule(fight); !ok || a.Kind() != botclient.ActSitStand {
		t.Errorf("sitting, Rule = %v %v, want the sit/stand toggle", a.Kind(), ok)
	}
	r.stand.Sent(fight)
	if a, ok := r.d.Rule(fight.Add(time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("a toggle waiting for the server, Rule = %v %v, want a hold", a.Kind(), ok)
	}
	r.w.Self.Sitting = false
	r.feed(botclient.DeleteObject{ObjectID: foeID}, fight)
	if a, ok := r.d.Rule(fight); !ok || a.Kind() != 0 {
		t.Errorf("with the opponent out of sight Rule = %v %v, want a hold", a.Kind(), ok)
	}
}

// TestPartyDuelLive: a foe is live while the party duel fights, from its first
// window, the bot not defeated, the foe named by a window and not at 1 HP, a player
// and no bot.
func TestPartyDuelLive(t *testing.T) {
	r := newRig(t, true)
	r.player(foeID, foeName, botclient.Point{X: 30})
	r.player(foeB, "Botfoe", botclient.Point{X: 60})
	if r.d.PartyDuelLive(foeID, t0) {
		t.Error("a foe is live outside a duel")
	}
	fight := r.partyFighting()
	if r.d.PartyDuelLive(foeID, at(5*time.Second)) {
		t.Error("a foe is live before the reaction after the first window")
	}
	if !r.d.PartyDuelLive(foeID, fight) {
		t.Error("a foe named by a window is not live in the fight")
	}
	if r.d.PartyDuelLive(thirdUnnamed, fight) {
		t.Error("a player no window named is live")
	}
	r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: foeID, HP: 1, MaxHP: 100}, fight)
	if r.d.PartyDuelLive(foeID, fight) {
		t.Error("a foe at 1 HP is live")
	}
	r.p.DuelRef(fight).Down = true
	if r.d.PartyDuelLive(foeB, fight) {
		t.Error("a foe is live with the bot defeated")
	}
}

const thirdUnnamed = int32(0x10000009)

// TestPartyFoe: in a party duel the row fights the nearest live foe, keeps it while
// it stays live, moves to the next when it falls, and holds when the bot is
// defeated.
func TestPartyFoe(t *testing.T) {
	r := newRig(t, true)
	r.player(foeID, "Near", botclient.Point{X: 30})
	r.player(foeB, "Far", botclient.Point{X: 200})
	fight := r.partyFighting().Add(time.Second)
	a, ok := r.d.Rule(fight)
	if !ok || a.Object() != foeID {
		t.Fatalf("Rule = %v on %d (%v), want an attack on the nearest foe %d", a.Kind(), a.Object(), ok, foeID)
	}
	if got := r.p.DuelRef(fight).Opponent; got != foeID {
		t.Errorf("the foe picked is %d, want %d", got, foeID)
	}
	// A nearer player of the other side does not take the fight from the foe it keeps.
	r.player(mateID, "Nearer", botclient.Point{X: 5})
	r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: mateID, HP: 100, MaxHP: 100}, fight)
	if a, _ := r.d.Rule(fight); a.Object() != foeID {
		t.Errorf("the row left its foe for %d", a.Object())
	}
	r.feed(botclient.ExDuelUpdateUserInfo{ObjectID: foeID, HP: 1, MaxHP: 100}, fight)
	if a, _ := r.d.Rule(fight); a.Object() != mateID {
		t.Errorf("with its foe down the row fights %d, want the nearest live one %d", a.Object(), mateID)
	}
	r.w.Self.HP = 1
	if a, ok := r.d.Rule(fight); !ok || a.Kind() != 0 {
		t.Errorf("defeated, Rule = %v %v, want a hold", a.Kind(), ok)
	}
	if !r.p.DuelRef(fight).Down {
		t.Error("the bot at 1 HP is not marked defeated")
	}
}
