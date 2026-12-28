package project

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// BenchmarkSaleTickFullBooks is BenchmarkSaleTick's moved board with the books the live world has
// (#1614): every workshop's holds 50 known dwarven recipes, a full page, but every eighth, which holds
// 49 and skips the Prod scroll. So the Mid scroll has a workshop that may buy it, and the Prod scroll,
// which no workshop may, is asked of every town. The claim that moves the board is built outside the
// timer.
func BenchmarkSaleTickFullBooks(b *testing.B) {
	for _, h := range []struct {
		name  string
		items []botclient.Item
	}{
		{name: "held=1", items: []botclient.Item{scrollOf(10, scMid)}},
		{name: "held=4", items: []botclient.Item{scrollOf(10, scShirt), scrollOf(11, scProd), scrollOf(12, scMid), scrollOf(13, scShot)}},
	} {
		b.Run(h.name+"/moved", func(b *testing.B) {
			dp := datapackOf()
			var full []int32
			for id := range int32(50) {
				dp.Recipes[8000+id] = datapack.Recipe{ID: 8000 + id, Level: 1, SuccessRate: 100, Dwarven: true}
				full = append(full, 8000+id)
			}
			items := []botclient.Item{adena(5000)}
			for i := range int32(60) {
				items = append(items, botclient.Item{ObjectID: 100 + i, TemplateID: 30000 + i, Count: 1})
			}
			r := newRigDP(b, dp, nil, nil, append(items, h.items...)...)
			reg := benchBoardWith(r, func(w int32) (book, skip []int32) {
				if w%8 == 0 {
					return full[:49], []int32{scProd}
				}
				return full, nil
			})
			now := t0
			r.pj.saleTick(now)
			if !r.pj.Wanted(scMid) || r.pj.Wanted(scProd) {
				b.Fatalf("set %v, want the Mid scroll and not the Prod scroll", r.pj.wanted)
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				now = now.Add(wantedEvery)
				b.StopTimer()
				if i%2 == 0 {
					reg.ClaimWant(0x60000, scMid, true, 24*time.Hour, now)
				} else {
					reg.ReleaseWant(0x60000, scMid)
				}
				reg.Snapshot(0, now)
				b.StartTimer()
				r.pj.saleTick(now)
			}
		})
	}
}
