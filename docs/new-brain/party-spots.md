# The party's spot side: crew, gather, strand and travel (`internal/brain/party`)

Notes of the `party-spots` lane (part of #1162 and #1225, NB10, group 3). `crew.go`, `gather.go`,
`strand.go`, `travel.go` and `spots.go` of `internal/brain/party/` are the port of the present brain's
`party_danger.go`, `partyhunt.go`, `party_member_fit.go`, the exp rates and the gather of `partyspot.go`,
`partystrand.go` and `partytravel.go`. The lane has **no entry**: no `feature_party.go`, no spec
registration (`party` does not join `brain.Tags()`, so no tag becomes due and no `TestSpec...` is retagged
or split; they stay on the present brain). Rule names and attribution are unchanged. The package starts no
goroutine, sends no frame itself and reads no clock (the clock is the `now` of each call).

## What is the same

Every condition is the present one, line by line. What the lane adds to the present brain's text is
nothing but the form: the exported methods are nil-safe (each is called on a nil `*Party` by
`TestNilReceivers`, and on a party built over none of the features below it by
`TestSpotSideNilPackages`), the state of the side is the `spotSide` value of `spots.go`, and every
upward call of section 5 is a method here the entry sets as the hook of the package that reads it.

## The bug fixed in both brains: #1225, second half

`strandsAt` asked "where does a bot left at this place walk home, and where does a death there restart
it" and answered both with the town nearest. A death restarts in the town of the restart point of the
region (`escapeTown`, `Trip.EscapeTown`), which is not always the nearest: the Turek spot is nearest
Gludin and its region restarts in Gludio. `strandsAt` now judges the walk half at the town nearest and the
restart half at the escape town, and the bot is stranded where **either** has no spot of its level and no
way back its adena pays. `wayBack` of a town starts its fare from that town (a town is its own nearest),
so the two halves are two calls of it. The restart half falls back to the nearest town without restart
points, so a map without them judges as before.

Spec first on the present brain (`spec_party_strand_town_test.go`, the Turek spot, one spot of the bot's
level by one town, a gatekeeper either way for 1000): the row "the spot by the nearest town, the fare
short" was RED (the bot stayed; the restart town Gludio has no spot and no fare in hand), then
`strandsAt` was fixed in `partystrand.go`. The three other rows hold before and after (the walk half is
the old behaviour, the "fare in hand" rows stay). The same four rows are package tests on the new brain
(`TestStrandTickRestartTown`). Existing rows of `TestSpecPartyStrandWithdraws` and `TestPartyStrandLeave`
are untouched and pass.

## Hooks the entry sets (the wire call)

The spot side reads nothing from features above it (`SpotsHooks` is empty); what it exposes is set by the
entry as the hook of the package that reads it:

| Package | Hook | From (method of `*Party`) |
| --- | --- | --- |
| spots | `Crew` | `Crew` |
| spots | `ClaimHunt`, `PartyExpRates`, `MemberDie`, `LogNoCarryTrip` | the same names |
| spots | `Left` | `Left`, chained after farming's (`Arrived` is not the party's: the present arrival clears no gather clock) |
| death | `Crew` | `Crew` |
| farming | `Gathering` | `Gathering` |
| trip | `GatherHold`, `Regrouping`, `CannotFollow` | the same names; `FareHold` is the party-fares lane's (docs/new-brain/party-fares.md) |
| status | `Stranded`, `Carried` | the same names |
| prompts | `SetStrandLeft` | `StrandLeft` |
| follow side | `FollowHooks.BotsBehind` | `BotsBehind` |
| training | `Held` | the entry's closure `view.Leading(w) \|\| party.Carried() \|\| spots farming` |

## What the entry calls (rows, handlers, sends)

| Kernel name | Method | Note |
| --- | --- | --- |
| call `endJoinTrip` | `EndJoinTrip(now)` | also the first step of `PartyTripEvent` |
| call `partyStrandTick` | `StrandTick(now)` | the withdrawal is orders' rule `command`, one per party left |
| call `carryTick` | `CarryTick(now)` | |
| call `headBackTick` | `HeadBackTick(now)` | plans a trip only; the gatekeeper bypasses are the trip rule's |
| call `tripToBotLeader` | `TripToBotLeader(now)` | |
| handler `partyTrip` (TeleportToLocation, before Apply) | `PartyTripEvent(ev, now)` | |
| handler `partyEnd` (after Apply) | `PartyEnd(wasIn, member, now)` | the entry reads `wasIn` and `member` before Apply |
| wake source | `StrandDue()` / `StrandSpend(now)` | the present `wakeBy(now + partyEndSettle)`: a `kit.Alarm` |

## Choices

1. **The follow side's helpers are reused** (#1476 merged first): `nearestTown`, `escapeTown`,
   `mateAt`, `onFoot`, `playerLed`, `ownTrip` and `info` are `Party` methods of `town.go` and
   `follow.go`; `SpotsDeps` is empty, because the spot side reads the follow side's `FollowDeps`
   (`Walker`, `Log`, `Build`, `PartyBuffer`, `SupplyTrip`, `Training`), one wire call for both. A bot's
   `Trip.FollowTrip` and `Training.HopDriving` are #1476's.
2. **`Stranded` and `Carried`** moved from `follow.go`'s stubs to `strand.go` (the two stubs are deleted, as
   party-follow's notes leave them to this lane).
3. **`PartyTrip` and `TownOf`** are party-follow's; nothing here needs them.
4. **The exact-time wake.** The present `wakeBy(t)` keeps the earliest time; here one `kit.Alarm` does
   the same, and the entry adds it to the kernel's wake sources as partybuffer's `Due`/`Spend` are.
5. **`knownGM`** is `cfg.Authority.KnowsName` (nil Authority: false); `playerLed` reads
   `Orders.Followed()`; the arena check is `Hooks.ArenaTrip`, the trainer hop `Training.HopDriving`.
6. **The gather's buffs half** calls `PartyBuffer.SlotBuffsDue` and `BuffHold`; the lag half needs
   `bufferMate` and `partyBuffReach`, exported from partybuffer as `BufferMate` and `BuffReachRange`
   rather than copied.
7. **Fares were off here.** `FareHold` was not set, `noTripUnpaid` was only a log reason, and the fare parts of
   the present `TestPartyCarryingLeader` stayed with group 4: the party-fares lane set the hook and ported
   them (docs/new-brain/party-fares.md).
8. **Not ported as package tests**: `TestKillFalloff*` (the falloff is `botclient`'s own type, which
   stays), the shipped-datapack healer test, and the wide-band fixtures that need the leader brain's
   squire builds (their rows are the specs of #1466, on the entry). Ported: the crew's composition
   (`TestCrew`), the die time (`TestMemberDie`), the exp rates (`TestPartyExpRates`), the workshop
   leader's hunt value (`TestWorkshopPartyHuntValue`), the no-carry-trip log (`TestLogNoCarryTrip`),
   the gather and its buffer half (`TestGathering*`, `TestBufferGatherHold`) and the head back
   (`TestHeadBackTick*`, `TestHeadBackLeaderChange`, `TestHeadBackLowerTrip`,
   `TestHeadBackStarterTrip`).
9. **The guards of `stranded()`.** `Held` is live: a go order claims through `Spots.GoTo`
   (`spots/goto.go`), which sets the held spot without a pick and leaves the pick's old reason, so
   without the check a bot sent to a spot would still be stranded (`TestStrandedHolds`). `Stuck` and
   `Beside` are defensive: the pick clears its reason at its start (`spots/claim.go`), the earning
   claim returns before a reason is set, and a stuck bot never picks, so no state of the exported
   surface has a reason with either.

## Exports added outside the package

`botclient/surface_party_spots.go` (names and wrappers: `PartyStrandHold`, `PartyEndSettle`,
`NoTripUnpaid`, `NoTripNone`, `KillFalloff.Share`, `GrantedLevel`, `HealOf`); `spots/export_party.go`
(`EarnMargin`, `NoSpotLogEvery`, `Ashore`, `ClaimableLower`, `Stranding`, `RetryLeft`);
`partybuffer/export_party.go` (`BuffReachRange`, `BufferMate`).

## Pacing

Nothing here sends a packet. `StrandTick` asks orders for one `RequestWithdrawParty` per party left (rule
`command`, under the frame bucket; the server gates it no further, `network/partymatch.go`
`withdrawParty`); `PartyTripEvent`, `HeadBackTick` and `TripToBotLeader` only plan or begin a trip, whose
talk, list link and destination link are the trip rule's, spaced as every trip's (`TravelPolicy.Gap`
between trips, the bypass spacing of the pacer); a member's follow of its leader's jump pays its own fee
(`gatekeeper.go` `Service.Teleport`).
