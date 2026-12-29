package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// cutRig is raiseRig's bot with its dead leader in sight 1500 away, the walk of a
// raise to it cut by the server, so the bot walks there itself (opt.nav set).
func cutRig(t testing.TB, skill bool, opt frigOpts) (*frig, Point) {
	t.Helper()
	opt.nav = true
	f := newFrig(t, opt)
	corpse := Point{X: home.X + 1500, Y: home.Y}
	f.join(corpse)
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: corpse, Dead: true}, t0)
	f.w.Apply(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: byTurn, Members: []botclient.PartyMember{{ObjectID: leaderID, Name: "Lead", HP: 0, MaxHP: 100, Level: 20}}}, t0)
	if skill {
		f.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.SkillResurrection, Level: 1}}}, t0)
	} else {
		f.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: scrollItem, TemplateID: scrollResurrection, Count: 2}}}, t0)
	}
	f.w.Target = leaderID
	f.p.follow.raise.cut = map[int32]bool{leaderID: true}
	return f, corpse
}

// TestRaiseApproachWalksBeforeTheScroll: a scroll's read is walked to like a
// cast, and a sitting raiser stands up first.
func TestRaiseApproachWalksBeforeTheScroll(t *testing.T) {
	f, corpse := cutRig(t, false, frigOpts{})
	a, ok := f.p.Raise(at(time.Second))
	to, moved := moveTo(t, a)
	if !ok || !moved || dist(to, corpse) >= dist(home, corpse) {
		t.Fatalf("got %v %v, want a move toward the corpse", a.Kind(), ok)
	}
	g, _ := cutRig(t, false, frigOpts{})
	g.w.Self.Sitting = true
	a, ok = g.p.Raise(at(time.Second))
	if !ok || a.Kind() == botclient.ActMove || a.Kind() == botclient.ActUseItem {
		t.Fatalf("sitting: %v %v, want the stand up", a.Kind(), ok)
	}
}

// TestRaiseApproachWaits: the raiser's own walk waits for an attacker to be gone
// and for a gatekeeper trip to be over, and takes no claim meanwhile.
func TestRaiseApproachWaits(t *testing.T) {
	f, _ := cutRig(t, true, frigOpts{})
	f.w.Apply(botclient.NPCInfo{ObjectID: 0x20000001, NPCID: 20001, Attackable: true, Pos: home}, t0)
	f.w.Apply(botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, at(time.Second))
	if a, ok := f.p.Raise(at(time.Second)); ok {
		t.Errorf("under attack: %v", a.Kind())
	}
	if got := f.p.follow.raise.why[leaderID]; got != "unsafe" {
		t.Errorf("reason %q, want unsafe", got)
	}
	g, _ := cutRig(t, true, frigOpts{trip: true, travel: townMap([]Point{townGK, farGK}, false)})
	g.trip.BeginFollow(0, trip.Destination{})
	if a, ok := g.p.Raise(at(time.Second)); ok {
		t.Errorf("on its leader's trip: %v", a.Kind())
	}
	if got := g.p.follow.raise.why[leaderID]; got != "trip" {
		t.Errorf("reason %q, want trip", got)
	}
	if !g.cfg.Raises.Claim(leaderID, selfID+0x100, at(time.Second)) {
		t.Error("a raiser that does not set out keeps the claim")
	}
}

// TestRaiseWalkCutNeedsItsOwnRaise: message 748 also answers other casts and
// walks, so only one with the raise in flight cuts, and the mark goes with the
// member's death.
func TestRaiseWalkCutNeedsItsOwnRaise(t *testing.T) {
	f := raiseRig(t, true)
	a, ok := f.p.Raise(at(time.Second))
	if !ok || a.Kind() != botclient.ActCast {
		t.Fatalf("got %v %v, want the cast", a.Kind(), ok)
	}
	// The raise is asked but not yet sent: nothing in flight.
	f.p.RaiseSent(a, at(time.Second))
	f.p.RaiseProposed(msgCastTooFar, at(time.Second))
	if f.p.follow.raise.cut[leaderID] {
		t.Fatal("cut with no raise in flight")
	}
	f.c.CastSent(a, at(time.Second))
	f.p.RaiseProposed(msgCastTooFar, at(10*time.Second))
	if f.p.follow.raise.cut[leaderID] {
		t.Fatal("cut past the cast timeout")
	}
	f.p.RaiseProposed(msgCastTooFar, at(2*time.Second))
	if !f.p.follow.raise.cut[leaderID] {
		t.Fatal("the raise in flight was not cut")
	}
	if !f.c.CastPending(at(2 * time.Second)) {
		t.Error("the cut ended the cast in flight, so it is asked again sooner")
	}
	f.p.raiseForget(nil)
	if f.p.follow.raise.cut[leaderID] {
		t.Error("the cut is kept once the member is no longer fallen")
	}
}

// TestRaiseApproachHoldsACorpseWithNoWay: a walk that leads nowhere leaves the
// corpse alone for raiseWalkHold, so no route is planned at every decision.
func TestRaiseApproachHoldsACorpseWithNoWay(t *testing.T) {
	f, _ := cutRig(t, true, frigOpts{split: true})
	// The other half of the split navigation: walled off.
	far := farGK
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: far, Dead: true}, t0)
	if a, ok := f.p.Raise(at(time.Second)); ok {
		t.Fatalf("toward a corpse with no way: %v", a.Kind())
	}
	until := f.p.follow.raise.held[leaderID]
	if !until.Equal(at(time.Second + raiseWalkHold)) {
		t.Errorf("held until %v, want raiseWalkHold on", until)
	}
}
