package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: party.
//
// TestSpecSoloHealerTrait: a healer in no party fits its spot by the wider
// solo margin where its preset has the healer trait, whatever the preset is
// named (#1127). A level 14 mystic knowing Heal then passes over the orcs of
// its level for the toads of 9 under it (TestSoloHealerFallback's ground).
func TestSpecSoloHealerTrait(t *testing.T) {
	const orcs, toads9 = "orcs", "toads9"
	yes, no := true, false
	for _, tt := range []struct {
		name   string
		preset string
		trait  *bool
		want   string
	}{
		{"a healer preset of another name", "cleric", &yes, toads9},
		{"the support name without the trait", "support", &no, orcs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Potions = []int32{botclient.LesserPotion}
			cfg.SeatsHealer = tt.trait
			cfg.Spots = botclient.NewSpotRegistry(botclient.FallbackSpots(), 1)
			cfg.Travel, cfg.Nav = botclient.EarnTravel(), botclient.SplitNav(t)
			s := newSpecOf(t, cfg, botclient.NewBrain, func(b *botclient.BotConfig) { b.Preset = tt.preset })
			self := me(botclient.ClassHumanMystic, 14, 0)
			self.PAtk, self.PDef, self.Evasion, self.Accuracy, self.PAtkSpd = 7, 160, 46, 46, 416
			self.HP, self.MaxHP = 520, 520
			s.enter(self, botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.SkillHeal, Level: 1}}})
			// The first frame is the walk to the spot claimed. No position
			// follows, so the walk gives the spot up again later.
			rule, frame := s.next(2 * time.Second)
			if _, walk := frame.(botwire.ClientMoveBackwardToLocation); !walk || rule != "spot" {
				t.Fatalf("rule %q sent %T, want the spot rule's walk", rule, frame)
			}
			if got := s.d.Bot().Status().Spot; got != tt.want {
				t.Fatalf("holds spot %q, want %q", got, tt.want)
			}
		})
	}
}
