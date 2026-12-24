package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNewAcceptsTheStoreLivePersonas: New builds the brain of each persona the store's and the
// valuables' live scenarios play on the new brain (part of #1164) with the config their helpers
// set (the travel map, the store registry, the ad board), as a session does (Session): the
// scenarios' own personas over DefaultPersona, no persona of their own. A refused persona would
// end the bot after its login (botclient.ErrBrainRefused).
func TestNewAcceptsTheStoreLivePersonas(t *testing.T) {
	merchant := botclient.DefaultPersona()
	merchant.Role = botclient.RoleDamage
	merchant.Valuables = botclient.DefaultValuablePolicy()
	merchant.Store.Budget = 500000

	storeBot := botclient.DefaultPersona()
	storeBot.LearnSkills, storeBot.Trainers = map[int32][]int32{}, map[int32][]int32{}
	storeBot.Shop, storeBot.Gear, storeBot.Newbie = botclient.ShopPolicy{}, botclient.GearPolicy{Classes: []botclient.GearClass{}}, botclient.NewbiePolicy{}
	storeBot.IdleChance = 0
	storeBot.Store.Budget = 500000

	valuables := storeBot
	valuables.Role = botclient.RoleDamage
	valuables.Gear = botclient.DefaultPersona().Gear
	valuables.Gear.Buy = false
	valuables.Market, valuables.Supply = botclient.MarketPolicy{}, botclient.SupplyPolicy{}
	valuables.Store.Budget = 0
	valuables.Valuables = botclient.DefaultValuablePolicy()

	cpBuyer := botclient.DefaultPersona()
	cpBuyer.IdleChance = 0
	cpBuyer.Shop.Reach, cpBuyer.Gear.Buy = 0, false
	cpBuyer.Potions, cpBuyer.Supply.Escapes = nil, 0
	cpBuyer.PvP = botclient.PvPPolicy{FightFlagged: true, CPStock: 10, KeepCPPotions: true}

	// TestLiveBuyStoreSale's seller: no CP stock.
	skinSeller := botclient.DefaultPersona()
	skinSeller.IdleChance = 0
	skinSeller.Shop.Reach, skinSeller.Gear.Buy = 0, false

	// TestLiveStoreClosesOnFollow's commander wraps the persona (commandedBy).
	auth := botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{7}, Clock: botclient.SystemClock{}})
	commanded := auth.Hooks(storeBot)

	for name, p := range map[string]botclient.Persona{
		"DefaultPersona":          botclient.DefaultPersona(),
		"the merchant":            merchant,
		"the store bot":           storeBot,
		"the valuables":           valuables,
		"the CP buyer":            cpBuyer,
		"the skin seller":         skinSeller,
		"the commanded store bot": commanded,
	} {
		if err := Supports(p); err != nil {
			t.Errorf("Supports(%s) = %v, want nil", name, err)
			continue
		}
		cfg := botclient.BrainConfig{Persona: p}
		if name == "the commanded store bot" {
			cfg.Authority = auth
		}
		cfg.Travel = botclient.NewTravelMap(valuablesData(), botclient.DefaultSupplyConfig())
		cfg.Stores = botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
		cfg.Ads = botclient.NewAdBoard(botclient.DefaultAdRegionGap, botclient.DefaultAdProcessPerHour)
		w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
		if _, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil {
			t.Errorf("New(%s) = %v, want nil", name, err)
		}
		if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
			t.Errorf("Session(%s) = %v, %v, want a brain", name, sb, err)
		}
	}
}
