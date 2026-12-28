package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// BenchmarkDemandTickParts is BenchmarkDemandTick's moved board (#1613) with what it leaves out: the
// gear errand, the drive's board with 40 parts, the bot carrying none or three of them among 60 stacks
// and 6 swords, and wants of 200 recipe scrolls, half of them of intermediates.
func BenchmarkDemandTickParts(b *testing.B) {
	for _, c := range []struct {
		name    string
		carried int32
	}{{name: "carried=0"}, {name: "carried=3", carried: 3}} {
		b.Run(c.name, func(b *testing.B) { benchDemandParts(b, c.carried) })
	}
}

func benchDemandParts(b *testing.B, carried int32) {
	dp := datapackOf()
	for k := range int32(200) {
		dp.Prices[20000+k], dp.Prices[40000+k] = 1000, 5000
		dp.Recipes[8000+k] = datapack.Recipe{ID: 8000 + k, ScrollID: 20000 + k, Level: 1, SuccessRate: 100, Dwarven: true, Product: datapack.Ingredient{ItemID: 40000 + k, Count: 1}}
		if k%2 == 0 {
			if dp.Grades == nil {
				dp.Grades = map[int32]int{}
			}
			dp.Grades[40000+k] = 2
		}
	}
	items := []botclient.Item{adena(5000)}
	for i := range int32(60) {
		dp.Prices[30000+i] = 100
		items = append(items, botclient.Item{ObjectID: 100 + i, TemplateID: 30000 + i, Count: 1})
	}
	for i := range int32(6) {
		id := 31000 + i
		dp.Items[id] = datapack.Item{ID: id, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 1000 + 100*i, Weight: 1}
		dp.Prices[id] = 1000 + 100*i
		items = append(items, botclient.Item{ObjectID: 200 + i, TemplateID: id, Count: 1, Equipped: i == 0})
	}
	// The persona's own potions and supplies, which the keep set asks the use meter about.
	r := newRigDP(b, dp, func(p *botclient.Persona) {
		def := botclient.DefaultPersona()
		p.Potions, p.Supply, p.Supply.Extra = def.Potions, def.Supply, nil
	}, items...)
	r.useGear()
	// The shop asks the gear errand which weapon it wears next, for each item it may keep.
	r.gear.Wire(r.shop, nil, nil)
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
	r.cfg.Market = reg
	var parts []int32
	for i := range int32(40) {
		id := 29000 + i
		if i < carried {
			id = 30000 + i
		}
		parts = append(parts, id)
	}
	reg.SetDrive(&botclient.DriveBoard{Parts: parts})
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
	if got := len(reg.HeldParts(now)[r.w.Self.ObjectID]); got != int(carried) {
		b.Fatalf("parts held = %d, want %d", got, carried)
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		now = now.Add(demandCheck)
		b.StopTimer()
		if i%2 == 0 {
			reg.ClaimWant(0x60000, 20000, true, 24*time.Hour, now)
		} else {
			reg.ReleaseWant(0x60000, 20000)
		}
		reg.Snapshot(0, now)
		b.StartTimer()
		r.m.DemandTick(now)
	}
}
