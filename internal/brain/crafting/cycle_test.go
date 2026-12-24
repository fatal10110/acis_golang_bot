package crafting

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// craftReq is the frame of a craft of the steel recipe.
func craftReq() []byte { return botwire.EncodeRequestRecipeItemMakeSelf(steelRecipe) }

// TestCrafterCycle runs a full cycle against a scripted warehouse errand: the check's look,
// the plan, the withdrawal under the board's lease, five crafts at least CraftGap apart, the
// products' deposit, and the next check CheckEvery after. The errand's own timing
// (MinOpenGap, the keeper's pages) is the warehouse package's; what is pinned here is what
// the cycle asks of it and when it moves on.
func TestCrafterCycle(t *testing.T) {
	r := newRig(t, adena(1000))
	board, c := r.board, r.c
	if rule, a := r.run(t0); rule != "craft" || a.Kind() != botclient.ActHold || c.c.phase != craftLook {
		t.Fatalf("check due: %q %d phase %v, want the look", rule, a.Kind(), c.c.phase)
	}
	if !c.Busy() {
		t.Fatal("a cycle under way is not busy")
	}
	req, owns := c.Want(at(time.Second))
	if !owns || !req.Look || len(req.Withdraw) != 0 || len(req.Deposit) != 0 {
		t.Fatalf("Want = %+v %v, want the look", req, owns)
	}
	if again, owns := c.Want(at(2 * time.Second)); !owns || !empty(again) {
		t.Fatalf("a second Want = %+v %v, want the cycle's, with nothing new", again, owns)
	}
	// The errand runs: the cycle holds the turn and does nothing else.
	r.running = true
	if rule, a := r.run(at(3 * time.Second)); rule != "craft" || a.Kind() != botclient.ActHold {
		t.Fatalf("errand running: %q %d, want a hold", rule, a.Kind())
	}
	r.running = false
	r.status = Status{Known: true, Contents: []WhItem{whStoredOre}, Withdraw: WhReply{Outcome: botclient.WarehouseListed, At: at(5 * time.Second)}}
	if rule, a := r.run(at(6 * time.Second)); rule != "craft" || a.Kind() != botclient.ActHold || c.c.phase != craftWithdraw {
		t.Fatalf("listed: %q %d phase %v, want the plan's withdrawal", rule, a.Kind(), c.c.phase)
	}
	// The withdrawal waits for the board's warehouse lease.
	board.TakeLease(clanID, selfID+1, at(7*time.Second))
	if req, owns := c.Want(at(8 * time.Second)); !owns || !empty(req) {
		t.Fatalf("lease held by another crafter: Want = %+v %v, want owned and empty", req, owns)
	}
	board.ReleaseLease(clanID, selfID+1)
	req, owns = c.Want(at(9 * time.Second))
	if want := []Row{{TemplateID: ironOre, Count: 10}}; !owns || !reflect.DeepEqual(req.Withdraw, want) {
		t.Fatalf("Want = %+v %v, want the plan's withdrawal %+v", req, owns, want)
	}
	if !board.HoldsLease(clanID, selfID, at(9*time.Second)) {
		t.Fatal("withdrawing without the board's lease")
	}
	// The withdrawal lands: the lease is released, the first craft goes out.
	r.running = false
	r.status.Withdraw = WhReply{Outcome: botclient.WarehouseDone, At: at(66 * time.Second)}
	r.feed(at(66*time.Second), botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: carriedOre}}})
	if rule, a := r.run(at(67 * time.Second)); rule != "craft" || a.Kind() != botclient.ActCraft || !bytes.Equal(a.Payload(), craftReq()) {
		t.Fatalf("withdrawn: %q %d % x, want the first craft", rule, a.Kind(), a.Payload())
	}
	if board.HoldsLease(clanID, selfID, at(67*time.Second)) {
		t.Fatal("lease held after the withdrawal")
	}
	// Five crafts, each answered at once: never two within CraftGap.
	sent := at(67 * time.Second)
	for i := 1; i <= 5; i++ {
		evs := []Event{madeInfo(botclient.RecipeMadeSuccess)}
		if i == 5 {
			evs = append(evs, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
				{State: botclient.ItemRemoved, Item: carriedOre}, {State: botclient.ItemAdded, Item: Item{ObjectID: 300, TemplateID: steel, Count: 5}},
			}})
		}
		r.feed(sent.Add(100*time.Millisecond), evs...)
		if rule, a := r.decide(sent.Add(botclient.CraftGap - time.Millisecond)); rule != "craft" || a.Kind() != botclient.ActHold {
			t.Fatalf("craft %d: decide inside CraftGap = %q %d, want a hold", i, rule, a.Kind())
		}
		next := sent.Add(botclient.CraftGap + craftJitter)
		rule, a := r.decide(next)
		if i == 5 {
			if rule != "craft" || a.Kind() != botclient.ActHold || c.c.phase != craftDeposit {
				t.Fatalf("after the last craft: %q %d phase %v, want the deposit", rule, a.Kind(), c.c.phase)
			}
			break
		}
		if rule != "craft" || a.Kind() != botclient.ActCraft {
			t.Fatalf("craft %d: decide = %q %d, want the next craft", i+1, rule, a.Kind())
		}
		r.send(a, next)
		sent = next
	}
	req, owns = c.Want(at(70 * time.Second))
	if want := []Row{{TemplateID: steel, Count: 5}}; !owns || !reflect.DeepEqual(req.Deposit, want) || len(req.Withdraw) != 0 {
		t.Fatalf("Want = %+v %v, want the deposit of %+v", req, owns, want)
	}
	r.status.Deposit = WhReply{Outcome: botclient.WarehouseDone, At: at(128 * time.Second)}
	r.feed(at(128*time.Second), botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: Item{ObjectID: 300, TemplateID: steel, Count: 5}}}})
	if rule, _ := r.run(at(129 * time.Second)); rule != "craft" || c.c.phase != craftIdle || c.Busy() {
		t.Fatalf("deposited: %q phase %v, want the cycle over", rule, c.c.phase)
	}
	if got, want := c.c.nextCheck, at(129*time.Second+r.cfg.Persona.Crafter.CheckEvery); !got.Equal(want) {
		t.Fatalf("next check %v, want CheckEvery later %v", got.Sub(t0), want.Sub(t0))
	}
	if rule, _ := r.decide(c.c.nextCheck.Add(-time.Millisecond)); rule == "craft" {
		t.Fatal("checked before CheckEvery")
	}
	if rule, _ := r.decide(c.c.nextCheck); rule != "craft" || c.c.phase != craftLook {
		t.Fatalf("at CheckEvery: %q phase %v, want the next check", rule, c.c.phase)
	}
	if es := board.Crafters(clanID); len(es) != 1 || es[0].Bot != selfID || es[0].CreateItem != 1 || !reflect.DeepEqual(es[0].Recipes, []int32{steelRecipe}) {
		t.Fatalf("board crafters = %+v, want this crafter's entry", es)
	}
	if last := c.Status(at(200 * time.Second)).Last; last.Outcome != botclient.CraftCycleCrafted {
		t.Fatalf("last cycle %+v, want crafted", last)
	}
}

// TestCrafterOutcomes takes each answer to a craft: a success and a failed roll count a craft
// done; a missing material re-plans, short MP keeps a rest and the combat refusal (no 0xd7)
// waits, each counting toward the breaker; another recipe's window answers nothing.
func TestCrafterOutcomes(t *testing.T) {
	tests := []struct {
		name        string
		events      []Event
		wantPending bool
		wantDone    int64
		wantFails   int
		wantReplan  bool
		wantRests   int
	}{
		{"success", []Event{botclient.SystemMessage{ID: 53}, madeInfo(botclient.RecipeMadeSuccess)}, false, 1, 0, false, 0},
		{"failed roll", []Event{botclient.SystemMessage{ID: msgItemMixingFailed}, madeInfo(botclient.RecipeMadeFailed)}, false, 1, 0, false, 0},
		{"missing material", []Event{botclient.SystemMessage{ID: msgMissingS2S1ToCreate}, madeInfo(botclient.RecipeMadeFailed)}, false, 0, 1, true, 0},
		{"not enough MP rests", []Event{botclient.SystemMessage{ID: msgNotEnoughMP}, madeInfo(botclient.RecipeMadeFailed)}, false, 0, 1, false, 1},
		{"combat refusal", []Event{botclient.SystemMessage{ID: msgCantOperateStoreDuringCombat}}, false, 0, 1, false, 0},
		{"status 0 with no message", []Event{madeInfo(botclient.RecipeMadeFailed)}, false, 0, 1, false, 0},
		{"another recipe's window", []Event{botclient.RecipeItemMakeInfo{RecipeID: 1, Status: botclient.RecipeMadeSuccess}}, true, 0, 0, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := making(t)
			r.w.Self.MP = 50
			r.sendCraft(at(time.Second))
			r.feed(at(time.Second+100*time.Millisecond), tt.events...)
			y := &r.c.c
			if y.pending != tt.wantPending || y.done != tt.wantDone || y.fails != tt.wantFails || y.replan != tt.wantReplan || r.rests != tt.wantRests {
				t.Fatalf("pending %v done %d fails %d replan %v rests %d, want %v %d %d %v %d", y.pending, y.done, y.fails, y.replan, r.rests,
					tt.wantPending, tt.wantDone, tt.wantFails, tt.wantReplan, tt.wantRests)
			}
			if rule, _ := r.decide(at(2 * time.Second)); rule != "craft" {
				t.Fatalf("next decision rule %q, want craft", rule)
			}
		})
	}
}

// TestCrafterBreaker stops the cycle after FailStreak results that are neither a success nor
// a failed roll, or TimeoutStreak unanswered crafts, and holds the next check for
// BreakerHold.
func TestCrafterBreaker(t *testing.T) {
	tests := []struct {
		name   string
		answer []Event
		gap    time.Duration
		times  int
	}{
		{"fail streak", []Event{madeInfo(botclient.RecipeMadeFailed)}, time.Second, 5},
		{"timeout streak", nil, craftReplyTimeout + time.Second, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := making(t)
			now := at(time.Second)
			for i := range tt.times {
				if r.c.c.phase != craftMake {
					t.Fatalf("craft %d: the cycle stopped early", i+1)
				}
				r.sendCraft(now)
				r.feed(now.Add(100*time.Millisecond), tt.answer...)
				now = now.Add(tt.gap)
			}
			if tt.answer == nil {
				// The last timeout is seen at the next decision.
				r.decide(now)
			}
			// The ore is what the next plan keeps: nothing to deposit.
			if y := &r.c.c; y.phase != craftIdle || y.nextCheck.Sub(now) < r.cfg.Persona.Crafter.BreakerHold-tt.gap {
				t.Fatalf("phase %v next check in %v, want idle for BreakerHold", y.phase, y.nextCheck.Sub(now))
			}
			if got := r.cfg.Link().Crafter(); got.Last().Outcome != botclient.CraftCycleTripped || !got.HoldUntil().After(now) {
				t.Fatalf("link keeps %+v, want the trip and its hold", got)
			}
		})
	}
}

// TestCrafterRefusals: no craft in combat or dead; MP short of the recipe's cost keeps a rest
// first.
func TestCrafterRefusals(t *testing.T) {
	r := making(t)
	r.w.Self.InCombat = true
	if rule, _ := r.decide(at(time.Second)); rule == "craft" {
		t.Fatal("crafted in combat")
	}
	r.w.Self.InCombat, r.w.Self.Dead = false, true
	if rule, _ := r.decide(at(time.Second)); rule == "craft" {
		t.Fatal("crafted dead")
	}
	r.w.Self.Dead = false
	r.w.Self.MP = steelMP - 1
	if rule, a := r.decide(at(2 * time.Second)); rule != "craft" || a.Kind() != botclient.ActHold || r.rests != 1 {
		t.Fatalf("short MP: %q %d rests %d, want a hold into a rest", rule, a.Kind(), r.rests)
	}
	// The rest is the kernel's: the cycle keeps it each decision.
	r.decide(at(3 * time.Second))
	if r.rests != 2 {
		t.Fatalf("rests %d after a second decision, want it kept", r.rests)
	}
}

// TestCrafterWeightGuard deposits at 50 % weight what the crafts left to go do not use, then
// crafts on.
func TestCrafterWeightGuard(t *testing.T) {
	r := making(t, Item{ObjectID: 300, TemplateID: steel, Count: 2})
	r.sendCraft(at(time.Second))
	r.w.Self.Load, r.w.Self.MaxLoad = 500, 1000
	r.feed(at(time.Second+100*time.Millisecond), madeInfo(botclient.RecipeMadeSuccess))
	r.decide(at(2 * time.Second))
	y := &r.c.c
	// Two crafts to go use four of the ten ore.
	want := []Row{{TemplateID: ironOre, Count: 6}, {TemplateID: steel, Count: 2}}
	if y.phase != craftDeposit || !y.resume || !reflect.DeepEqual(y.req.Deposit, want) {
		t.Fatalf("phase %v resume %v deposit %+v, want the guard's %+v", y.phase, y.resume, y.req.Deposit, want)
	}
	if req, owns := r.c.Want(at(3 * time.Second)); !owns || !reflect.DeepEqual(req.Deposit, want) {
		t.Fatalf("Want = %+v %v, want the guard's deposit", req, owns)
	}
	r.status.Deposit = WhReply{Outcome: botclient.WarehouseDone, At: at(4 * time.Second)}
	if rule, _ := r.decide(at(5 * time.Second)); rule != "craft" || y.phase != craftMake {
		t.Fatalf("after the guard's deposit: %q phase %v, want to craft on", rule, y.phase)
	}
}

// TestCrafterOverload: a craft that could take the load to the limit deposits first, or trips
// the breaker with nothing to deposit; a product the weights lack always could.
func TestCrafterOverload(t *testing.T) {
	r := making(t)
	r.w.Self.Load, r.w.Self.MaxLoad = 100, 1000
	recipe := r.cfg.Travel.Recipes()[steelRecipe]
	if r.c.overloads(recipe) {
		t.Fatal("overloads with no weights known")
	}
	r.cfg.Travel.Weights()[steel] = 5000
	r.cfg.Travel.Weights()[ironOre] = 1
	if !r.c.overloads(recipe) {
		t.Fatal("a 5000 weight product on a 1000 limit does not overload")
	}
	delete(r.cfg.Travel.Weights(), steel)
	if !r.c.overloads(recipe) {
		t.Fatal("a product the weights lack does not overload")
	}
	r.cfg.Travel.Weights()[steel] = 1
	if r.c.overloads(recipe) {
		t.Fatal("a light product overloads")
	}
}

// TestCrafterOverloadDecides: the overload block of the decision (#488). With something to
// deposit the cycle deposits first and resumes; with nothing it trips the breaker and holds.
func TestCrafterOverloadDecides(t *testing.T) {
	heavy := func(r *rig) {
		r.cfg.Travel.Weights()[steel], r.cfg.Travel.Weights()[ironOre] = 5000, 1
		r.w.Self.Load, r.w.Self.MaxLoad = 100, 1000
	}
	t.Run("deposits first", func(t *testing.T) {
		r := making(t, Item{ObjectID: 300, TemplateID: steel, Count: 2})
		heavy(r)
		r.decide(at(time.Second))
		y := &r.c.c
		if y.phase != craftDeposit || !y.resume || y.tripped {
			t.Fatalf("phase %v resume %v tripped %v, want a deposit that resumes", y.phase, y.resume, y.tripped)
		}
	})
	t.Run("nothing to deposit trips the breaker", func(t *testing.T) {
		r := making(t)
		heavy(r)
		// The ore the three crafts use is all the bag holds: nothing is left to deposit.
		r.w.Apply(botclient.ItemList{Items: []Item{adena(1000), {ObjectID: 200, TemplateID: ironOre, Count: 6}}}, t0)
		r.decide(at(time.Second))
		y := &r.c.c
		hold := r.cfg.Link().Crafter().HoldUntil()
		if y.phase != craftIdle || hold.IsZero() || r.sent != nil {
			t.Fatalf("phase %v hold %v, want the cycle ended on a trip with a hold", y.phase, hold)
		}
		if st := r.c.Status(at(2 * time.Second)); st.Last.Outcome != botclient.CraftCycleTripped {
			t.Fatalf("last %+v, want the trip", st.Last)
		}
	})
}

// TestCrafterClanMadeCarryOver: a deposit the warehouse refused leaves the clan's shots in
// the bag; the next cycle still counts them as the clan's, cut to what the bot carries
// (#688).
func TestCrafterClanMadeCarryOver(t *testing.T) {
	r := making(t, Item{ObjectID: 300, TemplateID: steel, Count: 3})
	r.c.c.clanMade = map[int32]int64{steel: 5, ironOre: 0}
	r.c.endCycle(at(time.Second), false)
	if got := r.c.c.clanMade; !reflect.DeepEqual(got, map[int32]int64{steel: 3}) {
		t.Fatalf("clanMade %v after the cycle, want the 3 carried", got)
	}
	r.w.Apply(botclient.ItemList{Items: []Item{adena(1000)}}, t0)
	r.c.endCycle(at(2*time.Second), false)
	if r.c.c.clanMade != nil {
		t.Fatalf("clanMade %v with none carried, want it dropped", r.c.c.clanMade)
	}
}

// TestCrafterIdleEnds: an empty warehouse and nothing carried to craft end the cycle with
// nothing to deposit; the next check is ReturnEvery later, while the bot farms.
func TestCrafterIdleEnds(t *testing.T) {
	r := newRig(t, adena(1000))
	r.run(t0)
	r.c.Want(at(time.Second))
	r.status = Status{Known: true, Withdraw: WhReply{Outcome: botclient.WarehouseEmpty, At: at(5 * time.Second)}}
	if rule, _ := r.run(at(6 * time.Second)); rule != "craft" || r.c.c.phase != craftIdle {
		t.Fatalf("empty: %q phase %v, want the cycle over", rule, r.c.c.phase)
	}
	if got, want := r.c.c.nextCheck, at(6*time.Second+r.cfg.Persona.Crafter.ReturnEvery); !got.Equal(want) {
		t.Fatalf("next check %v, want ReturnEvery later %v", got.Sub(t0), want.Sub(t0))
	}
	if st := r.c.Status(at(7 * time.Second)); st.Last.Outcome != botclient.CraftCycleNothing {
		t.Fatalf("last %+v, want nothing to craft", st.Last)
	}
	if rule, _ := r.decide(r.c.c.nextCheck); rule != "craft" {
		t.Fatalf("at ReturnEvery: rule %q, want the check", rule)
	}
}

// TestCrafterAborts: a look the errand did not answer, a step past its deadline and a bot out
// of its clan end the cycle aborted, holding the next check CheckEvery.
func TestCrafterAborts(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig) time.Time
	}{
		{"the look failed", func(r *rig) time.Time {
			r.status.Withdraw = WhReply{Outcome: botclient.WarehouseRefused, At: at(5 * time.Second)}
			return at(6 * time.Second)
		}},
		{"the look is older than the request", func(r *rig) time.Time {
			r.status.Withdraw = WhReply{Outcome: botclient.WarehouseListed, At: t0}
			return at(6 * time.Second)
		}},
		{"past the deadline", func(*rig) time.Time { return at(crafterPhaseTimeout + 2*time.Second) }},
		{"out of the clan", func(r *rig) time.Time { r.w.Clan.ID = 0; return at(6 * time.Second) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, adena(1000))
			r.run(t0)
			r.c.Want(at(time.Second))
			now := tt.setup(r)
			r.run(now)
			if r.c.c.phase != craftIdle {
				t.Fatalf("phase %v, want the cycle over", r.c.c.phase)
			}
			if st := r.c.Status(now); st.Last.Outcome != botclient.CraftCycleAborted {
				t.Fatalf("last %+v, want aborted", st.Last)
			}
		})
	}
}

// TestCrafterOrder: a board order with its materials in brings the check early; the crafter
// claims it, crafts it from what it carries, and delivers it with the deposit.
func TestCrafterOrder(t *testing.T) {
	r := newRig(t, adena(1000), Item{ObjectID: 200, TemplateID: ironOre, Count: 2})
	board := r.board
	r.c.c.nextCheck = at(time.Hour)
	if rule, _ := r.decide(at(time.Second)); rule == "craft" {
		t.Fatal("checked before CheckEvery with no order")
	}
	id, _ := board.Post(clanID, "Member", steel, 1)
	board.MaterialsIn(clanID, id)
	if rule, _ := r.decide(at(2 * time.Second)); rule != "craft" || r.c.c.phase != craftLook {
		t.Fatalf("order in: rule %q phase %v, want the check", rule, r.c.c.phase)
	}
	r.c.plan(at(3*time.Second), false)
	if os := board.Orders(clanID, at(3*time.Second)); len(os) != 1 || os[0].State != botclient.OrderClaimed || os[0].Crafter != selfID {
		t.Fatalf("orders = %+v, want claimed by the crafter", os)
	}
	r.sendCraft(at(4 * time.Second))
	r.feed(at(4*time.Second+100*time.Millisecond), madeInfo(botclient.RecipeMadeSuccess), steelUpdate(1))
	if os := board.Orders(clanID, at(5*time.Second)); os[0].State != botclient.OrderCrafted {
		t.Fatalf("order %+v, want crafted", os[0])
	}
	r.decide(at(5 * time.Second))
	if y := &r.c.c; y.phase != craftDeposit || y.delivering[id] != 1 {
		t.Fatalf("phase %v delivering %v, want the deposit carrying the order", y.phase, y.delivering)
	}
	r.c.Want(at(6 * time.Second))
	r.status.Deposit = WhReply{Outcome: botclient.WarehouseDone, At: at(7 * time.Second)}
	r.decide(at(8 * time.Second))
	if os := board.Orders(clanID, at(8*time.Second)); len(os) != 0 || board.Owned(clanID, "Member")[steel] != 1 {
		t.Fatalf("orders %+v owned %v, want the order delivered", os, board.Owned(clanID, "Member"))
	}
}

// TestCrafterLeaseRenewal: every action the withdrawal's errand sends renews the board's
// warehouse lease, so an errand longer than the lease's TTL keeps it; nothing else renews it.
func TestCrafterLeaseRenewal(t *testing.T) {
	tests := []struct {
		name    string
		phase   phase
		running bool
		want    bool
	}{
		{name: "withdrawal under way", phase: craftWithdraw, running: true, want: true},
		{name: "withdrawal not started", phase: craftWithdraw},
		{name: "crafting", phase: craftMake, running: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			if !r.board.TakeLease(clanID, selfID, t0) {
				t.Fatal("lease not taken")
			}
			r.c.c.phase, r.running = tc.phase, tc.running
			var talk Action
			talk.SetKind(botclient.ActTalk)
			// One send a minute, past the lease's TTL.
			for d := time.Minute; d <= 3*time.Minute; d += time.Minute {
				r.c.CraftSent(talk, t0.Add(d))
			}
			if got := r.board.HoldsLease(clanID, selfID, t0.Add(3*time.Minute+time.Second)); got != tc.want {
				t.Fatalf("holds the lease = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCrafterWithdrawDelivers: a crafted order's product an earlier cycle failed to deposit
// rides the withdrawal's deposit; the order is delivered once that deposit lands, and stays
// crafted when it fails.
func TestCrafterWithdrawDelivers(t *testing.T) {
	tests := []struct {
		name      string
		deposit   botclient.WarehouseOutcome
		delivered bool
	}{
		{name: "deposit lands", deposit: botclient.WarehouseDone, delivered: true},
		{name: "deposit refused", deposit: botclient.WarehouseRefused},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, adena(1000), Item{ObjectID: 300, TemplateID: steel, Count: 1})
			board := r.board
			id, _ := board.Post(clanID, "Member", steel, 1)
			if !board.MaterialsIn(clanID, id) || !board.Claim(clanID, id, selfID, t0) || !board.Crafted(clanID, id, selfID, t0) {
				t.Fatal("order not crafted")
			}
			r.status.Contents, r.status.Known = []WhItem{whStoredOre}, true
			r.c.plan(at(time.Second), true)
			y := &r.c.c
			if y.phase != craftWithdraw || y.delivering[id] != 1 {
				t.Fatalf("phase %v delivering %v, want the withdrawal carrying the order", y.phase, y.delivering)
			}
			if got, want := y.req.Deposit, []Row{{TemplateID: steel, Count: 1}}; !reflect.DeepEqual(got, want) {
				t.Fatalf("withdrawal's deposit = %+v, want %+v", got, want)
			}
			r.c.Want(at(2 * time.Second))
			r.status.Withdraw = WhReply{Outcome: botclient.WarehouseDone, At: at(3 * time.Second)}
			r.status.Deposit = WhReply{Outcome: tc.deposit, At: at(3 * time.Second)}
			r.decide(at(4 * time.Second))
			os := board.Orders(clanID, at(4*time.Second))
			if tc.delivered {
				if len(os) != 0 || board.Owned(clanID, "Member")[steel] != 1 {
					t.Fatalf("orders %+v owned %v, want the order delivered", os, board.Owned(clanID, "Member"))
				}
			} else if len(os) != 1 || os[0].State != botclient.OrderCrafted {
				t.Fatalf("orders %+v, want the order still crafted", os)
			}
			if y.delivering != nil {
				t.Fatalf("delivering %v after the withdrawal, want none", y.delivering)
			}
		})
	}
}
