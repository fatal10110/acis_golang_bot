package market

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestChainWithdrawBand cuts the withdrawal where the stored materials would put the bot in
// the half-speed band, and leaves a next withdrawal due (more): the first step's X and the
// second's Y carry, the top step's Z does not; a first step too heavy takes nothing.
func TestChainWithdrawBand(t *testing.T) {
	tests := []struct {
		name    string
		weights map[int32]int32
		want    []int32 // the templates withdrawn
		more    bool
	}{
		{name: "light enough: every step", weights: map[int32]int32{chainX: 10, chainY: 10, chainZ: 10}, want: []int32{chainX, chainY, chainZ}},
		{name: "the band stops the top step", weights: map[int32]int32{chainX: 100, chainY: 300, chainZ: 200}, want: []int32{chainX, chainY}, more: true},
		{name: "the first step is too heavy", weights: map[int32]int32{chainX: 400}, more: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dp := datapackOf()
			for id, w := range tc.weights {
				dp.Items[id] = datapack.Item{ID: id, Weight: w}
			}
			r := newStoredRigDP(t, dp)
			r.w.Self.Load, r.w.Self.MaxLoad = 0, 1000
			rows := r.m.chainWithdraw(at(time.Hour))
			var got []int32
			for _, row := range rows {
				got = append(got, row.TemplateID)
			}
			if !slices.Equal(got, tc.want) || r.m.chain.more != tc.more {
				t.Fatalf("withdrew %v more %v, want %v and %v", got, r.m.chain.more, tc.want, tc.more)
			}
		})
	}
}

// TestEndOrders ends a workshop visit: a customer chain with a withdrawal by steps left makes
// the next withdrawal due, one with nothing left does not; a project's visit with steps
// still stored leaves its owner free at once (the cooldown 0) and does not take the
// customer chain's due, and any other keeps the owner out for the cooldown.
func TestEndOrders(t *testing.T) {
	end := at(time.Minute)
	t.Run("the chain's more makes the withdrawal due", func(t *testing.T) {
		for _, more := range []bool{true, false} {
			r := newChainRig(t)
			atWorkshop(t, r, 300)
			r.m.chain.more, r.m.chain.due = more, false
			r.m.endOrders(end)
			if r.m.chain.due != more || r.m.chain.more || r.m.Active() || !r.m.chain.nextPlan.Equal(end) {
				t.Fatalf("more %v: due %v more %v active %v next plan %v, want due %v, the chain planned again", more, r.m.chain.due, r.m.chain.more, r.m.Active(), r.m.chain.nextPlan, more)
			}
			if !r.m.cooled.Held(crafter, end) {
				t.Fatal("the owner is not cooling down")
			}
		}
	})
	t.Run("the project's visit", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			more func() bool
			free bool
		}{
			{name: "steps still stored: the owner is free", more: func() bool { return true }, free: true},
			{name: "nothing stored: the cooldown", more: func() bool { return false }},
			{name: "no answer: the cooldown"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r := newChainRig(t)
				atWorkshop(t, r, 300)
				r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainTop, shirt }
				r.m.d.Hooks.ProjectMore = tc.more
				r.m.endOrders(end)
				if free := !r.m.cooled.Held(crafter, end); free != tc.free {
					t.Fatalf("the owner is free = %v, want %v", free, tc.free)
				}
				if r.m.chain.due || r.m.chain.more {
					t.Fatalf("due %v more %v: a project's visit touched the customer chain's withdrawal", r.m.chain.due, r.m.chain.more)
				}
			})
		}
	})
	t.Run("another chain than the project's", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainLow, chainA }
		r.m.d.Hooks.ProjectMore = func() bool { return true }
		r.m.endOrders(end)
		if !r.m.cooled.Held(crafter, end) {
			t.Fatal("a chain that is not the project's left its owner free")
		}
	})
}

// TestEndProject ends the open project as completed when the order of its own recipe made
// the product, and not at the steps below it nor at a failed roll.
func TestEndProject(t *testing.T) {
	r := newChainRig(t)
	var ended []string
	r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainTop, shirt }
	r.m.d.Hooks.EndProject = func(why string) { ended = append(ended, why) }
	atWorkshop(t, r, 300)
	wantOrder(t, r, 3*time.Second, chainLow)
	r.reply(at(3200*time.Millisecond), crafted(chainLow, madeA, carriedX)...)
	wantOrder(t, r, 3700*time.Millisecond, chainMid)
	r.reply(at(4*time.Second), crafted(chainMid, madeB, madeA, carriedY)...)
	if len(ended) != 0 {
		t.Fatalf("the project ended at a step below its recipe: %v", ended)
	}
	wantOrder(t, r, 4500*time.Millisecond, chainTop)
	r.reply(at(5*time.Second), crafted(chainTop, madeMail, madeB, carriedZ)...)
	if !slices.Equal(ended, []string{"completed"}) {
		t.Fatalf("ended %v, want the project completed", ended)
	}
	if !r.m.chain.nextPlan.Equal(at(5 * time.Second)) {
		t.Fatalf("next plan %v, want the chain planned at once", r.m.chain.nextPlan)
	}
}

// TestOrderCounter counts each order's 0xda under its outcome (market_orders_total): made,
// failed, missing, no_adena, no_mp, and silent when no outcome message came; none before the
// 0xda.
func TestOrderCounter(t *testing.T) {
	tests := []struct {
		name   string
		events []botclient.Event
		want   string
	}{
		{name: "made", events: crafted(chainLow, madeA, carriedX), want: botmetrics.OrderMade},
		{name: "failed", events: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgS1FailedToCreateS2ForS3Adena}, info(chainLow, 300)}, want: botmetrics.OrderFailed},
		{name: "missing", events: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgMissingS2S1ToCreate}, info(chainLow, 300)}, want: botmetrics.OrderMissing},
		{name: "no adena", events: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgNotEnoughAdena}, info(chainLow, 300)}, want: botmetrics.OrderNoAdena},
		{name: "no MP", events: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgNotEnoughMP}, info(chainLow, 300)}, want: botmetrics.OrderNoMP},
		{name: "silent", events: []botclient.Event{info(chainLow, 300)}, want: botmetrics.OrderSilent},
		{name: "no 0xda yet", events: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgNotEnoughMP}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newChainRig(t)
			atWorkshop(t, r, 300)
			wantOrder(t, r, 3*time.Second, chainLow)
			r.reply(at(3200*time.Millisecond), tc.events...)
			want := map[string]uint64{"made": 0, "failed": 0, "missing": 0, "no_adena": 0, "no_mp": 0, "silent": 0}
			if tc.want != "" {
				want[tc.want] = 1
			}
			if got := r.reg.Collect(at(time.Minute)).MarketOrders; !maps.Equal(got, want) {
				t.Fatalf("orders %v, want %v", got, want)
			}
		})
	}
}
