package project

import (
	"runtime"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// BenchmarkRecipeTables is what a bot's project costs to read the recipe scroll table and the recipe
// id list, over a datapack of the shipped one's 871 recipes (#1733): B/op is what a bot's first read
// allocates, held-B/bot what of it stays on the heap for as long as the bot does.
func BenchmarkRecipeTables(b *testing.B) {
	dp := datapackOf()
	for i := range int32(871 - len(dp.Recipes)) {
		id := 100000 + i
		dp.Recipes[id] = datapack.Recipe{ID: id, ScrollID: 200000 + i}
	}
	r := newRigDP(b, dp, nil, nil)
	r.pj.recipeScrolls()
	d := r.pj.d
	read := func(bot *Project) {
		bot.d = d
		if len(bot.recipeScrolls()) == 0 || len(bot.recipeBook()) != 871 {
			b.Fatal("the tables are not the datapack's")
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		var bot Project
		read(&bot)
	}
	bots := make([]Project, 200)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range bots {
		read(&bots[i])
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	b.ReportMetric(float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/float64(len(bots)), "held-B/bot")
	runtime.KeepAlive(bots)
}
