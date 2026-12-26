package botclient_test

// The counters TestSpecBrainMetrics does not move (#1087): each spec plays one
// history and holds the counter to the exact count of what happened in it.
// The valuables counters and the market's orders are held by their features'
// own specs.

import (
	"io"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/door"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// metricsOf gives cfg a registry of its own and returns the registry's
// snapshot at the time of s.
func metricsOf(cfg *botclient.BrainConfig) func(s *spec) *botmetrics.Snapshot {
	reg := botmetrics.NewRegistry(botclient.RuleNames()...)
	cfg.Metrics = reg.NewBot()
	return func(s *spec) *botmetrics.Snapshot { return reg.Collect(s.now) }
}

// metricsLabels fails the spec unless the counted labels of got are want's.
func metricsLabels(t *testing.T, name string, got, want map[string]uint64) {
	t.Helper()
	counted := maps.Clone(got)
	maps.DeleteFunc(counted, func(_ string, n uint64) bool { return n == 0 })
	if !maps.Equal(counted, want) {
		t.Errorf("%s %v, want %v", name, counted, want)
	}
}

// Features: kernel.
//
// A decision the pacer holds back is counted paced: an idle bot that picks an
// emote inside the 3 s gap after its last one writes none.
func TestSpecMetricPaced(t *testing.T) {
	cfg := specConfig()
	cfg.Persona.IdleChance, cfg.Persona.Emotes = 1, []int32{2}
	snap := metricsOf(&cfg)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	frames := s.framesFor(10 * time.Minute)
	emotes := 0
	for _, f := range frames {
		if _, ok := f.(botwire.ClientRequestSocialAction); ok {
			emotes++
		}
	}
	if got := snap(s).Paced; got == 0 || emotes == 0 {
		t.Errorf("paced %d with %d emotes written, want both", got, emotes)
	}
}

// Features: kernel, shop.
//
// A server answer short of a segment that crosses a door is counted a door
// replan, one each, and never a desync: the bot walks to a grocer past the
// corridor's door and is stopped short of it again and again.
func TestSpecMetricNavDoorReplan(t *testing.T) {
	const answers = 4
	tmpl := geotest.CorridorDoor()
	tmpl.Opened = true
	doors, err := door.NewTable([]*door.Template{tmpl})
	if err != nil {
		t.Fatal(err)
	}
	nav := *botclient.FixtureNav(t) // the shared one stays without doors
	nav.Doors = botclient.NewDoorTable(nav.Engine, doors, slog.New(slog.NewTextHandler(io.Discard, nil)))
	at := func(p geotest.Point) botclient.Point {
		x, y, z := p.World()
		return botclient.Point{X: int32(x), Y: int32(y), Z: int32(z)}
	}

	cfg := specConfig()
	cfg.Persona.AutoShots = false
	cfg.Persona.Shop.Restock = []botclient.Restock{{Item: botclient.LesserPotion, Min: 100, Max: 100}}
	cfg.Nav = &nav
	cfg.Travel = &botclient.TravelMap{}
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {at(geotest.CorridorEast)}},
		datapack.BuyList{ID: grocerList, NPCID: grocerNPC, Products: []datapack.Product{{ItemID: botclient.LesserPotion, Price: 103}}})
	snap := metricsOf(&cfg)
	s := newSpec(t, cfg)
	self := me(botclient.ClassHumanMystic, 15, 0)
	self.Pos = at(geotest.CorridorWest)
	s.enter(self, botclient.ItemList{Items: []botclient.Item{adena(39004)}})

	walk := s.walks(5 * time.Second)
	for range answers {
		o := botclient.Point{X: walk.Origin.X, Y: walk.Origin.Y, Z: walk.Origin.Z}
		short := botclient.Point{X: o.X + (walk.To.X-o.X)/8, Y: o.Y + (walk.To.Y-o.Y)/8, Z: o.Z}
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: o, Dest: short})
		walk = s.walks(time.Minute)
	}
	got := snap(s)
	if got.NavDoorReplan != answers || got.NavDesync != 0 {
		t.Errorf("door replans %d and desyncs %d, want %d and 0", got.NavDoorReplan, got.NavDesync, answers)
	}
}

// Features: store.
//
// A workshop whose buy store the server shows open is counted one store
// session of its kind.
func TestSpecMetricStoreSessionBuy(t *testing.T) {
	var snap func(*spec) *botmetrics.Snapshot
	s := storeGearEnters(t, storeCrystalDPrice, func(c *botclient.BrainConfig) { snap = metricsOf(c) }, adena(1000000), storeWornWeapon())
	if _, ok := s.storePlayTo(time.Minute, botwire.EncodeRequestPrivateStoreManageBuy()); !ok {
		t.Fatal("the workshop never asked for its buy store's manage window")
	}
	s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{
		{TemplateID: botclient.CraftWeapon, Count: 1, ReferencePrice: 644000},
	}})
	s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{
		{TemplateID: botclient.CraftWeapon, Count: 1, Price: storeGearPrice},
	}))
	metricsLabels(t, "store sessions before the store shows", snap(s).MarketStoreSessions, map[string]uint64{})
	s.storeShownAs(3)
	s.raw(2 * time.Second)
	metricsLabels(t, "store sessions", snap(s).MarketStoreSessions, map[string]uint64{"buy": 1})
}

// Features: store, workshop.
//
// A workshop the server shows open is counted one manufacture session.
func TestSpecMetricStoreSessionManufacture(t *testing.T) {
	reg := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg := workshopConfig(nil)
	cfg.Market, cfg.Stores = reg, reg
	cfg.Persona.Gear.Equip = false
	cfg.Travel = botclient.StoreRowsTravel(0)
	storeFees(&cfg)
	snap := metricsOf(&cfg)
	book := []int32{
		botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp, botclient.StoreRowsHigh, botclient.StoreRowsGear, botclient.StoreRowsMid,
	}
	s := workshopEnter(t, cfg, []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: book}, botclient.RecipeBookItemList{MaxMP: 100},
	}, nil)
	if _, ok := s.storePlayTo(time.Minute, botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)); !ok {
		t.Fatal("the workshop never asked for its manage window")
	}
	offer := func(id, value int32) botwire.WorkshopOffer {
		return botwire.WorkshopOffer{RecipeID: id, Cost: storeFeeOf(value)}
	}
	s.listedRecipes(book, []botwire.WorkshopOffer{
		offer(botclient.WorkshopSwordRcp, 5000), offer(botclient.WorkshopHelmRcp, 3000),
		offer(botclient.StoreRowsGear, 2500), offer(botclient.StoreRowsMid, 10), offer(botclient.StoreRowsHigh, 4000),
	})
	s.storeShownAs(5)
	s.raw(2 * time.Second)
	metricsLabels(t, "store sessions", snap(s).MarketStoreSessions, map[string]uint64{"manufacture": 1})
}

// Features: store, valuables.
//
// A sell store is counted one session once open, and one sale for the row it
// holds less of when it closes; a store that sold nothing counts no sale.
func TestSpecMetricStoreSell(t *testing.T) {
	for _, sold := range []bool{true, false} {
		name, want := "sold", uint64(1)
		if !sold {
			name, want = "unsold", 0
		}
		t.Run(name, func(t *testing.T) {
			v := storeValuables(t, nil)
			floor := storeValuablesOpen(v)
			if sold {
				storeValuablesSells(v, floor)
			} else {
				v.feed(me(0, 20, 0), botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
				v.played(10 * time.Second)
			}
			metricsLabels(t, "store sessions", v.snap().MarketStoreSessions, map[string]uint64{"sell": 1})
			if got := v.snap().MarketStoreSells; got != want {
				t.Errorf("%d store rows sold from, want %d", got, want)
			}
		})
	}
}

// Features: market.
//
// The read of a store's list is counted one peek.
func TestSpecMetricMarketPeek(t *testing.T) {
	cfg := chainConfig(t)
	snap := metricsOf(&cfg)
	s := chainBot(t, cfg, 1000000, nil, marketStore(chainSeller, 80))
	s.marketClicks(chainSeller)
	if got := snap(s).MarketPeeks; got != 1 {
		t.Errorf("%d peeks, want 1", got)
	}
}

// Features: duels.
//
// A duel is counted once, by its result.
func TestSpecMetricDuels(t *testing.T) {
	for label, result := range map[string]botclient.SystemMessage{
		"lost": {ID: botclient.MsgS1WonTheDuel, Text: [2]string{strangerName}},
		"won":  {ID: botclient.MsgS1WonTheDuel, Text: [2]string{"bot1"}},
		"tie":  {ID: botclient.MsgDuelEndedInTie},
	} {
		t.Run(label, func(t *testing.T) {
			cfg := duelSpecConfig()
			snap := metricsOf(&cfg)
			s := duelSpecFighting(t, cfg)
			s.feed(result)
			s.feed(botclient.ExDuelEnd{})
			metricsLabels(t, "duels", snap(s).Duels, map[string]uint64{label: 1})
		})
	}
}

// Features: duels, pvp.
//
// An interrupt cast is counted when it goes out, and then landed when the
// opponent's cast is canceled before its landing time, or too late when that
// time passes. An orc mystic answers its duel opponent's heal of 5 s with
// Dreaming Spirit, a sleep.
func TestSpecMetricPvPInterrupt(t *testing.T) {
	const (
		dreamingSpirit int32 = 1097
		battleHeal     int32 = 1015
		orcMystic      int32 = 49
	)
	for _, tt := range []struct {
		label  string
		cancel bool
	}{{"landed", true}, {"too_late", false}} {
		t.Run(tt.label, func(t *testing.T) {
			cfg := duelSpecConfig()
			cfg.Travel = botclient.FixtureTravelMap()
			botclient.SetSkill(cfg.Travel, dreamingSpirit, datapack.Skill{Type: "SLEEP", Target: "ONE", CastRange: 750, Magic: true, Offensive: true, HitTime: time.Second, Effects: []datapack.Effect{{Name: "Sleep", Time: 30}}})
			botclient.SetSkill(cfg.Travel, battleHeal, datapack.Skill{Type: "HEAL", Target: "ONE", CastRange: 750, Magic: true, HitTime: 5 * time.Second, Power: 100})
			snap := metricsOf(&cfg)
			s := newSpec(t, cfg)
			s.skipsUndecoded = true
			self := me(orcMystic, 20, 0)
			self.CastSpd = 333
			foe := duelSpecFoe(strangerID, strangerName, 300)
			s.enter(self, botclient.SkillList{Skills: []botclient.KnownSkill{{ID: dreamingSpirit, Level: 1}}}, foe)
			s.feed(foe) // the opponent's record starts from a CharInfo seen in play
			s.feed(botclient.ExDuelAskStart{Requester: strangerName})
			s.duelSpecAnswers(duelSpecReply{yes: true})
			s.duelSpecCountdown()
			s.feed(duelSpecWindow(strangerID, strangerName, 100))
			s.feed(botclient.MyTargetSelected{ObjectID: strangerID})
			s.raw(3 * time.Second)
			metricsLabels(t, "interrupts before the heal", snap(s).PvPInterrupts, map[string]uint64{})
			s.feed(botclient.MagicSkillUse{CasterID: strangerID, TargetID: strangerID, SkillID: battleHeal, Level: 1, HitTime: 5 * time.Second, CasterPos: foe.Pos})
			s.raw(2 * time.Second)
			metricsLabels(t, "interrupts", snap(s).PvPInterrupts, map[string]uint64{botmetrics.InterruptCast: 1})
			if tt.cancel {
				s.feed(botclient.MagicSkillCanceled{CasterID: strangerID})
			}
			s.raw(5 * time.Second)
			metricsLabels(t, "interrupts", snap(s).PvPInterrupts, map[string]uint64{botmetrics.InterruptCast: 1, tt.label: 1})
		})
	}
}
