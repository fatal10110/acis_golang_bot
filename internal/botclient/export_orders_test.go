package botclient

import (
	"log/slog"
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
