# Day and night spots (#1629, part of #1162)

The new brain only (`internal/brain/spots`, `daynight.go`); the present brain picks as before.

## The server

- The clock (`task/gameclock.go`): a game minute is 10 s, a day 1440 of them (4 h), night is 00:00-05:59 (1 h). It is
  aligned to the server's local midnight.
- `on_day_night_spawn` is the one maker that reads it (`script/maker/on_day_night_spawn.go`): its memo `IsNight` 1 keeps
  it on by night, 0 by day. It checks once a minute, so a change takes effect 0-60 s after 00:00 or 06:00, and switching
  off deletes its monsters. The datapack has 66 night and 32 day makers: many night makers have no day twin.
- The client is told the time by CharSelected (`GameTime`, the minute of the day) at every login. The sun packets
  (SunRise, SunSet) are sent by a GM's `//atmosphere sky` alone, which changes no clock, so the bot does not read them.

## The bot

- `botclient.World.DayNight` runs the clock on from the login's minute by the injected clock. It is never ahead of the
  server: the minute is whole (up to 10 s behind) and the world is born after CharSelected arrived.
- `datapack.Spot.Half` is the maker's half. A spot whose half is off is not open (`spotOpen`, and the earning claim):
  no pick, trip, demand claim or hunt takes it.
- A bot that farms a spot whose half is switched off gives it up a minute (the maker's check) and `switchDelay` after the
  change, and picks again in the same call. `switchDelay` is a hash of the bot's object id over two minutes, so the
  holders leave one by one; the whole wait stays under the 5 minutes of the idle move-on (`SpotPolicy.Idle`).
- An order (`go`) to a spot that is off stands until the next change that switches it off.
- With no game time (a world no CharSelected made) both halves are open, as before.

## The walk (#1642)

A walk's reading (`route.go`: the far walk, every claim's route question) leaves out the spots whose monsters are not
there: the half off for a minute at least (the maker's check deletes them) and off still `walkHorizon` (30 minutes)
ahead, so a walk does not run into a half that comes on. `SpotPolicy.FarWalk` bounds the straight line to a far spot
(17 minutes at a run speed of 120), not the walk: a walk longer than the horizon (a route over 1.8 times that line, or
long fights on it) may still meet the new half. Of the shipped spots 25 are day only and 62 night only, all aggressive. The kept verdict holds the walk, which does not turn on the time, so a change of day or
night reads it again and plans no route.

## Not read by the half

Both ask by level whether any spot exists, and on the shipped datapack the half never changes the answer
(`TestShippedDayNightHalves`, `internal/brain/trip`):

- `fitBand`'s "a spot of the map fits the band": every range of levels from 1 to 85 that a spot fits, one fits by day
  and one by night. A half-read band would also turn a leader's band twice a day.
- The trip's way-back adena (`spotNear`): no town, gatekeeper or landing of the travel map has a spot of a level within
  reach in one half alone. A spot's own point (a party fare's goal) has, at level 72 on one ground, by day only; the
  adena kept there is spent later, possibly in the other half, so the reading stays level-only.

## Neighbors of an all-day spot: both halves (#1644)

An all-day spot's `Neighbors` and `NeighborPrivates` take the monsters of the day and the night makers in reach
alike, and both brains read them so. Measured on the shipped datapack (2026-12-28), it changes no verdict, so nothing
reads them by the half:

- 197 of 6,219 all-day spots have a night maker among their neighbors, none a day maker. All are Rune spots of level
  78 to 80, above the class rows' bands, which end at 75.
- The neighbors a bot has about it at those spots: 3.34 by night, 3.10 by day, on average.
- Fit verdicts with both halves, the day half and the night half, for each second-profession row's reference
  character of `docs/mp-budget.md` on every such spot that fits its level, bare and with potions, at level 80 (the
  class HP tables end there, so a level above it has no character to judge): 5,910 (character, spot) pairs, none of
  them passing in any reading and none differing by half. The best `Die / (margin x Kill)`, where 1 passes, is 0.35 on
  the fit reading (neighbors in the threat mean; 0.48 with potions) and 0.11 on the lower demand spot's (neighbors and
  privates as attackers; 0.17 with potions).

So no verdict differs because no solo character of the rows comes near fitting these spots. A leader's crew was not
measured.

`TestShippedHalfNeighbors` (`internal/datapack`) fails when a datapack brings such a neighbor to a spot of level 75
or below: measure the verdicts again then.

## Random maker sets are read as all standing: measured, not built (#1648)

A `maker_instant_spawn_random` set has its members wake each other. When the last NPC of a member leaves, the server
draws one of `maker_name1` to `maker_name3` (the member itself too) and starts it (server
`script/maker/random_spawn.go`), so with one starter a set has one member up at a time, save the respawn delay.
`Datapack.Spots` reads every member as standing: as a spot, and as a neighbor at its full count. Both brains read that,
and nothing changes it here. This is not day and night, but it is the same question: a spot's monsters up part of the
time.

### The sets

On the shipped datapack (2026-12-28):

- 439 random makers in 217 sets: 196 pairs and 13 triples with one starter, 6 sets of one that starts, and 2 of one
  that does not (already `NeverUp`). Every set names itself consistently.
- 209 sets, 431 makers, have off members. Each set lies on one territory, so its members are the same ground; a
  territory may hold several sets (the 431 lie on 101).
- All 431 are spots, of minimum level 40s 232, 50s 160, 70s 33 and 80s 6.
- Their monsters are 13,930 of the 61,278 neighbor monsters of all spots. 450 spots have them as neighbors: the 431
  themselves, which read their set mates, and 19 others.

Other turn-taking makers hold few spots: `unique_npc_kill_event` 26, `exclusive_spawn_normal` 12, the serial pair 6.

Four makers, `t21_244_00901` to `_00904`, name `t21_224_*` makers, which do not exist. `_00901` and `_00903` start at
boot; when the last of their NPCs leaves, the event finds no maker (server `Npcs.MakerEvent`) and the ground stays empty
until the makers are started again. `_00902` and `_00904` do not start and nothing wakes them (`NeverUp`).

### Fit verdicts

Three readings of a neighbor from a set with off members:

- A, today: its full count.
- B, its share of the time up: the count times starters over members.
- C, the server's: B, and a set mate of the spot's own maker counts nothing, as it is never up beside it.

The spot's own monsters keep their full count in all three: while the member is up its whole pack is. Judged with every
class row's reference character of `docs/mp-budget.md` at every level from 35 to 80 its band holds (1,190 characters,
solo, by the row's margin), bare and with potions (a stock restoring twice its HP), on the spots that fit its level:

| (character, spot) pairs | A passes | B passes (gained / lost) | C passes (gained / lost) |
| --- | --- | --- | --- |
| member spots, bare, 47,400 | 2,310 | 2,349 (+102 / -63) | 2,472 (+218 / -56) |
| member spots, potions, 47,400 | 2,737 | 3,193 (+463 / -7) | 3,407 (+685 / -15) |
| other spots, bare, 1,800 | 78 | 41 (+1 / -38) | 41 (+1 / -38) |
| other spots, potions, 1,800 | 96 | 68 (+7 / -35) | 68 (+7 / -35) |

- C changes 79 member spots to passing and 46 to failing for some character bare (171 and 13 with potions).
- Verdicts go both ways: the fit averages the attackers, so taking weak neighbors out raises the mean threat.
- The lower demand spot's reading (neighbors and privates as attackers) passes no pair in A, B or C.

No reading takes a spot away: the list stays 6,306 spots, and every level holds the same ones. The spots of these 450
that some character of the level passes (mean reading), no other level from 35 to 80 having any in A, B or C:

| level | bare A / B / C | potions A / B / C |
| --- | --- | --- |
| 43 | 1 / 1 / 1 | 1 / 1 / 1 |
| 44 | 29 / 29 / 29 | 29 / 30 / 29 |
| 45 | 40 / 36 / 37 | 45 / 48 / 49 |
| 46 | 57 / 53 / 53 | 63 / 71 / 71 |
| 47 | 55 / 55 / 55 | 61 / 67 / 69 |
| 48 | 29 / 28 / 28 | 33 / 41 / 41 |
| 49 | 69 / 71 / 75 | 78 / 88 / 86 |
| 50 | 65 / 68 / 71 | 72 / 75 / 75 |
| 51 | 66 / 66 / 66 | 69 / 70 / 70 |
| 52 | 110 / 110 / 108 | 114 / 116 / 115 |
| 53 | 102 / 102 / 101 | 103 / 105 / 105 |
| 54 | 85 / 83 / 83 | 91 / 89 / 89 |
| 55 | 60 / 57 / 57 | 64 / 62 / 62 |
| 56 | 47 / 44 / 44 | 59 / 62 / 57 |
| 57 | 22 / 20 / 19 | 27 / 33 / 29 |

### In play

The night run of build e99e52e (2026-12-27 21:00 to 12-28 07:30) has no stay at any of the 450 spots, so none of the
ways a random set could cost a bot (moving on for want of a monster, kills, exp, deaths, time lost) can be compared from
it. Its registry holds 327 of the 431 member spots (the water filter drops the rest). Of its 942 stays at levels 43 to
57, none was within 20,000 of one of them (`SpotPolicy.MaxTravel`) and 61 were within 40,000 (`Wander`). A claim ranks
the spots that fit within `MaxTravel` by their value and then by the walk, and takes one beyond it only when it can
claim none within. Why no bot of those levels was nearer is not established.

Two older runs did stay there (builds aae2684 and 9b4abd0, 12-13 and 12-14: the present brain, before spots had
neighbors at all, #1110). Solo stays:

| levels | spots | stays | hours | kills/h | exp/h | deaths/h | minutes a stay |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 41-50 | member | 34 | 0.4 | 0 | 0 | 67 | 0.7 |
| 41-50 | other | 1,099 | 173 | 52 | 777k | 2.3 | 9.4 |
| 51-60 | member | 22 | 0.4 | 11 | 341k | 39 | 1.0 |
| 51-60 | other | 5,255 | 984 | 68 | 1,477k | 1.0 | 11.2 |

Those stays ended in deaths, not in waiting. Of the 285 `bot: died` lines naming a member spot, 19 name one of the
spot's own monsters. Some killers are later forms, which no maker spawns: the server's AI replaces a monster with its
`step1` to `step3` template as its HP falls (such as the Fiend Archer 21617 for 20841). Traced to the first form, 17 of
the 266 others are a set mate's kind, 36 a kind another maker on the spot's ground spawns, and 213 come from other
grounds. 175 of those 213 are a kind random makers of other grounds spawn, whose sets have a member up in every reading;
the other 38 are later forms.

### Decision

Build nothing (#1648). The night run has no stay at a spot whose reading would change, and no bot of a level that
passes a member spot hunted within a claim's travel of one, so a share shows no effect on its picks (the picks were not
replayed). Where a share would change a verdict on a member spot it mostly passes more, on ground where bots that did go
died tens of times an hour. `supply.go`'s `makerShare` keeps its own reading of a set's share for drop supply.

Not measured: a leader's crew, and a member spot itself being up only a half or a third of the time (with its own claim
cap for that whole time). Measure again when a run's outcomes show stays at or beside these spots (`t21_24`, `t25_16`,
`t25_15`, `t19_16`). `TestShippedRandomSets` (`internal/datapack`) fails when the shipped sets change.
