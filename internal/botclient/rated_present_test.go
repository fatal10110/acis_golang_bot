package botclient

import "testing"

// TestPresentBrainValuablesIgnoreDropRates (#1556): the present brain's
// valuable test, first ask and floor score at the stock supply whatever rates
// the spot registry holds; only the new brain rates its valuables
// (RatedValueScore). The fixture's sword is dropped 3 times an hour, so at the
// live server's item rate its rated score differs from the stock one.
func TestPresentBrainValuablesIgnoreDropRates(t *testing.T) {
	const sword int32 = 7001
	b := newValueBrain(t, valueNPCs(), valueSpots()...)
	m := b.cfg.Travel
	m.prices[sword] = 136000
	m.supply = map[int32]itemSupply{sword: {perHour: 3}}
	p := DefaultValuablePolicy()
	p.CommonSupply, p.AskPerRarity, p.MaxAsk, p.RMax = 1000, 10, 1000, 10
	b.persona.Valuables = p
	key := valuableKey{template: sword}

	live := DropRates{Item: 100, Spoil: 1, Currency: 1000}
	stockV, ratedV := m.ValueScore(p, sword, 0).V(), m.RatedValueScore(live, p, sword, 0).V()
	if !(ratedV < stockV) {
		t.Fatalf("the fixture does not tell the rates apart: V %v at the stock rates, %v at the live ones", stockV, ratedV)
	}
	// The valuable test's score floor lies between the two.
	p.ValueMin = int64((stockV + ratedV) / 2)
	b.persona.Valuables = p
	type seen struct {
		valuable   bool
		ask, floor int64
	}
	look := func() seen {
		return seen{b.valuableTemplate(sword, 0), b.firstAsk(key), b.valuableFloor(key)}
	}
	stock := look()
	if !stock.valuable || stock.ask == 0 {
		t.Fatalf("the fixture asks nothing: %+v", stock)
	}
	b.cfg.Spots.SetDropRates(live)
	if got := look(); got != stock {
		t.Errorf("at the live rates the present brain sees %+v, at the stock ones %+v", got, stock)
	}
}
