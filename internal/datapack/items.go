package datapack

import (
	"fmt"
	"strings"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/item"
)

// Item is what bots derive from a weapon, armor or arrow template
// (items/*.xml, the server's item.Template) to pick gear and ammunition
// with. The etc items bots use are EtcItem.
type Item struct {
	ID   int32
	Name string
	// Type is "Weapon", "Armor" or "EtcItem" (arrows only).
	Type string
	// BodyPart is the paperdoll part as the file names it: rhand, lrhand,
	// chest, fullarmor, legs, head, gloves, feet and so on; "" for none.
	BodyPart string
	// Kind is a weapon's weapon_type (SWORD, BLUNT, BOW, ...), an armor
	// piece's armor_type (LIGHT, HEAVY, MAGIC, ...) and an etc item's
	// etcitem_type (ARROW); "" when the file sets none.
	Kind string
	// Magical is a weapon's is_magical: a mystic's weapon (wands, magic
	// blunts and swords), whose attacks the server scales by M. Atk.
	Magical bool
	// Grade is the crystal grade: 0 for none, then 1 for D up to 5 for S,
	// the level of the Expertise skill that wears it without a penalty.
	Grade int
	// CrystalCount is how many crystals of its grade crystallizing a +0
	// one gives (crystal_count, model/item/crystal.go CrystalCountAt); 0
	// for none: the server crystallizes a template only with a grade and a
	// count.
	CrystalCount int32
	// Price is the reference price in adena.
	Price int32
	// Weight is the template's weight, what one carried adds to the load.
	Weight int32
	// Duration is a shadow item's mana in minutes, 0 for an ordinary item.
	Duration int
	// Conditional is set for a template with a <cond> block
	// (item.Template.UseConditions): the server may refuse to equip it. The
	// server reads no use_condition or equip_condition.
	Conditional bool
	// Stats are the base stats the template's <for> block gives.
	Stats Stats
	// Enchants are the stats its <enchant> entries name, in file order:
	// the ones an enchant level raises (charmodel.EnchantGain).
	Enchants []string
	// Soulshots and Spiritshots are how many shots a weapon's attack or
	// cast spends; 0 for armor and arrows.
	Soulshots, Spiritshots int
	// Reuse is a weapon's reuse_delay: what a bow waits after each shot
	// before the next, before attack speed scales it (attack/controller.go
	// scaledBowReuse); 0 for none, for armor and for arrows.
	Reuse time.Duration
	// Skills are the item_skill entries: the passive skills the item
	// gives while worn, whose Funcs carry a weapon's Special Ability
	// (pvpPhysDmg, pvpPhysSkillsDmg, pvpMagicalDmg) and a jewel's
	// vulnerabilities; nil for none.
	Skills []SkillRef
}

// Stats are the base values of the stats bots compare gear by: what a
// template's <for> block sets (<set>, weapons) or adds to the base
// (<baseadd>, armor), the phases the server runs before it scales a stat by
// level and attributes (skill/effect/mod.go Op.order). The flat <add>,
// <sub> and <mul> modifiers that run after that scaling are not read; in
// the shipped datapack only pet weapons <add> to these stats. SDef is a
// shield's defense, which counts on a hit the shield blocks.
type Stats struct {
	PAtk, MAtk, PDef, MDef, PAtkSpd, RCrit, SDef float64
}

// field returns the field of s that the stat named name (as the files spell
// it) reads into, nil for a stat bots do not read.
func (s *Stats) field(name string) *float64 {
	switch name {
	case "pAtk":
		return &s.PAtk
	case "mAtk":
		return &s.MAtk
	case "pDef":
		return &s.PDef
	case "mDef":
		return &s.MDef
	case "pAtkSpd":
		return &s.PAtkSpd
	case "rCrit":
		return &s.RCrit
	case "sDef":
		return &s.SDef
	}
	return nil
}

// EtcKind is the use bots put an etc item template to.
type EtcKind string

// The etc item kinds bots keep (etcView).
const (
	EtcSoulshot          EtcKind = "soulshot"
	EtcSpiritshot        EtcKind = "spiritshot"
	EtcBlessedSpiritshot EtcKind = "blessed spiritshot"
	EtcPotion            EtcKind = "potion"
	EtcScroll            EtcKind = "scroll"
	EtcEnchantScroll     EtcKind = "enchant scroll"
	// EtcMaterial is a crafting material (etcitem_type MATERIAL): what a
	// clan crafter keeps for its recipes.
	EtcMaterial EtcKind = "material"
	EtcDye      EtcKind = "dye"
)

// EtcItem is the part of an etc item template bots use, restock or keep:
// a player's shots, potions, scrolls, enchant scrolls, crafting materials
// and dyes. Arrows are an Item; other etc items are not read.
type EtcItem struct {
	ID   int32
	Name string
	Kind EtcKind
	// Type is the etcitem_type as the server holds it, spelled as in the
	// files (POTION, SCROLL, SCRL_ENCHANT_WP, MATERIAL, DYE, ...), "" for
	// none. A template whose default_action spends a soulshot or a
	// spiritshot is SHOT whatever its file says (item.NewEtcItemDetail).
	// Potions and scrolls of escape share default_action skill_reduce: only
	// Type tells them apart.
	Type string
	// Grade is the crystal grade, as Item.Grade.
	Grade  int
	Weight int32
	// Skills are the item_skill entries: the skills using the item casts.
	Skills []SkillRef
	// Reuse is reuse_delay: how long after one use the server refuses the
	// next of the item; 0 for none.
	Reuse time.Duration
	// Tradable is is_tradable and Sellable is_sellable: the beginners'
	// shots are neither.
	Tradable, Sellable bool
}

// SkillRef names one level of a skill: an entry of an item_skill value, and
// the key of Datapack.Skills.
type SkillRef = item.SkillRef

// ItemInfo is the name and weight every item template carries, whatever its
// type.
type ItemInfo struct {
	Name   string
	Weight int32
}

// ItemTables are the item template tables LoadItems reads.
type ItemTables struct {
	// Items are the weapons, armor and arrows.
	Items map[int32]Item
	// Etc are the etc items bots use (etcView).
	Etc map[int32]EtcItem
	// Prices are the reference prices of every priced template (add).
	Prices map[int32]int32
	// Names are the names of the templates in Prices, whatever their type.
	Names map[int32]string
	// Infos are the name and weight of every template read, priced or not,
	// whatever its type (Adena, untyped etc items).
	Infos map[int32]ItemInfo
	// Stackable are the templates in Prices that stack (is_stackable): the
	// server stores one row of each, not one per unit.
	Stackable map[int32]bool
	// Herbs are the herb templates (etcitem_type HERB): the server uses
	// one at pickup, so it takes no inventory slot
	// (itemcontainer.Inventory.SlotsNeededFor).
	Herbs map[int32]bool
	// Grades are the crystal grades (Item.Grade), D and up, of every
	// template read whose crystal_type is not none, whatever its type:
	// gear, shots and the etc items Etc leaves out (Elixirs).
	Grades map[int32]int
}

// LoadItems reads the item templates under dir with the server's loader
// (shared/data/xml LoadItemTemplates) and keeps the weapons, armor and
// arrows, the etc items bots use, and the reference price and name of every
// priced template. A file that is not well-formed fails the load; a
// template the server rejects is left out, as on the server, and reported to
// a sharedxml.OnProblem in opts. An id declared twice keeps its last
// declaration.
func LoadItems(dir string, opts ...sharedxml.Option) (ItemTables, error) {
	t, _, err := loadItems(dir, opts...)
	return t, err
}

// loadItems is LoadItems that also returns the server's template table, which
// the NPC templates' loader checks their drops against.
func loadItems(dir string, opts ...sharedxml.Option) (ItemTables, *item.Table, error) {
	templates, err := sharedxml.LoadItemTemplates(dir, opts...)
	if err != nil {
		return ItemTables{}, nil, fmt.Errorf("datapack: %w", err)
	}
	t := ItemTables{
		Items: make(map[int32]Item), Etc: make(map[int32]EtcItem),
		Prices: make(map[int32]int32), Names: make(map[int32]string), Stackable: make(map[int32]bool),
		Herbs: make(map[int32]bool), Infos: make(map[int32]ItemInfo), Grades: make(map[int32]int),
	}
	for _, tpl := range templates.All() {
		t.add(tpl)
	}
	return t, templates, nil
}

// add files what bots derive from tpl into t's tables. A template is priced,
// so in Prices and Names, only when a private store can list it: a price
// above 0 and tradable (item.Instance.Tradable, privatestore ItemsToSell).
func (t ItemTables) add(tpl *item.Template) {
	id := tpl.ID
	t.Infos[id] = ItemInfo{Name: tpl.Name, Weight: tpl.Weight}
	if grade := gradeOf(tpl.Crystal); grade > 0 {
		t.Grades[id] = grade
	}
	if tpl.ReferencePrice > 0 && tpl.Tradable {
		t.Prices[id], t.Names[id] = tpl.ReferencePrice, tpl.Name
		if tpl.Stackable {
			t.Stackable[id] = true
		}
	}
	if tpl.EtcItem != nil && tpl.EtcItem.Type == item.EtcItemHerb {
		t.Herbs[id] = true
	}
	if it, ok := gearView(tpl); ok {
		t.Items[id] = it
		return
	}
	if e, ok := etcView(tpl); ok {
		t.Etc[id] = e
	}
}

// The Item.Grade values of the graded crystal types, the server's own scale.
const (
	gradeD = 1 + iota
	gradeC
	gradeB
	gradeA
	gradeS
)

// gradeOf is the Item.Grade of a crystal type.
func gradeOf(c item.CrystalType) int {
	switch c {
	case item.CrystalD:
		return gradeD
	case item.CrystalC:
		return gradeC
	case item.CrystalB:
		return gradeB
	case item.CrystalA:
		return gradeA
	case item.CrystalS:
		return gradeS
	}
	return 0
}

// bodyParts maps a slot back to the bodypart the files spell it with; a
// slot the server reads from no bodypart, and none itself, have none.
var bodyParts = func() map[item.Slot]string {
	out := make(map[item.Slot]string)
	for _, name := range [...]string{
		"chest", "fullarmor", "alldress", "head", "hair", "face", "hairall", "underwear", "back", "neck",
		"legs", "feet", "gloves", "chest,legs", "rhand", "lhand", "lrhand", "rear;lear", "rfinger;lfinger",
		"wolf", "hatchling", "strider", "babypet",
	} {
		slot, err := item.ParseSlot(name)
		if err != nil {
			panic(err) // a spelling the shared module no longer knows
		}
		out[slot] = name
	}
	return out
}()

// gearView is the Item of a weapon, armor or arrow template, reporting false
// for any other.
func gearView(tpl *item.Template) (Item, bool) {
	it := Item{
		ID: tpl.ID, Name: tpl.Name, Type: tpl.Kind.String(), BodyPart: bodyParts[tpl.Slot],
		Grade: gradeOf(tpl.Crystal), CrystalCount: tpl.CrystalCount,
		Price: tpl.ReferencePrice, Weight: tpl.Weight,
		// The server's ordinary item has duration -1.
		Duration:    max(int(tpl.Duration), 0),
		Conditional: len(tpl.UseConditions) > 0,
		Skills:      tpl.AttachedSkills,
	}
	switch {
	case tpl.Weapon != nil:
		w := tpl.Weapon
		if w.Type != item.WeaponNone {
			it.Kind = w.Type.String()
		}
		it.Magical = w.Magical
		it.Soulshots, it.Spiritshots = int(w.SoulshotCount), int(w.SpiritshotCount)
		it.Reuse = time.Duration(w.ReuseDelay) * time.Millisecond
	case tpl.Armor != nil:
		if tpl.Armor.Type != item.ArmorNone {
			it.Kind = tpl.Armor.Type.String()
		}
	case tpl.EtcItem != nil && tpl.EtcItem.Type == item.EtcItemArrow:
		// Arrows only: a bow shoots the ones of its grade
		// (itemcontainer/inventory.go arrowIDForCrystal).
		it.Kind = tpl.EtcItem.Type.String()
	default:
		return Item{}, false
	}
	// The <set> values first, then the <baseadd> amounts added to them, the
	// server's calculation order.
	for _, op := range [...]item.FuncOp{item.FuncSet, item.FuncBaseAdd} {
		for _, m := range tpl.Modifiers {
			dst := it.Stats.field(m.Stat)
			switch {
			case m.Op != op || dst == nil:
			case op == item.FuncSet:
				*dst = m.Value
			default:
				*dst += m.Value
			}
		}
	}
	for _, m := range tpl.Modifiers {
		if m.Op == item.FuncEnchant {
			it.Enchants = append(it.Enchants, m.Stat)
		}
	}
	return it, true
}

// etcView is the EtcItem of an etc item template of an EtcKind, reporting
// false for any other. A player's shots are told by their handler (the fish
// and pet shots have handlers of their own, and blessed spiritshots share
// default_action spiritshot), enchant scrolls by their handler or their
// etcitem_type (the crystal scrolls set no enchant type), the rest by
// etcitem_type.
func etcView(tpl *item.Template) (EtcItem, bool) {
	d := tpl.EtcItem
	if d == nil {
		return EtcItem{}, false
	}
	e := EtcItem{
		ID: tpl.ID, Name: tpl.Name, Grade: gradeOf(tpl.Crystal), Weight: tpl.Weight,
		Skills: tpl.AttachedSkills, Reuse: time.Duration(d.ReuseDelay) * time.Millisecond,
		Tradable: tpl.Tradable, Sellable: tpl.Sellable,
	}
	if d.Type != item.EtcItemNone {
		e.Type = d.Type.String()
	}
	switch {
	case d.Handler == "SoulShots":
		e.Kind = EtcSoulshot
	case d.Handler == "SpiritShots":
		e.Kind = EtcSpiritshot
	case d.Handler == "BlessedSpiritShots":
		e.Kind = EtcBlessedSpiritshot
	case d.Handler == "EnchantScrolls", strings.Contains(e.Type, "SCRL_ENCHANT_"):
		e.Kind = EtcEnchantScroll
	case d.Type == item.EtcItemPotion:
		e.Kind = EtcPotion
	case d.Type == item.EtcItemScroll:
		e.Kind = EtcScroll
	case d.Type == item.EtcItemMaterial:
		e.Kind = EtcMaterial
	case d.Type == item.EtcItemDye:
		e.Kind = EtcDye
	default:
		return EtcItem{}, false
	}
	return e, true
}
