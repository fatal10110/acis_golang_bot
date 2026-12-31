package botclient

import (
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ordersShippedNPCs is the most monsters ordersShipped's ledger hunts.
const ordersShippedNPCs = 200

// ordersShipped is the shipped datapack's spots and a ledger over its travel
// map hunting one drop of up to ordersShippedNPCs of their monsters, evenly
// spread by id. It skips without BOT_DATAPACK_XML.
func ordersShipped(tb testing.TB) (*Ledger, []datapack.Spot) {
	tb.Helper()
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		tb.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		tb.Fatal(err)
	}
	m, err := shippedTravel()
	if err != nil {
		tb.Fatal(err)
	}
	spots := dp.Spots()
	var npcs []int32
	for i := range spots {
		for _, mob := range spots[i].Monsters {
			if len(m.drops[mob.NPCID]) > 0 {
				npcs = append(npcs, mob.NPCID)
			}
		}
	}
	slices.Sort(npcs)
	npcs = slices.Compact(npcs)
	step := max(1, len(npcs)/ordersShippedNPCs)
	l := &Ledger{m: m}
	at := make(map[int32]int)
	for i := 0; i < len(npcs); i += step {
		item := m.drops[npcs[i]][0].item
		j, ok := at[item]
		if !ok {
			j = len(l.Items)
			at[item] = j
			l.Items = append(l.Items, LedgerItem{Item: item, Hunt: 100, Outstanding: 1000})
		}
		l.Items[j].Monsters = append(l.Items[j].Monsters, npcs[i])
	}
	return l, spots
}

// BenchmarkLedgerOrders times one computation of the ledger's hunt orders
// over the shipped datapack's spots: what an answer of OrdersOpen costs when
// the memo misses (#1733). CI prints the numbers and nothing fails on a time.
func BenchmarkLedgerOrders(b *testing.B) {
	l, spots := ordersShipped(b)
	var orders []HuntOrder
	b.ReportAllocs()
	for b.Loop() {
		orders = l.Orders(spots, 40, true, nil)
	}
	if len(orders) == 0 {
		b.Fatal("no order")
	}
	b.ReportMetric(float64(len(orders)), "orders")
	b.ReportMetric(float64(len(spots)), "spots")
}

// BenchmarkOrderSpots times finding the spots of every monster a ledger hunts
// over the shipped datapack's spots, by the scan of all spots a hunted monster
// and by the index, and the index's one build a process.
func BenchmarkOrderSpots(b *testing.B) {
	l, spots := ordersShipped(b)
	var npcs []int32
	for _, it := range l.Items {
		npcs = append(npcs, it.Monsters...)
	}
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for _, npc := range npcs {
				scanOrderSpots(spots, npc, nil)
			}
		}
	})
	b.Run("index", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			holds := spotsByNPC(spots)
			for _, npc := range npcs {
				orderSpots(spots, holds[npc], nil)
			}
		}
	})
	b.Run("build", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			indexSpots(spots)
		}
	})
}
