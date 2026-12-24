package botclient_test

// The workshop's stock and board specs (docs/crafter-market.md section 1, steps
// 1 and 2, and 7.5; package workshop): what the town spell's stock request
// takes from the private warehouse and leaves in it, and what the workshop
// keeps on the market board. The keeper's visit is the warehouse rule's
// frames, the request raw.

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// keeperVisit plays the warehouse rule's visit to the keeper, its first click
// within the bound (the errand opens its visits a minute apart), up to the
// private link cmd.
func (s *spec) keeperVisit(within time.Duration, cmd string) {
	s.t.Helper()
	click := func(within time.Duration) {
		s.t.Helper()
		f := s.withdrawFrame(within)
		p, err := botwire.DecodeClientPacket(f.Frame)
		if a, ok := p.(botwire.ClientAction); err != nil || !ok || a.ObjectID != withdrawKeeper {
			s.t.Fatalf("warehouse frame %x (%#v, %v), want a click on the keeper", f.Frame, p, err)
		}
	}
	click(within)
	s.feed(botclient.MyTargetSelected{ObjectID: withdrawKeeper})
	click(time.Minute)
	s.feed(botclient.KeeperPage(withdrawKeeper))
	s.wantPrivateLink(cmd)
}

// workshopStocks enters the workshop of workshopConfig with carried in its bag,
// the keeper in reach, and plays its look at the private warehouse, which
// holds stored.
func workshopStocks(t *testing.T, carried []botclient.Item, stored []botclient.WarehouseItem) *spec {
	t.Helper()
	at := botclient.Point{X: 7000}
	return workshopLooks(t, workshopConfig(&at), at, carried, stored)
}

// workshopLooks is workshopStocks over cfg, whose keeper is at at, with more
// entering after the bag.
func workshopLooks(t *testing.T, cfg botclient.BrainConfig, at botclient.Point, carried []botclient.Item, stored []botclient.WarehouseItem, more ...botclient.Event) *spec {
	t.Helper()
	keeper := botclient.NPCInfo{ObjectID: workshopKeeperObj, NPCID: botclient.KeeperNPC, Pos: at}
	s := workshopEnter(t, cfg, workshopBook(), append([]botclient.Item{adena(10000)}, carried...), append([]botclient.Event{keeper}, more...)...)
	s.keeperVisit(time.Minute, "WithdrawP")
	s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored})
	return s
}

// Features: workshop, warehouse.
//
// The town spell's stock request, after its look: the workshop withdraws what
// the chains of its best covered crafts take that it does not carry, and one
// unit of each base material it carries none of, to list in its buy store; it
// deposits the carried materials past what those chains and the one unit
// keep, and not the scroll nor the stone it carries. With nothing to move it
// sends no request and crafts.
func TestSpecWorkshopStock(t *testing.T) {
	ore, gem := stack(workshopOreObj, botclient.WorkshopOre, 7), stack(workshopGemObj, botclient.WorkshopGem, 2)
	stone := stack(202, botclient.WorkshopStone, 4)
	scroll := stack(203, botclient.WorkshopShieldScroll, 1)
	tests := []struct {
		name         string
		carried      []botclient.Item
		stored       []botclient.WarehouseItem
		wantWithdraw []botwire.WarehouseRow
		wantDeposit  []botwire.WarehouseRow
	}{
		{
			name:         "the chain's materials",
			stored:       []botclient.WarehouseItem{{ObjectID: 700, TemplateID: botclient.WorkshopOre, Count: 5}},
			wantWithdraw: []botwire.WarehouseRow{{Object: 700, Count: 2}},
		},
		{
			name:         "a short chain: one unit to list",
			stored:       []botclient.WarehouseItem{{ObjectID: 700, TemplateID: botclient.WorkshopOre, Count: 1}, {ObjectID: 701, TemplateID: botclient.WorkshopGem, Count: 2}},
			wantWithdraw: []botwire.WarehouseRow{{Object: 700, Count: 1}, {Object: 701, Count: 1}},
		},
		{name: "carried past the chain's take", carried: []botclient.Item{ore}, wantDeposit: []botwire.WarehouseRow{{Object: workshopOreObj, Count: 5}}},
		{name: "a short chain's material: one unit kept", carried: []botclient.Item{gem, stone, scroll}, wantDeposit: []botwire.WarehouseRow{{Object: workshopGemObj, Count: 1}}},
		{name: "nothing to stock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := workshopStocks(t, tt.carried, tt.stored)
			if len(tt.wantWithdraw) > 0 {
				s.keeperVisit(3*time.Minute, "WithdrawP")
				s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: tt.stored})
				withdrawWant(t, s.withdrawFrame(time.Minute), tt.wantWithdraw...)
			}
			if len(tt.wantDeposit) > 0 {
				s.keeperVisit(3*time.Minute, "DepositP")
				s.feed(botclient.WarehouseDepositList{Type: 1, Items: depositItems(tt.carried)})
				depositWant(t, s.withdrawFrame(time.Minute), tt.wantDeposit...)
			}
			if len(tt.wantWithdraw)+len(tt.wantDeposit) == 0 {
				for _, f := range s.played(3 * time.Minute) {
					if f.Rule == "warehouse" {
						t.Fatalf("the warehouse rule wrote %x with nothing to stock", f.Frame)
					}
				}
			}
		})
	}
}

// Features: workshop, warehouse.
//
// The stock request withdraws the unwanted gear of the private warehouse for
// the craft step to crystallize (a piece whose crystals are worth more than it,
// within the Crystallize skill's grade), one row of the piece; with no
// Crystallize skill, or past the weight the crafter leaves room for, it takes
// none and the bot sends no request.
func TestSpecWorkshopStockGear(t *testing.T) {
	at := botclient.Point{X: 7000}
	stored := []botclient.WarehouseItem{{ObjectID: 700, TemplateID: botclient.CraftWeapon, Count: 1}}
	skills := func(level int32) botclient.SkillList {
		return botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.CreateItemSkill, Level: 1}, {ID: botclient.CraftCrystallizeSkill, Level: level}}}
	}
	loaded := me(botclient.DwarvenFighterID, 20, 0)
	loaded.MaxLoad, loaded.Load = 1000, 900
	tests := []struct {
		name string
		more []botclient.Event
		want []botwire.WarehouseRow
	}{
		{name: "the piece to crystallize", more: []botclient.Event{skills(1)}, want: []botwire.WarehouseRow{{Object: 700, Count: 1}}},
		{name: "no Crystallize skill", more: []botclient.Event{skills(0)}},
		{name: "a bag too heavy for it", more: []botclient.Event{skills(1), loaded}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := workshopConfig(&at)
			cfg.Travel = botclient.WorkshopCrystalTravel()
			botclient.AddWorkshopKeeper(cfg.Travel, at)
			s := workshopLooks(t, cfg, at, nil, stored, tt.more...)
			if tt.want == nil {
				s.quietOf("warehouse", 3*time.Minute)
				return
			}
			s.keeperVisit(3*time.Minute, "WithdrawP")
			s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored})
			withdrawWant(t, s.withdrawFrame(time.Minute), tt.want...)
		})
	}
}

// Features: workshop, market.
//
// A workshop in a board town keeps its roster entry on the market board: the
// town, its Create Item level, the recipes of its book, the scrolls it carries
// (which it buys on no sale), and beside it the craft stock it carries and
// stores, by item. With no Create Item it posts none.
func TestSpecWorkshopRoster(t *testing.T) {
	ore, scroll := stack(workshopOreObj, botclient.WorkshopOre, 3), stack(203, botclient.WorkshopShieldScroll, 1)
	stored := []botclient.WarehouseItem{
		{ObjectID: 700, TemplateID: botclient.WorkshopOre, Count: 5},
		{ObjectID: 701, TemplateID: botclient.WorkshopGem, Count: 2},
		{ObjectID: 702, TemplateID: botclient.WorkshopStone, Count: 4},
	}
	entry := botclient.RosterRead{CreateItem: 1, Book: []int32{botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp}}
	stock := map[int32]int64{botclient.WorkshopOre: 8, botclient.WorkshopGem: 2}
	// The craft stock counts a recipe's scroll among its items.
	withScroll := map[int32]int64{botclient.WorkshopOre: 8, botclient.WorkshopGem: 2, botclient.WorkshopShieldScroll: 1}
	tests := []struct {
		name         string
		carried      []botclient.Item
		noCreateItem bool
		want         *botclient.RosterRead
		stock        map[int32]int64
	}{
		{name: "the book and the stock, carried and stored", carried: []botclient.Item{ore}, want: &entry, stock: stock},
		{name: "a carried scroll is bought on no sale", carried: []botclient.Item{ore, scroll}, want: &botclient.RosterRead{CreateItem: 1, Book: entry.Book, Skip: []int32{botclient.WorkshopShieldScroll}}, stock: withScroll},
		{name: "no Create Item, no entry", carried: []botclient.Item{ore}, noCreateItem: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			at := botclient.Point{X: 7000}
			cfg := workshopConfig(&at)
			board := botclient.NewStoreRegistry([]botclient.Point{{}, {X: 100000}}, nil, 5, 150)
			cfg.Market, cfg.Stores = board, board
			keeper := botclient.NPCInfo{ObjectID: workshopKeeperObj, NPCID: botclient.KeeperNPC, Pos: at}
			burst := workshopBurst(workshopBook(), append([]botclient.Item{adena(10000)}, tt.carried...), keeper)
			if tt.noCreateItem {
				burst = slices.Delete(burst, 1, 2) // the skill list
			}
			s := newSpec(t, cfg)
			s.skipsUndecoded = true
			s.enter(burst...)
			if !tt.noCreateItem {
				s.keeperVisit(time.Minute, "WithdrawP")
				s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored})
			}
			s.framesFor(2 * time.Minute) // the stock is published once a minute
			got, ok := botclient.BoardRosterOf(board, selfID, s.now)
			switch {
			case tt.want == nil && ok:
				t.Fatalf("roster entry %+v, want none", got)
			case tt.want != nil && (!ok || !reflect.DeepEqual(got, *tt.want)):
				t.Fatalf("roster entry %+v (%v), want %+v", got, ok, *tt.want)
			}
			if st := botclient.BoardStockOf(board, selfID); !maps.Equal(st, tt.stock) {
				t.Fatalf("stock %v, want %v", st, tt.stock)
			}
		})
	}
}

// depositItems are the warehouse's deposit list of the stacks carried.
func depositItems(carried []botclient.Item) []botclient.WarehouseItem {
	var out []botclient.WarehouseItem
	for _, it := range carried {
		out = append(out, botclient.WarehouseItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count})
	}
	return out
}

// workshopHunter is the workshop of workshopConfig with a spot registry, on its
// hunting spell: a level 15 dwarf at the spot, 5000 east of the town, with
// Create Item 1, the sword's and the helm's recipes and ore for the sword.
func workshopHunter(t *testing.T, edit func(*botclient.BrainConfig)) *spec {
	t.Helper()
	return workshopHunterOf(t, edit, workshopBook())
}

// workshopHunterOf is workshopHunter with the recipe book book.
func workshopHunterOf(t *testing.T, edit func(*botclient.BrainConfig), book []botclient.Event) *spec {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Travel = botclient.WorkshopTownTravel()
	cfg.Spots = botclient.WorkshopSpots()
	cfg.Stores = botclient.NewStoreRegistry([]botclient.Point{{}, {X: 100000}}, nil, 5, 150)
	cfg.Market = cfg.Stores
	cfg.Nav = flatNav(t, botclient.Point{}, botclient.Point{X: 300}, botclient.Point{X: 400}, botclient.Point{X: botclient.WorkshopSpotX})
	if edit != nil {
		edit(&cfg)
	}
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	self := me(botclient.DwarvenFighterID, 15, 0)
	self.Pos = botclient.Point{X: botclient.WorkshopSpotX}
	burst := workshopBurst(book, []botclient.Item{adena(2000000), stack(workshopOreObj, botclient.WorkshopOre, 4)})
	burst[0] = self
	s.enter(burst...)
	return s
}

// quietOf fails the spec when the bot writes a frame of rule within d.
func (s *spec) quietOf(rule string, d time.Duration) {
	s.t.Helper()
	for _, f := range s.played(d) {
		if f.Rule == rule {
			s.t.Fatalf("rule %s wrote %x", rule, f.Frame)
		}
	}
}

// walksHome answers the legs of the supply trip's walk home as the server
// does, the bot at each leg's end, until it is within the town of
// WorkshopTownTravel; the first leg comes within first.
func (s *spec) walksHome(first time.Duration) {
	s.t.Helper()
	within := first
	for range 20 {
		mv, ok := s.supplyFrame(within).(botwire.ClientMoveBackwardToLocation)
		if !ok {
			s.t.Fatal("the supply trip wrote a frame that is no leg of the walk home")
		}
		within = time.Minute
		s.feed(placed(botclient.Point(mv.To)))
		if mv.To.X < 700 {
			return
		}
	}
	s.t.Fatal("the walk home never came to the town")
}

// Features: workshop, supplytrip, spots.
//
// A workshop with a spot registry rotates: it hunts at its spot for its
// hunting spell and writes no supply frame before it is over; the spell over,
// it goes home on a supply trip (the workshop cause) whatever its potions;
// home, its town spell crafts and holds no spot; the town spell over, it walks
// back to its spot (the spot rule's leg).
func TestSpecWorkshopRotates(t *testing.T) {
	s := workshopHunter(t, nil)
	s.quietOf("supply", workshopTown-time.Minute)
	s.walksHome(2 * time.Minute)
	s.gearFrame(workshopRule, 5*time.Minute) // the town spell's craft
	s.quietOf("spot", workshopTown-10*time.Minute)
	for {
		rule, p := s.next(15 * time.Minute)
		if mv, ok := p.(botwire.ClientMoveBackwardToLocation); ok && rule == "spot" {
			if mv.To.X <= 700 {
				t.Fatalf("the spot rule's leg ends at %v, want a walk toward the spot", mv.To)
			}
			return
		}
	}
}

// Features: workshop, supplytrip, spots, market.
//
// A workshop out hunting that a posted sale names, in the town its roster entry
// is in, cuts its hunting spell short and goes home on the workshop supply trip
// to claim it: a sale of a scroll it would register, at a price. A sale that
// names another crafter, teaches a recipe it knows or asks no price does not
// call it, and it hunts on.
func TestSpecWorkshopSaleCalls(t *testing.T) {
	sword := []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp}},
		botclient.RecipeBookItemList{MaxMP: 100},
	}
	tests := []struct {
		name    string
		recipe  int32
		crafter int32
		price   int32
		want    bool
	}{
		{name: "a recipe it would register", recipe: botclient.WorkshopHelmRcp, crafter: selfID, price: 100, want: true},
		{name: "another crafter's", recipe: botclient.WorkshopHelmRcp, crafter: selfID + 1, price: 100},
		{name: "a recipe it knows", recipe: botclient.WorkshopSwordRcp, crafter: selfID, price: 100},
		{name: "no price", recipe: botclient.WorkshopHelmRcp, crafter: selfID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var board *botclient.StoreRegistry
			s := workshopHunterOf(t, func(cfg *botclient.BrainConfig) { board = cfg.Market }, sword)
			s.framesFor(time.Minute) // its roster entry is on the board
			board.PostHandoverFor(handCustomer, tt.recipe, 0, []int32{tt.crafter}, tt.price, botclient.HandoverPostTTL, s.now)
			if !tt.want {
				s.quietOf("supply", 20*time.Minute)
				return
			}
			s.walksHome(5 * time.Minute)
		})
	}
}
