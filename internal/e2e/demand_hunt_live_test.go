package e2e

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The demand hunt acceptance (#1060, docs/demand-hunts.md, M16 DH7), on
// the server stack with GM grants and no wait on a drop roll. The issue's
// cast (customer, workshop, Scavenger 27, fighter 28, healer 30 and the GM)
// is six characters, over the harness's MaxOnline (4, its GM's included),
// so the acceptance plays as two scenarios of four: TestLiveDemandParty
// (the ledger's scroll 1804 and the demand party that ends on its find) and
// TestLiveDemandScrollShots (the find's sale to the workshop, its craft and
// the customer's buy).
const (
	// turekWarHound is the Turek War Hound (npcs/20000-20999.xml, level
	// 24), which spoils the Soulshot D scroll (1804) at 2.48 %.
	turekWarHound int32 = 20494
	// recipeSoulshotD is Recipe: Soulshot D (recipes.xml recipe 20, scroll
	// 1804, Create Item 2): 3 Soul Ore and a Crystal D make 156 Soulshots D.
	recipeSoulshotD int32 = 20
	// classScavenger is the Dwarven Fighter's Scavenger (54); Spoil and
	// Sweeper (skillSpoil, skillSweeper) are its spoil kit (spoilsKills).
	classScavenger int32 = 54
	// demandScavLevel is the issue's Scavenger: within the Turek's level +
	// 5 (29), a hitter of its order.
	demandScavLevel int32 = 27
	// demandScavAdena pays the scroll's finder its sale trip: a sale town
	// is one whose fare the adena past the gear tier's floor (10000, the
	// default Gear.KeepAdena) pays (saleTown).
	demandScavAdena int32 = 30000
	// demandHealerLevel is the issue's healer: over the Turek's level + 5,
	// the party's non-hitter, and within the party band (3) of the
	// Scavenger.
	demandHealerLevel int32 = 30
	// demandSpotMargin is the leader's spot margin: how many times as long
	// as a kill it must last against a pack (SpotPolicy.Margin). Alone it
	// lasts 1.2 to 2.3 times a Turek kill (by the potions it carries), and a
	// hitter of the order is judged by margin 1 (killTime).
	demandSpotMargin = 4
	// demandWorkshopLevel and Create Item 2 let the workshop make the
	// Soulshot D (craftplan.Targets: the recipe's level at most its Create
	// Item level + 1).
	demandWorkshopLevel int32 = 20
	// demandWorkshopAdena is past the workshop tier's floor (10000) by
	// more than the scroll's want, so its want price is the recipe's worth
	// (DH1, wantPieces), with the town spell's warehouse fees on top.
	demandWorkshopAdena int32 = 40000
	// demandReach is the demand party leader's spot reach (SpotPolicy
	// MaxTravel and Wander): past the nearest Turek spots (24000 from the
	// lower spot it stands at) and within botparty.HuntReach. The organizer
	// forms a party only for a spot its leader reports it can walk to
	// (OrderKill.Spots, #1174), and the leader claims it only within this
	// reach (claimHuntSpot). The scenario asserts it still farms the lower
	// spot until the party forms.
	demandReach int32 = 30000
	// leaderSpot is a maker of level 14 monsters (spawnlist 18_21.xml,
	// one kind), 24000 from the nearest Turek War Hound maker: a lower spot
	// (claimLower) the level 27 Scavenger fits by the model and outlasts,
	// holding no source of a wanted item, so what it earns there is adena
	// alone, under the Turek order's worth. A spot of its own level near
	// the Turek (the Sobbing and Babbling Winds, 26-27) fits it by no pack
	// model, and with the model off it died there before its party formed.
	leaderSpot = "gludio33_1821_03sm1"
	// gludinSpot is a maker east of Gludin (spawnlist 17_22.xml, levels
	// 15-16), 11000 from its centre: a lower spot (claimLower) the
	// Scavenger fits by the model, holding no source of a wanted item, where
	// the scroll's finder farms until its sale trip.
	gludinSpot = "gludio34_1722_02m1"
	// demandArrived is how near its spot's centre a farmer stands once it
	// walked there: a spot's territory spans a few thousand units.
	demandArrived = 3000
	// demandStep bounds a ledger or organizer step: the ledger builds every
	// demandGap (1 minute), a bot's party fields refresh every demandGap
	// and the organizer plans every PartyTick (30 s).
	demandStep = 4 * time.Minute
	// demandCustAdena pays the shots at the workshop's markup (156 at
	// most 11) past the customer's gear floor (10000).
	demandCustAdena int32 = 20000
	// demandTravel is the organizer's MaxTravel in the party scenario,
	// past the default 20000: the Cleric at the Orc Barracks stands about
	// 22000 from the leader's spot, more or less as the leader moves in its
	// territory (a persona default, D6).
	demandTravel int32 = 30000
	// demandShots is one Soulshot D craft's batch (recipe 20), the
	// customer's shot stock.
	demandShots int32 = 156
	// brigandineTunic is a D grade heavy chest piece (P.Def 103) the Scavenger
	// wears over its Saber: with only the starter shirt and pants (P.Def 97)
	// the kill model has a level 27 Scavenger die before it kills a Turek War
	// Hound (kill 38 s, die 25-32 s, packFight at the earning margin), so it
	// reports no kill time against the order and is no hitter of it. With the
	// tunic it lasts about 45 s and is a hitter of the order.
	brigandineTunic int32 = 352
	// demandCustLevel wears the Saber (D grade from 20) without penalty.
	demandCustLevel int32 = 25
)

// orcBarracks is Gludin's Orc Barracks teleport point (teleports.xml),
// open ground about 3400 to 11000 from the Turek War Hound makers
// (spawnlist/17_21.xml, gludio15_1721_01-04) and about 22000 from the
// leader's spot, within demandTravel of it.
var orcBarracks = botclient.Point{X: -85329, Y: 106369, Z: -3603}

// marketGludin keeps the scenarios whose bots open stores in Gludin
// village from running at once: a bot reads any store in sight.
var marketGludin sync.Mutex

// turekSpots is a spot registry of the datapack's makers holding the Turek
// War Hound and the makers named extra, with DH1's default demand
// settings: the demand party's only order spots, so the order the
// organizer forms for is the Turek's.
func turekSpots(t *testing.T, tg *Target, extra ...string) *botclient.SpotRegistry {
	t.Helper()
	return demandSpots(t, tg, 4+len(extra), func(s *datapack.Spot) bool {
		return slices.ContainsFunc(s.Monsters, func(m datapack.Mob) bool { return m.NPCID == turekWarHound }) || slices.Contains(extra, s.Maker)
	})
}

// demandSpots is a spot registry of the datapack's want makers that keep
// holds, with DH1's default demand settings.
func demandSpots(t *testing.T, tg *Target, want int, keep func(*datapack.Spot) bool) *botclient.SpotRegistry {
	t.Helper()
	dp, err := datapack.Load(tg.Config().Datapack)
	if err != nil {
		t.Fatal(err)
	}
	var spots []datapack.Spot
	for _, s := range dp.Spots() {
		if keep(&s) {
			spots = append(spots, s)
		}
	}
	if len(spots) != want {
		t.Fatalf("%d spots kept, want %d", len(spots), want)
	}
	r := botclient.NewSpotRegistry(spots, 1)
	r.SetDemand(botclient.DefaultDemand())
	return r
}

// runLedger builds board's demand ledger on its own goroutine until the
// test ends (cmd/bots startLedger), joined at cleanup.
func runLedger(t *testing.T, board *botclient.StoreRegistry) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		board.RunLedger(ctx, botclient.SystemClock{})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// awaitLedgerItem waits, for at most demandStep, until board's ledger lists
// item with units outstanding and a hunt worth (DH3, DH4), and returns it.
func awaitLedgerItem(t *testing.T, ctx context.Context, board *botclient.StoreRegistry, item int32) botclient.LedgerItem {
	t.Helper()
	var got botclient.LedgerItem
	untilBy(t, ctx, fmt.Sprintf("the ledger lists %d", item), time.Now().Add(demandStep), func() string {
		it, ok := board.Ledger().Item(item)
		switch {
		case !ok:
			return "not on the ledger"
		case it.Outstanding <= 0 || it.Hunt <= 0:
			return fmt.Sprintf("%+v", it)
		}
		got = it
		return ""
	})
	t.Logf("ledger: %+v", got)
	return got
}

// demandWorkshop runs the scenario's workshop at a board town's point at:
// Create Item 2 and no Soulshot D recipe (an earlier run's forgotten), so
// its shot target's scroll 1804 is a want on the board, with adena past its
// floor pricing it.
func demandWorkshop(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, at botclient.Point, travel *botclient.TravelMap, board *botclient.StoreRegistry) *farmer {
	t.Helper()
	ws := runWorkshop(t, ctx, tg, gm, account, workshopSetup{
		travel: travel, board: board, at: at, session: marketSession,
		level: demandWorkshopLevel, createItem: 2, adena: demandWorkshopAdena,
		forget: []int32{recipeSoulshotD},
		trim:   map[int32]int{soulshotScroll: 0, soulshotD: 0, crystalD: 0, soulOre: 0},
	})
	if known, _ := dwarvenBook(ws); slices.Contains(known, recipeSoulshotD) {
		t.Fatalf("%s knows recipe %d already (book %v): the scroll is no want", ws.name, recipeSoulshotD, known)
	}
	return ws
}

// scavengerPersona is the demand hunt's seller: partyPersona playing
// Damage with no errands, the scroll sale on (DefaultProjectPolicy:
// SellScrolls, SellGrade D) and the recipe project off. Every value is a
// persona default (D6), not a safety limit.
func scavengerPersona() botclient.Persona {
	p := partyPersona()
	p.Role = botclient.RoleDamage
	errandsOff(&p)
	p.Project = botclient.DefaultProjectPolicy()
	p.Project.Enabled = false
	return p
}

// partyScavengerPersona is scavengerPersona with a spot reach of
// demandReach: the demand party's leader, which farms the lower spot it
// stands at (leaderSpot) and reaches the Turek spots its party hunts. A
// farming bot is not stranded (Status.Stranded keeps a bot out of a demand
// party: its pick found no spot of its level in reach and no trip its adena
// pays), and it earns its spot's adena an hour (Status.EarnHour), which the
// Turek order's worth beats at a 0 margin.
func partyScavengerPersona() botclient.Persona {
	p := scavengerPersona()
	p.Spots.MaxTravel, p.Spots.Wander, p.Spots.FarWalk = demandReach, demandReach, demandReach
	p.Spots.Overflow = false
	// Left to its class's spot margin, the potions the Scavenger buys with
	// its adena had it pick a Turek spot alone, ahead of the party: with
	// demandSpotMargin it stays on its lower spot until the organizer
	// forms the party. The scenario ends with the find, before the leader
	// walks to the Turek spot, so what the margin does to that claim
	// (packFits with the Cleric in the crew) is asserted by no step.
	p.Spots.Margin = demandSpotMargin
	// The Scavenger starts with no potions or arrows (strip) and, with its
	// fare in adena, runs out of them within minutes at the lower spot: its
	// supply trip then lands it in Gludio, 50000 from the spots and past its
	// reach, a stranded bot no party seats, before the organizer forms one.
	// The sale trip after the find is not a run-out trip.
	p.Supply.ReturnMinutes = 0
	return p
}

// demandHealerPersona is partyPersona (Support) with no errands. Its brain
// has no spot registry: it farms nothing (EarnHour 0) and is never
// stranded, and stands where the GM recalls it until a party order.
func demandHealerPersona() botclient.Persona {
	p := partyPersona()
	errandsOff(&p)
	return p
}

// runScavengerOn runs, on arm's brain, account's Dwarven Fighter playing persona on board and
// spots, stripped of an earlier run's scroll 1804, adena and consumables
// (ending as end says, at its level), wielding a Saber and wearing a Brigandine
// Tunic (a starter club, or no armor, has it die before it kills a Turek by
// the kill model, packFight, so it would be no hitter of the order), made a
// level demandScavLevel Scavenger with its spoil kit by the GM.
func runScavengerOn(t *testing.T, ctx context.Context, tg *Target, arm supplyArm, gm *GMClient, account string, persona func() botclient.Persona, end stripEnd, items map[int32]datapack.Item, travel *botclient.TravelMap, board *botclient.StoreRegistry, spots *botclient.SpotRegistry) *farmer {
	t.Helper()
	end.level = demandScavLevel
	// The strip ends in town: a Scavenger left on its farming spot is hit there when it logs in,
	// and the server refuses a logout in the attack stance. Both scenarios recall it to its spot.
	if end.at == (botclient.Point{}) {
		end.at = gludinCentre
	}
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), saber, brigandineTunic, soulshotScroll)...), account, &botclient.DwarvenFighter,
		end, saber, brigandineTunic, squiresPants)
	f := bpRunOn(t, ctx, tg, arm, account, &botclient.DwarvenFighter, persona, func(cfg *botclient.BrainConfig) {
		onBoard(travel, board)(cfg)
		cfg.Spots = spots
	})
	gmOn(t, ctx, gm, f, fmt.Sprintf("set class %d", classScavenger))
	becomes(t, ctx, f, classScavenger)
	levelTo(t, ctx, gm, f, demandScavLevel)
	gmOn(t, ctx, gm, f, fmt.Sprintf("skill set %d 1", skillSpoil), fmt.Sprintf("skill set %d 1", skillSweeper))
	return f
}

// demandLog is the organizer's log as the test reads it: every record's
// message and attributes, in order. Its handler runs on the organizer's
// goroutine; mu guards the lines.
type demandLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *demandLog) Enabled(context.Context, slog.Level) bool { return true }

func (l *demandLog) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value)
		return true
	})
	l.mu.Lock()
	l.lines = append(l.lines, b.String())
	l.mu.Unlock()
	return nil
}

func (l *demandLog) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *demandLog) WithGroup(string) slog.Handler      { return l }

// line is the first line of the log starting with prefix, and whether one
// does.
func (l *demandLog) line(prefix string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.lines {
		if strings.HasPrefix(s, prefix) {
			return s, true
		}
	}
	return "", false
}

func (l *demandLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// runOrganizer runs the organizer of bots with policy, reading board's
// ledger on spots (DemandSource, DH5), on its own goroutine until the test
// ends, joined at cleanup. Its log is returned.
func runOrganizer(t *testing.T, bots []botregistry.OrganizedBot, policy botparty.Policy, board *botclient.StoreRegistry, spots *botclient.SpotRegistry) *demandLog {
	t.Helper()
	log := &demandLog{}
	o, err := botregistry.NewOrganizer(botregistry.OrganizerConfig{
		Bots: bots, Policy: policy, Clock: botclient.SystemClock{}, Log: slog.New(log),
		Demand: botregistry.DemandSource{Stores: board, Spots: spots},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		o.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		if t.Failed() {
			t.Logf("organizer log:\n%s", log)
		}
	})
	return log
}

// TestLiveDemandParty plays the demand party of DH3-DH5 (#1060): a Gludio
// workshop of Create Item 2 without the Soulshot D recipe wants its scroll
// (1804) on the board, so the ledger lists it, with a hunt worth. A level
// 27 Scavenger (the scroll's seller, a hitter of the Turek War Hound) and a
// level 30 Cleric (a healer, its non-hitter) stand within the organizer's
// reach of the Turek's spots: the Scavenger farms a lower spot (no wanted
// item's source: adena alone), the Cleric, of no spot registry, waits at
// the Orc Barracks.
// The organizer (demand parties on, a 0 margin, party size 2, its reach
// demandTravel, the workshop at weight 0) forms a demand party on the Turek, the Scavenger leading and
// receiving, the Cleric its non-hitter. The GM grants the Scavenger the
// scroll: it marks its want claim found, and the party ends on the find
// (WhyDemandFound). The Scavenger (adena for its fare and a Scroll of
// Escape) then takes its sale trip, and the scroll sale hands the scroll
// to the workshop, which learns recipe 20. The workshop stands in Gludio,
// where the server's Scroll of Escape lands a bot at the Turek (its restart
// region) and where the bot plans its sale from (#1077). It does not stand
// in Gludin, the nearer town by distance: the Gludio gatekeeper's fare there
// is over the scroll's want, so the sale trip would not go on to it.
func TestLiveDemandParty(t *testing.T) {
	t.Parallel()
	liveDemandParty(t, "dhp", armPresent, armPresent)
}

// TestLiveDemandPartyHunterMarket is TestLiveDemandParty with the healer the hunter at the market
// on the present brain (#1163). The Scavenger, the party's leader and the scroll's seller, and the
// workshop stay the zero arm's: a Scavenger of the new brain is TestLiveDemandPartyScavengerNewBrain's
// (armDemandNewBrain), and the present brain's sells the scroll by its policy.
func TestLiveDemandPartyHunterMarket(t *testing.T) {
	t.Parallel()
	liveDemandParty(t, "dhp", armMarketPresent, armPresent)
}

// TestLiveDemandPartyMarketNewBrain is TestLiveDemandPartyHunterMarket with the healer on the new
// brain: the member of a demand party, which the present brain's leader forms.
func TestLiveDemandPartyMarketNewBrain(t *testing.T) {
	t.Parallel()
	liveDemandParty(t, "dhp", armMarketNewBrain, armPresent)
}

// liveDemandParty is the scenario of TestLiveDemandParty for a healer of arm, an account of the
// group beside the arm's suffix; the workshop's and the Scavenger's too (the arms share no character:
// an arm's Scavenger ends its run on its farming spot, and the next arm would start from what it left).
func liveDemandParty(t *testing.T, group string, arm, scavArm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketGludin)
	ctx := scenarioCtx(t, 20*time.Minute+saleVisit)
	travel, items := townData(t, tg)
	spots := turekSpots(t, tg, leaderSpot)
	lead := spots.Spots()[slices.IndexFunc(spots.Spots(), func(s datapack.Spot) bool { return s.Maker == leaderSpot })]
	leadAt := botclient.Point{X: lead.Center.X, Y: lead.Center.Y, Z: lead.Z}
	walkable := 0
	for _, s := range spots.Spots() {
		d := dist(leadAt, botclient.Point{X: s.Center.X, Y: s.Center.Y})
		if s.Maker != leaderSpot && d > botparty.HuntReach {
			t.Fatalf("spot %s centre %v is %.0f from the leader's spot, want within %d", s.Maker, s.Center, d, botparty.HuntReach)
		}
		if s.Maker != leaderSpot && d <= float64(demandReach) {
			walkable++
		}
	}
	if walkable == 0 {
		t.Fatalf("no Turek spot within the leader's reach %d of its spot: the organizer forms no party for a spot it cannot walk to (#1174)", demandReach)
	}
	board := marketBoard(travel)
	runLedger(t, board)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account(group+arm.suffix, 1)
	scavAcc, _ := tg.Account(group+arm.suffix, 2)
	healAcc, _ := tg.Account(group+arm.suffix, 3)

	ws := demandWorkshop(t, ctx, tg, gm, wsAcc, gludioLanding, travel, board)
	awaitLedgerItem(t, ctx, board, soulshotScroll)

	scav := runScavengerOn(t, ctx, tg, scavArm, gm, scavAcc, partyScavengerPersona, stripEnd{adena: demandScavAdena, carry: map[int32]int32{scrollOfEscape: 1}}, items, travel, board, spots)
	healer := bpRunOn(t, ctx, tg, arm, healAcc, &botclient.HumanMystic, arm.demandHealer(), onBoard(travel, board))
	gmOn(t, ctx, gm, healer, fmt.Sprintf("set class %d", bpCleric))
	becomes(t, ctx, healer, bpCleric)
	levelTo(t, ctx, gm, healer, demandHealerLevel)
	gmOn(t, ctx, gm, healer, fmt.Sprintf("skill set %d 1", pvpHeal), fmt.Sprintf("skill set %d 1", pvpBattleHeal))
	waitFor(t, ctx, healer.name+" knowing its heals", func() bool { return healer.bot.Status().Heals })
	gmTeleport(t, ctx, gm, orcBarracks)
	recallBot(t, ctx, tg, gm, healer.name)
	waitForBy(t, ctx, healer.name+" at the Orc Barracks", time.Now().Add(time.Minute), func() bool {
		return dist(healer.bot.Status().Position, orcBarracks) <= 300
	})
	gmTeleport(t, ctx, gm, leadAt)
	recallBot(t, ctx, tg, gm, scav.name)
	untilBy(t, ctx, scav.name+" farms the lower spot", time.Now().Add(demandStep), func() string {
		if st := scav.bot.Status(); st.Spot != leaderSpot || st.Stranded {
			return fmt.Sprintf("spot %q, stranded %v, earns %.0f, rule %q, no spot %q, at %v", st.Spot, st.Stranded, st.EarnHour, st.Rule, st.NoSpot, st.Position)
		}
		return ""
	})
	t.Logf("%s earns %.0f an hour at the lower spot", scav.name, scav.bot.Status().EarnHour)

	policy := botparty.DefaultPolicy()
	policy.Size, policy.FormPerPass, policy.MaxTravel = 2, 0, demandTravel
	policy.Demand.Parties, policy.Demand.Margin = 1, 0
	policy.Weights.Preset[botparty.PresetWorkshop] = 0
	log := runOrganizer(t, []botregistry.OrganizedBot{
		{Account: wsAcc, Preset: botparty.PresetWorkshop, Bot: ws.bot},
		{Account: scavAcc, Preset: botparty.PresetFarmer, Bot: scav.bot},
		{Account: healAcc, Preset: botparty.PresetSupport, Bot: healer.bot},
	}, policy, board, spots)

	// The party: on the Turek, at one of its spots, the Scavenger leading
	// and receiving, the Cleric its non-hitter, both in it.
	var formed string
	untilBy(t, ctx, "a demand party on the Turek War Hound", time.Now().Add(demandStep), func() string {
		var ok bool
		if formed, ok = log.line("party demand formed"); !ok {
			s, h := scav.bot.Status(), healer.bot.Status()
			return fmt.Sprintf("none formed: %s earns %.0f, stranded %v, kills %v, spoils %v, town %v; %s earns %.0f, stranded %v, attacks %v, heals %v, town %v; replay: %s",
				scav.name, s.EarnHour, s.Stranded, s.OrderKills, s.Spoils, s.Town, healer.name, h.EarnHour, h.Stranded, h.Attacks, h.Heals, h.Town,
				replayDemand(policy, board, spots, map[string]*farmer{scavAcc: scav, healAcc: healer}, map[string]string{scavAcc: botparty.PresetFarmer, healAcc: botparty.PresetSupport}))
		}
		return ""
	})
	t.Logf("organizer: %s", formed)
	for _, want := range []string{fmt.Sprintf("leader=%s", scavAcc), fmt.Sprintf("npc=%d", turekWarHound), fmt.Sprintf("receiver=%s", scav.name), healer.name} {
		if !strings.Contains(formed, want) {
			t.Errorf("formed %q, want %s", formed, want)
		}
	}
	if i := strings.Index(formed, "spot="); i < 0 || !slices.ContainsFunc(spots.Spots(), func(s datapack.Spot) bool {
		return strings.HasPrefix(formed[i+len("spot="):], s.Maker)
	}) {
		t.Errorf("formed %q, want a Turek War Hound spot", formed)
	}
	if strings.Contains(formed, ws.name) {
		t.Errorf("formed %q: the workshop (weight 0) seated", formed)
	}
	waitForBy(t, ctx, healer.name+" in "+scav.name+"'s party", time.Now().Add(2*time.Minute), leaderIs(healer.bot, scav.name))

	// The find: the GM's grant is the Scavenger's, which marks its want
	// claim found; the party ends on it.
	gmTo(t, ctx, gm, scav)
	gmGive(t, ctx, gm, scav, soulshotScroll, 1)
	untilBy(t, ctx, scav.name+" marks its claim found", time.Now().Add(demandStep), func() string {
		if s := scav.bot.Status(); !slices.Contains(s.Found, soulshotScroll) {
			return fmt.Sprintf("found %v, carries %d", s.Found, scav.carries(soulshotScroll))
		}
		return ""
	})
	untilBy(t, ctx, "the demand party ends on the find", time.Now().Add(demandStep), func() string {
		if _, ok := log.line("party demand: " + botparty.WhyDemandFound); !ok {
			return "not ended: " + lastLine(log)
		}
		return ""
	})

	// The sale (DH5 to DH1): the party's receiver takes its sale trip with
	// the find, its escape lands it in Gludio, and the scroll sale hands
	// the scroll to the workshop there.
	awaitScrollSale(t, ctx, travel, ws, scav)
}

// awaitScrollSale waits for scav's sale trip to end in its one trade with
// ws, which pays it adena for the scroll (1804) and learns recipe 20. It
// logs the Scavenger's rule, walk and town as they change, with its distance
// to the nearest board town's point (a scroll sale posts only in a board
// town: within its radius or its town zone, boardTown).
func awaitScrollSale(t *testing.T, ctx context.Context, travel *botclient.TravelMap, ws, scav *farmer) {
	t.Helper()
	towns, last := travel.Towns(), ""
	trace := func() {
		st := scav.bot.Status()
		near := math.Inf(1)
		for _, p := range towns {
			near = min(near, dist(st.Position, p))
		}
		now := fmt.Sprintf("rule %q walk %q spot %q town %q in %v", st.Rule, st.Walk, st.Spot, st.TownName, st.InTown)
		if now != last {
			last = now
			t.Logf("%s: %s at %v, %.0f from a board town", scav.name, now, st.Position, near)
		}
	}
	untilServedBy(t, ctx, ws.name+" buys "+scav.name+"'s scroll and learns recipe 20", time.Now().Add(saleVisit), scav.watch, tradeRefused(scav.watch), func() string {
		trace()
		_, ok := tradeSettled(scav)
		switch known, _ := dwarvenBook(ws); {
		case !ok:
			st := scav.bot.Status()
			return fmt.Sprintf("trade not settled (scavenger rule %q walk %q at %v, workshop rule %q)", st.Rule, st.Walk, st.Position, ws.bot.Status().Rule)
		case !slices.Contains(known, recipeSoulshotD):
			return fmt.Sprintf("book %v, workshop carries %d scrolls", known, ws.carries(soulshotScroll))
		}
		return ""
	})
	if got := otherAdds(scav); len(got) != 1 || got[0].TemplateID != adena || got[0].Count <= 0 {
		t.Errorf("%s was offered %v, want one row of adena", scav.name, got)
	}
	if scav.carries(soulshotScroll) != 0 {
		t.Errorf("%s still carries %d scrolls after the sale", scav.name, scav.carries(soulshotScroll))
	}
}

// replayDemand plans one pass of p over the bots' snapshots and board's
// orders on spots, as the organizer reads them (botregistry), and reports
// the orders and the parties it forms: what a failing forming step names.
func replayDemand(p botparty.Policy, board *botclient.StoreRegistry, spots *botclient.SpotRegistry, bots map[string]*farmer, presets map[string]string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintf("replay panicked: %v", r)
		}
	}()
	l := board.Ledger()
	if l == nil {
		return "no ledger"
	}
	ss := spots.Spots()
	var hunts []botparty.HuntOrder
	for _, o := range l.Orders(ss, 1, true, nil) {
		h := botparty.HuntOrder{NPC: o.NPC, Level: int32(o.Level), Drop: o.Drop, Spoiled: o.Spoiled}
		for _, it := range l.Items {
			if it.Hunt > 0 && it.Outstanding > 0 && slices.Contains(it.Monsters, o.NPC) {
				h.Items = append(h.Items, it.Item)
				h.Units += it.Outstanding
			}
		}
		for _, sp := range o.Spots {
			c := ss[sp.Spot].Center
			h.Spots = append(h.Spots, botparty.OrderSpot{Spot: ss[sp.Spot].Maker, Share: sp.Share, Event: sp.Event, Center: botparty.Point{X: c.X, Y: c.Y, Z: ss[sp.Spot].Z}})
		}
		hunts = append(hunts, h)
	}
	var cands []botparty.Candidate
	for _, a := range slices.Sorted(maps.Keys(bots)) {
		v := bots[a].bot.Status()
		c := botparty.Candidate{
			Account: a, Character: v.Character, Preset: presets[a], ClassID: v.ClassID, Level: v.Level, Heals: v.Heals,
			Position: botparty.Point{X: v.Position.X, Y: v.Position.Y, Z: v.Position.Z}, HP: v.HP, Online: v.State == botclient.StateOnline,
			Leader: v.Leader, Members: v.Members, Spot: v.Spot, Stranded: v.Stranded, Errand: v.Errand, PartyCall: v.PartyCall,
			Spoils: v.Spoils, Attacks: v.Attacks, SignsEvents: v.SignsEvents, EarnHour: v.EarnHour, Sells: v.Sells, Found: v.Found,
			Slot: v.Party, Order: v.Order.String(), Whispered: v.Whispered, NewRun: true,
			PlaysParty: true, SeatsHealer: presets[a] == botparty.PresetSupport, PlaysSupport: presets[a] == botparty.PresetSupport,
		}
		for _, k := range v.OrderKills {
			c.OrderKills = append(c.OrderKills, botparty.OrderKill{NPC: k.NPC, Seconds: k.Seconds, Spots: k.Spots})
		}
		if v.Town != nil {
			c.Town = &botparty.Point{X: v.Town.X, Y: v.Town.Y, Z: v.Town.Z}
		}
		cands = append(cands, c)
	}
	st, _ := botparty.PlanDemand(botparty.State{}, cands, hunts, p, time.Now())
	var b strings.Builder
	for _, h := range hunts {
		fmt.Fprintf(&b, "order npc %d level %d drop %.2f spoiled %.2f items %v units %d spots %d; ", h.NPC, h.Level, h.Drop, h.Spoiled, h.Items, h.Units, len(h.Spots))
	}
	for _, c := range cands {
		fmt.Fprintf(&b, "cand %+v; ", c)
	}
	fmt.Fprintf(&b, "parties %+v", st.Parties)
	return b.String()
}

// lastLine is the log's last line, empty for none.
func lastLine(l *demandLog) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.lines) == 0 {
		return ""
	}
	return l.lines[len(l.lines)-1]
}

// TestLiveDemandScrollShots plays the find's road to the customer (DH1,
// DH6, #1060): a Gludin workshop without the Soulshot D recipe wants its
// scroll, a level 25 customer wielding a Saber demands its shots, and the
// ledger lists the scroll. A level 27 Scavenger farms a lower spot east of
// Gludin (the party scenario holds the Turek order); the GM grants it the
// scroll there, it marks its want claim found, takes its sale trip to
// Gludin and sells the scroll to the workshop by the scroll sale (one
// trade, the workshop's adena for the scroll); the workshop learns the
// recipe. Given a Crystal D and 3
// Soul Ore by the GM, it crafts 156 Soulshots D and lists them in its sell
// store, and the customer buys them there.
func TestLiveDemandScrollShots(t *testing.T) {
	t.Parallel()
	liveDemandScrollShots(t, "dhs", armPresent, armPresent)
}

// TestLiveDemandScrollShotsHunterMarket is TestLiveDemandScrollShots with the customer the hunter
// at the market on the present brain (#1163). The workshop and the Scavenger stay the zero arm's; a
// Scavenger of the new brain is TestLiveDemandScrollShotsScavengerNewBrain's.
func TestLiveDemandScrollShotsHunterMarket(t *testing.T) {
	t.Parallel()
	liveDemandScrollShots(t, "dhs", armMarketPresent, armPresent)
}

// TestLiveDemandScrollShotsMarketNewBrain is TestLiveDemandScrollShotsHunterMarket with the
// customer on the new brain: the demand of its Soulshots D and its buy at the workshop's store.
func TestLiveDemandScrollShotsMarketNewBrain(t *testing.T) {
	t.Parallel()
	liveDemandScrollShots(t, "dhs", armMarketNewBrain, armPresent)
}

// liveDemandScrollShots is the scenario of TestLiveDemandScrollShots for a customer of arm, an
// account of the group beside the arm's suffix; the workshop's and the Scavenger's too (the arms
// share no character: an arm's Scavenger ends its run on its farming spot, and the next arm would
// start from what it left).
func liveDemandScrollShots(t *testing.T, group string, arm, scavArm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketGludin)
	ctx := scenarioCtx(t, 50*time.Minute)
	travel, items := townData(t, tg)
	spots := demandSpots(t, tg, 1, func(s *datapack.Spot) bool { return s.Maker == gludinSpot })
	low := spots.Spots()[0]
	board := marketBoard(travel)
	runLedger(t, board)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account(group+arm.suffix, 1)
	scavAcc, _ := tg.Account(group+arm.suffix, 2)
	custAcc, _ := tg.Account(group+arm.suffix, 3)
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), saber, soulshotScroll)...), custAcc, &botclient.HumanFighter,
		stripEnd{adena: demandCustAdena, level: demandCustLevel}, saber, squiresShirt, squiresPants)

	ws := demandWorkshop(t, ctx, tg, gm, wsAcc, gludinCentre, travel, board)
	cust := runWatched(t, ctx, tg, custAcc, botSetup{class: &botclient.HumanFighter, persona: arm.demandCustomer(), brain: onBoard(travel, board), session: arm.session})
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(cust.visits())
		}
	})
	gmTo(t, ctx, gm, ws)
	recallBot(t, ctx, tg, gm, cust.name)
	untilBy(t, ctx, cust.name+" wields its Saber", time.Now().Add(time.Minute), func() string {
		if !cust.wields(saber) {
			return fmt.Sprintf("carries %d", cust.carries(saber))
		}
		return ""
	})
	awaitLedgerItem(t, ctx, board, soulshotScroll)

	// The hunt: the Scavenger farms a spot below its level east of Gludin
	// (the party scenario holds the Turek order); the GM's grant there is
	// its find, and its supply trip (causeSale) takes the scroll to Gludin.
	scav := runScavengerOn(t, ctx, tg, scavArm, gm, scavAcc, scavengerPersona, stripEnd{adena: demandScavAdena, carry: map[int32]int32{scrollOfEscape: 1}}, items, travel, board, spots)
	gmTeleport(t, ctx, gm, botclient.Point{X: low.Center.X, Y: low.Center.Y, Z: low.Z})
	recallBot(t, ctx, tg, gm, scav.name)
	untilBy(t, ctx, scav.name+" farms the spot east of Gludin", time.Now().Add(stepBound), func() string {
		st := scav.bot.Status()
		i := slices.IndexFunc(spots.Spots(), func(s datapack.Spot) bool { return s.Maker == st.Spot })
		if i < 0 {
			return fmt.Sprintf("spot %q, rule %q, walk %q, no spot %q, at %v", st.Spot, st.Rule, st.Walk, st.NoSpot, st.Position)
		}
		c := spots.Spots()[i].Center
		if d := dist(st.Position, botclient.Point{X: c.X, Y: c.Y}); d > demandArrived {
			return fmt.Sprintf("%.0f from spot %s, rule %q, walk %q", d, st.Spot, st.Rule, st.Walk)
		}
		return ""
	})
	if n, found := scav.carries(soulshotScroll), scav.bot.Status().Found; n != 0 || len(found) != 0 {
		t.Fatalf("%s carries %d scrolls, found %v before the grant", scav.name, n, found)
	}
	gmTo(t, ctx, gm, scav)
	gmGive(t, ctx, gm, scav, soulshotScroll, 1)
	untilBy(t, ctx, scav.name+" marks its claim found", time.Now().Add(demandStep), func() string {
		if s := scav.bot.Status(); !slices.Contains(s.Found, soulshotScroll) {
			return fmt.Sprintf("found %v, carries %d", s.Found, scav.carries(soulshotScroll))
		}
		return ""
	})

	// The sale: the Scavenger's one trade with the workshop, which learns
	// the recipe.
	awaitScrollSale(t, ctx, travel, ws, scav)

	// The craft: a Crystal D and 3 Soul Ore make one batch, which the sell
	// store lists (the customer's shot row, askedShot). A town spell crafts
	// once, at its start (workshopCraft), and the scenario's lasts an hour
	// (workshopPersona): logged in again, the workshop starts its next
	// spell, which crafts what the learned recipe and the given materials
	// make.
	gmTo(t, ctx, gm, ws)
	gmGive(t, ctx, gm, ws, crystalD, 1)
	gmGive(t, ctx, gm, ws, soulOre, 3)
	ws.stop()
	ws = runWatched(t, ctx, tg, wsAcc, botSetup{
		class:   &botclient.DwarvenFighter,
		persona: func() botclient.Persona { return workshopPersona(marketSession) },
		brain:   onBoard(travel, board),
	})
	untilBy(t, ctx, ws.name+" crafts Soulshots D", time.Now().Add(2*stepBound), func() string {
		if n := ws.carries(soulshotD); n <= 0 {
			return fmt.Sprintf("no shots: rule %q, crystals %d, ore %d", ws.bot.Status().Rule, ws.carries(crystalD), ws.carries(soulOre))
		}
		return ""
	})
	stores := len(storeModes(ws))
	awaitStore(t, ctx, ws, storeModeSell, stores, 2*stepBound)

	// The buy: the customer, recalled to the open store (a store's list is
	// a shot source once read, and the customer reads the stores in sight),
	// buys the shots there on its market errand.
	gmTo(t, ctx, gm, ws)
	recallBot(t, ctx, tg, gm, cust.name)
	untilServedBy(t, ctx, cust.name+" buys the workshop's Soulshots D", time.Now().Add(2*stepBound), cust.watch, storeBuyRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreBuy (rule %q)", cust.bot.Status().Rule)
		case cust.carries(soulshotD) <= 0:
			return "no shots carried"
		}
		return ""
	})
	for _, p := range sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy) {
		if p.Target != ws.id {
			t.Errorf("%s bought from %d, want %s's store %d", cust.name, p.Target, ws.name, ws.id)
		}
	}
}
