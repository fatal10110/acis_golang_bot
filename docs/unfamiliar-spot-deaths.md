# Who kills bots at spots they have hardly used

The measurement of FE3a step 1 ([`composition.md`](composition.md) section 2, FE3; #1109, for
#980). #980's home-run check found the extra deaths at spots with under an hour of earlier use.
This asks who killed the bots there, and whether the monsters of neighboring makers did (then
#1110 is the fix) or something else did (then FE3a stops).

## Conclusion

**Neighbors, for the deaths at the spot: FE3a goes on to #1110. It will not remove the deaths on
the way there, and they are half.** This is a judgment on a mixed result, not a clear majority.

- **At the spot** (501 of the 1,002 deaths at under-used spots): in 424 of them (85 %) a maker
  next to the spot spawns the killer's kind within its aggro range of where the bot died. In 145
  nothing else reaches that place, and only in 71 (14 %) could the killer have been nothing but
  the spot's own. At used spots the same figures are 56 % and 40 %. The model judges a spot by its
  own monsters only, so this is the blind spot #980 guessed at.
- **By kind alone**, neighbors are 318 of 1,002 (32 %): the largest group after the spot's own
  kinds (465, 46 %), and short of a majority.
- **On the way** (the other 501): 303 (60 %) were in reach only of makers that do not neighbor the
  spot. #1110 does not count them. Only 36 of the 1,002 (4 %) died where no spawn of the killer's
  kind reaches, so only those are visibly a chase or a train led from elsewhere.
- **One place is more than half of it.** The `gludio05_1923` makers, the Ant Nest, have 542 of
  the 1,002 deaths in 7 of the 46 farming hours at under-used spots. #1110's effect should be read
  there and elsewhere separately.

The test set before counting was that neighbor makers account for most of the excess deaths by the
killer's kind. They account for a third. That count gives the spot every kind that both it and a
neighbor spawn, and 449 of the 465 "own" deaths are of such a kind, so the conclusion rests on the
place of death instead. That change was made after seeing the numbers.

## The runs and the records

| Build | Log (`logs/` of the home run) | Window (+02:00) | Deaths |
| --- | --- | --- | ---: |
| `e6064ab` | `ui-20261202-080844.log` | 12-01 21:58:52, 8,400 s | 2,442 |
| `a8f3bff` | `ui-20261202-201108.log` | 12-02 08:08:44, 8,400 s | 2,782 |
| `2f59cfe` | `ui-20261203-091452.log` | 12-02 20:11:08, 8,400 s | 3,223 |

The windows are #980's "first 2 h 20 min of each run", and the death counts are its counts. A
death is a `bot: died` record with `entered_dead=false`. Spot use is from `outcomes.jsonl`. Makers,
territories, minions and aggro ranges are the datapack XML the home run loads (files older than the
runs), read with `internal/datapack`.

- **Under-used spot:** its stays add up to less than 60 minutes over the whole of the `e6064ab`
  and `a8f3bff` runs, never used included. Every other spot is **used**. The death record's `spot`
  also names the spot the bot is walking to, so deaths without one are left out: 2,674 of the
  3,223 have it.
- **Killer:** the record's `npc`, the bot's best guess (its hardest hitting attacker). It is not
  the server's killer.
- **At the spot:** the bot died inside a territory of the spot's maker, or within 1,500 (the
  leash) of the spot's centre. Otherwise **on the way**.
- **Neighbor maker:** another maker that spawns the killer's template, with a territory within the
  template's aggro range of the spot maker's (3D: the gap on the plane and between the Z ranges).
  All 1,002 killers at under-used spots have an aggro range of 1,000.
- **Farming hour:** an hour of stay minutes, which count only once the bot arrived. Deaths on the
  way have no hours of their own, and a bot that dies on the way never adds any, so the rates of
  under-used spots are high partly for that reason.

## Killers by kind

`2f59cfe`. Each cell is deaths at the spot / on the way; the rate is all of them per farming hour
(46.2 h at under-used spots, 816.1 h at used ones).

| Killer | Under-used | per h | Used | per h |
| --- | ---: | ---: | ---: | ---: |
| A kind of the spot's own | 332 / 133 | 10.06 | 648 / 207 | 1.05 |
| Aggressive, of a neighbor maker | 140 / 178 | 6.88 | 316 / 183 | 0.61 |
| Aggressive, of no neighbor maker | 4 / 180 | 3.98 | 41 / 218 | 0.32 |
| A minion of the spot maker (#1234) | 25 / 10 | 0.76 | 43 / 15 | 0.07 |
| Passive, not of the spot | 0 / 0 | 0 | 0 / 1 | 0 |
| All | 501 / 501 | 21.68 | 1,048 / 624 | 2.05 |

No death at either was to a player or to an unknown killer. The mix is close to the same at both:
under-used spots lose about ten times as often to every kind.

## Killers by the place of death

Which makers that spawn the killer's template reach where the bot died (a territory within aggro
range of that point).

| In reach of the place of death | Under-used, at | Used, at | Under-used, way | Used, way |
| --- | ---: | ---: | ---: | ---: |
| The spot's maker only | 71 | 415 | 2 | 15 |
| The spot's maker and a neighbor | 279 | 276 | 15 | 51 |
| A neighbor, not the spot's maker | 145 | 306 | 151 | 141 |
| Only a maker that does not neighbor the spot | 0 | 0 | 303 | 300 |
| None | 6 | 51 | 30 | 116 |
| Passive killer | 0 | 0 | 0 | 1 |
| All | 501 | 1,048 | 501 | 624 |

The records do not say which maker a killer came from, so the second row cannot be settled: its
deaths are a neighbor's or the spot's own.

## The templates

The killers of the 1,002 deaths at under-used spots (`2f59cfe`; 128 templates, 252 spots). The
columns are at the spot / on the way.

| Template | Level | Aggro | Deaths | Spot's own | Neighbor | No neighbor | Minion |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 20088 Ant Warrior Captain | 36 | 1000 | 202 | 115 / 49 | 10 / 20 | 0 / 8 | 0 / 0 |
| 20087 Ant Soldier | 35 | 1000 | 100 | 42 / 22 | 3 / 24 | 0 / 9 | 0 / 0 |
| 20079 Ant | 30 | 1000 | 34 | 18 / 4 | 0 / 2 | 0 / 10 | 0 / 0 |
| 20081 Ant Overseer | 32 | 1000 | 34 | 13 / 1 | 1 / 5 | 0 / 14 | 0 / 0 |
| 20745 Gigantiops | 35 | 1000 | 32 | 0 / 2 | 2 / 19 | 0 / 9 | 0 / 0 |
| 20746 Young Gigantiops | 31 | 1000 | 29 | 0 / 0 | 4 / 18 | 0 / 4 | 2 / 1 |
| 20765 Warrior of the Plains | 38 | 1000 | 29 | 0 / 0 | 5 / 6 | 0 / 1 | 13 / 4 |
| 20763 Lord of the Plains | 40 | 1000 | 26 | 11 / 7 | 3 / 4 | 0 / 1 | 0 / 0 |
| 20549 Ol Mahum Lord | 34 | 1000 | 21 | 2 / 1 | 12 / 2 | 0 / 4 | 0 / 0 |
| 20080 Ant Captain | 31 | 1000 | 20 | 6 / 2 | 1 / 3 | 0 / 8 | 0 / 0 |
| 20495 Turek Orc Warlord | 30 | 1000 | 20 | 3 / 5 | 12 / 0 | 0 / 0 | 0 / 0 |
| 20089 Noble Ant | 37 | 1000 | 16 | 11 / 3 | 1 / 1 | 0 / 0 | 0 / 0 |
| 21273 Cave Noble Ant | 39 | 1000 | 16 | 0 / 0 | 0 / 0 | 3 / 13 | 0 / 0 |
| 20767 Timak Orc Troop Leader | 45 | 1000 | 15 | 0 / 0 | 2 / 6 | 0 / 7 | 0 / 0 |
| 20546 Turek Orc Elder | 34 | 1000 | 14 | 1 / 0 | 10 / 3 | 0 / 0 | 0 / 0 |
| 20608 Patin Archer | 29 | 1000 | 14 | 1 / 0 | 2 / 0 | 0 / 11 | 0 / 0 |
| 20615 Ritmal Swordsman | 29 | 1000 | 14 | 6 / 0 | 0 / 5 | 0 / 3 | 0 / 0 |
| 20747 Roxide | 32 | 1000 | 14 | 13 / 0 | 1 / 0 | 0 / 0 | 0 / 0 |
| 20086 Ant Guard | 35 | 1000 | 12 | 1 / 1 | 5 / 4 | 0 / 1 | 0 / 0 |
| 20211 Ol Mahum Captain | 30 | 1000 | 12 | 0 / 0 | 6 / 5 | 0 / 1 | 0 / 0 |
| 20193 Tyrant Kingpin | 36 | 1000 | 11 | 0 / 0 | 1 / 7 | 0 / 3 | 0 / 0 |
| 20090 Noble Ant Leader | 38 | 1000 | 10 | 1 / 2 | 0 / 5 | 0 / 2 | 0 / 0 |
| 20580 Leto Lizardman Warrior | 38 | 1000 | 10 | 5 / 0 | 3 / 1 | 0 / 1 | 0 / 0 |
| 20612 Salamander Rowin | 33 | 1000 | 10 | 0 / 0 | 3 / 4 | 0 / 3 | 0 / 0 |
| 104 others, under 10 deaths each | | | 287 | 83 / 34 | 53 / 34 | 1 / 67 | 10 / 5 |

## The earlier runs

`e6064ab` has no earlier run to say which of its spots were under-used. For `a8f3bff`, against
`e6064ab` alone (86.2 h under-used, 824.5 h used):

| Killer | Under-used (909) | Used (1,405) |
| --- | ---: | ---: |
| A kind of the spot's own | 509 | 789 |
| Aggressive, of a neighbor maker | 226 | 345 |
| Aggressive, of no neighbor maker | 157 | 226 |
| A minion of the spot maker | 17 | 45 |

**The number FE3a is accepted on** (#1108: deaths with a spot, to an aggressive monster not of the
spot, per farming hour), for the three runs:

| Build | Deaths | Off the spot, aggressive (#980) | With a spot | per farming h | of a neighbor | of no neighbor | minions |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `e6064ab` | 2,442 | 1,436 | 957 | 1.42 | 423 | 488 | 46 |
| `a8f3bff` | 2,782 | 1,482 | 1,016 | 1.12 | 571 | 383 | 62 |
| `2f59cfe` | 3,223 | 1,885 | 1,353 | 1.57 | 817 | 443 | 93 |

Of the 337 more such deaths in `2f59cfe` than in `a8f3bff`, neighbors are 246 (73 %). The records
with no spot (479, 466 and 532 of the #980 column) are bots that were not farming; nothing here
changes them.

## How firm it is

- **#980's own rates were not reproduced.** It gives 6 % of the time at under-used spots and 2.43
  deaths an hour there against 1.14. The stay records of the same window give 5.4 % and, for solo
  stays of 5 minutes or more, 1.97 against 0.81 (all stays: 5.46 against 1.09). Its matching and
  weighting are not recorded.
- **The killer guess:** with the record's `last_attacker_npc` in place of `npc` (they differ in
  439 of the 1,002), the four groups are 446, 316, 188 and 52.
- **"At the spot":** with 500 in place of the leash, 410 deaths count as at the spot and a neighbor
  reaches the place in 334 of them (81 %).
- **"Neighbor":** with three times the aggro range, neighbors are 405 of the 1,002 and no neighbor
  97.
- **Without the Ant Nest:** by kind, neighbors are 174 of 460 (38 %), the spot's own kinds 167
  (36 %). At the spot a neighbor reaches the place in 181 of 258 (70 %), at used spots in 53 %.
- **The whole `2f59cfe` run** (3 h 30 min, 4,581 deaths) gives the same shares: 46 %, 32 %, 19 %
  and 3 % at under-used spots.

## For #1110

- Count a neighbor's monsters even when the spot spawns the same template: that is most of what
  this measurement found.
- Of the 318 neighbor deaths by kind at under-used spots, 36 are of kinds that only makers
  `Datapack.Spots` leaves out spawn next to the spot.
- The spot's own minions are #1234's, not #1110's: `Spot.Minions` holds them and the fight adds
  their damage to their master's (`charmodel.FightInput.Minions`), apart from the neighbors. A death
  to one of them is still `npc_of_spot` false, as in the three runs above, so that the number FE3a
  is accepted on counts the same deaths in the run after as in `2f59cfe`. Its minions column is
  where #1234 shows, per farming hour, as the other columns are: 0.11 an hour in `2f59cfe` (93 of
  its 1,353 deaths, which are 1.57 an hour), 0.07 and 0.76 an hour at used and under-used spots.
- 6,267 of the 6,373 spots with aggressive monsters have an aggressive neighbor maker: size the
  weight before refusing spots, as #1110 already asks.

### What shipped (#1315)

Nothing in the code: the case #1234 left open does not occur in the shipped pack. Sized on the
shipped datapack (`TestShippedMinionPassiveSizing`, `BOT_DATAPACK_XML` set; from the datapack, not
from the death logs):

- No passive monster master has a monster minion: of the 205 templates with privates, six are
  passive, one Folk and five raid bosses. Over every maker, spot or not, 0 spawn rows of a passive
  master carry an aggressive minion; the 3,140 aggressive minion rows are all of the 1,121 spawn
  rows of aggressive masters. So 0 of the 6,380 spots change, and neighbor makers have no such
  blind spot either.
- So every minion a shipped spot spawns is already in `Spot.Minions` and in the pack size, and the
  93 minion deaths of `2f59cfe` are of aggressive masters' minions.
- The test fails when a datapack has one, as the cue to count such a minion as a threat of its own.

### What shipped (#1110)

`Spot.Neighbors` and `charmodel.FightInput.Neighbors`, as `docs/composition.md` (FE3a) describes
them. Sized on the shipped datapack (`TestShippedNeighborsSizing`, `TestNeighborSizingShipped`,
`BOT_DATAPACK_XML` set):

- 6,380 spots, 6,373 with aggressive monsters of their own; 6,093 have a neighbor (36,203 kinds,
  six a spot). The neighbors a bot has about it: median 4.3, 90th percentile 24, largest 118.
- The pass takes about 0.3 s on top of a load of 2.7 s, and keeps 14 MB, in the one spot list the
  process builds.
- Each class row of `docs/mp-budget.md` at the first and last level of its band, in the budget's
  reference gear, by its own margin: of the spots that fit its level, how many it passes on the spot's
  own monsters (pairs of row and spot, summed over the band's rows), and how many of those it
  stops passing with the neighbors among the threats. Run bare, and with a stock of potions that
  restores twice its HP at a tenth of its HP a second (an assumption: the neighbors count in the
  fights the potions are shared over, so a stock is where they bite). With each neighbor instead one
  more attacker beside the threat, as the minions are, which is not shipped:

| Band | Rows | Passing on own monsters | With neighbors as threats | As one more attacker each |
| --- | ---: | ---: | ---: | ---: |
| 1-19, no potion | 36 | 1,544 | 1,511 (2.1 % lost) | 407 (73.6 % lost) |
| 20-39, no potion | 43 | 3,931 | 3,871 (1.5 % lost) | 2,163 (45.0 % lost) |
| 40-75, no potion | 60 | 3,587 | 3,550 (1.0 % lost) | 469 (86.9 % lost) |
| 1-19, potions | 36 | 2,184 | 1,947 (10.9 % lost) | 615 (71.8 % lost) |
| 20-39, potions | 43 | 5,627 | 4,541 (19.3 % lost) | 2,490 (55.7 % lost) |
| 40-75, potions | 60 | 5,292 | 4,383 (17.2 % lost) | 790 (85.1 % lost) |

  Bare, no row is left with none. With potions 2, 3 and 8 rows of the three bands pass none of
  the spots they passed: the ones whose passing spots were few and in the Ant Nest. The Ant Nest
  (`gludio05_1923*`, 283 spots, 36.8 neighbors a spot on average) is where the neighbors bite:
  of the row-and-spot pairs it passes, bare it loses 0 of 18 and 6 of 1,259 (bands 20-39 and
  40-75; none in 1-19), with potions 786 of 813 and 535 of 1,874. The per-row lines are in the
  test's log.
- The shipped weighing keeps the model's calibration, a pack of the spot's own monsters weighed as
  their mean, in one unit with the neighbors: the spot's own counts are territory totals and a
  neighbor's is local (the monsters a bot has about it), so the own ones are scaled by
  `Spot.OwnShare` (the disc of aggro plus clan range over the area, as `spotPack` spreads them;
  `FightInput.OwnShare`), minions too, so it refuses a spot only where the neighbors are stronger than its own monsters, or
  where the pack they make shares the potions too thin (the fights the potions are shared over
  count the neighbors); same-kind neighbors act only through the latter. The other reading
  refuses most spots of every band, so it is not the one to ship before the home run shows whether
  this one moves the number. The level 6 squire of `TestPackFitShipped` stops fitting
  `gludio32_1725_30m1`, whose neighbors stand at levels 8 to 10.

### The neighbors' privates and the pack readings (#1108, #1501)

The mean above gives an equal neighbor no weight, and `newNeighborMakers` read spawn rows only: a
Timak Orc Troop Leader (20767, `spawnlist/22_20.xml`, three of it, its template has no
`<privates>`, the spawn carries 20768, 20769 and 20770) counted as a neighbor and its three privates
did not. Shipped as data and an opt-in, used by no brain (`TestSpotNeighborPrivates`,
`TestPackFightReadings`, `TestPackFightNoOwnThreat`, `TestSpotPackPrivatesUnset` in both brains):

- `Spot.NeighborPrivates`: the privates of the neighbors' masters, a kind's `Count` the sum of its
  masters' local counts (after the maker's `MaximumNPCs` scale: one private per `<private>` row per
  master, the spawn's rows replacing the template's, as `Spot.Minions`). 1,694 of the 6,380 spots
  have some (48 a Troop Leader about); a bot has 2.2 of them about it at the median, 8.3 at the 90th
  percentile, 28.6 at most. They are in no existing number: not in `Neighbors`, `NeighborCount`,
  `spotPack` or the mean; `TestSpotPackPrivatesUnset` holds the fight input, the fight, the fit and
  the pack size of both brains to those of the spot without them, bit for bit.
- `charmodel.FightInput.Reading`: the zero value `ReadMean` is the shipped mean, which ignores
  `NeighborPrivates`. `ReadAdded` is the spot's own pack as the mean reads it, plus every neighbor
  and private weighed by its count (an equal neighbor adds damage; a spot with neither reads as the
  mean). `ReadSum` is the literal sum of the expected attackers: the own monsters by
  `OwnShare` too (at least one, the bot being at one), so a spot of four own monsters is four
  attackers. Both judge a spot with no aggressive monster of its own, where the mean says not ok, which
  `packFits` reads as fitting: a passive monster hits back once the bot attacks it, so the own pack
  is one of the monsters the bot kills (the caller passes `Spot.Monsters` as `Targets`) at their
  mean hit rate, with the neighbors and their privates on top; not ok with no target. The potions' `Fights` is the caller's: the sizing adds the privates to
  `spotPack`.

Sized on the shipped datapack (`TestPackThreatsSizingShipped`, `BOT_DATAPACK_XML` set; the same
rows, levels, gear and potion stock as the #1110 table). Passing spots lost against own monsters
only, with the neighbors and their privates weighed by 1 and by a share of it (`added/0.5` and so
on, an experiment, not shipped):

| Band | Rows | Passing on own | Mean (shipped) | `ReadAdded` | `ReadSum` | `added/0.5` | `added/0.25` | `added/0.1` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1-19, no potion | 36 | 1,544 | 2.1 % | 73.4 % | 85.0 % | 62.1 % | 45.9 % | 26.3 % |
| 20-39, no potion | 43 | 3,931 | 1.5 % | 45.2 % | 83.0 % | 32.3 % | 23.5 % | 13.3 % |
| 40-75, no potion | 60 | 3,587 | 1.0 % | 87.8 % | 99.1 % | 78.0 % | 67.0 % | 54.8 % |
| 1-19, potions | 36 | 2,184 | 10.9 % | 72.3 % | 87.2 % | 58.8 % | 43.0 % | 26.4 % |
| 20-39, potions | 43 | 5,627 | 19.3 % | 55.7 % | 77.3 % | 47.9 % | 39.4 % | 30.6 % |
| 40-75, potions | 60 | 5,292 | 17.2 % | 86.5 % | 98.1 % | 78.3 % | 69.4 % | 59.4 % |

At level 40 to 75 neither reading is a rule for every spot: `ReadAdded` refuses 86 to 88 % of the
spots the bot passes on its own monsters, `ReadSum` 98 to 99 %, and no weight that keeps a neighbor
a fair share of an attacker brings it near the mean's 1 to 17 %; the home run's 300 idle bots
(#1425) would come back. So neither is the fit of a spot of the bot's level. The new brain reads
`ReadAdded` for a lower spot only: the demand claim near the bot's level (#1501), and since #1659
every solo demand claim, with `claimLower` ranking by it ("The golem mines", below).

Against the deaths of run 54a3822 (`TestPackThreatsDeathReplay`, `BOT_DATAPACK_XML` and
`BOT_DEATHS_LOG`, the run's `ui.log.final`, 12-23 19:10 to 12-24 19:14). It reads the `bot: died`
lines that have a `spot`; the fields it uses are `char_level`, `class`, `spot`, `z`, and of the
hardest hitter `npc`, `npc_level`, `npc_of_spot` and `npc_aggro`. `npc_of_spot` is true only for a
monster of the spot's own maker, so a minion of that maker reads false (the label's known limit).
Each death is a row of the class budget at its level, with the budget's reference gear (its
expertise grade's) and with D-grade gear, which 938 of the run's 1,000 bots wore (#1501); the first
is the budget's default, the second what the bots had. Three sets:

- every death with `npc_of_spot` false and `npc_aggro` true: 5,891 of the run's 17,695;
- #1501's cut, `npc_of_spot` false and the `npc` 15 or more levels below the bot: 3,060, of which
  1,092 are minions of the spot's own maker (3,059 with `npc_aggro`);
- 355 deaths with `npc_of_spot` true at the five spots that have no aggressive monster of their own
  (below).

The deaths the shipped mean already refuses for that row are left out (the second column), and the
rest are judged without a potion and with a stock of two bottles of HP (an assumption). "Refused" is
the share of the deaths whose spot the reading refuses; "evenly" is the share it would refuse if the
deaths lay evenly over the spots the row fits and the mean passes, taken over the deaths of rows that
have such a spot (a row with none adds a share of 0, which pulls the baseline to nothing and is left
out of it).

| Deaths | Gear | Mean refuses | Replayed | Refused, `ReadAdded` / `ReadSum`, no potion | Potions | Evenly, no potion | Potions |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| all 5,891 | reference | 441 | 5,450 | 43.3 / 54.0 % | 30.5 / 40.7 % | 90.2 / 97.7 % | 77.6 / 87.4 % |
| all 5,891 | D | 2,699 | 3,192 | 68.9 / 79.4 % | 59.4 / 68.3 % | 99.0 / 100 % | 81.2 / 82.2 % |
| 15+ levels below, 3,060 | reference | 5 | 3,055 | 20.8 / 29.3 % | 16.7 / 24.2 % | 88.9 / 97.7 % | 75.5 / 86.2 % |
| 15+ levels below, 3,060 | D | 720 | 2,340 | 62.2 / 73.5 % | 52.0 / 63.0 % | 98.7 / 100 % | 77.4 / 78.3 % |

The "Refused" columns are over all the replayed deaths; "evenly" is over the deaths of rows with a
spot to pick from (4,751 and 5,232 of the first row; in D gear without a potion only 1,049 and 445,
the mean passes almost nothing there). On those same deaths the readings refuse (no potion, potions):
reference gear, all deaths 43.6 / 54.1 % and 29.8 / 40.2 % (`ReadAdded` / `ReadSum`), 15+ below 15.9 /
23.7 % and 14.6 / 22.2 %; D gear, all deaths 84.0 / 88.9 % and 57.1 / 65.7 %, 15+ below 64.7 / 75.1 %
and 40.8 / 53.6 %. What this measures: the deaths' spots are refused less often than the spots in the pool a bot
could pick (for example 15+ below, D gear, with potions: 40.8 / 53.6 % against 77.4 / 78.3 %), in
every row; in D gear the sums refuse most of the deaths' spots in absolute terms (52 to 73 % of the
15+ set), and 77 to 78 % of the spots a D-grade bot with potions could pick (the idle bots of #1425).
The limit: "evenly" weighs every spot the same, but the bots did not farm the spots evenly, and a spot
farmed for more hours has more deaths at any risk; only deaths per farming hour at the refused and at
the passed spots would show whether a reading prevents deaths, so the effect is left open until a
home run. The "all 5,891" rows include the 570 other-floor deaths below (468 of the 2,358 refusals in
reference gear, no potion), which no refusal by the fight model explains; the 15+ rows have none of
them.

By killer (`npc`), the 5,450 replayed deaths in reference gear: minions of the spot's own maker
1,474 (the label's limit), neighbors 1,256, privates of neighbors 521, a monster of the spot's own
that is neither 0, another killer at a spot with neighbors 1,546, another at a spot with none 83, and
570 at the five spots with no aggressive monster of their own, below. Of the 3,060 deaths of the 15+
set (reference gear): 1,092 minions of the spot's own maker, 858 neighbors, 486 privates of
neighbors, 589 other with neighbors, 30 with none; with no potion `ReadAdded` refuses the spot of
233, 292, 13, 98 and 0 of them, `ReadSum` 389, 334, 24, 143 and 5. The privates the data was added
for killed 486 of the 3,055 replayed 15+ deaths in reference gear and 468 of the 2,340 in D gear; with
no potion `ReadAdded` refuses the spot of 13 of the 486 (`ReadSum` 24) and of 197 of the 468
(`ReadSum` 279). Over all the replayed deaths they killed 521 (reference gear; `ReadAdded` refuses
44, `ReadSum` 58) and 471 (D gear; 200 and 282). A Troop Leader's escort is a killer: in the run's
5,899 deaths with a spot and `npc_of_spot` false, `npc` is 20768 in 386, 20769 in 494 and 20770 in
335 (1,215), and 20767, the leader, in 456; some of them are grouped as the spot's own maker's
minions or as "other" above, the group depending on the spot held.

The five spots `rune07_azit2115_21` to `_25` (and two of `frintessa_evilate`) have no aggressive
monster of their own and no neighbor, so the mean says not ok for them and a fit reads that as
fitting. 925 deaths of the run are at the five azit spots, of two kinds. 355 have `npc_of_spot` true:
the bots died on the spots' own floor (z about -1,360, inside the spots' Z range) to the passive
monsters 16019, 16021 and 16023 they were attacking, which hit back. With the own pack taken from the
targets, `ReadAdded` and `ReadSum` refuse the spot of 275 of them in reference gear with no potion
(77.5 %), 145 with potions, and of all 355 in D gear with no potion, 319 with potions (a model that
ignores this fight cannot see a death that is the bot's own fight). 570 have `npc_of_spot` false, a
median z of -2,456 (the Raiders of Pastureland of the makers around `rune06_2115_18m1`, a floor
below). They are neither a layer mix-up at the spot nor a wrong Z range (#1539): none lies within
1,500 of its spot's territory, and the spots' own floor (z -1,411 to -1,161) is reached by the
planned route itself. The walker's route from Rune town (`Hierarchy.Route` on the owner's nav
cache, from both gatekeeper points, to each of the five spots; the planner returns one route, not
proof that no other exists) goes down the dungeon to z -3,488, climbs the Raiders' floor (z -2,904
at (50.7k, -81.4k), -2,728 at (51.4k, -86.0k), -2,408 at (53.3k, -88.3k)) and takes the ramp up to
z -1,408 at (54.5k, -92.4k), the spots' floor (z -1,360) from (55.3k, -93.1k). A second approach,
from Schuttgart town (`rune07_azit2115_25` from the Bilia point, 93 legs), comes in from the
north-east ((59.0k, -79.3k), (57.5k, -83.1k), (55.6k, -85.5k)) and joins the same ramp. Of the 570
deaths 226 lie within 1,000 of the Rune routes in 3D (369 within 1,500, 457 within 2,500; median
1,194); with the Schuttgart route in the set it is 341, 403, 495 and 780 (115 of the 341 are
near the Schuttgart route only). The Rune legs pass the territories of 16 aggressive
`rune06_2115_*` makers (`_05m1`, `_06m1`, `_18m1`, `_19m1`, `_20m1`, `_22m1`, `_24m1`, `_25m1`,
`_32m1` to `_36m1`, `_40m1` to `_42m1`; `AggroLevel` 63 to 68, range 1,000); the Schuttgart route
passes `_18m1`, `_19m1`, `_20m1` and `_22m1` too. `routeSafe` refuses a route past a spot whose
`AggroLevel` is above level + `AggroAboveOf` (`AggroAbove` is 0, `internal/botclient/spots.go`):
nine of the makers have `AggroLevel` 68, so it refuses these routes at level 67 and passes them
from level 68 up (checked with `routeSafe` over the logged routes and the owner's datapack). A bot
of level 68 to 76 is not outleveled by them, so the same-level packs (`outnumbered` 153 of the
deaths, `critical` 194, `attacked` 170) are no risk to it. 199 of the 570 deaths are logged at
level 67, the largest level group, while none of the 77 azit far walks has `safe_level` 67
(68 to 72): for those the check would refuse the route but is never asked (a bot may have been 68
at the claim and lost the level by dying), so part of the deaths is a coverage gap of the present
check, not a missing risk reading. The neighbors' reading, which counts a Z gap, does not see the
makers from the azit spots either, and the repeated-death breaker bars a spot that spawns the
killer, which no azit spot does. Of the 570 deaths 39 follow a logged `spot: far walk` of the same
account within 20 minutes (84 far walks in the run, 77 to the azit spots): a route check in
`claimFar` alone covers a fraction, and how the others claimed the spots is not logged (the claims
within `Wander` (40,000; `claimFar` takes only spots past `max(MaxTravel, Wander)`,
`internal/brain/spots/far.go`) and the party and follow trips plan no route check). The readings
are for the demand spots' choice (#1501), where one spot is judged on what the bot would keep
there, not for every spot, and what that choice uses is its lane's.

## The fleet's memory of deadly spots (#1564, part 1)

Why the repeated-death breaker (#773) did not bar the five azit spots: it is per bot. It bars a spot
that spawns the monster that killed the bot, after `DeathRun` deaths in `DeathWindow`, and only for
that bot, so each of 297 bots had to die at the spots (or on the way, where the killers are another
maker's) before it learned what the first ones had. Why the model passes them is the paragraph above
(no aggressive monster of their own, no neighbor: the mean says not ok, and a fit reads that as
fitting); none of the 492 azit stays of run 54a3822 carries a model estimate, the 188 stays at
`oren22_2219_p15m1` all do.

`SpotRegistry` (the process's one, `internal/botclient/surface_spotdeaths.go`) now keeps, per spot,
the latest 64 events of the bots of the process within a six-hour window: a monster's death of a bot
that held the spot's claim or farmed beside it (the way there included; a player's kill, a GM's and
a fall are no evidence; a party's deaths within 30 s are one event), and the end of a stay with its
kills. Both brains write it, where they already report a death (`deathLog`, `Death.Died`) and a stay
(`stayEnd`, `Outcome.End`); only the new brain reads it (PQ11): `Spots.deathBars` is the breaker's bar
or the fleet's, so every claim the breaker bars honours it (a spot of the bot's level, a fallback, the
far walk, a starter spot, the demand hunt and the drive, which say so once a spot in the log).

A spot is barred to a bot when, among the events of bots within five levels of it (a spot good for
level 76 may be deadly at 67, and the deaths of 67s say nothing of the 76s), there are at least 10
deaths of at least 3 bots, at least 10 stays, and at most 0.15 kills a death. The thresholds are the
replay of the outcome log and of the `bot: died` lines (every monster death with a spot held, the way
there included, which is what the record takes) of run 54a3822 (2026-12-23T17:10Z to 12-24T17:14Z,
27,953 stays, 10,636 deaths) and run a0f1252 (2026-12-21T21:19Z to 12-22T21:15Z, 15,309 stays, 5,401
deaths): the rule bars the five azit spots and no other spot in either run (the stays it forgoes:
427, 2.6 M exp, no adena, 23 kills, 300 deaths in 54a3822; 65, 1.4 M exp, no adena, 8 kills, 59 deaths
in a0f1252). The deaths on the way reach the record before the stays that show the kills: with 3 stays
in place of 10, nine more spots are barred in 54a3822 (56 stays, 26 M exp, 3.3 M adena, 146 kills), one
of them, `schuttgart14_2214_03m1`, 3 stays worth 24 M exp and 94 kills; with kills up to 0.2 a death
two more (3 stays, 3 kills). A death count alone bars good spots (152 deaths at `oren22_2219_p15m1` over
1161 kills); a kill ratio separates them (azit at most 0.14 a death, the spots that earn 4 and more).

What the bar does over time: it holds while the evidence is in the window, and lapses when the deaths
age out of it: deaths that came close together age out together, so a bar built in an hour is gone six
hours after it. In between, with half a bar's deaths left (5, by 2 bots, and the stays), the spot is
tried again by few, one claim at a time (two bots picking at once can both pass the check); the bar is
back when the deaths of the probe bring the tally to a bar's again (five more deaths from five, one
from nine). Nothing else remembers that the spot was barred. The bar never takes a claim from the bot
that holds it. It never leaves a bot with no spot where it has one today: a pick that the bar refused
a spot in and that ended with the bot farming nothing and on no trip runs again with the bar off, and
says so once a spot (`spots: fleet bar yields`); with a spot to have besides, the bar is the line it is
(`spots: fleet bar`, once a spot). The earning mode's orders drop the fleet's spots whether or not the
bot's own breaker is broken. A process with no outcome log and no spot table reports no stay,
so the record has no kills to weigh the deaths by and bars nothing. The route risk is the next
section's.

## The route risk of the walk to a spot (#1564, points 1 to 3; new brain only)

**What was missing.** The far walk's route check (`routeSafe`, #915) refused a route only past a spot
whose aggressive monsters outlevel the bot (`AggroLevel` above level plus `AggroAbove`, 0 by default),
and only the far walk asked it (`claimFar`); a claim within `Wander` (40,000 units) planned no route
and read nothing. The 16 makers `rune06_2115_*` on the way to the azit spots are of the bot's own level
(63 to 68, aggro range 1,000), so they were no risk to it by that rule, and the 570 deaths on the way
came to bots that no `spot: far walk` line had checked. They are not 32-monster packs: each keeps one to
three aggressive monsters (`spotPack` 1.5 to 8.3); what kills on that floor is many small makers of the
bot's own level in a row, and no single one of them is a pack.

**The question, once a claim.** Every claim asks the same question of the spot it takes, whatever path
took it (`internal/brain/spots/route.go`): a spot of the bot's level, a fallback under it, a starter or
earning spot, the far walk, a spot farmed beside, a demand hunt (`TakeHunt`), a go order (`GoTo`). It
asks before the claim is committed, plans the walker's route there (`Hierarchy.Route`, the doors as they
stand) once, keeps the verdict per spot (valid for the same level and while the bot stands within 2,000
units of where it was planned, `farKnown`; the far walk's own plan is the same verdict, so a claim never
plans twice), and writes one line, `spots: route`: the spot, the straight line, the path kind (`pick`,
`demand`, `lower`, `starter`, `earn`, `own`, `far`, `beside`, `hunt`, `go`), how many aggressive spots the
route passes, the packs among them (`near`, `pack`), the spot that makes it risky, `crowded` (below) and the
answer (`kept`, `refused`, `yielded`, `noted`, `kept: out of refusals`, `refused: crowd first`, and since
"Past the budget" below `refused: passes more` and `kept: passes fewer`). The line replaces the far walk's
`spot: far walk`. The spot a bot holds is not asked again.

The walk that follows a claim kept takes the route the question searched: the walker keeps the last
`Hierarchy.Route` answer, route or error, and gives it back while the ends and their floors, the door
table's change count, the step length, the collision height and the segment cap are the same
(`walk.Walker.HierRoute`, #1613). A planner with avoided columns or an area (a karma or siege walk) keeps
nothing, and an ask under a moving walk's segment cap (the last walk a fight's or a follow's) is not the
spot walk's search, which runs again. On the run of build e99e52e a search from a bot shut in by closed
doors took about 90 to 140 ms and one from a town about 70 ms.

**The reading.** A pass is an aggressive spot within its aggro range of a leg of the route, in 3D:
the leg's Z range against the territory's `MinZ..MaxZ` (the gap shrinks the horizontal range to
sqrt(range^2 - gap^2), as the neighbor reading of `datapack` does), so a floor above or below the walk is
no reach. The spot of the destination is left out (the pick's fit judged it); a spot the route's first
or last point is within reach of is left out of the pack reading (no route avoids it; the destination's
neighbors are in the fit's pack). A route is refused when it passes

- a spot whose aggressive monsters outlevel the bot (the rule of #915), kept for the far walk, which
  never yields it;
- a pack a death taught it to pass over (`learnPack`, `packBound.covers`);
- a spot its own death on the way taught it to avoid (below).

`pack` is the sum of `spotPack` (the aggressive monsters and minions within aggro plus clan range, the
neighbors) over the passes whose monsters are within 15 levels under the bot or above (`routeReadBelow`),
`near` their number. A threshold on a single pack refused two of the 16 makers and, over the shipped table,
two thirds of all aggressive spots (4,348 of 6,373 at 8 or more), so it is not asked. The number of them is:
a walk whose `near` is 6 or more (`routeCrowd`) and that reads no risk is crowded and refused too ("The
crowded walk" below), and since #1689 so is one whose packs of every level sum past 80 (the line's `mass`,
"The packs under the bot" below). The model that fits the spots is not asked for the walk: it passes the azit spots. The
numbers are in the code, not the persona (PQ11: no persona default changes here).

**What a refusal does.** A refused claim is given back before it is committed, and only that claim: a
spot the bot holds stays held with its stay open (no `Left`, no new stay record). The refused spot is
avoided for five minutes and the pick runs again. A pick run refuses at most 3 claims for a risky walk
and, on a count of its own, 3 for a crowded one, so a crowd never takes a refusal from a risky walk; the
next claim of the sort is kept. A risky claim past its count is not kept while a crowded refusal is in
force (this pick's or an earlier one's avoid): it is given back without an avoid (`refused: crowd first`)
and the run ends, so the crowd yields first and the rule never leaves a bot a riskier walk. A bot that
keeps the spot it holds looks again after `spotRetry`. As the fleet bar does, a pick left with no spot and no trip yields, the
crowd first: the crowded spots are not avoided any more and the pick runs again refusing only risky walks,
which is the pick as it was before the crowd rule. Still with none, the refused spots are taken with the
question only noted. A yielded line says `yielded`; the bot is never left with no spot where it has one
today. The yield outlasts the pick that refused: the spots the route avoided are remembered until their
avoid ends, a later pick that finds the bot no spot (the one it kept was lost) yields on them too, and
lifts only the avoid the route set, not the one of a death or a failed walk. A refused walk can leave the
pick to a trip, a lower spot or a spot beside instead, as before. A demand party's hunt spot is refused
like any other claim (`TakeHunt`): the leader falls to a spot of its band, or keeps the one it holds, and
looks for the hunt spot again every `spotRetry`; refused for the whole of `NoSpotFor` (15 minutes) the
organizer breaks the party as `no spot`, with its cooldown (docs/demand-hunts.md). A go order is asked and
noted, never refused: it is the owner's order. A spot whose kept verdict already reads risky is asked
after the other candidates of the pick ("A walk known risky is asked last" below).

**Learning from a death on the way.** `NoteDeath` keeps the monster that killed the bot; when it gives
its spot back (`Died`) before it arrived, the spots of its route that spawn that monster (as masters,
minions or neighbors) are read risky for `DeathAvoid`, whatever their pack: the walks to the siblings
that share the route (hz446 died at `_25`, then `_21` and `_23` on the way) are refused, the walks that
pass elsewhere are not. It is per bot, as `learnPack` is; the fleet record is not changed.

**What it costs.** One `Hierarchy.Route` per claim, not per candidate (the claim's, up to the walker's
400,000-cell budget; the far walk keeps its cap of 3 new routes a pick, and a refused pick re-plans none
of a spot it asked already), plus a sweep of the spots: the path's box widened by a spot's range
rejects most, the polygon test runs on the few left. `BenchmarkRoutePasses` (5,000 aggressive spots, 60
legs over 20,000 units): about 60 microseconds and 5 allocations a sweep. A claim is once a spotRetry
at most, and the walker plans its own route at the walk again (the same plan, counted twice). A refused
pick runs `pickOnce` up to 9 times at the very worst (3 refusals of each sort, the claim after them, the
crowd's yield, the full one), once a spotRetry, in one fight memo. The verdicts a bot keeps are dropped, once past 64, only when they no longer hold (another
level, or planned more than 2,000 units from where it stands), so the far walk moves on down a long list
of spots instead of starting over from the nearest.

**Left open.** The present brain's far walk (`spots_farwalk.go`) keeps its rule (point 4; PQ11), the go
order is not refused (the owner's), and the learning is per bot: a fleet record of it was measured and not built
("A fleet lesson of the walk" below, #1577).

## The crowded walk (#1577 points 1 and 5, #1590; new brain only)

Measured on the runs of 2026-12-27: run 00e21c3 (08:47 to 13:26, 476 new bots; the numbers below unless
said) and, as the check on a run the threshold was not chosen on, the night of e99e52e (21:00 to 22:43,
read while it ran).

### Where the leaders die

The 95 deaths of party leaders to a monster not of their spot, with a spot noted (of 118; 23 had none),
by where the death is against the held maker's territory. A leader is the account between a `party order`
`lead` and its next order.

| where | day | night (26 of 33) |
| --- | --- | --- |
| beside the spot (inside its territory or within 1,000) | 37 (39 %) | 6 |
| after a landing (within 2,000 of a gatekeeper destination or a restart place) | 2 (2 %) | 1 |
| on the way (away from the spot, no landing) | 56 (59 %) | 19 |

- The median death of "beside" is inside the territory: monsters that are not the spot's own, which the
  crowd count does not read (the destination's own reach is left out of `near`).
- No restart lies between a death and the route line of its spot: a bot that restarts claims again, so
  the walk back from a restart is that claim's walk.
- The log has no start of a walk and no path. For the leaders' deaths away from the spot the start was
  searched for on the circle of the line's length about the spot, keeping the points whose route has the
  line's `passes`, `near` and `pack` (every 6 degrees; the death not used). A start was found for 15; 12
  of those deaths lie within 1,500 of its route (11 of them by every start found). So, where it can be
  checked, a death away from the spot is a death on the walk; the trip (a jump with a gatekeeper) is not
  the cause.
- What the claim's line said of those 58 walks (the 2 landings included): read riskless with `near` under
  6, 18; riskless with 6 or more, 8; **`kept: out of refusals`, 20**; `yielded`, 6; a demand hunt (`noted`),
  6. A third walked a route the question had read risky and kept because the pick had used its 3
  refusals: those claims end in a death on the walk in 15.2 % (89 of 586; night 18.2 %) against 3.5 %
  (night 4.6 %) of the riskless ones (#1577 point 4).

### The threshold

A walk ends in a death here when the account dies to a monster not of the claim's spot, with that spot
noted, before its next route line and within the line's length at 100 units a second plus a minute. Riskless
claims with a route (5,363; `risk` empty, what a new rule would newly refuse):

| `near` at least | refused | die at or over it / under it | deaths caught | night: refused | night: die over / under |
| --- | --- | --- | --- | --- | --- |
| 4 | 5.4 % | 18.5 % / 2.7 % | 53 of 188 | 7.0 % | 23.3 % / 3.2 % |
| **6** | **2.9 %** | **22.8 % / 2.9 %** | **36 of 188** | **4.8 %** | **29.1 % / 3.3 %** |
| 8 | 1.5 % | 25.0 % / 3.2 % | 20 of 188 | 2.2 % | 29.8 % / 4.0 % |

- **It marks the walks that are likely to end so, not each one:** three in four of the walks over it end
  without a death, and four in five of the deaths are under it. It is a share of the deaths bought with a
  small share of the claims.
- Over all riskless claims, route or not, 6 or more is 1.9 % (the 2,892 claims with no route pass nothing,
  and one of them ended in a death).
- The count, not the sum: `pack` is not monotone (16 to 32 reads 14.4 %, 32 to 48 10.1 %).
- It holds within every band of the walk's length (20.0, 28.8 and 18.6 % against 2.4, 3.0 and 4.6 % for
  walks under 15,000, to 30,000 and over), and for the leaders alone (4 of 20 against 16 of 626).
- Without the azit and `rune06_2115` destinations it holds (19.0 % against 2.9 %; night 17.0 % against
  3.4 %). Outside the Rune, Oren and Aden destinations it does not show: 0 of 14 (night 2 of 26).
- Of the same account's other claims within half an hour of one over it, 84 % are under it: a refused bot
  has other walks.
- A demand hunt's spot was over it in 1 of 88 claims (night 1 of 32), and read risky in 2 (night 5): the
  refusal there reaches little.
- The 3 refusals of a risky walk a pick run and the five minutes of avoid are unchanged. The next run's
  `crowded=true` lines say what was refused and what was kept.

## A walk known risky is asked last (#1577 point 4; new brain only)

A pick refuses at most 3 risky walks and keeps the next one, risky or not (`kept: out of refusals`).
Measured on the whole night of build e99e52e (2026-12-27 21:00 to 07:30, 25,700 route lines of 475
accounts). That build has no crowded rule (#1620), so what its refusals change in these numbers is not
known.

**By kind.** A death on the walk as in "The threshold" above, the riskless claims with a route beside:

| kind | `kept: out of refusals` | die | riskless kept | die |
| --- | --- | --- | --- | --- |
| `demand` | 544 | 17.8 % | 8,384 | 3.4 % |
| `pick` | 224 | 18.8 % | 2,009 | 4.4 % |
| `lower` | 104 | 1.9 % | 1,400 | 1.2 % |
| `own` | 17 | 3 deaths | 19 | 2 deaths |
| all, the other kinds among them | 901 | 16.3 % | 11,962 | 3.3 % |

- A run with such a claim is three refusals and the kept one, nothing after (895 of 900), and in 410 of
  the 900 all four name the same spot as the risk: the candidates lie past one spot.
- Of the `pick` and `demand` asks, the share that read riskless is 91 in 100 for a run's first, 24 for the
  second, 16 for the third and 8 for the fourth.

**The three choices.** A planned route here is a verdict the bot does not keep (5,323 of the 25,700 asks
used a kept one, so about 20,400 were planned).

| choice | planned routes | a bot's spot | what it reaches |
| --- | --- | --- | --- |
| a higher limit | up to one more ask for each run that runs out, each step: about 860 more a night (+4 %), a `pickOnce` each, and the far walk's own new routes where a run falls to it; the gap between two asks of a run is 0.18 s on average (p90 0.45 s) of that bot's tick | none lost (the yield), one more spot avoided five minutes a step | the 4th ask finds a riskless walk 8 times in 100; the 5th is not in the log, and the trend is down |
| a refusal that outlasts the run (a longer avoid) | none | none lost (the yield), but the spots are out of the candidates whatever the bot's place, so more picks end in a yield or a fallback | the account had read the kept spot risky in the 30 minutes before for 61 of the 901 claims, at any time that night for 116 |
| known risky asked last | none for the spot known; where a slot is freed, up to one for the spot asked in its place (at most 189 a night, +1 %), and up to 483 refused asks fewer | none lost: no candidate is taken out | 483 of the 3,778 `pick` and `demand` refusals used a kept verdict that had read risky; 106 of the 768 runs that ran out spent 189 slots on such a spot |

The fifth ask's share is not measured: the next pick run after one that ran out, for a bot found at the
same place (its position fitted from the run's four lines), read riskless at its first ask 8 of 38 times,
but it is another pick with other candidates, and too few to decide on.

**What is built: known risky asked last** (`riskyLast`). The claim's candidates are taken in four parts:
within `MaxTravel`, beyond it, then those of each whose kept verdict still holds (`farKnown`: the level,
and within 2,000 units of where it was planned) and reads risky now (`routeRisk`: a lesson that is over no
longer counts). It plans no route and takes no candidate away: with nothing else to claim, the spot is
asked, refused and yielded as before. The claim past a cap and the farming beside a spot see the same
order. Crowded walks are not moved, keep their own count and still yield first. It orders the `pick` and
`demand` claims (768 of the night's 901 out-of-refusals claims); `lower` keeps its order, as its
out-of-refusals walks die about as often as its riskless ones.

**What it buys is small.** At the 4th ask's 8 in 100 the 189 freed slots are about 15 riskless claims a
night, some 2 deaths; it is a saving of refusals more than of deaths. The day run of build 00e21c3 reads
alike: 292 of 2,410 `pick` and `demand` refusals were of a spot known risky, and 56 of 489 runs that ran
out spent 85 slots so. The limit of 3 is unchanged: each step costs routes for walks that are risky again
nine times in ten or more (#1613 is the CPU to save). In a later run's log a `refused` line with the
`line` of an earlier risky one of the same account and maker is a spot asked for want of another.

## Past the budget, the walk that passes the fewest spots (#1590, #1665, #1577 point 5; new brain only)

Measured on the night of build ba0b716 (2026-12-28 21:00 to 12-29 07:31, all 1,000 bots on the new brain,
`run-ba0b716-night5`). The log has no start of a walk and no path, so who holds which spot is read from
the lines: a member's spot is its leader's last kept claim.

### Which deaths are on the way or off a spot

6,004 deaths: 401 to players, 5,602 to monsters, of which 3,215 were off a spot of the bot's (1,793 with no
spot noted, 1,422 to a monster not of the held spot). Without the four Gravekeeper spots left out since
(#1628) and members dying to their leader's spot's own monsters: **2,535**.

| place | all | solo | member | leader |
| --- | --- | --- | --- | --- |
| beside the spot (its territory or within 1,000) | 689 | 504 | 88 | 97 |
| after a landing (within 2,000 of a destination) | 83 | 32 | 36 | 15 |
| on the way | 1,730 | 857 | 723 | 150 |
| unknown | 33 | 27 | 6 | 0 |

The 1,813 away from a spot (way and landing), by what the claim's line said:

| claim's walk | deaths | solo | member | leader |
| --- | --- | --- | --- | --- |
| read riskless (`kept`) | 1,352 | 662 | 602 | 88 |
| read risky, `kept: out of refusals` | 311 | 157 | 100 | 54 |
| crowded, kept or yielded | 84 | 54 | 20 | 10 |
| read risky, yielded | 52 | 7 | 33 | 12 |
| not read (`routed=false`) | 14 | 9 | 4 | 1 |

- A walk not read is not a cause: 1 death in 1,372 such claims (0.1 %, against 2.0 % of the riskless
  ones). The walker answers `ErrBudget` with `unreachable`, so the bot does not walk (#1577 point 5:
  nothing built).
- A landing is 83 deaths of 2,535: a route check for a party trip's landing has little to reach.
- 24 deaths off a spot were of bots holding one at `rune06_2115`, 3 of them to the beast templates
  21451 to 21829, all beside it. Outside the four spots, the Slaves and Gravekeepers are 30 deaths away from
  a spot: not material (#1665 wants a run without the four spots).
- The riskless walks are the largest share and have no cheap remedy: what tells them apart is weak (the
  passes `near` does not count: 0.3 % die with none, 2 to 5 % with three or more), and refusing at 6 of
  them would take a quarter of the claims for under half of the deaths.

### The claim kept past the budget

A walk ends in a death as in "The threshold" above. The claim kept when the 3 refusals are used was
whichever was asked fourth: it ended so 153 times in 1,242 (12.3 %). The spots the walk passes (`passes`,
aggressive spots of any level) tell those walks apart, within both halves of the walk's length and on
the night before (e99e52e, a second night with other bots' walks):

| `passes` of a risky claim kept past the budget | under 10 | 10 or more |
| --- | --- | --- |
| night ba0b716 | 7.3 % | 18.0 % |
| the same, line under 20,000 | 6.5 % | 15.4 % |
| the same, line 20,000 or more | 8.4 % | 18.6 % |
| night e99e52e | 12.2 % | 21.1 % |

`near` and `hard` add nothing to it.

**What is built** (`routeSpare`): past the budget a risky claim of the pick (`pick`, `demand`) is given
back for the one of the run's refused claims of those kinds whose walk passes the fewest spots, when
that is strictly fewer and the registry still has its place. The place is taken back as it was claimed:
under the spot's cap, or past it and within its limit for one the overflow claimed (every candidate at its
cap, or a party whose places the cap does not take: 69 of the 221 leader claims that would take another on
night ba0b716 take a spot of cap 1). The lines are `refused: passes more` for the
one given back and `kept: passes fewer` for the one taken. The budget, the crowd's yielding first and the
yield to a bot left without a spot are unchanged: no claim is refused for want of a reading, and no bot
loses a spot.

**What it should buy**, the deaths of the kept claims replaced by the rate of the `passes` band of the one
that would be taken (same kinds only, the Gravekeeper spots left out):

| night | `pick` and `demand` claims past the budget | that would take another | walk deaths among all of them |
| --- | --- | --- | --- |
| ba0b716 | 1,057 | 809 (median `passes` 10 to 6, line 26,900 to 18,300) | 134 to about 104 |
| e99e52e | 768 | 525 (12 to 6, 28,600 to 22,100) | 140 to about 111 |

An estimate, and a small one: about 30 walk deaths a night. It assumes a refused walk ends like a kept one
that passes as many, which no run can show (a refused walk is not walked), and that the registry gives
every one of those places back. It does not give one that other bots filled between its refusal and the
end of the same pick (to the cap for a place claimed under it, to the limit for one past it): that claim
keeps the fourth walk, and the night's log does not say how often. A later run's `kept: passes fewer`
lines say it.

**Cost** (#1613): no route is planned that was not planned before, the spare's verdict being in hand. A
claim that takes another costs one claim and one release in the registry and a second and third line.
`BenchmarkPickSpot` and `BenchmarkRoutePasses` are as before.

**Not built.** A higher limit (the fourth ask reads riskless 9 times in 100). The crowded walks past their
budget (41 deaths in 241 claims; 6 % under 15 passes, 20 to 42 % over) look alike and are a change of
their own. The `lower`, `own`, `beside` and far claims keep what they asked last.

## A fleet lesson of the walk (#1577 point 3): measured, nothing built

The lesson of a death on the way is per bot (`visit.hazard`): every other bot learns it by dying there. The question
was whether a record of the fleet's deaths on the way, by maker, would tell the walks that are about to end so from
the others. Measured on the night of build e99e52e (2026-12-27 21:00 to 12-28 07:30, `run-e99e52e-night4`), then on
a run that no window or bot count was chosen on, the day run of build 00e21c3 (`run-00e21c3-recipe-run3`, 4.6 hours
of claims; the `near` under 6 of "The threshold" was). Neither build has the crowded-walk rule.

**Method.** The log names neither the makers a walk passed nor the killer's maker: a route line carries counts and
the destination, a death line the killer's template and the position. So the walks were planned again, with the
night's datapack, geodata and nav cache, by `Hierarchy.Route` from a start fitted to the line's `line` (the spot the
account held before, its last death, a town or a gatekeeper destination at that distance), and the passes read as
`routePasses` reads them. A walk is used when the difference in `passes` plus twice the difference in `near` from
the line's figures is 2 or less: 9,992 of the night's 11,465 with a start candidate (8,745 exact), 4,625 of the
day's 5,277 (4,013). A death on the walk is as in "The threshold" above, less those to the destination's own
minions. Another bot's death counts for a walk when it came within the window before the claim, at a level within 5
of the walk's (`FleetBand`), and a maker the walk passes (its first and last points' own left out) spawns the killer
as its monster or minion. The new brain's deaths are placed by the passed spots of their own planned walk, as the
record would place them; the present brain plans no such route, so its deaths are placed by position (a maker of the
killer within its aggro range plus 1,500), and only those more than 1,000 units off the held spot (530 of the
night's and 260 of the day's are beside it and left out). The walks judged are the riskless ones with `near` under
6, what main keeps today. The expected rate is that of all judged walks of the same length (by 10,000), passes
(under 3, 8, 15, or more) and level (by 10): what the walk's own shape says without any record.

**All bots' deaths.** `past` is the judged walks past a maker that killed at least that many other bots in the
window; `died` of them ended in a death on the walk (to any monster), `well` did not. Night: 8,795 judged walks,
200 deaths (2.3 %). Day: 3,959, 90 (2.3 %).

| window, bots | night: past | died / well | die / expected | day: past | died / well | die / expected |
| --- | --- | --- | --- | --- | --- | --- |
| 15 min, 1 | 7.6 % | 65 / 601 | 9.8 % / 4.5 % | 9.3 % | 22 / 346 | 6.0 % / 3.8 % |
| 30 min, 1 | 11.1 % | 83 / 896 | 8.5 % / 4.3 % | 13.4 % | 30 / 500 | 5.7 % / 3.8 % |
| 1 h, 1 | 15.0 % | 106 / 1,217 | 8.0 % / 4.2 % | 18.2 % | 39 / 682 | 5.4 % / 3.6 % |
| 2 h, 1 | 18.2 % | 122 / 1,481 | 7.6 % / 4.1 % | 22.7 % | 44 / 856 | 4.9 % / 3.4 % |
| 30 min, 2 | 4.3 % | 45 / 337 | 11.8 % / 4.5 % | 5.1 % | 8 / 195 | 3.9 % / 4.0 % |
| 1 h, 2 | 8.4 % | 67 / 670 | 9.1 % / 4.4 % | 9.6 % | 15 / 364 | 4.0 % / 4.0 % |
| 2 h, 2 | 12.7 % | 85 / 1,028 | 7.6 % / 4.4 % | 14.2 % | 21 / 542 | 3.7 % / 3.7 % |
| 30 min, 3 | 1.5 % | 19 / 115 | 14.2 % / 5.1 % | 1.6 % | 4 / 59 | 6.3 % / 4.3 % |
| 1 h, 3 | 4.9 % | 36 / 393 | 8.4 % / 4.5 % | 4.9 % | 9 / 186 | 4.6 % / 4.3 % |

So, the question as asked: at night 106 of the 200 deaths on the way of the judged walks followed within an hour
another bot's death to a maker on the walk (122 within two), 83 of them (91) to that maker's own monsters, and 1,217
walks (1,481) past such a maker went well; by day 39 of 90 (44), 26 (29) to its monsters, and 682 (856).

**Only the new brain's deaths** (what a record would hold beside the present brain):

| window, bots | night: past | died / well | die / expected | day: past | died / well | die / expected |
| --- | --- | --- | --- | --- | --- | --- |
| 30 min, 2 | 1.4 % | 18 / 106 | 14.5 % / 4.6 % | 1.5 % | 2 / 58 | 3.3 % / 4.5 % |
| 1 h, 2 | 3.9 % | 32 / 307 | 9.4 % / 4.6 % | 3.3 % | 8 / 121 | 6.2 % / 4.6 % |
| 30 min, 3 | 0.4 % | 7 / 31 | 18.4 % / 4.9 % | 0.2 % | 0 / 6 | 0 % / 4.5 % |
| 1 h, 3 | 1.3 % | 14 / 103 | 12.0 % / 4.9 % | 1.5 % | 2 / 57 | 3.4 % / 4.6 % |

**The figures do not separate, so nothing is built.**

- The night alone looks like a rule: past a maker that killed two or three other bots lately, a walk dies 1.7 to
  3.8 times as often as its shape says. The day run does not repeat it: with two bots or more the walks past such
  a maker die about as often as any walk of their shape (1.0 to 1.5 times; with the new brain's deaths alone, 0
  to 1.4). Its counts are small, but not too small to see a doubling: at 30 minutes and 2 bots that would be 16
  deaths among the 203 walks past such a maker, and there are 8.
- One other bot's death is the only mark that holds on both (1.4 to 2.2 times the expected rate), and it is what
  a record was to leave out: it marks 8 to 23 walks in 100, and 18 or 19 of 20 of them end well. The record that
  asks for several different bots is the one that does not repeat.
- Where the night's mark sits depends on whose deaths are read. At 30 minutes and 2 bots with all bots' deaths it
  is as strong away from the `oren2x_2219` and `_2220` makers as at them (past a hot maker there, 212 walks and 30
  deaths against 11.2 expected, 2.7 times; past one elsewhere, 170 and 15 against 5.9, 2.6 times). With the new
  brain's deaths alone, which are what a record would hold beside the present brain, it is mostly those makers: 100
  of the 124 walks (16 deaths against 4.8 expected; elsewhere 2 of 24 against 1.0). The place is not why nothing
  is built; the day run is.

**The limits of the reading.** The starts are fitted, not logged; an eighth of the walks with a start candidate are
left out, as are those with no candidate (1,499 of the night's 12,964 routed kept claims, 730 of the day's 6,007).
The left-out walks die more often: of the riskless routed claims kept with `near` under 6, the night's 2,405 not
replayed had 81 deaths on the way (3.4 %) against 200 in the 8,795 judged (2.3 %), and the day's 1,160 had 44 (3.8
%) against 90 in 3,959 (2.3 %). A death placed by position names every maker of the killer near it, looser than a
record would. A refused walk would have changed what followed, which a replay cannot show. To read the question
again without planning every walk, the `spots: route` line would need the walk's start.

## The packs under the bot (#1689; new brain only)

Measured on the nights of build ba0b716 (2026-12-28 to 29) and build 1d1635a (12-29 23:11 to 12-30
07:31), all 1,000 bots on the new brain. A walk ends in a death as in "The threshold" above (the
claimer's own death; a party's members have no spot noted and are counted apart).

### The share, and what the reading made of it

A death is far under the bot when its killer is more than 15 levels under the line's `safe_level`, so
that `near` and `pack` did not count its spot (`passes` did).

| night | walk deaths | far under | of them read riskless and kept | out of refusals | passes fewer |
| --- | --- | --- | --- | --- | --- |
| ba0b716 | 664 | 338 (51 %) | 292 | 46 | 0 |
| 1d1635a | 500 | 287 (57 %) | 214 | 43 | 30 |

### Where they die

The walks were planned again as in "A fleet lesson of the walk" (the start fitted to the line's `line`,
`passes` and `near`; the Go harness was not kept). The deaths to `dion02_2122` claims, far under the
bot, against their replayed walk:

| night | deaths | within 1,500 of the route | killer spawned by a passed spot | within 2,500 of the destination | within 2,000 of the start, along the route | inside `dion13_2222_01` |
| --- | --- | --- | --- | --- | --- | --- |
| ba0b716 | 38 | 30 | 32 | 0 | 2 | 12 |
| 1d1635a | 83 | 73 | 75 | 0 | 6 | 45 |

So they die in the middle of the walk, to spots it passes: not at the landing, the start or the
destination. The cause is the level cut of the reading. The server's monsters have no level cut in
whom they attack (`npc/hostile_target.go`), and the Tanor Silenos and Nightmare Keepers on this way
are level 45 to 50 against bots of 62 to 74. A clan call adds to it for the Silenos; the Nightmare
ones have no clan and kill too, so it is not needed to explain the deaths. Over all areas the far-under
deaths lie within 1,500 of the route 237 times in 270 and 180 in 220.

### The rule

A walk is crowded too when the packs it passes, of every level, sum past **80** (`routeHeavy`; the sum
is `pack`'s without the cut, written as the line's `mass`; a spot the walk starts or ends within reach
of and an absent half are not counted, as for `near`). It is refused like any crowded walk: on the
crowd's own budget of 3, yielding first, never when the bot would be left with no spot.

### The replay, all areas

Riskless claims kept on both nights, without the four Gravekeeper spots left out since (#1628). The
replay planned every claim with a death and a sample of 5,000 others a night, and weights the sample up;
it found a start for four in five (622 of 776 claims with a death and 4,172 of 5,000 others on
ba0b716, 451 of 584 and 4,003 on 1d1635a), so the counts are of the replayed part.

| sum over | night | claims refused | die over / under | walk deaths caught | members' deaths caught |
| --- | --- | --- | --- | --- | --- |
| 65 | ba0b716 | 1,487 (8.2 %) | 6.4 % / 1.5 % | 95 of 343 | 24 of 86 |
| 65 | 1d1635a | 1,730 (11.7 %) | 6.4 % / 0.9 % | 111 of 228 | 5 of 52 |
| **80** | ba0b716 | **808 (4.5 %)** | 8.9 % / 1.6 % | **72 of 343** | 15 of 86 |
| **80** | 1d1635a | **1,017 (6.9 %)** | 7.3 % / 1.1 % | **74 of 228** | 4 of 52 |
| 100 | ba0b716 | 499 (2.8 %) | 8.4 % / 1.7 % | 42 of 343 | 8 of 86 |
| 100 | 1d1635a | 618 (4.2 %) | 6.8 % / 1.3 % | 42 of 228 | 2 of 52 |

At 80:

| claims | die over / under, ba0b716 | 1d1635a |
| --- | --- | --- |
| without the `dion02_2122` destinations | 9.1 % / 1.4 % | 5.0 % / 0.8 % |
| line under 15,000 | 11.1 % / 1.8 % | 8.2 % / 1.1 % |
| line 15,000 to 30,000 | 11.7 % / 1.4 % | 4.4 % / 0.9 % |
| line 30,000 or more | 6.0 % / 1.4 % | 8.2 % / 1.9 % |
| `demand` | 12.9 % / 1.6 % | 9.2 % / 1.2 % |
| `lower` | 2.5 % / 0.5 % | 2.6 % / 0.5 % |

- **Party leaders are read too.** The `pick` claims over the sum are all leaders', and the leader itself
  seldom dies (0.7 % and 0 %, against 1.6 % and 1.3 %). Counted with its members, a leader's walk over
  the sum (any kind) had a death 5.8 and 7.5 times in 100 against 2.2 and 1.7.
- **Where it acts** (caught of the area's walk deaths, ba0b716 and 1d1635a): `schuttgart16_2214` 15 of 31
  and 3 of 8, `aden08_2319` 13 of 22 and 7 of 9, `oren21_2220` 5 of 15 and 16 of 19, `innadril03_2223`
  4 of 8. It does little for `oren28_2219` (6 of 76, 0 of 24) and refuses nothing at `godard04_2416`
  and `aden25_2418`.
- **The issue's destination is only partly reached**: of the riskless walk deaths of `dion02_2122`
  claims, 0 of 40 on ba0b716 and 27 of 73 on 1d1635a. The maker most of the latter die in,
  `dion13_2222_01`, keeps 40 aggressive monsters over 19 million square units, so its pack reads 11.7
  however far the walk goes through it. At 65 it would be 6 and 52, for 8 to 12 claims in 100 refused.
- **Also tried**: the count without the cut marks the deaths less well than the sum; the monsters along
  the route's length in each territory (density by corridor) did no better than the sum over both nights,
  though better at `dion02_2122`, and needs geometry the reading does not keep.
- **Caught is not avoided.** A refused pick can end on a walk as heavy: past 3 refusals the fourth is
  kept. Of the crowd rule's own refusals of `demand` claims on these nights, the pick ended on a walk it
  read riskless 49 % and 73 % of the time, on no walk 15 % and 5 %, on the fourth 32 % and 13 %, and
  yielded 4 % and 8 %. The replacement also dies at its own rate. Expect about 40 to 50 walk deaths a
  night, not the 72 and 74 caught.

## Thin spots: the worth pays for its deaths (#1572)

The recipe night (run 59b103b, 1000 bots, half on each brain, 2227 solo stays with the model's terms) put
the new half's solo stays at die/kill 3.1 at the median and 4.4 deaths an hour, the present half's at 17.4
and 1.15. Both halves fit spots by the same gate (die >= margin * kill), so the difference is which spot
passing it is taken.

**Cause.** The present half's lower stays were demand hunts (95 % of them follow a `hunt: demand spot ...
lower=true` line of their brain at their spot, at a level gap of 27 and die/kill 18); with near-level on (#1501, and the 50 % drop share of #1365)
the new half's demand pool is a twentieth of that (86 against 1938 account-spot claims), so its bots fall to
claimLower, which takes the highest monsters the model passes: the spot at the fit's edge (level gap 13,
die/kill 3.1). Its spots of its own level at the edge (185 stays, die/kill 2.1, 11.5 deaths an hour) were
the other 29 % of its deaths. The drop rates are not the cause: the replay below (`TestReplayThinSpots`)
changes the item rate (100 to 1), the currency rate (1000 to 1) and both, and the median die/kill of the
picks stays 3.1 to 3.2; near-level changes it only when there is demand to take (14.5 against 3.1 with the
run's demand as wants).

**The model is too kind near its edge.** Deaths an hour by die/kill, both halves, every margin row alike:
8.4 at 1.75, 6.6 at 2.25, 4.3 at 4.5, 2.1 at 7, 1.2 at 10, 0.5 at 16, 0.08 at 30, none past 50: a death
every 9 to 12 minutes where the model says the bot lasts 2 to 3 kills. Deaths an hour fit
`14 / (die/kill)`. The fit gate is left as it is (it is what every bot has a spot by today); what a death
costs is taken from the worth.

**The rule** (`spots/pay.go`): one worth, which the pick (`HuntValues`, `claimOrderWants`), the demand hunt's
value for a crew (`HuntValuesBy`) and the earning mode (`EarnRate`, `EarnOrder`) all take, with two terms the
fight model leaves out.

- *The time between kills.* The worth is over `kill + 40 s` seconds a kill, not `kill`. The run's stays killed 36
  an hour at die/kill under 2.5 (the model: 118), 67 at 12 to 20 (256) and 82 at over 200 (1355): the model's kill
  time is 3 times too short at the edge and 16 times at the bottom, so by the model the deepest spot, whose monsters
  die in a hit, always won once the edge was cut (the first replay of this change went to die/kill 336 at a level gap
  of 38). The walk to the next monster, the loot, the rest and the respawn take about 40 s a kill at the deep end
  and 70 s at the edge; the lower one is taken.
- *The deaths.* The worth is cut to `1 - 14 * deathSeconds / 3600 / (die/kill)` of itself, `deathSeconds` being 900:
  a spot where the bot lasts under 3.5 kills pays nothing, one where it lasts 5 pays 30 %, 14 pays 75 %.

claimLower ranks the lower spots by that worth (the highest monsters among the equal, and when nothing is worth
anything, as it was), and a bot whose every spot of its level pays nothing takes a lower spot that pays before one
of them, and keeps it at the picks after (a held lower spot that still pays is kept when no better is left); with
none that pays it keeps the thin one it has today. The earning mode's step 1 keeps the spots that pay nothing after
those that pay, by their worth before the deaths: nothing is refused. `KillTime`, `DemandReadFits` and the drive's
`driveKills` have no price: a recipe hunt is refused by the fight model only. The stock variants
(`HuntValueStock`, `EarnRateStock`, the demand party's unit, #1172, #1177) take the share of the deaths but not
the time between kills, as the hunt orders they are weighed against are made of kill times alone. 900 seconds
is the walk back, the rest, the rebuffs and the exp the penalty takes, an estimate (the outcomes carry no time a
death takes): the smallest of 5, 10 and 15 minutes that leaves the new half's picks at the present half's measured
deaths an hour, within 20 %.

At a spot with escorts a bot alone pays for more deaths (below, "Escort spots").

**The replay** (`TestReplayThinSpots`, aggregates only), 150 stays of each half, plain pick, model die/kill and
predicted deaths an hour (the run's measured deaths an hour by die/kill bucket) of the chosen spots, new-half bots:

| rule | die/kill p50 | level gap | predicted deaths an hour |
|---|---|---|---|
| as was (the pick before this change) | 3.1 | 13 | 4.75 |
| by worth alone, no price | 85 | 33 | 2.35 |
| by worth, 40 s between kills | 3.3 | 16 | 4.45 |
| death 600 s, no time between kills | 336 | 38 | 1.05 |
| death 600 s, 40 s between kills | 12.1 | 23 | 1.74 |
| death 900 s, 40 s between kills (chosen) | 17.0 | 24 | 1.17 |

The present half's recorded stays: die/kill 17.4, gap 27, deaths an hour 1.15 measured, 0.95 predicted. The
chosen rule's predicted 1.17 is within 20 % of the measured 1.15 and 23 % over the predicted 0.95: "within 20 %"
holds by the measured figure, not by the prediction. The item and currency rates are not the cause: as was, the picks stay at die/kill 3.1
to 3.2 for item 1 or 100, currency 1 or 1000; under the chosen rule the item rate moves nothing (17.0) and
currency 1 moves the picks deeper (23.1, 0.96 deaths an hour).

**What the replay cannot say.**

- The deaths are predicted from die/kill buckets; the stays at the chosen spots (66 of the 150 picks have any) were
  other bots at other odds and died **2.6** times an hour at the new half's chosen rule (as was: 5.8, 600 s: 4.2).
  They do not refute the prediction, but nothing measures it either: the next split run does (#1548).
- The stand-in stats (the class template's at the level in grade-typical gear; bots-final.json has no gear, potions,
  P. Atk, P. Def, accuracy or attack speed) are only partly calibrated: of 300 bots, 30 have both the kill and the
  die seconds within 20 % of the recorded ones, and the stand-in's die/kill is 1.24 times too kind at the median,
  which lowers the predicted deaths.
- The walk is the straight line, the caps and the fleet bar are not replayed, the demand is the run's items at
  their reference price, not the ledger's.
- The adena half of the acceptance is not shown: the model's net adena an hour (at 40 s between kills and 900 s a
  death) of the chosen picks is 2.6 M for the new half against 0.2 M as was, but the model has no respawn to wait
  for and the realized yields disagree (stays at a gap of 25 and more earned 1.3 to 1.7 M adena an hour against
  10 M at the edge). Whether the adena gain is kept is for the next split run (#1548).

## A party leader dies again at a spot after its restart (#1585, new brain)

`TestLiveBotPartyLeaderDeathNewBrain` fails now and then at its last step: after the GM's kill the restarted leader
(a level 10 human fighter, two level 10 and 11 human mystics as members) died twice more, to Orc Fighters
(npc 20093, level 10), `rule=critical`, `npc_of_spot=false`. The run of 2026-12-25 (run 59b103b, 21:00 to 22:32,
`ui.log.final`: 524 present and 476 new bots; a leader is the account between a `party order` `lead` and its
next order) says how often a leader of each half dies again at the same spot:

| | present | new |
| --- | --- | --- |
| leader hours | 95.7 | 81.6 |
| leader deaths (not entered dead) | 46 (0.48 an hour) | 54 (0.66 an hour) |
| the same account's next death at the same spot within an hour of a leader death | 0 | 0 |
| a leader death at a spot the account died at before (as a leader or not) | 1 | 0 |
| leaders with 2 or more / 3 or more leader deaths | 13 / 8 | 12 / 5 |
| deaths to a monster that is not of the spot (`npc_of_spot=false`) | 24 (0.25 an hour) | 42 (0.51 an hour) |
| party stays (outcomes.jsonl, size 2 and more): deaths an hour | 0.57 | 0.37 |
| `party leader: no spot of its band in reach, no trip` lines | 249 | 509 |

- No leader of either half died twice at the same spot after its restart; the chains of three deaths hop between
  spots. The pick rule is left alone: the count shows no repeat to prevent.
- The leader death rate is 0.66 an hour against 0.48 (54 against 46 events, z about 1.6: not significant), and the
  deaths an hour of the party stays are lower on the new half. What differs is where the leaders die: the deaths
  to a monster that is not of the spot's own are about twice as many an hour (42 in 81.6 leader hours against 24 in
  95.7, z about 2.9). All 42 are to an aggressive monster of the leader's level or lower, 31 of them with a spot
  noted (the one it held: a walk to it, or a stray off it). The route reading refuses a pack of the bot's own level
  for nothing unless a death taught it (route.go, `hardHit`, #1577), so a same-level aggressive pack on the way is
  a risk only after a death. That is the lead for the follow-up; the scenario's death is one case of it.
- Which it is: not the crew counted too strong, and not the neighbors' packs missing in the fit. The two later
  deaths were 11 to 15 thousand units north of the held spot `gludio31_1725_25m1` (no 20093 in its makers, which
  spawn 20131, 20006, 20326 and 20132), at the makers of `gludio31_1725_11` and `_12`, which do spawn 20093:
  the leader died on the way or off its spot, where the fit of a crew at the spot is not asked. The scenario
  is too blunt: it sets `SpotPolicy.DeathAvoid` to 0 (so the GM's kill does not make the restart pass over the
  spot), and with it `Spots.Died` teaches nothing: no pack bound (learnPack), no route hazard (learnRoute, #1578),
  no spot to move on from. After two real deaths on its way the leader walks the same route again; the lesson
  of #1578 cannot act in that scenario. The scenario is in `internal/e2e`, not in this change (follow-up on #1375).
- #1573's pay and #1578's route reach a leader's pick: `claimSpot` asks `routeKeeps` for the claims of a leader
  that are its own walk (kinds pick, own, far, beside; demand, lower, starter and earn are solo paths), and `claimHunt` values a leader that is not a
  workshop by `huntValuesBy`, the pay share (packOdds with the crew) in it. The specs `TestLeaderRouteLesson` and
  `TestLeaderPickPaysItsDeaths` (spots/leader_spot_test.go) hold both. Four places a leader does not take them,
  none shown to matter by the run, are recorded in the follow-up: a leader of a wide band orders its spots by the
  crew's exp an hour (`PartyExpRates`) with no pay share; `allThin`'s lower spot is skipped for a leader
  (`claimSpot`, `!party`); a party trip (a jump with a gatekeeper) plans no route check; and a demand party's hunt spot
  (`claimHuntSpot`, `market.ClaimHuntSpot`, `TakeHunt`) is noted by `routeNote`, never refused.

### Where the leaders die (#1590)

The positions of the 42 deaths of the new half's leaders and the 24 of the present half's (`npc_of_spot=false`, run
59b103b, `ui.log.final`; a leader is the account between a `party order` `lead` and its next order). The spot is the
held maker's territory centre in the datapack (a straight line, no route). The run has neither #1578 (the route
question of every claim) nor #1573 (the pay): its route check was the far walk's (`routeSafe`) alone, and it has no
`spots: route` line.

| death against the held spot | new (42) | present (24) | new an hour | present an hour |
| --- | --- | --- | --- | --- |
| over 3,500 units away (on the way) | 21 | 8 | 0.26 | 0.08 |
| 3,500 or less (at it or near) | 10 | 8 | 0.12 | 0.08 |
| no spot noted | 11 | 8 | 0.13 | 0.08 |

| the last life event of the account before the death | new | present |
| --- | --- | --- |
| a restart (the walk back from town; the death comes 92 to 2,453 s later) | 23 | 8 |
| the first life as leader | 11 | 8 |
| a member's resurrection (the same place, 21 to 1,127 s later) | 8 | 8 |

- The walk is the share. Only the far class differs (3.1 times), and of the three life stages only the walk back
  from a restart does (23 against 8, 6.8 expected at an equal rate). The other two match the present half.
- The leaders die inside the territory of a maker that spawns the killer in 31 of the 42 new deaths against 9 of the
  24 present (0.38 an hour against 0.09): the walk passes through, or stands in, the reach of another spot's pack. The
  killers are all aggressive, none the held spot's own, 27 of 42 within 15 levels under the leader (median gap 7.5 new,
  8.5 present); rune floor monsters (npc 21445 to 21597) killed 14 of 42 new and 7 of 24 present.
- The previous death of the same account (the one before the restart) was off its spot (`npc_of_spot=false`) in 16 of
  the 23 new walks (3 of 8 present), and its killer was never the same monster as the next one's (0 of 23, 0 of 8): the
  next death is to another monster of the same region (rune06 and rune07 spots, the Blazing Swamp, Schuttgart).
  `learnRoute` (#1578) reads the spots of the route that spawn the one monster that killed the bot, so the lesson of
  the first death did not touch the second walk. Of the 16, 2 had no spot noted (`Died` teaches nothing without a
  spot), and in 11 of the other 14 the account held no `lead` order when it died (its last order was `unparty`, or none
  yet): it led 34 to 917 s later. The 7 pairs that died close together (67 to 7,241 units) are all among those 11.
- The packs do not tell them apart (`spotPack` of the killer's makers): the rune06 makers read 2.3 to 8.3 (one or
  two monsters), the Blazing Swamp ones 5 to 13, the dion13 ones 14 to 17, against a median of 12 and a lower quartile
  of 8.0 for the 2,713 aggressive spots of level 55 to 85. A refusal over a pack threshold low enough to catch these
  refuses most walks (the 4,348 of 6,373 of the threshold 8 above), so no threshold is chosen from this run, and
  reading the walk at a higher level (the leader's own, not its lowest member's) only loosens the check: every killer
  is under the leader, so `hardHit` cannot fire, and a higher level drops spots out of `routeReadBelow`.
- No leader of either half died twice at the same spot after its restart, and no leader died within 1,900 units of a
  gatekeeper destination (teleports.xml, nearest 1,970), so no death at a landing.

What the log cannot say: the route (the distance is a straight line to the maker's centre, and the restart line
carries the corpse's position, not the town's); the party trip after a gatekeeper jump (the leader's jump writes no
line, and `party trip: leaving the party` is a member's); whether a death was on the way or at the spot (`arrived`:
`npc_of_spot=false` stands for "on the way" here); the share of the excess main already removes, since the run had no
route question for a leader's own walk. Tonight's run is not that measure either: its build (main 7c2d30d4) has #1573
and not #1578, so it writes no `spots: route` line (`answer=`, `near=`, `pack=`); it is the baseline of the leaders'
deaths with #1573 alone. The first run with route lines is the one after it.

The rule: a bot that dies on the way to its spot (it never arrived) notes every aggressive spot of that route, whatever
monster killed it (`visit.wide`, `learnRoute`, for `DeathAvoid`), and a bot that leads bot members reads them risky
(`routeRisk`) when their monsters are within `routeReadBelow` levels under its party's lowest member (the level of
the read, not of the death) and the route neither starts nor ends within their reach (`routeHit.end`: no route
avoids such a spot, and the pick judges the pack at the destination). The lesson is taught at any bot's death, as the
leaders mostly led no party when the death before their restart happened. A solo bot keeps the lesson of the killer's
spots (`visit.hazard`); a death at the spot or by a player teaches no route
(`TestLeaderDeathOnTheWayTeachesTheNearPacks`). It acts on the walks that follow a death on the way, 14 of the 23 walks
after a restart that taught a lesson, of which the 11 whose death came before the bot led a party; the 7 that follow a
death at the spot are the pack bound's (`learnPack`), which reads the spot the bot held, not the way. A refusal costs
picks, never the bot's spot: `routeRefuseMax` per pick, and the yield when it would leave the bot no spot
(`pickRouted`).

CPU of a leader's pick (`BenchmarkPickSpot`, `BenchmarkPickSpotLeader`, the whole datapack folded into the test
navigation, the routes planned again every pick; a level 24 leader, the lowest level that claims a spot there, with a
member of its level, no `PartyExpRates` or `ClaimHunt` hook): 3.24 to 3.30 ms and 87 pack fights an operation after the
rule, 3.28 to 3.36 ms before it, against the solo bot's level 30 pick at 4.65 to 4.70 ms and 477 fights (4.65 to 4.67
ms before). The rule adds nothing to a pick that holds no lesson (`routeRisk` reads `visit.wide` only while it is
not empty). After a death on the way it adds the reads of the held spots per route question, and refusals: at most
`routeRefuseMax`+1 more `pickOnce` runs, and one more for the yield, so up to five runs of about the pick's own cost
(3.3 ms for the leader here, 16 ms in all) in a pick of the `DeathAvoid` window, one pick per `spotRetry`. The
folded map has no route that passes a spot (the territories keep the Z of their own floors, and the spots are
sparse), so a refusing pick cannot be measured on it; the bound is read from the code. #1591 points 1 and 2 are left:
the replay (`TestReplayThinSpots`) is solo only and `outcomes.jsonl` has no leader flag or member levels.

### Beside the spot (#1590): no rule

What #1620 left open: on run 00e21c3, 39 % of the new half's leader deaths off their spot were beside it (in its
territory or within 1,000), to monsters not logged as the spot's own, and no route rule reaches them. Read on the full night
run of build e99e52e (2026-12-27 21:00 to 12-28 07:30, `run-e99e52e-night4`) and the day run 00e21c3; neither
has the crowded-walk rule. A leader is an account between a `party order` `lead` and its next order; the
distance is from the death to the held maker's territory polygon.

The new half's leaders died off their spot 267 times over the night, the present half's 337: no gap between the
brains. Of the new half's, 205 were to a monster with a spot noted, 63 of them beside it (day run: 95 and 37).
About half of the 63 are not other monsters:

| beside deaths of the new half's leaders | night (63) | day (37) |
| --- | --- | --- |
| the held spot's own escorts (`Spot.Minions`; `npc_of_spot` does not read them, #1626) | 20 | 14 |
| the held maker's own FeedableBeasts, which the datapack reading drops (#1627) | 5 | 6 |
| the maker of the other day or night half on the same ground (#1629) | 6 | 2 |
| other monsters | 32 | 15 |

The other monsters (25 spots at night, 10 by day):

| | night (32) | day (15) |
| --- | --- | --- |
| the spot's reading counts it (`Neighbors`) | 16 | 4 |
| only in `NeighborPrivates`, which the shipped mean leaves out | 5 | 6 |
| the reading does not see it (quest ids, called by a server script, beyond aggro range) | 11 | 5 |
| level against the leader's lowest member: 10 or more under / 5 to 9 under / 0 to 4 under / over | 19 / 4 / 7 / 2 | 11 / 0 / 2 / 2 |
| aggressive | 32 | 15 |
| inside the territory / within 1,000 of it | 18 / 14 | 12 / 3 |
| makers within 1,500 of the death that spawn it: none / one / two or more | 7 / 14 / 11 | 5 / 6 / 4 |
| died with no kill at the spot (walking in) / of those, a walk #1620 or #1625 reads | 16 / 3 | 8 / 0 |

The same bots do not come back often: the 21 account and spot pairs with such a death had 29 claims of that spot
as a leader, 5 without a death (day: 13 pairs, 15 claims, 2). The 16 spots had 129 leader claims, 89 without any
death (day: 9 spots, 30 claims, 14).

**No reading meets the bar.** Each was tried on the leaders' claims (3,607 night, 998
day; a death counts for the claim before it, so 34 of 43 and 20 of 23 beside deaths not to own escorts are in
the sample). "Expected" is the rate of the other claims at the same bot level and spot level gap (spot's highest
monster against the lowest member): without that, near-level spots read dangerous for being near level. The bar:
beside deaths several times the expected in both runs, on about a tenth of the claims at most, and a fair part of the
beside deaths of other monsters. Rows three to six are read without the FeedableBeast, day and night and Tomb spots.
No leader claimed a spot with neighbors and no aggressive monster of its own.

On all spots, a neighbor above the lowest member minus 15 does separate: 24 beside deaths against 0.6 expected at
night and 9 against 0.8 by day, deaths of any kind 119 against 51 and 41 against 17. It misses the bar on its
share, 19.9 % of the claims at night and 18.5 % by day, and most of its beside deaths are at the FeedableBeast, day
and night and Tomb spots (row three is what is left without them).

| reading of the held spot | share of claims (night / day) | beside deaths, seen / expected: night | day | why not |
| --- | --- | --- | --- | --- |
| keeps aggressive FeedableBeasts (38 rune06 spots) | 7.7 % / 3.1 % | 12 / 5.1 | 4 / 0.6 | deaths of any kind are not clearly higher: 43 / 50, 12 / 7 |
| day or night maker | 2.9 % / 1.0 % | 6 / 1.4 | 2 / 0.2 | the twin's monsters; all bots' stays show no excess |
| a neighbor above the lowest member minus 15 | 11 % / 14 % | 2 / 0.4 | 2 / 0.3 | 2 deaths a run once those spots are set aside |
| more than 3 neighbors | 24 % / 24 % | 2 / 1.7 | 2 / 1.4 | no excess |
| neighbors over half of the pack | 17 % / 15 % | 4 / 0.7 | 1 / 0.9 | weak, not in both runs |
| more than 1 neighbor private | 7.8 % / 14 % | 5 / 0.1 | 5 / 0.1 | all at `oren28` and `oren21`: without them 0 / 0.1 in both runs |
| an aggressive quest-id monster in reach, outside the Imperial Tomb | 3.1 % / 4.0 % | 0 / 0.7 | 0 / 0.6 | no excess |

The one place that does separate is the Imperial Tomb (`aden09_2518`): four spots have an Imperial Gravekeeper
within reach, 8 and 7 leader claims with 6 and 4 beside deaths. The server's script calls the killing Slaves
when the Gravekeeper is hit, so no reading of the spawnlist's monsters sees them. It is its own issue
(#1628), with every bot's deaths there.

The deaths of any kind at "more than 1 neighbor private" are also high: 44 against 9.8 expected at night, 20 against
8.2 by day; without `oren28` and `oren21` 31 against 6.1 and 12 against 4.8. They give no rule. Without those camps
the sample holds no beside death of another monster there; outside the sample the night run has three, to neighbors
(`dion13_2122_06` once, `aden03_2417` spots twice), the day run none. Without the camps and the spots whose own
monsters have escorts, the leaders' excess stays (11 against 2.6 at night, 10 against 2.9 by day, on 50 and 43
claims), but 18 of the 21 leader deaths with such a spot held at night, and 11 of 13 by day, are over 1,000 from it,
so not beside it, and all bots' stays there are near the matched stays (20 against 18 at night, 18 against 13 by
day).

So no rule changes. The claims kept after three refusals and the crowded walks are answered by #1625 and #1620;
the next run with them says what is left beside the spot. Two things seen on the way and not studied: the
spots whose own monsters have escorts kill 2.2 to 2.7 times as often as matched stays (all bots, 13 to 14 % of
stays; on #1572, read below), and `npc_of_spot` overstates the deaths off the spot by the escorts (#1626).

### Escort spots (#1572): a bot alone pays more for a death there

The claim: spots whose aggressive monsters have escorts (`Spot.Minions`, 668 of 6,380 spots) kill 2.2 to 2.7
times as often as stays matched by brain, solo or party, bot level and spot level gap. The runs are the two of
the section above: the night run e99e52e (2,123 of 16,525 stays at such a spot, 13 %, 717 deaths) and the day
run 00e21c3 (959 of 6,955, 14 %, 375 deaths). With the gap taken exactly (the spot's highest monster against
the bot) the same match expects 421 and 241 deaths, against 706 and 362 seen on the stays it matches: an excess
again, but smaller than the comment's (263 and 173 expected), whose key was not found. A level gap does not fix
the odds, and the model already rates these spots much thinner. Below, stays with the model's terms and not beside,
solo unless said; "plain" is a spot with no escort.

**What the fight model said** (medians; no stay was under its margin of 1.5 to 3):

| stays (night / day) | kill s | die s | die/kill |
| --- | --- | --- | --- |
| died, escort spot (667 / 360) | 15 / 16 | 71 / 80 | 4.3 / 4.5 |
| died, plain (1,811 / 1,095) | 26 / 28 | 132 / 153 | 4.6 / 5.2 |
| lived, escort spot (1,067 / 466) | 15 / 15 | 118 / 124 | 6.7 / 7.6 |
| lived, plain (9,683 / 3,982) | 14 / 14 | 331 / 332 | 19.2 / 18.5 |

All solo stays together, an escort spot's die/kill is 5.6 / 5.8 at the median and a plain one's 14.8 / 13.4.

**What the server does.** A hit, an offensive skill or aggression on any member calls the whole group, with no
range (`propagatePartyAttacked`: the attacked one, its master, every live private; each takes the attacker as a
target). Most such masters here have three escorts (Timak Troop Leader in `oren28`, Connabi in `oren22`, the
Dion lords); at the `schuttgart11` spots the Vagabond has three and the other monster none. A dead escort is back
after 1,200 s (`oren`), or stays dead until its master respawns (Dion, `schuttgart11`). A new master has all of
them, the Timak Troop Leader after the first hits it takes (`SummonPrivateRate` 50). The bot takes the nearest
monster of the territory, master or escort (`mayFarm` reads no id), after its attackers: either calls the group,
and the logs do not record the first target. Of the deaths `ui.log` notes such a spot on (1,074 / 567), the last
monster to attack (`last_attacker_npc`) is an escort at 63 % / 59 % and a master at 23 % / 22 %.

**What the model counts.** The same group: `ReadMean` adds every escort's damage to the mean of the threats, so
with no neighbor the whole group hits at once (neighbors dilute it). The kill time is the master's alone.

**Per kill and per lifetime.**

- HP lost a combat second times the model's die seconds, escort over plain at the same class and 5-level band:
  0.93 / 0.91. An escort spot takes no more from a bot a second than its odds say.
- Deaths per kill at the same die/kill (buckets at 4, 8, 16, 30): 1.02 and 0.78 times a plain spot's at night
  (new and present brain), 0.77 and 0.77 by day.
- Deaths per model lifetime of combat (combat seconds over die seconds) at the same die/kill: 0.97 times a plain
  spot's at night and 0.82 by day. The figure depends on the match: against plain stays with kills of 20 s or less
  alone it is 1.30 at night (bootstrap by spot 1.14 to 1.52) and 1.00 by day.
- Deaths per combat second at the same die/kill are higher, 1.81 and 1.30 times at night (new, present) and 1.14
  and 1.28 by day: a shorter kill at the same die/kill is fewer die seconds.

**An hour is where the price is wrong.** The price of a death is deaths an hour, `14 * kill/die` (`spots/pay.go`).
Against it, on the same stays:

| deaths seen / priced | escort | plain |
| --- | --- | --- |
| night | 667 / 498 = 1.34 | 1,811 / 2,424 = 0.75 |
| day | 360 / 241 = 1.49 | 1,095 / 1,027 = 1.07 |

It holds in each brain (new 1.24 against 0.68 and 1.45 against 1.09) and without the three camp groups below
(1.31 and 1.48). The group comes to the bot: at die/kill 3 to 8 it is in combat 44 to 49 % of the time, against
27 to 37 % at plain spots of kills of 20 s or less.

**What such a spot yields**, against plain stays of the same die/kill and level band: 2.51 / 2.00 times the exp
an hour and 0.69 / 0.79 times the adena, so per death 1.70 / 1.72 times the exp and 0.47 / 0.67 times the adena.
Against the model's own worth (the master's drops alone, the server's rates) the stays take 0.49 / 0.46 of the
adena where plain spots take 0.58 / 0.54. So the worth does not under-credit their adena; it counts no exp, so it
does not see the exp they give.

**The rule** (`deathsAtRatioOneEscorted`): at a spot with `Minions` a bot alone is priced at `19 * kill/die`
deaths an hour in place of 14, so such a spot pays nothing at 4.75 kills or fewer in place of 3.5. 19 is the
night's 1.34, the lower of the two; on the day it prices 327 deaths against 360 seen, where 14 prices 241. A
party keeps 14: deaths per kill at the same die/kill are 0.72 and 1.29 times a plain spot's at night, 0.58 and
0.13 by day, on 50 and 15 died stays. The present brain has no price of a death and is not changed, nor is the
fight model.

**Replay** (`TestReplayEscortPrice`: every solo stay of both runs, 13,155 and 5,858 picks, without and with the
price). Predicted deaths are the same run's by die/kill, spots with escorts apart. The runs' bots were told
currency rate 1. "Moved" are the picks the price changes; deaths, adena and exp
"at the spots" are what the run's stays at the picked spots had, an hour.

| currency 1, night / day | picks with escorts | moved | predicted deaths an hour | at the spots: deaths | adena M | exp M |
| --- | --- | --- | --- | --- | --- | --- |
| plain pick, all | 2,892 to 2,165 / 1,367 to 1,019 | 1,134 / 550 | 0.67 to 0.61 / 0.94 to 0.87 | 0.90 to 0.88 / 1.40 to 1.34 | 2.33 to 2.37 / 2.06 to 2.04 | 2.45 to 2.47 / 2.10 to 2.08 |
| plain pick, moved | 1,134 to 407 / 550 to 202 | | 1.05 to 0.32 / 1.32 to 0.57 | 1.57 to 1.40 / 3.37 to 1.98 | 1.23 to 1.92 / 2.12 to 1.81 | 1.34 to 1.69 / 1.79 to 1.38 |
| demand pick, all | 1,743 to 1,727 / 845 to 838 | 113 / 50 | 1.69 to 1.69 / 2.25 to 2.26 | 1.22 to 1.24 / 1.83 to 1.85 | 2.02 to 2.02 / 1.81 to 1.81 | 1.96 to 2.02 / 1.54 to 1.54 |
| demand pick, moved | 113 to 97 / 50 to 43 | | 4.10 to 4.01 / 4.41 to 4.64 | 4.14 to 3.53 / 3.62 to 4.86 | 2.64 to 2.69 / 2.84 to 2.50 | 4.20 to 7.87 / 2.31 to 2.27 |

- The picks with no spot are the same count in every 10-level band, with and without: no band is emptied.
- The model's adena net of deaths, priced with the escorts in both, goes from 0.060 to 0.064 M / 0.059 to 0.063 M
  on the moved plain picks and does not move on all picks.
- By day the moved plain picks lose 14 % of the adena and 23 % of the exp of their spots for 41 % fewer deaths;
  by night they gain both. Exp is what the move can cost: the pick does not see it.
- At the server's currency rate (1000) the plain pick moves 998 and 520 picks the same way: deaths at the spots
  2.02 to 0.86 and 3.67 to 2.06, adena 1.32 to 2.75 M and 2.03 to 1.63 M, exp 1.75 to 2.27 M and 1.69 to 1.37 M.
- **The demand pick hardly moves** (under 1 % of picks; why was not studied). It is the path most picks of a bot
  with wants take in the replay, so a run will show less than the plain pick does.

**Counting the group more in the margin** was not built. Asking the bot to last the group as it is killed one by
one (die seconds cut by (group + 1) / 2, 2.5 with three escorts) predicts 1,324 deaths against 667 seen at night
and 624 against 360 by day. Smaller cuts fit: 1.25 predicts 614 and 295, 1.5 predicts 761 and 367, so the deaths
seen lie between the two in both runs. But a cut moves the fit itself, which refuses spots and reaches parties,
the earning mode and the demand hunt; the price moves only the order among the spots a bot may take.

**Camps.** The excess an hour is spread over the camps (the ten worst carry 133 of 285 night deaths over the level
match). Per kill against die/kill (night / day) these are under a plain spot: Timak `oren28` 0.88 / 0.80, Dion
0.55 / 0.56, `oren22` 0.55 / 0.65. Three groups are over it in both runs, and no rule of their own is built on
them: `schuttgart11` (monsters 22025 and 22028) 3.66 / 1.45 on 62 / 41 stays, master 20763 1.86 / 1.11 on
398 / 222, master 22080 2.50 / 2.08 on 25 / 10. The first two also take 1.3 to 1.7 times as much HP a model die
second as plain spots. Why was not studied; the model reads monsters' melee only.

The next run says whether such spots still kill at the matched rate.

## Spots the new brain leaves out, and the Gravekeeper (#1539, #1633, #1628)

Two places where the pick offered a spot no rule of the model could price. Read on the night run of
build e99e52e (2026-12-27 21:00 to 12-28 07:30) and on the owner's geodata and datapack. Both changes
are the new brain's alone; the present brain picks as before.

| left out | spots (of 6,262) | monster levels | in the night run |
| --- | --- | --- | --- |
| behind the Wild Beast Reserve's siege gates (`rune07_azit2115_21`..`_25`) | 5 | 65-69 | 522 deaths holding one (220 bots), 480 stays with 142 kills and 189 deaths |
| behind the Bandit Stronghold's gates (`banditsagit_2217`) | 25 | 60 | no claim |
| behind the Fortress of the Dead's gates (`rune11_2117_11`..`_13`) | 3 | 70-73 | no claim |

The 25 Stronghold spots and the 3 Fortress spots spawn only during their hall's siege (`spawnTime`
`agit_*`), so no monster stands there outside it either way. Since #1639 `datapack.Datapack.Spots` takes
no maker with a spawn time, for both brains and the route risk: 72 spots of the shipped datapack (6,380
to 6,308 before the dry ones), the Stronghold's 25 and its 10 `banditsagit_2217_02m*`, the Fortress's 3
and 10 more `rune11_2117`, and 24 others of clan halls and Cruma's door.

No level loses its spots. Spots holding a monster of the level, before and after: 60: 248 to 223, 65:
272 to 267, 66: 207 to 202, 67: 276 to 271, 68: 260 to 255, 69: 265 to 260, 70: 355 to 353, 71: 295
to 293, 72: 408 to 406, 73: 380 to 377; the others are unchanged.

The Reserve: how a route leads in and none out is `docs/navigation.md`, "Spots behind siege gates".
The 570 deaths on the way of #1539 end with the trips to these spots; the same route risk at other
destinations past the `rune06_2115` makers is not changed.

The Imperial Tomb: **the Slaves themselves start the fight**, so the four spots about the Gravekeeper are
left out (`aden09_2518_09m1`, `_10m1`, `_20m1`, `_21m1`, monster levels 51-52). #1638 first left none out:
it had the new brain pick no fight with a monster that calls more when hit (`datapack.CallsHelpers`). The
night run of build ba0b716 (12-28 21:00 to 12-29 07:31) showed that this was not enough: 125 deaths holding
one of the four (132 the night before), 91 of them to a Slave or the Gravekeeper. From the server's code:

- The Gravekeeper (27181) binds no see-creature hook, so it notices no player by sight, whatever its aggro
  range of 1,000 says. It calls four Slaves (27180) at 80, 40 and 20 % of its HP, with no despawn time.
- A Slave is `aggressive_immediate`: it attacks every player it sees in its territory. When the Gravekeeper
  dies the server lets its Slaves go, and a let-go private counts as in its territory anywhere
  (`model/actor/npc/party_links.go`). So a Slave once called stands until a player kills it.
- A Slave hit within clan range turns the Gravekeeper on the hitter, and a bot that answers it brings it
  down to the next call (an inference: the log does not say how many Slaves stand at a time).

Who hit the Gravekeeper first is not in the log, which has no line for a target choice. The first death to a
Slave came at 21:03:09, three minutes into the run; Slaves called before the run may account for it (not
proven).

So the new brain farms no spot on a helper caller's ground (`Spot.HelperCaller`): one with a place within
the caller's aggro range of a territory where a maker spawns it, in the plane and in height. The reading
takes the caller's template from the server's script and its ground from the spawnlist
(`aden01_qm2518_01m1`, `_02m1`); no spot is named. The next spots are over 1,400 from that ground
(`14m1`, `12m1`), so the distance does not decide which four. No level loses all its spots: with the default
persona's window the levels 52 to 55 keep 458 of 462, 413 of 417, 368 of 372 and 367 of 371, and the other
levels are unchanged. The rule of #1638 stays for the places a bot can still meet the Gravekeeper without
such a spot: a go order, and a party's pull about a leader that stands there.

Not covered: Slaves wander from that ground. In night 5 another 41 deaths to a Slave or the Gravekeeper had
no spot held and 14 held another spot (6 of them `14m1`).

## The golem mines: a demand claim read one attacker at a time (#1659; new brain)

The spots `schuttgart14_2214_*` (31 makers, golems, ants and spiders of level 46 to 51) took a fifth of
all deaths of run ba0b716 (night 5, 12-28 21:00 to 07:31) and of the run before (e99e52e, night 4, of
which the new brain's half is counted here). The dead were level 65 to 69, on solo demand claims.

**The cause: the monsters of the neighbor makers attack too, and the fit reads one.** The solo fit of a
lower spot (`lowerFits`) reads the mean of the pack (`charmodel.ReadMean`): the bot lasts against the
mean damage of one monster. A bot at a golem spot has about 4 aggressive monsters of its own maker and
7.65 of the neighbor makers about it (medians of `Spot.OwnShare` and `Spot.NeighborCount`; 1.84
neighbors at `aden25_2418`, 2.17 at `schuttgart11_2313`). The log holds neither the attackers at once
nor the skill hits, so the cause is read from the neighbor count and from the death rates by the reading
(below). What the log does hold of a death does not set the golems apart: two or more HP drops in the
last 2 s of `hp_trail` are 86 % of the golem deaths (night 5; 91 % on night 4) against 80 % (80 %) at
`aden25_2418`, 96 % (97 %) at `schuttgart11_2313` and 84 % (85 %) at all other spots, and the
`outnumbered` rule is on 45 % (48 %) against 44 % (46 %) and 42 % (45 %) at the two.

| Deaths at `schuttgart14_2214`, new brain | night 4 | night 5 |
| --- | --- | --- |
| all (`bot: died` with such a `spot`) | 262 | 771 |
| before a stay record opened (not yet at the claim point) | 174 | 521 |
| inside a territory of one of the 31 makers | 244 | 724 |
| killed by a template of the family | 260 | 766 |
| on a spot `ReadAdded` refuses for the dead bot's class and level | 229 (87 %) | 632 (82 %) |

The issue's 5.5 deaths an hour counts the deaths inside stay records only, so the place is worse than
that: two deaths of three came before a stay opened.

**The measure that separates.** Deaths an hour of the solo stays at lower spots (`outcomes.jsonl`), by
whether `ReadAdded` refuses the spot for the stay's class and level (the replay's reference gear, no
potions):

| Lower stays | night 4 | night 5 |
| --- | --- | --- |
| golem spots, refused | 7.14 (133 stays) | 7.41 (372) |
| golem spots, kept | 1.88 (56) | 3.14 (232) |
| every other spot, refused | 2.57 (1,467) | 2.42 (2,022) |
| every other spot, kept | 0.34 (4,904) | 0.32 (9,562) |

The stays' own model terms in place of the reference gear's (the recorded die/kill times the replay's
`ReadAdded` over mean) separate the same way: 3.04 against 0.26 and 2.60 against 0.25 away from the
golems.

**The rule.** `DemandCands` takes a lower spot only where `DemandFits` passes it, with the demand near
the bot's level or not, and `claimLower` ranks the spots the reading fails after the ones it passes,
within a lower trip's tier, and claims them so: a passing spot is shared, under its cap or past it,
before a failing one of that tier is taken in the same way (a failing spot with room still goes before a
passing one past its cap). The second is a preference and no refusal: the claim is a fallback, and a
bot with only such spots in reach still takes one. In the replay of night 5 the demand rule alone sent
52 of 3,564 picks through `claimLower` to a spot the reading fails (2 without it), none of them a golem
spot. The reading is priced once a claim (the pick's memo); a held demand spot is not read again, but by
a bot that takes its demand near its level, as before (#1613).

**What it changes elsewhere.** The reading refuses spots of 58 of the 110 spot families with lower stays
on night 5 (49 of 97 on night 4). The largest by refused hours, deaths an hour refused (night 4, night
5): `schuttgart16_2214` 4.28, 1.90; `oren21_2220` 2.46, 1.60; `oren28_2219` 5.49, 6.53;
`innadril04` 1.13, 1.54; `aden25_2418` 1.26, 1.45; `aden22_2519` 2.46, 3.75; `schuttgart11_2313` 3.09,
2.22. Not all of it is right: `giran17_2322` refused 19 and 14 hours with no death.

**What it takes away.** Counted over the class and level of every solo lower stay of each run (276 rows on
night 5, 235 on night 4), with no distance limit:

- Each row keeps about 70 % of its lower spots holding a want's source (0.65 to 0.72 by five levels), and
  no row is left with none.
- All 31 golem makers still pass some row, so the only sources of Recipe: Dwarven Hammer (8318, golem
  22055) and Recipe: Pa'agrian Sword (8296, golem 22052) stay claimed, by fewer bots: row and spot pairs
  3,068 to 719 and 1,976 to 615 on night 5.
- Some wanted items (the items the runs' bots claimed spots for) have no lower spot left for any row, so
  no solo demand claim of those bots hunts them: 1808, 3036, 3957, 5350 and 6329 of 567 on night 5;
  1808, 3036, 3957, 4166, 4195, 4198, 8308, 8321 and 8329 of 446 on night 4. Each still drops from
  monsters of level 52 to 80 at 4 to 142 spots, farmed by bots of their level.

**Left.** The golem spots the reading passes still killed 3.14 (night 5) and 1.88 (night 4) times an hour
in the recorded stays: the place is not safe, only less deadly. Potions left and buffs are in no log.

### The golem mines, two runs later (#1660; no rule changed)

Nights 6 (build 1d1635a, 12-29 23:11 to 07:31) and 7 (db26cd5, 12-30 21:00 to 07:31) ran the rule
above. `TestReplayGolem` (`replay_golem_test.go`) measures nights 5, 6 and 7 the same way. A **solo**
stay is one of a bot in no party and not beside a spot. The **matched** spots are the solo stays of every
other spot but `godard04_2416`, weighted to the golem stays' hours by class and 5 levels (all hours
matched). A death **outside a stay** is a `bot: died` line at a golem spot with no stay record to hold
it (the lines less the stays' deaths), the definition of the table above; most are on the way there.

| `schuttgart14_2214` | night 5 | night 6 | night 7 |
| --- | --- | --- | --- |
| solo stays, hours | 604, 45.9 | 150, 16.6 | 270, 25.1 |
| deaths an hour of them (95 %) | 5.45 (4.80-6.17) | 2.40 (1.72-3.27) | 2.95 (2.31-3.70) |
| party stays | 0 | 0 | 1, 0 h |
| exp, adena an hour | 2.20M, 2.30M | 1.85M, 2.48M | 2.44M, 2.28M |
| matched spots: deaths, exp, adena an hour | 0.60, 1.56M, 1.53M | 0.38, 1.60M, 1.60M | 0.47, 1.68M, 1.61M |
| `bot: died` lines: in a stay, outside one | 250, 521 (68 %) | 40, 59 (60 %) | 74, 42 (36 %) |
| the same share outside a stay at all other spots | 45 % | 62 % | 41 % |

**The rule did what its replay said.** The golem stays the reading passed died 3.14 times an hour on night 5
(232 stays, reference gear, 2.43-3.99); with the rule live they died 2.40 and 2.95, inside or overlapping
that interval and each other's. Almost every golem stay is a demand claim: 594 of 604, 147 of 150 and
248 of 270. On nights 6 and 7 these passed the reading; night 5 ran before it, and its replay refuses
366 of the 594 by reference gear, 376 by the stays' own terms. Night 7's others are 7 of the
`claimLower` fallback (0.5 h, 5 deaths), 10 of bots whose own level fits the golems, which no demand
reading judges (0.1 h, 6 deaths), and 5 with no claim line.

**Why no rule that exists refused them.**

- **The neighbor reading** refuses a lower demand claim only, and passed these. Judged again by the
  stay's own recorded die/kill times the replay's reading over mean, it would refuse 11 of night 6's 147
  and 7 of night 7's 248 demand stays; by the replay's reference gear 16 and 60, which the live reading,
  on the bot's own stats, passed.
- **The fleet death bar** (#1564) bars no golem maker on any of the three nights, replayed with the
  registry's own record. The evidence is thin by maker: 13, 3 and 4 of the 31 ever had 10 deaths of 3
  bots and 10 stays in one window. And those never fell to 0.15 kills a death: the lowest were 0.2, 2.0
  and 3.4. (The replayed bar bars one spot, `aden08_2319_29m1` on night 7, the one bar line the three
  logs hold.)
- **The death breaker** holds one bot, not a spot: 79, 0 and 4 of the 180, 62 and 68 bots that died
  there died three times there within 2 hours.
- **The worth with deaths priced in** (#1572) ranks and refuses nothing, and it prices by the mean
  reading, which cannot tell these spots apart. At the same recorded die/kill the golem lower stays died
  2.4 to 7 times as often as the other lower stays:

  | die/kill, deaths an hour | night 5 | night 6 | night 7 |
  | --- | --- | --- | --- |
  | 3.5 to 8: implied by the price at golem stays | 2.56 | 2.62 | 2.58 |
  | recorded, golem / other lower | 5.89 / 1.65 | 2.22 / 0.91 | 2.84 / 1.00 |
  | 8 to 16: implied by the price at golem stays | 1.43 | 1.35 | 1.27 |
  | recorded, golem / other lower | 4.27 / 0.59 | 2.63 / 0.46 | 2.60 / 0.46 |

- **The spot table** (FE3b) does price measured deaths, and was off (no `-spot-table`).

**What a death takes, measured.** A route line names its account, so the line a stay was claimed by
gives the stay its bot: 15,789 of 15,979 stays, 9,110 of 9,186 and 15,626 of 15,767 (521, 329 and 607
of them with a second bot's line in reach). For each `bot: died` line of a bot at the spot of its own
last claim (742 of 771, 93 of 99 and 115 of 116 at the golems), the seconds to that bot's next stay at
any spot, or to its next death if that comes first:

| seconds: quartiles; mean with each capped at 1 h | night 5 | night 6 | night 7 |
| --- | --- | --- | --- |
| after a golem death | 464/672/1,002; 928 | 548/791/1,815; 1,375 | 529/714/1,560; 1,206 |
| after a death at other spots, same class and level | 300/627/1,320; 1,039 | 563/1,102/3,125; 1,628 | 478/766/1,431; 1,125 |
| after a stay with no death, other spots | 436/1,152/1,854; 1,371 | 542/1,314/2,043; 1,477 | 444/1,102/1,940; 1,390 |

The gap holds more than the death: the walk back, the buffs and any errand the bot ran before it farmed
again. A stay that ends with no death is followed by a gap of the same order or longer (third row), so
the gap is what a bot is away after a death, an upper bound of what the death adds; by how much less,
the record does not say. The stays' exp holds no death penalty either (none of the 1,023 new brain
stays with a death and no kill has negative exp), which flatters the golems by exp.

The golem stays die 6 to 9 times as often as the matched ones and pay more an hour of stay, in exp and
in adena, on each night. The seconds a death may take before the golem spots pay less than the matched
ones, by exp and by adena an hour of stays plus deaths:

| break-even seconds a death, exp / adena | night 5 | night 6 | night 7 |
| --- | --- | --- | --- |
| counting the stays' deaths | 325 / 397 | 284 / 1,088 | 715 / 655 |
| counting the deaths outside a stay too (the others' at their night's ratio, not matched) | 98 / 119 | 116 / 449 | 469 / 429 |

With the deaths outside a stay counted, every break-even is under the lower quartile of the golem gaps.
And an hour of play, each death at the capped mean of its row above:

| exp / adena an hour of play, golem against matched | night 5 | night 6 | night 7 |
| --- | --- | --- | --- |
| stays' deaths | 0.92M/0.95M against 1.33M/1.30M | 0.97M/1.29M against 1.37M/1.37M | 1.23M/1.15M against 1.47M/1.41M |
| all deaths | 0.41M/0.43M against 1.18M/1.16M | 0.57M/0.76M against 1.11M/1.11M | 0.96M/0.90M against 1.35M/1.29M |

At the median in place of the capped mean the golems still pay less in every cell with all deaths
counted; with the stays' deaths alone they do on night 5, are about even on night 7 and take more adena
on night 6. The 900 s in use (`defaultDeathSeconds`) lies between the medians and the capped means.

**So the golem mine spots should have been refused**: on this record they paid less an hour of play than
the spots the same bots could farm, unless a death costs far less than the time a bot is away after it,
and no rule that exists refused them.

**The candidate rules**, on the solo stays each would have judged (the reading by the stays' own terms;
reference gear gives the same order). "Kept" is the golem hours the rule leaves and their deaths an hour,
"elsewhere" the hours it refuses at other spots and their deaths an hour, with those of the kept stays of
the same class and level in brackets. The die/kill floor was replayed and dropped (#1737).

| rule | night 5 | night 6 | night 7 |
| --- | --- | --- | --- |
| a. the reading refuses in `claimLower` too: kept | 19.7 h, 2.64 | 16.2 h, 2.09 | 24.1 h, 2.58 |
| elsewhere | 280 h, 2.58 (0.24) | 12 h, 0.67 (0.35) | 16 h, 1.94 (0.35) |
| b. demand claim at 1.25 times the reading's bar: kept | 16.2 h, 2.22 | 12.1 h, 1.57 | 19.6 h, 2.09 |
| elsewhere | 351 h, 2.20 (0.21) | 97 h, 1.11 (0.30) | 142 h, 0.97 (0.28) |
| b. at 1.5 times: kept | 13.5 h, 1.78 | 9.9 h, 1.31 | 16.3 h, 1.84 |
| elsewhere | 439 h, 1.91 (0.18) | 169 h, 0.91 (0.26) | 277 h, 0.86 (0.24) |
| b. at 2 times: kept | 10.0 h, 0.90 | 5.0 h, 0.40 | 9.1 h, 1.10 |
| elsewhere | 606 h, 1.54 (0.13) | 290 h, 0.71 (0.20) | 476 h, 0.80 (0.17) |
| c. maker bar, 3 deaths a stay hour: kept | 30.0 h, 4.81 | 13.9 h, 2.23 | 20.6 h, 3.01 |
| elsewhere | 14 h, 5.89 (0.75) | 3 h, 5.68 (0.32) | 6 h, 3.35 (0.42) |
| c. family bar, 3 deaths a stay hour: kept | 2.0 h, 6.42 | 1.5 h, 3.23 | 6.7 h, 3.14 |
| elsewhere | 124 h, 3.41 (0.45) | 145 h, 0.66 (0.40) | 42 h, 2.88 (0.49) |

(The bars read only the events before each stay; their thresholds were 2 and 3 deaths a stay hour, or 15
kills a death, with the same picture.)

- **a** adds next to nothing with the rule live (nights 6 and 7), and `claimLower` is the fallback: a
  bot with no other spot would have none, which the record cannot count.
- **b** is the only one that thins the golem deaths: on nights 6 and 7 from 2.09 and 2.73 an hour at the
  bar as it is to 0.40 and 1.10 at twice it, which also refuses 30 % of the other spots' lower hours.
  What it refuses elsewhere dies more than what it keeps. By the hour of stay it pays about as much;
  by the hour of play, less (below).
- **c by maker** sees too little: the golem hours it leaves (14 and 21 h on nights 6 and 7) still die 2.23
  and 3.01 times an hour. **By family** it takes most golem hours, and with them 42 to 215 hours elsewhere
  (night 6 at 3 deaths a stay hour: 145 hours at 0.66 deaths an hour).

The same rules **by the hour of play** (stays plus deaths, a golem death at the golem capped mean, any
other at the others'), exp / adena in millions, with the kept stays at other spots of the same class and
level in brackets:

| rule | night 5 | night 6 | night 7 |
| --- | --- | --- | --- |
| a: refused elsewhere | 0.91/0.99 (1.71/1.44) | 1.92/0.95 (1.73/1.42) | 2.48/1.07 (2.55/1.62) |
| b at 1.25: refused elsewhere | 1.13/1.05 (1.78/1.45) | 1.47/1.20 (2.15/1.50) | 2.18/1.48 (2.19/1.50) |
| b at 1.5: refused elsewhere | 1.28/1.12 (1.88/1.48) | 1.62/1.31 (2.17/1.50) | 1.93/1.44 (2.26/1.53) |
| b at 2: refused elsewhere | 1.50/1.21 (2.06/1.49) | 1.99/1.38 (2.23/1.53) | 2.26/1.46 (2.40/1.55) |
| c family bar: refused elsewhere | 1.84/1.12 (2.29/1.52) | 1.60/1.33 (1.83/1.44) | 1.42/1.42 (2.57/1.63) |
| b at 1.5: golems kept | 1.00/1.26 (1.38/1.50) | 0.83/1.08 (1.33/1.41) | 0.82/0.95 (1.25/1.33) |
| b at 2: golems kept | 1.38/1.80 (1.43/1.49) | 1.63/2.13 (1.47/1.43) | 1.12/1.38 (1.35/1.39) |

So by the hour of play what **b** refuses elsewhere mostly pays less than what it keeps. The golem hours
it keeps depend on the gear the reading is judged with: by the stays' own terms (the table) they still pay
less than the others below twice the bar; by reference gear they pay more than the others at 1.5 times on
all three nights, and less in exp at twice the bar on night 7 (1.18M against 1.49M).

**Refusing too much elsewhere** (the reference gear): of the 57, 41 and 51 families whose lower stays it
refuses (276, 68 and 119 h), 5, 6 and 6 (25, 16 and 19 h) died no more than the stays of the same class and
level it passes. At `giran17_2322` (126, 16 and 34 solo hours; 1, 0 and 3 deaths) it refuses 14.1, 2.7 and
3.4 h by reference gear, with 0, 0 and 2 of those deaths (night 7: 22 stays, 0.59 an hour), and next to
none (under 0.1 h) by the stays' own terms. On nights 6 and 7 bots held it on demand claims (66 of 68 and
107 of 120 stays), so the hours refused there are the stand-in gear's, not the live rule's. What cut its
hours after night 5 the record does not say.

**Recommendation: refuse or price out the golem spots; no rule in this lane.** Refusing more elsewhere
is no longer by itself a mark against a candidate: priced with the measured time, what they refuse mostly
pays less too. What the record cannot say is where the refused bots would go. So replay on the picks, as
#1737 did for the floor: the spot table's price (FE3b), which reads the deaths measured at the spot
itself, and the reading's margin at 1.5 and 2 times the bar (what the golem hours it keeps pay turns on the
margin and on the gear the reading is judged with, above). Potions left, buffs, the attackers at once and the
golems' skills are still in no log.

### The golem mines: the pick replay (#1660; no rule changed)

`TestReplayGolemPick` (`replay_golempick_test.go`) replays the picks of nights 6 and 7 with the two
candidates above: the spot table's price (FE3b) at its default 0.25 h (and at the night's measured time a
death takes, 0.43 and 0.31 h), and the neighbor reading's margin at 1.5 and 2 times its bar, on the demand
claim only. The **control** is the same replay with neither. Every solo stay of the new brain but those at
`godard04_2416` is a pick: 6,537 (986 h) on night 6, 11,194 (1,639 h) on night 7.

**How a pick is replayed.** From the stay's spot, with the run's spots held at the stay's start taken as a
claim would ("free first"; "held left out" gives the same signs on every total below). Every bot hunts the
items the fleet's `hunt: demand spot` lines claimed in the hour before, each at the night's median price.
The demand bar is read by the stay's own recorded die/kill ("own terms"); reference gear is the
sensitivity. The table is fed in time order by the night's solo stays, as `stayFeed` feeds it, and sees no
death outside a stay.

**How both spots are judged.** By the stays and `bot: died` lines of **other** bots within 2 levels, at
least half an hour of stays. The same class alone gives a record for both spots of only 29 to 147 moved
picks (158 with the table at the measured price), and of 0 to 8 golem ones, so the figures are
**class-adjusted**: what every class made at the spot
over what those classes made everywhere, times what the replayed bot's class made everywhere. An hour of
play is given at two costs of a death, `low / high`: the deaths in stay records at the 900 s in use, and
every died line at the measured time (the capped mean; golem 1,375 and 1,206 s, elsewhere 1,543 and
1,124 s on nights 6 and 7). **After the pick** judges by the stays that started after the replayed one,
which the table was not fed.

**What moves.** "Golem" picks are those the control sends to `schuttgart14_2214` (152 and 212).

| | night 6: 1.5x | 2x | table | night 7: 1.5x | 2x | table |
| --- | --- | --- | --- | --- | --- | --- |
| picks moved | 991 | 1,597 | 873 | 1,839 | 2,920 | 1,466 |
| their hours | 159 | 267 | 137 | 265 | 425 | 234 |
| golem picks moved (of them to a golem spot) | 40 (17) | 61 (18) | 16 (7) | 80 (52) | 108 (52) | 57 (36) |
| judged, both spots recorded | 398 | 664 | 436 | 695 | 1,228 | 836 |
| no record: control spot, candidate spot | 492, 442 | 724, 733 | 394, 243 | 903, 840 | 1,274, 1,248 | 494, 300 |

Nearly every move is from one demand spot to another (under 3 % end at an own-level or `claimLower`
spot), and no candidate leaves a pick with no spot.

**All moved picks**, exp in millions an hour of play, control then candidate:

| | night 6: 1.5x | 2x | table | night 7: 1.5x | 2x | table |
| --- | --- | --- | --- | --- | --- | --- |
| whole night, control | 2.26/1.39 | 2.04/1.31 | 1.50/0.98 | 2.10/1.79 | 2.12/1.81 | 2.43/2.12 |
| whole night, candidate | 1.77/1.24 | 2.17/1.64 | 1.60/1.22 | 2.06/1.76 | 1.92/1.67 | 2.91/2.68 |
| after the pick, control | 2.59/1.88 | 1.57/1.19 | 1.85/1.59 | 2.23/1.97 | 2.25/1.98 | 2.53/2.22 |
| after the pick, candidate | 1.91/1.57 | 1.84/1.59 | 1.56/1.34 | 2.38/2.20 | 1.88/1.71 | 2.86/2.69 |
| adena, whole night, control | 1.59/0.98 | 1.67/1.07 | 1.45/0.94 | 1.60/1.37 | 1.56/1.34 | 1.76/1.53 |
| adena, whole night, candidate | 1.53/1.07 | 1.58/1.19 | 1.61/1.23 | 1.61/1.38 | 1.61/1.39 | 1.79/1.65 |
| deaths a stay hour (every died line) | 2.56 to 1.63 | 2.14 to 1.27 | 2.16 to 0.99 | 1.12 to 1.18 | 1.03 to 1.05 | 1.05 to 0.44 |

The table at the measured price moves a few more picks the same way: night 6 1.57/1.04 to 1.62/1.26 (after
the pick 1.85/1.61 to 1.58/1.37), night 7 2.44/2.11 to 2.87/2.64 (2.47/2.17 to 2.80/2.62).

**The golem picks moved**, the same figures:

| exp an hour of play, control to candidate | night 6 | night 7 |
| --- | --- | --- |
| 1.5x, whole night | 1.39/0.73 to 0.79/0.67 | 2.45/1.45 to 1.32/1.11 |
| 1.5x, after the pick | 1.47/0.96 to 0.76/0.68 | 1.09/0.64 to 1.85/1.58 |
| 2x, whole night | 1.17/0.54 to 1.01/0.68 | 1.49/1.01 to 1.32/1.14 |
| 2x, after the pick | 1.43/0.78 to 1.09/0.91 | 0.62/0.48 to 1.34/1.20 |
| table, whole night | 1.10/0.90 to 1.68/1.40 | 1.36/1.02 to 1.45/1.11 |
| table, after the pick | 1.28/1.13 to 2.21/2.10 | 1.18/0.91 to 1.49/1.44 |
| deaths a stay hour (every died line): 1.5x, 2x, table | 3.31 to 1.08, 4.99 to 2.27, 2.07 to 0.89 | 6.10 to 3.92, 5.25 to 2.40, 4.60 to 2.88 |

The golem figures rest on few records: 7 to 67 judged picks a cell.

**What each takes from good spots.** Of the judged moves, the spot the control took paid more exp at both
costs than the candidate's (a good spot given up), less at both (a bad one left), or neither:

| control / candidate / neither | night 6 | night 7 |
| --- | --- | --- |
| 1.5x | 175 / 162 / 61 | 355 / 282 / 58 |
| 2x | 276 / 288 / 100 | 625 / 501 / 102 |
| table | 194 / 199 / 43 | 317 / 466 / 53 |

The picks a candidate leaves where they are paid 1.74 to 1.93 M (night 6) and 2.07 to 2.08 M (night 7) at
the high cost, as much as or more than the control's spots of the moved picks but for the table on night 7
(2.12 M).

**Reference gear** gives the bar no better case: on night 7 both 1.5x and 2x pay less than the control,
whole night and after the pick; on night 6 1.5x pays less whole night and more after it, and 2x is about
even and more.

**Limits.** The control's pick is the stay's own spot for a fifth of the demand claims and another maker of
its family for two fifths more (golem claims: 39 and 42 of 147 on night 6, 68 and 42 of 248 on night 7):
the bot stood elsewhere than the spot when it picked, its own want list is not logged, the persona is
the default one, and no route is asked. The live claim refuses a walk read risky or crowded
(`routeKeeps`) and asks the known risky ones last (`riskyLast`): of the demand claims' `spots: route`
lines, 2,503 of 16,127 answered refused on night 6 (16 %) and 7,070 of 23,126 on night 7 (31 %). So some
spots a candidate takes instead would have been refused; the control is replayed the same way. Moved
bots crowd no spot and feed no table. The class adjustment assumes a spot's edge over others holds across
classes. The two nights are the only repeat, and no interval is given.

**Recommendation: do not raise the reading's bar; the spot table is worth one live night, not a default.**
By the whole night's record 1.5 times gains on neither night, and 2 times gains on night 6 and loses on
night 7 while moving a quarter of all picks' hours; the table pays more on the golem picks on both nights,
but the record it was not fed reverses its total on night 6. The decision needed is the owner's yes to one
night with `-spot-table` (a flag, no code; D66), read on golem deaths and exp an hour against nights 6 and
7, where night-to-night change will hide a small gain.

## The risky walk past the budget (#1690; new brain only)

The 40 town bots (class 52, levels 43 to 49) were the only preset that died more: 255 deaths on night
ba0b716 (420 hours) and 270 on night 1d1635a (332 hours).

### Where the deaths are

Deaths to monsters, by the last kept claim of the account. `walk`: that claim's spot noted, the killer not
of it, within the line's length at 100 units a second plus a minute. `at the spot`: the spot noted,
anything else. `raised`: no claim since a raise. The rest has no claim of its own (members, a spot not
noted).

| level | night ba0b716: walk / at the spot / raised / rest | night 1d1635a |
| --- | --- | --- |
| 40-49 (the town bots and one support) | 64 / 187 / 0 / 6 | 78 / 140 / 43 / 6 |
| 50-59 | 34 / 55 / 3 / 47 | 7 / 10 / 5 / 24 |
| 60-69 | 396 / 1,974 / 100 / 882 | 251 / 768 / 137 / 536 |
| 70 and up | 206 / 893 / 96 / 660 | 187 / 710 / 170 / 593 |

The town bots' deaths by what the claim was:

| town bots | night ba0b716 | 1d1635a |
| --- | --- | --- |
| a walk read risky, kept past the budget (walk and spot) | 72 | 74 |
| a spot of its own level | 93 | 104 |
| a lower spot, riskless | 81 | 32 |
| a crowded walk | 4 | 10 |
| raised where it fell, dead again | 0 | 45 |
| rest | 5 | 5 |

- **Not the level band.** The town bots are all the bots of 40 to 49, so band and preset cannot be told
  apart by counts. Their lower spots are no deadlier than other bands': 0.48 and 0.36 deaths an hour in
  the solo stays against 0.28 to 0.95.
- **Not `ReadAdded`** (#1659): a riskless demand claim of a lower spot, which that reading chooses, ended
  in a death 10 and 6 times in 100 at 40 to 49.
- **Own-level spots** of die/kill 2 to 4 are the largest block at the spot (`oren28_2219`,
  `schuttgart16_2214`). They pay nothing, so which of them a bot takes is the zero-pay order #1688 asks
  the owner about. Not changed (#1572).
- **The raise** is the whole rise of the town bots' count: #1701.
- **The walk.** `demand` claims kept on a walk read risky ended in a death 46 and 42 times in 100.
- **#1695** reads only riskless walks. At most 34 and 26 of the town bots' walk deaths were on one, and it
  does nothing for the 29 and 49 on a risky walk. Its fleet figures are in "The packs under the bot".

### The rule

A risky walk of a `demand` claim past the budget of 3 refusals is not walked when there is something
better (`internal/brain/spots/route_lower.go`):

1. A bot that holds a spot that fits it keeps it (`refused: holds a spot`), and picks again in a minute.
2. Else the pick takes, of the next 4 spots with room in `claimLower`'s order that pay, the first whose
   walk is routed and reads neither risky nor crowded (`refused: for a lower spot`, then
   `kept: safe lower`). It is held as `claimLower` holds one, with no want claimed.
3. With neither, the claim goes on as before (`routeSpare`, then `kept: out of refusals`), so no bot
   loses a spot by the rule.

It plans at most 4 more routes a time, 400 to 700 such claims a night against some 20,000 asks, and keeps
their verdicts.

`pick` claims (spots of the bot's level) are left as they are: replacing them would move bots off zero-pay
spots, which is #1688's question. There is no limit on how far below its level the bot hunts, and no
persona default.

### The replay, all areas

Every risky `demand` claim kept on both nights. The start is the village the server restarts the class at
from the death before the claim, else the spot held before; the stats are the class template's at the
level in grade-typical gear; the wants are the run's; the walks are planned by `Hierarchy.Route`. A spot
is safe as in the rule, with the line's `risk` spot standing for the bot's lessons. Caps and held spots are
not replayed. `reproduced` counts only the claims whose own replayed walk reads risky from that start.
The deaths the replacement would have are taken at the rate of the night's riskless `lower` claims (5.3 %
and 3.8 %).

| night | claims | replayed | refused | deaths among them | replacement | avoided |
| --- | --- | --- | --- | --- | --- | --- |
| ba0b716 | all | 670 | 405 | 175 | 21 | about 150 |
| ba0b716 | reproduced | 480 | 269 | 115 | 14 | about 100 |
| 1d1635a | all | 369 | 256 | 105 | 10 | about 95 |
| 1d1635a | reproduced | 196 | 120 | 45 | 5 | about 40 |
| ba0b716 | town bots | 100 | 5 | 2 | 0 | 2 |
| 1d1635a | town bots | 73 | 21 | 12 | 1 | 11 |

- What it costs in demand claims: 405 of 21,158 and 256 of 15,414.
- By destination (`all`, refused of claims): `oren21_2220` 99 of 256 and 62 of 104, `dion02_2122` 55 of 75
  (night 1d1635a), `schuttgart12_2314` 45 of 50, `schuttgart14_2214` 42 of 45, `aden08_2319` 28 of 31.
- **It does little for the town bots.** Their lower spots that pay mostly lie past the same monsters.
- The replacement is assumed to die as other `lower` claims do; no run has walked one taken this way. A
  later run's `kept: safe lower` lines say it.

## The thin demand claim (#1572, the first minutes; new brain only)

Nights 6 (build 1d1635a) and 7 (build db26cd5), solo stays of the new brain, `godard04_2416` left out
(#1688). An early death is one in a stay of under 5 minutes; a good stay lasts 15 minutes or more with no
death, at a spot with an early death. The claim kind is that of the last `spots: route` line for the spot.

### The early deaths

| night | claim | early deaths | die/kill at arrival, median: early / good | seconds to die, median: early / good |
| --- | --- | --- | --- | --- |
| 7 | demand | 286 | 7.2 / 12.1 | 147 / 181 |
| 7 | pick (own level) | 107 | 2.6 / 3.1 | 103 / 111 |
| 7 | lower | 19 | 4.5 / 11.3 | 188 / 158 |
| 6 | demand | 158 | 6.6 / 11.4 | 149 / 167 |
| 6 | pick (own level) | 50 | 2.7 / 4.1 | 106 / 141 |
| 6 | lower | 4 | 4.2 / 8.0 | 164 / 187 |

- A first death comes 122 and 132 s after arrival at the median, 39 and 36 s at the tenth percentile.
- Warcryers (145 and 63) and Bounty Hunters (70 and 44) lead.
- The `pick` deaths are at the zero-pay own-level spots: which of them a bot takes is #1688's question.

### What the reading misses

- **Several attackers at once.** The mean reading reads one. The HP lost a combat minute, taken over the
  seconds the model gave the bot to die, is 7,364 HP at the median of the early-death demand stays and
  2,255 at that of the good stays at the same spots (8,188 and 2,382 on night 6): about 3 times the damage.
  In the death lines of night 7 (408 joined) the last attacker is another kind of monster than the killer
  in 35 %, the killer is not of the spot in 22 %, and 38 % of the stays had no kill at all.
- **The spot's own pack.** `ReadAdded` counts one monster of it. A demand spot with no neighbor monsters,
  where it adds next to nothing, dies more at the same reading: under 4 kills 3.65 against 1.96 an hour,
  4 to 6 kills 1.94 against 1.08 (night 7).
- **Not the arrival after a death**: none of the 408 came within a minute of the account's last death, 5
  within 5 minutes (2 % of all stays do).
- **Not the level**: stays 30 or more levels over the spot's highest monster die 0.07 and 0.04 an hour.
- **Monsters that call others** do not tell the spots apart: every demand spot of the nights has a clan
  call range.
- **Buffs, HP and MP on arrival** are in no log.

### A floor on the kills: replayed, not built

One change was replayed: a demand claim asks that the mean reading leave the bot N kills before it dies.
The stays it is aimed at, the demand stays under 5 die/kill, are 5 to 7 % of the demand stays and hold 3 in
10 of their deaths (188 of 613 on night 7, 105 of 368 on night 6), though they pass the fit (margin 2) and
`ReadAdded`.

`TestReplayDemandKills` (`internal/brain/spots/replay_demand_test.go`). For each stay the floor refuses,
the pick from the stay's place runs twice, without the floor (the control) and with it, and the spots
other stays hold at the stay's start are taken as a claim takes them. The two picks are judged twice:

- **by the reading:** the night's deaths an hour at the die/kill the picked spot reads. The floor selects on
  this number, so a gain here is close to built in;
- **by the record:** the deaths an hour the night's other solo stays near the bot's level had at the picked
  spot, over the stays where both picks have one. It does not use the reading.

| night | N | refused stays / deaths | saved by the reading, all refused stays | demand claims given up | stays with a record for both picks / hours | deaths there by the record, control to floor | the same stays by the reading |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 7 | 3.5 | 159 / 62 | 22 | 5 | 90 / 10 | 4.6 to 4.2 | 15.7 to 7.8 |
| 7 | 4 | 299 / 98 | 38 | 10 | 168 / 20 | 10.6 to 9.6 | 29.9 to 12.1 |
| 7 | 5 | 660 / 188 | 60 | 17 | 362 / 59 | 28.6 to 23.9 | 62.6 to 28.8 |
| 7 | 6 | 966 / 242 | 77 | 34 | 560 / 91 | 47.3 to 36.1 | 87.6 to 42.3 |
| 7 | 8 | 1650 / 315 | 52 | 112 | 995 / 169 | 85.2 to 62.0 | 131.0 to 73.8 |
| 6 | 3.5 | 77 / 31 | 8 | 3 | 42 / 6 | 2.9 to 1.7 | 8.4 to 4.1 |
| 6 | 4 | 150 / 67 | 15 | 5 | 84 / 12 | 5.5 to 3.3 | 15.8 to 7.8 |
| 6 | 5 | 332 / 105 | 21 | 10 | 170 / 30 | 14.1 to 12.8 | 28.0 to 14.8 |
| 6 | 6 | 514 / 144 | 16 | 22 | 273 / 58 | 29.6 to 36.2 | 45.2 to 27.3 |
| 6 | 8 | 884 / 177 | -21 | 69 | 478 / 102 | 60.2 to 49.2 | 64.7 to 47.6 |

- **The record does not bear the reading out.** At N = 5 it saves 4.7 deaths on night 7 and 1.3 on night 6,
  where the reading says 34 and 13 for the same stays. No N saves clearly by both on both nights: at 8 the
  record saves 23 and 11, but the reading over all refused stays then loses 21 on night 6, and the claims
  given up grow to 112 and 69. So **no floor is built**.
- **Exp and adena** do not decide it: against the control, by the record of the picked spots, exp moves by
  +2M to +40M and adena by -3M to +8M.
- **A cost of the floor:** at N = 5 it also sends 11 stays (night 7) and 9 (night 6) more to a spot of the
  bot's level, the thin demand spot gone from the pick and no lower spot paying.
- **Withdrawn:** this replay first had no control and no held spots, so every death the replay's own pick
  moved away from counted as the floor's (129 and 78 at N = 5).
- **Limits.** Template stats in grade gear scaled to each stay's recorded reading, no walk and no avoided
  spots: the control picks the spot the bot farmed in only 77 of 660 and 34 of 332 stays at N = 5. The
  record mixes classes and gear. Leaving every held spot out changes the figures by less than a death (a
  claim takes a spot no bot holds first). A split run would settle it.
- **Rerun (#1750):** the figures of this subsection are those of main at 5294695, where an unquoted
  `answer=refused` line no longer counts as the claim of a stay. The demand stays went from 10,063 to 10,061
  on night 7 and from 6,130 to 6,132 on night 6; no conclusion changed. The early deaths and "What the reading
  misses" above also go by a stay's claim line: no test prints them, and they were not recomputed.
- **Open on #1572:** the early deaths, the deaths at demand spots over 5 kills (the larger part), and the
  one attacker the reading takes.

## A party's deaths at its own spot (#1738; new brain only)

Nights 6 (build 1d1635a) and 7 (build db26cd5), bots whose last party order is `join` or `lead`,
`godard04_2416` left out (#1688). **At its spot** is within 2,500 of the party leader's open stay, or,
with none open, of the spot the leader last routed to. A **near** spot is one whose highest monster is
at most 8 levels below the leader (`spots-final.json`); hardly any stay is between 4 and 15 levels
below, so the two bands are apart.

### The spot's level is the largest cause

Stays of `outcomes.jsonl` with a party of 2 or more at arrival; the deaths here are the leader's own.

| | night 6 near | night 6 low | night 7 near | night 7 low |
| --- | --- | --- | --- | --- |
| stays | 76 | 1,928 | 188 | 3,156 |
| hours | 11 | 451 | 26 | 889 |
| leader deaths an hour | 3.28 | 0.10 | 3.64 | 0.12 |
| exp an hour of stay | 18.7M | 15.2M | 16.0M | 15.6M |
| kills an hour | 42 | 100 | 36 | 102 |
| model seconds to die, median | 62 | 633 | 68 | 500 |
| model seconds a kill, median | 34 | 6 | 35 | 7 |

Near spots take 148 of 341 (night 6) and 278 of 592 (night 7) deaths of bots at a party's spot. This
is the choice of the spot (`internal/brain/spots/`, #1591), not the party's play.

### The play, with the bands apart

Deaths at an open stay a party hour:

| | night 6 near / low | night 7 near / low |
| --- | --- | --- |
| first minute | 21.7 / 0.07 | 10.8 / 0.04 |
| minutes 1 to 4 | 14.2 / 0.12 | 13.6 / 0.26 |
| minutes 4 to 16 | 6.5 / 0.19 | 6.3 / 0.28 |
| later | 6.0 / 0.18 | 3.5 / 0.16 |
| a healer-class bot in the party | 8.7 / 0.14 | 8.3 / 0.19 |
| none | 10.8 / 0.23 | 6.3 / 0.22 |

- The deaths of the first minutes are the near stays, short because they end in a death. A low spot has
  no early peak, so the logs give no support to waiting longer for all before the first pull.
- At a low spot most deaths are single (74 of 81 episodes on night 6, 177 of 192 on night 7) with no
  mate already dead (83 of 88, 182 of 209).
- The logs hold neither the monsters on the party, nor where the mates stood, nor what the healer
  cast. So no change of the party's play was made; `bot: died` now says them (docs/parties/members.md,
  "The fight in a death record").

## A party's near picks, replayed (#1591; new brain only)

What would a leader's pick take instead of a near spot, and what would that cost? A measurement for an
owner decision: **no rule changed**. `TestReplayPartyNear`
(`internal/brain/spots/replay_party_test.go`), nights 6 and 7, `godard04_2416` left out (#1688). It
skips without a run directory, so CI runs only its helpers' tests.

**In short: a spot 18 or more levels below gives up about nine tenths of the adena.** A leader's stay
at a near spot pays 16 to 19M adena an hour, at a lower spot 1.4 to 1.5M.

**Population.** 264 near stays (the table above), 258 of them joined to the claim that made them (6 fit
more than one leader): 105 leaders, 58 spots, 36.5 stay hours. 253 of the claims are of a band within
the level window (`Below + Above`, 5 levels). For such a band **every spot of the band is near**: a
spot's highest monster is at most 3 levels under the band's top.

**Replay.** Each claim is picked again with the real rule "spot" and the party's hooks on the shipped
datapack and geodata, from where the leader last was, with the places the run's other stays held then
claimed (leaving those spots out altogether gives the same picture). The model is scaled per claim to
what the run recorded at its own spot. **Judge.** An arm's pick is compared with the control's by the
record of **other leaders' party stays** at the two spots, never by the reading a floor selects on; a
spot without half an hour of record is read by all party stays of its gap class at that level.

**How well the control repeats the run.** The run's own spot passes the replay's fit for 195 claims of
258; the control picks it for 119, and finds no spot for 20 where the run had one. At the run's own
spots with another leader's record (27.3 of the 36.5 h) the record reads 2.42 leader deaths an hour
where the claims' own stays had 2.27, so the judge is near the truth there. **It is not elsewhere:**
the other 9.2 h, at spots with no other leader's record, had about 7 deaths an hour (all 36.5 h:
3.53), and the judge reads a pick at such a spot by the near class's average. So the control reads
2.68 deaths an hour where these claims did 3.53, and a near pick at an unrecorded spot, in any arm,
is likely read too safe. Whether those spots are deadlier or their stays only short is not told apart.

### The adena is not a few lucky drops

`TestReplayPartyAdena`, party stays, the leader's own adena:

| | night 6 near | night 6 low | night 7 near | night 7 low |
| --- | --- | --- | --- | --- |
| stays / hours | 76 / 11 | 1,923 / 451 | 188 / 26 | 3,132 / 884 |
| adena of the night's stays (all: 3,448M and 6,736M) | 209M | 652M | 428M | 1,312M |
| adena an hour | 19.1M | 1.4M | 16.2M | 1.5M |
| the middle stay's, an hour | 12.6M | 1.1M | 11.5M | 1.3M |
| an hour without the twentieth of stays with the most | 16.4M | 1.2M | 16.2M | 1.3M |

The cause is the server's drop penalty by level (18 % a level past the monster's level + 5, down to
10 %; `UseDeepBlueDropRules = True` on the live server). Low here is 18 or more levels below.

### The arms

- **control**: the pick as it is.
- **floor K**: a near spot is refused when its pack reading (seconds to die over seconds a kill) is
  under K. A higher margin is the same test. Recorded readings of near claims: p10 1.5, median 2.0,
  p90 2.7.
- **+ lower spots**: when that pick finds nothing, a band within the window also takes spots 18 or more
  levels under the leader (option A of #1373). These lower spots rank by hunt value, then distance:
  `Above = 1000` leaves the band narrow, so the pick never asks the party's exp an hour, by which a
  wide band ranks. Option A on #1373 names that ranking, or preferring a spot 18 or more under; the
  arm does only the second.

Leader's numbers, control's pick -> arm's pick, over the claims where both have a spot. **No spot** is
the claims the control has a spot for and the arm has none; asked again 5, 10 and 15 minutes later
they still have none, so the party would break (`NoSpotFor`).

| arm | adena an hour | adena lost a night (night 6 / 7) | no spot (of 238) | picks near / low | deaths an hour | exp an hour | exp less death loss |
| --- | --- | --- | --- | --- | --- | --- | --- |
| control | 17.1M | - | (20 of 258) | 235 / 2 | 2.68 | 16.4M | 6.1M |
| floor 2.5 | 15.1M -> 16.0M | up to 0.10G / 0.21G | 116 (49 %) | 120 / 2 | 2.27 -> 2.31 | 14.8M -> 15.0M | 7.8M -> 8.3M |
| floor 3 | 14.9M -> 15.5M | up to 0.13G / 0.27G | 147 (62 %) | 89 / 2 | 2.24 -> 2.22 | 14.7M -> 14.2M | 8.4M -> 8.3M |
| floor 4 | 15.3M -> 14.7M | up to 0.15G / 0.32G | 175 (74 %) | 61 / 2 | 2.56 -> 2.63 | 15.9M -> 14.8M | 9.2M -> 8.1M |
| no near spot | too few left | up to 0.21G / 0.42G | 235 (99 %) | 0 / 2 | too few left | | |
| floor 2.5 + lower spots | 17.1M -> **9.7M** | 0.08G / 0.19G | 3 (1 %) | 143 / 110 | 2.67 -> **1.38** | 16.5M -> 16.8M | 6.1M -> 12.8M |
| floor 3 + lower spots | 17.2M -> **8.2M** | 0.10G / 0.23G | 4 (2 %) | 114 / 138 | 2.67 -> **1.14** | 16.5M -> 17.0M | 6.1M -> 13.9M |
| no near spot + lower spots | 17.3M -> **1.7M** | 0.17G / 0.41G | 27 (11 %) | 0 / 229 | 2.65 -> **0.20** | 16.6M -> 17.4M | 5.9M -> 16.9M |

**Adena lost a night** is the leaders' own, against the night's near stays (11 and 26 h): with lower
spots, the arm's difference an hour times those hours; for a floor alone, the share left with no spot
times the near stays' adena, an upper bound, since a broken party's bots farm again afterwards. The
server splits a party's picked adena evenly among the members in range, so the parties (2.9 bots) lose
about three times as much; members' adena is not in any stay.

**In C-grade wants.** On night 7 a C weapon was asked for at up to 6.45M, and the C-grade weapon and
armor wants posted at its end add up to 45M (night 6: 3M; `market-final.json`, `demand`, the `most`
price). The leaders' 0.41G of the last arm is about 60
such weapons, nine times the posted wants; the 0.19G of floor 2.5 + lower spots about 30, four times. No
merchant sells C gear ([crafter market](crafter-market.md)), so adena alone buys none, and whether
these leaders would have bought any is not measured.

90 % intervals of the difference, resampled by leader: deaths -1.84 to -0.83 (floor 2.5 + lower
spots), -2.98 to -2.04 (no near spot + lower spots), -0.22 to +0.28 (floor 2.5 alone); adena -9.7M to
-5.1M and -17.3M to -14.2M for the first two; no exp difference of the three lower-spot arms is
clear of zero. Each floor row has its own control column, since it compares only the claims that keep a
spot. Over only the claims where both spots have their own record (11 to 16 h) the direction is the
same: no near spot + lower spots reads 2.42 -> 0.21 deaths, exp 17.3M -> 21.4M, adena 18.3M -> 2.1M.

**The floor rows are weaker than they look.** Both picks have a record of their own for only 37 of
the 122 claims with a spot in both (floor 2.5), 19 of 91 (floor 3) and 7 of 63 (floor 4). In the rest
at least one pick is read by the near class's average, so their difference says little. On record
alone, control -> floor: 2.5 reads 1.38 -> 1.51 deaths an hour (-0.28 to +0.46) and 13.2M -> 15.3M
adena; 3 reads 1.17 -> 1.09 (-0.15 to +0.03) and 12.7M -> 15.0M; 4 reads 0.98 -> 0.80 (-0.50 to 0.00,
1.2 h) and 9.1M -> 10.8M.

**The arms may still pick `godard04_2416`**, whose stays the record leaves out (the claims stay
without it, #1688): at least 10 of floor 3's 92 picks and 16 of floor 4's 64 (the log names only the
three spots most picked). The judge reads them by the near class's average, although the runs have a
record of that spot: its party stays did 2.58 / 1.93 leader deaths an hour (night 6 / 7; 19.8 and
62.7 h), 11.7M exp and 13.2M / 13.3M adena an hour. The near stays of the other spots had 3.3 to 3.6
deaths, so judged by its own record a floor of 3 or 4 might save some deaths; not judged here.

**Exp less death loss** takes the whole loss of each death (`playerLevels.xml`, `expLossAtDeath` of the
level's span), before any raise gives a part back, so it is the worst case of both columns.

### Why a floor shows no saving

Among near stays of both nights, deaths do not fall as the reading rises (`TestReplayPartyAdena`):

| recorded die / kill | under 1.6 | 1.6 to 2 | 2 to 2.5 | 2.5 to 3 | 3 and over |
| --- | --- | --- | --- | --- | --- |
| hours | 5.7 | 14.2 | 12.1 | 2.7 | 2.7 |
| leader deaths an hour | 3.33 | 3.04 | 3.56 | 5.49 | 4.47 |

As far as this shows, a floor therefore removes parties' only spots without picking safer ones. A
floor on the demand claim's reading showed no saving either
([above](#the-thin-demand-claim-1572-the-first-minutes-new-brain-only)).

### How sure, and what it does not say

- **Sure:** a floor or a higher margin alone leaves half to three quarters of these parties with no
  spot. With no lower spots to fall to, a narrow band has only near spots.
- **At most fairly sure:** it saves no death per hour farmed. This rests on the reading table above,
  whose bins over 2.5 hold 2.7 h each, and on floor rows that are mostly class average and leave out
  the own record of `godard04_2416`, which floor 3 and 4 pick.
- **The judge reads near spots too safe where it has no record:** the run's claims there did about 7
  deaths an hour, and the control reads 2.68 against 3.53. So the near spots' deaths, and what a lower
  spot saves, may be larger than the table says.
- **Fairly sure:** a lower spot takes a party from 2.7 deaths an hour to a fraction, at the same exp and
  far less adena. The record of lower spots is mostly wide bands' (4,262 of 4,380 stays), but the
  narrow bands' own 17 h there read the same (0.12 against 0.10 deaths an hour, 14.8M against 15.3M
  exp, 1.7M against 1.4M adena), and the leader's share of the party's exp is the same as at near spots
  (0.36 against 0.35).
- **Less sure:** the sizes. The replay has class-template gear, no breaker or fleet record and no
  demand hunt; the lower spots are ranked by hunt value, not by the party's exp an hour as most of
  their record was (wide bands), so a rule that ranks by exp would pick others; for 118 of 258
  claims the leader's last place was out of reach (a trip's landing is not
  logged), so the pick starts at the run's spot. Over the other claims the results are the same
  (no near spot + lower spots: 2.47 -> 0.16 deaths, adena 16.9M -> 1.7M).
- Deaths, exp and adena are the **leader's** only. Members' are not in a stay.
- **Scale.** Near claims are 2.6 % of the two nights' party hours and held about 6 % of the fleet's
  adena in stays. Giving all of them up for lower spots would save about 90 leader deaths of 2,355 by
  the judge (about 120 against what the claims did) and lose about 0.6G of 10.2G adena over the two
  nights.

### The options (owner decision)

1. **Leave it.** No adena given up. About 3 to 3.5 leader deaths an hour at near spots, which pay ten
   times a lower spot's adena.
2. **A floor or a higher margin alone.** Costs up to 0.1 to 0.3G a night of leaders' adena and leaves
   half to three quarters of these parties with no spot; for the rest no saving of deaths shows
   (fairly sure).
3. **Refuse some near spots and let the band go lower** (floor 2.5 or 3 with option A of #1373): adena at
   these claims about halves (0.1 to 0.2G a night of the leaders'), deaths about halve, hardly any party
   is left with no spot.
4. **Refuse every near spot and let the band go lower:** gives up nine tenths of the adena these leaders
   make there (0.2 to 0.4G a night, the parties about three times that), for hardly any deaths; one claim
   in nine finds nothing.

Option A of #1373 by itself changes none of these picks: it acts only when nothing of the band passes.
Options 3 and 4 also change #849 ("no other fallback").

## A party far under its leader, replayed (#1745; new brain only)

Why do parties spend 45 to 50 % of their hours 36 or more levels under their leader, and does another
order of the pick change it? A measurement: **no rule changed** (#1745, #1373). `TestReplayPartyDeepLog`,
`TestReplayPartyDeep` and `TestReplayPartyDeepFallback` (`internal/brain/spots/replay_deep*_test.go`),
nights 6 and 7, leaders of level 61 and higher. They skip without a run directory, so CI runs only
their helpers' tests.

**In short: the order overrates far-under spots, because its exp an hour has no time between kills. A
figure with that time cuts the picks 46 or more under by half, but night 6 fails the death bar, so the
order is as it was. Night 8, which had no part in choosing the arms, passes neither that arm nor net
of walk ([below](#night-8-a-third-night)).**

### The split from the logs

Of the hours 36 or more under (239 on night 6, 443 on night 7), 94 % join to the claim that took the
spot. 94 to 95 % of those are the leader's band pick (`kind=pick`; the rest a demand claim), 98 to
99 % a wide band, and all but none under 20 minutes old: these are fresh picks, not spots kept long.
By hours, 62 to 69 % were at a walk of 10,000 to 20,000 units and 9 to 17 % at one longer than
`MaxTravel`.

A claim's walk covered about 91 units of line a second. Deaths on the way, a leader's claim: 0.014 to
0.018 up to 10,000 units, 0.008 to 0.009 from 10,000 to 20,000, 0.035 to 0.054 beyond.

### The cause, by replay

Each claim of a wide band is picked again with the real rule "spot" and the party's hooks, from a
position read from the claim lines around it and the log's places, with the places every other stay
held then claimed. The model is scaled per claim to the run's own stay, the lowest member's too. Every
third claim of night 6 (584) and every fifth of night 7 (570). Shares of the hours 36 or more under:

| cause, the first that holds | night 6 | night 7 |
| --- | --- | --- |
| not a band pick (demand claim, or before the party) | 6 % | 5 % |
| the lowest member's level forbids anything nearer | 0 | 0 |
| no nearer spot safe by level within 40,000 units | 21 % | 29 % |
| the leader's pack model fails every nearer one there | 0 | 1 % |
| the lowest member's model fails the rest | 6 % | 1 % |
| the nearer ones left are closed, avoided, barred or out of walking reach | 9 % | 5 % |
| the replay picks a nearer one | 13 % | 2 % |
| the nearer ones that pass are all held | 3 % | 7 % |
| the nearer ones with room are refused for the walk | 0 | 1 % |
| a nearer one with room only beyond 20,000 units | 28 % | 28 % |
| a nearer one with room within 20,000, ranked lower | 15 % | 19 % |

So the party's lowest member rarely holds it down (a wide band fits any spot safe for it), and about
45 % of the hours had a nearer spot with room in walking reach that the order put behind.

**The figure the order ranks by is the reason.** `PartyExpRates` is a kill's exp over the model's
kill time. Over the candidates with a record it reads 1.25M at 18 to 23 under and 1.9 to 2.0M at 46
or more (the party's pool, before bonus and rates); the leaders' stays at the same spots recorded 21
against 7M. In the party stays (`outcomes.jsonl`) a leader landed a kill every 31 to 38 seconds from
24 under up (18 to 23 under: 37.5 s on night 6, 44 s on night 7), while the model's fight
(`model_kill_seconds`) took 8 to 10 at 24 to 35 under and 2 or less at 46 or more. The walk to the
next mob and the wait for one are not in the figure, so the shorter the fight, the more it overrates
the spot. The pace is the leader's own: a stay's `kills` are the monsters the leader itself hit, so
a member's kill apart is not among them and the party's pace is not measured. It does not get
quicker with easier monsters.

### The arms

- **control**: the pick as it is.
- **one reach**: candidates within `MaxTravel` and beyond it ranked together.
- **net of walk**: one reach, each exp an hour taken over a stay of the middle claim (about 7 minutes)
  and the walk to it.
- **kill gap**: the exp an hour with 20 seconds added to each kill; with the `MaxTravel` split kept,
  and once with one reach. (The 20 came from a first reading of the stays that counted shared kills
  twice. The reading above puts the leader's own kills 25 to 33 seconds apart beyond the model's
  fight from 24 under up. The party's kills come closer together than the leader's, by how much is
  not measured, so whether 20 is too little or too much is not known.)

**Judge.** An arm's pick is compared with the control's by the record of other leaders' party stays at
the two spots (within 3 levels, half an hour or more), never by a model figure. Each pick is charged
its walk: the walk's time beside the claim's stay and the deaths on the way for its length.

Leader's own exp and adena an hour and leader deaths an hour over the claims where both picks' spots
have a record, control -> arm, with every other stay's places held claimed:

| arm | night | exp | adena | deaths |
| --- | --- | --- | --- | --- |
| kill gap | 6 | 15.5M -> 15.6M | 1.49M -> 1.49M | 0.115 -> 0.136 |
| kill gap | 7 | 16.9M -> 17.5M | 1.57M -> 1.64M | 0.139 -> 0.173 |

And with the spots others held left out of both picks:

| arm | night | exp | adena | deaths |
| --- | --- | --- | --- | --- |
| kill gap | 6 | 14.9M -> 15.3M | 1.44M -> 1.47M | 0.103 -> 0.125 |
| kill gap | 7 | 16.4M -> 16.9M | 1.53M -> 1.60M | 0.148 -> 0.184 |
| kill gap, one reach | 6 | 17.9M -> 15.7M | 1.69M -> 1.48M | 0.123 -> 0.231 |
| kill gap, one reach | 7 | 17.4M -> 16.6M | 1.63M -> 1.53M | 0.147 -> 0.237 |
| one reach | 6 | 13.7M -> 12.3M | 1.32M -> 1.15M | 0.076 -> 0.138 |
| one reach | 7 | 12.2M -> 10.6M | 1.16M -> 0.97M | 0.060 -> 0.083 |
| net of walk | 6 | 14.1M -> 15.5M | 1.34M -> 1.47M | 0.084 -> 0.124 |
| net of walk | 7 | 12.1M -> 13.0M | 1.15M -> 1.31M | 0.095 -> 0.089 |

- **One reach loses exp, adena and deaths.** Taking the `MaxTravel` part off sends the leader to far
  spots the model's figure likes and the records do not: its picks 46 or more under go up (night 6,
  157 to 206). The part stays.
- **Net of walk** pays 7 to 10 % more exp and more adena. Night 6 has half again the deaths (over the
  bar with the walk charged, under it on the spot alone: 0.062 -> 0.085), and the gain there may be
  none (-0.2M to +2.8M). It leaves the far-under picks as they were: it answers the walk, not this
  question.
- **Kill gap** is the arm that answers it. Picks 46 or more under fall from 211 to 96 (night 6) and
  146 to 56 (night 7); picks 36 or more under from 58 to 44 % and 48 to 36 %. Where both spots have a
  record, exp is level on night 6 and up 3 % on night 7, adena no lower. Filling an unrecorded spot
  from its gap band's average reads 14 to 16 % more exp with 0.19 deaths an hour; that assumes what
  the arm is meant to show, so it is not the verdict.

(`one reach` and `net of walk` were run with the held spots left out only.)

**The better-known positions.** On the claims whose position agrees with the claim lines (held
claimed) night 6 is the worst for the kill gap arm: exp 19.9M -> 21.1M, deaths 0.115 -> 0.193 an
hour (resampled +0.019 to +0.151); night 7 reads exp 18.4M -> 18.7M, deaths 0.092 -> 0.100. With
unrecorded spots filled from their gap band's average, deaths read 0.114 -> 0.189 and 0.140 ->
0.188.

**The bar.** No more deaths than the stays 24 to 35 under: 0.108 an hour on night 6 and 0.18 on
night 7 (#1745's table, stays on the spot). The arms' figures hold the walk's deaths too; the same
charge on the replayed claims' own stays 24 to 35 under reads 0.10 on night 6 and 0.25 on night 7.
On night 6 the kill gap arm is over either way (0.125 to 0.193 charged, 0.11 to 0.19 on the spot
alone) for an exp gain of nothing to 6 %; night 7 reads 0.10 to 0.19, about the bar. **So the order
is not changed.** The arm stays the candidate: it is the owner's call whether about 0.01 to 0.08
deaths an hour more, by subset, is worth a quarter fewer far-under picks.

### The fallback's order (#1373)

A leader with no spot of its band and no trip takes a lower spot, ranked by the same figure. About 9
in 10 such episodes are of a band within the level window, whose band pick never asks it. Every fourth
episode of night 6 and every sixth of night 7 was picked again (195 and 161 took a spot 18 or more
under), with each arm applied to the fallback's order alone:

| arm | night | claims on record | exp | deaths |
| --- | --- | --- | --- | --- |
| one reach | 6 | 67 | 8.7M -> 8.1M | 0.22 -> 0.28 |
| one reach | 7 | 55 | 9.0M -> 8.7M | 0.21 -> 0.27 |
| kill gap | 6 | 49 | 9.8M -> 10.2M | 0.17 -> 0.28 |
| kill gap | 7 | 43 | 10.5M -> 11.5M | 0.20 -> 0.25 |

Neither wins and the records are thin (5 to 7 hours): the fallback's order stays, `MaxTravel` split
included.

### A gatekeeper trip, not built

For about a third of the far-under hours nothing nearer passed in walking reach, and for nearly all
of the hours with no nearer spot safe by level there, one with room lay somewhere on the map
(straight reading: no gatekeeper landing was checked). A trip today is planned only after every
claim failed (`trip/plan.go` `PlanTrip`), and takes the cheapest path to any spot of a tier, not the
best spot. A value trip would need: a trigger while a claim is possible (the best reachable spot
pays under some bar), a goal chosen by the party's rate less the trip's time rather than by path,
each member paying its own fare inside `MaxPrice` and the trip gap, and the gather wait
(`partylead.go`) charged against it. The rate it would choose by is the one above, which first has
to stop overrating low spots.

### How sure, and what it does not say

- The position is read back from the log: it agrees with the claim lines for about a quarter of the
  claims. The control picks the run's own spot for 55 of 150 such claims on night 6 and 56 of 160 on
  night 7: the replay knows no avoided spot and no spot just left. The cause table is an estimate.
- Records cover about 40 % of the claims. A far spot nobody stayed at is not judged.
- The 20 seconds came from the same two nights' kill counts, not from the exp records the arms are
  judged by. One value was tried.
- Every 3rd to 6th claim was replayed, by arm. On night 6 the intervals over resampled
  leaders include no change of exp for kill gap and net of walk.

### Night 8, a third night

Night 8 (build 92e72e4, 2027-01-01 to 01-02) had no part in choosing the arms. `TestReplayPartyDeep`
ran on it unchanged: every fifth claim of a wide band (693 of 3463), both held modes, "net of walk"
and "kill gap". The records that judge a pick are night 8's own stays, as those of nights 6 and 7
already judged these arms; the records pooled over the three nights are a second reading. The rule,
written before the first replay: an arm passes with more exp an hour, no less adena, and deaths at or
under the bar.

**The bar** of night 8: its party stays 24 to 35 under (leader 61 and higher) died 0.124 times an
hour (509 h). The same gap in the stays of all 3463 claims reads 0.126 on the spot and 0.118 with the
claims' walks. The pooled rows price a pick by the stays of three nights, so their bar is the three
nights': 0.139 an hour on the spot (1070 h; night 6 alone 0.106, night 7 0.178) and 0.132 with the
claims' walks (each night's figure over all its claims, weighted by its hours).

Where both picks' spots have a record, control -> arm, with the interval of the difference over
resampled leaders. Deaths and the other figures hold the walk; the last column does not.

| arm | records | held places | claims, hours | exp | adena | deaths | deaths on the spot |
| --- | --- | --- | --- | --- | --- | --- | --- |
| net of walk | night 8 | left out | 329, 87 | 17.0M -> 17.4M (-0.2 to +1.0) | 1.54M -> 1.58M | 0.139 -> 0.152 (-0.002 to +0.031) | 0.131 -> 0.135 |
| net of walk | night 8 | claimed | 326, 86 | 17.7M -> 17.8M (-0.5 to +0.7) | 1.59M -> 1.61M | 0.146 -> 0.152 (-0.019 to +0.030) | 0.134 -> 0.129 |
| net of walk | three nights | left out | 488, 130 | 14.9M -> 16.2M (+0.5 to +2.0) | 1.38M -> 1.51M | 0.117 -> 0.146 (+0.013 to +0.047) | 0.108 -> 0.127 |
| net of walk | three nights | claimed | 487, 130 | 15.5M -> 16.5M (+0.2 to +1.8) | 1.41M -> 1.53M | 0.118 -> 0.147 (+0.012 to +0.048) | 0.106 -> 0.124 |
| kill gap | night 8 | left out | 267, 70 | 19.4M -> 19.9M (+0.0 to +1.1) | 1.75M -> 1.80M | 0.120 -> 0.170 (+0.002 to +0.117) | 0.117 -> 0.172 |
| kill gap | night 8 | claimed | 270, 69 | 20.3M -> 20.7M (-0.1 to +1.0) | 1.80M -> 1.88M | 0.128 -> 0.179 (+0.002 to +0.118) | 0.118 -> 0.175 |
| kill gap | three nights | left out | 364, 101 | 17.0M -> 17.4M (-0.5 to +1.5) | 1.56M -> 1.57M | 0.102 -> 0.192 (+0.011 to +0.222) | 0.098 -> 0.194 |
| kill gap | three nights | claimed | 369, 102 | 17.7M -> 18.3M (-0.4 to +1.6) | 1.61M -> 1.63M | 0.102 -> 0.192 (+0.014 to +0.223) | 0.091 -> 0.189 |

- **Kill gap fails the bar in every row.** It pays 2 to 3 % more exp for 0.05 to 0.09 more deaths an
  hour, where the same rows of nights 6 and 7 read 0.02 to 0.04 more.
- **It still does what it did to the picks.** Of the 654 claims with both picks, those 46 or more
  under fall from 210 to 99 and those 36 or more under from 316 to 242 (48 to 37 %). Every nearer gap
  band gains picks, 36 to 45 under the most.
- **Net of walk does not pass by night 8's records, and the pooled records split on it.** With night
  8's records it pays 1 to 2 % more exp, which is no shown gain, and the control is over the bar
  itself. With the pooled records it pays 6 to 9 % more, with an interval that leaves out zero. There
  it is under the pooled bar on the spot (0.124 to 0.127 against 0.139), by a small margin, and over
  it with the walk charged (0.146 to 0.147 against 0.132). Whether the older stays or the 160 further
  pairs make the difference was not separated. It leaves the far-under picks as they were (317 to
  305).
- **Where the position agrees with the claim line** (the figures here are held left out; claimed
  reads alike), kill gap's deaths hardly rise (0.129 -> 0.135 with night 8's records, 0.112 -> 0.107
  pooled) but it pays no more (16.3M -> 16.3M, 13.4M -> 12.7M). Net of walk there reads 0.116 ->
  0.123 deaths and 12.6M -> 13.3M exp (-0.8 to +2.0) with night 8's records, which is just over the
  bar (0.118) with no shown gain, and 0.104 -> 0.153 deaths pooled.
- With unrecorded spots filled from their gap band's average, net of walk reads 10 to 17 % more exp
  at 0.18 to 0.19 deaths an hour and kill gap 25 to 27 % more at 0.20 to 0.23. Both are over the bar,
  and the filling assumes what an arm is meant to show.
- The cause reads as before. Over the candidates with a record on night 8, the rank's figure is 1.14M
  at 18 to 23 under and 2.41M at 46 or more, while the leaders' stays there recorded 19.2M and 6.0M.
  Of the 88 h of the replayed claims that were 36 or more under, 47 % had a nearer spot with room in
  walking reach that the order put behind, and 22 % no nearer one safe by level.

**How sure.** The position agrees with the claim line for 177 of the 693 claims, and there the
control picks the run's own spot for 66 to 69. Records judge 39 to 47 % of the claims with night 8's
alone and 53 to 70 % pooled; a far spot nobody stayed at is not judged. One value of each arm was
tried, on one sample. Night 8 ran without #1744, which the replayed code has, and the pick changed
after nights 6 and 7 were replayed (#1752, #1757, #1760), so a difference from their tables is not
the night's alone. Night 6 replayed again on this code (every third claim, held left out, net of
walk) still shows the gain by its own records, 11.4M -> 12.8M exp (+0.7 to +2.2) at 0.094 -> 0.114
deaths an hour against its bar of 0.101.

**So the third night does not support either trade: the order stays as it is.**
