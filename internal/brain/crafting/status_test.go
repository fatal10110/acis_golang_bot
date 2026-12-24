package crafting

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestCrafterStatus checks the crafter's part of the snapshot: the book and Create Item, the
// board's open orders and the bot's claims, the phase and the plan's chains, and the last
// cycle's end, which survives the cycle's reset, with the breaker's hold while it lasts.
func TestCrafterStatus(t *testing.T) {
	const checkEvery, returnEvery, hold = 5 * time.Minute, 30 * time.Minute, 30 * time.Minute
	end := at(10 * time.Second)
	tests := []struct {
		name  string
		setup func(t *testing.T) *rig
		at    time.Time
		want  *botclient.CrafterStatus
	}{
		{
			name: "no crafter's cycle",
			setup: func(t *testing.T) *rig {
				r := newRig(t)
				r.cfg.CraftBoard = nil
				return r
			},
			at: end,
		},
		{
			name: "idle before any cycle, an order of another crafter open",
			setup: func(t *testing.T) *rig {
				r := newRig(t)
				r.c.c.nextCheck = at(time.Hour)
				r.w.Recipes.CommonKnown = false
				id, _ := r.board.PostCommand(clanID, botclient.OrderByGM, "Gm", steel, 1)
				r.board.Claim(clanID, id, selfID+1, t0)
				return r
			},
			at:   end,
			want: &botclient.CrafterStatus{CreateItem: 1, Recipes: 1, Orders: 1, Phase: "idle", NextCheck: at(time.Hour)},
		},
		{
			name: "making its plan, its own order claimed",
			setup: func(t *testing.T) *rig {
				r := making(t)
				id, _ := r.board.PostCommand(clanID, botclient.OrderByGM, "Gm", steel, 1)
				r.board.Claim(clanID, id, selfID, t0)
				r.board.Post(clanID, "Member", steel, 2)
				return r
			},
			at:   end,
			want: &botclient.CrafterStatus{CreateItem: 1, Recipes: 1, BookKnown: true, Orders: 2, Claimed: 1, Phase: "make", Chains: 1},
		},
		{
			name: "crafted",
			setup: func(t *testing.T) *rig {
				r := making(t)
				r.c.c.crafted, r.c.c.chain = true, 1
				r.c.endCycle(end, true)
				return r
			},
			at: end,
			want: &botclient.CrafterStatus{
				CreateItem: 1, Recipes: 1, BookKnown: true, Phase: "idle", NextCheck: end.Add(checkEvery),
				Last: botclient.CraftCycleEnd{At: end, Outcome: botclient.CraftCycleCrafted},
			},
		},
		{
			name: "nothing to craft",
			setup: func(t *testing.T) *rig {
				r := newRig(t)
				r.c.endCycle(end, true)
				return r
			},
			at: end,
			want: &botclient.CrafterStatus{
				CreateItem: 1, Recipes: 1, BookKnown: true, Phase: "idle", NextCheck: end.Add(returnEvery),
				Last: botclient.CraftCycleEnd{At: end, Outcome: botclient.CraftCycleNothing},
			},
		},
		{
			name: "aborted",
			setup: func(t *testing.T) *rig {
				r := making(t)
				r.c.endCycle(end, false)
				return r
			},
			at: end,
			want: &botclient.CrafterStatus{
				CreateItem: 1, Recipes: 1, BookKnown: true, Phase: "idle", NextCheck: end.Add(checkEvery),
				Last: botclient.CraftCycleEnd{At: end, Outcome: botclient.CraftCycleAborted},
			},
		},
		{
			name: "breaker tripped: held",
			setup: func(t *testing.T) *rig {
				r := making(t)
				r.c.trip(end)
				return r
			},
			at: end.Add(hold - time.Second),
			want: &botclient.CrafterStatus{
				CreateItem: 1, Recipes: 1, BookKnown: true, Phase: "idle", NextCheck: end.Add(hold),
				Last: botclient.CraftCycleEnd{At: end, Outcome: botclient.CraftCycleTripped}, BreakerUntil: end.Add(hold),
			},
		},
		{
			name: "breaker tripped: hold over",
			setup: func(t *testing.T) *rig {
				r := making(t)
				r.c.trip(end)
				return r
			},
			at: end.Add(hold),
			want: &botclient.CrafterStatus{
				CreateItem: 1, Recipes: 1, BookKnown: true, Phase: "idle", NextCheck: end.Add(hold),
				Last: botclient.CraftCycleEnd{At: end, Outcome: botclient.CraftCycleTripped},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tt.setup(t)
			if got := r.c.Status(tt.at); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("crafter status = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestCrafterStatusFresh checks that every snapshot carries its own CrafterStatus: a
// published one never changes. Every phase has the name the panel shows.
func TestCrafterStatusFresh(t *testing.T) {
	r := making(t)
	first := r.c.Status(at(time.Second))
	r.c.endCycle(at(2*time.Second), false)
	if first.Phase != "make" || first.Last.Outcome != botclient.CraftCycleNone {
		t.Fatalf("published status changed to %+v", first)
	}
	if got := r.c.Status(at(2 * time.Second)); got == first || got.Last.Outcome != botclient.CraftCycleAborted {
		t.Fatalf("next status = %+v, want a fresh one, aborted", got)
	}
	for ph, want := range map[phase]string{craftIdle: "idle", craftLook: "look", craftWithdraw: "withdraw", craftMake: "make", craftDeposit: "deposit", 9: "phase(9)"} {
		if got := ph.String(); got != want {
			t.Errorf("phase %d = %q, want %q", ph, got, want)
		}
	}
}

// TestCrafterReconnect checks that the crafter's last cycle end and its breaker's hold
// outlive the session (#233): a hold tripped in one session holds the next check of the next
// one, a board order with its materials in too, until BreakerHold ends; past a cycle that did
// not trip the next session checks at once; the status keeps the last cycle and the hold.
func TestCrafterReconnect(t *testing.T) {
	end := at(10 * time.Second)
	tests := []struct {
		name string
		// carry is what the crafter carries past its plan: a breaker trip deposits it before
		// the cycle ends.
		carry []Item
		// last ends the first session's cycle at end.
		last      func(t *testing.T, r *rig)
		reconnect bool
		// held: a breaker's hold holds the next check, else it is at once.
		held     bool
		wantLast botclient.CraftOutcome
	}{
		{"breaker tripped, same session", nil, func(_ *testing.T, r *rig) { r.c.trip(end) }, false, true, botclient.CraftCycleTripped},
		{"breaker tripped, next session", nil, func(_ *testing.T, r *rig) { r.c.trip(end) }, true, true, botclient.CraftCycleTripped},
		// The session drops while the trip's deposit is on its way: the cycle never ended,
		// and the hold still outlives the session.
		{"breaker tripped, deposit pending, next session", []Item{{ObjectID: 300, TemplateID: steel, Count: 2}}, func(t *testing.T, r *rig) {
			r.c.trip(end)
			if r.c.c.phase != craftDeposit {
				t.Fatalf("phase after the trip = %v, want the deposit", r.c.c.phase)
			}
		}, true, true, botclient.CraftCycleTripped},
		{"nothing to craft, next session", nil, func(_ *testing.T, r *rig) { r.c.endCycle(end, true) }, true, false, botclient.CraftCycleNothing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := making(t, tt.carry...)
			tt.last(t, r)
			hold, until := r.cfg.Persona.Crafter.BreakerHold, time.Time{}
			if tt.held {
				until = end.Add(hold)
			}
			if want := botclient.NewCraftEnded(botclient.CraftCycleEnd{At: end, Outcome: tt.wantLast}, until); r.cfg.Link().Crafter() != want {
				t.Fatalf("link keeps %+v, want %+v", r.cfg.Link().Crafter(), want)
			}
			// A command order is posted with its materials in, and the bot can make it.
			if _, ok := r.board.PostCommand(clanID, botclient.OrderByGM, "Gm", steel, 1); !ok {
				t.Fatal("post refused")
			}
			first := end.Add(time.Minute)
			if tt.reconnect {
				// The next session's value: the same link and board, started at first.
				r.c = New(r.c.d)
				r.c.Start(first)
			}
			st := r.c.Status(first)
			if st == nil || st.Last != (botclient.CraftCycleEnd{At: end, Outcome: tt.wantLast}) {
				t.Fatalf("status crafter = %+v, want the last cycle %v at %v", st, tt.wantLast, end)
			}
			if !st.BreakerUntil.Equal(until) {
				t.Fatalf("status breaker until %v, want %v", st.BreakerUntil, until)
			}
			if !tt.held {
				if rule, _ := r.decide(first); rule != "craft" {
					t.Fatalf("decide at %v = %q, want the check at once", first.Sub(t0), rule)
				}
				return
			}
			for _, now := range []time.Time{first, end.Add(hold - time.Second)} {
				if rule, _ := r.decide(now); rule == "craft" {
					t.Fatalf("decide at %v = craft, want the breaker's hold to %v", now.Sub(t0), end.Add(hold).Sub(t0))
				}
			}
			if rule, _ := r.decide(end.Add(hold)); rule != "craft" {
				t.Fatalf("decide at the hold's end = %q, want the check", rule)
			}
		})
	}
}

// TestCrafterStop: a brain that stops gives back the lease it holds, and its claims, so the
// clan's other crafters are not blocked; a brain with no board stops quietly.
func TestCrafterStop(t *testing.T) {
	r := newRig(t)
	id, _ := r.board.PostCommand(clanID, botclient.OrderByGM, "Gm", steel, 1)
	if !r.board.TakeLease(clanID, selfID, t0) || !r.board.Claim(clanID, id, selfID, t0) {
		t.Fatal("lease or claim not taken")
	}
	r.c.Stop()
	if r.board.HoldsLease(clanID, selfID, t0) || !r.board.TakeLease(clanID, selfID+1, t0) {
		t.Fatal("the lease outlived the brain")
	}
	r.cfg.CraftBoard = nil
	r.c.Stop()
}
