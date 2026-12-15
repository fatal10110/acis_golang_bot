package botclient_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the raise (docs/parties/members.md, "A member dies"): a
// raiser's cast on a fallen member, its walk back to one out of sight, and the
// records of a resurrection received and of a restart with its reason (#1277).

// Features: party, death.
const raiseSkill int32 = 1016 // Resurrection

// recordsOf are the records of msg, in order.
func (l *logged) recordsOf(msg string) []map[string]any {
	l.t.Helper()
	var found []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(l.log.String()), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			l.t.Fatalf("log line %q: %v", line, err)
		}
		if r["msg"] == msg {
			found = append(found, r)
		}
	}
	return found
}

// held are the "bot: raise held" reasons logged for the corpse, in order.
func (l *logged) held() []string {
	var reasons []string
	for _, r := range l.recordsOf("bot: raise held") {
		reasons = append(reasons, r["reason"].(string))
	}
	return reasons
}

// leaderDown is the leader's party row once it lies dead.
var leaderDown = botclient.PartySmallWindowUpdate{Member: botclient.PartyMember{
	ObjectID: leaderID, Name: leaderName, HP: 0, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20,
}}

// clericBehindLeader is a level 20 Cleric that knows Resurrection and took a
// player leader's invitation: the second member of its party, the leader in
// sight at 50.
func clericBehindLeader(t *testing.T) *logged {
	t.Helper()
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t) // a member walks after its leader
	l := newLogged(t, cfg)
	l.enter(me(botclient.ClassCleric, 20, 0), knows(raiseSkill), leader)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	l.settle()
	return l
}

// raiseFrames are the frames of rule "raise" among sent, decoded.
func raiseFrames(t *testing.T, sent []botclient.Sent) []botwire.ClientPacket {
	t.Helper()
	var out []botwire.ClientPacket
	for _, f := range sent {
		if f.Rule != "raise" {
			continue
		}
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// An in-sight corpse is raised once the raiser's fight ends: the combat
// stance (15 s past the last blow) holds the raise, and the stance ending
// starts it: the corpse selected, then Resurrection on it.
func TestSpecRaiseAfterTheFightEnds(t *testing.T) {
	l := clericBehindLeader(t)
	l.feed(botclient.AutoAttackStart{ObjectID: selfID}, botclient.Die{ObjectID: leaderID}, leaderDown)
	if got := raiseFrames(t, l.played(10*time.Second)); len(got) != 0 {
		t.Fatalf("raised in combat: %#v", got)
	}
	l.feed(botclient.AutoAttackStop{ObjectID: selfID})
	rule, p := l.next(5 * time.Second)
	if sel, ok := p.(botwire.ClientAction); rule != "raise" || !ok || sel.ObjectID != leaderID {
		t.Fatalf("after the fight: rule %q %#v, want the leader selected", rule, p)
	}
	l.feed(botclient.MyTargetSelected{ObjectID: leaderID})
	l.want(5*time.Second, "raise", castOf(raiseSkill))
	if got := l.held(); len(got) != 2 || got[0] != "in_combat" || got[1] != "raising" {
		t.Fatalf("raise held reasons = %v, want [in_combat raising]", got)
	}
}

// A raiser that sees the corpse go out of sight walks back to where
// PartyMemberPosition last put it, and raises it once it is in sight again.
func TestSpecRaiseWalksBackToACorpseOutOfSight(t *testing.T) {
	l := clericBehindLeader(t)
	corpse := botclient.Point{X: 900}
	l.feed(botclient.Die{ObjectID: leaderID}, leaderDown, botclient.DeleteObject{ObjectID: leaderID},
		botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: corpse}}})
	rule, p := l.next(5 * time.Second)
	walk, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "raise" || !ok || walk.To.X <= 0 {
		t.Fatalf("out of sight: rule %q %#v, want a walk toward the corpse by rule raise", rule, p)
	}
	l.feed(placed(botclient.Point{X: 700}), botclient.CharInfo{ObjectID: leaderID, Name: leaderName, Pos: corpse, Dead: true})
	rule, p = l.next(10 * time.Second)
	if sel, ok := p.(botwire.ClientAction); rule != "raise" || !ok || sel.ObjectID != leaderID {
		t.Fatalf("corpse in sight: rule %q %#v, want it selected", rule, p)
	}
	if got := l.held(); len(got) == 0 || got[0] != "walking" {
		t.Fatalf("raise held reasons = %v, want walking first", got)
	}
}

// A raiser does not leave for a corpse out of sight while something hits it,
// and says why.
func TestSpecRaiseDoesNotWalkUnderAttack(t *testing.T) {
	l := clericBehindLeader(t)
	l.feed(botclient.Die{ObjectID: leaderID}, leaderDown, botclient.DeleteObject{ObjectID: leaderID},
		botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: botclient.Point{X: 900}}}},
		monster(0x20000001, 20001, botclient.Point{X: 40}),
		botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}})
	if got := raiseFrames(t, l.played(5*time.Second)); len(got) != 0 {
		t.Fatalf("raise frames under attack: %#v", got)
	}
	if got := l.held(); len(got) == 0 || got[0] != "in_combat" && got[0] != "unsafe" {
		t.Fatalf("raise held reasons = %v, want a reason", got)
	}
}

// A dead party member with no member alive restarts at once, and its record
// says why; one with a member alive waits ResurrectWait, then restarts with
// that reason.
func TestSpecDeathRestartReason(t *testing.T) {
	for _, tt := range []struct {
		name    string
		leader  botclient.PartyMember
		wait    time.Duration // the restart is not before it; 0: at once
		reason  string
		members float64
	}{
		{name: "no raiser", leader: leaderDown.Member, reason: "no_raiser"},
		{name: "wait elapsed", leader: leaderRow, wait: 5 * time.Minute, reason: "wait_elapsed", members: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Nav = botclient.FixtureNav(t)
			l := newLogged(t, cfg)
			l.enter(me(0, 20, 0), leader)
			l.feed(botclient.AskJoinParty{Requester: leaderName})
			l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
			l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{tt.leader}})
			l.settle()
			died := l.now
			l.feed(sessionDie(true))
			if tt.wait > 0 {
				if got := countFrames[botwire.ClientRequestRestartPoint](l.framesFor(tt.wait - time.Second)); got != 0 {
					t.Fatalf("restarted %d times inside the wait", got)
				}
				l.want(15*time.Second, "dead", sessionRestart)
			} else {
				l.want(5*time.Second, "dead", sessionRestart)
			}
			if tt.wait == 0 && l.now.Sub(died) > 5*time.Second {
				t.Fatalf("restart %s after the death, want at once", l.now.Sub(died))
			}
			recs := l.recordsOf("bot: restart")
			if len(recs) != 1 || recs[0]["reason"] != tt.reason || recs[0]["members_alive"] != tt.members {
				t.Fatalf("restart records = %v, want one with reason %q and members_alive %v", recs, tt.reason, tt.members)
			}
		})
	}
}

// A resurrection the dead bot accepts is logged at its revival, with who
// raised it; the restart that follows a lapsed offer logs a restart, not a
// resurrection.
func TestSpecResurrectionReceivedIsLogged(t *testing.T) {
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0), leader)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	l.settle()
	l.feed(sessionDie(true))
	l.framesFor(30 * time.Second)
	l.feed(botclient.ConfirmDlg{MessageID: 1510, Name: leaderName, RequesterID: leaderID})
	l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: 1510, Accept: true, RequesterID: leaderID})
	l.feed(botclient.Revive{ObjectID: selfID})
	recs := l.recordsOf("bot: resurrected")
	if len(recs) != 1 || recs[0]["reviver"] != leaderName || recs[0]["dead_s"] != 30.0 {
		t.Fatalf("resurrected records = %v, want one by %s after 30 s", recs, leaderName)
	}
	if got := l.recordsOf("bot: restart"); len(got) != 0 {
		t.Fatalf("restart records = %v, want none", got)
	}
}
