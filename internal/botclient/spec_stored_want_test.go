package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the stored materials a workshop asks for (#1596, docs/new-brain/warehouse.md
// "Wanted materials"), on the new brain: the present brain neither leaves one carried nor takes
// one back out.
func init() {
	registerSpecs(TestSpecStoredWantLookTakesBack, TestSpecStoredWantProjectDeposit, TestSpecStoredWantDepositVisit)
}

// storedHideObj is the stack of hides in the private warehouse.
const storedHideObj int32 = 990

// storedHides are n hides stored.
func storedHides(n int32) botclient.WarehouseItem {
	return botclient.WarehouseItem{ObjectID: storedHideObj, TemplateID: saleHide, Count: n}
}

// withdrawals are the warehouse withdrawals among the frames of the next d.
func (s *spec) withdrawals(d time.Duration) []botclient.Sent {
	s.t.Helper()
	sent, err := s.d.PlayUntil(s.now.Add(d))
	if err != nil {
		s.t.Fatalf("play: %v", err)
	}
	s.now = s.now.Add(d)
	var out []botclient.Sent
	for _, f := range append(s.sent, sent...) {
		if len(f.Frame) > 0 && f.Frame[0] == byte(opcode.GameClientSendWarehouseWithdraw) {
			out = append(out, f)
		}
	}
	s.sent = nil
	return out
}

// storedLook is a bot in a board town where the scripted buyer's workshop wants units hides,
// none for 0, that carries adena alone (a valuable would start the round after the look) and
// has just read its private warehouse on the session's look: 40 hides.
func storedLook(t *testing.T, units int32) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	cfg, _ := valuablesConfig(t)
	market := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	botclient.BoardPublish(t, market, botclient.Point{}, botclient.ProjectBoardWorkshop(saleBuyer, 1), specStart)
	if units > 0 {
		botclient.BoardWant(market, saleBuyer, saleHide, units, int64(countPrice), specStart)
	}
	cfg.Market, cfg.Stores = market, market
	botclient.SetStackable(cfg.Travel, saleHide)
	l := newLogged(t, cfg)
	l.skipsUndecoded = true
	l.enter(me(0, 20, 0), botclient.ItemList{Items: []botclient.Item{stack(100, adenaItem, 100000)}}, botclient.NPCInfo{ObjectID: valuablesKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}})
	(&valuablesSpec{spec: l.spec}).looks(storedHides(40))
	return l, market
}

// Features: market, warehouse, valuables, trade.
//
// The session's look reads a private warehouse that holds hides a workshop of the town wants six
// of: the same open withdraws six, the hunt takes them for no find, and the customer sale of them
// is posted, with no supply trip before it. With no want the look withdraws nothing.
func TestSpecStoredWantLookTakesBack(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain takes no stored material back out")
	}
	t.Run("a wanted material", func(t *testing.T) {
		l, market := storedLook(t, 6)
		got := l.withdrawals(5 * time.Second)
		rows := []botwire.WarehouseRow{{Object: storedHideObj, Count: 6}}
		if len(got) != 1 {
			t.Fatalf("%d withdrawals, want one", len(got))
		}
		withdrawWant2(t, got[0], "valuables", rows)
		l.feed(itemGained(saleHeld, saleHide, 6))
		l.framesFor(30 * time.Second)
		if rec := l.record("demand: stored material taken for a buyer"); rec["item"] != float64(saleHide) || rec["count"] != float64(6) {
			t.Fatalf("taken record %v, want six hides", rec)
		}
		if n := len(l.recordsOf("hunt: demand found")); n != 0 {
			t.Fatalf("%d finds of a withdrawn material, want none", n)
		}
		if rec := l.record("demand: item sale posted"); rec["item"] != float64(saleHide) || rec["count"] != float64(6) {
			t.Fatalf("post %v, want the six hides", rec)
		}
		if st := market.HandoverStates(l.now); len(st) != 1 || st[0] != "posted" {
			t.Fatalf("board hand-overs %v, want one posted sale", st)
		}
	})
	t.Run("no want", func(t *testing.T) {
		l, _ := storedLook(t, 0)
		if got := l.withdrawals(30 * time.Second); len(got) != 0 {
			t.Fatalf("withdrawals %x with no want", got[0].Frame)
		}
	})
}

// withdrawWant2 is withdrawWant for a request written by rule.
func withdrawWant2(t *testing.T, f botclient.Sent, rule string, rows []botwire.WarehouseRow) {
	t.Helper()
	if f.Rule != rule {
		t.Fatalf("withdrawal by rule %q, want %q", f.Rule, rule)
	}
	f.Rule = "warehouse"
	withdrawWant(t, f, rows...)
}

// storedProject is projectTrip with the parts and the scroll carried, over a board where a
// workshop wants of item: edit runs on the board, which the spec returns.
func storedProject(t *testing.T, wants int32, w withdrawSetup) (*spec, *botclient.StoreRegistry) {
	t.Helper()
	var market *botclient.StoreRegistry
	w.carried = []botclient.Item{projectCarriedScroll, projectCarriedParts}
	w.edit = func(cfg *botclient.BrainConfig) {
		botclient.SetStackable(cfg.Travel, botclient.ProjectPart)
		botclient.SetStackable(cfg.Travel, saleHide)
		market = cfg.Market
		if wants != 0 {
			botclient.BoardWant(market, chainCrafter, wants, 5, int64(countPrice)*1000, specStart)
		}
	}
	return projectTrip(t, w, nil), market
}

// Features: market, warehouse, project, supplytrip.
//
// The project's visit deposits its scroll and leaves carried the parts a workshop asks for, which
// the present brain stores with it.
func TestSpecStoredWantProjectDeposit(t *testing.T) {
	s, _ := storedProject(t, botclient.ProjectPart, withdrawSetup{})
	rows := []botwire.WarehouseRow{{Object: projectScrollObj, Count: 1}}
	if !onNewBrain(t) {
		rows = append(rows, botwire.WarehouseRow{Object: 410, Count: 4})
	}
	depositWant(t, s.deposits([]botclient.WarehouseItem{
		{ObjectID: projectScrollObj, TemplateID: botclient.ProjectScroll, Count: 1},
		{ObjectID: 410, TemplateID: botclient.ProjectPart, Count: 4},
	}), rows...)
}

// Features: market, warehouse, project, supplytrip, valuables.
//
// Hides stored before a workshop asked for them come out on the project's next visit, ahead of
// its deposit and on the same keeper: the withdrawal list first, then the deposit.
func TestSpecStoredWantDepositVisit(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain takes no stored material back out")
	}
	s, market := storedProject(t, 0, withdrawSetup{stored: []botclient.WarehouseItem{storedHides(40)}})
	// The want comes after the session's look: the visit's plan is not made yet.
	botclient.BoardWant(market, chainCrafter, saleHide, 3, int64(countPrice), s.now)
	s.keeperPage()
	s.wantPrivateLink("WithdrawP")
	s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: []botclient.WarehouseItem{storedHides(40)}})
	withdrawWant(t, s.withdrawFrame(time.Minute), botwire.WarehouseRow{Object: storedHideObj, Count: 3})
	s.feed(itemGained(saleHeld, saleHide, 3))
	depositWant(t, s.deposits([]botclient.WarehouseItem{
		{ObjectID: projectScrollObj, TemplateID: botclient.ProjectScroll, Count: 1},
		{ObjectID: 410, TemplateID: botclient.ProjectPart, Count: 4},
		{ObjectID: saleHeld, TemplateID: saleHide, Count: 3},
	}), botwire.WarehouseRow{Object: projectScrollObj, Count: 1}, botwire.WarehouseRow{Object: 410, Count: 4})
}
