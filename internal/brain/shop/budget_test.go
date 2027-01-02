package shop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// TestWantsOrder checks the order of the planned purchases: the supplies tier in
// the present brain's order (books, the Restock rows, the Scrolls of Escape the
// meter sizes, the arrows of the wielded bow, the Extra supplies), then the
// rows the features above add, tier by tier and, inside a tier, by the
// provider's layer, then the comfort tier only when asked.
func TestWantsOrder(t *testing.T) {
	const book, extra = int32(8000), int32(1831)
	r := newRig(t, func(p *botclient.Persona) {
		p.Shop.Restock = []botclient.Restock{{Item: lesser, Min: 5, Max: 20}}
		p.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{extra: 7} }
	})
	r.bag(adena(100000), wielding(bow, 0x4000))
	r.s.WantBook(book)
	// Registered out of order: the list sorts them by tier, then layer.
	r.provider("gear", 10, want(needs.TierGear, shirt, 1))
	r.provider("project", 12, want(needs.TierProject, scroll, 1))
	r.provider("party", 9, needs.Want{Row: needs.Row{Item: 737, Count: 2}, Tier: needs.TierSupplies, Rider: true})
	r.provider("dyes", 11, needs.Want{Row: needs.Row{Item: dye, Count: 3}, Tier: needs.TierGear, Whole: true, Keep: 500})
	r.provider("chain", 13, want(needs.TierChain, pants, 1))

	got := r.s.Wants(false)
	wantIDs := []int32{book, lesser, soe, arrow, extra, 737, scroll, shirt, dye, pants}
	if !slices.Equal(ids(got), wantIDs) {
		t.Fatalf("Wants(false) = %v, want items %v", got, wantIDs)
	}
	if got[0].Count != 1 || got[1].Count != 20 || got[2].Count != 2 || got[3].Count != 1000 || got[4].Count != 7 {
		t.Errorf("counts of the supplies tier = %v", got[:5])
	}
	if !got[5].Rider || got[5].Feature != "party" || !got[8].Whole || got[8].Keep != 500 || got[8].Feature != "dyes" {
		t.Errorf("rider %v, dyes %+v: the list's marks are lost", got[5], got[8])
	}
	for i, w := range got[:5] {
		if w.Tier != needs.TierSupplies || w.Rider {
			t.Errorf("want %d = %+v, want a plain supplies row", i, w)
		}
	}

	// Comfort tops the Scrolls of Escape up past the supplies tier's rows, but
	// the soe the supplies tier bought stays out of it in BuyRows.
	r.p.Shop.Comfort = true
	withComfort := r.s.Wants(true)
	if len(withComfort) < len(got) || !slices.Equal(ids(withComfort[:len(got)]), wantIDs) {
		t.Fatalf("Wants(true) = %v, want the same rows first", withComfort)
	}
	r.p.Shop.Comfort = false
	if got := r.s.Wants(true); len(got) != len(wantIDs) {
		t.Errorf("Wants(true) with Comfort off has %d rows, want %d", len(got), len(wantIDs))
	}
}

// TestWantsBooks checks a book is wanted only with Books on and none carried, and
// the wanted books go by id.
func TestWantsBooks(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
	r.bag(adena(100000), stack(8002, 1))
	for _, b := range []int32{8003, 8001, 8002} {
		r.s.WantBook(b)
	}
	if got := ids(r.s.Wants(false)); !slices.Equal(got, []int32{8001, 8003}) {
		t.Errorf("books wanted = %v, want 8001 and 8003 (8002 is carried)", got)
	}
	r.p.Shop.Books = false
	if got := r.s.Wants(false); len(got) != 0 {
		t.Errorf("Books off: wants %v", got)
	}
}

// TestFloorReserve checks the adena a visit never spends: ShopPolicy.KeepAdena
// and at least one Scroll of Escape, plus the clan's and the valuables' fees; the
// tiers past the supplies keep GearPolicy.KeepAdena too.
func TestFloorReserve(t *testing.T) {
	const keep, gearKeep = 1000, 10000
	tests := []struct {
		name          string
		keep, gear    int32
		member, valu  int64
		reserve, past int64
	}{
		{name: "KeepAdena over the Scroll of Escape", keep: keep, gear: gearKeep, reserve: keep, past: gearKeep},
		{name: "one Scroll of Escape over a low KeepAdena", keep: 0, gear: gearKeep, reserve: int64(soePrice), past: gearKeep},
		{name: "fees add", keep: keep, gear: gearKeep, member: 300, valu: 50, reserve: keep + 350, past: gearKeep},
		{name: "fees past the gear keep", keep: keep, gear: 200, member: 300, valu: 50, reserve: keep + 350, past: keep + 350},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Shop.KeepAdena, p.Gear.KeepAdena = tt.keep, tt.gear })
			r.s.Hooks().MemberFees = func() int64 { return tt.member }
			r.s.Hooks().ValuableFees = func() int64 { return tt.valu }
			if got := r.s.Reserve(); got != tt.reserve {
				t.Errorf("Reserve = %d, want %d", got, tt.reserve)
			}
			if got := r.s.Floor(needs.TierSupplies); got != tt.reserve {
				t.Errorf("Floor(supplies) = %d, want %d", got, tt.reserve)
			}
			for _, tier := range []needs.Tier{needs.TierWorkshop, needs.TierProject, needs.TierGear, needs.TierChain, needs.TierComfort} {
				if got := r.s.Floor(tier); got != tt.past {
					t.Errorf("Floor(%d) = %d, want %d", tier, got, tt.past)
				}
			}
		})
	}
}

// TestBuyRowsTiers is the budget of one visit against fixed adena: the reserve is
// never spent, the supplies are bought before the gear above GearPolicy.KeepAdena,
// a gear goal within reach skips the comfort tier, and a broke bot buys what the
// reserve leaves. The gear tier's wants and the goal are a fake gear provider.
func TestBuyRowsTiers(t *testing.T) {
	const keep, gearKeep = 1000, 10000
	carriedSoE := stack(soe, 1)
	soeOnly := []botwire.ShopItem{sells(soe, soePrice)}
	armor := append([]botwire.ShopItem{sells(shirt, 2430)}, soeOnly...)
	goal := append([]botwire.ShopItem{sells(falchion, 244000)}, soeOnly...)
	tests := []struct {
		name   string
		adena  int32
		items  []botclient.Item
		edit   func(p *botclient.Persona)
		gear   int32 // the gear tier's want
		window []botwire.ShopItem
		want   []botwire.BuyRow
	}{
		{name: "broke: what the reserve leaves", adena: keep + 500, window: soeOnly, want: []botwire.BuyRow{row(soe, 1)}},
		{name: "broke: nothing under the reserve", adena: keep + 399, window: soeOnly},
		{
			name: "reserve: one SoE over a lower KeepAdena", adena: 1000, window: soeOnly,
			edit: func(p *botclient.Persona) { p.Shop.KeepAdena = 0 }, want: []botwire.BuyRow{row(soe, 1)},
		},
		{name: "supplies before gear", adena: gearKeep + 2430 + 400, gear: shirt, window: armor, want: []botwire.BuyRow{row(soe, 2)}},
		{
			name: "no supplies: the gear", adena: gearKeep + 2430 + 400, gear: shirt, window: armor,
			edit: func(p *botclient.Persona) { p.Supply.Escapes = 0 }, want: []botwire.BuyRow{row(shirt, 1)},
		},
		{name: "comfort tops the supplies up", adena: gearKeep + 100000, items: []botclient.Item{carriedSoE}, gear: falchion, window: goal, want: []botwire.BuyRow{row(soe, 1)}},
		{name: "saving for the goal skips comfort", adena: gearKeep + 130000, items: []botclient.Item{carriedSoE}, gear: falchion, window: goal},
		{
			name: "no saving below SaveFrom", adena: gearKeep + 130000, items: []botclient.Item{carriedSoE}, gear: falchion, window: goal,
			edit: func(p *botclient.Persona) { p.Gear.SaveFrom = 90 }, want: []botwire.BuyRow{row(soe, 1)},
		},
		{
			name: "SaveFrom 0 never saves", adena: gearKeep + 130000, items: []botclient.Item{carriedSoE}, gear: falchion, window: goal,
			edit: func(p *botclient.Persona) { p.Gear.SaveFrom = 0 }, want: []botwire.BuyRow{row(soe, 1)},
		},
		{name: "the goal bought, then comfort", adena: gearKeep + 244000 + 400, items: []botclient.Item{carriedSoE}, gear: falchion, window: goal, want: []botwire.BuyRow{row(falchion, 1), row(soe, 1)}},
		{
			name: "comfort off", adena: gearKeep + 100000, items: []botclient.Item{carriedSoE}, gear: falchion, window: goal,
			edit: func(p *botclient.Persona) { p.Shop.Comfort = false },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.edit)
			r.bag(append([]botclient.Item{adena(tt.adena)}, tt.items...)...)
			if tt.gear != 0 {
				r.provider("gear", 10, want(needs.TierGear, tt.gear, 1))
				r.s.Hooks().GearGoal = func() ([]int32, []int32) { return []int32{tt.gear}, nil }
				r.s.Hooks().Spend = func(ids []int32) int64 {
					var sum int64
					for _, id := range ids {
						sum += int64(r.tm.Cheapest()[id])
					}
					return sum
				}
			}
			got := r.s.BuyRows(window(tt.adena, tt.window...))
			if !slices.Equal(got, tt.want) {
				t.Fatalf("BuyRows = %v, want %v", got, tt.want)
			}
			var cost int64
			for _, br := range got {
				j := slices.IndexFunc(tt.window, func(it botwire.ShopItem) bool { return it.TemplateID == br.Item })
				cost += int64(br.Count) * int64(tt.window[j].Price)
			}
			if left := int64(tt.adena) - cost; left < r.s.Reserve() {
				t.Fatalf("left %d adena, under the reserve %d", left, r.s.Reserve())
			}
		})
	}
}

// TestDueWants checks which wants make a visit due: the comfort tier never does,
// a want the adena past its tier's floor cannot pay one of is left out unless
// anyAdena, the project tier takes its share of that adena, and a list of riders
// alone is none.
func TestDueWants(t *testing.T) {
	t.Run("comfort never due", func(t *testing.T) {
		r := newRig(t, nil)
		r.bag(adena(100000), stack(soe, 1))
		if got := r.s.ShopWants(true); len(got) != 0 {
			t.Fatalf("ShopWants = %v, want none", got)
		}
		if got := r.s.Wants(true); !slices.ContainsFunc(got, func(w needs.Want) bool { return w.Tier == needs.TierComfort }) {
			t.Fatalf("Wants(true) = %v, want the comfort row to buy in a window opened anyway", got)
		}
	})
	t.Run("adena past the floor", func(t *testing.T) {
		r := newRig(t, nil)
		r.provider("gear", 10, want(needs.TierGear, shirt, 1))
		r.bag(adena(10000 + 2429))
		if got := r.s.ShopWants(false); !slices.Equal(got, []botwire.BuyRow{row(soe, 2)}) {
			t.Errorf("under the price of the shirt: ShopWants = %v, want only the supplies", got)
		}
		r.bag(adena(10000 + 2430))
		if got := r.s.ShopWants(false); !slices.Equal(got, []botwire.BuyRow{row(soe, 2), row(shirt, 1)}) {
			t.Errorf("at the price of the shirt: ShopWants = %v", got)
		}
		r.bag(adena(1))
		if got := r.s.ShopWants(true); !slices.Equal(got, []botwire.BuyRow{row(soe, 2), row(shirt, 1)}) {
			t.Errorf("anyAdena: ShopWants = %v, want every want", got)
		}
	})
	t.Run("project share", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0; p.Project.Share = 50 })
		r.provider("project", 12, want(needs.TierProject, shirt, 1))
		r.bag(adena(10000 + 4859))
		if got := r.s.ShopWants(false); len(got) != 0 {
			t.Errorf("half of 4859 buys no 2430 shirt: ShopWants = %v", got)
		}
		r.bag(adena(10000 + 4860))
		if got := r.s.ShopWants(false); !slices.Equal(got, []botwire.BuyRow{row(shirt, 1)}) {
			t.Errorf("half of 4860 buys it: ShopWants = %v", got)
		}
	})
	t.Run("riders only", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
		r.provider("party", 9, needs.Want{Row: needs.Row{Item: 737, Count: 2}, Tier: needs.TierSupplies, Rider: true})
		r.bag(adena(100000))
		r.tm.Cheapest()[737], r.tm.SpawnedSold()[737] = 100, true
		if got := r.s.DueWants(true); got != nil {
			t.Errorf("DueWants of riders = %v, want none", got)
		}
		r.provider("gear", 10, want(needs.TierGear, shirt, 1))
		if got := ids(r.s.DueWants(true)); !slices.Equal(got, []int32{737, shirt}) {
			t.Errorf("DueWants with another want = %v, want the rider bought along", got)
		}
	})
}

// TestListWanted checks a buylist is wanted when it sells an item the bot wants
// now, by the merchant's list id.
func TestListWanted(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	if !r.s.ListWanted(merchant, 1) {
		t.Error("list 1 sells the Scroll of Escape: not wanted")
	}
	if r.s.ListWanted(merchant, 2) || r.s.ListWanted(31075, 5720) || r.s.ListWanted(99, 1) {
		t.Error("a list that is unknown or sells nothing wanted is wanted")
	}
}

// TestBuyRowsShape checks how rows go out: a piece (a weapon or armor) a row a
// unit, a stack in one row bounded by the window's stock and the adena, a whole
// row only in full, the first piece of a slot only, a bow followed by its arrows,
// and the project tier's rows within its share.
func TestBuyRowsShape(t *testing.T) {
	t.Run("a piece a row a unit", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
		r.provider("gear", 10, want(needs.TierGear, shortSword, 3))
		r.bag(adena(100000))
		if !r.s.Piece(shortSword) || r.s.Piece(soe) || r.s.Piece(5) {
			t.Fatal("Piece: a sword that is gear is a piece, a scroll and an unknown item are not")
		}
		got := r.s.BuyRows(window(100000, sells(shortSword, 768)))
		if !slices.Equal(got, []botwire.BuyRow{row(shortSword, 1), row(shortSword, 1), row(shortSword, 1)}) {
			t.Errorf("BuyRows = %v, want three rows of one", got)
		}
		// An ingredient fills no slot of its own: a piece of the slot still goes.
		r.list = &needs.List{}
		r.rebuild()
		r.provider("exchange", 8, needs.Want{Row: needs.Row{Item: shortSword, Count: 2}, Tier: needs.TierGear, Whole: true, Ingredient: true})
		r.provider("gear", 10, want(needs.TierGear, falchion, 1))
		got = r.s.BuyRows(window(1000000, sells(shortSword, 768), sells(falchion, 244000)))
		if !slices.Equal(got, []botwire.BuyRow{row(shortSword, 1), row(shortSword, 1), row(falchion, 1)}) {
			t.Errorf("ingredient: BuyRows = %v, want the two swords a row each, then the falchion", got)
		}
	})
	t.Run("rows are bounded", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
		r.provider("exchange", 8, needs.Want{Row: needs.Row{Item: shortSword, Count: 200}, Tier: needs.TierGear, Ingredient: true})
		r.bag(adena(10000000))
		if got := r.s.BuyRows(window(10000000, sells(shortSword, 768))); len(got) != maxRows {
			t.Errorf("BuyRows has %d rows, want the request's %d", len(got), maxRows)
		}
	})
	t.Run("stock and adena", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 4 })
		r.bag(adena(1000 + 3*soePrice + 10))
		got := r.s.BuyRows(window(1000+3*soePrice+10, sells(soe, soePrice)))
		if !slices.Equal(got, []botwire.BuyRow{row(soe, 3)}) {
			t.Errorf("adena: BuyRows = %v, want three of four", got)
		}
		r.bag(adena(100000))
		got = r.s.BuyRows(window(100000, botwire.ShopItem{TemplateID: soe, Price: soePrice, Count: 2}))
		if !slices.Equal(got, []botwire.BuyRow{row(soe, 2)}) {
			t.Errorf("stock: BuyRows = %v, want the two the window has", got)
		}
	})
	t.Run("whole row with its keep", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
		r.provider("dyes", 11, needs.Want{Row: needs.Row{Item: dye, Count: 3}, Tier: needs.TierGear, Whole: true, Keep: 500})
		r.bag(adena(10000 + 3000 + 499))
		if got := r.s.BuyRows(window(10000+3000+499, sells(dye, 1000))); got != nil {
			t.Errorf("under the keep: BuyRows = %v, want none, not a part of the symbol's dyes", got)
		}
		r.bag(adena(10000 + 3000 + 500))
		if got := r.s.BuyRows(window(10000+3000+500, sells(dye, 1000))); !slices.Equal(got, []botwire.BuyRow{row(dye, 3)}) {
			t.Errorf("over the keep: BuyRows = %v, want the three", got)
		}
	})
	t.Run("a bow followed by its arrows", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
		r.provider("gear", 10, want(needs.TierGear, bow, 1))
		r.bag(adena(100000))
		got := r.s.BuyRows(window(100000, sells(bow, 12500), sells(arrow, 2)))
		if !slices.Equal(got, []botwire.BuyRow{row(bow, 1), row(arrow, 1000)}) {
			t.Errorf("BuyRows = %v, want the bow and its 1000 arrows", got)
		}
		r.p.Shop.ArrowsMax = 0
		if got := r.s.BuyRows(window(100000, sells(bow, 12500), sells(arrow, 2))); !slices.Equal(got, []botwire.BuyRow{row(bow, 1)}) {
			t.Errorf("ArrowsMax 0: BuyRows = %v, want the bow only", got)
		}
	})
	t.Run("one piece a slot", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
		r.provider("gear", 10, want(needs.TierGear, shirt, 1), want(needs.TierGear, pants, 1), want(needs.TierGear, shirt, 1))
		r.bag(adena(100000))
		got := r.s.BuyRows(window(100000, sells(shirt, 2430), sells(pants, 4970)))
		if !slices.Equal(got, []botwire.BuyRow{row(shirt, 1), row(pants, 1)}) {
			t.Errorf("BuyRows = %v, want the shirt and the pants once", got)
		}
	})
	t.Run("project share", func(t *testing.T) {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0; p.Project.Share = 50 })
		r.provider("project", 12, want(needs.TierProject, soe, 10), want(needs.TierProject, lesser, 100))
		r.bag(adena(10000 + 4000))
		// Half of the 4000 past the floor is 2000: five scrolls, then no potions.
		got := r.s.BuyRows(window(14000, sells(soe, soePrice), sells(lesser, 20)))
		if !slices.Equal(got, []botwire.BuyRow{row(soe, 5)}) {
			t.Errorf("BuyRows = %v, want 5 scrolls (2000 of the share), no potions: the share is spent in the project's rows together", got)
		}
	})
}

// TestBuyRowsSetSavings checks a piece of the planned set is bought only with the
// rest of the set still paid at its cheapest base price, wherever it is sold, and
// the jump goal replaces the goal and Unsaved leaves a project's slot out of it.
func TestBuyRowsSetSavings(t *testing.T) {
	const money = 10000 + 2430 + 4970
	newSet := func(t *testing.T) *rig {
		r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
		r.provider("gear", 10, want(needs.TierGear, shirt, 1))
		r.bag(adena(money))
		r.s.Hooks().GearGoal = func() ([]int32, []int32) { return []int32{shirt, pants}, []int32{shirt, pants} }
		return r
	}
	t.Run("the rest of the set is paid first", func(t *testing.T) {
		r := newSet(t)
		if got := r.s.BuyRows(window(money-1, sells(shirt, 2430))); got != nil {
			t.Errorf("a set short of one adena: BuyRows = %v, want none", got)
		}
		if got := r.s.BuyRows(window(money, sells(shirt, 2430))); !slices.Equal(got, []botwire.BuyRow{row(shirt, 1)}) {
			t.Errorf("a set paid in full: BuyRows = %v, want the shirt", got)
		}
	})
	t.Run("Unsaved leaves a piece out of the rest", func(t *testing.T) {
		r := newSet(t)
		r.s.Hooks().Unsaved = func(goal []int32) []int32 {
			return slices.DeleteFunc(slices.Clone(goal), func(id int32) bool { return id == pants })
		}
		if got := r.s.BuyRows(window(money-4970, sells(shirt, 2430))); !slices.Equal(got, []botwire.BuyRow{row(shirt, 1)}) {
			t.Errorf("BuyRows = %v, want the shirt: the pants are the project's slot", got)
		}
	})
}

// TestWantsShots checks the shots are bought after the Restock rows and before the
// Scrolls of Escape, a Restock row of a shot the wielded weapon does not charge
// is skipped, and a shot with a Restock row of its own is bought by the row.
func TestWantsShots(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) {
		p.AutoShots = true
		p.Supply.TripMinutes = 60
		p.Shop.Restock = []botclient.Restock{{Item: lesser, Min: 5, Max: 20}, {Item: spiritshot, Min: 10, Max: 50}}
	})
	r.bag(adena(100000), wielding(shortSword, 0x80))
	got := r.s.Wants(false)
	if want := []int32{lesser, soulshot, soe}; !slices.Equal(ids(got), want) {
		t.Fatalf("Wants = %v, want items %v", got, want)
	}
	r.p.Shop.Restock = []botclient.Restock{{Item: soulshot, Min: 10, Max: 50}}
	got = r.s.Wants(false)
	if want := []needs.Want{want(needs.TierSupplies, soulshot, 50), want(needs.TierSupplies, soe, 2)}; !slices.Equal(got, want) {
		t.Errorf("a Restock row of the shot: Wants = %v, want %v", got, want)
	}
}
