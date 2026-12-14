// Package datapack reads the parts of the server's XML datapack the bots plan
// with: NPC templates (npcs/*.xml), spawn territories and makers
// (spawnlist/*.xml), gatekeeper destinations (teleports.xml), merchant
// buylists (buyLists.xml), weapon, armor and etc item templates
// (items/*.xml), skill templates (skills/*.xml), craft recipes
// (recipes.xml), armor sets (armorSets.xml), water zones
// (zones/WaterZone.xml), the arena, peace, town, Derby track, siege and
// no-restart zones (zones/*.xml), class templates (classes/*.xml), multisell lists
// (multisell/*.xml) and restart points (restartPointAreas.xml).
//
// NPC templates, the spawnlist, item templates, armor sets, hennas, skill
// templates, heal SPS corrections, class templates, buylists, recipes and
// multisell lists are read by the server's own loaders (its shared module,
// shared/data/xml); what bots derive from them is here. The other files
// follow the server's loaders (acis_golang internal/gameserver/data/xml
// economy.go, zone.go and restart.go), reduced to the fields bots use.
//
// Load runs once per process. The returned Datapack is never mutated after
// Load returns, so any number of goroutines may read it without locking.
package datapack

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/skill"
)

// Datapack is the read-only world knowledge loaded from a datapack.
type Datapack struct {
	// NPCs maps an NPC template id to its template.
	NPCs map[int32]NPC
	// Spawnlist holds the spawn territories and makers.
	Spawnlist *Spawnlist
	// Teleports maps a gatekeeper's NPC template id to its destinations.
	Teleports map[int32][]Teleport
	// InstantTeleports maps an NPC template id to the points it teleports
	// its talker to with no list page (instantTeleports.xml).
	InstantTeleports map[int32][]Teleport
	// BuyLists are the merchant buylists by ascending id.
	BuyLists []BuyList
	// Items maps a weapon, armor or arrow template id to its template.
	Items map[int32]Item
	// EtcItems maps the template id of an etc item bots use (shots,
	// potions, scrolls, enchant scrolls, materials, dyes) to its template.
	EtcItems map[int32]EtcItem
	// Skills maps a skill level to its template.
	Skills map[SkillRef]Skill
	// Prices maps the id of every template a private store can list (any
	// type, tradable, priced) to its reference price in adena: the price
	// a store's manage list shows.
	Prices map[int32]int32
	// Names maps the id of every template in Prices to its name.
	Names map[int32]string
	// Infos maps the id of every item template read, priced or not,
	// whatever its type, to its name and weight.
	Infos map[int32]ItemInfo
	// Stackable are the templates in Prices that stack.
	Stackable map[int32]bool
	// Herbs are the herb templates: they take no inventory slot.
	Herbs map[int32]bool
	// Grades maps the id of every item template with a crystal_type of D
	// or up, whatever its type, to its grade (Item.Grade).
	Grades map[int32]int
	// Recipes maps a craft recipe id to its recipe.
	Recipes map[int32]Recipe
	// ArmorSets maps an armor set's chest template id to the set.
	ArmorSets map[int32]ArmorSet
	// Hennas maps a dye symbol id to its symbol.
	Hennas map[int32]Henna
	// HealSps are the spiritshot heal corrections (healSps.xml).
	HealSps *skill.HealSpsTable
	// WaterZones are the water zones in file order: where a player swims.
	WaterZones []WaterZone
	// Zones are the zones that decide where a character may fight.
	Zones Zones
	// Classes maps a class ID to its template, skill tree merged with its
	// line's.
	Classes map[int32]Class
	// Multisells are the multisell lists in file name order.
	Multisells []Multisell
	// RestartPoints are the restart points in file order.
	RestartPoints []RestartPoint
	// RestartAreas are the restart areas in file order: inside one, the
	// point is the area's for the race, not the map tile's.
	RestartAreas []restart.Area
	// Problems is what the server's loaders did not take into their tables
	// without failing the load: a row left out, an element or attribute they
	// do not read, in the order reported. Problem.File names the table's
	// file. It covers the tables read by the shared loaders: NPCs, the
	// spawnlist, items, armor sets, hennas, skills, heal SPS, classes,
	// buylists, recipes and multisells.
	Problems []sharedxml.Problem
	// HTMLDir is the datapack's html directory (data/html, the sibling of
	// the XML directory), whose pages are read on demand with
	// LoadPageBypasses; empty for a datapack not read by Load.
	HTMLDir string
}

// Load reads the datapack whose XML directory is xmlDir (the server's
// aCis_datapack/data/xml): every npcs/*.xml, spawnlist/*.xml, items/*.xml
// and skills/*.xml file directly under it, its teleports.xml, its instantTeleports.xml, its
// buyLists.xml, its recipes.xml, its armorSets.xml, its hennas.xml, its
// healSps.xml, its zones/WaterZone.xml, the six zone files LoadZones reads, every
// classes/*.xml and multisell/*.xml file and its restartPointAreas.xml. It
// reads no html page: HTMLDir names <xmlDir>/../html, where pages are read
// on demand, and a page missing there links nothing. xmlDir is configuration; the bot ships no datapack of its own.
func Load(xmlDir string) (*Datapack, error) {
	teleports, err := LoadTeleports(filepath.Join(xmlDir, "teleports.xml"))
	if err != nil {
		return nil, err
	}
	instant, err := LoadInstantTeleports(filepath.Join(xmlDir, "instantTeleports.xml"))
	if err != nil {
		return nil, err
	}
	var problems []sharedxml.Problem
	report := sharedxml.OnProblem(func(p sharedxml.Problem) { problems = append(problems, p) })
	// The loaders of NPC templates and buylists check what they name against
	// the server's item and skill tables, so those are read first. Neither
	// is kept: the views below are what bots read.
	items, itemTemplates, err := loadItems(filepath.Join(xmlDir, "items"), report)
	if err != nil {
		return nil, err
	}
	skills, skillTable, err := loadSkills(filepath.Join(xmlDir, "skills"), report)
	if err != nil {
		return nil, err
	}
	buyLists, err := LoadBuyLists(filepath.Join(xmlDir, "buyLists.xml"), itemTemplates, report)
	if err != nil {
		return nil, err
	}
	npcs, err := LoadNPCs(filepath.Join(xmlDir, "npcs"), itemTemplates, skillTable, report)
	if err != nil {
		return nil, err
	}
	armNPCs(npcs, items.Items)
	spawns, err := LoadSpawnlist(filepath.Join(xmlDir, "spawnlist"), report)
	if err != nil {
		return nil, err
	}
	recipes, err := LoadRecipes(filepath.Join(xmlDir, "recipes.xml"), report)
	if err != nil {
		return nil, err
	}
	armorSets, err := LoadArmorSets(filepath.Join(xmlDir, "armorSets.xml"), report)
	if err != nil {
		return nil, err
	}
	hennas, err := LoadHennas(filepath.Join(xmlDir, "hennas.xml"), report)
	if err != nil {
		return nil, err
	}
	healSps, err := sharedxml.LoadHealSps(filepath.Join(xmlDir, "healSps.xml"), report)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	water, err := LoadWaterZones(filepath.Join(xmlDir, "zones", "WaterZone.xml"))
	if err != nil {
		return nil, err
	}
	zones, err := LoadZones(filepath.Join(xmlDir, "zones"))
	if err != nil {
		return nil, err
	}
	classes, err := LoadClasses(filepath.Join(xmlDir, "classes"), report)
	if err != nil {
		return nil, err
	}
	multisells, err := LoadMultisells(filepath.Join(xmlDir, "multisell"), report)
	if err != nil {
		return nil, err
	}
	restarts, restartAreas, err := LoadRestartPoints(filepath.Join(xmlDir, "restartPointAreas.xml"))
	if err != nil {
		return nil, err
	}
	return &Datapack{
		NPCs: npcs, Spawnlist: spawns, Teleports: teleports, InstantTeleports: instant, BuyLists: buyLists,
		Items: items.Items, EtcItems: items.Etc, Prices: items.Prices, Names: items.Names, Infos: items.Infos, Stackable: items.Stackable, Herbs: items.Herbs, Grades: items.Grades,
		Skills: skills, Recipes: recipes, ArmorSets: armorSets, Hennas: hennas, HealSps: healSps, WaterZones: water, Zones: zones,
		Classes: classes, Multisells: multisells, RestartPoints: restarts, RestartAreas: restartAreas,
		Problems: problems,
		HTMLDir:  filepath.Join(xmlDir, "..", "html"),
	}, nil
}

// xmlFiles lists the *.xml files directly under dir in file name order, the
// order the server loads them in. An empty directory is an error, as on the
// server.
func xmlFiles(dir, kind string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil {
		return nil, fmt.Errorf("datapack: list %s files in %s: %w", kind, dir, err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("datapack: no %s files in %s", kind, dir)
	}
	slices.Sort(paths)
	return paths, nil
}

// narrower narrows the ints of a shared model to the int32 of a view. The
// first value an int32 would wrap is in err.
type narrower struct{ err error }

func (n *narrower) int32(field string, v int) int32 {
	if n.err == nil && (v < math.MinInt32 || v > math.MaxInt32) {
		n.err = fmt.Errorf("%s %d is past int32", field, v)
	}
	return int32(v)
}

// decodeFile unmarshals the XML file at path into v.
func decodeFile(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("datapack: %w", err)
	}
	if err := xml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("datapack: decode %s: %w", path, err)
	}
	return nil
}
