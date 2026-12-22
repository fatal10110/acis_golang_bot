// Package spots holds the fit and value half of the spots feature of the new
// brain (docs/new-brain.md sections 1 and 5; #1157): the port of botclient's
// danger.go, spotpoints.go, spot_value.go, earn.go, hunt.go, starter.go,
// fightmemo.go, and the type of the bot's farming spot (spotVisit) from
// spots.go. It decides what fits and what is worth farming; it claims
// nothing and sends nothing, so no frame limit bounds it. The claim, the
// walk to a spot and the rule "spot" are the other half's (hunter-spots-b),
// which lands in this package and shares the visit.
//
//   - danger: the pack fight a spot costs the bot (PackOdds, PackFits,
//     PackFight, FitMargin, SpotInput), by charmodel's model, with the
//     running pick's memo (one fight per spot per pick, #1388).
//   - value: what a kill at a spot is worth (spotWorth), the adena an hour a
//     spot earns (earnRate), the worth of the items the bot hunts there
//     (HuntWants, HuntValues, HuntTargets, SpotItems).
//   - fits: the earning mode's order (earnOrder), a pre-nuke mystic's starter
//     spot (preNuke, StarterFits, StarterMode).
//   - spotpoints: a spot's centre on walkable ground, kept once per spot and
//     SCC for the bots of a process (#496).
//
// What the feature reads from features above it comes through Hooks, each
// with its off answer (a nil hook): the servitor model, the party crew, the
// repeated-death breaker, the Seven Signs and siege gates, and what the
// workshop, the project, the warehouse and the market want. Everything is
// owned by the brain's goroutine. Every exported method is safe on a nil
// receiver and answers as a brain with nothing to judge by: PackFits is true
// and a spot's margin is its row's, and nothing else fits, is worth or is
// farmed.
package spots
