package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestRuleAlive holds the rule to a dead bot: a living one matches nothing.
func TestRuleAlive(t *testing.T) {
	r := newRig(t)
	if _, ok := r.d.Rule(t0); ok {
		t.Error("the rule matched a bot that is alive")
	}
}

// TestRuleOffer holds the answer to a resurrection offer: ahead of the policy,
// by the persona's AcceptResurrection, in the offer's own message and
// requester, and only for the two questions a dead bot answers.
func TestRuleOffer(t *testing.T) {
	for _, tt := range []struct {
		name   string
		accept bool
		dlg    botclient.ConfirmDlg
		want   botwire.ClientDlgAnswer
		ok     bool
	}{
		{"accept", true, botclient.ConfirmDlg{MessageID: 1510, Name: "Mage", RequesterID: leaderID}, botwire.ClientDlgAnswer{MessageID: 1510, Accept: true, RequesterID: leaderID}, true},
		{"decline", false, botclient.ConfirmDlg{MessageID: 1510, Name: "Mage", RequesterID: leaderID}, botwire.ClientDlgAnswer{MessageID: 1510, RequesterID: leaderID}, true},
		{"restore", true, botclient.ConfirmDlg{MessageID: 332, RequesterID: mateID}, botwire.ClientDlgAnswer{MessageID: 332, Accept: true, RequesterID: mateID}, true},
		{"another question", true, botclient.ConfirmDlg{MessageID: 614, RequesterID: mateID}, botwire.ClientDlgAnswer{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.persona.Recover.AcceptResurrection = tt.accept
			r.persona.Death = restart
			r.die(t0)
			r.w.Apply(tt.dlg, t0)
			a, ok := r.d.Rule(at(time.Second))
			if !ok {
				t.Fatal("the rule did not match a dead bot")
			}
			if !tt.ok {
				if a.Kind() != botclient.ActRestart {
					t.Fatalf("a question that is no resurrection's got %v, want the policy's restart", a.Kind())
				}
				return
			}
			if a.Kind() != botclient.ActDlgAnswer {
				t.Fatalf("kind %v, want an answer to the offer", a.Kind())
			}
			if got := string(a.Payload()); got != string(botwire.EncodeDlgAnswer(tt.want.MessageID, tt.want.Accept, tt.want.RequesterID)) {
				t.Errorf("payload %x, want the answer %+v", a.Payload(), tt.want)
			}
		})
	}
}

// TestRuleWait holds a party's wait: a bot in a party with a member alive to
// raise it holds where it lies until ResurrectWait, and then runs the policy;
// with no member alive, or no wait, or no party, it does not wait.
func TestRuleWait(t *testing.T) {
	for _, tt := range []struct {
		name    string
		members []botclient.PartyMember
		wait    time.Duration
		after   time.Duration
		restart bool
		reason  string
	}{
		{"no party", nil, 5 * time.Minute, 0, true, restartNoParty},
		{"a member lives, inside the wait", []botclient.PartyMember{{ObjectID: leaderID, HP: 50, MaxHP: 100}}, 5 * time.Minute, 4 * time.Minute, false, ""},
		{"the wait elapsed", []botclient.PartyMember{{ObjectID: leaderID, HP: 50, MaxHP: 100}}, 5 * time.Minute, 5 * time.Minute, true, restartWaitOut},
		{"no member alive", []botclient.PartyMember{{ObjectID: leaderID, HP: 0, MaxHP: 100}}, 5 * time.Minute, 0, true, restartNoRaiser},
		{"a member of unknown vitals counts alive", []botclient.PartyMember{{ObjectID: leaderID}}, 5 * time.Minute, time.Minute, false, ""},
		{"no wait", []botclient.PartyMember{{ObjectID: leaderID, HP: 50, MaxHP: 100}}, 0, 0, true, restartNoWait},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.persona.Recover.ResurrectWait = tt.wait
			r.persona.Death = restart
			if tt.members != nil {
				r.party(tt.members...)
			}
			r.die(t0)
			a, ok := r.d.Rule(at(tt.after))
			if !ok {
				t.Fatal("the rule did not hold a dead bot")
			}
			if got := a.Kind() == botclient.ActRestart; got != tt.restart {
				t.Fatalf("restart = %v, want %v", got, tt.restart)
			}
			if tt.restart {
				r.d.RestartSent(at(tt.after))
				if got := r.one("bot: restart")["reason"]; got != tt.reason {
					t.Errorf("reason = %v, want %q", got, tt.reason)
				}
			}
		})
	}
}

// TestRuleNoPolicy holds a dead bot with no death policy where it lies.
func TestRuleNoPolicy(t *testing.T) {
	r := newRig(t)
	r.die(t0)
	if a, ok := r.d.Rule(t0); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule = %v %v, want a hold", a.Kind(), ok)
	}
}

// TestRestartRetry holds a restart to restartRetry: the sent request, and the
// answer to an offer, start the clock; a restart the policy asks inside it is
// held, and one after it goes out; the record is written once a death.
func TestRestartRetry(t *testing.T) {
	r := newRig(t)
	r.persona.Death = restart
	r.die(t0)
	a, _ := r.d.Rule(t0)
	if a.Kind() != botclient.ActRestart {
		t.Fatalf("kind %v, want the policy's restart", a.Kind())
	}
	r.d.RestartSent(t0)
	if a, ok := r.d.Rule(at(restartRetry - time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("a restart inside the retry wait went out: %v %v", a.Kind(), ok)
	}
	a, _ = r.d.Rule(at(restartRetry))
	if a.Kind() != botclient.ActRestart {
		t.Fatalf("no restart after the retry wait, got %v", a.Kind())
	}
	r.d.RestartSent(at(restartRetry))
	if got := r.records("bot: restart"); len(got) != 1 {
		t.Errorf("%d restart records, want one a death", len(got))
	}
	r.d.Revived(botclient.Revive{ObjectID: selfID}, at(time.Minute))
	r.d.RestartSent(at(2 * time.Minute))
	if got := r.records("bot: restart"); len(got) != 2 {
		t.Errorf("%d restart records after a revival, want the next death's too", len(got))
	}
}

// TestResurrection holds the answer to an offer and the revival: the sent
// answer closes the offer and starts the retry clock, the revival logs who
// raised the bot and how long it lay dead, a declined or restarted one logs
// none, and another creature's Revive is none of the bot's.
func TestResurrection(t *testing.T) {
	r := newRig(t)
	r.persona.Death = restart
	r.die(t0)
	r.w.Apply(botclient.ConfirmDlg{MessageID: 1510, Name: "Mage", RequesterID: leaderID}, t0)
	r.d.DlgAnswerSent(at(30 * time.Second))
	if r.w.Prompts.Resurrect.Open {
		t.Error("the offer stays open after the answer")
	}
	if a, ok := r.d.Rule(at(31 * time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("a restart went out right after the answer: %v %v", a.Kind(), ok)
	}
	r.d.Revived(botclient.Revive{ObjectID: leaderID}, at(31*time.Second))
	if got := r.records("bot: resurrected"); len(got) != 0 {
		t.Fatalf("another creature's Revive logged %v", got)
	}
	var revived int
	r.hooks.Revived = func(time.Time) { revived++ }
	r.d.Revived(botclient.Revive{ObjectID: selfID}, at(31*time.Second))
	rec := r.one("bot: resurrected")
	if rec["reviver"] != "Mage" || rec["dead_s"] != 30.0 || revived != 1 {
		t.Errorf("record %v with %d revived calls, want Mage after 30 s and one call", rec, revived)
	}

	// A declined offer is no resurrection, and nor is a revival after a restart.
	r.persona.Recover.AcceptResurrection = false
	r.die(at(time.Hour))
	r.w.Apply(botclient.ConfirmDlg{MessageID: 1510, Name: "Mage", RequesterID: leaderID}, at(time.Hour))
	r.d.DlgAnswerSent(at(time.Hour + time.Second))
	r.d.Revived(botclient.Revive{ObjectID: selfID}, at(time.Hour+2*time.Second))
	r.persona.Recover.AcceptResurrection = true
	r.die(at(2 * time.Hour))
	r.w.Apply(botclient.ConfirmDlg{MessageID: 1510, Name: "Mage", RequesterID: leaderID}, at(2*time.Hour))
	r.d.RestartSent(at(2*time.Hour + time.Minute))
	r.d.Revived(botclient.Revive{ObjectID: selfID}, at(2*time.Hour+2*time.Minute))
	if got := r.records("bot: resurrected"); len(got) != 1 {
		t.Errorf("%d resurrected records, want only the accepted one", len(got))
	}
}

// TestEnteredDead holds the entered-dead mark: a Die of the bot before its first
// decision is the character entering the world dead, read before the Die
// applies; after the decision, or for another creature, or for a bot already
// dead, it is none.
func TestEnteredDead(t *testing.T) {
	r := newRig(t)
	if r.d.EnteredDead(botclient.Die{ObjectID: wolfID}) {
		t.Error("a monster's Die is the bot's entry")
	}
	if !r.d.EnteredDead(botclient.Die{ObjectID: selfID}) {
		t.Error("the bot's Die before its first decision is not the entry")
	}
	if r.d.EnteredDead(botclient.UserInfo{}) {
		t.Error("an event that is no Die is the entry")
	}
	r.settle()
	if r.d.EnteredDead(botclient.Die{ObjectID: selfID}) {
		t.Error("a Die after the first decision is the entry")
	}
	r2 := newRig(t)
	r2.w.Apply(botclient.Die{ObjectID: selfID}, t0)
	if r2.d.EnteredDead(botclient.Die{ObjectID: selfID}) {
		t.Error("a Die of a bot already dead is the entry")
	}
}
