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

The cost of one step of the brain is in the `BenchmarkStep*` benchmarks, which CI runs
(`internal/botclient` for the present brain, `internal/brain` for the new one).

### One step, present brain and new kernel (#1136, #1155)

Three runs of each, the middle one shown: `go test -run '^$' -bench '^BenchmarkStep' -benchmem
-count=3 ./internal/botclient ./internal/brain`, go1.27.1 linux/amd64, AMD Ryzen 7 5800X, 2026-12-17.

| Step | Present brain | New kernel, no feature |
| --- | --- | --- |
| Decision, alone | 4,422 ns, 1,332 B, 15 allocs | 272 ns, 0 B, 0 allocs |
| Decision, crowd of 30 | 6,679 ns, 1,332 B, 15 allocs | 273 ns, 0 B, 0 allocs |
| Batch of 21 events, crowd of 30 | 3,900 ns, 352 B, 1 alloc | 1,412 ns, 0 B, 0 allocs |
| Send, keepalive | 160 ns, 88 B, 2 allocs | 27 ns, 0 B, 0 allocs |
| Send, attack | 192 ns, 88 B, 2 allocs | 27 ns, 0 B, 0 allocs |

That column is the kernel alone and stays as the first measurement. The hunting core is in now (#1157),
and the table of its steps is below.

### One step, the hunter's set on both brains (#1157)

Three runs of each, the middle one shown (`-count=3`, `^Benchmark(Step|Brains)`), go1.27.1
linux/amd64, AMD Ryzen 7 5800X (WSL, four cores), 2026-12-22. The box was shared with the owner's
home run (load average 5 to 7 on four cores), so each number is good to about 20 %, and the second
and third columns are from one run, side by side. `BenchmarkBrains*` (`internal/botclient`, new in
#1157) steps both brains on one input through the driver, the hunter's persona, 30 monsters in sight
or none, with no spot registry and no navigation (so a decision finds nothing to do but its own
bookkeeping): the same driver copy of each frame, and the same frames a decision writes (0.098 a
decision, the keepalive's). The last column is the new brain's own `BenchmarkStep*`
(`internal/brain`, a zero persona, so every feature of the table, written through a counting writer
with no driver).

| Step | Present brain (driver) | New brain (driver) | New brain (own arms) |
| --- | --- | --- | --- |
| Decision, alone | 4,197 ns, 1,374 B, 16 allocs | 5,620 ns, 2,909 B, 12 allocs | 2,363 ns, 765 B, 1 alloc |
| Decision, crowd of 30 | 4,757 ns, 1,374 B, 16 allocs | 5,929 ns, 2,909 B, 12 allocs | 2,365 ns, 765 B, 1 alloc |
| Batch of 21 events, crowd of 30 | 5,098 ns, 352 B, 1 alloc | 5,432 ns, 352 B, 1 alloc | 3,955 ns, 0 B, 0 allocs |
| Send, keepalive | 210 ns, 88 B, 2 allocs (own `BenchmarkStepSend`) |  | 134 ns, 0 B, 0 allocs |
| Send, attack | 205 ns, 88 B, 2 allocs (own `BenchmarkStepSend`) |  | 172 ns, 0 B, 0 allocs |

Read: with the hunting core in, the new brain's decision costs about 1.3 times the present brain's
CPU through the same driver (the rule table and the layered event lists are read where the present
brain read one list), and its batch about the same; it allocates 2.1 times the bytes in a decision
and fewer, larger objects (12 against 16 allocs); its own arms show 765 B in one allocation,
and this table does not break down where the rest goes through the driver. Neither is a cost the owner's cap feels: a decision a second
is about 6 microseconds of one core. Nothing fails on these numbers; CI prints them. The send has no
common arm, so it is compared by each package's own benchmark, the present one through the driver's
frame copy (88 B, 2 allocs) and the new one through a writer that counts.

### One step, the hunter with the supplies on both brains (#1160)

The same benchmarks with the hunter with supplies (`botclient.HunterSuppliesPersona`: the hunting core, the shop
and the supply trip) beside the hunter, `-bench BenchmarkBrains -benchmem -count=3`, the middle of the three,
go1.27.1 linux/amd64, AMD Ryzen 7 5800X (WSL), 2026-12-23. The load average was 2.5 at the start and 1.7 at the
end, with one live e2e scenario running on the box, so the numbers are good to about 10 %, and a column pair is
from one run. The sub-benchmarks are named `<persona>/<crowd>/<brain>` (`hunter/alone/present`,
`supplies/crowd/new`, ...); the bot has no travel map, so the shop has no merchant to visit and a decision finds
only the rows' own bookkeeping, as in the table above, and writes the same 0.099 frames a decision.

| Step | Hunter, present | Hunter, new | Supplies, present | Supplies, new |
| --- | --- | --- | --- | --- |
| Decision, alone | 3,054 ns, 1,374 B, 16 allocs | 3,545 ns, 2,909 B, 12 allocs | 2,997 ns, 1,374 B, 16 allocs | 3,098 ns, 2,909 B, 12 allocs |
| Decision, crowd of 30 | 3,543 ns, 1,374 B, 16 allocs | 3,349 ns, 2,909 B, 12 allocs | 3,325 ns, 1,374 B, 16 allocs | 3,336 ns, 2,909 B, 12 allocs |
| Batch of 21 events, crowd of 30 | 3,949 ns, 352 B, 1 alloc | 4,325 ns, 352 B, 1 alloc | 3,952 ns, 352 B, 1 alloc | 4,304 ns, 352 B, 1 alloc |

Read: the shop and the supply trip add nothing a decision or a batch pays for on either brain (the same bytes
and allocations as the hunter's, a time inside the run-to-run spread of the three runs, which is 5 to 10 %: the
hunter's present brain ran 2,978 to 3,151 ns alone). The new brain's decision stays between 0.95 and 1.2
times the present brain's CPU through the driver and allocates 2.1 times the bytes in fewer objects, as for the
hunter, and its batch costs about 1.1 times. This does not measure a visit or a trip (no travel map, so no
merchant and no scroll): the cost of those is the live scenarios' wall time, not a decision's. Nothing fails on
these numbers; CI prints them.

### One step, the hunter with the town errands on both brains (#1161)

The same benchmarks with the hunter with the town errands (`botclient.HunterTownPersona`: the supplies and the
trainer, gear, class change, dyes, enchanting, rental and exchange, Newbie Guide, warehouse, Seven Signs and town
hops) beside the hunter and the supplies, `-bench BenchmarkBrains -benchmem -count=3`, the middle of the three,
go1.27.1 linux/amd64, AMD Ryzen 7 5800X (WSL), 2026-12-23. The box was busy with other lanes and one live e2e run (load average
8 to 12; a second run at 8 to 24 gave the same bytes and allocations and times two to four times these), so a time
is good to about 30 %, a column pair is from one run, and only the bytes and the allocations are exact. The
sub-benchmark `town/<crowd>/<brain>` is the persona's; the bot has no travel map, so no errand finds an NPC to
visit and a decision pays the rules' own bookkeeping, as in the tables above.

| Step | Hunter, present | Hunter, new | Supplies, present | Supplies, new | Town, present | Town, new |
| --- | --- | --- | --- | --- | --- | --- |
| Decision, alone | 4,209 ns, 1,374 B, 16 allocs | 5,158 ns, 2,909 B, 12 allocs | 4,347 ns, 1,374 B, 16 allocs | 6,911 ns, 2,909 B, 12 allocs | 6,927 ns, 1,374 B, 16 allocs | 8,853 ns, 2,909 B, 12 allocs |
| Decision, crowd of 30 | 3,686 ns, 1,374 B, 16 allocs | 4,458 ns, 2,909 B, 12 allocs | 6,161 ns, 1,374 B, 16 allocs | 7,589 ns, 2,909 B, 12 allocs | 11,928 ns, 1,374 B, 16 allocs | 14,507 ns, 2,909 B, 12 allocs |
| Batch of 21 events, crowd of 30 | 5,380 ns, 352 B, 1 alloc | 5,705 ns, 352 B, 1 alloc | 5,564 ns, 352 B, 1 alloc | 5,800 ns, 352 B, 1 alloc | 5,576 ns, 352 B, 1 alloc | 6,167 ns, 352 B, 1 alloc |

Read: the errands add no byte and no allocation to a decision or a batch on either brain (the same 1,374 B and
2,909 B as the hunter's), and the batch costs what the supplies' did. A decision in a crowd of 30 costs about
twice the supplies' on both brains in each of the three runs (the errands' rows read the crowd for the NPCs they
visit, each of them before it finds there is nothing to do), and the new brain's stays between 1.2 and 1.3 times
the present brain's (the supplies' decision alone is 1.6 times). A decision a second is still under 15 microseconds of one core. This does not
measure a visit (no travel map, so no merchant, trainer or keeper): that cost is the live scenarios' wall time,
not a decision's. Nothing fails on these numbers; CI prints them.

### One step, the hunter in a party on both brains (#1162)

The same benchmarks with the hunter in a party (`botclient.HunterPartyPersona`: the town errands and the party's
leading, joining, following, rooms and buffer), `-bench BenchmarkBrains -benchmem -count=3`, the middle of the
three, go1.27.1 linux/amd64, AMD Ryzen 7 5800X (WSL, the go test process on three of its cores), 2026-12-23. The box was
busy with other lanes (load average 5 to 12), so a time is good to about 50 % (the town's own decision in a crowd
read 15,413 ns on the present brain here, 11,928 ns in the run above), a column pair is from one run, and only the
bytes and the allocations are exact. The sub-benchmark `party/<crowd>/<brain>` is the persona's; the bot has no
party, no spot and no travel map, so the party's rules find no member, leader or room and a decision pays their
own bookkeeping.

| Step | Town, present | Town, new | Party, present | Party, new |
| --- | --- | --- | --- | --- |
| Decision, alone | 4,221 ns, 1,374 B, 16 allocs | 11,212 ns, 2,909 B, 12 allocs | 11,363 ns, 1,374 B, 16 allocs | 12,642 ns, 2,909 B, 12 allocs |
| Decision, crowd of 30 | 15,413 ns, 1,374 B, 16 allocs | 20,349 ns, 2,909 B, 12 allocs | 20,714 ns, 1,374 B, 16 allocs | 37,730 ns, 2,908 B, 12 allocs |
| Batch of 21 events, crowd of 30 | 8,162 ns, 352 B, 1 alloc | 8,042 ns, 352 B, 1 alloc | 8,478 ns, 352 B, 1 alloc | 9,852 ns, 352 B, 1 alloc |

Read: the party adds no byte and no allocation to a decision or a batch on either brain (the same 1,374 B and
2,909 B as the hunter's and the town's). Its rows (assist, channel, follow, leader, party, pull, raise, rooms and
the buffer's two) read the crowd as the errands' do. A decision in a crowd of 30 costs 1.3 times the town's on the
present brain and 1.9 times on the new one in this run, so the new brain's costs 1.8 times the present brain's
(the town's 1.3, the supplies' 1.2 to 1.3): the party's rules cost the new brain more than the present one, in the
crowd more than alone (1.1 times), and the batch, which has no rule in it, stays within 1.2 times. The three
runs agree on the order, not on the factor. A decision a second is under 40 microseconds of one core. This does not measure a party's work (a member in
sight, an invitation, a walk to the leader): that cost is the live scenarios' wall time, not a decision's. Nothing
fails on these numbers; CI prints them.

### One step, the hunter at the market on both brains (#1163)

The same benchmarks with the hunter at the market (`botclient.HunterMarketPersona`: the party's persona and the market
and the trade), `-bench BenchmarkBrains -benchmem -count=3`, the middle of the three, same box as above, 2026-12-24.
The box was busy (load average 8 to 10, a live scenario running beside the run), so a time is good to about 50 %, and
only the bytes and the allocations are exact. The sub-benchmark `market/<crowd>/<brain>` is the persona's; the bot has
no board, no store in sight and no party, so the market's rule finds no store and the trade no partner, and a
decision pays their own bookkeeping.

| Step | Party, present | Party, new | Market, present | Market, new |
| --- | --- | --- | --- | --- |
| Decision, alone | 9,581 ns, 1,374 B, 16 allocs | 12,281 ns, 2,973 B, 15 allocs | 8,487 ns, 1,374 B, 16 allocs | 15,233 ns, 3,038 B, 18 allocs |
| Decision, crowd of 30 | 14,941 ns, 1,374 B, 16 allocs | 19,816 ns, 2,973 B, 15 allocs | 15,763 ns, 1,374 B, 16 allocs | 20,673 ns, 3,038 B, 18 allocs |
| Batch of 21 events, crowd of 30 | 7,025 ns, 352 B, 1 alloc | 8,756 ns, 352 B, 1 alloc | 6,223 ns, 352 B, 1 alloc | 5,761 ns, 352 B, 1 alloc |

Read: the market adds no byte and no allocation on the present brain and 65 B and 3 allocations a decision on the
new one. In the crowd a decision costs the party's plus 5 % on the present brain and plus 4 % on the new one, so the new
brain's costs 1.3 times the present brain's, as the party's does (the party's own figure in its section, 1.8 times,
was from a busier run; the three runs agree on the order, not on the factor). Alone, the market's three runs on the new
brain read 12.6 to 15.4 microseconds, over the party's 11.7 to 12.5: the spread is the box's. The batch has no rule in
it and stays within 1.1 times. A decision a second is under 40 microseconds of one core. This does not measure a
visit, an order or a trade: that cost is the live scenarios' wall time, not a decision's. Nothing fails on these
numbers; CI prints them.

### One step, the farmer on both brains (#1165)

The same benchmarks with the farmer preset's persona (`cmpFarmerPersona` in `bench_brains_test.go`: the default persona
in the Damage role, picking up any ground item, as `cmd/bots` builds it), `-bench 'BenchmarkBrains(Decision|Batch)/(market|farmer)'
-benchmem -count=5`, the median of five, 2026-12-24, at 06570fbe plus the presets lane's tests (full output:
`logs/bench2.log` of the lane). The load average was 1.0 at the start and 1.1 at the end of the run, so the five runs of
each line agree within 3 % to 9 %. The default persona names every feature of the table, so the farmer is the widest
persona the benchmarks hold: its decision reads the whole table and the new brain wires every feature. The market's
columns are the same run's, for the order of the two (its own section above was measured at an earlier head, so its
allocations differ). The bot has no spot registry, no navigation and no travel map, so no errand, trip, store or
fight starts: a decision pays the rules' own bookkeeping.

| Step | Market, present | Market, new | Farmer, present | Farmer, new |
| --- | --- | --- | --- | --- |
| Decision, alone | 4,253 ns, 1,374 B, 16 allocs | 5,805 ns, 3,078 B, 21 allocs | 4,909 ns, 1,374 B, 16 allocs | 7,896 ns, 3,078 B, 21 allocs |
| Decision, crowd of 30 | 6,731 ns, 1,374 B, 16 allocs | 8,341 ns, 3,078 B, 21 allocs | 7,044 ns, 1,374 B, 16 allocs | 9,546 ns, 3,078 B, 21 allocs |
| Batch of 21 events, crowd of 30 | 4,131 ns, 352 B, 1 alloc | 4,879 ns, 352 B, 1 alloc | 4,136 ns, 352 B, 1 alloc | 5,089 ns, 352 B, 1 alloc |

Read: the farmer allocates what the market does, on both brains (1,374 B and 16 allocations on the present brain, 3,078 B
and 21 on the new one). The farmer's persona has the widest set (above) and the market's a narrower one, so the equal
bytes say that the extra features allocate nothing in an idle decision; they do cost time. On the new brain a farmer's
decision costs 1.6 times the present brain's alone (7.9 against 4.9 microseconds), 1.4 times in the crowd (9.5 against 7.0)
and the batch, which has no rule in it, 1.2 times (5.1 against 4.1); the five runs of the new brain and of the present
brain do not overlap in any of the three lines. The market's ratios are 1.4, 1.2 and 1.2. A decision a second is under
40 microseconds of one core on either brain, so the farmer's rate of decisions is not the limit on the owner's machine.
This does not measure a fight, a loot or a walk: that cost is the live scenarios' wall time, not a decision's. The
meter's figures per half of a split run are the home run's (`docs/brain-margin.md`). Nothing fails on these numbers; CI
prints them.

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
