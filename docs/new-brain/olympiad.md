# The Olympiad on the new brain

Notes of the `olympiad-partypvp` lane (part of #1164 and #1092). `internal/brain/olympiad` is the port of
`internal/botclient/pvp_olympiad.go` (docs/pvp/olympiad.md, D42): the registration errand at a Grand Olympiad
Manager, the match state the system messages and the stadium's packets keep, and the rows `olympiad`,
`olympiad wait` and `olympiad entry`. `OlympiadPolicy` (its window, `Open`, `Day`) stays in `botclient`, the
persona's exported policy. The package starts no goroutine, reads no clock and sends nothing outside the
frame pacer. Rule names, attribution and every condition are the present ones; the rows carry no
`karma` or `stays` flag, as the present table has none for them.

## The entry

`feature_olympiad.go`: the place `olympiad`, `FeatureOlympiad`, the tag `olympiad`, a wire and no always
part. It supplies the three rows, the handler `olympiadPage` (the manager's `NpcHtmlMessage`, the name the
template declares) and the sent hook `olympiadSent` (`ActSelect`, `ActTalk`, `ActBypass`, which `Visit.Sent`
and the command check read). It sets:

- `combat.Hooks.InOlympiad` and `OlympiadFoe`, and `pvp.Hooks.InOlympiad` and `OlympiadFoe` (the fight
  rule's rule 0): `Olympiad.InOlympiad` and `OlympiadFoe`, nil-safe, false and none off;
- `classchange.Hooks.NobleDue`: `Olympiad.NobleDue`, the whole present `nobleDue` (not noble, not asked yet,
  `ClassChange.NobleAsked()`, the mode on and the class the policy lets play). Off, the hook stays nil and the
  class master asks for no noblesse. The four specs that play Olympiad are tagged `classchange, olympiad`
  and registered here;
- `pvp.AddWake(Olympiad.Wake)`: the present `olympiadEvent` folded into `pvpEvent`. `Wake` keeps the match
  and the registration with `SystemMessage`, `ExOlympiadMode`, `ExOlympiadUserInfo`, `ExOlympiadMatchEnd`
  and `ExAutoSoulShot`, and returns the PvP reaction time. The reaction is `Pvp.React(now)` (new, nil-safe:
  PvPReactMin to PvPReactMax later, D35), the one draw of the random source the present `pvpReact` made, in
  the same order (the world model's, then the Olympiad's; `GuardWake` draws none);
- `Shots.Disabled(id)` is called, not set: the stadium's strip turned the shot off, rule `shots` asks it on
  again.

## Choices

1. **The visit is no errand of the kernel's list.** The present brain counts the Olympiad visit in no errand
   list, and the status shows it through the last rule (as `sevensigns`). So the package has no `Errand()`, and
   the party lane's gates reach it through `b.visitor` (`Visitor.Pick`, which holds the visit back of a member
   of a player's party and of a bot told to follow). Its give-ups are `errand.Olympiad` at the present
   step and reason pairs.
2. **Its events come through pvp's world model.** The present `pvpEvent` runs every event; the new brain's
   handler `pvp` does too, so `Wake` sees each of them. A set that names the Olympiad without pvp would see no
   answer and every try would end as "no answer"; no preset does (the presets that name the Olympiad name pvp
   too), and `brain.Supports` already refuses the sets the arena and siege hold back.
3. **`classTier`** is `botclient.ClassTier` (`surface_olympiad.go`, a name for the one present function), not a
   fifth copy of the four in `gear`, `playerhunting`, `pvp` and `sevensigns`; #1469 owns consolidating those.
4. **The constants are copies** of `pvp_olympiad.go`'s, as the other packages keep theirs: the system message
   ids (1492 to 1498, 1500 to 1506, 1651, 1657, 1658, 1674, 1689 to 1691, 1750, 1803), the call limit 2 minutes,
   the match limit 15 minutes, four links a visit, the commands `OlympiadNoble 5` and `OlympiadNoble 1`.
   `errand.ShunFor` (10 minutes) is the present `visitShunFor`, `errand.ReplyWait` (5 seconds) its
   `trainerReplyTimeout`.
5. **The per-day counters and `retryAt`** are the value's own state, read only by its rules, as the present
   brain keeps them.

## Pacing

Registering and unregistering are bypasses through the bypass gate, at most `OlympiadPolicy.Tries` of each a
day; a visit follows at most four links and spends at most the visit's clicks; the walk is the walker's, under
the frame pacer; the fight is `combat.Fight`. No sender is new.

## Played live

`TestLiveOlympiadRegister` has arms for the hunter at the PvP modes (`botclient.HunterPvPPersona`) on both brains
(`...HunterPvP`, `...PvPNewBrain`, `internal/e2e/olympiad_live_test.go`; the pvp-live lane, part of #1164): the
persona's `Olympiad` policy is the PvP part's (`defaultOlympiadPolicy`), the scenario shortens its `Wait`. They run
only inside the competition window (18:00 to 23:30 UTC, no GM command opens it, D42): the lane's runs were on the
stack, at 12:26 UTC, and skipped, so none has played yet (#1164): see `docs/new-brain/live-pvp.md`. `DefaultPersona` is accepted by `brain.Supports` since the
field modes lane (arena, siege).

## Rewrite rate

Present `pvp_olympiad.go` 525 lines; new `olympiad.go` 527 lines, `doc.go` 15, the entry 64, `Pvp.React` 8.
