# The Newbie Guide on the new brain

`internal/brain/newbie/` is the port of `internal/botclient/newbie.go` (#1161, NB10): rule
`newbie`, the handler `newbiePage`, the sent hook `newbieSent`, and the visit as a counted errand
of the kernel's list (`errandCounted`: it holds the bot for `onErrand`, the status does not name
it, `Town()` is false). The entry is `internal/brain/feature_newbie.go`, place `newbie`, tag
`newbie`.

## What is the same

Rule name, attribution, the persona's window (`Persona.Newbie`), the level asked at, the shun of a
guide that buffed nothing (10 minutes, `kit.Holds`), the give-up records (`Newbie` at `StepPage`
with `ReasonNoLink`, at `StepTalk` with the visit's reason). All eight newbie specs are registered
for the new brain and pass unchanged.

## The main design point: the guide is not picked by `Visitor.Pick`

The present `startNewbie` is not `pickVisit`: it skips shunned guides one by one and has none of
the gates `pickVisit` takes from a party (a member of a player's party, or a bot told to follow,
does not walk to an NPC out of sight). The party holds the Newbie visit back by its own filters
(the `stays` rows, `endOwnVisits`), not in the pick. Using `Pick` would change what a member of a
player's party does today, so the package ports the loop (`Newbie.start`): the nearest guide in
sight, else the nearest spawn within `Reach` of the travel map, a spawn never beating a guide in
sight, and the visit is built with `errand.NewVisit(npcID, at)`, whose `Approach` finds the guide
in sight by its own position (the same object). The `Visitor` the entry gives it has no
`Following` and no `Party`, as `Approach` reads neither. The test `TestStart` has the row of a
party member walking out of sight. When the party lands, its filters take over as they do now.

## Hooks, errand

The package reads nothing of the features above it: no `Hooks`. `Errand()` returns the visit as an
`errand.Errand`; `Drop` ends it with no shun and sends nothing, as `endOwnVisits` does (the level
asked at stays). Every exported method is safe on a nil `*Newbie`; `TestNilReceivers` calls each.

The buff bypass is `Quest NewbieHelper SupportMagic`, sent with the guide as its object (no
`npc_<object>_` prefix); the level asked at is `Self.Level` at the send.

## Rewrite rate

Present: `newbie.go` 145 lines. New: `newbie.go` 178, `errand.go` 40, `doc.go` 24, the entry 37
(279 lines); tests 375 (package) and 84 (entry). About 1.9 times the lines for the same behavior,
the extra being the errand adapter, nil-safety and the doc.
