package botclient

import (
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// BenchmarkPickSpot is one pick (pickSpot) of a level 30 bot that holds no
// spot, over the shipped datapack's whole spot list (#1385): the cost of
// asking every spot the pack-fight model's verdict. The spots' centres are
// folded into a square around the test navigation (the walls of splitNav),
// so about half of them lie within the pick's straight-line reach. It skips without BOT_DATAPACK_XML; CI prints the
// numbers and nothing fails on a time.
func BenchmarkPickSpot(bm *testing.B) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		bm.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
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
	w, _ := NewWorld(Self{ObjectID: selfID, Name: "bot7"}, t0)
	p := DefaultPersona()
	p.IdleChance = 0
	b := NewBrain(w, NewEvents(64), &recordSender{}, newFakeClock(t0), BrainConfig{Persona: p, Rand: rand.New(rand.NewPCG(1, 2))})
	b.start(t0)
	b.entry = entrySettled
	b.world.Self.Level = 30
	setSquire(b, knight30, 0)
	b.cfg.Spots = NewSpotRegistry(moved, 1)
	n := splitNav(bm)
	b.walk = newWalker(n)
	b.world.SetGround(n.Engine)
	now := at(time.Second)
	here, ok := b.locate(b.standing(now))
	if !ok {
		bm.Fatal("the bot is not on the navigation")
	}
	near := 0
	for i := range moved {
		if !beyondFar(b, here, &moved[i]) {
			near++
		}
	}
	// One pick, opened by hand, to count the fights it runs.
	opened := b.spot.openFights(now)
	b.pickSpot(now)
	fights := b.spot.fights.computed
	b.spot.closeFights(opened)
	if fights == 0 {
		bm.Fatal("the pick fought no spot: the benchmark measures nothing")
	}
	bm.ResetTimer()
	for range bm.N {
		b.leaveSpot()
		b.spot.retryAt = time.Time{}
		b.pickSpot(now)
	}
	bm.ReportMetric(float64(fights), "fights/op")
	bm.ReportMetric(float64(len(moved)), "spots")
	bm.ReportMetric(float64(near), "near-spots")
}
