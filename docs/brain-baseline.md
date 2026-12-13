# The present brain, measured in a home run

The home-run half of ME4 and ME5 ([`composition.md`](composition.md) section 8, #1136 and #1137):
what the process costs at the bot cap, and the meter's figures beside the brain's own. A new brain
is held to these.

## The run

| | |
| --- | --- |
| Build | `aae2684` (go1.27.1, windows/amd64) |
| Time | 2026-12-13, 10:18:39 to 14:21:26 (+02:00), 4 h 03 min |
| Bots | 1,000, all online; no reconnects, no panics |
| Machine | 16 logical cores, `GOMEMLIMIT=6GiB` |
| Stop | Ctrl+C, so that every session wrote its `session meter` line |

## Process at the bot cap (ME4)

Six samples at 10:51, 11:06, 11:37, 11:52, 12:07 and 14:20: heap from `/debug/pprof/heap?debug=1`,
working set and CPU time from Windows. A sample taken while the bots were still logging in (10:21)
and one whose heap request failed (11:22) are left out.

| Figure | Lowest | Highest | Mean |
| --- | --- | --- | --- |
| Heap allocated (`HeapAlloc`) | 1.06 GiB | 1.97 GiB | 1.51 GiB |
| Heap in use (`HeapInuse`) | 1.26 GiB | 2.08 GiB | 1.64 GiB |
| Memory the Go runtime holds (`Sys`) | 2.72 GiB | 2.74 GiB | 2.73 GiB |
| Working set | 2.47 GiB | 2.72 GiB | 2.61 GiB |

CPU from 10:51 to 14:20: 36,693 CPU-seconds in 12,538 s, **2.9 cores on average** (18 % of the
machine). The collector ran about 45 times a minute.

The cost of one step of the brain is in the `BenchmarkStep*` benchmarks, which CI runs.

## The meter beside the brain (ME5)

The meter is one `session meter` line per session. The brain's own figures are its `bot: died`
log records and its spot outcome records (`-outcome-log`) of the same run.

| Figure | Meter | Brain, outcome records | Brain, death log |
| --- | --- | --- | --- |
| Bot-hours | 4,018 | 1,160 (at a spot) | |
| Deaths | 2,915, and 5 entered dead | 860 | 2,920 |
| Exp, net | 8,458,181,192 | 3,510,907,676 | |
| Adena | 2,660,628,469 earned | 1,275,552,636 change at spots | |
| Deaths per bot-hour | 0.73 | 0.74 | |
| Exp per bot-hour | 2.10 M | 3.03 M | |
| Adena per bot-hour | 662 k | 1,100 k | |

There are 1,001 meter lines for 1,000 bots: one bot was despawned and spawned again at 10:51 to
check that the line is written.

### The differences

- **Deaths agree with the death log**, bot by bot: its 2,920 records are the meter's 2,915 deaths
  and its 5 entry deaths, which the log marks `entered_dead`.
- **Outcome records see 860 of the 2,915 deaths.** They hold only what happens in a stay at a spot.
  Matched to the records by spot, class and time (a record names no account, so this is a
  heuristic), 1,168 deaths had a farm spot chosen but fell in no stay: their median distance to
  the spot's centre is 3,447, against 613 for the matched ones, so mostly on the way there or
  back. The other 887 had no farm spot.
- **Outcome records cover 29 % of the bot-hours.** Town, travel and errands are outside them, and
  so are bots that follow a party leader and hold no spot of their own (about half the fleet at
  the end of the run). This is why their per-hour exp and adena are higher: they count the hours
  at a spot and nothing else.
- **Exp** differs by the hours and bots the records leave out, followers' party exp among them. It
  is not split further, for a record names no account.
- **Adena is two definitions.** The meter adds what the server's obtain notices name
  (`internal/botclient/meter.go` states the known error); a record takes the change of the adena
  carried during a stay, so what a bot spends at the spot is taken off.

For a switch between brains, compare the meter's figures with the meter's: the brain's own do not
cover the same time.
