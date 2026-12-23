// Package shop is the shop's wants, budget and keeps of the new brain
// (docs/new-brain.md sections 1, 4 and 5; #1160), the port of the present
// brain's budget.go, reagents.go, arrows.go and the keep block of shop.go
// (junk, keeps, uses, keepsItem, sellRows). The shop's visit (the rule, the
// errand's state and the packets) is another lane's and is not here, and this
// package has no entry in the feature table: an entry's tag would make the
// shop's specs due.
//
// What it answers, for the features above it and the visit:
//
//   - the budget: Reserve and Floor, the planned purchases in tier order
//     (Wants), the ones due now (DueWants, ShopWants, ListWanted) and the rows of
//     one buy window (BuyRows);
//   - the keeps: Keeps, KeepsItem and Uses, the junk the bot would sell (Junk,
//     SellRows) and the spellbooks it waits for (WantBook, BooksArrived);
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
// The package starts no goroutine and sends no frame, so no pacing limit bounds
// it: the visit that spends its answers is bound by its own gates. A Shop is
// owned by the brain's goroutine, with the world it reads. Every exported
// method is safe on a nil receiver and answers as a feature that is off.
package shop
