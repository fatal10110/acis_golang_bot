package arena

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const selfID = int32(0x10000001)

// box is the arena from x0 to x1 across y -1000 to 1000.
func box(x0, x1 int) datapack.Zone {
	f, err := zone.NewCuboid(x0, x1, -1000, 1000, -1000, 1000)
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		panic(err)
	}
	return z
}

// rig is an Arena over a world with the bot at the origin and a travel map of the arenas given.
type rig struct {
	t       testing.TB
	w       *botclient.World
	a       *Arena
	cfg     *botclient.BrainConfig
	persona *botclient.Persona
}

// newRig is a bot with Arenas mode on, over arenas (the one from x 3000 to 5000 by default), whose
// first trip is due first after its first look.
func newRig(t testing.TB, first time.Duration, arenas ...datapack.Zone) *rig {
	t.Helper()
	if len(arenas) == 0 {
		arenas = []datapack.Zone{box(3000, 5000)}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	persona := &botclient.Persona{PvP: botclient.PvPPolicy{Arenas: true}}
	cfg := &botclient.BrainConfig{ArenaFirst: first, PvPReactMin: 200 * time.Millisecond, PvPReactMax: 600 * time.Millisecond}
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}, Zones: datapack.Zones{Arenas: arenas},
	}, botclient.SupplyConfig{})
	p := pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: cfg, Rand: rand.New(rand.NewPCG(3, 4))})
	a := New(Deps{World: w, Persona: persona, Cfg: cfg, Rand: rand.New(rand.NewPCG(5, 6)), Pvp: p})
	return &rig{t: t, w: w, a: a, cfg: cfg, persona: persona}
}
