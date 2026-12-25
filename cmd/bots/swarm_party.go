package main

import (
	"flag"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// partyOptions are the party organizer's flags of `bots ui` and `bots swarm`
// (#1006, #1007, #1008): its Band, MaxSpread, XPCutoff and Weights
// (botparty.Policy), the cutoff and the weights in their text forms
// (botparty.ParseXPCutoff, botparty.ParseWeights), and the server's kill
// falloff a wide bot party's leader prices its spots by (#1039;
// botclient.KillFalloff).
type partyOptions struct {
	band, maxSpread   int
	xpCutoff, weights string
	falloffGap        int64
	falloffFactor     float64
	// dropItems, dropSpoil and dropCurrency are the server's drop rates the
	// new brain prices its spots and hunts by (#1549; botclient.DropRates).
	dropItems, dropSpoil, dropCurrency float64
	// demandWeight, demandHold, demandCooldown and demandKeep are the
	// demand hunt's settings (DH1, DH6; botclient.DemandSettings).
	demandWeight                           float64
	demandHold, demandCooldown, demandKeep time.Duration
	// demandParties and demandMargin are the demand parties' settings
	// (DH5; botparty.Demand).
	demandParties int
	demandMargin  int64
	// recipeDrive is how many new-brain bots at most hunt the recipes no two
	// workshops know (#1552; botparty.Drive), 0 none.
	recipeDrive int
}

// addPartyFlags adds -party-band, -party-max-spread, -party-xp-cutoff,
// -party-weights, -kill-falloff-gap, -kill-falloff-factor and the
// -drop-rate-* flags, the default policy's, the server's stock falloff's and
// drop rates' values by default.
func addPartyFlags(fs *flag.FlagSet, p *partyOptions) {
	d, f := botparty.DefaultPolicy(), botclient.DefaultKillFalloff()
	fs.IntVar(&p.band, "party-band", int(d.Band), "most levels apart the bot members of a forming bot party may be, 0 to -party-max-spread")
	fs.IntVar(&p.maxSpread, "party-max-spread", int(d.MaxSpread), fmt.Sprintf("most levels apart the bot members of a bot party may be before it breaks (level spread), and how far below its members a party carries a stranded bot; -party-band to %d", botparty.SpreadLimit))
	fs.StringVar(&p.xpCutoff, "party-xp-cutoff", d.XPCutoff.String(), fmt.Sprintf("the game server's party exp cutoff (players.properties PartyXpCutoffMethod and its level or percent): none, auto, level N (0 to %d) or percentage P (0 to %d); no bot party is formed or kept with a bot member it leaves out of a kill's share", botparty.SpreadLimit, botparty.PercentLimit))
	fs.StringVar(&p.weights, "party-weights", d.Weights.String(), fmt.Sprintf("the bot party weights: preset=weight entries (crafter, farmer, hunter, hunter-market, hunter-party, hunter-supplies, hunter-town, merchant, pvp, support, town, workshop; 0 to %d, a preset left out weighs 0) and optional role:damage, role:healer or role:support factors (0 to %d, 1 when left out); a bot weighs its preset's weight times its role's factor, 0 is never in a bot party (a stranded bot is carried whatever it weighs), and the heavier leads and is taken first", botparty.WeightLimit, botparty.WeightLimit))
	fs.Int64Var(&p.falloffGap, "kill-falloff-gap", f.Gap, "the game server's kill exp falloff gap (server.properties KillLevelPenaltyLevelGap), 0 or more: a kill's exp falls once its killer, for a party its top member, is more than this many levels above the monster; a wide bot party's leader ranks its spots by the exp the server pays")
	fs.Float64Var(&p.falloffFactor, "kill-falloff-factor", f.Factor, "the game server's kill exp falloff factor (server.properties KillLevelPenaltyFactor), more than 0 and at most 1: each level past -kill-falloff-gap keeps this share of a kill's exp; 1 is no falloff")
	dr := botclient.DefaultDropRates()
	fs.Float64Var(&p.dropItems, "drop-rate-items", dr.Item, fmt.Sprintf("the game server's item drop rate (server.properties RateDropItems), 0 to %g: the new brain counts a DROP item as many times a kill as the server rolls its category (the rate rounded up), so a recipe scroll, a spot's items and the kills a scroll takes follow the server; 1 is the stock rate", botclient.DropRateMax))
	fs.Float64Var(&p.dropSpoil, "drop-rate-spoil", dr.Spoil, fmt.Sprintf("the game server's spoil drop rate (server.properties RateDropSpoil), 0 to %g: as -drop-rate-items for the items a spoiled kill gives", botclient.DropRateMax))
	fs.Float64Var(&p.dropCurrency, "drop-rate-currency", dr.Currency, fmt.Sprintf("the game server's adena drop rate (server.properties RateDropCurrency), 0 to %g: as -drop-rate-items for the adena a kill gives, which the new brain ranks its spots by", botclient.DropRateMax))
	dd := botclient.DefaultDemand()
	fs.Float64Var(&p.demandWeight, "demand-weight", dd.Weight, fmt.Sprintf("the demand hunt's weight, 0 to %d: a bot with a scroll sale route values a recipe scroll a workshop wants on the market board at the workshop's price times this; 0 turns the demand hunt off", botclient.DemandWeightMax))
	fs.DurationVar(&p.demandHold, "demand-hold", dd.Hold, "how long a want claim holds a solo bot at a spot under its level for a wanted item, whole minutes, a minute to a week")
	fs.DurationVar(&p.demandCooldown, "demand-cooldown", dd.Cooldown, "how long a want is worth nothing to a bot after -demand-hold ran out on it, whole minutes, 0 to a week")
	fs.DurationVar(&p.demandKeep, "demand-keep", dd.Keep, "how long a bot keeps a looted item a buyer posts more for than a merchant pays from the junk sale, while its load stays under the half-speed band, whole minutes, 0 to a week; 0 keeps none")
	pd := botparty.DefaultDemand()
	fs.IntVar(&p.demandParties, "demand-parties", pd.Parties, fmt.Sprintf("most demand parties at once, 0 to %d: a bot party the organizer forms for a hunt order of the demand ledger at the order's monsters, below its members' band if need be, ended after -demand-hold, its order and members then cooled down for -demand-cooldown; 0 forms none", botparty.DemandPartiesLimit))
	fs.Int64Var(&p.demandMargin, "demand-margin", pd.Margin, fmt.Sprintf("the percent, 0 to %d, a hunt order's worth an hour at a demand party must beat its members' adena and hunt worth an hour by for the organizer to form it, and below which it ends it", botparty.DemandMarginLimit))
	fs.IntVar(&p.recipeDrive, "recipe-drive", 0, fmt.Sprintf("most bots at once, 0 to %d (a cap: one party of -party-size bots a scroll still short, two for a recipe short of two), that hunt the Create Item 4 armor recipe scrolls fewer than two workshops know (#1548): the organizer forms bot parties of new-brain bots for the monster that drops a scroll most often an hour, below the members' band if need be, each ended when two workshops know the recipe, after -demand-hold, or when no spot passes the fight model; the workshops each ask for a different one. The present brain's bots are never drawn; 0, the default, hunts none", botparty.DriveBotsLimit))
}

// validate refuses a band and spread out of botparty.CheckSpread, a cutoff
// botparty.ParseXPCutoff refuses, weights botparty.ParseWeights refuses and
// a kill falloff the server refuses (botclient.KillFalloff.Check), drop rates
// botclient.DropRates.Check refuses and demand settings
// botclient.DemandSettings.Check refuses.
func (p partyOptions) validate() error {
	if err := botparty.CheckSpread(int64(p.band), int64(p.maxSpread)); err != nil {
		return fmt.Errorf("-party-band %d, -party-max-spread %d: %w", p.band, p.maxSpread, err)
	}
	if _, err := botparty.ParseXPCutoff(p.xpCutoff); err != nil {
		return fmt.Errorf("-party-xp-cutoff: %w", err)
	}
	if _, err := botparty.ParseWeights(p.weights); err != nil {
		return fmt.Errorf("-party-weights: %w", err)
	}
	if err := botclient.CheckKillFalloffGap(p.falloffGap); err != nil {
		return fmt.Errorf("-kill-falloff-gap: %w", err)
	}
	if err := botclient.CheckKillFalloffFactor(p.falloffFactor); err != nil {
		return fmt.Errorf("-kill-falloff-factor: %w", err)
	}
	if err := p.dropRates().Check(); err != nil {
		return fmt.Errorf("-drop-rate-items, -drop-rate-spoil, -drop-rate-currency: %w", err)
	}
	if err := p.demand().Check(); err != nil {
		return fmt.Errorf("-demand-weight, -demand-hold, -demand-cooldown, -demand-keep: %w", err)
	}
	if p.demandParties < 0 || p.demandParties > botparty.DemandPartiesLimit {
		return fmt.Errorf("-demand-parties %d: want 0 to %d", p.demandParties, botparty.DemandPartiesLimit)
	}
	if p.demandMargin < 0 || p.demandMargin > botparty.DemandMarginLimit {
		return fmt.Errorf("-demand-margin %d: want 0 to %d", p.demandMargin, botparty.DemandMarginLimit)
	}
	if p.recipeDrive < 0 || p.recipeDrive > botparty.DriveBotsLimit {
		return fmt.Errorf("-recipe-drive %d: want 0 to %d", p.recipeDrive, botparty.DriveBotsLimit)
	}
	return nil
}

// demand is the demand hunt's settings p names.
func (p partyOptions) demand() botclient.DemandSettings {
	return botclient.DemandSettings{Weight: p.demandWeight, Hold: p.demandHold, Cooldown: p.demandCooldown, Keep: p.demandKeep}
}

// killFalloff is the server's kill falloff p names, which validate passed.
func (p partyOptions) killFalloff() botclient.KillFalloff {
	return botclient.KillFalloff{Gap: p.falloffGap, Factor: p.falloffFactor}
}

// dropRates are the server's drop rates p names.
func (p partyOptions) dropRates() botclient.DropRates {
	return botclient.DropRates{Item: p.dropItems, Spoil: p.dropSpoil, Currency: p.dropCurrency}
}

// applyToSpots sets p's kill falloff, demand settings and drop rates on the
// spot registry the swarm's bots share, which validate passed (the ui sets the
// same through liveSettings).
func (p partyOptions) applyToSpots(r *botclient.SpotRegistry) {
	r.SetKillFalloff(p.killFalloff())
	r.SetDemand(p.demand())
	r.SetDropRates(p.dropRates())
}

// policy is the default policy with p's band, spread, cutoff and weights,
// which validate passed.
func (p partyOptions) policy() botparty.Policy {
	pol := botparty.DefaultPolicy()
	pol.Band, pol.MaxSpread = int32(p.band), int32(p.maxSpread)
	if x, err := botparty.ParseXPCutoff(p.xpCutoff); err == nil {
		pol.XPCutoff = x
	}
	if w, err := botparty.ParseWeights(p.weights); err == nil {
		pol.Weights = w
	}
	pol.Demand = botparty.Demand{Parties: p.demandParties, Margin: p.demandMargin, Hold: p.demandHold, Cooldown: p.demandCooldown}
	pol.Drive = botparty.Drive{Bots: p.recipeDrive}
	return pol
}

// swarmParties returns the bot party organizer of the swarm's bots on
// policy, as the panel runs it (docs/parties/organizer.md), nil when
// -no-parties turns it off or the policy's weights put every bot's preset
// at 0 (#1008): none is ever in a party then. With a share of the bots on the new brain
// strictly between 0 and 1 the organizer keeps the two halves apart (brainChoice.halves).
func swarmParties(off bool, policy botparty.Policy, bots []botregistry.OrganizedBot, demand botregistry.DemandSource, clock botclient.Clock, reg *botmetrics.Registry, log *slog.Logger, brains brainChoice) (*botregistry.Organizer, error) {
	party := slices.ContainsFunc(bots, func(b botregistry.OrganizedBot) bool {
		return policy.Weights.Preset[b.Preset] > 0
	})
	if off || !party {
		return nil, nil
	}
	return botregistry.NewOrganizer(botregistry.OrganizerConfig{
		Bots: bots, Policy: policy, Clock: clock, Metrics: reg, Log: log, Demand: demand,
		PresetTraits: traitsOf(presets), NewBrain: brains.halves(), OnNewBrain: brains.onNew,
	})
}

// organized are bots, each of preset, as the organizer orders them.
func organized(bots []*botclient.Bot, preset string) []botregistry.OrganizedBot {
	out := make([]botregistry.OrganizedBot, len(bots))
	for i, b := range bots {
		out[i] = botregistry.OrganizedBot{Account: b.Account(), Preset: preset, Bot: b}
	}
	return out
}
