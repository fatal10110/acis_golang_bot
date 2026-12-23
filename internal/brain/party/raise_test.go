package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const scrollItem = int32(0x30000020)

// raiseRig is a member of a player's party whose leader lies dead in sight 300 east;
// the bot knows Resurrection (skill true) or carries a Scroll of Resurrection.
func raiseRig(t testing.TB, skill bool) *frig {
	t.Helper()
	f := newFrig(t, frigOpts{nav: true})
	lead := Point{X: home.X + 300, Y: home.Y}
	f.join(lead)
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: lead, Dead: true}, t0)
	f.w.Apply(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: byTurn, Members: []botclient.PartyMember{{ObjectID: leaderID, Name: "Lead", HP: 0, MaxHP: 100, Level: 20}}}, t0)
	if skill {
		f.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.SkillResurrection, Level: 1}}}, t0)
	} else {
		f.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: scrollItem, TemplateID: scrollResurrection, Count: 2}}}, t0)
	}
	f.w.Target = leaderID
	return f
}

// TestRaiseCastsOnTheDeadLeader: a bot that knows a raise skill casts it on the dead
// leader in sight (selecting it first), a bot with a scroll reads it with the scroll's
// skill and the corpse set; neither with nothing to raise with.
func TestRaiseCastsOnTheDeadLeader(t *testing.T) {
	f := raiseRig(t, true)
	a, ok := f.p.Raise(at(time.Second))
	if !ok || a.Kind() != botclient.ActCast || a.Skill() != botclient.SkillResurrection || a.Object() != leaderID {
		t.Fatalf("with the skill: %v skill %d object %#x %v, want its cast on the leader", a.Kind(), a.Skill(), a.Object(), ok)
	}
	g := raiseRig(t, false)
	a, ok = g.p.Raise(at(time.Second))
	if !ok || a.Kind() != botclient.ActUseItem || a.Item() != scrollResurrection || a.Skill() != skillScrollResurrection || a.Object() != leaderID {
		t.Fatalf("with the scroll: %v item %d skill %d object %#x %v, want its read for the leader", a.Kind(), a.Item(), a.Skill(), a.Object(), ok)
	}
	h := raiseRig(t, false)
	h.w.Apply(botclient.ItemList{}, t0)
	if _, ok := h.p.Raise(at(time.Second)); ok {
		t.Error("raised with no skill and no scroll")
	}
}

// TestRaiseScrollIsACastInFlight: the scroll read goes out (RaiseSent), is held as a
// cast in flight until its MagicSkillUse or the cast timeout, and is not asked again.
func TestRaiseScrollIsACastInFlight(t *testing.T) {
	f := raiseRig(t, false)
	now := at(time.Second)
	a, _ := f.p.Raise(now)
	f.p.RaiseSent(a, now)
	if !f.c.CastPending(now) {
		t.Fatal("the read is not a cast in flight")
	}
	if a, ok := f.p.Raise(now.Add(time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("with the read in flight: %v %v, want the turn held", a.Kind(), ok)
	}
	f.c.CastAnswered()
	if a, ok := f.p.Raise(now.Add(2 * time.Second)); ok && a.Kind() == botclient.ActUseItem {
		t.Error("the scroll is read again inside its cast timeout (held skill)")
	}
}

// TestRaiseProposedLeavesTheCorpseAlone: the server's answer that an offer is already
// open ends the raise in flight and leaves the corpse alone for a minute.
func TestRaiseProposedLeavesTheCorpseAlone(t *testing.T) {
	f := raiseRig(t, true)
	now := at(time.Second)
	a, _ := f.p.Raise(now)
	f.p.RaiseSent(a, now)
	if f.p.follow.raise.last != leaderID {
		t.Fatalf("last raise = %#x, want the leader", f.p.follow.raise.last)
	}
	f.p.RaiseProposed(1513, now.Add(500*time.Millisecond))
	if a, ok := f.p.Raise(now.Add(2 * time.Second)); ok && a.Kind() == botclient.ActCast {
		t.Error("raised a corpse the server answered with an offer open")
	}
	f.p.RaiseProposed(1, now) // another message changes nothing
	if a, ok := f.p.Raise(now.Add(raiseProposedHold + 5*time.Second)); !ok || a.Object() != leaderID {
		t.Errorf("after the hold: %v %v, want the raise again", a.Kind(), ok)
	}
}

// TestRaiseHolds: one bot of the process raises a corpse (RaiseClaims), and a bot in
// danger leaves it to the fight and the heal.
func TestRaiseHolds(t *testing.T) {
	t.Run("claimed by another bot", func(t *testing.T) {
		f := raiseRig(t, true)
		f.cfg.Raises.Claim(leaderID, selfID+7, at(time.Second))
		if _, ok := f.p.Raise(at(time.Second)); ok {
			t.Error("raised a corpse another bot claimed")
		}
	})
	t.Run("in combat under half HP", func(t *testing.T) {
		f := raiseRig(t, true)
		f.w.Self.InCombat, f.w.Self.HP = true, 40
		if _, ok := f.p.Raise(at(time.Second)); ok {
			t.Error("raised with its own life at stake")
		}
	})
	t.Run("MP under SitMP", func(t *testing.T) {
		f := raiseRig(t, true)
		f.w.Self.MP = 10
		if _, ok := f.p.Raise(at(time.Second)); ok {
			t.Error("raised with MP under SitMP")
		}
	})
	t.Run("a mate in the party is no corpse", func(t *testing.T) {
		f := raiseRig(t, true)
		f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: home.X + 300, Y: home.Y}}, at(time.Second))
		f.w.Apply(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: byTurn, Members: []botclient.PartyMember{{ObjectID: leaderID, Name: "Lead", HP: 100, MaxHP: 100}}}, at(time.Second))
		if _, ok := f.p.Raise(at(time.Second)); ok {
			t.Error("raised a living leader")
		}
	})
}

// TestRaiseWalksToACorpseOutOfSight: a raiser walks to the reported position of a
// dead member out of sight; the walk ends there with no corpse found and the corpse is
// left alone until its report changes.
func TestRaiseWalksToACorpseOutOfSight(t *testing.T) {
	f := raiseRig(t, true)
	rep := Point{X: home.X + 3000, Y: home.Y}
	f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
	if _, ok := f.p.Raise(at(time.Second)); ok {
		t.Fatal("walked with no report of the corpse")
	}
	f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: rep}}}, at(time.Second))
	a, ok := f.p.Raise(at(time.Second))
	to, moved := moveTo(t, a)
	if !ok || !moved || dist(to, rep) > dist(home, rep) {
		t.Fatalf("walks to %v (%v %v), want a move toward the report at %v", to, moved, ok, rep)
	}
	// Too far: another region.
	far := Point{X: home.X + 2*raiseWalkMax, Y: home.Y}
	f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: far}}}, at(2*time.Second))
	if _, ok := f.p.Raise(at(2 * time.Second)); ok {
		t.Error("walked to a corpse past raiseWalkMax")
	}
	// A walk that ended where it arrived leaves the corpse alone until it moves.
	f.p.follow.raise.walkEnded(leaderID, rep, at(3*time.Second))
	f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: rep}}}, at(3*time.Second))
	if _, ok := f.p.Raise(at(4 * time.Second)); ok {
		t.Error("walked again to a position the last walk found nothing at")
	}
}
