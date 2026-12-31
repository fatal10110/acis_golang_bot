package walk

import (
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// swimClock is a clock the test moves, which tells of its first reading.
type swimClock struct {
	botclient.Clock
	mu    sync.Mutex
	now   time.Time
	asked chan struct{}
}

func (c *swimClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case c.asked <- struct{}{}:
	default:
	}
	return c.now
}

func (c *swimClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// TestSpecTakeSwimTimes: a swim search's wait for the process's gate and its
// run under it are counted apart, once.
func TestSpecTakeSwimTimes(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	lake := Point{X: 5500, Y: 500}
	b, _, _ := newRig(t, n, lake)
	b.world.Self.SwimSpeed = 50
	b.walk.size()
	from := toLoc(mustLocate(t, b, lake).At)
	clock := &swimClock{now: t0, asked: make(chan struct{}, 1)}
	b.walk.clock = clock

	gate := botclient.SwimOutGate()
	gate.Lock()
	done := make(chan bool)
	go func() {
		first := true
		_, ok := b.walk.SwimOut(from, SwimFor{}, func(NavPoint) bool {
			if first {
				first = false
				clock.advance(3 * time.Second)
			}
			return true
		})
		done <- ok
	}()
	<-clock.asked
	clock.advance(7 * time.Second)
	gate.Unlock()
	if !<-done {
		t.Fatal("no swim out")
	}
	if wait, search := b.walk.TakeSwimTimes(); wait != 7*time.Second || search != 3*time.Second {
		t.Errorf("swim times = %v wait, %v search; want 7s and 3s", wait, search)
	}
	if wait, search := b.walk.TakeSwimTimes(); wait != 0 || search != 0 {
		t.Errorf("swim times taken again = %v, %v", wait, search)
	}
}
