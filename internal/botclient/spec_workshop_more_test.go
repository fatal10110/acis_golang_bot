package botclient_test

// The workshop's stock and board specs (docs/crafter-market.md section 1, steps
// 1 and 2, and 7.5; package workshop): what the town spell's stock request
// takes from the private warehouse and leaves in it, and what the workshop
// keeps on the market board. The keeper's visit is the warehouse rule's
// frames, the request raw.

import (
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
		if p, err := botwire.DecodeClientPacket(f.Frame); err != nil || p != (botwire.ClientAction{ObjectID: withdrawKeeper, Origin: p.(botwire.ClientAction).Origin}) {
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
	s := workshopEnter(t, workshopConfig(&at), workshopBook(), append([]botclient.Item{adena(10000)}, carried...), botclient.NPCInfo{ObjectID: workshopKeeperObj, NPCID: botclient.KeeperNPC, Pos: at})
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
// keep, and not the scrolls nor the products it keeps. With nothing to move it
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
// back to its spot (the spot rule's leg) and hunts again.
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
