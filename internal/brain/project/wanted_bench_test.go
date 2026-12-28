package project

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// benchItems are the items the bench board's workshops want: the four recipe scrolls of the cast among
// 577, the wanted items of the second recipe night's board (#1613).
func benchItems() []int32 {
	out := []int32{scShirt, scProd, scMid, scShot}
	for id := int32(20000); len(out) < 577; id++ {
		out = append(out, id)
	}
	return out
}

// benchBoard gives the rig a board of the size the second recipe night ran at (market-final.json,
// #1613): 68 listings, 100 workshops of 128 wants each on the roster, 963 customers' demand and 1920
// claims.
func benchBoard(r *rig) *botclient.StoreRegistry {
	return benchBoardWith(r, func(w int32) (book, skip []int32) {
		book = make([]int32, 20)
		for j := range book {
			book[j] = 9000 + w + int32(j)
		}
		return book, nil
	})
}

// benchBoardWith is benchBoard with the book and the skips of the roster's workshop w as entry(w) has
// them.
func benchBoardWith(r *rig, entry func(w int32) (book, skip []int32)) *botclient.StoreRegistry {
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 20000}}, nil, 500, 1)
	r.cfg.Market = reg
	for i := range int32(68) {
		claim, ok := reg.Claim(Point{X: i%2*20000 + i*3}, i%3 == 0)
		var l botclient.MarketListing
		l.SetOwner(0x30000 + i)
		l.SetName("store")
		switch {
		case i%3 == 0:
			l.SetKind(botclient.StoreKindManufacture)
			l.SetCreateItem(5)
			l.SetMaxMP(500)
			var row botclient.MarketCraftRow
			row.SetRecipe(9000 + i)
			row.SetFee(10)
			l.SetCraft([]botclient.MarketCraftRow{row})
		default:
			l.SetKind(botclient.StoreKindSell)
			var rows []botclient.MarketSellRow
			for _, item := range []int32{matA, matB, gem, mid} {
				var row botclient.MarketSellRow
				row.SetItem(item)
				row.SetCount(10)
				row.SetPrice(40 + i)
				rows = append(rows, row)
			}
			l.SetSell(rows)
		}
		if !ok || !reg.Publish(claim, l, t0) {
			r.t.Fatal("the board refused a listing")
		}
	}
	items := benchItems()
	for w := range int32(100) {
		owner := 0x20000 + w
		wants := make([]botclient.WantPiece, 128)
		for j := range wants {
			wants[j].SetItem(items[(int(w)*128+j)%len(items)])
			wants[j].SetUnits(10)
			wants[j].SetPrice(1000 + int64(w))
		}
		reg.SetWants(owner, wants)
		book, skip := entry(w)
		r.rosterOf(owner, int(w%2), 5, book, skip)
	}
	for c := range int32(963) {
		var d botclient.DemandPiece
		d.SetItem(items[int(c)%len(items)])
		d.SetUnits(1)
		d.SetPays(900)
		reg.SetDemand(0x40000+c, []botclient.DemandPiece{d})
	}
	for i := range int32(1920) {
		reg.ClaimWant(0x50000+i, items[int(i)%len(items)], i%4 == 0, 24*time.Hour, t0)
	}
	return reg
}

// BenchmarkSaleTick is the project's part of a decision that reads the wanted scrolls off the board,
// once per wantedEvery, on a board of a real size (#1613): with no, one and four recipe scrolls held,
// on a board that did not move and on one a claim moved since the last read (a live board moves about
// seven times a second). The moved view is built outside the timer: every brain shares it.
func BenchmarkSaleTick(b *testing.B) {
	held := []struct {
		name  string
		items []botclient.Item
	}{
		{name: "held=0"},
		{name: "held=1", items: []botclient.Item{scrollOf(10, scMid)}},
		{name: "held=4", items: []botclient.Item{scrollOf(10, scShirt), scrollOf(11, scProd), scrollOf(12, scMid), scrollOf(13, scShot)}},
	}
	for _, h := range held {
		for _, moved := range []bool{false, true} {
			name := h.name + "/still"
			if moved {
				name = h.name + "/moved"
			}
			b.Run(name, func(b *testing.B) {
				items := []botclient.Item{adena(5000)}
				for i := range int32(60) {
					items = append(items, botclient.Item{ObjectID: 100 + i, TemplateID: 30000 + i, Count: 1})
				}
				r := newRig(b, nil, nil, append(items, h.items...)...)
				reg := benchBoard(r)
				now := t0
				r.pj.saleTick(now)
				if got, want := r.pj.Wanted(scMid), len(h.items) > 0; got != want {
					b.Fatalf("Wanted(%d) = %v, want %v", scMid, got, want)
				}
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					now = now.Add(wantedEvery)
					if moved {
						b.StopTimer()
						if i%2 == 0 {
							reg.ClaimWant(0x60000, scMid, true, 24*time.Hour, now)
						} else {
							reg.ReleaseWant(0x60000, scMid)
						}
						reg.Snapshot(0, now)
						b.StartTimer()
					}
					r.pj.saleTick(now)
				}
			})
		}
	}
}
