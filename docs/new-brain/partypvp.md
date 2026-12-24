# The party's PvP on the new brain

Notes of the `olympiad-partypvp` lane (part of #1164 and #1092). `internal/brain/partypvp` is the port of
`internal/botclient/pvp_party.go` (docs/pvp/party.md, X9): in any party, whoever leads it, the bot fights the
party's enemy set, the enemy healer first, peels for its healer and leader, and its healer buffs and stands
behind the leader. The rows are `party buff` and `party fight`. There is no packet of its own: it reads `Attack`,
`MagicSkillUse` and `MagicSkillLaunched` (through pvp's world model), the party window and the abnormal effects.
Rule names, attribution and every condition are the present ones.

## The entry

`feature_partypvp.go`: the place `partypvp`, `FeaturePartyPvP`, the tag `partypvp`, a wire and no always part. It
supplies the two rows and no handler or sent hook (its casts go through combat's one cast path, whose sent hooks
are combat's and the buffs'). It sets:

- `combat.Hooks.PartyFoes` (the D71 interface 2: the value itself, set only from a built value, so no typed nil
  defeats combat's check), `SelfHealer` and `Peels` (`pvp` does not set `Peels`; the doc on the field says
  "(pvp)", docs/new-brain.md says partypvp's whole body);
- `pvp.Hooks.PartyStrike`, `HealSeen` (the hooks pvp's `Keep` calls where the present `partyStrike`, `healSeen`
  and `launchSeen` ran, with their own reaction), `PartyFight`, `PartySleep` (D71 interface 13), `Sleeps` and
  `Forget`, `ForgetPet`, `ForgetAll`.

## Choices

1. **The state is the value's.** `hits` (the party's hits by attacker) and `struck` (what the bot or a member
   hit) are `PartyPvP` fields, no longer pvp's: `Forget` drops both of an object that left sight, `ForgetAll` the
   bot's own warp, as the present `DeleteObject` and `TeleportToLocation` did. `ForgetPet` drops the hits of an
   object announced as a non-summon: the present brain keeps them, but a hit of an object that is no player and no
   summon never counts as an enemy (the enemy set takes players), so no decision changes; the hook is the free
   place pvp left, and a re-announced id carries no stale hit.
2. **`assisted()`** is `Orders.Assisting()`, else the party's leader when that is another: the present
   `b.assisted()`, kept in the package so a set without the orders feature still follows the leader (the
   present brain has no such set).
3. **The buff retry** reads `Buffs.BuffedAt`, which `Buffs.Sent` fills for a PvP self step too, so the Mental
   Shield on each patient and Deflect Arrow wait `buffRetry` as the present `buffedAt` made them. The docs'
   call graph does not list buffs for partypvp; the value is read through `Deps.Buffs`, nil-safe (off, the
   retry never holds).
4. **`healerStand` without navigation** moves in a straight line, as the present `nav == nil` branch: the
   walker is built with `BrainConfig.Nav`, so `Cfg.Nav == nil` is the same fact; with navigation it is
   `Walker.GoTo(..., walk.Slop, walk.Follow)` and an unreachable place gives the turn back.
5. **`partySleep` stays white-box**: its own package tests (`TestPartySleep`), no spec, as the lane note says.
6. **The exports it needed** (all small, nil-safe, each tested): `Pvp.React` (also the Olympiad's), `Pvp.InReach`
   (the present `inReach`), `Pvp.ControlDue`, `pvp.Steps` (`pvpSteps`), `pvp.Lands`, and `Combat.SideCastOn`
   (the tail of the side cast `otherCast` has, for a target the caller picked: sets `side` and `sided`, then
   `SideCasting` or the select). They add no sender: the select and the cast are the existing ones.
7. **The duel row's foes** are the duels feature's: `PartyFight` reads `Pvp.InDuel`, which is what the present
   `inDuel` was. `TestSpecPartyPvPNoPartyFightInADuel` (tagged `partypvp, duels`) is registered here, the second
   of the two features to land.

## Pacing

A cast is `Combat.CastOn`, `Fight` or the side cast: the skill's reuse, `castTimeout` and the frame pacer; a buff
on a patient waits `buffRetry` (a minute); the healer's walk is one walker segment a decision. No sender is new.

## Cost

The per-decision allocations of `hitters` and `enemies` are the present ones (a map and a slice per call), ported
as they are; docs/brain-baseline.md's party-crowd measurement compares them against the present brain.

## Rewrite rate

Present `pvp_party.go` 448 lines; new `partypvp.go` 579 lines (with the comments of the form the package
follows), `doc.go` 19, the entry 47, the exports 43 (`pvp`) and 23 (`combat`).
