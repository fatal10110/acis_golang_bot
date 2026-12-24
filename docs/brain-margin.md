# The margin of a split home run (PQ13)

The margin and the least size of "no worse" ([`composition.md`](composition.md) NB10, PQ13, D74,
#1165): take the per-bot numbers of a home run of the present brain, split its bots at random
many times, and read how far two halves that differ in nothing are apart. The margin is the 90th
percentile of that difference; the least size is the bot-hours at which it is smaller than an
effect worth catching. #980's effects were 4 to 13 % (adena 4 to 13, exp 3 to 11, deaths about
40).

The computation is [`scripts/brain-margin`](../scripts/brain-margin) (Go, in the main module, so
CI tests it). This page holds its result and its limits. The script prints aggregates only: no
account, no character name, no log line and no address leaves it.

```
go run ./scripts/brain-margin [-seed 1] [-n 2000] [-effects 4,8,13,40] ui.log
```

## The input

The `session meter` lines of run `a0f1252` (`ui.log.final`, 2026-12-21 23:20 to 2026-12-22 23:15,
+02:00), the run after the CPU fixes. The earlier run `86b7ec3` was short of CPU and is not read.

| | |
| --- | --- |
| Bots (accounts) | 1,000 |
| Session lines | 1,158; a bot that reconnected has more than one, and the sessions of an account are added up first |
| Bot-hours | 23,790 (played seconds over 3,600) |
| Per bot-hour, whole run | 0.445 deaths, 3.17 M exp, 655 k adena |

A death is the meter's `deaths`; the 15 `entry_deaths` (a character that entered the world dead)
are not in it and are left out. Exp is net, as the meter writes it.

## What a split is

- A **unit** is what a split moves as one piece: a bot, or a party group (below).
- The units are shuffled and the first half of them is half A, the rest half B. With party groups
  the halves differ in bot-hours; a half's rate is the sum of its figure over the sum of its
  bot-hours, so that does not matter.
- The difference is `|rate(A) - rate(B)|` as a percent of the whole run's rate. The margin is its
  90th percentile (nearest rank) over 10,000 random splits. This is the absolute value, so it is
  the signed difference's 95th percentile at each end: it does not say which half is ahead.
- The **least size** needs the margin at smaller sizes: a sample takes a share of the units
  without replacement (2 % up to all), splits that, and reads the same quantile. The least size is
  the mean bot-hours of the smallest sample from which the margin stays under the effect at every
  larger sample ("measured"). When even the whole run does not reach the effect, the line says so
  and the **fit** answers: the margin falls with the square root of the bot-hours, `P90 = c /
  sqrt(hours)` with `c` the average of the points in the logarithm, so `hours = (c / effect)^2`.
  The fit is an extrapolation wherever it is above 23,790. The bot-hours are those of both halves
  together.

### Party groups

Bots of one party are not independent, so a second split moves whole groups. The log has no party
at a time: only the orders (`join <leader character>`), and parties break and re-form (2,803
breaks in the run). A group is a star:

- a bot's leader is the one it was most often ordered to join (a tie goes to the name that sorts
  first);
- a bot that is the leader of another bot is the centre of its own group, whoever it joined itself;
- any other bot joins its leader's group; a bot never ordered to join stays alone.

Connecting the bots through every order (components) gives one component of 429 bots in this run,
so a split by it is a coin flip on almost half the run: that was not used. The groups hold 76.3 %
of the bot-hours in 234 groups of two to eleven bots; 236 bots stay single. They are larger than a
real party (the parties at the end of the run had two to four) because a group merges the
parties a leader led over time, so this margin is on the safe side of a margin by real parties.
A leader that no log line ties to an account cannot be a centre: its followers share a group.

## Result

Margin: the P90 of the difference between the halves, percent of the whole run's rate, at some of
the sample sizes (10,000 splits each; the whole run is the last row).

| Split | Units | Bot-hours | Deaths | Exp | Adena |
| --- | --- | --- | --- | --- | --- |
| By bot | 50 | 1,189 | 51.2 % | 56.8 % | 37.4 % |
| | 100 | 2,379 | 36.1 % | 40.3 % | 26.7 % |
| | 250 | 5,948 | 22.9 % | 25.5 % | 17.0 % |
| | 500 | 11,895 | 16.3 % | 18.1 % | 11.8 % |
| | 700 | 16,653 | 13.7 % | 15.2 % | 10.1 % |
| | **1,000** | **23,790** | **11.5 %** | **12.8 %** | **8.5 %** |
| By party group | 47 | 2,381 | 47.0 % | 52.8 % | 30.1 % |
| | 94 | 4,765 | 32.6 % | 37.1 % | 20.8 % |
| | 188 | 9,523 | 23.6 % | 26.3 % | 14.8 % |
| | 282 | 14,274 | 19.1 % | 21.1 % | 12.2 % |
| | **470** | **23,790** | **14.7 %** | **16.5 %** | **9.4 %** |

Another seed moves the whole-run row by about one point (11.4 and 10.9 % deaths, 12.5 and 12.9 %
exp by bot with 2,000 splits; 15.3 and 13.9 % deaths by party group).

Least bot-hours, both halves together, with the P90 under the effect:

| Split | Effect | Deaths | Exp | Adena |
| --- | --- | --- | --- | --- |
| By bot | 4 % | 196 k (fit) | 242 k (fit) | 106 k (fit) |
| | 8 % | 49 k (fit) | 60 k (fit) | 27 k (fit) |
| | 13 % | 19 k | 24 k | 11.9 k |
| | 40 % (deaths) | 2.4 k | 3.0 k | 1.2 k |
| By party group | 4 % | 319 k (fit) | 407 k (fit) | 136 k (fit) |
| | 8 % | 80 k (fit) | 102 k (fit) | 34 k (fit) |
| | 13 % | 30 k (fit) | 38 k (fit) | 14.3 k |
| | 40 % (deaths) | 3.6 k | 4.8 k | 1.4 k |

"Measured" values are on the grid of sample sizes, so they are good to about a grid step (5 to 10
%); where the fit is shown, the run did not reach the effect. The in-between effect is 8 %, the
middle of 4 and 13.

### What it says

- A run like this one, 1,000 bots for a day (23.8 k bot-hours), reads a difference of **13 % or
  more** in adena, and of about 13 % in deaths and exp when the halves are split by bot; split by
  party group it does not reach 13 % for deaths and exp. A difference of 4 to 8 % in a figure is
  inside the margin.
- To catch 4 % takes 4 to 10 days of 1,000 bots by bot and 6 to 17 days by party group; 8 % takes
  1 to 4 days. "A few bots for a night decide nothing", as NB10 said, and a day of the whole cap
  decides only a large effect.
- Adena is the quietest figure; deaths and exp are about equally noisy. Chance alone would not
  make deaths this noisy: 10,600 events that fell at random would give a margin of about 3 % at
  the whole run, not 11.5 %. The bots differ from each other in the run (preset, spot, party), and
  that spread is most of the margin.
- Splitting by party group raises the margin by 1.1 to 1.3 times at the whole run: the groups
  carry a part of the spread.

## Limits

- **One run.** 1,000 bots of one day, one build, one mix of presets (hunters, PvP bots, merchants
  and workshops among them). Another run gives other numbers, a little; the seed alone moves them
  by a point.
- **The halves of a judged run share a world.** They share spots, parties, the market and the
  ground, so a half that takes the better spots lowers the other. This margin comes from halves
  of one run that did the same, so that part of the effect is not in it, and the margin of a
  judged run can be larger (NB10). The organizer keeps the halves out of each other's parties
  where it can; that is not simulated here.
- **The halves here are random, not matched.** The spread is most of the margin (above), and
  the judged run's halves can be balanced by preset or by party before the run. Nothing here
  measures how much that would gain; the log read has no preset.
- **The party groups are an approximation** (above): the log has no party at a time, so a group
  is the bots that were most often ordered to join one leader. The share of bot-hours in a group
  of two or more is 76.3 %; the rest is single bots.
- **The meter's own error.** Adena is the adena earned by the meter's definition: what a shop, a
  private store, a trade or the warehouse moves is not counted, and some adena that was not
  earned is (`internal/botclient/meter.go`, `SessionFigures.Adena`). A new brain is read with the
  same meter, so the margin is of the figure as counted.
- **Hours differ.** Most accounts played the whole run (a median of 86,011 s); the shortest played
  36,795 s. A half's rate is per bot-hour, so this is allowed for, but a short account is a noisier
  unit.
- **The fit is an extrapolation** wherever the run does not reach the effect: it assumes the
  spread of the units stays as it is and that the halves are independent beyond one run's length.
  A sample near the whole run reuses the same bots, so it understates the spread a little.
- **P90 of the absolute difference** reads both halves alike. A one-sided test of "the new brain
  is worse" would use the P90 of the signed difference, a little smaller.
