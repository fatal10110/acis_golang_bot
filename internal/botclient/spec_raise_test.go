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
	return clericWith(t, cfg, selfID)
}

// clericWith is clericBehindLeader over cfg, as the character id: a second
// raiser of the process shares the first's RaiseClaims (cfg.Raises) and
// differs in its object id.
func clericWith(t *testing.T, cfg botclient.BrainConfig, id int32) *logged {
	t.Helper()
	l := newLogged(t, cfg)
	self := me(botclient.ClassCleric, 20, 0)
	self.ObjectID = id
	l.d.Enter(l.now, botclient.Self{ObjectID: id, Name: "bot1"}, self, knows(raiseSkill), leader)
	l.sent = append(l.sent, l.d.Sent()...)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	l.settle()
	return l
}

// corpseOutOfSight is the events of the leader dying, going out of sight and
// being reported at pos.
func corpseOutOfSight(pos botclient.Point) []botclient.Event {
	return []botclient.Event{
		botclient.Die{ObjectID: leaderID},
		leaderDown,
		botclient.DeleteObject{ObjectID: leaderID},
		botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: pos}}},
	}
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

// Features: party.
//
// An in-sight corpse is raised once the raiser's fight ends when a monster
// keeps hitting it: the combat stance with an attacker holds the raise, and
// the stance ending starts it: the corpse selected, then Resurrection on it.
func TestSpecRaiseAfterTheFightEnds(t *testing.T) {
	l := clericBehindLeader(t)
	l.feed(botclient.AutoAttackStart{ObjectID: selfID}, monster(0x20000001, 20001, botclient.Point{X: 40}),
		botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}},
		botclient.Die{ObjectID: leaderID}, leaderDown)
	if got := raiseFrames(t, l.played(5*time.Second)); len(got) != 0 {
		t.Fatalf("raised in combat under attack: %#v", got)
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

// Features: party.
//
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

// Features: party.
//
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
	if got := l.held(); len(got) != 1 || got[0] != "unsafe" {
		t.Fatalf("raise held reasons = %v, want [unsafe]", got)
	}
}

// Features: death, party.
//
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

// Features: death.
//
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
	// The offer lapses at the next death: the bot restarts after its wait and
	// the village revival that follows is no resurrection.
	l.feed(sessionDie(true))
	if got := countFrames[botwire.ClientRequestRestartPoint](l.framesFor(6 * time.Minute)); got == 0 {
		t.Fatal("no restart after the wait")
	}
	l.feed(botclient.Revive{ObjectID: selfID})
	if got := l.recordsOf("bot: resurrected"); len(got) != 1 {
		t.Fatalf("resurrected records after a restart = %v, want the one before", got)
	}
	if got := l.recordsOf("bot: restart"); len(got) != 1 || got[0]["reason"] != "wait_elapsed" {
		t.Fatalf("restart records = %v, want one with reason wait_elapsed", got)
	}
}

// Features: party.
//
// A walk to a corpse that leads nowhere is not walked again at every
// decision: where it arrives with no corpse in sight, or no route leads on,
// rule raise leaves the corpse alone until its report changes, and another
// raiser of the process may claim it meanwhile.
func TestSpecRaiseLeavesACorpseItFoundNothingAt(t *testing.T) {
	claims := botclient.NewRaiseClaims()
	cfg := specConfig()
	cfg.Nav, cfg.Raises = botclient.FixtureNav(t), claims
	first := clericWith(t, cfg, selfID)
	second := clericWith(t, cfg, selfID+0x100)
	corpse := botclient.Point{X: 900}
	first.feed(corpseOutOfSight(corpse)...)
	if rule, p := first.next(5 * time.Second); rule != "raise" || !isWalk(p) {
		t.Fatalf("first raiser: rule %q %#v, want a walk toward the corpse", rule, p)
	}
	// The first holds the claim: the second does not walk to the same corpse.
	second.feed(corpseOutOfSight(corpse)...)
	if got := raiseFrames(t, second.played(10*time.Second)); len(got) != 0 {
		t.Fatalf("second raiser walked to a claimed corpse: %#v", got)
	}
	if got := second.held(); len(got) == 0 || got[len(got)-1] != "claimed" {
		t.Fatalf("second raiser reasons = %v, want claimed", got)
	}
	// The first arrives and finds no corpse: it sends no more frames for it,
	// and the claim is the second's to take.
	first.feed(placed(botclient.Point{X: 700}))
	if got := raiseFrames(t, first.played(40*time.Second)); len(got) > 1 {
		t.Fatalf("first raiser after arriving: %d raise frames, want no walk again: %#v", len(got), got)
	}
	if got := first.held(); got[len(got)-1] != "not_found" {
		t.Fatalf("first raiser reasons = %v, want not_found last", got)
	}
	if got := raiseFrames(t, second.played(10*time.Second)); len(got) == 0 || !isWalk(got[0]) {
		t.Fatalf("second raiser after the release: %#v, want a walk toward the corpse", got)
	}
	// A report that puts the corpse elsewhere ends the hold.
	first.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: botclient.Point{X: 1500}}}})
	if got := raiseFrames(t, first.played(10*time.Second)); len(got) == 0 || !isWalk(got[0]) {
		t.Fatalf("first raiser after a new report: %#v, want a walk", got)
	}
}

// Features: party.
//
// With no way to the corpse the raiser plans no route at every decision: its
// reason is no_route once and rule raise sends nothing.
func TestSpecRaiseNoRouteToACorpse(t *testing.T) {
	cfg := specConfig() // no navigation: no route leads anywhere
	l := clericWith(t, cfg, selfID)
	l.feed(corpseOutOfSight(botclient.Point{X: 900})...)
	if got := raiseFrames(t, l.played(2*time.Minute)); len(got) != 0 {
		t.Fatalf("raise frames with no route: %#v", got)
	}
	if got := l.held(); len(got) != 1 || got[0] != "no_route" {
		t.Fatalf("raise held reasons = %v, want [no_route]", got)
	}
}

// Features: party.
//
// A corpse beyond the walk's reach is left where it lies, and the record says
// so.
func TestSpecRaiseCorpseTooFar(t *testing.T) {
	l := clericBehindLeader(t)
	l.feed(corpseOutOfSight(botclient.Point{X: 25000})...)
	if got := raiseFrames(t, l.played(30*time.Second)); len(got) != 0 {
		t.Fatalf("raise frames for a corpse 25000 away: %#v", got)
	}
	if got := l.held(); len(got) != 1 || got[0] != "too_far" {
		t.Fatalf("raise held reasons = %v, want [too_far]", got)
	}
}

// Features: death, party.
//
// A restart the server leaves unanswered is asked again after the retry, and
// the death keeps one record.
func TestSpecDeathRestartRetryLogsOnce(t *testing.T) {
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0), leader)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderDown.Member}})
	l.settle()
	l.feed(sessionDie(true))
	if got := countFrames[botwire.ClientRequestRestartPoint](l.framesFor(time.Minute)); got < 2 {
		t.Fatalf("restart frames in a minute = %d, want the restart and its retries", got)
	}
	if recs := l.recordsOf("bot: restart"); len(recs) != 1 {
		t.Fatalf("restart records = %v, want one for the death", recs)
	}
}

// isWalk reports whether p is a walk frame.
func isWalk(p botwire.ClientPacket) bool {
	_, ok := p.(botwire.ClientMoveBackwardToLocation)
	return ok
}
