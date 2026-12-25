package valuables

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSpecByScoreFollowsDropRates (#1556): the order the ads and the rounds
// name the entries in is the order of their score, which follows the supply
// the server's drop rates make. At equal worth the sword, dropped (S 3), is
// rarer than the wand, spoiled (S 6 after the spoil weight), so the sword
// leads at the stock rates; at the live server's item rate 100 the sword's S is
// 300 and the wand leads. The item rate never reorders two DROP items; a DROP
// item against a SPOIL one it does.
func TestSpecByScoreFollowsDropRates(t *testing.T) {
	const mobDrop, mobSpoil = int32(20100), int32(20101)
	cat := func(kind datapack.DropKind, item int32, chance float64) []datapack.DropCategory {
		return []datapack.DropCategory{{Kind: kind, Chance: 100, Drops: []datapack.Drop{{ItemID: item, Min: 1, Max: 1, Chance: chance}}}}
	}
	spawn := func(npc int32) *datapack.Maker {
		return &datapack.Maker{Name: "m", AIType: "default_maker", Spawns: []datapack.Spawn{{NPCID: npc, Total: 1, Respawn: time.Minute}}}
	}
	r := newRig(t, item(swordObj, sword), item(wandObj, wand))
	r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			mobDrop:  {ID: mobDrop, Drops: cat(datapack.DropKindDrop, sword, 10)},
			mobSpoil: {ID: mobSpoil, Drops: cat(datapack.DropKindSpoil, wand, 100)},
		},
		Prices:    map[int32]int32{sword: 136000, wand: 136000},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{spawn(mobDrop), spawn(mobSpoil)}},
	}, botclient.DefaultSupplyConfig())
	r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	p := &r.persona.Valuables
	p.CommonSupply, p.RMax = 1000, 10
	r.v.Sync(t0)
	all := func(*botclient.ValuableEntry) bool { return true }
	wandKey := botclient.NewValuableKey(wand, 0)

	stock, live := botclient.DefaultDropRates(), botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}
	m := r.cfg.Travel
	if s, w := m.RatedSupply(stock, sword), m.RatedSupply(stock, wand); !(s < w) {
		t.Fatalf("stock supplies: sword %v, wand %v, want the sword rarer", s, w)
	}
	if s, w := m.RatedSupply(live, sword), m.RatedSupply(live, wand); !(s > w) {
		t.Fatalf("live supplies: sword %v, wand %v, want the wand rarer", s, w)
	}
	if got, want := r.v.ByScore(all), []Key{swordKey(), wandKey}; !slices.Equal(got, want) {
		t.Fatalf("stock rates: order %v, want %v", got, want)
	}
	r.cfg.Spots.SetDropRates(live)
	if got, want := r.v.ByScore(all), []Key{wandKey, swordKey()}; !slices.Equal(got, want) {
		t.Errorf("live rates: order %v, want %v", got, want)
	}
	r.cfg.Spots.SetDropRates(stock)
	if got, want := r.v.ByScore(all), []Key{swordKey(), wandKey}; !slices.Equal(got, want) {
		t.Errorf("back at the stock rates: order %v, want %v", got, want)
	}
}
