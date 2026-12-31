package botregistry

import (
	"os"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// BenchmarkDriveCatalog is the drive's catalog over the shipped datapack, built once a process
// (#1733).
func BenchmarkDriveCatalog(b *testing.B) {
	xml := os.Getenv("BOT_DATAPACK_XML")
	if xml == "" {
		b.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		b.Fatal(err)
	}
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	spots := dp.Spots()
	b.ReportAllocs()
	for b.Loop() {
		if len(buildDriveCatalog(tm, spots, driveDryRates)) == 0 {
			b.Fatal("no recipe of the drive in the datapack")
		}
	}
}
