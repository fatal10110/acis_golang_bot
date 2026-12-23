package dyes

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

const rich = 200000

// TestPlan holds the symbols each profession draws and those it removes: the kit's table
// within the class list, into the free slots only, none for a base class or with every
// slot taken; the persona's table when it names one.
func TestPlan(t *testing.T) {
	tests := []struct {
		name         string
		class, slots int32
		worn         []botclient.WornSymbol
		edit         func(r *rig)
		wantRemove   []int32
		wantDraw     []int32
	}{
		{name: "warrior", class: 1, slots: 2, wantDraw: []int32{1, 6}},
		{name: "wizard", class: 11, slots: 2, wantDraw: []int32{8, 8}},
		{name: "cleric", class: 15, slots: 2, wantDraw: []int32{10, 10}},
		{name: "treasure hunter", class: 8, slots: 3, wantDraw: []int32{42, 37, 42}},
		{name: "one worn: the other", class: 1, slots: 2, worn: []botclient.WornSymbol{{SymbolID: 1, Active: 1}}, wantDraw: []int32{6}},
		{name: "a worn symbol off the table keeps its slot", class: 1, slots: 2, worn: []botclient.WornSymbol{{SymbolID: 8, Active: 8}}, wantDraw: []int32{1}},
		{name: "full slots", class: 1, slots: 2, worn: []botclient.WornSymbol{{SymbolID: 1, Active: 1}, {SymbolID: 6, Active: 6}}},
		{name: "base class: no slot", class: 0, slots: 0},
		{
			name: "second profession: inactive first-profession symbols go", class: 8, slots: 3,
			worn: []botclient.WornSymbol{{SymbolID: 1, Active: 0}, {SymbolID: 6, Active: 0}}, wantRemove: []int32{1, 6}, wantDraw: []int32{42, 37, 42},
		},
		{
			name: "an inactive symbol the datapack lacks keeps its slot", class: 8, slots: 3,
			worn: []botclient.WornSymbol{{SymbolID: 99, Active: 0}}, wantDraw: []int32{42, 37},
		},
		{
			name: "the kit's row outside the class list is skipped", class: 15, slots: 2,
			edit:     func(r *rig) { r.kit(8, 10) },
			wantDraw: []int32{10},
		},
		{
			name: "a symbol the datapack lacks is skipped", class: 1, slots: 2,
			edit:     func(r *rig) { r.kit(99, 1) },
			wantDraw: []int32{1},
		},
		{name: "before HennaInfo", class: 1, slots: 2, edit: func(r *rig) { r.world.Symbols = botclient.Symbols{} }},
		{name: "no travel map", class: 1, slots: 2, edit: func(r *rig) { r.cfg.Travel = nil }},
		{name: "no build", class: 1, slots: 2, edit: func(r *rig) { r.d.d.Build = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, tt.slots, tt.worn)
			if tt.edit != nil {
				tt.edit(r)
			}
			remove, draw := r.d.plan()
			if got := symbolIDs(remove); !slices.Equal(got, tt.wantRemove) {
				t.Errorf("remove = %v, want %v", got, tt.wantRemove)
			}
			if got := symbolIDs(draw); !slices.Equal(got, tt.wantDraw) {
				t.Errorf("draw = %v, want %v", got, tt.wantDraw)
			}
		})
	}
}

// TestStart holds when a visit starts: with the dyes and the fee of a symbol in hand, or
// an inactive symbol to remove, at a maker in sight or within Reach; never for a base
// class, with full slots, short of the dyes or of the fee, while backing off, or out of
// reach.
func TestStart(t *testing.T) {
	both := []botclient.Item{adena(rich), dye(200, dyeStr, 10), dye(201, dyeDex, 10)}
	tests := []struct {
		name         string
		class, slots int32
		worn         []botclient.WornSymbol
		items        []botclient.Item
		edit         func(r *rig)
		want         bool
	}{
		{name: "dyes and fee in hand", class: 1, slots: 2, items: both, want: true},
		{name: "one symbol's dyes", class: 1, slots: 2, items: []botclient.Item{adena(rich), dye(201, dyeDex, 10)}, want: true},
		{name: "nine dyes", class: 1, slots: 2, items: []botclient.Item{adena(rich), dye(200, dyeStr, 9)}},
		{name: "fee short", class: 1, slots: 2, items: []botclient.Item{adena(36999), dye(200, dyeStr, 10)}},
		{name: "base class", class: 0, slots: 0, items: both},
		{name: "full slots", class: 1, slots: 2, worn: []botclient.WornSymbol{{SymbolID: 1, Active: 1}, {SymbolID: 6, Active: 6}}, items: both},
		{name: "removal only", class: 8, slots: 3, worn: []botclient.WornSymbol{{SymbolID: 1, Active: 0}}, items: []botclient.Item{adena(rich)}, want: true},
		{name: "removal fee short", class: 8, slots: 3, worn: []botclient.WornSymbol{{SymbolID: 1, Active: 0}}, items: []botclient.Item{adena(1000)}},
		{name: "backing off", class: 1, slots: 2, items: both, edit: func(r *rig) { r.d.retryAt = t0.Add(time.Minute) }},
		{name: "the back-off over", class: 1, slots: 2, items: both, want: true, edit: func(r *rig) { r.d.retryAt = t0 }},
		{name: "maker out of reach", class: 1, slots: 2, items: both, edit: func(r *rig) { r.d.d.Persona.Dyes.Reach = 4000 }},
		{name: "maker in sight is visited from anywhere", class: 1, slots: 2, items: both, want: true, edit: func(r *rig) {
			r.d.d.Persona.Dyes.Reach = 0
			r.makerInSight()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, tt.slots, tt.worn, tt.items...)
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.d.start(t0); got != tt.want || r.d.Active() != tt.want {
				t.Fatalf("start = %v, active %v, want %v", got, r.d.Active(), tt.want)
			}
		})
	}
}

// TestDrawsTheTable draws a warrior's two symbols: it talks to the maker, follows the
// page's Draw link, then sends one RequestHennaEquip per answer, the next only once
// HennaInfo and the InventoryUpdate behind it came; with both drawn the visit ends with no
// back-off.
func TestDrawsTheTable(t *testing.T) {
	r := newRig(t, 1, 2, nil, adena(rich), dye(200, dyeStr, 10), dye(201, dyeDex, 10))
	r.makerInSight()
	now := t0.Add(time.Second)
	if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("first frame %v %v, want a talk", a.Kind(), ok)
	}
	if a, ok := r.rule(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("while the page is awaited %v %v, want a wait", a.Kind(), ok)
	}
	r.page(makerObj, true)
	now = now.Add(2 * time.Second)
	want := errand.BypassTo(makerObj, errand.NPCBypass(makerObj, drawCommand))
	if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActBypass || string(a.Payload()) != string(want.Payload()) {
		t.Fatalf("after the page %v %v, want the Draw link", a.Kind(), ok)
	}
	if a, ok := r.rule(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatal("no wait for the draw window")
	}
	r.d.List(r.window(1, 6))
	now = now.Add(2 * time.Second)
	a, ok := r.rule(now)
	if !ok || a.Kind() != botclient.ActHennaEquip || string(a.Payload()) != string(botwire.EncodeRequestHennaEquip(1)) {
		t.Fatalf("after the window %v %v, want a draw of symbol 1", a.Kind(), ok)
	}
	// HennaInfo, then the InventoryUpdate behind it, settle the draw.
	r.world.Apply(botclient.HennaInfo{MaxSlots: 2, Worn: []botclient.WornSymbol{{SymbolID: 1, Active: 1}}}, now)
	r.d.Answered()
	if a, ok := r.rule(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatal("no wait for the inventory behind HennaInfo")
	}
	r.world.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: dye(200, dyeStr, 0)}}}, now)
	r.d.Settled()
	now = now.Add(2 * time.Second)
	a, ok = r.rule(now)
	if !ok || a.Kind() != botclient.ActHennaEquip || string(a.Payload()) != string(botwire.EncodeRequestHennaEquip(6)) {
		t.Fatalf("after the settling %v %v, want a draw of symbol 6", a.Kind(), ok)
	}
	r.world.Apply(botclient.HennaInfo{MaxSlots: 2, Worn: []botclient.WornSymbol{{SymbolID: 1, Active: 1}, {SymbolID: 6, Active: 6}}}, now)
	r.d.Answered()
	r.world.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: dye(201, dyeDex, 0)}}}, now)
	r.d.Settled()
	if _, ok := r.rule(now.Add(time.Second)); ok || r.d.Active() || !r.d.retryAt.IsZero() {
		t.Fatalf("visit active %v retry %v, want it ended with no back-off", r.d.Active(), r.d.retryAt)
	}
}

// TestInventoryFirst settles a draw whose InventoryUpdate came before its HennaInfo (the
// server flushes inventory updates from its own 333 ms ticker): HennaInfo alone settles
// the draw at the timeout, with no back-off.
func TestInventoryFirst(t *testing.T) {
	r := newRig(t, 1, 2, nil, adena(rich), dye(200, dyeStr, 10), dye(201, dyeDex, 10))
	r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
	r.d.listed, r.d.list = true, r.window(1, 6).Symbols
	r.makerInSight()
	sent := t0.Add(time.Second)
	if a, ok := r.rule(sent); !ok || a.Kind() != botclient.ActHennaEquip {
		t.Fatalf("first frame %v %v, want a draw", a.Kind(), ok)
	}
	r.world.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: dye(200, dyeStr, 0)}}}, sent)
	r.d.Settled() // nothing is answered yet: no effect
	r.world.Apply(botclient.HennaInfo{MaxSlots: 2, Worn: []botclient.WornSymbol{{SymbolID: 1, Active: 1}}}, sent)
	r.d.Answered()
	if _, ok := r.rule(sent.Add(replyTimeout - time.Millisecond)); !ok || r.d.asked != botclient.ActHennaEquip {
		t.Fatal("the draw settled before its timeout")
	}
	a, ok := r.rule(sent.Add(replyTimeout))
	if !ok || a.Kind() != botclient.ActHennaEquip || a.Item() != 6 || !r.d.retryAt.IsZero() {
		t.Fatalf("at the timeout %v %v item %d retry %v, want the draw of symbol 6 and no back-off", a.Kind(), ok, a.Item(), r.d.retryAt)
	}
}

// TestRemovesBeforeItDraws removes the inactive symbols one per answer, then goes on to
// the Draw link.
func TestRemovesBeforeItDraws(t *testing.T) {
	r := newRig(t, 8, 3, []botclient.WornSymbol{{SymbolID: 1, Active: 0}, {SymbolID: 6, Active: 0}},
		adena(1000000), dye(200, dyeStr2, 10), dye(201, dyeDex2, 20))
	r.makerInSight()
	now := t0.Add(time.Second)
	if a, _ := r.rule(now); a.Kind() != botclient.ActTalk {
		t.Fatalf("first frame %v, want a talk", a.Kind())
	}
	r.page(makerObj, true)
	now = now.Add(time.Second)
	a, ok := r.rule(now)
	if !ok || a.Kind() != botclient.ActHennaUnequip || a.Item() != 1 {
		t.Fatalf("after the page %v %v item %d, want the removal of symbol 1", a.Kind(), ok, a.Item())
	}
	r.world.Apply(botclient.HennaInfo{MaxSlots: 3, Worn: []botclient.WornSymbol{{SymbolID: 6, Active: 0}}}, now)
	r.d.Answered()
	r.d.Settled()
	now = now.Add(time.Second)
	if a, ok = r.rule(now); !ok || a.Kind() != botclient.ActHennaUnequip || a.Item() != 6 {
		t.Fatalf("after the answer %v %v item %d, want the removal of symbol 6", a.Kind(), ok, a.Item())
	}
	r.world.Apply(botclient.HennaInfo{MaxSlots: 3}, now)
	r.d.Answered()
	r.d.Settled()
	if a, ok = r.rule(now.Add(time.Second)); !ok || a.Kind() != botclient.ActBypass {
		t.Fatalf("after both removals %v %v, want the Draw link", a.Kind(), ok)
	}
}

// TestBackOffs holds every way a visit ends for RetryAfter, and what it records: a refusal
// at once, a silence after the reply timeout, a page without the Draw link, a window that
// does not offer the symbol, and a maker that is not at its spawn.
func TestBackOffs(t *testing.T) {
	items := []botclient.Item{adena(rich), dye(200, dyeStr, 10), dye(201, dyeDex, 10)}
	tests := []struct {
		name  string
		setup func(r *rig) (time.Time, func(now time.Time))
		step  errand.Step
		why   errand.Reason
	}{}
	refusals := []struct {
		name string
		id   int32
	}{{"CantDrawSymbol", msgCantDrawSymbol}, {"SymbolsFull", msgSymbolsFull}, {"YouNotEnoughAdena", msgNotEnoughAdena}, {"NotEnoughItems", msgNotEnoughItems}}
	for _, rf := range refusals {
		tests = append(tests, struct {
			name  string
			setup func(r *rig) (time.Time, func(now time.Time))
			step  errand.Step
			why   errand.Reason
		}{rf.name, func(r *rig) (time.Time, func(now time.Time)) {
			return t0, func(now time.Time) { r.d.Refused(rf.id, now) }
		}, errand.StepRequest, errand.ReasonRefused})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 1, 2, nil, items...)
			r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
			r.d.listed, r.d.list = true, r.window(1, 6).Symbols
			r.makerInSight()
			now := t0.Add(time.Second)
			if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActHennaEquip {
				t.Fatalf("first frame %v %v, want a draw", a.Kind(), ok)
			}
			_, act := tt.setup(r)
			act(now)
			if r.d.Active() || r.d.retryAt != now.Add(10*time.Minute) {
				t.Errorf("active %v retry %v, want the visit ended and RetryAfter from the answer", r.d.Active(), r.d.retryAt)
			}
		})
	}
	t.Run("an unrelated message", func(t *testing.T) {
		r := newRig(t, 1, 2, nil, items...)
		r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
		r.d.listed, r.d.list = true, r.window(1, 6).Symbols
		r.makerInSight()
		r.rule(t0.Add(time.Second))
		r.d.Refused(109, t0.Add(time.Second))
		if !r.d.Active() {
			t.Error("a message that refuses nothing ended the visit")
		}
	})
	t.Run("a refusal of nothing asked", func(t *testing.T) {
		r := newRig(t, 1, 2, nil, items...)
		r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
		r.d.Refused(msgCantDrawSymbol, t0)
		if !r.d.Active() {
			t.Error("a refusal with no request pending ended the visit")
		}
	})
	t.Run("a refusal after HennaInfo", func(t *testing.T) {
		r := newRig(t, 1, 2, nil, items...)
		r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
		r.d.listed, r.d.list = true, r.window(1, 6).Symbols
		r.makerInSight()
		r.rule(t0.Add(time.Second))
		r.d.Answered()
		r.d.Refused(msgSymbolsFull, t0.Add(time.Second))
		if !r.d.Active() {
			t.Error("a refusal after the answer ended the visit")
		}
	})
	silence := func(t *testing.T, listed bool) *rig {
		t.Helper()
		r := newRig(t, 1, 2, nil, items...)
		r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
		r.makerInSight()
		if listed {
			r.d.listed, r.d.list = true, r.window(1, 6).Symbols
		} else {
			r.d.start(t0)
			r.page(makerObj, true)
		}
		return r
	}
	t.Run("a silence on a draw", func(t *testing.T) {
		r := silence(t, true)
		now := t0.Add(time.Second)
		r.rule(now)
		if _, ok := r.rule(now.Add(replyTimeout - time.Millisecond)); !ok || !r.d.Active() {
			t.Fatal("the visit gave up before the timeout")
		}
		if _, ok := r.rule(now.Add(replyTimeout)); ok || r.d.Active() || r.d.retryAt != now.Add(replyTimeout+10*time.Minute) {
			t.Fatalf("active %v retry %v, want a back-off from the timeout", r.d.Active(), r.d.retryAt)
		}
	})
	t.Run("a silence on the Draw link", func(t *testing.T) {
		r := silence(t, false)
		now := t0.Add(time.Second)
		a, ok := r.rule(now)
		if !ok || a.Kind() != botclient.ActBypass {
			t.Fatalf("first frame %v %v, want the Draw link", a.Kind(), ok)
		}
		if _, ok := r.rule(now.Add(replyTimeout)); ok || r.d.Active() {
			t.Fatal("the unanswered link did not end the visit")
		}
	})
	t.Run("a page without the Draw link", func(t *testing.T) {
		r := newRig(t, 1, 2, nil, items...)
		r.makerInSight()
		r.d.start(t0)
		r.page(makerObj, false)
		if a, ok := r.rule(t0.Add(time.Second)); ok || r.d.Active() || r.d.retryAt.IsZero() {
			t.Fatalf("frame %v %v active %v, want the visit ended for RetryAfter", a.Kind(), ok, r.d.Active())
		}
	})
	t.Run("a window that does not offer the symbol", func(t *testing.T) {
		r := newRig(t, 1, 2, nil, items...)
		r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
		r.d.listed, r.d.list = true, r.window(8).Symbols
		if a, ok := r.rule(t0.Add(time.Second)); ok || r.d.Active() || r.d.retryAt.IsZero() {
			t.Fatalf("frame %v %v active %v, want the visit ended for RetryAfter", a.Kind(), ok, r.d.Active())
		}
	})
	t.Run("nothing left to draw ends the visit with no back-off", func(t *testing.T) {
		r := newRig(t, 1, 2, nil, adena(rich))
		r.d.v = errand.NewVisit(makerNPC, Point{X: 200})
		r.d.v.Reopen(true)
		if _, ok := r.rule(t0); ok || r.d.Active() || !r.d.retryAt.IsZero() {
			t.Fatalf("active %v retry %v, want the visit ended with none", r.d.Active(), r.d.retryAt)
		}
	})
}

// TestLeavesAFightAlone holds the rule while the bot is in combat.
func TestLeavesAFightAlone(t *testing.T) {
	r := newRig(t, 1, 2, nil, adena(rich), dye(200, dyeStr, 10))
	r.makerInSight()
	r.world.Self.InCombat = true
	if a, ok := r.rule(t0.Add(time.Second)); ok || r.d.Active() {
		t.Fatalf("frame %v %v in combat", a.Kind(), ok)
	}
}

// TestTeleportedEndsTheVisit holds that a loading-screen teleport ends the visit with no
// back-off and no give-up, and that the visit's page is the visited maker's alone.
func TestTeleportedEndsTheVisit(t *testing.T) {
	r := newRig(t, 1, 2, nil, adena(rich), dye(200, dyeStr, 10))
	r.makerInSight()
	r.rule(t0.Add(time.Second))
	if !r.d.Active() {
		t.Fatal("no visit")
	}
	r.d.Page(botclient.NpcHtmlMessage{ObjectID: makerObj + 1})
	if r.d.v.Opened() {
		t.Error("another NPC's page opened the visit")
	}
	r.d.Teleported()
	if r.d.Active() || !r.d.retryAt.IsZero() {
		t.Errorf("active %v retry %v, want the visit ended with no back-off", r.d.Active(), r.d.retryAt)
	}
}

// TestWants holds the dyes the shop buys: the dyes of the symbols the bot pays next, bought
// whole, with the fee of those symbols and of the removals ahead of them as each row's
// Keep; a symbol it cannot pay in full is not bought for, nor one whose dye no merchant
// sells.
func TestWants(t *testing.T) {
	tests := []struct {
		name         string
		class, slots int32
		worn         []botclient.WornSymbol
		items        []botclient.Item
		want         []needs.Want
	}{
		{
			name: "both symbols", class: 1, slots: 2, items: []botclient.Item{adena(rich)},
			want: []needs.Want{
				{Row: needs.Row{Item: dyeStr, Count: 10}, Tier: needs.TierGear, Whole: true, Keep: 74000},
				{Row: needs.Row{Item: dyeDex, Count: 10}, Tier: needs.TierGear, Whole: true, Keep: 74000},
			},
		},
		{
			name: "the dyes carried are not bought again", class: 1, slots: 2, items: []botclient.Item{adena(rich), dye(200, dyeStr, 4)},
			want: []needs.Want{
				{Row: needs.Row{Item: dyeStr, Count: 6}, Tier: needs.TierGear, Whole: true, Keep: 74000},
				{Row: needs.Row{Item: dyeDex, Count: 10}, Tier: needs.TierGear, Whole: true, Keep: 74000},
			},
		},
		{
			name: "only the symbol it can pay", class: 1, slots: 2, items: []botclient.Item{adena(37000 + 10*dyePrice)},
			want: []needs.Want{{Row: needs.Row{Item: dyeStr, Count: 10}, Tier: needs.TierGear, Whole: true, Keep: 37000}},
		},
		{name: "nothing it can pay", class: 1, slots: 2, items: []botclient.Item{adena(37000)}},
		{
			name: "a removal's fee ahead of the symbols", class: 8, slots: 3, worn: []botclient.WornSymbol{{SymbolID: 1, Active: 0}},
			items: []botclient.Item{adena(rich)},
		},
		{name: "a dye no merchant sells", class: 11, slots: 2, items: []botclient.Item{adena(rich)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, tt.slots, tt.worn, tt.items...)
			got := r.d.Wants()
			if len(got) != len(tt.want) {
				t.Fatalf("wants = %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("want %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
	t.Run("no travel map", func(t *testing.T) {
		r := newRig(t, 1, 2, nil, adena(rich))
		r.cfg.Travel = nil
		if got := r.d.Wants(); got != nil {
			t.Errorf("wants = %+v with no map", got)
		}
	})
}

// TestPlannedDye holds the shop's keep hook: the dye of a symbol the bot draws next is
// kept until it is drawn; any other template is not, and asks no plan.
func TestPlannedDye(t *testing.T) {
	r := newRig(t, 1, 2, []botclient.WornSymbol{{SymbolID: 1, Active: 1}}, adena(rich))
	calls := 0
	build := r.d.d.Build
	r.d.d.Build = func() facts.Build { calls++; return build() }
	if !r.d.PlannedDye(dyeDex) {
		t.Error("the dye of symbol 6, drawn next, is not kept")
	}
	if r.d.PlannedDye(dyeStr) {
		t.Error("the dye of symbol 1, worn, is kept")
	}
	calls = 0
	for _, id := range []int32{57, 1060, dyeNone + 1000} {
		if r.d.PlannedDye(id) {
			t.Errorf("template %d is kept as a planned dye", id)
		}
	}
	if calls != 0 {
		t.Errorf("a template that is no dye asked the plan %d times: the keep set, the gear floor and the plan recurse", calls)
	}
}

// TestErrand holds the visit as the errand the kernel holds: named, a town errand, holding
// the visit while it runs; Drop ends it with no back-off.
func TestErrand(t *testing.T) {
	r := newRig(t, 1, 2, nil, adena(rich), dye(200, dyeStr, 10))
	e := r.d.Errand()
	if e.Name() != "dyes" || !e.Town() || e.Active() || len(e.Visits()) != 0 {
		t.Fatalf("idle errand %q town %v active %v visits %d", e.Name(), e.Town(), e.Active(), len(e.Visits()))
	}
	r.makerInSight()
	r.rule(t0.Add(time.Second))
	if !e.Active() || len(e.Visits()) != 1 || e.Visits()[0].NPCID() != makerNPC {
		t.Fatalf("errand under way: active %v visits %v", e.Active(), e.Visits())
	}
	e.Drop()
	if e.Active() || !r.d.retryAt.IsZero() || r.d.asked != botclient.ActHold {
		t.Errorf("after Drop active %v retry %v asked %v", e.Active(), r.d.retryAt, r.d.asked)
	}
}
