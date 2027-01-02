package loot

// What one decision of the loot rule costs, counted in items looked at and cells
// searched, never timed (#1717).

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// logged is the value of key in the first log line holding msg.
func logged(t *testing.T, log, msg, key string) int {
	t.Helper()
	for line := range strings.Lines(log) {
		if !strings.Contains(line, msg) {
			continue
		}
		for _, f := range strings.Fields(line) {
			if v, ok := strings.CutPrefix(f, key+"="); ok {
				n, err := strconv.Atoi(v)
				if err != nil {
					t.Fatal(err)
				}
				return n
			}
		}
	}
	t.Fatalf("no %s in a %q line of:\n%s", key, msg, log)
	return 0
}

// A bot with a full bag and no adena can take none of a pile, only the potion
// behind it that stacks: the decision that skips every stack looks at each
// queued item twice at most, not once for each item it skipped.
func TestPileLongDecision(t *testing.T) {
	const n = int32(1500)
	r := newRig(t, nil)
	r.w.Self.InvLimit = 80
	items := []botclient.Item{{ObjectID: 0x50000000, TemplateID: potion, Count: 5}}
	for i := range int32(79) {
		items = append(items, botclient.Item{ObjectID: 0x50000001 + i, TemplateID: 3000 + i, Count: 1})
	}
	r.w.Apply(botclient.ItemList{Items: items}, t0)
	for i := range n {
		r.see(stack(pileID+i, i%40, 100+i/40, 0), t0)
	}
	r.see(lies(itemA, potion, 600), t0)
	if got := r.pick(t0.Add(lootGrace)); got != itemA {
		t.Fatalf("clicked %d, want the potion", got)
	}
	log := r.log.String()
	if got := logged(t, log, "a long decision", "skipped"); got != int(n) {
		t.Errorf("skipped %d, want %d", got, n)
	}
	if got, most := logged(t, log, "a long decision", "looked"), 2*int(n+1); got > most {
		t.Errorf("looked at %d items, want %d at most", got, most)
	}
}

// Taking the queue in one order built once gives the items a look at the whole
// queue for each head gave, and leaves the queue as it did: own drops first,
// ties to the earlier queued, ranked heads kept, items gone from the ground
// passed over.
func TestPileScanTakesAsEachLookDid(t *testing.T) {
	const ranked int32 = 4000
	rng := rand.New(rand.NewPCG(1, 2))
	now := t0.Add(time.Minute)
	for round := range 200 {
		var lying []botclient.GroundItem
		var queued []int32
		own := map[int32]bool{}
		for i := range int32(1 + rng.IntN(40)) {
			id := pileID + i
			queued = append(queued, id)
			if rng.IntN(8) == 0 {
				continue // gone from the ground
			}
			it := stack(id, int32(rng.IntN(4))*10, 0, int32(rng.IntN(2))*100)
			if rng.IntN(8) == 0 {
				it.TemplateID = ranked
			}
			own[id] = rng.IntN(10) == 0
			lying = append(lying, it)
		}
		rng.Shuffle(len(queued), func(i, j int) { queued[i], queued[j] = queued[j], queued[i] })
		build := func() *Loot {
			r := newRig(t, nil)
			r.hooks.DemandWants = func(id int32) bool { return id == ranked }
			for _, it := range lying {
				r.w.Apply(botclient.SpawnItem{Item: it}, t0)
			}
			l := r.loot()
			l.visit.on = true
			l.q.items = slices.Clone(queued)
			for id, mine := range own {
				if mine {
					if l.q.own == nil {
						l.q.own = map[int32]bool{}
					}
					l.q.own[id] = true
				}
			}
			return l
		}
		once, each := build(), build()
		var scan pileScan
		for {
			a := once.q.next(once.w.Ground, time.Hour, now, once.clockFrom)
			b := each.q.next(each.w.Ground, time.Hour, now, each.clockFrom)
			if a != b {
				t.Fatalf("round %d: head %d, want %d", round, a, b)
			}
			if a == 0 {
				break
			}
			a = once.pileHead(a, now, &scan)
			b = each.pileHead(b, now, new(pileScan))
			if a != b || !slices.Equal(once.q.items, each.q.items) {
				t.Fatalf("round %d: took %d of %v, want %d of %v", round, a, once.q.items, b, each.q.items)
			}
			once.q.skip()
			each.q.skip()
		}
	}
}

// An item queued as the bot's own drop that its ground record still holds is
// queued once.
func TestGroundScanQueuesOnce(t *testing.T) {
	r := newRig(t, nil)
	it := stack(itemA, 100, 0, 0)
	r.see(it, t0)
	const wolf = 77
	r.fight(wolf, t0)
	r.kill(wolf, it, t0)
	r.loot().groundScan(t0.Add(lootGrace))
	if got := r.loot().q.items; !slices.Equal(got, []int32{itemA}) {
		t.Fatalf("queued %v", got)
	}
}

// A give-up that searched a walk's budget of cells is its decision's last; the
// next one goes on, and the item given up is searched for no more.
func TestPileStopsAfterACostlySearch(t *testing.T) {
	// Across a pond from the bot, which swims no stretch of it: the pick-up is
	// closed and the stand point by the item is reached on foot, round it.
	far := botclient.Point{X: 6100, Y: 500}
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
	pond := nav.WaterBox{X1: 5000, Y1: -100, X2: 5200, Y2: 900, MinZ: -50, MaxZ: 50}
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{pond}))
	if err != nil {
		t.Fatal(err)
	}
	r.onNav(n, botclient.Point{X: 4900, Y: 500})
	// A ring round the item the walk keeps out of, so its search floods the
	// open ground and ends over its budget.
	r.walker = walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{
		Stand: r.stand.Action,
		KarmaArea: func(_, dest botclient.Point) func(x, y int) bool {
			return func(x, y int) bool {
				d := max(abs(x-int(far.X)), abs(y-int(far.Y)))
				return d > 48 && d <= 96
			}
		},
	})
	r.see(stack(1, far.X, far.Y, 0), t0)
	for i := range int32(pileOver) {
		r.see(stack(pileID+i, 2100, 500, 0), t0)
	}
	now := t0.Add(lootGrace)
	if got := r.pick(now); got != 0 {
		t.Fatalf("first decision clicked %d, want none", got)
	}
	spent := r.walker.Cells()
	if spent < walk.Budget {
		t.Fatalf("searched %d cells, want the budget %d", spent, walk.Budget)
	}
	if got := r.pick(now.Add(lootRetry)); got != pileID {
		t.Fatalf("second decision clicked %d, want %d", got, pileID)
	}
	if got := r.walker.Cells(); got != spent {
		t.Fatalf("second decision searched %d cells", got-spent)
	}
	r.loot().End(now.Add(lootRetry))
	if got := logged(t, r.log.String(), "a visit to a ground pile ended", "given_up"); got != 1 {
		t.Fatalf("given up %d, want 1", got)
	}
}

func abs(n int) int { return max(n, -n) }
