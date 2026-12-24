package trade

import (
	"bytes"
	"log/slog"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type Point = botclient.Point

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The tests' cast: the bot, the buyer, the stack the bot sells at unit adena a unit.
const (
	selfID    = int32(0x10000001)
	buyer     = int32(0x10000091)
	stackObj  = int32(0x30000041)
	stackTmpl = int32(1864)
	stackCnt  = int32(10)
	unit      = int32(50)
	potionObj = int32(0x30000042)
	potionID  = int32(1060)
	adenaObj  = int32(0x30000044)
	skinID    = int32(1829) // loot with a reference price and no shop selling it
	arrowID   = int32(17)   // a shop sells it
	swordID   = int32(1)

	// The hand-over's cast: its recipe and scroll, the scroll's object, the other bot.
	recipeID  = int32(77)
	scrollID  = int32(1900)
	scrollObj = int32(0x30000051)
	otherID   = int32(0x10000c02)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("trade: a rule sets no timer") }

// rig is a Trade on a bot at the world's origin with no navigation (every straight line is
// open), the buyer in sight 50 units north.
type rig struct {
	t       testing.TB
	world   *botclient.World
	tr      *Trade
	cfg     *botclient.BrainConfig
	persona *botclient.Persona
	logs    *bytes.Buffer
}

func travel() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts:  &restart.Table{},
		Spawnlist: &datapack.Spawnlist{},
		Recipes:   map[int32]datapack.Recipe{recipeID: {ID: recipeID, ScrollID: scrollID}},
		Prices:    map[int32]int32{skinID: 10, swordID: 1000, arrowID: 2},
		BuyLists:  []datapack.BuyList{{ID: 1, NPCID: 30001, Products: []datapack.Product{{ItemID: arrowID, Price: 4}}}},
	}, botclient.SupplyConfig{})
}

func newRig(t testing.TB, items ...botclient.Item) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 30, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP = 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.ItemList{Items: items}, t0)
	w.Apply(botclient.CharInfo{ObjectID: buyer, Name: "buyer", Pos: Point{Y: 50}, RunSpeed: 100, Running: true}, t0)
	p := botclient.DefaultPersona()
	p.Trade.Prices = map[int32]int32{stackTmpl: unit}
	cfg := &botclient.BrainConfig{Persona: p, Travel: travel()}
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), testNav(t), walk.Hooks{})
	tr := New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Recorder: errand.NewRecorder(w, log, nil),
		Rand: rand.New(rand.NewPCG(1, 2)), Log: log,
	})
	return &rig{t: t, world: w, tr: tr, cfg: cfg, persona: &cfg.Persona, logs: &logs}
}

// stack is the stack the bot sells; potions are the other item it carries, which no price covers.
func stack() botclient.Item {
	return botclient.Item{ObjectID: stackObj, TemplateID: stackTmpl, Count: stackCnt, Category: 4, SubCategory: 5}
}

func potions() botclient.Item {
	return botclient.Item{ObjectID: potionObj, TemplateID: potionID, Count: 3, Category: 4, SubCategory: 5}
}

func adenaRow(n int32) TradeItem { return TradeItem{ObjectID: adenaObj, TemplateID: adenaID, Count: n} }

func rowOf(it botclient.Item) TradeItem {
	return TradeItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count, SubCategory: it.SubCategory}
}

// request puts the buyer's request in the prompt at now.
func (r *rig) request(now time.Time) {
	r.world.Apply(botclient.SendTradeRequest{SenderID: buyer}, now)
}

// open opens the window with the buyer at now, offering rows.
func (r *rig) open(now time.Time, rows ...TradeItem) {
	r.world.Apply(botclient.TradeStart{PartnerID: buyer, Items: rows}, now)
}

// send is a decision at now, the frame it wrote told to the trade as the kernel's send does.
func (r *rig) send(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.tr.Rule(now)
	if ok {
		r.tr.Sent(a, now)
	}
	return a, ok
}
