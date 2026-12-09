# Composition in two phases: refactor what survives, then a new brain

Status: a proposal, written on 2026-12-09 from a review of the whole module at `main` f5d9814, of
the 23 issues open that day, and of the server at fatal10110/acis_golang 1a2a5b0. Three things
were decided by the owner that day ("Decided"). Everything else is proposed, and its questions are
in "Owner decisions". Nothing is filed in this repository; six issues are filed on the server
(section 7). The proposed milestones are M17 and M18, and the next free decision number is D60.

This is the plan's second version. The first kept the brain's shape and listed "a rewrite of the
brain" as a non-goal; that was the plan's assumption, not the owner's, and the owner removed it.
The findings are the same. What changed is what is done with them: the work is split by one
question, whether a rewrite keeps the result. The first version was reviewed against the code in
three rounds, and that review removed four of its designs. They are not brought back as
refactors of the present brain. The review's notes are not in the repository; what it found is
restated here, as the list of things the new brain's design has to answer ("What the new brain
must keep").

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
| #980 | Spots ranked by value: adena up 4-13 %, exp up 3-11 %, deaths up about 40 %. "The value ranking does not price a death" | F7 | FE3a, then FE3b; question PQ1 |
| #773 | Low-level mystics died about 75 times each. A breaker shipped (#808); the fit is still a fixed margin | F7 | FE3a judges a spot with its neighbors; the breaker stays; the live acceptance stays the owner's |
| #1045 | Carry parties break because the leader is on a town errand. #1052 shipped `Status.Errand` on one more hand-kept errand list (`statusErrand`) | F4 | BT4 shows what each errand blocks as one table; "an errand is under way" gets one definition in the new brain (NB5); the live acceptance stays open |
| #1051 | Which trainer step fails in Gludio is unknown; #1050 added a `why` to one errand | F5 | Nothing for the trainer: its `why` shipped with #1050 and waits for a home run. ER1 gives the other errands the same line |
| #776 | The shadow rental and the list 1001 exchange have not fired once live in four home runs, three of them with all of MS1-MS6 in | F5, F9 | Their gate is found first (ME3 reads where they stop); they become one errand in the new brain, not before (NB6) |
| #901 | No workshop has learned a C-grade target, so no store sells C gear. Scrolls reach workshops since #1005 (13 sold on the last run, one C-grade); the workshops are still under level 40 | F9 | Nothing to build now; its live check is an acceptance case of NB7's source document |
| #1077 | A sale trip plans from the nearest town; the Scroll of Escape lands in the restart region's town | F6 | GD1, as M16 follow-up work |
| #1072 | A demand party's leader plans no trip to its hunt spot; `claimHuntSpot` lacks what `pickSpot` has | F1 | FE4, as M16 follow-up work |
| #950 | `TestLiveSupport` flakes beside other party scenarios: the bot casts nothing after its buffs | — | RS2 (NB8) waits for it |

Left alone, with the reason: #640 and #315 (navigation; the town tour that would have read them
is left out), #1064 (no route to a Dungeon Gatekeeper: a map question), #850 (swim
speed, waits for fatal10110/acis_golang#5590), #5, #1074, #1075 and #735 (the live harness), #661
(backlog), #398 and #990 (home-run measurements only the owner can run; "Testing" asks for both
before FE2), #1053 and #1060 (M16's epic and its acceptance). M16 has five open issues: this plan
takes two of them as M16 follow-up work (#1077 in GD1, #1072 in FE4) and leaves the rest of M16's
code alone until #1060 closes (PQ6).

### What a rewrite would keep

Measured at f5d9814, in `internal/botclient` (non-test):

| Part | Files | Lines | In a rewrite |
| --- | --- | --- | --- |
| Files that hold a method of `*Brain` | 165 | 58,158 | about 27,000 of these lines are bodies of `*Brain` methods (estimate): those are replaced, except the arithmetic phase 1 moves out. The same files hold types that are kept: `BrainConfig` and `Sender` (`brain.go`), `Persona` and `Action` (`rules.go`), `Status`, `Command` and `Inspection` with their `Bot` methods, the kit types of `build.go`, and registries a process shares (`PartyClaims`, `CraftBoard`, `AdBoard`) |
| Files that hold none | 47 | 9,386 | mostly kept: the world model, the session, login, the game connection, the registries (spots, stores, the market board, the ledger, doors). Some are the present brain's own and go with it or are reused as code: the pacer (`pacing.go`), `alarm.go`, `holds.go`, the escape breaker, the methods of `TravelMap` in `supply.go` |
| The class kits (`kits_*.go`) | 22 | 3,209 | kept as data; RS0 removes the fields that repeat the datapack |

So the file counts bound the rewrite from above; the code that is the brain is about 27,000
lines of method bodies and the state they share. Outside the package, everything is kept:
`internal/botwire`, `internal/charmodel`, `internal/craftplan`, `internal/botparty`,
`internal/nav`, `internal/geo`, `internal/datapack`, the registry, the panel and `cmd/bots`.
Section 7 replaces the parts of them that are copies of server code.

The tests are the other half of the count. The package has 496 test files, 1,753 test functions
and 101,913 lines of tests, every one inside the package. About 420 of the files use a brain
(estimate). A rewrite keeps a test only if the test does not know the brain's insides, and today
nearly none of those qualifies (section 1).

## Decided

The owner decided these on 2026-12-09, in the conversation this plan was written in. They are
recorded in `docs/plan.md` as D60 to D62 by the first PR after this plan is accepted (SH0), not by
this document.

| What | Decision | What it overturns |
| --- | --- | --- |
| How deep | The brain may be rewritten from scratch | The first version's first non-goal; `structure.md`'s choice to keep the brain's shape, as an end state |
| In what order | Two phases: a deep refactor first, then a complete rewrite built on it | — |
| Server code | Shared with the server instead of copied, also where the server has to be refactored for it | CLAUDE.md section 3 ("never import server packages") and its opening paragraph; the copy list of D5's consequences; D13's "its own copy of the server's geodata" and "copied `CanMove`" |

What stays decided as before: the bot is its own module in its own repository (D5), it plays
through the real client protocol, and the server is never special-cased for bots. A shared module
is a change of where code lives, not of what the server does for a bot.

## Goal

**Phase 1 (M17), refactor what survives.** The rule for what belongs in it: *a change is phase 1
work only if a rewrite keeps its result.* Refactoring the brain's insides and then rewriting them
pays for the same code twice.

1. The brain's tests are of the form the test strategy already asks for, events and a clock in,
   frames out, and they run against any brain (BT). This is what makes the rewrite safe, and it is
   the largest item of the plan.
2. One model of a fight at a spot, pure and in `internal/charmodel`, that the spot fit, the rest
   rule and the spot value read (FE). The gates that repeat the datapack are generated from it,
   and a scorer checks the hand-written rotations (RS0, RS1).
3. A preset is written as a list of named parts, and no code branches on a preset's name to choose
   behavior (FM2, TR1).
4. Server code comes from the shared module, part by part, as the server issues land (SH).
5. The facts the new brain's design needs are measured, not guessed (ME).
6. The open issues the models answer are fixed on the present brain: #1068, #980, #1077 and #1072
   (FE2, FE3, GD1, FE4). These are issue work, not refactors, and they do not wait for a rewrite.

**The gate (GT).** Phase 2 starts on the owner's decision, taken when phase 1 has produced what
section 9 lists, with the rewrite's cost measured instead of estimated.

**Phase 2 (M18), the new brain.**

7. A brain is built from the features its profile lists. A feature owns its state, and nothing
   else can reach it. What features need from each other is a declared, typed surface.
8. The new brain replaces the present one preset by preset, each switch judged on the black-box
   suite, the live scenarios and a home run. The present brain and its white-box tests are deleted
   when the last preset has moved.

What phase 1 does not do, because phase 2 replaces it: the feature descriptors for rules, ticks
and send hooks (FM1), the errand registry (AC1), the state boundary test as an enforced rule
(FM3), the waits (ER2) and the needs list (NR1) of the first version. Each is now a part of the
new brain's shape, named where it went.

How far this goes toward what was asked ("Problem"), said plainly:

- *Composition.* After phase 1 a preset is a readable list of parts, and the present brain still
  holds every behavior. After phase 2 a brain holds only what its profile plays.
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
- converting tests that do not test the brain (decoders, the world model, pure functions);
- changing what the pacer or the login gate do;
- navigation changes. #640 and #315 stay with M7, #1064 with M13;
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
and the timer. BT1 exports a type that does one arm per call, with the test as the scheduler:

```go
// Driver steps a brain by hand: each method is one arm of Run's select. It starts no
// goroutine and no timer; its clock stands where the last call put it.
type Driver struct{ /* the brain, its queue, the frames it wrote */ }

func NewDriver(self Self, cfg BrainConfig, start time.Time) *Driver

func (d *Driver) Events(now time.Time, evs ...Event) error // the queue arm: handle
func (d *Driver) Wake(now time.Time) error                  // the timer arm: wake
func (d *Driver) Due() time.Time                            // when the timer would fire
func (d *Driver) Logout(now time.Time)                      // the logout arm
func (d *Driver) Sent() []Sent                              // frames written since the last call
func (d *Driver) Status() Status                            // what the panel reads

// Sent is one frame the brain wrote. Rule is the rule of the decision that wrote it, as
// Status.Rule and the rule counters name it; "" for a frame no rule wrote.
type Sent struct {
	At    time.Time
	Rule  string
	Frame []byte
}
```

- It lives in `internal/botclient`, as the exports for the live harness do (`harness.go`). The
  mail arm is driven with the `Command` the panel sends today. How a verdict is handed in is
  settled in BT1's PR: the channel is made inside the brain and filled by the authority's
  database check. The fake clock moves out of its test file (`clockfake_test.go`) so that
  another package can use it.
- `BrainConfig` has nine unexported fields that the bot and its session fill in (the account,
  the preset, the markers, the chat log, the valuables, the projects, the link to the panel, the
  logger, the burst skips), and 34 test files set them by hand today. Another package cannot.
  The status and the mail arm both run through one of them, the link. So the driver does what
  `Bot.play` does without its goroutines: it fills those fields itself, from exported inputs of
  its own (an account name, a preset name, the shared pieces a process hands a bot). BT1's PR
  lists the inputs; it exports nothing of the brain's.
- The rule name is part of the public surface already: the panel shows it (`Status.Rule`), the
  metrics count by it (`botmetrics.Bot.Rule`), and #1068 was measured by polling it. So a test
  that checks a rule name checks something an operator sees. The new brain keeps the names
  (NB4).
- A helper plays time forward: wake at `Due` until a deadline, collect what was sent. A test
  never waits on the wall clock, as now.
- Frames are read by opcode and fields. `harness.go` already exports the client opcodes the live
  scenarios read (`OpAction`, `OpUseItem`, `OpMoveBackwardToLocation` and others) and says what
  each packet's first fields are. The suite gets one decoder per client packet it asserts on;
  when the server's client-packet decoders are shared (fatal10110/acis_golang#5657, step 1) they
  replace these.

**BT2, how a spec is written.** The suite is a package of its own, `internal/brainspec`, that
imports `botclient` and cannot see its unexported names. Its rules:

| Today | In a spec |
| --- | --- |
| write the world, or apply an event past `handle` | feed the events through `Events`; builders for the common ones (a monster in sight, HP and MP, an item gained) |
| write the configuration after construction (`b.cfg`, or the brain's copy `b.persona`) | pass it at construction; the values are the same. The nine session fields go through the driver's own inputs (BT1) |
| write a feature's state, or a plain field of the brain | play the history that leads there. A history many specs need is a named prefix, written once: seated, at the trainer's page, in a party behind a leader |
| call `decide` | `Wake` at `Due`: the decision with its reaction delay, the pacer and the send hooks, as in `Run` |
| check the rule and the `Action` | check `Sent`: the rule and the decoded frame |
| check a field of the brain | check what the field causes: the next frames, `Status`, a counter, a log record |

Three more:

- *Time.* A spec asserts what is sent and a bound on when. It never asserts an instant that
  comes from the brain's random source, because a second brain draws its delays in another order.
- *Unreachable state.* A state no sequence of events reaches is not arranged. Its test is
  dropped and the code it covered is listed in the PR as a candidate for deletion.
- *No hidden test.* A spec that a brain does not pass is not skipped by a tag or a list. In phase
  2 a brain declares the features it plays and a spec names the feature it specifies, so the
  suite runs for a brain exactly the specs of its features (NB10).

**BT3, which tests move.**

| Kind | Files (estimate) | Phase 1 |
| --- | --- | --- |
| No brain: the world model, pure functions, the registries | about 75 | stay where they are. Each follows its function, to wherever that goes |
| Uses a brain | about 420 | converted, feature by feature. A converted test moves to `internal/brainspec`. The white-box original is deleted in the same PR when the spec covers the statements the original covered; what is not covered stays, with a line saying why |

The conversion is tests only: no PR of it edits a non-test file, except BT1's driver.

**BT4, the contracts to capture first.** Before any feature's tests: the contracts that hold a
brain together and that no test states today. Each is a spec that fails when the contract is
broken, which the PR shows by breaking it once.

- *The order of the hooks on an event.* The cases the first review found: `spoilEvent` and
  `corpseEvent` before `castRefused` on a `SystemMessage`; `standCaster`, `onceCast` and
  `servitorBuffStarted` before `castAt` is cleared on a `MagicSkillUse`; the death record reads
  the spot that `diedAtSpot` clears; spoil before corpse on a `SystemMessage` and a
  `MagicSkillUse`, the reverse on a `Die`; the fourteen hooks that read state from before
  `World.Apply`. BT4's PR reads `handle` arm by arm and lists every such dependency it finds, with
  the spec that pins it.
- *What an errand under way blocks.* The seven hand-kept lists of F4 answer questions an
  observer can ask: does a bot on this errand accept a party invitation, answer a trade, report
  the errand in its status, hold its party in town, drop the errand when the party calls. One
  table spec per question, a row for every errand in each of its states. Where two lists
  disagree the table shows it, and the difference goes to the owner as a question, one a row.
- *The server's limits.* Over a long play of each preset's busiest moments: frames a second
  under the server's burst and average limits, bypasses at least 100 ms apart, emotes at least
  2 s apart, the chat gates (`docs/plan.md`, "server limits"), and the gates the pacer also
  guards that the server enforces without an answer: a drop, a craft and a multisell choice
  each inside its server interval (`pacing.go`: `dropGap`, `craftGap`, `multiSellGap`), and the
  keepalive against the idle close. These are operational safety, and the new brain is judged
  on the same specs before it sends a frame to a real server.
- *The session's edges.* Entering the world and the first decision, logout asked and refused,
  death and the restart, the prompts a bot answers, a lost connection.
- *Exclusive states.* A duel, a private store and a bot party each stop other features (F4:
  `inDuel` is read in 11 files, `b.store.active()` in 12, `inBotParty` in 17). A table spec per
  state: what the bot still does and what it no longer does.

**BT5, measuring it.** Each conversion PR states four numbers:

- the test files left in the package that use a brain (about 420 today): the progress;
- statement coverage of the feature's files from `internal/brainspec` alone
  (`go test -coverpkg`), beside the coverage the white-box tests gave: the completeness;
- three mutations of the feature made by hand (a flipped condition, a dropped hook call, a
  changed constant) and the spec that fails on each: evidence that the specs bite;
- the suite's run time in CI, where the tier runs with `-race`.

The first three features converted give the rate, in specs and in days. Phase 1's size is known
after them and not before; PQ8 is decided on that number.

**Order.** BT1, then BT4, then features. Features go in the order the presets will switch (ME2),
and a feature that an open M16 issue is changing waits for it (PQ6), since both would edit the
same test files.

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

The persona constructors of `botclient` (`DefaultPersona` in `rules.go`, `TownPersona`,
`WorkshopPersona`) are not split in phase 1. The parts are the ways presets differ, and the
twenty-odd policies every preset shares stay inside `DefaultPersona`. The new brain takes the
same `Persona` (NB1), so the parts written here are the parts it is built from.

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

The server's own schedule decides when each lands. Nothing in phase 1 or phase 2 waits for one,
with one exception named in PQ9.

**SH0, the rules follow the decision.** One docs PR, the first after this plan is accepted:
D60 to D62 in `docs/plan.md`; D5's consequences and D13 reworded; CLAUDE.md's opening paragraph,
its workspace table and its section 3 changed from "never import server packages" to "import the
server only through its shared module". The server checkout stays read-only for a bot lane, and a
server change stays a server issue.

**SH1 to SH6, adopting each part.** One PR here for each server issue, when a version of the
module that holds it is tagged:

- the copy is deleted and its importers move to the module. The bot's tests of the copy go with
  it, except the ones that are the bot's own evidence: the recorded frames
  (`internal/botwire/testdata/recorded`) stay and run against the shared decoders;
- a test in this repository states the boundary, as the wire boundary test does today: the only
  import path of the server's module is `…/acis_golang/shared/…`;
- where the bot changed its copy (the three additions to `wire`, `Region.Stored`, the engine's
  door masks and its `walk.go`), the difference is settled on the server issue first, so that
  one implementation is left. The server issues name each of them.

**SH7, one version on both sides.** `go.mod` pins the module at a tag. The e2e stack runs the
server image built from the same commit (the server publishes one per commit of `main`,
fatal10110/acis_golang#4525). A bump is one PR that moves both, and its e2e run is the check.
The nightly run against the server's `main` that `docs/plan.md` asks for stays as the early
warning. A bot built against one version and connected to another is today's risk, unchanged;
what changes is that the version is written down.

**SH8, the datapack in PR CI.** The server's repository carries the whole datapack XML
(`aCis_datapack/`, without geodata), checked against a manifest in its own CI. This
repository's PR CI has none, which is why `TestBehaviorRowsShipped` and RS0's generator cannot
run there. With SH7, CI checks out the server at the pinned version and sets `BOT_DATAPACK_XML`
to it, and the tests that need the datapack run on every PR. `TestBehaviorRowsShipped` reads
`classes`, `skills` and `npcs`, which are all there.

### 8. Measurements for the new design (ME)

The first version designed from the code alone, and its review removed four designs. The new
brain's design is written at the gate, from these four measurements. None changes what a bot
does.

- **ME1, who reaches into whom.** The analyzer the first version proposed as FM3: a test that
  type-checks the package with the standard library (`go/parser`, `go/types`, the source
  importer; the module has no `golang.org/x/tools`) and lists every selection, in a file of one
  feature, of a field of a struct type another feature owns. Its output is a table of feature
  against feature with a count, and the list of the plain `Brain` fields more than one feature
  touches. That table is the list of things features need from each other, which NB5 has to give
  a declared form. In phase 1 it is a measurement and enforces nothing: the present brain's
  crossings are not removed, because the present brain is replaced.
- **ME2, which preset plays which rules.** From a home run: the count of decisions by rule and
  by preset. The rule counters exist (`botmetrics.Bot.Rule`) but carry no preset:
  `Registry.NewBot` takes no argument. ME2's PR adds the preset to the reading. The table gives
  each preset's real feature set, the order in which presets switch (NB10: fewest rules first
  among those that farm) and the order in which BT converts.
- **ME3, where errands stop.** ER1's counters after one home run: errand, step, reason. It says
  which errand steps fail live, which is what the errand helpers of NB6 have to be shaped by.
- **ME4, what a brain costs.** Benchmarks of the present brain, with the driver: a decision, an
  event batch, a send, and the memory one brain holds after an hour of a recorded play. The
  bots run inside a resource cap on the owner's machine (`docs/home.md`); these are the
  numbers the new brain may not exceed (NB10).

### 9. The gate (GT)

Phase 2 starts when the owner says so. The proposal is to ask when all of the following exist:

1. BT1 and BT4: the driver, and the suite's specs of the contracts that hold a brain together,
   green on the present brain in CI.
2. BT's specs of the features of the first preset to switch, with their coverage and mutation
   numbers, and the conversion rate measured over at least three features.
3. FE1 merged, so the fight model is outside the brain. RS0 and RS1 merged, so the rows' gates
   and the scorer are too.
4. FM2 and TR1 merged: presets are lists of parts and `internal/botparty` reads traits.
5. ME1 to ME4, as tables in the repository.
6. SH0, and every part of section 7 whose server issue has landed by then.
7. **The new brain's design document**, written from 1 to 6 and reviewed against the code as
   this plan was. It turns "Its shape" below into a design: every contract of BT4 with the place
   that keeps it, every pair of ME1's table with the fact or call that replaces it, and the
   cost of the rewrite as a count of features and specs at the measured rate.

What the gate does not wait for: the conversion of every feature's tests (a feature's specs are
due before that feature is rewritten, NB10); the behavior changes of FE2 and FE3, which follow
their own home runs; the server issues not yet landed. PQ8 offers the stricter gate, with
everything converted first.

If the document of item 7 shows the rewrite is not worth its cost, phase 1 still stands on its
own: the suite, the models, the composed presets and the shared code are all improvements of
the present brain.

## Phase 2: the new brain

This section gives the new brain's shape and how it replaces the present one. It is not yet a
design: the design document is item 7 of the gate, written from phase 1's measurements. What is
fixed here is what that document must keep, the direction of each part, and the way the switch
is made.

### What the new brain must keep

From `structure.md`, the first version's review and CLAUDE.md. A design that breaks one of these
says so and why.

- **One goroutine owns a bot's brain and world model, with an injected clock and one writer a
  connection.** The session's reader is the second goroutine, joined before the next dial.
  Every shared mutable value has one owner.
- **The ordered rule table** is how a bot decides: first match wins, and the order is written in
  one place with its reasons. The rule names are public (panel, metrics).
- **The order of the hooks on an event is a contract**, for four reasons the first review
  verified:
  - hooks are ordered around the brain's own writes, not only the world's (`castRefused` after
    the spoil and corpse hooks; the cast hooks before `castAt` is cleared; the death record
    before `diedAtSpot` clears the spot);
  - two features run in one order on one event and the other order on another (spoil and corpse
    on a `SystemMessage` and on a `Die`);
  - values pass from hook to hook (`pvpEvent`'s time, the penalty mark from `deathLog` to
    `penaltyLog`, the gatekeeper flag of a teleport);
  - one feature has hooks on both sides of `World.Apply` with other features between them (the
    party).
- **Errands share an outline and little else.** After an NPC's page opens, each errand's steps,
  answers and timeouts are its own (`structure.md`: "only the outline is shared; transitions and
  failures are the feature"). One data type for every errand does not fit them.
- **What can turn a feature on at run time.** A session changes the bot's class; a GM or the
  panel orders a follow, an assist, a stay or a join; the organizer changes the party slot.
  Features with effects outside the bot run whatever the profile: the door table, the stay
  record, the use meter, the status, the party claims.
- **The limits.** Frames a second, bypass spacing, the chat and emote gates, the drop, craft
  and multisell gates, the keepalive, the login rate, the resource cap.
- **A brain without a travel map is supported**, and so is one without navigation.

### Its shape (NB1 to NB8)

**NB1, where it lives.** A new package tree beside the present one, working name
`internal/brain`. `internal/botclient` keeps what a rewrite keeps ("What a rewrite would keep"):
the session, login, the reader, the world model, the event types, the registries, and the
configuration types (`BrainConfig`, `Persona` and its policies), which stay the vocabulary of
`cmd/bots`, the panel and the suite. The new brain takes the same configuration, so nothing
above the session changes when a preset switches. `internal/brain` imports `botclient`; the
session does not import the brain: `cmd/bots` hands it a constructor (NB9).

**NB2, a feature.** One Go type per feature, holding that feature's state and nothing else.
PQ10 asks whether each is a package of its own, which makes "nothing else can reach it" a
compile error, at the price of an exported kernel and world surface; the proposal is packages.
A feature supplies, to the kernel, any of: handlers of events, rules, deadlines for the next
wake, hooks on a sent frame, errands, and facts (NB5). The kernel builds a brain from the
features a configuration turns on. This is FM2b of the first version made the starting point
instead of the last step, with its hard half answered by the list above: a feature that an order
or a class change can turn on is on, and idle, from the start.

**NB3, events.** Each event kind has one ordered list of handler names, all of them in one file,
as the rule order is. Features supply the handlers; a handler of a feature that is off is
absent. This keeps the contract where it can be read: the order is per event kind, not per
feature, so spoil can precede corpse on one kind and follow it on another. A handler gets the
event with the world's values before and after it was applied, which removes the split into
"before `Apply`" and "after". Values that pass between hooks today become fields of a small
per-batch record the kernel owns. Facts derived from several events (a cast started, ended,
refused) are worked out once, by the feature that owns them, and handed on as events of their
own, placed in the lists like any other. The first version's review refused hook lists in the
present brain because a list in the features' order cannot keep these orders. This form keeps
them, and BT4's specs are the proof it has to pass.

**NB4, decisions.** The rule table, as now: one list of names in one file under the comment that
explains the order, the rows supplied by features, a table per brain that holds only the rows of
its features (the store's own table stays a second list). The rule names do not change where
the behavior does not. The division of labor is stated once and kept: *order decides what is
exclusive and what comes first; a model decides among alternatives of the same kind* (which
spot, which target, which source of an item, which attack). No rule is ordered by a learned
weight.

**NB5, what features know of each other.** Three ways, and no fourth: the world model, which all
may read; a call on another feature's exported method, where one feature commands another; and
facts, small typed values a feature publishes to the kernel for anyone to read (in a duel, a
store is open, in a bot party, resting and for what, an errand is under way and which). ME1's
table is the list to cover. "Is an errand running" is one fact with one definition, which is
the errand registry of the first version (AC1) without a registry to keep in step.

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
Game data is read through one package that owns the indexes the bot derives; `TravelMap` (F6)
is not rebuilt in the new brain. Behind that package are the bot's readers today and the shared
loaders when fatal10110/acis_golang#5655 lands, so features do not change when it does.

### How it lands (NB9 to NB12)

**NB9, the seam and the guard.** A session builds its brain in one place (`Bot.play`,
`session.go`) and calls one method, `Run`. The first PR of phase 2 gives the session a
constructor to call instead, set by `cmd/bots` from the preset. It also exports the nine
unexported fields of `BrainConfig` that the bot and its session fill in for the brain (the
account, the preset, the markers, the chat log, the valuables, the projects, the link to the
panel, the logger, the burst skips) and the types behind them, as far as the new brain uses
them. No interface is added in phase 1 for this: the second implementation arrives with that
PR.

The pacer is the present brain's own (`pacing.go`), and nothing under the brain limits what it
writes: `GameConn.Send` writes what it is given. So before a second brain writes to a real
server, the session's sender gains a guard that counts frames against the server's limits and,
past them, drops the frame, counts it and logs once. It is a backstop and not the pacing: the
new brain uses the present pacer's code. The guard's counter must read zero for the present
brain over a home run before it is trusted to judge the new one.

**NB10, preset by preset.**

- Both brains are in the binary. A preset names its brain, and a flag overrides it for one run,
  so a switch is undone without a build.
- A brain declares the features it plays. `internal/brainspec` runs, for each brain, the specs
  of its features and the kernel contracts (BT4). A feature is written in the new brain only
  after its specs are green on the present one.
- The order of presets comes from ME2: fewest rules first among the presets that farm. The
  first preset carries the kernel with it and is the expensive one.
- A preset switches when: its specs and the kernel's pass on the new brain; the live scenarios
  that play it pass; ME4's numbers are not exceeded; and one home run with the preset's bots
  split between the two brains shows the new half no worse on deaths per bot-hour, adena and
  exp an hour and the guard's counter. The run is the owner's.

**NB11, work on two brains.** While both exist, a bug is fixed in both where both have the code.
A new feature is written for the new brain if its preset has switched, and for the present one
otherwise, with specs, which the new brain then has to pass. PQ11 asks whether feature work
pauses instead.

**NB12, the end.** When the last preset has switched and one home run has passed on the new
brain alone, the present brain is deleted in one PR: the methods of `*Brain`, the state only
they use, and the white-box tests that are left. The kept types that share its files today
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
- **Converting every test before anything else.** PQ8's strict option. It delays the first
  evidence that the new shape works by the whole conversion.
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
  literals in 73 test files for a boundary that buys reading only. BT removes those literals'
  reason to exist, and NB8 does not rebuild the struct.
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

Three things are decided ("Decided"). For the rest, proposed answers are the plan's; each
becomes a numbered decision only when the owner gives it. PQ3 and PQ4 of the first version asked
whether the descriptors, the boundary test and a brain built from its profile were wanted;
"Decided" answers them, and their numbers are not reused.

| # | Question | Options | Proposed |
| --- | --- | --- | --- |
| PQ1 | #980's open question: is the extra dying at richer spots acceptable, and if not, what is a death worth | (a) fix the model's blind spot only (FE3a) and measure again; (b) price a death at the time and exp it costs, which #980's run suggests would not change the ranking; (c) the owner sets a price in minutes of farming | (a) now; (c) with FE3b if the gap is still there |
| PQ2 | FE3b, the shared table of what bots met at a spot: wanted? It is OP2 without exploration, one half of open question SD4 | no; yes, behind a flag, in memory only; yes, seeded from the outcome log at start | decide on FE3a's home run; if yes, behind a flag and in memory |
| PQ5 | After RS1's table: may an attack order be generated where the two plays agree (RS2, NB8) | yes, row by row; no, the scorer stays a check | decide on the table |
| PQ6 | Timing against M16, whose acceptance (#1060) is a home run with deaths per bot-hour among its four criteria | (a) now only steps that change no behavior and touch no file an open M16 issue names, the rest after #1060; (b) everything after #1060 | (a): BT1, BT4 and the features M16 is not changing, FE1, FM2, RS0, ER1's NPC errands, ME1, FE3a's measurement, SH0 |
| PQ7 | The milestones | M17 for phase 1 and M18 for phase 2, with GD1 and FE4 under M16; or one milestone | M17 "Refactor what survives" and M18 "The new brain" |
| PQ8 | How much of the suite before phase 2 starts | (a) the kernel contracts and the first preset's features, each later feature before it is rewritten; (b) every feature converted first | (a), decided on the rate BT5 measures |
| PQ9 | Does phase 2 wait for a server issue | (a) no: game data sits behind one package (NB8) and the fight model behind `charmodel`, so a shared part replaces a copy without touching features; (b) wait for fatal10110/acis_golang#5654 and #5655, so no feature is written on types that will change | (a); (b) only if both have landed or are close when the gate is reached |
| PQ10 | A feature of the new brain: its own package, or one package with a test that checks the boundary | packages; one package | packages, decided in the design document on ME1's table |
| PQ11 | Feature work while two brains exist | (a) it goes on, as NB11 says; (b) it pauses for presets not yet switched | (a) |

## Testing

No `-race` run on the owner's machine; CI runs the unit tier with it. Live scenarios never run
with it.

- **Phase 1's proof is per kind of step.**

  | Step | Proof |
  | --- | --- |
  | BT1 | the driver calls the methods `Run` calls, one arm each; a test runs one recorded sequence through `Run` with the fake clock and through the driver and compares the frames |
  | BT4, BT's features | tests only. Each PR shows the coverage beside the white-box tests', and three mutations the specs catch (BT5) |
  | FE1 | the old bodies kept as an oracle and compared with `==` over a matrix; the existing tests unchanged |
  | ER1, TR1 | the existing tests, unchanged; they add a field, a log line and a counter |
  | The first PRs of FE2 and FE3a, ME1 to ME4, RS1 | they add a test, a table or a benchmark and edit no rule |
  | FM2 | every preset's `BrainConfig` data before and after, over a matrix of shared values; the existing probe tests of its function fields |
  | RS0 | its PR 2: every row's gates and `From` equal the generated table, and every skill has an entry |
  | SH1 to SH6 | the bot's tests of the area, run against the shared code; the recorded frames; an e2e run on the stack at the pinned version |

  A PR of this kind that needs to edit a test's expectation is not of this kind, and says what
  changed.
- **A step that changes behavior** (FE2, FE3a's second step, FE3b, FE4, GD1) follows Class C of
  `agents/process-skills.md`: the failing test first. From BT1 on, that test is a spec. FE2 uses
  #1068's five unit cases, with the dagger's "stands at the MP of one kill" read as the reserve
  plus that MP times `cover`, and a sixth for the crafter's rest. GD1 uses #1077's point. FE3a
  gets a spot whose own monsters fit and whose neighbors do not.
- **Phase 2's proof is the suite.** A feature of the new brain passes the specs the present
  brain passes. A spec changed to let the new brain pass is a behavior change and is reviewed as
  one.
- **Home runs.** They are the owner's, and several share one number, deaths per bot-hour:
  #1060's acceptance (with GD1 and FE4, which are M16's), FE2's, FE3a's, and each preset's
  switch (NB10). So of the changes judged on that number one lands per home run: #1060's first,
  then FE2, then FE3a, then the presets. A preset's switch splits that preset's bots between the
  two brains inside one run, which is its own control. Before FE2 the owner repeats #1068's own
  measure (ten `/api/bots` polls of the rule each bot is in) for the rest share, and runs #990
  and #398 for deaths and exp by class. FE2's live acceptance is #1068's: `rest` under 10 % of
  polled time, party leaders resting under 10 %, deaths per bot-hour not above the baseline.
- **Live scenarios.** A PR runs the scenarios that assert what it changed, on the stack or the
  live server. #950, #1074 and #1075 are open flakes in that tier; a PR that meets one says so
  and does not retry until green.

## Delivery

Proposed milestones: M17, "Refactor what survives", and M18, "The new brain". GD1 and FE4 belong
to M16. Nothing is filed here. Each row is one PR unless it says otherwise.

**Phase 1.**

| PR | Scope | Needs | Changes behavior | Closes or advances |
| --- | --- | --- | --- | --- |
| SH0 | D60 to D62 in `docs/plan.md`; CLAUDE.md, D5's consequences and D13 reworded | this plan accepted | no | — |
| BT1 | The driver, `internal/brainspec` with its builders, prefixes and frame decoders, and the first specs | — | no | — |
| BT4 | The kernel contracts as specs: hook order, what an errand blocks, the limits, the session's edges, the exclusive states (5 PRs) | BT1 | no | #1045 (its errand list, as a table) |
| BT, features | Each feature's tests converted, in ME2's order; lanes of tests-only PRs | BT1; ME2 for the order; a feature M16 is changing waits (PQ6) | no | — |
| FE1 | The pack fight as a pure function in `charmodel`; `packFight` and `memberDie` on it, each with its oracle test (2 PRs, and one that deletes the oracles) | — | no | — |
| FE2 | The MP budget table (1 PR); then, each behind its own persona switch: the two levels behind one function, the plain hit where it wins, the party rules, the buffer's rest (4 PRs) | FE1; the server's regeneration read; the baseline measures; #1060 closed | first PR no; then rest and stand times | #1068 |
| FE3a | Who kills at unfamiliar spots, from the owner's logs (1 PR, a measurement); then the neighbors as threats of a spot (1 PR) | the logs for the first; FE1 and FE2's home run for the second | first PR no; then which spots fit | #980; helps #773 |
| FE3b | The shared table of exposure and deaths, behind a flag | FE3a's home run; PQ1, PQ2 | spot order, with the flag on | #980 |
| FE4 | The demand hunt as a filter of `claimSpot`; the organizer admits by trip cost | M16's sequencing | a demand leader takes a trip | #1072 (M16) |
| GD1 | The escape town; every `nearestTown` call named and the scroll trips fixed | the server's restart choice read; M16's sequencing | trips that start with a scroll | #1077 (M16) |
| RS0 | The generated skill table (1 PR); the two CI tests (1 PR); the four gates derived and their literals removed (1 PR); a step's and a toggle's `From` (1 PR) | the datapack on the generating machine | no | — |
| RS1 | The scorer on `charmodel`'s play, and its table of differences | FE1 | no | — |
| FM2 | Presets as lists of named parts; `has` for the readers of the flags; the name tests in `preset.brain` gone (2 PRs) | — | no | — |
| TR1 | Traits on `botparty.Candidate`: from the preset's name first, from the parts after FM2 (2 PRs) | FE4 merged, or a rebase over it; FM2 for the second | no | — |
| ER1 | `giveUp` with typed errands, steps and reasons; `approach` reports why it failed; the NPC errands (1 PR), then the trade errands and the trip (1 PR) | — for the first; #1060 and GD1 for the second | no (a log line and a counter) | — |
| ME1 | The analyzer and its table of crossings | — | no | — |
| ME2 | Decisions by rule and preset, from a home run | a home run | no | — |
| ME3 | ER1's counters, read after a home run | ER1; a home run | no | #1051, #776 (where they stop) |
| ME4 | Benchmarks and the memory of one brain | BT1 | no | — |
| SH1 to SH6 | One adoption PR for each server issue of section 7 | that issue landed and tagged; SH0 | no | — |
| SH7, SH8 | The version pinned on both sides; the datapack in PR CI | SH1 | no | — |
| GT | The new brain's design document, reviewed | section 9, items 1 to 6 | — | — |

**Phase 2.** Rows, not PR counts: the design document sizes them.

| Step | Scope | Needs | Changes behavior |
| --- | --- | --- | --- |
| NB9 | The session's constructor, the exported session fields, the guard under the sender | the gate | no; the guard's counter is new |
| Kernel | The loop, the event lists, the rule table, the facts, the walker and the pacer on the new side; the kernel contracts green | NB9 | not played yet |
| First preset | Its features, each after its specs; then the switch by NB10's four conditions | the kernel; a home run | that preset plays on the new brain |
| Each next preset | The features it adds; its switch | the one before; a home run each | that preset |
| NB7's document, RS2 | The cheapest source; generated attack order | NB7's list in the new brain; RS1, #950, PQ5 | what a bot buys; rotations, row by row |
| NB12 | The present brain and its white-box tests deleted | the last switch and one home run | no |

Order:

1. **Now, beside M16** (PQ6): SH0; BT1, BT4 and the conversion of features M16 is not changing;
   FE1; FM2; RS0; ER1's NPC errands; ME1; FE3a's measurement, which reads logs and touches no
   code path. None changes behavior. BT's PRs edit test files only. The others touch
   `charmodel`, `danger.go`, `party_danger.go`, `party_member_fit.go`, `cmd/bots`,
   `internal/botmetrics`, the kits and `build.go`, `visit.go`, and one call in each NPC errand's
   give-up path. None is a file an open M16 issue names, with one near miss: #1053 names the
   `cmd/bots` wiring of the ledger, and FM2 edits `persona.go` and the readers of the flags in
   the same directory.
2. **With M16:** GD1 (#1077) and FE4 (#1072), in whatever order closes #1060. Whether #1060's
   home run can pass with #1072 open is M16's question, and this plan does not answer it.
3. **After #1060, one change judged on deaths a home run:** FE2, with its switches splitting the
   fleet, then FE3a's second step. Beside them: the rest of BT's first preset, RS1, TR1, ME2 to
   ME4, and each SH adoption as its server issue lands.
4. **The gate:** the design document, then the owner's decision.
5. **Phase 2,** in the order of its table.
6. **When their own gates open:** FE3b (FE3a's home run, PQ1, PQ2), RS2 (RS1, #950, PQ5), NB7's
   document.

At most two lanes on `internal/botclient` at once. Lanes that edit test files only count
separately, since they do not meet feature work in a non-test file; a test file is still one
lane's at a time.

## Risks

| Risk | What limits it |
| --- | --- |
| Phase 1 never ends: the conversion is too large | BT5 measures the rate on three features before the rest is planned; PQ8 (a) starts phase 2 after the kernel and one preset; every converted feature is a gain for the present brain too |
| Phase 1 drifts into improving code the rewrite replaces | The rule in "Goal"; the delivery table has no row that edits the present brain's wiring |
| The suite misses a contract, and the new brain breaks it | BT4 looks for the unwritten ones first; mutations show the specs bite; a preset switches only after the live scenarios and a split home run; the switch is undone by a flag |
| The second brain floods the server or trips a ban | It uses the present pacer's code; the limits are specs (BT4); the guard under the sender drops and counts past the limits; the login gate is not touched |
| Two brains for a long time: every fix twice | NB11; presets switch one at a time, fewest rules first, so the shared part shrinks; PQ11 lets the owner pause feature work instead |
| The new brain costs more memory or CPU than the cap allows | ME4's numbers are a condition of every switch |
| The new shape repeats the old problem at a larger scale | The design document is reviewed against the code before any of it is built, as this plan was; "What the new brain must keep" is that review's evidence |
| A server issue never lands, or lands differently | Nothing waits for one (PQ9); the copies keep working; NB8 keeps game data behind one package |
| The shared module ties the bot's build to the server's releases | SH7: a pinned tag, one bump PR with its e2e run |
| A "no behavior change" PR changes behavior | The proof each one ships with ("Testing"); small PRs |
| FE2 makes bots rest too little and die | FE2 never lowers a sit level except for a bot whose estimate wins with the plain hit; #1068's acceptance bounds deaths per bot-hour by the baseline; `cover` and the band are persona defaults the owner can raise; HP rest is unchanged |
| FE2 cannot reach "rest under 10 %" for a class | Its first PR is the MP budget table, which says so before a rule changes, rebuffs and heals included |
| One home run cannot tell FE2's four changes apart | Each is behind its own persona switch, and the run splits the fleet |
| FE2 raises the sit and stand rate | A bound for each way a rest ends: the band, `restGap` for a member that stands with its leader, and `toggleSettle` over all ("Pacing" in FE2) |
| FE3a widens the pack and too few spots fit | The weight of a neighbor is sized against #980's per-spot data; the status already says why a bot holds no spot (`Status.NoSpot`), so the next run shows it |
| FE3b's table learns from a bad night (a server fault, a GM event) | Off by default; decay; the pooled prior; the filter and the breaker stay |
| A step added after RS0 has no table entry and compiles ungated | The CI test that every row's skill has an entry |
| RS0's generated table goes stale against the datapack | `TestBehaviorRowsShipped` still runs where the datapack is, and gains a check that the table equals it; SH8 brings it into PR CI |
| The plan is large and M16 is not closed | PQ6: only steps that change no behavior and touch no file an open M16 issue names run beside it; every later group has a named gate |

## Gaps

- **Phase 2 is a shape, not a design.** "Its shape" has not been checked against the code the
  way phase 1's designs were. That check is the design document of the gate, and it may change
  NB1 to NB8.
- **The size of the conversion is not known.** About 420 test files use a brain; how many
  specs they become, and how many of their states no events reach, is known after BT5's first
  three features.
- **NB3 is unproven.** Per-kind handler lists are this plan's answer to the evidence that
  refused hook lists. Whether every dependency BT4 finds fits that form is not known until BT4
  has listed them.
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
- **RS1's table cannot be enforced in CI** unless SH8 brings the datapack there.
- **The town tour is not measured** ("Considered and left out").
