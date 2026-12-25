package workshop

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// listed is the board's roster entries at now.
func listed(r *rig, now time.Time) []botclient.RosterEntry {
	return r.ws.d.Market.Board(now).Roster()
}

// rostered is a board rig whose workshop carries a scroll and ore, with the sword and the helm in
// its book, and has published its roster entry.
func rostered(t *testing.T) (*rig, *botclient.StoreRegistry) {
	t.Helper()
	r, reg := board(t)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp, wsHelmRcp}
	r.ws.publishRoster(t0)
	if !r.ws.rostered || len(listed(r, t0)) != 1 {
		t.Fatalf("the workshop is not on the roster: %+v", listed(r, t0))
	}
	return r, reg
}

// TestPublishRoster: the entry names the workshop, its board town, its Create Item level and its
// book (both pages); it is sent again only when one of them, or the scrolls it buys on no sale,
// changed, and goes when the workshop has no Create Item.
func TestPublishRoster(t *testing.T) {
	r, _ := rostered(t)
	e := listed(r, t0)[0]
	if e.Owner() != selfID || e.Town() != 0 || e.CreateItem() != 1 || !slices.Equal(e.Book(), []int32{wsSwordRcp, wsHelmRcp}) || len(e.Skip()) != 0 || !e.ReadsDrive() {
		t.Fatalf("entry owner %d town %d createItem %d book %v skip %v readsDrive %v, want the bot's, town 0, level 1, the sword and helm, reading the drive", e.Owner(), e.Town(), e.CreateItem(), e.Book(), e.Skip(), e.ReadsDrive())
	}
	version := r.ws.d.Market.Board(t0).Version()
	r.ws.publishRoster(t0.Add(time.Second))
	if got := r.ws.d.Market.Board(t0).Version(); got != version {
		t.Fatalf("an unchanged entry moved the board's version %d to %d", version, got)
	}
	tests := []struct {
		name string
		edit func(r *rig)
		want func(e botclient.RosterEntry) bool
	}{
		{
			name: "a recipe learned", edit: func(r *rig) { r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, wsShieldRcp) },
			want: func(e botclient.RosterEntry) bool {
				return slices.Equal(e.Book(), []int32{wsSwordRcp, wsHelmRcp, wsShieldRcp})
			},
		},
		{
			name: "a common recipe", edit: func(r *rig) { r.w.Recipes.Common = []int32{wsShieldRcp} },
			want: func(e botclient.RosterEntry) bool {
				return slices.Equal(e.Book(), []int32{wsSwordRcp, wsHelmRcp, wsShieldRcp})
			},
		},
		{
			name: "a craft level", edit: func(r *rig) { r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 2} },
			want: func(e botclient.RosterEntry) bool { return e.CreateItem() == 2 },
		},
		{name: "a scroll carried", edit: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{stack(300, wsShieldScroll, 1), stack(301, wsSwordScroll, 2), stack(302, wsStone, 4)}}, t0)
		}, want: func(e botclient.RosterEntry) bool {
			return slices.Equal(e.Skip(), []int32{wsSwordScroll, wsShieldScroll})
		}},
		{name: "a scroll carried and refused", edit: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{stack(300, wsSwordScroll, 1)}}, t0)
			r.ws.refused = map[int32]bool{wsSwordScroll: true, wsShieldScroll: true, wsHelmScroll: false}
		}, want: func(e botclient.RosterEntry) bool {
			return slices.Equal(e.Skip(), []int32{wsSwordScroll, wsShieldScroll})
		}},
		{name: "a scroll carried none of", edit: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{stack(300, wsSwordScroll, 0)}}, t0)
		}, want: func(e botclient.RosterEntry) bool { return len(e.Skip()) == 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := rostered(t)
			tt.edit(r)
			r.ws.publishRoster(t0.Add(time.Second))
			if got := listed(r, t0); len(got) != 1 || !tt.want(got[0]) {
				t.Fatalf("roster %+v, want the entry updated", got)
			}
		})
	}
	t.Run("no Create Item", func(t *testing.T) {
		r, _ := rostered(t)
		delete(r.w.Skills, skillCreateItem)
		r.ws.publishRoster(t0.Add(time.Second))
		if got := listed(r, t0); len(got) != 0 || r.ws.rostered {
			t.Fatalf("roster %+v rostered %v, want none", got, r.ws.rostered)
		}
	})
}

// TestPublishRosterTown: the entry's town is the board town the bot is in, else the nearest of the
// travel map's towns.
func TestPublishRosterTown(t *testing.T) {
	r, _ := board(t)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 90000}}, t0)
	r.ws.towns = []Point{{X: 4300}}
	r.ws.publishRoster(t0)
	if got := listed(r, t0); len(got) != 1 || got[0].Town() != 0 {
		t.Fatalf("roster %+v out of every town, want the nearest town's entry", got)
	}
	r.ws.towns = nil
	r.ws.rostered = false
	r.cfg.Market.SetRoster(selfID, nil)
	r.ws.publishRoster(t0.Add(time.Second))
	if got := listed(r, t0); len(got) != 0 {
		t.Fatalf("roster %+v with no town to return to, want none", got)
	}
}

// TestPublishStock: a rostered workshop's craft stock (its crafting stock and the craft items of
// its private warehouse) goes to the board, sorted by template with none empty, once a demand gap
// and only when it changed, and goes with the roster entry.
func TestPublishStock(t *testing.T) {
	r, reg := board(t)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp}
	r.w.Apply(botclient.ItemList{Items: []Item{stack(200, wsOre, 3), stack(201, wsStone, 9)}}, t0)
	r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsGem, Count: 4}, {ObjectID: 701, TemplateID: wsStone, Count: 6}, {ObjectID: 702, TemplateID: wsHelm, Count: 0}}}
	counts := func() map[int32]int64 {
		out := make(map[int32]int64)
		for _, c := range reg.StockOf(selfID) {
			out[c.Item()] = c.Count()
		}
		return out
	}
	r.ws.publishRoster(t0)
	if got := counts(); len(got) != 2 || got[wsOre] != 3 || got[wsGem] != 4 {
		t.Fatalf("stock %v, want 3 ore and 4 gems", got)
	}
	if st := reg.StockOf(selfID); st[0].Item() != wsOre || st[1].Item() != wsGem {
		t.Fatalf("stock %v, want it sorted by template", st)
	}
	r.w.Apply(botclient.ItemList{Items: []Item{stack(200, wsOre, 5)}}, t0)
	r.ws.publishRoster(t0.Add(demandGap - time.Second))
	if got := counts(); got[wsOre] != 3 {
		t.Fatalf("stock %v inside the gap, want the last", got)
	}
	r.ws.publishRoster(t0.Add(demandGap))
	if got := counts(); got[wsOre] != 5 {
		t.Fatalf("stock %v after the gap, want the new count", got)
	}
	r.w.Apply(botclient.ItemList{}, t0)
	r.wh.private = botclient.WarehouseStatus{Known: true}
	r.ws.publishRoster(t0.Add(2 * demandGap))
	if got := counts(); len(got) != 0 {
		t.Fatalf("stock %v of an empty workshop, want none", got)
	}
	r.w.Apply(botclient.ItemList{Items: []Item{stack(200, wsOre, 5)}}, t0)
	r.ws.publishRoster(t0.Add(3 * demandGap))
	delete(r.w.Skills, skillCreateItem)
	r.ws.publishRoster(t0.Add(4 * demandGap))
	if got := counts(); len(got) != 0 || r.ws.stock != nil {
		t.Fatalf("stock %v off the roster, want it gone", got)
	}
}

// finder is a board rig whose sword is a C-grade product, so its scroll is one the board tracks.
func finder(t *testing.T) (*rig, *botclient.StoreRegistry) {
	t.Helper()
	r, reg := boardWith(t, func(dp *datapack.Datapack) {
		dp.Grades = map[int32]int{wsSword: 2}
	})
	if !reg.ScrollTracked(wsSwordScroll) {
		t.Fatal("the sword's scroll is not tracked")
	}
	return r, reg
}

func found(reg *botclient.StoreRegistry) uint64 {
	var n uint64
	for _, c := range reg.ScrollHunts() {
		n += c.Found
	}
	return n
}

// TestFinds: a tracked scroll the workshop carries or stores in more copies than at the last tick
// is a find it noted itself, once; the first tick, the tick its warehouse becomes known, a rise
// within a demand gap of a hand-over's claim, and a scroll no one tracks are none.
func TestFinds(t *testing.T) {
	scroll := func(n int32) botclient.ItemList {
		return botclient.ItemList{Items: []Item{stack(300, wsSwordScroll, n)}}
	}
	t.Run("a rise carried", func(t *testing.T) {
		r, reg := finder(t)
		r.ws.Finds(t0)
		if found(reg) != 0 {
			t.Fatal("the first tick found")
		}
		r.w.Apply(scroll(1), t0)
		r.ws.Finds(t0.Add(time.Second))
		r.ws.Finds(t0.Add(2 * time.Second))
		if found(reg) != 1 {
			t.Fatalf("found %d, want the one rise noted once", found(reg))
		}
		r.w.Apply(scroll(2), t0)
		r.ws.Finds(t0.Add(3 * time.Second))
		if found(reg) != 2 {
			t.Fatalf("found %d, want a second rise noted", found(reg))
		}
		r.w.Apply(scroll(1), t0)
		r.ws.Finds(t0.Add(4 * time.Second))
		if found(reg) != 2 {
			t.Fatalf("found %d after a copy was spent, want no find", found(reg))
		}
		r.w.Apply(scroll(0), t0)
		r.ws.Finds(t0.Add(5 * time.Second))
		if found(reg) != 2 {
			t.Fatalf("found %d after the scroll was spent, want no find", found(reg))
		}
	})
	t.Run("a rise stored", func(t *testing.T) {
		r, reg := finder(t)
		r.wh.private = botclient.WarehouseStatus{Known: true}
		r.ws.Finds(t0)
		r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 800, TemplateID: wsSwordScroll, Count: 1}}}
		r.ws.Finds(t0.Add(time.Second))
		if found(reg) != 1 {
			t.Fatalf("found %d, want the stored rise", found(reg))
		}
	})
	t.Run("a warehouse not known", func(t *testing.T) {
		r, reg := finder(t)
		r.ws.Finds(t0)
		r.wh.private = botclient.WarehouseStatus{Contents: []botclient.WarehouseItem{{ObjectID: 800, TemplateID: wsSwordScroll, Count: 1}}}
		r.ws.Finds(t0.Add(time.Second))
		if found(reg) != 0 {
			t.Fatalf("found %d of a warehouse's list not known, want none", found(reg))
		}
	})
	t.Run("the warehouse becomes known", func(t *testing.T) {
		r, reg := finder(t)
		r.ws.Finds(t0)
		r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 800, TemplateID: wsSwordScroll, Count: 1}}}
		r.ws.Finds(t0.Add(time.Second))
		if found(reg) != 0 {
			t.Fatalf("found %d, want a scroll stored from an earlier session no find", found(reg))
		}
		r.ws.Finds(t0.Add(2 * time.Second))
		if found(reg) != 0 {
			t.Fatalf("found %d, want the new baseline held", found(reg))
		}
	})
	t.Run("a hand-over's claim excuses a rise for a gap", func(t *testing.T) {
		r, reg := finder(t)
		r.ws.Finds(t0)
		r.ws.d.Trade.Hand().Claim = 5
		r.w.Apply(scroll(1), t0)
		r.ws.Finds(t0.Add(time.Second))
		r.ws.d.Trade.Hand().Claim = 0
		r.w.Apply(scroll(2), t0)
		r.ws.Finds(t0.Add(time.Second + demandGap - time.Millisecond))
		if found(reg) != 0 {
			t.Fatalf("found %d within the gap of the claim, want none", found(reg))
		}
		r.w.Apply(scroll(3), t0)
		r.ws.Finds(t0.Add(time.Second + demandGap))
		if found(reg) != 1 {
			t.Fatalf("found %d after the gap, want the next rise", found(reg))
		}
	})
	t.Run("a scroll no one tracks", func(t *testing.T) {
		r, reg := finder(t)
		r.ws.Finds(t0)
		r.w.Apply(botclient.ItemList{Items: []Item{stack(300, wsShieldScroll, 1)}}, t0)
		r.ws.Finds(t0.Add(time.Second))
		if found(reg) != 0 {
			t.Fatalf("found %d of an untracked scroll", found(reg))
		}
	})
	t.Run("no board", func(t *testing.T) {
		r, _ := finder(t)
		r.cfg.Market = nil
		r.ws.Finds(t0)
		if r.ws.seen {
			t.Fatal("a baseline was taken with no board")
		}
	})
}
