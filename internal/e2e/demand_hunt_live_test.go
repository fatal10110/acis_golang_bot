package e2e

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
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
	// demandHealerLevel is the issue's healer: over the Turek's level + 5,
	// the party's non-hitter, and within the party band (3) of the
	// Scavenger.
	demandHealerLevel int32 = 30
	// demandWorkshopLevel and Create Item 2 let the workshop make the
	// Soulshot D (craftplan.Targets: the recipe's level at most its Create
	// Item level + 1).
	demandWorkshopLevel int32 = 20
	// demandWorkshopAdena is past the workshop tier's floor (10000) by
	// more than the scroll's want, so its want price is the recipe's worth
	// (DH1, wantPieces), with the town spell's warehouse fees on top.
	demandWorkshopAdena int32 = 40000
	// demandReach is the demand bots' spot reach (SpotPolicy MaxTravel and
	// Wander): short of every Turek spot from where they stand, so no bot
	// walks to one of its own.
	demandReach int32 = 2000
	// demandSpell is the demand bots' town spell (demandTown): longer than
	// a scenario, so no bot picks a spot in it.
	demandSpell = 2 * time.Hour
	// demandStep bounds a ledger or organizer step: the ledger builds every
	// demandGap (1 minute), a bot's party fields refresh every demandGap
	// and the organizer plans every PartyTick (30 s).
	demandStep = 4 * time.Minute
	// demandCustAdena pays the shots at the workshop's markup (156 at
	// most 11) past the customer's gear floor (10000).
	demandCustAdena int32 = 20000
	// demandCustLevel wears the Saber (D grade from 20) without penalty.
	demandCustLevel int32 = 25
)

// orcBarracks is Gludin's Orc Barracks teleport point (teleports.xml),
// open ground about 4400 to 11000 from the Turek War Hound makers
// (spawnlist/17_21.xml, gludio15_1721_01-04): within the organizer's
// HuntReach (40000) of them, beyond demandReach of each.
var orcBarracks = botclient.Point{X: -85329, Y: 106369, Z: -3603}

// marketGludin keeps the scenarios whose bots open stores in Gludin
// village from running at once: a bot reads any store in sight.
var marketGludin sync.Mutex

// turekSpots is a spot registry of the datapack's makers holding the Turek
// War Hound, with DH1's default demand settings: the demand party's only
// order spots, so the order the organizer forms for is the Turek's.
func turekSpots(t *testing.T, tg *Target) *botclient.SpotRegistry {
	t.Helper()
	dp, err := datapack.Load(tg.Config().Datapack)
	if err != nil {
		t.Fatal(err)
	}
	var spots []datapack.Spot
	for _, s := range dp.Spots() {
		if slices.ContainsFunc(s.Monsters, func(m datapack.Mob) bool { return m.NPCID == turekWarHound }) {
			spots = append(spots, s)
		}
	}
	if len(spots) == 0 {
		t.Fatalf("no spot holds the Turek War Hound %d", turekWarHound)
	}
	for _, s := range spots {
		d := dist(orcBarracks, botclient.Point{X: s.Center.X, Y: s.Center.Y})
		if d <= float64(demandReach) || d > botparty.HuntReach {
			t.Fatalf("spot %s centre %v is %.0f from orcBarracks, want past %d and within %d", s.Maker, s.Center, d, demandReach, botparty.HuntReach)
		}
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

// demandWorkshop runs the scenario's workshop in Gludin: Create Item 2 and
// no Soulshot D recipe (an earlier run's forgotten), so its shot target's
// scroll 1804 is a want on the board, with adena past its floor pricing it.
func demandWorkshop(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, travel *botclient.TravelMap, board *botclient.StoreRegistry) *farmer {
	t.Helper()
	ws := runWorkshop(t, ctx, tg, gm, account, workshopSetup{
		travel: travel, board: board, at: gludinCentre, session: marketSession,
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
// SellScrolls, SellGrade D) and the recipe project off, on a town spell
// (demandTown). Every value is a persona default (D6), not a safety limit.
func scavengerPersona() botclient.Persona {
	p := partyPersona()
	p.Role = botclient.RoleDamage
	errandsOff(&p)
	p.Project = botclient.DefaultProjectPolicy()
	p.Project.Enabled = false
	demandTown(&p)
	return p
}

// demandTown holds p's bot on a town spell (townRota) for the scenario,
// where it stands (no idle drift, no hop), with a spot reach of
// demandReach. A bot on a town spell picks no spot: it earns nothing
// (Status.EarnHour 0, which a demand order's worth beats at a 0 margin) and
// is not stranded (Status.Stranded, which keeps a bot out of a demand
// party: a bot whose pick found no spot of its level in reach and no trip
// its adena pays). Its kill times against the ledger's orders
// (Status.OrderKills) do not wait on a spot.
func demandTown(p *botclient.Persona) {
	p.IdleChance = 0
	p.Town = botclient.TownPolicy{
		HopMin: demandSpell, HopMax: demandSpell, StayMin: demandSpell, StayMax: demandSpell,
		FarmMin: demandSpell, FarmMax: demandSpell,
	}
	p.Spots.MaxTravel, p.Spots.Wander, p.Spots.FarWalk = demandReach, demandReach, demandReach
	p.Spots.Overflow = false
}

// demandHealerPersona is partyPersona (Support) with no errands, on a town
// spell (demandTown).
func demandHealerPersona() botclient.Persona {
	p := partyPersona()
	errandsOff(&p)
	demandTown(&p)
	return p
}

// runScavenger runs account's Dwarven Fighter on board and spots, stripped
// of an earlier run's scroll 1804, adena and consumables and wielding a
// Saber (a starter club kills no Turek by the kill model, packFight, so it
// would be no hitter of the order), made a level demandScavLevel Scavenger
// with its spoil kit by the GM.
func runScavenger(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, items map[int32]datapack.Item, travel *botclient.TravelMap, board *botclient.StoreRegistry, spots *botclient.SpotRegistry) *farmer {
	t.Helper()
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), saber, soulshotScroll)...), account, &botclient.DwarvenFighter,
		stripEnd{level: demandScavLevel}, saber, squiresShirt, squiresPants)
	f := bpRun(t, ctx, tg, account, &botclient.DwarvenFighter, scavengerPersona, func(cfg *botclient.BrainConfig) {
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

// TestLiveDemandParty plays the demand party of DH3-DH5 (#1060): a Gludin
// workshop of Create Item 2 without the Soulshot D recipe wants its scroll
// (1804) on the board, so the ledger lists it, with a hunt worth. A level
// 27 Scavenger (the scroll's seller, a hitter of the Turek War Hound) and a
// level 30 Cleric (a healer, its non-hitter) stand at the Orc Barracks,
// within the organizer's reach of the Turek's spots, on a town spell
// (demandTown: no spot of their own, so no earnings and not stranded).
// The organizer (demand parties on, a 0 margin, party size 2, the workshop
// at weight 0) forms a demand party on the Turek, the Scavenger leading and
// receiving, the Cleric its non-hitter. The GM grants the Scavenger the
// scroll: it marks its want claim found, and the party ends on the find
// (WhyDemandFound).
func TestLiveDemandParty(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketGludin)
	ctx := scenarioCtx(t, 20*time.Minute)
	travel, items := townData(t, tg)
	spots := turekSpots(t, tg)
	board := marketBoard(travel)
	runLedger(t, board)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account("dhp", 1)
	scavAcc, _ := tg.Account("dhp", 2)
	healAcc, _ := tg.Account("dhp", 3)

	ws := demandWorkshop(t, ctx, tg, gm, wsAcc, travel, board)
	awaitLedgerItem(t, ctx, board, soulshotScroll)

	scav := runScavenger(t, ctx, tg, gm, scavAcc, items, travel, board, spots)
	healer := bpRun(t, ctx, tg, healAcc, &botclient.HumanMystic, demandHealerPersona, func(cfg *botclient.BrainConfig) {
		onBoard(travel, board)(cfg)
		cfg.Spots = spots
	})
	gmOn(t, ctx, gm, healer, fmt.Sprintf("set class %d", bpCleric))
	becomes(t, ctx, healer, bpCleric)
	levelTo(t, ctx, gm, healer, demandHealerLevel)
	gmOn(t, ctx, gm, healer, fmt.Sprintf("skill set %d 1", pvpHeal), fmt.Sprintf("skill set %d 1", pvpBattleHeal))
	waitFor(t, ctx, healer.name+" knowing its heals", func() bool { return healer.bot.Status().Heals })
	gmTeleport(t, ctx, gm, orcBarracks)
	for _, f := range []*farmer{scav, healer} {
		recallBot(t, ctx, tg, gm, f.name)
		waitForBy(t, ctx, f.name+" at the Orc Barracks", time.Now().Add(time.Minute), func() bool {
			return dist(f.bot.Status().Position, orcBarracks) <= 300
		})
	}

	policy := botparty.DefaultPolicy()
	policy.Size, policy.FormPerPass = 2, 0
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
		}
		for _, k := range v.OrderKills {
			c.OrderKills = append(c.OrderKills, botparty.OrderKill{NPC: k.NPC, Seconds: k.Seconds})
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

// demandCustomerPersona is a customer of the market (customerPersona) with
// the default's Soulshot stock back: its Saber's D shots, which no merchant
// sells, are a supply its market errand buys at a sell store, and a demand
// piece on the board (demandShots).
func demandCustomerPersona() botclient.Persona {
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	customerPersona(&p)
	p.Shop.Soulshots = botclient.DefaultPersona().Shop.Soulshots
	return p
}

// TestLiveDemandScrollShots plays the find's road to the customer (DH1,
// DH6, #1060): a Gludin workshop without the Soulshot D recipe wants its
// scroll, a level 25 customer wielding a Saber demands its shots, and the
// ledger lists the scroll. The GM grants the scroll to a level 27
// Scavenger standing in Gludin, which marks its want claim found and sells
// it to the workshop by the scroll sale (one trade, the workshop's adena
// for the scroll); the workshop learns the recipe. Given a Crystal D and 3
// Soul Ore by the GM, it crafts 156 Soulshots D and lists them in its sell
// store, and the customer buys them there.
func TestLiveDemandScrollShots(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketGludin)
	ctx := scenarioCtx(t, 30*time.Minute)
	travel, items := townData(t, tg)
	spots := turekSpots(t, tg)
	board := marketBoard(travel)
	runLedger(t, board)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account("dhs", 1)
	scavAcc, _ := tg.Account("dhs", 2)
	custAcc, _ := tg.Account("dhs", 3)
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), saber, soulshotScroll)...), custAcc, &botclient.HumanFighter,
		stripEnd{adena: demandCustAdena, level: demandCustLevel}, saber, squiresShirt, squiresPants)

	ws := demandWorkshop(t, ctx, tg, gm, wsAcc, travel, board)
	cust := runWatched(t, ctx, tg, custAcc, botSetup{class: &botclient.HumanFighter, persona: demandCustomerPersona, brain: onBoard(travel, board)})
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

	scav := runScavenger(t, ctx, tg, gm, scavAcc, items, travel, board, spots)
	gmTeleport(t, ctx, gm, gludinCentre)
	recallBot(t, ctx, tg, gm, scav.name)
	gmGive(t, ctx, gm, scav, soulshotScroll, 1)
	untilBy(t, ctx, scav.name+" marks its claim found", time.Now().Add(demandStep), func() string {
		if s := scav.bot.Status(); !slices.Contains(s.Found, soulshotScroll) {
			return fmt.Sprintf("found %v, carries %d", s.Found, scav.carries(soulshotScroll))
		}
		return ""
	})

	// The sale: the Scavenger's one trade with the workshop, which learns
	// the recipe.
	untilServedBy(t, ctx, ws.name+" buys "+scav.name+"'s scroll and learns recipe 20", time.Now().Add(saleVisit), scav.watch, tradeRefused(scav.watch), func() string {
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

	// The craft: a Crystal D and 3 Soul Ore make one batch, which the sell
	// store lists (the customer's shot row, askedShot).
	gmGive(t, ctx, gm, ws, crystalD, 1)
	gmGive(t, ctx, gm, ws, soulOre, 3)
	untilBy(t, ctx, ws.name+" crafts Soulshots D", time.Now().Add(2*stepBound), func() string {
		if n := ws.carries(soulshotD); n <= 0 {
			return fmt.Sprintf("no shots: rule %q, crystals %d, ore %d", ws.bot.Status().Rule, ws.carries(crystalD), ws.carries(soulOre))
		}
		return ""
	})
	stores := len(storeModes(ws))
	awaitStore(t, ctx, ws, storeModeSell, stores, 2*stepBound)

	// The buy: the customer's market errand buys the shots there.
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
