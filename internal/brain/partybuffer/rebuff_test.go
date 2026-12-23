package partybuffer

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// fightWith puts the bot in combat, Beth in sight at X 500, stripped and
// selected (the cast then goes out at once): the buffer's long fight.
func (r *rig) fightWith() {
	r.party()
	r.w.Apply(botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: 500}}, t0)
	r.spelled(bethID, t0)
	r.w.Self.InCombat, r.w.Target = true, bethID
}

// TestCombatRebuff: in a long fight the buffer puts a kit buff on a member between
// swings, but only when nothing hits it, no cast is in flight or asked for and
// not answered, it stands with MP over the heals' reserve and is in a party
// whose kit it buffs.
func TestCombatRebuff(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		want int32
	}{
		{name: "a long fight", want: might},
		{name: "out of combat is rebuff's", edit: func(r *rig) { r.w.Self.InCombat = false }},
		{name: "sitting", edit: func(r *rig) { r.w.Self.Sitting = true }},
		{name: "MP under the reserve", edit: func(r *rig) { r.w.Self.MP = 29 }},
		{name: "MP at the reserve", edit: func(r *rig) { r.w.Self.MP = 30 }, want: might},
		{name: "something hits the bot", edit: func(r *rig) {
			r.w.Apply(botclient.NPCInfo{ObjectID: mob, NPCID: 20001, Attackable: true, Pos: Point{X: 100}}, t0)
			r.w.HitBy(mob, 5, at(time.Second))
		}},
		{name: "a cast in flight", edit: func(r *rig) { r.w.Self.SetCoolEnd(at(time.Hour)) }},
		{name: "a cast asked for and not answered", edit: func(r *rig) { r.c.CastSent(castOf(might, bethID), at(time.Second)) }},
		{name: "a cast asked for and given up on", edit: func(r *rig) { r.c.CastSent(castOf(might, bethID), t0.Add(-time.Minute)) }, want: might},
		{name: "in no party", edit: func(r *rig) { r.w.Party = botclient.Party{} }},
		{name: "a kit that buffs no member", edit: func(r *rig) { r.kit.Buffs = []botclient.Buff{{Skill: selfOnly, Self: true}} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, kitBuffs()...)
			r.fightWith()
			if tt.edit != nil {
				tt.edit(r)
			}
			a, ok := r.f.CombatRebuff(at(time.Second))
			skill, on := cast(a, ok)
			if skill != tt.want || tt.want != 0 && on != bethID {
				t.Fatalf("CombatRebuff casts %d on %#x, want %d on Beth", skill, on, tt.want)
			}
			// A row that casts nothing must not match either: a match that casts
			// nothing (combat waiting out the cast in flight) holds every row
			// below it.
			if tt.want == 0 && ok {
				t.Fatalf("CombatRebuff matched with %v, want no match", a.Kind())
			}
		})
	}
	// With buffs off nothing goes out: the step is buffs'.
	r := newRig(t, nil, kitBuffs()...)
	r.fightWith()
	r.f.buffs = nil
	if a, ok := r.f.CombatRebuff(at(time.Second)); ok {
		t.Fatalf("CombatRebuff with buffs off = %v", a.Kind())
	}
}

// TestRebuffCost prices one round of the buffer's rebuffs at what the server
// charges a cast: each buff once for each patient it goes on, a Party buff once.
func TestRebuffCost(t *testing.T) {
	// Each of the test skills costs 2 and 10.
	const cast = 12
	tests := []struct {
		name  string
		kit   []botclient.Buff
		edit  func(r *rig)
		want  int
		wantK bool
	}{
		{name: "two buffs on the leader and the bot", kit: kitBuffs(), want: 4 * cast, wantK: true},
		{name: "a third patient in sight", kit: kitBuffs(), want: 6 * cast, wantK: true, edit: func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: 500}}, t0)
		}},
		{name: "a Party buff once", kit: []botclient.Buff{{Skill: might, Party: true}}, want: cast, wantK: true},
		{name: "a buff of the caster's once", kit: []botclient.Buff{{Skill: selfOnly, Self: true}}, want: cast, wantK: true},
		{name: "a buff the bot does not know", kit: []botclient.Buff{{Skill: 4}}, wantK: true},
		{name: "a buff the datapack does not hold", kit: []botclient.Buff{{Skill: 5}}, edit: func(r *rig) {
			r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: 5, Level: 1}}}, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, tt.kit...)
			r.party()
			if tt.edit != nil {
				tt.edit(r)
			}
			if mp, ok := r.f.RebuffCost(tt.kit, at(time.Second)); mp != tt.want || ok != tt.wantK {
				t.Fatalf("RebuffCost = %d %v, want %d %v", mp, ok, tt.want, tt.wantK)
			}
		})
	}
}

// TestBuffsMissing lists what the buffer's kit lacks on each patient by name, for
// the status snapshot; nothing for a bot in no party or that buffs no member.
func TestBuffsMissing(t *testing.T) {
	r := newRig(t, nil, kitBuffs()...)
	if got := r.f.BuffsMissing(at(time.Second)); got != nil {
		t.Fatalf("BuffsMissing of a bot in no party = %v", got)
	}
	r.party()
	if got := r.f.BuffsMissing(at(time.Second)); len(got) != 0 {
		t.Fatalf("BuffsMissing with all buffed = %v", got)
	}
	r.spelled(bethID, at(time.Second))
	r.w.Apply(botclient.AbnormalStatusUpdate{Effects: effects(might)}, at(time.Second))
	got := r.f.BuffsMissing(at(2 * time.Second))
	if len(got) != 2 || !slices.Equal(got["Beth"], []int32{might, shield}) || !slices.Equal(got["bot7"], []int32{shield}) {
		t.Fatalf("BuffsMissing = %v, want both on Beth and Shield on the bot", got)
	}
	r.kit.Buffs = []botclient.Buff{{Skill: selfOnly, Self: true}}
	if got := r.f.BuffsMissing(at(2 * time.Second)); got != nil {
		t.Fatalf("BuffsMissing of a bot that buffs no member = %v", got)
	}
}

// TestLapses: a member's death strips its effects (an empty PartySpelled): each
// kit buff it held counts as lapsed, counted for an hour; a pet's list, a member
// never listed and a buff that is not the kit's count for nothing.
func TestLapses(t *testing.T) {
	r := newRig(t, nil, kitBuffs()...)
	r.party()
	event := func(e botclient.PartySpelled, now time.Time) {
		r.f.LapseEvent(e, now)
		r.w.Apply(e, now)
	}
	event(botclient.PartySpelled{Kind: 1, ObjectID: bethID}, at(time.Second))
	if n := r.f.BuffsLapsed(at(time.Second)); n != 0 {
		t.Fatalf("a pet's list lapsed %d buffs", n)
	}
	event(botclient.PartySpelled{ObjectID: bethID, Effects: effects(might, 99)}, at(2*time.Second))
	if n := r.f.BuffsLapsed(at(2 * time.Second)); n != 1 {
		t.Fatalf("lapsed %d with Shield gone, want 1", n)
	}
	event(botclient.PartySpelled{ObjectID: bethID}, at(3*time.Second))
	if n := r.f.BuffsLapsed(at(3 * time.Second)); n != 2 {
		t.Fatalf("lapsed %d after the strip, want Might too", n)
	}
	// Beth's list is empty now: another empty one lapses nothing.
	event(botclient.PartySpelled{ObjectID: bethID}, at(4*time.Second))
	event(botclient.PartySpelled{ObjectID: coleID}, at(4*time.Second))
	if n := r.f.BuffsLapsed(at(4 * time.Second)); n != 2 {
		t.Fatalf("lapsed %d, want still 2", n)
	}
	if n := r.f.BuffsLapsed(at(2*time.Second + time.Hour)); n != 1 {
		t.Fatalf("lapsed %d an hour on, want the last one", n)
	}
	if n := r.f.BuffsLapsed(at(3*time.Second + time.Hour)); n != 0 {
		t.Fatalf("lapsed %d two hours in, want none", n)
	}
}
