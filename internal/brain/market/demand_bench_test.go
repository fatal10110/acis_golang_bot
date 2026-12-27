package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// BenchmarkDemandTick is the demand tick of a hunter with a sale route, once per demandCheck, on a
// board of a real size (#1613): 577 wanted items, 100 workshops of 128 wants each, 963 customers'
// demand and 1920 claims, the bot carrying 60 stacks. The board has not moved since the last tick, or
// a claim moved it (a live board moves about seven times a second, so this is the usual tick). The
// moved view is built outside the timer: every brain shares it.
func BenchmarkDemandTick(b *testing.B) {
	for _, name := range []string{"still", "moved"} {
		b.Run(name, func(b *testing.B) { benchDemandTick(b, name == "moved") })
	}
}

func benchDemandTick(b *testing.B, moved bool) {
	var items []botclient.Item
	for i := range int32(60) {
		items = append(items, botclient.Item{ObjectID: 100 + i, TemplateID: 30000 + i, Count: 1})
	}
	r := newRig(b, func(p *botclient.Persona) { p.Supply.Extra = nil }, items...)
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
	r.cfg.Market = reg
	for w := range int32(100) {
		wants := make([]botclient.WantPiece, 128)
		for j := range wants {
			wants[j].SetItem(20000 + (w*128+int32(j))%577)
			wants[j].SetUnits(10)
			wants[j].SetPrice(1000 + int64(w))
		}
		reg.SetWants(0x20000+w, wants)
	}
	for c := range int32(963) {
		var d botclient.DemandPiece
		d.SetItem(20000 + c%577)
		d.SetUnits(1)
		d.SetPays(900)
		reg.SetDemand(0x40000+c, []botclient.DemandPiece{d})
	}
	for i := range int32(1920) {
		reg.ClaimWant(0x50000+i, 20000+i%577, i%4 == 0, 24*time.Hour, t0)
	}
	now := t0
	r.m.DemandTick(now)
	if !r.m.LootWants(20000) {
		b.Fatal("the bot wants nothing of the board")
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		now = now.Add(demandCheck)
		if moved {
			b.StopTimer()
			if i%2 == 0 {
				reg.ClaimWant(0x60000, 20000, true, 24*time.Hour, now)
			} else {
				reg.ReleaseWant(0x60000, 20000)
			}
			reg.Snapshot(0, now)
			b.StartTimer()
		}
		r.m.DemandTick(now)
	}
}

// BenchmarkBoardIntake is the market's read of a moved board whose sell listings did not change
// (Market.Board, boardListings), as a wanted-scroll reading of the project pays it once a second on a
// live board: 44 sell listings of 8 rows over 150 templates, a claim moving the version each time. The
// view is built outside the timer, as every brain shares it.
func BenchmarkBoardIntake(b *testing.B) {
	dp := datapackOf()
	for id := range int32(150) {
		dp.Prices[25000+id] = 1000
	}
	r := newRigDP(b, dp, nil)
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 500, 1)
	r.cfg.Market = reg
	for i := range int32(44) {
		claim, ok := reg.Claim(Point{X: i % 2 * 100000, Y: i * 3}, false)
		rows := make([]botclient.MarketSellRow, 8)
		for j := range rows {
			rows[j].SetItem(25000 + (i*8+int32(j))%150)
			rows[j].SetCount(10)
			rows[j].SetPrice(900 + i)
		}
		if !ok || !reg.Publish(claim, sellListing(0x30000+i, rows...), t0) {
			b.Fatal("the board refused a listing")
		}
	}
	reg.SetWants(0x20000, []botclient.WantPiece{benchWant(25000)})
	now := t0
	r.m.Board(now)
	if r.m.Price(25000) == 0 {
		b.Fatal("the intake priced nothing")
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		now = now.Add(time.Second)
		b.StopTimer()
		if i%2 == 0 {
			reg.ClaimWant(0x60000, 25000, true, 24*time.Hour, now)
		} else {
			reg.ReleaseWant(0x60000, 25000)
		}
		reg.Snapshot(0, now)
		b.StartTimer()
		r.m.Board(now)
	}
}

// benchWant is a want of ten units of item.
func benchWant(item int32) botclient.WantPiece {
	var w botclient.WantPiece
	w.SetItem(item)
	w.SetUnits(10)
	w.SetPrice(1000)
	return w
}
