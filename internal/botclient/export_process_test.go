package botclient

// The seam of the specs of what the rest of the process reads from a brain
// (spec_process_test.go, spec_process_status_test.go): what the Bot does
// between sessions, the game data and process-wide state the histories of
// the deeper Status fields need, and the values those histories name.

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// PublishOffline publishes b's snapshot between sessions, as Bot.Run does
// after an attempt; the driver runs no attempt.
func PublishOffline(b *Bot, state BotState, err error) { b.publish(state, err) }

// CountReconnect counts an attempt after the first, as Bot.Run does.
func CountReconnect(b *Bot) { b.reconnects++ }

// The values the histories name.
const (
	TravelFar       = travelFar
	HuntScroll      = huntPlateScroll
	HuntOre         = wsOre
	HuntGem         = wsGem
	HuntToadNPC     = huntToad
	CreateItemSkill = skillCreateItem
	SkillHeal       = skillHeal
	SkillMight      = skillMight
	SkillShield     = skillShield
	SignsPriestNPC  = int32(31085)
)

// SignsAcceptedPage is the priest's page that accepts a sign-up.
var SignsAcceptedPage = signs4Dusk

// SetTownZones gives m the town zones zones, which name its towns.
func SetTownZones(m *TravelMap, zones []datapack.Zone) { m.zones.Towns = zones }

// CrossTownGates gives m, a FixtureTravelMap, a second gatekeeper, at
// TravelDest, so m has two towns (crossTownGKs).
func CrossTownGates(m *TravelMap) { m.gatekeepers = crossTownGKs() }

// AddOutboundGate adds to m a gatekeeper at at that no teleport of it lands by
// and that takes the bot nowhere: a town of the map no trip reaches (#1720).
func AddOutboundGate(m *TravelMap, at Point) {
	m.gatekeepers = append(m.gatekeepers, Gatekeeper{npcID: 30060, at: at})
}

// SetSignsPriest spawns the Seven Signs priestess SignsPriestNPC on m.
func SetSignsPriest(m *TravelMap) { m.spawns = map[int32][]Point{SignsPriestNPC: {{X: 3000}}} }

// HuntSpots are two level 5 toad spots, the near one of plain toads and the
// far one of the template HuntToadNPC (huntSpots).
func HuntSpots() []datapack.Spot { return huntSpots() }

// HuntTravel is a travel map a workshop and a party leader hunt by: the
// workshop's recipes and gear, and the far toads' drops (a recipe scroll)
// and spoils (ore and gems), as newHuntBrain builds it.
func HuntTravel() *TravelMap {
	toad := dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 2, 1, 3)
	toad.Drops = append(toad.Drops, datapack.DropCategory{
		Kind: datapack.DropKindSpoil, Chance: 100,
		Drops: []datapack.Drop{{ItemID: wsGem, Min: 1, Max: 1, Chance: 50}, {ItemID: wsOre, Min: 1, Max: 1, Chance: 50}},
	})
	m := FixtureTravelMap()
	m.recipes, m.craftItems = huntRecipes, indexCraftItems(huntRecipes)
	m.gear = map[int32]GearItem{huntPlate: {}}
	m.prices = map[int32]int32{huntPlate: 1_000_000, wsOre: 300, wsGem: 400}
	m.drops = indexDrops(map[int32]datapack.NPC{huntToad: toad})
	m.heals = map[int32]PotionHeal{lesserHealingPotion: {total: 112, rate: 8}}
	m.classes = map[int32]datapack.Class{0: humanFighterTmpl}
	m.killValues = map[int32]float64{huntToad: 20}
	return m
}

// EarnSpots, EarnSelf and EarnTravel are a level 6 bot the earning mode
// takes (newEarnBrain, penal6): its one spot, its stats written into u, and
// the adena a kill there is worth.
func EarnSpots() []datapack.Spot { return []datapack.Spot{earnSpot("toads", 2000)} }

// EarnSelf writes penal6's stats into u.
func EarnSelf(u *UserInfo) {
	s := penal6
	u.Level, u.PAtk, u.PDef, u.Evasion, u.Accuracy, u.PAtkSpd = s.level, s.pAtk, s.pDef, s.evasion, s.accuracy, s.atkSpd
	u.HP, u.MaxHP = s.maxHP, s.maxHP
}

// EarnTravel is the travel map of the earning history.
func EarnTravel() *TravelMap {
	return &TravelMap{
		heals:      map[int32]PotionHeal{lesserHealingPotion: {total: 112, rate: 8}},
		killValues: map[int32]float64{toadNPC: 20},
	}
}

// CarryStranded notes on c that the bot name joined its party stranded with
// no adena, as that bot's session does.
func CarryStranded(c *PartyClaims, name string) { c.Carry(name, true, 0) }

// BuildLedger builds r's demand ledger at now, as one tick of RunLedger does.
func BuildLedger(r *StoreRegistry, now time.Time) { r.rebuildLedger(now) }

// SquireSelf writes the stats of squire6 into u: a level 6 fighter the model
// lets farm the toad spots.
func SquireSelf(u *UserInfo) {
	q := squire6
	u.Level, u.PAtk, u.PDef, u.Evasion, u.Accuracy, u.PAtkSpd = q.level, q.pAtk, q.pDef, q.evasion, q.accuracy, q.atkSpd
	u.HP, u.MaxHP = q.maxHP, q.maxHP
}

// DemandUnits publishes customer's demand of units of item at pays adena a
// unit, as its session does.
func DemandUnits(r *StoreRegistry, customer, item, units int32, pays int64) {
	r.SetDemand(customer, []DemandPiece{{item: item, units: units, most: pays, pays: pays}})
}
