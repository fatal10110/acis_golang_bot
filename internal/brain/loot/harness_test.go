package loot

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
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID  = int32(0x10000001)
	mobID   = int32(0x20000001)
	mateID  = int32(0x10000002)
	bossID  = int32(0x20000002)
	itemA   = int32(0x30000010)
	itemB   = int32(0x30000011)
	itemC   = int32(0x30000012)
	otherID = int32(0x10000004)

	// The templates of the tests' items: a potion the persona drinks, a
	// resource nothing keeps, a heavy and a light stack, a piece of gear (a sword).
	potion   = int32(1060)
	stem     = int32(1864)
	heavyTpl = int32(1869)
	lightTpl = int32(1870)
	ringTpl  = int32(900)
	// bookTpl is a magic book and rodTpl a fishing rod: weapons no class
	// wields, which TravelMap.Gear leaves out and TravelMap.Equipment holds.
	bookTpl = int32(316)
	rodTpl  = int32(6534)
	herbTpl = int32(8600)
	// recipeTpl is the recipe scroll of the one recipe of the travel map.
	recipeTpl = int32(1805)
	// craftTpl is the material of that recipe.
	craftTpl = int32(1865)
	// The kit's: a bow and its arrows, a skill that burns an ore, a summon that
	// burns a crystal, and a potion of the build.
	bowTpl      = int32(280)
	arrowTpl    = int32(1341)
	oreTpl      = int32(3031)
	crystalTpl  = int32(1459)
	buffPotion  = int32(8627)
	castSkill   = int32(1388)
	summonSkill = int32(1276)
	bossNPC     = int32(25001)
	wolfNPC     = int32(20001)
	// ogreNPC is a monster of level 40 with an aggro range of 300, brawlNPC one
	// of level 18 with the same range.
	ogreNPC  = int32(20002)
	brawlNPC = int32(20003)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("loot: a test sets no timer") }

// travelMap is a world whose items weigh what the tests say: the light stack
// 1, the heavy one 100, the potion 5, the sword 10 (a piece of gear), with a
// herb and a raid boss.
func travelMap() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		Items: map[int32]datapack.Item{
			ringTpl:  {ID: ringTpl, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 100, Weight: 10},
			bookTpl:  {ID: bookTpl, Type: "Weapon", BodyPart: "rhand", Kind: "ETC", Magical: true, Price: 967000, Weight: 5},
			rodTpl:   {ID: rodTpl, Type: "Weapon", BodyPart: "lrhand", Kind: "FISHINGROD", Price: 10000000, Weight: 5},
			bowTpl:   {ID: bowTpl, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Price: 100, Weight: 10},
			arrowTpl: {ID: arrowTpl, Type: "EtcItem", Kind: "ARROW", Weight: 1},
		},
		EtcItems: map[int32]datapack.EtcItem{
			potion: {Weight: 5}, scrollOfEscape: {Weight: 120}, keptTpl: {Weight: 20}, stem: {Weight: 20}, oreTpl: {Weight: 2}, crystalTpl: {Weight: 1}, buffPotion: {Weight: 1}, heavyTpl: {Weight: 100}, lightTpl: {Weight: 1}, herbTpl: {Weight: 1}, recipeTpl: {Weight: 1}, craftTpl: {Weight: 1},
		},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: castSkill, Level: 1}: {Type: "BUFF", Target: "SELF", ItemConsumeID: oreTpl, ItemConsumeCount: 3},
			{ID: summonSkill, Level: 1}: {
				Type: "SUMMON", Target: "SELF", ItemConsumeID: crystalTpl, ItemConsumeCount: 1,
				ItemConsumeIDOT: crystalTpl, ItemConsumeCountOT: 1, ItemConsumeSteps: 14,
			},
		},
		Herbs:   map[int32]bool{herbTpl: true},
		Recipes: map[int32]datapack.Recipe{1: {ID: 1, ScrollID: recipeTpl, Materials: []datapack.Ingredient{{ItemID: craftTpl, Count: 1}}}},
		NPCs: map[int32]datapack.NPC{
			bossNPC: {Type: "RaidBoss"}, wolfNPC: {Type: "Monster"},
			ogreNPC: {Type: "Monster", Level: 40, AggroRange: 300}, brawlNPC: {Type: "Monster", Level: 18, AggroRange: 300},
		},
	}, botclient.DefaultSupplyConfig())
}

// rig is a loot as the kernel builds it: a world at t0 with a bot standing at
// the origin, the default loot policy, the one sit/stand toggle, a combat that
// judges the creatures it fights and a walker over no geodata (a click always
// reaches).
type rig struct {
	t      *testing.T
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	stand  *kit.SitStand
	walker *walk.Walker
	combat *combat.Combat
	hooks  Hooks
	// pvp is pvp, nil unless a test sets one (withPvp).
	pvp *pvp.Pvp
	// meter is the use meter, nil unless a test sets one (withMeter).
	meter *usemeter.Meter
	// build and servitor are Deps.Build and Deps.Servitor.
	build    facts.Build
	servitor *servitor.Servitor
	log      bytes.Buffer
	// reg and metrics are the registry the loot counts in and its bot.
	reg     *botmetrics.Registry
	metrics *botmetrics.Bot
	// stoodAt is what Deps.StoodAt answers; reacts counts Deps.React.
	stoodAt time.Time
	reacts  int
	// denied closes the drop gate.
	denied bool
	// l is built by value on first use, so a test sets hooks first.
	l *Loot
}

// newRig is a bot of the default persona with the loot policy of
// DefaultPersona's, which mod may change.
func newRig(t *testing.T, mod func(*botclient.Persona)) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	// The loot policy of botclient's defaultLootPolicy: it keeps the load
	// under the half-speed band at 66.6 %.
	p.Loot = botclient.LootPolicy{
		Pickup: true, Radius: 1000, Timeout: 15 * time.Second, StopAbove: 65, DropAbove: 65, Ground: botclient.GroundFit,
	}
	p.Potions = []int32{potion}
	if mod != nil {
		mod(&p)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	cfg := &botclient.BrainConfig{Persona: p, Travel: travelMap(), Ground: botclient.NewGroundClaims()}
	r := &rig{t: t, w: w, p: &cfg.Persona, cfg: cfg, stand: &kit.SitStand{}}
	r.reg = botmetrics.NewRegistry()
	r.metrics = r.reg.NewBot()
	r.walker = walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{Stand: r.stand.Action})
	r.combat = combat.New(combat.Deps{
		World: w, Persona: r.p, Travel: cfg.Travel, Build: func() facts.Build { return facts.Build{} },
		Walker: r.walker, Stand: r.stand,
	})
	return r
}

// loot is the value of the rig, built on the first call.
func (r *rig) loot() *Loot {
	if r.l == nil {
		r.l = New(Deps{
			World: r.w, Persona: r.p, Cfg: r.cfg, Log: slog.New(slog.NewTextHandler(&r.log, nil)), Metrics: r.metrics,
			Walker: r.walker, Stand: r.stand, Combat: r.combat, Pvp: r.pvp, Hooks: r.hooks,
			Meter: r.meter, Servitor: r.servitor, Build: func() facts.Build { return r.build },
			Allow:   func(botclient.Action, time.Time) bool { return !r.denied },
			StoodAt: func() time.Time { return r.stoodAt },
			React:   func(time.Time) { r.reacts++ },
		})
	}
	return r.l
}

// feed applies ev to the world as the kernel does, then gives it to the loot.
func (r *rig) feed(ev botclient.Event, now time.Time) {
	r.t.Helper()
	r.w.Apply(ev, now)
	if r.pvp != nil {
		r.pvp.Keep(ev, now)
	}
	r.loot().Event(ev, now)
}

// mob puts an attackable monster in sight and has it exchange a blow with the
// bot at now.
func (r *rig) fight(id int32, now time.Time) {
	r.t.Helper()
	if r.w.Object(id) == nil {
		r.w.Apply(botclient.NPCInfo{ObjectID: id, NPCID: wolfNPC, Attackable: true, Pos: botclient.Point{X: 40}}, t0)
	}
	r.feed(botclient.Attack{AttackerID: id, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, now)
}

// lies is item id of template tpl lying at x.
func lies(id, tpl, x int32) botclient.GroundItem {
	return botclient.GroundItem{ObjectID: id, TemplateID: tpl, Pos: botclient.Point{X: x}, Stackable: true, Count: 1}
}

// kill is the drop of it by dropper, as the server announces it.
func (r *rig) kill(dropper int32, it botclient.GroundItem, now time.Time) {
	r.t.Helper()
	if o := r.w.Object(dropper); o != nil && !o.Dead {
		r.w.Apply(botclient.Die{ObjectID: dropper}, now)
	}
	r.feed(botclient.DropItem{DropperID: dropper, Item: it}, now)
}

// see is the item coming into sight, its dropper unknown.
func (r *rig) see(it botclient.GroundItem, now time.Time) {
	r.t.Helper()
	r.feed(botclient.SpawnItem{Item: it}, now)
}

// pick is the item the rule clicks at now, 0 for none; the click is recorded
// as the kernel's sent hook does.
func (r *rig) pick(now time.Time) int32 {
	r.t.Helper()
	a, ok := r.loot().Rule(now)
	if !ok || a.Kind() != botclient.ActPickup {
		return 0
	}
	r.loot().Sent(a, now)
	return a.Object()
}

// give puts n items of template tpl, object id obj, in the bag.
func (r *rig) give(obj, tpl, n int32) {
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemAdded, Item: botclient.Item{ObjectID: obj, TemplateID: tpl, Count: n},
	}}}, t0)
}

// withMeter gives the rig the real use meter, which sizes the supplies the
// ground items leave room for.
func (r *rig) withMeter() {
	r.meter = usemeter.New(usemeter.Deps{World: r.w, Persona: r.p, Travel: r.cfg.Travel})
}

// withPvp gives the rig the real pvp, which knows the owners of the summons in
// sight.
func (r *rig) withPvp() {
	r.pvp = pvp.New(pvp.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Combat: r.combat, Walker: r.walker})
}

// onNav puts the bot at from on navigation n: the walker plans over its
// geodata from there on.
func (r *rig) onNav(n *botclient.Nav, from botclient.Point) {
	r.walker = walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Stand: r.stand.Action})
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: from, Fast: true}, t0)
}
