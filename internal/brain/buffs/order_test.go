package buffs

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The skills of the row's steps, each one a step of its own in the kit: a combat
// toggle, an Idle step, and the Sighted step of pvp (a fake of the hook).
const (
	skillToggle  = int32(1500)
	skillIdle    = int32(1501)
	skillSighted = int32(112)
)

// due names the steps of the rebuff row that are due in a scene of orderRig.
type due struct {
	toggle, gap, idle, sighted, servitor, kitBuff bool
}

// orderRig is a rig with a real rest and servitor in Deps, over a kit whose
// every step of the row is the bot's to take (the steps of d), the bot in the
// rest gap when d.gap. sighted is the steps the hook of pvp was called with.
func orderRig(t *testing.T, d due) (r *rig, sighted *[]botclient.Step) {
	t.Helper()
	k := botclient.ClassKit{PvP: []botclient.Step{{Skill: skillSighted, Target: botclient.TargetSelf}}}
	if d.toggle {
		k.Toggles = []botclient.Toggle{{Skill: skillToggle}}
	}
	if d.idle {
		k.Rotation = []botclient.Step{{Skill: skillIdle, Target: botclient.TargetSelf, Idle: true}}
	}
	if d.servitor {
		k.ServitorBuffs = []int32{skillServ}
	}
	if d.kitBuff {
		k.Buffs = []botclient.Buff{selfBuff}
	}
	r = newRig(t, k, func(p *botclient.Persona) {
		p.Role, p.RestWithParty, p.SitMP, p.StandMP = botclient.RoleDamage, true, 0, 0
	}, skillSelf, skillToggle, skillIdle, skillSighted, skillServ)
	if d.toggle {
		// A toggle left on out of combat: its entry in the effects has no end.
		r.w.Buffs = botclient.Buffs{skillToggle: {}}
	}
	if d.servitor {
		r.w.Apply(botclient.PetInfo{
			SummonType: botclient.SummonServitor, ObjectID: 0x10000888, TemplateID: 1, Level: 40,
			Pos: Point{X: 50, Y: 50}, CurHP: 500, MaxHP: 500, CurMP: 100, MaxMP: 100,
		}, t0)
	}
	// The rest sits and stands on its own build: the thresholds the persona's
	// rest levels name.
	restBuild := func() facts.Build {
		b := r.build()
		b.Thresholds = botclient.Thresholds{SitHP: 40, SitMP: 30, StandHP: 90}
		return b
	}
	slot := func() botclient.Command { return view.Slot(r.cfg) }
	rs := rest.New(rest.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Build: restBuild, Stand: r.stand, Hooks: rest.Hooks{Slot: slot}})
	sv := servitor.New(servitor.Deps{World: r.w, Persona: &r.cfg.Persona, Travel: r.cfg.Travel, Build: r.build, Combat: r.c, Rest: rs})
	r.f = New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Build: r.build, Combat: r.c, Rest: rs, Servitor: sv})
	sighted = new([]botclient.Step)
	if d.sighted {
		cast := botclient.Action{}
		cast.SetKind(botclient.ActCast)
		cast.SetSkill(skillSighted)
		r.f.Hooks().Sighted = func(steps []botclient.Step, _ time.Time) (Action, bool) {
			*sighted = steps
			return cast, true
		}
	}
	if d.gap {
		enterGap(t, r, rs)
	}
	return r, sighted
}

// enterGap puts the bot in the rest gap of its leader's stand: a member of a
// bot party that sat for its HP and stood once its leader was seen standing,
// with its MP under its sit level.
func enterGap(t *testing.T, r *rig, rs *rest.Rest) {
	t.Helper()
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "alpha"})
	r.w.Party.LeaderID = leaderID
	r.w.Party.Members = map[int32]*botclient.PartyMate{leaderID: {PartyMember: botclient.PartyMember{ObjectID: leaderID, Name: "alpha", Level: 40, HP: 100, MaxHP: 100}}}
	r.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "alpha", Pos: Point{X: 100}}, t0)
	r.w.Self.HP = 35
	if a, ok := rs.Rule(t0); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("the rest's first decision = %v %v, want a sit", a.Kind(), ok)
	}
	r.stand.Sent(t0)
	r.w.Self.Sitting, r.w.Self.HP = true, 60
	if a, ok := rs.Rule(at(5 * time.Second)); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("the rest with its leader standing = %v %v, want a stand", a.Kind(), ok)
	}
	r.w.Self.Sitting, r.w.Self.MP = false, 20
	if !rs.Withheld(at(10 * time.Second)) {
		t.Fatal("the bot is not in the rest gap")
	}
}

// TestRuleOrder holds the row's order with two neighbouring steps due at once:
// the earlier of the two goes out. The toggle before the gap, the gap before the
// rest, the Idle step before Sighted, Sighted before the servitor's buff, and
// the servitor's before the kit buff; Sighted is given the kit's PvP steps.
func TestRuleOrder(t *testing.T) {
	now := at(10 * time.Second)
	tests := []struct {
		name  string
		d     due
		skill int32
		on    int32
	}{
		{"the toggle before the idle step", due{toggle: true, idle: true, kitBuff: true}, skillToggle, selfID},
		{"the toggle before the gap holds the rest", due{toggle: true, gap: true, idle: true, sighted: true, servitor: true, kitBuff: true}, skillToggle, selfID},
		{"the gap holds the rest", due{gap: true, idle: true, sighted: true, servitor: true, kitBuff: true}, 0, 0},
		{"the idle step before sighted", due{idle: true, sighted: true, servitor: true, kitBuff: true}, skillIdle, selfID},
		{"sighted before the servitor", due{sighted: true, servitor: true, kitBuff: true}, skillSighted, 0},
		{"the servitor before the kit buff", due{servitor: true, kitBuff: true}, skillServ, 0x10000888},
		{"the kit buff last", due{kitBuff: true}, skillSelf, selfID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, sighted := orderRig(t, tt.d)
			skill, on := cast(r.f.Rule(now))
			if skill != tt.skill || tt.on != 0 && on != tt.on {
				t.Errorf("Rule casts %d on %d, want %d on %d", skill, on, tt.skill, tt.on)
			}
			if tt.d.sighted && skill == skillSighted && !reflect.DeepEqual(*sighted, r.kit.PvP) {
				t.Errorf("Sighted was given %v, want the kit's PvP steps %v", *sighted, r.kit.PvP)
			}
		})
	}
}
