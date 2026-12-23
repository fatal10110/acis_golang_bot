package multisell

import (
	"bytes"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/fatal10110/acis_golang/shared/data/xml"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The templates of the exchange tests: list 1001 makes the D dual from two Artisan's
// Swords (a spawned merchant sells them) and 145 Crystal D, and the C dual from two C
// swords no merchant sells and 285 Crystal D. The ids are those of the present brain's
// dual tests (multisell_dual_test.go).
const (
	artisan   int32 = 2000
	cSword    int32 = 2001
	dualD     int32 = 2516
	dualC     int32 = 2561
	smith     int32 = 30526
	vendor    int32 = 30001
	artisanAt int64 = 644000
	crystalsD int64 = 145
)

// fakeClock is a botclient.Clock that never fires: the rules under test set no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("multisell: a test sets no timer")
}

// dualDatapack is the datapack of the exchange tests: a merchant selling the Artisan's
// Sword and a blacksmith opening list 1001 through duals_01.htm, both spawned, over the
// html pages the travel map walks to index the list; Crystal D's reference price is 650,
// so a merchant pays 325.
func dualDatapack(t *testing.T) *datapack.Datapack {
	t.Helper()
	html, _, err := xml.LoadHTMLFS(fs.FS(fstest.MapFS{
		"merchant/30001.htm":  {Data: []byte(`<a action="bypass -h npc_%objectId%_Buy 1">Buy</a><a action="bypass -h npc_%objectId%_Sell">Sell</a>`)},
		"default/30526.htm":   {Data: []byte(`<a action="bypass -h npc_%objectId%_Link common/duals_01.htm">Duals</a>`)},
		"common/duals_01.htm": {Data: []byte(`<a action="bypass -h npc_%objectId%_multisell 1001">Exchange</a>`)},
	}))
	if err != nil {
		t.Fatal(err)
	}
	row := func(product, weapon int32, crystals int) datapack.MultisellRow {
		return datapack.MultisellRow{
			Ingredients: []datapack.MultisellItem{{ItemID: weapon, Count: 1}, {ItemID: weapon, Count: 1}, {ItemID: botclient.CrystalD, Count: crystals}, {ItemID: adenaID, Count: 94250, TaxIngredient: true}},
			Products:    []datapack.MultisellItem{{ItemID: product, Count: 1}},
		}
	}
	sword := func(id int32, grade int, price int32) datapack.Item {
		return datapack.Item{ID: id, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: grade, Price: price, Stats: datapack.Stats{PAtk: 50}}
	}
	dual := func(id int32, grade int, price int32) datapack.Item {
		return datapack.Item{ID: id, Type: "Weapon", BodyPart: "lrhand", Kind: botclient.KindDual, Grade: grade, Price: price, Stats: datapack.Stats{PAtk: 100}}
	}
	return &datapack.Datapack{
		HTML: html,
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
			{NPCID: vendor, Positions: []datapack.Position{{X: 1000}}},
			{NPCID: smith, Positions: []datapack.Position{{X: 3000}}},
		}}}},
		NPCs:     map[int32]datapack.NPC{vendor: {Type: "Merchant"}, smith: {Type: "Folk"}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: vendor, Products: []datapack.Product{{ItemID: artisan, Price: int32(artisanAt)}}}},
		Items: map[int32]datapack.Item{
			artisan: sword(artisan, 1, 700000), cSword: sword(cSword, 2, 90000),
			dualD: dual(dualD, 1, 1000000), dualC: dual(dualC, 2, 2000000),
		},
		Prices: map[int32]int32{botclient.CrystalD: 650},
		Multisells: []datapack.Multisell{{
			Name: botclient.DualList, NPCs: []int32{smith},
			Rows: []datapack.MultisellRow{row(dualD, artisan, int(crystalsD)), row(dualC, cSword, 285)},
		}},
	}
}

// exchangeBot is a Multisell of a bot of a class wielding duals, with the gear policy of
// one that equips and buys, carrying items, over dualDatapack; the clock stands at t0.
func exchangeBot(t *testing.T, items ...botclient.Item) *Multisell {
	t.Helper()
	p := botclient.DefaultPersona()
	p.Gear = botclient.GearPolicy{Equip: true, Buy: true, MaxGrade: 5, KeepAdena: 1000}
	tm := botclient.NewTravelMap(dualDatapack(t), botclient.DefaultSupplyConfig())
	w := world(items...)
	class := botclient.GearClass{Armor: "LIGHT", Weapons: []string{botclient.KindDual}}
	walker := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	return New(Deps{
		World: w, Persona: &p, Cfg: &botclient.BrainConfig{Persona: p, Travel: tm}, Clock: &fakeClock{now: t0},
		Build:  func() facts.Build { return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: class}}} },
		Walker: walker, Recorder: errand.NewRecorder(w, nil, nil),
	})
}

// prices makes a MarketPrice hook of the listed templates' prices.
func prices(p map[int32]int64) func(int32) int64 { return func(id int32) int64 { return p[id] } }

// TestPriceExchange holds how a row is priced with the market's, the store's and the
// workshop's hooks set (docs/new-brain.md section 5): a gear piece no merchant sells and
// the crystals the bot lacks are bought from a store at its price, the crystals carried
// past what FreeCrystals leaves are the ones missing, and a row with a missing piece or
// crystal no store lists is unpriced, its blocker named. It ports the present brain's
// TestDualPlan, TestHeldCrystalCost and TestExchangeBlocker over the new package's pricing.
func TestPriceExchange(t *testing.T) {
	const swords = 2 * artisanAt
	for _, c := range []struct {
		name  string
		item  int32
		bag   []botclient.Item
		hooks Hooks
		// why is the blocker of an unpriced row, "" for a priced one; the others are the
		// offer's.
		why    string
		buy    int
		store  int
		short  [2]int64
		spend  int64
		cost   int64
		stores bool
	}{
		{
			name: "crystals carried, the swords bought from a merchant", item: dualD,
			bag: []botclient.Item{item(botclient.CrystalD, int32(crystalsD))},
			buy: 2, spend: swords, cost: swords + crystalsD*325,
		},
		{
			name: "the swords carried too", item: dualD,
			bag:  []botclient.Item{item(botclient.CrystalD, int32(crystalsD)), item(artisan, 1), item(artisan, 1)},
			cost: crystalsD * 325,
		},
		{
			name: "crystals short, no price anywhere", item: dualD, why: blockCrystalsUnpriced,
			bag: []botclient.Item{item(botclient.CrystalD, 100)},
		},
		{
			name: "crystals short, a store lists them", item: dualD,
			bag:   []botclient.Item{item(botclient.CrystalD, 100)},
			hooks: Hooks{MarketPrice: prices(map[int32]int64{botclient.CrystalD: 99})},
			buy:   2, short: [2]int64{45, 0}, spend: swords + 45*99, cost: swords + 45*99 + 100*325, stores: true,
		},
		{
			// A carried crystal costs the dearer of the store's price and a merchant's.
			name: "a carried crystal costs the store's price when dearer", item: dualD,
			bag:   []botclient.Item{item(botclient.CrystalD, int32(crystalsD))},
			hooks: Hooks{MarketPrice: prices(map[int32]int64{botclient.CrystalD: 500})},
			buy:   2, spend: swords, cost: swords + crystalsD*500,
		},
		{
			name: "free crystals below the carried ones", item: dualD,
			bag: []botclient.Item{item(botclient.CrystalD, int32(crystalsD))},
			hooks: Hooks{
				MarketPrice:  prices(map[int32]int64{botclient.CrystalD: 99}),
				FreeCrystals: func(int32) int64 { return 100 },
			},
			buy: 2, short: [2]int64{45, 0}, spend: swords + 45*99, cost: swords + 45*99 + 100*325, stores: true,
		},
		{
			name: "free crystals none, no price", item: dualD, why: blockCrystalsUnpriced,
			bag:   []botclient.Item{item(botclient.CrystalD, int32(crystalsD))},
			hooks: Hooks{FreeCrystals: func(int32) int64 { return 0 }},
		},
		{
			name: "swords no merchant sells, no price", item: dualC, why: blockPiecesUnpriced,
			bag: []botclient.Item{item(botclient.CrystalD, 285)},
		},
		{
			name: "swords no merchant sells, a store lists them", item: dualC,
			bag:   []botclient.Item{item(botclient.CrystalD, 285)},
			hooks: Hooks{MarketPrice: prices(map[int32]int64{cSword: 50000})},
			store: 2, spend: 100000, cost: 100000 + 285*325, stores: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := exchangeBot(t, c.bag...)
			*m.Hooks() = c.hooks
			src := m.travel().MultisellSources(c.item)
			if len(src) != 1 {
				t.Fatalf("%d sources of template %d, want the one row of list 1001", len(src), c.item)
			}
			o, why := m.priceExchange(c.item, src[0])
			if why != c.why {
				t.Fatalf("row unpriced for %q, want %q", why, c.why)
			}
			if _, ok := m.OfferFor(c.item); ok != (c.why == "") {
				t.Errorf("OfferFor priced %v with the blocker %q", ok, c.why)
			}
			if c.why != "" {
				return
			}
			if len(o.Buy) != c.buy || len(o.Store) != c.store || o.Short != c.short || o.Spend != c.spend || o.Cost != c.cost || o.FromStores() != c.stores {
				t.Errorf("offer buys %v, stores %v, short %v, spends %d, costs %d (from stores %v); want %d, %d, %v, %d, %d (%v)",
					o.Buy, o.Store, o.Short, o.Spend, o.Cost, o.FromStores(), c.buy, c.store, c.short, c.spend, c.cost, c.stores)
			}
		})
	}
}

// TestViaCheaperStore holds that a dual is made at the exchange only while no store
// lists it for less than the row costs (docs/multisell.md section 4: bought where
// cheaper), the store's price read through the market's hook; a row the server refused
// is out. It ports the present brain's TestDualStoreCheaper.
func TestViaCheaperStore(t *testing.T) {
	for _, c := range []struct {
		name    string
		listed  int64
		refused bool
		want    bool
	}{
		{"no store lists it", 0, false, true},
		{"a store lists it for more", 2000000, false, true},
		{"a store lists it for less", 900000, false, false},
		{"the row refused", 0, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := exchangeBot(t, item(botclient.CrystalD, int32(crystalsD)))
			m.Hooks().MarketPrice = prices(map[int32]int64{dualD: c.listed})
			if c.refused {
				m.ex.refused = map[botclient.MultisellSource]bool{m.travel().MultisellSources(dualD)[0]: true}
			}
			if got := m.Via(dualD); got != c.want {
				t.Errorf("Via = %v, want %v", got, c.want)
			}
		})
	}
}

// batch is the workshop's Crystal C batch the CrystalBatch hook answers in the tests: a
// dual made to crystallize, taking the crystals and the two swords.
func batch(buy []int32, short [2]int64, spend int64) func() (Offer, bool) {
	return func() (Offer, bool) {
		return Offer{
			Item: dualD, Batch: true, Gear: []int32{artisan, artisan}, Crystals: [2]int64{crystalsD, 0},
			Buy: buy, Short: short, Spend: spend,
		}, true
	}
}

// TestPlannedBatch holds what the workshop's Crystal C batch (Hooks.CrystalBatch, #982)
// does once the plan has no exchange piece: Planned answers it, Keeps holds its swords
// and crystals out of the junk, and ready trades it only with every ingredient and every
// crystal carried and the adena paid from what is past the floor. With the hook off none
// of it holds.
func TestPlannedBatch(t *testing.T) {
	both := []botclient.Item{item(artisan, 1), item(artisan, 1)}
	crystals := item(botclient.CrystalD, int32(crystalsD))
	for _, c := range []struct {
		name      string
		bag       []botclient.Item
		hook      func() (Offer, bool)
		planned   bool
		keepsD    bool
		keepsSwd  bool
		ready     bool
		wantsRows []needs.Want
	}{
		{name: "the hook off", bag: append([]botclient.Item{crystals}, both...)},
		{
			name: "every ingredient carried", bag: append([]botclient.Item{crystals}, both...), hook: batch(nil, [2]int64{}, 0),
			planned: true, keepsD: true, keepsSwd: true, ready: true,
		},
		{
			name: "the crystals not carried", bag: both, hook: batch(nil, [2]int64{}, 0),
			planned: true, keepsD: true, keepsSwd: true,
		},
		{
			name: "adena owed past the floor", bag: append([]botclient.Item{crystals, item(adenaID, 5000)}, both...), hook: batch(nil, [2]int64{}, 100000),
			planned: true, keepsD: true, keepsSwd: true,
		},
		{
			name: "adena owed and carried", bag: append([]botclient.Item{crystals, item(adenaID, 500000)}, both...), hook: batch(nil, [2]int64{}, 100000),
			planned: true, keepsD: true, keepsSwd: true, ready: true,
		},
		{
			name: "the swords still to buy", bag: []botclient.Item{crystals, item(adenaID, 2000000)}, hook: batch([]int32{artisan, artisan}, [2]int64{}, 2*artisanAt),
			planned: true, keepsD: true, keepsSwd: true,
			wantsRows: []needs.Want{{Row: needs.Row{Item: artisan, Count: 2}, Tier: needs.TierGear, Whole: true, Ingredient: true}},
		},
		{
			name: "the swords still to buy, the adena short", bag: []botclient.Item{crystals, item(adenaID, 1000000)}, hook: batch([]int32{artisan, artisan}, [2]int64{}, 2*artisanAt),
			planned: true, keepsD: true, keepsSwd: true,
		},
		{
			// The market errand buys the store's pieces first: no gear want meanwhile.
			name: "crystals still to buy from a store", bag: []botclient.Item{item(adenaID, 2000000)}, hook: batch([]int32{artisan, artisan}, [2]int64{20, 0}, 2*artisanAt+2000),
			planned: true, keepsD: true, keepsSwd: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := exchangeBot(t, c.bag...)
			m.Hooks().CrystalBatch = c.hook
			if _, ok := m.Planned(); ok != c.planned {
				t.Errorf("Planned = %v, want %v", ok, c.planned)
			}
			if got := m.Keeps(botclient.CrystalD); got != c.keepsD {
				t.Errorf("Keeps(crystal D) = %v, want %v", got, c.keepsD)
			}
			if got := m.Keeps(artisan); got != c.keepsSwd {
				t.Errorf("Keeps(the sword) = %v, want %v", got, c.keepsSwd)
			}
			if _, ok := m.ready(); ok != c.ready {
				t.Errorf("ready = %v, want %v", ok, c.ready)
			}
			if got := m.Wants(); !slices.Equal(got, c.wantsRows) {
				t.Errorf("Wants = %+v, want %+v", got, c.wantsRows)
			}
		})
	}
}

// recorded is a recorder over world w whose lines land in the returned buffer.
func recorded(m *Multisell) *bytes.Buffer {
	var buf bytes.Buffer
	m.d.Recorder = errand.NewRecorder(m.d.World, slog.New(slog.NewTextHandler(&buf, nil)), nil)
	return &buf
}

// dropped is a trip at npcObj whose list never came, twice over: it asks for a talk.
func dropped() Trip {
	t := listing()
	t.Waiting(t0.Add(AnswerWait + time.Second))
	return *t
}

// TestTradeTalksAgain holds both errands' reaction to a list dropped in silence: the NPC
// in sight and selected is talked to again (Talk), and an NPC gone from the world ends the
// visit as lost, recorded with the reason, the NPC shunned and the errand resting. The
// exchange's give-up is "exchange", the rental's "shadow".
func TestTradeTalksAgain(t *testing.T) {
	now := t0.Add(AnswerWait + 2*time.Second)
	type errandOf struct {
		name  errand.ID
		start func(m *Multisell)
		trade func(m *Multisell, now time.Time) (botclient.Action, bool)
		over  func(m *Multisell) (rest time.Time, shunned bool, active bool)
		rest  time.Duration
	}
	errands := []errandOf{
		{
			name: errand.Shadow,
			start: func(m *Multisell) {
				m.rent.v, m.rent.trip = errand.NewVisitOf(vendor, botclient.Point{X: 1000}, npcObj), dropped()
			},
			trade: (*Multisell).shadowTrade,
			over: func(m *Multisell) (time.Time, bool, bool) {
				return m.rent.restUntil, m.rent.shunned.Held(vendor, now), m.rent.v.Active()
			},
			rest: shadowRest,
		},
		{
			name: errand.Exchange,
			start: func(m *Multisell) {
				m.ex.v, m.ex.trip = errand.NewVisitOf(smith, botclient.Point{X: 3000}, npcObj), dropped()
			},
			trade: (*Multisell).exchangeTrade,
			over: func(m *Multisell) (time.Time, bool, bool) {
				return m.ex.restUntil, m.ex.shunned.Held(smith, now), m.ex.v.Active()
			},
			rest: exchangeRest,
		},
	}
	for _, e := range errands {
		for _, inSight := range []bool{true, false} {
			name := e.name.String() + " gone"
			if inSight {
				name = e.name.String() + " in sight"
			}
			t.Run(name, func(t *testing.T) {
				m := exchangeBot(t)
				m.d.World.Self.ObjectID = selfID
				buf := recorded(m)
				if inSight {
					m.d.World.Apply(botclient.NPCInfo{ObjectID: npcObj, NPCID: vendor, Pos: botclient.Point{X: 50}}, t0)
					m.d.World.Target = npcObj
				}
				e.start(m)
				a, ok := e.trade(m, now)
				rest, shunned, active := e.over(m)
				if inSight {
					if !ok || a.Kind() != botclient.ActTalk || a.Object() != npcObj || !active {
						t.Errorf("trade = %v %v, active %v: want a talk to the NPC and the visit going on", a.Kind(), ok, active)
					}
					if buf.Len() != 0 {
						t.Errorf("a give-up was recorded for a visit going on: %s", buf)
					}
					return
				}
				if ok || active || !shunned || !rest.Equal(now.Add(e.rest)) {
					t.Errorf("trade = %v: want the visit ended, its NPC shunned and the errand resting until %v; rest %v, shunned %v, active %v", ok, now.Add(e.rest), rest, shunned, active)
				}
				for _, want := range []string{"errand=" + e.name.String(), "step=" + errand.StepList.String(), "reason=" + errand.ReasonLost.String()} {
					if !strings.Contains(buf.String(), want) {
						t.Errorf("the give-up line %q lacks %q", buf.String(), want)
					}
				}
			})
		}
	}
}

// TestBlockers holds the first condition keeping the exchange from starting, in the order
// of the chain, for a bot whose class wields duals: the priced and unpriced rows of list
// 1001 with the market's hook off or set, a plan that holds no exchange, and the
// workshop's batch waiting on merchants, stores, adena, the rest or the shunned NPCs. It
// ports the present brain's TestExchangeBlocker.
func TestBlockers(t *testing.T) {
	crystals := item(botclient.CrystalD, int32(crystalsD))
	priced := Hooks{MarketPrice: prices(map[int32]int64{botclient.CrystalD: 99})}
	// offer is a batch of the dual row with its list's source, as a workshop makes one.
	offer := func(m *Multisell, mod func(*Offer)) func() (Offer, bool) {
		return func() (Offer, bool) {
			o := Offer{
				Item: dualD, Src: m.travel().MultisellSources(dualD)[0], Batch: true,
				Gear: []int32{artisan, artisan}, Crystals: [2]int64{crystalsD, 0},
			}
			mod(&o)
			return o, true
		}
	}
	for _, c := range []struct {
		name  string
		bag   []botclient.Item
		hooks Hooks
		setup func(m *Multisell)
		batch func(o *Offer)
		want  string
	}{
		{name: "persona off", setup: func(m *Multisell) { m.d.Persona.Gear.Buy = false }, want: blockPersona},
		{name: "no price anywhere", want: blockCrystalsUnpriced},
		{
			name: "rows priced, none in the plan", bag: []botclient.Item{crystals}, want: blockNotPlanned,
		},
		{
			name: "swords no merchant sells", bag: []botclient.Item{item(botclient.CrystalD, 285)},
			setup: func(m *Multisell) {
				m.ex.refused = map[botclient.MultisellSource]bool{m.travel().MultisellSources(dualD)[0]: true}
			},
			want: blockPiecesUnpriced,
		},
		{
			name: "every row refused", bag: []botclient.Item{crystals}, hooks: priced,
			setup: func(m *Multisell) {
				m.ex.refused = map[botclient.MultisellSource]bool{}
				for _, id := range []int32{dualD, dualC} {
					m.ex.refused[m.travel().MultisellSources(id)[0]] = true
				}
			},
			want: blockRefused,
		},
		{name: "swords to buy", bag: []botclient.Item{crystals}, batch: func(o *Offer) { o.Buy = []int32{artisan, artisan} }, want: blockMerchantBuy},
		{name: "gear at stores", bag: []botclient.Item{crystals}, batch: func(o *Offer) { o.Store = []int32{artisan} }, want: blockStoreGear},
		{name: "crystals at stores", bag: []botclient.Item{crystals}, batch: func(o *Offer) { o.Short = [2]int64{5, 0} }, want: blockStoreCrystals},
		{name: "adena short", bag: []botclient.Item{crystals, item(adenaID, 1500)}, batch: func(o *Offer) { o.Spend = 5000 }, want: blockAdena},
		{
			name: "resting", bag: []botclient.Item{crystals}, batch: func(*Offer) {},
			setup: func(m *Multisell) { m.ex.restUntil = t0.Add(time.Minute) }, want: blockRest,
		},
		{
			name: "every NPC shunned", bag: []botclient.Item{crystals}, batch: func(*Offer) {},
			setup: func(m *Multisell) { m.ex.shunned.Set(smith, t0.Add(time.Minute)) }, want: blockShunned,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := exchangeBot(t, c.bag...)
			*m.Hooks() = c.hooks
			if c.setup != nil {
				c.setup(m)
			}
			if c.batch != nil {
				m.Hooks().CrystalBatch = offer(m, c.batch)
			}
			if got := m.blocker(t0); got != c.want {
				t.Errorf("blocker = %q, want %q", got, c.want)
			}
		})
	}
}
