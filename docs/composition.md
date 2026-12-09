# Composition, one fight estimate and fewer hand-written steps

Status: a proposal, written on 2026-12-09 from a review of the whole module at `main` f5d9814 and of
the 23 issues open that day. Nothing here is decided and nothing is filed. The questions for the
owner are in "Owner decisions"; the proposed milestone is M17, and the next free decision number is
D60.

The plan was itself reviewed against the code before it was proposed, for its facts and for
whether its designs would work. That review removed four of the first draft's designs and
reshaped most of the others; "Considered and left out" keeps the evidence.

This plan follows [`structure.md`](structure.md) (M14), which reviewed the module on 2026-11-26. It
does not repeat that review. Where it reaches a different answer than `structure.md` did, it says so
and gives the new evidence ("What changed since M14").

Bot paths name this repository. Function names are given instead of line numbers, which drift.
Ids in this document carry two letters (FE, GD, AC, ER, FM, TR, NR, RS, PQ) that no other plan
uses. "Verified" means read in the code at f5d9814. "Estimate" means counted with a pattern,
not read one by one.

No design in this plan adds a packet kind or changes a packet's bytes. One makes a packet more
frequent (FE2: sit and stand) and states what bounds it. Each delivery row says whether it changes
what a bot does.

## Contents

- [Problem](#problem)
- [Goal](#goal)
- [Server behavior this rests on](#server-behavior-this-rests-on)
- [Design](#design)
  - [1. One fight estimate (FE)](#1-one-fight-estimate-fe)
  - [2. Where an escape lands (GD)](#2-where-an-escape-lands-gd)
  - [3. Errands: one registry, one way to give up (AC, ER)](#3-errands-one-registry-one-way-to-give-up-ac-er)
  - [4. Feature descriptors and composed profiles (FM, TR)](#4-feature-descriptors-and-composed-profiles-fm-tr)
  - [5. Needs (NR)](#5-needs-nr)
  - [6. Rotation from data (RS)](#6-rotation-from-data-rs)
- [Considered and left out](#considered-and-left-out)
- [Owner decisions](#owner-decisions)
- [Testing](#testing)
- [Delivery](#delivery)
- [Risks](#risks)
- [Gaps](#gaps)

## Problem

The owner asked for two things on 2026-12-09:

1. a bot profile that is a composition of reusable parts, instead of one brain that holds every
   behavior;
2. algorithms in place of steps and numbers written by hand, where the bots solve a problem a
   model or a known method solves.

### What changed since M14

`structure.md` measured the brain at 4f17fe2 and chose to keep its shape: "The size of `Brain` is
therefore not duplication to factor out." Thirteen days later the same measures read:

| Measure | 2026-11-26 (4f17fe2) | 2026-12-09 (f5d9814) |
| --- | --- | --- |
| `internal/botclient`, non-test | 144 files, 44,900 lines | 234 files, 70,753 lines |
| Methods on `*Brain` | 883 | 1,614 |
| Fields of `Brain` | about 94 | 134, about 66 of them one feature's state |
| Rows of `playRules` | not recorded | 75, under a 95-line comment that explains their order |
| Calls `Brain.handle` makes on every event | 15 (7 before `World.Apply`) | 28 (14 before) |
| Calls in the arms of `handle`'s type switch | about 50 | about 100, to 75 methods |
| Hook calls in `Brain.send` | 26 (17 on every packet) | 38 (25 on every packet: 2 before the switch, 23 after it) |
| Calls `decide` makes before the first rule | not counted (`structure.md` names 3) | 17 |
| Errand state machines | 9 | about 33: 13 with a step enum, and some 20 that keep flags and times |

Verified, except the counts marked "about": the switch-arm calls, the fields that are one
feature's state and the errand machines without a step enum, which have no definition to count by.

M14 delivered what it planned: `holds`, the trainer on `npcVisit.approach`, `between`, `npcBypass`,
the `karma` and `stop` columns, `alarm`, the wire package. The growth is new feature work on the
same shape (M15 crafter market, M16 demand hunts, party and PvP follow-ups). So the conclusion of
M14 was right for 45,000 lines, and the cost it accepted has since grown by half to nearly double:
files and lines 1.6 times, methods and per-event calls 1.8 times. Of the last 50 commits of `main`,
44 changed the package, 11 of them `brain.go` and 10 `rules.go`.

### Findings

Each is verified unless it says otherwise.

| # | Finding | Evidence |
| --- | --- | --- |
| F1 | **Every feature is a set of `Brain` methods over the whole brain.** Nothing keeps one feature out of another's state. | `shop.go` writes `b.train.doneLevel`; `arrows.go` writes `b.shop.armed` and `b.shop.nextAt`; `warehouse.go` sets `b.proj.due`, `b.chain.due` and two `b.gear` flags; `dropTownErrands` (`party_town.go`) ends eight errands, the class visit field by field; `b.trip.onward = 0` is written from five files outside `travel.go` |
| F2 | **One rule table for every profile.** A farmer's table holds the crafter, workshop, siege and Olympiad rows, and a decision tests every row above the one that matches. A feature is "off" when its policy is the zero value. | `playRules` (`rules.go`); `Persona` has 74 fields; `decide` runs the same 17 ticks for every bot |
| F3 | **A preset is flags and name tests, not a composition.** | `preset` in `cmd/bots/persona.go` (`farms`, `store`, `walks`, `member`, `projects`, `inviters`); `preset.brain` tests `p.name == presetWorkshop` and `p.name == presetPvP`; `soloSupportHealer` (`danger.go`) tests `b.cfg.preset == "support"`; `internal/botparty` compares `c.Preset` with a preset name on a dozen lines (`compose.go`, `demand.go`, `weights.go`, `healer.go`, `plan.go`) |
| F4 | **No mode exists.** Only store mode picks another table. Every other exclusive state is rule order plus rules that test other features' flags. | `inDuel` is read in 11 files, `b.store.active()` in 12, `inBotParty` in 17. "Is an errand running" has seven hand-kept lists with different members: `errandRunning` (`valuables_look.go`), `onErrand` (`partymatch.go`), `townErrandUp`, `townVisits` and `dropTownErrands` (`party_town.go`), `statusErrand` (`partylead.go`) and the errand test inside `tradeReady` (`store.go`). `onErrand` leaves out the shadow, exchange and Seven Signs errands; `townVisits` and `dropTownErrands` have the first two. Whether that difference is a defect is not verified |
| F5 | **The tail of an errand is written again each time.** | Twelve state structs hold an `npcVisit` and eleven use `approach`. Each still writes its own "page opened, send the link, time out, shun or back off". Thirteen reply waits of 5 s have thirteen names. `ruleShadow` and `ruleExchange` are the same function but for one lookup. "Walk to a player, ask for a trade, wait, give up" is written four times (`handover.go`, `partyfare.go`, `partyloot.go`, `valuables_trade.go`) |
| F6 | **One struct holds all game data.** | `TravelMap` (`travel.go`) holds gatekeepers, shops, gear, sets, potions, skills, reagents, monsters, recipes, zones and more; it has 38 methods in 23 files and `cfg.Travel.` is written 210 times |
| F7 | **The fight is modeled three times, each with a different part missing.** | `charmodel.Value` (gear) counts MP and rest but no potions, party or servitor. `packFight` (`danger.go`, spots) counts potions, party and servitor but none of the bot's own MP (a healer's MP caps the crew's heals). Both price one attack: the faster of the plain hit and the first rotation step that deals damage (`killAttack`). The rest thresholds use neither: they are percents written per class |
| F8 | **Class play is 55 hand-written rows.** | 9 line kits and 46 profession kits in 22 `kits_*.go` files; about 700 step, heal, buff and toggle literals; about 1,200 gate fields. About 40 % of them repeat datapack data: `From`, the non-branch `Weapons`, `Charges`, `Undead`, `Buff.Party`. `TestBehaviorRowsShipped` (`build_rows_test.go`) exists to check the two copies against each other, where the datapack is on disk. `Step` has 29 gates and one `passes` condition. 52 `Thresholds` blocks and three shared sets hold about 400 HP and MP percents |
| F9 | **"What do I need to buy" is gathered by hand in four places with different members.** | `shopWants` (`budget.go`, 16 sources through `Brain.wants`), `marketWants` (`market.go`), `sourcePieces` (`ledger_sources.go`) and `prepShort` (`townprep.go`, three sources). Where an item comes from is the first match of a fixed order (`ledgerIndex.source`), not the cheapest |
| F10 | **Tests reach into the brain.** | About 300 of the package's 496 test files read or write a field of a brain's sub-struct, some 3,000 times (estimates). Any move of state pays for this |

What is in good shape and stays as it is: the wire package and its boundary test; the world model
(`World` is plain state; besides `Apply` the brain writes into it in about eight places, the
prompts it answers and the skill holds); the pure planners
(`internal/charmodel`, `internal/craftplan`, `internal/botparty`, `internal/nav`), which take values
in and give values out; the ordered rule table as the way a bot decides; the pacer and the login
gate.

### The open issues say the same

The 23 open issues were read on 2026-12-09. No pull request was open. Ten bear on this plan:

| Issue | What it reports | Which finding | Where this plan takes it |
| --- | --- | --- | --- |
| #1068 | Bots sit a third of the time, nearly all for MP; fighters rest from 20-25 % to 80-90 % MP; a resting leader holds its party | F7, F8 | FE2 |
| #980 | Spots ranked by value: adena up 4-13 %, exp up 3-11 %, deaths up about 40 %. "The value ranking does not price a death" | F7 | FE3a, then FE3b; question PQ1 |
| #773 | Low-level mystics died about 75 times each. A breaker shipped (#808); the fit is still a fixed margin | F7 | FE3a judges a spot with its neighbors; the breaker stays; the live acceptance stays the owner's |
| #1045 | Carry parties break because the leader is on a town errand. #1052 shipped `Status.Errand` on one more hand-kept errand list (`statusErrand`) | F4 | AC1 puts the list on the registry; the live acceptance stays open |
| #1051 | Which trainer step fails in Gludio is unknown; #1050 added a `why` to one errand | F5 | Nothing for the trainer: its `why` shipped with #1050 and waits for a home run. ER1 gives the other errands the same line |
| #776 | The shadow rental and the list 1001 exchange have not fired once live in four home runs, three of them with all of MS1-MS6 in | F5, F9 | Their gate is found first; they are not merged before that (ER4) |
| #901 | No workshop has learned a C-grade target, so no store sells C gear. Scrolls reach workshops since #1005 (13 sold on the last run, one C-grade); the workshops are still under level 40 | F9 | Nothing to build now; its live check is an acceptance case of NR2 |
| #1077 | A sale trip plans from the nearest town; the Scroll of Escape lands in the restart region's town | F6 | GD1, as M16 follow-up work |
| #1072 | A demand party's leader plans no trip to its hunt spot; `claimHuntSpot` lacks what `pickSpot` has | F1 | FE4, as M16 follow-up work |
| #950 | `TestLiveSupport` flakes beside other party scenarios: the bot casts nothing after its buffs | — | RS2 waits for it |

Left alone, with the reason: #640 and #315 (navigation; the town tour that would have read them
is left out), #1064 (no route to a Dungeon Gatekeeper: a map question), #850 (swim
speed, waits for fatal10110/acis_golang#5590), #5, #1074, #1075 and #735 (the live harness), #661
(backlog), #398 and #990 (home-run measurements only the owner can run; "Testing" asks for both
before FE2), #1053 and #1060 (M16's epic and its acceptance). M16 has five open issues: this plan
takes two of them as M16 follow-up work (#1077 in GD1, #1072 in FE4) and leaves the rest of M16's
code alone until #1060 closes (PQ6).

## Goal

1. One model of a fight at a spot, pure and in `internal/charmodel`, that the spot fit, the rest
   rule and the spot value read. It gives #1068 the MP number it needs and #980 its missing term.
2. A preset is written as a list of named parts, each part one feature's policy and wiring. No
   code branches on a preset's name to choose behavior; names stay keys of weights, flags and the
   panel.
3. A feature declares its rules, its per-decision ticks, its send hooks and its errands in one
   descriptor next to its code, and says for which brains it is on. One checked-in table shows
   which features each preset plays. A feature's event hooks stay in `Brain.handle`, and its
   state stays a field of `Brain`: "Considered and left out" says why.
4. "Is an errand running" has one registry behind it, and every errand gives up with the same log
   line and counter, naming the step and the reason.
5. Gates that repeat the datapack are generated from it into a table the build holds, with a
   check that runs in PR CI, which today's check does not.
6. A scorer built on the model checks the hand-written rotations and names where they disagree.

How far this goes toward the two things asked ("Problem"), said plainly:

- *Composition.* A preset becomes a readable list of parts, and a table shows the features each
  one plays. A brain still holds every behavior: one rule table, one `handle`, every feature's
  state. A brain built only from its profile's features is FM2b, a proposal this plan does not
  commit to, because what can switch a feature on at run time has to be settled first.
- *Algorithms.* What is replaced by a model or by data: the level a Damage bot stands at from an
  MP rest (FE2), about 400 of some 1,200 gate fields (RS0), and the blind spot of the spot fit
  (FE3a). What is checked by a model but still written by hand: the rotations (RS1). No
  hand-written errand step is replaced; the review found the errands share too little for that.

Non-goals:

- a rewrite of the brain. Every step keeps the ordered rule table, one goroutine per bot, the
  injected clock and tests of the form "events and a clock in, packets out";
- a behavior tree library, a rule engine, a planner inside an errand, a learned policy for the
  rule order or the rotation. `structure.md` declined these and the reasons hold;
- `Brain.handle` as lists of hooks, one data type for every errand, and `TravelMap` in parts. This
  plan's first draft proposed all three; its review against the code found they do not hold
  ("Considered and left out");
- changing what `internal/botwire`, the pacer or the login gate do;
- navigation changes. #640 and #315 stay with M7, #1064 with M13;
- server changes.

## Server behavior this rests on

This plan sends nothing new, so it rests on little. The server checkout was not available to this
review; the rows below are taken from the bot's code and the issues that cite the server, and each
PR that depends on one reads the server first, as CLAUDE.md section 2 asks.

| Topic | Behavior | Source |
| --- | --- | --- |
| Where a Scroll of Escape lands | The town of the restart region that holds the character, not the nearest town. Whether a character's race or karma changes the point or the region was not read | #1077 (`model/restart/restart.go`, `mapRegion`, `PointIndexAt`); the bot's `TravelMap.restartRegion` (`supply.go`) |
| What a kill costs in MP | A cast takes `mpInitialConsume` and `mpConsume` | `killAttack` (`danger.go`), which cites `cast/controller.go` `CanCast` |
| MP regeneration, standing, sitting and in combat | Not read for this plan. FE2 reads the server's formulas before its first PR | to do in FE2 |

## Design

### 1. One fight estimate (FE)

**Today.** The arithmetic of one bot against one monster is pure and in `internal/charmodel`
(`TimeToKill`, `TimeToDie`, `TimeWithServitor`, `TimeTogether`). The model of a fight at a spot is
in the brain:

- `Brain.packFight` (`danger.go`) loops over the monsters it is given, weighted by their spawn
  counts: the spot's aggressive ones (`Spot.Mobs`) for the fit. For each it takes the faster of the
  plain hit and the kill step, then the servitor's share (`servitorModel`) and the crew's
  (`crew.kill`). The time to die is the bot's HP plus the HP of potions (`potionsHeal`) and of the
  crew's heals (`crew.healed`) over the pack's mean damage rate. It counts none of the bot's own MP;
  a healer's MP caps the heals.
- `memberDie` (`party_member_fit.go`) repeats the loop for a party member's time to die.
- `killTime` (`earn.go`) and `crewKill` (`partyhunt.go`) wrap `packFight` with the earning margin
  and hand it every monster of the spot (`Spot.Monsters`), aggressive or not. So the fit and the
  value are judged on different packs, and the pack is an input of FE1's function.
- `charmodel.Value(p, role, target)` is the gear score, against one target. Its Damage branch is
  kills a minute with the MP of the casts and a rest that wins it back. Its Support branch is HP
  healed a minute over a survival floor.
- `ruleRest` sits under `SitMP`, or under `MPReserve` when that is higher and the bot knows an
  attack skill, and stands at `StandMP`. All three are percents from the class row. It asks no
  model.

The kill step is the first step of the rotation that deals damage, is no sustain step and is not
for undead only (`killAttack`, `spotAttack`).

**FE1, the pack fight as a pure function.** The loop moves to `internal/charmodel`, with what the
brain adds today passed in as data:

```go
// Fight is how one kill at a spot goes for a bot, on average over the pack. Times are in
// seconds, as packFight has them today.
type Fight struct {
	Kill   float64 // time to kill one monster, with the servitor and the crew
	Die    float64 // time the pack takes to kill the bot, at the margin given
	MP     float64 // the bot's MP one kill costs
	HPLost float64 // the bot's HP one kill costs, before potions and heals
}
```

Inputs, all values:

- the bot's profile and its kill step, if it has one;
- *targets*, the monsters it kills, and *threats*, the monsters that hit it, each with spawn
  counts. They are the same list today (the spot's aggressive monsters for the fit, every monster
  for the earn rate); FE3a makes them differ;
- the margin and the number of fights the potions and heals are shared over (`spotPack`), since
  `Die` is a number at a margin;
- the servitor's profile; the crew's Damage members (profile and attack); the crew's healers
  (profile, heals, MP). `crew.kill` and `crew.healed` are `charmodel` arithmetic over these
  already, so they move with the loop and are not passed as functions;
- the potions as two numbers, the HP the carried ones hold in all and the best rate one heals
  at. `potionsHeal` reads the travel map, the persona and the inventory, which stay in the
  brain; its cap by the kill time, which is found inside the loop, moves with the loop.

The function also reports that it cannot judge, for `packFight`'s three such cases (no profile
to price, no attack to price, no monster with HP and P.Def).

Outputs: `Kill` and `Die` are `packFight`'s two results. `MP` is new: for each target where the
kill step is the faster way, the casts that fit in the shared kill time times `MPCost`, weighted
as the kill time is. `HPLost` is new: the kill time times the threats' mean damage rate. Whether
the bot wins without its kill step is a second call with none.

- `packFight` and `memberDie` are rewritten on it, a PR each. `killTime` and `crewKill` follow
  without an edit, since they wrap `packFight`.
- `Value` keeps both of its branches. Its Support branch values a heal cycle, which a fight at a
  spot does not express. The gear score is not given potions or a party by FE1.
- FE1 changes no number, and the existing tests cannot show that: they compare to a tenth of a
  second. So each PR keeps the old body as an oracle and a test compares old and new with `==`
  over a matrix (spot, profile, margin, crew, servitor, potions). The oracle is deleted in the PR
  after.

What FE1 buys: the model can be tested as a table of values, with no brain to set up; it has the
MP figure that #1068 asks for; and FE3a and RS1 get one function to extend.

**FE2, rest on need (#1068).** The issue's "Wanted" is the design. Four things have to be said
that the issue does not say.

*Scope.* FE2 applies to bots in the Damage role whose persona fights no players. A Support bot
keeps its row's levels: a solo healer's wide spot margin is an owner decision (#977, #996) made
so that it dies less, and #990 is measuring that. A persona keeps them too when any of
`Persona.PvP.Hunt`, `ForceAttack`, `Arenas` or `Siege` is set, because `aboveStand`
(`pvp_finding.go`) lets a bot start a PvP hunt, a siege fight or a fight inside an arena only
above its row's stand levels: a bot that stood at the MP of two monster kills would either pass
that gate too early or, with the gate left on the row's level, never pass it. Both can follow
once FE2 is measured.

*The levels.* The rotation casts an attack only while MP is at `MPReserve` or over (`underReserve`
in `fight`, `combat_rules.go`). So MP that covers a fight is `MPReserve` plus what the fight
costs, not the larger of the two as the issue words it. The issue also says the toggles "keep
their present rate", which shorter rests cannot ("Pacing" below). FE2 records both differences on
#1068.

| Level | Today | With FE2 |
| --- | --- | --- |
| Sit for MP | under `max(SitMP, MPReserve)` for a bot with an attack skill | the same; never for a bot whose estimate passes its spot margin with no kill step and whose kit lets it hit under the reserve (`MeleePolicy.allows`) |
| Stand from an MP rest | `max(StandMP, the sit level)` | `MPReserve + Fight.MP × cover`, raised to the sit level plus a band where it is under it, and never above today's level |

`cover` (how many kills the MP should cover) and the band are persona defaults (D6); the PR
proposes 2 and 10 points. With both bounds, FE2 never starts a rest that today's rule would not
start and never makes one longer. The estimate is over the spot the bot holds, wherever it
stands. It is computed when a rest starts, not at every decision, with the potions, the crew and
the level the bot has then.

*Every reader of the thresholds.* FE2 puts the two levels behind one function and says what each
present reader does:

| Reader | Reads | With FE2 |
| --- | --- | --- |
| `ruleRest` (`rules.go`) | `SitMP`, `StandMP`, `MPReserve` | the new levels, for a rest it starts itself |
| the craft steps (`crafter_make.go`, two places) | start a rest themselves (`b.resting = true`) when MP is under a recipe's cost, and count on `ruleRest` to hold it to `StandMP` | unchanged: a rest another rule started (`restFor` 0) keeps today's stand level. A unit case pins it |
| `aboveStand` (`pvp_finding.go`) | `StandHP`, `StandMP` | unchanged, and its personas are out of scope |
| `ruleHeal` (`support.go`), the party buffer (`party_buffer.go`), Relax (`rotation.go`), raise (`raise.go`) | `SitMP` | unchanged |
| `fight` (`combat_rules.go`) | `MPReserve` | unchanged |

A persona's own `SitMP` or `StandMP` still wins. It is read from `Persona` itself, before
`Persona.override` merges it into the build's thresholds, where it can no longer be told apart. A
bot with no spot to price (a party member, a walker) keeps the row's levels.

*What a shorter rest does not do.* MP a bot spends has to come back. If it comes back faster
sitting than standing, as the bots' rest rule assumes (the server's rates are not read yet),
standing at a lower level makes rests shorter and more frequent, and by itself does not change
the share of time spent resting. The share falls only when a bot spends less MP (the plain hit
where it wins) or waits less (the party rules). So FE2's first PR changes no behavior. It reads
the server's regeneration and writes an MP budget for each class row and level band: MP an hour
spent on kills, on the kit's rebuffs at their durations and on heals, plus what a rest itself
costs (two toggles, the settle time), against the MP that comes back standing. It names, for each
row, the lever FE2 has: the plain hit, the party rule, or none. #1068's two classes that rest
most are buffers, who spend their MP on rebuffs; the table says whether "rest under 10 %" is
within reach for them before a rule changes. It is a test that prints a table, on a machine with
the datapack.

The party rules only remove holds:

- A Damage leader skips its own MP rest while the party is healthy. It keeps it when a healer's
  MP is under the heals one fight needs (`Fight.HPLost` against what the healers' MP pays for) or
  when its estimate does not pass without its kill step.
- A member stands when its leader stands, unless its own HP or MP is under its sit level.
- A buffer rests up to the cost of its next rebuff plus its role's reserve, and never above
  today's level. This is the one rule for a role other than Damage, and it gets its own PR and
  switch.

Pacing: no new packet kind, but more sit and stand toggles an hour, so FE2 states the bound for
each way a rest ends. The ceiling for all of them is today's: one toggle is in flight at a time
(`toggleSettle`, 2 s).

- *At the stand level.* The rest lasts at least the time sitting regeneration takes to refill
  the band. The PR gives that time in seconds for the row that regenerates fastest.
- *Attacked, or the leader engages.* Both exist today and FE2 does not change them: the rest
  resumes after the fight, as now.
- *The leader stands.* This one is new, and it can repeat, since a leader stands most of the
  time. A member that stood with its leader does not sit for MP again for `restGap`, a persona
  default the PR proposes at 30 s. During the gap rule "rest" passes and the rules under it run:
  the member follows and assists, with the plain hit if its kit allows one under the reserve,
  and otherwise casts nothing, as it would sitting. HP rests are not held. For this path the
  worst case is two toggles in a `restGap`, four a minute.

Each of FE2's behavior changes (the levels, the plain hit, the party rules, the buffer's rest) is
its own PR behind its own persona switch, so one home run can run them on parts of the fleet and
tell their effects apart.

`SitMP` and `StandMP` of the class rows keep their numbers. They remain the upper bound and the
fallback.

**FE3, a spot's deaths (#980, #773).** #980's home-run check measured where the extra deaths came
from. At the same spot, class and band, deaths were unchanged (1.01 and 1.03 an hour). The rise
was at spots with under an hour of earlier use (2.43 deaths an hour against 1.14) and in deaths
to aggressive monsters that are not from the bot's spot (1,482 to 1,885). Net adena and exp an
hour were still up with those deaths in.

Two conclusions follow. The model's blind spot is what stands around a spot, since `packFight`
judges only the spot's own monsters. And a price for a death derived from the time and exp it
costs would likely not change the ranking: the run shows the gain is larger than the exp a
death takes. (The time dead and the way back are outside the stay records, since a death ends the
stay.) The check's author put the question to the owner as whether 40 % more deaths for 4 % more
adena and exp is the intended trade. That is a number the owner sets (PQ1).

*FE3a, the monsters around a spot.* In order:

1. A measurement, no behavior change: from the death records (`deathLog` writes the killer's
   template and whether it is off the spot, #852), list who killed bots at spots they had used
   for under an hour. If the killers are monsters of neighboring makers, step 2 is the fix. If
   they are not (a bot dying on its way, a train another player led), FE3a stops there and says
   so on #980.
2. A spot's threats gain its neighbors: the aggressive monsters of other makers whose territory
   lies within their aggro range of the spot's, with a weight for how much of the spot they
   reach. `internal/datapack` computes them once, at load, from the spawn makers
   (`Spawnlist.Makers`: every territory, every aggressive spawn) into a new field of `Spot`. The
   spot list cannot give them: `Spot` holds a maker's first territory and one aggro range, the
   largest, and `Datapack.Spots` leaves out the makers that are no farming spot (event,
   banned-area, boss and quest makers), whose monsters kill too. The neighbors enter the damage
   rate and the pack size only (FE1's threats). They do not enter the kill time, since the bot
   does not choose to kill them, nor the value's drops.

FE3a changes which spots fit. Its acceptance is the number its own measurement gives: deaths to
aggressive monsters that are not the spot's (in the death record: `spot` set, `npc_of_spot`
false, `npc_aggro` true; without `spot` the flag is false for any bot that is not farming) per
farming hour, against the same number from the run before. #980's "unfamiliar spots"
cannot be used again, since by then those spots have hours. Adena and exp an hour must not fall
below that run. Step 1 needs the logs of the runs #980 compared, which only the owner has.

*FE3b, what bots met there.* Only if FE3a's home run still shows the gap, and behind a flag that
is off by default. It is `structure.md`'s OP2 without the exploration, so it is one half of open
question SD4 and needs the owner's answer (PQ2):

- a process-wide table of exposure and deaths by spot, level band and role, with one owner (its
  mutex), bounded by spots times bands times roles, and decayed with a half-life;
- fed every few minutes of a stay and at its end, not at the end alone. A death ends a stay
  (`diedAtSpot`), so a table fed at the end hears of every death at once and of a survivor's
  hours only when it leaves, and overstates the rate;
- solo stays and deaths to monsters only. The stay record counts every own death today, a PvP
  one included, so it gains the killer's kind;
- the rate for a cell is its deaths over its hours, shrunk toward the fleet's pooled rate for
  that band and role. The prior is that pooled rate, not the model: for every spot that fits,
  the model says the bot does not die;
- the rate scales the keys of `claimOrder` that are a value an hour (the hunt value, the party
  exp rate), and the earning mode's rate (`earnOrder`), by `1 / (1 + deaths an hour × hours the
  owner prices a death at)`. `claimOrder` compares its keys one after another, so the order of
  the keys does not change, and a bot ranked by the walk alone is not touched;
- stays are kept today only with an outcome queue (D47: off unless `-outcome-log`). The flag
  turns the bookkeeping on without the log; it is one `spotStay` a bot, which `Brain` already
  holds.

The filter and the death breaker (#808) stay as they are in both steps. OP1 (learning the kill
and damage factors) stays as `structure.md` proposed it.

**FE4, one way to claim a spot (#1072).** `claimHuntSpot` (`demandparty.go`) builds candidates,
claims and sets the visit itself, without the far path of `claimSpot` (the gatekeeper trip, the
carry and fare rules). FE4 makes the demand hunt a filter and an order passed to `claimSpot`, so a
demand leader plans the trip as a band leader does, and the organizer admits a spot by trip cost
(`internal/botparty/demand.go`, `huntSpot`). #1072 is an M16 issue: FE4 is M16 follow-up work,
sequenced by whoever closes M16, and this plan only gives its direction.

### 2. Where an escape lands (GD)

**GD1 (#1077).** `nearestTown` (`status.go`) is called from 15 files; `restartRegion` from three
(`ads.go`, `valuables_hold.go`, `valuables_round.go`). The two answer different questions: "which
town is closest to walk to" and "where does a Scroll of Escape or a restart put me". GD1 adds one
function for the second on `restartRegion` and goes through every `nearestTown` call, naming for
each which question it asks. The PR lists them. The known wrong ones are the trips that start
with a scroll, which #1077 names: `saleTown` (`scrollsale.go`), `gearTown` (`gear_town.go`) and
`buyTown` (`customersale.go`). A unit test uses #1077's real point, the Turek spot at (-63281,
101365), where the two towns differ.

Before the function's signature is fixed, the PR reads the server's choice of restart point: if a
race or karma changes it, the function takes the character and not a point alone.

#1077 is an M16 issue and `scrollsale.go` holds M16's customer sale, so GD1 is M16 follow-up work
as FE4 is. It changes behavior only where a bot planned from a town it would not land in.

### 3. Errands: one registry, one way to give up (AC, ER)

**Today.** "Is an errand running" is answered by seven hand-kept lists (F4). They differ in
members, and also in what they test and what they return: `onErrand` tests `b.train.npc != 0`
where `townVisits` returns the trainer's two visits and `dropTownErrands` tests three fields;
`market.active()` and `market.v.active()` test different fields; `statusErrand` returns a name by
the last rule taken; `townErrandUp` is "an errand and no trip". Giving an errand up differs too
(`shop.teleported`, `wh.fail(WarehouseUnreachable)`, three fields of the class visit).

After the page of an NPC opens, each errand writes its own steps, and they are not the same steps.
The dyes loop over removals and draws, and a draw is answered by two events in either order. The
class master picks its link from the open page and is answered by a `UserInfo` with another class.
The trainer loops pick, info, learn for each skill. The warehouse is stepped by its own rule and by
other features' (`stepWarehouse`, called from the valuables round and look). A silence means
something different in each: back off the errand (class master, dyes), drop that part of the visit
and go on (shop), talk again (trainer), fail the request and double the gap to the next one
(warehouse). The Newbie Guide waits for no answer at all.

What they do share is small and mostly missing: when an errand gives up, nothing says which step
failed. #1051 was that case. Nobody knew which step of the trainer failed in Gludio, so #1050
gave that one errand a `why` (`giveUpTrain`), which the next home run reads.

**AC1, the registry.** Two PRs.

1. Tests only. For each of the seven lists, a table test pins its answer for every errand in each
   of its states (idle, walking, page open, waiting, done). This pins the differences in
   predicate as well as in members, and makes them readable in one file.
2. An entry per errand, in one explicit table:

   ```go
   type errand struct {
   	name string
   	// running reports whether the errand is under way.
   	running func(b *Brain) bool
   	// visits are the NPC visits the errand holds, for the rules that step a town errand.
   	visits func(b *Brain) []*npcVisit
   	// town marks an errand that takes the bot to a town NPC.
   	town bool
   	// drop gives the errand up, as its own code does today.
   	drop func(b *Brain, now time.Time)
   }
   ```

   A list becomes a filter over the table where the tests of PR 1 show the same answer. A list
   whose test differs keeps the difference, written as a named exception. Each exception is then
   either explained by a test or removed, with the owner, one a PR.

`statusErrand` keeps its lookup by the last rule: the registry gives it the names.

**ER1, one way to give up.** One function, called where each errand gives up today:

```go
// giveUp records that an errand stopped at a step, and why: one log line and one counter.
func (b *Brain) giveUp(e errandID, step errandStep, why giveUpReason, now time.Time)
```

It sends nothing and changes no decision. It gives every errand the line #1050 gave the trainer
and adds the counter. `giveUpTrain` calls it and keeps its own line until #1051 closes: that
issue's next step is to read exactly that line, and a test pins it. Two details:

- the errand, the step and the reason are typed constants, not free text. The metrics registry
  has fixed slots, registered when it is built, and counts any other name as "other"; it gets
  the errand names and the reasons from ER1's lists at construction;
- eleven errands give up when `approach` returns false, which today hides three causes: the NPC
  is not at its spawn, the walk is unreachable, the clicks ran out. `approach` reports which, so
  the most common give-up is not logged with a guess.

The errands that visit an NPC come first, in two PRs: all but the three in `scrollsale.go`,
`customersale.go` and `supplytrip.go`, then those, after GD1. The errands that trade with a
player give up in `handover.go`, `partyfare.go` and `partyloot.go`, and follow with ER5.

**ER2, the wait, if ER1 shows it is needed.** A proposal, judged on ER1's first home run. The
class master's wait for its answer and the dyes' wait for two events would each become one value:

```go
type await struct {
	what  errandStep
	until time.Time
	then  onTimeout // fail the errand, talk again, or go on
}
```

Each errand keeps its own rule function and its own steps; only "what am I waiting for, until
when, and what then" moves. `npcVisit.waitUntil`, which twenty files read, is left alone. The
Newbie Guide has no wait of its own to move. The warehouse, the crafter's cycle, the store and
the valuables round stay as they are, and the trainer waits for #1051's cause. ER2 changes no
behavior and the errand's own tests are the proof: no retry is added, and the warehouse's gap
between opens (`warehouseOpenGap`, doubled on a timeout) stays the warehouse's. After ER1 it buys
little, which is why it is a proposal.

Whether a data type for a whole errand is wanted is not proposed ("Considered and left out").

**ER4, the multisell errands, after #776.** The shadow rental and the list 1001 exchange have not
run on a home run (#776). `ruleShadow` and `ruleExchange` are the same function but for one
lookup (F5): a literal duplicate, not a new mechanism, and they become one function with two
offers. Not before the gate that keeps them
from firing is found and a home run shows them fire: merging code that never ran live would hide
which of the two is broken. #776 stays its own issue; this plan has no row that fixes it.

**ER5, the trade approach.** "Walk to a player, ask for a trade, wait, give up" becomes one helper
with the four present users (`handover.go`, `partyfare.go`, `partyloot.go`, `valuables_trade.go`),
and the trade-turn guard they repeat becomes one function. Four instances pass `structure.md`'s
bar of three. M16's last PRs changed `handover.go` and `partyloot.go`, so ER5 waits for #1060.

### 4. Feature descriptors and composed profiles (FM, TR)

**FM2, a preset is a list of parts.** This is the composition the owner asked for at the level
of a profile, and its first step needs no change to the brain.

Today a preset in `cmd/bots/persona.go` is a persona constructor and six flags (`farms`, `store`,
`walks`, `member`, `projects`, `inviters`), and `preset.brain` turns them into a `BrainConfig`
with two tests of the preset's name (`presetWorkshop`, `presetPvP`). The preset's other fields
(`help`, `datapack`, `class`, `line`) are read elsewhere and stay fields. FM2 writes a preset as
its parts:

```go
// part is one feature's policy on the persona and the shared pieces it needs.
type part struct {
	name  string
	apply func(cfg *botclient.BrainConfig, s shared)
}

var presets = []preset{
	profile("farmer", damage, farms, walks, clanMember, projects),
	profile("support", healer, farms, walks, clanMember, projects),
	profile("workshop", workshopCrafter, farms, walks, workshopStore),
	profile("pvp", pvpFighter, farms, walks, clanMember, projects, sevenSigns),
	// ...
}

func (p preset) has(x part) bool
```

- Each flag becomes a part, and each name test becomes a part (`workshopStore`, `sevenSigns`). A
  part has a name because code outside `preset.brain` asks what a preset has: `walkReady`
  refuses a walking preset without navigation (D13a, `geo.go`), the panel disables one (`ui.go`),
  the flag checks and the swarm's options read `store` and `inviters` (`swarm.go`), and five
  tests read the flags. They move to `has`.
- Parts apply in the order listed. What `preset.brain` does besides the flags stays a fixed tail
  with the same result as today: the item index on the persona, the valuables wiring keyed on
  the persona's own policy, and the two wraps of `JoinParty`, the claim first and the authority
  second, so that a GM's invitation is never limited by the claim.
- Proof, with no behavior change: a test builds every preset's `BrainConfig` over a matrix of
  `shared` values (with and without the travel map, the stores, the ads) and compares its data
  fields with what `preset.brain` builds today. Function fields cannot be compared; the tests
  that probe them exist (`party_test.go`, `crafter_test.go`, `persona_test.go` in `cmd/bots`) and
  stay unchanged.
- What still names a preset afterwards, as a key and not as a branch on behavior: the
  `-seven-signs` and `-workshop-budget` flag checks, the validation and lookup of the workshop
  preset for `-workshops`, the panel, and the organizer's weights by preset
  (`botparty.Weights.Preset`).

A later step, on the hubs and after #1060, splits the persona constructors of `botclient`
(`DefaultPersona` in `rules.go`, `TownPersona`, `WorkshopPersona`) the same way, a policy a part.
Until then the parts are the ways presets differ, and the twenty-odd policies every preset shares
stay inside `DefaultPersona`.

The sketch names the parts by today's flags. The PR takes the list from the code, preset by
preset.

**TR1, traits instead of preset names.** `internal/botparty` asks a preset's name where it means a
capability. Its 14 comparisons test two names for four things: "seats as a healer" and "plays the
Support role" (`PresetSupport`), "joins only a party that keeps its loot" and "receives a hunt's
items by its hunt targets" (`PresetWorkshop`). `Candidate` gains those as fields. The first PR fills
them from the preset's name where the candidate is built (`internal/botregistry`, and the `cand`
helper of `botparty`'s tests) and changes no behavior. The second, after FM2, fills them from the
parts through a hook of the registry's config beside `PresetClasses`, and `soloSupportHealer`
(`danger.go`) reads the trait the same way. A new preset then needs no edit in `botparty` but its
weight.

**FM1, a feature's descriptor.** Each feature has a descriptor next to its code, and one function
lists them:

```go
type feature struct {
	name string
	// on reports whether a brain with this configuration plays the feature: its policy is
	// not the zero value and the shared piece it needs is wired.
	on      func(cfg *BrainConfig) bool
	rules   []rule    // placed by name in ruleOrder
	ticks   []tick    // run before the rules of each decision; placed by name in tickOrder
	sent    []sentHook // run after every packet the brain sent; placed by name in sentOrder
	errands []errand  // the feature's entries of the errand registry (AC1)
}

// featureTable lists every feature, kernel pieces too.
func featureTable() []feature { return []feature{shopFeature(), trainerFeature() /* ... */} }

// ruleOrder, tickOrder and sentOrder are the three orders, by name, each in one place.
var ruleOrder = []string{"dead", "prompt" /* ... */}
```

- **How the tables are built.** Not as a package-level literal. Once the errand lists read the
  registry (AC1), a rule reaches it (`ruleStore` to `tradeReady`), and a package variable whose
  initializer holds that rule and is read by it is an initialization cycle, which Go rejects. So
  `featureTable` is a function, and the built tables (the rule tables, the hook lists, the
  registry) are kept in a package variable that has no initializer and is filled once, under a
  `sync.Once`, by the accessor every reader calls. It cannot be filled from `NewBrain` alone:
  `RuleNames` runs before any brain exists (`cmd/bots` builds the metrics registry from it). A
  `sync.OnceValue` package variable would not do either, since its initializer holds the rules.
  No `init` registers anything. `playRules` becomes that accessor, and its readers (eight test
  files and four call sites) change one token each. AC1's registry is built the same way from
  the start. FM1's first check is `go vet` on the first descriptor.
- **Rules.** The order stays in one place, as a list of names under the comment that explains it
  today. Features supply the rows. A test checks that every name in `ruleOrder` is supplied by
  exactly one feature and that no row is left out. `storeRules` takes the functions of its five
  shared rows from the same descriptors and keeps its own columns (its "store" row has no
  `stop`) and its own hand-over row.
- **Ticks.** `decide` makes 17 calls before the first rule. Fourteen return nothing and become
  ticks, placed by `tickOrder` in today's order. A feature may supply more than one: the party's
  travel code has two, eight calls apart. Three calls return a value `decide` uses (`summonGate`,
  `bufferStays`, `playerTownTick`); they stay named in `decide`, at their places, and split the
  ticks into runs of six, seven and one, which `tickOrder` marks.
- **Send hooks.** `send` ends with 23 calls that run on every packet. They become send hooks,
  placed by `sentOrder` in today's order; the walker's is the first. Two take another argument
  (`newbie.sent` the level, `learn.sent` the recipe book), which their descriptors read from the
  brain. The two calls before the switch and the calls inside its arms stay where they are.
- **`on`.** FM1 does not use it to leave anything out: every brain keeps every row and hook. It
  is there so that one test can write a checked-in table of preset against feature, which is the
  composition of every preset, readable in one file and checked in CI. The presets are in
  `cmd/bots` and `feature` is unexported, so `botclient` exports one function that names the
  features a configuration plays, and the test calls it with a fixed `shared` value. A feature
  that a class row or a run-time order switches cannot be answered from the configuration; the
  table marks it "by class" or "by order" and does not guess. `on` is also the first half of
  what FM2b would need.
- **Proof.** A tests-only PR lands first, on `main` as it is: a golden list of every row of
  `playRules` and `storeRules` (the name, the function's name, `karma`, `stays`, the name of
  `stop`'s function). FM1's rule PR must leave that file unchanged. For the two hook lists there
  is no such before. The orders are flat lists of names in one file, written in the PR beside the
  calls it deletes, so the proof is that diff, N calls against N names in the same order, and the
  existing tests.
- **Cost.** A decision makes fourteen indirect calls where it made fourteen direct ones, and a
  send twenty-three. The PR carries a benchmark of a decision and of a send, before and after.

FM1 overturns one ruling of `structure.md`, which left "the other wiring sites (`wake`, `decide`,
`start`, `NewBrain`, `Run`'s select)" explicit because "a list would hide when it runs". It
overturns it for `decide`, and applies the same to the trailing calls of `send`, which
`structure.md` discussed under BR1b and left as they are. The evidence is the growth: `decide` made
three such calls then and makes 17 now, `send` 26 and now 38. The answer to "a list would hide when
it runs" is that each order is one flat list in one file. `wake`, `start`, `NewBrain` and `handle`
stay explicit: their calls are few, or their order is a contract a list cannot keep ("Considered and
left out").

FM1 is not BR1b. BR1b (open question SD5) is a `sent` hook on a rule row, which sees only that
row's packets; FM1's send hook is today's every-packet hook, moved. SD5 stays open and FM1
neither needs nor blocks it.

**FM2b, a table per profile.** A proposal that waits for FM1 and the owner (PQ4). A feature would
be off for a brain, and its rows, ticks and send hooks left out, when `on` is false and nothing
at run time can turn it on. The second half is the hard one. A session changes the bot's class;
a GM or the panel orders a follow, an assist, a stay or a join; the organizer changes the party
slot; `wireMember` and `wireWorkshop` wrap persona hooks other features call. Features with
effects outside the bot stay on whatever the persona: the door table, the stay record, the use
meter, the status, the party claims and the stop loop. `RuleNames` and `statusErrand` need the
union table. The gain is a brain that holds only what its profile plays, which is what the owner
asked for; it is not speed, since a row that does not apply returns on its first test.

**FM3, a feature owns its state.** FM1 and FM2 fix the wiring. They do not stop `shop.go` from
writing `b.train.doneLevel` (F1). FM3 is a test that does:

- *The rule.* A file of one feature selects no field of a struct type that another feature owns.
  Reads count as well as writes. Calling a method of that type is allowed, which is the remedy:
  `b.train.learnAgain()` for the shop's write. Ownership is by type (`shopVisit`,
  `trainerVisit`), so a local alias (`sh := &b.shop`) is seen through.
- *The maps.* The test holds them: for each feature, its files, its state types and the plain
  fields of `Brain` it owns. About 45 of `Brain`'s 134 fields are not of a feature's struct type
  (`resting`, `stashDue`, the spoil marks), and some are crossed today: `crafter_make.go` writes
  `b.resting`. The kernel is the world, the clock, the walker, the pacer and the errand registry.
- *The tool.* A test in the package that type-checks it with the standard library (`go/parser`,
  `go/types` and the source importer; the module has no `golang.org/x/tools`) and walks the
  selections. Test files are out of scope. The first PR measures what the type check costs in CI.
- *The allowlist.* Today's crossings, listed; the test fails on a new one, and the list only
  shrinks.

The first PR is the analyzer and its count of today's crossings, with no allowlist checked in.
Whether FM3 goes on is decided on that number (PQ4). If it does, crossings are removed as
features are touched, and state keeps its place on `Brain`, so the test files that read it (F10)
keep compiling.

### 5. Needs (NR)

**Today.** `Brain.wants` (`budget.go`) is already one list for the shop: 16 sources, each a
`want` with its tier and what the shop needs to know (`whole`, `keep`, `most`, `ingredient`,
`rider`). Three other places gather needs again: `marketWants` (`market.go`), `sourcePieces`
(`ledger_sources.go`, three sources) and `prepShort` (`townprep.go`, three sources). They do not
only pick other members. They compute other counts for the same item: `projectLacks(true)`
against `projectLacks(false)`, the market's refill threshold, a price bounded by the bot's adena.

**NR1.** Two PRs, the first with no behavior change:

1. `want` gains `from`, the feature that asked, for the panel and the log. A table test pins what
   each of the four consumers returns on fixture brains.
2. `prepShort` and `marketWants` read `wants` where PR 1 shows they count the same thing. Where
   they count differently the difference is named in the code and stays. The question the list
   then makes askable is one for the owner: `prepShort` holds a bot in town for shots, supplies
   and reagents but not for arrows.

**NR2, the cheapest source, is a direction and not a design.** Today the ledger follows an item to
its source by a fixed order: sold by an NPC, crystallized, crafted, dropped, spoiled
(`ledgerIndex.source`). Taking the cheapest instead needs three things this plan does not settle:

- the cost of a hunt is not its time at the bot's earning rate, since the bot earns while it
  hunts. It is the difference to what the bot would earn at its best spot;
- `ledgerIndex.source` classifies an item once for the whole board. "Cheapest for this bot" is
  per bot, and its cost has to be sized;
- `earnRate` is per spot and has no answer for a bot in town.

NR2 gets its own document after NR1 and FE1, and after M16 closes, since it edits what M16 is
changing. The two open economy issues are its acceptance cases when it is written: a customer at
40 or over buys and wears a C-grade piece a workshop lists (#901), and a bot with adena and
Expertise C gets a C-grade piece by whichever source is cheapest (#776).

### 6. Rotation from data (RS)

**Today.** A class row's steps carry gates that repeat the datapack. `TestBehaviorRowsShipped`
checks them against it, where the datapack is on disk: the test skips without `BOT_DATAPACK_XML`,
and PR CI does not set it. The check is two-way for some gates and one-way for others:

| Gate | Literals in the kits | What the test proves |
| --- | --- | --- |
| a step's non-branch `Weapons` | 136 | equal as a set, both ways |
| `Charges`, `ChargeToMax` | 26 | equal, both ways |
| a buff's `Party` | 23 | equal, both ways |
| a heal's `Members` | 8 | above 0 exactly for a PARTY heal, both ways; the number is the row's |
| `Undead` | 3 | equal, both ways (target `UNDEAD` or `AURA_UNDEAD`) |
| `From` | 269: 215 on steps and toggles, 54 on buffs and heals | equal above the row's start level; a buff's is optional, and `CompileBuild` uses it to decide which buff replaces which |
| `Buff.Self` | 38 | one way: a SELF skill must be `Self` |
| `Within` | 19 | only where set. It is a tactic, not a copy: by `Step`'s own comment, a step without it sends the cast and leaves the approach to the server |

**RS0.** Four PRs.

1. A generator reads the datapack and writes a Go table of the skills the rows cast: target kind,
   weapons allowed, charge condition, party target, and the level each class is first granted
   the skill. The table is checked in. The repository has no Go generator today; the nearest
   thing is `-update-starter-spots`, a test flag that rewrites a checked-in JSON fixture from the
   datapack, and RS0 follows that pattern. It runs only where the datapack is on disk, and CI
   sees its output as a diff. `CompileBuild` takes no datapack and a brain without a travel map
   is supported, so the table has to be in the build and not loaded.
2. Two tests that run in CI on that table. One: for every row, at each level band and branch
   choice, the four two-way gates of its steps equal what the table gives. Two: every skill of
   every row, toggle and PvP step has a table entry. The second stays for good and fails closed:
   after PR 3 a step whose skill has no entry would otherwise compile with no weapon or charge
   gate, and the bot would send casts the server refuses.
3. `CompileBuild` fills the four gates from the table and their literals go from the rows, about
   190 of them (a heal's `Members` stays: its number is the row's). A row keeps a literal only
   where it means to differ, and the test lists each such row. No behavior changes: PR 2 is the
   proof.
4. A step's and a toggle's `From`, 215 literals. The row test already holds them equal to the
   level the class is granted the skill, above the row's start, so PR 2's CI test gains `From`
   and the literals are then derived. A buff's and a heal's `From` stay, since `CompileBuild`
   uses a buff's to decide which buff replaces which.

A lane without the datapack adds a table entry by hand when it adds a skill; the owner's machine
regenerates the table, and `TestBehaviorRowsShipped` gains a check that the table equals the
datapack.

`Self` and `Within` are not derived. `Within` is a choice the row makes.

The class-id sets that repeat the class tree (`mysticClasses`, `fighterClasses`,
`firstProfessions`) can be derived from the class tree the build already holds, each with a test
that the derived set equals today's before the literal goes. `rechargeClasses` is a fact of the
skill tree, and the crafter's trainer lists (89 NPC ids in `crafter.go`) of the spawns; both
need the generated table.

**RS1, a scorer that checks the rows.** A test that prints a table, on a machine with the
datapack. `charmodel` already plays a rotation for the PvP value (`play` in `pvpvalue.go`), but
as a sum of steady-state rates: it has no order, no single use of a long-reuse skill, no MP and
no end at 0 HP. RS1 needs those, so it is a second play, an exported one that steps through a
fight and is built from `play`'s parts (the damage of a cast, its time, the land rate). `play`
and the PvP value are not touched. The rows and their gates are `botclient`'s, so the test lives
there and turns a row into `charmodel` attacks.

- *Who fights.* The class at the level, in the reference gear the PvP value uses
  (`pvp_refgear.go`), with full MP, against the spawn-weighted monsters of the spots the level
  band fits.
- *The greedy play.* At each moment the bot is free, the ready attack it knows with the most
  expected damage per second of cast, until the monster's HP is gone. Reuse is respected, so a
  long-reuse skill is cast once and the rest fill.
- *The row's play.* The same loop with the row's own order.
- *Gates.* Both plays model four: the weapon, MP, charges (so a charge-gated skill is cast only
  after its charge-up) and the target's HP. A step with any other gate is left out of both plays
  and listed.

It reports the kill time and the MP of each. A difference is a class and level band where the
greedy play kills faster by more than a stated margin (the PR proposes 10 %) within the MP above
the reserve. Each difference is then one of three things: a gap in the model (the row is right),
a row that is wrong, or taste.

The table is a file in the repository. CI cannot regenerate it, for the same reason it cannot run
`TestBehaviorRowsShipped`, so a row change that makes it stale is caught only by whoever runs it.
RS1 changes nothing a bot does. Debuffs, heals and openers are not scored: valuing a stun by the
damage it prevents needs the play to run the monster's side too.

**RS2, rows that are only tactics.** A proposal for after RS1, and only if its table is short: for
a row and level band where the two plays agree, the attack order is generated and the row keeps
what no data says (openers, the self heals and their percents, the PvP gates, steps on another
attacker). PQ5 asks the owner whether this is wanted. It waits for #950 (a rotation change cannot
be checked live while `TestLiveSupport` flakes) and takes #990's home run as its baseline.

## Considered and left out

The first draft of this plan proposed the first four. Its review against the code found the
evidence below, and they are left out.

- **`Brain.handle` as lists of hooks, and `World.Apply` returning what it changed.** The draft
  argued that the order of the hooks in `handle` is a contract only because fourteen of them
  read state from before `World.Apply`, so a value carrying that state would let every hook move
  after it and into a list. `structure.md` gave four reasons for leaving `handle` a typed switch,
  and that removes one. The others hold at f5d9814:
  - hooks are ordered around the brain's own writes, not only the world's. `spoilEvent` and
    `corpseEvent` run before `castRefused` on a `SystemMessage`; `standCaster`, `onceCast` and
    `servitorBuffStarted` run before `castAt` is cleared on a `MagicSkillUse`; the death record
    reads the spot that the `Die` arm's `diedAtSpot` clears;
  - two features run in one order on one event and the other order on another: `spoilEvent` then
    `corpseEvent` on a `SystemMessage` and a `MagicSkillUse`, the reverse on a `Die`, with a
    comment that says why;
  - values pass from hook to hook through `handle`'s locals: `pvpEvent`'s time, `deathLog`'s
    penalty mark for `penaltyLog`, the gatekeeper flag of a teleport;
  - one feature has hooks on both sides of `Apply` with other features between them (the party).

  A list in the features' order cannot keep these. `handle` stays as `structure.md` left it.
- **One data type for every errand** (a script of steps a runner plays). The errands share less
  than the draft claimed: section 3's "Today" lists how their steps, their answers and their
  timeouts differ. `structure.md` said "only the outline is shared; transitions and failures are
  the feature", and that still holds at 33 machines. ER1 and ER2 take what is shared.
- **`TravelMap` in named parts** (F6). It would change no behavior and rewrite 89 `TravelMap`
  literals in 73 test files, for a boundary that buys reading and nothing else. A separate
  `internal/gamedata` package would export every type the brain reads field by field. Both
  become worth it when a second consumer of the data appears; `internal/botparty` reading spot
  data is the likely one.
- **A town tour.** Ordering the due errands of a town visit by the shortest walk that respects
  "what must come first" is exact for ten stops and cheap (45 pairs; one `Distance` is 0.1 ms at
  the median and 3.65 ms at p99 since #581). Nobody has measured how much of a town visit is
  walking between NPCs, and routes inside towns still cut through buildings (#640). It is a
  measurement to make first, from the nav metrics, and not a row here.
- **A mode, stored or derived.** A stored mode with explicit transitions is worth doing only if
  rules turn out to need what the bot was doing before. A derived set of activities for the
  status was in the redraft; it has no reader (the rules keep their tests, `Status` keeps its
  fields), and nothing speculative is added.
- **A feature's methods off `*Brain`, and the world model in its own package.** Large mechanical
  edits; FM3's test gives most of the guarantee they would give.
- **A heap of wake deadlines.** `decisionAt` merges nine sources by hand, four of them one
  `alarm` loop. That does not need one.
- **Potions and the party in the gear score.** It would make the gear model and the spot model
  one, and it changes gear choices. Not without a measurement that the gear choices are wrong.

## Owner decisions

Nothing is decided. Proposed answers are the plan's; each becomes a numbered decision (D60 on)
only when the owner gives it.

| # | Question | Options | Proposed |
| --- | --- | --- | --- |
| PQ1 | #980's open question: is the extra dying at richer spots acceptable, and if not, what is a death worth | (a) fix the model's blind spot only (FE3a) and measure again; (b) price a death at the time and exp it costs, which #980's run suggests would not change the ranking; (c) the owner sets a price in minutes of farming | (a) now; (c) with FE3b if the gap is still there |
| PQ2 | FE3b, the shared table of what bots met at a spot: wanted? It is OP2 without exploration, one half of open question SD4 | no; yes, behind a flag, in memory only; yes, seeded from the outcome log at start | decide on FE3a's home run; if yes, behind a flag and in memory |
| PQ3 | FM1, the feature descriptors for rules, ticks and send hooks: wanted? | yes; the rules only; no | yes, after #1060, one hub a PR, between waves of feature work. SD5 (BR1b) stays open |
| PQ4 | FM2b (a brain built only from its profile's features) and FM3 (the state boundary test) | each: yes or no | FM3 on the analyzer's first count; FM2b after FM1's preset-by-feature table shows what each preset plays, with the list of what can turn a feature on at run time settled first |
| PQ5 | After RS1's table: may an attack order be generated where the two plays agree (RS2) | yes, row by row; no, the scorer stays a check | decide on the table |
| PQ6 | Timing against M16, whose acceptance (#1060) is a home run with deaths per bot-hour among its four criteria | (a) now only steps that change no behavior and touch no file an open M16 issue names, the rest after #1060; (b) everything after #1060 | (a): FE1, AC1's tests, FM2's first two PRs, RS0, ER1's NPC errands, FE3a's measurement |
| PQ7 | The milestone | a new M17 for all but GD1 and FE4, which are M16 issues; or FE under M10 and the rest under M14 | M17, "Composition and models" |

## Testing

Every step is covered by the unit tier: events and an injected clock in, packets out, and table
tests of pure functions. No `-race` run on the owner's machine; CI runs the tier with it.

Some of the tests are of a kind `internal/botclient` does not have yet: a golden list of one of
its own tables (FM1), a generated table with a test that the rows equal it (RS0), a type-checked
boundary test (FM3) and, if FE3b is built, a concurrent test of its table, as
`agents/test-strategy.md` asks of a process-wide registry.

- **A step that changes no behavior** ships with the proof that it changes none:

  | Step | Proof |
  | --- | --- |
  | FE1 | the old bodies kept as an oracle and compared with `==` over a matrix; the existing tests unchanged |
  | AC1 | PR 1's pinned answers of the seven lists, unchanged by PR 2 |
  | ER1, TR1 | the existing tests, unchanged; they add a field, a log line and a counter |
  | ER2 | the errand's own tests, unchanged |
  | The first PRs of FE2 and FE3a, FM3's analyzer, RS1 | they add a test or a table and edit no rule |
  | ER4 | the tests of both rules, unchanged |
  | FM2 | every preset's `BrainConfig` data before and after, over a matrix of shared values; the existing probe tests of its function fields |
  | FM1 | a golden list of every row, landed first and left unchanged; for the ticks and send hooks the diff against the flat order lists and the existing tests |
  | RS0 | its PR 2: every row's gates and `From` equal the generated table, and every skill has an entry |
  | NR1 | PR 1's pinned output of the four consumers |
  | ER5 | the tests of the four users, unchanged |

  A PR of this kind that needs to edit a test's expectation is not of this kind, and says what
  changed.
- **A step that changes behavior** (FE2, FE3a's second step, FE3b, FE4, GD1, AC1's exceptions, FM2b,
  RS2) follows Class C of `agents/process-skills.md`: the failing test first. FE2 uses #1068's five
  unit cases, with the dagger's "stands at the MP of one kill" read as the reserve plus that MP
  times `cover`, and a sixth for the crafter's rest. GD1 uses #1077's point. FE3a gets a spot whose
  own monsters fit and whose neighbors do not.
- **Home runs.** They are the owner's, and three of them share one number, deaths per bot-hour:
  #1060's acceptance (with GD1 and FE4, which are M16's), FE2's and FE3a's. So of the changes
  judged on that number one lands per home run, in this order: #1060's first, then FE2, then
  FE3a. AC1's exceptions are not judged on it and may land beside them. Before
  FE2 the owner repeats #1068's own measure (ten `/api/bots` polls of the rule each bot is in)
  for the rest share, and runs #990 and #398 for deaths and exp by class. FE2's live acceptance is
  #1068's: `rest` under 10 % of polled time, party leaders resting under 10 %, deaths per
  bot-hour not above the baseline.
- **Live scenarios.** A PR runs the scenarios that assert what it changed, on the stack or the
  live server, never with `-race`. #950, #1074 and #1075 are open flakes in that tier; a PR that
  meets one says so and does not retry until green.

## Delivery

Proposed milestone M17, "Composition and models"; GD1 and FE4 belong to M16. Nothing is filed.
Each row is one PR unless it says otherwise.

| PR | Scope | Needs | Changes behavior | Closes or advances |
| --- | --- | --- | --- | --- |
| FE1 | The pack fight as a pure function in `charmodel`; `packFight` and `memberDie` on it, each with its oracle test (2 PRs, and one that deletes the oracles) | — | no | — |
| FE2 | The MP budget table (1 PR); then, each behind its own persona switch: the two levels behind one function, the plain hit where it wins, the party rules, the buffer's rest (4 PRs) | FE1; the server's regeneration read; the baseline measures; #1060 closed | first PR no; then rest and stand times | #1068 |
| FE3a | Who kills at unfamiliar spots, from the owner's logs (1 PR, a measurement); then the neighbors as threats of a spot (1 PR) | the logs for the first; FE1 and FE2's home run for the second | first PR no; then which spots fit | #980; helps #773 |
| FE3b | The shared table of exposure and deaths, behind a flag | FE3a's home run; PQ1, PQ2 | spot order, with the flag on | #980 |
| FE4 | The demand hunt as a filter of `claimSpot`; the organizer admits by trip cost | M16's sequencing | a demand leader takes a trip | #1072 (M16) |
| GD1 | The escape town; every `nearestTown` call named and the scroll trips fixed | the server's restart choice read; M16's sequencing | trips that start with a scroll | #1077 (M16) |
| AC1 | The seven lists pinned by tests (1 PR); the errand registry and the lists as filters (1 PR); then each exception, with the owner, one a PR | — for the tests; #1060 for the rest | no, but per exception | #1045 (structure) |
| ER1 | `giveUp` with typed errands, steps and reasons; `approach` reports why it failed; the NPC errands (2 PRs, the second after GD1), the trade errands with ER5 | — (its own lists until AC1's registry) | no (a log line and a counter) | — |
| ER2 | A proposal: the class master's and the dyes' own waits as `await` (2 PRs) | ER1's first home run; #1060 | no | — |
| ER4 | The shadow rental and the exchange as one function | #776's gate found and seen live | no | — |
| ER5 | The trade approach and the trade-turn guard, four users | #1060 | no | — |
| FM2 | Presets as lists of named parts; `has` for the readers of the flags; the name tests in `preset.brain` gone (2 PRs). Later, on the hubs: `botclient`'s persona constructors split (1 PR) | — for the first two; #1060 for the split | no | — |
| TR1 | Traits on `botparty.Candidate`: from the preset's name first, from the parts after FM2 (2 PRs) | FE4 merged, or a rebase over it; FM2 for the second | no | — |
| FM1 | The golden list of rule rows (1 PR, tests only); the `feature` table with `on`, `ruleOrder` and the preset-by-feature table (1 PR); `decide`'s ticks (1 PR); `send`'s trailing hooks (1 PR) | AC1's registry; #1060; PQ3 | no | — |
| FM3 | The boundary analyzer and its count (1 PR); then the allowlist and the crossings, as features are touched | — for the count; PQ4 for the rest | no | — |
| FM2b | A brain built only from its profile's features | FM1; PQ4 | a brain's table lists only its rows | — |
| NR1 | `want.from` and the pinned consumers (1 PR); `prepShort` and `marketWants` on `wants` (1 PR) | #1060 | no | — |
| NR2 | Its own design document | NR1, FE1, M16 closed | — | #901, #776 |
| RS0 | The generated skill table (1 PR); the two CI tests (1 PR); the four gates derived and their literals removed (1 PR); a step's and a toggle's `From` (1 PR) | the datapack on the generating machine | no | — |
| RS1 | The scorer on `charmodel`'s play, and its table of differences | FE1 | no | — |
| RS2 | Generated attack order where the table allows | RS1, #950; PQ5 | rotation, row by row | — |

Order:

1. **Now, beside M16** (PQ6): FE1, AC1's tests, FM2's first two PRs, RS0, ER1's NPC errands, and
   FE3a's measurement, which reads logs and touches no code path. None changes behavior. They touch
   `charmodel`, `danger.go`, `party_danger.go`, `party_member_fit.go`, `cmd/bots`,
   `internal/botmetrics`, the kits and `build.go`, `visit.go`, test files, and one call in each NPC
   errand's give-up path. None is a file an open M16 issue names, with two exceptions: #1053 names
   `cmd/bots` as a whole, where FM2 edits `persona.go` and the readers of the flags, and ER1 reaches
   the errands in `scrollsale.go`, `customersale.go` and `supplytrip.go` last, after GD1. 2. **With
   M16:** GD1 (#1077) and FE4 (#1072), in whatever order closes #1060. Whether #1060's home run can
   pass with #1072 open is M16's question, and this plan does not answer it. 3. **After #1060, one
   change judged on deaths a home run:** FE2, with its switches splitting the fleet, then FE3a's
   second step. Beside them, the steps that change no behavior: AC1's registry, ER5 with ER1's trade
   errands, NR1, RS1, FM3's analyzer and its count, and TR1, whose first PR edits
   `internal/botparty/demand.go`, which #1072 also changes. 4. **After #1060, on the hubs, one at a
   time** (PQ3): FM1's four PRs and FM2's constructor split, between waves of feature work, as
   `structure.md` asked of BR1. `brain.go` and `rules.go` change in a quarter of the package's
   commits. 5. **When their gates open:** FE3b (FE3a's home run, PQ1, PQ2), FM3 and FM2b (PQ4), ER2
   (ER1's home run), ER4 (#776), NR2, RS2 (RS1, #950, PQ5).

At most two lanes on `internal/botclient` at once, and never two on `brain.go` or `rules.go`.

## Risks

| Risk | What limits it |
| --- | --- |
| A "no behavior change" PR changes behavior | The proof each one ships with ("Testing"); small PRs; one hub at a time |
| FE2 makes bots rest too little and die | FE2 never lowers a sit level except for a bot whose estimate wins with the plain hit; #1068's acceptance bounds deaths per bot-hour by the baseline; `cover` and the band are persona defaults the owner can raise; HP rest is unchanged |
| FE2 cannot reach "rest under 10 %" for a class | Its first PR is the MP budget table, which says so before a rule changes, rebuffs and heals included |
| One home run cannot tell FE2's four changes apart | Each is behind its own persona switch, and the run splits the fleet |
| FE2 raises the sit and stand rate | A bound for each way a rest ends: the band, `restGap` for a member that stands with its leader, and `toggleSettle` over all ("Pacing" in FE2) |
| FE3a widens the pack and too few spots fit | The weight of a neighbor is sized against #980's per-spot data; the status already says why a bot holds no spot (`Status.NoSpot`), so the next run shows it |
| FE3b's table learns from a bad night (a server fault, a GM event) | Off by default; decay; the pooled prior; the filter and the breaker stay |
| Feature work lands on `brain.go` or `rules.go` while FM1 is open | FM1 is four small PRs; each is a move a rebase can redo; they land between waves |
| `ruleOrder` and the features' rows drift apart | The test that every name has exactly one row and every row a name; the same for the two hook orders |
| The feature table hits Go's initialization-cycle rule | It is a function, and the tables are filled once from `NewBrain`; `go vet` on the first descriptor |
| A step added after RS0 has no table entry and compiles ungated | The CI test that every row's skill has an entry |
| RS0's generated table goes stale against the datapack | `TestBehaviorRowsShipped` still runs where the datapack is, and gains a check that the table equals it |
| The plan is large and M16 is not closed | PQ6: only steps that change no behavior and touch no file an open M16 issue names run beside it ("Order" has the two exceptions); every later group has a named gate |

## Gaps

- **The server was not read.** FE2 (regeneration) and GD1 (the restart point, and whether race or
  karma changes it) read the server before they are written.
- **Estimates.** The counts marked as estimates were made with patterns. A PR that depends on one
  counts it again.
- **FE3a may be the wrong fix.** #980 says the extra deaths are to aggressive monsters that are
  not from the bot's spot; it does not say they are neighbors. FE3a's first PR measures that.
- **One attack, not the rotation.** `Fight.MP` is the MP of the kill step alone. It undercounts a
  row that opens with a stun or casts more than one skill a kill. FE2's `cover` is there for
  that; RS1's play of a whole rotation is where a better number would come from,
  and nothing here feeds it back into FE2.
- **A feature is still wired in several places.** After FM1 its rules, ticks, send hooks and
  errands are in its descriptor. Its event hooks are in `handle`, its wiring in `NewBrain`, and
  some features have calls in `wake` and `start`. Its state is a field of `Brain`.
- **The differences between the errand lists** (F4) may be defects or intended. AC1 pins them and
  asks; this plan does not answer.
- **A brain still holds every behavior.** FM2 composes the profile and FM1 shows what each
  preset plays; the brain itself is composed only if FM2b is taken (PQ4).
- **FE2 leaves Support bots and PvP personas on today's levels.** Their rests are part of
  #1068's third; the budget table says how much.
- **Two gates have no row here.** ER4 waits for #776's cause and the trainer's port for #1051's.
  Both are open issues with their own next step (for #1051, a home run that reads the `why` #1050
  added).
- **RS1's table cannot be enforced in CI**, since it needs the datapack.
- **`TravelMap` stays one struct** (F6), and the town tour is not measured ("Considered and left
  out").
