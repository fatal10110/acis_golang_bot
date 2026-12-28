package workshop

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The full book of these tests: five gear recipes, the fifth the dearest, and the shield's scroll,
// in the bag, of a recipe nobody else knows.
const (
	gearA, gearB, gearC, gearD, gearE int32 = 9201, 9202, 9203, 9204, 9205
	wsPart                            int32 = 9290
	customer                          int32 = 3001
)

// rcp is the recipe that makes gear item.
func rcp(item int32) int32 { return item + 20 }

// fullBook is a workshop whose page of five is full of the gear recipes, carrying the shield's
// scroll, with two other workshops that know every one of them; recipe A is known by a third, so it
// goes first and B after it. The three dearest (C, D, E) are its best targets. edit changes the
// datapack.
func fullBook(t *testing.T, edit func(dp *datapack.Datapack)) (*rig, *botclient.StoreRegistry) {
	t.Helper()
	r, reg := boardWith(t, func(dp *datapack.Datapack) {
		for i, item := range []int32{gearA, gearB, gearC, gearD, gearE} {
			dp.Items[item] = datapack.Item{ID: item, Type: "Armor", BodyPart: "head", Price: int32(100 * (i + 1))}
			dp.Prices[item] = int32(100 * (i + 1))
			dp.Recipes[rcp(item)] = datapack.Recipe{
				ID: rcp(item), ScrollID: item + 30, Level: 1, SuccessRate: 100, Dwarven: true,
				Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 1}}, Product: datapack.Ingredient{ItemID: item, Count: 1},
			}
		}
		shield := dp.Recipes[wsShieldRcp]
		shield.Level = 1
		dp.Recipes[wsShieldRcp] = shield
		if edit != nil {
			edit(dp)
		}
	})
	r.w.Recipes.Dwarven = []int32{rcp(gearA), rcp(gearB), rcp(gearC), rcp(gearD), rcp(gearE)}
	r.w.Self.StorageLimits.DwarfRecipe = 5
	r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 101, TemplateID: wsShieldScroll, Count: 1}}}, t0)
	others := slices.Clone(r.w.Recipes.Dwarven)
	shelvedBook(reg, 2001, others)
	shelvedBook(reg, 2002, others)
	shelvedBook(reg, 2003, []int32{rcp(gearA)})
	return r, reg
}

func shelvedBook(reg *botclient.StoreRegistry, owner int32, book []int32) {
	var e botclient.RosterEntry
	e.SetBook(book)
	reg.SetRoster(owner, &e)
}

// throughSword makes the sword's recipe, which the book lacks, take gear A, and the recipe of
// taker (0 for none) take the sword.
func throughSword(taker int32) func(dp *datapack.Datapack) {
	return func(dp *datapack.Datapack) {
		sword := dp.Recipes[wsSwordRcp]
		sword.Materials = []datapack.Ingredient{{ItemID: gearA, Count: 1}}
		dp.Recipes[wsSwordRcp] = sword
		if taker != 0 {
			r := dp.Recipes[rcp(taker)]
			r.Materials = []datapack.Ingredient{{ItemID: wsSword, Count: 1}}
			dp.Recipes[rcp(taker)] = r
		}
	}
}

// TestRoomVictim (#1614): the recipe that goes is the one the most workshops know, and never a shot
// the workshop sells from, an intermediate of its book, a part's recipe, a best target's, the
// project's, a handed-over one or one the board asks for.
func TestRoomVictim(t *testing.T) {
	for _, tt := range []struct {
		name  string
		edit  func(dp *datapack.Datapack)
		setup func(r *rig, reg *botclient.StoreRegistry)
		want  int32
	}{
		{name: "the most known", want: rcp(gearA)},
		{name: "a shot it sells from", edit: func(dp *datapack.Datapack) {
			a := dp.Recipes[rcp(gearA)]
			a.Product.ItemID = soulshotD
			dp.Recipes[rcp(gearA)] = a
		}, want: rcp(gearB)},
		{name: "an intermediate of another recipe of the book", edit: func(dp *datapack.Datapack) {
			c := dp.Recipes[rcp(gearC)]
			c.Materials = []datapack.Ingredient{{ItemID: gearA, Count: 1}}
			dp.Recipes[rcp(gearC)] = c
		}, want: rcp(gearB)},
		{name: "an intermediate of the recipe being learned", edit: func(dp *datapack.Datapack) {
			shield := dp.Recipes[wsShieldRcp]
			shield.Materials = []datapack.Ingredient{{ItemID: gearA, Count: 1}}
			dp.Recipes[wsShieldRcp] = shield
		}, want: rcp(gearB)},
		{name: "an intermediate through a step not learned", edit: throughSword(gearE), want: rcp(gearB)},
		{name: "a handed-over recipe's chain", edit: throughSword(0), setup: func(_ *rig, reg *botclient.StoreRegistry) {
			reg.PostHandoverFor(customer, wsSwordRcp, 0, []int32{otherBot}, 0, botclient.HandoverPostTTL, t0)
		}, want: rcp(gearB)},
		{name: "the own project's chain", edit: throughSword(0), setup: func(r *rig, _ *botclient.StoreRegistry) {
			r.ws.Hooks().ProjectRecipe = func() int32 { return wsSwordRcp }
		}, want: rcp(gearB)},
		{name: "a demanded piece's chain", edit: throughSword(0), setup: func(_ *rig, reg *botclient.StoreRegistry) {
			var p botclient.DemandPiece
			p.SetItem(wsSword)
			p.SetMost(100)
			p.SetUnits(1)
			reg.SetDemand(customer, []botclient.DemandPiece{p})
		}, want: rcp(gearB)},
		{name: "a demanded recipe's chain", edit: throughSword(0), setup: func(_ *rig, reg *botclient.StoreRegistry) {
			var p botclient.DemandPiece
			p.SetItem(wsPart)
			p.SetRecipe(wsSwordRcp)
			p.SetMost(100)
			p.SetUnits(1)
			reg.SetDemand(customer, []botclient.DemandPiece{p})
		}, want: rcp(gearB)},
		{name: "a part of it held", edit: func(dp *datapack.Datapack) {
			a := dp.Recipes[rcp(gearA)]
			a.Materials = []datapack.Ingredient{{ItemID: wsPart, Count: 2}}
			dp.Recipes[rcp(gearA)] = a
		}, setup: func(r *rig, _ *botclient.StoreRegistry) {
			r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsPart, Count: 1}}}
		}, want: rcp(gearB)},
		{name: "a best target, however known", setup: func(_ *rig, reg *botclient.StoreRegistry) {
			shelvedBook(reg, 2004, []int32{rcp(gearE)})
			shelvedBook(reg, 2005, []int32{rcp(gearE)})
		}, want: rcp(gearA)},
		{name: "the own project's", setup: func(r *rig, _ *botclient.StoreRegistry) {
			r.ws.Hooks().ProjectRecipe = func() int32 { return rcp(gearA) }
		}, want: rcp(gearB)},
		{name: "a project handed over", setup: func(r *rig, reg *botclient.StoreRegistry) {
			reg.PostHandoverFor(customer, rcp(gearA), 0, []int32{otherBot}, 0, botclient.HandoverPostTTL, t0)
		}, want: rcp(gearB)},
		{name: "a sale of its scroll is no order", setup: func(r *rig, reg *botclient.StoreRegistry) {
			reg.PostHandoverFor(customer, rcp(gearA), 0, []int32{otherBot}, 500, botclient.HandoverPostTTL, t0)
		}, want: rcp(gearA)},
		{name: "asked for on the board", setup: func(r *rig, reg *botclient.StoreRegistry) {
			var p botclient.DemandPiece
			p.SetItem(gearA)
			p.SetMost(100)
			p.SetUnits(1)
			reg.SetDemand(customer, []botclient.DemandPiece{p})
		}, want: rcp(gearB)},
		{name: "one other holds each: nothing goes", setup: func(r *rig, reg *botclient.StoreRegistry) {
			reg.SetRoster(2002, nil)
			reg.SetRoster(2003, nil)
		}},
		{name: "the make loop runs", setup: func(r *rig, _ *botclient.StoreRegistry) {
			r.cr.OwnStart(t0, r.ws.ownInput)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := fullBook(t, tt.edit)
			if tt.setup != nil {
				tt.setup(r, reg)
			}
			victim, dwarven, ok := r.ws.Room(wsShieldScroll)
			if victim != tt.want || ok != (tt.want != 0) || ok && !dwarven {
				t.Fatalf("Room = %d, %v, %v, want %d", victim, dwarven, ok, tt.want)
			}
		})
	}
}

// TestRoomPlace (#1614): a page with a place needs no deletion, and a scroll the fleet knows enough
// deletes nothing.
func TestRoomPlace(t *testing.T) {
	r, reg := fullBook(t, nil)
	r.w.Self.StorageLimits.DwarfRecipe = 6
	if victim, _, ok := r.ws.Room(wsShieldScroll); victim != 0 || !ok {
		t.Fatalf("with a place: Room = %d, %v, want none needed", victim, ok)
	}
	r.w.Self.StorageLimits.DwarfRecipe = 5
	shelvedBook(reg, 2004, []int32{wsShieldRcp})
	shelvedBook(reg, 2005, []int32{wsShieldRcp})
	if victim, _, ok := r.ws.Room(wsShieldScroll); victim != 0 || ok {
		t.Fatalf("a recipe two others know: Room = %d, %v, want no room", victim, ok)
	}
	if got := r.ws.Learn(botclient.LearnResult{}); got != 0 {
		t.Fatalf("Learn = %d, want none", got)
	}
}

// TestFullBookLearnBuy (#1614): a full workshop with a recipe to delete learns the carried scroll,
// claims a sale of a short one and names the others as bought on no sale; with nothing to delete it
// does none of these.
func TestFullBookLearnBuy(t *testing.T) {
	for _, tt := range []struct {
		name  string
		other bool
		want  bool
	}{
		{name: "a recipe may go", other: true, want: true},
		{name: "nothing may go"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := fullBook(t, nil)
			if !tt.other {
				reg.SetRoster(2002, nil)
				reg.SetRoster(2003, nil)
			}
			if got := r.ws.Learn(botclient.LearnResult{}) == wsShieldScroll; got != tt.want {
				t.Fatalf("learns the carried scroll: %v, want %v", got, tt.want)
			}
			if got := r.ws.Learnable(wsShieldRcp); got != tt.want {
				t.Fatalf("Learnable = %v, want %v", got, tt.want)
			}
			if got := !slices.Contains(r.ws.rosterSkips(t0), wsSwordScroll); got != tt.want {
				t.Fatalf("takes a short scroll on a sale: %v, want %v", got, tt.want)
			}
			if got := r.ws.BuysScroll(wsSwordScroll); got != tt.want {
				t.Fatalf("BuysScroll = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestForgot (#1614): a deletion the server's page confirms is one log line, the roster entry is
// published without the recipe at once and its scroll is learned first; one that did not happen
// releases the hold.
func TestForgot(t *testing.T) {
	r, reg := fullBook(t, nil)
	var log bytes.Buffer
	r.ws.d.Log = slog.New(slog.NewTextHandler(&log, nil))
	// Three hold recipe A, this workshop one of them, on the roster.
	reg.SetRoster(2003, nil)
	r.ws.publishRoster(t0)
	victim, _, _ := r.ws.Room(wsShieldScroll)
	// Another with the same books is refused the recipe while the first holds it, of three holders.
	other := func() int32 {
		id, _ := reg.HoldForget(2001, []int32{victim}, 2, t0)
		return id
	}
	if other() != 0 {
		t.Fatal("a second workshop deletes the same recipe on the same count")
	}
	r.ws.Forgot(victim, wsShieldScroll, false)
	if other() != victim {
		t.Fatal("the hold of a deletion that did not happen stays")
	}
	reg.ReleaseForget(2001)

	victim, _, _ = r.ws.Room(wsShieldScroll)
	r.w.Recipes.Dwarven = slices.DeleteFunc(slices.Clone(r.w.Recipes.Dwarven), func(id int32) bool { return id == victim })
	r.ws.Forgot(victim, wsShieldScroll, true)
	want := `msg="workshop recipe deleted" recipe=9221 known_by=2 learning=9123 scroll=9133`
	if got := log.String(); strings.Count(got, "recipe deleted") != 1 || !strings.Contains(got, want) {
		t.Fatalf("log = %q, want %q once", got, want)
	}
	i := slices.IndexFunc(listed(r, t0), func(e botclient.RosterEntry) bool { return e.Owner() == selfID })
	if i < 0 || slices.Contains(listed(r, t0)[i].Book(), victim) {
		t.Fatalf("the roster entry still holds recipe %d", victim)
	}
	if r.ws.roomScroll != wsShieldScroll {
		t.Fatalf("roomScroll = %d, want the shield's", r.ws.roomScroll)
	}
	// The freed place is the shield's: a lower scroll in the bag does not take it.
	r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 101, TemplateID: wsShieldScroll, Count: 1}, {ObjectID: 102, TemplateID: wsSwordScroll, Count: 1}}}, t0)
	if got := r.ws.Learn(botclient.LearnResult{}); got != wsShieldScroll {
		t.Fatalf("Learn = %d, want the scroll the place was made for", got)
	}
}

// TestLearnWaitedFirst (#1614): of two carried scrolls, one of a recipe the workshops wait for comes
// first, else the lowest template.
func TestLearnWaitedFirst(t *testing.T) {
	for _, tt := range []struct {
		name   string
		wanted int32
		want   int32
	}{
		{name: "nothing waited", want: wsSwordScroll},
		{name: "the shield is wanted on the board", wanted: wsShield, want: wsShieldScroll},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := fullBook(t, nil)
			r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 101, TemplateID: wsShieldScroll, Count: 1}, {ObjectID: 102, TemplateID: wsSwordScroll, Count: 1}}}, t0)
			if tt.wanted != 0 {
				var w botclient.WantPiece
				w.SetItem(tt.wanted)
				w.SetUnits(1)
				w.SetPrice(10)
				reg.SetWants(2001, []botclient.WantPiece{w})
			}
			if got := r.ws.Learn(botclient.LearnResult{}); got != tt.want {
				t.Fatalf("Learn = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestBookSameSize (#1614): a deletion and a learn leave the book's size: what is read off the book
// is read again.
func TestBookSameSize(t *testing.T) {
	r, reg := fullBook(t, nil)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp}
	r.w.Self.StorageLimits.DwarfRecipe = 50
	shelvedBook(reg, 2001, []int32{wsHelmRcp})
	shelvedBook(reg, 2002, []int32{wsHelmRcp})
	if k := r.ws.keepSets(t0); !k.products[wsSword] || k.products[wsShield] {
		t.Fatalf("keeps %v, want the sword", k.products)
	}
	first := slices.Clone(r.ws.passedScrolls(t0))
	r.w.Recipes.Dwarven = []int32{wsShieldRcp}
	if k := r.ws.keepSets(t0); k.products[wsSword] || !k.products[wsShield] {
		t.Fatalf("keeps %v of the book with the shield in the sword's place", k.products)
	}
	shelvedBook(reg, 2001, []int32{wsHelmRcp, wsSwordRcp})
	shelvedBook(reg, 2002, []int32{wsHelmRcp, wsSwordRcp})
	if got := r.ws.passedScrolls(t0); slices.Equal(got, first) || !slices.Contains(got, wsSwordScroll) {
		t.Fatalf("passes %v within demandGap, want them read again with the sword two others know", got)
	}
}

// TestNoRoomForOwnChain (#1614): a scroll whose own chain needs every recipe that could go is not
// learned, claimed nor bought; another short scroll still is.
func TestNoRoomForOwnChain(t *testing.T) {
	r, _ := fullBook(t, func(dp *datapack.Datapack) {
		shield := dp.Recipes[wsShieldRcp]
		for _, item := range []int32{gearA, gearB, gearC, gearD, gearE} {
			shield.Materials = append(shield.Materials, datapack.Ingredient{ItemID: item, Count: 1})
		}
		dp.Recipes[wsShieldRcp] = shield
	})
	if got := r.ws.Learn(botclient.LearnResult{}); got != 0 {
		t.Fatalf("Learn = %d, want none", got)
	}
	if r.ws.Learnable(wsShieldRcp) || r.ws.BuysScroll(wsShieldScroll) || !slices.Contains(r.ws.rosterSkips(t0), wsShieldScroll) {
		t.Fatal("takes the scroll of a recipe it has no room for")
	}
	if victim, _, ok := r.ws.Room(wsShieldScroll); victim != 0 || ok {
		t.Fatalf("Room = %d, %v, want no room", victim, ok)
	}
	if !r.ws.BuysScroll(wsSwordScroll) {
		t.Fatal("buys no scroll it has room for")
	}
}
