package crafting

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The book's recipe the workshop deletes to make room for the scroll's.
const victim int32 = 1

// roomScript is the workshop's side of a deletion: what Room answers and what Forgot was told.
type roomScript struct {
	victim int32
	ok     bool
	asked  int
	told   []bool
}

// forgetter is a learner carrying the scroll, its pages known, whose workshop answers room.
func forgetter(t *testing.T, room *roomScript, scrolls ...int32) *rig {
	t.Helper()
	script := &learnScript{scrolls: scrolls}
	r := newLearner(t, script, ssdScrollIt)
	h := r.c.Hooks()
	h.WorkshopRoom = func(scroll int32) (int32, bool, bool) {
		if scroll != ssdScroll {
			t.Fatalf("room asked for scroll %d, want %d", scroll, ssdScroll)
		}
		room.asked++
		return room.victim, true, room.ok
	}
	h.WorkshopForgot = func(v, scroll int32, gone bool) {
		if v != victim || scroll != ssdScroll {
			t.Fatalf("told of recipe %d for scroll %d", v, scroll)
		}
		room.told = append(room.told, gone)
	}
	return r
}

// deleting are the steps up to the deletion's frame: the two page opens, then the destroy in place
// of the scroll's use.
func deleting() []step {
	ss := openBookSteps(0)
	ss[len(ss)-1] = step{
		name: "delete first", at: 3 * time.Second,
		events:   []Event{botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{victim}}},
		wantRule: "recipe", wantKind: botclient.ActRecipeBook, wantPayload: botwire.EncodeRequestRecipeBookDestroy(victim),
	}
	return ss
}

func page(recipes ...int32) Event {
	return botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: recipes}
}

// TestForgetThenLearn (#1614): the scroll in the bag, the recipe is deleted, the page without it
// comes, and only then is the scroll used: one deletion for one learn.
func TestForgetThenLearn(t *testing.T) {
	room := &roomScript{victim: victim, ok: true}
	r := forgetter(t, room, ssdScroll)
	r.steps(deleting()...)
	r.steps(
		step{name: "wait for the page", at: 4 * time.Second},
		step{name: "the common page is not the answer", at: 4500 * time.Millisecond, events: []Event{botclient.RecipeBookItemList{MaxMP: 100}}},
		step{
			name: "gone: use the scroll", at: 5 * time.Second, events: []Event{page()},
			wantRule: "recipe", wantKind: botclient.ActUseItem, wantPayload: botwire.EncodeUseItem(ssdScrollIt.ObjectID),
		},
		step{name: "learned", at: 6 * time.Second, events: []Event{
			botclient.SystemMessage{ID: msgS1Added},
			botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: ssdScrollIt}}},
			page(ssdRecipe),
		}},
	)
	if got := r.c.learn.last; got.Outcome != botclient.LearnDone || got.Added != ssdRecipe {
		t.Fatalf("last = %+v, want recipe %d learned", got, ssdRecipe)
	}
	if room.asked != 1 || !slices.Equal(room.told, []bool{true}) {
		t.Fatalf("asked %d, told %v, want one ask and one gone", room.asked, room.told)
	}
}

// TestForgetRefused (#1614): the store's lock and a page still holding the recipe end the attempt,
// release the hold and send nothing more until learnRetry; an unanswered deletion does so without
// releasing it, the server may have done it.
func TestForgetRefused(t *testing.T) {
	for _, tt := range []struct {
		name    string
		answer  []Event
		outcome botclient.LearnOutcome
		told    []bool
	}{
		{name: "the manufacture store is open", answer: []Event{botclient.SystemMessage{ID: msgCantAlterRecipeBook}}, outcome: botclient.LearnRefused, told: []bool{false}},
		{name: "reported deleted, still there", answer: []Event{page(victim)}, outcome: botclient.LearnRefused, told: []bool{false}},
		{name: "no answer", outcome: botclient.LearnTimeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			room := &roomScript{victim: victim, ok: true}
			// A second scroll named: nothing of it may go out before learnRetry.
			r := forgetter(t, room, ssdScroll, ssdScroll)
			r.steps(deleting()...)
			end := 3*time.Second + recipeReplyTimeout
			r.steps(step{name: "the answer", at: 4 * time.Second, events: tt.answer}, step{name: "the timeout", at: end})
			if got := r.c.learn.last; got.Outcome != tt.outcome {
				t.Fatalf("last = %+v, want outcome %v", got, tt.outcome)
			}
			if !slices.Equal(room.told, tt.told) {
				t.Fatalf("told %v, want %v", room.told, tt.told)
			}
			for _, d := range []time.Duration{time.Millisecond, time.Second, 3 * time.Second} {
				r.steps(step{name: "held", at: end + d})
				if rule, a := r.decide(at(end + d)); a.Kind() != botclient.ActHold {
					t.Fatalf("%v after the end: %q sends % x", d, rule, a.Payload())
				}
			}
		})
	}
}

// TestForgetNoRoom (#1614): a full page with nothing to delete uses no scroll, and the attempt
// is no lasting refusal of it.
func TestForgetNoRoom(t *testing.T) {
	room := &roomScript{}
	r := forgetter(t, room, ssdScroll)
	ss := openBookSteps(0)
	r.steps(ss[:len(ss)-1]...)
	r.feed(at(3*time.Second), page(victim))
	if rule, a := r.decide(at(3 * time.Second)); a.Kind() != botclient.ActHold {
		t.Fatalf("%q sends % x, want nothing", rule, a.Payload())
	}
	if got := r.c.learn.last; got.Outcome != botclient.LearnRefused || got.Msg != 0 {
		t.Fatalf("last = %+v, want refused with no message", got)
	}
	if len(room.told) != 0 {
		t.Fatalf("told %v of a deletion never asked for", room.told)
	}
}

// TestForgetLateAnswer (#1614): a deletion answered after recipeReplyTimeout is still told once, and
// the next attempt uses the scroll in the freed place with no other deletion. A page of the other
// kind, or one that still holds the recipe, tells nothing.
func TestForgetLateAnswer(t *testing.T) {
	room := &roomScript{victim: victim, ok: true}
	r := forgetter(t, room, ssdScroll, ssdScroll)
	r.steps(deleting()...)
	end := 3*time.Second + recipeReplyTimeout
	r.steps(step{name: "the timeout", at: end})
	r.feed(at(end+time.Second), botclient.RecipeBookItemList{MaxMP: 100})
	r.feed(at(end+time.Second), page(victim))
	if len(room.told) != 0 {
		t.Fatalf("told %v with no page that lacks the recipe", room.told)
	}
	r.feed(at(end+2*time.Second), page())
	r.feed(at(end+3*time.Second), page())
	if !slices.Equal(room.told, []bool{true}) {
		t.Fatalf("told %v, want one gone", room.told)
	}
	// The workshop names none: the page has a place.
	room.victim = 0
	r.steps(step{
		name: "use the scroll", at: end + learnRetry,
		wantRule: "recipe", wantKind: botclient.ActUseItem, wantPayload: botwire.EncodeUseItem(ssdScrollIt.ObjectID),
	})
}

// TestForgetAskedAgain (#1614): a deletion with no answer that the next attempt asks again is told
// once, by the page that answers it.
func TestForgetAskedAgain(t *testing.T) {
	room := &roomScript{victim: victim, ok: true}
	r := forgetter(t, room, ssdScroll, ssdScroll)
	r.steps(deleting()...)
	end := 3*time.Second + recipeReplyTimeout
	r.steps(
		step{name: "the timeout", at: end},
		step{
			name: "asked again", at: end + learnRetry,
			wantRule: "recipe", wantKind: botclient.ActRecipeBook, wantPayload: botwire.EncodeRequestRecipeBookDestroy(victim),
		},
		step{
			name: "gone: use the scroll", at: end + learnRetry + time.Second, events: []Event{page()},
			wantRule: "recipe", wantKind: botclient.ActUseItem, wantPayload: botwire.EncodeUseItem(ssdScrollIt.ObjectID),
		},
	)
	if !slices.Equal(room.told, []bool{true}) {
		t.Fatalf("told %v, want one gone", room.told)
	}
}
