package crafting

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Recipe learning limits.
const (
	// recipeReplyTimeout is how long a recipe book open or a recipe scroll use waits for
	// its answer. The server answers a scroll whose recipe it does not load, and a UseItem
	// it refuses before the recipe handler, in silence (craft/craft.go Register;
	// network/inventory.go).
	recipeReplyTimeout = 5 * time.Second
	// learnRetry is the least time from an attempt that did not add a recipe to the next
	// one, so a refused or unanswered scroll is not used again at the tick rate.
	learnRetry = 10 * time.Second
)

// System messages of crafting and recipe learning (serverpackets/systemmessage.go;
// network/recipe.go sendCraftNotices). Second copies of botclient's.
const (
	msgNotEnoughMP                  = 24
	msgItemMixingFailed             = 719
	msgRecipeAlreadyRegistered      = 840
	msgS1Added                      = 851
	msgCantAlterRecipeBook          = 853
	msgMissingS2S1ToCreate          = 854
	msgUpToS1RecipesCanRegister     = 894
	msgCreateLvlTooLowToRegister    = 404
	msgCantRegisterNoAbilityToCraft = 1061
	msgNoRecipeBookWhileCasting     = 1124
	msgCantOperateStoreDuringCombat = 1135
)

// learnRefusals are the system messages that refuse a recipe scroll, in the server's order
// (craft/craft.go Register): the recipe is in the book, no craft ability for its page, a
// manufacture store is open, the Create Item level is below the recipe's, the page is full.
// No book page follows any of them.
var learnRefusals = []int32{
	msgRecipeAlreadyRegistered, msgCantRegisterNoAbilityToCraft, msgCantAlterRecipeBook,
	msgCreateLvlTooLowToRegister, msgUpToS1RecipesCanRegister,
}

// craftFailure maps a system message to the craft failure it tells.
func craftFailure(msg int32) botclient.CraftFailure {
	switch msg {
	case msgItemMixingFailed:
		return botclient.CraftMixingFailed
	case msgMissingS2S1ToCreate:
		return botclient.CraftMissingMaterial
	case msgNotEnoughMP:
		return botclient.CraftNotEnoughMP
	case msgCantOperateStoreDuringCombat:
		return botclient.CraftInCombat
	}
	return botclient.CraftFailNone
}

// recipeLearn is the recipe learning errand (rule "recipe"). It is owned by the brain's
// goroutine. An attempt opens each page of the book the bot does not know yet, then uses the
// scroll once.
type recipeLearn struct {
	// scroll is the template the attempt under way uses, 0 for none.
	scroll int32
	// opening is set from a book open's send to its page; used from the scroll's use to the
	// attempt's end; added once S1Added came.
	opening, used, added bool
	// waitUntil is when the open or the use under way times out.
	waitUntil time.Time
	// before is the book when the scroll went out.
	before botclient.RecipeBook
	last   botclient.LearnResult
	// retryAt is when an attempt may start after one that added nothing.
	retryAt time.Time
}

// end ends the attempt under way with outcome o.
func (e *recipeLearn) end(o botclient.LearnOutcome, msg, added int32, now time.Time) {
	e.last = botclient.LearnResult{Scroll: e.scroll, Outcome: o, Msg: msg, Added: added, At: now}
	if o != botclient.LearnDone {
		e.retryAt = now.Add(learnRetry)
	}
	*e = recipeLearn{last: e.last, retryAt: e.retryAt}
}

// LearnSent records a packet of the attempt that went out at now (the kernel's send hook
// "learnSent", for ActRecipeBook and ActUseItem). A book open the errand did not send (the
// craft row's openBook) is not the attempt's (#652). Off: nothing.
func (c *Crafting) LearnSent(a Action, now time.Time) {
	if !c.on() || c.learn.scroll == 0 {
		return
	}
	e := &c.learn
	switch {
	case a.Kind() == botclient.ActRecipeBook && a.Learn():
		e.opening, e.waitUntil = true, now.Add(recipeReplyTimeout)
	case a.Kind() == botclient.ActUseItem && a.Item() == e.scroll && !e.used:
		book := &c.d.World.Recipes
		e.used, e.waitUntil = true, now.Add(recipeReplyTimeout)
		e.before = botclient.RecipeBook{Dwarven: slices.Clone(book.Dwarven), Common: slices.Clone(book.Common)}
	}
}

// Recipe is rule "recipe": it learns the recipe scrolls the plan, the workshop
// (Hooks.WorkshopLearn) or RecipePolicy.Learn names. One frame goes out per answer: a book
// open waits for its page and the scroll's use for its refusal or page, each at most
// recipeReplyTimeout, and an attempt that adds nothing holds the next for learnRetry.
// RequestRecipeBookOpen and UseItem have no server reuse gate (network/client_dispatch.go):
// the frame pacer bounds them on top.
//
// The server answers every open with the same page or refusal, so an answer tells not whose
// open it was: the errand opens no page while the craft row's open waits for its answer
// (cycle.bookPending), and the craft row opens none during an attempt (Craft). Off: no
// match.
func (c *Crafting) Recipe(now time.Time) (Action, bool) {
	if !c.on() {
		return Action{}, false
	}
	e := &c.learn
	if e.scroll == 0 && !c.startLearn(now) {
		return Action{}, false
	}
	if e.opening || e.used {
		if now.Before(e.waitUntil) {
			return Action{}, false
		}
		e.end(botclient.LearnTimeout, 0, 0, now)
		return Action{}, false
	}
	// The scroll's answer is told by its page changing: know both pages first.
	w := c.d.World
	book := &w.Recipes
	if !(book.CommonKnown && book.DwarvenKnown) && c.c.bookPending(now) {
		return Action{}, false
	}
	if !book.CommonKnown {
		return learnBookAction(false), true
	}
	if !book.DwarvenKnown {
		return learnBookAction(true), true
	}
	it, ok := w.Inventory.ByTemplate(e.scroll)
	if !ok {
		e.end(botclient.LearnNoScroll, 0, 0, now)
		return Action{}, false
	}
	return useItemAction(it), true
}

// startLearn starts the attempt the crafter's plan (learnScroll), the workshop
// (Hooks.WorkshopLearn) or RecipePolicy.Learn asks for, if one is due.
func (c *Crafting) startLearn(now time.Time) bool {
	e, p, w := &c.learn, &c.d.Persona.Recipes, c.d.World
	if w.Self.InCombat || now.Before(e.retryAt) {
		return false
	}
	scroll := c.learnScroll()
	if scroll == 0 && c.hooks.WorkshopLearn != nil {
		scroll = c.hooks.WorkshopLearn(e.last)
	}
	if scroll == 0 && p.Learn != nil {
		scroll = p.Learn(w, e.last, now)
	}
	if scroll == 0 {
		return false
	}
	e.scroll = scroll
	if _, ok := w.Inventory.ByTemplate(scroll); !ok {
		e.end(botclient.LearnNoScroll, 0, 0, now)
		return false
	}
	return true
}

// RecipeMessage moves the attempt on with the server's system message (the handler
// "recipe" of SystemMessage). The world took it already. Off: nothing.
func (c *Crafting) RecipeMessage(m botclient.SystemMessage, now time.Time) {
	if !c.on() {
		return
	}
	e := &c.learn
	switch {
	case e.used && m.ID == msgS1Added:
		e.added = true
	case e.used && slices.Contains(learnRefusals, m.ID):
		e.end(botclient.LearnRefused, m.ID, 0, now)
	case e.opening && m.ID == msgNoRecipeBookWhileCasting:
		e.end(botclient.LearnRefused, m.ID, 0, now)
	}
}

// RecipePage moves the attempt on with a recipe book page (the handler "recipe" of
// RecipeBookItemList). The world took it already. Off: nothing.
func (c *Crafting) RecipePage(m botclient.RecipeBookItemList, now time.Time) {
	if !c.on() {
		return
	}
	e := &c.learn
	switch {
	case e.used && e.added:
		var added int32
		for _, id := range m.Recipes {
			if !e.before.Has(id) {
				added = id
				break
			}
		}
		e.end(botclient.LearnDone, 0, added, now)
	case e.opening:
		e.opening, e.waitUntil = false, time.Time{}
	}
}
