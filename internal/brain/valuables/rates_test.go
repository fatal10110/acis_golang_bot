package valuables

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSpecFirstAskFollowsDropRates (#1556): the ask of an item follows its
// rarity, which follows the supply the server's drop rates make: a mob that
// drops the sword 3 times an hour at rate 1 drops it 300 times at the live
// server's item rate 100, so the sword is less rare (R 2 lower) and asks for less.
// The stock rates, and a run with no spot registry, ask the rate 1 price.
func TestSpecFirstAskFollowsDropRates(t *testing.T) {
	const mob = int32(20100)
	r := newRig(t)
	r.persona.Valuables.CommonSupply, r.persona.Valuables.AskPerRarity, r.persona.Valuables.MaxAsk, r.persona.Valuables.RMax = 1000, 10, 1000, 10
	r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{mob: {ID: mob, Drops: []datapack.DropCategory{
			{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: sword, Min: 1, Max: 1, Chance: 10}}},
		}}},
		Prices: map[int32]int32{sword: 136000},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "m", AIType: "default_maker", Spawns: []datapack.Spawn{
			{NPCID: mob, Total: 1, Respawn: time.Minute},
		}}}},
	}, botclient.DefaultSupplyConfig())
	ask := func(supply float64) int64 {
		rarity := math.Log10(1000 / supply)
		return int64(math.Ceil(136000 * (100 + 10*rarity) / 100))
	}
	stock := r.v.firstAsk(swordKey())
	if want := ask(3); stock != want {
		t.Fatalf("no registry: first ask %d, want %d (S 3)", stock, want)
	}
	r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	if got := r.v.firstAsk(swordKey()); got != stock {
		t.Errorf("stock rates: first ask %d, want %d", got, stock)
	}
	r.cfg.Spots.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	live := r.v.firstAsk(swordKey())
	if want := ask(300); live != want {
		t.Errorf("live rates: first ask %d, want %d (S 300)", live, want)
	}
	if live >= stock {
		t.Errorf("live ask %d is not under the stock one %d", live, stock)
	}
	// The valuable test reads the same score: a score floor between the two.
	r.persona.Valuables.ValueMin = 400000
	r.cfg.Spots.SetDropRates(botclient.DefaultDropRates())
	if !r.v.template(sword, 0) {
		t.Error("stock rates: the sword is no valuable")
	}
	r.cfg.Spots.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if r.v.template(sword, 0) {
		t.Error("live rates: the sword, rolled 100 times as often, is still a valuable")
	}
	r.cfg.Spots.SetDropRates(botclient.DefaultDropRates())
	if got := r.v.firstAsk(swordKey()); got != stock {
		t.Errorf("back at the stock rates: first ask %d, want %d", got, stock)
	}
}
