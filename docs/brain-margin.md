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
go run ./scripts/brain-margin [-seed 1] [-n 2000] [-effects 4,8,13,40] [-profile cpu.pprof] [-switch name] ui.log
```

The tables below are `-n 10000 -seed 1` on the log of the next section. The verdict of a split
run, with `-profile`, is the section "The verdict of a split run" at the end of the results.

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

Connecting the bots through every `join` order (components) gives one component of about 820 bots
in this run (a link through every name in every order, about 820 too; a link only to the most
frequent leader, 326), so a split by it is a coin flip on most of the run: that was not used. The groups hold 76.3 %
of the bot-hours in 234 groups of two to eleven bots; 236 bots stay single. They are larger than a
real party (the parties at the end of the run had two to four) because a group merges the
parties a leader led over time. A bot's most frequent leader covers only about a fifth of its join
orders, so a star also mixes bots that rarely played together and leaves out ones that did. The
groups are an approximation that can err either way: splitting by the 159 parties at the end of
the run (everyone else single) gave a lower margin for deaths (13.1 %) and a higher one for exp
(18.0 %) and adena (10.5 %) than the star groups' 14.7, 16.5 and 9.4 %. Read the two margins as a
range, not as a bound.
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

"Measured" values are on the grid of sample sizes, so they are good to about a grid step (11 % of the
size from 90 to 100 % of the run, up to 50 % of it at 2 to 3 %: 25 % wide around the adena value
for 13 %, 14 % around the deaths value); where the fit is shown, the run did not reach the effect. The in-between effect is 8 %, the
middle of 4 and 13.

### What it says

- A run like this one, 1,000 bots for a day (23.8 k bot-hours), has a margin of 11.5 % (deaths),
  12.8 % (exp) and 8.5 % (adena) split by bot, and 14.7, 16.5 and 9.4 % split by party group. A
  difference of 4 to 8 % in any figure is inside the margin; 13 % is reached by adena (8.5 and
  9.4 %) and by deaths and exp only split by bot (11.5 and 12.8 %), not split by party group.
- The least sizes in the second table are bot-hours of **different bots** at about a day each: the
  fit comes from samples with fewer bots, so it says what more independent bots buy (4 % takes
  106 k to 242 k bot-hours, 4,400 to 10,000 bots of a day, split by bot), not what a longer run of
  the same bots buys. The page itself finds that most of the spread is between the bots, and a part
  of that persists over time, so more days of the same 1,000 bots gain less than the fit says and
  may level off above the effect. "A few bots for a night decide nothing", as NB10 said, and a day
  of the whole cap decides only a large effect.
- Adena is the quietest figure; deaths and exp are about equally noisy. Chance alone would not
  make deaths this noisy: 10,600 events that fell at random would give a margin of about 3 % at
  the whole run, not 11.5 %. The bots differ from each other in the run (preset, spot, party), and
  that spread is most of the margin.
- Splitting by party group raises the margin by 1.1 to 1.3 times at the whole run: the groups
  carry a part of the spread.

## Run 54a3822

The same computation on the run `54a3822` (`ui.log.final`, 2026-12-23 19:08 to 2026-12-24 19:14,
+02:00), the run that judges the idle-bot fix (#1425). It has no `brain=` on its meter lines (it
predates the new brain's wiring), so every account counts as present; there is no new half in it.

| | `a0f1252` | `54a3822` |
| --- | --- | --- |
| Bots (accounts) | 1,000 | 1,000 |
| Session lines | 1,158 | 1,000 |
| Bot-hours | 23,790 | 24,045 |
| Deaths per bot-hour | **0.445** | **0.735** |
| Exp per bot-hour | 3.17 M | 3.88 M |
| Adena per bot-hour | 655 k | 923 k |
| Party groups | 234 of 2 to 11 bots, 76.3 % of the bot-hours, 236 single | 289 of 2 to 11 bots, 87.2 % of the bot-hours, 128 single |

Deaths a bot-hour are 65 % higher in `54a3822` than in `a0f1252`; exp is 22 % and adena 41 %
higher. The preset mix of the run (from its `bot starts` lines): 450 farmers, 340 supports, 80 PvP
bots, 60 merchants, 40 town bots and 30 workshops.

Margin, P90 of the difference between two random halves, percent of the whole run's rate, at the
whole run (10,000 splits, seed 1):

| Split | Run | Deaths | Exp | Adena |
| --- | --- | --- | --- | --- |
| By bot | `a0f1252` | 11.5 % | 12.8 % | 8.5 % |
| | `54a3822` | **8.58 %** | **10.65 %** | **7.28 %** |
| By party group | `a0f1252` | 14.7 % | 16.5 % | 9.4 % |
| | `54a3822` | **11.04 %** | **13.24 %** | **7.84 %** |

Split by bot, the margin of `54a3822` is 0.75 to 0.86 times that of `a0f1252` (this page does not
explain why), and a split run is read against the margin of its own present half, not against an
older run's. Its least sizes, both halves together (by bot / by party group; "fit" where the run does not reach the
effect):

| Effect | Deaths | Exp | Adena |
| --- | --- | --- | --- |
| 4 % | 112 k / 183 k (fit) | 173 k / 273 k (fit) | 75 k / 88 k (fit) |
| 8 % | 27.9 k / 45.7 k (fit) | 43.2 k / 68.2 k (fit) | 21.6 k / 24.0 k |
| 13 % | 12.0 k / 19.3 k | 16.8 k / 25.8 k (fit) | 9.6 k / 9.6 k |
| 40 % (deaths) | 1.2 k / 1.9 k | 1.9 k / 3.0 k | 0.7 k / 1.0 k |

The run has the figures the verdict needs and the two things it cannot split: 1,000 of 1,000
started accounts have a meter line, and the CPU profile kept with the run (30 seconds, 113 CPU
seconds) carries no `brain` label, so the verdict prints "no sample carries a brain label".

## The verdict of a split run

A split home run (`-brain-new-share`, `docs/cli.md`) writes `brain=` on every meter line, and its
`bot starts` lines carry the preset. The tool then prints, after the margin tables:

- **The halves by brain**: bots, bot-hours, and deaths, exp and adena per bot-hour of each. A line
  without `brain=` counts as present (a log from before the new brain); the output says how many.
  It also counts the accounts that started and have no meter line (their brain is not known) and
  the accounts with a meter line and no start line (no preset). An account seen on both brains is
  refused (exit 1, the line number and no name): the share is drawn by account, so it never
  happens in a real run.
- **Each preset**: its bots and bot-hours on each half and, per figure, the present half's rate,
  the new half's, the difference (percent of the preset's present rate) and the margin of that
  preset beside it, with the reading ("inside the margin", "beyond the margin, new worse|better").
  The preset's margin is by bot, from the present half's bots of that preset (P90 of two random
  halves of them), scaled as below to the preset's own halves; with fewer than four bots of the
  preset on the present half it is "n/a". A preset on one half only is listed with that half's
  numbers and "one half only".
- **The difference beside the margin**, per figure, new half less present half, percent of the
  present half's rate, twice: raw, and weighted by preset. Weighted is direct standardization: the
  difference of each preset that is on both halves, weighted by the preset's share of the bot-hours
  of both halves together, so a half with more merchants than the other is not read as a different
  brain. A preset on one half only is listed and left out of the weights. Both are read against
  the margin by bot and by party group, as "inside both", "beyond one" or "beyond both" with the
  half it favours (more deaths is worse; less exp or adena is worse).
- **CPU and bot-hours by brain** with `-profile`: the CPU seconds of the profile's samples by the
  `brain` label (`present`, `new`, any other value together, no label), each brain's share of the
  CPU against its share of the bot-hours, and the average cores. The decoder is the standard library's
  (gzip and protobuf varints): `go.mod` has no pprof package. Heap cannot be split by brain; the
  process's memory is read against the baseline and the cap by hand.

The margin of a split run is taken from its **present half** alone: random halves of the present
half's bots, the same computation as above, so a real effect of the new brain is not in it. Each
simulated half is half the present half's size, so the simulated difference has a variance that
goes with 4 / Hp (Hp: the present half's bot-hours), while the real difference of a present half
and a new half of Hn bot-hours goes with 1 / Hp + 1 / Hn. The margin is therefore scaled by
sqrt((1 / Hp + 1 / Hn) / (4 / Hp)), the 1 / sqrt(bot-hours) law of the least sizes above: 0.71 for
halves of one size, 1 for a new half a third of the present one, and more for a smaller one
(1.32 for a sixth). The output names the factor. Without it the margin would be too narrow for a
new half under a third of the present one, which is where a switch "from a small share up" starts:
a no-effect simulation on `54a3822` (random "new" halves of its bots, the unscaled margin, by bot)
read a deaths difference beyond the margin 51 % of the time at a share of 0.05, 33 % at 0.10, 11 %
at 0.25 and 3 % at 0.50, where a P90 is meant to give 10 %. The difference and the margin are both
in percent of the present half's rate (of the preset's, in the per-preset table), so they are read
against the same figure. Every verdict also prints the limit below: the halves are not independent.

## The switches of a run

A meter line lists the switches the bot had on (`switches=`, comma separated; a line without the key
names none). After the verdict the tool compares, **inside one brain**, the bots with a switch on
against those with it off (`docs/home.md`, the switches drawn by account). `-switch name` compares
that one; without it, every switch a bot of the brain has.

- Per switch and brain it prints both sides' bots, bot-hours and rates, then the verdict and the
  per-preset table as above with the **off** bots in the place of the present half: the margin is
  taken from them alone, by bot and by party group, scaled to the two sides' bot-hours, and the
  reading says "on worse" or "on better".
- A switch every bot of the brain has, or none has, gives one line saying so: there is nothing to
  compare. An account with the switch in some of its sessions only (a log of two runs with
  different shares) is left out and counted. With fewer than four bots off there is no margin.
- Without `-switch` a log with no present account is refused, as before; with it, the switch is
  compared in the brains the log has.

The off bots and the on bots share a world as the halves of a split run do (Limits, below), and a
small share has a wide margin: a tenth of a brain against the other nine tenths has 1.67 times the
margin of two even halves.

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
  measures how much that would gain. The verdict weights by preset after the fact (above), which
  the margin does not: a weighted difference has less noise than the margin it is read against.
- **The party groups are an approximation** (above): the log has no party at a time, so a group
  is the bots that were most often ordered to join one leader. The share of bot-hours in a group
  of two or more is 76.3 %; the rest is single bots.
- **The halves of a judged run are not independent** and the tool does not make them so: it reads
  what the log shows. The limit is named here with every result (`docs/parties/composition.md`,
  "Halves of a split run"): the halves share spots, the market and the ground, and the
  organizer keeps them out of each other's parties only where it can.
- **The meter's own error.** Adena is the adena earned by the meter's definition: what a shop, a
  private store, a trade or the warehouse moves is not counted, and some adena that was not
  earned is (`internal/botclient/meter.go`, `SessionFigures.Adena`). A new brain is read with the
  same meter, so the margin is of the figure as counted.
- **Hours differ.** Most accounts played the whole run (a median of 86,011 s); the shortest played
  36,795 s. A half's rate is per bot-hour, so this is allowed for, but a short account is a noisier
  unit.
- **The fit is an extrapolation** wherever the run does not reach the effect: it assumes the
  spread of the units stays as it is and that the halves are independent beyond one run's length;
  it counts more bots, not a longer run of the same bots (above).
- **The least size is where the noise equals the effect.** A real effect of exactly that size
  lands above the margin only about half the time, so a run of the least size does not promise to
  show it: a clear verdict needs more bot-hours than the table gives.
- **P90 of the absolute difference** reads both halves alike. A one-sided test of "the new brain
  is worse" uses the P90 of the signed difference, which is about a fifth smaller (the 90th
  against the 95th percentile of a normal), so about 40 % fewer bot-hours for the same effect.
  Whoever judges the run needs that size, not the table's.
