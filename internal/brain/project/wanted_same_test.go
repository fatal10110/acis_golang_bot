package project

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// scanWanted is what refreshWanted answered before it read the board's index of the wants and the set of
// recipe scrolls (#1613): every item of the bag and the private warehouse looked up in the recipe table,
// the held scrolls the bot may sell, and the board's wants read one by one for them.
func (r *rig) scanWanted(now time.Time) map[int32]bool {
	p := r.pj
	if !p.scrollSaleOn() {
		return nil
	}
	held := map[int32]bool{}
	add := func(t int32, n int64) {
		if n > 0 && p.recipeScrolls()[t] != nil {
			held[t] = true
		}
	}
	for _, it := range p.d.World.Inventory.Items {
		add(it.TemplateID, int64(it.Count))
	}
	if st := p.d.Warehouse.Private(); st.Known {
		for _, it := range st.Contents {
			add(it.TemplateID, int64(it.Count))
		}
	}
	if len(held) == 0 {
		return nil
	}
	board := p.d.Market.Board(now)
	var sale []int32
	for s := range held {
		if p.d.Market.SaleScroll(s) && !p.d.Party.CraftAside(s) {
			sale = append(sale, s)
		}
	}
	slices.Sort(sale)
	askers := make([][]int32, len(sale))
	for _, w := range board.Wants() {
		if i := slices.Index(sale, w.Item()); i >= 0 {
			askers[i] = append(askers[i], w.Owner())
		}
	}
	out := map[int32]bool{}
	towns := p.towns(board)
	for i, s := range sale {
		for _, town := range towns {
			if len(askers[i]) == 0 {
				break
			}
			if owners, _ := p.ownersAmong(askers[i], s, town, now); len(owners) > 0 {
				out[s] = true
			}
		}
	}
	return out
}

// TestWantedSameAsScan drives a bot through random changes of what a reading of the wanted scrolls is
// made of, the bag, the board's wants, roster, listings and claims, the open project, the grade sold, a
// scroll kept aside and the bot's own id among them, and holds the set of every reading, kept or worked
// out anew, to the plain reading made from scratch (#1613).
func TestWantedSameAsScan(t *testing.T) {
	scrolls := []int32{scShirt, scProd, scMid, scShot}
	items := append([]int32{scShirt + 1, scMid + 1, 30000}, scrolls...)
	owners := []int32{shopA, shopB, 0x7100, 0x7101, selfID}
	var wanted, unwanted, none int
	for seed := range uint64(120) {
		rng := rand.New(rand.NewPCG(seed, 1613))
		pick := func(s []int32) int32 { return s[rng.IntN(len(s))] }
		r := newRig(t, nil, nil, adena(5000))
		r.workshop(shopA, 100, 5)
		r.workshop(shopB, 20100, int32(rng.IntN(6)))
		if seed%3 == 0 {
			r.know(stored(50, pick(scrolls), 1), stored(51, 30000, 3))
		}
		if seed%5 == 0 {
			r.useParty(pick(scrolls))
		}
		var claim int
		now := at(time.Minute)
		for step := range 60 {
			switch rng.IntN(9) {
			case 0:
				bag := []botclient.Item{adena(5000), {ObjectID: 90, TemplateID: 30001, Count: 1}}
				for i, s := range scrolls {
					if rng.IntN(3) == 0 {
						bag = append(bag, scrollOf(10+int32(i), s))
					}
				}
				r.w.Apply(botclient.ItemList{Items: bag}, now)
			case 1:
				i := rng.IntN(len(scrolls))
				state := []botclient.ItemState{botclient.ItemAdded, botclient.ItemRemoved}[rng.IntN(2)]
				r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: state, Item: scrollOf(10+int32(i), scrolls[i])}}}, now)
			case 2, 3:
				var wants []botclient.WantPiece
				for range rng.IntN(4) {
					wants = append(wants, want(pick(items), int64(1000+rng.IntN(9000))))
				}
				r.board().SetWants(pick(owners), wants)
			case 4:
				var book []int32
				if rng.IntN(3) == 0 {
					book = slices.Clone(r.pj.recipeScrolls()[pick(scrolls)])
				}
				var skip []int32
				if rng.IntN(4) == 0 {
					skip = []int32{pick(scrolls)}
				}
				r.rosterOf(pick(owners), rng.IntN(2), int32(rng.IntN(8)), book, skip)
			case 5:
				if claim == 0 {
					claim, _ = r.board().Claim(Point{X: 40}, false)
					var l botclient.MarketListing
					l.SetKind(botclient.StoreKindSell)
					l.SetOwner(0x7200)
					r.board().Publish(claim, l, now)
				} else {
					r.board().Release(claim)
					claim = 0
				}
			case 6:
				var open *botclient.Project
				if rng.IntN(2) == 0 {
					open = &botclient.Project{Recipe: rMid, Product: mid, Started: t0}
				}
				r.pj.d.Book = botclient.NewProjectBook(open)
			case 7:
				r.p.Project.SellGrade = int32(rng.IntN(3))
			case 8:
				r.w.Self.ObjectID = []int32{selfID, selfID, shopA}[rng.IntN(3)]
			}
			now = now.Add(wantedEvery)
			r.pj.saleTick(now)
			got, want := r.pj.wanted, r.scanWanted(now)
			// A nil set keeps the next decision reading again: the two agree on that too.
			if !maps.Equal(got, want) || (got == nil) != (want == nil) {
				t.Fatalf("seed %d step %d: wanted %v (nil %v), want %v (nil %v)", seed, step, got, got == nil, want, want == nil)
			}
			switch {
			case want == nil:
				none++
			case len(want) == 0:
				unwanted++
			default:
				wanted++
			}
		}
	}
	if wanted < 500 || unwanted < 500 || none < 500 {
		t.Errorf("readings with a wanted scroll %d, with none wanted %d, with none held %d: too few to tell", wanted, unwanted, none)
	}
}
