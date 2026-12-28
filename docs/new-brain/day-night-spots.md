# Day and night spots (#1629, part of #1162)

The new brain only (`internal/brain/spots`, `daynight.go`); the present brain picks as before.

## The server

- The clock (`task/gameclock.go`): a game minute is 10 s, a day 1440 of them (4 h), night is 00:00-05:59 (1 h). It is
  aligned to the server's local midnight.
- `on_day_night_spawn` is the one maker that reads it (`script/maker/on_day_night_spawn.go`): its memo `IsNight` 1 keeps
  it on by night, 0 by day. It checks once a minute, so a change takes effect 0-60 s after 00:00 or 06:00, and switching
  off deletes its monsters. The datapack has 132 night and 64 day makers: many night makers have no day twin.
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

Not read by the half: the level-only questions (`fitBand`'s "a spot of the map fits the band", the trip's way-back
adena `spotNear`). A leader whose band only an off spot fits falls back to its own level, as with a band spot out of
reach.
