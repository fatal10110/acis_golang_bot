// Package crafting is the clan crafter's cycle of the new brain (docs/new-brain.md sections 1
// and 5; #1164): the port of botclient's crafter.go, crafter_make.go, craftorder.go,
// recipe.go and crafter_status.go, without an entry (the entry, the crystallizing and the
// registered specs are crafting-clan's). It is three rows of one value: "recipe", the
// errand that learns recipe scrolls; "craft", the crafter's cycle; and "announce", the
// queue of lines that answer craft orders.
//
// The cycle (docs/crafting.md section 5): out of combat, a check every CheckEvery looks at
// the clan warehouse (the warehouse errand runs the request the package hands it through
// Want), plans (internal/craftplan) from the carried crafting stock, the warehouse list and
// the board's reservations, takes the craft board's warehouse lease, withdraws, releases it,
// crafts the plan's steps one RecipeItemMakeInfo at a time, and deposits the products and
// leftovers before the weight passes 50 % and at the end. Craft orders are the board's:
// members post them, the clan leader and GMs say them in clan chat or by whisper (D20), and
// the package answers each once. The board and its leases (CraftBoard) are the process's
// and stay in botclient, shared by both brains.
//
// What the package reads of the warehouse errand is Deps.Running and Deps.Clan; what the
// errand reads of it is Want, Plays and the hooks the entry sets on the warehouse. What it
// reads of features above it is Hooks, each field with its off answer in its comment: the
// workshop's scroll and its make loop's re-plan, breaker and end, and the clan's shot grades.
// The crystallizing is in crystal.go, which answers as a cycle that crystallizes nothing
// until crafting-clan fills it.
//
// Pacing: a craft frame is bound by the pacer's craft gate (botclient.CraftGap, over the
// server's 300 ms ManufactureDelay, which drops a craft inside it in silence) plus up to
// craftJitter, one per answer (RecipeItemMakeInfo, the combat refusal, or craftReplyTimeout);
// a recipe book open is one per recipeReplyTimeout and none while a recipe attempt runs; the
// warehouse opens are the warehouse errand's (MinOpenGap); an announce line is bound by the
// chat gate and the ChatPolicy's Total (clan chat and whispers have no server flood gate).
// The goroutine that owns a Crafting is the brain's; the package starts none. Every exported
// method is safe on a nil receiver and answers as a feature that is off.
package crafting
