package botclient

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// adenaID is the adena item template (the price item of a gatekeeper's
// adena-priced destinations).
const adenaID int32 = 57

// npcTypeGatekeeper is the NPC template type of a gatekeeper (npcs/*.xml),
// npcTypeDungeonGatekeeper the one of a Seven Signs dungeon gatekeeper.
const (
	npcTypeGatekeeper        = "Gatekeeper"
	npcTypeDungeonGatekeeper = "DungeonGatekeeper"
)

// TravelMap is what the datapack says about getting around: where the
// gatekeepers stand and where they take a bot for how much adena, and where
// the NPCs with a fixed spawn stand, and what the merchants sell. It is read-only after NewTravelMap, so
// every bot of a process shares one.
type TravelMap struct {
	gatekeepers []Gatekeeper
	// dungeonGates are the Seven Signs dungeon gatekeepers (indexDungeonGates),
	// the trip search's gatekeepers after gatekeepers (TravelMap.gate): only
	// a member takes one (Brain.gateOpen).
	dungeonGates []Gatekeeper
	// spawns are the fixed spawn points of each NPC template.
	spawns map[int32][]Point
	// shops are the buylists of each merchant NPC template a bot can open
	// (servedShops), and cheapest the lowest base price of each item they
	// sell. noSell are the merchants among them whose page buys nothing.
	shops    map[int32][]shopList
	cheapest map[int32]int32
	noSell   map[int32]bool
	// gear are the weapon and armor templates bots may wear, and shopGear
	// the ones spawned merchants sell, in any town, by slot then price
	// (gearCandidates ranks them by score).
	gear     map[int32]GearItem
	shopGear []int32
	// equipment are the weapon and armor templates that sell for a price,
	// whatever their kind (indexEquipment): gear and the rest, a magic book
	// or a fishing rod.
	equipment map[int32]bool
	// sets are the armor sets of gear pieces, by chest (indexSets), and
	// setPieces every template one of them names.
	sets      map[int32]armorSet
	setPieces map[int32]bool
	// arrows maps each bow template to the arrow template it shoots
	// (indexArrows).
	arrows map[int32]int32
	// prices are the reference prices of the item templates a store can
	// list (datapack.Datapack.Prices): the price a store's manage list shows, which
	// prices the loot a bot sells by trade (Brain.tradePrice).
	prices map[int32]int32
	// supply is the supply of every template in prices (indexSupply): its
	// supply ceiling and marks, what a valuable's score reads
	// (TravelMap.valueScore).
	supply map[int32]itemSupply
	// restarts are the datapack's restart points and areas: where a Scroll of
	// Escape lands (Brain.escapeTown) and the restart region of a position
	// (restartRegion).
	restarts restart.Table
	// potions are the datapack's healing potions, best first
	// (indexPotions): what WithItemIndex puts in a persona.
	potions []int32
	// heals are what each of them restores (indexPotionHeals): what the
	// bot weighs a pack with (Brain.packFight).
	heals map[int32]PotionHeal
	// buffPotions are the datapack's buff potions (indexBuffPotions), and
	// stacks the stack effect of every skill level that shares a stack type
	// with one of them, by skill id then level: what stackOf reads the
	// bot's effects with.
	buffPotions map[int32]BuffPotion
	stacks      map[int32]map[int32]StackEffect
	// castRanges are the cast ranges of every skill level
	// (datapack.Skill.CastRange): what the fight sizes a cast's stand
	// point with (Brain.castReach).
	castRanges map[datapack.SkillRef]int32
	// skillStacks are the stack effect of every skill level with one
	// (indexSkillStacks), by skill id then level: what the stack rule weighs
	// a buff against the effects on its target with (Brain.stackAllows).
	skillStacks map[int32]map[int32]StackEffect
	// maxCharges are the maxCharges of every charging skill level
	// (indexMaxCharges): what a ChargeToMax step stops at
	// (Brain.stepState).
	maxCharges map[datapack.SkillRef]int
	// reagents are the item every level of a skill consuming one costs a
	// cast (indexReagents), by skill id then level: what the reagent gate
	// and restock read (Brain.affords, Brain.reagentWants).
	reagents map[int32]map[int32]Reagent
	// trainers are the trainers of each class (indexTrainers): what the
	// build learns at (Brain.build).
	trainers map[int32][]int32
	// shots are the datapack's player shots (indexShots), weapons what
	// each weapon template charges (indexWeapons), and spawnedSold the
	// items spawned merchants sell (spawnedSold).
	shots       map[int32]ShotItem
	weapons     map[int32]weapon
	spawnedSold map[int32]bool
	// unwielded are the weapons a player cannot get, which the reference
	// gear leaves out (indexUnwielded).
	unwielded map[int32]bool
	// unworn are the armor and jewelry a player cannot get, which the
	// reference gear leaves out too (indexUnworn).
	unworn map[int32]bool
	// keepers are the warehouse keeper templates with a fixed spawn whose
	// pages link a warehouse (warehouseKeepers).
	keepers map[int32]bool
	// bosses are the raid and grand boss templates, whose drops the server
	// locks for lootRaidGrace.
	bosses map[int32]bool
	// weights are the weights of the item templates that weigh anything:
	// the supplies' (SupplyPolicy.BuyLoad) and the junk's a town visit
	// sheds (SupplyPolicy.ShedMin).
	weights map[int32]int32
	// herbs are the herb templates (datapack.Datapack.Herbs): a herb
	// picked up takes no inventory slot (Brain.slotsNeeded).
	herbs map[int32]bool
	// recipes are the craft recipes by id (datapack.Datapack.Recipes), and
	// craftItems every template one of them uses or makes, its scroll
	// included: what the crafter plans with and deposits (Persona.Crafter).
	recipes    map[int32]datapack.Recipe
	craftItems map[int32]bool
	// crystals are the gear templates the server crystallizes, with what
	// a +0 one gives (indexCrystals): what the crafter weighs to
	// crystallize.
	crystals map[int32]crystalYield
	// grades are the crystal grades of every item template whose
	// crystal_type is D or up, whatever its type (datapack.Datapack.Grades):
	// a recipe product's grade, where crystals is only the crystallizable
	// gear's.
	grades map[int32]int
	// hennas are the dye symbols by id (datapack.Datapack.Hennas): what
	// the dye errand checks prices, dyes and class lists with; dyes are the
	// dye templates they draw with (setHennas).
	hennas map[int32]datapack.Henna
	dyes   map[int32]bool
	// zones are the zones that decide where a character may fight
	// (datapack.Datapack.Zones): the PvP world model's arenas.
	zones datapack.Zones
	// guards are the fixed spawns of the NPCs of template type Guard: what
	// a karma bot keeps karmaClear from (docs/pvp/karma.md).
	guards []Point
	// classes are the class templates (datapack.Datapack.Classes), skills
	// every skill level (datapack.Datapack.Skills), setSkills the skills
	// armor sets grant and refMobs the reference monster of each level
	// (indexRefMobs): what the gear and dye errands value gear with through
	// the character model (gearModel).
	classes   map[int32]datapack.Class
	skills    map[datapack.SkillRef]datapack.Skill
	setSkills map[int32]bool
	refMobs   map[int]charmodel.Profile
	// healSps are the spiritshot heal corrections
	// (datapack.Datapack.HealSps): what a support's charged HEAL adds in the
	// gear model (gearRole).
	healSps *modelskill.HealSpsTable
	// corpseTimes are the corpse times of the NPC templates whose
	// corpseTime is not the default (indexCorpseTimes): the sweep window
	// (corpseTime).
	corpseTimes map[int32]time.Duration
	// aggro are the aggro ranges of the aggressive NPC templates
	// (indexAggro): what a duel keeps clear of (clearOfMonsters).
	aggro map[int32]int
	// npcLevels are the levels of the NPC templates (indexNPCLevels): the
	// death record's killer level off the spot (levelOf).
	npcLevels map[int32]int
	// undead are the undead NPC templates (indexUndead): the targets of a
	// Step.Undead step and the spots an undead hunter prefers (undeadOf).
	undead map[int32]bool
	// monsters are the NPC templates' final stats (indexMonsters): the max
	// HP and M.Def the finisher kills by (finisherCast).
	monsters map[int32]charmodel.Profile
	// servitors are the NPC templates of type Servitor (indexServitors): the
	// stats the model counts a servitor with (servitorModel).
	servitors map[int32]datapack.NPC
	// killValues are the adena a kill of each NPC template that drops
	// anything is worth (indexKillValues): what the earning mode ranks
	// spots by (earnRate, #527).
	killValues map[int32]float64
	// spoilValues are the adena a spoiled kill of each NPC template adds by
	// its SPOIL categories (indexSpoilValues): what a spoiler's spot value
	// weighs on top of killValues (huntValues, spotWorth, #980).
	spoilValues map[int32]float64
	// drops are the items of each NPC template's DROP categories with their
	// expected count a kill (indexDrops): what the hunt values a spot's
	// wanted drops by (huntValues, #788).
	drops map[int32][]ItemDrop
	// scrollSources are the monsters each recipe scroll drops or is spoiled
	// from (indexScrollSources): the workshop inspect's (#901).
	scrollSources map[int32][]ScrollSource
	// ratedVals are killValues and spoilValues at the server's drop rates, made
	// when the new brain asks (RatedKillValues, #1549).
	ratedVals *ratedValues
	// products maps the lower-case name of each recipe product to its
	// template (indexProductNames): what a craft order names. itemNames
	// maps each such product and every priced template to its name: the
	// craft order's and the valuables' labels.
	products  map[string]int32
	itemNames map[int32]string
	// stackable are the priced templates that stack: the private warehouse
	// stores one row of each, not one per unit (valuables.rows).
	stackable map[int32]bool
	// shadows are the shadow item templates (a mana Duration): never
	// valuable, sold, crystallized or saved for; shadowWeapons are the
	// weapons among them a class wields, the rental's (shadow.go).
	shadows       map[int32]bool
	shadowWeapons map[int32]GearItem
	// multisells are the rows of the multisell lists a spawned NPC's
	// dialog opens, by product template (indexMultisells): the gear
	// multisell sources (docs/multisell.md).
	multisells map[int32][]MultisellSource
	// dualGear are the dual swords list 1001 makes, and luxuryGear the
	// pieces the luxury lists make (indexExchangeGear).
	dualGear, luxuryGear []int32
}

// Gatekeeper is one spawned Gatekeeper and its adena-priced standard
// destinations, or a Seven Signs dungeon Gatekeeper and its one
// destination.
type Gatekeeper struct {
	npcID int32
	at    Point
	dests []Destination
	// seal is the seal governing a dungeon gatekeeper's way in (Avarice a
	// necropolis, Gnosis a catacomb); 0 for a way out and for a standard
	// gatekeeper.
	seal Seal
}

// Destination is a standard Destination of a gatekeeper's list.
type Destination struct {
	// index is its position in the NPC's whole list, other kinds counted:
	// the list page links it as "teleport <index>" (gatekeeper.Window).
	index int
	at    Point
	// price is its base price in adena: the server only ever lowers it
	// (weekend core time) or waives it (free teleports).
	price int32
	// cmd, set for a dungeon gatekeeper's destination, is the command
	// prefix of the link on its first page that teleports the bot there
	// (folk_dungeon.go: necro, cata, exit); the link is read from the page.
	cmd string
}

// NewTravelMap builds the travel map of dp: every gatekeeper template with
// a fixed spawn outside an event, with its standard adena-priced
// destinations (the ones its list page shows), and the fixed spawn points
// of every NPC template, the merchants' buylists, the gear bots wear and
// its armor sets, the arrows each bow shoots, the items' reference prices, the healing
// and buff potions and shots, the skills' cast ranges and reagents, the items' weights, the aggressive NPCs' aggro
// ranges, the warehouse keepers, the craft recipes, the crystals gear
// breaks into and the dye symbols, and the supply of every priced template,
// computed with supply, the restart regions, and the priced templates'
// names and stackability and the shadow items the valuables read, and the
// multisell rows a spawned NPC's dialog opens, read from the html pages
// of dp.HTML.
func NewTravelMap(dp *datapack.Datapack, supply SupplyConfig) *TravelMap {
	m := &TravelMap{spawns: make(map[int32][]Point), ratedVals: new(ratedValues)}
	lists, noSell := servedShops(dp)
	m.shops, m.cheapest = indexShops(lists)
	m.noSell = noSell
	m.gear, m.shopGear = indexGear(dp.Items, m.cheapest)
	m.equipment = indexEquipment(dp.Items)
	m.sets, m.setPieces = indexSets(dp.ArmorSets, m.gear)
	m.arrows = indexArrows(dp.Items)
	m.prices = dp.Prices
	m.potions = indexPotions(dp.EtcItems, dp.Skills)
	m.heals = indexPotionHeals(dp.EtcItems, dp.Skills)
	m.buffPotions, m.stacks = indexBuffPotions(dp.EtcItems, dp.Skills)
	m.castRanges = indexCastRanges(dp.Skills)
	m.skillStacks = indexSkillStacks(dp.Skills)
	m.maxCharges = indexMaxCharges(dp.Skills)
	m.reagents = indexReagents(dp.Skills)
	m.trainers = indexTrainers(dp.NPCs)
	m.shots = indexShots(dp.EtcItems)
	m.weapons = indexWeapons(dp.Items)
	m.weights = indexWeights(dp.Infos, dp.Items, dp.EtcItems)
	m.herbs = dp.Herbs
	m.recipes, m.craftItems = dp.Recipes, indexCraftItems(dp.Recipes)
	m.crystals = indexCrystals(dp.Items)
	m.grades = dp.Grades
	m.setHennas(dp.Hennas)
	m.classes, m.skills, m.healSps = dp.Classes, dp.Skills, dp.HealSps
	m.zones = dp.Zones
	m.setSkills = indexSetSkills(dp.ArmorSets)
	m.refMobs = indexRefMobs(dp.NPCs)
	m.corpseTimes = indexCorpseTimes(dp.NPCs)
	m.aggro = indexAggro(dp.NPCs)
	m.npcLevels = indexNPCLevels(dp.NPCs)
	m.undead = indexUndead(dp.NPCs)
	m.monsters = indexMonsters(dp.NPCs)
	m.servitors = indexServitors(dp.NPCs)
	m.killValues = indexKillValues(dp.NPCs, dp.Prices)
	m.spoilValues = indexSpoilValues(dp.NPCs, dp.Prices)
	m.drops = indexDrops(dp.NPCs)
	m.scrollSources = indexScrollSources(dp.NPCs, dp.Recipes)
	m.products, m.itemNames = indexProductNames(dp.Recipes, dp.Items, dp.EtcItems)
	for id, name := range dp.Names {
		if _, ok := m.itemNames[id]; !ok {
			m.itemNames[id] = name
		}
	}
	m.stackable, m.shadows, m.shadowWeapons = dp.Stackable, indexShadows(dp.Items), indexShadowWeapons(dp.Items)
	for _, mk := range dp.Spawnlist.Makers {
		if mk.Event != "" {
			continue
		}
		for _, sp := range mk.Spawns {
			if len(sp.Positions) != 1 {
				continue
			}
			p := sp.Positions[0]
			m.spawns[sp.NPCID] = append(m.spawns[sp.NPCID], Point{X: p.X, Y: p.Y, Z: p.Z})
		}
	}
	m.spawnedSold = spawnedSold(m.shops, m.spawns)
	// The gear plan ranks what a spawned merchant sells, in any town
	// (#880): a list no spawned merchant opens sells nothing.
	m.shopGear = slices.DeleteFunc(m.shopGear, func(id int32) bool { return !m.spawnedSold[id] })
	m.multisells = indexMultisells(dp, m.spawns)
	m.unwielded = indexUnwielded(m.gear, m.spawnedSold, dp.Multisells, m.craftItems)
	m.dualGear = indexExchangeGear(m.multisells, m.gear, dualList)
	m.luxuryGear = indexExchangeGear(m.multisells, m.gear, luxuryLists...)
	m.supply = indexSupply(dp, m.spawns, supply)
	if dp.Restarts != nil {
		m.restarts = *dp.Restarts
	}
	m.bosses = make(map[int32]bool)
	for id, n := range dp.NPCs {
		if n.Type == npcTypeRaidBoss || n.Type == npcTypeGrandBoss {
			m.bosses[id] = true
		}
	}
	m.unworn = indexUnworn(m.gear, m.spawnedSold, dp.Multisells, m.craftItems, dp.NPCs, m.bosses)
	m.keepers = warehouseKeepers(dp, m.spawns)
	guardIDs := make([]int32, 0)
	for id := range m.spawns {
		if dp.NPCs[id].Type == npcTypeGuard {
			guardIDs = append(guardIDs, id)
		}
	}
	slices.Sort(guardIDs)
	for _, id := range guardIDs {
		m.guards = append(m.guards, m.spawns[id]...)
	}
	ids := make([]int32, 0, len(dp.Teleports))
	for id := range dp.Teleports {
		ids = append(ids, int32(id))
	}
	slices.Sort(ids)
	for _, id := range ids {
		if dp.NPCs[id].Type != npcTypeGatekeeper {
			continue
		}
		var dests []Destination
		for i, t := range dp.Teleports[int(id)] {
			if t.Kind != travel.KindStandard || t.PriceID != int(adenaID) {
				continue
			}
			dests = append(dests, Destination{index: i, at: locationPoint(t.Location), price: int32(t.PriceCount)})
		}
		if len(dests) == 0 {
			continue
		}
		for _, at := range m.spawns[id] {
			m.gatekeepers = append(m.gatekeepers, Gatekeeper{npcID: id, at: at, dests: dests})
		}
	}
	m.dungeonGates = indexDungeonGates(dp, m.spawns)
	return m
}

// indexDungeonGates are the Seven Signs dungeon gatekeepers of dp with a
// fixed spawn, each with its one destination, its first instant teleport
// (server dungeon_gatekeeper.go dungeonGate, gatekeeper.Instant(npc, 0)),
// free. The template alias names the side: enter_necropolis<n> asks in
// past the Seal of Avarice (the necro link), enter_catacomb<n> past the
// Seal of Gnosis (cata), exit_* out (exit); the boss rooms' gatekeepers are
// left out.
func indexDungeonGates(dp *datapack.Datapack, spawns map[int32][]Point) []Gatekeeper {
	ids := make([]int32, 0)
	for id, n := range dp.NPCs {
		if n.Type == npcTypeDungeonGatekeeper {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var out []Gatekeeper
	for _, id := range ids {
		alias := dp.NPCs[id].Alias
		var seal Seal
		var cmd string
		switch {
		case strings.Contains(alias, "boss"):
			continue
		case strings.HasPrefix(alias, "enter_necropolis"):
			seal, cmd = SealAvarice, "necro"
		case strings.HasPrefix(alias, "enter_catacomb"):
			seal, cmd = SealGnosis, "cata"
		case strings.HasPrefix(alias, "exit_"):
			cmd = "exit"
		default:
			continue
		}
		tps := dp.InstantTeleports[int(id)]
		if len(tps) == 0 {
			continue
		}
		d := Destination{at: locationPoint(tps[0]), cmd: cmd}
		for _, at := range spawns[id] {
			out = append(out, Gatekeeper{npcID: id, at: at, dests: []Destination{d}, seal: seal})
		}
	}
	return out
}

// Gate is gatekeeper gi of the trip search: a standard one below
// len(gatekeepers), a dungeon gatekeeper past them.
func (m *TravelMap) Gate(gi int) *Gatekeeper {
	if gi < len(m.gatekeepers) {
		return &m.gatekeepers[gi]
	}
	return &m.dungeonGates[gi-len(m.gatekeepers)]
}

// gateOpen reports whether the bot's trip search takes gatekeeper gi at
// now: every standard one; a dungeon gatekeeper only in Seven Signs member
// mode, its way out always, its way in while the membership opens its seal
// (signsEnters).
func (b *Brain) gateOpen(gi int, now time.Time) bool {
	m := b.cfg.Travel
	if gi < len(m.gatekeepers) {
		return true
	}
	g := m.Gate(gi)
	return b.signsMode() && (g.seal == 0 || b.signsEnters(g.seal, now))
}

// Gatekeepers is the number of spawned gatekeepers on the map.
func (m *TravelMap) Gatekeepers() int { return len(m.gatekeepers) }

// TravelPolicy is how a bot with a spot registry and a travel map
// (BrainConfig.Spots and Travel) travels by gatekeeper when no spot that
// fits its level is in walking reach (rule "travel"). Every value is a
// configurable default (D6).
type TravelPolicy struct {
	// MaxPrice is the most adena one trip may cost; 0 never travels.
	MaxPrice int32
	// Gap is the least time from the end of one trip to the start of the
	// next.
	Gap time.Duration
	// SecondPrice is the adena one second of walking is worth when a trip
	// weighs its walks against its teleports (planTrip).
	SecondPrice int32
}

// defaultTravelPolicy travels for up to the price of a trip between two
// villages, a minute of walking worth 600 adena.
func defaultTravelPolicy() TravelPolicy {
	return TravelPolicy{MaxPrice: 50000, Gap: 5 * time.Minute, SecondPrice: 10}
}

// tripDepartTimeout is how long the teleport link waits for the bot's own
// TeleportToLocation. The server refuses a trip in silence but for a
// system message (adena short, a besieged castle).
const tripDepartTimeout = 10 * time.Second

// tripNoLinkShunFor is how long a gatekeeper whose page has neither the
// teleport list link nor the destination's link is left alone. Its page
// does not change while the bot plays on: the scripted gatekeepers 31376
// Kurfa and 31383 Teranu answer a bot outside the Ketra or Varka alliance
// with their "-no" page (server script ketraorcsupport.go and
// varkasilenossupport.go onFirstTalk), so a short shun would walk the bot
// back to them over and over.
const tripNoLinkShunFor = 24 * time.Hour

// tripStep is where a trip stands once the gatekeeper's page is open.
type tripStep uint8

const (
	// tripTalk walks to the gatekeeper and talks to it until a page opens.
	tripTalk tripStep = iota
	// tripList sends the page's teleport list link.
	tripList
	// tripGo sends the destination's link of the list.
	tripGo
	// tripGone waits for the teleport the destination's link asked.
	tripGone
)

// travelTrip is the bot's trip by gatekeeper to a spot that fits its level
// (rule "travel"). It is owned by the brain goroutine.
type travelTrip struct {
	v    npcVisit
	step tripStep
	// gk is the gatekeeper's index in the travel map and dest the
	// destination the trip heads for.
	gk   int
	dest Destination
	// link is the dungeon gatekeeper's link read from its page
	// (destination.cmd), empty for a standard gatekeeper's trip.
	link string
	// endedAt is when the last trip ended, zero before one.
	endedAt time.Time
	// onward is how many teleports the planned path takes after this
	// trip's: on landing the next plan, which may take at most that many,
	// is due at once rather than after TravelPolicy.Gap (planTrip).
	onward int
	// shunned are the gatekeepers that took the bot nowhere, by index in
	// the travel map, until a time.
	shunned holds[int]
	// hopAt is when the next town hop is due (planHop), zero before the
	// idle spell to it started.
	hopAt time.Time
	// follow marks a member's trip on its leader's gatekeeper teleport
	// (partyTripEvent), or on a player leader to its town
	// (tripToLeaderTown): refused, it cannot follow (cannotFollowTrip).
	follow bool
	// leaderTownAt holds the next plan of a trip to a player leader's town
	// after one found none (tripToLeaderTown, townTripRetry).
	leaderTownAt time.Time
	// gatherSince is when the leader, its destination's link ready, began
	// to hold it for a bot member behind (the gather gate), zero while none
	// is; regroupUntil is when its hold at the landing for its bot members
	// ends (regrouping), zero for none.
	gatherSince, regroupUntil time.Time
	// price is the planned path's fees, all its teleports' (planPath), 0
	// for a trip planned otherwise, and goal where the path ends: the spot
	// it heads for, or the town. fareAt is when the leader called its
	// carried members' fares for the trip (fareHold, #970), zero before,
	// fares how many it called, farePaid how many it saw paid, and fareIdle
	// when it last saw a giver hold one unsettled or one paid (the call,
	// before any); unpaidUntil is when a leader whose fare call failed may
	// plan a trip again (claimSpot).
	price                         int64
	goal                          Point
	fares, farePaid               int
	fareAt, fareIdle, unpaidUntil time.Time
}

// end ends the trip at now; a positive shunFor leaves its gatekeeper alone
// for that long.
func (tr *travelTrip) end(now time.Time, shunFor time.Duration) {
	if shunFor > 0 {
		tr.shunned.set(tr.gk, now.Add(shunFor))
	}
	tr.v, tr.step, tr.dest, tr.link, tr.endedAt, tr.onward = npcVisit{}, tripTalk, Destination{}, "", now, 0
	tr.follow, tr.gatherSince, tr.price, tr.goal = false, time.Time{}, 0, Point{}
	tr.fareAt, tr.fareIdle, tr.fares, tr.farePaid = time.Time{}, time.Time{}, 0, 0
}

// sent records a packet of the trip that went out at now.
func (tr *travelTrip) sent(a Action, now time.Time) {
	if !tr.v.active() {
		return
	}
	tr.v.sent(a, now)
	if a.kind == ActBypass && a.object == tr.v.obj && tr.step == tripGo {
		tr.step, tr.v.waitUntil = tripGone, now.Add(tripDepartTimeout)
	}
}

// teleportListBypass is the gatekeeper page's link to its teleport list
// (folk_bypass.go BypassTeleportList).
func teleportListBypass(obj int32) string {
	return npcBypass(obj, "teleport_request")
}

// teleportBypass is the list page's link to destination index
// (gatekeeper.Window: npc_<object id>_teleport <index>).
func teleportBypass(obj int32, index int) string {
	return npcBypass(obj, "teleport "+strconv.Itoa(index))
}

// ruleTravel is a rule 9 errand ahead of the spot rule: on a trip the spot
// rule planned (planTrip), or a town hop it plans itself when one is due
// (planHop), the bot walks to the gatekeeper, talks to it,
// opens its teleport list and sends the destination's link; its own
// teleport ends the trip (the brain sends Appearing) and the spot rule
// picks again where it lands. A gatekeeper that takes it nowhere is
// shunned, and so is one no route reaches. A leader with bot members
// holds the destination's link for them (gatherHold) and, landed, holds
// for them there before it hunts (regrouping); a member on its leader's
// trip the server refuses leaves the party (leaveParty). Bypasses
// pass the bypass gate (gateBypass); legs and clicks the frame pacer, a
// trip spending at most visitClicks clicks.
func (b *Brain) ruleTravel(now time.Time) (Action, bool) {
	tr := &b.trip
	v := &tr.v
	if b.world.Self.InCombat {
		return Action{}, false
	}
	if !v.active() {
		// Regrouping, the leader plans no hop and the spot rule no trip; a
		// trip another rule planned (supply, arena) goes on.
		if b.regrouping(now) {
			return Action{}, true
		}
		if !b.planHop(now) {
			return Action{}, false
		}
	}
	if tr.step == tripGone {
		if now.Before(v.waitUntil) {
			return Action{}, true
		}
		// No teleport: the server refused the trip (adena short, a
		// besieged castle, a dungeon gatekeeper's verdict).
		if g := b.cfg.Travel.Gate(tr.gk); g.seal != 0 {
			b.signsRefused(g.seal, now)
		}
		follow := tr.follow
		b.giveUp(errandTrip, stepRequest, reasonUnanswered, now)
		tr.end(now, visitShunFor)
		// A trip to a player leader's town (tripToLeaderTown) followed
		// no teleport of the leader's: refused, it is only shunned.
		if follow && (b.inBotParty() || b.lead.teleported) {
			b.cannotFollowTrip("its leader's gatekeeper trip refused", tr.dest.price)
		}
		return Action{}, false
	}
	if tr.step != tripTalk {
		if !v.waitUntil.IsZero() && now.Before(v.waitUntil) {
			return Action{}, true
		}
		cmd := teleportListBypass(v.obj)
		switch {
		case tr.step == tripGo && tr.dest.cmd != "":
			cmd = tr.link
		case tr.step == tripGo:
			cmd = teleportBypass(v.obj, tr.dest.index)
		}
		if v.waitUntil.IsZero() && b.world.Dialog.Has(cmd) {
			if tr.step == tripGo && b.leadsBotMembers() && b.gatherHold(&tr.gatherSince, now) {
				return Action{}, true
			}
			return bypassTo(v.obj, cmd), true
		}
		// Unanswered, or another page replaced the gatekeeper's: the server
		// would refuse the link, so talk again.
		tr.step, v.waitUntil = tripTalk, time.Time{}
	}
	// A leader carrying a stranded member waits for its fare before it
	// walks to the gatekeeper (#970); a call that failed ended the trip.
	if b.fareHold(now) {
		return Action{}, true
	}
	if !v.active() {
		return Action{}, false
	}
	a, ok := b.approach(v, now)
	if !ok {
		b.giveUp(errandTrip, stepTalk, v.why, now)
		tr.end(now, visitShunFor)
		return Action{}, false
	}
	return a, true
}

// tripPage moves the trip on with the gatekeeper's page: its destination's
// link, else its list link; a page with neither ends the trip and shuns the
// gatekeeper for tripNoLinkShunFor.
func (b *Brain) tripPage(ev NpcHtmlMessage, now time.Time) {
	tr := &b.trip
	if !tr.v.active() || tr.step == tripGone || !tr.v.page(ev) {
		return
	}
	switch obj := tr.v.obj; {
	case tr.dest.cmd != "":
		// A dungeon gatekeeper: its first page links the teleport itself.
		i := slices.IndexFunc(b.world.Dialog.Links, func(l string) bool { return strings.HasPrefix(l, npcBypass(obj, tr.dest.cmd)) })
		if i < 0 {
			b.giveUp(errandTrip, stepPage, reasonNoLink, now)
			tr.end(now, tripNoLinkShunFor)
			return
		}
		tr.link, tr.step = b.world.Dialog.Links[i], tripGo
	case b.world.Dialog.Has(teleportBypass(obj, tr.dest.index)):
		tr.step = tripGo
	case b.world.Dialog.Has(teleportListBypass(obj)):
		tr.step = tripList
	default:
		b.giveUp(errandTrip, stepPage, reasonNoLink, now)
		tr.end(now, tripNoLinkShunFor)
	}
}

// tripTeleported ends the trip on the bot's own loading-screen teleport:
// its arrival, or a teleport of another cause that left the gatekeeper
// behind. The spot rule picks again at once, and plans the path's next
// teleport, if any, without waiting out the gap.
func (b *Brain) tripTeleported(now time.Time) {
	tr := &b.trip
	if !tr.v.active() {
		return
	}
	onward := tr.onward
	b.train.hop.teleported(tr.step == tripGone)
	tr.end(now, 0)
	tr.onward = onward
	b.spot.retryAt = time.Time{}
	if b.leadsBotMembers() {
		tr.regroupUntil = now.Add(b.persona.Lead.WithDefaults().GatherWait)
	}
}

// Trip search bounds (docs/navigation.md, "Cost bounds").
const (
	// tripExpand caps the nodes one trip search expands: running out of
	// it is no trip for now.
	tripExpand = 256
	// tripSpeed is the speed a trip's walks are timed at before UserInfo
	// reports the bot's.
	tripSpeed = 100
)

// tripKey names a node of the trip search: where the bot stands, a
// gatekeeper by its index in the travel map, a destination by its point
// (many gatekeepers share one), a spot by its index in the registry, a town
// by its index in the towns searched for (planTown).
type tripKey struct {
	kind tripKind
	i    int
	at   Point
}

type tripKind uint8

const (
	tripHere tripKind = iota
	tripGatekeeper
	tripDestination
	tripSpot
	tripTown
)

// tripLabel is the cheapest way the trip search found to a node so far.
type tripLabel struct {
	key   tripKey
	p     navPoint
	cost  float64
	price int32
	// hops counts the path's teleports.
	hops int
	// gk and dest are the path's first teleport, gk -1 before one.
	gk   int
	dest Destination
}

// planTrip plans a trip when the spot rule found no spot to claim in
// walking reach of here, where the bot stands: Dijkstra over here, the
// gatekeepers, their destinations and the spots that fit the bot's level
// and have room (docs/navigation.md, "Consumers"). A walk costs its
// abstract distance over the bot's speed, priced at TravelPolicy.SecondPrice
// a second, and only joins two points of one SCC (navDistance) whose
// straight line is within SpotPolicy.MaxTravel; a teleport costs its adena,
// the path's teleports together no more than the bot carries and the
// persona allows. The trip is the cheapest path's first teleport: once it
// lands the spot rule picks again, and plans the next teleport, if any,
// from there at once (travelTrip.onward), on a path of no more teleports
// than the rest of the last, so a chain of trips ends. Labels are kept per
// node while no other there is as cheap, as dear and as short in teleports,
// so the budget never prunes the only path within it.
//
// full lets a leader of bot members (spotWeight its party) with no spot
// of the band in reach to claim or farm beside fall back, when no path
// reaches a spot with room for its party under the cap (#860): to one its
// party fits within the spot's limit, as claimOverN takes it
// (SpotPolicy.Overflow), else to any, where it farms beside
// (SpotPolicy.Beside, farmBeside). Each is a search of its own after the
// last found nothing, so a spot with room under the cap comes first however
// dearer its path.
func (b *Brain) planTrip(here navPoint, now time.Time, full bool) {
	defer b.spot.closeFights(b.spot.openFights(now))
	r, p, w := b.cfg.Spots, &b.persona.Spots, b.spotWeight()
	lo, hi, _ := b.fitBand()
	band := func(i int) bool { return b.spotFitsBand(&r.spots[i], lo, hi, now) }
	tiers := []func(int) bool{func(i int) bool { return band(i) && r.HasRoomFor(i, w) }}
	if full && p.Overflow {
		tiers = append(tiers, func(i int) bool { return band(i) && r.WithinLimit(i, w) })
	}
	if full && p.Beside {
		tiers = append(tiers, band)
	}
	b.planPath(here, now, nil, 0, tiers...)
}

// starterTrip is planTrip for a pre-nuke mystic (starterMode, #915) that
// fits no spot by the model and has no starter spot in walking reach
// (claimStarter found none): its goal is a starter spot (starterFits) with
// room for it under the cap, else, with SpotPolicy.Overflow, within the
// spot's limit, so an orc mystic under 7 left in a town far from its
// village takes the gatekeeper back to one. It reports whether it planned
// a trip.
//
// onward is the trip's onward count before planTrip took it: a landing on
// the way plans the next teleport at once (travelTrip.onward).
func (b *Brain) starterTrip(here navPoint, now time.Time, onward int) bool {
	if !b.starterMode() {
		return false
	}
	defer b.spot.closeFights(b.spot.openFights(now))
	r := b.cfg.Spots
	b.trip.onward = onward
	starter := func(i int) bool { return b.starterFits(&r.spots[i], now) }
	tiers := []func(int) bool{func(i int) bool { return starter(i) && r.HasRoomFor(i, 1) }}
	if b.persona.Spots.Overflow {
		tiers = append(tiers, func(i int) bool { return starter(i) && r.WithinLimit(i, 1) })
	}
	return b.planPath(here, now, nil, 0, tiers...)
}

// How far under the bot's level a spot lies, level less its highest monster's,
// ranks the spots a bot with none of its level takes (LowerTier): by the
// outcome log of the solo stays at levels 56 to 68 in the home runs 091417a and
// a0f1252 (#1425), which grouped them by levels under the bot (a stay's own
// level is the bot's at its start, not the spot's MaxLevel, so the buckets are
// near, not exact): 11 to 20 levels under gave the best exp an hour at about 3
// deaths an hour (5.0M and 3.9M); 21 to 30 and beyond are safe (0.01 to 0.7
// deaths an hour) and pay 1.2M to 2.6M; 4 to 10 pay 1.4M to 2.3M at 8 to 9
// deaths an hour. So the first tier is lowerTierBest to lowerTierBestEnd levels
// under, then every spot further under, then the nearer ones lowerFits still
// passes.
const (
	lowerTierBest    = 11
	lowerTierBestEnd = 20
	// LowerTiers is how many tiers there are.
	LowerTiers = 3
)

// LowerTier is the tier of a spot whose highest monster is maxLevel for a bot of
// level, 0 the best: 11 to 20 levels under, then further under, then the
// nearer ones. claimLower (both brains) and the lower trip rank by it, so the
// bot that took the gatekeeper to a tier claims that tier where it lands and
// keeps to it (#1457).
func LowerTier(level, maxLevel int) int {
	switch under := level - maxLevel; {
	case under >= lowerTierBest && under <= lowerTierBestEnd:
		return 0
	case under > lowerTierBestEnd:
		return 1
	}
	return 2
}

// ClaimOverLower is ClaimOverN tier by tier (LowerTier) for a bot of level: the
// spot of order that the first tier with one within its limit holds, the order
// sorted by tier, as claimLower sorts it.
func (r *SpotRegistry) ClaimOverLower(order []int, level int) (int, bool) {
	for lo := 0; lo < len(order); {
		tier, hi := LowerTier(level, r.spots[order[lo]].MaxLevel), lo+1
		for hi < len(order) && LowerTier(level, r.spots[order[hi]].MaxLevel) == tier {
			hi++
		}
		if i, ok := r.ClaimOverN(order[lo:hi], 1); ok {
			return i, true
		}
		lo = hi
	}
	return 0, false
}

// lowerTrip is starterTrip for a solo bot that fits no spot of its level by
// the model, holds none that fits and has no spot under its level window
// (lowerFits) in walking reach (claimLower found none, #1425): the gatekeeper
// takes it to one, so a bot in Rune or Goddard whose own-level spots all fail
// the model does not stand idle till a party order. Its goal is a spot that
// passes lowerFits with room for it under the cap, else, with
// SpotPolicy.Overflow, within the spot's limit, as claimLower takes it: the
// spots 11 to 20 levels under the bot first (LowerTier), then those further
// under, then the nearer ones, each a search of its own, so the
// best tier comes first however dearer its path (planQuery, planPath: the fare
// within TravelPolicy.MaxPrice and the adena it carries, the gap since its last
// trip). It reports whether it planned a trip.
//
// onward is the trip's onward count before planTrip took it: a landing on the
// way plans the next teleport at once (travelTrip.onward). The landing is
// within reach of the spot, and claimLower ranks by the same tiers, so it claims
// the goal's tier there and keeps to it (#1457). No trip leads back: the way back
// to the own level (planTrip) asks for a spot that fits.
func (b *Brain) lowerTrip(here navPoint, now time.Time, onward int) bool {
	r, v := b.cfg.Spots, &b.spot
	defer v.closeFights(v.openFights(now))
	// A bot holding a spot that fits it, of its level or under its level window
	// (a fallback claimLower keeps), has one: lowerCands leaves out the spot it
	// holds.
	if v.held && (b.spotFits(&r.spots[v.idx], now) || b.lowerFits(&r.spots[v.idx], now)) || b.claimableLower(here, now) {
		return false
	}
	b.trip.onward = onward
	level := int(b.world.Self.Level)
	// The cheap checks go first: the model runs on a spot only of its tier.
	tier := func(want int, room func(int) bool) func(int) bool {
		return func(i int) bool {
			return LowerTier(level, r.spots[i].MaxLevel) == want && room(i) && b.lowerFits(&r.spots[i], now)
		}
	}
	var tiers []func(int) bool
	for want := range LowerTiers {
		tiers = append(tiers, tier(want, func(i int) bool { return r.HasRoomFor(i, 1) }))
	}
	if b.persona.Spots.Overflow {
		for want := range LowerTiers {
			tiers = append(tiers, tier(want, func(i int) bool { return r.WithinLimit(i, 1) }))
		}
	}
	if !b.planPath(here, now, nil, 0, tiers...) {
		return false
	}
	// The claim where it lands, and its later picks, keep to the tiers (#1457).
	v.tiered = true
	return true
}

// claimableLower reports whether a spot under the bot's level window that passes
// the model (lowerCands) lies in walking reach with room for it as claimLower
// takes one: under its cap, else with SpotPolicy.Overflow within its limit. A
// reach whose lower spots are all full (Rune, many bots at one landing) leaves
// the bot idle beside them, so it takes the trip to one with room.
func (b *Brain) claimableLower(here navPoint, now time.Time) bool {
	r, over := b.cfg.Spots, b.persona.Spots.Overflow
	return slices.ContainsFunc(b.lowerCands(here, now), func(c spotCand) bool {
		return r.HasRoomFor(c.i, 1) || over && r.WithinLimit(c.i, 1)
	})
}

// planPath is planTrip's search, its goal a fitting spot that one of
// tiers passes when towns is nil, each tier a search of its own in order,
// else a landing in one of towns: a destination within within of it
// (storeTownRadius for planTown, arenaLanding for planArena). It reports
// whether it planned a trip.
func (b *Brain) planPath(here navPoint, now time.Time, towns []Point, within float64, tiers ...func(int) bool) bool {
	return b.planQuery(here, now, pathQuery{towns: towns, within: within, tiers: tiers})
}

// pathQuery is what a trip search looks for (planQuery, searchPath).
type pathQuery struct {
	// towns and within are the goal of planPath's town search; tiers the
	// spots it looks for, in order, when towns is nil.
	towns  []Point
	within float64
	tiers  []func(int) bool
	// landing, when set, is the goal instead: a destination the label
	// passes, the label carrying the landing's place (p), the path's fares
	// (price) and its teleports (hops). It is asked of a destination when
	// the search pops it, the cheapest first, and may be costly (the
	// trainer errand's hop runs planner searches in it, trainer_hop.go).
	landing func(tripLabel) bool
	// gateWalk, when set, is asked besides the abstract graph of each walk
	// to a gatekeeper the search takes.
	gateWalk func(from, to navPoint) bool
	// maxHops, when positive, bounds the path's teleports; noGap lets the
	// search run within TravelPolicy.Gap of the last trip.
	maxHops int
	noGap   bool
	// budget is the most the path's fares may sum to, set by planQuery.
	budget int32
}

// planQuery is planPath for any pathQuery: it plans the cheapest path that
// reaches the query's goal and takes its first teleport as the bot's trip.
func (b *Brain) planQuery(here navPoint, now time.Time, q pathQuery) bool {
	if !b.persona.Has(FeatureGatekeeperTrip) {
		return false
	}
	m, tr, p, s := b.cfg.Travel, &b.trip, &b.persona.Travel, &b.world.Self
	onward := tr.onward
	// A karma bot takes no gatekeeper (players.properties KarmaPlayerCanUseGK,
	// folk_bypass.go): it walks its karma route (docs/pvp/karma.md).
	if m == nil || tr.v.active() || p.MaxPrice <= 0 || s.Karma > 0 || (onward == 0 && !q.noGap && !tr.endedAt.IsZero() && now.Sub(tr.endedAt) < p.Gap) {
		return false
	}
	tr.onward = 0
	if onward > 0 && (q.maxHops == 0 || onward < q.maxHops) {
		q.maxHops = onward
	}
	q.budget = b.tripBudget()
	l, ok := b.searchPath(here, now, q)
	if !ok {
		return false
	}
	g := m.Gate(l.gk)
	tr.v = npcVisit{npcID: g.npcID, at: g.at}
	tr.step, tr.gk, tr.dest, tr.onward, tr.price, tr.goal = tripTalk, l.gk, l.dest, l.hops-1, int64(l.price), l.p.at
	return true
}

// tripBudget is the most one trip may cost the bot: Travel.MaxPrice, and no
// more than the adena it carries.
func (b *Brain) tripBudget() int32 {
	if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
		return min(b.persona.Travel.MaxPrice, it.Count)
	}
	return 0
}

// searchPath is planPath's Dijkstra from here, which plans nothing: the
// label of the cheapest path to the query's goal, within its budget and its
// hops. It reads the bot's shuns and the gatekeepers' seals but changes
// nothing of the trip.
func (b *Brain) searchPath(here navPoint, now time.Time, q pathQuery) (tripLabel, bool) {
	m, tr, p, s := b.cfg.Travel, &b.trip, &b.persona.Travel, &b.world.Self
	maxHops := math.MaxInt
	if q.maxHops > 0 {
		maxHops = q.maxHops
	}
	budget := q.budget
	speed := float64(max(s.RunSpeed, s.WalkSpeed))
	if speed <= 0 {
		speed = tripSpeed
	}
	walk := func(d float64) float64 { return d / speed * float64(p.SecondPrice) }
	reach := int64(b.persona.Spots.MaxTravel) * int64(b.persona.Spots.MaxTravel)
	type located struct {
		p  navPoint
		ok bool
	}
	gks := make(map[int]located)
	tiers := q.tiers
	if q.towns != nil || q.landing != nil {
		tiers = []func(int) bool{nil}
	}
	for _, fits := range tiers {
		labels := make(map[tripKey][]tripLabel)
		open := []tripLabel{{key: tripKey{kind: tripHere}, p: here, gk: -1}}
		push := func(l tripLabel) {
			for _, o := range labels[l.key] {
				if o.cost <= l.cost && o.price <= l.price && o.hops <= l.hops {
					return
				}
			}
			labels[l.key] = append(labels[l.key], l)
			open = append(open, l)
		}
		for expanded := 0; len(open) > 0 && expanded < tripExpand; {
			k := 0
			for j := range open {
				if open[j].cost < open[k].cost {
					k = j
				}
			}
			l := open[k]
			open[k] = open[len(open)-1]
			open = open[:len(open)-1]
			expanded++
			switch l.key.kind {
			case tripSpot, tripTown:
				return l, true
			case tripDestination:
				if q.landing != nil {
					if q.landing(l) {
						return l, true
					}
					if l.hops >= maxHops {
						continue
					}
				}
			case tripGatekeeper:
				if l.hops >= maxHops {
					continue
				}
				for _, d := range m.Gate(l.key.i).dests {
					price := l.price + d.price
					if price > budget {
						continue
					}
					dp, ok := b.locatePlace(d.at)
					if !ok {
						continue
					}
					gk, first := l.gk, l.dest
					if gk < 0 {
						gk, first = l.key.i, d
					}
					dl := tripLabel{key: tripKey{kind: tripDestination, at: d.at}, p: dp, cost: l.cost + float64(d.price), price: price, hops: l.hops + 1, gk: gk, dest: first}
					push(dl)
					for ti, t := range q.towns {
						if Dist2D(d.at, t) <= q.within {
							dl.key = tripKey{kind: tripTown, i: ti}
							push(dl)
						}
					}
				}
				continue
			}
			// Where the bot stands or a destination: walks to the gatekeepers in
			// reach, and from a destination to the spots.
			for gi := range len(m.gatekeepers) + len(m.dungeonGates) {
				g := m.Gate(gi)
				if tr.shunned.held(gi, now) || horizontal2(l.p.at, g.at) > reach || !b.gateOpen(gi, now) {
					continue
				}
				at, seen := gks[gi]
				if !seen {
					at.p, at.ok = b.locatePlace(g.at)
					gks[gi] = at
				}
				if !at.ok {
					continue
				}
				if d, ok := b.navDistance(l.p, at.p); ok && (q.gateWalk == nil || q.gateWalk(l.p, at.p)) {
					push(tripLabel{key: tripKey{kind: tripGatekeeper, i: gi}, p: at.p, cost: l.cost + walk(d), price: l.price, hops: l.hops, gk: l.gk, dest: l.dest})
				}
			}
			if l.key.kind == tripDestination && q.towns == nil && q.landing == nil {
				b.tripSpots(l, reach, walk, now, fits, push)
			}
		}
	}
	return tripLabel{}, false
}

// tripSpots pushes the walks from destination l to the spots within reach
// (squared, straight line) of it that are not avoided, pass fits (planTrip's
// tier: the bot's level, a leader its bot members' band, fitBand, with room
// for its weight, spotWeight, under the cap first; starterTrip's: a starter
// spot) and lie in its SCC. fits is the pack-fight model, so it is asked only
// of the spots within reach, after the cheap checks.
func (b *Brain) tripSpots(l tripLabel, reach int64, walk func(float64) float64, now time.Time, fits func(int) bool, push func(tripLabel)) {
	r, v := b.cfg.Spots, &b.spot
	for i := range r.spots {
		sp := &r.spots[i]
		if v.avoid.held(i, now) || horizontal2(l.p.at, Point{X: sp.Center.X, Y: sp.Center.Y}) > reach || !fits(i) {
			continue
		}
		at, ok := b.spotPoint(i, l.p)
		if !ok {
			continue
		}
		if d, ok := b.navDistance(l.p, at); ok {
			push(tripLabel{key: tripKey{kind: tripSpot, i: i}, p: at, cost: l.cost + walk(d), price: l.price, hops: l.hops, gk: l.gk, dest: l.dest})
		}
	}
}

// setHennas sets the dye symbols hs and the set of their dye templates.
func (m *TravelMap) setHennas(hs map[int32]datapack.Henna) {
	m.hennas, m.dyes = hs, make(map[int32]bool, len(hs))
	for _, h := range hs {
		m.dyes[h.DyeID] = true
	}
}
