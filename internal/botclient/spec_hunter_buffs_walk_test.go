package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Features: buffs, spots.
//
// The hunter drinks its buff potion at its spot, not on the walk to it: no
// potion goes out while it walks, and one does once it arrives.
func TestSpecHunterBuffPotionWaitsForItsSpot(t *testing.T) {
	cfg := onSpots(t, spotAt("near", 700, 18, 22))
	botclient.SetBuffPotions(cfg.Travel,
		map[int32]datapack.EtcItem{alacrity: {Kind: datapack.EtcPotion, Skills: []datapack.SkillRef{{ID: alacritySkill, Level: 1}}}},
		map[datapack.SkillRef]datapack.Skill{{ID: alacritySkill, Level: 1}: {Effects: []datapack.Effect{{Name: "Buff", StackType: "attack_time_down", StackOrder: 1, Time: 1200}}}})
	s := newHunter(t, cfg, botclient.ItemList{Items: []botclient.Item{{ObjectID: alacrityObj, TemplateID: alacrity, Count: 4}}})
	s.walksToSpot(700)
	if got := countFrames[botwire.ClientUseItem](s.framesFor(4 * time.Second)); got != 0 {
		t.Fatalf("%d potions drunk on the walk to the spot", got)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
	s.want(5*time.Second, "buffpotion", botwire.ClientUseItem{ObjectID: alacrityObj})
}
