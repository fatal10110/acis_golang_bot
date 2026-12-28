# Composition in two phases: refactor what survives, then a new brain

Status: a proposal, written on 2026-12-09 from a review of the whole module at `main` f5d9814, of
the 23 issues open that day, and of the server at fatal10110/acis_golang 1a2a5b0. Fifteen things
were decided by the owner that day ("Decided"), among them that none of this plan's own work
starts before M16's acceptance (#1060) is closed, and that the rewrite waits for two server
issues. Every question the plan asked is answered; the designs themselves are still proposals
until their PRs. The plan is filed in this repository as the M17 epic (#1081) and the M18 epic
(#1150), with an issue for every delivery row and a sub-issue for each of its PRs ("Delivery");
six issues are filed on the server (section 7). The next free decision number is D60.

This is the plan's second version. The first kept the brain's shape and listed "a rewrite of the
brain" as a non-goal; that was the plan's assumption, not the owner's, and the owner removed it.
The findings are the same. What changed is what is done with them: the work is split by one
question, whether a rewrite keeps the result. The first version was reviewed against the code in
three rounds, and that review removed four of its designs. They are not brought back as
refactors of the present brain. The review's notes are not in the repository; what it found is
restated here, as the list of things the new brain's design has to answer ("What the new brain
must keep"). This version was reviewed for its facts and for whether its new designs would
work, and the fixes were then checked against the code once more. Those two reviews changed the
test suite's form, the driver, the unit of a switch, the guard and the gate; where a section
says "the design review" or "the second review", it means them.

This plan follows [`structure.md`](structure.md) (M14), which reviewed the module on 2026-11-26. It
does not repeat that review. Where it reaches a different answer than `structure.md` did, it says so
and gives the new evidence ("What changed since M14").

Bot paths name this repository; server paths are under `internal/` of fatal10110/acis_golang.
Function names are given instead of line numbers, which drift. Ids in this document carry two
letters that no other plan uses: FE, GD, ER, FM, TR, RS and PQ from the first version, and BT, SH,
ME, GT and NB new in this one. Designs of the first version that are now part of phase 2 are
named by their old ids where they went (AC1, ER2, ER4, ER5, FM1, FM2b, FM3, NR1, NR2, RS2); the
first version is this file at 392e09e. "Verified" means read in the code at the commits above.
"Estimate" means counted with a pattern, not read one by one.

No design of phase 1 adds a packet kind or changes a packet's bytes. One makes a packet more
frequent (FE2: sit and stand) and states what bounds it. The new brain of phase 2 sends the packet
kinds the present one sends, through the same pacer; what bounds it is NB9. Each delivery row says
whether it changes what a bot does.

## Contents

- [Problem](#problem)
- [Decided](#decided)
- [Goal](#goal)
- [Server behavior this rests on](#server-behavior-this-rests-on)
- [Phase 1: refactor what survives](#phase-1-refactor-what-survives)
  - [1. A black-box test suite (BT)](#1-a-black-box-test-suite-bt)
  - [2. One fight estimate (FE)](#2-one-fight-estimate-fe)
  - [3. Where an escape lands (GD)](#3-where-an-escape-lands-gd)
  - [4. Rotation data and a scorer (RS)](#4-rotation-data-and-a-scorer-rs)
  - [5. Presets as parts, and traits (FM, TR)](#5-presets-as-parts-and-traits-fm-tr)
  - [6. One way to give up (ER)](#6-one-way-to-give-up-er)
  - [7. Server code from a shared module (SH)](#7-server-code-from-a-shared-module-sh)
  - [8. Measurements for the new design (ME)](#8-measurements-for-the-new-design-me)
  - [9. The gate (GT)](#9-the-gate-gt)
- [Phase 2: the new brain](#phase-2-the-new-brain)
  - [What the new brain must keep](#what-the-new-brain-must-keep)
  - [Its shape (NB1 to NB8)](#its-shape-nb1-to-nb8)
  - [How it lands (NB9 to NB12)](#how-it-lands-nb9-to-nb12)
- [Considered and left out](#considered-and-left-out)
- [Owner decisions](#owner-decisions)
- [Testing](#testing)
- [Delivery](#delivery)
- [Risks](#risks)
- [Gaps](#gaps)

## Problem

The owner asked for two things on 2026-12-09, and added a third the same day:

1. a bot profile that is a composition of reusable parts, instead of one brain that holds every
   behavior;
2. algorithms in place of steps and numbers written by hand, where the bots solve a problem a
   model or a known method solves;
3. no limit on how deep the change goes: a deep refactor or a complete rewrite is acceptable, and
   server code should be shared with the server instead of copied from it.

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
| F10 | **Tests reach into the brain.** | All 496 test files are inside the package. About 420 use a brain, and the usual one writes the world, the configuration and a feature's state by hand, then asks for one decision (section 1 has the counts). Any move of state pays for this, and a rewrite loses them |
| F11 | **The bot copies server code, and the copies drift.** | Six areas, from framing to packet layouts; the bot packages concerned hold some 18,000 lines (section 7). The two geodata engines already differ by about 200 lines |

What is in good shape and stays as it is: the wire package and its boundary test; the world model
(`World` is plain state; besides `Apply` the brain writes into it in about eight places, the
prompts it answers and the skill holds); the pure planners
(`internal/charmodel`, `internal/craftplan`, `internal/botparty`, `internal/nav`), which take values
in and give values out; the ordered rule table as the way a bot decides; the pacer and the login
gate.

### The open issues say the same

The 23 open issues were read on 2026-12-09. No pull request was open but this plan's own. Ten
bear on this plan:

| Issue | What it reports | Which finding | Where this plan takes it |
| --- | --- | --- | --- |
| #1068 | Bots sit a third of the time, nearly all for MP; fighters rest from 20-25 % to 80-90 % MP; a resting leader holds its party | F7, F8 | FE2 |
| #980 | Spots ranked by value: adena up 4-13 %, exp up 3-11 %, deaths up about 40 %. "The value ranking does not price a death" | F7 | FE3a, then FE3b if the owner wants it after FE3a's run ("Decided") |
| #773 | Low-level mystics died about 75 times each. A breaker shipped (#808); the fit is still a fixed margin | F7 | FE3a judges a spot with its neighbors; the breaker stays; the live acceptance stays the owner's |
| #1045 | Carry parties break because the leader is on a town errand. #1052 shipped `Status.Errand` on one more hand-kept errand list (`statusErrand`) | F4 | BT4 shows what each errand blocks as one table; "an errand is under way" gets one definition in the new brain (NB5); the live acceptance stays open |
| #1051 | Which trainer step fails in Gludio is unknown; #1050 added a `why` to one errand | F5 | Nothing for the trainer: its `why` shipped with #1050 and waits for a home run. ER1 gives the other errands the same line |
| #776 | The shadow rental and the list 1001 exchange have not fired once live in four home runs, three of them with all of MS1-MS6 in | F5, F9 | Their gate is found first (ME3 reads where they stop); they become one errand in the new brain, not before (NB6) |
| #901 | No workshop has learned a C-grade target, so no store sells C gear. Scrolls reach workshops since #1005 (13 sold on the last run, one C-grade); the workshops are still under level 40 | F9 | Nothing to build now; its live check is an acceptance case of NB7's source document |
| #1077 | A sale trip plans from the nearest town; the Scroll of Escape lands in the restart region's town | F6 | GD1, as M16 follow-up work |
| #1072 | A demand party's leader plans no trip to its hunt spot; `claimHuntSpot` lacks what `pickSpot` has | F1 | FE4, as M16 follow-up work |
| #950 | `TestLiveSupport` flakes beside other party scenarios: the bot casts nothing after its buffs | — | RS2 (NB8) waits for it |

Left alone, with the reason: #640 and #315 (navigation; the town tour that would have read them
is left out), #1318 (no route to a Dungeon Gatekeeper, from #1064: a map question), #850 (swim
speed, waits for fatal10110/acis_golang#5590), #5, #1074, #1075 and #735 (the live harness), #661
(backlog), #398 and #990 (home-run measurements only the owner can run; "Testing" asks for both
before FE2), #1053 and #1060 (M16's epic and its acceptance). M16 has five open issues: this plan
takes two of them as M16 follow-up work (#1077 in GD1, #1072 in FE4), and none of its own work
starts until #1060 closes ("Decided").

### What a rewrite would keep

Measured at f5d9814, in `internal/botclient` (non-test):

| Part | Files | Lines | In a rewrite |
| --- | --- | --- | --- |
| Files that hold a method of `*Brain` | 165 | 58,158 | about 27,000 of these lines are bodies of `*Brain` methods (estimate): those are replaced, except the arithmetic phase 1 moves out. The same files hold types that are kept: `BrainConfig` and `Sender` (`brain.go`), `Persona` and `Action` (`rules.go`), `Status`, `Command` and `Inspection` with their `Bot` methods, the kit types of `build.go`, and registries a process shares (`PartyClaims`, `CraftBoard`, `AdBoard`) |
| Files that hold none | 47 | 9,386 | mostly kept: the world model, the session, login, the game connection, the registries (spots, stores, the market board, the ledger, doors). Some are the present brain's own and go with it or are reused as code: the pacer (`pacing.go`), `alarm.go`, `holds.go`, the escape breaker, the methods of `TravelMap` in `supply.go` |
| The class kits (`kits_*.go`) | 22 | 3,209 | kept as data; RS0 removes the fields that repeat the datapack |

So the file counts bound the rewrite from above; the code that is the brain is about 27,000
lines of method bodies and the state they share. The line between kept and replaced runs by
declaration and not by file, and the kept code is not yet usable from another package; ME1
measures both. Outside the package, everything is kept:
`internal/botwire`, `internal/charmodel`, `internal/craftplan`, `internal/botparty`,
`internal/nav`, `internal/geo`, `internal/datapack`, the registry, the panel and `cmd/bots`.
Section 7 replaces the parts of them that are copies of server code.

The tests are the other half of the count. The package has 496 test files, 1,753 test functions
and 101,913 lines of tests, every one inside the package. About 420 of the files use a brain
(estimate). A rewrite keeps a test only if the test does not know the brain's insides, and today
nearly none of those qualifies (section 1).

## Decided

The owner decided these on 2026-12-09, in the conversation this plan was written in. They are
recorded in `docs/plan.md` as D60 to D74 by the first PR of this plan (SH0), not by this
document. The first three shaped the plan; the other twelve answer questions the plan asked,
and keep the question's number.

| What | Decision | What it overturns |
| --- | --- | --- |
| How deep | The brain may be rewritten from scratch | The first version's first non-goal; `structure.md`'s choice to keep the brain's shape, as an end state |
| In what order | Two phases: a deep refactor first, then a complete rewrite built on it | — |
| Server code | Shared with the server instead of copied, also where the server has to be refactored for it | CLAUDE.md section 3 ("never import server packages") and its opening paragraph; the copy list of D5's consequences; D13's "its own copy of the server's geodata" and "copied `CanMove`" |
| Timing against M16 (PQ6) | Everything waits: no PR of this plan's own milestones starts before #1060 is closed, the steps that change no behavior included. GD1 (#1077) and FE4 (#1072) are M16's own work and go with M16 | The plan's proposal to start the steps that change no behavior beside M16 |
| The milestones (PQ7) | M17 "Refactor what survives" for phase 1 and M18 "The new brain" for phase 2, with GD1 and FE4 under M16 | — |
| What a death is worth, #980 (PQ1) | Fix the model's blind spot only (FE3a) and measure again. No price is set for a death | — |
| The shared table of what bots met at a spot, FE3b (PQ2) | Decided on FE3a's home run. If it is wanted then: behind a flag, in memory only | — |
| A generated attack order, RS2 (PQ5) | Decided on RS1's table of differences | — |
| How much of the suite before phase 2 (PQ8) | The kernel contracts and the hunter's features; each later feature gets its specs before it is rewritten. Looked at again when BT5's rate is known | — |
| Does phase 2 wait for a server issue (PQ9) | Yes: for fatal10110/acis_golang#5654 (formulas, stats, skill and item types) and #5655 (datapack loaders), landed there and adopted here (SH3, SH4), so that no feature of the new brain is written on types that will change | The plan's proposal that nothing waits for the server |
| Where the new brain lives (PQ10) | A package tree of its own, working name `internal/brain`, with the kept code's surface exported for it | — |
| A feature of the new brain (PQ14) | A package a feature, with the types of facts and events in one package below them. Where two features call each other and no fact or event fits, a small interface with one implementation, wired by the kernel | CLAUDE.md section 3, "interfaces only at a second implementation or a real test seam", for this one case |
| Feature work while two brains exist (PQ11) | It pauses once the feature groups are being rebuilt, until the presets have switched. Bugs are still fixed | The plan's proposal that feature work goes on |
| The hunter at home (PQ12) | Yes, as a trial: a handful of fresh characters for a stated number of hours, in place of preset bots, in a run that judges nothing else | — |
| How the presets' switch is judged (PQ13) | The margin is the 90th percentile of the difference between random halves of a present-brain run | — |

What stays decided as before: the bot is its own module in its own repository (D5), it plays
through the real client protocol, and the server is never special-cased for bots. A shared module
is a change of where code lives, not of what the server does for a bot.

## Goal

**Phase 1 (M17), refactor what survives.** The rule for what belongs in it: *a change is phase 1
work only if a rewrite keeps its result.* Refactoring the brain's insides and then rewriting them
pays for the same code twice.

1. The brain has a suite of the form the test strategy already asks for, events and a clock in,
   frames out, that can run against any brain (BT). This is what makes the rewrite safe, and it
   is the largest item of the plan.
2. One model of a fight at a spot, pure and in `internal/charmodel`, that the spot fit, the rest
   rule and the spot value read (FE). The gates that repeat the datapack are generated from it,
   and a scorer checks the hand-written rotations (RS0, RS1).
3. A preset is written as a list of named parts, every feature has a switch, and no code
   branches on a preset's name to choose behavior (FM2, FM4, TR1).
4. Server code comes from the shared module, part by part, as the server issues land (SH).
5. The facts the new brain's design needs are measured, not guessed (ME).
6. The open issues the models answer are fixed on the present brain: #1068, #980, #1077 and #1072
   (FE2, FE3, GD1, FE4). These are issue work, not refactors, and they do not wait for a rewrite.

**The gate (GT).** Phase 2 starts on the owner's decision, taken when phase 1 has produced what
section 9 lists, with the rewrite's cost measured instead of estimated.

**Phase 2 (M18), the new brain.**

7. A brain is built from the features its profile lists. A feature owns its state, and nothing
   else can reach it. What features need from each other is a declared, typed surface.
8. The new brain replaces the present one profile by profile: first a small profile written
   for the purpose, then groups of features, then the presets, which share most of their
   features and switch close together (NB10). Each switch is judged on the black-box suite, the
   live scenarios and a home run. The present brain and its white-box tests are deleted when
   the last preset has moved.

What phase 1 does not do, because phase 2 replaces it: the feature descriptors for rules, ticks
and send hooks (FM1), the errand registry (AC1), the state boundary test as an enforced rule
(FM3), the waits (ER2) and the needs list (NR1) of the first version. Each is now a part of the
new brain's shape, named where it went.

How far this goes toward what was asked ("Problem"), said plainly:

- *Composition.* After phase 1 a preset is a readable list of parts, a profile can leave a
  feature out (the hunter of FM4 does), and the present brain still holds every behavior.
  After phase 2 a brain holds only what its profile plays. For today's seven presets that is
  a small cut: all seven are built on the default persona, and a farmer's configuration turns
  off about ten of the 75 rule rows. What they gain is ownership: a
  feature's state is its own, and what features need of each other is declared.
- *Algorithms.* Phase 1 replaces by a model or by data: the level a Damage bot stands at from an
  MP rest (FE2), about 400 of some 1,200 gate fields (RS0), the blind spot of the spot fit
  (FE3a), and, with the shared module, the hand copies of the server's formulas and parsers (SH).
  Phase 2 is where the cheapest source of an item (NB7) and a generated attack order (NB8) can be
  built, because their inputs then have one owner each. What stays written by hand in both
  phases: the steps of an errand, which are the server's dialogue, and the order of the rules.

Non-goals:

- a behavior tree library, a rule engine, a planner inside an errand, a learned policy for the
  rule order or the rotation. `structure.md` declined these and the reasons hold. The new brain
  keeps the ordered rule table as the way a bot decides (NB4);
- a new brain that sends the same bytes at the same instants as the present one. The contract is
  the black-box suite, the live scenarios and the home-run numbers;
- specs for tests that do not test the brain (decoders, the world model, pure functions);
- changing what the pacer or the login gate do;
- navigation changes. #640 and #315 stay with M7, #1318 (follow-up of #1064) with M13;
- special cases for bots on the server. The server issues of section 7 move code and change no
  behavior.

## Server behavior this rests on

Phase 1 sends nothing new, so it rests on little. The server was read at 1a2a5b0 for section 7
only. The rows below were taken from the bot's code and the issues that cite the server, and each
PR that depends on one reads the server first, as CLAUDE.md section 2 asks.

| Topic | Behavior | Source |
| --- | --- | --- |
| Where a Scroll of Escape lands | The town of the restart region that holds the character, not the nearest town. Whether a character's race or karma changes the point or the region was not read | #1077 (`model/restart/restart.go`, `mapRegion`, `PointIndexAt`); the bot's `TravelMap.restartRegion` (`supply.go`) |
| What a kill costs in MP | A cast takes `mpInitialConsume` and `mpConsume` | `killAttack` (`danger.go`), which cites `cast/controller.go` `CanCast` |
| MP regeneration, standing, sitting and in combat | Not read for this plan. FE2 reads the server's formulas before its first PR | to do in FE2 |

## Phase 1: refactor what survives

### 1. A black-box test suite (BT)

**Today.** `agents/test-strategy.md` asks for brain tests of the form "events and an injected
clock in, packets out: build the world model from events". The tests grew another way. Measured
at f5d9814, with patterns (estimates):

| What a test does | Files | Uses |
| --- | --- | --- |
| Uses a brain (`newTestBrain` in `rules_test.go`, or one of about 180 other helpers that return one) | about 420 of 496 | — |
| Applies an event to the world directly, past `Brain.handle` (`b.world.Apply`) | 193 | 728 |
| Writes a field of the world (`b.world.… =`) | about 290 | about 1,250 |
| Writes the configuration after the brain is built (`b.cfg.… =`, `b.persona.… =`) | about 240 and about 210 | about 660 and about 590 |
| Writes a field of a feature's state (`b.wh.… =`, `b.spot.… =` and the like) | not counted apart | about 690 |
| Writes a plain field of `Brain` (`b.resting = true`, `b.entry = entrySettled`) | 119 | — |
| Asks for one decision (`b.decide`) | 167 | 547 |
| Feeds events as a session does (`b.handle`) | 103 | 234 |
| Runs the timer arm (`b.wake`) | 27 | 78 |
| Reads the frames the brain wrote (`recordSender`) | about 40 | — |
| Checks the name of the rule that decided | about 150 | — |

So the usual test builds a state by hand, asks for one decision and checks the rule and the
action. It passes by the three places where a session's order matters: `handle` (the order of
the hooks on an event), `wake` (the reaction delay, the pacer) and `send` (the hooks after a
packet). `Brain` exports one method, `Run`, and every test file is in the package, so nothing
stops a test from doing this.

Two consequences. A rewrite would throw these tests away and keep only the 117 live scenarios.
And the contracts they pass by are the ones the first version's review found written down
nowhere: that review's blocking finding was that the order of `handle`'s hooks is a contract
("What the new brain must keep").

**BT1, a driver.** `Run` is a select over six things: `done`, `logout`, the event queue, the
authority's verdicts on a GM's tell, the mail of the bot's link (`Bot.Command`, `Bot.Inspect`),
and the timer. BT1 adds a type that does one arm per call, with the test as the scheduler. It
stands for a bot without a network and not for a brain alone, because a session gets more from
its bot than a brain's constructor shows. The sketch gives the arms; BT1's PR fixes the
signatures:

```go
// Driver is a bot without a network. It holds a real Bot that never dials and steps each
// session's brain by hand: a method is one arm of Run's select, or one of its ends. It
// starts no goroutine and no timer; its clock stands where the last call put it.
type Driver struct{ /* the bot, the session's brain and queue, the frames written */ }

// NewDriver takes what NewBot takes, and the instant its clock starts at.
func NewDriver(cfg SessionConfig, account string, bot BotConfig, rng *rand.Rand,
	start time.Time) *Driver

func (d *Driver) Enter(now time.Time, self Self, burst ...Event) // a session starts
func (d *Driver) Events(now time.Time, evs ...Event) error       // the queue arm: handle
func (d *Driver) Wake(now time.Time) (rule string, err error)    // the timer arm: wake
func (d *Driver) Due() time.Time                                 // when the timer would fire
func (d *Driver) Bot() *Bot                                      // Command, Inspect, Status
func (d *Driver) Mail(now time.Time) error                       // the mail arm
func (d *Driver) Lost(now time.Time, cause error) error          // the reader lost the connection
func (d *Driver) Logout(now time.Time)                           // the logout arm, once a session
func (d *Driver) End(now time.Time)                              // done closes
func (d *Driver) Ended() (bool, error)                           // has Run returned, with what
func (d *Driver) Sent() []Sent                                   // frames since the last call

// Sent is one frame the brain wrote. Rule is the rule of the decision that wrote it, as
// Status.Rule and the rule counters name it; "" for a frame no rule wrote.
type Sent struct {
	At    time.Time
	Rule  string
	Frame []byte
}
```

What the sketch answers, each a thing the design review found a plain "one arm per call" missed:

- *The state a bot carries.* `NewBot` and `Bot.play` fill nine unexported fields of
  `BrainConfig` between them (the account, the preset, the markers, the chat log, the
  valuables, the projects, the link to the panel, the logger, the burst skips), and `play`
  sets the logout limit. They are behavior inputs: tests read or write the valuables some 115
  times, the projects 48, the link 43 (a nil link is how a test says "a player's party"). So
  the driver holds a real `*Bot`, built by `NewBot` and never run: the preset, the markers, the
  logger and the seed arrive as they do live, and the chat log, the valuables and the project
  last across `Enter` calls, so a second `Enter` is a reconnect. The part of `play` that fills
  the config moves into one function, and the session and the driver both call it.
- *The panel's side.* `Command`, `Inspect` and `Status` are the bot's own methods, called as
  the panel calls them. An inspect returns a channel and is answered some wakes later; a
  command sent between sessions is queued and can wait for its player. `Mail` is the arm that
  takes what they queued.
- *The burst.* `NewWorld` decodes the login's raw frames and applies them before the brain
  exists. The bot has no encoders for server packets, so a spec cannot build raw frames.
  `NewWorld` is split into decoding and applying, and `Enter` comes in at the second step with
  decoded events. The draw from the bot's random source keeps its place after it.
- *The ends of `Run`.* `Run` defers the answer to an open inspect and the `stop` column of the
  rule table, which gives back the party claim, the market and craft board entries and the spot.
  When an arm ends the session the driver runs them, as the defers do, and refuses every later
  arm. `End` is the `done` arm. `Ended` tells a session that returned nil from one that plays
  on, so a spec can say that a lost connection leaves no claim behind and that a logout the
  bot asked for ends in nil.
- *What `Run` returns.* `Events`, `Wake` and `Lost` return the error `Run` would return. The four
  errors of a session's end are exported (`ErrLeftWorld`, `ErrServerClose`, `ErrConnLost`,
  `ErrLogoutTimeout`, NB9a), since another package has to return them; the specs name them
  directly and no seam file does. The reader's two unexported events get a method each: `connLost` is
  `Lost`, and BT1's PR does the same for a skipped decode.
- *A decision that sends nothing.* A hold writes no frame, and the step tables check its rule all
  the time. `Status().Rule` is published at most once a second, so `Wake` returns the rule that
  decided.
- *The rule of a frame.* One wake can write two frames, the inspect's and the decision's. `wake`
  marks the decision's send, which is an edit of `brain.go`. Every frame is written inside
  `wake`, so the mark is enough.
- *Histories no session has.* With the test as the scheduler, an `Events` call later than `Due`
  or a `Wake` before it is a sequence `Run` cannot produce. The driver refuses both unless the
  spec says it means it. A second `Logout` does nothing, as in `Run`.
- *A verdict.* How the authority's answer is handed in is settled in BT1's PR: the channel is
  made inside the brain and filled by the authority's database check.
- *A second brain.* The driver calls unexported methods of `*Brain`, and it is in
  `package botclient`, which can never import the new brain. So it takes its brain as a value.
  Specs get their driver from one function of the suite, the only place that knows how a
  brain is built. Phase 2 changes that place: the driver then steps a brain through the arms
  as exported methods, which the new kernel has and an adapter gives the present brain. The
  interface is declared when that second implementation exists.

So BT1 edits three non-test places and changes no behavior: the config fill out of `play`, the
split of `NewWorld`, and the mark in `wake`. The driver itself is test code of the package
(BT2), and nothing of it ships.

Four more things belong to BT1, which is three PRs: the driver with its edits; the seam files,
the builders, the prefixes and the common decoders; the guides and the first specs.

- The rule name is part of the public surface already: the panel shows it (`Status.Rule`), the
  metrics count by it (`botmetrics.Bot.Rule`), 28 live scenario files read it, and #1068 was
  measured by polling it. So a test that checks a rule name checks something an operator sees.
- A helper plays time forward: wake at `Due` until a deadline, collect what was sent. A test
  never waits on the wall clock, as now.
- Frames are read by opcode and fields. The decoders of the client packets the suite reads go
  into `internal/botwire` beside their encoders, with round-trip tests, so that every wire
  layout keeps one owner (`harness.go` says why). When the server's client-packet decoders are
  shared (fatal10110/acis_golang#5657, step 1) they replace these.
- The test rules change with it. `agents/test-strategy.md` says "assert the packets the bot
  sends and the state it ends in", "one table row per rule" and "no shared fixtures", and a
  lane that adds a test follows that guide. BT1 amends the guide and CLAUDE.md section 5
  with BT2's rules: what a spec may assert, the named prefix as the one shared fixture, and
  where a new brain test goes.

**BT2, how a spec is written.** The suite is the package's external test package: files of
`package botclient_test` in `internal/botclient`. The compiler keeps them from every unexported
name, and a small set of files named by one pattern, `export_<feature>_test.go`, is the
audited list of what they may reach all the same. Nothing in those files ships. A test asserts
that no other test file of `package botclient` declares an exported name, the driver's
excepted. One file would make every lane of specs edit the same file; with one a feature, a
lane adds its own, and BT1 lands the shared ones (the constants, the `TravelMap` fixture, the
registries). In phase 2 the same package imports the new brain, which Go builds against the
test variant of `botclient`. The directory has no external test package, no `TestMain` and no
test `init` today (checked by pattern), so nothing clashes. A spec's name starts with
`TestSpec`, so that the specs can be run and measured apart from the white-box tests, which
share their binary.

A separate package (`internal/brainspec`, the first form of this section) was dropped on the
design review's evidence: a test file cannot be imported, so every fixture would have become
shipped code. The seams those files have to hold are of three kinds:

| Seam | Why a spec needs it | Size today (estimates) |
| --- | --- | --- |
| Game data | `TravelMap` has 59 fields, none exported, and one constructor that reads a datapack. Tests build it by literal or write its fields | 191 test files touch a literal or a field |
| What other bots did | The process's registries are written through unexported methods (`SpotRegistry.claim`, the stores', the market's wants, the party claims) to stand for other bots | some 40 claims, and 72 reads of the spot registry's fields |
| Names | A bound on "when" needs the brain's timeout, and a frame's meaning needs an id | about 1,100 of 1,550 unexported constants and variables are used in tests, some 450 of them ids of actions, messages, skills and classes |

A claim another bot would make can also be made by a second driver that plays that bot, and a
spec about the claiming itself does it that way. The seam list's size is reported by every spec
PR (BT5): it is a cost of the suite, and it is the first draft of the surface the new brain
needs from the kept code (ME1).

The rules:

| Today | In a spec |
| --- | --- |
| write the world, or apply an event past `handle` | feed the events through `Events`; builders for the common ones (a monster in sight, HP and MP, an item gained) |
| write the configuration after construction (`b.cfg`, or the brain's copy `b.persona`) | pass it at construction; the values are the same |
| write a feature's state, or a plain field of the brain | play the history that leads there. A history many specs need is a named prefix, written once: seated, at the trainer's page, in a party behind a leader |
| call `decide` | `Wake` at `Due`: the decision with its reaction delay, the pacer and the send hooks, as in `Run` |
| check the rule and the `Action` | check the rule `Wake` returned and the decoded frame |
| check a field of the brain | check what the field causes: the next frames, `Status`, a counter, a log record |

Four more:

- *What is not on the wire.* A spec sees less than a white-box test. Select, talk and one attack
  are the same `Action` frame, and some 240 test files assert which it was. The marks an action
  carries (`walk`, `opens`, `interrupts`, `learn`) are not sent. A backoff shows only when the
  time is played. A spec asserts these through what they cause, or does not assert them; the
  white-box test that does stays (BT3).
- *Time and chance.* A spec asserts what is sent and a bound on when. It never asserts an instant
  or an outcome that comes from the brain's random source, because a second brain draws in
  another order. The source decides more than delays: the brain draws at some 35 places, among
  them the idle drift, emotes and choices among equals. A spec turns such a choice off by
  configuration, as `IdleChance = 0` does today, or asserts that the outcome is one of the
  allowed ones. BT1's PR lists the draws that are choices.
- *A state no events reach.* It is not arranged, and its white-box test stays. The PR lists it.
  Deleting the code it covers is a separate, reviewed PR, since a state can look unreachable and
  be reached through another bot's claim, an earlier session, a panel command or a long wait.
- *No hidden test.* A spec that a brain does not pass is not skipped by a tag. In phase 2 a
  brain declares the features it plays, a spec names its feature, and the brain refuses a
  configuration that names a feature it lacks (NB10), so a short list fails at start.

**BT3, which tests move.**

| Kind | Files (estimate) | Phase 1 |
| --- | --- | --- |
| No brain: the world model, pure functions, the registries | about 75 | stay where they are. Each follows its function, to wherever that goes |
| Builds a brain only to hold a component: the walker (about 20 files), the gates of a rotation step (about 26 files that inject a kit) | about 45 | stay as they are. The design document says which components the new brain keeps; those tests are then rewritten against the component alone |
| Tests a feature through a brain | the rest, about 375 | a spec set is written for the feature, from these tests. The originals stay |

The white-box originals are not deleted when their feature has specs. The present brain is what
plays at home through all of phase 1 and most of phase 2, it keeps changing (FE2, FE3a, GD1,
FE4, M16), and its exact tests are worth most then. Statement coverage does not show that a
spec checks what the original checked, only that the line ran. They go with the present brain
(NB12). One may go earlier, test by test: the PR maps each of its assertions to a spec's
assertion, or names it as given up and why.

So phase 1 adds a suite and does not shrink the old one, and CI runs both (BT5 reports the
time). Apart from BT1's three edits, a spec PR changes test files, its feature's seam file
and, for a frame not read before, a decoder in `internal/botwire`.

**BT4, the contracts to capture.** The contracts that hold a brain together and that no test
states today. Each is a spec that fails when the contract is broken, which the PR shows by
breaking it once. Four come before any feature's specs:

- *The orders.* On an event, the cases the first review found: `spoilEvent` and `corpseEvent`
  before `castRefused` on a `SystemMessage`; `standCaster`, `onceCast` and `servitorBuffStarted`
  before `castAt` is cleared on a `MagicSkillUse`; the death record reads the spot that
  `diedAtSpot` clears; spoil before corpse on a `SystemMessage` and a `MagicSkillUse`, the
  reverse on a `Die`; the fourteen hooks that read state from before `World.Apply`. The PR reads
  `handle` arm by arm and lists every such dependency it finds, with the spec that pins it. It
  does the same for the two orders nobody has read that way: the 17 calls `decide` makes before
  the first rule, two of which compute the filters that skip rows, and the 38 hook calls `send`
  makes after a frame.
- *The limits.* At the bot's own numbers, which are the operational ones (`pacing.go`): 5 frames
  a second with a burst of 10, a bypass every 500 ms, an emote and a chat line every 3 s, a drop
  every 2 s, a craft and a multisell choice every 500 ms, and the keepalive against the idle
  close. The server's limits are far above them (160 frames in a second, 400 in 5 s), and a
  brain ten times as chatty would pass a spec written there. The driver checks every frame of
  every spec against these numbers, so the limits hold over the whole suite and not over a
  sample of busy moments. It sees the brain's own instants, so it can hold the exact numbers;
  it counts in whole nanoseconds, because the pacer refills on every probe and an observer
  that refills only at sends adds the same amounts in another order. What bounds the present
  brain is its structure, one `send` with one call of the sender, through which the keepalive
  goes too; the suite-wide check is that property seen from outside. The keepalive itself is a
  spec of its own, a silent stretch played wake by wake.
- *How a session starts and ends.* Entering the world and the first decision, logout asked and
  refused, death and the restart, the prompts a bot answers. And what the session is told at
  the end, because it acts on it (`afterSession`): nil after the bot's own logout;
  `ErrCommandedLogout`, which stops the bot, and so does `ErrSendLimit`, the send guard's stop
  (NB9, `docs/new-brain/guard.md`); a `ServerClose` or a `LeaveWorld`, after which the
  bot waits a minute and stops at the next `AccountInUse` instead of fighting the other login;
  a lost connection with its cause, which the session reads; a logout the server never
  answered; anything else, which counts toward the abort limit. A second brain that returned
  another error for a `ServerClose` would retry a login that kicks the other holder each time.
  The specs also pin that the releases run before the connection closes.
- *What the rest of the process reads.* Two brains will play in one process (NB10), and the
  organizer, the panel and the owner's measurements read them alike: the `Status` fields that
  `internal/botregistry`, `internal/botparty` and the panel use (about 27 of some 60), the
  `Inspection`, the outcome records, the metric names, and the log records a named issue or
  measurement reads (the death record, the trainer's give-up line that #1051 waits for, ER1's
  line).

Two more are tables that grow as features get their specs, because a row needs the history that
reaches the state:

- *What an errand under way blocks.* The seven hand-kept lists of F4 answer questions an
  observer can ask: does a bot on this errand accept a party invitation, answer a trade, report
  the errand in its status, hold its party in town, drop the errand when the party calls. One
  table spec per question, a row for an errand in each of its states, added with that errand's
  specs. Where two lists disagree the table shows it, and the difference goes to the owner as a
  question, one a row.
- *Exclusive states.* A duel, a private store and a bot party each stop other features (F4:
  `inDuel` is read in 11 files, `b.store.active()` in 12, `inBotParty` in 17). A table spec per
  state: what the bot still does and what it no longer does.

**BT5, measuring it.** Each spec PR states five numbers:

- the features with a spec set: the progress;
- statement coverage of the feature's files from the specs alone (`go test -coverpkg`), beside
  the coverage the white-box tests give: how much of the feature the specs reach;
- three mutations of the feature made by hand (a flipped condition, a dropped hook call, a
  changed constant) and the spec that fails on each: evidence that the specs bite;
- the seam list's size (BT2);
- the suite's run time in CI, where the tier runs with `-race`. The white-box tests and the
  specs are one test binary, a package's tests stop at ten minutes by default, and the unit
  step for all packages takes about four minutes today. The first spec PR sets the package's
  timeout and says at what time the job's limit has to follow.

The first three features give the rate, in specs and in days: the shop (an errand at an NPC), the
rest rule (combat, arranged today by writing state) and one that depends on other bots' claims.
The spot is the plain choice. #1072 changes its claim, so if that issue is still open when BT1
lands, the ground loot's claims are taken instead. The design review read 16 test files for what
a spec of each would take: two were nearly specs already, eight needed the seams and prefixes
above, four needed a second driver, state from an earlier session or minutes of played time, and
two were tests of a component. Phase 1's size is known after the three features and not before;
The owner looks at PQ8's answer again on that number ("Decided").

**Order.** BT1, then BT4's first four, then features. After the three that give the rate,
features go in the order the new brain will need them: the hunter's first, with the hunter's
configuration from the first spec on (FM4), then the groups of NB10. All of it starts after
#1060 ("Decided"), so no spec lane meets M16's work in a test file.

### 2. One fight estimate (FE)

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
that gate too early or, with the gate left on the row's level, never pass it. The levels and the
three switches that move them (on need, plain hit, rebuff) stay off for such a persona. The party
rules (`rest-with-party`) do not move a level: they remove a hold, and the gate still reads the row's
levels, so they apply to a pvp persona too (`restsByParty`, #1068, after the runs of `09dcc86` and
`091417a` measured them).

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
adena and exp is the intended trade. The owner chose to fix the blind spot and measure again
before any price is set ("Decided", PQ1).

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

The spot's own minions (#1234) come first: a `<private>` row of an aggressive monster's spawn
entry, or of its template when the entry has none, is one minion for each of that monster
(`Spot.Minions`, computed at load). A minion fights beside its master, so its damage adds to the
master's in the fight (`FightInput.Minions`) instead of entering the threats' mean, and it adds to
the pack size beyond the maker's cap. It is in neither the kill time nor the value's drops. A
death to one is `npc_of_spot` true, with the escort's level (#1626); before that it was false, as
`docs/unfamiliar-spot-deaths.md` counts it, so the two counts are not comparable.

An aggressive `FeedableBeast` is a threat that is no target (#1627): the server attacks with it
as with a monster, and no bot hunts it. It is a neighbor of every spot it reaches, its own maker's
spot included, counted as below; as a `<private>` of a master it is that master's minion. It makes
no spot and is in neither `Mobs` nor `Monsters`. A death to a beast of the spot's own maker is
still `npc_of_spot` false, a neighbor not being the spot's.

The neighbors (#1110) are `Spot.Neighbors`, computed once in `Datapack.Spots` from every maker of
the spawnlist, whatever keeps it out of the spot list (an event it is not on, banned areas, a boss,
a quest maker; its spawns that are likely quest mobs stay out, as for a spot). A kind of aggressive
monster is a neighbor of a spot when the maker that spawns it, other than the spot's, roams within
its aggro range of the spot's territory (a `FeedableBeast` of the spot's own maker too), which is
the server's aggro test (a sphere around the monster: the plane gap and the gap between the Z
ranges together). The count is how many of the
kind a bot at the spot has about it on average: the maker's declared total (capped at its
`MaximumNPCs`), times the share of the monsters within aggro range of a point (spread evenly over
its territories, as `spotPack` spreads a spot's own), times the share of the spot's territory
(sample points) that any of those territories reaches. A spawn with fixed positions is a point
there, and a maker with no territory strays 200 from its position (the server's drift range). A
neighbor of the spot's own template counts too. In the fight the neighbors are threats weighed by
their count (`FightInput.Neighbors`): their damage enters the mean with the spot's own monsters (whose
counts are territory totals, so scaled by `Spot.OwnShare`, the share of them about a bot, into the
neighbors' local unit; `FightInput.OwnShare`), so a
stronger kind raises the damage rate and a weaker one lowers it, the same kind leaves it; they
are not targets, so not in the kill time, and not in `Mobs` or `Monsters`, so not in the value.
Their count adds to the pack size (`spotPack`, whose own part stays gated on the spot's own
aggressive monsters) and so to the fights the potions are shared over. The neighbors' own minions
are not counted. The sizing against the shipped datapack, per class and band, is in
`docs/unfamiliar-spot-deaths.md`, "For #1110".

FE3a changes which spots fit. Its acceptance is the number its own measurement gives: deaths to
aggressive monsters that are not the spot's (in the death record: `spot` set, `npc_of_spot`
false, `npc_aggro` true; without `spot` the flag is false for any bot that is not farming) per
farming hour, against the same number from the run before. #980's "unfamiliar spots"
cannot be used again, since by then those spots have hours. Adena and exp an hour must not fall
below that run. Step 1 needs the logs of the runs #980 compared, which only the owner has.

*FE3b, what bots met there.* Only if FE3a's home run still shows the gap, and behind a flag that
is off by default. It is `structure.md`'s OP2 without the exploration, so it is one half of open
question SD4. The owner decides on FE3a's home run ("Decided", PQ2):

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

*FE3b as built (#1111).* `-spot-table` turns it on, `-spot-table-death-hours` prices a death (0.25,
and 0 only gathers). The table is `SpotTable` (`internal/botclient/spotstay_table.go`), one per
process, its mutex the one owner of its cells, keyed by spot, a level band of five levels and the
bot's role, with the pooled hours and deaths of each band and role beside them; every cell decays
with a half-life of six hours, and the shrink toward the pooled rate weighs two hours. A stay feeds
it every five minutes of stay time, when a death ends it and when it pauses or ends, only while no
party has been in it and an earning spot's stays feed nothing (a death penalty's looser survival
bound would raise the healthy bots' rates); a death counts when no player hit the bot and a monster
did. A table that has
met no death scales nothing. The killer's kind is kept on the stay, not in the outcome record, so
`-outcome-log` is unchanged.

**FE4, one way to claim a spot (#1072).** `claimHuntSpot` (`demandparty.go`) builds candidates,
claims and sets the visit itself, without the far path of `claimSpot` (the gatekeeper trip, the
carry and fare rules). FE4 makes the demand hunt a filter and an order passed to `claimSpot`, so a
demand leader plans the trip as a band leader does, and the organizer admits a spot by trip cost
(`internal/botparty/demand.go`, `huntSpot`). #1072 is an M16 issue: FE4 is M16 follow-up work,
sequenced by whoever closes M16, and this plan only gives its direction.

### 3. Where an escape lands (GD)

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

### 4. Rotation data and a scorer (RS)

**Today.** A class row's steps carry gates that repeat the datapack. `TestBehaviorRowsShipped`
checks them against it, where the datapack is on disk: the test skips without `BOT_DATAPACK_XML`,
which PR CI sets since SH8. The check is two-way for some gates and one-way for others:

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

A lane without the datapack adds a table entry by hand when it adds a skill; a machine with one
regenerates the table, and `TestBehaviorRowsShipped` gains a check that the table equals the
datapack. Since SH8 that check gates every PR.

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

**RS2, rows that are only tactics,** is phase 2 work: a generated attack order is a change to how
class play is built, and it is in NB8. It waits for RS1's table, for #950 (a rotation change
cannot be checked live while `TestLiveSupport` flakes) and for PQ5.

### 5. Presets as parts, and traits (FM, TR)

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

The sketch names the parts by today's flags. The PR takes the list from the code, preset by
preset.

**FM4, the default persona as parts, and a switch for every feature.** FM2 gives parts for the
ways presets differ. The twenty-odd policies every preset shares stay inside `DefaultPersona`
(`rules.go`), so no list of FM2's parts gives a persona smaller than the default. Phase 2 needs
one, because its first profile is a hunter (NB10), and the second review found that today's
brain cannot play one. FM4 is the step that makes it possible:

- `DefaultPersona` is written as parts along NB10's cut: the hunting core, the supplies (the
  shop and the supply trip), the other town errands, the party, the market and trade. The
  function stays, as the list of all of them, with the same result (FM2's proof).
- A part names the features it turns on, and `Persona` carries the set. Most features are off
  today when their policy is the zero value (F2): the newbie guide, gatekeeper hops, the
  market, equipping, the class change and the dyes. Some have no switch. A trainer, or any
  errand's NPC, that is in sight is taken whatever the reach (`startVisit`, `pickVisit`). The
  shop, the supply trip, the death-penalty trip and the town preparation run whenever there
  is a travel map, and a hunter cannot go without the map, because the fight estimate, the
  shots, the arrows and the loot read it too. Each of these gets a check of the set in the
  present brain.
- Proof: the default set holds everything, so the existing tests do not change; one test a
  switch shows its feature off.
- A profile without the party refuses a lead, a join and a follow with a named error, and the
  organizer does not pick it, by a trait (TR1).
- The result is a `hunter` preset that plays on the present brain, on 27 of the 75 rule rows
  (the hunting core below). It is not meant for a night at home (NB10 says what it runs out of).

**The rule rows by feature** (FM4a, #1122). `DefaultPersona` is nine parts
(`internal/botclient/persona_parts.go`): the five of the cut, and one for each of NB10's special
features (the store, the valuables, crafting, the PvP modes). Every rule row names its feature
(`rule.feature`), and a test keeps this table equal to the code. The hunting core is what "the
hunter" means from here on.

| Part | Feature | Rows | Rule rows |
| --- | --- | --- | --- |
| hunting core | death | 1 | dead |
| hunting core | prompts | 1 | prompt |
| hunting core | panel orders | 2 | command, stay |
| hunting core | combat | 4 | critical, heal, outnumbered, attacked |
| hunting core | PvP guards | 1 | guard |
| hunting core | spoil | 1 | sweep |
| hunting core | corpse casts | 1 | corpse |
| hunting core | servitor | 2 | servitor, summon |
| hunting core | chat | 1 | chat |
| hunting core | shots | 1 | shots |
| hunting core | loot | 3 | overweight, overweight hold, loot |
| hunting core | death penalty | 1 | recover |
| hunting core | rest | 1 | rest |
| hunting core | buffs | 2 | rebuff, buffpotion |
| hunting core | gatekeeper trip | 1 | travel |
| hunting core | spots | 1 | spot |
| hunting core | farming | 1 | farm |
| hunting core | goal | 1 | goal |
| hunting core | idle | 1 | idle |
| supplies | shop | 1 | shop |
| supplies | supply trip | 2 | escape, supply |
| town errands | class change | 1 | classchange |
| town errands | training | 1 | train |
| town errands | gear | 1 | gear |
| town errands | multisell | 2 | shadow, exchange |
| town errands | dyes | 1 | dyes |
| town errands | warehouse | 1 | warehouse |
| town errands | enchant | 1 | enchant |
| town errands | newbie guide | 1 | newbie |
| town errands | Seven Signs | 1 | signs |
| town errands | town hops | 0 | none |
| party | party | 9 | raise, party, channel, assist, fare, craftgive, leader, pull, follow |
| party | party rooms | 1 | rooms |
| party | party buffer | 2 | combat rebuff, buff reach |
| market and trade | market | 1 | market |
| market and trade | trade | 1 | handover |
| store | store | 1 | store |
| valuables | valuables | 1 | valuables |
| crafting | clan member | 1 | member |
| crafting | crafting | 3 | announce, recipe, craft |
| crafting | recipe project | 0 | none |
| crafting | workshop | 1 | workshop |
| PvP modes | duels | 1 | duel |
| PvP modes | olympiad | 3 | olympiad, olympiad wait, olympiad entry |
| PvP modes | party PvP | 2 | party buff, party fight |
| PvP modes | arena | 3 | arena leave, arena fight, arena |
| PvP modes | siege | 3 | siege leave, siege fight, siege |
| PvP modes | player hunting | 2 | hunt, challenge |

A row stands under one feature, and some rows do more than it. These are the places FM4b's
checks have to look at inside a row, or outside the table:

- `travel` also plans a town hop (`town hops`), and `idle` also walks a town bot back to town.
- `recover` reads a Scroll: Recovery the bot carries. The trip that buys one, and the town
  preparation, are the supply trip's.
- `duel` also declines a challenge the persona takes no duels for, so a profile without
  `duels` has to keep that answer.
- `town hops` and `recipe project` have no row of their own.
- Fighting back against flagged and karma players is `combat`, not a PvP mode: every preset
  does it (D35).

**The switches** (FM4b, #1123). A feature out of `Persona.Features` is off:

- An empty set is a `Persona` no part composed (built by hand) and has every feature.
- Its rows do not run. Five rows run whatever the set holds and check it themselves where they
  need to: `command` and `stay` (an owner's order), `duel` (the decline, and a duel the server
  holds the bot in), `siege leave` (every bot walks out of a battlefield it does not fight in) and
  `store` (the workshop's stores too).
- Outside its rows: the supply trip's causes that buy or sell at a merchant need `shop`, the death
  penalty trip `death penalty` as well; the town preparation needs `supply trip` and `shop`, or it
  would hold the bot in town with no visit to end it;
  `town hops`, `recipe project` and `gatekeeper trip` stop their planners; `multisell` and
  `warehouse` stop the supply trip's cause or town that serves them; `spoil` stops the Spoil step
  of a fight; `party` and `party rooms` decline invitations; `duels` declines challenges;
  `clan member`, `crafting` and `workshop` turn their options off.
- Without the party a lead, a join, a follow and an assist are refused with `ErrNoPartyFeature`
  (a GM's whispered follow, assist or invite me is answered with its text), and the organizer
  neither picks nor forms a party with the bot (`Status.PartyOff`).
- A feature with a switch already keeps it (a zero policy): a profile composed from parts has the
  zero policy of every part it leaves out, so nothing those parts configure is done in another
  feature's row.

This is phase 1 work by the plan's rule. The new brain takes the same `Persona` (NB1) and is
built from the same set (NB2), and a profile that leaves features out is the composition the
owner asked for, on the brain that exists.

**TR1, traits instead of preset names.** `internal/botparty` asks a preset's name where it means a
capability. Its 14 comparisons test two names for four things: "seats as a healer" and "plays the
Support role" (`PresetSupport`), "joins only a party that keeps its loot" and "receives a hunt's
items by its hunt targets" (`PresetWorkshop`). `Candidate` gains those as fields. The first PR fills
them from the preset's name where the candidate is built (`internal/botregistry`, and the `cand`
helper of `botparty`'s tests) and changes no behavior. The second, after FM2, fills them from the
parts through a hook of the registry's config beside `PresetClasses`, and `soloSupportHealer`
(`danger.go`) reads the trait the same way. A new preset then needs no edit in `botparty` but its
weight.

### 6. One way to give up (ER)

**Today.** After the page of an NPC opens, each errand writes its own steps, and they are not the
same steps (the first version's review listed how the dyes, the class master, the trainer, the
warehouse and the Newbie Guide differ). What they share is small and mostly missing: when an
errand gives up, nothing says which step failed. #1051 was that case. Nobody knew which step of
the trainer failed in Gludio, so #1050 gave that one errand a `why` (`giveUpTrain`), which the
next home run reads.

ER1 is phase 1 work although it edits errands the rewrite replaces, for two reasons: what it
adds is a vocabulary (the errands, their steps, the reasons) that the new brain keeps, and its
counters are a measurement the new design needs (ME3).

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

The errands that visit an NPC come first: the twelve state structs that hold an `npcVisit`. The
errands that give up on a trade with a player follow after #1060, since M16's last PRs changed
two of their files: `handover.go`, `partyfare.go`, `partyloot.go`, and the two sales that run
through the hand-over (`scrollsale.go`, `customersale.go`). Those two and the trip in
`supplytrip.go` also wait for GD1, which edits them.

The rest of the first version's errand work is phase 2: the registry (AC1) is NB5's fact, and
the waits (ER2), the merged multisell errand (ER4) and the trade approach (ER5) are NB6's
helpers.

### 7. Server code from a shared module (SH)

**Today.** The server keeps every importable package under `internal/`, which Go closes to other
modules, so the bot copies what it needs (D5). The copies were a start of about 2.5k lines;
measured on 2026-12-09 against the server at 1a2a5b0 they are six areas:

| Area | Bot code (non-test lines) | State of the copy |
| --- | --- | --- |
| Framing, crypt, the game cipher | `internal/commons` (949), `internal/gameserver` (98), `internal/loginserver` (99) | `wire` near-verbatim, with three additions the server lacks: `FrameReader` resumes a frame after a read deadline, a one-shot `ReadFrame`, and `Reader.Skip`. The crypt files are the client half of the server's |
| Opcodes | 208 constants (196 game, 12 login), most of them in `internal/botwire/opcodes.go` (437) | redeclared by hand, with comments naming the server files they were read from |
| Combat formulas and the stat pipeline | `internal/charmodel` (1,742) | its header: "copies the server's stat formulas (skill/statbonus, skill/funcs, skill/formulas)" |
| Datapack readers | `internal/datapack` (3,904) | its header: parse rules "follow the server's loaders … reduced to the fields bots use" |
| Geodata | `internal/geo` (6,895) | `reader` identical; `block` identical but for one added file (`Region.Stored`); the two engines differ by about 200 lines (`engine_dynamic.go` 153, `engine.go` about 60), and the bot's has a `walk.go` of its own, the step chain |
| Packet layouts | `internal/botwire` (4,947): decoders for about 125 server packets, 80 encoders for the client packets the bot sends | written from reading the server's encoders and decoders, which have the opposite direction each |

A copy drifts without a failing test; a live run finds it, if a scenario happens to play that
part (F11).

**What is filed.** One issue on the server for each area, on 2026-12-09. Each has the measured
evidence, the server changes and acceptance criteria, and the four that need a refactor list
what was not checked. All assume a
nested Go module in the server's repository, working name `shared/`, which the first issue sets
up.

| Server issue | Shares | Server refactor it needs | What it replaces here |
| --- | --- | --- | --- |
| fatal10110/acis_golang#5652 | the module; `wire`, `crypt`, the login crypt, the cipher, `geo/block`, `geo/reader`; then `utf16`, `rnd`, `geometry`, `location` | none: a mechanical move, and CI and the Dockerfile for two modules | `internal/commons`, `internal/gameserver`, `internal/loginserver`, `internal/geo/block`, `geo/reader`, `geo/geometry`, `geo/location` |
| #5653 | opcode constants (467 on the server) in a package with no dependencies | small: the constants leave the packet packages | `internal/botwire/opcodes.go` |
| #5654 | `skill/formulas`, `skill/statbonus`, `skill/stat`, `skill/funcs`, `skill/conditions`, `model/skill`, `model/item`, and the stat calculation | one cut: the calculation comes out of `skill/effect` | the formula and stat halves of `internal/charmodel`; the fight model stays here, written over the server's functions |
| #5655 | the datapack loaders and the template types they fill | the largest: template types split from the NPC, player, zone and restart actor packages | the readers of `internal/datapack`; what the bot derives from them (spots, the PvP zones' use) stays |
| #5656 | the geodata engine, the region loader, the pathfinder, the step chain of a walk | one cut: the door template comes off the door actor; the properties reader becomes an options struct | `internal/geo/engine`, `dynamic`, `geodata`, `door`, `config`; `internal/nav` stays, on the shared engine |
| #5657 | every packet as a struct with an encoder and a decoder | staged, packet by packet; the server's goldens stay byte-identical | the encoders and decoders of `internal/botwire`; the reader still turns a decoded packet into a brain event |

The server's own schedule decides when each lands. Nothing in phase 1 waits for one. Phase 2
waits for two, #5654 and #5655, by the owner's decision ("Decided", PQ9).

**SH0, the rules follow the decision.** One docs PR, the first of this plan, after #1060:
D60 to D74 in `docs/plan.md` and in the summary of `docs/decisions.md`; D5's consequences and
D13 reworded; CLAUDE.md's opening paragraph, its workspace table and its section 3 changed from
"never import server packages" to "import the server only through its shared module". The same
rule is written in the places agents and contributors read first, and each changes with it:
`docs/architecture.md`, `docs/navigation.md`, `agents/go-style.md`, `agents/test-strategy.md`,
the `bot-issue` skill, `CONTRIBUTING.md`, and the package comments of `internal/botclient` and
`internal/botwire`. CLAUDE.md's rule on interfaces gains the one exception the owner allowed
for the new brain's features (PQ14). The server checkout stays read-only for a bot lane, and a
server change stays a server issue.

**SH1 to SH6, adopting each part.** One PR here for each server issue, when the module holds
it:

- the copy is deleted and its importers move to the module. The bot's tests of the copy go with
  it, except the ones that are the bot's own evidence: the recorded frames
  (`internal/botwire/testdata/recorded`) stay and run against the shared decoders;
- a test in this repository states the boundary, as the wire boundary test does today: the only
  import path of the server's module is `…/acis_golang/shared/…`;
- where the bot changed its copy (the three additions to `wire`, `Region.Stored`, the engine's
  door masks and its `walk.go`), the difference is settled on the server issue first, so that
  one implementation is left. The server issues name each of them;
- the adoption of the formulas, the loaders and the geodata engine (SH3 to SH5) states the
  process's heap and start time before and after. The bot's readers keep "the fields bots use"
  by design and the server's loaders fill whole templates, and the process runs under a
  memory limit (`docs/home.md`);
- the shared loaders should not bring the server's logger into the bot's module
  (`agents/go-style.md`: one logger across the repository). Seven of the 29 loader files take a
  `zerolog.Logger` today. fatal10110/acis_golang#5655 leaves the choice open, a callback or a
  returned list of rejected rows, or the dependency; the bot's side asks for the first.

**What sharing costs.** Today the bot's decoders, encoders, formulas and readers are a second
implementation, written from reading the server, and a live run checks one against the other.
With one struct a packet and one function a formula, a wrong field order or a wrong formula is
wrong on both sides and every test passes. The recorded frames stay, but they were recorded
from this server. So the bot keeps an oracle that is not the shared code: the recorded frames
checked field by field against values the test states, and hand-written layout tests for the
packets its safety rests on (the login exchange, `ServerClose`, `LeaveWorld`, `ActionFailed`).
The packets are adopted last (SH6) for this reason.

**SH7, one version on both sides.** `go.mod` pins the module at the commit of a server release,
by pseudo-version, so that nobody has to cut a tag for a nested module. The e2e stack runs that
release's binaries and datapack. An image per commit of `main` is not coming: the owner closed
fatal10110/acis_golang#4525 as not needed on 2026-11-17, and the e2e harness is to download a
pinned release and verify its checksums (#5, open). `docs/plan.md` still lists that image as
prerequisite P1; SH0's PR corrects it. A bump is one PR that moves the `go.mod` line and the
release's name, and its e2e run is the check. The nightly run against the server's `main` that
`docs/plan.md` asks for stays as the early warning. A bot built against one version and connected
to another is today's risk, unchanged; what changes is that the version is written down.

The datapack is the new part of that risk. At home the bot reads a copy of the deployed
server's `data/xml` (`docs/home.md`), at run time. With the shared loaders pinned at one
commit, a datapack of another commit can fail at start or, worse, parse wrong in silence. The
check that fits is of the schema and not of the content: the bot is meant to read the
deployed data, a changed price or spawn included, and what the pinned loaders cannot survive
is an element or an attribute they do not know. So the loaders report what they did not
understand instead of skipping it, through the same channel as rejected rows, and the bot
stops at start when a table it uses reports one. fatal10110/acis_golang#5655 carries that as a
requirement. Comparing hashes with the server's manifest would be the wrong test: the
manifest is outside the datapack directory, the home copy has none, and equal content is not
the property wanted.

**SH8, the datapack in PR CI.** The server's repository carries the whole datapack XML
(`aCis_datapack/`, without geodata), checked against a manifest in its own CI. PR CI checks
out its `data/xml` and `data/html` at the commit SH7 pins and sets `BOT_DATAPACK_XML` to the
former, so the tests that need the datapack run on every PR, `TestBehaviorRowsShipped` and the check of RS0's table
among them. The `test` job fails when `TestBehaviorRowsShipped` does not run and pass.

### 8. Measurements for the new design (ME)

The first version designed from the code alone, and its review removed four designs. The new
brain's design is written at the gate, from these five measurements. None changes what a bot
does.

- **ME1, who reaches into whom, and what the new brain needs exported.** The analyzer the first
  version proposed as FM3: a test that type-checks the package with the standard library
  (`go/parser`, `go/types`, the source importer; the module has no `golang.org/x/tools`). It
  prints two tables.
  - *Crossings.* Every selection, in a file of one feature, of a field of a struct type another
    feature owns, as a table of feature against feature with a count, reads apart from writes
    and calls. With it, the plain `Brain` fields more than one feature touches. That is the list
    of things features need from each other, which NB5 has to give a declared form, and its
    calls are the command graph that NB5 checks for cycles.
  - *The surface.* Every unexported name of a kept type that brain code uses. The kept code is
    not usable from another package as it stands: `World` has 4 exported methods and 43
    unexported ones, brain files use some 85 unexported members of the shared registries against
    20 exported ones, the pacer and the gate of an action are unexported, and a persona's hooks
    return an `Action` that has no exported field or constructor (estimates of the design
    review). This table is the cost of putting the new brain in a package tree of its own,
    which is decided (NB1, PQ10), and the list of what NB9 exports.

  In phase 1 both are measurements and enforce nothing: the present brain's crossings are not
  removed, because the present brain is replaced.
- **ME2, which preset plays which rules.** From a home run: the count of decisions by rule and
  by preset. The rule counters exist (`botmetrics.Bot.Rule`) but carry no preset:
  `Registry.NewBot` takes no argument. ME2's PR adds the preset to the reading and has to be
  merged before the run it reads. The table orders the feature groups of NB10 by how much they
  are played. It does not define a preset's feature set: a rule that did not fire in one run
  (an enchant, a class change at 40, an Olympiad match) is still played. The set comes from the
  configuration (NB2).
- **ME3, where errands stop.** ER1's counters after one home run: errand, step, reason. It says
  which errand steps fail live, which is what the errand helpers of NB6 have to be shaped by.
- **ME4, what a brain costs.** Benchmarks of the present brain through the driver, on made-up
  input: a decision, an event batch, a send. They are the numbers the new brain is held to for
  one step. Memory and CPU over an hour are not measured from a recording: a recording holds
  the server's answers to what the present brain sent and makes no sense to another brain.
  They are read from the split home run of a switch (NB10). The cap in `docs/home.md` is the
  process's, so the baseline ME4 records is the process's heap and CPU at the bot cap today,
  read in a home run that is made anyway.
- **ME5, a meter outside the brain.** What a switch is judged on has to be counted by code both
  brains share. Deaths are counted in the kept `World.Apply`, on the bot's own `Die`, with the
  `Die` the server sends at entry for a character that died offline counted apart; a session
  that was cut can hide a death there. Exp is the world model's value at the session's end
  less its value after the burst. Adena is harder: it is not in `UserInfo` but the count of an
  inventory item, and a bot that shops, trades or stores moves it for other reasons, while
  today's figure is "at a spot", which is the brain's own state. The meter's PR defines adena
  earned without brain state (what was picked up and rewarded, from the events that say so)
  and states its known error. Bot-hours come from the session. The present brain is measured
  by it first, and its figures are set beside the brain's own for one run.

### 9. The gate (GT)

Phase 2 starts when the owner says so. The proposal is to ask when all of the following exist:

1. BT1 and the first four contracts of BT4: the driver, and the specs of the orders, the limits,
   a session's start and end, and what the process reads, green on the present brain in CI.
2. The spec sets of the hunter's features (NB10), written with the hunter's configuration,
   with their coverage and mutation numbers, and the rate measured over at least three
   features.
3. FE1 merged, so the fight model is outside the brain. RS0 and RS1 merged, so the rows' gates
   and the scorer are too.
4. FM2, FM4 and TR1 merged: presets are lists of parts that name their features, the hunter
   plays on the present brain, and `internal/botparty` reads traits.
5. ME1 to ME4 as tables in the repository, and ME5's meter merged.
6. SH0; the formulas and the datapack loaders adopted from the shared module (SH3, SH4),
   which needs fatal10110/acis_golang#5654 and #5655 landed ("Decided", PQ9); and every other
   part of section 7 whose server issue has landed by then.
7. **The new brain's design document**, written from 1 to 6 and reviewed against the code as
   this plan was. It turns "Its shape" below into a design:
   - every contract of BT4 with the place that keeps it;
   - every pair of ME1's crossings with the fact, call or event that replaces it, and a graph
     of calls and of reads with no cycle between packages, or each cycle with its named
     resolution (NB5);
   - the surface the new brain needs from the kept code, name by name (NB1);
   - the features, with the spec each present spec belongs to. Phase 1 tags a spec by the
     present brain's informal features (a file prefix); the tags are revised here once;
   - the cost of the rewrite as a count of features and specs at the measured rate.
8. **A spike of the kernel.** The event lists of NB3 and two features whose order is the
   evidence against hook lists, the spoil and the corpse, built far enough to pass BT4's order
   specs for them. It may be test code inside `internal/botclient`: it proves the form of the
   lists, not the package boundary. "NB3 is unproven" is this plan's largest gap, and this is
   the cheapest evidence against it before the decision.

What the gate does not wait for: the specs of every feature (a feature's specs are due before
that feature is rewritten, NB10); the behavior changes of FE2 and FE3, which follow their own
home runs; the other four server issues.

If the document of item 7 shows the rewrite is not worth its cost, phase 1 still stands on its
own: the suite, the models, the composed presets and the shared code are all improvements of
the present brain.

## Phase 2: the new brain

This section gives the new brain's shape and how it replaces the present one. It is not yet a
design: the design document is item 7 of the gate, written from phase 1's measurements. What is
fixed here is what that document must keep, the direction of each part, and the way the switch
is made.

### What the new brain must keep

From `structure.md`, the two reviews of this plan and CLAUDE.md. A design that breaks one of
these says so and why.

- **One goroutine owns a bot's brain and world model, with an injected clock and one writer a
  connection.** The session's reader is the second goroutine, joined before the next dial.
  Every shared mutable value has one owner.
- **The ordered rule table** is how a bot decides: first match wins, and the order is written in
  one place with its reasons. The rule names are public (panel, metrics, live scenarios), and
  so is which rule a frame or a hold is attributed to.
- **The order of the hooks on an event is a contract**, for four reasons the first review
  verified:
  - hooks are ordered around the brain's own writes, not only the world's (`castRefused` after
    the spoil and corpse hooks; the cast hooks before `castAt` is cleared; the death record
    before `diedAtSpot` clears the spot);
  - two features run in one order on one event and the other order on another (spoil and corpse
    on a `SystemMessage` and on a `Die`);
  - values pass from hook to hook, each for one event (`pvpEvent`'s time, the penalty mark from
    `deathLog` to `penaltyLog`, the gatekeeper flag of a teleport);
  - one feature has hooks on both sides of `World.Apply` with other features between them (the
    party). Fourteen calls run before `Apply`, at least nine of them because `Apply` destroys
    what they read: the trade, the attackers and the spot at a death, the leader's position, the
    party's effects.
- **A decision and a send have orders too.** `decide` makes 17 calls before the first rule, in a
  fixed order, and two of them compute the filters by which rows are skipped (a buffer or a
  bot in a player's town stays; a bot with karma). It chooses between two tables, the play
  rules and the store's. `send` runs 38 hook calls in a fixed order after a frame. The rule
  table has a column of calls for when `Run` ends. Whether each of these orders is a contract
  nobody has checked; BT4 reads them as the first review read `handle`.
- **How a session ends.** What `Run` returns for each end, and that the releases run before the
  connection closes (BT4). The session's handling of a kick rests on it, and that is
  operational safety.
- **What the rest of the process reads** (BT4): the status, the inspection, the outcome records,
  the metric names, the log records that issues and measurements read.
- **Errands share an outline and little else.** After an NPC's page opens, each errand's steps,
  answers and timeouts are its own (`structure.md`: "only the outline is shared; transitions and
  failures are the feature"). One data type for every errand does not fit them.
- **What can turn a feature on at run time.** A session changes the bot's class; a GM or the
  panel orders a follow, an assist, a stay or a join; the organizer changes the party slot.
  Features with effects outside the bot run whatever the profile: the door table, the stay
  record, the use meter, the status, the party claims.
- **The limits.** The bot's own, which are constants and not persona defaults (D6): frames a
  second, the bypass, chat and emote gates, the drop, craft and multisell gates, the keepalive.
  And the login rate and the resource cap.
- **A brain without a travel map is supported**, and so is one without navigation.

### Its shape (NB1 to NB8)

**NB1, where it lives.** A new package tree beside the present one, working name
`internal/brain`, that imports `internal/botclient` ("Decided", PQ10). The session does not
import the brain: `cmd/bots` hands it a constructor (NB9). `internal/botclient` keeps the
session, login, the reader, the world model, the event types, the registries and the
configuration types (`BrainConfig`, `Persona` and its policies), which stay the vocabulary of
`cmd/bots`, the panel and the suite. The new brain takes the same configuration, so nothing above
the session changes when a profile switches.

It has a price the first draft of this section did not count, and ME1 measures it:

- the kept types are declared in the files the rewrite replaces ("What a rewrite would keep"),
  so the line between kept and replaced is drawn by declaration, and the kept ones move to
  files of their own before NB12;
- the kept code needs an exported reading surface: the world model's methods, the registries'
  members, the pacer and the gate of an action;
- `Action` is what a brain sends and what a persona's `Death`, `Answer` and `Goal` hooks return.
  The new brain has to be able to read and build one, so it stays in `botclient` with exported
  constructors or accessors;
- `BrainConfig.Travel` stays a `*TravelMap`: the stores' registry and `cmd/bots` take one too
  (NB8).

The other answer, the new brain inside `internal/botclient` with ME1's analyzer as the
boundary, needed no exports and gave no compile error for a crossing. It also does not go with
a package a feature: a feature's package imports `botclient` for the world model, so the
kernel that imports the features cannot be inside it.

**NB2, a feature.** One Go type per feature, holding that feature's state and nothing else,
in a package of its own, which makes "nothing else can reach it" a compile error ("Decided",
PQ14). A feature supplies, to the kernel, any of: handlers of events, calls before the
rules of a decision, filters over the rows, rules, deadlines for the next wake, hooks on a sent
frame, calls for the end of a session, errands, and facts (NB5). Each of those that has an
order today gets its order written in one place, as events (NB3) and rules (NB4) do.

The kernel builds a brain from a list of features, and the list is explicit: the set FM4 puts
on the persona, the union over a profile's parts. It is not inferred from which policies are
the zero value (F2). The constructor refuses a configuration whose set names a feature the
brain does not have. This is FM2b of the first version made the starting point instead of the
last step, with its hard half answered by the list above: a feature that an order or a class
change can turn on is on, and idle, from the start, and a profile whose set leaves the party
out refuses the orders that would need it (FM4).

**NB3, events.** Each event kind has two ordered lists of handler names, one run before
`World.Apply` and one after, all of them in one file, as the rule order is. The handlers that run
on every kind and compare state sit among the per-kind ones today, so they are not one list with
one position: they are the entries of a template that every kind's two lists start from, so a
kind added later cannot miss them and each keeps its place. The spike (#1149) counted thirteen
such handlers in seven slots, not the five places first read; the design document
(`new-brain.md`, section 4) gives the template and the other changes the spike asked for. Kinds that share an arm today (the
four inventory lists) share a list. Features supply the handlers; a handler of a feature that is
off is absent. This keeps the contract where it can be read: the order is per event kind, not per
feature, so spoil can precede corpse on one kind and follow it on another.

- The split around `Apply` stays. Giving every handler the world before and after would cost a
  copy of the world for each event, or `Apply` reporting what it overwrote, which the first
  review refused.
- Values that pass between hooks are fields of a small record the kernel owns for one event. A
  batch holds up to 256 events, and a record kept for the batch would carry one event's mark
  into the next.
- A fact derived from several events (a cast started, ended, refused) is worked out once, by
  the feature that owns it, and handed on as an event of its own. It runs at the point where
  it is emitted, inside the list of the event that caused it: `castRefused` runs today in the
  middle of the `SystemMessage` arm, after two hooks and before thirteen, and only that keeps
  the order.

The first version's review refused hook lists in the present brain because a list in the
features' order cannot keep these orders. This form can express any order the code has. BT4's
specs are the proof it has to pass, and the gate's spike tries it on the hardest pair first.

**NB4, decisions.** The rule table, as now: one list of names in one file under the comment that
explains the order, the rows supplied by features, a table per brain that holds only the rows of
its features (the store's own table stays a second list). The rule names do not change where
the behavior does not, and neither does which rule a frame is attributed to: the suite asserts
it, so a rule cut differently with the same frames is a behavior change. The division of labor
is stated once and kept: *order decides what is exclusive and what comes first; a model decides
among alternatives of the same kind* (which spot, which target, which source of an item, which
attack). No rule is ordered by a learned weight.

**NB5, what features know of each other.** Four ways, and no fifth: the world model, which all
may read; a call on another feature's exported method, where one feature commands another;
facts, small typed values a feature publishes to the kernel for anyone to read (in a duel, a
store is open, in a bot party, resting and for what, an errand is under way and which); and
the derived events and the per-event record of NB3. ME1's table is the list to cover. "Is an
errand running" is one fact with one definition, which is the errand registry of the first
version (AC1) without a registry to keep in step.

If features are packages, two of them cannot import each other, and the present ones do reach
both ways: the trainer and the shop, the warehouse and the gear, the travel and the spot, and
the party's call that drops eight town errands. Reads cycle the same way and far more often
(a duel, an open store and a bot party are each read in a dozen files), so the types of facts
and of derived events live in one package below every feature, which the kernel and the
features both import. The design document resolves each cycle of calls in ME1's graph in one
of four ways: the two are one feature; one direction becomes a fact the other reads; it
becomes a derived event the other handles; or the caller declares a small interface that the
kernel wires. The last is an interface with one implementation, which CLAUDE.md allows only
at a second implementation or a test seam; the owner allowed it for this case ("Decided",
PQ14), and the design document lists each use.

**NB6, errands.** An errand is its feature's own state machine, as now, behind one small
interface: is it under way, the NPC visits it holds, is it a town errand, drop it. What they
share is a set of helpers, not a script: the approach to an NPC (which reports why it failed),
a wait for an answer with a deadline and what follows a silence (ER2), the approach
to a player for a trade with its turn guard (ER5), and `giveUp` (ER1, built in phase 1). The
shadow rental and the list 1001 exchange are one errand with two offers (ER4), once #776 has
shown why neither fires.

**NB7, needs.** One list of what a bot wants, each entry with the feature that asked (NR1), read
by the shop, the market, the ledger and the town preparation, with their differing counts
named. On top of it, the cheapest source of an item for this bot (NR2), which is its own design
document: its three open questions are in the first version's review and are not answered here.
Its acceptance cases are #901 and #776.

**NB8, class play and game data.** The rows of the kits stay data. A row keeps what no data
says: openers, self heals and their percents, the PvP gates, the steps on another attacker. The
attack order comes from RS1's play where the scorer's table shows the two agree (RS2, PQ5).
`TravelMap` (F6) stays the type behind `BrainConfig.Travel`. The new brain's features read it
through methods and never through its 60 fields, and they add none to it. It is not split into
parts (`new-brain.md`, section 7). Behind those methods are the shared loaders of
fatal10110/acis_golang#5655, and the fight model stands on
the shared formulas of #5654: phase 2 waits for both ("Decided", PQ9), so no feature is
written on a type that will change.

### How it lands (NB9 to NB12)

**NB9, the seam and the guard.** A session builds its brain in one place (`Bot.play`,
`session.go`), calls one method, `Run`, and acts on what it returns. The first PR of phase 2
gives the session a constructor to call instead, set by `cmd/bots` from the profile. What the
constructor's result must do is the contract BT4 wrote down: the arms, the releases at the end,
the error for each end. That PR also exports what ME1's surface table lists, as far as the
design document says the new brain uses it, and the four errors of a session's end. No
interface is added in phase 1 for this: the second implementation arrives with that PR.

The pacer is the present brain's own (`pacing.go`), and nothing under the brain limits what it
writes: `GameConn.Send` writes what it is given. So before a second brain writes to a real
server, the session's sender gains a guard.

- Its numbers are the pacer's with a stated margin, far inside the server's: gaps at 80 % of
  the pacer's (a bypass every 400 ms where the server asks 100, an emote every 2.4 s against 2,
  a drop every 1.6 s against 1, a craft every 400 ms against 300) and a bucket two frames
  larger. The exact numbers cannot be used. The brain checks a gate just before the write
  and stamps it just after (`WriteInstant`), and the guard's instant falls between the two, so
  a gate the pacer spaced a gap apart is never closer than that gap at the guard, whatever a
  stalled pass took. The margin covers what those instants do not: the frame bucket's refill
  and the clock's resolution, and the brain does send at the boundary. A guard at the
  server's numbers would be of no use either:
  the present brain stays under 15 frames in a second where the server allows 160.
- It starts full when the session starts to play, as the pacer does, so it does not count the
  frames of entering the game.
- It reads the gate of a frame from its opcode. The second review checked every encoder's call
  site: no opcode has two gates. Today the gate belongs to the kind of an action (five kinds
  share the chat gate, two the bypass gate, three the craft gate), so the guard gets a table
  by opcode, and a test builds an action of every gated kind and keeps the two in step.
- It sits under both brains, so it is a change for the present one too. It first only counted
  and logged, through the live scenarios and a home run, and ended sessions only after it had
  read zero there (the home run of 2026-12-22 and the recipe night of 2026-12-25 read zero for
  every limit); that run cannot prove the guard works, which is the unit test's job, but it
  can show a false trip.
- It has two lines. The count line is the numbers above: a frame past it is counted and logged
  once, and written. The stop line is wider: half of the pacer's gap for a gate, and a bucket
  twice as large (24 frames at one instant). A frame past it is dropped and the guard ends the
  session with a named error of its own, `ErrSendLimit`, which also names the limit; every
  frame after it, the brain's own `Logout` included, is dropped with the same error. The bot
  stops, as it does on `ErrCommandedLogout`, with its own counter (`send_limit_stops_total`,
  by limit) and the reason in the status. It does not go the way of an abort: an abort means
  the server cut the session, it reconnects, and its limit of three is reset by any session of
  ten minutes, so a brain that trips every eleven would log in again all night. A brain that
  floods is deterministic, a reconnect replays it, and the remedy is the flag that switches the
  brain. This end joins BT4's list of how a session ends. The margin between the lines and its
  reason are in `docs/new-brain/guard.md`.
- Its proof is a unit test with the fake clock that it trips at each threshold.

It is a backstop and not the pacing: the new brain uses the present pacer's code.

**NB10, profile by profile.** The first draft of this section switched preset by preset,
fewest rules first. The seven presets do not divide the work that way: all seven farm, and all
are built on `DefaultPersona`, which turns on some 24 policies. A farmer's configuration turns
off about ten of the 75 rule rows (the duel, siege, hunt, challenge, arena and Seven Signs
rows, the valuables and the store session, the craft and the workshop). So the first preset to
switch would carry the kernel and most of the features, and the six after it would add little.
The unit of a switch is therefore a profile, a list of parts with the features they name
(FM4), and the first ones are smaller than any preset:

1. **The hunter** (FM4): it claims a spot, fights, rests, loots, drinks its potions, dies and
   restarts, with no town errand, no party and no market, on 27 of the 75 rows (FM4's
   table). It is the kernel plus the features every later profile holds, and it is small
   enough to be the first evidence that the shape works. It plays on the present brain from
   phase 1, so its specs are green there before the new brain is written.
2. **Groups of features on top of it,** each a profile that plays: the supplies (the shop and
   the supply trip), the other town errands (trainer, warehouse, gear, class change), the
   party, the market and trade. ME2 orders them.
3. **The seven presets.** Each switches when the features in its list exist, which for six of
   them is almost at once after the groups, and for the special ones (the store, the
   valuables, crafting, the PvP modes) after those features. They are planned to switch close
   together.

How a profile is judged depends on whether it can play for a night:

- The hunter and the groups are judged on the suite and on the live scenarios, on the stack.
  A hunter cannot be judged on a home run: with no errand it never buys, sells, stores or
  trains. Its shots and potions run out, an archer out of arrows cannot attack, a full load
  is dropped on the ground, and it levels without learning a skill, so its numbers drift
  through the run for reasons that are not the brain's. It can still run at home as a trial,
  to see the new brain under real load: fresh characters, a stated number of hours, inside
  the bot cap in place of preset bots, and not in a run that judges another change, because
  bots that drop loot at shared spots change what the presets' bots pick up. The owner
  wants this trial, with a handful of bots ("Decided", PQ12).
- The presets are judged on a split home run as well. Both brains are in the binary. A profile
  names its brain, a flag overrides it for one run, and a second flag gives the share of a
  profile's bots that play the new brain, drawn by account where a bot's config is built
  (`cmd/bots`), so a switch is undone without a build and can start with a small share.

What holds for every profile:

- A feature is written in the new brain only after its specs are green on the present one.
- The suite runs, for each brain, the specs of the features in the brain's list, and a spec of
  an order between two features when both are in it. A spec is not registered for a brain
  that lacks its feature, which is not the same as skipped: the count of skipped tests stays
  a signal. The list is not a way to dodge specs, because the constructor refuses a
  configuration whose set names a feature the brain lacks (NB2), so a preset cannot play on a
  brain that is short of one of its features.

What a preset's switch needs: its specs pass on the new brain; the live scenarios that play it
pass; and the split run shows the new half no worse.

- The numbers of that run are counted outside both brains, by ME5's meter. Today a death is
  counted from the brain's own log record and the earnings from its own outcome records, so a
  new brain that missed a death would look better.
- CPU is split by brain with a profiler label set once on each bot's goroutine. Heap cannot be
  split that way, and the world model, the registries and the pacer serve both brains from
  one package; so memory is the process's total in the split run against ME4's baseline at
  the same bot count, and against the cap.
- "No worse" has a margin and a least size ("Decided", PQ13). The spread between two halves that
  differ in nothing needs no run of its own: take the per-bot numbers of any home run of the
  present brain, split its bots at random many times, and read the distribution of the difference
  between the halves. The margin is the 90th percentile of it, and the least size is the
  bot-hours at which that quantile is smaller than an effect worth catching. #980's effects were
  4 to 13 %, so a few bots for a night decide nothing.
- The two halves are not independent: they share spots, parties, the market and the ground, so
  a half that takes the better spots lowers the other. The organizer keeps the halves out of
  each other's parties in the judged run where it can, and the limit is named with the
  result. It does so for the parties it forms and fills (`Candidate.NewBrain`, active with a share
  strictly between 0 and 1: `docs/parties/composition.md`, "Halves of a split run"). The limit is
  what still mixes: parties led by players and what players ask of bots, party rooms, pinned
  parties and parties formed before the split or a restart, the market, the items on the ground
  and the spots.

**NB11, work on two brains.** Until the feature groups are being rebuilt, the present brain
is the only one that matters: a new feature is written for it, with specs, and the new brain
has to pass them when it reaches that feature. From then until the presets have switched,
feature work pauses ("Decided", PQ11), so that no feature has to be written twice. Bugs are
still fixed: as a spec first, then in the present brain, and in the new one if the feature
exists there. That is the cost of two brains that is left, and the plan for it is a short
period: the presets switch close together, and NB12 follows one run later. In a split run a
party can hold bots of both brains, and both write the process's registries; "what the rest
of the process reads" (BT4) is the contract between them.

**NB12, the end.** When the last preset has switched and one home run has passed on the new
brain alone, the present brain is deleted in one PR: the methods of `*Brain`, the state only
they use, and the white-box tests of features (BT3). The kept types that share its files today
("What a rewrite would keep") move to files of their own in that PR or before it, and
`internal/botclient` is what NB1 says it keeps.

## Considered and left out

**Other ways to do the whole thing.**

- **A rewrite now, without phase 1.** The contracts of the present brain are in some 420 test files
  that a rewrite cannot keep and in orders nobody wrote down. A new brain would be judged by
  117 live scenarios and by home runs alone.
- **A deep refactor only** (the first version of this plan). It leaves one brain that holds
  every behavior, and its last step, a brain built from its profile's features, was the one
  the plan could not commit to.
- **Refactoring the brain's insides in phase 1** (the descriptors, the errand registry, the
  boundary test with its allowlist, the waits). Each is replaced by phase 2. They are in "Its
  shape" as parts of the new brain.
- **Specs for every feature before anything else.** It delays the first evidence that the new
  shape works by the whole suite. The owner chose the smaller gate (PQ8).
- **Phase 2 without waiting for the server.** Game data sits behind `TravelMap`'s methods and
  the fight model behind `charmodel`, so a shared part could replace a copy later without
  touching features. The owner chose to wait for #5654 and #5655 (PQ9), which removes that
  later replacement and ties the gate to the server's schedule.
- **Running the new brain in the shadow of the present one,** on the same events, comparing
  decisions without sending. The two diverge at the first difference: the shadow believes it
  sent a packet that was never sent, and every later comparison is noise.
- **The bot in the server's repository.** It would make every server package importable with no
  server work. It reverses D5, puts a client under the server's rules and CI, and lets a client
  read what the protocol does not show it. The shared module gives the code without that.

**Designs of the first version, and where they went.**

- **`Brain.handle` as lists of hooks, and `World.Apply` returning what it changed.** Refused for
  the present brain, with the evidence now under "What the new brain must keep". NB3 is the form
  that has to answer that evidence.
- **One data type for every errand** (a script of steps a runner plays). Still left out, for
  both brains. NB6 shares helpers instead.
- **`TravelMap` in named parts** (F6). Left out for the present brain: it would rewrite 89
  literals in 73 test files for a boundary that buys reading only. BT does not remove those
  literals: a spec needs the same game data, and gets it through one fixture of the seam list
  (BT2). NB8 keeps the type and leaves the split to the design document.
- **The suite as a package of its own** (`internal/brainspec`). It cannot import a test file,
  so every fixture and helper would ship. The external test package gives the same wall with
  an audited list of seams (BT2).
- **Deleting a white-box test when a spec covers its statements.** Coverage shows a line ran,
  not that its result was checked, and a spec sees less than the test it would replace (BT3).
- **Switching preset by preset.** The presets share most of their features, so the first would
  carry nearly everything (NB10).
- **A mode, stored or derived.** Still not stored. NB5's facts are the derived form, and they
  now have readers.
- **A feature's methods off `*Brain`, and the world model in its own package.** The first is
  NB2. The second stays out: the world model is kept where it is.
- **A town tour.** Ordering the due errands of a town visit by the shortest walk that respects
  "what must come first" is exact for ten stops and cheap (45 pairs; one `Distance` is 0.1 ms at
  the median and 3.65 ms at p99 since #581). Nobody has measured how much of a town visit is
  walking between NPCs, and routes inside towns still cut through buildings (#640). It is a
  measurement to make first, from the nav metrics.
- **A heap of wake deadlines.** `decisionAt` merges nine sources by hand, four of them one
  `alarm` loop. That does not need one; NB2's features return their deadlines.
- **Potions and the party in the gear score.** It would make the gear model and the spot model
  one, and it changes gear choices. Not without a measurement that the gear choices are wrong.

## Owner decisions

None is open. The plan asked fourteen questions over its two versions. PQ3 and PQ4 of the first
version were answered by the decision to rewrite, and their numbers were not reused; the other
twelve (PQ1, PQ2, PQ5 to PQ14) were answered by the owner on 2026-12-09 and are in "Decided",
each under its number. Three of the answers differ from what the plan proposed, and the text
was changed to follow them: everything waits for #1060 (PQ6), phase 2 waits for two server
issues (PQ9), and feature work pauses while the feature groups are rebuilt (PQ11).

Two answers name a later look, which is the owner's too: FE3b after FE3a's home run (PQ2) and
a generated attack order after RS1's table (PQ5).

## Testing

No `-race` run on the owner's machine; CI runs the unit tier with it. Live scenarios never run
with it.

- **Phase 1's proof is per kind of step.**

  | Step | Proof |
  | --- | --- |
  | BT1 | the driver calls the methods `Run` calls, one arm each; a test runs one sequence of events through `Run` with the fake clock and through the driver and compares the frames, the rules and the returned error. Its three non-test edits: the existing tests, unchanged |
  | BT4, the features' specs | test files, seam files and the client-packet decoders only. Each PR shows the coverage beside the white-box tests', three mutations the specs catch and the seam list's size (BT5) |
  | FE1 | the old bodies kept as an oracle and compared with `==` over a matrix; the existing tests unchanged |
  | ER1, TR1 | the existing tests, unchanged; they add a field, a log line and a counter |
  | The first PRs of FE2 and FE3a, ME1 to ME4, RS1 | they add a test, a table or a benchmark and edit no rule |
  | FM2, FM4 | every preset's `BrainConfig` data before and after, over a matrix of shared values; the existing probe tests of its function fields. For FM4's switches: the existing tests unchanged with the default set, and one test a switch |
  | RS0 | its PR 2: every row's gates and `From` equal the generated table, and every skill has an entry |
  | SH1 to SH6 | the bot's tests of the area, run against the shared code; the recorded frames and the hand-written layout tests, which are not the shared code; an e2e run on the stack at the pinned version; heap and start time before and after for SH3 to SH5 |

  A PR of this kind that needs to edit a test's expectation is not of this kind, and says what
  changed.
- **A step that changes behavior** (FE2, FE3a's second step, FE3b, FE4, GD1) follows Class C of
  `agents/process-skills.md`: the failing test first. From BT1 on, that test is a spec. FE2 uses
  #1068's five unit cases, with the dagger's "stands at the MP of one kill" read as the reserve
  plus that MP times `cover`, and a sixth for the crafter's rest. GD1 uses #1077's point. FE3a
  gets a spot whose own monsters fit and whose neighbors do not.
- **Phase 2's proof is the suite.** A feature of the new brain passes the specs the present
  brain passes. A spec changed to let the new brain pass is a behavior change and is reviewed as
  one. BT2's rule on chance is what keeps that honest: a spec that hung on a draw would fail on
  the new brain for no reason of behavior.
- **Home runs.** They are the owner's, and several share one number, deaths per bot-hour: #1060's
  acceptance (with GD1 and FE4, which are M16's), FE2's, FE3a's, and the switches of NB10. So of
  the changes judged on that number one lands per home run: #1060's first, then FE2, then FE3a,
  then the presets. A switch splits a profile's bots between the two brains inside one run, which
  is its own control. Counted, the runs this plan needs are #1060's, FE2's, FE3a's, one or two
  for the presets and one on the new brain alone (NB12): five or six, and one more each for FE3b,
  if it is wanted,
  and for the trial of the hunter (PQ12). ME2, ME3, ME4's baseline, ME5's first
  reading, the guard's counting period and the spread for PQ13 all read a run that is made
  anyway, if their PRs are merged before it. Before FE2 the owner repeats #1068's own measure
  (ten `/api/bots` polls of the rule each bot is in) for the rest share, and runs #990 and #398
  for deaths and exp by class. FE2's live acceptance is #1068's: `rest` under 10 % of polled
  time, party leaders resting under 10 %, deaths per bot-hour not above the baseline.
- **Live scenarios.** A PR runs the scenarios that assert what it changed, on the stack or the
  live server. #950, #1074 and #1075 are open flakes in that tier; a PR that meets one says so
  and does not retry until green.

## Delivery

Milestones ("Decided"): M17, "Refactor what survives", with its epic #1081, and M18, "The new
brain", with its epic #1150. GD1 and FE4 belong to M16. Every other row is filed as an issue,
given in its first column, and each PR of a row that has several is a sub-issue of it. Each row
is one PR unless it says otherwise.

**Phase 1.**

| PR | Scope | Needs | Changes behavior | Closes or advances |
| --- | --- | --- | --- | --- |
| SH0 (#1082) | D60 to D74 in `docs/plan.md` and `docs/decisions.md`; CLAUDE.md, D5's consequences and D13 reworded; the other places the rule is written; the exception for a kernel-wired interface | #1060 closed | no | — |
| BT1 (#1083) | The driver and its three non-test edits (1 PR); the external test package with its shared seam files, builders and prefixes, and the decoders of the common client packets in `internal/botwire` (1 PR); the test rules in `agents/test-strategy.md` and CLAUDE.md, and the first specs (1 PR) | — | no | — |
| BT4 (#1087) | The first four contracts as specs: the orders of an event, a decision and a send; the limits, checked by the driver on every spec; how a session starts and ends; what the process reads (4 PRs). The two tables, what an errand blocks and the exclusive states, grow with the features' specs | BT1 | no | #1045 (its errand list, as a table) |
| BT, features (#1093) | A spec set for each feature: three first for the rate (BT5), then the hunter's, then NB10's groups; a lane adds test files, its feature's seam file and a decoder where a frame is new | BT1; FM4 for the hunter's | no | — |
| FE1 (#1098) | The pack fight as a pure function in `charmodel`; `packFight` and `memberDie` on it, each with its oracle test (2 PRs, and one that deletes the oracles) | — | no | — |
| FE2 (#1102) | The MP budget table (1 PR); then, each behind its own persona switch: the two levels behind one function, the plain hit where it wins, the party rules, the buffer's rest (4 PRs) | FE1; the server's regeneration read; the baseline measures; #1060 closed | first PR no; then rest and stand times | #1068 |
| FE3a (#1108) | Who kills at unfamiliar spots, from the owner's logs (1 PR, a measurement); then the neighbors as threats of a spot (1 PR) | the logs for the first; FE1 and FE2's home run for the second | first PR no; then which spots fit | #980; helps #773 |
| FE3b (#1111) | The shared table of exposure and deaths, behind a flag, in memory only | FE3a's home run, and the owner's yes on it | spot order, with the flag on | #980 |
| FE4 | The demand hunt as a filter of `claimSpot`; the organizer admits by trip cost | M16's sequencing | a demand leader takes a trip | #1072 (M16) |
| GD1 | The escape town; every `nearestTown` call named and the scroll trips fixed | the server's restart choice read; M16's sequencing | trips that start with a scroll | #1077 (M16) |
| RS0 (#1112) | The generated skill table (1 PR); the two CI tests (1 PR); the four gates derived and their literals removed (1 PR); a step's and a toggle's `From` (1 PR) | the datapack on the generating machine | no | — |
| RS1 (#1117) | The scorer on `charmodel`'s play, and its table of differences | FE1 | no | — |
| FM2 (#1118) | Presets as lists of named parts; `has` for the readers of the flags; the name tests in `preset.brain` gone (2 PRs) | — | no | — |
| FM4 (#1121) | `DefaultPersona` as parts that name their features (1 PR); a switch in the present brain for each feature that has none (1 PR); the `hunter` preset (1 PR) | FM2; TR1's first PR for the trait | no for the seven presets; the hunter is new | — |
| TR1 (#1125) | Traits on `botparty.Candidate`: from the preset's name first, from the parts after FM2 (2 PRs) | FE4 merged, or a rebase over it; FM2 for the second | no | — |
| ER1 (#1128) | `giveUp` with typed errands, steps and reasons; `approach` reports why it failed; the NPC errands (1 PR), then the trade errands and the trip (1 PR) | — for the first; GD1 for the second | no (a log line and a counter) | — |
| ME1 (#1131) | The analyzer and its two tables: the crossings, and the surface the new brain needs | — | no | — |
| ME2 (#1132) | The preset on the rule counters (1 PR); then the table of decisions by rule and preset | the PR merged before the home run it reads | no | — |
| ME3 (#1135) | ER1's counters, read after a home run | ER1; a home run | no | #1051, #776 (where they stop) |
| ME4 (#1136) | Benchmarks of a decision, a batch and a send through the driver; the process's heap and CPU at the bot cap, as the baseline | BT1; a home run for the baseline | no | — |
| ME5 (#1137) | The meter outside the brain: deaths, exp, adena earned, bot-hours | — | no | — |
| SH1 to SH6 (#1138: #1139 to #1144) | One adoption PR for each server issue of section 7, the packets last; the oracle tests that stay the bot's own | that issue landed; SH0 | no | — |
| SH7, SH8 (#1145, #1146) | The module pinned at a server release and the e2e stack on that release; a datapack the loaders do not understand stops the start (with SH4); the datapack in PR CI | SH1; #5 for the stack | no | — |
| GT (#1147) | The new brain's design document, reviewed; the spike of the event lists | section 9, items 1 to 6 | — | — |

**Phase 2.** Rows, not PR counts: the design document sizes them.

| Step | Scope | Needs | Changes behavior |
| --- | --- | --- | --- |
| NB9 (#1151) | The session's constructor, the exported surface and errors; the guard under the sender with its unit test, counting first and ending sessions after a clean run | the gate, which includes SH3 and SH4 | the guard is new for both brains: it stops a bot that passes a limit |
| Kernel (#1155) | The loop, the event lists, the rule table, the facts, the walker and the pacer on the new side; the kernel contracts green | NB9 | not played yet |
| The hunter (#1156) | The hunter's features in the new brain, each after its specs; judged on the suite and the live scenarios; a trial at home with a handful of bots | the kernel; a home run that judges nothing else | only in the trial |
| Each feature group (#1159) | The supplies, the other town errands, the party, the market and trade, then the special features; each group a profile that plays | the one before | only in a trial |
| The presets (#1165) | The switch of the seven presets, close together and from a small share up, by NB10's conditions | every feature of a preset's list; ME5; the margin from a present-brain run; one or two home runs | the presets play on the new brain |
| NB7's document, RS2 (#1166, #1167) | The cheapest source; generated attack order | NB7's list in the new brain; RS1, #950, PQ5 | what a bot buys; rotations, row by row |
| NB12 (#1168) | The present brain and its white-box tests deleted; the kept types in files of their own | the last switch and one home run | no |

Order:

1. **With M16:** GD1 (#1077) and FE4 (#1072), in whatever order closes #1060. They are M16's
   work. Whether #1060's home run can pass with #1072 open is M16's question, and this plan
   does not answer it. Nothing else of this plan starts before #1060 is closed ("Decided").
2. **After #1060, the steps that change no behavior:** SH0; BT1, then BT4's first four
   contracts and the first specs; FE1; FM2, then FM4 and the hunter's specs; RS0, RS1; ER1;
   TR1; ME1; ME2's PR and ME5, merged before the next home run so that it is the one they
   read; ME4's benchmarks; FE3a's measurement, which reads logs and touches no code path; and
   each SH adoption as its server issue lands. BT1 makes three small edits (`session.go`,
   `world.go`, `brain.go`); after it BT's PRs edit test files and the decoders of
   `internal/botwire`.
3. **After #1060, one change judged on deaths a home run:** FE2, with its switches splitting
   the fleet, then FE3a's second step. ME2's and ME3's tables, ME4's baseline and ME5's first
   reading come from FE2's run.
4. **The gate:** the design document and the spike, then the owner's decision.
5. **Phase 2,** in the order of its table.
6. **When their own gates open:** FE3b (FE3a's home run and the owner's yes), RS2 (RS1's table
   and the owner's yes, #950), NB7's
   document.

At most two lanes on `internal/botclient` at once. Lanes that edit test files only count
separately, since they do not meet feature work in a non-test file; a test file is still one
lane's at a time.

## Risks

| Risk | What limits it |
| --- | --- |
| Phase 1 never ends: the suite is too large | BT5 measures the rate on three features before the rest is planned; phase 2 starts after the kernel contracts and the hunter's features (PQ8); every feature with specs is a gain for the present brain too |
| Phase 1 drifts into improving code the rewrite replaces | The rule in "Goal". The rows that do edit the present brain each have their reason: issue work (FE2, FE3a, FE4, GD1), a vocabulary the rewrite keeps (ER1's `giveUp`, TR1's traits, FM4's switch for each feature that has none), or the driver's three edits (BT1) |
| The suite misses a contract, and the new brain breaks it | BT4 looks for the unwritten ones first; mutations show the specs bite; the white-box tests stay until the present brain goes; a preset switches only after the live scenarios and a split home run counted outside both brains, from a small share up; the switch is undone by a flag |
| The second brain floods the server or trips a ban | It uses the present pacer's code; the driver checks every frame of every spec against the bot's own limits (BT4); the guard under the sender holds those numbers with a margin and stops a bot that passes one, after a period in which it only counts (NB9); what `Run` returns for a kick is a spec, so the bot does not fight another login; the login gate is not touched |
| Two brains for a long time: every fix twice | Feature work pauses while the feature groups are rebuilt (PQ11), so only bug fixes are made twice, for features already rebuilt (NB11). What limits that is the length of the period: the presets switch close together and NB12 follows one run later |
| The new brain costs more memory or CPU than the cap allows | ME4's benchmarks bound one step; CPU by brain from labelled profiles and the process's memory against the baseline and the cap are a condition of the presets' switch |
| The new shape repeats the old problem at a larger scale | The design document is reviewed against the code before any of it is built, as this plan was; the spike tries the event lists on the hardest pair before the decision; "What the new brain must keep" is the reviews' evidence |
| A server issue never lands, or lands differently | Phase 1 waits for none, and the copies keep working. Phase 2 waits for #5654 and #5655 by decision (PQ9): if either stalls, the gate is not reached, and going on without it is the owner's to decide again. #5655 is the largest of the six server refactors |
| The shared module ties the bot's build to the server's releases | SH7: pinned at a release's commit, one bump PR with its e2e run |
| Sharing removes the second implementation, so a wrong layout or formula is wrong on both sides and passes every test | The recorded frames checked against stated values and hand-written layout tests for the packets safety rests on stay the bot's own; the packets are adopted last (section 7) |
| The shared loaders read a datapack of another version at home, or cost more memory than the bot's readers | The loaders report what they do not understand and the bot stops at start (SH7); heap and start time before and after each of SH3 to SH5 |
| Home runs are the critical path, and only the owner makes them | They are counted ("Testing"): five or six, and the hunter's trial. The feature groups are judged without one; the measurements read runs that are made anyway; the presets switch in one or two |
| The seam list grows into a second public surface | Its size is a number of every spec PR (BT5); it is a set of files with one name pattern, and a test keeps exported test names out of every other file |
| A "no behavior change" PR changes behavior | The proof each one ships with ("Testing"); small PRs |
| FE2 makes bots rest too little and die | FE2 never lowers a sit level except for a bot whose estimate wins with the plain hit; #1068's acceptance bounds deaths per bot-hour by the baseline; `cover` and the band are persona defaults the owner can raise; HP rest is unchanged |
| FE2 cannot reach "rest under 10 %" for a class | Its first PR is the MP budget table, which says so before a rule changes, rebuffs and heals included |
| One home run cannot tell FE2's four changes apart | Each is behind its own persona switch, and the run splits the fleet |
| FE2 raises the sit and stand rate | A bound for each way a rest ends: the band, `restGap` for a member that stands with its leader, and `toggleSettle` over all ("Pacing" in FE2) |
| FE3a widens the pack and too few spots fit | The weight of a neighbor is sized against #980's per-spot data; the status already says why a bot holds no spot (`Status.NoSpot`), so the next run shows it |
| FE3b's table learns from a bad night (a server fault, a GM event) | Off by default; decay; the pooled prior; the filter and the breaker stay |
| A step added after RS0 has no table entry and compiles ungated | The CI test that every row's skill has an entry |
| RS0's generated table goes stale against the datapack | `TestBehaviorRowsShipped` still runs where the datapack is, and gains a check that the table equals it; SH8 brings it into PR CI |
| The plan is large and M16 is not closed | Decided: nothing of this plan starts before #1060 is closed; every later group has a named gate |

## Gaps

- **Phase 2 is a shape, not a design.** "Its shape" has not been checked against the code the
  way phase 1's designs were. That check is the design document of the gate, `new-brain.md`,
  and its section 10 lists what it changes in NB1 to NB12.
- **The size of the suite is not known.** About 375 test files test a feature through a brain;
  how many specs they become, how large the seam list gets and how many of their states no
  events reach is known after BT5's first three features. The design review's sample of 16
  files found none blocked by an unreachable state.
- **NB3 is unproven.** Per-kind handler lists are this plan's answer to the evidence that
  refused hook lists. Whether every dependency BT4 finds fits that form is not known until BT4
  has listed them; the gate's spike tries two features.
- **The orders of a decision and a send have not been read.** Nobody knows which of `decide`'s
  17 calls and `send`'s 38 depend on their place. BT4 reads them.
- **The hunter is drawn by FM4, not here.** Which features it holds, and so the size of gate
  item 2, is settled when `DefaultPersona` is cut into parts. The counts given (a farmer's
  configuration turns off about ten of the 75 rows, a hunter keeps 26 to 30) are the reviews'
  readings of the rule names, not measurements. The features without a switch were found by
  reading; FM4's PR may find more.
- **The surface the new brain needs is not measured.** ME1's second table is that measurement.
  The package tree is decided (PQ10) before its cost is known; the design document states it.
- **When phase 2 can start is the server's schedule now.** #5654 and #5655 have no date, and
  #5655 still lists what was not checked on the server's side.
- **The last fixes were not reviewed.** The second review's findings were fixed and the fixes
  checked against the code; that check found sixteen more, among them that the hunter could
  not be configured on the present brain. Those were fixed in this text (FM4, the guard, the
  meter, SH7) and not reviewed again.
- **Adena earned has no definition outside the brain yet** (ME5).
- **The split run's halves disturb each other** (NB10). The margin of PQ13 comes from halves
  that share a world too, so part of that is in it; how much is not known. The organizer keeps the
  parties apart only (NB10).
- **The server was read for section 7 only.** FE2 (regeneration) and GD1 (the restart point, and
  whether race or karma changes it) still read the server before they are written.
- **The server issues carry their own unknowns.** Four of them list what was not checked; the
  largest are where the server assembles a creature's base stats, and how much of the skill
  loader builds runtime effects.
- **Estimates.** The counts marked as estimates were made with patterns. A PR that depends on one
  counts it again.
- **FE3a may be the wrong fix.** #980 says the extra deaths are to aggressive monsters that are
  not from the bot's spot; it does not say they are neighbors. FE3a's first PR measures that.
- **One attack, not the rotation.** `Fight.MP` is the MP of the kill step alone. It undercounts a
  row that opens with a stun or casts more than one skill a kill. FE2's `cover` is there for
  that; RS1's play of a whole rotation is where a better number would come from, and nothing
  here feeds it back into FE2.
- **The differences between the errand lists** (F4) may be defects or intended. BT4 shows them as
  a table and asks; this plan does not answer.
- **FE2 leaves Support bots and PvP personas on today's levels.** Their rests are part of
  #1068's third; the budget table says how much.
- **Two gates have no row here.** The merged multisell errand waits for #776's cause and the
  trainer's port for #1051's. Both are open issues with their own next step; ME3 reads what ER1
  records for them.
- **RS1's table could not be enforced in CI** before SH8 brought the datapack there.
- **The town tour is not measured** ("Considered and left out").
