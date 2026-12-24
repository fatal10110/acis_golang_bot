package clan

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

// The member tests' cast: the clan and the crafter, the member, a recipe of the crafter's book
// beside Soulshot D (Iron Ore into Steel, taught by its own scroll), and the graded gear.
const (
	selfID       = int32(0x10000001)
	memberClan   = int32(88)
	crafterID    = int32(0x10000900)
	memberName   = "member"
	ironRecipe   = int32(600)
	ironScroll   = int32(7101)
	ironOre      = int32(1869)
	steel        = int32(1880)
	soulOre      = int32(1785)
	crystalD     = botclient.CrystalD
	dSoulshot    = int32(1463)
	soulRecipe   = int32(20)
	soulScroll   = int32(1804)
	dSword       = int32(7881)
	spareSwordID = int32(20)
	adenaTpl     = int32(57)
)

var shotRecipe = datapack.Recipe{
	ID: soulRecipe, ScrollID: soulScroll, Level: 2, MPCost: 40, SuccessRate: 100, Dwarven: true,
	Materials: []datapack.Ingredient{{ItemID: soulOre, Count: 3}, {ItemID: crystalD, Count: 1}},
	Product:   datapack.Ingredient{ItemID: dSoulshot, Count: 156},
}

// rig is a clan member in memberClan whose crafter has Soulshot D and the iron recipe in its
// book and makes D-grade shots now, with the option on and wired.
type rig struct {
	t      testing.TB
	w      *botclient.World
	cfg    *botclient.BrainConfig
	board  *botclient.CraftBoard
	c      *Clan
	status Status
	// running is what the errand reports; keeps are the templates the bot keeps for its own use;
	// wears the gear it would wear; target the Soulshot D trip target.
	running bool
	keeps   map[int32]bool
	wears   map[int32]bool
	target  int32
}

func newRig(t testing.TB, items ...botclient.Item) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.ClanMember = true
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: memberName}, t0)
	w.Self.Name, w.Self.MaxLoad = memberName, 100000
	w.Clan.ID = memberClan
	w.Apply(botclient.ItemList{Items: items}, t0)
	iron := datapack.Recipe{
		ID: ironRecipe, ScrollID: ironScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: ironOre, Count: 2}}, Product: datapack.Ingredient{ItemID: steel, Count: 1},
	}
	travel := botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		Recipes: map[int32]datapack.Recipe{soulRecipe: shotRecipe, ironRecipe: iron},
		Items: map[int32]datapack.Item{
			dSword:  {ID: dSword, Type: "Weapon", Grade: 1, CrystalCount: 100, Price: 100000, Weight: 1500},
			ironOre: {ID: ironOre, Weight: 20}, ironScroll: {ID: ironScroll, Weight: 30},
		},
		Prices: map[int32]int32{crystalD: 650, dSword: 100000},
	}, botclient.SupplyConfig{})
	board := botclient.NewCraftBoard()
	board.Publish(memberClan, botclient.CrafterEntry{Bot: crafterID, Name: "crafter", Recipes: []int32{soulRecipe, ironRecipe}, ShotGrades: []int{1}})
	cfg := &botclient.BrainConfig{Persona: p, Travel: travel, CraftBoard: board}
	r := &rig{t: t, w: w, cfg: cfg, board: board, keeps: map[int32]bool{}, wears: map[int32]bool{}, target: 300}
	r.c = New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg,
		Running: func() bool { return r.running }, Clan: func() Status { return r.status },
		Keeps: func(id int32) bool { return r.keeps[id] },
		Wears: func(it botclient.Item) bool { return r.wears[it.ObjectID] },
		Table: func() map[int32]botclient.ShotItem { return botclient.BuiltinShots },
		Supplies: func() []usemeter.Supply {
			return []usemeter.Supply{{Item: dSoulshot, Count: r.target}, {Item: soulOre, Count: 9, Extra: true}}
		},
		Now: func() time.Time { return t0 },
	})
	r.c.Wire()
	return r
}

func stack(obj, id, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: n}
}

// TestHold checks the member's keep hook per carried item: recipe scrolls and the materials of the
// crafters' recipes are kept, graded gear the bot would not wear is kept and never worn, and
// nothing is kept outside the option.
func TestHold(t *testing.T) {
	spare := stack(spareSwordID, dSword, 1)
	tests := []struct {
		name  string
		it    botclient.Item
		setup func(r *rig)
		want  Hold
	}{
		{"scroll of a book recipe", stack(10, ironScroll, 1), nil, Hold{Keep: true}},
		{"a template no recipe teaches", stack(10, 3032, 1), nil, Hold{}},
		{"material of a book recipe", stack(10, ironOre, 7), nil, Hold{Keep: true}},
		{"crystal of the shot recipe", stack(10, crystalD, 3), nil, Hold{Keep: true}},
		{"material of no book recipe", stack(10, 1864, 9), nil, Hold{}},
		{"material of a recipe whose scroll is in the warehouse", stack(10, 1864, 9), func(r *rig) {
			r.status.Known, r.status.Contents = true, []botclient.WarehouseItem{{ObjectID: 0x10000500, TemplateID: ironScroll, Count: 1}}
			r.cfg.Travel.Recipes()[ironRecipe] = datapack.Recipe{
				ID: ironRecipe, ScrollID: ironScroll, Materials: []datapack.Ingredient{{ItemID: 1864, Count: 1}},
				Product: datapack.Ingredient{ItemID: steel, Count: 1},
			}
		}, Hold{Keep: true}},
		{"unworn graded gear it would not wear", spare, nil, Hold{Keep: true, NoWear: true}},
		{"graded gear it would wear", spare, func(r *rig) { r.wears[spareSwordID] = true }, Hold{}},
		{"a valuable", spare, func(r *rig) { r.c.Hooks().Valuable = func(botclient.Item) bool { return true } }, Hold{}},
		{"worn graded gear", botclient.Item{ObjectID: 1, TemplateID: dSword, Count: 1, Equipped: true}, nil, Hold{}},
		{"augmented gear", botclient.Item{ObjectID: 2, TemplateID: dSword, Count: 1, Augmentation: 5}, nil, Hold{}},
		{"ungraded loot", stack(10, 1864, 5), nil, Hold{}},
		{"no crafter on the board", stack(10, ironScroll, 1), func(r *rig) { r.cfg.CraftBoard = botclient.NewCraftBoard() }, Hold{}},
		{"no clan", stack(10, ironOre, 7), func(r *rig) { r.w.Clan.ID = 0 }, Hold{}},
		{"option off", stack(10, ironOre, 7), func(r *rig) { r.cfg.Persona.ClanMember = false }, Hold{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.it)
			if tt.setup != nil {
				tt.setup(r)
			}
			// The persona's hook is the wrapped one, as the readers call it.
			if got := r.cfg.Persona.Holds(r.w, tt.it); got != tt.want {
				t.Errorf("Holds = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestWireWraps: each persona hook runs the persona's own first and the member's after it, the
// own keep hook is what OwnHold answers, and a second brain's persona is its own copy.
func TestWireWraps(t *testing.T) {
	p := botclient.DefaultPersona()
	p.ClanMember = true
	p.Holds = func(*botclient.World, botclient.Item) Hold { return Hold{NoWear: true} }
	p.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{ironOre: 5} }
	var inTown, handOff int
	p.Supply.InTown = func(*botclient.World) { inTown++ }
	p.Supply.HandOff = func(*botclient.World) int64 { handOff++; return 70 }
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: memberName}, t0)
	w.Clan.ID = memberClan
	cfg := &botclient.BrainConfig{Persona: p, Travel: botclient.NewTravelMap(&datapack.Datapack{Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}}, botclient.SupplyConfig{}), CraftBoard: botclient.NewCraftBoard()}
	c := New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	if got := c.OwnHold(stack(1, 2, 3)); got != (Hold{NoWear: true}) && c.st.wired {
		t.Fatalf("OwnHold before Wire = %+v", got)
	}
	c.Wire()
	it := stack(10, ironOre, 1)
	if got := cfg.Persona.Holds(w, it); got != (Hold{NoWear: true}) {
		t.Errorf("Holds with no crafter on the board = %+v, want the persona's own", got)
	}
	if got := c.OwnHold(it); got != (Hold{NoWear: true}) {
		t.Errorf("OwnHold = %+v, want the persona's own hook's answer", got)
	}
	if got := cfg.Persona.Supply.Extra(w); !maps.Equal(got, map[int32]int32{ironOre: 5}) {
		t.Errorf("Extra = %v, want the persona's own", got)
	}
	cfg.Persona.Supply.InTown(w)
	if n := cfg.Persona.Supply.HandOff(w); n != 70 || inTown != 1 || handOff != 1 {
		t.Errorf("HandOff %d, InTown calls %d, HandOff calls %d, want the persona's own 70 once each", n, inTown, handOff)
	}
	if c.st.due {
		t.Error("the visit is due with the option inactive")
	}
}

// TestShotGrades checks the shot grades a crafter publishes: a shot recipe in its book within its
// level, with the crystals of a craft in its pool or the shots in the warehouse's stock.
func TestShotGrades(t *testing.T) {
	tests := []struct {
		name     string
		level    int32
		inv      map[int32]int64
		reserved map[int32]int64
		stock    []botclient.WarehouseItem
		want     []int
	}{
		{"crystal carried", 2, map[int32]int64{crystalD: 1}, nil, nil, []int{1}},
		{"crystal in the warehouse", 2, nil, nil, []botclient.WarehouseItem{{TemplateID: crystalD, Count: 4}}, []int{1}},
		{"no crystal", 2, nil, nil, nil, nil},
		{"crystal reserved", 2, nil, map[int32]int64{crystalD: 4}, []botclient.WarehouseItem{{TemplateID: crystalD, Count: 4}}, nil},
		{"shots in stock", 2, nil, nil, []botclient.WarehouseItem{{TemplateID: dSoulshot, Count: 500}}, []int{1}},
		{"level too low", 1, map[int32]int64{crystalD: 1}, nil, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.status.Known, r.status.Contents = true, tt.stock
			in := craftplan.Input{Book: []int32{soulRecipe, ironRecipe}, Recipes: r.cfg.Travel.Recipes(), DwarvenLevel: tt.level, Inventory: tt.inv, Reserved: tt.reserved}
			if got := r.c.ShotGrades(in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ShotGrades = %v, want %v", got, tt.want)
			}
		})
	}
	// Not gated by the option: a crafter that is no member publishes its grades.
	r := newRig(t)
	r.cfg.Persona.ClanMember = false
	in := craftplan.Input{Book: []int32{soulRecipe}, Recipes: r.cfg.Travel.Recipes(), DwarvenLevel: 2, Inventory: map[int32]int64{crystalD: 1}}
	if got := r.c.ShotGrades(in); !slices.Equal(got, []int{1}) {
		t.Errorf("ShotGrades with the option off = %v, want [1]", got)
	}
}

// TestOrderSizing checks the member's shot orders: its Soulshot D trip target less its open
// orders, the extra supply hook asking the ore of that, and the order posted capped at the ore it
// carries.
func TestOrderSizing(t *testing.T) {
	tests := []struct {
		name string
		ore  int32
		open int64
	}{
		{"ore for the whole target", 60, 0},
		{"short of ore", 4, 0},
		{"an open order lowers it", 60, 100},
		{"no ore", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var items []botclient.Item
			if tt.ore > 0 {
				items = append(items, stack(3, soulOre, tt.ore))
			}
			r := newRig(t, items...)
			if tt.open > 0 {
				if _, ok := r.board.Post(memberClan, memberName, dSoulshot, tt.open); !ok {
					t.Fatal("post refused")
				}
			}
			want := int64(r.target) - tt.open
			if got := r.c.shotWants(); !reflect.DeepEqual(got, map[int32]int64{dSoulshot: want}) {
				t.Fatalf("shotWants = %v, want %d Soulshots D", got, want)
			}
			if got, ore := r.cfg.Persona.Supply.Extra(r.w), botclient.ShotOre(shotRecipe, want)[soulOre]; int64(got[soulOre]) != ore {
				t.Errorf("Extra = %v, want %d Soul Ore", got, ore)
			}
			order := min(want, botclient.OreShots(shotRecipe, map[int32]int64{soulOre: int64(tt.ore)}))
			got := r.c.orders()
			if order == 0 && len(got) != 0 || order > 0 && !reflect.DeepEqual(got, map[int32]int64{dSoulshot: order}) {
				t.Errorf("orders = %v, want %d Soulshots D", got, order)
			}
		})
	}
	// The re-entry guard: the trip target asks the ore, which asks the target.
	r := newRig(t)
	r.c.st.inShots = true
	if got := r.c.shotWants(); got != nil {
		t.Errorf("shotWants under the guard = %v, want none", got)
	}
}

// deliver puts n of product in the clan's ledger for member, as a crafter's deposit does.
func (r *rig) deliver(member string, product int32, n int64) {
	r.t.Helper()
	id, ok := r.board.Post(memberClan, member, product, n)
	if !ok || !r.board.MaterialsIn(memberClan, id) || !r.board.Claim(memberClan, id, crafterID, t0) || !r.board.Crafted(memberClan, id, crafterID, t0) {
		r.t.Fatal("order not crafted")
	}
	if _, ok := r.board.Deliver(memberClan, id, crafterID, n); !ok {
		r.t.Fatal("order not delivered")
	}
}

// TestVisit runs the member's warehouse visit on a supply trip's arrival in town: it withdraws its
// delivered counts under the lease and deposits what it keeps with its orders' ore; once the
// errand ended, the withdrawn counts leave its ledger, the orders the deposited ore covers are
// posted with their materials in, and the lease is free.
func TestVisit(t *testing.T) {
	now := t0.Add(time.Minute)
	items := []botclient.Item{stack(3, soulOre, 60), stack(10, ironOre, 7), stack(11, ironScroll, 1), stack(12, 1864, 5), stack(13, adenaTpl, 5000)}
	r := newRig(t, items...)
	r.keeps[1864] = true
	r.deliver(memberName, dSoulshot, 312)
	r.cfg.Persona.Supply.InTown(r.w)
	if !r.c.st.due || r.c.MemberFees() == 0 {
		t.Fatalf("due %v fees %d after the trip's arrival, want a visit due with its fees", r.c.st.due, r.c.MemberFees())
	}
	req := r.cfg.Persona.Warehouse.Want(r.w, r.status, now)
	wantWithdraw := []Row{{TemplateID: dSoulshot, Count: 312}}
	if !reflect.DeepEqual(req.Withdraw, wantWithdraw) {
		t.Fatalf("withdraw = %+v, want %+v", req.Withdraw, wantWithdraw)
	}
	var deposited []int32
	for _, row := range req.Deposit {
		deposited = append(deposited, row.TemplateID)
	}
	slices.Sort(deposited)
	// The scroll, the iron ore, the ore of the shot order (the soul ore is deposited whole as the
	// order's, so it is the order's row); not the potion the bot keeps for its own use.
	if slices.Contains(deposited, 1864) || !slices.Contains(deposited, ironScroll) || !slices.Contains(deposited, ironOre) || !slices.Contains(deposited, soulOre) {
		t.Fatalf("deposit = %+v, want the scroll, the ore and the orders' ore but what the bot keeps", req.Deposit)
	}
	if !r.board.HoldsLease(memberClan, selfID, now) || !r.c.st.asked {
		t.Fatal("the visit took no lease or was not asked")
	}
	if r.c.Errand() == nil || !r.c.Errand().Active() {
		t.Error("the asked visit is no errand under way")
	}
	// The errand still runs: nothing settles.
	end := now.Add(10 * time.Second)
	r.running = true
	r.status.Withdraw = botclient.WarehouseResult{Outcome: botclient.WarehouseDone, At: end, Rows: wantWithdraw}
	r.c.Rule(end)
	if !r.c.st.asked || !r.board.HoldsLease(memberClan, selfID, end) {
		t.Fatal("the visit settled while the errand runs")
	}
	r.running = false
	rows := slices.Clone(req.Deposit)
	var movedTo map[int32]int64
	r.c.Hooks().ProjectTo = func(m map[int32]int64) { movedTo = m }
	r.status.Deposit = botclient.WarehouseResult{Outcome: botclient.WarehouseDone, At: end, Rows: rows}
	if a, ok := r.c.Rule(end); ok || a.Kind() != botclient.ActHold {
		t.Fatalf("Rule = %+v %v, never takes the turn", a, ok)
	}
	if got := r.board.Owned(memberClan, memberName); len(got) != 0 {
		t.Errorf("owned = %v, want the withdrawn counts gone from the ledger", got)
	}
	if r.board.HoldsLease(memberClan, selfID, end) || r.c.st.asked || r.c.MemberFees() != 0 {
		t.Error("the visit is not settled: the lease, the ask or the fees remain")
	}
	if movedTo == nil {
		t.Error("the project was not told what the deposit moved")
	}
	var posted bool
	for _, o := range r.board.Orders(memberClan, end) {
		if o.Member == memberName && o.Product == dSoulshot && o.State == botclient.OrderMaterialsIn {
			posted = true
		}
	}
	if !posted {
		t.Errorf("no shot order with its materials in: %+v", r.board.Orders(memberClan, end))
	}
}

// TestVisitLease: with the board's warehouse lease held by a crafter the visit deposits only and
// leaves that lease alone; a withdrawal the server left unanswered leaves the next visit's
// withdrawal out.
func TestVisitLease(t *testing.T) {
	now := t0.Add(time.Minute)
	r := newRig(t, stack(10, ironOre, 7))
	r.deliver(memberName, dSoulshot, 312)
	if !r.board.TakeLease(memberClan, 0x5000, now) {
		t.Fatal("the crafter did not take the lease")
	}
	r.cfg.Persona.Supply.InTown(r.w)
	req := r.cfg.Persona.Warehouse.Want(r.w, r.status, now)
	if len(req.Deposit) == 0 || len(req.Withdraw) != 0 || r.board.HoldsLease(memberClan, selfID, now) {
		t.Fatalf("visit = %+v, want a deposit alone and the crafter's lease untouched", req)
	}
	r.status.Deposit = botclient.WarehouseResult{Outcome: botclient.WarehouseDone, At: now}
	r.c.Rule(now)
	if !r.board.HoldsLease(memberClan, 0x5000, now) {
		t.Error("the member released the crafter's lease")
	}
	// A timeout of the withdrawal skips the next one.
	r2 := newRig(t, stack(10, ironOre, 7))
	r2.deliver(memberName, dSoulshot, 312)
	r2.cfg.Persona.Supply.InTown(r2.w)
	if req := r2.cfg.Persona.Warehouse.Want(r2.w, r2.status, now); len(req.Withdraw) == 0 {
		t.Fatal("no withdrawal under the lease")
	}
	r2.status.Withdraw = botclient.WarehouseResult{Outcome: botclient.WarehouseTimeout, At: now}
	r2.c.Rule(now)
	r2.cfg.Persona.Supply.InTown(r2.w)
	if req := r2.cfg.Persona.Warehouse.Want(r2.w, r2.status, now.Add(time.Hour)); len(req.Withdraw) != 0 || len(req.Deposit) == 0 {
		t.Errorf("visit after a silent refusal = %+v, want a deposit alone", req)
	}
}

// TestHandOffAndFees: the weight the next visit hands off and the fees it leaves, none outside the
// option, and the deposit's own fees capped at the rows a request holds.
func TestHandOffAndFees(t *testing.T) {
	r := newRig(t, stack(10, ironOre, 7), stack(11, ironScroll, 1))
	if got, want := r.cfg.Persona.Supply.HandOff(r.w), int64(7*20+30); got != want {
		t.Errorf("HandOff = %d, want %d", got, want)
	}
	r.cfg.Persona.ClanMember = false
	if got := r.cfg.Persona.Supply.HandOff(r.w); got != 0 {
		t.Errorf("HandOff with the option off = %d, want 0", got)
	}
	if got := depositFees(make([]Row, 3)); got != 3*warehouseFee {
		t.Errorf("depositFees = %d, want %d", got, 3*warehouseFee)
	}
	if got := depositFees(make([]Row, 200)); got != warehouseMaxRows*warehouseFee {
		t.Errorf("depositFees of many rows = %d, want the cap", got)
	}
}

// TestGearHooks: the inputs of the member's hold the gear plan keys itself by, and none while the
// hook is asked.
func TestGearHooks(t *testing.T) {
	r := newRig(t, stack(spareSwordID, dSword, 1), stack(10, ironOre, 7))
	r.c.Hooks().ValuableUnworn = func(it botclient.Item) bool { return it.TemplateID == dSword }
	got := r.c.MemberInputs()
	want := gear.MemberInputs{
		Active: true, Valued: map[int32]bool{spareSwordID: true},
		Materials: map[int32]bool{ironOre: true, soulOre: true, crystalD: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MemberInputs = %+v, want %+v", got, want)
	}
	r.c.st.inHold = true
	if got := r.c.MemberInputs(); got.Active {
		t.Errorf("MemberInputs while the hook is asked = %+v, want none", got)
	}
	r.c.st.inHold = false
	r.cfg.Persona.ClanMember = false
	if got := r.c.MemberInputs(); got.Active {
		t.Errorf("MemberInputs with the option off = %+v, want none", got)
	}
}

// TestRecipeScrolls maps the travel map's scrolls to the recipes they teach.
func TestRecipeScrolls(t *testing.T) {
	r := newRig(t)
	want := map[int32][]int32{soulScroll: {soulRecipe}, ironScroll: {ironRecipe}}
	if got := r.c.RecipeScrolls(); !reflect.DeepEqual(got, want) {
		t.Errorf("RecipeScrolls = %v, want %v", got, want)
	}
	if !r.c.MemberActive() {
		t.Error("the member is not active with a crafter on the board")
	}
}

func craftplanInput() craftplan.Input { return craftplan.Input{} }
