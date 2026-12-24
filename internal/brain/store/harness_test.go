package store

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type Point = botclient.Point

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

// The tests' cast: the loot templates have a reference price, wooden arrows are sold by an NPC shop.
const (
	selfID     = int32(0x10000001)
	leaderID   = int32(0x10000002)
	wolfID     = int32(0x20000001)
	skinID     = int32(1829)
	swordID    = int32(2370)
	arrowID    = int32(17)
	threadID   = int32(1868)
	adenaObj   = int32(0x30000001)
	skinObj    = int32(102)
	arrowObj   = int32(105)
	swordObj   = int32(107)
	threadObj  = int32(108)
	storeShown = uint8(1)
)

var (
	skinLoot   = botclient.Item{ObjectID: skinObj, TemplateID: skinID, Count: 10, SubCategory: 5}
	arrowsLoot = botclient.Item{ObjectID: arrowObj, TemplateID: arrowID, Count: 50, SubCategory: 5}
	swordLoot  = botclient.Item{ObjectID: swordObj, TemplateID: swordID, Count: 1, BodySlot: 128}
	threadLoot = botclient.Item{ObjectID: threadObj, TemplateID: threadID, Count: 3, SubCategory: 5}

	skinCand   = botclient.StoreItem{Type2: 5, ObjectID: skinObj, TemplateID: skinID, Count: 10, Price: 10, ReferencePrice: 10}
	arrowsCand = botclient.StoreItem{Type2: 5, ObjectID: arrowObj, TemplateID: arrowID, Count: 50, Price: 2, ReferencePrice: 2}
	swordCand  = botclient.StoreItem{ObjectID: swordObj, TemplateID: swordID, Count: 1, BodySlot: 128, Price: 1000, ReferencePrice: 1000}
	threadCand = botclient.StoreItem{Type2: 5, ObjectID: threadObj, TemplateID: threadID, Count: 3, Price: 1, ReferencePrice: 1}
)

func adena(n int32) botclient.Item {
	return botclient.Item{ObjectID: adenaObj, TemplateID: adenaID, Count: n, SubCategory: 5}
}

func travel() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts:  &restart.Table{},
		Spawnlist: &datapack.Spawnlist{},
		Prices:    map[int32]int32{skinID: 10, swordID: 1000, arrowID: 2, threadID: 1},
		BuyLists:  []datapack.BuyList{{ID: 1, NPCID: 30001, Products: []datapack.Product{{ItemID: arrowID, Price: 2}}}},
	}, botclient.SupplyConfig{})
}

// rig is a merchant at the origin of a store town with budget and a 140 % markup, carrying items.
type rig struct {
	t       testing.TB
	w       *botclient.World
	s       *Store
	cfg     *botclient.BrainConfig
	stoodAt time.Time
	// errand, cast and held are what the kernel's facts answer.
	errand, cast, held bool
	// sent are the frames the kernel wrote, in order.
	sent []Action
}

func newRig(t testing.TB, budget int64, items ...botclient.Item) *rig {
	t.Helper()
	r := &rig{t: t}
	r.w, _ = botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	r.w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 30, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	r.w.Self.HP, r.w.Self.MaxHP = 100, 100
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	r.w.Apply(botclient.ItemList{Items: items}, t0)
	p := botclient.DefaultPersona()
	p.Store.Budget, p.Store.MinMarkup, p.Store.MaxMarkup = budget, 140, 140
	r.cfg = &botclient.BrainConfig{Persona: p, Travel: travel(), Stores: botclient.NewStoreRegistry([]Point{{}}, nil, 5, 150)}
	r.s = New(Deps{
		World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Rand: rand.New(rand.NewPCG(1, 2)),
		Errand:  func() bool { return r.errand },
		Cast:    func(time.Time) bool { return r.cast },
		StoodAt: func() time.Time { return r.stoodAt },
	})
	r.s.Wire(func(time.Time) Action { return action(botclient.ActSitStand, []byte{0x56}) })
	r.s.Hooks().Held = func(time.Time) bool { return r.held }
	return r
}

// decide is a decision at now, the frame it wrote told to the store as the kernel's send does.
func (r *rig) decide(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.s.Rule(now)
	if ok && a.Kind() != 0 {
		r.sent = append(r.sent, a)
		r.s.Sent(a, now)
	}
	return a, ok
}

// kinds are the kinds of the frames written so far.
func (r *rig) kinds() []botclient.ActionKind {
	var k []botclient.ActionKind
	for _, a := range r.sent {
		k = append(k, a.Kind())
	}
	return k
}

// manage is the manage list of the opening: the skin and the sword.
func (r *rig) manage(cands ...botclient.StoreItem) {
	r.t.Helper()
	r.s.ManageList(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: cands})
}

// opened takes the store to open at now: the opening's frames, the list and the server showing it.
func (r *rig) opened(now time.Time, cands ...botclient.StoreItem) {
	r.t.Helper()
	r.stoodAt = t0.Add(-time.Hour)
	if a, ok := r.decide(now); !ok || a.Kind() != botclient.ActStoreManage {
		r.t.Fatalf("the opening wrote %v %v, want the manage request", a.Kind(), ok)
	}
	r.manage(cands...)
	for _, want := range []botclient.ActionKind{botclient.ActStoreTitle, botclient.ActStoreList} {
		if a, ok := r.decide(now); !ok || a.Kind() != want {
			r.t.Fatalf("the opening wrote %v %v, want %v", a.Kind(), ok, want)
		}
	}
	r.w.Self.StoreType = storeShown
	if _, ok := r.decide(now); !ok || r.s.step != open {
		r.t.Fatalf("the store is at step %d, want open", r.s.step)
	}
}
