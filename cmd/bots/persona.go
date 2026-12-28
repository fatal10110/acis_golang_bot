package main

import (
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// preset is one entry of the persona catalog: a persona, the parts it adds
// to it and the options read outside brain (docs/plan.md section 8). Each
// bot gets its own BrainConfig from its preset (preset.brain), pointing at
// the process-wide pieces it uses.
type preset struct {
	name string
	help string
	// datapack is set for a preset offered only with the datapack: its
	// bots need the travel map or the farming spots.
	datapack bool
	persona  func() botclient.Persona
	// class, when set, is the starting class of every character the bots
	// create; nil draws one.
	class *botclient.StartingClass
	// line, set with class, is the classes the bots may have, class first:
	// the panel gives a new bot class and refuses the preset to a bot of a
	// class off line or not known yet (botregistry.Config.PresetClasses).
	line []int32
	// parts are the features of the preset, in the order brain applies them.
	parts []part
	// brainName is the brain the preset's bots play: brainNew for every
	// preset of the catalog (profile), empty or brainPresent for the present
	// brain. A naming of -preset-brains, a split of the fleet
	// (-brain-new-share) and -brain each stand over it (brainChoice).
	brainName string
}

// part is one feature of a preset: what it sets on the persona and the brain
// config and which of the shared pieces it points the bot at.
type part struct {
	name  string
	apply func(cfg *botclient.BrainConfig, s shared)
}

var (
	// farms gives the bots the spot registry and the outcome queue: without
	// it they farm nowhere.
	farms = part{name: "farms", apply: func(cfg *botclient.BrainConfig, s shared) {
		cfg.Spots, cfg.Outcomes, cfg.SpotTable = s.spots, s.outcomes, s.spotTable
	}}
	// store makes the bots merchants: they open private stores of their
	// loot with the store budget.
	store = part{name: "store", apply: func(cfg *botclient.BrainConfig, s shared) {
		if s.stores != nil {
			cfg.Stores = s.stores
			cfg.Persona.Store.Budget = s.storeBudget
		}
	}}
	// walks makes the bots walk on the navigation (geoOptions): they refuse
	// to start without it (D13a).
	walks = part{name: "walks", apply: func(cfg *botclient.BrainConfig, s shared) {
		cfg.Nav = s.nav
	}}
	// inviters makes the bots join the clan of the players named by
	// -clan-inviters only, when it names some (botclient.AcceptClanFrom).
	inviters = part{name: "inviters", apply: func(cfg *botclient.BrainConfig, s shared) {
		if len(s.clanInviters) > 0 {
			cfg.Persona.JoinClan = botclient.AcceptClanFrom(s.clanInviters...)
		}
	}}
	// clanMember gives the bots the clan member option
	// (botclient.Persona.ClanMember): in a clan with a crafter on the board
	// they keep and deposit materials, order shots and collect them.
	clanMember = part{name: "clanMember", apply: func(cfg *botclient.BrainConfig, _ shared) {
		cfg.Persona.ClanMember = true
	}}
	// projects gives the bots the recipe project option
	// (botclient.Persona.Project, docs/crafter-market.md section 7.4): a
	// carried recipe scroll of an interesting product makes them keep and
	// store its chain's ingredients. Every preset but the crafter's and the
	// workshop's.
	projects = part{name: "projects", apply: func(cfg *botclient.BrainConfig, _ shared) {
		cfg.Persona.Project = botclient.DefaultProjectPolicy()
	}}
	// workshopStore opens the workshop's store sessions on the registry's
	// places, its own reserved one for its workshop and products (D57), its
	// sell stores under -workshop-budget.
	workshopStore = part{name: "workshopStore", apply: func(cfg *botclient.BrainConfig, s shared) {
		cfg.Stores = s.stores
		if s.workshopBudget > 0 {
			cfg.Persona.Workshop.Budget = s.workshopBudget
		}
	}}
	// healer seats the bots as their party's healer and has them play the
	// Support role (preset.traits); in no party, one on a healer row farms by
	// the wider solo margin (botclient.BrainConfig.SeatsHealer).
	healer = part{name: "healer", apply: func(cfg *botclient.BrainConfig, _ shared) {
		*cfg.SeatsHealer = true
	}}
	// sevenSigns gives the bots Seven Signs member mode (-sevensigns-members),
	// off without it.
	sevenSigns = part{name: "sevenSigns", apply: func(cfg *botclient.BrainConfig, s shared) {
		cfg.Persona.SevenSigns = s.sevenSigns
	}}
)

// profile returns p made of parts, applied in the order listed, on the new
// brain, which every preset of the catalog plays.
func profile(p preset, parts ...part) preset {
	p.parts, p.brainName = parts, brainNew
	return p
}

// has reports whether x is one of p's parts, by its name.
func (p preset) has(x part) bool {
	return slices.ContainsFunc(p.parts, func(q part) bool { return q.name == x.name })
}

// presets is the persona catalog, the -persona names in order; the first
// is the default -persona and the panel's first preset (D21).
var presets = []preset{
	profile(preset{
		name: "farmer", help: "damage dealer that farms the datapack's spots alone",
		persona: damagePersona,
	}, farms, walks, clanMember, projects),
	profile(preset{
		name: "support", help: "party support that farms the datapack's spots",
		persona: botclient.DefaultPersona,
	}, healer, farms, walks, clanMember, projects),
	profile(preset{
		name: "town", help: "idles in town and runs errands (merchants, trainer, Newbie Helper, gatekeeper hops) for 10-20 minutes, then farms the datapack's spots for 30-60 (needs -datapack)",
		datapack: true, persona: botclient.TownPersona,
	}, farms, walks, projects),
	profile(preset{
		name: "merchant", help: "damage dealer that farms the datapack's spots alone for loot and sells it in a town store for 15-30 minutes a town visit, up to -store-budget a session, repricing unsold loot toward the NPC buy-back price and selling it to an NPC shop after 3 unsold sessions; keeps its valuables in its private warehouse and sells them by Trade ads, whispers and trades, up to -valuables-budget a session (needs -datapack)",
		datapack: true, persona: merchantPersona,
	}, farms, store, walks, clanMember, projects),
	profile(preset{
		name: "crafter", help: "clan crafter, a Dwarven Fighter: joins the clan of any player (or only of -clan-inviters), crafts from the clan warehouse and deposits the products, farms the datapack's spots between checks (needs -datapack)",
		datapack: true, persona: crafterPersona, class: &botclient.DwarvenFighter, line: botclient.CrafterLine(),
	}, farms, walks, inviters),
	profile(preset{
		name: presetWorkshop, help: "workshop crafter outside any clan, a Dwarven Fighter: declines every clan invitation, hunts at the datapack's spots for 30-60 minutes, then spends 20-40 in town, where it stocks its crafts from its private warehouse and learns its recipe scrolls; never hops through a gatekeeper (needs -datapack)",
		datapack: true, persona: botclient.WorkshopPersona, class: &botclient.DwarvenFighter, line: botclient.CrafterLine(),
	}, farms, walks, workshopStore),
	profile(preset{
		name: presetPvP, help: "damage dealer that farms the datapack's spots alone between fights; takes duels, fights flagged and karma players and in arenas, never PKs by default (needs -datapack: its guards read the skills and zones)",
		datapack: true, persona: pvpPersona,
	}, farms, walks, clanMember, projects, sevenSigns),
	profile(preset{
		name: "hunter", help: "the hunting core alone, a damage dealer: claims a spot, fights, rests, loots, drinks its potions, dies and restarts, with no town errand, party or market; not for a night at home: it never buys, sells, stores or trains, so its shots and potions run out, an archer out of arrows cannot attack, a load too heavy to move is dropped on the ground, and it levels without learning a skill (needs -datapack)",
		datapack: true, persona: botclient.HunterPersona,
	}, farms, walks),
	profile(preset{
		name: presetHunterSupplies, help: "the hunter with the supplies, a damage dealer: the hunting core, and in town it buys its shots, potions and Scrolls of Escape before it sets off, sells its loot to the merchants, restocks, and goes home by a Scroll of Escape when its supplies run low; no trainer, gear, party or market (needs -datapack)",
		datapack: true, persona: botclient.HunterSuppliesPersona,
	}, farms, walks),
	profile(preset{
		name: presetHunterTown, help: "the hunter with the supplies and the town errands, a damage dealer: the hunting core and the supplies, and in town it learns its skills from the trainers, wears and buys better gear, changes class and draws its dyes at the class master and the symbol maker, enchants its gear, rents a shadow weapon or exchanges for a dual one, asks the Newbie Guide, and stores at a warehouse; no gatekeeper hops (they need a town policy) and no Seven Signs sign-up (it needs named members), no clan, party or market (needs -datapack)",
		datapack: true, persona: botclient.HunterTownPersona,
	}, farms, walks),
	profile(preset{
		name: presetHunterParty, help: "the hunter in a party, a damage dealer: the hunter with the supplies and the town errands, and the party: it leads a bot party, joins one, follows its leader, takes a player's or a GM's invitation, lists and joins in the party rooms and casts the party's buffs; its weight in -party-weights is 0, so a run puts it in bot parties only when it names it; no clan or market (needs -datapack)",
		datapack: true, persona: botclient.HunterPartyPersona,
	}, farms, walks),
	profile(preset{
		name: presetHunterMarket, help: "the hunter at the market, a damage dealer: the hunter in a party, and the market and the trade: it buys its gear, shots and materials at other players' stores and workshops, sells its finds to a buy store, orders at a workshop, takes part in the demand hunts, trades with a player or a party member and hands over a party's fares; its weight in -party-weights is 0, so a run puts it in bot parties only when it names it; it opens no store of its own and has no workshop, crafting, project or clan, and the market board exists only with -workshops (needs -datapack)",
		datapack: true, persona: botclient.HunterMarketPersona,
	}, farms, walks),
}

// presetWorkshop is the workshop preset's name (-persona, -workshops).
const presetWorkshop = "workshop"

// presetHunterSupplies is the hunter-supplies preset's name (-persona).
const presetHunterSupplies = "hunter-supplies"

// presetHunterTown is the hunter-town preset's name (-persona).
const presetHunterTown = "hunter-town"

// presetHunterParty is the hunter-party preset's name (-persona).
const presetHunterParty = "hunter-party"

// presetHunterMarket is the hunter-market preset's name (-persona).
const presetHunterMarket = "hunter-market"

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
// accepting any player's clan invitation; the inviters part narrows it to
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
	// sevenSigns part.
	sevenSigns botclient.SevenSignsPolicy
	// outcomes is the outcome log's queue (-outcome-log), nil without one.
	outcomes *botclient.OutcomeQueue
	// spotTable is the spot table (-spot-table), nil without the flag.
	spotTable *botclient.SpotTable
	// servitorLines is every bot's persona switch ServitorLines
	// (-servitor-lines).
	servitorLines bool
}

// brain returns the BrainConfig of a bot of p over s; the caller sets its
// Metrics. Every preset gets the travel map, the craft board, the ground item
// and raise claims, the challenge holds, the servitor lines switch and, when
// the process built a store registry, that registry as its market board
// (BrainConfig.Market). Its parts, applied in order, add the rest. A fixed
// tail follows: with the travel map the persona drinks and shoots the
// datapack's healing potions and shots, a persona with the valuables policy
// gets the ad board and the valuables budget, and the party claim and the
// authority wrap the persona's hooks.
func (p preset) brain(s shared) botclient.BrainConfig {
	cfg := botclient.BrainConfig{Persona: p.persona(), Travel: s.travel, Market: s.stores, CraftBoard: s.board, Ground: s.ground, Raises: s.raises, Challenges: s.challenges}
	cfg.Persona.ServitorLines = s.servitorLines
	// Filled for every preset, so no brain reads its preset's name for it.
	cfg.SeatsHealer = new(bool)
	for _, x := range p.parts {
		x.apply(&cfg, s)
	}
	if s.travel != nil {
		cfg.Persona = s.travel.WithItemIndex(cfg.Persona)
	}
	if cfg.Persona.Valuables.Enabled {
		cfg.Ads = s.ads
		if s.valuablesBudget > 0 {
			cfg.Persona.Valuables.Budget = s.valuablesBudget
		}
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
