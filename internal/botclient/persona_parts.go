package botclient

import (
	"strconv"
	"time"
)

// Feature is one thing a persona's bots do, which a profile holds or leaves
// out (docs/composition.md, FM4). Every rule row belongs to one
// (rule.feature); a feature with no row of its own acts inside other rows or
// in the brain's ticks.
type Feature uint8

// The features, grouped by the part of DefaultPersona that turns them on. The
// zero Feature is none.
const (
	// The hunting core.
	FeatureDeath Feature = iota + 1
	FeaturePrompts
	FeaturePanelOrders
	FeatureCombat
	FeaturePvPGuards
	FeatureSpoil
	FeatureCorpseCasts
	FeatureServitor
	FeatureChat
	FeatureShots
	FeatureLoot
	FeatureDeathPenalty
	FeatureRest
	FeatureBuffs
	FeatureGatekeeperTrip
	FeatureSpots
	FeatureFarming
	FeatureGoal
	FeatureIdle

	// The supplies.
	FeatureShop
	FeatureSupplyTrip

	// The other town errands.
	FeatureClassChange
	FeatureTraining
	FeatureGear
	FeatureMultisell
	FeatureDyes
	FeatureWarehouse
	FeatureEnchant
	FeatureNewbieGuide
	FeatureSevenSigns
	FeatureTownHops

	// The party.
	FeatureParty
	FeaturePartyRooms
	FeaturePartyBuffer

	// Market and trade.
	FeatureMarket
	FeatureTrade

	// The special features.
	FeatureStore
	FeatureValuables
	FeatureClanMember
	FeatureCrafting
	FeatureRecipeProject
	FeatureWorkshop
	FeatureDuels
	FeatureOlympiad
	FeaturePartyPvP
	FeatureArena
	FeatureSiege
	FeaturePlayerHunting

	featureEnd // one past the last feature
)

var featureNames = [featureEnd]string{
	FeatureDeath:          "death",
	FeaturePrompts:        "prompts",
	FeaturePanelOrders:    "panel orders",
	FeatureCombat:         "combat",
	FeaturePvPGuards:      "PvP guards",
	FeatureSpoil:          "spoil",
	FeatureCorpseCasts:    "corpse casts",
	FeatureServitor:       "servitor",
	FeatureChat:           "chat",
	FeatureShots:          "shots",
	FeatureLoot:           "loot",
	FeatureDeathPenalty:   "death penalty",
	FeatureRest:           "rest",
	FeatureBuffs:          "buffs",
	FeatureGatekeeperTrip: "gatekeeper trip",
	FeatureSpots:          "spots",
	FeatureFarming:        "farming",
	FeatureGoal:           "goal",
	FeatureIdle:           "idle",
	FeatureShop:           "shop",
	FeatureSupplyTrip:     "supply trip",
	FeatureClassChange:    "class change",
	FeatureTraining:       "training",
	FeatureGear:           "gear",
	FeatureMultisell:      "multisell",
	FeatureDyes:           "dyes",
	FeatureWarehouse:      "warehouse",
	FeatureEnchant:        "enchant",
	FeatureNewbieGuide:    "newbie guide",
	FeatureSevenSigns:     "Seven Signs",
	FeatureTownHops:       "town hops",
	FeatureParty:          "party",
	FeaturePartyRooms:     "party rooms",
	FeaturePartyBuffer:    "party buffer",
	FeatureMarket:         "market",
	FeatureTrade:          "trade",
	FeatureStore:          "store",
	FeatureValuables:      "valuables",
	FeatureClanMember:     "clan member",
	FeatureCrafting:       "crafting",
	FeatureRecipeProject:  "recipe project",
	FeatureWorkshop:       "workshop",
	FeatureDuels:          "duels",
	FeatureOlympiad:       "olympiad",
	FeaturePartyPvP:       "party PvP",
	FeatureArena:          "arena",
	FeatureSiege:          "siege",
	FeaturePlayerHunting:  "player hunting",
}

// String is the feature's name, for errors and the plan's table.
func (f Feature) String() string {
	if f == 0 || f >= featureEnd {
		return "Feature(" + strconv.Itoa(int(f)) + ")"
	}
	return featureNames[f]
}

// FeatureSet is a set of features, one bit each. It is a value: a copied
// Persona has its own set.
type FeatureSet uint64

// A FeatureSet has a bit for every feature.
const _ = uint(64 - featureEnd)

func featureSet(features ...Feature) FeatureSet {
	var s FeatureSet
	for _, f := range features {
		s |= 1 << f
	}
	return s
}

// Has reports whether f is in s.
func (s FeatureSet) Has(f Feature) bool {
	return s&featureSet(f) != 0
}

// Has reports whether the persona Has f, which every switch of the brain
// asks. An empty set is a Persona no part composed (built by hand): it Has
// every feature, so what it configures plays. A composed persona always
// names some.
func (p *Persona) Has(f Feature) bool {
	return p.Features == 0 || p.Features.Has(f)
}

// personaPart is one part of DefaultPersona, along the cut the plan's phase 2
// uses (docs/composition.md, NB10): the features it turns on and the values of
// theirs that differ from the zero Persona. A feature it sets no value for is
// configured elsewhere (a preset, an order, the build) and idle until then.
type personaPart struct {
	name     string
	features []Feature
	apply    func(p *Persona)
}

// ComposePersona is the persona of parts: their values, and the union of
// their features.
func ComposePersona(parts ...personaPart) Persona {
	var p Persona
	for _, part := range parts {
		part.apply(&p)
		p.Features |= featureSet(part.features...)
	}
	return p
}

var (
	// HuntingPart claims a spot, fights, rests, loots, drinks potions, dies
	// and restarts. It fights back against flagged and karma players, as every
	// preset does (D35).
	HuntingPart = personaPart{
		name: "hunting core",
		features: []Feature{
			FeatureDeath, FeaturePrompts, FeaturePanelOrders, FeatureCombat, FeaturePvPGuards,
			FeatureSpoil, FeatureCorpseCasts, FeatureServitor, FeatureChat, FeatureShots,
			FeatureLoot, FeatureDeathPenalty, FeatureRest, FeatureBuffs, FeatureGatekeeperTrip,
			FeatureSpots, FeatureFarming, FeatureGoal, FeatureIdle,
		},
		apply: func(p *Persona) {
			p.Role = RoleSupport
			p.Death = restartToVillage
			p.Recover = defaultRecoverPolicy()
			p.FleeOutrun = true
			p.FleeDistance = 600
			p.BlacklistAfter = 4
			p.BlacklistFor = 3 * time.Minute
			p.PvP = PvPPolicy{FightFlagged: true}
			p.Potions = healingPotions
			p.AutoShots = true
			p.IdleChance = 0.1
			p.IdleRadius = 250
			p.Emotes = []int32{2, 6, 7, 10, 11} // greet, yes, bow, laugh, applaud
			p.Spots = defaultSpotPolicy()
			p.RebuffBefore = time.Minute
			p.SongRebuffBefore = 10 * time.Second
			p.FinisherMargin = 1.1
			p.DebuffFloor = 50
			p.ServitorLead = 1500 * time.Millisecond
			p.ServitorHealHP = 50
			p.ServitorDeathWindow = 10 * time.Minute
			p.Travel = defaultTravelPolicy()
			p.Loot = defaultLootPolicy()
			p.Chat = defaultChatPolicy()
		},
	}
	// suppliesPart is the shop and the supply trip.
	suppliesPart = personaPart{
		name:     "supplies",
		features: []Feature{FeatureShop, FeatureSupplyTrip},
		apply: func(p *Persona) {
			p.Shop = defaultShopPolicy()
			p.Supply = defaultSupplyPolicy()
		},
	}
	// errandsPart is the other town errands.
	errandsPart = personaPart{
		name: "town errands",
		features: []Feature{
			FeatureClassChange, FeatureTraining, FeatureGear, FeatureMultisell, FeatureDyes,
			FeatureWarehouse, FeatureEnchant, FeatureNewbieGuide, FeatureSevenSigns, FeatureTownHops,
		},
		apply: func(p *Persona) {
			p.TrainerReach = 8000
			p.Newbie = defaultNewbiePolicy()
			p.ClassChange = defaultClassChangePolicy()
			p.Dyes = defaultDyePolicy()
			p.Enchant = defaultEnchantPolicy()
			p.Gear = defaultGearPolicy()
			p.Warehouse = defaultWarehousePolicy()
		},
	}
	partyPart = personaPart{
		name:     "party",
		features: []Feature{FeatureParty, FeaturePartyRooms, FeaturePartyBuffer},
		apply: func(p *Persona) {
			p.Lead = defaultLeadPolicy()
			p.Rooms = defaultRoomPolicy()
			p.JoinParty = acceptParty
			p.AssistMin = 500 * time.Millisecond
			p.AssistMax = 1500 * time.Millisecond
			p.Follow = defaultFollowPolicy()
			p.Party = defaultPartyPolicy()
		},
	}
	marketPart = personaPart{
		name:     "market and trade",
		features: []Feature{FeatureMarket, FeatureTrade},
		apply: func(p *Persona) {
			p.Market = defaultMarketPolicy()
			p.Trade = defaultTradePolicy()
		},
	}
	storePart = personaPart{
		name:     "store",
		features: []Feature{FeatureStore},
		apply:    func(p *Persona) { p.Store = defaultStorePolicy() },
	}
	valuablesPart = personaPart{
		name:     "valuables",
		features: []Feature{FeatureValuables},
		apply:    func(*Persona) {},
	}
	craftingPart = personaPart{
		name:     "crafting",
		features: []Feature{FeatureClanMember, FeatureCrafting, FeatureRecipeProject, FeatureWorkshop},
		apply:    func(*Persona) {},
	}
	pvpPart = personaPart{
		name: "PvP modes",
		features: []Feature{
			FeatureDuels, FeatureOlympiad, FeaturePartyPvP, FeatureArena, FeatureSiege, FeaturePlayerHunting,
		},
		apply: func(p *Persona) { p.Olympiad = defaultOlympiadPolicy() },
	}
)

// DefaultParts are the parts of DefaultPersona: all of them.
var DefaultParts = []personaPart{
	HuntingPart, suppliesPart, errandsPart, partyPart, marketPart,
	storePart, valuablesPart, craftingPart, pvpPart,
}
