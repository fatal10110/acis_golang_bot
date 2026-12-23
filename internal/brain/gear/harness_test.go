package gear

import (
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The classes, items and skills of the tests. The armor is made up (no real template
// has these ids), the shapes are the model tests' of the present brain: a robe pair, a
// light pair and heavier light chests, a set of two robes whose skill adds INT, a weapon
// of each strength.
const (
	selfID   = int32(0x10000001)
	merchant = int32(30001)

	fighter = int32(0)
	mystic  = int32(10)

	robeTop     = int32(92001) // MAGIC chest, P. Def 20
	robeBottom  = int32(92002) // MAGIC legs, P. Def 10
	lightTop    = int32(92003) // LIGHT chest, P. Def 40
	lightBottom = int32(92004) // LIGHT legs, P. Def 25
	strongTop   = int32(92005) // LIGHT chest, P. Def 80
	weakTop     = int32(92006) // LIGHT chest, P. Def 10
	heavyTop    = int32(92007) // HEAVY chest, P. Def 200
	setChest    = int32(92101) // MAGIC chest of the set, P. Def 50
	setLegs     = int32(92102) // MAGIC legs of the set, P. Def 30
	storeLegs   = int32(92110) // MAGIC legs, P. Def 60, sold by no merchant
	swordA      = int32(92201) // SWORD, P. Atk 10
	swordB      = int32(92202) // SWORD, P. Atk 60
	swordD      = int32(92203) // SWORD, P. Atk 90, grade D
	swordC      = int32(92204) // SWORD, P. Atk 140, grade C

	setSkill = int32(92190)

	// The pieces of beats_cases_test.go: jewelry pairs, a shield, a two-hander, a worn
	// weapon of a type a class does not wield, weapons with room for shots, a shadow
	// weapon and a caster's weapon; and a heal the support knows.
	earHigh      = int32(92301) // ear pair, M. Def 13
	earLow       = int32(92302) // ear pair, M. Def 9
	earBest      = int32(92303) // ear pair, M. Def 20
	ringHigh     = int32(92311) // ring pair, M. Def 11
	ringLow      = int32(92312) // ring pair, M. Def 7
	ringBest     = int32(92313) // ring pair, M. Def 18
	shieldA      = int32(92321) // shield, P. Def 300
	bigSword     = int32(92231) // BIGSWORD, both hands, P. Atk 62 (a little above swordB)
	bluntA       = int32(92241) // BLUNT, P. Atk 30, a type the fighter does not wield
	shotSword    = int32(92251) // SWORD, P. Atk 50, room for one shot of each kind
	shotSwordD   = int32(92252) // SWORD grade D, P. Atk 50, room for shots
	plainSwordB  = int32(92253) // SWORD, P. Atk 55, no room for shots
	shadowSword  = int32(92261) // SWORD, P. Atk 80, a shadow weapon
	spiritStaff  = int32(92271) // BLUNT grade D, M. Atk 40, room for spiritshots
	healSkill    = int32(92195)
	skillStrSet  = int32(92191) // the STR set: +4 STR, -1 CON
	skillEvaSet  = int32(92192) // the evasion set: +4 evasion, +80 max HP
	dRobeTop     = int32(92401) // MAGIC chest grade D, P. Def 60
	dRobeBottom  = int32(92402) // MAGIC legs grade D, P. Def 30
	dSetChest    = int32(92411) // MAGIC chest grade D of a set
	dSetLegs     = int32(92412) // MAGIC legs grade D of the set
	strChest     = int32(92121) // LIGHT chest of the STR set
	strLegs      = int32(92122)
	evaChest     = int32(92123) // LIGHT chest of the evasion set
	evaLegs      = int32(92124)
	soulshotNone = int32(1835) // Soulshot, no grade (a beginner's, never sourced)
	soulshotD    = int32(1463) // Soulshot D
	blessedD     = int32(3948) // Blessed Spiritshot D
)

// itemOf is the datapack item of an armor or weapon template.
func itemOf(id int32, typ, part, kind string, grade int, price int32, st datapack.Stats) datapack.Item {
	return datapack.Item{ID: id, Type: typ, BodyPart: part, Kind: kind, Grade: grade, Price: price, Stats: st}
}

// classOf is a class template of the shipped base stats, HP 500 and MP 40 plus 8 a level
// at every level.
func classOf(id, parent int32, str, con, dex, intel, wit, men int, pAtk, pDef float64) datapack.Class {
	c := datapack.Class{
		ID: id, Parent: parent, STR: str, CON: con, DEX: dex, INT: intel, WIT: wit, MEN: men,
		PAtk: pAtk, PDef: pDef, MAtk: 6, MDef: 41, RunSpeed: 120,
	}
	for lvl := range 80 {
		c.HPTable = append(c.HPTable, 500)
		c.MPTable = append(c.MPTable, 40+8*float64(lvl))
	}
	return c
}

// datapackOf is a merchant that sells the gear but the store-only legs and the grade C
// sword, over the classes, the set, the skills and the level 20 monster the model values
// against.
func datapackOf() *datapack.Datapack {
	armor := func(id int32, part, kind string, price int32, pDef float64) datapack.Item {
		return itemOf(id, "Armor", part, kind, 0, price, datapack.Stats{PDef: pDef})
	}
	sword := func(id int32, grade int, price int32, pAtk float64) datapack.Item {
		return itemOf(id, "Weapon", "rhand", "SWORD", grade, price, datapack.Stats{PAtk: pAtk})
	}
	jewel := func(id int32, part string, mDef float64) datapack.Item {
		return itemOf(id, "Armor", part, "", 0, 900, datapack.Stats{MDef: mDef})
	}
	arm := func(id int32, part, kind string, grade, shots int, price int32, st datapack.Stats) datapack.Item {
		it := itemOf(id, "Weapon", part, kind, grade, price, st)
		it.Soulshots, it.Spiritshots = shots, shots
		return it
	}
	shadow := arm(shadowSword, "rhand", "SWORD", 0, 1, 100, datapack.Stats{PAtk: 80})
	shadow.Duration = 120
	light := func(id int32, part string) datapack.Item {
		pDef := 40.0
		if part == "legs" {
			pDef = 25
		}
		return itemOf(id, "Armor", part, "LIGHT", 0, 2000, datapack.Stats{PDef: pDef})
	}
	dArmor := func(id int32, part string, pDef float64) datapack.Item {
		return itemOf(id, "Armor", part, "MAGIC", 1, 8000, datapack.Stats{PDef: pDef})
	}
	return &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: merchant, Positions: []datapack.Position{{X: 1000}}}},
		}}},
		NPCs: map[int32]datapack.NPC{
			merchant: {Type: "Merchant"},
			1: {Type: "Monster", Level: 20, RunSpeed: 92, Combat: datapack.Combat{
				HP: 540, PAtk: 57, PDef: 97, MAtk: 24, MDef: 79, AtkSpd: 272, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
			}},
		},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: merchant, Products: []datapack.Product{
			{ItemID: lightTop, Price: 2000},
			{ItemID: lightBottom, Price: 1500},
			{ItemID: strongTop, Price: 9000},
			{ItemID: weakTop, Price: 500},
			{ItemID: robeTop, Price: 1000},
			{ItemID: robeBottom, Price: 800},
			{ItemID: setChest, Price: 5000},
			{ItemID: setLegs, Price: 4000},
			{ItemID: swordA, Price: 700},
			{ItemID: swordB, Price: 6000},
			{ItemID: swordD, Price: 30000},
		}}},
		Items: map[int32]datapack.Item{
			robeTop:     armor(robeTop, "chest", "MAGIC", 1000, 20),
			robeBottom:  armor(robeBottom, "legs", "MAGIC", 800, 10),
			lightTop:    armor(lightTop, "chest", "LIGHT", 2000, 40),
			lightBottom: armor(lightBottom, "legs", "LIGHT", 1500, 25),
			strongTop:   armor(strongTop, "chest", "LIGHT", 9000, 80),
			weakTop:     armor(weakTop, "chest", "LIGHT", 500, 10),
			heavyTop:    armor(heavyTop, "chest", "HEAVY", 20000, 200),
			setChest:    armor(setChest, "chest", "MAGIC", 5000, 50),
			setLegs:     armor(setLegs, "legs", "MAGIC", 4000, 30),
			storeLegs:   armor(storeLegs, "legs", "MAGIC", 6000, 60),
			swordA:      sword(swordA, 0, 700, 10),
			swordB:      sword(swordB, 0, 6000, 60),
			swordD:      sword(swordD, 1, 30000, 90),
			swordC:      sword(swordC, 2, 90000, 140),
			strChest:    light(strChest, "chest"),
			strLegs:     light(strLegs, "legs"),
			evaChest:    light(evaChest, "chest"),
			evaLegs:     light(evaLegs, "legs"),
			dRobeTop:    dArmor(dRobeTop, "chest", 60),
			dRobeBottom: dArmor(dRobeBottom, "legs", 30),
			dSetChest:   dArmor(dSetChest, "chest", 50),
			dSetLegs:    dArmor(dSetLegs, "legs", 25),
			earHigh:     jewel(earHigh, "rear;lear", 13),
			earLow:      jewel(earLow, "rear;lear", 9),
			earBest:     jewel(earBest, "rear;lear", 20),
			ringHigh:    jewel(ringHigh, "rfinger;lfinger", 11),
			ringLow:     jewel(ringLow, "rfinger;lfinger", 7),
			ringBest:    jewel(ringBest, "rfinger;lfinger", 18),
			shieldA:     itemOf(shieldA, "Armor", "lhand", "", 0, 900, datapack.Stats{PDef: 300}),
			bigSword:    arm(bigSword, "lrhand", "BIGSWORD", 0, 0, 100, datapack.Stats{PAtk: 62}),
			bluntA:      arm(bluntA, "rhand", "BLUNT", 0, 0, 100, datapack.Stats{PAtk: 30}),
			shotSword:   arm(shotSword, "rhand", "SWORD", 0, 1, 100, datapack.Stats{PAtk: 50}),
			shotSwordD:  arm(shotSwordD, "rhand", "SWORD", 1, 1, 100, datapack.Stats{PAtk: 50}),
			plainSwordB: arm(plainSwordB, "rhand", "SWORD", 0, 0, 100, datapack.Stats{PAtk: 55}),
			shadowSword: shadow,
			spiritStaff: arm(spiritStaff, "rhand", "BLUNT", 1, 1, 100, datapack.Stats{MAtk: 40}),
		},
		Classes: map[int32]datapack.Class{
			fighter: classOf(fighter, -1, 40, 43, 30, 21, 11, 25, 4, 80),
			mystic:  classOf(mystic, -1, 22, 27, 21, 41, 20, 39, 3, 54),
		},
		ArmorSets: map[int32]datapack.ArmorSet{
			setChest:  {Name: "Test Robe", Chest: setChest, Legs: setLegs, SkillID: setSkill},
			strChest:  {Name: "STR Set", Chest: strChest, Legs: strLegs, SkillID: skillStrSet},
			evaChest:  {Name: "Evasion Set", Chest: evaChest, Legs: evaLegs, SkillID: skillEvaSet},
			dSetChest: {Name: "D Robe", Chest: dSetChest, Legs: dSetLegs, SkillID: setSkill},
		},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: skillStrSet, Level: 1}: {OperateType: "PASSIVE", Funcs: []datapack.StatFunc{{Op: "add", Stat: "STR", Value: 4}, {Op: "sub", Stat: "CON", Value: 1}}},
			{ID: skillEvaSet, Level: 1}: {OperateType: "PASSIVE", Funcs: []datapack.StatFunc{{Op: "add", Stat: "rEvas", Value: 4}, {Op: "add", Stat: "maxHp", Value: 80}}},
			{ID: healSkill, Level: 1}:   {Type: "HEAL", Target: "ONE", Power: 100, MPConsume: 20, HitTime: time.Second, ReuseDelay: 2 * time.Second},
			{ID: setSkill, Level: 1}:    {OperateType: "PASSIVE", Funcs: []datapack.StatFunc{{Op: "add", Stat: "INT", Value: 4}}},
		},
	}
}

// rig is a gear over a world of a level 20 bot at the origin, with the datapack's travel
// map and no lower package: every one is off, so a weapon is valued without a shot.
type rig struct {
	t    *testing.T
	w    *botclient.World
	p    *botclient.Persona
	cfg  *botclient.BrainConfig
	kit  botclient.ClassKit
	g    *Gear
	hook Hooks
	// shots is the shots package of a test that has one (withShots), nil otherwise.
	shots *shots.Shots
	// wh is the warehouse of a test that has one (withWarehouse), log the log of one
	// that reads it (logged); nil otherwise.
	wh  *warehouse.Warehouse
	log *slog.Logger
	// trip, shop and supply are the packages a test that needs them builds over the rig
	// (withTrip, withShop, withSupply); nil otherwise, which is that feature off.
	trip   *trip.Trip
	shop   *shop.Shop
	supply *supplytrip.SupplyTrip
	spots  *spots.Spots
}

// newRig is a rig for a bot of class at level 20 wearing the class entry gc, with the
// gear policy of a bot that equips and buys everything its adena allows.
func newRig(t *testing.T, class int32, gc botclient.GearClass, items ...botclient.Item) *rig {
	t.Helper()
	return newRigDP(t, datapackOf(), class, gc, items...)
}

// newRigDP is newRig over datapack dp, which a test edits from datapackOf's (the
// merchant's list, a spot).
func newRigDP(t *testing.T, dp *datapack.Datapack, class int32, gc botclient.GearClass, items ...botclient.Item) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.Role = botclient.RoleDamage
	p.Gear = botclient.GearPolicy{Equip: true, Jewelry: true, Buy: true, MaxGrade: 5, KeepAdena: 1000, SetBonus: 1}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	w.Self.ClassID, w.Self.Level = class, 20
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	r := &rig{t: t, w: w, p: &p, cfg: &botclient.BrainConfig{Persona: p, Travel: tm}, kit: botclient.ClassKit{Gear: gc}}
	r.bag(items...)
	r.rebuild()
	return r
}

// rebuild makes the gear again from the rig's fields, keeping its hooks.
func (r *rig) rebuild() {
	r.g = New(Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Hooks: r.hook, Shots: r.shots, Warehouse: r.wh, Log: r.log,
		Trip: r.trip, Shop: r.shop, SupplyTrip: r.supply, Spots: r.spots,
		Build: func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit, Role: r.p.Role}} },
	})
}

// bag gives the bot the items, as its inventory.
func (r *rig) bag(items ...botclient.Item) {
	r.t.Helper()
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

// part is the body part mask of template id.
func part(id int32) int32 {
	gi, ok := botclient.NewTravelMap(datapackOf(), botclient.DefaultSupplyConfig()).Gear()[id]
	if !ok {
		panic("no gear template")
	}
	return gi.Part()
}

// carry is template id carried as object obj, wear it worn as object obj.
func carry(obj, id int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: 1, BodySlot: part(id)}
}

func wear(obj, id int32) botclient.Item {
	it := carry(obj, id)
	it.Equipped = true
	return it
}

// adena is a stack of n adena.
func adena(n int32) botclient.Item {
	return botclient.Item{ObjectID: 0x10000900, TemplateID: adenaID, Count: n}
}

// fighterClass is the class entry of the fighter: light armor and swords.
var fighterClass = botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}}

// mysticClass is the class entry of the mystic: robes.
var mysticClass = botclient.GearClass{Armor: "MAGIC"}

// has reports whether ids holds id.
func has(ids []int32, id int32) bool { return slices.Contains(ids, id) }

// know gives the bot skill id at level lvl, as the server tells it (the world counts the event).
func (r *rig) know(id, lvl int32) {
	r.t.Helper()
	r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: id, Level: lvl}}}, t0)
}
