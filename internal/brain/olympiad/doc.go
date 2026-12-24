// Package olympiad is the Olympiad on the new brain (docs/new-brain.md sections 1,
// 4 and 5; docs/new-brain/olympiad.md): the registration errand at a Grand
// Olympiad Manager, the match state the system messages and the stadium's packets
// keep, and the three rows that play it ("olympiad", "olympiad wait" and
// "olympiad entry").
//
// It is the port of the present brain's pvp_olympiad.go (docs/pvp/olympiad.md,
// D42). The match state is read by combat (InOlympiad, OlympiadFoe) and by pvp's
// fight rule (rule 0); its events reach it as a wake source of pvp's world model
// (Wake), whose reaction time is pvp's. The package starts no goroutine and reads
// no clock: the brain's goroutine owns it, and every time comes in as an argument.
// Pacing: the registration and the unregistration are bypasses through the bypass
// gate, at most OlympiadPolicy.Tries a day each; legs and clicks go through the
// frame pacer, a visit spending at most the visit's clicks; the fight is combat's.
package olympiad
