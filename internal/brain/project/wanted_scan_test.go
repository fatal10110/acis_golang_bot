package project

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestWantedScan holds the scan of the board's wants (wantedOf) to the plain reading of it
// (#1613), over random boards and sets of sale scrolls: a scroll is wanted when some
// town's workshop of those that want exactly it may buy it. The boards also want items that
// share a scroll's low bits, which the scan's mask lets through to the exact test.
func TestWantedScan(t *testing.T) {
	// Two more scrolls, teaching what two of the cast's do, differ from them in bit 5 of the
	// id, so the sale sets use both halves of the mask.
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
