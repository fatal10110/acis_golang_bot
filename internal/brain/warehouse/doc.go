// Package warehouse is the warehouse errand of the new brain (docs/new-brain.md
// sections 1 and 5; #1161, #1446, #1449): the port of botclient's warehouse.go and
// weightstash.go. It is rule "warehouse": with a request in its queue, from the
// persona's Warehouse.Want or from a private source (the half-speed stash and the
// features above it), the bot walks to the nearest warehouse keeper, talks to it,
// follows its pages to the clan or private warehouse link, opens the warehouse and
// sends one request per open, the withdrawal before the deposit. It is also the
// half-speed stash: a farmer in the half-speed band whose supply trip ended in town
// deposits the kept items it does not use in its own warehouse, and shows the
// outcome in the status.
//
// The package holds the transaction under way (one visit, one request), the
// private request queue (one request a source, the lowest source first), the two
// warehouses' last results and contents, the keeper templates left alone (shunned,
// no clan link, no private link) and the stash's outcome. The requests, the
// outcomes and the statuses are botclient's (WarehouseRequest, WarehouseOutcome,
// WarehouseResult, WarehouseStatus): the persona's Want and the status speak them.
//
// What it reads of the features below it is given as values (Deps): the shop's
// uses and junk, the supply trip's preparation gate, the spots' farm. What it reads
// of the features above it (gear, project, crafting, valuables) is a Hooks field,
// each with the answer of that feature off in its comment. What the features above
// call down is the exported surface: Running, OpenDue, RetryAt, the queue (Put,
// Ahead, Pending), StartPrivate, CancelPrivate, the marks of the keepers and Step.
// The way back from a private request that found no keeper with a private warehouse
// (the project's, the chain's and the second set's source re-arm themselves) is a
// derived event the kernel emits (Deps.Unlinked), not a call.
//
// Pacing, which bounds each sender: opens are at least a minute apart (60 s,
// doubled per unanswered open or request in a row up to 30 minutes), except the
// deposit after its own withdrawal; one request goes out per open, after its list,
// and an open or a request waits 5 s for its answer; the keeper's links pass the
// bypass gate, legs and clicks the frame pacer, a visit spending at most the visit
// clicks; a deposit pays 30 adena a row, at most 80 rows; a stash that moved
// nothing holds the next one off for an hour. The goroutine that owns a Warehouse
// is the brain's; the package starts none. Every exported method is safe on a nil
// receiver and answers as a feature that is off.
package warehouse
