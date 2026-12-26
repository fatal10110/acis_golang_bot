package main

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// flagSettings are the values of the panel's settings' flags (#855).
func (o uiOptions) flagSettings() botregistry.Settings {
	ids := append([]int32{}, o.gm.commanders...)
	servitorLines, xpCutoff, weights, factor, demand := o.servitorLines, o.party.xpCutoff, o.party.weights, o.party.falloffFactor, o.party.demandWeight
	items, spoil, currency := o.party.dropItems, o.party.dropSpoil, o.party.dropCurrency
	presetBrains := o.presetBrains
	num := func(v int64) *int64 { return &v }
	return botregistry.Settings{
		Commanders:        &ids,
		GMMinLevel:        num(int64(o.gm.minLevel)),
		MaxOnline:         num(int64(o.maxOnline)),
		ServitorLines:     &servitorLines,
		PresetBrains:      &presetBrains,
		StoreBudget:       num(o.store.budget),
		ValuablesBudget:   num(o.store.valuablesBudget),
		WorkshopBudget:    num(o.store.workshopBudget),
		StoresPerTown:     num(int64(o.store.perTown)),
		StoreSpacing:      num(int64(o.store.spacing)),
		AdsPerHour:        num(int64(o.store.adsPerHour)),
		AdRegionGapMS:     num(o.store.adRegionGap.Milliseconds()),
		PartyBand:         num(int64(o.party.band)),
		PartyMaxSpread:    num(int64(o.party.maxSpread)),
		PartyXPCutoff:     &xpCutoff,
		PartyWeights:      &weights,
		KillFalloffGap:    num(o.party.falloffGap),
		KillFalloffFactor: &factor,
		DemandWeight:      &demand,
		DropRateItems:     &items,
		DropRateSpoil:     &spoil,
		DropRateCurrency:  &currency,
		DemandHold:        num(int64(o.party.demandHold / time.Minute)),
		DemandCooldown:    num(int64(o.party.demandCooldown / time.Minute)),
		DemandKeep:        num(int64(o.party.demandKeep / time.Minute)),
		DemandParties:     num(int64(o.party.demandParties)),
		DemandMargin:      num(o.party.demandMargin),
		RecipeDrive:       num(int64(o.party.recipeDrive)),
	}
}

// useSettings sets o's flag values to s, the settings the start runs with
// (botregistry.Registry.StartSettings), every field set.
func (o *uiOptions) useSettings(s botregistry.Settings) {
	o.gm.commanders = slices.Clone(*s.Commanders)
	o.gm.minLevel = int(*s.GMMinLevel)
	o.maxOnline = int(*s.MaxOnline)
	o.servitorLines = *s.ServitorLines
	o.presetBrains = *s.PresetBrains
	o.store.budget, o.store.valuablesBudget, o.store.workshopBudget = *s.StoreBudget, *s.ValuablesBudget, *s.WorkshopBudget
	o.store.perTown, o.store.spacing = int(*s.StoresPerTown), int(*s.StoreSpacing)
	o.store.adsPerHour, o.store.adRegionGap = int(*s.AdsPerHour), time.Duration(*s.AdRegionGapMS)*time.Millisecond
	o.party.band, o.party.maxSpread, o.party.xpCutoff = int(*s.PartyBand), int(*s.PartyMaxSpread), *s.PartyXPCutoff
	o.party.weights = *s.PartyWeights
	o.party.falloffGap, o.party.falloffFactor = *s.KillFalloffGap, *s.KillFalloffFactor
	o.party.demandWeight = *s.DemandWeight
	o.party.dropItems, o.party.dropSpoil, o.party.dropCurrency = *s.DropRateItems, *s.DropRateSpoil, *s.DropRateCurrency
	o.party.demandHold, o.party.demandCooldown = time.Duration(*s.DemandHold)*time.Minute, time.Duration(*s.DemandCooldown)*time.Minute
	o.party.demandKeep = time.Duration(*s.DemandKeep) * time.Minute
	o.party.demandParties, o.party.demandMargin = int(*s.DemandParties), *s.DemandMargin
	o.party.recipeDrive = int(*s.RecipeDrive)
}

// checkStartParty refuses the band and spread the start runs with, after
// useSettings, and says a saved panel setting may be one side of the pair:
// a saved band with a given -party-max-spread (or the reverse) is checked
// only here.
func (o *uiOptions) checkStartParty() error {
	if err := o.party.validate(); err != nil {
		return fmt.Errorf("%w (with the panel's saved settings, which win over their flags: change the saved value on the Settings page or in bots.json)", err)
	}
	return nil
}

// liveSettings applies the panel's settings while the bots run (#855):
// the commanders and minimum level to the authority, the store limits to
// the store registry, the ad limits to the ad board and the kill falloff,
// the drop rates and the demand hunt's settings to the spot registry, each under its own lock, and the values each bot reads
// when its next session starts, which mu owns. The online cap and the party
// band, spread, xp cutoff and weights are the supervisor's own.
type liveSettings struct {
	auth *botclient.Authority
	// stores and spots are nil without -datapack.
	stores *botclient.StoreRegistry
	spots  *botclient.SpotRegistry
	ads    *botclient.AdBoard

	mu      sync.Mutex
	session sessionSettings
}

// newLiveSettings is the run's liveSettings: the shared pieces its settings
// reach.
func newLiveSettings(auth *botclient.Authority, sh shared) *liveSettings {
	return &liveSettings{auth: auth, stores: sh.stores, spots: sh.spots, ads: sh.ads}
}

// sessionSettings are the settings a bot reads when its session starts.
type sessionSettings struct {
	storeBudget, workshopBudget, valuablesBudget int64
	servitorLines                                bool
	// presetBrains is replaced whole and never written to.
	presetBrains botregistry.PresetBrains
}

// apply is the supervisor's botregistry.Config.ApplySettings: s has every
// field set, each in its flag's bounds.
func (l *liveSettings) apply(s botregistry.Settings) error {
	// Those that can refuse go first, so a refusal changes nothing.
	var named botregistry.PresetBrains
	if s.PresetBrains != nil {
		var err error
		if named, err = botregistry.ParsePresetBrains(*s.PresetBrains); err != nil {
			return fmt.Errorf("%w: %w", botregistry.ErrSetting, err)
		}
		if err := checkPresetBrains(named); err != nil {
			return fmt.Errorf("%w: %w", botregistry.ErrSetting, err)
		}
	}
	if err := l.ads.SetLimits(time.Duration(*s.AdRegionGapMS)*time.Millisecond, int(*s.AdsPerHour)); err != nil {
		return err
	}
	l.auth.SetCommanders(*s.Commanders)
	l.auth.SetMinLevel(int32(*s.GMMinLevel))
	if l.stores != nil {
		l.stores.SetLimits(int(*s.StoresPerTown), int32(*s.StoreSpacing))
	}
	if l.spots != nil {
		l.spots.SetKillFalloff(botclient.KillFalloff{Gap: *s.KillFalloffGap, Factor: *s.KillFalloffFactor})
		l.spots.SetDropRates(botclient.DropRates{Item: *s.DropRateItems, Spoil: *s.DropRateSpoil, Currency: *s.DropRateCurrency})
		l.spots.SetDemand(botclient.DemandSettings{
			Weight: *s.DemandWeight, Hold: time.Duration(*s.DemandHold) * time.Minute, Cooldown: time.Duration(*s.DemandCooldown) * time.Minute,
			Keep: time.Duration(*s.DemandKeep) * time.Minute,
		})
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.session = sessionSettings{
		storeBudget: *s.StoreBudget, workshopBudget: *s.WorkshopBudget, valuablesBudget: *s.ValuablesBudget,
		servitorLines: *s.ServitorLines, presetBrains: named,
	}
	return nil
}

// presetBrains is the preset_brains setting in effect.
func (l *liveSettings) presetBrains() botregistry.PresetBrains {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.session.presetBrains
}

// onSession sets sh's per-session values to the settings in effect, for a
// session starting now.
func (l *liveSettings) onSession(sh *shared) {
	l.mu.Lock()
	defer l.mu.Unlock()
	sh.storeBudget, sh.workshopBudget, sh.valuablesBudget = l.session.storeBudget, l.session.workshopBudget, l.session.valuablesBudget
	sh.servitorLines = l.session.servitorLines
}
