// Package clan is the clan member option of the new brain (docs/new-brain.md sections 1 and 5;
// docs/new-brain/clan.md; #1164): the port of botclient's clanmember.go. A bot of a clan with a
// crafter on the craft board (docs/crafting.md section 7) keeps what the crafters need (the
// recipe scrolls, the materials of their recipes, the gear it would not wear, to crystallize),
// brings it to the clan warehouse when its supply trip lands in town, takes what the board
// credits to it, and orders the shots the clan crafters can make, with the ore it carries.
//
// It is rule "member" (after the warehouse errand: once the visit's request ended it settles it
// with the board; it never takes the turn) and the hooks it installs on the bot's persona
// (Wire): the keep hook, the supply trip's extra supply, town and hand-off hooks and the
// warehouse errand's want, each after the persona's own. The hooks it gives the packages below
// and above it are methods: MemberActive and RecipeScrolls (trade), MemberFees (shop), OwnHold
// and MemberInputs (gear) and ShotGrades (crafting).
//
// What it reads of the features above it is Hooks, each field with its off answer in its
// comment: the valuables' tests and the recipe project's clan rows. What it reads of the
// features below it is Deps. Pacing: it sends nothing itself; the visit's frames are the
// warehouse errand's (MinOpenGap between opens, the link and request gates), and the shot
// orders it posts are board entries, not frames. The goroutine that owns a Clan is the brain's;
// the package starts none, and every hook Wire installs runs on it. Every exported method is
// safe on a nil receiver and answers as a feature that is off.
package clan
