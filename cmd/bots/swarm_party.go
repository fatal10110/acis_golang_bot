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
	// demandWeight, demandHold and demandCooldown are the demand hunt's
	// settings (DH1; botclient.DemandSettings).
	demandWeight               float64
	demandHold, demandCooldown time.Duration
}

// addPartyFlags adds -party-band, -party-max-spread, -party-xp-cutoff,
// -party-weights, -kill-falloff-gap and -kill-falloff-factor, the default
// policy's and the server's stock falloff's values by default.
func addPartyFlags(fs *flag.FlagSet, p *partyOptions) {
	d, f := botparty.DefaultPolicy(), botclient.DefaultKillFalloff()
	fs.IntVar(&p.band, "party-band", int(d.Band), "most levels apart the bot members of a forming bot party may be, 0 to -party-max-spread")
	fs.IntVar(&p.maxSpread, "party-max-spread", int(d.MaxSpread), fmt.Sprintf("most levels apart the bot members of a bot party may be before it breaks (level spread), and how far below its members a party carries a stranded bot; -party-band to %d", botparty.SpreadLimit))
	fs.StringVar(&p.xpCutoff, "party-xp-cutoff", d.XPCutoff.String(), fmt.Sprintf("the game server's party exp cutoff (players.properties PartyXpCutoffMethod and its level or percent): none, auto, level N (0 to %d) or percentage P (0 to %d); no bot party is formed or kept with a bot member it leaves out of a kill's share", botparty.SpreadLimit, botparty.PercentLimit))
	fs.StringVar(&p.weights, "party-weights", d.Weights.String(), fmt.Sprintf("the bot party weights: preset=weight entries (crafter, farmer, merchant, pvp, support, town, workshop; 0 to %d, a preset left out weighs 0) and optional role:damage, role:healer or role:support factors (0 to %d, 1 when left out); a bot weighs its preset's weight times its role's factor, 0 is never in a bot party, and the heavier leads and is taken first", botparty.WeightLimit, botparty.WeightLimit))
	fs.Int64Var(&p.falloffGap, "kill-falloff-gap", f.Gap, "the game server's kill exp falloff gap (server.properties KillLevelPenaltyLevelGap), 0 or more: a kill's exp falls once its killer, for a party its top member, is more than this many levels above the monster; a wide bot party's leader ranks its spots by the exp the server pays")
	fs.Float64Var(&p.falloffFactor, "kill-falloff-factor", f.Factor, "the game server's kill exp falloff factor (server.properties KillLevelPenaltyFactor), more than 0 and at most 1: each level past -kill-falloff-gap keeps this share of a kill's exp; 1 is no falloff")
	dd := botclient.DefaultDemand()
	fs.Float64Var(&p.demandWeight, "demand-weight", dd.Weight, fmt.Sprintf("the demand hunt's weight, 0 to %d: a bot with a scroll sale route values a recipe scroll a workshop wants on the market board at the workshop's price times this; 0 turns the demand hunt off", botclient.DemandWeightMax))
	fs.DurationVar(&p.demandHold, "demand-hold", dd.Hold, "how long a want claim holds a solo bot at a spot under its level for a wanted item, a minute or more (whole minutes on the panel)")
	fs.DurationVar(&p.demandCooldown, "demand-cooldown", dd.Cooldown, "how long a want is worth nothing to a bot after -demand-hold ran out on it, 0 or more (whole minutes on the panel)")
}

// validate refuses a band and spread out of botparty.CheckSpread, a cutoff
// botparty.ParseXPCutoff refuses, weights botparty.ParseWeights refuses and
// a kill falloff the server refuses (botclient.KillFalloff.Check) and
// demand settings botclient.DemandSettings.Check refuses.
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
	if err := p.demand().Check(); err != nil {
		return fmt.Errorf("-demand-weight, -demand-hold, -demand-cooldown: %w", err)
	}
	return nil
}

// demand is the demand hunt's settings p names.
func (p partyOptions) demand() botclient.DemandSettings {
	return botclient.DemandSettings{Weight: p.demandWeight, Hold: p.demandHold, Cooldown: p.demandCooldown}
}

// killFalloff is the server's kill falloff p names, which validate passed.
func (p partyOptions) killFalloff() botclient.KillFalloff {
	return botclient.KillFalloff{Gap: p.falloffGap, Factor: p.falloffFactor}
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
	return pol
}

// swarmParties returns the bot party organizer of the swarm's bots on
// policy, as the panel runs it (docs/parties/organizer.md), nil when
// -no-parties turns it off or the policy's weights put every bot's preset
// at 0 (#1008): none is ever in a party then.
func swarmParties(off bool, policy botparty.Policy, bots []botregistry.OrganizedBot, clock botclient.Clock, reg *botmetrics.Registry, log *slog.Logger) (*botregistry.Organizer, error) {
	party := slices.ContainsFunc(bots, func(b botregistry.OrganizedBot) bool {
		return policy.Weights.Preset[b.Preset] > 0
	})
	if off || !party {
		return nil, nil
	}
	return botregistry.NewOrganizer(botregistry.OrganizerConfig{
		Bots: bots, Policy: policy, Clock: clock, Metrics: reg, Log: log,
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
