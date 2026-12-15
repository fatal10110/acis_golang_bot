// Package datapack reads the parts of the server's XML datapack the bots plan
// with: NPC templates (npcs/*.xml), spawn territories and makers
// (spawnlist/*.xml), gatekeeper destinations (teleports.xml), merchant
// buylists (buyLists.xml), weapon, armor and etc item templates
// (items/*.xml), skill templates (skills/*.xml), craft recipes
// (recipes.xml), armor sets (armorSets.xml), water zones
// (zones/WaterZone.xml), the arena, peace, town, Derby track, siege and
// no-restart zones (zones/*.xml), class templates (classes/*.xml), multisell lists
// (multisell/*.xml), restart points (restartPointAreas.xml) and the html
// pages (../html).
//
// Every file is read by the server's own loaders (its shared module,
// shared/data/xml); what bots derive from them is here.
//
// Load runs once per process. The returned Datapack is not changed after
// Load returns, so any number of goroutines may read it without locking. The
// one thing that fills later is HTML's page cache, which synchronizes itself
// (the shared data/xml.HTML: a sync.Map behind an atomic pointer).
package datapack

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"slices"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/model/zone"
)

// Datapack is the read-only world knowledge loaded from a datapack.
type Datapack struct {
	// NPCs maps an NPC template id to its template.
	NPCs map[int32]NPC
	// Spawnlist holds the spawn territories and makers.
	Spawnlist *Spawnlist
	// Teleports maps a gatekeeper's NPC template id to its destinations.
	Teleports travel.TeleportTable
	// InstantTeleports maps an NPC template id to the points it teleports
	// its talker to with no list page (instantTeleports.xml).
	InstantTeleports travel.InstantTable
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
	// Restarts are the restart points and restart areas in file order: inside
	// an area, the point is the area's for the race, not the map tile's. Nil
	// for a datapack not read by Load.
	Restarts *restart.Table
	// Problems is what the server's loaders did not take into their tables
	// without failing the load: a row left out, an element or attribute they
	// do not read, in the order reported. Problem.File names the table's
	// file. It covers every table of this Datapack, and an html page the
	// server cannot read. It also holds each skill level with a condition
	// that does not compile, which the server keeps and refuses to cast;
	// File is then the skills directory.
	Problems []sharedxml.Problem
	// HTML is the server's page cache over the datapack's html directory
	// (data/html, the sibling of the XML directory): each page is read on its
	// first Get, and PageBypasses reads its links. Nil, which holds no page,
	// for a datapack with no such directory or not read by Load. It is safe
	// for concurrent use.
	HTML *sharedxml.HTML
}

// Load reads the datapack whose XML directory is xmlDir (the server's
// aCis_datapack/data/xml): every npcs/*.xml, spawnlist/*.xml, items/*.xml
// and skills/*.xml file directly under it, its teleports.xml, its instantTeleports.xml, its
// buyLists.xml, its recipes.xml, its armorSets.xml, its hennas.xml, its
// healSps.xml, every zones/*.xml file, every classes/*.xml and
// multisell/*.xml file and its restartPointAreas.xml. It lists the html pages
// of <xmlDir>/../html, if the directory is there, as the server's loader
// does: a page missing there links nothing. xmlDir is configuration; the bot ships no datapack of its own.
//
// A name the loaders do not read does not fail Load: it is among Problems,
// and whoever starts on the datapack asks UnknownNames of them. When the load
// fails all the same, the error holds those names too.
func Load(xmlDir string) (_ *Datapack, err error) {
	var problems []sharedxml.Problem
	addProblem := func(p sharedxml.Problem) { problems = append(problems, p) }
	report := sharedxml.OnProblem(addProblem)
	// A loader that fails on a renamed attribute says only what it missed.
	defer func() {
		if err != nil {
			err = errors.Join(err, UnknownNames(problems))
		}
	}()
	teleports, err := LoadTeleports(filepath.Join(xmlDir, "teleports.xml"), report)
	if err != nil {
		return nil, err
	}
	instant, err := LoadInstantTeleports(filepath.Join(xmlDir, "instantTeleports.xml"), report)
	if err != nil {
		return nil, err
	}
	// The loaders of NPC templates and buylists check what they name against
	// the server's item and skill tables, so those are read first. Neither
	// is kept: the views below are what bots read.
	items, itemTemplates, err := loadItems(filepath.Join(xmlDir, "items"), report)
	if err != nil {
		return nil, err
	}
	skillsDir := filepath.Join(xmlDir, "skills")
	skills, skillTable, err := loadSkills(skillsDir, report)
	if err != nil {
		return nil, err
	}
	leaveOutUncompiled(skills, skillTable, skillsDir, addProblem)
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
	// One read of the zone files gives both views; only they are kept.
	zoneIndex, err := loadZoneIndex(filepath.Join(xmlDir, "zones"), append([]zone.Type{waterFile}, combatFiles...), report)
	if err != nil {
		return nil, err
	}
	water, err := waterZones(zoneIndex)
	if err != nil {
		return nil, err
	}
	zones, err := pvpZones(zoneIndex)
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
	restarts, err := sharedxml.LoadRestartPoints(filepath.Join(xmlDir, "restartPointAreas.xml"), report)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	htmlDir := filepath.Join(xmlDir, "..", "html")
	html, undecodable, err := sharedxml.LoadHTML(htmlDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	for _, page := range undecodable {
		problems = append(problems, sharedxml.Problem{Kind: sharedxml.RejectedRow, File: filepath.Join(htmlDir, page), Element: "html", Err: errors.New("not valid UTF-8")})
	}
	return &Datapack{
		NPCs: npcs, Spawnlist: spawns, Teleports: teleports, InstantTeleports: instant, BuyLists: buyLists,
		Items: items.Items, EtcItems: items.Etc, Prices: items.Prices, Names: items.Names, Infos: items.Infos, Stackable: items.Stackable, Herbs: items.Herbs, Grades: items.Grades,
		Skills: skills, Recipes: recipes, ArmorSets: armorSets, Hennas: hennas, HealSps: healSps, WaterZones: water, Zones: zones,
		Classes: classes, Multisells: multisells, Restarts: restarts,
		Problems: problems,
		HTML:     html,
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
