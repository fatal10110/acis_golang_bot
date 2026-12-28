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
// goroutine. An attempt opens each page of the book the bot does not know yet, deletes one recipe
// when the scroll's page is full and the workshop makes room (Hooks.WorkshopRoom, #1614), then uses
// the scroll once.
type recipeLearn struct {
	// scroll is the template the attempt under way uses, 0 for none.
	scroll int32
	// opening is set from a book open's send to its page; used from the scroll's use to the
	// attempt's end; added once S1Added came.
	opening, used, added bool
	// victim is the recipe being deleted for the scroll, on the dwarven (else common) page, 0
	// for none; deleting is set from its frame's send to the page, roomed once the page lacked it,
	// so that one attempt deletes one recipe at most.
	victim                    int32
	dwarven, deleting, roomed bool
	// waitUntil is when the open, the deletion or the use under way times out.
	waitUntil time.Time
	// before is the book when the scroll went out.
	before botclient.RecipeBook
	last   botclient.LearnResult
	// retryAt is when an attempt may start after one that added nothing.
	retryAt time.Time
	// late is a deletion whose answer did not come in time. It outlives its attempt: a later page
	// of its kind without the recipe still tells the workshop.
	late lateForget
}

// lateForget is a deletion of recipe victim, on the dwarven (else common) page, for scroll; victim
// 0 for none.
type lateForget struct {
	victim, scroll int32
	dwarven        bool
}

// end ends the attempt under way with outcome o.
func (e *recipeLearn) end(o botclient.LearnOutcome, msg, added int32, now time.Time) {
	e.last = botclient.LearnResult{Scroll: e.scroll, Outcome: o, Msg: msg, Added: added, At: now}
	if o != botclient.LearnDone {
		e.retryAt = now.Add(learnRetry)
	}
	*e = recipeLearn{last: e.last, retryAt: e.retryAt, late: e.late}
}

// endLearn ends the attempt under way with outcome o (recipeLearn.end) and tells the workshop of
// a deletion that did not happen: the recipe stayed, or its frame never went. An unanswered one is
// not told: the server may have done it, so the board keeps its hold and a later page tells
// (recipeLearn.late).
func (c *Crafting) endLearn(o botclient.LearnOutcome, msg, added int32, now time.Time) {
	e := &c.learn
	switch {
	case e.victim == 0:
	case e.deleting && o == botclient.LearnTimeout:
		e.late = lateForget{victim: e.victim, scroll: e.scroll, dwarven: e.dwarven}
	case c.hooks.WorkshopForgot != nil:
		c.hooks.WorkshopForgot(e.victim, e.scroll, false)
	}
	e.end(o, msg, added, now)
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
	case a.Kind() == botclient.ActRecipeBook && a.Learn() && a.Item() != 0:
		if a.Item() == e.victim {
			e.deleting, e.waitUntil = true, now.Add(recipeReplyTimeout)
			// Asked again: this request's answer tells.
			if e.late.victim == e.victim {
				e.late = lateForget{}
			}
		}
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
// open waits for its page, a deletion for the page without the recipe and the scroll's use for
// its refusal or page, each at most recipeReplyTimeout, and an attempt that adds nothing holds
// the next for learnRetry. RequestRecipeBookOpen, RequestRecipeBookDestroy and UseItem have no
// server reuse gate (network/client_dispatch.go): the frame pacer bounds them on top.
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
	if e.opening || e.deleting || e.used {
		if now.Before(e.waitUntil) {
			return Action{}, false
		}
		c.endLearn(botclient.LearnTimeout, 0, 0, now)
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
		c.endLearn(botclient.LearnNoScroll, 0, 0, now)
		return Action{}, false
	}
	if e.victim == 0 && !e.roomed && c.hooks.WorkshopRoom != nil {
		victim, dwarven, ok := c.hooks.WorkshopRoom(e.scroll)
		if !ok {
			// No message: not a lasting refusal, the scroll is tried again.
			c.endLearn(botclient.LearnRefused, 0, 0, now)
			return Action{}, false
		}
		e.victim, e.dwarven = victim, dwarven
	}
	if e.victim != 0 {
		return forgetAction(e.victim), true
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
		c.endLearn(botclient.LearnNoScroll, 0, 0, now)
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
		c.endLearn(botclient.LearnRefused, m.ID, 0, now)
	case e.opening && m.ID == msgNoRecipeBookWhileCasting:
		c.endLearn(botclient.LearnRefused, m.ID, 0, now)
	case e.deleting && m.ID == msgCantAlterRecipeBook:
		c.endLearn(botclient.LearnRefused, m.ID, 0, now)
	}
}

// RecipePage moves the attempt on with a recipe book page (the handler "recipe" of
// RecipeBookItemList). The world took it already. Off: nothing.
func (c *Crafting) RecipePage(m botclient.RecipeBookItemList, now time.Time) {
	if !c.on() {
		return
	}
	e := &c.learn
	if l := e.late; l.victim != 0 && m.Dwarven == l.dwarven && !slices.Contains(m.Recipes, l.victim) {
		e.late = lateForget{}
		if c.hooks.WorkshopForgot != nil {
			c.hooks.WorkshopForgot(l.victim, l.scroll, true)
		}
	}
	switch {
	case e.used && e.added:
		var added int32
		for _, id := range m.Recipes {
			if !e.before.Has(id) {
				added = id
				break
			}
		}
		c.endLearn(botclient.LearnDone, 0, added, now)
	case e.deleting && m.Dwarven == e.dwarven:
		// The book as the server sends it says whether the recipe went: a bot on a subclass is
		// told it did and keeps it (craft/craft.go Forget).
		if slices.Contains(m.Recipes, e.victim) {
			c.endLearn(botclient.LearnRefused, 0, 0, now)
			return
		}
		if c.hooks.WorkshopForgot != nil {
			c.hooks.WorkshopForgot(e.victim, e.scroll, true)
		}
		e.victim, e.deleting, e.roomed, e.waitUntil = 0, false, true, time.Time{}
	case e.opening:
		e.opening, e.waitUntil = false, time.Time{}
	}
}
