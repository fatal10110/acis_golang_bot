// Package newbie is the Newbie Guide errand of the new brain (docs/new-brain.md
// sections 1 and 5; #1161): the port of botclient's newbie.go. It is rule
// "newbie": once per level of the persona's window the bot walks to a Newbie
// Guide, talks to it and sends the link of its page that asks for the newbie
// buffs; the server casts them and the bot never sees an answer.
//
// What the package holds is the visit to the guide, the level the bot last
// asked at and the guides left alone (kit.Holds, by template id). The guide is
// picked by the package's own loop and not by errand.Visitor.Pick: the present
// brain's startNewbie has none of the gates Pick takes from a party (a member of
// a player's party, or a bot told to follow, does not walk to an NPC out of
// sight), and the party's own filters (the "stays" rows, endOwnVisits) hold the
// errand back instead. docs/new-brain/newbie.md has the note.
//
// The package reads nothing of the features above it, so it has no Hooks: the
// party and the party rooms read the visit through the errand the kernel holds
// (Errand, docs/new-brain/errand.md), which also ends it (Drop).
//
// Pacing: the rule returns one frame at a time, which the kernel's send paces:
// the legs and clicks of the visit the frame pacer (a visit spends at most the
// errand's visit clicks), the buff link the bypass gate. The goroutine that owns
// a Newbie is the brain's; the package starts none. Every exported method is
// safe on a nil receiver and answers as a feature that is off.
package newbie
