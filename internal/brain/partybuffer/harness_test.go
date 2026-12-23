package partybuffer

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	abelID = int32(0x10000003)
	bethID = int32(0x10000004)
	coleID = int32(0x10000005)
	mob    = int32(0x5001)

	// mystic is the class of the buffer and of the mates that buff: a Human
	// Mystic, whose kit puts Might and Shield on members from level 20 (the
	// tests check it).
	mystic = int32(10)
	might  = int32(1068)
	shield = int32(1040)
	// selfOnly is a buff whose datapack target is the caster, so it never goes on a
	// member.
	selfOnly = int32(1085)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }
func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("partybuffer: a test sets no timer")
}

// data is the datapack slice of the tests: Might and Shield on one target, a
// buff of the caster, a song and the wolf the assist plan targets.
func data() *datapack.Datapack {
	buff := func(target, kind string, order float64) datapack.Skill {
		return datapack.Skill{Type: "BUFF", Target: target, MPConsume: 10, MPInitialConsume: 2, Effects: []datapack.Effect{{Name: "Buff", StackType: kind, StackOrder: order, Time: 1200}}}
	}
	return &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		NPCs:      map[int32]datapack.NPC{20001: {Type: "Monster"}},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: might, Level: 1}:    buff("ONE", "pa_up", 1),
			{ID: shield, Level: 1}:   buff("ONE", "hp_up", 1),
			{ID: selfOnly, Level: 1}: buff("SELF", "mp_up", 1),
		},
	}
}

// rig is a party buffer as the kernel builds it, over a real combat and buffs: a
// Human Mystic of level 20 at the origin with full HP and MP, a join member of
// Abel's bot party with Beth, Abel in sight at X 200 and Beth out of sight at X
// 1800, every buff on all three for an hour. No town is known.
type rig struct {
	t      testing.TB
	w      *botclient.World
	cfg    *botclient.BrainConfig
	kit    botclient.ClassKit
	stand  *kit.SitStand
	c      *combat.Combat
	buffs  *buffs.Buffs
	f      *PartyBuffer
	reg    *botmetrics.Registry
	errand bool
	// thr is the build's thresholds: the heals' reserve alone, unless a test
	// sets more.
	thr botclient.Thresholds
}

// newRig is a rig whose kit buffs are ks and whose navigation is n (nil: none).
func newRig(t testing.TB, n *botclient.Nav, ks ...botclient.Buff) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 200, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 20, mystic
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	if n != nil {
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
	}
	p := botclient.DefaultPersona()
	p.AssistMin, p.AssistMax = time.Second, 3*time.Second
	tm := botclient.NewTravelMap(data(), botclient.DefaultSupplyConfig())
	r := &rig{t: t, w: w, cfg: &botclient.BrainConfig{Persona: p, Travel: tm}, kit: botclient.ClassKit{Buffs: ks}, stand: &kit.SitStand{}, reg: botmetrics.NewRegistry(), thr: botclient.Thresholds{SitMP: 30}}
	r.cfg.AttachLink()
	w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: might, Level: 1}, {ID: shield, Level: 1}, {ID: selfOnly, Level: 1}}}, t0)
	build := func() facts.Build {
		return facts.Build{Build: botclient.Build{Kit: r.kit, Thresholds: r.thr}}
	}
	bot := r.reg.NewBot()
	wk := walk.New(w, &fakeClock{now: t0}, nil, bot, n, walk.Hooks{Stand: r.stand.Action})
	r.c = combat.New(combat.Deps{World: w, Persona: &r.cfg.Persona, Travel: tm, Build: build, Walker: wk, Stand: r.stand})
	r.buffs = buffs.New(buffs.Deps{World: w, Persona: &r.cfg.Persona, Cfg: r.cfg, Build: build, Combat: r.c})
	r.f = New(Deps{
		World: w, Persona: &r.cfg.Persona, Cfg: r.cfg, Build: build, Combat: r.c, Buffs: r.buffs, Walker: wk, Stand: r.stand,
		Metrics: bot, Rand: rand.New(rand.NewPCG(1, 2)), OnErrand: func() bool { return r.errand },
	})
	return r
}

// party joins the bot to Abel's bot party: the slot, Abel and Beth in the window,
// Abel in sight at X 200 and Beth reported at X 1800, all buffed for an hour.
func (r *rig) party() {
	r.t.Helper()
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Abel Beth"})
	r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: 200}}, t0)
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{row(abelID, "Abel", mystic), row(bethID, "Beth", mystic)}}, t0)
	hour := effects(might, shield)
	r.w.Apply(botclient.AbnormalStatusUpdate{Effects: hour}, t0)
	r.w.Apply(botclient.PartySpelled{ObjectID: abelID, Effects: hour}, t0)
	r.w.Apply(botclient.PartySpelled{ObjectID: bethID, Effects: hour}, t0)
	r.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: bethID, Pos: Point{X: 1800}}}}, t0)
}

// row is the window row of a level 20 member id of class.
func row(id int32, name string, class int32) botclient.PartyMember {
	return botclient.PartyMember{ObjectID: id, Name: name, ClassID: class, HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}
}

// effects are ids as effects with an hour left.
func effects(ids ...int32) []botclient.Effect {
	var out []botclient.Effect
	for _, id := range ids {
		out = append(out, botclient.Effect{SkillID: id, Level: 1, Left: time.Hour})
	}
	return out
}

// spelled strips (no effects) or sets member id's effect list at now.
func (r *rig) spelled(id int32, now time.Time, ef ...botclient.Effect) {
	r.w.Apply(botclient.PartySpelled{ObjectID: id, Effects: ef}, now)
}

// cast is the skill and target of the cast the action asks for: zeros for none.
func cast(a Action, ok bool) (skill, on int32) {
	if !ok || a.Kind() != botclient.ActCast {
		return 0, 0
	}
	return a.Skill(), a.Object()
}

// kitBuffs is the kit of Might and Shield on members.
func kitBuffs() []botclient.Buff { return []botclient.Buff{{Skill: might}, {Skill: shield}} }

// order puts a standing order of kind on the bot through a real Orders, as the
// panel does: a follow or an assist names the player who, in sight, and
// resolves at once.
func (r *rig) order(kind botclient.CommandKind, who int32) {
	r.t.Helper()
	r.f.orders = orders.New(orders.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	r.cfg.Link().Stand(botclient.Command{Kind: kind, Arg: r.w.Objects[who].Name}, who)
	r.f.orders.Start(t0)
	r.f.orders.Resolve(t0)
}

// restGap puts the bot in the rest gap of a member that stood with its leader,
// through a real Rest: sitting for HP, the HP back above its sit level, Abel in
// sight standing, then MP under its sit level. The gap holds an MP rest off
// (Rest.Withheld) for 30 s from the member's stand at 10 s.
func (r *rig) restGap() {
	r.t.Helper()
	r.cfg.Persona.Role, r.cfg.Persona.RestWithParty = botclient.RoleDamage, true
	r.thr = botclient.Thresholds{SitHP: 40, StandHP: 90, SitMP: 30, StandMP: 90}
	build := func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit, Thresholds: r.thr}} }
	rs := rest.New(rest.Deps{
		World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Build: build, Stand: r.stand, Combat: r.c,
		Hooks: rest.Hooks{Slot: func() botclient.Command { return view.Slot(r.cfg) }},
	})
	r.f.rest = rs
	r.w.Self.HP, r.w.Self.Sitting = 35, true
	rs.Rule(at(3 * time.Second))
	r.w.Self.HP = 60
	rs.Rule(at(10 * time.Second))
	r.w.Self.Sitting, r.w.Self.MP = false, 20
	if !rs.Withheld(at(11 * time.Second)) {
		r.t.Fatal("the rig's rest gap does not withhold the MP rest")
	}
}

// sent tells combat and buffs that the cast a asked for went out at now, as the
// kernel's sent list does.
func (r *rig) sent(a Action, now time.Time) {
	r.c.CastSent(a, now)
	r.buffs.Sent(a, now)
}

// castOf is the cast of skill on target that went out.
func castOf(skill, on int32) Action {
	var a Action
	a.SetKind(botclient.ActCast)
	a.SetSkill(skill)
	a.SetObject(on)
	return a
}
