package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

const (
	passerID = int32(0x10000071)
	petID    = int32(0x20000071)
)

// strangerRig is a member of a player's party, its leader alive beside it, that
// carries two Scrolls of Resurrection, a stranger in sight 200 east, and pvp.
func strangerRig(t testing.TB) (*frig, *pvp.Pvp) {
	t.Helper()
	f := newFrig(t, frigOpts{})
	lead := Point{X: home.X + 50, Y: home.Y}
	f.join(lead)
	pv := pvp.New(pvp.Deps{World: f.w, Persona: &f.cfg.Persona, Cfg: f.cfg})
	f.p.pvp = pv
	f.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: scrollItem, TemplateID: scrollResurrection, Count: 2}}}, t0)
	see(f, pv, botclient.CharInfo{ObjectID: passerID, Name: "Passer", Pos: Point{X: home.X + 200, Y: home.Y}})
	f.w.Target = passerID
	return f, pv
}

// see has the world and pvp's model take ev.
func see(f *frig, pv *pvp.Pvp, ev botclient.Event) {
	f.w.Apply(ev, t0)
	pv.Keep(ev, t0)
}

// reads reports whether the raise reads a scroll on the stranger, dead, at now.
func reads(f *frig, now time.Time) bool {
	f.w.Apply(botclient.Die{ObjectID: passerID}, now)
	a, ok := f.p.Raise(now)
	return ok && a.Kind() == botclient.ActUseItem && a.Object() == passerID
}

// TestStrangerFought: a player the party traded blows with, a war enemy and one
// the PvP rules let the bot fight are no stranger to raise.
func TestStrangerFought(t *testing.T) {
	for _, tt := range []struct {
		name   string
		fought func(f *frig, pv *pvp.Pvp)
		reads  bool
	}{
		{"nothing", func(*frig, *pvp.Pvp) {}, true},
		{"hit the leader", func(f *frig, _ *pvp.Pvp) { f.p.FoughtHit(passerID, leaderID, 0, t0) }, false},
		{"hit by the leader", func(f *frig, _ *pvp.Pvp) { f.p.FoughtHit(leaderID, passerID, 0, t0) }, false},
		{"its summon hit the leader", func(f *frig, pv *pvp.Pvp) {
			see(f, pv, botclient.NPCInfo{ObjectID: petID, NPCID: 12077, Summon: true, Attackable: true, Title: "Passer", Pos: home})
			f.p.FoughtHit(petID, leaderID, 0, t0)
		}, false},
		{"hit another stranger", func(f *frig, _ *pvp.Pvp) { f.p.FoughtHit(passerID, passerID+1, 0, t0) }, true},
		{"raised the leader", func(f *frig, _ *pvp.Pvp) { f.p.FoughtHit(passerID, leaderID, botclient.SkillResurrection, t0) }, true},
		{"a war enemy", func(f *frig, pv *pvp.Pvp) {
			see(f, pv, botclient.RelationChanged{ObjectID: passerID, Relation: botwire.RelationMutualWar})
		}, false},
		{"fought while flagged, the flag gone before its death", func(f *frig, pv *pvp.Pvp) {
			f.cfg.Persona.PvP.FightFlagged = true
			see(f, pv, botclient.RelationChanged{ObjectID: passerID, PvPFlag: 1})
			if pv.Kind(passerID, f.w.Object(passerID), t0) == pvp.FightNone {
				panic("the rig's stranger is not one to fight")
			}
			see(f, pv, botclient.RelationChanged{ObjectID: passerID})
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, pv := strangerRig(t)
			tt.fought(f, pv)
			if got := reads(f, at(time.Second)); got != tt.reads {
				t.Fatalf("reads a scroll = %v, want %v", got, tt.reads)
			}
		})
	}
}

// TestStrangerCasts: a raise of a stranger in flight holds the turn, a member
// dying then too; another cast in flight, or the scroll's reuse, leaves the
// stranger.
func TestStrangerCasts(t *testing.T) {
	t.Run("its raise is finished first", func(t *testing.T) {
		f, pv := strangerRig(t)
		now := at(time.Second)
		if !reads(f, now) {
			t.Fatal("no read")
		}
		a, _ := f.p.Raise(now)
		f.p.RaiseSent(a, now)
		// The turn is held while the read is in flight, and the claim renewed.
		if a, ok := f.p.Raise(now.Add(2 * time.Second)); !ok || a.Kind() != 0 {
			t.Fatalf("with the read in flight: %v %v, want the turn held", a.Kind(), ok)
		}
		if f.cfg.Raises.Claim(passerID, selfID+7, now.Add(31*time.Second)) {
			t.Error("the claim was not renewed during the read")
		}
		// A member dying then takes nothing from it.
		see(f, pv, botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: home, Dead: true})
		f.w.Apply(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: byTurn, Members: []botclient.PartyMember{{ObjectID: leaderID, Name: "Lead", HP: 0, MaxHP: 100}}}, now)
		if a, ok := f.p.Raise(now.Add(2500 * time.Millisecond)); !ok || a.Kind() != 0 {
			t.Fatalf("with a member dead too: %v %v, want the turn held", a.Kind(), ok)
		}
	})
	t.Run("another cast in flight", func(t *testing.T) {
		f, _ := strangerRig(t)
		var heal Action
		heal.SetKind(botclient.ActCast)
		heal.SetSkill(1011)
		heal.SetObject(selfID)
		f.c.HoldCast(heal, at(time.Second))
		f.w.Apply(botclient.Die{ObjectID: passerID}, t0)
		if a, ok := f.p.Raise(at(time.Second)); ok {
			t.Fatalf("during another cast: %v, want the rule to leave the turn", a.Kind())
		}
	})
	t.Run("a blow's cast on a player who dies", func(t *testing.T) {
		f, _ := strangerRig(t)
		var nuke Action
		nuke.SetKind(botclient.ActCast)
		nuke.SetSkill(1177)
		nuke.SetObject(passerID)
		f.c.HoldCast(nuke, at(time.Second))
		f.w.Apply(botclient.Die{ObjectID: passerID}, t0)
		if a, ok := f.p.Raise(at(time.Second)); ok {
			t.Fatalf("with a nuke in flight: %v, want the rule to leave the turn", a.Kind())
		}
		if !f.cfg.Raises.Claim(passerID, selfID+7, at(time.Second)) {
			t.Error("the corpse was claimed")
		}
	})
	t.Run("the scroll on reuse", func(t *testing.T) {
		f, _ := strangerRig(t)
		f.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: skillScrollResurrection, Reuse: time.Minute}, t0)
		if reads(f, at(time.Second)) {
			t.Fatal("read on reuse")
		}
	})
}
