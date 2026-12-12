package botclient_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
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

// atTrainerPage is a level 15 human mystic with SP to spend that walked up to
// its trainer: the trainer's first page (data/html/trainer/30022.htm,
// reduced) has just opened.
func atTrainerPage(t *testing.T) *spec {
	t.Helper()
	s := newSpec(t, trainerConfig())
	s.enter(me(botclient.ClassHumanMystic, 15, 200), trainerInSight)
	click := botwire.ClientAction{ObjectID: trainerID}
	s.want(10*time.Second, "train", click) // selects it
	s.feed(botclient.MyTargetSelected{ObjectID: trainerID})
	s.want(10*time.Second, "train", click) // talks to it
	s.feed(botclient.NpcHtmlMessage{ObjectID: trainerID, HTML: `<html><body>Trainer:<br><a action="bypass -h ` + skillList + `">Learn skills</a></body></html>`})
	return s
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
