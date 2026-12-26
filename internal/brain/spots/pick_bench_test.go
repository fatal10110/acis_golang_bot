package spots

import (
	"log/slog"
	"math"
	"os"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// BenchmarkPickSpot is the twin of botclient's: one pick (pickSpot) of a level
// 30 bot that holds no spot, over the shipped datapack's whole spot list
// (#1385): the cost of asking every spot the pack-fight model's verdict. The
// spots' centres are folded into a square around the test navigation (the
// walls of splitNav), so about half of them lie within the pick's
// straight-line reach. It skips without BOT_DATAPACK_XML; CI prints the
// numbers and nothing fails on a time. The new brain's pick must not be slower
// than the present one's (about 13 ms).
func BenchmarkPickSpot(bm *testing.B) { benchPick(bm, false) }

// BenchmarkPickSpotLeader is BenchmarkPickSpot for the leader of a bot party of one bot member
// of its own level (asLeader): what a leader's pick costs on top of a solo bot's (#1590): the
// crew's fights (claimHunt, PartyExpRates for a wide band) and the route question of each claim.
func BenchmarkPickSpotLeader(bm *testing.B) { benchPick(bm, true) }

func benchPick(bm *testing.B, leader bool) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		bm.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		bm.Fatal(err)
	}
	spots := dp.Spots()
	moved := make([]datapack.Spot, len(spots))
	copy(moved, spots)
	// Fold the centres into a 100000 square around the navigation's window.
	for i := range moved {
		c := &moved[i].Center
		c.X, c.Y = (c.X%100000+100000)%100000-30000, (c.Y%100000+100000)%100000-30000
	}
	n := splitNav(bm)
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.SetGround(n.Engine)
	// The present bench's knight30: a level 30 human fighter in gear, no potion.
	self := &w.Self
	self.Level, self.PAtk, self.PDef, self.Evasion, self.Accuracy, self.PAtkSpd = 30, 120, 300, 70, 70, 416
	self.HP, self.MaxHP = 2000, 2000
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	cfg := &botclient.BrainConfig{Persona: p, Spots: botclient.NewSpotRegistry(moved, 1), Travel: botclient.NewTravelMap(dp, botclient.SupplyConfig{})}
	var build kit.BuildCache
	profile := func() charmodel.Profile {
		return charmodel.Profile{
			MaxHP: float64(self.MaxHP), PAtk: float64(self.PAtk), PAtkSpd: float64(self.PAtkSpd),
			Accuracy: float64(self.Accuracy), Evasion: float64(self.Evasion), PDef: float64(self.PDef),
		}
	}
	wk := walk.New(w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{})
	s := New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Clock: fakeClock{}, Hooks: Hooks{Profile: profile},
		Build: func() facts.Build { return build.Get(self.ClassID, self.Level, &cfg.Persona, cfg) },
	})
	if leader {
		asLeader(s, 30)
	}
	now := at(1e9)
	here, ok := wk.Locate(wk.Standing(now))
	if !ok {
		bm.Fatal("the bot is not on the navigation")
	}
	far := max(float64(cfg.Persona.Spots.MaxTravel), float64(cfg.Persona.Spots.Wander))
	near := 0
	for i := range moved {
		if math.Sqrt(float64(horizontal2(here.At, Point{X: moved[i].Center.X, Y: moved[i].Center.Y}))) <= far {
			near++
		}
	}
	// One pick, opened by hand, to count the fights it runs.
	opened := s.openFights(now)
	s.pickSpot(now)
	fights := s.visit.fights.computed
	s.closeFights(opened)
	if fights == 0 {
		bm.Fatal("the pick fought no spot: the benchmark measures nothing")
	}
	bm.ResetTimer()
	for range bm.N {
		s.Leave()
		s.visit.retryAt = now.Add(-1)
		s.pickSpot(now)
	}
	bm.ReportMetric(float64(fights), "fights/op")
	bm.ReportMetric(float64(len(moved)), "spots")
	bm.ReportMetric(float64(near), "near-spots")
}
