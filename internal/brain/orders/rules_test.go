package orders

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestRuleCommand holds rule "command" to the present ruleCommand: the
// withdrawal goes first, then the reply, a frame the pacer holds passes the
// rule, and a withdrawal for a party the bot is no longer in is dropped with
// the leader watch.
func TestRuleCommand(t *testing.T) {
	tell := botclient.TellAction(gmName, "hi")
	tests := []struct {
		name      string
		inParty   bool
		withdraw  bool
		reply     bool
		allow     bool
		want      botclient.ActionKind
		ok        bool
		watch     int
		withdraws bool
	}{
		{name: "nothing asked"},
		{name: "a reply", reply: true, allow: true, want: botclient.ActTell, ok: true},
		{name: "a reply the chat gate holds", reply: true, want: 0},
		{name: "a withdrawal before the reply", inParty: true, withdraw: true, reply: true, allow: true, want: botclient.ActLeaveParty, ok: true, withdraws: true},
		{name: "a withdrawal the pacer holds", inParty: true, withdraw: true, reply: true, want: 0, withdraws: true},
		{name: "a withdrawal of no party is dropped, the reply goes", withdraw: true, reply: true, allow: true, want: botclient.ActTell, ok: true, watch: 1},
		{name: "a withdrawal of no party and no reply", withdraw: true, allow: true, watch: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, orderFeatures)
			r.c.allow = tt.allow
			o := r.orders()
			if tt.inParty {
				r.inParty(gmID)
			}
			if tt.withdraw {
				o.Withdraw()
			}
			if tt.reply {
				o.Reply(tell)
			}
			a, ok := o.Rule(t0)
			if ok != tt.ok || (ok && a.Kind() != tt.want) {
				t.Errorf("rule = %v %v, want %v %v", a.Kind(), ok, tt.want, tt.ok)
			}
			if r.c.watch != tt.watch || o.Withdrawing() != tt.withdraws {
				t.Errorf("watch resets %d, withdrawing %t; want %d, %t", r.c.watch, o.Withdrawing(), tt.watch, tt.withdraws)
			}
		})
	}
}

// TestRuleStay holds rule "stay" to the present ruleStay: a stop of a move under
// way to where it stands, a hold with no frame otherwise, and the mate drops
// logged at each decision.
func TestRuleStay(t *testing.T) {
	r := newRig(t, orderFeatures)
	o := r.orders()
	if _, ok := o.StayRule(t0); ok {
		t.Fatal("rule stay held a bot not ordered to stay")
	}
	r.obeyed("stay", t0)
	a, ok := o.StayRule(t0)
	if !ok || a.Kind() != 0 || r.c.mates != 1 {
		t.Errorf("a bot standing: rule = %v %v, mates %d; want a hold with no frame", a.Kind(), ok, r.c.mates)
	}
	r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: 2000}}, t0)
	a, ok = o.StayRule(at(time.Second))
	if !ok || a.Kind() != botclient.ActMove || r.c.mates != 2 {
		t.Errorf("a bot walking: rule = %v %v, mates %d; want a move", a.Kind(), ok, r.c.mates)
	}
}

// TestSent holds the send hook to the present send: a withdrawal sent ends the
// one waiting, an answer to an invitation drops it with the leader watch, and a
// frame of the reply's kind clears the reply.
func TestSent(t *testing.T) {
	tests := []struct {
		name      string
		sent      botclient.Action
		withdraw  bool
		reply     bool
		wantWith  bool
		wantReply bool
		watch     int
	}{
		{name: "a withdrawal sent", sent: botclient.LeavePartyAction(), withdraw: true, reply: true, wantReply: true},
		{name: "an answer drops the withdrawal and the watch", sent: botclient.AnswerPartyAction(true), withdraw: true, reply: true, wantReply: true, watch: 1},
		{name: "an answer with none waiting", sent: botclient.AnswerPartyAction(true), reply: true, wantReply: true},
		{name: "the reply sent", sent: botclient.TellAction("Other", "bye"), withdraw: true, reply: true, wantWith: true},
		{name: "another kind", sent: botclient.MoveAction(botclient.Point{}, botclient.Point{}), withdraw: true, reply: true, wantWith: true, wantReply: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, orderFeatures)
			o := r.orders()
			if tt.withdraw {
				o.Withdraw()
			}
			if tt.reply {
				o.Reply(botclient.TellAction(gmName, "hi"))
			}
			o.Sent(tt.sent, t0)
			if o.Withdrawing() != tt.wantWith || o.Replying() != tt.wantReply || r.c.watch != tt.watch {
				t.Errorf("withdrawing %t, replying %t, watch %d; want %t, %t, %d", o.Withdrawing(), o.Replying(), r.c.watch, tt.wantWith, tt.wantReply, tt.watch)
			}
		})
	}
}

// TestFollowedAssisted holds the readers of the orders to the present followed
// and assisted: the commander first, else the party leader, unless a go sent
// the bot elsewhere, and a leader that is the bot itself is nobody's.
func TestFollowedAssisted(t *testing.T) {
	r := newRig(t, orderFeatures)
	o := r.orders()
	if o.Followed() != 0 || o.Assisted() != 0 {
		t.Fatal("a bot in no party follows or assists")
	}
	r.inParty(gmID)
	if o.Followed() != gmID || o.Assisted() != gmID || o.Following() != 0 {
		t.Errorf("in a party: followed %d, assisted %d, following %d", o.Followed(), o.Assisted(), o.Following())
	}
	r.c.assistTarget = 77
	if a, target := o.Assist(); a != gmID || target != 77 {
		t.Errorf("Assist = %d, %d, want %d, 77", a, target, gmID)
	}
	if err := r.panel(botclient.Command{Kind: botclient.CommandGo, Arg: "near"}, false, t0); err != nil {
		t.Fatal(err)
	}
	if o.Followed() != 0 {
		t.Errorf("after a go the bot follows %d", o.Followed())
	}
	r.inParty(selfID)
	if o.Assisted() != 0 {
		t.Errorf("the bot assists %d, its own party's leader", o.Assisted())
	}
	r.obeyed("assist", t0)
	if o.Assisted() != gmID || o.Assisting() != gmID {
		t.Errorf("assisted %d", o.Assisted())
	}
}

// TestCommandOnNilOrders holds a panel command given to a feature that is off
// to its refusal.
func TestCommandOnNilOrders(t *testing.T) {
	var o *Orders
	m := botclient.CommandMail(botclient.Command{Kind: botclient.CommandStay}, false)
	o.Command(m, t0)
	if err := <-m.Answer(); err != ErrOff {
		t.Errorf("answer = %v, want %v", err, ErrOff)
	}
}
