// Package townhops is the town hops of the new brain (docs/new-brain.md
// sections 1 and 5; #1161): the port of botclient's town.go. A bot that lives in
// town takes a gatekeeper to another town now and then (the hop, planned by
// PlanHop and walked by the gatekeeper trip's rule "travel"), and one with a
// spot registry rotates between town spells and farming spells (Rotate, #618).
//
// What the package holds is the rotation (the spell under way and when it ends)
// and when the next hop is due. It has no rule, no handler and no sent hook: the
// features below it read its facts through the hooks the entry sets
// (docs/new-brain/townhops.md has the list), and the party reads TownSpell.
//
// Pacing: the package sends nothing. The frames of a hop are the trip's, which
// the kernel's send paces: the walk and the clicks the frame pacer, the
// destination's link the bypass gate. The goroutine that owns a TownHops is the
// brain's; the package starts none. Every exported method is safe on a nil
// receiver and answers as a feature that is off.
package townhops
