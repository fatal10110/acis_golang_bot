package botclient

import (
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The seam of the specs of the brain's orders (spec_orders_test.go).

// The classes and skills of the rows the specs play.
var (
	DwarvenFighterID = DwarvenFighter.ID
	SorcererID       = int32(classSorcerer)
)

const (
	SkillSpoil           = skillSpoil
	SkillSweeper         = skillSweeper
	SkillSurrenderToFire = skillSurrenderToFire
	SkillSummonCursedMan = skillSummonCursedMan
	SkillIceBolt         = skillIceBolt
)

// SetCorpseTime gives the NPC template npcID of m a corpse that lasts d.
func SetCorpseTime(m *TravelMap, npcID int32, d time.Duration) {
	m.corpseTimes = map[int32]time.Duration{npcID: d}
}

// SetCorpseSummon makes skill a summon of m that costs MP and no crystals.
func SetCorpseSummon(m *TravelMap, skill int32) {
	if m.skills == nil {
		m.skills = make(map[datapack.SkillRef]datapack.Skill)
	}
	m.skills[datapack.SkillRef{ID: skill, Level: 1}] = datapack.Skill{
		Type: "SUMMON", Target: "SELF", MPConsume: 10, ExpPenalty: 0.1,
	}
}

// MoveGatekeepers stands every gatekeeper of m, and so its town, at pos.
func MoveGatekeepers(m *TravelMap, pos Point) {
	for i := range m.gatekeepers {
		m.gatekeepers[i].at = pos
	}
}

// LoggingBrain builds a brain whose diagnostics go to log.
func LoggingBrain(log *slog.Logger) BrainFunc {
	return func(w *World, q *Events, out Sender, clock Clock, cfg BrainConfig) *Brain {
		cfg.log = log
		return NewBrain(w, q, out, clock, cfg)
	}
}

// The values the specs of the party and trade orders name.
const (
	LootFindersKeepers = partyLootFindersKeepers
	TravelDest         = travelDest
)

// KeepOrder leases the demand order on items to bot, as its party's leader
// does.
func (c *GroundClaims) KeepOrder(bot int32, items []int32, now time.Time) {
	c.keepOrder(bot, items, now)
}

// CallFare calls the fare of the carried member name, the object receiver, of
// leader's party, as the leader does.
func (c *PartyClaims) CallFare(name string, receiver int32, leader string, amount, price int64) {
	c.callFare(name, fareDebt{leader: leader, receiver: receiver, amount: amount, price: price})
}

// Purse is the adena the carried bot name published to its leader.
func (c *PartyClaims) Purse(name string) (int64, bool) { return c.purse(name) }

// FixtureHunt is the persona and the game data of a bot that hunts: its PvP
// modes, and the class templates the fight estimate takes.
func FixtureHunt(tb testing.TB) (PvPPolicy, *TravelMap) {
	b := huntBrain(tb.(*testing.T))
	return b.persona.PvP, b.cfg.Travel
}

// FixtureGateTrip is the ground, the game data and the spots of a supply
// trip only a gatekeeper makes (supplytrip_gatekeeper_test.go): a spot at
// GateFrom, across a wall from its nearest town.
func FixtureGateTrip(tb testing.TB) (*Nav, *TravelMap, *SpotRegistry) {
	b := newGateTripBrain(tb.(*testing.T), 0)
	return splitNav(tb), b.cfg.Travel, NewSpotRegistry([]datapack.Spot{testSpot("s", gateFrom.X, 0, 3, 6, 9)}, 1)
}

// The places and the gatekeeper of FixtureGateTrip.
var GateFrom = gateFrom

const (
	GateNPC            = townGK
	LesserPotion int32 = lesserHealingPotion
)

// GatekeeperPage and GatekeeperList are a gatekeeper's chat page and its
// teleport list with the destination index.
func GatekeeperPage(obj int32) string { return gkPage(obj) }

func GatekeeperList(obj int32, index int) string { return gkList(obj, index) }

// FixtureRound is the game data of a session's look at its private warehouse
// and of a valuables round at the origin: a keeper spawned 300 east, and the
// valuable ValuableSword.
func FixtureRound() *TravelMap {
	return &TravelMap{
		spawns: map[int32][]Point{keeperNPC: {{X: 300}}}, keepers: map[int32]bool{keeperNPC: true},
		prices: map[int32]int32{ledgerSword: 136000}, supply: map[int32]itemSupply{ledgerSword: {perHour: 1, safe: 3}},
		regions:   map[datapack.MapTile]int{originTile: 0},
		itemNames: map[int32]string{ledgerSword: "Sword of Watershadow"},
	}
}

// The keeper and the valuable of FixtureRound.
const (
	KeeperNPC     = keeperNPC
	ValuableSword = ledgerSword
	RightHandSlot = partRHand
)

// KeeperPage is a keeper's page with its warehouse links.
func KeeperPage(obj int32) NpcHtmlMessage {
	return keeperPage(obj, "DepositP", "WithdrawP", "DepositC", "WithdrawC")
}

// DemandPays publishes customer's demand piece of item, which it pays pays
// for, as its session does.
func (r *StoreRegistry) DemandPays(customer, item int32, pays int64) {
	r.setDemand(customer, []demandPiece{{item: item, most: pays, pays: pays}})
}

// StandReady claims customer's posted hand-over as crafter and stands ready
// for it at at, as the buyer's session does.
func (r *StoreRegistry) StandReady(customer, crafter int32, at Point, now time.Time) bool {
	town, ok := r.town(at)
	if !ok {
		return false
	}
	for _, id := range r.postedHandovers(customer) {
		if r.claimHandover(id, crafter, town, now) {
			return r.readyHandover(id, crafter, at, now)
		}
	}
	return false
}

func (r *StoreRegistry) postedHandovers(customer int32) []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []int
	for id, h := range r.board.handovers {
		if h.customer == customer {
			ids = append(ids, id)
		}
	}
	return ids
}
