package botclient_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The named prefixes: the histories many specs need, each written once. Each
// is played from the session's start, and checks the frames it passes.

var sitToggle = botwire.ClientRequestActionUse{ID: botwire.ActionSitStand}

// seated is a bot resting: its HP fell out of combat, it sat down and the
// server confirmed the seat.
func seated(t *testing.T) *spec {
	t.Helper()
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0))
	s.feed(vitals(10, 100))
	s.want(10*time.Second, "rest", sitToggle)
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	return s
}

// trainerID is the trainer in sight of atTrainerPage.
const trainerID int32 = 0x20000010

// skillList is the bypass of the trainer's skill list link.
var skillList = "npc_" + strconv.Itoa(int(trainerID)) + "_SkillList"

// trainerConfig is specConfig with the trainer of atTrainerPage on the
// travel map and no buff a learned skill would cast at once.
func trainerConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.Buffs = []botclient.Buff{}
	cfg.Travel = botclient.FixtureTravelMap()
	return cfg
}

// trainerInSight is the trainer of atTrainerPage beside the bot.
var trainerInSight = botclient.NPCInfo{ObjectID: trainerID, NPCID: botclient.TrainerNPC, Pos: botclient.Point{X: 100}}

// trainerPage is the trainer's first page (data/html/trainer/30022.htm,
// reduced).
var trainerPage = botclient.NpcHtmlMessage{ObjectID: trainerID, HTML: `<html><body>Trainer:<br><a action="bypass -h ` + skillList + `">Learn skills</a></body></html>`}

// atTrainerPage is a level 15 human mystic with SP to spend that walked up to
// its trainer: the trainer's first page has just opened.
func atTrainerPage(t *testing.T) *spec {
	t.Helper()
	s := newSpec(t, trainerConfig())
	s.meetsTrainer()
	s.selectsTrainer()
	s.talksToTrainer()
	s.feed(trainerPage)
	return s
}

// The steps to atTrainerPage, for a spec that stops on the way. meetsTrainer
// enters the bot beside its trainer, with sight in view too.
func (s *spec) meetsTrainer(sight ...botclient.Event) {
	s.t.Helper()
	burst := append([]botclient.Event{me(botclient.ClassHumanMystic, 15, 200)}, sight...)
	s.enter(append(burst, trainerInSight)...)
}

// selectsTrainer is the first click on the trainer.
func (s *spec) selectsTrainer() {
	s.t.Helper()
	s.want(10*time.Second, "train", botwire.ClientAction{ObjectID: trainerID})
}

// talksToTrainer is the second click, once the server shows the selection.
func (s *spec) talksToTrainer() {
	s.t.Helper()
	s.feed(botclient.MyTargetSelected{ObjectID: trainerID})
	s.want(10*time.Second, "train", botwire.ClientAction{ObjectID: trainerID})
}

// The leader of inPartyBehindLeader.
const (
	leaderID   int32 = 0x10000002
	leaderName       = "Leader"
)

var leader = botclient.CharInfo{ObjectID: leaderID, Name: leaderName, Pos: botclient.Point{X: 50}, RunSpeed: 100, Running: true}

var leaderRow = botclient.PartyMember{ObjectID: leaderID, Name: leaderName, HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}

// inPartyBehindLeader is a bot that took the invitation of a player in sight
// and is the second member of its party.
func inPartyBehindLeader(t *testing.T) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t) // a member walks after its leader
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	return s
}

// The merchant of atMerchantPage: Talking Island's grocer 30004, whose list
// 14 sells the potions and shots (aCis_datapack/data/xml/buyLists.xml).
const (
	grocerNPC  int32 = 30004
	grocerID   int32 = 0x20000040
	grocerList int32 = 14
)

var (
	grocerInSight = botclient.NPCInfo{ObjectID: grocerID, NPCID: grocerNPC, Pos: botclient.Point{X: 100}}
	// grocerSpawn is where the travel map has him, a walk from the origin.
	grocerSpawn   = botclient.Point{X: 5000}
	grocerBuyList = datapack.BuyList{ID: grocerList, NPCID: grocerNPC, Products: []datapack.Product{{ItemID: 1835, Price: 8}, {ItemID: 2509, Price: 17}, {ItemID: 1060, Price: 103}}}
)

// shopConfig is specConfig with no shot toggles, a fixed stock (5-20 Lesser
// Healing Potions, 100-500 soulshots, 50-200 spiritshots) and the grocer on
// the travel map.
func shopConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.AutoShots = false
	cfg.Persona.Shop.Restock = []botclient.Restock{{Item: botclient.LesserPotion, Min: 5, Max: 20}}
	cfg.Persona.Shop.Soulshots = botclient.ShotStock{Min: 100, Max: 500}
	cfg.Persona.Shop.Spiritshots = botclient.ShotStock{Min: 50, Max: 200}
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Travel = &botclient.TravelMap{}
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}}, grocerBuyList)
	return cfg
}

// merchantPage is merchant obj's first page with its link to each buylist and
// its sell link (data/html/merchant/30004.htm, reduced).
func merchantPage(obj int32, lists ...int32) botclient.NpcHtmlMessage {
	html := `<html><body>Grocer:<br>`
	for _, l := range lists {
		html += `<a action="bypass -h ` + buyLink(obj, l) + `">Buy</a><br>`
	}
	return botclient.NpcHtmlMessage{ObjectID: obj, HTML: html + `<a action="bypass -h ` + sellLink(obj) + `">Sell</a></body></html>`}
}

// sellLink and buyLink are the commands of a merchant page's links
// (network/bypass.go bypassNpc).
func sellLink(obj int32) string { return "npc_" + strconv.Itoa(int(obj)) + "_Sell" }

func buyLink(obj, list int32) string {
	return "npc_" + strconv.Itoa(int(obj)) + "_Buy " + strconv.Itoa(int(list))
}

// atMerchantPage is a level 15 human mystic of cfg, carrying what sight
// gives it, that walked up to the grocer for a visit that is due: the
// merchant's first page has just opened.
func atMerchantPage(t *testing.T, cfg botclient.BrainConfig, sight ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.meetsMerchant(sight...)
	s.selectsMerchant()
	s.talksToMerchant()
	s.feed(merchantPage(grocerID, grocerList))
	return s
}

// The steps to atMerchantPage, for a spec that stops on the way.
// meetsMerchant enters the bot beside the grocer, with sight in view too.
func (s *spec) meetsMerchant(sight ...botclient.Event) {
	s.t.Helper()
	burst := append([]botclient.Event{me(botclient.ClassHumanMystic, 15, 0)}, sight...)
	s.enter(append(burst, grocerInSight)...)
}

// selectsMerchant is the first click on the grocer.
func (s *spec) selectsMerchant() {
	s.t.Helper()
	s.want(10*time.Second, "shop", botwire.ClientAction{ObjectID: grocerID})
}

// talksToMerchant is the second click, once the server shows the selection.
func (s *spec) talksToMerchant() {
	s.t.Helper()
	s.feed(botclient.MyTargetSelected{ObjectID: grocerID})
	s.want(10*time.Second, "shop", botwire.ClientAction{ObjectID: grocerID})
}
