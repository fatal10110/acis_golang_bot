# The siege on the new brain

Notes of the `field-modes` lane (part of #1164 and #1092). `internal/brain/siege` is the port of
`internal/botclient/pvp_siege.go` (docs/pvp/siege.md, D41): every bot walks out of a running battlefield it does
not fight in; a bot of a registered clan with Siege mode on finds its castle from the siege lists, walks in and
fights the other side. The bot never registers (no `RequestJoinSiege`, no `RequestConfirmSiegeWaitingList`).
The rows are `siege leave`, `siege` and `siege fight`. The fight rule's rule 3b, the flag guard and the duel
ground already read the siege through pvp's hooks; this package is the memory and the three rows. Rule names,
attribution and every condition are the present ones.

## The entry

`feature_siege.go`: the place `siege`, `FeatureSiege`, the tag `siege`, **an always part and a wire**.

- The **always part** is `siege leave`'s (the present row is `always: true`, `TestHunterRuleRows`): it builds the
  value (`siegeOf`), supplies the row and writes every field of the packages that read the memory of the
  battlefields, because the present brain keeps that memory for every bot (the 283 and 284 notices, the walker's
  `siegeArea`, the spots' `siegeBlocks`, the fight rule's `sameField`): `pvp.Hooks` `FieldHolds`, `FieldSeen`,
  `SameField`, `SiegeAlly`, `SiegeFoe`, `CombatZone`, `SiegeDied`; `combat.Hooks` `SameField`, `SiegeAlly`;
  `spots.Hooks.SiegeBlocks`; the walker's late hook `SiegeArea` (`walkHooks()`, a pointer to the kernel's late
  fields, which builds no walker); and `Pvp.AddWake(s.Wake)`. These are field writes and a wake source, none of
  them a `supply*` call, which `gated` refuses there. `takesPart` is false without `PvP.Siege`, so a persona that
  does not name the siege only leaves a running battlefield, as before.
- The **wire** supplies `siege fight` and `siege`, the sent hook `siegeSent` (`ActSiegeList`) and the handler
  `siegeWarp` (after `arenaWarp`, the order `events.go` pins).

## Choices

1. **The walker is looked up, not taken.** The always part may not build the kernel's walker (`walker()` registers
   a handler, a call and a wake source, which `gated` refuses), and it runs before the walker of a set whose
   features have not wired yet. `Deps.Walker` is `func() *walk.Walker { return b.kernelValues().walker }`, read
   when a rule runs; nil (no feature of the set walks) is an unreachable walk: `siege leave` holds one turn per exit (an empty
   action) before it latches stuck and lets the later rules run, as the present brain's `goTo` with no navigation does. Every preset's walker is built by
   combat.
2. **The own teleport reaches the siege through the wake source too.** The present `siegeTeleported` runs from
   `OwnWarp` for every bot. A handler may not be registered in the always part, so a set that does not name the
   siege would keep `leaving` and `stuck` across a restart's teleport (and `leaving` walks toward the exit of a
   field the bot was banished from). `Wake` therefore resets on the bot's own `TeleportToLocation` that is not
   `Fast`, in pvp's `Keep`, for every set that has pvp; the handler `siegeWarp` of a set that names the siege does
   the same reset again (idempotent), so the registered name is there for the contract and the two cannot
   disagree. Without pvp there is no 283 either, hence no field and no walk to reset.
3. **Its events come through pvp's world model**, as the olympiad's (olympiad.md choice 2): `Wake` takes the
   bot's `UserInfo` (its siege side from the relation field), the two lists and the own teleport, and returns
   `Pvp.React(now)` where the present `pvpReact` was called. The 283 and 284 are pvp's `Hooks.CombatZone`
   (`pvp/duel.go`, not in an Olympiad match). A set without pvp sees none of them: no preset has the siege
   without pvp.
4. **`FieldSeen` is the memory itself**, every field a 283 showed, whether its block lapsed or not (the present
   `duelGround` iterates `siegeState.fields`); `FieldHolds` is "the battlefield the bot stands in"
   (`battlefield(now)` lapses what is old). They are two hooks because pvp's duel ground and its flag guard ask two
   different things (playerhunting.md choice 1).
5. **The zone geometry** (`exits`, `entries`, `edgePoints`, `zoneDist`) is a copy in this package; pvp's
   `zoneEdge` is `pvp.ZoneEdge` (new export) and the edge margin `pvp.ArenaEdge`. #1469 owns folding the copies.
6. **The stand levels and the toggle.** `aboveStand` is a second copy (the first is playerhunting's); the toggle is
   the kernel's one `kit.SitStand` by pointer from `kernelValues`, as duels takes it (the always part supplies no
   sent hook).
7. **The list requests** are the `siegeSent` hook's count: the sent hook of an always part is refused, so it is
   wire's, and a set that does not name the siege asks no list anyway (`siegeOn` needs the mode). The request is
   a bypass-gated frame (`Action.Gate` treats `ActSiegeList` as the bypass gate, `TestSpecSiegeListsKeepTheBypassGate`).
8. **`SiegeDied`** is set in the always part with the rest: `Died` does nothing unless the bot takes part
   (`siegeOn`), so a set that does not name the siege keeps no death count, as before.
9. **The constants are copies** (`siegeLength` 120 minutes, `siegeCastles` 9, `siegeListWait` 5 s, `siegeDeaths` 5,
   `siegeMargin` 300, `siegeDepth` 400, `siegeArrive` 100, `siegeClear` 100, `siegePocket` 200); no `surface_*`
   export was needed.

## Pacing

A list request is one bypass-gated frame (`RequestSiegeAttackerList` or `RequestSiegeDefenderList` have no flood
protector on the server, `network/client_dispatch.go`), one per bypass gap, at most `siegeCastles` per siege state
change; every walk is the walker's under the frame pacer; the fight is `Combat.Fight`. No sender is new.

## Rewrite rate

Present `pvp_siege.go` 618 lines; new `siege.go` 794 lines (the nil-safe methods and the hook forms of what the
present brain called as methods), `doc.go` 18, the entry 82.
