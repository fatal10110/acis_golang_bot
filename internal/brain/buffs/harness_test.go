package buffs

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID   = int32(0x10000001)
	leaderID = int32(0x10000002)
	merchant = int32(30001)

	// The skills of the tests (datapack names): a self buff of the pa_up stack, a
	// party buff, a one-target buff, a cubic summon costing a Crystal: D, Haste
	// at two levels, and the potion's skill.
	skillSelf    = int32(1068)
	skillParty   = int32(1007)
	skillOne     = int32(1040)
	skillCubic   = int32(10)
	skillHaste   = int32(1086)
	skillAlacrit = int32(2012)
	// skillServ is a buff of the servitor (target SUMMON, in reach at 400).
	skillServ = int32(1140)

	// alacrityPotion is the buff potion of the build.
	alacrityPotion = int32(5000)
	crystalD       = int32(1458)
	// unsoldPotion is a buff potion no spawned merchant sells.
	unsoldPotion = int32(5001)
)

// data is the datapack slice of the tests.
func data() *datapack.Datapack {
	buff := func(target, kind string, order float64) datapack.Skill {
		return datapack.Skill{Type: "BUFF", Target: target, Effects: []datapack.Effect{{Name: "Buff", StackType: kind, StackOrder: order, Time: 1200}}}
	}
	return &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: merchant, Positions: []datapack.Position{{X: 1000}}}},
		}}},
		NPCs:     map[int32]datapack.NPC{merchant: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: alacrityPotion, Price: 100, Count: -1}}}},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: skillSelf, Level: 1}:    buff("SELF", "pa_up", 1),
			{ID: skillParty, Level: 1}:   buff("PARTY", "mdef_up", 1),
			{ID: skillOne, Level: 1}:     buff("ONE", "hp_up", 1),
			{ID: skillCubic, Level: 1}:   {Type: "SUMMON", Target: "SELF", ItemConsumeID: crystalD, ItemConsumeCount: 2},
			{ID: skillHaste, Level: 1}:   buff("SELF", "attack_time_down", 1),
			{ID: skillHaste, Level: 2}:   buff("SELF", "attack_time_down", 2),
			{ID: skillAlacrit, Level: 1}: buff("SELF", "attack_time_down", 1),
			{ID: skillServ, Level: 1}:    {Type: "BUFF", Target: "SUMMON", CastRange: 400, MPConsume: 10, Effects: []datapack.Effect{{Name: "Buff", Time: 1200}}},
		},
		EtcItems: map[int32]datapack.EtcItem{
			alacrityPotion: {Kind: datapack.EtcPotion, Weight: 4, Skills: []datapack.SkillRef{{ID: skillAlacrit, Level: 1}}},
			unsoldPotion:   {Kind: datapack.EtcPotion, Weight: 4, Skills: []datapack.SkillRef{{ID: skillAlacrit, Level: 1}}},
			crystalD:       {Weight: 1},
		},
	}
}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time                         { return c.now }
func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("buffs: a test sets no timer") }

// rig is a buffs as the kernel builds it, over a real combat: a world at t0
// with the bot standing at the origin with full HP and MP, knowing the skills
// the datapack names at level 1, and the build fact whose kit the test sets.
type rig struct {
	t   testing.TB
	w   *botclient.World
	cfg *botclient.BrainConfig
	kit botclient.ClassKit
	c   *combat.Combat
	f   *Buffs
	// stand is the brain's one sit/stand toggle and build the build fact, which
	// the rest and servitor of wire share with the rig's combat.
	stand *kit.SitStand
	build func() facts.Build
	log   *bytes.Buffer
}

// newRig is a rig with kit, a persona changed by mod, and the skills known.
func newRig(t testing.TB, k botclient.ClassKit, mod func(*botclient.Persona), known ...int32) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 200, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 100, 100, 100, 100, 40, 0
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	p := botclient.DefaultPersona()
	p.RebuffBefore = 30 * time.Second
	p.Supply = botclient.SupplyPolicy{TripMinutes: 60}
	if mod != nil {
		mod(&p)
	}
	tm := botclient.NewTravelMap(data(), botclient.DefaultSupplyConfig())
	r := &rig{t: t, w: w, kit: k, cfg: &botclient.BrainConfig{Persona: p, Travel: tm}, log: &bytes.Buffer{}}
	r.cfg.AttachLink()
	r.know(known...)
	stand := &kit.SitStand{}
	build := func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit}} }
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: stand.Action})
	r.stand, r.build = stand, build
	r.c = combat.New(combat.Deps{World: w, Persona: &r.cfg.Persona, Travel: tm, Build: build, Walker: wk, Stand: stand})
	m := usemeter.New(usemeter.Deps{World: w, Persona: &r.cfg.Persona, Travel: tm})
	r.f = New(Deps{
		World: w, Persona: &r.cfg.Persona, Cfg: r.cfg, Build: build, Combat: r.c, Meter: m,
		Log: slog.New(slog.NewTextHandler(r.log, nil)),
	})
	return r
}

// know gives the bot the skills at level 1.
func (r *rig) know(ids ...int32) {
	known := make([]botclient.KnownSkill, len(ids))
	for i, id := range ids {
		known[i] = botclient.KnownSkill{ID: id, Level: 1}
	}
	r.w.Apply(botclient.SkillList{Skills: known}, t0)
}

// carry gives the bot the items, as its inventory.
func (r *rig) carry(items ...botclient.Item) {
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

// cast is the cast of skill on id the rule asked for: the zero id when it is
// no cast.
func cast(a Action, ok bool) (skill, on int32) {
	if !ok || a.Kind() != botclient.ActCast {
		return 0, 0
	}
	return a.Skill(), a.Object()
}
