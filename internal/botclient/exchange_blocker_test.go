package botclient

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestExchangeBlocker checks the first condition that keeps the dual
// exchange from starting (#776, #901): the fleet of the home run 091417a
// (adena, no crystal carried, none listed in a store) is blocked by the
// price of Crystal D, and each later link of the chain names itself once the
// one before it holds; a class that wields no dual, or a ready exchange,
// has none.
func TestExchangeBlocker(t *testing.T) {
	smith := func(b *Brain) *MultisellSource { return &b.cfg.Travel.multisells[dualSword][0] }
	crystalsListed := func(b *Brain) { b.listings.prices = map[int32]int64{crystalD: 99} }
	tests := []struct {
		name  string
		items []Item
		setup func(b *Brain)
		want  string
	}{
		{name: "fleet: adena only, no crystal anywhere", items: []Item{adenaStack(2000000)}, want: blockCrystalsUnpriced},
		{name: "fleet: a shadow sword worn over a kept one", items: []Item{adenaStack(2000000), wornShadow(200), shKeptArtisan}, setup: shadowWorn, want: blockCrystalsUnpriced},
		{
			// The fleet once a store lists Crystal D: the worn shadow weapon
			// weighs as the kept permanent one, so the dual is planned.
			name: "crystals listed, a shadow sword worn over a kept one", items: []Item{adenaStack(2000000), wornShadow(200), shKeptArtisan},
			setup: func(b *Brain) { shadowWorn(b); crystalsListed(b) }, want: blockMerchantBuy,
		},
		{name: "a human fighter", items: []Item{adenaStack(2000000)}, setup: func(b *Brain) { b.world.Self.ClassID = 0 }},
		{name: "persona buys no gear", items: []Item{adenaStack(2000000)}, setup: func(b *Brain) { b.persona.Gear.Buy = false }, want: blockPersona},
		{name: "persona wears no gear", items: []Item{adenaStack(2000000)}, setup: func(b *Brain) { b.persona.Gear.Equip = false }, want: blockPersona},
		{name: "no dual indexed", items: []Item{adenaStack(2000000)}, setup: func(b *Brain) { b.cfg.Travel.dualGear = nil }, want: blockNoIndex},
		{name: "no merchant sells the swords, no store lists them", items: []Item{adenaStack(2000000)}, setup: func(b *Brain) { b.cfg.Travel.spawnedSold = nil }, want: blockPiecesUnpriced},
		{name: "swords unpriced, crystals unpriced too", items: []Item{adenaStack(2000000), dualC1}, setup: func(b *Brain) { dualExpertise(b, 2) }, want: blockCrystalsUnpriced},
		{
			name: "every row refused", items: dualReadyItems(),
			setup: func(b *Brain) {
				b.exchange.refused = map[MultisellSource]bool{}
				for _, id := range b.cfg.Travel.dualGear {
					b.exchange.refused[b.cfg.Travel.MultisellSources(id)[0]] = true
				}
			},
			want: blockRefused,
		},
		{
			name:  "a dual worn: no exchange piece in the plan",
			items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals), {ObjectID: 620, TemplateID: dualSword, Count: 1, Equipped: true, BodySlot: partLRHand}},
			want:  blockNotPlanned,
		},
		{name: "crystals carried, the swords to buy at the merchant", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, want: blockMerchantBuy},
		{
			name: "swords from a store", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)},
			setup: func(b *Brain) {
				b.cfg.Travel.spawnedSold = nil
				b.listings.prices = map[int32]int64{artisansSword: 1000}
			},
			want: blockStoreGear,
		},
		{name: "swords carried, crystals at a store", items: append([]Item{adenaStack(2000000)}, dualArtisan1, dualArtisan2), setup: crystalsListed, want: blockStoreCrystals},
		{
			name: "a row taking adena the bot lacks", items: []Item{adenaStack(1000), dualCrystalStack(dualCrystals), dualArtisan1, dualArtisan2},
			setup: func(b *Brain) { smith(b).list.rows[0].Ingredients[3].TaxIngredient = false },
			want:  blockAdena,
		},
		{name: "ready, the rest not over", items: dualReadyItems(), setup: func(b *Brain) { b.exchange.restUntil = at(time.Hour) }, want: blockRest},
		{name: "ready, the blacksmith shunned", items: dualReadyItems(), setup: func(b *Brain) { b.exchange.shunned.set(dualSmith, at(time.Hour)) }, want: blockShunned},
		{name: "ready, no blacksmith spawned in reach", items: dualReadyItems(), setup: func(b *Brain) { b.cfg.Travel.spawns[dualSmith] = []Point{{X: 900000}} }, want: blockNoNPC},
		{name: "ready, a visit is due", items: dualReadyItems()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.exchangeBlocker(at(time.Second)); got != tt.want {
				t.Fatalf("exchangeBlocker = %q, want %q", got, tt.want)
			}
			// The ingredients are all carried exactly while the blocker is a
			// visit's own (the rest, the NPCs) or none.
			ready := slices.Contains([]string{"", blockRest, blockShunned, blockNoNPC}, tt.want) && tt.name != "a human fighter"
			if _, got := b.exchangeReady(); got != ready {
				t.Fatalf("exchangeReady = %v with blocker %q", got, tt.want)
			}
		})
	}
}

// shadowWorn teaches b's map the shadow weapons, as the travel map of the
// game data has them, so a worn shadow weapon weighs as the kept permanent
// one (gear.go keptWeapon).
func shadowWorn(b *Brain) {
	m := b.cfg.Travel
	all := msTemplatesWith(shadowTemplates)
	for id, it := range dualTemplates {
		all[id] = it
	}
	m.gear, m.shopGear = indexGear(all, m.cheapest)
	m.shadows, m.shadowWeapons = indexShadows(all), indexShadowWeapons(all)
}

// TestExchangeNote checks the blocker's line and counter: INFO once, DEBUG
// while the blocker stays within the window, INFO and a count again when it
// changes or the window passes, nothing for a bot no exchange serves.
func TestExchangeNote(t *testing.T) {
	var logs bytes.Buffer
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{ExchangeBlockers: ExchangeBlockerNames()})
	b := newDualBrain(t, adenaStack(2000000))
	b.log, b.metrics = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo})), reg.NewBot()
	infos := func() int { return strings.Count(logs.String(), "exchange: not ready") }
	counted := func() map[string]uint64 { return reg.Collect(t0).ExchangeBlocked }

	b.exchangeNote(at(time.Second))
	if infos() != 1 || !strings.Contains(logs.String(), "blocker="+blockCrystalsUnpriced) || counted()[blockCrystalsUnpriced] != 1 {
		t.Fatalf("first note: %d lines %q, counted %v", infos(), logs.String(), counted())
	}
	// Within the check interval, and past it with the same blocker within
	// the window: no INFO line, no count.
	b.exchangeNote(at(30 * time.Second))
	b.exchangeNote(at(2 * time.Minute))
	b.exchangeNote(at(9 * time.Minute))
	if infos() != 1 || counted()[blockCrystalsUnpriced] != 1 {
		t.Fatalf("repeated within the window: %d lines, counted %v", infos(), counted())
	}
	b.exchangeNote(at(11 * time.Minute))
	if infos() != 2 || counted()[blockCrystalsUnpriced] != 2 {
		t.Fatalf("after the window: %d lines, counted %v", infos(), counted())
	}
	// A changed blocker logs and counts at once.
	b.listings.prices = map[int32]int64{crystalD: 99}
	b.exchangeNote(at(13 * time.Minute))
	if infos() != 3 || counted()[blockMerchantBuy] != 1 {
		t.Fatalf("a changed blocker: %d lines, counted %v", infos(), counted())
	}
	// No dual class: nothing.
	logs.Reset()
	b.world.Self.ClassID = 0
	b.exchangeNote(at(40 * time.Minute))
	if logs.Len() != 0 || len(counted()) != 2 {
		t.Fatalf("a human fighter: logged %q, counted %v", logs.String(), counted())
	}
}
