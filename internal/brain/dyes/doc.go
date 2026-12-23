// Package dyes is the Symbol Maker errand of the new brain (docs/new-brain.md sections 1
// and 5; #1161): the port of botclient's dyes.go. It is rule "dyes", a town errand (D15):
// with a worn symbol its class no longer uses, or the dyes and the fee of a symbol of its
// table in hand, the bot walks to a Symbol Maker, removes the inactive symbols, follows the
// page's Draw link and draws the symbols into its free slots, one request per answer.
//
// What the package holds is the visit to the maker, the draw window it opened, the request
// whose answer is awaited and when the next visit may start. It plans the symbols from the
// travel map's hennas, the kit's table and the gear model (Gear.ModelDyes, Gear.DyeGain),
// and pays by the adena past the shop's reserve and floor (Shop.Reserve, Shop.Floor); with
// the gear or the shop off those answer as a feature that is off: the table is drawn, and
// the floor is 0.
//
// The shop reads what the plan wants through the kernel's list of needs (Wants: the dyes of
// the symbols drawn next, bought whole, with the Symbol Maker's fees as the row's Keep) and
// what it keeps through the hook shop.Hooks.PlannedDye, which the entry sets to PlannedDye.
// The package has no Hooks of its own: it reads nothing of the features above it. The party
// reads the visit through the errand the kernel holds (Errand, docs/new-brain/errand.md),
// which also ends it (Drop). docs/new-brain/dyes.md has the note.
//
// Pacing: the rule returns one frame at a time, which the kernel's send paces: the legs and
// clicks of the visit the frame pacer (a visit spends at most the errand's visit clicks),
// the Draw link the bypass gate, a draw or a removal the frame pacer behind the answer it
// waits for. The goroutine that owns a Dyes is the brain's; the package starts none. Every
// exported method is safe on a nil receiver and answers as a feature that is off.
package dyes
