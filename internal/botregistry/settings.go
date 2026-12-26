package botregistry

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// ErrSetting reports a setting the panel refuses: a value out of its flag's
// bounds, a party band over the party max spread, a party xp cutoff the
// server does not name, or party weights botparty.ParseWeights refuses.
var ErrSetting = errors.New("setting refused")

// Applies is when a changed setting takes effect.
type Applies string

const (
	// AppliesNow takes effect at once.
	AppliesNow Applies = "now"
	// AppliesNextSession takes effect on each bot's next session.
	AppliesNextSession Applies = "next_session"
	// AppliesNewSpawns bounds the spawns from now on; no bot online is
	// logged out.
	AppliesNewSpawns Applies = "new_spawns"
	// AppliesNewStores bounds the stores opened from now on; no open store
	// is closed.
	AppliesNewStores Applies = "new_stores"
)

// Settings are the `bots ui` flags the panel may change while the bots run
// (#855). Each field is its flag's value; nil is unset. In the registry file
// a set field is a value the panel saved, which wins over the flag, given or
// default: the flag only seeds a setting the panel never saved. Nothing
// secret is ever a setting.
type Settings struct {
	// Commanders are the object ids of the GMs who command the bots by
	// whisper with no database check (-commanders), sorted, each once.
	Commanders *[]int32 `json:"commanders,omitempty"`
	// GMMinLevel is the access level from which a character commands the
	// bots, 0 for the server's isGM levels (-gm-min-level); it applies with
	// a database only.
	GMMinLevel *int64 `json:"gm_min_level,omitempty"`
	// MaxOnline bounds the bots online at once (-max-online).
	MaxOnline *int64 `json:"max_online,omitempty"`
	// ServitorLines is every bot's persona switch ServitorLines
	// (-servitor-lines).
	ServitorLines *bool `json:"servitor_lines,omitempty"`
	// PresetBrains names the brain of the presets it lists, in its text form
	// (-preset-brains; ParsePresetBrains: "preset=present" or "preset=new"
	// entries, empty for none). A bot takes it on its next run; -brain
	// overrides it.
	PresetBrains    *string `json:"preset_brains,omitempty"`
	StoreBudget     *int64  `json:"store_budget,omitempty"`
	ValuablesBudget *int64  `json:"valuables_budget,omitempty"`
	WorkshopBudget  *int64  `json:"workshop_budget,omitempty"`
	StoresPerTown   *int64  `json:"stores_per_town,omitempty"`
	StoreSpacing    *int64  `json:"store_spacing,omitempty"`
	AdsPerHour      *int64  `json:"ads_per_hour,omitempty"`
	// AdRegionGapMS is -ad-region-gap in milliseconds.
	AdRegionGapMS *int64 `json:"ad_region_gap_ms,omitempty"`
	// PartyBand and PartyMaxSpread are the party organizer's Band and
	// MaxSpread (-party-band, -party-max-spread; botparty.Policy): the
	// supervisor's party pass reads them from its next pass (#1006). Within
	// a setting's bounds a pair with the band over the spread is refused
	// still (botparty.CheckSpread).
	PartyBand      *int64 `json:"party_band,omitempty"`
	PartyMaxSpread *int64 `json:"party_max_spread,omitempty"`
	// PartyXPCutoff is the party organizer's XPCutoff in its text form
	// (-party-xp-cutoff; botparty.ParseXPCutoff: none, auto, level N or
	// percentage P): the supervisor's party pass reads it from its next pass
	// (#1007).
	PartyXPCutoff *string `json:"party_xp_cutoff,omitempty"`
	// PartyWeights are the party organizer's Weights in their text form
	// (-party-weights; botparty.ParseWeights: "preset=weight" entries,
	// "role:role=factor" optional): the supervisor's party pass reads them
	// from its next pass (#1008).
	PartyWeights *string `json:"party_weights,omitempty"`
	// KillFalloffGap and KillFalloffFactor are the game server's kill exp
	// falloff (-kill-falloff-gap, -kill-falloff-factor;
	// botclient.KillFalloff): a wide bot party's leader prices its spots by
	// them from its next spot pick (#1039).
	KillFalloffGap    *int64   `json:"kill_falloff_gap,omitempty"`
	KillFalloffFactor *float64 `json:"kill_falloff_factor,omitempty"`
	// DemandWeight, DemandHold, DemandCooldown and DemandKeep are the
	// demand hunt's settings (-demand-weight, -demand-hold,
	// -demand-cooldown, -demand-keep; botclient.DemandSettings, DH1, DH6),
	// the hold, the cooldown and the keep in whole minutes: the bots read
	// them from their next spot pick and demand check.
	DemandWeight   *float64 `json:"demand_weight,omitempty"`
	DemandHold     *int64   `json:"demand_hold,omitempty"`
	DemandCooldown *int64   `json:"demand_cooldown,omitempty"`
	DemandKeep     *int64   `json:"demand_keep,omitempty"`
	// DropRateItems, DropRateSpoil and DropRateCurrency are the game
	// server's drop rates (-drop-rate-items, -drop-rate-spoil,
	// -drop-rate-currency; botclient.DropRates, server.properties
	// RateDropItems, RateDropSpoil, RateDropCurrency): each 0 to
	// botclient.DropRateMax. The new brain prices its drops, spots and
	// valuables by them from its next decision; the present brain stays at
	// rate 1. A field never saved is nil, so the run's flag stays in effect.
	DropRateItems    *float64 `json:"drop_rate_items,omitempty"`
	DropRateSpoil    *float64 `json:"drop_rate_spoil,omitempty"`
	DropRateCurrency *float64 `json:"drop_rate_currency,omitempty"`
	// DemandParties and DemandMargin are the demand parties' settings
	// (-demand-parties, -demand-margin; botparty.Demand, DH5): at most so
	// many at once, 0 none, and the percent an order's worth an hour beats
	// its members' earnings by. The organizer reads them, with demand_hold
	// and demand_cooldown, from its next pass.
	DemandParties *int64 `json:"demand_parties,omitempty"`
	DemandMargin  *int64 `json:"demand_margin,omitempty"`
	// RecipeDrive is the recipe drive's setting (-recipe-drive; botparty.Drive,
	// #1552): how many new-brain bots at most hunt the recipes of Create Item
	// 4 armor that fewer than two workshops know, 0 none. The organizer reads
	// it from its next pass.
	RecipeDrive *int64 `json:"recipe_drive,omitempty"`
}

// Setting describes one field of Settings: its name in the API and the
// registry file, its flag, when a change applies and, for a number, its
// flag's bounds.
type Setting struct {
	Name    string
	Flag    string
	Applies Applies
	// Min and Max bound a number setting; both 0 for the others.
	Min, Max int64
	// num points at a number setting's field, nil for the others.
	num func(*Settings) **int64
}

// maxGapMS is the longest -ad-region-gap in milliseconds a time.Duration
// holds.
const maxGapMS = math.MaxInt64 / int64(time.Millisecond)

// settingList is every setting, in the panel's order. The bounds are the
// flags' (cmd/bots); a count capped at math.MaxInt32 is past any use.
var settingList = []Setting{
	{Name: "commanders", Flag: "commanders", Applies: AppliesNow},
	{Name: "gm_min_level", Flag: "gm-min-level", Applies: AppliesNow, Min: 0, Max: 8, num: func(s *Settings) **int64 { return &s.GMMinLevel }},
	{Name: "max_online", Flag: "max-online", Applies: AppliesNewSpawns, Min: 1, Max: math.MaxInt32, num: func(s *Settings) **int64 { return &s.MaxOnline }},
	{Name: "servitor_lines", Flag: "servitor-lines", Applies: AppliesNextSession},
	{Name: "preset_brains", Flag: "preset-brains", Applies: AppliesNextSession},
	{Name: "store_budget", Flag: "store-budget", Applies: AppliesNextSession, Min: 1, Max: math.MaxInt64, num: func(s *Settings) **int64 { return &s.StoreBudget }},
	{Name: "valuables_budget", Flag: "valuables-budget", Applies: AppliesNextSession, Min: 1, Max: math.MaxInt64, num: func(s *Settings) **int64 { return &s.ValuablesBudget }},
	{Name: "workshop_budget", Flag: "workshop-budget", Applies: AppliesNextSession, Min: 1, Max: math.MaxInt64, num: func(s *Settings) **int64 { return &s.WorkshopBudget }},
	{Name: "stores_per_town", Flag: "stores-per-town", Applies: AppliesNewStores, Min: 1, Max: math.MaxInt32, num: func(s *Settings) **int64 { return &s.StoresPerTown }},
	{Name: "store_spacing", Flag: "store-spacing", Applies: AppliesNewStores, Min: 0, Max: math.MaxInt32, num: func(s *Settings) **int64 { return &s.StoreSpacing }},
	{Name: "ads_per_hour", Flag: "ads-per-hour", Applies: AppliesNow, Min: 1, Max: math.MaxInt32, num: func(s *Settings) **int64 { return &s.AdsPerHour }},
	{Name: "ad_region_gap_ms", Flag: "ad-region-gap", Applies: AppliesNow, Min: botclient.MinAdRegionGap.Milliseconds(), Max: maxGapMS, num: func(s *Settings) **int64 { return &s.AdRegionGapMS }},
	{Name: "party_band", Flag: "party-band", Applies: AppliesNow, Min: 0, Max: botparty.SpreadLimit, num: func(s *Settings) **int64 { return &s.PartyBand }},
	{Name: "party_max_spread", Flag: "party-max-spread", Applies: AppliesNow, Min: 0, Max: botparty.SpreadLimit, num: func(s *Settings) **int64 { return &s.PartyMaxSpread }},
	{Name: "party_xp_cutoff", Flag: "party-xp-cutoff", Applies: AppliesNow},
	{Name: "party_weights", Flag: "party-weights", Applies: AppliesNow},
	{Name: "kill_falloff_gap", Flag: "kill-falloff-gap", Applies: AppliesNow, Min: 0, Max: math.MaxInt64, num: func(s *Settings) **int64 { return &s.KillFalloffGap }},
	{Name: "kill_falloff_factor", Flag: "kill-falloff-factor", Applies: AppliesNow},
	{Name: "demand_weight", Flag: "demand-weight", Applies: AppliesNow},
	{Name: "drop_rate_items", Flag: "drop-rate-items", Applies: AppliesNow},
	{Name: "drop_rate_spoil", Flag: "drop-rate-spoil", Applies: AppliesNow},
	{Name: "drop_rate_currency", Flag: "drop-rate-currency", Applies: AppliesNow},
	{Name: "demand_hold", Flag: "demand-hold", Applies: AppliesNow, Min: 1, Max: maxDemandMinutes, num: func(s *Settings) **int64 { return &s.DemandHold }},
	{Name: "demand_cooldown", Flag: "demand-cooldown", Applies: AppliesNow, Min: 0, Max: maxDemandMinutes, num: func(s *Settings) **int64 { return &s.DemandCooldown }},
	{Name: "demand_keep", Flag: "demand-keep", Applies: AppliesNow, Min: 0, Max: maxDemandMinutes, num: func(s *Settings) **int64 { return &s.DemandKeep }},
	{Name: "demand_parties", Flag: "demand-parties", Applies: AppliesNow, Min: 0, Max: botparty.DemandPartiesLimit, num: func(s *Settings) **int64 { return &s.DemandParties }},
	{Name: "demand_margin", Flag: "demand-margin", Applies: AppliesNow, Min: 0, Max: botparty.DemandMarginLimit, num: func(s *Settings) **int64 { return &s.DemandMargin }},
	{Name: "recipe_drive", Flag: "recipe-drive", Applies: AppliesNow, Min: 0, Max: botparty.DriveBotsLimit, num: func(s *Settings) **int64 { return &s.RecipeDrive }},
}

// maxDemandMinutes is the longest demand hold, cooldown or keep in minutes, the
// flags' bound too (botclient.DemandSpanMax).
const maxDemandMinutes = int64(botclient.DemandSpanMax / time.Minute)

// SettingList returns every setting, in the panel's order.
func SettingList() []Setting { return slices.Clone(settingList) }

// Value is st's value in s, nil when s does not set it: an int64, a bool,
// a []int32, a string or a float64.
func (st Setting) Value(s Settings) any {
	switch {
	case st.num != nil:
		if p := *st.num(&s); p != nil {
			return *p
		}
	case st.Name == "commanders":
		if s.Commanders != nil {
			return slices.Clone(*s.Commanders)
		}
	case st.Name == "servitor_lines":
		if s.ServitorLines != nil {
			return *s.ServitorLines
		}
	case st.Name == "preset_brains":
		if s.PresetBrains != nil {
			return *s.PresetBrains
		}
	case st.Name == "party_xp_cutoff":
		if s.PartyXPCutoff != nil {
			return *s.PartyXPCutoff
		}
	case st.Name == "party_weights":
		if s.PartyWeights != nil {
			return *s.PartyWeights
		}
	case st.Name == "kill_falloff_factor":
		if s.KillFalloffFactor != nil {
			return *s.KillFalloffFactor
		}
	case st.Name == "drop_rate_items":
		if s.DropRateItems != nil {
			return *s.DropRateItems
		}
	case st.Name == "drop_rate_spoil":
		if s.DropRateSpoil != nil {
			return *s.DropRateSpoil
		}
	case st.Name == "drop_rate_currency":
		if s.DropRateCurrency != nil {
			return *s.DropRateCurrency
		}
	case st.Name == "demand_weight":
		if s.DemandWeight != nil {
			return *s.DemandWeight
		}
	}
	return nil
}

// Validate refuses a set field out of its flag's bounds, a party band over
// the party max spread when both are set, a party xp cutoff
// botparty.ParseXPCutoff refuses, party weights botparty.ParseWeights
// refuses, a kill falloff factor outside (0, 1]
// (botclient.CheckKillFalloffFactor) and a demand weight outside [0, 100]
// (botclient.CheckDemandWeight), with ErrSetting.
func (s Settings) Validate() error {
	for _, st := range settingList {
		if st.num == nil {
			continue
		}
		if p := *st.num(&s); p != nil && (*p < st.Min || *p > st.Max) {
			return fmt.Errorf("%w: %s %d: want %d to %d", ErrSetting, st.Name, *p, st.Min, st.Max)
		}
	}
	if s.Commanders != nil {
		for _, id := range *s.Commanders {
			if id <= 0 {
				return fmt.Errorf("%w: commanders: object id %d: want a positive number", ErrSetting, id)
			}
		}
	}
	if s.PresetBrains != nil {
		if _, err := ParsePresetBrains(*s.PresetBrains); err != nil {
			return fmt.Errorf("%w: %w", ErrSetting, err)
		}
	}
	if s.PartyXPCutoff != nil {
		if _, err := botparty.ParseXPCutoff(*s.PartyXPCutoff); err != nil {
			return fmt.Errorf("%w: %w", ErrSetting, err)
		}
	}
	if s.PartyWeights != nil {
		if _, err := botparty.ParseWeights(*s.PartyWeights); err != nil {
			return fmt.Errorf("%w: %w", ErrSetting, err)
		}
	}
	if s.KillFalloffFactor != nil {
		if err := botclient.CheckKillFalloffFactor(*s.KillFalloffFactor); err != nil {
			return fmt.Errorf("%w: %w", ErrSetting, err)
		}
	}
	if s.DemandWeight != nil {
		if err := botclient.CheckDemandWeight(*s.DemandWeight); err != nil {
			return fmt.Errorf("%w: %w", ErrSetting, err)
		}
	}
	for _, r := range []struct {
		name string
		v    *float64
	}{{"drop_rate_items", s.DropRateItems}, {"drop_rate_spoil", s.DropRateSpoil}, {"drop_rate_currency", s.DropRateCurrency}} {
		// Each set field on its own: an unset one is no rate of 1.
		if r.v != nil && !(*r.v >= 0 && *r.v <= botclient.DropRateMax) {
			return fmt.Errorf("%w: %s %s: want 0 to %g", ErrSetting, r.name, strconv.FormatFloat(*r.v, 'g', -1, 64), botclient.DropRateMax)
		}
	}
	return s.checkParty()
}

// checkParty refuses a party band over the party max spread, both set, with
// ErrSetting.
func (s Settings) checkParty() error {
	if s.PartyBand == nil || s.PartyMaxSpread == nil {
		return nil
	}
	if err := botparty.CheckSpread(*s.PartyBand, *s.PartyMaxSpread); err != nil {
		return fmt.Errorf("%w: %w", ErrSetting, err)
	}
	return nil
}

// partyPolicy returns p with every party setting s sets in place of its
// field.
func (s Settings) partyPolicy(p botparty.Policy) botparty.Policy {
	if s.PartyBand != nil {
		p.Band = int32(*s.PartyBand)
	}
	if s.PartyMaxSpread != nil {
		p.MaxSpread = int32(*s.PartyMaxSpread)
	}
	if s.PartyXPCutoff != nil {
		// Validate passed it.
		if x, err := botparty.ParseXPCutoff(*s.PartyXPCutoff); err == nil {
			p.XPCutoff = x
		}
	}
	if s.PartyWeights != nil {
		// Validate passed them.
		if w, err := botparty.ParseWeights(*s.PartyWeights); err == nil {
			p.Weights = w
		}
	}
	if s.DemandParties != nil {
		p.Demand.Parties = int(*s.DemandParties)
	}
	if s.DemandMargin != nil {
		p.Demand.Margin = *s.DemandMargin
	}
	if s.RecipeDrive != nil {
		p.Drive.Bots = int(*s.RecipeDrive)
	}
	if s.DemandHold != nil {
		p.Demand.Hold = time.Duration(*s.DemandHold) * time.Minute
	}
	if s.DemandCooldown != nil {
		p.Demand.Cooldown = time.Duration(*s.DemandCooldown) * time.Minute
	}
	return p
}

// Merge returns s with every field over sets taken from over. The result
// shares no memory with either.
func (s Settings) Merge(over Settings) Settings {
	out := Settings{}
	for _, st := range settingList {
		if st.num == nil {
			continue
		}
		if p := pick(*st.num(&s), *st.num(&over)); p != nil {
			v := *p
			*st.num(&out) = &v
		}
	}
	if ids := pick(s.Commanders, over.Commanders); ids != nil {
		c := commanderList(*ids)
		out.Commanders = &c
	}
	if b := pick(s.ServitorLines, over.ServitorLines); b != nil {
		v := *b
		out.ServitorLines = &v
	}
	if x := pick(s.PresetBrains, over.PresetBrains); x != nil {
		v := *x
		// The text ParsePresetBrains reads, in its one form.
		if b, err := ParsePresetBrains(v); err == nil {
			v = b.String()
		}
		out.PresetBrains = &v
	}
	if x := pick(s.PartyXPCutoff, over.PartyXPCutoff); x != nil {
		v := *x
		// The text ParseXPCutoff reads, in its one form ("Level  20" is
		// "level 20").
		if c, err := botparty.ParseXPCutoff(v); err == nil {
			v = c.String()
		}
		out.PartyXPCutoff = &v
	}
	if x := pick(s.PartyWeights, over.PartyWeights); x != nil {
		v := *x
		// The text ParseWeights reads, in its one form.
		if w, err := botparty.ParseWeights(v); err == nil {
			v = w.String()
		}
		out.PartyWeights = &v
	}
	if f := pick(s.KillFalloffFactor, over.KillFalloffFactor); f != nil {
		v := *f
		out.KillFalloffFactor = &v
	}
	if f := pick(s.DemandWeight, over.DemandWeight); f != nil {
		v := *f
		out.DemandWeight = &v
	}
	if f := pick(s.DropRateItems, over.DropRateItems); f != nil {
		v := *f
		out.DropRateItems = &v
	}
	if f := pick(s.DropRateSpoil, over.DropRateSpoil); f != nil {
		v := *f
		out.DropRateSpoil = &v
	}
	if f := pick(s.DropRateCurrency, over.DropRateCurrency); f != nil {
		v := *f
		out.DropRateCurrency = &v
	}
	return out
}

// pick is over when set, else base.
func pick[T any](base, over *T) *T {
	if over != nil {
		return over
	}
	return base
}

// commanderList is ids sorted, each once, never nil.
func commanderList(ids []int32) []int32 {
	c := append([]int32{}, ids...)
	slices.Sort(c)
	return slices.Compact(c)
}

// changes calls fn for every setting whose value differs between old and
// next, with both values (nil when unset).
func changes(old, next Settings, fn func(st Setting, was, now any)) {
	for _, st := range settingList {
		was, now := st.Value(old), st.Value(next)
		if !reflect.DeepEqual(was, now) {
			fn(st, was, now)
		}
	}
}

// Settings returns the settings the panel saved (SetSettings): a field it
// never saved is unset.
func (r *Registry) Settings() Settings { return Settings{}.Merge(r.data.Settings) }

// SetSettings keeps s as the settings the panel saved, for the next start.
// A value out of its flag's bounds is ErrSetting, and nothing is kept.
func (r *Registry) SetSettings(s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	s = Settings{}.Merge(s)
	if reflect.DeepEqual(s, r.data.Settings) {
		return nil
	}
	r.data.Settings = s
	return r.save()
}

// StartSettings returns the settings a start runs with: flags, the flags'
// values, with every setting the panel saved in place of its flag's. A
// saved value wins over a flag given on the command line (explicit) too,
// and a Warn names the value used.
func (r *Registry) StartSettings(flags Settings, explicit func(flag string) bool, log *slog.Logger) Settings {
	saved := r.Settings()
	flags = Settings{}.Merge(flags)
	changes(flags, flags.Merge(saved), func(st Setting, was, now any) {
		if explicit(st.Flag) {
			log.Warn("flag overridden by the panel's saved setting", "flag", st.Flag, "flag_value", was, "used", now)
		}
	})
	return flags.Merge(saved)
}
