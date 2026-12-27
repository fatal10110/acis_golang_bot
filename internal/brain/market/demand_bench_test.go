package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// BenchmarkDemandTick is the demand tick of a hunter with a sale route, once per demandCheck, on a
// board of a real size (#1613): 577 wanted items, 100 workshops of 128 wants each, 963 customers'
// demand and 1920 claims, the bot carrying 60 stacks. The board does not move between ticks; its
// view is built before the timer, as every brain shares it.
func BenchmarkDemandTick(b *testing.B) {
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
	for b.Loop() {
		now = now.Add(demandCheck)
		r.m.DemandTick(now)
	}
}
