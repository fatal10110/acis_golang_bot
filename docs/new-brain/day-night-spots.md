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
