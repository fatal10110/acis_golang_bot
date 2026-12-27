# The demand spots near the bot's level (`demand-near-level`, #1501, #1365)

Notes of the `demand-spots` lane (part of #1501 and #1365). The switch is `Persona.DemandNearLevel` (cmd/bots
`-demand-near-level-share`, `switches=demand-near-level` in the meter line), off unless set and read by the new brain
only (PQ11): with it off every answer below is the one of `docs/demand-hunts.md` DH1, and `TestDemandNearLevelSources`
(off), `TestNearerWants` (off), `TestLowerFallbackIgnoresTheSwitch` and the off rows of
`TestSpecMarketDemandNearLevel` hold that.

## The rule

A solo bot (DemandCands is none for a bot in or leading a bot party, DH5) takes a lower spot for a want only where:

1. **The monster that drops the want gives it half its drops or more** (owner decision on #1365): `dropShare` of the
   bot's share level (its own level, solo) at the monster's level is at least 50 %, which is a monster at most 7 levels
   under it (gap 2: 64 %; 8 under: 46 %). The gate is in `Market.wantSources`, so `DemandCands` (the spot is a
   candidate) and `ClaimWantsAt` (the want is claimed) agree, and `DemandHolds` asks it again for the spot held. A
   monster under it is no source: a D scroll's monsters 15 or more levels under a level 63 bot give 10 %, so there is no
   spot for it and the bot plays its own.
   Where the band is: lower spots are those under `level - SpotPolicy.Above` (3), so the monster that drops the want is
   between `level - 7` and `level - 4` levels, and a spot of the bot's own level (a plain spot, `ClaimWantsAt(i, false)`)
   is never gated in practice.
2. **The spot fits by the reading of its neighbors** (`Spots.DemandFits`): `lowerFits` (every check of the fallback of
   #1425, unchanged) and the pack read as `charmodel.ReadAdded` with `Spot.NeighborPrivates`, the monsters of the spot as
   targets when none of its own is aggressive (`readOdds`, `fightMemo.read`, a map of its own: `packOdds` memoizes the
   mean by spot, and a pick that asks a spot both ways gets each its own). `ReadAdded` over `ReadSum`: by
   docs/unfamiliar-spot-deaths.md `ReadSum` refuses 98-99 % of the spots a bot passes on its own monsters, `ReadAdded`
   86-88 %; the pool of demand spots is small and the readings are for its choice (#1108, #1501). `lowerFits` itself, which
   the fallback and the lower trip use, does not read it.
3. **Nearer level first among want spots** (`Spots.claimOrderWants`, `nearerWants`): the order the spot value gave
   (`claimOrder`) is kept, then each run of consecutive demand spots in it is put nearest the bot's level first (the gap
   to the highest monster of the spot). A plain spot between two keeps its place, so no want spot passes a plain one that
   outranked it on the adena an hour. The runs are cut within each claim part (the spots in reach, then those beyond
   `MaxTravel`, claimed apart) and end where the undead tier changes (an undead hunter's undead spots stay first).

## The spot held

The same rule judges it, or the bot would take a spot and give it back, or keep one it would not take. `DemandHolds`
(the hook that keeps a lower spot past the outlevelled and fallback re-picks while a want claim holds it) asks
`heldNear`: a monster of the held spot that is still a source of a hunting claim's item, and the reading of
`DemandReadFits`. A level gained that takes the monster under half, or a reading that now refuses, ends the hold: the
re-pick moves the bot and its claims go back with the spot (`ReleaseWants`); with no other spot it keeps the one it holds,
as any lower spot it cannot leave.

## Left as it was

- A demand party's hunt claim (DH5, `ClaimWantsAt(i, false)` after `ClaimHuntSpot`) takes the wants of its hunt's monster
  whatever its level: `nearLevel` is a solo bot's. #1172 and #1177 are the owner's.
- The fallback of #1425 (`claimLower`, `lowerTrip`, `lowerFits`).
- The plain spots' order, and the want price and the hold (`DemandSettings`).

## Files

`market/demandhunt.go` (`nearLevel`, the gate in `wantSources`, `DemandCands`, `DemandHolds`, `heldNear`),
`spots/export_demand.go` (`DemandShareOK`, `DemandFits`, `DemandReadFits`), `spots/danger.go` (`readOdds`, `readFits`),
`spots/claim.go` (`wantSpots`, `nearerWants`, `claimOrderWants`), `spots/fightmemo.go` (`read`). Tests:
`spots/near_level_test.go`, `market/demand_test.go`, `botclient/spec_demand_near_test.go` with its fixtures in
`botclient/export_demand_near_test.go`.

## What the home run compares

Bots with `switches=demand-near-level` against those without (deaths, exp and adena an hour:
`scripts/brain-margin -switch demand-near-level`, `docs/brain-margin.md`), by grade: the picks of the want spots, the recipes found,
and the deaths at want spots (run 54a3822: 2,734 of 2,914 deaths 15 or more levels under the bot were at a spot taken
for a want). Expect fewer want spots, none of the D scrolls' for a bot of level 61 or more: the window of a monster for
a want is 4 levels wide.

## The replay under today's rules (2026-12-27)

`TestReplayThinSpots` (`spots/replay_test.go`) with the switch on and off, under the death price of
#1572 and #1573, over 150 bots of each half of two runs: the day run `00e21c3-recipe-run3` (4.6 h)
and the first 2.3 h of the night run `e99e52e-night4` (with the day run's wants). Neither run had
the switch on.

| new half's bots, day / night | off | on |
| --- | --- | --- |
| picks of a demand spot, of 150 | 143 / 149 | 2 / 4 |
| predicted deaths a bot-hour | 1.36 / 0.77 | 1.17 / 0.88 |
| predicted exp a bot-hour, net of deaths | 1.5 M / 1.4 M | 1.7 M / 1.6 M |
| measured deaths an hour of the runs' stays at the spots picked | 1.19 / 1.37 | 1.20 / 2.02 |

- **The switch mostly turns the demand hunt off.** Of 300 bots, a lower spot with a source of a want
  is in reach for all but 2; with a monster that gives at least half its drops (#1365) for 71 (day)
  and 51 (night); also passing the pack reading for 34 and 24. The window is narrow: a spot 4 or
  more levels under the bot, a monster at most 7.
- **Far lower spots are not where an hour is dangerous.** Deaths an hour at the spot, solo stays of
  the new half, by the gap of the spot's highest monster under the bot, day / night: own level 13.3 /
  13.3 (7 h and 4 h only), 4-7 levels 5.8 / 5.3, 8-14 levels 2.0 / 2.1, 15 or more 1.24 / 0.85 (395
  and 253 h). The many deaths on far trips are the many hours spent there.
- **The model.** Buckets of one run predict another run's solo deaths an hour within -19 % to
  +39 %; the replay's stand-in stats last 1.5 times longer than the recorded bots'. The differences
  in predicted deaths above are inside that.

The verdict for a trial is on #1501.
