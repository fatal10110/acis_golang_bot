package brain

import (
	"math/rand/v2"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestKeepPassAnswersAsKeeps compares the shop's keep pass, which reads the next
// bow's arrows and the supplies once for all the templates it is asked about,
// with Keeps asked on its own, over random bags of one bot, one after another, a
// pass a bag, in the full wiring of the shop, the gear errand, the shots and the
// use meter (#1613).
func TestKeepPassAnswersAsKeeps(t *testing.T) {
	br, s := junkRig(t)
	rng := rand.New(rand.NewPCG(1613, 2))
	templates := []int32{
		57, junkSword, junkSword2, junkBow, junkBow2, junkArrow, junkShirt, junkShot,
		junkPotion, junkEscape, junkAntidote, junkExtra, junkLoot, junkLoot + 1,
	}
	wornWeapons := []struct{ tpl, part int32 }{
		{}, {junkSword, junkRHand}, {junkSword2, junkRHand}, {junkBow, botclient.PartLRHand},
	}
	kept, not := map[int32]int{}, map[int32]int{}
	for trial := range 600 {
		br.cfg.Travel.Shadows()[junkSword2] = trial%3 == 0
		bag := []botclient.Item{junkStack(1, 57, rng.Int32N(100000))}
		if w := wornWeapons[rng.IntN(len(wornWeapons))]; w.tpl != 0 {
			bag = append(bag, junkWorn(2, w.tpl, w.part))
		}
		for i := range rng.IntN(12) {
			bag = append(bag, junkStack(100+int32(i), templates[rng.IntN(len(templates))], 1+rng.Int32N(500)))
		}
		br.world.Apply(botclient.ItemList{Items: bag}, t0)
		pass := s.KeepPass()
		for _, i := range rng.Perm(len(templates)) {
			id := templates[i]
			got, want := pass.Keeps(id), s.Keeps(id)
			if got != want {
				t.Fatalf("trial %d, bag %v: template %d kept %v by the pass, %v on its own", trial, bag, id, got, want)
			}
			if got {
				kept[id]++
			} else {
				not[id]++
			}
		}
	}
	// Both answers came up where the pass's reads decide them: the arrows of a
	// carried bow, and the supplies.
	if kept[junkArrow] == 0 || not[junkArrow] == 0 {
		t.Errorf("the arrows were kept %d and not kept %d times, want both", kept[junkArrow], not[junkArrow])
	}
	if kept[junkExtra] == 0 || kept[junkLoot] != 0 {
		t.Errorf("the extra supply was kept %d times and the loot %d times, want more than none and none", kept[junkExtra], kept[junkLoot])
	}
}
