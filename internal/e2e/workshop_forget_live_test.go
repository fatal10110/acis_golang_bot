package e2e

import (
	"encoding/binary"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The full recipe book (#1614): the server's room is DwarfRecipeLimit, 50 (players.properties).
// Recipe 1 (Wooden Arrow: no shot, no gear, no material of another) is the one that may go, and
// recipe 35 (Varnish of Purity, Create Item level 2, scroll 2142) the one to learn.
const (
	fullRoom             = 50
	arrowRecipe    int32 = 1
	varnishRecipe  int32 = 35
	varnishScroll  int32 = 2142
	fillLevel            = 3
	messageDeleted       = 848
)

// TestLiveWorkshopFullBookNewBrain (#1614): a workshop of the new brain with a full book, carrying
// the scroll of a recipe nobody knows, deletes the recipe two other workshops know and learns the
// scroll's. The two others are roster entries on the process's market board. It deletes nothing
// for the first ten minutes of its session, while the roster may be short (#1653).
func TestLiveWorkshopFullBookNewBrain(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketTI)
	ctx := scenarioCtx(t, 30*time.Minute)
	travel, _ := townData(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)

	// The fill: the arrow's recipe and the lowest dwarven recipes of the levels the Create Item
	// level reaches, up to the room.
	recipes := travel.Recipes()
	var fill []workshopRecipe
	for _, id := range slices.Sorted(maps.Keys(recipes)) {
		r := recipes[id]
		if id != varnishRecipe && r.Dwarven && r.Level <= fillLevel && r.SuccessRate >= 100 && r.ScrollID != 0 && len(fill) < fullRoom {
			fill = append(fill, workshopRecipe{id: id, scroll: r.ScrollID})
		}
	}
	if len(fill) != fullRoom || fill[0].id != arrowRecipe {
		t.Fatalf("%d recipes to fill the book with (%v), want %d from recipe %d", len(fill), fill, fullRoom, arrowRecipe)
	}

	account, _ := tg.Account("wfb", 1)
	// No session starts before this: the wait is counted from one.
	started := time.Now()
	ws := runWorkshop(t, ctx, tg, gm, account, workshopSetup{
		travel: travel, board: board, at: nearKeeper, session: 30 * time.Second, sessionBrain: brain.Session,
		level: workshopLevel, createItem: 5, recipes: fill, forget: []int32{varnishRecipe},
		trim: map[int32]int{varnishScroll: 0},
	})
	known, _ := dwarvenBook(ws)
	if len(known) != fullRoom || !slices.Contains(known, arrowRecipe) || slices.Contains(known, varnishRecipe) {
		t.Fatalf("book of %d recipes %v, want a full one with recipe %d and without %d", len(known), known, arrowRecipe, varnishRecipe)
	}
	// Two other workshops know the arrow's recipe, and no other of the book's.
	for _, owner := range []int32{1<<30 + 1, 1<<30 + 2} {
		var e botclient.RosterEntry
		e.SetBook([]int32{arrowRecipe})
		board.SetRoster(owner, &e)
	}

	gmGive(t, ctx, gm, ws, varnishScroll, 1)
	waitForBy(t, ctx, ws.name+" learns recipe 35 in the place of recipe 1", time.Now().Add(15*time.Minute), func() bool {
		known, _ := dwarvenBook(ws)
		return slices.Contains(known, varnishRecipe)
	})
	if waited := time.Since(started); waited < 10*time.Minute {
		t.Fatalf("%s deleted a recipe %v after its start, want 10m or more", ws.name, waited)
	}
	known, _ = dwarvenBook(ws)
	if len(known) != fullRoom || slices.Contains(known, arrowRecipe) {
		t.Fatalf("book of %d recipes %v, want %d without recipe %d", len(known), known, fullRoom, arrowRecipe)
	}
	var destroyed []int32
	for _, s := range ws.watch.Sent() {
		if s.Op == opRecipeBookDestroy {
			destroyed = append(destroyed, int32(binary.LittleEndian.Uint32(s.Payload[1:])))
		}
	}
	if !slices.Equal(destroyed, []int32{arrowRecipe}) {
		t.Fatalf("recipes destroyed %v, want recipe %d once", destroyed, arrowRecipe)
	}
	if !slices.ContainsFunc(ws.watch.Seen(0), func(s Seen) bool {
		m, ok := s.Event.(botclient.SystemMessage)
		return ok && m.ID == messageDeleted
	}) {
		t.Fatalf("the server sent no message %d", messageDeleted)
	}
	t.Logf("%s deleted recipe %d and learned recipe %d, book of %d, %v after its start", ws.name, arrowRecipe, varnishRecipe, len(known), time.Since(started).Round(time.Second))
}
