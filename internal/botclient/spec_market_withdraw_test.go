package botclient_test

// The customer chain's withdrawal from the private warehouse (docs/crafter-
// market.md section 7.3, #818), seen from outside: a bot that farms a spot, has
// looked at its private warehouse and has the workshop of the market board
// that lists the chain's recipes, comes home on a supply trip, goes to the
// warehouse keeper and withdraws the stored materials of the chain's next
// steps. The withdrawal and the keeper's pages are frames of the warehouse
// rule, the request (SendWareHouseWithDrawList) raw.

import (
	"bytes"
	"cmp"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	// withdrawKeeper is the warehouse keeper (valuablesKeeper), spawned 300 east
	// of the origin and in sight at the town.
	withdrawKeeper = valuablesKeeper
	// withdrawSpot is the x of the spot the bot farms, the town's gatekeeper
	// being at 400 (MarketChainTownTravel).
	withdrawSpot int32 = 1500
	// withdrawPotion is the object of the potion stack the trip's cause is.
	withdrawPotion int32 = 700
)

// The stacks of the chain's materials in the private warehouse, by object id,
// and the withdrawal rows of the whole.
var (
	withdrawStoredX = botclient.WarehouseItem{ObjectID: 900, TemplateID: botclient.ChainX, Count: 2}
	withdrawStoredY = botclient.WarehouseItem{ObjectID: 901, TemplateID: botclient.ChainY, Count: 1}
	withdrawStoredZ = botclient.WarehouseItem{ObjectID: 902, TemplateID: botclient.ChainZ, Count: 1}
	withdrawStored  = []botclient.WarehouseItem{withdrawStoredX, withdrawStoredY, withdrawStoredZ}
	withdrawRowX    = botwire.WarehouseRow{Object: 900, Count: 2}
	withdrawRowY    = botwire.WarehouseRow{Object: 901, Count: 1}
	withdrawRowZ    = botwire.WarehouseRow{Object: 902, Count: 1}
)

// withdrawFrame plays s on to the next frame the warehouse rule wrote and
// returns it raw; the pacer's frames and those of other rules are passed over,
// but the market's: the workshop visit waits for the withdrawal.
func (s *spec) withdrawFrame(within time.Duration) botclient.Sent {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if f.Rule == "market" {
				s.t.Fatalf("the market wrote %x before the withdrawal was over", f.Frame)
			}
			if f.Rule == "warehouse" {
				return f
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no frame of the warehouse rule within %s", within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// withdrawClick fails the spec unless the warehouse rule's next frame is a
// click on the keeper.
func (s *spec) withdrawClick() {
	s.t.Helper()
	f := s.withdrawFrame(time.Minute)
	p, err := botwire.DecodeClientPacket(f.Frame)
	if a, ok := p.(botwire.ClientAction); err != nil || !ok || a.ObjectID != withdrawKeeper {
		s.t.Fatalf("warehouse frame %x (%#v, %v), want a click on the keeper", f.Frame, p, err)
	}
}

// withdrawsFrom plays the visit to the keeper up to its withdrawal request:
// the two clicks, the keeper's page, the private link, and the list, which
// holds stored.
func (s *spec) withdrawsFrom(stored ...botclient.WarehouseItem) botclient.Sent {
	s.t.Helper()
	s.withdrawClick()
	s.feed(botclient.MyTargetSelected{ObjectID: withdrawKeeper})
	s.withdrawClick()
	s.feed(botclient.KeeperPage(withdrawKeeper))
	f := s.withdrawFrame(time.Minute)
	if p, err := botwire.DecodeClientPacket(f.Frame); err != nil || p != botwire.ClientPacket(valuablesBypass("WithdrawP")) {
		s.t.Fatalf("warehouse frame %x (%#v, %v), want the private withdrawal link", f.Frame, p, err)
	}
	s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored})
	return s.withdrawFrame(time.Minute)
}

// withdrawWant fails the spec unless the request frame f is the withdrawal of
// rows, written by the warehouse rule.
func withdrawWant(t *testing.T, f botclient.Sent, rows ...botwire.WarehouseRow) {
	t.Helper()
	want := botwire.EncodeWarehouseRequest(byte(opcode.GameClientSendWarehouseWithdraw), rows)
	if f.Rule != "warehouse" || !bytes.Equal(f.Frame, want) {
		t.Fatalf("request = rule %q %x, want the withdrawal %x", f.Rule, f.Frame, want)
	}
}

// withdrawSetup is what a withdrawBot differs in: the private warehouse's
// stored stacks and what the bot carries besides its gear, its adena (300000
// when 0), no look at the warehouse (noLook), and edits of the configuration
// and of the character it enters as.
type withdrawSetup struct {
	stored  []botclient.WarehouseItem
	carried []botclient.Item
	money   int32
	noLook  bool
	edit    func(*botclient.BrainConfig)
	self    func(*botclient.UserInfo)
}

// withdrawBot is a level 15 mystic farming the spot, a supply trip from the
// town: it carries the chain's worn gear, adena for the fees, carried and a
// stack of potions. Its first minutes are the history that a withdrawal rests
// on: it looks at its private warehouse, which holds stored, unless noLook (the
// valuables policy is what makes a look), reads the list of the store of the
// Salamander Mail in its sight, and sees the store close, so that the mail
// has no offer and its price is held; the board lists a workshop for the
// chain. Its potions then run out, and it walks home: the spec returns where
// it is in town, the trip over (townArrival).
func withdrawBot(t *testing.T, w withdrawSetup) *spec {
	t.Helper()
	cfg := chainConfig(t)
	cfg.Persona.Supply = botclient.DefaultPersona().Supply
	cfg.Persona.Potions = []int32{botclient.LesserPotion}
	cfg.Persona.Warehouse.Reach = 8000
	cfg.Persona.Newbie.MaxLevel = 0
	if !w.noLook {
		cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
	}
	cfg.Travel = botclient.MarketChainTownTravel()
	cfg.Spots = botclient.MarketChainSpots()
	cfg.Nav = flatNav(t, botclient.Point{}, botclient.Point{X: 300}, botclient.Point{X: 400}, botclient.Point{X: withdrawSpot}, botclient.Point{X: 2500})
	cfg.Market = boardRegistry(t, botclient.BoardWorkshop(chainCrafter, botclient.ChainLow, botclient.ChainMid, botclient.ChainTop))
	cfg.Stores = cfg.Market
	if w.edit != nil {
		w.edit(&cfg)
	}
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	self := me(botclient.ClassHumanMystic, 15, 0)
	self.Pos = botclient.Point{X: withdrawSpot}
	if w.self != nil {
		w.self(&self)
	}
	money := cmp.Or(w.money, 300000)
	items := append(botclient.MarketWornGear(), adena(money), botclient.Item{ObjectID: withdrawPotion, TemplateID: botclient.LesserPotion, Count: 20})
	s.enter(self,
		botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.ExpertiseSkill, Level: 1, Passive: true}}},
		marketItems(append(items, w.carried...)...),
		marketStore(chainSeller, withdrawSpot+80),
		botclient.NPCInfo{ObjectID: withdrawKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}})
	if !w.noLook {
		s.withdrawLook(w.stored)
	}
	s.marketClicks(chainSeller)
	s.feed(chainMailList(chainSeller, chainMailPrice))
	closed := marketStore(chainSeller, withdrawSpot+80)
	closed.StoreType = 0
	s.feed(closed)
	s.played(time.Minute) // at the spot
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: withdrawPotion, TemplateID: botclient.LesserPotion}}}})
	for range 10 {
		mv, ok := s.supplyFrame(time.Minute).(botwire.ClientMoveBackwardToLocation)
		if !ok {
			t.Fatal("the supply trip wrote a frame that is no leg of the walk home")
		}
		s.feed(placed(botclient.Point(mv.To)))
		if mv.To.X < 700 {
			return s
		}
	}
	t.Fatal("the walk home never came to the town")
	return nil
}

// supplyFrame plays s on to the next frame of the supply rule.
func (s *spec) supplyFrame(within time.Duration) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if rule, p := s.next(deadline.Sub(s.now)); rule == "supply" {
			return p
		}
	}
}

// withdrawLook plays the session's look at the private warehouse, which holds
// stored.
func (s *spec) withdrawLook(stored []botclient.WarehouseItem) {
	s.t.Helper()
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: withdrawKeeper})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.KeeperPage(withdrawKeeper))
	s.want(time.Minute, "valuables", valuablesBypass("WithdrawP"))
	s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored})
}

// Features: market, warehouse, supplytrip, valuables.
//
// A customer whose chain's materials are stored in its private warehouse
// withdraws, at the keeper once it is home from a supply trip, the stored
// materials of the chain's next steps, bottom-up, a stack's count split where
// the steps need less so that a surplus stays stored, what it carries of a
// step's materials first, and the top step cut where its material is not
// stored.
func TestSpecMarketChainWithdraw(t *testing.T) {
	// The adena past the reserve, 1150, pays the fees of the first two steps, 100
	// each, but not the top one's, 1000.
	fee := func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.KeepAdena = 300000 - 1150 }
	// The materials weigh so that the top step's put the bot in the
	// half-speed band: X 100 each, Y 300, Z 200 of a limit of 1000.
	band := func(cfg *botclient.BrainConfig) {
		botclient.SetWeights(cfg.Travel, map[int32]int32{botclient.ChainX: 100, botclient.ChainY: 300, botclient.ChainZ: 200})
	}
	limit := func(self *botclient.UserInfo) { self.MaxLoad = 1000 }
	tests := []struct {
		name string
		with withdrawSetup
		want []botwire.WarehouseRow
	}{
		{name: "every step stored", with: withdrawSetup{stored: withdrawStored}, want: []botwire.WarehouseRow{withdrawRowX, withdrawRowY, withdrawRowZ}},
		{
			name: "a surplus stays stored", want: []botwire.WarehouseRow{withdrawRowX, withdrawRowY, withdrawRowZ},
			with: withdrawSetup{stored: []botclient.WarehouseItem{{ObjectID: 900, TemplateID: botclient.ChainX, Count: 10}, withdrawStoredY, withdrawStoredZ}},
		},
		{
			name: "carried stock used first", want: []botwire.WarehouseRow{withdrawRowY, withdrawRowZ},
			with: withdrawSetup{stored: withdrawStored, carried: []botclient.Item{chainCarriedX}},
		},
		{
			name: "the top step lacks its material", want: []botwire.WarehouseRow{withdrawRowX, withdrawRowY},
			with: withdrawSetup{stored: []botclient.WarehouseItem{withdrawStoredX, withdrawStoredY}},
		},
		{
			name: "a step short stops the run", want: []botwire.WarehouseRow{withdrawRowX},
			with: withdrawSetup{stored: []botclient.WarehouseItem{withdrawStoredX, withdrawStoredZ}},
		},
		{
			name: "the top step's fee is past the reserve", want: []botwire.WarehouseRow{withdrawRowX, withdrawRowY},
			with: withdrawSetup{stored: withdrawStored, edit: fee},
		},
		{
			name: "the half-speed band stops the top step", want: []botwire.WarehouseRow{withdrawRowX, withdrawRowY},
			with: withdrawSetup{stored: withdrawStored, edit: band, self: limit},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := withdrawBot(t, tc.with)
			withdrawWant(t, s.withdrawsFrom(tc.with.stored...), tc.want...)
		})
	}
}

// Features: market, warehouse, supplytrip.
//
// A customer home from a supply trip, with no withdrawal to make, writes
// nothing at the keeper: the private warehouse was never looked at (it is
// unknown).
func TestSpecMarketChainWithdrawNone(t *testing.T) {
	s := withdrawBot(t, withdrawSetup{noLook: true})
	if n := s.rulesFor(2 * time.Minute)["warehouse"]; n != 0 {
		t.Fatalf("the warehouse rule wrote %d frames, want none", n)
	}
}

// Features: market, warehouse, supplytrip, valuables.
//
// A customer home from a supply trip, with no withdrawal to make, writes
// nothing at the keeper: what it carries covers every step of the chain. The
// session's look at the private warehouse that sets it up is the valuables'.
func TestSpecMarketChainWithdrawNoneCarried(t *testing.T) {
	s := withdrawBot(t, withdrawSetup{stored: withdrawStored, carried: []botclient.Item{chainCarriedX, chainCarriedY, chainCarriedZ}})
	if n := s.rulesFor(2 * time.Minute)["warehouse"]; n != 0 {
		t.Fatalf("the warehouse rule wrote %d frames, want none", n)
	}
}

// Features: market, warehouse, supplytrip, valuables.
//
// A customer whose first step's material is stored withdraws it, the market
// writing nothing meanwhile, and once it is carried walks to the workshop the
// board lists, clicks the crafter twice and orders the step the withdrawal made
// orderable.
func TestSpecMarketChainWithdrawThenOrder(t *testing.T) {
	s := withdrawBot(t, withdrawSetup{stored: []botclient.WarehouseItem{withdrawStoredX}, carried: []botclient.Item{chainCarriedY, chainCarriedZ}})
	withdrawWant(t, s.withdrawsFrom(withdrawStoredX), withdrawRowX)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: chainCarriedX}}})
	s.marketWalk(2*time.Minute, boardPlace)
	s.feed(placed(botclient.Point{X: boardPlace - 80}), chainWorkshop(boardPlace), chainWindow(300))
	s.marketClicks(chainCrafter)
	s.feed(chainWindow(300))
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
}
