# The crowded demand walk past the budget (#1703; new brain only)

A walk is **crowded** when it passes `routeCrowd` (6) or more spots `near` counts (aggressive spots at
most `routeReadBelow`, 15, levels under the bot), or when its packs of every level sum past
`routeHeavy` (80, the line's `mass`). The route question refuses 3 crowded claims a pick and kept the
fourth as asked. For a risky walk a `demand` claim already gave way past its budget (`routeFallback`:
the held spot, else a safe lower one). This is the measurement for the crowded ones and the rule
built from it.

## Measured

Nights of builds db26cd5 (2026-12-30 21:00 to 12-31 07:31, night 7) and 92e72e4 (2027-01-01 21:00 to
01-02 07:31, night 8), 1,000 bots, all on the new brain. A walk death is as in
`docs/unfamiliar-spot-deaths.md`, "The threshold".

| claims / walk deaths | night 7 | night 8 |
| --- | --- | --- |
| crowded `demand`, kept past the budget | 640 / 47 (7.3 %) | 432 / 89 (20.6 %) |
| `demand`, no risk, not crowded | 15,111 / 172 (1.1 %) | 12,956 / 152 (1.2 %) |
| of the first row, `near` 1 or more | 153 / 34 (22 %) | 149 / 61 (41 %) |
| of the first row, `near` 0 (the packs far under the bot alone) | 487 / 13 (2.7 %) | 283 / 28 (10 %) |

`near` tells the deadly ones from the rest on both nights. A rule on every such claim would give up 14
and 5 claims for each death; on the ones with `near` 0 alone, 37 and 10.

### Why night 8 is nearly three times night 7

- **Other destinations.** Night 7 had 256 of its 640 claims to `gludio05_1923`, `schuttgart06_2512`,
  `lyonn05_2014`, `schuttgart12_2314` and `schuttgart16_2214`, with no death; night 8 had 36 (1 death).
  Without those five: 47 of 384 (12.2 %) against 88 of 396 (22.2 %).
- **More walks past the bot's level, and deadlier ones.** `near` 1 or more went from 24 % of the claims
  to 34 %, and its rate from 22 % to 41 %.
- **Skyshadow Meadow.** The claims that start at that landing (fitted from the run's four route lines)
  went from 58 of 640 to 68 of 432, their rate from 41 % to 65 %. Nearly all follow "party ended far
  from a spot that fits it: heading back": the trip lands there and the next pick claims a demand spot
  27,000 to 38,000 away.
- **Not explained.** The claims with `near` 0 rose from 2.7 % to 10 % (5.2 % to 10.9 % without the five
  destinations). The rule below leaves them.

### The walks to `oren21_2220`

23 of night 7's 47 deaths and 39 of night 8's 89. The killers are Innersen (20950, level 60) and Pobby
(20953, level 57), aggressive at 1,000, of the makers `oren22_2219_p16` to `p22`: they killed 18 of the
23 and 31 of the 39. 18 and 30 of the walkers fell at x 90,000 to 96,000, y 48,000 to 60,000. Skyshadow
Meadow lies in the territory of one of those makers (`oren22_2219_p21m1`). All of them died standing
(`moving=false`).

Another way, each walk planned from the destination to the claimed makers (medians, night 8; night 7
reads the same):

| from | straight line | `passes` | `near` | `mass` | crowded | `near` 1 or more |
| --- | --- | --- | --- | --- | --- | --- |
| Skyshadow Meadow | 41,900 | 21 | 6 | 161 | all | 95 % |
| Town of Oren | 36,300 | 17 | 3 | 99 | 77 % | 51 % |
| Plains of the Lizardmen | 7,600 | 2 | 0 | 11 | none | 1 % |

The Oren gatekeeper sells Plains of the Lizardmen for 1,900 adena. A demand claim took no gatekeeper
on either night ("The gatekeeper for a demand claim" below). Past-budget claims with `near` 1 or more that start at Town of Oren die far
less than those that start at Skyshadow Meadow: 0 of 33 and 4 of 43, against 24 of 55 and 41 of 65.

## Replayed

Each claim with `near` 1 or more was planned again with the production route question on the shipped
datapack, geodata and nav cache, from a start (a town, a gatekeeper destination, the spot claimed
before or a death) fitted to its line; it is used where `passes` and twice `near` differ from the line
by 2 or less (140 of 153 and 130 of 149 claims; 138 and 124 exactly). The bot has its class and level
and grade-typical gear, and the registry is empty. The replacement's death rate is the night's own for
kept claims that read the same. The replay harness is not committed.

Arms:

| arm | night 7: given up / deaths avoided / claims per death | night 8 |
| --- | --- | --- |
| **`routeFallback`'s safe lower spot** (built) | 108 / 28.0 / 3.9 | 108 / 45.8 / 2.4 |
| the same, claims with a spot held left out | 76 / 25.2 / 3.0 | 84 / 40.0 / 2.1 |
| the same, every replacement dying 8 in 100 | 108 / 20.4 / 5.3 | 108 / 38.4 / 2.8 |
| a spot of its level (the pick with no demand spot) | 140 / 23.2 / 6.0 | 130 / 49.7 / 2.6 |

A claim with no safe lower spot is walked as before (32 and 22 claims, 0 and 6 deaths). The lower
walk's median straight line is 14,900 and 13,700, against some 35,000. It pays on both nights; for
scale, #1702 gave up about 2.7 claims a death avoided and #1695 refuses 11 to 14. "Held" is a kept route
line before the claim with no death, restart, party order or party end between (night 7: 37 claims, 3
deaths; night 8: 25, 6); such a bot keeps that spot and gets no lower one.

**Demand worth given up.** The claims given up asked 61.8M and 65.7M adena in wanted items
(`hunt: demand spot`). Few such claims reach `hunt: demand found` before the next claim (11 of 108 and
7 of 108, against 65 % and 61 % of all `demand` claims): 6.6M and 7.2M on those.

**Also looked at, not built.** Giving the fourth claim back for an earlier refused one that passes
fewer spots (`routeSpare` for crowds, from the log alone). It would swap 63 claims with 8 deaths on
night 7 and 64 claims with 30 deaths on night 8. Night 7 is why it was not built: the claims it would
swap die less often there than `near` 1 or more claims as a whole (13 % against 22 %; night 8: 47 %
against 41 %), and the spares are crowded walks too.

## The rule

Past the budget of crowded walks a `demand` claim whose walk passes a spot `near` counts gives way as
a risky one does (`routeFallback`): the spot held that fits, else the first safe lower spot of four.
With neither, and for a walk crowded by the packs far under the bot alone, it is walked as before. The
lines are `refused: holds a spot`, `refused: for a lower spot` and `kept: safe lower`, the first two
with `crowded=true`.

## Limits

- Starts are fitted, gear is typical and the run's wants are not replayed, so the lower spot is ranked
  by what it pays alone. Registry caps held by other bots are not replayed.
- The replacement's walk is not walked in any run: its rate is read from other claims that read alike.
  The same kind of walk, taken for risky claims (`kept: safe lower`), is in the logs of nights 7 and 8
  81 and 80 times with no walk death.
- The night after should show `refused: for a lower spot` with `crowded=true` and what those bots die on.

## The gatekeeper for a demand claim (#1769)

A `demand` claim was walked from where the bot stood. Measured on nights 7 and 8 over the claims kept with a want
(`hunt: demand spot`), all of them, crowded or not:

| claims / walk deaths | night 7 | night 8 |
| --- | --- | --- |
| all `demand` claims | 15,999 / 257 | 13,670 / 272 |
| a gatekeeper destination within `MaxTravel` of the spot and 5,000 or more nearer to it than the start | 8,155 / 170 | 6,565 / 196 |
| of the second row, past the budget with `near` 1 or more (#1703 gives these way now) | 140 / 32 | 140 / 56 |

### Replayed

Each claim of the second row was planned again with the production trip search (`SearchPath`, the claimed spot its one
goal, one teleport) from a start fitted to its route line, as above. Every claim that died walking, crowded or `near` was
planned, and one in three of the rest, which counts for three. A start was fitted for 4,328 claims of night 7 and 3,704
of night 8; the other 47 and 44 % are left out. The trip was taken where its own price (walk time at
`TravelPolicy.SecondPrice`, the fare on top) is under the walk's: 964 and 949 claims. Of the other fitted claims the walk
cost less in 1,694 and 1,444, and no path reached the spot in 1,667 and 1,311.

Deaths are read on both sides with one yardstick, the walk death rate of the night's own `demand` claims that read alike
(line, `near`, `mass`). It pools every start, and reads the walks of these claims, which start mostly in towns, about three
times deadlier than they were (the walks made died 10 and 17 times, and 5 and 9 with the bots that had just landed left
out, where the gap holds the rule too; against those, night 7's 6.8 for the trip shows no fewer deaths).

| where the trip pays | night 7 | night 8 |
| --- | --- | --- |
| claims | 964 | 949 |
| walk deaths, walked to trip | 34.0 to 7.6 | 55.6 to 5.7 |
| walking saved | 48.5 h | 46.8 h |
| fares | 1.6M | 1.5M |
| exp | +149M | +160M |
| adena | +85M | +87M |
| wanted items' prices at stake | 99M | 192M |
| the same, bots that had just landed left out (the 5 minute gap): claims | 850 | 847 |
| walk deaths / exp / adena | 29.5 to 6.8 / +110M / +74M | 46.6 to 4.9 / +116M / +76M |
| held spots left out: claims | 476 | 428 |
| walk deaths / exp / adena | 18.9 to 3.2 / +82M / +43M | 33.7 to 2.6 / +100M / +44M |

Exp and adena are the walking saved, priced at the exp and adena an hour of the night's lower solo stays in the bot's
level bracket, less the fare; exp also has the deaths spared, counted from the walks made to the yardstick's reading of
the trip. The walk as it was is 39,000 to 40,000 long, passes 0.75 and 0.90 spots `near` counts, with a `mass` of 42 and
44; from the landing it is 11,000 to 12,000, 0.09 and 0.10, 16 and 15; to the gatekeeper it is under 600. Taking the trip for crowded walks
only (83 and 117 claims on nights 7 and 8) or for `near` 1 or more only (154 and 195) also pays, and less.

### The rule

A `demand` claim with its want taken goes by the gatekeeper where that costs less than the walk (`trip.SpotTrip`): the
trip the bot has for a spot of its level, with the claimed spot as its one goal, one teleport, and the same guards
(`TravelPolicy.MaxPrice`, the adena carried, karma, the gap since the last trip) and pacing. The claim and its wants are
held over the teleport, and the bot walks from the landing. The walk from there is not asked the route question again.
The landing drops the spots the walk from the start passed; a trip that ends with no teleport keeps them, as the bot then
walks that walk.

### The landing's choice

The trip prices its walks and fares, not monsters (`spotWalks`). The claims that die after a landing at Skyshadow Meadow
are not walks the trip priced. After a heading-back trip there, the next claims are `demand` (68 claims and 23 walk
deaths on night 7, 98 and 44 on night 8) and `lower` (6 and 2, 15 and 9), far from the spot the trip went to. A pick of a
spot of its level followed such a landing once on the two nights. A cost of the monsters between a landing and the trip's
own spot does not see those walks, so the landing's choice is as it was. The gap keeps those bots from a second trip, so
the rule above does not reach them either; past the budget of crowded walks, #1703's does.

### Limits

- Nearly half of the claims have no fitted start. Gear, registry caps and wants are not replayed; the claimed spot is
  taken as given.
- "Just landed" is read from the fitted start and the log's heading-back line, not from the trip's own clock.
- The night after should show the trips in the walk deaths of `demand` claims and in what those bots die on after
  a landing.

