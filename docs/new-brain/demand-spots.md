# The demand spots near the bot's level (`demand-near-level`, #1501, #1365)

Notes of the `demand-spots` lane (part of #1501 and #1365). The switch is `Persona.DemandNearLevel` (cmd/bots
`-demand-near-level-share`, `switches=demand-near-level` in the meter line), off unless set and read by the new brain
only (PQ11): with it off every answer below is the one of `docs/demand-hunts.md` DH1 but the second, and
`TestNearerWants` (off), `TestLowerFallbackIgnoresTheSwitch` and the off rows of
`TestSpecMarketDemandNearLevel` hold that. The second, the pack reading at the claim, holds with the switch on
or off since #1659 (`TestDemandNearLevelSources`).

## The rule

A solo bot (DemandCands is none for a bot in or leading a bot party, DH5) takes a lower spot for a want where:

1. **A monster of the spot drops the want**, however far under the bot it is (`Market.wantSources`, which `DemandCands`,
   `ClaimWantsAt` and the hold ask): the same source rule with the switch on and off.
2. **The spot fits by the reading of its neighbors** (`Spots.DemandFits`): `lowerFits` (every check of the fallback of
   #1425, unchanged) and the pack read as `charmodel.ReadAdded` with `Spot.NeighborPrivates`, the monsters of the spot as
   targets when none of its own is aggressive (`readOdds`, `fightMemo.read`, a map of its own: `packOdds` memoizes the
   mean by spot, and a pick that asks a spot both ways gets each its own). `ReadAdded` over `ReadSum`: by
   docs/unfamiliar-spot-deaths.md `ReadSum` refuses 98-99 % of the spots a bot passes on its own monsters, `ReadAdded`
   86-88 %; the pool of demand spots is small and the readings are for its choice (#1108, #1501). `lowerFits` itself, which
   the fallback and the lower trip use, does not read it; `claimLower` only ranks the spots the reading fails after the
   others (#1659, docs/unfamiliar-spot-deaths.md, "The golem mines").
3. **Nearer level first among want spots** (`Spots.claimOrderWants`, `nearerWants`): the order the spot value gave
   (`claimOrder`) is kept, then each run of consecutive demand spots in it is put nearest the bot's level first (the gap
   to the highest monster of the spot). A far spot is ordered after a nearer one of its run, never dropped. A plain spot
   between two keeps its place, so no want spot passes a plain one that outranked it on the adena an hour. The runs are
   cut within each claim part (the spots in reach, then those beyond `MaxTravel`, claimed apart) and end where the
   undead tier changes (an undead hunter's undead spots stay first).

### The half-drops limit is dropped (2026-12-28)

From 2026-12-24 to 2026-12-28 the switch also had a limit (owner decision on #1365): a monster that gave the bot under
half its drops (`dropShare`, more than 7 levels under it) was no source of a want. The owner dropped it on 2026-12-28
(#1501): bots keep hunting a wanted item at monsters far below them. Why, by the replay of 2026-12-27 below:

- The far lower spots measured the fewest deaths an hour at the spot (15 or more levels under: 1.24 by day, 0.85 by
  night, against 5.8 / 5.3 at 4-7 levels).
- With the limit about 80 % of the replayed bots had no demand spot left (229 of 300 by day and 249 by night with the
  limit, 266 and 276 with the pack reading too; 2 with the switch off).

So the switch now orders the nearer want spots first and reads the pack, and drops no spot for its level. Nearest first
leans a bot to the 4-7 band, which measured deadlier an hour than the far spots: one more thing for a trial to measure
before the switch goes on.

## The walk past the budget

A demand claim whose walk reads risky after the pick has used its 3 refusals is not walked when the bot can do
better (#1690, `spots/route_lower.go`): it keeps a held spot that fits, or takes a lower spot that pays on a walk that
reads neither risky nor crowded, with no want claimed for it. With neither, the demand claim is kept as before. The
numbers are in docs/unfamiliar-spot-deaths.md, "The risky walk past the budget".

A crowded walk past the budget of crowded refusals gives way the same, only where it passes a spot `near` counts
(#1703); the numbers are in docs/crowded-demand-walks.md.

## By the gatekeeper

A demand claim with its want taken goes by a gatekeeper where that costs less than the walk (#1769, `trip.SpotTrip`,
rule "travel"): one teleport toward the claimed spot, under the guards every trip has. The claim is held over it. The
numbers are in docs/crowded-demand-walks.md, "The gatekeeper for a demand claim".

## The spot held

The same rule judges it, or the bot would take a spot and give it back, or keep one it would not take. `DemandHolds`
(the hook that keeps a lower spot past the outlevelled and fallback re-picks while a want claim holds it) asks
`heldNear`: a monster of the held spot that is a source of a hunting claim's item, and the reading of `DemandReadFits`.
Only a bot that takes its demand near its level asks it; another keeps the spot it claimed till the hold ends (#1659).
A level gained does not end the hold by itself. A reading that now refuses, or no monster of the spot giving a claimed
item, does: the re-pick moves the bot and its claims go back with the spot (`ReleaseWants`); with no other spot it keeps
the one it holds, as any lower spot it cannot leave.

## Left as it was

- A demand party's hunt claim (DH5, `ClaimWantsAt(i, false)` after `ClaimHuntSpot`) takes the wants of its hunt's monster
  whatever its level: `nearLevel` is a solo bot's. #1172 and #1177 are the owner's.
- The fallback of #1425 (`lowerTrip`, `lowerFits`; `claimLower` ranks by the reading since #1659, switch or not).
- The plain spots' order, and the want price and the hold (`DemandSettings`).

## Files

`market/demandhunt.go` (`nearLevel`, `wantSources`, `DemandCands`, `DemandHolds`, `heldNear`),
`spots/export_demand.go` (`DemandFits`, `DemandReadFits`), `spots/danger.go` (`readOdds`, `readFits`),
`spots/claim.go` (`wantSpots`, `nearerWants`, `claimOrderWants`), `spots/route_lower.go`, `spots/fightmemo.go` (`read`). Tests:
`spots/near_level_test.go`, `market/demand_test.go`, `botclient/spec_demand_near_test.go` with its fixtures in
`botclient/export_demand_near_test.go`.

## What the home run compares

Bots with `switches=demand-near-level` against those without (deaths, exp and adena an hour:
`scripts/brain-margin -switch demand-near-level`, `docs/brain-margin.md`), by grade: the picks of the want spots, the
recipes found, and the deaths at want spots by the gap under the bot (run 54a3822: 2,734 of 2,914 deaths 15 or more levels
under the bot were at a spot taken for a want; by the hour those spots are the safest measured, below). How many want
spots the pack reading alone takes away is not measured (the replay counted it after the limit).

## The replay of 2026-12-27 (measured with the limit)

`TestReplayThinSpots` (`spots/replay_test.go`) with the switch on and off, under the death price of
#1572 and #1573, over 150 bots of each half of two runs: the day run `00e21c3-recipe-run3` (4.6 h)
and the first 2.3 h of the night run `e99e52e-night4` (with the day run's wants). Neither run had
the switch on.

**No longer measured, or no longer true of the switch.** The replay's funnel does not count the spots that give half
the drops. The "on" figures below, and the pack reading's counts (taken after that step), are of the switch with the
limit: the switch without it has not been replayed.

| new half's bots, day / night | off | on, with the limit |
| --- | --- | --- |
| picks of a demand spot, of 150 | 143 / 149 | 2 / 4 |
| predicted deaths a bot-hour | 1.36 / 0.77 | 1.17 / 0.88 |
| predicted exp a bot-hour, net of deaths | 1.5 M / 1.4 M | 1.7 M / 1.6 M |
| measured deaths an hour of the runs' stays at the spots picked | 1.19 / 1.37 | 1.20 / 2.02 |

- **With the limit the switch mostly turned the demand hunt off.** Of 300 bots, a lower spot with a source of a want
  is in reach for all but 2; with a monster that gives at least half its drops for 71 (day)
  and 51 (night); also passing the pack reading for 34 and 24.
- **Far lower spots are not where an hour is dangerous.** Deaths an hour at the spot, solo stays of
  the new half, by the gap of the spot's highest monster under the bot, day / night: own level 13.3 /
  13.3 (7 h and 4 h only), 4-7 levels 5.8 / 5.3, 8-14 levels 2.0 / 2.1, 15 or more 1.24 / 0.85 (395
  and 253 h). The many deaths on far trips are the many hours spent there.
- **The model.** Buckets of one run predict another run's solo deaths an hour within -19 % to
  +39 %; the replay's stand-in stats last 1.5 times longer than the recorded bots'. The differences
  in predicted deaths above are inside that.

The verdict for a trial of the switch with the limit is on #1501.
