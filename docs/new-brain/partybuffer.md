# The party buffer on the new brain

`internal/brain/partybuffer/` is the port of `internal/botclient/party_buffer.go` and of the assist
plan of `support.go` (`assistPlan`, `leaderHit`, `assistTarget`; #1162, NB10, part of group 3): the
rows `combat rebuff` and `buff reach`, the filter `bufferStays`, the handlers `buffLapse` (PartySpelled,
before `Apply`) and `leaderHit` (Attack, MagicSkillUse), the plan's alarm as a wake source, and the facts
of a buffer that combat, rest, status, orders and buffs read through their hooks. The entry is
`internal/brain/feature_partybuffer.go`, place `partybuffer`, tag `partybuffer`.

## What is the same

Rule names and attribution (`combat rebuff`, `buff reach`: `FeaturePartyBuffer`), the filter slot
`bufferStays` returning the kernel's `staysRows`, the handler names and their places in the lists, every
condition of the rules, the retry (`buffRetry`, a minute per buff per target, read through
`Buffs.BuffedAt`), the walk (`walk.Place`, arrive at `partyBuffReach / 2`, re-anchored past
`Follow.Repath`, a minute's hold after an unreachable walk), the hour window of the lapses and the
`party_buffs_lapsed_total` metric. No new frame and no new limit: casts are `Buffs.KitRebuff` through
combat's `CastOn`, walks the walker's. The seven `RestRebuff*` specs are registered for the new brain
and pass unchanged on both.

## The retag

`TestSpecOrderBufferStaysBeforeRules` is retagged `party, partybuffer, kernel` (a comment; the
assertions are unchanged). It joins its slot through the panel command, whose carrying out
(`orders.Hooks.SetSlot`, which writes the slot the buffer reads) is the party's; on a brain without
the party the join is a no-op and the bot visits the trainer. The filter itself is held in the package
by `TestStays` over the slot, and the entry by `TestPartyBufferEntry`. The spec registers with the
party feature.

`TestSpecOrderBuffLapseBeforeApply` is retagged `partybuffer` (it was `partybuffer, party`; a comment, the
assertions unchanged). It joins through the leader's invitation, the prompts' answer, and passes on the new
brain with no party feature (review of #1467), so it registers now and holds `buffLapse` before `Apply`
end to end.

## Hooks of the package

| Hook | Set by | Off |
| --- | --- | --- |
| `PartyTrip` | party (`partyTrip`) | false: the walk goes at any time |
| `TownOf` | party (`townOf`, a town zone of the travel map, else the circle around a town) | none, and then `Stays` is false |

The off answer of `TownOf` is the one that skips nothing. A buffer that cannot tell the town cannot
say that its leader is out of one, and a stay that never ended would hold every town errand of a bot
with a slot. The slot is written only by the party's `SetSlot`, so without the party there is no slot
and the answer does not matter in practice; with it the party sets the hook in the same change that
sets the slot.

The defended target is not a hook of this package: row `assist` belongs to the party feature
(`playTable`), which reads the plan through `Target`, `Seen` and `AssistTarget`. Combat's
`Hooks.DefendTarget` stays the party's. D71's interface 12 (`defendTarget`, `partyTrip`) is the design's
reading had the row been the buffer's.

## What is set here

| Package | Hook | From |
| --- | --- | --- |
| combat | `BuffsMembers`, `AssistTarget(now)` | `BuffsMembers`, `AssistTarget` |
| rest | `BuffsMembers`, `RebuffCost`, `LeaderEngaged` | the same names |
| status | `BuffsMissing`, `BuffsLapsed` | `BuffsMissing`, `BuffsLapsed` |
| orders | `AssistTarget() int32`, `DropPlans` | `Target`, `Drop` |
| buffs | `MateAt` | `MateAt` (the `seen` answer dropped) |

The two assist hooks are different functions. Orders' `AssistTarget` has no `now` and is read by combat's
`leaderTarget` (a step on the leader's target): it is the raw plan target, with no delay, window or
reset, as the present `b.assist.target` is. Combat's `AssistTarget(now)` is the present
`assistTarget(now)`: nothing before the delay, and the plan is dropped when the window passes or the
bot may no longer fight the target.

`DropPlans` is set directly on the orders' hook: the plan's `Drop` first, then the hook found there (the
party wires after this package, so it finds this one and chains its own defend plan's drop after it, as
the hand-off says; `partybuffer.Drop` is the assist half of the present `holdStill`).

## Exports the party calls down

All nil-safe, off answers in each comment: `SlotBuffsDue(slot, now) []Key` and `BuffHold(due, since,
now)` (the leader's and the pulling members' hold on a fresh pull, each with a `since` map of its own),
`MateAt`, `Stays`, `BuffsMembers`, `Target`, `Seen`, `AssistTarget`, `Drop`, `LeaderEngaged`. `Key` is the
package's `(Target, Skill)` pair, which replaces the unexported `buffKey` of botclient.

## Differences from the present brain

- `assisted()` is `Orders.Assisting()` (the panel's assist order) else the party's leader when another,
  with orders off the party's leader alone: the present `assisted()`, which `Orders.Assisted()` also is,
  but readable from a brain whose orders value is nil.
- `onErrand` is a func the entry passes: `b.errandFact().Active`. The present `onErrand` also holds
  the valuables round, which is not on the new brain; the valuables lane adds it to the fact.
- `kitBuffDue` is combat's `BuffDue` for a member: `kitBuffFor` keeps a cubic and a Self buff to the
  bot, and the bot is no entry of `Party.Members`, so the private cubic path of buffs is never taken
  for a member.
- `wornKind` and `partyBuffReach` are a third private copy, with combat's and buffs' (the note of
  `buffs` says the buffer's lane takes the reach over; combat and buffs sit below the buffer, so the
  constant lives where it is read until a package below both takes it: `kit` or `view`). `slotNames`
  is a copy of `view`'s.
- Combat gains `MaySupport`, exported for the walk's target pick; `botclient` gains
  `surface_partybuffer.go` (`PartySpelledPlayer`, a constant).

## Hand-off to the party's entry

Two differences from the present brain the party's entry must settle, since the assist plan lives
here and row `assist` is the party's:

- The present `leaderHit`, `buffsMembers`, `leaderEngaged` and `mateAt` run whatever the persona names
  (`brain.go:966` and `:987`, no `Has(FeaturePartyBuffer)`), and row `assist` needs only `FeatureParty`.
  Here the assist plan, `AssistTarget` and `LeaderEngaged` exist only with `FeaturePartyBuffer`: a
  persona with the party and no party buffer keeps no assist plan, so row `assist` would assist nobody,
  with no error. The party's entry either keeps the plan for `FeatureParty` alone (wiring the plan's
  half of this package without the buffer's rows) or refuses that set.
- With panel orders off, combat's `Hooks.Assist` stays nil, so a step on the leader's target goes on
  any target; the "keeps the plan" decision above covers `AssistTarget` only. The party's entry decides
  whether a brain with no orders sets `Hooks.Assist` itself (from `assisted()` and `Target()`).

No code changes either in this PR.

## Stale after this change

`docs/new-brain.md` is not edited (it would serialize the lanes): its section 2 still lists the eight
specs of the `partybuffer:` bullet as unregistered (seven now are; the eighth waits for the party),
and the notes of section 5 that call `partybuffer` the future owner of the hooks above are done.

## Rewrite rate

Present: `party_buffer.go` 374 lines and the assist plan of `support.go` (about 60). New:
`partybuffer.go` 300, `assist.go` 144, `rebuff.go` 150, `reach.go` 126, `doc.go` 33 and the entry
86 (839 lines). Tests: about 800 lines in the package, 108 in the entry.
