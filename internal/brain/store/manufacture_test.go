package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// mfManage is the workshop manage list of the dwarven page: the sword and helm recipes, and a recipe
// id the travel map does not know.
var mfManage = botclient.RecipeShopManageList{
	OwnerID: selfID, Adena: 1000, Dwarven: true,
	Book: []botwire.WorkshopRecipe{{RecipeID: swordRcp, Index: 1}, {RecipeID: 9999, Index: 2}, {RecipeID: helmRcp, Index: 3}},
}

// mfRows is the list of mfManage: the targets by value, the sword at 2 % of 50000, the helm at
// FeeMin; never the unknown id, nor the shield, which the travel map knows but the server did not
// name.
var mfRows = []botwire.WorkshopOffer{{RecipeID: swordRcp, Cost: 1000}, {RecipeID: helmRcp, Cost: 100}}

// newMfRig is a workshop in its town spell: a manufacture session picked and its manage list taken.
func newMfRig(t testing.TB) *srig {
	t.Helper()
	s := newSessionRig(t, nil, adena(1000))
	s.rig.s.kind = Manufacture
	s.rig.s.setStep(askManage)
	s.ss.WorkshopManageList(mfManage, t0)
	return s
}

// TestWorkshopManageList: the book page's recipe ids and the board's copy are taken at the opening;
// another owner's list, another kind's or one outside the opening is ignored; one after the list
// went out is the server refusing it.
func TestWorkshopManageList(t *testing.T) {
	t.Run("the opening's", func(t *testing.T) {
		s := newMfRig(t)
		if s.rig.s.step != manage || !s.ss.craft.dwarven || !reflect.DeepEqual(s.ss.craft.book, []int32{swordRcp, 9999, helmRcp}) {
			t.Errorf("step %d craft %+v, want the manage step with the dwarven page's ids", s.rig.s.step, s.ss.craft)
		}
		if s.ss.board != s.board {
			t.Error("the opening did not take the market board's copy")
		}
	})
	for name, change := range map[string]func(s *srig){
		"another owner's": func(s *srig) { s.rig.s.setStep(askManage); mfManage.OwnerID++ },
		"another kind's":  func(s *srig) { s.rig.s.kind = Buy },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() { mfManage.OwnerID = selfID }()
			s := newSessionRig(t, nil, adena(1000))
			s.rig.s.kind = Manufacture
			s.rig.s.setStep(askManage)
			change(s)
			s.rig.s.setStep(askManage)
			s.ss.WorkshopManageList(mfManage, t0)
			if s.rig.s.step != askManage || s.ss.craft.book != nil {
				t.Errorf("step %d craft %+v, want the list ignored", s.rig.s.step, s.ss.craft)
			}
		})
	}
	for _, st := range []step{titled, listed} {
		s := newSessionRig(t, nil, adena(1000))
		s.rig.s.kind = Manufacture
		s.rig.s.setStep(st)
		s.ss.WorkshopManageList(mfManage, t0)
		if s.rig.s.step != quit {
			t.Errorf("a list after the list went out (step %d): step %d, want the opening taken down", st, s.rig.s.step)
		}
	}
	s := newSessionRig(t, nil, adena(1000))
	s.rig.s.kind = Manufacture
	s.ss.WorkshopManageList(mfManage, t0)
	if s.rig.s.step != idle || s.ss.craft.book != nil {
		t.Errorf("step %d, want a list outside an opening ignored", s.rig.s.step)
	}
}

// TestWorkshopRows: at most 20 of the recipes the server named that the travel map knows, in order
// the hand-overs this bot claimed, the learned targets and their intermediates, the board's demand,
// then the rest by product value, each at its fee.
func TestWorkshopRows(t *testing.T) {
	t.Run("the targets by value, the fee of a product", func(t *testing.T) {
		s := newMfRig(t)
		got := s.ss.workshopRows()
		if !reflect.DeepEqual(got, mfRows) {
			t.Fatalf("rows %+v, want %+v", got, mfRows)
		}
		if s.ss.craft.cheapest != 30 || len(s.ss.craft.rows) != 2 || s.ss.craft.rows[0].Recipe() != swordRcp || s.ss.craft.rows[0].Fee() != 1000 {
			t.Errorf("craft %+v, want the rows kept for the board and the cheapest 30 MP", s.ss.craft)
		}
	})
	t.Run("a book of 22 recipes lists the first 20", func(t *testing.T) {
		s := newSessionRig(t, nil, adena(1000))
		s.rig.s.kind = Manufacture
		dp := workshopData(nil)
		var book []botwire.WorkshopRecipe
		for i := range int32(22) {
			id := 8000 + i
			dp.Recipes[id] = dataRecipe(id, 7000+i)
			dp.Prices[7000+i] = 1000 + i
			book = append(book, botwire.WorkshopRecipe{RecipeID: id, Index: i})
		}
		s.cfg.Travel = botclient.NewTravelMap(dp, botclient.SupplyConfig{})
		s.gear = nil
		s.rig.s.setStep(askManage)
		s.ss.WorkshopManageList(botclient.RecipeShopManageList{OwnerID: selfID, Dwarven: true, Book: book}, t0)
		rows := s.ss.workshopRows()
		if len(rows) != workshopMaxRows || rows[0].RecipeID != 8021 || rows[len(rows)-1].RecipeID != 8002 {
			t.Errorf("%d rows from %d to %d, want 20 by value, the dearest product first", len(rows), rows[0].RecipeID, rows[len(rows)-1].RecipeID)
		}
	})
	t.Run("the claimed hand-over, the demand and the targets come first", func(t *testing.T) {
		s := newSessionRig(t, nil, adena(1000))
		s.rig.s.kind = Manufacture
		dp := workshopData(nil)
		cheap := int32(7001)
		dp.Recipes[cheap] = dataRecipe(cheap, 7101)
		dp.Prices[7101] = 10
		s.cfg.Travel = botclient.NewTravelMap(dp, botclient.SupplyConfig{})
		s.gear = map[int32]int64{} // no learned target
		s.claim(selfID, cheap)
		s.demand(swordT, helmRcp)
		s.rig.s.setStep(askManage)
		s.ss.WorkshopManageList(botclient.RecipeShopManageList{OwnerID: selfID, Dwarven: true, Book: []botwire.WorkshopRecipe{{RecipeID: swordRcp}, {RecipeID: helmRcp}, {RecipeID: cheap}}}, t0)
		got := s.ss.workshopRows()
		var ids []int32
		for _, r := range got {
			ids = append(ids, r.RecipeID)
		}
		// The cheap recipe is the claimed hand-over's, the helm the demand's recipe, the sword the rest.
		if want := []int32{cheap, helmRcp, swordRcp}; !reflect.DeepEqual(ids, want) {
			t.Errorf("recipes %v, want %v", ids, want)
		}
	})
	t.Run("a hand-over of another crafter is no claim", func(t *testing.T) {
		s := newMfRig(t)
		s.gear = map[int32]int64{}
		s.claim(selfID+1, helmRcp)
		s.ss.board = s.board
		if got := s.ss.workshopRows(); len(got) == 0 || got[0].RecipeID != swordRcp {
			t.Errorf("rows %+v, want the sword first by value", got)
		}
	})
}

// dataRecipe is a recipe of one ore making product.
func dataRecipe(id, product int32) datapack.Recipe {
	return datapack.Recipe{
		ID: id, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 10,
		Materials: []datapack.Ingredient{{ItemID: oreT, Count: 1}}, Product: datapack.Ingredient{ItemID: product, Count: 1},
	}
}

// TestManufactureManage: the workshop's opening asks for the dwarven page with Create Item and a
// dwarven recipe, else the common page.
func TestManufactureManage(t *testing.T) {
	dwarven := string(botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture))
	common := string(botwire.EncodeRequestActionUse(botwire.ActionCommonManufacture))
	for _, c := range []struct {
		name  string
		setup func(s *srig)
		want  string
	}{
		{"Create Item and a dwarven recipe", func(*srig) {}, dwarven},
		{"no Create Item", func(s *srig) { s.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem} }, common},
		{"no dwarven recipe", func(s *srig) { s.w.Recipes.Dwarven = nil; s.w.Recipes.Common = []int32{swordRcp} }, common},
	} {
		s := newSessionRig(t, nil)
		c.setup(s)
		if got := string(s.ss.manufactureManage()); got != c.want {
			t.Errorf("%s: manage %x, want %x", c.name, got, c.want)
		}
		if got := string(s.ss.Packets(Manufacture, false).Manage()); got != c.want {
			t.Errorf("%s: the kind's manage %x, want %x", c.name, got, c.want)
		}
	}
}

// TestManufactureWork: any recipe in the book.
func TestManufactureWork(t *testing.T) {
	s := newSessionRig(t, nil)
	if !s.ss.ManufactureWork() {
		t.Error("a book of recipes has no manufacture work")
	}
	s.w.Recipes = botclient.RecipeBook{}
	if s.ss.ManufactureWork() {
		t.Error("an empty book has manufacture work")
	}
}

// openMf opens the workshop at 2 s: the manage request, the title, the list, the server showing it.
func (s *srig) openMf(t *testing.T) {
	t.Helper()
	s.stoodAt = at(-time.Hour)
	s.pick(Manufacture)
	a, ok := s.decide(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActStoreManage || string(a.Payload()) != string(botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)) {
		t.Fatalf("the opening wrote %v %v %x, want the dwarven manufacture request", a.Kind(), ok, a.Payload())
	}
	s.ss.WorkshopManageList(mfManage, at(2*time.Second))
	for i, want := range [][]byte{botwire.EncodeRequestRecipeShopMessageSet("Workshop"), botwire.EncodeRequestRecipeShopListSet(mfRows)} {
		a, ok := s.decide(at(time.Duration(3+i) * time.Second))
		if !ok || string(a.Payload()) != string(want) {
			t.Fatalf("frame %d: %v %v %x, want %x", i, a.Kind(), ok, a.Payload(), want)
		}
	}
	s.w.Self.StoreType = typeManufacture
	if _, ok := s.decide(at(6 * time.Second)); !ok || s.rig.s.step != open {
		t.Fatalf("step %d, want the workshop open", s.rig.s.step)
	}
}

// TestManufactureSession walks a workshop: the pick opens it on the workshop place with the dwarven
// request, it lists the recipes the server named, shows them on the board with its craft level and
// max MP, counts its orders, and on closing counts the adena it was paid as fees.
func TestManufactureSession(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000))
	s.openMf(t)
	if s.rig.s.kind != Manufacture || !s.rig.s.claimed || !s.rig.s.deadline.Equal(at(2*time.Second+10*time.Minute)) {
		t.Fatalf("open workshop kind %d claimed %v deadline %v", s.rig.s.kind, s.rig.s.claimed, s.rig.s.deadline)
	}
	v, _ := s.cfg.Stores.Snapshot(0, at(6*time.Second))
	if len(v.Listings()) != 1 {
		t.Fatalf("board listings %d, want the workshop's", len(v.Listings()))
	}
	l := v.Listings()[0]
	if l.Kind() != botclient.StoreKindManufacture || len(l.Craft()) != 2 || l.CreateItem() != 1 || l.MaxMP() != 300 {
		t.Errorf("listing kind %d crafts %d createItem %d maxMP %d, want a workshop with two recipes, level 1, 300 MP", l.Kind(), len(l.Craft()), l.CreateItem(), l.MaxMP())
	}
	// Two orders and the adena of the fees.
	made := botclient.SystemMessage{ID: botclient.MsgS2CreatedForS1ForS3Adena}
	s.ss.WorkshopOrder(made, at(time.Minute))
	s.ss.WorkshopOrder(botclient.SystemMessage{ID: botclient.MsgCreationOfS2ForS1AtS3AdenaFail}, at(2*time.Minute))
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(2200)}}, t0)
	s.w.Self.StoreType = 0
	s.decide(at(3 * time.Minute))
	if s.rig.s.Orders() != 2 || s.rig.s.Fees() != 1200 {
		t.Errorf("orders %d fees %d, want 2 and 1200", s.rig.s.Orders(), s.rig.s.Fees())
	}
	if s.rig.s.Active() || s.rig.s.kind != Sell || s.ss.craft.book != nil || s.ss.craft.rows != nil {
		t.Errorf("after the session: active %v kind %d craft %+v, want it cleared", s.rig.s.Active(), s.rig.s.kind, s.ss.craft)
	}
	if s.rig.s.Orders() != 2 || s.rig.s.Fees() != 1200 {
		t.Error("the totals of the life did not outlive the session")
	}
}

// TestWorkshopOrder: a crafter's message of an order made or failed counts one and starts the idle
// clock; any other message, a workshop not listed yet or another kind counts none.
func TestWorkshopOrder(t *testing.T) {
	for _, id := range []int32{botclient.MsgS2CreatedForS1ForS3Adena, botclient.MsgS2S3SCreatedForS1ForS4Adena, botclient.MsgCreationOfS2ForS1AtS3AdenaFail} {
		s := newSessionRig(t, nil, adena(1000))
		s.openMf(t)
		s.ss.WorkshopOrder(botclient.SystemMessage{ID: id}, at(time.Minute))
		if s.rig.s.Orders() != 1 || !s.ss.craft.lastOrder.Equal(at(time.Minute)) {
			t.Errorf("message %d: orders %d lastOrder %v, want one order now", id, s.rig.s.Orders(), s.ss.craft.lastOrder)
		}
	}
	s := newSessionRig(t, nil, adena(1000))
	s.openMf(t)
	s.ss.WorkshopOrder(botclient.SystemMessage{ID: 1}, at(time.Minute))
	if s.rig.s.Orders() != 0 {
		t.Error("an unrelated message counts an order")
	}
	s.rig.s.kind = Buy
	s.ss.WorkshopOrder(botclient.SystemMessage{ID: botclient.MsgS2CreatedForS1ForS3Adena}, at(time.Minute))
	s.rig.s.kind, s.rig.s.step = Manufacture, askManage
	s.ss.WorkshopOrder(botclient.SystemMessage{ID: botclient.MsgS2CreatedForS1ForS3Adena}, at(time.Minute))
	if s.rig.s.Orders() != 0 {
		t.Error("an order is counted of another kind or of a workshop not listed")
	}
	s.rig.s.step = listed
	s.ss.WorkshopOrder(botclient.SystemMessage{ID: botclient.MsgS2CreatedForS1ForS3Adena}, at(time.Minute))
	if s.rig.s.Orders() != 1 {
		t.Error("an order of a listed workshop is not counted")
	}
}

// TestWorkshopIdle: the open workshop idles with MP under its cheapest recipe, no order for MPIdle;
// an order, enough MP, a workshop not open, no MPIdle or another kind never.
func TestWorkshopIdle(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000))
	s.openMf(t) // the list went out at 4 s; the cheapest recipe costs 30 MP
	idle := 5 * time.Minute
	s.w.Self.MP = 20
	for _, c := range []struct {
		name  string
		setup func()
		now   time.Time
		want  bool
	}{
		{"idle for MPIdle with low MP", func() {}, at(4*time.Second + idle), true},
		{"not idle yet", func() {}, at(4*time.Second + idle - time.Second), false},
		{"MP covers the cheapest recipe", func() { s.w.Self.MP = 30 }, at(time.Hour), false},
		{"an order restarts the clock", func() { s.w.Self.MP = 20; s.ss.craft.lastOrder = at(10 * time.Minute) }, at(10*time.Minute + idle - time.Second), false},
		{"no MPIdle", func() { s.cfg.Persona.Workshop.MPIdle = 0 }, at(time.Hour), false},
		{"not open", func() { s.cfg.Persona.Workshop.MPIdle = idle; s.rig.s.setStep(listed) }, at(time.Hour), false},
		{"another kind", func() { s.rig.s.setStep(open); s.rig.s.kind = Buy }, at(time.Hour), false},
	} {
		c.setup()
		if got := s.ss.Idle(c.now); got != c.want {
			t.Errorf("%s: Idle = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestWorkshopIdleEndsTheSession: the store's rule quits a workshop the hook says idles.
func TestWorkshopIdleEndsTheSession(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000))
	s.openMf(t)
	s.w.Self.MP = 20
	a, ok := s.decide(at(4*time.Second + 5*time.Minute))
	if !ok || a.Kind() != botclient.ActStoreQuit || string(a.Payload()) != string(botwire.EncodeRequestRecipeShopManageQuit()) {
		t.Fatalf("idle workshop wrote %v %v %x, want the workshop's quit", a.Kind(), ok, a.Payload())
	}
}

// TestDeadlineCutToTheTownSpell: the deadline of the workshop's kinds is cut to the end of the town
// spell; the loot sell store's never is.
func TestDeadlineCutToTheTownSpell(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000), skinLoot)
	s.until = at(3 * time.Minute)
	s.stoodAt = at(-time.Hour)
	s.pick(Manufacture)
	s.decide(at(time.Second))
	if !s.rig.s.deadline.Equal(at(3 * time.Minute)) {
		t.Errorf("deadline %v, want the town spell's end", s.rig.s.deadline)
	}
	if got := s.ss.Deadline(at(time.Minute)); !got.Equal(at(time.Minute)) {
		t.Errorf("Deadline = %v, want a nearer one kept", got)
	}
	s.ss.r.TownDeadline = nil
	if got := s.ss.Deadline(at(time.Hour)); !got.Equal(at(time.Hour)) {
		t.Errorf("Deadline with no reading = %v, want the caller's", got)
	}
}
