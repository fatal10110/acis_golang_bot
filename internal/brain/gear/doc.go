// Package gear is the gear model, the armor sets and the gear plan of the new
// brain (docs/new-brain.md sections 1, 4 and 5; #1161, #1332), the port of the
// present brain's gear_model.go, gear_sets.go, gear_second.go,
// gear_plan_cache.go, pvp_gear.go, the slot, score, beats and plan parts of
// gear.go, and piecePrice, pieceCost, pieceSpend, planPieces, shopPlan and
// shopGoal of market_listing.go. It has no entry yet: the errand (ruleGear, the
// any-town trip, the second set's withdrawal) and the feature's registration are
// the next lane's, and they live in this package, so they read what is here
// without an export.
//
// What it answers, for the features above and the errand:
//
//   - what the bot wears (Worn) and what beats it (Beats, Upgrade, WearsNext,
//     NextWeapon, KeptWeapon, FallsBack, KeepsForSet, SpareSetPiece, BeatsWorn);
//   - the plan: what the shop errand buys (Wants, Plan, Goal, Jump, Spend,
//     ShopPlan, ShopGoal) and what the bot saves for;
//   - the model itself (the character model of internal/charmodel valued against
//     the reference monster, or the monsters of the spot), with the PvP side
//     (pvp.go) read from the pvp package's mix.
//
// What a feature above gives it that is not a want is a field of Hooks, each with
// an off answer: the market's listings (the price hook; off is no market), the
// exchange's offers and the clan member's hold. The bot's own warehouse is a
// package below gear that is not on main yet: gear's own entry fills its hook from
// the warehouse's status. Wire sets the hooks of the packages below that gear
// owns.
//
// The package starts no goroutine and sends no frame: it only reads the world
// and answers. A Gear is owned by the brain's goroutine, with the world it reads;
// time never enters it. Every exported method is safe on a nil receiver and
// answers as a feature that is off.
package gear
