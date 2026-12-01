package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// preset is one entry of the persona catalog: a persona plus its options
// (docs/plan.md section 8). Each bot gets its own BrainConfig from its
// preset (preset.brain), pointing at the process-wide pieces it uses.
type preset struct {
	name string
	help string
	// datapack is set for a preset offered only with the datapack: its
	// bots need the travel map or the farming spots.
	datapack bool
	persona  func() botclient.Persona
	// farms gives the bots the spot registry: without it they farm
	// nowhere.
	farms bool
	// store makes the bots merchants: they open private stores of their
	// loot with the store budget.
	store bool
	// walks makes the bots walk on the navigation (geoOptions): they
	// refuse to start without it (D13a).
	walks bool
	// class, when set, is the starting class of every character the bots
	// create; nil draws one.
	class *botclient.StartingClass
	// line, set with class, is the classes the bots may have, class first:
	// the panel gives a new bot class and refuses the preset to a bot of a
	// class off line or not known yet (botregistry.Config.PresetClasses).
	line []int32
	// inviters makes the bots join the clan of the players named by
	// -clan-inviters only, when it names some (botclient.AcceptClanFrom).
	inviters bool
	// member gives the bots the clan member option
	// (botclient.Persona.ClanMember): in a clan with a crafter on the
	// board they keep and deposit materials, order shots and collect them.
	member bool
	// projects gives the bots the recipe project option
	// (botclient.Persona.Project, docs/crafter-market.md section 7.4): a
	// carried recipe scroll of an interesting product makes them keep and
	// store its chain's ingredients. Every preset but the crafter's.
	projects bool
}

// presets is the persona catalog, the -persona names in order; the first
// is the default -persona and the panel's first preset (D21).
var presets = []preset{
	{name: "farmer", help: "damage dealer that farms the datapack's spots alone", persona: damagePersona, farms: true, walks: true, member: true, projects: true},
	{name: "support", help: "party support that farms the datapack's spots", persona: botclient.DefaultPersona, farms: true, walks: true, member: true, projects: true},
	{name: "town", help: "idles in town and runs errands (merchants, trainer, Newbie Helper, gatekeeper hops) for 10-20 minutes, then farms the datapack's spots for 30-60 (needs -datapack)", datapack: true, persona: botclient.TownPersona, farms: true, walks: true, projects: true},
	{name: "merchant", help: "damage dealer that farms the datapack's spots alone for loot and sells it in a town store for 15-30 minutes a town visit, up to -store-budget a session, repricing unsold loot toward the NPC buy-back price and selling it to an NPC shop after 3 unsold sessions; keeps its valuables in its private warehouse and sells them by Trade ads, whispers and trades, up to -valuables-budget a session (needs -datapack)", datapack: true, persona: merchantPersona, farms: true, store: true, walks: true, member: true, projects: true},
	{
		name: "crafter", help: "clan crafter, a Dwarven Fighter: joins the clan of any player (or only of -clan-inviters), crafts from the clan warehouse and deposits the products, farms the datapack's spots between checks (needs -datapack)",
		datapack: true, persona: crafterPersona, farms: true, class: &botclient.DwarvenFighter, line: botclient.CrafterLine(), inviters: true, walks: true,
	},
	{
		name: presetWorkshop, help: "workshop crafter outside any clan, a Dwarven Fighter: declines every clan invitation, hunts at the datapack's spots for 30-60 minutes, then spends 20-40 in town, where it stocks its crafts from its private warehouse and learns its recipe scrolls; never hops through a gatekeeper (needs -datapack)",
		datapack: true, persona: botclient.WorkshopPersona, farms: true, class: &botclient.DwarvenFighter, line: botclient.CrafterLine(), walks: true,
	},
	{name: presetPvP, help: "damage dealer that farms the datapack's spots alone between fights; takes duels, fights flagged and karma players and in arenas, never PKs by default (needs -datapack: its guards read the skills and zones)", datapack: true, persona: pvpPersona, farms: true, walks: true, member: true, projects: true},
}

// presetWorkshop is the workshop preset's name (-persona, -workshops).
const presetWorkshop = "workshop"

// damagePersona is the farmer and merchant presets' persona: the default
// one in the Damage role, which farms alone and takes its race's damage
// lines (docs/strategy.md, Design sections 6 and 10, D21), and picks up
// any ground item, not only what fits it (#435).
func damagePersona() botclient.Persona {
	p := botclient.DefaultPersona()
	p.Role = botclient.RoleDamage
	p.Loot.Ground = botclient.GroundAny
	return p
}

// pvpPersona is the pvp preset's persona (docs/pvp/modes.md, D35): the
// damage persona farming like farmer, with the duel, hunting and arena modes
// on, open-world PK off, and SupportFlagged on (its own duel counts it off,
// docs/pvp/guards.md "Duel support"), and its PvP gear (D37): gear
// compared by Value and PvP value blended at charmodel.PvPWeight, five of
// each cure on the supply list, CP potions kept and ten of them stocked
// from player sell stores (D43). The other presets keep
// fight back only, SupportFlagged off, decline duels at once, and compare
// gear by Value alone.
func pvpPersona() botclient.Persona {
	p := damagePersona()
	p.PvP = pvpPolicy
	return p
}

// pvpPolicy is the pvp preset's PvP policy.
var pvpPolicy = botclient.PvPPolicy{
	FightFlagged: true, Duels: true, Hunt: true, Arenas: true, FightWar: true, Siege: true, SupportFlagged: true,
	GearWeight: charmodel.PvPWeight, CureStock: 5, CPStock: 10, KeepCPPotions: true,
}

// merchantPersona is the merchant preset's persona: the damage persona
// with the valuables policy enabled at its defaults (docs/valuables/
// preset.md "Wiring"), the only preset that enables it, and a store
// session of 15 to 30 minutes a town visit (#945, docs/plan.md, merchant
// persona).
func merchantPersona() botclient.Persona {
	p := damagePersona()
	p.Valuables = botclient.DefaultValuablePolicy()
	p.Store.SessionMin, p.Store.SessionMax = merchantSessionMin, merchantSessionMax
	return p
}

// merchantSessionMin and merchantSessionMax bound the merchant preset's
// store session (botclient.StorePolicy.SessionMin, owner decision on #945).
const (
	merchantSessionMin = 15 * time.Minute
	merchantSessionMax = 30 * time.Minute
)

// crafterPersona is the crafter preset's persona: botclient.CrafterPersona
// accepting any player's clan invitation; preset.brain narrows it to
// -clan-inviters.
func crafterPersona() botclient.Persona { return botclient.CrafterPersona() }

// findPreset returns the preset of the catalog named name.
func findPreset(name string) (preset, bool) {
	for _, p := range presets {
		if p.name == name {
			return p, true
		}
	}
	return preset{}, false
}

func addPersonaFlag(fs *flag.FlagSet, persona *string) {
	var b strings.Builder
	b.WriteString("what every bot plays, a preset of the catalog:")
	for _, p := range presets {
		fmt.Fprintf(&b, " %s (%s);", p.name, p.help)
	}
	fs.StringVar(persona, "persona", presets[0].name, strings.TrimSuffix(b.String(), ";"))
}

// validatePersona checks the -persona value: a preset of the catalog, one
// that needs the datapack only with it.
func validatePersona(persona, datapack string) error {
	p, ok := findPreset(persona)
	if !ok {
		names := make([]string, len(presets))
		for i, p := range presets {
			names[i] = p.name
		}
		return fmt.Errorf("-persona %q: want one of %s", persona, strings.Join(names, ", "))
	}
	if p.datapack && datapack == "" {
		return fmt.Errorf("-persona %s needs -datapack: its bots use the travel map", persona)
	}
	return nil
}

// shared are the process-wide pieces, one instance each, that every
// preset's BrainConfig points at; a nil one is left out. claims is always
// set: one bot per non-GM party leader holds across presets.
type shared struct {
	spots  *botclient.SpotRegistry
	travel *botclient.TravelMap
	stores *botclient.StoreRegistry
	claims *botclient.PartyClaims
	auth   *botclient.Authority
	board  *botclient.CraftBoard
	// ground are the ground items the bots are after (#435).
	ground *botclient.GroundClaims
	// raises are the corpses the bots are raising (#943).
	raises *botclient.RaiseClaims
	// challenges are the challenge holds every bot's duels share (#425).
	challenges *botclient.ChallengeHolds
	// nav is the navigation the walking presets walk on.
	nav *botclient.Nav
	// storeBudget is a merchant's store budget per session, workshopBudget
	// a workshop's for its products (-workshop-budget), 0 keeping the
	// persona's.
	storeBudget, workshopBudget int64
	// ads is the ad board every merchant's valuables rounds claim their
	// Trade lines on; valuablesBudget is a merchant's valuables budget per
	// session (D34), 0 keeping the policy's.
	ads             *botclient.AdBoard
	valuablesBudget int64
	// clanInviters are the names a crafter accepts a clan invitation from
	// (-clan-inviters); none accepts any player's.
	clanInviters []string
	// sevenSigns is Seven Signs member mode (-sevensigns-members), for the
	// pvp preset only.
	sevenSigns botclient.SevenSignsPolicy
	// outcomes is the outcome log's queue (-outcome-log), nil without one.
	outcomes *botclient.OutcomeQueue
	// servitorLines is every bot's persona switch ServitorLines
	// (-servitor-lines).
	servitorLines bool
}

// brain returns the BrainConfig of a bot of p over s; the caller sets its
// Metrics. A preset leaves out the pieces it does not use: only farming
// presets get the spot registry and the outcome queue, only merchants the store registry and,
// with their valuables policy, the ad board and valuables budget; every preset gets the
// store registry as its market board (BrainConfig.Market) when the process built one; every
// preset gets the craft board, the ground item and raise claims and the challenge holds, and the farmer,
// support and merchant presets the
// clan member option that orders from it (preset.member). With
// the travel map the persona drinks and shoots the datapack's healing
// potions and shots.
func (p preset) brain(s shared) botclient.BrainConfig {
	cfg := botclient.BrainConfig{Persona: p.persona(), Travel: s.travel, CraftBoard: s.board, Ground: s.ground, Raises: s.raises, Challenges: s.challenges}
	cfg.Persona.ClanMember, cfg.Persona.ServitorLines = p.member, s.servitorLines
	if p.projects {
		cfg.Persona.Project = botclient.DefaultProjectPolicy()
	}
	if p.walks {
		cfg.Nav = s.nav
	}
	if s.travel != nil {
		cfg.Persona = s.travel.WithItemIndex(cfg.Persona)
	}
	if p.farms {
		cfg.Spots, cfg.Outcomes = s.spots, s.outcomes
	}
	if s.stores != nil {
		cfg.Market = s.stores
	}
	if p.store && s.stores != nil {
		cfg.Stores = s.stores
		cfg.Persona.Store.Budget = s.storeBudget
	}
	if p.name == presetWorkshop {
		// The workshop's store sessions open on the registry's places, its
		// own reserved one for its workshop and products (D57).
		cfg.Stores = s.stores
		if s.workshopBudget > 0 {
			cfg.Persona.Workshop.Budget = s.workshopBudget
		}
	}
	if cfg.Persona.Valuables.Enabled {
		cfg.Ads = s.ads
		if s.valuablesBudget > 0 {
			cfg.Persona.Valuables.Budget = s.valuablesBudget
		}
	}
	if p.inviters && len(s.clanInviters) > 0 {
		cfg.Persona.JoinClan = botclient.AcceptClanFrom(s.clanInviters...)
	}
	if p.name == presetPvP {
		cfg.Persona.SevenSigns = s.sevenSigns
	}
	applyPartyAndAuthority(&cfg, s.claims, s.auth)
	return cfg
}

// applyPartyAndAuthority points cfg at claims, the party leader claim table
// of every bot of the process, and at auth when set. The claim limits the
// persona's own party hook, which auth's hooks ask only for a requester auth
// does not know as a GM: a GM's invitation is never limited. Without auth no
// GM is known, and every invitation is limited.
func applyPartyAndAuthority(cfg *botclient.BrainConfig, claims *botclient.PartyClaims, auth *botclient.Authority) {
	claims.Apply(cfg)
	if auth != nil {
		cfg.Authority = auth
		cfg.Persona = auth.Hooks(cfg.Persona)
	}
}
