// Package enchant is the enchanting errand of the new brain (docs/new-brain.md sections 1
// and 5; #1161): the port of botclient's enchant.go. It is rule "enchant": in town, out of
// combat, standing, with no attacker, no private store and no trade open, the bot enchants
// the gear it wears with the enchant scrolls it carries (docs/items.md section 10), the
// weapon first, then the armor piece whose next level adds the most score, each only while
// below the safe level unless the persona takes the risk.
//
// What the package holds is the exchange: the scroll's UseItem and the server's
// ChooseInventoryItem, RequestEnchantItem and EnchantResult, and the InventoryUpdate that
// shows the new level after a success, one answer awaited at a time, with when the next
// exchange may start after one that could not finish. The pieces are ranked by
// Gear.PieceScore over Gear.Worn, the start waits out a gear UseItem (Gear.Until), and the
// attackers are Combat.Attackers; each of them answers as a feature that is off (no score,
// no wait, no attacker).
//
// The town test is InTown: the zone of a town of the travel map, then the circle of
// botclient.StoreTownRadius, not view.InTown, which is banded by height. The party, the
// supply trip and the town hops read the same test in the present brain; docs/new-brain/
// enchant.md says what each reads here. The one hook is StoreActive, the store's
// storeState.active, which the store feature sets in its own wire call
// (peek[*enchant.Enchant](b, "enchant").Hooks()); a nil one is the store off and the answer
// false. The exchange is a counted town errand of the kernel's list (Errand): the kernel
// counts it, the status does not name it.
//
// Pacing: UseItem and RequestEnchantItem have no server flood protector (network/
// client_dispatch.go; enchant.go has the request gated on the store and trade state alone).
// The rule returns one frame per answer it waits for, which the kernel's send paces (the
// frame pacer), and RetryAfter spaces the exchanges that could not finish. The goroutine
// that owns an Enchant is the brain's; the package starts none. Every exported method is
// safe on a nil receiver and answers as a feature that is off.
package enchant
