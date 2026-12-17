package botclient_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The switches of the persona's feature set (docs/composition.md, FM4): a
// feature out of the set is off, whatever its policy says and whatever is in
// sight.

// without is cfg with features out of its persona's set.
func without(cfg botclient.BrainConfig, features ...botclient.Feature) botclient.BrainConfig {
	for _, f := range features {
		cfg.Persona.Features &^= botclient.FeatureSet(1) << f
	}
	return cfg
}

// flatNavs holds flatNav's builds, by their places.
var flatNavs = map[string]*botclient.Nav{}

// flatNav is botclient.FixtureFlatNav built once for each set of places: a
// build takes seconds under -race, and the specs here play every case with
// its feature in the set and out of it. No spec of this file runs in
// parallel.
func flatNav(t *testing.T, places ...botclient.Point) *botclient.Nav {
	t.Helper()
	key := fmt.Sprint(places)
	if flatNavs[key] == nil {
		flatNavs[key] = botclient.FixtureFlatNav(t, places...)
	}
	return flatNavs[key]
}

// switched is a spec of cfg that entered as a level 15 human mystic beside a
// player of its party's leader's name and a stranger.
func switched(t *testing.T, cfg botclient.BrainConfig, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{
		me(botclient.ClassHumanMystic, 15, 200), leader,
		botclient.CharInfo{ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 60}},
	}, more...)...)
	return s
}

// deedDone plays the deed of the state tables named name.
func deedDone(name string) (func(*testing.T) botclient.BrainConfig, func(*testing.T, botclient.BrainConfig) bool) {
	d := deeds[slices.IndexFunc(deeds, func(d deed) bool { return d.name == name })]
	config := func(t *testing.T) botclient.BrainConfig {
		cfg := stateConfig(t)
		if d.config != nil {
			d.config(&cfg)
		}
		return cfg
	}
	return config, func(t *testing.T, cfg botclient.BrainConfig) bool { return d.done(switched(t, cfg)) }
}

// penalized is a level 10 farmer of the Turek spot with a Scroll of Escape,
// the adena and a death penalty level, whose town's merchant sells the
// Scroll: Recovery of its band: a death penalty supply trip is due.
func penalized(t *testing.T) botclient.BrainConfig {
	t.Helper()
	const merchant, recovery int32 = 30081, 8594
	cfg := specConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.Gear = botclient.GearPolicy{}
	cfg.Persona.Shop.Restock, cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = nil, botclient.ShotStock{}, botclient.ShotStock{}
	cfg.Persona.Potions = nil
	cfg.Nav, cfg.Travel = flatNav(t, gludioSpawn, gludioGK, turek), turekMap(gludioGK)
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{merchant: {gludioGK}},
		datapack.BuyList{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: recovery, Price: 500}}})
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "gludio15_1721_03m1", Center: datapack.Point{X: turek.X, Y: turek.Y}, MinLevel: 8, MaxLevel: 12, MaximumNPCs: 9},
	}, 1)
	return cfg
}

// buyer is a farmer of the Turek spot with a Scroll of Escape and the adena
// for the sword its town sells: a gear supply trip is due.
func buyer(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := penalized(t)
	cfg.Persona.Gear = botclient.DefaultPersona().Gear
	cfg.Travel = turekMap(gludioGK)
	return cfg
}

// keeping is penalized's farmer with a warehouse keeper in its town, at half
// speed under a kept stack: a stash trip is due.
func keeping(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := penalized(t)
	cfg.Persona.Shop.Keep = []int32{turekMaterial}
	botclient.SetWeights(cfg.Travel, map[int32]int32{turekMaterial: 10})
	botclient.AddKeeper(cfg.Travel, gludioGK)
	return cfg
}

const turekMaterial int32 = 1864

// readsScroll reports whether the bot of cfg, at the Turek spot with a Scroll
// of Escape, the adena and more, goes home.
func readsScroll(t *testing.T, cfg botclient.BrainConfig, load int32, more ...botclient.Event) bool {
	t.Helper()
	s := newSpec(t, cfg)
	self := me(0, 10, 0)
	self.Pos, self.Load, self.MaxLoad = turek, load, 100000
	s.enter(append([]botclient.Event{self, itemGained(0x30000002, 57, 100000), itemGained(scrollEscapeObj, scrollEscape, 1)}, more...)...)
	return s.does(time.Minute, func(rule string, p botwire.ClientPacket) bool {
		use, ok := p.(botwire.ClientUseItem)
		return ok && rule == "supply" && use.ObjectID == scrollEscapeObj
	})
}

func tripsHome(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	return readsScroll(t, cfg, 0, botclient.EtcStatusUpdate{DeathPenalty: 1})
}

func tripsForGear(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	return readsScroll(t, cfg, 0)
}

func tripsToStash(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	return readsScroll(t, cfg, 67000, itemGained(0x30000040, turekMaterial, 1000))
}

// prepared is a farmer with a spot in walking reach and a merchant out of
// sight, with potions under their trip target and over the share of it that
// sends a bot shopping: only the town preparation buys them before the bot
// claims its spot.
func prepared(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := shopConfig(t)
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.Shop.Restock, cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = nil, botclient.ShotStock{}, botclient.ShotStock{}
	cfg.Persona.Potions, cfg.Persona.Supply.Refill = []int32{botclient.LesserPotion}, 1
	farming4000(&cfg)
	return cfg
}

func claimsAtOnce(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassHumanMystic, 15, 0), itemGained(potionID, botclient.LesserPotion, 10), itemGained(adenaStackID, adenaItem, 100000))
	s.framesFor(5 * time.Second)
	return s.d.Bot().Status().Spot != ""
}

// hopping is a town bot beside a gatekeeper of a two-town map, with the fare
// of its hop.
func hopping(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.Town = botclient.TownPolicy{HopMin: time.Second, HopMax: time.Second, MaxPrice: 100000, Reach: 8000}
	cfg.Travel, cfg.Nav = turekMap(gludioGK), flatNav(t, gludioSpawn, gludioGK)
	return cfg
}

func hops(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	const keeper int32 = 0x20000009
	s := newSpec(t, cfg)
	self := me(0, 20, 0)
	self.Pos = gludioSpawn
	s.enter(self, itemGained(adenaStackID, adenaItem, 100000),
		botclient.NPCInfo{ObjectID: keeper, NPCID: botclient.GatekeeperNPC, Pos: gludioGK})
	return s.does(time.Minute, func(rule string, _ botwire.ClientPacket) bool { return rule == "travel" })
}

// workshopper is the town bot of hopping with a workshop: a workshop never
// hops, its open store being closed by a teleport.
func workshopper(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := hopping(t)
	cfg.Persona.Workshop = botclient.WorkshopPersona().Workshop
	return cfg
}

// stranded is a farmer whose one spot of its level is by the other town of a
// two-town map: a gatekeeper trip takes it there.
func stranded(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	spot := botclient.Point{X: gludinGK.X + 1000, Y: gludinGK.Y}
	cfg.Travel, cfg.Nav = turekMap(gludioGK), flatNav(t, gludioSpawn, gludioGK, gludinGK, spot)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "gludin", Center: datapack.Point{X: spot.X, Y: spot.Y}, MinLevel: 8, MaxLevel: 12, MaximumNPCs: 9},
	}, 1)
	return cfg
}

func takesGatekeeper(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	const keeper int32 = 0x20000009
	s := newSpec(t, cfg)
	self := me(0, 10, 0)
	self.Pos = gludioSpawn
	s.enter(self, itemGained(adenaStackID, adenaItem, 100000),
		botclient.NPCInfo{ObjectID: keeper, NPCID: botclient.GatekeeperNPC, Pos: gludioGK})
	return s.does(time.Minute, func(rule string, _ botwire.ClientPacket) bool { return rule == "travel" })
}

// inscribed is a bot carrying the scroll of a recipe worth a project.
func inscribed(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Project = botclient.DefaultProjectPolicy()
	cfg.Travel = botclient.FixtureProjectTravel()
	return cfg
}

func startsProject(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(botclient.DwarvenFighterID, 40, 0), itemGained(0x30000020, botclient.ProjectScroll, 1))
	s.framesFor(5 * time.Second)
	return s.d.Bot().Status().Project != nil
}

// signed is a Seven Signs member with its priest in sight.
func signed(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.SevenSigns = botclient.SevenSignsPolicy{Members: []string{"bot1"}, MaxMembers: 1}
	cfg.Travel, cfg.Nav = botclient.FixtureTravelMap(), botclient.FixtureNav(t)
	botclient.SetSignsPriest(cfg.Travel)
	return cfg
}

func visitsPriest(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	const priest int32 = 0x20000040
	s := newSpec(t, cfg)
	s.enter(me(1, 40, 0), botclient.NPCInfo{ObjectID: priest, NPCID: botclient.SignsPriestNPC, Pos: botclient.Point{X: 100}})
	return s.says(time.Minute, botwire.ClientAction{ObjectID: priest})
}

// spoils reports whether a Scavenger hit by a fresh wolf casts Spoil.
func spoils(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	s := fighting(t, cfg, me(botclient.DwarvenFighterID, orderLevel, 0), knows(botclient.SkillSpoil, botclient.SkillSweeper))
	return s.says(firstSoon, castOf(botclient.SkillSpoil))
}

// takesDuel reports whether the bot accepts a duel challenge; one it does
// not accept it declines.
func takesDuel(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	s := switched(t, cfg)
	s.feed(botclient.ExDuelAskStart{Requester: strangerName})
	for _, f := range s.played(5 * time.Second) {
		if f.Rule != "duel" {
			continue
		}
		accept := bytes.Equal(f.Frame, botwire.EncodeRequestDuelAnswerStart(false, true))
		if !accept && !bytes.Equal(f.Frame, botwire.EncodeRequestDuelAnswerStart(false, false)) {
			t.Fatalf("rule duel wrote %x, want an answer to the challenge", f.Frame)
		}
		return accept
	}
	t.Fatal("the duel challenge was not answered")
	return false
}

func opensStore(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(0, 10, 0), leader, botclient.ItemList{Items: botclient.SessionStoreGoods()})
	for range 60 {
		if cfg.Stores.Open() != 0 {
			return true
		}
		s.rulesFor(time.Second)
	}
	return false
}

// crafter is a crafter's persona with a craft board and the recipes.
func crafter(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Crafter.CheckEvery = 5 * time.Minute
	cfg.Travel, cfg.CraftBoard = botclient.HuntTravel(), botclient.NewCraftBoard()
	return cfg
}

// enteredCrafter is a spec of cfg that entered as a dwarf of a clan.
func enteredCrafter(t *testing.T, cfg botclient.BrainConfig) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	self := me(botclient.DwarvenFighterID, 20, 0)
	self.ClanID = sessionClanID
	s.enter(self)
	return s
}

// opensBook reports whether the crafter's cycle starts: its first check
// asks for the dwarven page of the recipe book it does not know yet.
func opensBook(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	for _, f := range enteredCrafter(t, cfg).played(time.Minute) {
		if f.Rule == "craft" && bytes.Equal(f.Frame, botwire.EncodeRequestRecipeBookOpen(true)) {
			return true
		}
	}
	return false
}

func reportsCrafter(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	return enteredCrafter(t, cfg).d.Bot().Status().Crafter != nil
}

// clanDepositor is penalized's farmer as a clan member, with a crafter of its clan
// on the board and a warehouse keeper in its town.
func clanDepositor(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := penalized(t)
	cfg.Persona.ClanMember = true
	book := botclient.SetCraftRecipes(cfg.Travel)
	botclient.AddKeeper(cfg.Travel, gludioGK)
	cfg.CraftBoard = botclient.NewCraftBoard()
	cfg.CraftBoard.Publish(sessionClanID, botclient.CrafterEntry{Bot: strangerID, Name: "crafter", Recipes: book})
	return cfg
}

// depositsForClan reports whether the member, its supply trip landed in town
// with a material of its crafter's recipe, goes to the keeper.
func depositsForClan(t *testing.T, cfg botclient.BrainConfig) bool {
	t.Helper()
	const keeper int32 = 0x20000041
	s := newSpec(t, cfg)
	self := me(0, 10, 0)
	self.Pos, self.MaxLoad, self.ClanID = turek, 100000, sessionClanID
	s.enter(self, itemGained(0x30000002, 57, 100000), itemGained(scrollEscapeObj, scrollEscape, 1),
		itemGained(0x30000041, botclient.HuntOre, 10), botclient.EtcStatusUpdate{DeathPenalty: 1})
	s.until(time.Minute, botwire.ClientUseItem{})
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn},
		botclient.NPCInfo{ObjectID: keeper, NPCID: botclient.KeeperNPC, Pos: gludioGK})
	return s.does(2*time.Minute, func(rule string, p botwire.ClientPacket) bool {
		talk, ok := p.(botwire.ClientAction)
		return ok && rule == "warehouse" && talk.ObjectID == keeper
	})
}

// Features: kernel, training, shop, sevensigns, spots, supplytrip, deathpenalty,
// warehouse, townhops, trip, gear, workshop, project, party, prompts, partyrooms, duels, spoil,
// store, crafting, clan.
//
// TestSpecSwitchFeatureOff: with a feature in the set the bot does the thing,
// with the NPC in sight and the need present; with it out of the set it does
// not.
func TestSpecSwitchFeatureOff(t *testing.T) {
	trainer, trains := deedDone("visits its trainer")
	merchant, shops := deedDone("visits a merchant in sight")
	spot, takesSpot := deedDone("walks to a spot of its own")
	invited, joins := deedDone("takes a party invitation")
	roomed, joinsRoom := deedDone("takes a party room invitation")
	duelist := func(t *testing.T) botclient.BrainConfig { return stateConfig(t) }
	spoiling := func(*testing.T) botclient.BrainConfig { return specConfig() }
	tests := []struct {
		name   string
		off    botclient.Feature
		config func(*testing.T) botclient.BrainConfig
		does   func(*testing.T, botclient.BrainConfig) bool
		// inverse: the bot does it with the feature out, and not otherwise.
		inverse bool
	}{
		{name: "a trainer in sight", off: botclient.FeatureTraining, config: trainer, does: trains},
		{name: "a merchant in sight", off: botclient.FeatureShop, config: merchant, does: shops},
		{name: "a priest in sight", off: botclient.FeatureSevenSigns, config: signed, does: visitsPriest},
		{name: "a farming spot", off: botclient.FeatureSpots, config: spot, does: takesSpot},
		{name: "the supply trip", off: botclient.FeatureSupplyTrip, config: penalized, does: tripsHome},
		{name: "the death penalty trip", off: botclient.FeatureDeathPenalty, config: penalized, does: tripsHome},
		{name: "the death penalty trip without the shop", off: botclient.FeatureShop, config: penalized, does: tripsHome},
		{name: "a gear trip without the shop", off: botclient.FeatureShop, config: buyer, does: tripsForGear},
		{name: "a stash trip", off: botclient.FeatureWarehouse, config: keeping, does: tripsToStash},
		{name: "the town preparation without the shop", off: botclient.FeatureShop, config: prepared, does: claimsAtOnce, inverse: true},
		{name: "the town preparation without the supply trip", off: botclient.FeatureSupplyTrip, config: prepared, does: claimsAtOnce, inverse: true},
		{name: "a town hop", off: botclient.FeatureTownHops, config: hopping, does: hops},
		{name: "a town hop without gatekeeper trips", off: botclient.FeatureGatekeeperTrip, config: hopping, does: hops},
		{name: "a gatekeeper trip to a spot", off: botclient.FeatureGatekeeperTrip, config: stranded, does: takesGatekeeper},
		{name: "a town hop without the workshop", off: botclient.FeatureWorkshop, config: workshopper, does: hops, inverse: true},
		{name: "a recipe project", off: botclient.FeatureRecipeProject, config: inscribed, does: startsProject},
		{name: "a party invitation", off: botclient.FeatureParty, config: invited, does: joins},
		{name: "a party room invitation", off: botclient.FeaturePartyRooms, config: roomed, does: joinsRoom},
		{name: "a duel challenge", off: botclient.FeatureDuels, config: duelist, does: takesDuel},
		{name: "a spoil", off: botclient.FeatureSpoil, config: spoiling, does: spoils},
		{name: "a private store", off: botclient.FeatureStore, config: storeOpening.config, does: opensStore},
		{name: "a crafter's cycle", off: botclient.FeatureCrafting, config: crafter, does: opensBook},
		{name: "a crafter's status", off: botclient.FeatureCrafting, config: crafter, does: reportsCrafter},
		{name: "a clan member's deposit", off: botclient.FeatureClanMember, config: clanDepositor, does: depositsForClan},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.does(t, tc.config(t)); got == tc.inverse {
				t.Errorf("with %s: did it = %v, want %v", tc.off, got, !tc.inverse)
			}
			if got := tc.does(t, without(tc.config(t), tc.off)); got != tc.inverse {
				t.Errorf("without %s: did it = %v, want %v", tc.off, got, tc.inverse)
			}
		})
	}
}

// Features: party, orders.
//
// A bot whose profile leaves the party out refuses a lead, a join, a follow
// and an assist with a named error, and says so in its status.
func TestSpecSwitchPartyOrders(t *testing.T) {
	orders := []botclient.Command{
		{Kind: botclient.CommandLead, Arg: leaderName},
		{Kind: botclient.CommandJoin, Arg: leaderName + " Beth"},
		{Kind: botclient.CommandFollow, Arg: leaderName},
		{Kind: botclient.CommandAssist, Arg: leaderName},
	}
	for _, c := range orders {
		for _, solo := range []bool{false, true} {
			cfg := specConfig()
			var want error
			if solo {
				cfg, want = without(cfg, botclient.FeatureParty), botclient.ErrNoPartyFeature
			}
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), leader)
			answer, err := s.d.Bot().Command(c)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.d.Mail(s.now); err != nil {
				t.Fatal(err)
			}
			if got := <-answer; !errors.Is(got, want) {
				t.Errorf("%s, solo %v: answered %v, want %v", c, solo, got, want)
			}
			if got := s.d.Bot().Status().PartyOff; got != solo {
				t.Errorf("%s: status PartyOff = %v, want %v", c, got, solo)
			}
		}
	}
}

// Features: orders, party.
//
// A GM's whispered follow, assist or invite me to such a bot is answered with
// the error's text and changes nothing.
func TestSpecSwitchPartyWhisper(t *testing.T) {
	const gm int32 = 0x10000009
	for _, text := range []string{"follow", "assist", "invite me"} {
		cfg := without(specConfig(), botclient.FeatureParty)
		cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gm}, Clock: botclient.NewFakeClock(specStart)})
		s := newSpec(t, cfg)
		s.enter(me(0, 20, 0), botclient.CharInfo{ObjectID: gm, Name: "GM", Pos: botclient.Point{X: 50}})
		s.feed(botclient.CreatureSay{ObjectID: gm, Type: botclient.ChatTell, Name: "GM", Text: text})
		rule, p := s.next(10 * time.Second)
		say, ok := p.(botwire.ClientSay2)
		if rule != "command" || !ok || say.Target != "GM" || say.Text != botclient.ErrNoPartyFeature.Error() {
			t.Errorf("%q: next frame = rule %q %#v, want the refusal whispered to GM", text, rule, p)
		}
		if st := s.d.Bot().Status(); st.Whispered {
			t.Errorf("%q: the refused order holds the session", text)
		}
	}
}
