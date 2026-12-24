package crafting

import (
	"bytes"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// learnScript names scrolls one per ask and records what each ask saw.
type learnScript struct {
	scrolls []int32
	seen    []botclient.LearnResult
}

func (s *learnScript) learn(_ *botclient.World, last botclient.LearnResult, _ time.Time) int32 {
	s.seen = append(s.seen, last)
	if len(s.scrolls) == 0 {
		return 0
	}
	id := s.scrolls[0]
	s.scrolls = s.scrolls[1:]
	return id
}

// newLearner is a crafter whose book is not known yet, carrying items, that learns the
// scrolls script names.
func newLearner(t testing.TB, script *learnScript, items ...Item) *rig {
	t.Helper()
	r := newRigWith(t, rigOpts{noBook: true}, items...)
	r.cfg.Persona.Recipes.Learn = script.learn
	return r
}

// step is one step of a bot that learns recipes: events in, a decision through the rows, the
// send; wantRule "" asserts nothing of the frame.
type step struct {
	name        string
	at          time.Duration
	setup       func(r *rig)
	events      []Event
	wantRule    string
	wantKind    botclient.ActionKind
	wantPayload []byte
}

func (r *rig) steps(ss ...step) {
	r.t.Helper()
	for _, st := range ss {
		now := at(st.at)
		if st.setup != nil {
			st.setup(r)
		}
		r.feed(now, st.events...)
		rule, a := r.run(now)
		if st.wantRule == "" {
			// No frame is asserted: a step that only passes time or feeds events.
			continue
		}
		if rule != st.wantRule || a.Kind() != st.wantKind || st.wantPayload != nil && !bytes.Equal(a.Payload(), st.wantPayload) {
			r.t.Fatalf("%s: decide = %q %d % x, want %q %d % x", st.name, rule, a.Kind(), a.Payload(), st.wantRule, st.wantKind, st.wantPayload)
		}
	}
}

// openBookSteps opens the empty common page, then the dwarven page, holding recipe 1, from
// start.
func openBookSteps(start time.Duration) []step {
	return []step{
		{name: "open the common page", at: start, wantRule: "recipe", wantKind: botclient.ActRecipeBook, wantPayload: botwire.EncodeRequestRecipeBookOpen(false)},
		{name: "wait for the page", at: start + time.Second},
		{
			name: "open the dwarven page", at: start + 2*time.Second,
			events:   []Event{botclient.RecipeBookItemList{MaxMP: 100, Recipes: []int32{}}},
			wantRule: "recipe", wantKind: botclient.ActRecipeBook, wantPayload: botwire.EncodeRequestRecipeBookOpen(true),
		},
		{
			name: "use the scroll", at: start + 3*time.Second,
			events:   []Event{botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{1}}},
			wantRule: "recipe", wantKind: botclient.ActUseItem, wantPayload: botwire.EncodeUseItem(ssdScrollIt.ObjectID),
		},
	}
}

func TestLearnRecipe(t *testing.T) {
	script := &learnScript{scrolls: []int32{ssdScroll}}
	r := newLearner(t, script, ssdScrollIt)
	r.steps(openBookSteps(0)...)
	r.steps(
		step{name: "wait for the answer", at: 4 * time.Second},
		step{
			name: "learned", at: 5 * time.Second,
			events: []Event{
				botclient.SystemMessage{ID: msgS1Added},
				botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: ssdScrollIt}}},
				botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{1, ssdRecipe}},
			},
		},
	)
	want := botclient.LearnResult{Scroll: ssdScroll, Outcome: botclient.LearnDone, Added: ssdRecipe, At: at(5 * time.Second)}
	if r.c.learn.last != want {
		t.Fatalf("last = %+v, want %+v", r.c.learn.last, want)
	}
	if !r.w.Recipes.Has(ssdRecipe) || !r.w.Recipes.Has(1) || r.w.Recipes.MaxMP != 100 {
		t.Fatalf("book = %+v, want recipes 1 and %d", r.w.Recipes, ssdRecipe)
	}
	// A learned recipe asks for the next scroll at once.
	if got := script.seen[len(script.seen)-1]; got != want {
		t.Fatalf("Learn saw %+v, want %+v", got, want)
	}
}

// TestLearnRecipeSubclass: the server spends the scroll and says it was added, but a
// subclass's book stays the base class's.
func TestLearnRecipeSubclass(t *testing.T) {
	script := &learnScript{scrolls: []int32{ssdScroll}}
	r := newLearner(t, script, ssdScrollIt)
	r.steps(openBookSteps(0)...)
	r.steps(step{
		name: "added, page unchanged", at: 4 * time.Second,
		events: []Event{botclient.SystemMessage{ID: msgS1Added}, botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{1}}},
	})
	if got := r.c.learn.last; got.Outcome != botclient.LearnDone || got.Added != 0 {
		t.Fatalf("last = %+v, want done with nothing added", got)
	}
}

// TestLearnRecipeRefused ends the attempt at each refusal, with no page after it, and waits
// learnRetry before the next.
func TestLearnRecipeRefused(t *testing.T) {
	for _, msg := range learnRefusals {
		t.Run(strconv.Itoa(int(msg)), func(t *testing.T) {
			script := &learnScript{scrolls: []int32{ssdScroll, ssdScroll}}
			r := newLearner(t, script, ssdScrollIt)
			r.steps(openBookSteps(0)...)
			r.steps(
				step{name: "refused", at: 4 * time.Second, events: []Event{botclient.SystemMessage{ID: msg}}},
				step{name: "no retry before learnRetry", at: 4*time.Second + learnRetry - time.Millisecond},
				step{
					name: "retry due", at: 4*time.Second + learnRetry,
					wantRule: "recipe", wantKind: botclient.ActUseItem, wantPayload: botwire.EncodeUseItem(ssdScrollIt.ObjectID),
				},
			)
			want := botclient.LearnResult{Scroll: ssdScroll, Outcome: botclient.LearnRefused, Msg: msg, At: at(4 * time.Second)}
			if got := script.seen[len(script.seen)-1]; got != want {
				t.Fatalf("Learn saw %+v, want %+v", got, want)
			}
		})
	}
}

func TestLearnRecipeTimeout(t *testing.T) {
	script := &learnScript{scrolls: []int32{ssdScroll}}
	r := newLearner(t, script, ssdScrollIt)
	r.steps(openBookSteps(0)...)
	r.steps(
		// A message of no attempt, and a page with no S1Added, end nothing.
		step{
			name: "still waiting", at: 3*time.Second + recipeReplyTimeout - time.Millisecond,
			events: []Event{botclient.SystemMessage{ID: msgItemMixingFailed}, botclient.RecipeBookItemList{Dwarven: true, Recipes: []int32{1}}},
		},
		step{name: "unanswered", at: 3*time.Second + recipeReplyTimeout},
	)
	want := botclient.LearnResult{Scroll: ssdScroll, Outcome: botclient.LearnTimeout, At: at(3*time.Second + recipeReplyTimeout)}
	if r.c.learn.last != want || !r.c.learn.retryAt.Equal(want.At.Add(learnRetry)) {
		t.Fatalf("last = %+v retry %v, want %+v", r.c.learn.last, r.c.learn.retryAt, want)
	}
}

// TestLearnRecipeBookOpen ends the attempt when a page never comes or the server refuses the
// open while the bot casts.
func TestLearnRecipeBookOpen(t *testing.T) {
	tests := []struct {
		name   string
		events []Event
		at     time.Duration
		want   botclient.LearnResult
	}{
		{"unanswered", nil, recipeReplyTimeout, botclient.LearnResult{Scroll: ssdScroll, Outcome: botclient.LearnTimeout, At: at(recipeReplyTimeout)}},
		{
			"casting",
			[]Event{botclient.SystemMessage{ID: msgNoRecipeBookWhileCasting}},
			time.Second,
			botclient.LearnResult{Scroll: ssdScroll, Outcome: botclient.LearnRefused, Msg: msgNoRecipeBookWhileCasting, At: at(time.Second)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := &learnScript{scrolls: []int32{ssdScroll}}
			r := newLearner(t, script, ssdScrollIt)
			r.steps(
				step{name: "open", at: 0, wantRule: "recipe", wantKind: botclient.ActRecipeBook},
				step{name: "still waiting", at: tt.at - time.Millisecond},
				step{name: "ended", at: tt.at, events: tt.events},
			)
			if r.c.learn.last != tt.want || r.w.Recipes.CommonKnown {
				t.Fatalf("last = %+v, want %+v", r.c.learn.last, tt.want)
			}
		})
	}
}

// TestLearnRecipeNotDue sends nothing with no scroll carried, in combat, or with no Learn
// hook.
func TestLearnRecipeNotDue(t *testing.T) {
	t.Run("no scroll", func(t *testing.T) {
		script := &learnScript{scrolls: []int32{ssdScroll}}
		r := newLearner(t, script)
		r.steps(step{name: "nothing", at: 0})
		if got := r.c.learn.last; got.Outcome != botclient.LearnNoScroll || got.Scroll != ssdScroll {
			t.Fatalf("last = %+v, want no scroll", got)
		}
	})
	t.Run("combat", func(t *testing.T) {
		script := &learnScript{scrolls: []int32{ssdScroll}}
		r := newLearner(t, script, ssdScrollIt)
		r.w.Self.InCombat = true
		if rule, a := r.decide(t0); rule == "recipe" || a.Kind() != botclient.ActHold || len(script.seen) != 0 {
			t.Fatalf("decide = %q %d, asked %d; want no attempt in combat", rule, a.Kind(), len(script.seen))
		}
	})
	t.Run("no hook", func(t *testing.T) {
		r := newLearner(t, &learnScript{}, ssdScrollIt)
		r.cfg.Persona.Recipes.Learn = nil
		if rule, _ := r.decide(t0); rule == "recipe" {
			t.Fatal("learned with no Learn hook")
		}
	})
	t.Run("the workshop's scroll", func(t *testing.T) {
		r := newLearner(t, &learnScript{}, ssdScrollIt)
		var last botclient.LearnResult
		r.c.Hooks().WorkshopLearn = func(l botclient.LearnResult) int32 { last = l; return ssdScroll }
		if rule, a := r.decide(t0); rule != "recipe" || a.Kind() != botclient.ActRecipeBook || last != (botclient.LearnResult{}) {
			t.Fatalf("decide = %q %d, last %+v; want the workshop's attempt", rule, a.Kind(), last)
		}
	})
	t.Run("the plan's scroll first", func(t *testing.T) {
		script := &learnScript{scrolls: []int32{ssdScroll}}
		r := newLearner(t, script, ssdScrollIt)
		r.c.c.learn = []int32{ssdScroll}
		if rule, a := r.decide(t0); rule != "recipe" || a.Kind() != botclient.ActRecipeBook || len(script.seen) != 0 || len(r.c.c.learn) != 0 {
			t.Fatalf("decide = %q %d, asked %d, plan's %v; want the plan's scroll taken, Learn not asked", rule, a.Kind(), len(script.seen), r.c.c.learn)
		}
	})
}

// learnView is the part of an attempt the steps check.
type learnView struct {
	scroll               int32
	opening, used, added bool
	waitUntil            time.Time
}

func viewLearn(e *recipeLearn) learnView {
	return learnView{scroll: e.scroll, opening: e.opening, used: e.used, added: e.added, waitUntil: e.waitUntil}
}

// recipeCraftStep is one step of a crafter that learns a recipe scroll while its craft row
// may want the book too (#652): events in, a decision through the rows, the send, then the
// attempt's state.
type recipeCraftStep struct {
	name   string
	at     time.Duration
	setup  func(r *rig)
	events []Event
	// wantRule and wantBook, when wantBook is set, are the rule that opens the book and the
	// exact open; a nil wantBook wants no book open.
	wantRule string
	wantBook []byte
	// wantLearn is the attempt after the send.
	wantLearn learnView
}

func runRecipeCraftSteps(t *testing.T, r *rig, steps []recipeCraftStep) {
	t.Helper()
	for _, st := range steps {
		now := at(st.at)
		if st.setup != nil {
			st.setup(r)
		}
		r.feed(now, st.events...)
		rule, a := r.decide(now)
		switch {
		case st.wantBook == nil && a.Kind() == botclient.ActRecipeBook:
			t.Fatalf("%s: rule %q opens the book % x, want no open", st.name, rule, a.Payload())
		case st.wantBook != nil && (rule != st.wantRule || a.Kind() != botclient.ActRecipeBook || !bytes.Equal(a.Payload(), st.wantBook)):
			t.Fatalf("%s: decide = rule %q action %d % x, want rule %q open % x", st.name, rule, a.Kind(), a.Payload(), st.wantRule, st.wantBook)
		}
		if a.Kind() != botclient.ActHold {
			r.send(a, now)
		}
		if got := viewLearn(&r.c.learn); got != st.wantLearn {
			t.Fatalf("%s: attempt = %+v, want %+v (last %+v)", st.name, got, st.wantLearn, r.c.learn.last)
		}
	}
}

// TestRecipeCraftRowDuringAttempt pins #652: while the recipe errand waits for its page, the
// craft row's check (due, in a clan, the book not known) opens no page of its own, so the
// attempt's open, its timeout and its end stay the errand's.
func TestRecipeCraftRowDuringAttempt(t *testing.T) {
	r := newLearner(t, &learnScript{scrolls: []int32{ssdScroll}}, ssdScrollIt)
	opening := func(at time.Duration) learnView {
		return learnView{scroll: ssdScroll, opening: true, waitUntil: t0.Add(at + recipeReplyTimeout)}
	}
	runRecipeCraftSteps(t, r, []recipeCraftStep{
		{name: "errand opens the common page", wantRule: "recipe", wantBook: botwire.EncodeRequestRecipeBookOpen(false), wantLearn: opening(0)},
		{name: "craft check due: no open while the errand waits", at: time.Second, wantLearn: opening(0)},
		{
			name: "errand's page: errand opens the dwarven page", at: 2 * time.Second,
			events:   []Event{botclient.RecipeBookItemList{MaxMP: 100, Recipes: []int32{}}},
			wantRule: "recipe", wantBook: botwire.EncodeRequestRecipeBookOpen(true), wantLearn: opening(2 * time.Second),
		},
		{name: "craft check still due: no open", at: 3 * time.Second, wantLearn: opening(2 * time.Second)},
		{
			name: "dwarven page: errand uses the scroll", at: 4 * time.Second,
			events:    []Event{botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{}}},
			wantRule:  "recipe",
			wantLearn: learnView{scroll: ssdScroll, used: true, waitUntil: at(4*time.Second + recipeReplyTimeout)},
		},
	})
}

// TestRecipeCraftRowKarmaMidAttempt: karma gained while the errand waits for its page skips
// the recipe row (a karma row), so nothing ends the attempt; the craft check holds only until
// the errand's open times out, then opens its page.
func TestRecipeCraftRowKarmaMidAttempt(t *testing.T) {
	r := newLearner(t, &learnScript{scrolls: []int32{ssdScroll}}, ssdScrollIt)
	opening := learnView{scroll: ssdScroll, opening: true, waitUntil: t0.Add(recipeReplyTimeout)}
	runRecipeCraftSteps(t, r, []recipeCraftStep{
		{name: "errand opens the common page", wantRule: "recipe", wantBook: botwire.EncodeRequestRecipeBookOpen(false), wantLearn: opening},
		{
			name: "karma: craft check waits for the errand's open", at: time.Second,
			setup:     func(r *rig) { r.w.Self.Karma = 100 },
			wantLearn: opening,
		},
		{name: "still within the errand's timeout", at: recipeReplyTimeout - time.Millisecond, wantLearn: opening},
		{
			name: "errand's open timed out: craft row opens its page", at: recipeReplyTimeout,
			wantRule: "craft", wantBook: botwire.EncodeRequestRecipeBookOpen(true), wantLearn: opening,
		},
	})
}

// TestRecipeCraftRowOpenBeforeAttempt: a craft row open in flight when an attempt starts
// holds the errand's open until it is answered or timed out, so its answer, the page or the
// refusal while casting, does not end the attempt or stand for the errand's page.
func TestRecipeCraftRowOpenBeforeAttempt(t *testing.T) {
	answers := []struct {
		name string
		ev   Event
	}{
		{"page", botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{}}},
		{"refused while casting", botclient.SystemMessage{ID: msgNoRecipeBookWhileCasting}},
	}
	for _, ans := range answers {
		t.Run(ans.name, func(t *testing.T) {
			script := &learnScript{}
			r := newLearner(t, script, ssdScrollIt)
			waiting := learnView{scroll: ssdScroll}
			runRecipeCraftSteps(t, r, []recipeCraftStep{
				{name: "craft row opens the dwarven page", wantRule: "craft", wantBook: botwire.EncodeRequestRecipeBookOpen(true)},
				{
					name: "attempt starts: the errand waits for the craft row's open", at: time.Second,
					setup:     func(*rig) { script.scrolls = []int32{ssdScroll} },
					wantLearn: waiting,
				},
				{name: "craft row's answer ends nothing", at: 2 * time.Second, events: []Event{ans.ev}, wantLearn: waiting},
				{name: "still within the craft row's timeout", at: recipeReplyTimeout - time.Millisecond, wantLearn: waiting},
				{
					name: "errand opens the common page", at: recipeReplyTimeout,
					wantRule: "recipe", wantBook: botwire.EncodeRequestRecipeBookOpen(false),
					wantLearn: learnView{scroll: ssdScroll, opening: true, waitUntil: at(2 * recipeReplyTimeout)},
				},
			})
		})
	}
}

// TestRecipeLearnSentOwnOpen: the attempt's hook takes the errand's own book open only;
// another row's open changes nothing, and the scroll's use is told by its template.
func TestRecipeLearnSentOwnOpen(t *testing.T) {
	waiting := recipeLearn{scroll: ssdScroll, opening: true, waitUntil: t0.Add(recipeReplyTimeout)}
	now := t0.Add(time.Second)
	var other Action
	other.SetKind(botclient.ActUseItem)
	other.SetItem(ssdScroll + 1)
	tests := []struct {
		name  string
		start recipeLearn
		a     Action
		want  learnView
	}{
		{"craft row's open while waiting", waiting, recipeBookAction(true), viewLearn(&waiting)},
		{"craft row's open between steps", recipeLearn{scroll: ssdScroll}, recipeBookAction(false), learnView{scroll: ssdScroll}},
		{
			"errand's own open",
			recipeLearn{scroll: ssdScroll},
			learnBookAction(false),
			learnView{scroll: ssdScroll, opening: true, waitUntil: now.Add(recipeReplyTimeout)},
		},
		{"errand's open with no attempt", recipeLearn{}, learnBookAction(true), learnView{}},
		{"another item's use", recipeLearn{scroll: ssdScroll}, other, learnView{scroll: ssdScroll}},
		{
			"the scroll's use",
			recipeLearn{scroll: ssdScroll},
			useItemAction(ssdScrollIt),
			learnView{scroll: ssdScroll, used: true, waitUntil: now.Add(recipeReplyTimeout)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.c.learn = tt.start
			r.c.LearnSent(tt.a, now)
			if got := viewLearn(&r.c.learn); got != tt.want {
				t.Fatalf("attempt = %+v, want %+v", got, tt.want)
			}
		})
	}
	// The scroll's use takes the book as it stood then, to tell what the page adds.
	r := newRig(t)
	r.c.learn = recipeLearn{scroll: ssdScroll}
	r.c.LearnSent(useItemAction(ssdScrollIt), now)
	if !slices.Equal(r.c.learn.before.Dwarven, []int32{steelRecipe}) {
		t.Fatalf("book at the use = %+v, want the world's", r.c.learn.before)
	}
}

// TestCraftFailure tells the system messages ahead of RecipeItemMakeInfo status 0 apart; the
// success messages and the consumed notices tell none.
func TestCraftFailure(t *testing.T) {
	tests := []struct {
		msg  int32
		want botclient.CraftFailure
	}{
		{msgItemMixingFailed, botclient.CraftMixingFailed},
		{msgMissingS2S1ToCreate, botclient.CraftMissingMaterial},
		{msgNotEnoughMP, botclient.CraftNotEnoughMP},
		{msgCantOperateStoreDuringCombat, botclient.CraftInCombat},
		{301, botclient.CraftFailNone}, // S2S1Disappeared
		{302, botclient.CraftFailNone}, // S1Disappeared
		{53, botclient.CraftFailNone},  // EarnedS2S1S
		{54, botclient.CraftFailNone},  // EarnedItemS1
		{msgS1Added, botclient.CraftFailNone},
	}
	for _, tt := range tests {
		if got := craftFailure(tt.msg); got != tt.want {
			t.Errorf("craftFailure(%d) = %d, want %d", tt.msg, got, tt.want)
		}
	}
}

// TestCraftGate spaces crafts CraftGap apart, clear of the server's ManufactureDelay (300 ms),
// inside which a craft is dropped in silence; a book open passes no reuse gate.
func TestCraftGate(t *testing.T) {
	a := craftAction(20)
	if !bytes.Equal(a.Payload(), []byte{0xaf, 20, 0, 0, 0}) || a.Item() != 20 {
		t.Fatalf("craftAction = payload % x item %d", a.Payload(), a.Item())
	}
	if botclient.CraftGap < 300*time.Millisecond {
		t.Fatalf("CraftGap %v is inside the server's ManufactureDelay", botclient.CraftGap)
	}
	if recipeBookAction(true).Gate() != (Action{}).Gate() {
		t.Fatal("a book open passes a reuse gate")
	}
	p := botclient.NewPacer(t0)
	tries := []struct {
		at   time.Duration
		want bool
	}{{0, true}, {botclient.CraftGap - time.Millisecond, false}, {botclient.CraftGap, true}, {botclient.CraftGap + time.Millisecond, false}}
	for _, tr := range tries {
		now := at(tr.at)
		if got := p.Allow(a.Gate(), now); got != tr.want {
			t.Fatalf("allow(craft) at %v = %v, want %v", tr.at, got, tr.want)
		}
		if tr.want {
			p.Sent(a.Gate(), now)
		}
	}
}
