package botclient

import (
	"maps"
	"slices"
	"testing"
)

// TestPresentBrainIgnoresDropRates (#1549): the present brain prices its spots
// and hunts at RateDropItems 1 whatever rates the registry holds: the rates are
// the new brain's (RatedKillValues), so the present brain's spot values, earn
// rate and claim order at the live server's rates are those at the stock ones,
// bit for bit.
func TestPresentBrainIgnoresDropRates(t *testing.T) {
	for _, spoiler := range []bool{false, true} {
		b := newValueBrain(t, valueNPCs(), valueSpots()...)
		b.world.Self.Level = 40
		if spoiler {
			b.world.Self.ClassID = DwarvenFighter.ID
			b.world.Skills[SkillSpoil] = KnownSkill{ID: SkillSpoil, Level: 1}
			b.world.Skills[SkillSweeper] = KnownSkill{ID: SkillSweeper, Level: 1}
		}
		cands := make([]spotCand, len(b.cfg.Spots.spots))
		for i := range cands {
			d := float64(1000 + 2000*i)
			cands[i] = spotCand{i: i, d: d, line: d}
		}
		type seen struct {
			value map[int]float64
			earn  []float64
			order []int
		}
		look := func() seen {
			var s seen
			s.value = maps.Clone(b.huntValues(cands))
			for i := range b.cfg.Spots.spots {
				e, _ := b.earnRate(&b.cfg.Spots.spots[i])
				s.earn = append(s.earn, e)
			}
			s.order, _ = b.claimOrder(cands, at(0))
			return s
		}
		stock := look()
		b.cfg.Spots.SetDropRates(DropRates{Item: 100, Spoil: 1, Currency: 1000})
		live := look()
		if !maps.Equal(stock.value, live.value) || !slices.Equal(stock.earn, live.earn) || !slices.Equal(stock.order, live.order) {
			t.Errorf("spoiler %v: at the live rates the present brain sees %+v, at the stock ones %+v", spoiler, live, stock)
		}
		if stock.value[2] == 0 || stock.earn[2] == 0 {
			t.Errorf("spoiler %v: the fixture values nothing: %+v", spoiler, stock)
		}
	}
}
