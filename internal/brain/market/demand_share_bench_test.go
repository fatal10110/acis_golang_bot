package market

import (
	"runtime"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// benchSharers is the bots BenchmarkHuntTotalsBots puts on one board: night 7's board moved about
// 7.6 times a second while its 1,000 bots read the totals about 200 times a second, so some 25 bots
// read a version of it.
const benchSharers = 25

// huntTotalsBots are benchSharers markets on one registry and one travel map, over a board of 100
// workshops of 128 wants each, 963 customers' demand and 1920 claims.
func huntTotalsBots(tb testing.TB) ([]*rig, *botclient.StoreRegistry) {
	rigs := make([]*rig, benchSharers)
	for i := range rigs {
		rigs[i] = newRig(tb, nil)
	}
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, rigs[0].tm, 5, 150)
	for _, r := range rigs {
		r.cfg.Market, r.cfg.Travel = reg, rigs[0].tm
		r.m.scrollRecipes()
	}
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
	return rigs, reg
}

func heapInUse() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// BenchmarkHuntTotalsBots is one version of the board read by benchSharers bots (#1733): the time of
// their hunt totals, the view built outside the timer, and as retained-B/bot the bytes a bot keeps
// for its first totals, what the readers of one view share counted in.
func BenchmarkHuntTotalsBots(b *testing.B) {
	rigs, reg := huntTotalsBots(b)
	reg.Snapshot(0, t0)
	for _, r := range rigs {
		r.m.readBoard(t0)
	}
	before := heapInUse()
	for _, r := range rigs {
		if len(r.m.huntTotals(t0)) != 577 {
			b.Fatal("the board's totals are not all there")
		}
	}
	retained := float64(int64(heapInUse()) - int64(before))
	runtime.KeepAlive(rigs)

	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		b.StopTimer()
		if i%2 == 0 {
			reg.ClaimWant(0x60000, 20000, true, 24*time.Hour, t0)
		} else {
			reg.ReleaseWant(0x60000, 20000)
		}
		reg.Snapshot(0, t0)
		b.StartTimer()
		for _, r := range rigs {
			r.m.huntTotals(t0)
		}
	}
	b.ReportMetric(retained/benchSharers, "retained-B/bot")
}
