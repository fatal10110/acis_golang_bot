package botclient

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// projGearKeep is the project priority tests' GearPolicy.KeepAdena, the
// project tier's floor; projPartPrice a project part's price at the tests'
// merchant.
const (
	projGearKeep  int64 = 10000
	projPartPrice int32 = 1000
)

// projAllFees is a workshop's list of both steps of the margin recipe's
// chain.
var projAllFees = map[int32]int32{projRecipe: 100, projMidRecipe: 100}

// newPriorityBrain is a level 10 bot wearing the Long Sword, carrying
// the margin recipe's scroll and adena (its gear goal the Falchion at
// 244000), the project tests' recipes and prices on its travel map, a
// spawned merchant selling the project's part at projPartPrice unless
// unsold, and its margin project opened by a decision at t0 after edit.
func newPriorityBrain(t *testing.T, adena int64, unsold bool, edit func(b *Brain)) *Brain {
	t.Helper()
	b := withProjects(newJumpBrain(t, 10, 0, int32(adena), wornLongSword, lootStack(400, projScroll, 1)))
	m := b.cfg.Travel
	if !unsold {
		m.cheapest[projPart] = projPartPrice
		m.spawnedSold[projPart] = true
	}
	if edit != nil {
		edit(b)
	}
	b.projectTick(t0)
	if b.cfg.projects.open.Recipe != projRecipe {
		t.Fatalf("project %+v, want the margin recipe's", b.cfg.projects.open)
	}
	if f := b.floor(tierProject); f != projGearKeep {
		t.Fatalf("project tier floor %d, want %d", f, projGearKeep)
	}
	return b
}

// seenWorkshopOf makes crafterObj's workshop listing fees seen at t0.
func seenWorkshopOf(fees map[int32]int32) func(b *Brain) {
	return func(b *Brain) {
		b.chain.seen = map[int32]seenWorkshop{crafterObj: {fees: fees, maxMP: 500, read: t0}}
	}
}

// boardWorkshopAt puts on the board crafterObj's workshop listing at
// Create Item createItem, which lists only the margin recipe's
// intermediate: the hand-over registers the margin recipe (#831).
func boardWorkshopAt(createItem int32) func(b *Brain) {
	return func(b *Brain) {
		l := marketListing{kind: storeManufacture, owner: crafterObj, createItem: createItem, maxMP: 500}
		l.craft = []marketCraftRow{{recipe: projMidRecipe, product: projMid, fee: 100}}
		b.board = marketView{version: 1, listings: []marketListing{l}}
	}
}

// TestProjectShopTier checks the shop errand's project tier (section 7.4,
// "Priority"): no ingredient is bought while no known workshop covers the
// chain (a seen player workshop by listing every step, a board workshop by
// its Create Item); with one, the parts a merchant sells are bought ahead
// of the gear goal, the tier at most ProjectShare of the adena past its
// floor.
func TestProjectShopTier(t *testing.T) {
	window := []ShopItem{
		{TemplateID: falchion, Price: 244000},
		{TemplateID: projPart, Price: projPartPrice},
		{TemplateID: scrollOfEscape, Price: soePrice},
	}
	parts := func(n int32) buyRow { return buyRow{Item: projPart, Count: n} }
	falch, soe := buyRow{Item: falchion, Count: 1}, buyRow{Item: scrollOfEscape, Count: 1}
	tests := []struct {
		name string
		past int64 // adena past the floor
		edit func(b *Brain)
		want []buyRow
		tier bool // the part in the project tier of wants
	}{
		{name: "no workshop known: the gear goal only", past: 400000, want: []buyRow{falch, soe}},
		{name: "a player workshop missing a step", past: 400000, edit: seenWorkshopOf(map[int32]int32{projRecipe: 100}), want: []buyRow{falch, soe}},
		{name: "a player workshop listing every step: parts then gear", past: 400000, edit: seenWorkshopOf(projAllFees), want: []buyRow{parts(7), falch, soe}, tier: true},
		{name: "a board workshop at Create Item 3", past: 400000, edit: boardWorkshopAt(3), want: []buyRow{parts(7), falch, soe}, tier: true},
		{name: "a board workshop at Create Item 2", past: 400000, edit: boardWorkshopAt(2), want: []buyRow{falch, soe}},
		{name: "no workshop, tight adena: the gear goal", past: 250000, want: []buyRow{falch, soe}},
		{name: "the project ahead of the gear goal, which it saves for", past: 250000, edit: seenWorkshopOf(projAllFees), want: []buyRow{parts(7)}, tier: true},
		{name: "ProjectShare bounds the tier", past: 10000, edit: seenWorkshopOf(projAllFees), want: []buyRow{parts(5), soe}, tier: true},
		{
			name: "a keeper, the warehouse unknown: the gear goal", past: 400000, want: []buyRow{falch, soe},
			edit: func(b *Brain) { seenWorkshopOf(projAllFees)(b); b.cfg.Travel.keepers = map[int32]bool{keeperNPC: true} },
		},
		{
			name: "a keeper, the warehouse known empty: parts then gear", past: 400000, want: []buyRow{parts(7), falch, soe}, tier: true,
			edit: func(b *Brain) {
				seenWorkshopOf(projAllFees)(b)
				b.cfg.Travel.keepers = map[int32]bool{keeperNPC: true}
				b.wh.private.Known = true
			},
		},
		{
			name: "ProjectShare 0 buys none", past: 400000, want: []buyRow{falch, soe},
			edit: func(b *Brain) { seenWorkshopOf(projAllFees)(b); b.persona.Project.Share = 0 },
			tier: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPriorityBrain(t, projGearKeep+tt.past, false, tt.edit)
			if got := slices.Contains(b.wants(false), want{buyRow: parts(7), tier: tierProject}); got != tt.tier {
				t.Fatalf("wants = %v, want the parts in the project tier %v", b.wants(false), tt.tier)
			}
			money := int32(projGearKeep + tt.past)
			if got := b.buyRows(BuyList{Money: money, ListID: 1, Items: window}); !slices.Equal(got, tt.want) {
				t.Fatalf("buyRows = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestProjectDue checks the project tier makes a shop visit due only when
// its ProjectShare of the adena past its floor pays one part.
func TestProjectDue(t *testing.T) {
	tests := []struct {
		name string
		past int64
		want bool
	}{
		{name: "the share pays a part", past: 2 * int64(projPartPrice), want: true},
		{name: "the adena pays a part, its share does not", past: int64(projPartPrice)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPriorityBrain(t, projGearKeep+tt.past, false, seenWorkshopOf(projAllFees))
			got := slices.ContainsFunc(b.dueWants(false), func(w want) bool { return w.tier == tierProject })
			if got != tt.want {
				t.Fatalf("dueWants = %v, want a project row %v", b.dueWants(false), tt.want)
			}
		})
	}
}

// TestProjectMarketTier checks the market errand's project tier: a part
// no spawned merchant sells is wanted from sell stores once a capable
// workshop is known, at most at its reference price (never
// MaxOverReference past it) and within ProjectShare.
func TestProjectMarketTier(t *testing.T) {
	list := func(price int32) PrivateStoreListSell {
		return PrivateStoreListSell{OwnerID: sellerObj, BuyerAdena: int32(projGearKeep + 400000), Items: []StoreItem{{ObjectID: 910, TemplateID: projPart, Count: 9, Price: price, ReferencePrice: 40000}}}
	}
	tests := []struct {
		name   string
		edit   func(b *Brain)
		list   PrivateStoreListSell
		wanted bool
		want   []storeRow
	}{
		{name: "no workshop known", list: list(40000)},
		{name: "at the reference price", edit: seenWorkshopOf(projAllFees), list: list(40000), wanted: true, want: []storeRow{{Object: 910, Count: 5, Price: 40000}}},
		{name: "over the reference price", edit: seenWorkshopOf(projAllFees), list: list(40001), wanted: true},
		{name: "under it: the whole lack", edit: seenWorkshopOf(projAllFees), list: list(20000), wanted: true, want: []storeRow{{Object: 910, Count: 7, Price: 20000}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPriorityBrain(t, projGearKeep+400000, true, tt.edit)
			b.persona.Market.MaxOverReference = 150
			if got := slices.Contains(b.marketWants(), want{buyRow: buyRow{Item: projPart, Count: 7}, tier: tierProject}); got != tt.wanted {
				t.Fatalf("marketWants = %v, want the parts in the project tier %v", b.marketWants(), tt.wanted)
			}
			var rows []storeRow
			for _, r := range b.marketRows(tt.list) {
				if r.Object == 910 {
					rows = append(rows, r)
				}
			}
			if !slices.Equal(rows, tt.want) {
				t.Fatalf("marketRows parts = %v, want %v", rows, tt.want)
			}
		})
	}
}

// TestProjectGearSaving checks a visit saves for no gear piece of the slot
// the open project's product fills: in the grade jump's window the D
// sword's project lets the comfort tier buy the Scroll of Escape that
// saving for the D sword would skip.
func TestProjectGearSaving(t *testing.T) {
	window := []ShopItem{{TemplateID: falchion, Price: 244000}, {TemplateID: artisansSword, Price: 644000}, {TemplateID: scrollOfEscape, Price: soePrice}}
	tests := []struct {
		name  string
		carry []Item
		want  []buyRow
	}{
		{name: "no project: saving for the D sword"},
		{name: "the D sword's project: no saving for the weapon", carry: []Item{lootStack(400, artisanScroll, 1)}, want: []buyRow{{Item: scrollOfEscape, Count: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adena := int32(projGearKeep + 400000)
			b := withProjects(newJumpBrain(t, 19, 0, adena, wornLongSword, tt.carry...))
			b.projectTick(t0)
			if got := b.cfg.projects.open.Recipe != 0; got != (tt.carry != nil) {
				t.Fatalf("project %+v, want open %v", b.cfg.projects.open, tt.carry != nil)
			}
			if got := b.buyRows(BuyList{Money: adena, ListID: 1, Items: window}); !slices.Equal(got, tt.want) {
				t.Fatalf("buyRows = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestProjectSetRest checks the planned set's rest reserve holds no
// piece of the slot the open project's product fills: with the set's legs
// the product, a window selling only the chest buys it once the adena
// pays the chest, head and shield.
func TestProjectSetRest(t *testing.T) {
	const keep = 10000
	old := []Item{wornAt(1, oldShirt, partChest), wornAt(2, oldPants, partLegs)}
	window := shopItems(setShop[:1]) // the chest only
	tests := []struct {
		name    string
		product int32
		want    []buyRow
	}{
		{name: "no project: the legs reserved too"},
		{name: "the legs' project: chest, head and shield paid", product: setLegs, want: []buyRow{{Item: setChest, Count: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := withProjects(newSetBrain(t, setShop, append(slices.Clone(old), adenaStack(keep+2900))...))
			if tt.product != 0 {
				b.cfg.projects.open = Project{Recipe: projRecipe, Product: tt.product, Started: t0}
			}
			if rows := b.buyRows(BuyList{Money: keep + 2500, ListID: 1, Items: window}); !slices.Equal(rows, tt.want) {
				t.Fatalf("buyRows = %v, want %v", rows, tt.want)
			}
		})
	}
}

// TestProjectPlanStock checks the plan is made again the moment the
// private warehouse's contents become known, inside chainReplan: the
// parts the warehouse holds are no longer bought.
func TestProjectPlanStock(t *testing.T) {
	b := newPriorityBrain(t, projGearKeep+400000, false, func(b *Brain) {
		seenWorkshopOf(projAllFees)(b)
		b.cfg.Travel.keepers = map[int32]bool{keeperNPC: true}
	})
	b.wh.private.Known = true
	b.wh.private.Contents = []WarehouseItem{{ObjectID: 902, TemplateID: projPart, Count: 7}}
	b.projectPlan(t0.Add(time.Second))
	if got := b.projectLacks(true); len(got) != 0 {
		t.Fatalf("projectLacks = %v, want none: the warehouse holds the parts", got)
	}
}

// TestProjectNoSale checks the bot never sells the open project's
// ingredients to a buy store; with the option off the same part is sold.
func TestProjectNoSale(t *testing.T) {
	part := lootStack(401, projPart, 3)
	row := BuyStoreItem{ObjectID: part.ObjectID, TemplateID: projPart, Count: 3, ReferencePrice: 10, Price: 8, Wanted: 3}
	tests := []struct {
		name string
		on   bool
		want []botwire.SaleRow
	}{
		{name: "the project keeps its part", on: true},
		{name: "no project: sold", want: []botwire.SaleRow{{Object: part.ObjectID, TemplateID: projPart, Count: 3, Price: 8}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := withProjects(newJumpBrain(t, 10, 0, 1000, wornLongSword, lootStack(400, projScroll, 1), part))
			b.persona.Project.Enabled = tt.on
			b.projectTick(t0)
			if got := b.saleRows(PrivateStoreListBuy{OwnerID: buyerObj, Items: []BuyStoreItem{row}}); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("saleRows = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestProjectHunt checks the project's drop-only ingredients enter the
// spot choice at ProjectHuntWeight for a bot that plays no workshop, with
// no capable workshop known (the hunt is not gated): the spot dropping the
// ore the project needs ranks ahead of the nearer one, unless a merchant
// sells the ore, the project is off or its weight is 0; the plan follows
// the project's end.
func TestProjectHunt(t *testing.T) {
	ore := map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 50, wsOre, 20, 1, 3)}
	tests := []struct {
		name string
		edit func(b *Brain)
		want int
	}{
		{name: "the project's ore drops far: the farther", want: 1},
		{name: "a merchant sells the ore: the nearer", edit: func(b *Brain) { b.cfg.Travel.cheapest = map[int32]int32{wsOre: 150} }, want: 0},
		{name: "the option off: the nearer", edit: func(b *Brain) { b.persona.Project.Enabled = false }, want: 0},
		{name: "ProjectHuntWeight 0: the nearer", edit: func(b *Brain) { b.persona.Spots.ProjectHuntWeight = 0 }, want: 0},
		{name: "the project abandoned: the nearer", edit: func(b *Brain) {
			b.projectTick(t0)
			b.abandonProject()
		}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newHuntBrain(t, ore, huntSpots()...)
			b.persona.Workshop = WorkshopPolicy{}
			b.persona.Project = DefaultProjectPolicy()
			b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: huntPlateScroll, Count: 1}}}, t0)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.projectTick(t0.Add(time.Second))
			b.pickSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != tt.want {
				t.Fatalf("spot %d held %v, want %d (project %+v, hunt %v)", v.idx, v.held, tt.want, b.cfg.projects.open, b.proj.hunt)
			}
		})
	}
}
