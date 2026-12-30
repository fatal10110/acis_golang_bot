package multisell

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
)

// TestExchangeChooseKeepsFallback (#1704): under a worn shadow weapon the exchange's choice
// does not go out when its row takes the sword gear holds to fall back to, which the server
// could then take, and goes out with one more carried than the row takes.
func TestExchangeChooseKeepsFallback(t *testing.T) {
	const shadow int32 = 9106
	dp := dualDatapack(t)
	worn := dp.Items[artisan]
	worn.ID, worn.Duration = shadow, 120
	dp.Items[shadow] = worn
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	row := botclient.MultiSellEntry{
		ID: 1, Products: []botclient.MultiSellItem{{ItemID: dualD, Count: 1}},
		Ingredients: []botclient.MultiSellItem{in(artisan, 1), in(artisan, 1)},
	}
	sword := func(obj int32) botclient.Item { return botclient.Item{ObjectID: obj, TemplateID: artisan, Count: 1} }
	wielded := botclient.Item{ObjectID: 39, TemplateID: shadow, Count: 1, BodySlot: tm.Gear()[artisan].Part(), Equipped: true}
	for _, c := range []struct {
		name  string
		items []botclient.Item
		want  bool
	}{
		{name: "one of the two is held", items: []botclient.Item{wielded, sword(40), sword(41)}},
		{name: "one more than the row takes", items: []botclient.Item{wielded, sword(40), sword(41), sword(42)}, want: true},
		{name: "no shadow weapon, none held", items: []botclient.Item{sword(40), sword(41)}, want: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := botclient.DefaultPersona()
			p.Gear = botclient.GearPolicy{Equip: true, MaxGrade: 5}
			w := world(c.items...)
			w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: 1}
			cfg := &botclient.BrainConfig{Persona: p, Travel: tm}
			g := gear.New(gear.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Build: func() facts.Build {
				return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Weapons: []string{"SWORD"}}}}}
			}})
			m := New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Clock: &fakeClock{now: t0}, Gear: g})
			m.ex.trip = *listing()
			m.ex.trip.Page(botclient.MultiSellList{ListID: listID, Page: 1, Finished: true, Entries: []botclient.MultiSellEntry{row}})
			m.ex.offer = Offer{Item: dualD, Gear: []int32{artisan, artisan}}
			if _, ok := m.exchangeChoose(&row); ok != c.want {
				t.Fatalf("exchangeChoose = %v, want %v", ok, c.want)
			}
		})
	}
}
