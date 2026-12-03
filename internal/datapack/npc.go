package datapack

import (
	"encoding/xml"
	"fmt"
	"time"
)

// NPC is the part of an NPC template (npcs/*.xml) bots plan with.
type NPC struct {
	ID   int32
	Name string
	// Alias is the template's alias attribute, empty when absent: what
	// names a Seven Signs dungeon gatekeeper's side (enter_catacomb1,
	// exit_necropolis2, ...).
	Alias string
	// Type is the template's instance type, such as "Monster", "RaidBoss",
	// "GrandBoss", "Folk" or "Merchant".
	Type  string
	Level int
	// Exp is the exp a kill of the NPC rewards before the server's rates,
	// the party bonus and the level falloff (exp, 0 when absent; server
	// data/xml/npc.go RewardExp).
	Exp float64
	// AggroRange is the distance at which the NPC attacks on sight; 0 means
	// it is passive.
	AggroRange int
	// RunSpeed is the template's run speed (runSpd), 0 when absent.
	RunSpeed float64
	// ClanRange is how far around it an attacked NPC calls the members of
	// its clan to join the fight (the server's makesClanCalls and
	// forEachClanMember, npc/clan.go); 0 for an NPC of no clan.
	ClanRange int
	// RightHand is the item template id in its right hand (rHand), 0 for
	// none; Load resolves it into Combat.BowReuse.
	RightHand int32
	// Combat is what the NPC fights with.
	Combat Combat
	// Undead is whether its race is undead (the server's npc.RaceUndead):
	// what a skill of datapack target UNDEAD needs of a living target
	// (handler/target/cast_rejection.go undeadCastRejection).
	Undead bool
	// CorpseTime is how long the NPC's corpse stays after death (corpseTime,
	// 7 s when absent): the window a spoiler has to sweep it.
	CorpseTime time.Duration
	// TeachTo are the class IDs a trainer teaches skills to (<teachTo
	// classes>), in file order; nil for an NPC that teaches none.
	TeachTo []int32
	// Drops are its drop categories (<drops><category>) in file order; nil
	// for an NPC that drops nothing.
	Drops []DropCategory
	// Privates are the escorts its template spawns with (<privates>
	// <private>) in file order; nil for an NPC with none. A spawnlist entry's
	// own Spawn.Privates replace them.
	Privates []Private
}

// DropKind is a drop category's type attribute.
type DropKind string

// The drop category types (the server's item.ParseDropKind).
const (
	DropKindDrop     DropKind = "DROP"
	DropKindSpoil    DropKind = "SPOIL"
	DropKindHerb     DropKind = "HERB"
	DropKindCurrency DropKind = "CURRENCY"
)

// DropCategory is one <category> of an NPC's <drops>: one roll of Chance
// percent that, when it hits, yields one of Drops.
type DropCategory struct {
	Kind DropKind
	// Chance is the category's chance in percent, 100 when absent.
	Chance float64
	Drops  []Drop
}

// Drop is one <drop> of a category: an item, its quantity range and its
// chance in percent within the category.
type Drop struct {
	ItemID   int32
	Min, Max int32
	Chance   float64
}

// Private is one <private> escort row of an NPC template or a spawnlist
// entry: the escort's template, how many of it spawn (weight) and its own
// respawn delay (0 when absent on a spawnlist entry).
type Private struct {
	NPCID   int32
	Weight  int
	Respawn time.Duration
}

// Combat is an NPC template's base combat stats, at the server's defaults
// (data/xml/npc.go buildNPCTemplate) where the template leaves one out:
// before the server's stat pipeline finalizes them (hostile_stats.go
// defaultBuiltin: max HP by CON, P.Atk by STR and level, P.Def by level,
// attack speed and critical rate by DEX).
type Combat struct {
	HP, PAtk, PDef, MAtk, MDef float64
	// AtkSpd is the base physical attack speed, Crit the base critical rate.
	AtkSpd, Crit float64
	// STR to MEN are the six base stats.
	STR, CON, DEX, INT, WIT, MEN int
	// BowReuse is the reuse delay of the bow in the NPC's right hand, 0
	// when it holds no bow: what the server waits out after each of its
	// shots before attack speed scales it (npc/hostile_attack.go
	// WeaponReuseDelay, attack/controller.go scaledBowReuse). Load sets
	// it (armNPCs); LoadNPCs alone, with no item table, leaves it 0.
	BowReuse time.Duration
	// Dual is whether the weapon in the NPC's right hand is a dual sword or
	// dual fists, whose swing lands two hits and finishes at three quarters
	// of the attack time (npc/hostile_attack.go AttackType,
	// attack/controller.go DoAttack). Load sets it (armNPCs); LoadNPCs
	// alone leaves it false.
	Dual bool
}

// armNPCs sets the Combat.BowReuse and Combat.Dual of every NPC in npcs
// whose RightHand is a bow or a dual weapon in items. As the server's
// resolveHeld (npc/hostile_held.go) arms an NPC only with a weapon
// template, an unknown id, or an armor or etc item, leaves it unarmed: no
// bow reuse, no dual swing. A weapon of another kind has neither.
func armNPCs(npcs map[int32]NPC, items map[int32]Item) {
	for id, n := range npcs {
		if n.RightHand == 0 {
			continue
		}
		it, ok := items[n.RightHand]
		if !ok || it.Type != "Weapon" {
			continue
		}
		switch it.Kind {
		case "BOW":
			n.Combat.BowReuse = it.Reuse
		case "DUAL", "DUALFIST":
			n.Combat.Dual = true
		default:
			continue
		}
		npcs[id] = n
	}
}

type npcFile struct {
	NPCs []npcElement `xml:"npc"`
}

// npcElement is one <npc>: its own attributes (id, name, ...), its direct
// <set> children, its <teachTo>, its drop categories and its privates.
// Repeated <drops> or <privates> blocks merge, as on the server. Other
// nested blocks (<ai>, <skills>, <petdata>) are not read.
type npcElement struct {
	Attrs    []xml.Attr        `xml:",any,attr"`
	Sets     []setElement      `xml:"set"`
	TeachTo  *attrsElement     `xml:"teachTo"`
	Drops    []categoryElement `xml:"drops>category"`
	Privates []attrsElement    `xml:"privates>private"`
	Skills   []attrsElement    `xml:"skills>skill"`
}

// categoryElement is one <drops><category>: its type and chance and its
// <drop> rows.
type categoryElement struct {
	Attrs []xml.Attr     `xml:",any,attr"`
	Drops []attrsElement `xml:"drop"`
}

// LoadNPCs reads every *.xml NPC template file directly under dir, in
// sorted file order. A file that is not well-formed, or an <npc> missing or
// mangling a field bots read, fails the whole load. An id declared twice
// keeps its last declaration, as the server's template table does.
func LoadNPCs(dir string) (map[int32]NPC, error) {
	paths, err := xmlFiles(dir, "npc")
	if err != nil {
		return nil, err
	}
	npcs := make(map[int32]NPC)
	for _, path := range paths {
		var f npcFile
		if err := decodeFile(path, &f); err != nil {
			return nil, err
		}
		if err := addNPCs(npcs, f.NPCs); err != nil {
			return nil, fmt.Errorf("datapack: %s: %w", path, err)
		}
	}
	return npcs, nil
}

// maxClassID is the highest profession ID (the server's player.MaxClassID).
const maxClassID = 118

func addNPCs(npcs map[int32]NPC, els []npcElement) error {
	for _, el := range els {
		npc, err := buildNPC(el)
		if err != nil {
			return err
		}
		npcs[npc.ID] = npc
	}
	return nil
}

// buildNPC mirrors the server's buildNPCTemplate for the fields bots read:
// <set> values override same-named attributes, id, name and type are
// required, level defaults to 1, aggroRange to 0 and runSpd to 0, clanRange
// is required with a clan and read only then, the combat stats default as
// the server's do (hp, pAtk, pDef, mAtk and mDef to 0, which the server
// requires of all but hp; the six base stats to 40, 21, 30, 20, 43 and 20),
// corpseTime defaults to 7 seconds, a <teachTo> needs its classes, each
// a class ID from 0 to 118, and the drops and privates read as buildDrops
// and buildNPCPrivate do.
func buildNPC(el npcElement) (NPC, error) {
	a := foldAttrs(el.Attrs)
	for _, s := range el.Sets {
		a.vals[s.Name] = s.Val
	}
	npc := NPC{
		ID:         a.literal("id"),
		Name:       a.str("name"),
		Alias:      a.strDefault("alias", ""),
		Type:       a.str("type"),
		Level:      a.intDefault("level", 1),
		Exp:        a.floatDefault("exp", 0),
		AggroRange: a.intDefault("aggroRange", 0),
		RunSpeed:   a.floatDefault("runSpd", 0),
		RightHand:  a.int32Default("rHand", 0),
		Combat: Combat{
			HP: a.floatDefault("hp", 0), PAtk: a.floatDefault("pAtk", 0), PDef: a.floatDefault("pDef", 0),
			MAtk: a.floatDefault("mAtk", 0), MDef: a.floatDefault("mDef", 0),
			AtkSpd: a.floatDefault("atkSpd", 300), Crit: a.floatDefault("crit", 4),
			STR: a.intDefault("str", 40), CON: a.intDefault("con", 21), DEX: a.intDefault("dex", 30),
			INT: a.intDefault("int", 20), WIT: a.intDefault("wit", 43), MEN: a.intDefault("men", 20),
		},
		CorpseTime: time.Duration(a.intDefault("corpseTime", 7)) * time.Second,
	}
	if el.TeachTo != nil {
		t := foldAttrs(el.TeachTo.Attrs)
		npc.TeachTo = t.ints("classes")
		for _, id := range npc.TeachTo {
			if id < 0 || id > maxClassID {
				t.fail("classes", fmt.Errorf("class id %d out of range", id))
			}
		}
		if t.err != nil {
			return NPC{}, fmt.Errorf("npc %s: teachTo: %w", a.strDefault("id", "?"), t.err)
		}
	}
	if _, clan := a.vals["clan"]; clan {
		npc.ClanRange = a.int("clanRange")
	}
	if a.err != nil {
		return NPC{}, fmt.Errorf("npc %s: %w", a.strDefault("id", "?"), a.err)
	}
	drops, err := buildDrops(el.Drops)
	if err != nil {
		return NPC{}, fmt.Errorf("npc %d: %w", npc.ID, err)
	}
	npc.Drops = drops
	undead, err := npcUndead(el.Skills)
	if err != nil {
		return NPC{}, fmt.Errorf("npc %d: %w", npc.ID, err)
	}
	npc.Undead = undead
	for _, p := range el.Privates {
		private, err := buildNPCPrivate(p)
		if err != nil {
			return NPC{}, fmt.Errorf("npc %d: %w", npc.ID, err)
		}
		npc.Privates = append(npc.Privates, private)
	}
	return npc, nil
}

// The race skills of an NPC template (the server's npc/race.go): the
// race-marker skills 4290 (undead) to 4302 name a race, and raceSkill's
// level is the race's ordinal, 1 undead.
const (
	raceUndeadSkill = 4290
	raceLastSkill   = 4302
	raceSkill       = 4416
	raceUndead      = 1
)

// npcUndead mirrors the server's race read (data/xml/npc.go
// buildNPCTemplate): in file order a race-marker skill sets the race, the
// last one winning, and raceSkill sets it from its level only while no race
// is set. Each skill's id and level are required integer literals.
func npcUndead(els []attrsElement) (bool, error) {
	var undead, set bool
	for _, el := range els {
		a := foldAttrs(el.Attrs)
		id, level := a.literal("id"), a.literal("level")
		if a.err != nil {
			return false, fmt.Errorf("skill: %w", a.err)
		}
		switch {
		case id >= raceUndeadSkill && id <= raceLastSkill:
			undead, set = id == raceUndeadSkill, true
		case id == raceSkill && !set:
			undead, set = level == raceUndead, true
		}
	}
	return undead, nil
}

// dropKinds are the category types the server accepts.
var dropKinds = map[string]DropKind{
	"DROP": DropKindDrop, "SPOIL": DropKindSpoil, "HERB": DropKindHerb, "CURRENCY": DropKindCurrency,
}

// buildDrops mirrors the server's drops loop (data/xml/item.go
// buildDropCategory and buildDrop): a category's type is required and one of
// dropKinds, its chance defaults to 100; a drop's itemid, min and max are
// required integer literals and its chance a required decimal. The server
// also skips a drop of an item it has no template for, with a warning; the
// bot keeps every drop, having no item table at this point. Nil for none.
func buildDrops(els []categoryElement) ([]DropCategory, error) {
	var cats []DropCategory
	for _, el := range els {
		drops := make([]Drop, 0, len(el.Drops))
		for _, dropEl := range el.Drops {
			a := foldAttrs(dropEl.Attrs)
			d := Drop{ItemID: a.literal("itemid"), Min: a.literal("min"), Max: a.literal("max"), Chance: a.float("chance")}
			if a.err != nil {
				return nil, fmt.Errorf("drop: %w", a.err)
			}
			drops = append(drops, d)
		}
		a := foldAttrs(el.Attrs)
		raw := a.str("type")
		kind, ok := dropKinds[raw]
		if a.err == nil && !ok {
			a.fail("type", fmt.Errorf("unknown drop kind %q", raw))
		}
		c := DropCategory{Kind: kind, Chance: a.floatDefault("chance", 100), Drops: drops}
		if a.err != nil {
			return nil, fmt.Errorf("drop category: %w", a.err)
		}
		cats = append(cats, c)
	}
	return cats, nil
}

// buildNPCPrivate mirrors the server's buildNPCPrivate (data/xml/npc.go): a
// template's <private> needs its id, weight and respawn.
func buildNPCPrivate(el attrsElement) (Private, error) {
	a := foldAttrs(el.Attrs)
	p := Private{NPCID: a.int32("id"), Weight: a.int("weight")}
	if raw := a.str("respawn"); a.err == nil {
		d, err := parseGameDuration(raw)
		if err != nil {
			a.fail("respawn", err)
		}
		p.Respawn = d
	}
	if a.err != nil {
		return Private{}, fmt.Errorf("private: %w", a.err)
	}
	return p, nil
}
