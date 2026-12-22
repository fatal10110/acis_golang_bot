package botclient_test

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The gatekeepers of the trainer hop specs, in sight where they stand.
const (
	hopGK     int32 = 0x20000040
	hopBackGK int32 = 0x20000041
)

// hopBot is a level 15 human mystic with adena, standing on one side of the
// split navigation's wall, its trainer on the other (FixtureTrainerHop).
func hopBot(t *testing.T, wayBack bool, adena int32) *spec {
	t.Helper()
	cfg := trainerConfig()
	cfg.Nav, cfg.Travel = botclient.FixtureTrainerHop(t, wayBack)
	s := newSpec(t, cfg)
	self := me(botclient.ClassHumanMystic, 15, 200)
	self.Pos = botclient.TrainerHopHome
	s.enter(self, itemGained(0x30000009, 57, adena))
	return s
}

// untilTrain plays s on to the next frame of want's type within a minute and
// fails unless the trainer errand (rule "train") wrote it.
func (s *spec) untilTrain(want botwire.ClientPacket) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(time.Minute)
	for {
		rule, p := s.next(deadline.Sub(s.now))
		if reflect.TypeOf(p) != reflect.TypeOf(want) {
			continue
		}
		if rule != "train" {
			s.t.Fatalf("frame %#v written by rule %q, want the trainer errand's", p, rule)
		}
		return p
	}
}

// walksToward answers the errand's legs as the server does until the bot
// stands within near of at.
func (s *spec) walksToward(at botclient.Point, near int32) {
	s.t.Helper()
	for range 50 {
		p := s.untilTrain(botwire.ClientMoveBackwardToLocation{}).(botwire.ClientMoveBackwardToLocation)
		to := botclient.Point(p.To)
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(p.Origin), Dest: to})
		if botclient.Dist2D(to, at) <= float64(near) {
			s.feed(botclient.StopMove{ObjectID: selfID, Pos: to})
			return
		}
	}
	s.t.Fatalf("the bot did not come within %d of %v", near, at)
}

// takesGatekeeper is the errand's walk to the gatekeeper obj (template npcID,
// standing at at), its clicks and its two bypasses, to destination index.
func (s *spec) takesGatekeeper(obj, npcID int32, at botclient.Point, index int) {
	s.t.Helper()
	s.walksToward(at, 200)
	s.feed(botclient.NPCInfo{ObjectID: obj, NPCID: npcID, Pos: at})
	s.untilTrain(botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: obj})
	s.untilTrain(botwire.ClientAction{})
	s.feed(botclient.NpcHtmlMessage{ObjectID: obj, HTML: botclient.GatekeeperPage(obj)})
	s.want(10*time.Second, "train", keeperLink(obj, "teleport_request"))
	s.feed(botclient.NpcHtmlMessage{ObjectID: obj, HTML: botclient.GatekeeperList(obj, index)})
	s.want(10*time.Second, "train", keeperLink(obj, "teleport "+strconv.Itoa(index)))
}

// lands is the bot's own teleport to at: the brain asks Appearing, and the
// server's UserInfo follows.
func (s *spec) lands(at botclient.Point) {
	s.t.Helper()
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: at})
	if _, p := s.next(10 * time.Second); p != botwire.ClientPacket(botwire.ClientAppearing{}) {
		s.t.Fatalf("frame after the teleport = %#v, want the appearing", p)
	}
	self := me(botclient.ClassHumanMystic, 15, 200)
	self.Pos = at
	s.feed(self)
}

// learnsHeal is the visit at the trainer in sight at spawn: the walk up to
// it, the clicks, the page, the skill list and Heal learned, and the list
// with nothing left that ends the visit.
func (s *spec) learnsHeal(spawn botclient.Point) {
	s.t.Helper()
	s.feed(botclient.NPCInfo{ObjectID: trainerID, NPCID: botclient.TrainerNPC, Pos: spawn})
	for range 20 {
		rule, p := s.next(time.Minute)
		if rule != "train" {
			s.t.Fatalf("frame %#v written by rule %q, want the trainer errand's", p, rule)
		}
		if mv, ok := p.(botwire.ClientMoveBackwardToLocation); ok {
			s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(mv.Origin), Dest: botclient.Point(mv.To)},
				botclient.StopMove{ObjectID: selfID, Pos: botclient.Point(mv.To)})
			continue
		}
		if a, ok := p.(botwire.ClientAction); !ok || a.ObjectID != trainerID {
			s.t.Fatalf("frame %#v, want the click on the trainer", p)
		}
		break
	}
	s.feed(botclient.MyTargetSelected{ObjectID: trainerID})
	s.untilTrain(botwire.ClientAction{})
	s.feed(trainerPage)
	s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
	s.feed(trainerList)
	s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: botclient.SkillHeal, Level: 1})
	s.feed(trainerCost)
	s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkill, ID: botclient.SkillHeal, Level: 1})
	s.feed(knows(botclient.SkillHeal), botclient.AcquireSkillList{})
}

// Features: training, trip.
//
// A trainer the walker finds no route to, across the wall from the bot, is
// reached by the gatekeeper whose destination lands beside it: the errand
// walks to the gatekeeper, takes the teleport (its bypasses passing the
// bypass gate every frame of the suite is checked against), learns, and
// takes the gatekeeper of the landing home. It takes no other gatekeeper
// trip after that, in the level.
func TestSpecTrainerHop(t *testing.T) {
	s := hopBot(t, true, 5000)
	s.takesGatekeeper(hopGK, botclient.GatekeeperNPC, botclient.Point{X: 2000}, botclient.TrainerHopIndex)
	s.lands(botclient.TrainerHopLanding)
	s.learnsHeal(botclient.TrainerHopSpawn)
	s.takesGatekeeper(hopBackGK, botclient.TrainerHopBackNPC, botclient.TrainerHopBackGK, botclient.TrainerHopBackIndex)
	s.lands(botclient.TrainerHopHome)
	for _, f := range s.played(5 * time.Minute) {
		if f.Rule == "train" {
			t.Errorf("a frame of the trainer errand after it came home: %+v", f)
		}
	}
}

// Features: training, trip.
//
// No hop is taken that the bot's adena does not pay with its way back, or
// that leaves it no way back: it stays where it is, as before the hop.
func TestSpecTrainerHopNotTaken(t *testing.T) {
	tests := []struct {
		name    string
		wayBack bool
		adena   int32
	}{
		{"the fare there and back is one adena short", true, 1999},
		{"no gatekeeper at the landing and no walk home", false, 5000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := hopBot(t, tt.wayBack, tt.adena)
			for _, f := range s.played(10 * time.Minute) {
				if f.Rule == "train" || f.Rule == "travel" {
					t.Fatalf("a frame of rule %q, want the bot to stay: %+v", f.Rule, f)
				}
			}
		})
	}
}
