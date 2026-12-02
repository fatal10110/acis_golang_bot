package main

import (
	"flag"
	"fmt"
	"log/slog"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// partyOptions are the party organizer's flags of `bots ui` and `bots swarm`
// (#1006, #1007): its Band, MaxSpread and XPCutoff (botparty.Policy), the
// cutoff in its text form (botparty.ParseXPCutoff).
type partyOptions struct {
	band, maxSpread int
	xpCutoff        string
}

// addPartyFlags adds -party-band, -party-max-spread and -party-xp-cutoff,
// the default policy's values by default.
func addPartyFlags(fs *flag.FlagSet, p *partyOptions) {
	d := botparty.DefaultPolicy()
	fs.IntVar(&p.band, "party-band", int(d.Band), "most levels apart the bot members of a forming bot party may be, 0 to -party-max-spread")
	fs.IntVar(&p.maxSpread, "party-max-spread", int(d.MaxSpread), fmt.Sprintf("most levels apart the bot members of a bot party may be before it breaks (level spread), and how far below its members a party carries a stranded bot; -party-band to %d", botparty.SpreadLimit))
	fs.StringVar(&p.xpCutoff, "party-xp-cutoff", d.XPCutoff.String(), fmt.Sprintf("the game server's party exp cutoff (players.properties PartyXpCutoffMethod and its level or percent): none, auto, level N (0 to %d) or percentage P (0 to %d); no bot party is formed or kept with a bot member it leaves out of a kill's share", botparty.SpreadLimit, botparty.PercentLimit))
}

// validate refuses a band and spread out of botparty.CheckSpread and a
// cutoff botparty.ParseXPCutoff refuses.
func (p partyOptions) validate() error {
	if err := botparty.CheckSpread(int64(p.band), int64(p.maxSpread)); err != nil {
		return fmt.Errorf("-party-band %d, -party-max-spread %d: %w", p.band, p.maxSpread, err)
	}
	if _, err := botparty.ParseXPCutoff(p.xpCutoff); err != nil {
		return fmt.Errorf("-party-xp-cutoff: %w", err)
	}
	return nil
}

// policy is the default policy with p's band, spread and cutoff, which
// validate passed.
func (p partyOptions) policy() botparty.Policy {
	pol := botparty.DefaultPolicy()
	pol.Band, pol.MaxSpread = int32(p.band), int32(p.maxSpread)
	if x, err := botparty.ParseXPCutoff(p.xpCutoff); err == nil {
		pol.XPCutoff = x
	}
	return pol
}

// swarmParties returns the bot party organizer of the swarm's bots on
// policy, as the panel runs it (docs/parties/organizer.md), nil when
// -no-parties turns it off or no bot plays a party preset (farmer,
// support): none leads a party then. Of the others only a stranded pvp bot
// joins one, carried by a farmer's party (#957).
func swarmParties(off bool, policy botparty.Policy, bots []botregistry.OrganizedBot, clock botclient.Clock, reg *botmetrics.Registry, log *slog.Logger) (*botregistry.Organizer, error) {
	party := slices.ContainsFunc(bots, func(b botregistry.OrganizedBot) bool {
		return b.Preset == botparty.PresetFarmer || b.Preset == botparty.PresetSupport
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
