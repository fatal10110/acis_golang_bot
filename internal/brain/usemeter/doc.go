// Package usemeter is the use meter and the supply list of the new brain
// (docs/new-brain.md sections 1, 4 and 5; #1157), the port of the meter, the
// shot estimates and the supplies of botclient's usemeter.go (SupplyPolicy, its
// default and the scroll and potion constants stay there, D72; the soldNear,
// supplyPotion, restockOf and tripCount helpers are view's): what the bot
// spends of each consumable per minute of fighting, as a decayed average, and
// from it the trip targets, the weight they are clamped by, and the rows the
// shop errand buys from a spawned merchant. It is one of the five packages every
// brain holds: its entry has no feature and its wire runs for every set. It is
// layer 1 of the feature tree, after outcome (to which it reports the potions
// drunk in combat) and imports botclient only through its exported surface
// (#1152).
//
// A Meter is owned by the brain's goroutine, like the world it reads. It starts
// no goroutine and sends no frame, so no pacing limit bounds it: it reads the
// events the reader decoded, and the shop errand that spends its answers is
// bound by its own gates.
//
// What it needs from features above it, it takes as Hooks: the weapons the
// shots feature charges (Shots) and whether the town preparation gate holds
// (PrepArmed); a nil one is that feature off, and its comment gives the answer
// then. What the features above read of it are Fought, Minutes, Rate,
// FirstShotRate, ShotNeed, Supplies, Targets, Short, WeightCap, TripTarget,
// Wants, RefillRow and Refills.
//
// Every exported method is safe on a nil receiver and answers as a feature that
// is off.
package usemeter
