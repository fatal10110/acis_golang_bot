package status

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID   = int32(0x10000001)
	mateID   = int32(0x10000002)
	leaderID = int32(0x10000003)
	gmID     = int32(0x10000009)
	gatekeep = int32(30006)
)

// rig is a Status as the kernel builds it: a world at t0 with a bot, a
// persona, a configuration with a panel link, and the hooks a test sets before
// it takes the value.
type rig struct {
	t     *testing.T
	w     *botclient.World
	p     *botclient.Persona
	cfg   *botclient.BrainConfig
	build kit.BuildCache
	deps  Deps
	// s is built by value on first use, so a test sets hooks and deps first.
	s *Status
}

// newRig is a level 20 human mystic named Bot, a damage dealer of the default
// persona, with a link and no travel map, no spot registry and no spots.
func newRig(t *testing.T) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.Role = botclient.RoleDamage
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	w.Self.Level, w.Self.ClassID = 20, 10
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 80, 100, 50, 60
	cfg := &botclient.BrainConfig{Persona: p}
	cfg.AttachLink()
	r := &rig{t: t, w: w, cfg: cfg, p: &cfg.Persona}
	return r
}

// status is the value of the rig, built on the first call.
func (r *rig) status() *Status {
	if r.s == nil {
		d := r.deps
		d.World, d.Persona, d.Cfg = r.w, r.p, r.cfg
		d.Build = func() facts.Build { return r.build.Get(r.w.Self.ClassID, r.w.Self.Level, r.p, r.cfg) }
		r.s = New(d)
	}
	return r.s
}

// hooks are the hooks of the rig's value, for a test to set before the first
// snapshot.
func (r *rig) hooks() *Hooks { return r.status().Hooks() }

// board is the latest snapshot.
func (r *rig) board() botclient.Status { return r.cfg.Link().Board().Load() }

// decide is the call after a decision of rule at now.
func (r *rig) decide(rule string, now time.Time) { r.status().Publish(rule, botclient.Action{}, now) }

// spotsOn is a spot registry of one spot "toad" and a spots value over it,
// without a travel map; the bot goes to the spot at once.
func (r *rig) spotsOn() *spots.Spots {
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "toad", Center: datapack.Point{X: 2500, Y: 2000}, MinLevel: 1, MaxLevel: 80, MaximumNPCs: 3},
	}, 1)
	s := spots.New(spots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.deps.Spots = s
	return s
}

// ordersOn is an orders value for the persona that names panel orders, over
// the rig's link.
func (r *rig) ordersOn() *orders.Orders {
	r.p.Features |= 1 << botclient.FeaturePanelOrders
	r.cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gmID}})
	o := orders.New(orders.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Verdicts: make(chan botclient.Verdict, 1),
		React: func(time.Time) {}, Logout: func(time.Time) {}, Allow: func(botclient.Action, time.Time) bool { return true },
	})
	r.deps.Orders = o
	return o
}

// travelOf is a travel map whose gatekeepers stand at xs on the x axis, each
// in a town of its own.
func travelOf(xs ...int32) *botclient.TravelMap {
	var spawns []datapack.Spawn
	for _, x := range xs {
		spawns = append(spawns, datapack.Spawn{NPCID: gatekeep, Positions: []datapack.Position{{X: x}}})
	}
	dp := &datapack.Datapack{
		NPCs:      map[int32]datapack.NPC{gatekeep: {ID: gatekeep, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: spawns}}},
		Teleports: travel.TeleportTable{int(gatekeep): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 100, Location: location.Location{X: 1}}}},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}
