package botclient_test

// The recipe learning's specs (docs/new-brain.md section 2, package crafting,
// rule recipe): a bot that carries a recipe scroll opens the pages of its
// recipe book it does not know, uses the scroll once and takes the server's
// answer, seen from outside. RequestRecipeBookOpen has no decoder in the suite
// and is compared raw with the encoder's bytes (see gearFrame); the scroll's
// UseItem is decoded.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The recipe specs' cast: the scroll of Soulshot (D-grade), the object it is
// carried as, the recipe it teaches, and the rule that writes the frames.
const (
	recipeRule              = "recipe"
	recipeScrollTmpl  int32 = 1804
	recipeScrollObj   int32 = 300
	recipeSoulshotRcp int32 = 20
	recipeKnownRcp    int32 = 1
	// recipeBeforeRetry is a wait inside the 10 s retry gap after a refusal,
	// recipeRetry one that is past it. An attempt that timed out waited
	// the 5 s reply timeout first: recipeBeforeRetryLate is inside the
	// retry gap of that, 15 s after the frame.
	recipeBeforeRetry     = 8 * time.Second
	recipeBeforeRetryLate = 12 * time.Second
	recipeRetry           = 6 * time.Second
)

// recipeLog is what Persona.Recipes.Learn is asked: it names the scroll until
// an attempt ended as learned, and keeps what each ask saw.
type recipeLog struct {
	scroll int32
	asked  []botclient.LearnResult
}

func (l *recipeLog) learn(_ *botclient.World, last botclient.LearnResult, _ time.Time) int32 {
	l.asked = append(l.asked, last)
	if last.Outcome == botclient.LearnDone {
		return 0
	}
	return l.scroll
}

// last is what the latest ask saw: the end of the last attempt.
func (l *recipeLog) last() botclient.LearnResult {
	if len(l.asked) == 0 {
		return botclient.LearnResult{}
	}
	return l.asked[len(l.asked)-1]
}

// recipeBot is a fighter carrying the Soulshot scroll (and the items given)
// that learns the scroll the log names, with the pages of its book it is
// told of in the burst.
func recipeBot(t *testing.T, l *recipeLog, burst ...botclient.Event) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Recipes.Learn = l.learn
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{
		me(0, 10, 0),
		botclient.ItemList{Items: []botclient.Item{{ObjectID: recipeScrollObj, TemplateID: recipeScrollTmpl, Count: 1, Category: 5, SubCategory: 5}}},
	}, burst...)...)
	return s
}

// recipeCommon and recipeDwarven are the two pages of the book: an empty common
// page, and the dwarven page holding the given
// recipes, as the server answers an open of each.
func recipeCommon() botclient.RecipeBookItemList { return botclient.RecipeBookItemList{MaxMP: 100} }

func recipeDwarven(recipes ...int32) botclient.RecipeBookItemList {
	return botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: recipes}
}

// recipeOpens plays s through the two opens of an unknown book: the common
// page, then the dwarven page, each one frame the server answers.
func (s *spec) recipeOpens() {
	s.t.Helper()
	s.gearWantRaw(recipeRule, time.Minute, botwire.EncodeRequestRecipeBookOpen(false))
	s.feed(recipeCommon())
	s.gearWantRaw(recipeRule, time.Minute, botwire.EncodeRequestRecipeBookOpen(true))
	s.feed(recipeDwarven(recipeKnownRcp))
}

// recipeUsed plays s on to the scroll's use, after the opens.
func (s *spec) recipeUsed() {
	s.t.Helper()
	s.recipeOpens()
	s.gearWantUse(recipeRule, time.Minute, recipeScrollObj)
}

// Features: crafting.
//
// A scroll is used once the bot knows both pages of its book, after one open
// of each, one frame per answer: the open of the next page waits for the
// page, and the scroll for the second page. The server's S1Added and the page
// with the new recipe end the attempt as learned, and Learn is asked again
// with it, to name none.
func TestSpecRecipeLearn(t *testing.T) {
	l := &recipeLog{scroll: recipeScrollTmpl}
	s := recipeBot(t, l)
	s.gearWantRaw(recipeRule, time.Minute, botwire.EncodeRequestRecipeBookOpen(false))
	s.gearQuiet(recipeRule, 4*time.Second)
	s.feed(recipeCommon())
	s.gearWantRaw(recipeRule, time.Minute, botwire.EncodeRequestRecipeBookOpen(true))
	s.gearQuiet(recipeRule, 4*time.Second)
	s.feed(recipeDwarven(recipeKnownRcp))
	s.gearWantUse(recipeRule, time.Minute, recipeScrollObj)
	s.gearQuiet(recipeRule, 4*time.Second)
	s.feed(botclient.SystemMessage{ID: 851},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: recipeScrollObj, TemplateID: recipeScrollTmpl}}}},
		recipeDwarven(recipeKnownRcp, recipeSoulshotRcp))
	s.gearQuiet(recipeRule, time.Minute)
	got := l.last()
	if got.Outcome != botclient.LearnDone || got.Scroll != recipeScrollTmpl || got.Added != recipeSoulshotRcp || got.Msg != 0 {
		t.Fatalf("last attempt = %+v, want the Soulshot recipe learned", got)
	}
}

// Features: crafting.
//
// A bot that knows both pages of its book at entry opens none: the scroll is
// used at once.
func TestSpecRecipeKnownBook(t *testing.T) {
	l := &recipeLog{scroll: recipeScrollTmpl}
	s := recipeBot(t, l, recipeCommon(), recipeDwarven(recipeKnownRcp))
	s.gearWantUse(recipeRule, time.Minute, recipeScrollObj)
}

// Features: crafting.
//
// A subclass's server spends the scroll and says it was added, but the page
// it sends is the base class's: the attempt is learned with no recipe added.
func TestSpecRecipeSubclass(t *testing.T) {
	l := &recipeLog{scroll: recipeScrollTmpl}
	s := recipeBot(t, l)
	s.recipeUsed()
	s.feed(botclient.SystemMessage{ID: 851}, recipeDwarven(recipeKnownRcp))
	s.gearQuiet(recipeRule, 15*time.Second)
	if got := l.last(); got.Outcome != botclient.LearnDone || got.Added != 0 {
		t.Fatalf("last attempt = %+v, want learned with none added", got)
	}
}

// Features: crafting.
//
// Each system message that refuses a scroll (the server's order in
// craft.Register: already in the book, no craft ability, a manufacture store
// open, Create Item too low, the page full) ends the attempt as refused with
// that message, and the same scroll is used again no sooner than the retry
// gap, never at the tick rate.
func TestSpecRecipeRefused(t *testing.T) {
	for _, tt := range []struct {
		name string
		msg  int32
	}{
		{"already registered", 840},
		{"no ability to craft", 1061},
		{"a store is open", 853},
		{"Create Item too low", 404},
		{"the page is full", 894},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := &recipeLog{scroll: recipeScrollTmpl}
			s := recipeBot(t, l)
			s.recipeUsed()
			s.feed(botclient.SystemMessage{ID: tt.msg})
			s.gearQuiet(recipeRule, recipeBeforeRetry)
			s.gearWantUse(recipeRule, recipeRetry, recipeScrollObj)
			if got := l.last(); got.Outcome != botclient.LearnRefused || got.Msg != tt.msg {
				t.Fatalf("Learn was asked with %+v, want the attempt refused with %d", got, tt.msg)
			}
		})
	}
}

// Features: crafting.
//
// A message that is not a refusal does not end the attempt: the bot waits for
// its answer as for silence, the server's way of refusing a scroll whose
// recipe it does not load, and the attempt ends as a timeout, to be tried
// again after the retry gap.
func TestSpecRecipeTimeout(t *testing.T) {
	for _, tt := range []struct {
		name  string
		reply []botclient.Event
	}{
		{"silence", nil},
		{"a message that is no refusal", []botclient.Event{botclient.SystemMessage{ID: 109}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := &recipeLog{scroll: recipeScrollTmpl}
			s := recipeBot(t, l)
			s.recipeUsed()
			s.feed(tt.reply...)
			s.gearQuiet(recipeRule, recipeBeforeRetryLate)
			s.gearWantUse(recipeRule, recipeRetry, recipeScrollObj)
			if got := l.last(); got.Outcome != botclient.LearnTimeout {
				t.Fatalf("Learn was asked with %+v, want the attempt timed out", got)
			}
		})
	}
}

// Features: crafting.
//
// A book open the server refuses while the bot casts ends the attempt as
// refused with that message, before any scroll is used.
func TestSpecRecipeOpenRefused(t *testing.T) {
	l := &recipeLog{scroll: recipeScrollTmpl}
	s := recipeBot(t, l)
	s.gearWantRaw(recipeRule, time.Minute, botwire.EncodeRequestRecipeBookOpen(false))
	s.feed(botclient.SystemMessage{ID: 1124})
	s.gearQuiet(recipeRule, recipeBeforeRetry)
	s.gearWantRaw(recipeRule, recipeRetry, botwire.EncodeRequestRecipeBookOpen(false))
	if got := l.last(); got.Outcome != botclient.LearnRefused || got.Msg != 1124 {
		t.Fatalf("Learn was asked with %+v, want the open refused with 1124", got)
	}
}

// Features: crafting.
//
// A page that never comes ends the open as a timeout: the bot does not go on
// to the next page or the scroll, and tries the open again after the retry
// gap.
func TestSpecRecipeOpenTimeout(t *testing.T) {
	l := &recipeLog{scroll: recipeScrollTmpl}
	s := recipeBot(t, l)
	s.gearWantRaw(recipeRule, time.Minute, botwire.EncodeRequestRecipeBookOpen(false))
	s.gearQuiet(recipeRule, recipeBeforeRetryLate)
	s.gearWantRaw(recipeRule, recipeRetry, botwire.EncodeRequestRecipeBookOpen(false))
	if got := l.last(); got.Outcome != botclient.LearnTimeout {
		t.Fatalf("Learn was asked with %+v, want the open timed out", got)
	}
}

// Features: crafting.
//
// A scroll the bot does not carry ends the attempt at once, with no frame.
func TestSpecRecipeNoScroll(t *testing.T) {
	l := &recipeLog{scroll: 9999}
	s := recipeBot(t, l)
	s.gearQuiet(recipeRule, 15*time.Second)
	if got := l.last(); got.Outcome != botclient.LearnNoScroll || got.Scroll != 9999 {
		t.Fatalf("last attempt = %+v, want no scroll", got)
	}
}

// Features: crafting.
//
// No attempt starts while the bot is in combat, and one starts once it is out.
func TestSpecRecipeInCombat(t *testing.T) {
	l := &recipeLog{scroll: recipeScrollTmpl}
	s := recipeBot(t, l, botclient.AutoAttackStart{ObjectID: selfID})
	s.gearQuiet(recipeRule, 30*time.Second)
	if len(l.asked) != 0 {
		t.Fatalf("Learn asked %d times in combat, want none", len(l.asked))
	}
	s.feed(botclient.AutoAttackStop{ObjectID: selfID})
	s.gearWantRaw(recipeRule, time.Minute, botwire.EncodeRequestRecipeBookOpen(false))
}

// craftScrollWarehouseObj is the Steel recipe's scroll in the clan warehouse of
// the plan's learn spec.
const craftScrollWarehouseObj int32 = 0x10000402

// Features: crafting.
//
// A crafter whose book lacks the Steel recipe, with the recipe's scroll in the
// clan warehouse, plans to learn it: the withdrawal asks for the scroll, the
// recipe errand uses it only once it is carried (the bot's book is read, so no
// page is opened), and the page the server sends with the new recipe is the
// crafter's book at its next plan.
func TestSpecCrafterLearnsPlannedScroll(t *testing.T) {
	cfg := craftConfig()
	s := craftEnterOf(t, cfg, craftSelf(), []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100},
		botclient.RecipeBookItemList{MaxMP: 100},
	}, []botclient.Item{stack(100, adenaItem, 1000)})
	list := botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: craftScrollWarehouseObj, TemplateID: botclient.CraftRecipeScroll, Count: 1}}}
	s.craftVisit(craftWithdrawLink, list)
	s.craftVisit(craftWithdrawLink, list)
	s.craftRaw(craftWarehouseRule, craftWithin, botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseWithdraw, []botwire.WarehouseRow{
		{Object: craftScrollWarehouseObj, Item: botclient.CraftRecipeScroll, Count: 1},
	}))
	s.gearQuiet(recipeRule, 5*time.Second)
	s.feed(itemGained(recipeScrollObj, botclient.CraftRecipeScroll, 1))
	s.gearWantUse(recipeRule, time.Minute, recipeScrollObj)
	s.feed(botclient.SystemMessage{ID: 851},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: recipeScrollObj, TemplateID: botclient.CraftRecipeScroll}}}},
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{craftRecipe}})
	s.framesFor(10 * time.Second)
	if st := s.d.Bot().Status().Crafter; st.Recipes != 1 {
		t.Fatalf("crafter status = %+v, want the learned recipe in its book", st)
	}
}
