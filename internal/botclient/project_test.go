package botclient

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The recipe project tests' recipes: a margin recipe (projRecipe, its
// product no gear) whose chain crafts an intermediate from a base part,
// and the Falchion's and the Artisan's Sword's recipes from the parts.
const (
	projRecipe    int32 = 900
	projMidRecipe int32 = 901
	falchRecipe   int32 = 910
	artisanRecipe int32 = 911
	projScroll    int32 = 7900
	falchScroll   int32 = 7910
	artisanScroll int32 = 7911
	projProduct   int32 = 7950
	projPart      int32 = 7960
	projMid       int32 = 7970
	projJunk      int32 = 1864
)

// projRecipes are the tests' recipes. From nothing the margin recipe needs
// 2 intermediates (3 parts each) and 1 part: 7 parts.
var projRecipes = map[int32]datapack.Recipe{
	projRecipe: {
		ID: projRecipe, ScrollID: projScroll, Level: 3, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: projMid, Count: 2}, {ItemID: projPart, Count: 1}}, Product: datapack.Ingredient{ItemID: projProduct, Count: 1},
	},
	projMidRecipe: {
		ID: projMidRecipe, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: projPart, Count: 3}}, Product: datapack.Ingredient{ItemID: projMid, Count: 1},
	},
	falchRecipe: {
		ID: falchRecipe, ScrollID: falchScroll, Level: 2, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: projPart, Count: 10}}, Product: datapack.Ingredient{ItemID: falchion, Count: 1},
	},
	artisanRecipe: {
		ID: artisanRecipe, ScrollID: artisanScroll, Level: 4, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: projPart, Count: 20}}, Product: datapack.Ingredient{ItemID: artisansSword, Count: 1},
	},
}

// projPrices make the margin recipe worth 500000 - 7 x 40000 = 220000 and
// both swords' chains cost more than the swords.
var projPrices = map[int32]int32{projProduct: 500000, projPart: 40000, falchion: 244000, artisansSword: 644000}

// withProjects gives b the tests' recipes and prices and the option.
func withProjects(b *Brain) *Brain {
	m := b.cfg.Travel
	m.recipes, m.prices = projRecipes, projPrices
	b.member.scrolls = nil
	b.persona.Project = DefaultProjectPolicy()
	return b
}

// openProject opens recipe as b's project at now.
func openProject(b *Brain, recipe int32, now time.Time) {
	b.cfg.projects.open = Project{Recipe: recipe, Product: projRecipes[recipe].Product.ItemID, Started: now}
}

// TestProjectStart checks which carried scroll starts a project (section
// 7.4, "Interest"): a gear piece that beats what the bot wears, at its
// grade or the next one in the grade jump's window, before a margin over
// ProjectMinGain; nothing else.
func TestProjectStart(t *testing.T) {
	tests := []struct {
		name   string
		level  int32
		weapon Item
		carry  []int32
		edit   func(b *Brain)
		want   int32
	}{
		{name: "a Falchion beats the worn Long Sword", level: 10, weapon: wornLongSword, carry: []int32{falchScroll}, want: falchRecipe},
		{name: "a D sword outside the jump window", level: 10, weapon: wornLongSword, carry: []int32{artisanScroll}},
		{name: "a D sword in the jump window", level: 19, weapon: wornLongSword, carry: []int32{artisanScroll}, want: artisanRecipe},
		{name: "a margin over ProjectMinGain", level: 10, weapon: wornLongSword, carry: []int32{projScroll}, want: projRecipe},
		{name: "gear before margin", level: 10, weapon: wornLongSword, carry: []int32{projScroll, falchScroll}, want: falchRecipe},
		{name: "the better gear piece", level: 19, weapon: wornLongSword, carry: []int32{falchScroll, artisanScroll}, want: artisanRecipe},
		{name: "a margin under ProjectMinGain", level: 10, weapon: wornLongSword, carry: []int32{projScroll}, edit: func(b *Brain) { b.persona.Project.MinGain = 300000 }},
		{name: "no upgrade over the worn Falchion", level: 10, weapon: Item{ObjectID: 201, TemplateID: falchion, Count: 1, Equipped: true, BodySlot: partRHand}, carry: []int32{falchScroll}},
		{name: "an abandoned recipe", level: 10, weapon: wornLongSword, carry: []int32{falchScroll}, edit: func(b *Brain) { b.cfg.projects.dropped[falchRecipe] = true }},
		{name: "option off", level: 10, weapon: wornLongSword, carry: []int32{falchScroll}, edit: func(b *Brain) { b.persona.Project.Enabled = false }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var items []Item
			for i, s := range tt.carry {
				items = append(items, lootStack(int32(400+i), s, 1))
			}
			b := withProjects(newJumpBrain(t, tt.level, 0, 1000, tt.weapon, items...))
			if tt.edit != nil {
				tt.edit(b)
			}
			b.projectTick(t0)
			if got := b.cfg.projects.open.Recipe; got != tt.want {
				t.Fatalf("project recipe %d, want %d", got, tt.want)
			}
			if p := b.cfg.projects.status(); tt.want != 0 && (p == nil || p.Product != projRecipes[tt.want].Product.ItemID || !p.Started.Equal(t0)) {
				t.Fatalf("status project %+v, want recipe %d started at t0", p, tt.want)
			}
		})
	}
}

// TestProjectReplaceAndAbandon walks one bot's projects: a margin project,
// replaced by a looted gear scroll (its keep marks gone), the better D
// sword in the jump window replacing that, then abandoned once outgrown,
// the margin scroll still carried opening its project again; and the play
// time it counts.
func TestProjectReplaceAndAbandon(t *testing.T) {
	b := withProjects(newJumpBrain(t, 10, 0, 1000, wornLongSword, lootStack(400, projScroll, 1), lootStack(401, projPart, 5)))
	b.projectTick(t0)
	if b.cfg.projects.open.Recipe != projRecipe || !b.keeps(projMid) || !b.keeps(projScroll) {
		t.Fatalf("project %+v keeps mid %v, want the margin project keeping its chain", b.cfg.projects.open, b.keeps(projMid))
	}
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: lootStack(402, falchScroll, 1)}}}, t0)
	now := t0.Add(10 * time.Second)
	b.projectTick(now)
	if b.cfg.projects.open.Recipe != falchRecipe || b.keeps(projMid) || b.keeps(projScroll) || !b.keeps(projPart) {
		t.Fatalf("project %+v, want the Falchion's, the old scroll and intermediate no longer kept", b.cfg.projects.open)
	}
	if p := b.cfg.projects.open; p.Played != 0 || !p.Started.Equal(now) {
		t.Fatalf("replaced project %+v, want a fresh start", p)
	}
	// The D sword's scroll, judged outside the jump window, waits for the
	// next verdicts once the bot reaches it.
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: lootStack(403, artisanScroll, 1)}}}, now)
	b.projectTick(now.Add(10 * time.Second))
	b.world.Self.Level = 19
	b.projectTick(now.Add(30 * time.Second))
	if b.cfg.projects.open.Recipe != falchRecipe {
		t.Fatalf("project %+v, want the Falchion's until the verdicts are judged again", b.cfg.projects.open)
	}
	if got := b.cfg.projects.open.Played; got != 30*time.Second {
		t.Fatalf("played %v, want 30s", got)
	}
	now = now.Add(projectRejudge + time.Hour)
	b.projectTick(now)
	if b.cfg.projects.open.Recipe != artisanRecipe {
		t.Fatalf("project %+v, want the Artisan's Sword's in the jump window", b.cfg.projects.open)
	}
	// Outgrown: wearing the D sword, its recipe interests the bot no more.
	b.world.Skills[expertiseSkill] = KnownSkill{ID: expertiseSkill, Level: 1, Passive: true}
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: Item{ObjectID: 201, TemplateID: artisansSword, Count: 1, Equipped: true, BodySlot: partRHand}}}}, now)
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: lootStack(402, falchScroll, 1)}}}, now)
	b.projectTick(now.Add(projectRejudge))
	// The margin scroll, still carried, opens its project again.
	if p := b.cfg.projects.open; p.Recipe != projRecipe || b.cfg.projects.dropped[artisanRecipe] || b.keeps(artisanScroll) {
		t.Fatalf("project %+v dropped %v, want the D sword's ended, not dropped, and the margin one open", p, b.cfg.projects.dropped)
	}
}

// TestProjectEnds checks the ends that drop a recipe for the process: the
// play time past ProjectMaxAge and a GM's "abandon"; neither restarts from
// the scroll still carried. A gap between decisions counts at most
// projectTickCap.
func TestProjectEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(b *Brain)
	}{
		{"max age", func(b *Brain) {
			b.cfg.projects.open.Played = b.persona.Project.MaxAge - projectTickCap + time.Second
			b.projectTick(t0.Add(time.Hour))
			b.projectTick(t0.Add(2 * time.Hour))
		}},
		{"GM abandon", func(b *Brain) {
			cmd, ok := parseCommand(" Abandon ")
			if !ok || cmd.kind != cmdAbandon {
				t.Fatalf("parse = %+v %v, want abandon", cmd, ok)
			}
			b.obey(verdict{tell: tell{name: "gm", cmd: cmd}, ok: true}, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := withProjects(newJumpBrain(t, 10, 0, 1000, wornLongSword, lootStack(400, falchScroll, 1)))
			b.projectTick(t0)
			if b.cfg.projects.open.Recipe != falchRecipe {
				t.Fatalf("project %+v, want the Falchion's", b.cfg.projects.open)
			}
			tt.end(b)
			if b.cfg.projects.open.Recipe != 0 || !b.cfg.projects.dropped[falchRecipe] {
				t.Fatalf("project %+v dropped %v, want it ended and dropped", b.cfg.projects.open, b.cfg.projects.dropped)
			}
			b.projectTick(t0.Add(3 * time.Hour))
			if b.cfg.projects.open.Recipe != 0 || b.keeps(falchScroll) {
				t.Fatalf("project %+v, want none restarted", b.cfg.projects.open)
			}
		})
	}
}

// TestProjectHoldBeatsValuable checks D57 Q9: a project scroll that scores
// as a valuable is kept, never classified, offered or stored as one, its
// stored rows not counted; once the project ends it is a valuable again.
func TestProjectHoldBeatsValuable(t *testing.T) {
	scroll := lootStack(103, ledgerRecipe, 1)
	b := newLedgerBrain(t, scroll, lootStack(104, projPart, 2))
	m := b.cfg.Travel
	m.recipes = map[int32]datapack.Recipe{920: {
		ID: 920, ScrollID: ledgerRecipe, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: projPart, Count: 4}}, Product: datapack.Ingredient{ItemID: projProduct, Count: 1},
	}}
	b.persona.Project = DefaultProjectPolicy()
	stored := WarehouseItem{ObjectID: 900, TemplateID: ledgerRecipe, Count: 1}
	if !b.valuable(scroll) || !b.valuableRow(stored) {
		t.Fatal("the recipe is no valuable without a project")
	}
	b.cfg.projects.open = Project{Recipe: 920, Product: projProduct}
	if b.valuable(scroll) || b.valuableRow(stored) || !b.keepsItem(scroll) || !b.keeps(projPart) {
		t.Fatalf("valuable %v row %v kept %v, want the project's hold over the valuable", b.valuable(scroll), b.valuableRow(stored), b.keepsItem(scroll))
	}
	if got := b.valuableRows(true); len(got) != 0 {
		t.Fatalf("valuable rows %+v, want none", got)
	}
	if _, junk := b.junk()[scroll.ObjectID]; junk {
		t.Fatal("the project scroll is junk")
	}
	b.endProject("test", false)
	if !b.valuable(scroll) {
		t.Fatal("the scroll is no valuable after the project")
	}
}

// newProjectKeeperBrain is newPrivateBrain with the tests' recipes and the
// margin project open, back from a supply trip, carrying its scroll and
// parts, junk and adena.
func newProjectKeeperBrain(t *testing.T) *Brain {
	t.Helper()
	b := newPrivateBrain(t, adenaStack(1000), lootStack(110, projScroll, 1), lootStack(111, projPart, 4), lootStack(112, projJunk, 9))
	b.cfg.Travel.weights = map[int32]int32{projPart: 10, projScroll: 30}
	withProjects(b)
	b.persona.Warehouse.Reach = privReach
	openProject(b, projRecipe, t0)
	b.townArrival()
	return b
}

// TestProjectPrivateDeposit runs the town visit's private deposit of the
// project's carried stock (the scroll and the parts, not the junk) at the
// keeper in sight.
func TestProjectPrivateDeposit(t *testing.T) {
	b := newProjectKeeperBrain(t)
	b.wh.private.Known = true
	deposit := []WarehouseItem{{ObjectID: 110, TemplateID: projScroll, Count: 1}, {ObjectID: 111, TemplateID: projPart, Count: 4}, {ObjectID: 112, TemplateID: projJunk, Count: 9}}
	steps := privateOpenSteps(0, true)
	steps = append(steps,
		trainerStep{
			name: "private list", at: 5 * time.Second, events: []Event{WarehouseDepositList{Type: privateWarehouseType, Items: deposit}},
			wantRule: "warehouse", wantKind: actWarehouseDeposit,
			wantPayload: depositReq(warehouseRow{Object: 110, Item: projScroll, Count: 1}, warehouseRow{Object: 111, Item: projPart, Count: 4}),
		},
		trainerStep{name: "deposited", at: 6 * time.Second, events: []Event{InventoryUpdate{Changes: []ItemChange{
			{State: ItemRemoved, Item: lootStack(110, projScroll, 1)}, {State: ItemRemoved, Item: lootStack(111, projPart, 4)},
		}}}},
	)
	runTrainerSteps(t, b, steps)
	if b.proj.due || b.wh.running || b.wh.private.Deposit.Outcome != WarehouseDone {
		t.Fatalf("due %v running %v deposit %+v, want the visit's deposit done", b.proj.due, b.wh.running, b.wh.private.Deposit)
	}
	if b.cfg.projects.open.Recipe != projRecipe || b.projectLost() {
		t.Fatalf("project %+v, want it open with its scroll stored", b.cfg.projects.open)
	}
}

// TestProjectNextKeeper checks that the visit's request, ended at a keeper
// whose pages link no private warehouse (Rant, a freightman), goes at once
// to the next keeper with the same deposit.
func TestProjectNextKeeper(t *testing.T) {
	b := newProjectKeeperBrain(t)
	b.wh.private.Known = true
	m := b.cfg.Travel
	m.spawns[rantNPC], m.keepers[rantNPC] = []Point{{X: 100}}, true
	b.world.Apply(NPCInfo{ObjectID: rantObj, NPCID: rantNPC, Pos: Point{X: 100}}, t0)
	runTrainerSteps(t, b, []trainerStep{
		{name: "select Rant", wantRule: "warehouse", wantKind: actSelect},
		{name: "talk", at: time.Second, events: []Event{MyTargetSelected{ObjectID: rantObj}}, wantRule: "warehouse", wantKind: actTalk},
		{name: "chat link", at: 2 * time.Second, events: []Event{keeperPage(rantObj, "Chat 1")}, wantRule: "warehouse", wantKind: actBypass, wantPayload: chatBypass(rantObj, "1")},
		{name: "freight page: talk again", at: 3 * time.Second, events: []Event{keeperPage(rantObj, "DepositF", "WithdrawF", "Chat 0")}, wantRule: "warehouse", wantKind: actTalk},
		{name: "first page again: the next keeper", at: 4 * time.Second, events: []Event{keeperPage(rantObj, "Chat 1")}, wantRule: "warehouse", wantKind: actSelect},
	})
	want := []WarehouseRow{{TemplateID: projScroll, Count: 1, Object: 110}, {TemplateID: projPart, Count: 4, Object: 111}}
	if !b.wh.noPrivate[rantNPC] || b.wh.v.npcID != keeperNPC || b.wh.from != sourceProject || !slices.Equal(b.wh.req.Deposit, want) {
		t.Fatalf("marks %v, request %+v from %d at keeper %d; want Rant marked and the deposit %+v at keeper %d", b.wh.noPrivate, b.wh.req, b.wh.from, b.wh.v.npcID, want, keeperNPC)
	}
}

// TestProjectQueue checks the visit's request (queueProject): a look first
// while the private warehouse is unknown, the rows the fee pays for, none
// back at a spot or with no project, and the withdrawal of the stored
// stock once a clan member's project is complete.
func TestProjectQueue(t *testing.T) {
	now := at(time.Hour)
	stock := []WarehouseRow{{TemplateID: projScroll, Count: 1, Object: 110}, {TemplateID: projPart, Count: 4, Object: 111}}
	tests := []struct {
		name string
		edit func(b *Brain)
		want WarehouseRequest
	}{
		{"unknown warehouse: look and deposit", nil, privateReq(WarehouseRequest{Look: true, Deposit: stock})},
		{"known warehouse: deposit", func(b *Brain) { b.wh.private.Known = true }, privateReq(WarehouseRequest{Deposit: stock})},
		{"adena for one row", func(b *Brain) {
			b.wh.private.Known = true
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: adenaStack(warehouseFee)}}}, t0)
		}, privateReq(WarehouseRequest{Deposit: stock[:1]})},
		// The spot rule claims a spot in the arrival's decision, before
		// the visit queues: only arrived at it is the bot back.
		{"spot claimed on the way out", func(b *Brain) { b.spot.held = true }, privateReq(WarehouseRequest{Look: true, Deposit: stock})},
		{"back at a spot", func(b *Brain) { b.spot.held, b.spot.arrived = true, true }, WarehouseRequest{}},
		{"no project", func(b *Brain) { b.endProject("test", false) }, WarehouseRequest{}},
		{"not due", func(b *Brain) { b.proj.due = false }, WarehouseRequest{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newProjectKeeperBrain(t)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.queueProject(now)
			got := WarehouseRequest{}
			if b.wh.running {
				got = b.wh.req
				if b.wh.from != sourceProject {
					t.Fatalf("source %d, want the project's", b.wh.from)
				}
			}
			got.Anchor, tt.want.Anchor = Point{}, Point{}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("request %+v, want %+v", got, tt.want)
			}
		})
	}
}

// newProjectMemberBrain is newMemberBrain with the iron recipe (2 Iron Ore
// into Steel, in the clan crafter's book) as its open project.
func newProjectMemberBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newMemberBrain(t, items...)
	b.cfg.Travel.prices = map[int32]int32{steel: 500000, ironOre: 10}
	b.persona.Project = DefaultProjectPolicy()
	b.persona.Warehouse.Reach = privReach
	b.cfg.projects.open = Project{Recipe: ironRecipe, Product: steel, Started: t0}
	m := b.cfg.Travel
	if m.spawns == nil {
		m.spawns = make(map[int32][]Point)
	}
	m.spawns[keeperNPC], m.keepers = []Point{{X: 300}}, map[int32]bool{keeperNPC: true}
	b.world.Apply(NPCInfo{ObjectID: keeperObj, NPCID: keeperNPC, Pos: Point{X: 300}}, t0)
	return walkOn(t, b)
}

// TestProjectClanMember checks a clan member's project (section 7.4,
// "Warehouse"): while collecting, the clan visit deposits none of its stock
// and the private visit keeps it; complete but stored, the private visit
// withdraws it; complete and carried, the clan visit deposits it all and
// posts the M9 order once the deposit is in, ending the project.
func TestProjectClanMember(t *testing.T) {
	now := at(time.Minute)
	scroll, ore := lootStack(11, ironScroll, 1), lootStack(10, ironOre, 7)
	hasRow := func(rows []WarehouseRow, id int32) bool {
		for _, r := range rows {
			if r.TemplateID == id {
				return true
			}
		}
		return false
	}
	t.Run("collecting", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), scroll, lootStack(10, ironOre, 1), adenaStack(5000))
		b.townArrival()
		req := b.persona.Warehouse.Want(b.world, b.wh.status, now)
		if hasRow(req.Deposit, ironOre) || hasRow(req.Deposit, ironScroll) || b.member.project != 0 {
			t.Fatalf("clan visit %+v, want none of the project's stock", req)
		}
		b.wh.private.Known = true
		b.queueProject(now)
		if !b.wh.running || !b.wh.req.Private || !hasRow(b.wh.req.Deposit, ironScroll) || !hasRow(b.wh.req.Deposit, ironOre) {
			t.Fatalf("private visit %+v, want the stock deposited privately", b.wh.req)
		}
	})
	t.Run("complete in the private warehouse", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), adenaStack(5000))
		b.wh.private.Known = true
		b.wh.private.Contents = []WarehouseItem{{ObjectID: 900, TemplateID: ironScroll, Count: 1}, {ObjectID: 901, TemplateID: ironOre, Count: 7}}
		b.townArrival()
		if req := b.persona.Warehouse.Want(b.world, b.wh.status, now); hasRow(req.Deposit, ironScroll) {
			t.Fatalf("clan visit %+v, want no project rows while stored", req)
		}
		b.queueProject(now)
		want := []WarehouseRow{{TemplateID: ironScroll, Count: 1, Object: 900}, {TemplateID: ironOre, Count: 2, Object: 901}}
		if !b.wh.running || !reflect.DeepEqual(b.wh.req.Withdraw, want) || len(b.wh.req.Deposit) != 0 {
			t.Fatalf("private visit %+v, want the chain's stock withdrawn", b.wh.req)
		}
	})
	t.Run("heavy surplus stored ahead of the scroll", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), adenaStack(5000))
		b.world.Self.Load, b.world.Self.MaxLoad = 0, 10000
		b.wh.private.Known = true
		b.wh.private.Contents = []WarehouseItem{{ObjectID: 899, TemplateID: ironOre, Count: 5000}, {ObjectID: 900, TemplateID: ironScroll, Count: 1}}
		b.townArrival()
		b.queueProject(now)
		want := []WarehouseRow{{TemplateID: ironOre, Count: 2, Object: 899}, {TemplateID: ironScroll, Count: 1, Object: 900}}
		if !b.wh.running || !reflect.DeepEqual(b.wh.req.Withdraw, want) {
			t.Fatalf("private visit %+v, want the scroll and only the chain's ore", b.wh.req)
		}
	})
	t.Run("carried covers, surplus stored", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), scroll, lootStack(10, ironOre, 2), adenaStack(5000))
		b.wh.private.Known = true
		b.wh.private.Contents = []WarehouseItem{{ObjectID: 899, TemplateID: ironOre, Count: 5000}}
		b.townArrival()
		req := b.persona.Warehouse.Want(b.world, b.wh.status, now)
		if !hasRow(req.Deposit, ironScroll) || !hasRow(req.Deposit, ironOre) || b.member.project != ironRecipe {
			t.Fatalf("clan visit %+v, want the carried stock", req)
		}
	})
	t.Run("fees held for the project rows", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), scroll, ore, adenaStack(5000))
		b.persona.Supply.InTown(b.world)
		rows := b.projectClanRows()
		if len(rows) == 0 || b.memberFees() < depositFees(rows) {
			t.Fatalf("fees %d, want at least the project rows' %d", b.memberFees(), depositFees(rows))
		}
	})
	t.Run("complete and carried", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), scroll, ore, adenaStack(5000))
		b.townArrival()
		req := b.persona.Warehouse.Want(b.world, b.wh.status, now)
		if !hasRow(req.Deposit, ironScroll) || !hasRow(req.Deposit, ironOre) || b.member.project != ironRecipe {
			t.Fatalf("clan visit %+v, want the project's stock", req)
		}
		board := b.cfg.CraftBoard
		end := now.Add(10 * time.Second)
		b.wh.status.Deposit = WarehouseResult{Outcome: WarehouseDone, At: end, Rows: req.Deposit}
		b.ruleMember(end)
		var posted []CraftOrder
		for _, o := range board.Orders(memberClan, end) {
			if o.Product == steel {
				posted = append(posted, o)
			}
		}
		if len(posted) != 1 || posted[0].Count != 1 || posted[0].Member != memberName || posted[0].State != OrderMaterialsIn {
			t.Fatalf("orders %+v, want one Steel order with its materials in", posted)
		}
		if b.cfg.projects.open.Recipe != 0 || b.member.project != 0 {
			t.Fatalf("project %+v, want it handed to the clan crafter", b.cfg.projects.open)
		}
	})
	t.Run("deposit short of a material: no order", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), scroll, ore, adenaStack(5000))
		b.townArrival()
		req := b.persona.Warehouse.Want(b.world, b.wh.status, now)
		var rows []WarehouseRow
		for _, r := range req.Deposit {
			if r.TemplateID != ironOre {
				rows = append(rows, r)
			}
		}
		end := now.Add(10 * time.Second)
		b.wh.status.Deposit = WarehouseResult{Outcome: WarehouseDone, At: end, Rows: rows}
		b.ruleMember(end)
		for _, o := range b.cfg.CraftBoard.Orders(memberClan, end) {
			if o.Product == steel {
				t.Fatalf("orders %+v, want no Steel order", b.cfg.CraftBoard.Orders(memberClan, end))
			}
		}
		if b.member.project != 0 {
			t.Fatalf("member project %d, want it settled", b.member.project)
		}
	})
	t.Run("deposit refused: no order", func(t *testing.T) {
		b := newProjectMemberBrain(t, wielded(1, dSword), scroll, ore, adenaStack(5000))
		b.townArrival()
		req := b.persona.Warehouse.Want(b.world, b.wh.status, now)
		end := now.Add(10 * time.Second)
		b.wh.status.Deposit = WarehouseResult{Outcome: WarehouseRefused, At: end, Rows: req.Deposit}
		b.ruleMember(end)
		if len(b.cfg.CraftBoard.Orders(memberClan, end)) != 0 || b.cfg.projects.open.Recipe != ironRecipe {
			t.Fatalf("orders %+v project %+v, want none posted and the project open", b.cfg.CraftBoard.Orders(memberClan, end), b.cfg.projects.open)
		}
	})
}

// TestProjectLost checks a project whose scroll is neither carried nor
// stored ends once the private warehouse is known (section 7.4,
// "Persistence").
func TestProjectLost(t *testing.T) {
	tests := []struct {
		name  string
		carry bool
		edit  func(b *Brain)
		ends  bool
	}{
		{name: "carried", carry: true, edit: func(b *Brain) { b.wh.private.Known = true }},
		{name: "stored", edit: func(b *Brain) {
			b.wh.private.Known, b.wh.private.Contents = true, []WarehouseItem{{ObjectID: 900, TemplateID: projScroll, Count: 1}}
		}},
		{name: "warehouse unknown"},
		{name: "a request running", edit: func(b *Brain) { b.wh.private.Known, b.wh.running = true, true }},
		{name: "neither carried nor stored", edit: func(b *Brain) { b.wh.private.Known = true }, ends: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := []Item{adenaStack(1000)}
			if tt.carry {
				items = append(items, lootStack(110, projScroll, 1))
			}
			b := withProjects(newPrivateBrain(t, items...))
			openProject(b, projRecipe, t0)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.projectTick(t0)
			if ended := b.cfg.projects.open.Recipe == 0; ended != tt.ends {
				t.Fatalf("ended %v, want %v", ended, tt.ends)
			}
		})
	}
}

// TestProjectKept checks the project a Bot's owner kept from its last run
// opens again and is published, and an offline publish keeps the last
// session's.
func TestProjectKept(t *testing.T) {
	kept := &Project{Recipe: projRecipe, Product: projProduct, Started: t0, Played: 3 * time.Hour}
	rng := rand.New(rand.NewPCG(1, 2))
	ch, err := NewCharacter(botnames.DefaultMarker, "bot1", rng)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBot(SessionConfig{Clock: newFakeClock(t0)}, "bot1", "not-a-secret", BotConfig{Character: ch, Project: kept}, rng)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Status().Project; !reflect.DeepEqual(got, kept) || got == kept {
		t.Fatalf("status project %+v, want a copy of %+v", got, kept)
	}
	b.projects.open.Played += time.Hour
	b.publish(StateStopped, nil)
	if got := b.Status().Project; got == nil || got.Played != 4*time.Hour {
		t.Fatalf("status project after a run %+v, want 4h played", got)
	}
	none, err := NewBot(SessionConfig{Clock: newFakeClock(t0)}, "bot1", "not-a-secret", BotConfig{Character: ch}, rng)
	if err != nil {
		t.Fatal(err)
	}
	if got := none.Status().Project; got != nil {
		t.Fatalf("status project %+v, want none", got)
	}
}
