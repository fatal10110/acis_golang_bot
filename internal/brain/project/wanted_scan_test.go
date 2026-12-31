package project

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestWantedScan holds the reading of the board's wants (wantedOf, through the board's index of
// them) to the plain reading of it (#1613), over random boards and sets of sale scrolls: a scroll is
// wanted when some town's workshop of those that want exactly it may buy it. The boards also want
// items whose ids are near a scroll's.
func TestWantedScan(t *testing.T) {
	// Two more scrolls, teaching what two of the cast's do.
	aliases := map[int32]int32{scMid + 32: scMid, scShot + 32: scShot}
	scrolls := []int32{scShirt, scProd, scMid, scShot, scMid + 32, scShot + 32}
	var items []int32
	for _, s := range scrolls {
		items = append(items, s, s+64, s+128, s+1)
	}
	var found int
	for seed := range uint64(400) {
		rng := rand.New(rand.NewPCG(seed, 3))
		r := newRig(t, nil, noProject, adena(5000))
		// The bot's own copy takes the aliases: the process's table is read only.
		r.pj.scrolls = maps.Clone(r.pj.recipeScrolls())
		for id, like := range aliases {
			r.pj.scrolls[id] = r.pj.scrolls[like]
		}
		for w := range int32(rng.IntN(6)) {
			owner := 0x7100 + w
			var wants []botclient.WantPiece
			for range rng.IntN(4) {
				wants = append(wants, want(items[rng.IntN(len(items))], int64(1000+rng.IntN(9000))))
			}
			r.board().SetWants(owner, wants)
			var book []int32
			if rng.IntN(4) == 0 {
				book = []int32{9000 + int32(rng.IntN(40))}
			}
			r.rosterOf(owner, rng.IntN(2), int32(rng.IntN(8)), book, nil)
		}
		var sale []int32
		for _, s := range scrolls {
			if rng.IntN(2) == 0 {
				sale = append(sale, s)
			}
		}
		slices.Sort(sale)
		now := t0.Add(time.Minute)
		board := r.pj.d.Market.Board(now)
		want := map[int32]bool{}
		for _, s := range sale {
			var askers []int32
			for _, w := range board.Wants() {
				if w.Item() == s {
					askers = append(askers, w.Owner())
				}
			}
			for _, town := range r.pj.towns(board) {
				if owners, _ := r.pj.ownersAmong(askers, s, town, now); len(askers) > 0 && len(owners) > 0 {
					want[s] = true
				}
			}
		}
		if got := r.pj.wantedOf(board, sale, now); !maps.Equal(got, want) {
			t.Fatalf("seed %d: wanted %v of %v, want %v", seed, got, sale, want)
		}
		found += len(want)
	}
	if found < 100 {
		t.Errorf("the random boards want %d sale scrolls, too few to tell", found)
	}
}

// TestWantedOfReadsOneViewsWants is that the wants of every scroll are those of the view the reading
// began with (#1613): a workshop's check reads the board again, which overwrites that view, and a want
// gone meanwhile is read with the others all the same, as one scan of the wants read it.
func TestWantedOfReadsOneViewsWants(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000))
	r.workshop(shopA, 100, 5)
	r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000), want(scShirt, 9000)})
	now := t0.Add(time.Minute)
	board := r.pj.d.Market.Board(now)
	r.board().SetWants(shopA, nil)
	got := r.pj.wantedOf(board, []int32{scShirt, scMid}, now)
	if !maps.Equal(got, map[int32]bool{scShirt: true, scMid: true}) {
		t.Fatalf("wanted %v, want both scrolls of the view's wants", got)
	}
}
