package market

import (
	"os"
	"testing"
)

// BenchmarkIntermediates is what a bot spends and keeps for the scrolls of the ungraded
// intermediates over the shipped datapack (#1733): B/op is what a bot's first tick allocates.
func BenchmarkIntermediates(b *testing.B) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		b.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		b.Fatal(err)
	}
	r := newRigDP(b, dp, nil)
	if len(r.m.intermediates()) == 0 {
		b.Fatal("no scroll of an intermediate in the shipped datapack")
	}
	b.ReportAllocs()
	for b.Loop() {
		r.m.inters, r.m.scrolls = nil, nil
		r.m.intermediates()
	}
}
