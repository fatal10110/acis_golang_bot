package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestEngagedHandler: the attack in flight ends on a refused click, a change of
// target, the loss of the bot's target, the stop of its attack and the death
// of its target; the target of another or an unrelated event leaves it.
func TestEngagedHandler(t *testing.T) {
	tests := []struct {
		name string
		ev   botclient.Event
		kept bool
	}{
		{"a refused click", botclient.ActionFailed{}, false},
		{"another target selected", botclient.MyTargetSelected{ObjectID: mob2ID}, false},
		{"the same target selected", botclient.MyTargetSelected{ObjectID: mobID}, true},
		{"the bot's target lost", botclient.TargetUnselected{ObjectID: selfID}, false},
		{"another's target lost", botclient.TargetUnselected{ObjectID: mob2ID}, true},
		{"the bot's attack stopped", botclient.AutoAttackStop{ObjectID: selfID}, false},
		{"another's attack stopped", botclient.AutoAttackStop{ObjectID: mob2ID}, true},
		{"the target died", botclient.Die{ObjectID: mobID}, false},
		{"another died", botclient.Die{ObjectID: mob2ID}, true},
		{"an unrelated event", botclient.StopMove{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, Point{}, nil, nil, Hooks{})
			var atk Action
			atk.SetKind(botclient.ActAttack)
			atk.SetObject(mobID)
			r.send(atk, t0)
			r.c.Engaged(tt.ev)
			if kept := r.c.EngagedOn() == mobID; kept != tt.kept {
				t.Errorf("engaged on the target = %v, want %v", kept, tt.kept)
			}
		})
	}
}

// TestOnceHandler: the Once record goes when the bot takes another target than
// the enemy it is for, or loses its own; selecting itself keeps it.
func TestOnceHandler(t *testing.T) {
	tests := []struct {
		name string
		ev   botclient.Event
		kept bool
	}{
		{"self selected for a self step", botclient.MyTargetSelected{ObjectID: selfID}, true},
		{"the same enemy selected", botclient.MyTargetSelected{ObjectID: mobID}, true},
		{"another enemy selected", botclient.MyTargetSelected{ObjectID: mob2ID}, false},
		{"the bot's target lost", botclient.TargetUnselected{ObjectID: selfID}, false},
		{"another's target lost", botclient.TargetUnselected{ObjectID: mob2ID}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fought(t, Hooks{}, windStrike)
			r.send(castAction(windStrike, mobID, false, false), t0)
			r.c.OnceCast(ownCast(windStrike, mobID, 0), t0.Add(time.Second))
			r.c.Once(tt.ev)
			if kept := len(r.c.once.skills) > 0; kept != tt.kept {
				t.Errorf("once kept = %v, want %v", kept, tt.kept)
			}
		})
	}
}

// TestForgetsOnGone: what the bot kept of a creature goes with it: its opener,
// its Once record, its side cast, its attempts.
func TestForgetsOnGone(t *testing.T) {
	r := fought(t, Hooks{}, windStrike)
	now := at(time.Second)
	r.send(castAction(windStrike, mobID, false, true), now)
	r.c.OnceCast(ownCast(windStrike, mobID, 0), now.Add(time.Second))
	r.c.side, r.c.sided = sideCast{target: mobID, skill: windStrike}, mobID
	r.c.ForgetOpened(mob2ID)
	r.c.ForgetOnce(mob2ID)
	r.c.ForgetSide(mob2ID)
	r.c.ForgetTries(mob2ID)
	if r.c.OpenedOn() != mobID || len(r.c.once.skills) == 0 || r.c.side.target != mobID || r.c.sided != mobID || r.c.tries[mobID] == 0 {
		t.Fatal("another's going took what was kept of the monster")
	}
	r.c.ForgetOpened(mobID)
	r.c.ForgetOnce(mobID)
	r.c.ForgetSide(mobID)
	r.c.ForgetTries(mobID)
	if r.c.OpenedOn() != 0 || len(r.c.once.skills) != 0 || r.c.side.target != 0 || r.c.sided != 0 || r.c.tries[mobID] != 0 {
		t.Errorf("the monster's going left opened %d once %+v side %+v sided %d tries %d", r.c.OpenedOn(), r.c.once, r.c.side, r.c.sided, r.c.tries[mobID])
	}
}

// TestSwingLanded: the bot's own hits start their targets' attempts over, and
// another's do not.
func TestSwingLanded(t *testing.T) {
	r := fought(t, Hooks{}, windStrike)
	var atk Action
	atk.SetKind(botclient.ActAttack)
	atk.SetObject(mobID)
	r.send(atk, t0)
	r.c.SwingLanded(botclient.Attack{AttackerID: mob2ID, Hits: []botclient.AttackHit{{TargetID: mobID}}}, t0)
	if r.c.tries[mobID] != 1 {
		t.Fatal("another's swing started the attempts over")
	}
	r.c.SwingLanded(botclient.Attack{AttackerID: selfID, Hits: []botclient.AttackHit{{TargetID: mobID}}}, t0)
	if r.c.tries[mobID] != 0 {
		t.Error("the bot's own swing left its attempts")
	}
}

// TestMoveSent: a move or a sit/stand toggle drops the attack in flight, and a
// toggle starts the settle window the server's answer ends.
func TestMoveSent(t *testing.T) {
	r := fought(t, Hooks{})
	var atk, sit Action
	atk.SetKind(botclient.ActAttack)
	atk.SetObject(mobID)
	sit.SetKind(botclient.ActSitStand)
	r.send(atk, t0)
	r.send(sit, t0)
	if r.c.EngagedOn() != 0 {
		t.Error("a toggle leaves the attack in flight")
	}
	if got := r.stand.Action(t0.Add(time.Second)); got.Kind() != botclient.ActHold {
		t.Error("the toggle opens no settle window")
	}
	r.c.Settled(botclient.ChangeWaitType{ObjectID: mob2ID})
	if got := r.stand.Action(t0.Add(time.Second)); got.Kind() != botclient.ActHold {
		t.Error("another's answer ended the window")
	}
	r.c.Settled(botclient.ChangeWaitType{ObjectID: selfID})
	if got := r.stand.Action(t0.Add(time.Second)); got.Kind() != botclient.ActSitStand {
		t.Error("the bot's answer did not end the window")
	}
}
