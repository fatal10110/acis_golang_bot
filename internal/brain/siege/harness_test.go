package siege

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	foeID  = int32(0x10000020)
	clanID = int32(7)
	// castle is the residence of the bot's battlefield (field 2), hall the clan hall's (field 1).
	castle = 5
	hall   = 34
)

// field is the battlefield of residence from x0 to x1 across y -1000 to 1000.
func field(x0, x1, residence int) datapack.Zone {
	f, err := zone.NewCuboid(x0, x1, -1000, 1000, -1000, 1000)
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		panic(err)
	}
	z.ResidenceID = residence
	return z
}

// rig is a Siege over a world with the bot at x 0, a travel map of two battlefields (the clan hall's from
// x 7400 to 9000, the castle's from x 3000 to 7000) and a pvp for the relations.
type rig struct {
	t       testing.TB
	w       *botclient.World
	s       *Siege
	p       *pvp.Pvp
	persona *botclient.Persona
}

// newRig is a bot of the clan whose Siege mode is siege.
func newRig(t testing.TB, siege bool) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", ClanID: clanID, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	persona := &botclient.Persona{PvP: botclient.PvPPolicy{Siege: siege}}
	cfg := &botclient.BrainConfig{PvPReactMin: 200 * time.Millisecond, PvPReactMax: 600 * time.Millisecond}
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		Zones: datapack.Zones{Sieges: []datapack.Zone{field(7400, 9000, hall), field(3000, 7000, castle)}},
	}, botclient.SupplyConfig{})
	p := pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: cfg, Rand: rand.New(rand.NewPCG(3, 4))})
	s := New(Deps{World: w, Persona: persona, Cfg: cfg, Pvp: p})
	p.AddWake(s.Wake)
	p.Hooks().SiegeFoe, p.Hooks().SiegeAlly, p.Hooks().SameField, p.Hooks().CombatZone = s.SiegeFoe, s.SiegeAlly, s.SameField, s.CombatZone
	return &rig{t: t, w: w, s: s, p: p, persona: persona}
}

// feed applies ev to the world and keeps it in pvp, as the kernel does, and returns the reaction time.
func (r *rig) feed(ev botclient.Event, now time.Time) time.Time {
	r.t.Helper()
	r.w.Apply(ev, now)
	return r.p.Keep(ev, now)
}

// at moves the bot to x.
func (r *rig) at(x int32, now time.Time) {
	r.t.Helper()
	r.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: x}, Fast: true}, now)
}

// side gives the bot the siege state side with a UserInfo, as the server does as a siege starts.
func (r *rig) side(rel int32, now time.Time) time.Time {
	r.t.Helper()
	return r.feed(botclient.UserInfo{ObjectID: selfID, Name: "bot7", ClanID: clanID, Relation: rel, HP: 100, MaxHP: 100}, now)
}

// entered is the notice 283 at now: the bot stands inside a battlefield that runs.
func (r *rig) entered(now time.Time) {
	r.t.Helper()
	r.feed(botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}, now)
}

// attackers and defenders are the lists of castle with the bot's clan on them.
func list(castleID int32, defender bool, side int32) botclient.Event {
	clans := []botwire.SiegeClan{{ClanID: clanID, Side: side}}
	if defender {
		return botclient.SiegeDefenderList{CastleID: castleID, Clans: clans}
	}
	return botclient.SiegeAttackerList{CastleID: castleID, Clans: clans}
}
