// Package trip is the gatekeeper trip of the new brain (docs/new-brain.md
// sections 1 and 5; #1157): the port of botclient's travel.go (but its builder
// NewTravelMap, which stays there), strand.go and escape_town.go. It is rule
// "travel": on a trip another feature planned (the spot pick when no spot of
// the bot's level lies in walking reach, a town hop, a party's trip, the
// supply trip, the trainer errand's hop), the bot walks to the gatekeeper,
// talks to it, opens its teleport list and sends the destination's link; its
// own teleport ends the trip and the spot rule picks again where it lands.
//
// What the package holds:
//
//   - The trip itself (Trip): the visit to the gatekeeper, the step it stands
//     on, the gatekeeper and destination, the onward count (how many teleports
//     the planned path takes after this trip's), the shunned gatekeepers, the
//     party's regroup wait and the fare call's record. Planners above it start
//     a trip with Begin and BeginFollow and end one with End.
//   - The planners: PlanTrip (the spot pick's), StarterTrip (the pre-nuke
//     mystic's), PlanPath and PlanQuery (a town, an arena landing, the trainer
//     hop's landing), and SearchPath, the Dijkstra over the bot's position,
//     the gatekeepers, their destinations and the spots, which plans nothing.
//   - The strand check (FarmsNear, WayBack, TownFare): whether a bot left in a
//     town farms there, and the adena it keeps for the way back.
//   - The escape town (EscapeTown, TripStart, PlanGoal, WalkInstead): where a
//     Scroll of Escape or a restart puts the bot, and the supply trip's goal
//     town planned from there.
//
// What it reads of the features above it is Hooks, each field a fact, an event
// or one of the two D71 interfaces (FareHold, SaleTown) of the feature that
// owns it, set by that feature's wire; a nil field is that feature off and its
// comment gives the answer. Every exported method is safe on a nil receiver and
// answers as a feature that is off.
//
// Pacing and ownership: the trip sends only what the frame pacer and the
// bypass gate admit: the legs through the walker, the clicks of the visit
// (bounded by errand's visit clicks) and one bypass at a time, each waiting
// for its answer (ReplyWait, TalkWait) or, for the teleport's link, for
// DepartTimeout. It reads packets through the handlers the kernel gives it
// (the gatekeeper's page, the bot's own teleport) and starts no goroutine: the
// brain's goroutine owns the trip, the strand memo and the fare table.
package trip
