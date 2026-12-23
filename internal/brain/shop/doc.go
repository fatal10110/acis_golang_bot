// Package shop is the shop's wants, budget and keeps of the new brain
// (docs/new-brain.md sections 1, 4 and 5; #1160), the port of the present
// brain's budget.go, reagents.go, arrows.go and the keep block of shop.go
// (junk, keeps, uses, keepsItem, sellRows) and of its visit: the rule, the
// errand's state and the packets (shopVisit, ruleShop, startShop, shopEvent).
//
// What it answers, for the features above it and the visit:
//
//   - the budget: Reserve and Floor, the planned purchases in tier order
//     (Wants), the ones due now (DueWants, ShopWants, ListWanted) and the rows of
//     one buy window (BuyRows);
//   - the keeps: Keeps, KeepsItem and Uses, the junk the bot would sell (Junk,
//     SellRows) and the spellbooks it waits for (WantBook, BooksArrived);
//   - the visit (Rule, Event, Sent, Teleported, Errand): the walk to a merchant, its
//     page, the sell and buy windows, one request per window, and the readers of
//     its state (Active, Rounds, DueNow, ArmedBow);
//   - the reagents of the kit's skills (ReagentNeeds, ReagentWants, CubicWants,
//     ReagentShort, UsesReagent) and the arrows of the bow (ArrowWants, ArrowRow,
//     BowArrows, NextBowArrows).
//
// The supplies tier is the shop's own: the rows it reads down from the death
// penalty, the shots and the use meter come in the present order (Wants), then
// the rows the features above add to the needs list (docs/new-brain.md NB7); the
// tiers past it are the list's alone. What a feature above gives the shop
// that is not a want (the gear goal, a clan's fees, the weapon worn next) is a
// field of Hooks, each with an off answer; Wire sets the hooks the shop owns of
// the packages below it.
//
// The package starts no goroutine and sends no frame itself: the actions Rule
// returns go through the kernel's one send, so the frame pacer bounds them (a
// bypass by its gate, a visit spending at most the approach's clicks), and a
// request goes out once per window the server opened. A Shop is
// owned by the brain's goroutine, with the world it reads. Every exported
// method is safe on a nil receiver and answers as a feature that is off.
package shop
