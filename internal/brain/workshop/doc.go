// Package workshop is the workshop crafter of the new brain (docs/new-brain.md sections 1 and 5,
// docs/new-brain/workshop.md; #1164): the port of botclient's workshop.go, workshop_craft.go and
// workshop_session.go, and of the crystal supply's stampProducts and noteBought. It is rule
// "workshop": a crafter outside a clan that rotates between hunting spells at a spot and town
// spells (docs/crafter-market.md section 1), whose town spell looks at its private warehouse,
// withdraws the stock its crafts take, runs the craft step (the make loop of crafting's own
// cycle) and then the store sessions the session selector picks.
//
// What it reads of the packages below it (walk, spots, warehouse, crafting, multisell, gear,
// market, trade) are Deps; what it reads of the store, which sits above it, is Hooks, each field
// with its off answer (the store's wire and the kernel set them). It sets the keep hook the
// persona's Holds wraps, and the workshop's hooks of crafting, spots, party, supplytrip, market,
// trade and inspect (feature_workshop.go).
//
// Pacing: the package sends no frame of its own. The look and the stock request are private
// warehouse requests the warehouse errand runs (MinOpenGap); the craft step is crafting's make
// loop (the craft gate: botclient.CraftGap plus jitter, over the server's silent 300 ms
// ManufactureDelay, one frame per answer, and a RequestRecipeBookOpen per unknown page, one per
// recipeReplyTimeout); the walk back to the spell's anchor is the walker's
// (MoveBackwardToLocation through the frame pacer); the sessions are opened by rule "store",
// bound by its own pacing. The brain's goroutine owns a Workshop and nothing here starts one.
// Every exported method is safe on a nil receiver and answers as a feature that is off.
package workshop
