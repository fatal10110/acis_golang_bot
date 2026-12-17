package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the shared pieces: each prefix leaves the bot where its name
// says, and each shared seam stands for another bot.

// Features: rest.
func TestSpecSeatedStandsUpRecovered(t *testing.T) {
	s := seated(t)
	s.feed(vitals(100, 100))
	s.want(30*time.Second, "rest", sitToggle)
}

// Features: training.
func TestSpecTrainerPageOpensSkillList(t *testing.T) {
	s := atTrainerPage(t)
	s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
}

// Features: party.
func TestSpecMemberFollowsLeader(t *testing.T) {
	s := inPartyBehindLeader(t)
	away := botclient.Point{X: 1500}
	s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: leader.Pos, Dest: away})
	rule, p := s.next(30 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "follow" || !ok || move.To.X <= leader.Pos.X || move.To.X > away.X+500 {
		t.Fatalf("next frame = rule %q %#v, want a walk of rule follow after the leader", rule, p)
	}
}

// Features: combat.
func TestSpecDrinksPotionGained(t *testing.T) {
	const potionObj, wolf = int32(0x30000001), int32(0x20000001)
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0), monster(wolf, 20001, botclient.Point{X: 40}))
	s.feed(itemGained(potionObj, 1061, 5))
	s.feed(botclient.AutoAttackStart{ObjectID: selfID}, botclient.Attack{AttackerID: wolf, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 80}}}, vitals(10, 100))
	s.want(10*time.Second, "critical", botwire.ClientUseItem{ObjectID: potionObj})
}

// Features: party.
//
// A leader another bot of the process holds is not this bot's to join.
func TestSpecDeclinesClaimedLeader(t *testing.T) {
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	claims.Apply(&cfg)
	if !claims.Claim(leaderName, selfID+1, specStart) {
		t.Fatal("claim refused")
	}
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{})
}

// Features: spots.
//
// A spot another bot filled is passed over for the next one.
func TestSpecPassesOverClaimedSpot(t *testing.T) {
	spot := func(name string, x int32) datapack.Spot {
		return datapack.Spot{Maker: name, Center: datapack.Point{X: x}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}
	}
	const near, far = int32(300), int32(1500)
	for _, tt := range []struct {
		name     string
		claimed  bool
		min, max int32
	}{{"free", false, near - 200, near + 200}, {"claimed", true, far - 200, far + 200}} {
		t.Run(tt.name, func(t *testing.T) {
			spots := botclient.NewSpotRegistry([]datapack.Spot{spot("near", near), spot("far", far)}, 1)
			if tt.claimed {
				if _, ok := spots.Claim([]int{0}); !ok {
					t.Fatal("claim refused")
				}
			}
			cfg := specConfig()
			cfg.Spots, cfg.Nav = spots, botclient.FixtureNav(t)
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0))
			rule, p := s.next(10 * time.Second)
			move, ok := p.(botwire.ClientMoveBackwardToLocation)
			if rule != "spot" || !ok || move.To.X < tt.min || move.To.X > tt.max {
				t.Fatalf("next frame = rule %q %#v, want a walk of rule spot to x in [%d, %d]", rule, p, tt.min, tt.max)
			}
		})
	}
}
