# Spots for a party

Ships in P2a. Code as after #142 (#353): `claimSpot` (`spots.go:495-541`) tries `claim` within
`MaxTravel`, then beyond (`:509-512`); with neither it sets `retryAt` (`:514`), plans a trip
(`:515-517`), gives its spot back for an active trip (`:518-523`), keeps a held spot it is not
outlevelled for (`:524-526`, `if b.trip.v.active() || (v.held && !b.outleveled())`), tries
`claimOver` when `Overflow` is on (`:527-529`), and a bot holding no claim calls `farmBeside`
(`:530-534`). The registry counts `beside` apart from `held`, toward neither cap nor limit
(`spotregistry.go:23-27,152-167`); `Beside` and `Overflow` are on by default (`spots.go:113`).
`ruleSpot` re-picks when not held, outlevelled, over pack risk or over cap (`spots.go:254`),
`spotRetry` (1 minute, `spots.go:197`) after a fruitless search.

## Claim weight

The leader claims room for the whole party: `claimN(order, n)` takes `n` of a cap (empty spots
first, as `claim`, `spotregistry.go:103-119`); `claimOverN` passes the cap only where held plus `n`
stays within the limit (`claimOver`, `spotregistry.go:126-144`); `farmBesideN(order, n)` picks as
`farmBeside` (fewest beside per monster) and adds `n`. `n` is the leader's party window size,
players included, changed only by a window add or delete, never a death, raise or trip. Members
never claim and never farm beside.

The weight is `n` only while the bot leads its bot party (`lead` slot set, window naming it
leader), else 1: a leader re-weighs to 1 at once, keeping its spot, when its party ends
(`PartySmallWindowDeleteAll` zeroes `World.Party`, `party.go:259-260`: a member of two logged out,
its withdrawal, a panel or GM order, a break) or its slot clears; else the spot stays full to
others (`overCap`, `spotregistry.go:179-183`), its own crowd check subtracting `n` (`crowded`, `spots.go:416-418`), even after
a `go` to it (`command.go:235-236`). It re-weighs on every window event and slot change.

A claimless leader with no room for `n` below any limit farms beside with its whole weight, so
others do not count its members as strangers; it re-picks every decision past `retryAt`
(`!v.held`), and `farmBeside` keeps its spot while a candidate (`spots.go:550-552`). The beside spot
is the leader's spot: members follow, the gather gate applies, `Spot` names it (`status.go:139-141`,
`farming()`, `spots.go:229`).

## Weighted release

Today `release(i)` (`spotregistry.go:193-199`) and `leaveBeside(i)` (`spotregistry.go:169-176`)
take 1, called once by `leaveSpot` (`spots.go:601-610`). The brain records `spot.weight` (1 solo,
`n` for a leader); `releaseN(i, n)` and `leaveBesideN(i, n)` take `n` (never below 0), and
`leaveSpot` gives back `spot.weight` from the count the bot sits in. Callers in `spots.go`: the trip
give-back (`:522`), the old spot on a new claim (`:539`), `farmBeside` moving (`:553`), `moveOn`
(`:584`, from an unreachable walk `:274`, a crowded spot `:283`, a death with `DeathAvoid` `:593`)
and `diedAtSpot` (`:596`); outside: `supplytrip.go:121`, `command.go:241`, `brain.go:359`. P1c adds
the release on [joining](members.md#joining), P2a the [give-back](#gatekeeper-trip).

A new claim sets `spot.weight`: `n` for `claimN`, `claimOverN`, `farmBesideN`; 1 for the `go`
claim (`command.go:238-242`), whose order clears the slot first. A size change (formation, end of
leading) is one `reweigh(i, beside, old, new)` under the registry's lock; down, or beside, needs no
check. A held re-weigh up may pass the cap, and `ruleSpot` re-picks (`overCap`): room for `n`
(within `MaxTravel` first, `spots.go:497-512`) moves the party; with none the leader keeps its spot,
re-picking every `spotRetry`, never travelling. `claimOverN` serves a claimless leader and an
`outleveled` or `misfit` holder (`spots.go:524-529`), and `farmBesideN` only a claimless one
`claimOverN` found no room for.

## Crowd check

`crowded` (`spots.go:402-418`) skips party members and subtracts `Held + Beside - 1` (`:418`); it
subtracts `Held + Beside - spot.weight` instead (a solo check is today's), so a party of 3 does not
need `Crowd + 2` strangers. A solo bot where a party farms beside counts its members as players and
subtracts the party's whole beside weight.

## Fit by level

The leader tells bot members from players by its `lead` list; spot fit and the [model](model.md)
use only bot members. A spot fits when `Below` and `AggroAbove` hold against the lowest bot
member's level and `Above` against the highest (`PartyMember.Level`): safe for the lowest, the top
member out of the server's kill exp falloff. A band wider than `Below + Above` (`wideBand`, 5 by
default) has no such spot; it fits every spot safe for its lowest member instead, by level and by that
member's own [pack model](model.md) against the party's kill time (#1013), and the leader
prices the falloff (#1007): it ranks the fitting spots by the exp an hour the server pays the
party there (`partyExpRates`), ahead of the adena an hour (`claimOrder`): each monster's kill exp
(the datapack's `exp`) times `factor^(top - mob - gap)` past `gap` levels, `top` the party's highest
member, players included (server `npcs_party_rewards.go` `grantParty`, `reward.go`), averaged by
spawn totals, times the party's kills an hour (`packFight` with the bot members present). Those kills are
back to back: the figure has no time between them and so overrates spots far under the party (measured,
not changed: `docs/unfamiliar-spot-deaths.md`, "A party far under its leader, replayed"). The party
bonus and the cutoff scale every spot of one party alike, so the rank leaves them out. The gap and
the factor are the server's `KillLevelPenaltyLevelGap` and `KillLevelPenaltyFactor`
(acis_golang#5638), set on the bot by `-kill-falloff-gap` and `-kill-falloff-factor` (stock 5 and
5/6; [cli](../cli.md#bot-parties)) or the panel's `kill_falloff_gap` and `kill_falloff_factor`
(#1039). The process's spot registry holds them under its lock (`SpotRegistry.KillFalloff`); a
leader reads them at each spot pick, so a panel change reaches it at its next one. Factor 1 is no
falloff: the rank is plain exp an hour. Such a
leader outlevels none of its band's spots (`outleveled`); solo bots keep `Above` and `Outlevel`. A
band within `Below + Above` fits and ranks as before. All of such a band's spots are
within 8 levels of its leader, where leaders die 3 to 4 times an hour; a floor on the pack reading does
not sort them ([replay, #1591](../unfamiliar-spot-deaths.md#a-partys-near-picks-replayed-1591-new-brain-only)). When no spot of the map fits the band, the
leader fits by its own level. The test (`fitBand`) is map-wide, by
level only (`SpotPolicy.fitsBand`), not reach, avoidance or pack risk as `spotCands`: band-fitting
spots only beyond reach (another SCC, past `Wander`, avoided, barred by the model) leave the
candidates empty. The leader then takes a [gatekeeper trip](#gatekeeper-trip) to one, and with no
trip falls back to its own level (`claimOwn`, #849): it keeps a held spot the band or its own
level fits (by level; a band spot left on an `overCap` or `overRisk` re-pick with no other band spot
in reach stays held), else claims a spot of its level in reach for its whole party, past its cap
with every one full (`Overflow`), or farms beside one (`Beside`), giving back a held spot that fits
neither in the same pick, but for a [lower spot](#lower-spot) it keeps (new brain), which it may
also take after the pick (#1373). It never idles into `NoSpotFor`
while a spot of its level is in reach, and re-picks every `spotRetry` (`misfit`) for a band spot
coming in reach. Each fruitless band search logs one line (band, the spot farmed instead), at INFO
while it farms none, else DEBUG, at most once per `spotRetry`. The new brain's line also counts the
spots of the map that fit the band by level (`band_spots`) by the first step of the pick's scan that
refuses each (#1373): `held`, `route` (refused by the route question), `avoided` (a failed walk or a
death), `far` (past `MaxTravel` and `Wander`, a trip's ground), `closed`, `covered` (a learned
pack), `model`, `member` (a wide band's lowest member), `bars` (the breaker or the fleet's record)
and `nav` (no walkable ground or walk). Two more read the trip, which was asked for first and
planned none: `far_fit`, the far spots that are open, not covered and pass the model (a trip's goals
may also be spots counted under `nav`, so only with both 0 has no trip a goal), and `gates`, the gatekeepers within `MaxTravel` of where the leader stands (0: no trip
from here). The claim cap has no count: with no candidate no spot reached a claim. No pin flag is
needed: a pin past
`MaxSpread`, or an auto party up to one `PartyTick` after a level-up past it, sees the wide band's
fit.

## Lower spot

New brain only (#1373, owner decision 2027-01-01; `internal/brain/spots/partylow.go`). A leader of
bot members with nothing of its levels to take, neither in reach nor by a trip, takes a spot far
under them rather than break its party up on "no spot". It is the only fallback below its own level,
and no bot without a party changes. The [old brain](#fit-by-level) has none.

- **Which spot.** Its highest monster is 18 or more levels under the leader (`partyLowerGap`). A spot
  4 to 17 under is never a fallback (stays there end in deaths); with none 18 under the party does as
  before. The spot is safe by level for the lowest bot member (`Below`, `AggroAbove` against it, which
  `fitBand` hides when no spot of the map fits the band), its pack is one the leader and that member
  last against (the [model](model.md), asked of a band of any width), and no learned pack, closed
  spot or death bar (breaker, fleet record) takes it.
- **When.** Last in a pick, after the route question's and the fleet bar's yields
  (`pickPartyLower`): a spot of the party's levels that only a yield gives is taken before a lower
  one. A spot of its levels farmed beside counts as taken. A trip of the pick holds it off. With a
  demand hunt the hunt spot is claimed first, as before, and a pick for the hunt spot alone takes no
  lower one.
- **Order and claim.** By the party's exp an hour, as a [wide band](#fit-by-level) ranks (a workshop
  leader's hunt still leads), within `MaxTravel` before beyond it, for the whole party, past its cap
  with every one full (`Overflow`); never farmed beside. The route question is asked as of any claim,
  with its own yields. The fleet bar does not yield for a lower spot.
- **Held.** The spot is `lower` (outcomes.jsonl), so the leader re-picks every `spotRetry`, and a
  spot of its levels, in reach or by a band [trip](#gatekeeper-trip), takes it away then. Until
  one can be taken it is kept past `misfit` and `outleveled` (`keepPartyLower`), and past its cap
  with no other with room. One that stops fitting (its pack, a death bar) is given back. The party
  holds a spot, so `NoSpot` stays empty and the organizer does not break it.
- **No trip.** A lower spot out of walking reach is not taken. On the night-7 log 464 of the 510
  breaks with nothing that passes have one in reach; about 10 of the 510 have one by a trip alone.
- **Log.** `party leader: nothing of its levels to take, a lower spot taken`, at INFO, with `spot`,
  `level` (the leader's), `lo`, `hi` (the bot members'), `spot_level` (its highest monster), `gap`
  (`level - spot_level`) and `places`.

## Misfit

`outleveled` checks only the bot's own level against `MaxLevel + Outlevel` (`spots.go:423-426`), so
a leader's formation spot (fit alone: `Below` 2, `Above` 3, `AggroAbove` 0, `spots.go:110-125`)
could keep members 3 lower at a top monster up to `Lmin + 5`, aggressive up to `Lmin + 3`, against
the band's `Lmin + 2` and `Lmin`; level-ups and member changes too. P2a adds `misfit`: leading bot
members, the held spot fails the band fit while some spot of the map fits it. It counts as
`outleveled`: `ruleSpot` re-picks (`!v.held || b.outleveled() || b.misfit() || ...`) and
`claimSpot` keeps only while `!b.outleveled() && !b.misfit()`, so the leader claims a band-fitting
spot, past its cap if needed (`claimOverN`), keeps the misfit spot only while every band-fitting
candidate is too near its limit for `n` (as a solo bot keeps an outlevelled spot with no trip,
`spots.go:513-535`; re-picking every `spotRetry`), and with none in reach and no trip keeps it
while its own level fits it, else falls back to its own level ([above](#fit-by-level)) or gives it
back (below). Like `outleveled` (`spots.go:425`) it reads only a held claim; a beside spot
leaving the fit is no candidate and `farmBeside` leaves it (`spots.go:550-553`).

## Gatekeeper trip

Changed by #397; before it a leader with members took no gatekeeper trip and its members followed by
walking only. The leader now plans its trip as a solo bot does (`claimSpot` calls `planTrip` with
no party gate): `tripSpots` takes only spots that fit its bot members' band (`fitBand`) with room
for its weight (`hasRoomFor`, `spotWeight`), and the budget is its own adena. With no band spot in
reach, and none of the band held or farmed beside (`farmsBand`), a leader of bot members whose
search finds no such spot searches again (#860): for a band spot its party fits within the limit
(`withinLimit`, as `claimOverN`; `SpotPolicy.Overflow`), then for any band spot, where it farms
beside (`SpotPolicy.Beside`). Each tier is a search of its own after the last found nothing, so a
spot with room under the cap wins however dearer its path. On landing the spot rule claims past the
cap or farms beside as anywhere (`claimSpot`). A band spot in reach at its cap is shared or farmed
beside where the party stands, and a held band spot past its cap kept, rather than teleport from
one full spot to another; a solo bot plans as before. There is no party
teleport on the server: every member talks to the gatekeeper and pays its own fee (server
`gatekeeper.go` `Service.Teleport`, `pay`), and no bot of the party whispers another (D29). So:

0. **Fare.** A leader carrying a stranded member (#970) holds the trip before its walk to the
   gatekeeper until each carried member holds the path's fees, a bot of the party handing it the
   adena it lacks by trade; a call none pays ends the trip, and the party takes the far walk on a
   route safe for its lowest member ([stranding](rooms.md#stranding)).
1. **Gather.** At the gatekeeper, its list open, the leader holds the destination's link while a
   living bot member stands beyond `GatherRange` from it but within `FarAway` (the
   [gather gate](#gather-gate), `gatherHold`), at most `GatherWait`. Members walk to it under rule
   `follow`.
2. **Same teleport.** A `join` member that sees its leader jump (`TeleportToLocation`, which the
   server shows every player in sight, `restartpoint.go` `relocateLivePlayer`) from within 400 of a
   gatekeeper of the travel map to within 200 of one of its destinations (the server scatters the
   landing by 20) plans that destination of that gatekeeper (`partyTripEvent`, `travelTrip.follow`)
   and takes it under rule `travel`; rules `leader` and `follow` and the leader-teleport supply trip
   leave it alone meanwhile. Each bypass passes the bypass gate (`gateBypass`), each leg and click
   the frame pacer, as a solo trip's.
3. **Fee short.** A member that cannot pay (adena under the price or past its `MaxPrice`), has
   karma (`KarmaPlayerCanUseGK`), or whose trip the server refuses (no teleport in
   `tripDepartTimeout`) leaves the party cleanly (`leaveParty`): slot cleared (`PartyLeft` `left`, the
   organizer drops and cools it down), withdrawal, leader watch reset, so no whisper or `/unstuck`; it
   plays solo.
4. **Regroup.** Landed, the leader hunts nothing (rule `travel` holds the spot rule, `regrouping`)
   until every living bot member stands within `GatherRange` of it, in sight or reported, however
   far it was, at most `GatherWait`; on a path of several teleports it regroups before each. A
   member that missed the trip (out of sight of the jump, or no route to the gatekeeper) answers it as
   any leader teleport ([members](members.md#events)): its Scroll of Escape, else a walk to the
   leader's last reported position, dropped after `BehindFor`.

A leader's gatekeeper supply trip (D16) is followed the same way; its Scroll of Escape recall is
answered by the members' own recall or walk (P2b). The leader does not wait for them in town: the
gather gate holds it at its next spot.

An `outleveled` or `misfit` holder with no candidate in reach and **no trip** either (no fitting spot
past reach with room for its party, within its limit or to farm beside, or no adena) first falls back to its own level
([Fit by level](#fit-by-level), #849): a `misfit` spot its own level fits is kept. A spot that fits
neither, with no spot of its level to claim or farm beside, would be kept for good, so it gives the
spot back (`leaveSpot`, the whole weight), farms beside nothing, and `NoSpotSince` starts; the spot
fails the fit, so it is not reclaimed, until `NoSpotFor`
([organizer](organizer.md#breaks-and-drops)) breaks the party. The new brain keeps and takes a
[lower spot](#lower-spot) here instead, and breaks only with none.

## Gather gate

At its spot (and at the gatekeeper before its teleport, [above](#gatekeeper-trip)) the leader picks no new target while a living bot member stands farther than
`GatherRange` (1200, inside the 1500 party range) from it, for at most `GatherWait` (60 s); a
member beyond `FarAway` (10000) does not hold it.

## Tests (brain unit, P2a)

- `TestPartyClaimN`: a party of 3 claims 3, skips room for 2; a member leaving: held -1 in one step;
  a member's death, raise or trip: unchanged; a player joining at a cap-3 spot: 4, then a move to
  room for 4 in reach, or with none kept over cap, no trip, re-pick 1 minute later; the leader's
  trip, death and stop restore held; all fitting spots at cap: a claimless leader of 3 takes one
  whose held plus 3 stays within its limit, not one with room for 2; all too near: beside +3 (held
  unchanged, `Spot` set), a member leaving: beside 2 in one step, room for 2 freeing: claim 2 and
  beside -2, stop: beside restored; a solo `go` after a leader's slot cleared takes and returns 1;
  a leader of 2 whose member logs out: held 2 to 1 in one step, spot kept, 2 again on re-invite; a
  leader of 3 withdrawing on `unparty`: weight 1 (held -2 in one step), a whispered `go` to it keeps
  held 1 and returns 1; a leader of 3 beside whose party disperses: beside -2; a slot clearing while
  leading: weight 1 at once.
- `TestPartyCrowdOwnWeight`: a leader of 3 alone (`Held` 3) is crowded by 4 strangers (`Crowd` 4);
  with another bot's claim (`Held` 4) by 5; a leader of 3 beside (`Beside` 3) a spot one bot holds
  by 5; a solo bot (`Held` 1) where a party of 3 farms beside is not crowded by the party's 3
  players and 3 others, and is by them and 4 others; a solo check is today's.
- `TestPartySpotFitByLevels`: bot members at 10 and 15 fit only top-monster-12 spots; at 10 and 16
  none; a player member at 30 changes nothing.
- `TestPartyHeldSpotMisfit`: leader 15 on a top-17 solo spot, member 12 (band `[12, 14]`): a free
  top-13 spot in reach (no aggressive above 12) is claimed, also at cap with room for 2 within its
  limit; with no spot of the map fitting the band it keeps its own; with band-fitting spots only
  beyond reach it keeps its own-level spot (held 2), re-picking every `spotRetry` (#849). Leader 15 on a top-15 spot (no aggressive above 12), member 12, the top-13 spot too
  near its limit for 2: it keeps the misfit spot, re-picking every `spotRetry`; the member reaching
  13 (band `[12, 15]`) clears `misfit`, and it stays when the top-13 spot frees. A member 12 joining
  14 and 15 at a top-16 spot re-picks the next decision; a beside spot leaving the fit is left at
  the next re-pick; a solo held spot is kept as today.
- `TestPartyLeaderOwnLevelSpot` (#849): leader 15, member 12, the band's only spot in another SCC
  or avoided, no trip: it claims a spot of its level (held 2), shares a full one within its limit
  (6 to 8), farms beside one at its limit (beside 2); a band spot in reach at its limit: beside it;
  a held misfit of its own level is kept past `spotRetry` with another of its level free (no hop);
  a held spot of neither is left for one of its level, for beside one at its limit in the same
  pick, and given back with none (INFO line, `Spot` empty); every fruitless band search logs one
  line.
- `TestPartyLeaderKeepsBandSpot` (#849): leader 6, member 5, re-picking past the cap of its band
  spot (aggro 7: the band's, not its own level's) with a free spot of its level in reach: it keeps
  the band spot.
- `TestPartyGatekeeperTrip` (#397): a leader with members plans its trip as alone; none when the
  spot past reach has no room for its party with `Overflow` and `Beside` off; leader of 3 at 21 on a top-15 spot (past `Outlevel` 5),
  nothing in reach: a trip, spot given back (held -3); with no adena: no trip, spot given back, not
  reclaimed; one candidate in reach too near its limit for 3 and no trip: spot kept, re-pick every
  `spotRetry`; a solo bot as today.
- `TestPartyTripFallback` (#860): a leader of 3 whose only band spot past reach is at its cap (3
  of 3, limit 9) plans the trip and claims past the cap on landing (held 6); one at its limit plans
  it and farms beside on landing (beside 3), as does one at its cap with `Overflow` off; none with
  `Beside` off at the limit, both off, solo, or no adena; a spot with room under the cap by a dearer
  path (3050 against 1230) wins; a band spot in reach at its cap is shared there and a held band
  spot past its cap kept, with no trip; a held spot off the band is given back for the trip.
- `TestPartyTripGather` (#397): the destination's link held for a member at 2000 until 60 s; at
  once for one within 1200, past 10000, or none.
- `TestPartyTripRegroup` (#397): landed, the leader holds while its member is reported at the start
  or not reported, until it comes within 1200 or 60 s; a solo bot hunts at once.
- `TestPartyGatherGate`: a member at 2000 holds the leader's next target until within 1200 or 60 s;
  one at 12000 does not.
