# Town bot deaths by what the bot was doing (#1690; new brain only)

**Finding: no rule.** No errand walk shows as a class of its own in the town bots' deaths. Most of them
die at their spot. On night 8 the town preset died no more than the fleet.

## Nights and rates

Logs of nights 6 (build 1d1635a, 8.3 h), 7 (db26cd5, 10.5 h) and 8 (92e72e4, 10.5 h), 1,000 bots. A
death is a `bot: died` line with `entered_dead=false`. An hour is a bot times the run's length. The
control is the farmers whose level at the end is 60 or below: 11, 10 and 9 bots of 57 to 60.

| deaths, and deaths a bot-hour | night 6 | night 7 | night 8 |
| --- | --- | --- | --- |
| town (40 bots) | 270, 0.81 | 308, 0.73 | 200, 0.47 |
| farmers of 57 to 60 | 34, 0.37 | 25, 0.24 | 48, 0.51 |
| fleet | 3,953, 0.47 | 4,828, 0.46 | 5,110, 0.49 |

**Level is not tested.** No farmer is below 57, the town bots are 43 to 50, every town bot is class 52
and every farmer of the control is class 21. Level, class and preset cannot be told apart on these
nights. What lowered night 8 is not established either.

## What the bot was doing

The first row that fits takes the death:

- **Following a leader:** the account's last `party order` is a `join`.
- **Raised where it fell:** raised, and no kept claim since (`spots: route` with `answer=kept*`).
- **No spot held:** `spot=""`.
- **At its spot:** within 1,000 of the territory of the spot's maker (datapack spawnlist).
- **Walk to its spot:** farther, and within the claim's `line` / 100 + 60 seconds of it.
- **Away later:** farther, and past that time.

The claim's kind is `pick` (a spot of its own level), `demand` or `lower`.

| what the bot was doing | town 6 / 7 / 8 | farmer 6 / 7 / 8 |
| --- | --- | --- |
| at its spot, `pick` claim | 113 / 171 / 86 | 1 / 2 / 6 |
| at its spot, `demand` claim | 25 / 32 / 45 | 8 / 5 / 4 |
| at its spot, other or no claim of its own | 3 / 3 / 8 | 0 / 0 / 0 |
| walk to its spot, `demand` claim | 36 / 18 / 13 | 1 / 3 / 6 |
| walk to its spot, `pick` claim | 12 / 20 / 6 | 0 / 0 / 0 |
| walk to its spot, `lower` claim | 8 / 13 / 1 | 0 / 0 / 0 |
| away later, killed by a monster of the spot | 6 / 9 / 20 | 4 / 0 / 4 |
| away later, killed by another monster | 12 / 23 / 11 | 1 / 1 / 1 |
| away from a spot it claimed no more | 4 / 11 / 3 | 0 / 0 / 0 |
| raised where it fell, dead again | 47 / 1 / 2 | 4 / 0 / 4 |
| no spot held, not raised | 4 / 7 / 5 | 1 / 1 / 1 |
| following a leader | 0 / 0 / 0 | 14 / 13 / 22 |
| standing in town (death inside a town zone) | 0 / 0 / 0 | 0 / 0 / 0 |
| total | 270 / 308 / 200 | 34 / 25 / 48 |

Medians over the three nights. The distance is to the spot's territory, the only destination the logs
give.

| what the bot was doing | town: level, killer, distance | farmer: level, killer, distance |
| --- | --- | --- |
| at its spot, `pick` | 46, 45, 0 | 60, 53, 0 |
| at its spot, `demand` | 47, 39, 0 | 60, 46, 0 |
| walk to its spot, `demand` | 47, 45, 12,700 | 60, 60, 28,600 |
| walk to its spot, `pick` | 46, 45, 3,400 | none |
| walk to its spot, `lower` | 45, 45, 30,000 | none |
| away later, a monster of the spot | 46, 40, 2,800 | 60, 40, 3,600 |
| away later, another monster | 47, 42, 14,000 | 60, 50, 8,100 |
| raised where it fell | 46, 45, none | 59, 45, none |
| no spot held | 46, 43, none | 59, 45, none |
| following a leader | none | 60, 45, none |

## The errand walks

The death record names no errand. A supply trip gives its spot back as it starts, so its walk is in
`spot=""`. The other errands (shop, trainer, class master, Symbol Maker and more) can start while a
spot is held, and walk to an NPC within 8,000. So the errand walks are among these, the raised deaths
and the followers aside:

- every death with no spot held;
- every death with a held spot that fell within 8,000 of a merchant, trainer, warehouse keeper, Symbol
  Maker, village master, fisherman, Seven Signs priest or gatekeeper spawn.

The first line of each preset counts the held spot only from 1,000 of it. The second adds the deaths
within 1,000, which the table above counts "at its spot": an errand walk starts there too.

| the upper bound, and a bot-hour | night 6 | night 7 | night 8 |
| --- | --- | --- | --- |
| town, away from the spot or with none | 12, 0.036 | 18, 0.043 | 12, 0.028 |
| town, with those within 1,000 of the spot | 46, 0.138 | 48, 0.114 | 35, 0.083 |
| farmers of 57 to 60, away or with none | 1, 0.011 | 1, 0.010 | 1, 0.011 |
| farmers of 57 to 60, with those within 1,000 | 2, 0.022 | 1, 0.010 | 2, 0.021 |

The town bound is above the control's, but it is a bound, and none of it can be shown to be an errand.
It also holds walks to a spot that start near a town (5, 6 and 2), long ways round to the spot, and
fights at a spot that merely lies near a town: of the 34, 30 and 23 added deaths, 20, 10 and 10 are to
a monster that is not of the spot, all at two `oren28_2219` spots. If all of it were errand walks, it
would be at most 46 and 48 of the about 110 deaths a night that nights 6 and 7 have above the fleet's
rate.

## What the deaths are instead

- **At a spot of its own level** is the largest block on all three nights: 0.34, 0.41 and 0.20 an hour,
  against 0.01 to 0.06 in the control. The spot order is not changed here (#1688 is decided).
- **Raised where it fell** was 47 of night 6's 270 and 46 of its 50 deaths with no spot: no errand
  started those walks (#1701). It was 1 and 2 on nights 7 and 8.
- **Walks to a spot** were 0.17, 0.12 and 0.05 an hour, against 0.01, 0.03 and 0.06 in the control. That
  is the spot pick's walk, not an errand's. The crowded demand walk that gives way (#1770) and the demand
  claim that takes the gatekeeper (#1775) are in none of these builds.

## Not named

A walk with a held spot, and what gave back a spot before a death with none (the 4, 7 and 5 above),
cannot be named from these logs: in their builds the record prints `walk_rule` for bot party members
only.

Since #1690 the new brain's `bot: died` line names the walk on every death, for the next night:

- `walk_rule`, `walk_rule_ago`: the last rule of the life that says what the bot was on, none that
  answers a fight, a heal, a mate or a message (`internal/brain/death/trail.go`). Loot, rest and the
  rebuffs do count, so one of them can stand over the walk's own rule.
- `errand`: the errand under way at the death, empty for none; with more than one, the first in the
  kernel's order (`internal/brain/errands.go`). A supply trip on its gatekeeper leg reads `supply`, a
  gatekeeper trip no errand runs reads `travel`.
