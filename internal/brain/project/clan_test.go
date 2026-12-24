package project

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// clanAsked is a clan member's visit that asked to deposit the project's stock: the clan holds the open
// project's recipe, as the rule reads it inside ProjectTo.
func clanAsked(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	r := open(t, rProd, prod, nil, items...)
	r.useClan()
	r.pj.more = true // a stock short of the chain is asked for only while steps are due
	rows := r.memberVisit(at(time.Hour))
	if len(rows.Deposit) == 0 {
		t.Fatal("the member's visit deposits nothing")
	}
	return r
}

// TestClanTo is the deposit's note: a deposit that covers the chain posts the order (M9) and ends the
// project; one short of it waits for the withdrawal by steps' next set or stays without an order.
func TestClanTo(t *testing.T) {
	order := func(r *rig) int { return len(r.cfg.CraftBoard.Orders(memberClan, at(time.Hour))) }
	whole := map[int32]int64{scProd: 1, matA: 1, matB: 1, gem: 2}
	t.Run("a deposit that covers the chain", func(t *testing.T) {
		r := clanAsked(t, chainBot()...)
		r.pj.more = false
		r.pj.ClanTo(whole)
		if r.opened() != 0 || order(r) != 1 || !r.logged("recipe project ended", "handed to the clan crafter") {
			t.Fatalf("open %d, orders %d: want the project handed to the clan with one order", r.opened(), order(r))
		}
	})
	t.Run("a deposit short of the chain with more sets due", func(t *testing.T) {
		r := clanAsked(t, chainBot()[:4]...)
		r.pj.ClanTo(map[int32]int64{scProd: 1, matA: 1, matB: 1})
		if !r.pj.due || r.opened() != rProd || order(r) != 0 {
			t.Fatalf("due %v open %d orders %d, want the next withdrawal due and no order", r.pj.due, r.opened(), order(r))
		}
		if r.pj.clanMoved[scProd] != 1 {
			t.Errorf("moved %v, want the deposit remembered", r.pj.clanMoved)
		}
	})
	t.Run("a deposit short of the chain with no more", func(t *testing.T) {
		r := clanAsked(t, chainBot()[:4]...)
		r.pj.more = false
		r.pj.ClanTo(map[int32]int64{scProd: 1, matA: 1, matB: 1})
		if r.opened() != rProd || order(r) != 0 || !r.logged("recipe project deposit short of its chain: no order", "") {
			t.Fatalf("open %d orders %d, want no order and the shortfall logged", r.opened(), order(r))
		}
	})
	t.Run("the scroll never moved", func(t *testing.T) {
		r := clanAsked(t, chainBot()...)
		r.pj.more = false
		r.pj.ClanTo(map[int32]int64{matA: 1, matB: 1, gem: 2})
		if r.opened() != rProd || order(r) != 0 || r.logged("recipe project deposit short of its chain: no order", "") {
			t.Fatal("a deposit with no scroll and no steps due is judged")
		}
	})
	t.Run("what is no keep or no gain is ignored", func(t *testing.T) {
		r := clanAsked(t, chainBot()...)
		r.pj.ClanTo(map[int32]int64{shirt: 3, matA: -1, 57: 100})
		if len(r.pj.clanMoved) != 0 {
			t.Fatalf("moved %v, want nothing noted", r.pj.clanMoved)
		}
	})
	t.Run("a deposit that carried no project's stock", func(t *testing.T) {
		r := open(t, rProd, prod, nil, chainBot()...)
		r.useClan()
		r.pj.ClanTo(whole)
		if r.opened() != rProd || len(r.pj.clanMoved) != 0 {
			t.Fatal("a deposit the visit never asked for the project ended it")
		}
	})
	t.Run("a deposit of another recipe", func(t *testing.T) {
		r := clanAsked(t, chainBot()...)
		r.book.SetOpen(botclient.Project{Recipe: rShirt, Product: shirt, Started: t0})
		r.pj.ClanTo(whole)
		if r.opened() != rShirt || len(r.pj.clanMoved) != 0 {
			t.Fatal("a deposit of another recipe was taken for the open project's")
		}
	})
	t.Run("the option off", func(t *testing.T) {
		r := clanAsked(t, chainBot()...)
		r.p.Project.Enabled = false
		r.pj.ClanTo(whole)
		if r.opened() != rProd {
			t.Fatal("the option off ended a project")
		}
	})
}
