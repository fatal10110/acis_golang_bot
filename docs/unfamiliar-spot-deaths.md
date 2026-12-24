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
  attackers. Both judge a spot with no aggressive monster of its own, where the mean says not ok,
  which `packFits` reads as fitting: the caller passes the monsters the bot kills (`Spot.Monsters`)
  as `Targets`, and the neighbors and their privates are the damage; not ok with no target or
  nothing that hits. The potions' `Fights` is the caller's: the sizing adds the privates to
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
(#1425) would come back. So no brain reads either, and nothing here is a default.

Against the deaths of run 54a3822 (`TestPackThreatsDeathReplay`; deaths with a spot, `npc_of_spot`
false and `npc_aggro` true over the whole run: 5,891 of its 17,695, which is not the 3,060 the lane
text names, nor the 3,311 of its first twelve hours; the class and level of each death is a row of
the budget in its reference gear, the extracted file is the lane's `deaths-54a3822.tsv`). 441 of
them are at a spot the shipped mean already refuses for that row, and are left out; of the other
5,450, with no potion, `ReadAdded` refuses the spot of 34.7 %, `ReadSum` 45.4 %, where it would
refuse 65.2 % and 71.8 % if the deaths lay evenly over the spots the row fits and the mean passes
(with potions 25.7 % and 35.9 % against 64.5 % and 73.9 %). The deaths are not where the sums
refuse: both readings refuse the deaths' spots less than they refuse the spots a bot could pick, so
neither would have prevented more deaths than a spot picked at random. By killer: the spot's own
maker's minions 1,221 (the label's known limit: `npc_of_spot` false), neighbors 1,370, privates of
neighbors 610 (`ReadAdded` refuses the spot of 79 of them with no potion), another killer at a spot
with neighbors 1,593, and 656 at a spot with no neighbor at all. 925 deaths are at the five
`rune07_azit2115_21` to `_25` spots, which spawn only passive monsters (no aggressive monster of
their own, no neighbor): the bots die at about z -2,600 (the mean of the first 400 of them) to
Raiders of Pastureland (21447, 21449) of the makers around `rune06_2115_18m1`, over a thousand
below the spots' Z range (-1,411 to -1,161), so no reading of the neighbors reaches them (#1539).

The seven shipped spots with no aggressive monster of their own (these five and two of
`frintessa_evilate`) have no neighbor, so the readings judge none of them; the case is the
unit tests'. The readings are for the demand spots' choice (#1501), where one spot is judged on
what the bot would keep there, not for every spot, and what that choice uses is its lane's.
