# Composition, one fight estimate and fewer hand-written steps

Status: a proposal, written on 2026-12-09 from a review of the whole module at `main` f5d9814 and of
the 23 issues open that day. Nothing here is decided and nothing is filed. The questions for the
owner are in "Owner decisions"; the proposed milestone is M17, and the next free decision number is
D60.

This plan follows [`structure.md`](structure.md) (M14), which reviewed the module on 2026-11-26. It
does not repeat that review. Where it reaches a different answer than `structure.md` did, it says so
and gives the new evidence ("What changed since M14").

Bot paths name this repository. Function names are given instead of line numbers, which drift.
Ids in this document carry two letters (FE, GD, AC, CH, FM, TR, ER, NR, RS, TT, PQ) that no other
plan uses. "Verified" means read in the code at f5d9814. "Estimate" means counted with a pattern,
not read one by one.

No design in this plan adds a packet kind, changes a packet's bytes or raises a send rate. Each
delivery row says whether it changes what a bot does.

## Contents

- [Problem](#problem)
- [Goal](#goal)
- [Server behavior this rests on](#server-behavior-this-rests-on)
- [Design](#design)
  - [1. One fight estimate (FE)](#1-one-fight-estimate-fe)
  - [2. Game data and geography (GD)](#2-game-data-and-geography-gd)
  - [3. Errand registry and activity (AC)](#3-errand-registry-and-activity-ac)
  - [4. What an event changed (CH)](#4-what-an-event-changed-ch)
  - [5. Feature modules and composed profiles (FM, TR)](#5-feature-modules-and-composed-profiles-fm-tr)
  - [6. One errand runner (ER)](#6-one-errand-runner-er)
  - [7. Needs and sources (NR)](#7-needs-and-sources-nr)
  - [8. Rotation from data (RS)](#8-rotation-from-data-rs)
  - [9. Town tour (TT)](#9-town-tour-tt)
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
| F8 | **Class play is 55 hand-written rows.** | 9 line kits and 46 profession kits in 22 `kits_*.go` files; about 700 step, heal, buff and toggle literals; about 1,150 gate fields (estimate). About 40 % of the gate fields (estimate) repeat datapack data: `From`, the non-branch `Weapons`, `Charges`, `Undead`, `Within`, `Buff.Party`. `TestBehaviorRowsShipped` (`build_rows_test.go`) exists to check the two copies against each other, where the datapack is on disk. `Step` has 29 gates and one `passes` condition. 52 `Thresholds` blocks and three shared sets hold about 400 HP and MP percents |
| F9 | **"What do I need to buy" is gathered by hand in four places with different members.** | `shopWants` (`budget.go`, 16 sources through `Brain.wants`), `marketWants` (`market.go`), `sourcePieces` (`ledger_sources.go`) and `prepShort` (`townprep.go`, three sources). Where an item comes from is the first match of a fixed order (`ledgerIndex.source`), not the cheapest |
| F10 | **Tests reach into the brain.** | About 300 of the package's 496 test files read or write a field of a brain's sub-struct, some 3,000 times (estimates). Any move of state pays for this |

What is in good shape and stays as it is: the wire package and its boundary test; the world model
(`World` is plain state; besides `Apply` the brain writes into it in about eight places, the
prompts it answers and the skill holds); the pure planners
(`internal/charmodel`, `internal/craftplan`, `internal/botparty`, `internal/nav`), which take values
in and give values out; the ordered rule table as the way a bot decides; the pacer and the login
gate.

### The open issues say the same

The 23 open issues were read on 2026-12-09. No pull request was open. Twelve bear on this plan:

| Issue | What it reports | Which finding | Where this plan takes it |
| --- | --- | --- | --- |
| #1068 | Bots sit a third of the time, nearly all for MP; fighters rest from 20-25 % to 80-90 % MP; a resting leader holds its party | F7, F8 | FE2 |
| #980 | Spots ranked by value: adena up 4-13 %, exp up 3-11 %, deaths up about 40 %. "The value ranking does not price a death" | F7 | FE3, question PQ1 |
| #773 | Low-level mystics died about 75 times each. A breaker shipped (#808); the fit is still a fixed margin | F7 | FE3 keeps the breaker; the live acceptance stays the owner's |
| #1045 | Carry parties break because the leader is on a town errand. #1052 shipped `Status.Errand` on one more hand-kept errand list (`statusErrand`) | F4 | AC1 replaces the list; the live acceptance stays open |
| #1051 | Which trainer step fails in Gludio is unknown; #1050 added a `why` to one errand | F5 | Cause first, from the home run. ER gives every errand that `why` |
| #776 | The shadow rental and the list 1001 exchange have not fired once live in four home runs, three of them with all of MS1-MS6 in | F5, F9 | Their gate is fixed first; they are not merged or moved before that (ER4) |
| #901 | No workshop has learned a C-grade target, so no store sells C gear. Scrolls reach workshops since #1005 (13 sold on the last run, one C-grade); the workshops are still under level 40 | F9 | Nothing to build now; its live check is an acceptance case of NR2 |
| #1077 | A sale trip plans from the nearest town; the Scroll of Escape lands in the restart region's town | F6 | GD1 |
| #1072 | A demand party's leader plans no trip to its hunt spot; `claimHuntSpot` lacks what `pickSpot` has | F1 | FE4 |
| #640 | Routes between outdoor points cut through buildings | — | TT waits for it |
| #315 | Deferred speed leads. Abstract distance is warm at p99 3.65 ms since #581; the open lead is the cell search | — | TT1 computes a town's distances once |
| #950 | `TestLiveSupport` flakes beside other party scenarios: the bot casts nothing after its buffs | — | RS2 waits for it |

Left alone, with the reason: #1064 (no route to a Dungeon Gatekeeper: a map question), #850 (swim
speed, waits for fatal10110/acis_golang#5590), #5, #1074, #1075 and #735 (the live harness), #661
(backlog), #398 and #990 (home-run measurements only the owner can run; "Testing" asks for both
before FE2), #1053 and #1060 (M16's epic and its acceptance). M16 has five open issues: this plan
takes two of them as M16 follow-up work (#1077 in GD1, #1072 in FE4) and leaves the rest of M16's
code alone until #1060 closes (PQ6).

## Goal

1. One estimate of a fight, used by the spot fit, the spot value, the rest rule and the gear
   score. It closes #1068 and gives #980 its missing term.
2. A profile is the list of features it plays. A feature that is not in the list adds no rule, no
   hook, no tick and no state.
3. A feature is wired in one place, its own descriptor, not in up to seven hub sites.
4. "What is this bot doing" has one answer that rules, the status and the party organizer read.
5. An errand is its steps. Walking, waiting, timing out, retrying, shunning and saying why it gave
   up are written once.
6. What a bot needs and where it gets it are computed once and read by the shop, the market, the
   ledger and the town gate.
7. Gates that repeat the datapack are derived from it. A scorer built on the model checks the
   hand-written rotations and names where they disagree.

Non-goals:

- a rewrite of the brain. Every step keeps the ordered rule table, one goroutine per bot, the
  injected clock and tests of the form "events and a clock in, packets out";
- a behavior tree library, a rule engine, a planner inside an errand, a learned policy for the
  rule order or the rotation. `structure.md` declined these and the reasons hold;
- changing what `internal/botwire`, the pacer or the login gate do;
- navigation changes. #640 and #315 stay with M7, #1064 with M13;
- new packages for their own sake. A package moves only where a row of "Delivery" says what the
  move buys;
- server changes.

## Server behavior this rests on

This plan sends nothing new, so it rests on little. The server checkout was not available to this
review; the rows below are taken from the bot's code and the issues that cite the server, and
each PR that depends on one reads the server first, as CLAUDE.md section 2 asks.

| Topic | Behavior | Source |
| --- | --- | --- |
| Where a Scroll of Escape lands | The town of the restart region that holds the character, not the nearest town | #1077 (`model/restart/restart.go`, `mapRegion`, `PointIndexAt`); the bot's `TravelMap.restartRegion` (`supply.go`) |
| What a kill costs in MP | A cast takes `mpInitialConsume` and `mpConsume` | `killAttack` (`danger.go`), which cites `cast/controller.go` `CanCast` |
| Sitting regeneration | Not read for this plan. FE2 reads the server's regeneration formulas before it sizes a rest | to do in FE2 |

## Design

### 1. One fight estimate (FE)

**Today.** Three places answer "how does this fight go":

- `charmodel.Value(p, role, target)` gives kills a minute for the gear score. It counts the time
  to kill, the share of HP lost, the MP of the casts (`Attack.MPCost`) and a rest that wins back
  the larger share.
- `Brain.packFight` gives the kill time and the time to die for the spot fit. It averages over the
  spot's monsters, adds the HP of potions, the party's kills and heals (`crew`) and the servitor.
  It counts none of the bot's own MP; a healer's MP caps the heals (`crew.healed`).
- `ruleRest` sits under `SitMP`, or under `MPReserve` when that is higher and the bot knows an
  attack skill, and stands at `StandMP`. All three are percents from the class row. It asks no
  model.

The first two price one attack: the first step of the rotation that deals damage, is no sustain
step and is not for undead only (`killAttack`, `spotAttack`), or the plain hit where that is
faster. `Value` gives kills a minute for a Damage role only; for a Support role it is HP healed a
minute over a survival floor, which FE1 leaves as it is.

**FE1, the estimate.** One pure function in `internal/charmodel`, which takes values and returns a
value:

```go
// Fight is how one fight of a bot against one monster goes, on average.
type Fight struct {
	Kill   time.Duration // time to kill
	Die    time.Duration // time the monster takes to kill the bot
	MP     float64       // MP the kill costs
	HPLost float64       // HP the kill costs
}

func Estimate(p Profile, attack Attack, target Profile) Fight
```

`Value`, `packFight` (which `killTime` in `earn.go` wraps) and the crew's `kill` and `healed`
(`party_danger.go`) are rewritten on it, one PR each, with their tests unchanged: FE1 changes no
number. It is the same arithmetic in one place (`TimeToKill`, `TimeToDie`, and `Value`'s
`actionsToKill × MPCost`).

FE1 still prices one attack. Pricing the whole rotation is RS1, which gives `Estimate` a second
caller, not a second model.

**FE2, rest on need (#1068).** The issue's "Wanted" is the design; FE2 implements it on FE1:

- A bot stands once its MP covers the next fight: `Fight.MP` at its spot times a margin (a persona
  default, D6), and at least `MPReserve`. HP rest is unchanged.
- A bot whose estimate still wins at its spot with its plain attack (`Estimate` with the zero
  `Attack`) does not sit for MP. It pulls on and casts again as MP comes back.
- A Damage leader does not hold its party for its own skill MP while the party is healthy. The
  party rests for MP when a healer's MP is under the heals one fight needs (`crew.healed`) or the
  leader's estimate needs its skills to win.
- A member stands when its leader stands, unless its own HP or MP is under its sit level.
- A buffer rests up to the cost of its next rebuff plus its role's reserve.

`SitMP` and `StandMP` of the class rows stop being read where the estimate answers; a persona's own
non-zero value still overrides, as today. The rows keep their numbers until the home run confirms
FE2, then a later PR deletes the ones nothing reads.

Pacing: no new packet. Sit and stand keep their present spacing (`toggledAt`).

**FE3, a spot's value counts its deaths (#980, #773).** Today the spot fit is a filter (the time to
die is at least the row's margin times the kill time: 1.5, 2, 3, or 4 for a healer alone) and the
value ranks what passes. A filter then a ranking picks the richest spot that barely passes. #980's
home-run check measured it: at the same spot, class and band, deaths were unchanged (1.01 and 1.03
an hour); the rise came from spots with under an hour of earlier use, at 2.43 deaths an hour
against 1.14, and from aggressive monsters that are not the spot's own.

FE3 ranks by one number, the value the bot keeps:

```
kept = value an hour × 1 / (1 + deaths an hour × hours one death costs)
```

- *Hours one death costs* is the time to restart, walk back (`navDistance` from the restart town
  at the run speed) and rebuff, plus the exp a death takes divided by the exp an hour the bot
  makes there. PQ1 asks the owner to confirm these terms.
- *Deaths an hour* blends two sources. The prior is the estimate's (`Fight.Die` against
  `Fight.Kill` over the spot's pack). The evidence is what bots met there: a process-wide table of
  stays by spot, level band and role, fed by the same record the outcome log writes (`spotStay`),
  whether or not `-outcome-log` is set. The blend is a mean with shrinkage: the prior counts as a
  fixed number of hours of stay (a persona default), so a spot with no history is judged by the
  model and a spot with ten hours of history mostly by what happened.
- The filter stays. A spot the margin rejects is never picked, and the death breaker (#808) stays
  as it is.

The table is a new shared piece: one owner (its mutex), bounded by the number of spots times bands
times roles, decayed with a half-life so old stays fade. Whether it survives a restart is PQ2.

This is a smaller step than `structure.md`'s OP2 (spot choice as a bandit). It adds no exploration:
it only stops a ranking from ignoring a cost the bots already measure. OP1 (learning the kill and
damage factors) stays as `structure.md` proposed it and becomes cheaper, since FE1 gives it one
function to correct.

**FE4, one way to claim a spot (#1072).** `claimHuntSpot` (`demandparty.go`) builds candidates,
claims and sets the visit itself, without the far path of `claimSpot` (the gatekeeper trip, the
carry and fare rules). FE4 makes the demand hunt a filter and an order passed to `claimSpot`, so a
demand leader plans the trip as a band leader does, and the organizer admits a spot by trip cost
(`internal/botparty/demand.go`, `huntSpot`). It waits for M16's acceptance (#1060).

### 2. Game data and geography (GD)

**GD1, where an escape lands (#1077).** `nearestTown` (`status.go`) is called from 15 files;
`restartRegion` from three (`ads.go`, `valuables_hold.go`, `valuables_round.go`). The two answer
different questions: "which town is closest to walk to" and "where does a Scroll of Escape or a
restart put me". GD1 adds `TravelMap.escapeTown(at Point)` on `restartRegion` and goes through
every `nearestTown` call, naming for each which question it asks. The PR lists them. The known
wrong ones are the trips that start with a scroll, which #1077 names: `saleTown`
(`scrollsale.go`), `gearTown` (`gear_town.go`) and `buyTown` (`supplytrip.go`). #1077 is an M16
issue and `scrollsale.go` holds M16's customer sale, so GD1 is M16 follow-up work and is
sequenced with it (PQ6). A unit test uses #1077's real point, the Turek spot at
(-63281, 101365), where the two towns differ.

It changes behavior only where a bot planned from a town it would not land in.

**GD2, `TravelMap` in parts.** `TravelMap` becomes a struct of named parts in the same package:
places (gatekeepers, spawns, regions, zones), items (gear, sets, weapons, shots, potions, prices,
weights), skills (cast ranges, stacks, charges, reagents), monsters (profiles, drops, spoils,
aggro, levels) and crafting (recipes, products, multisells). A method moves to the part whose
fields it reads. It changes no behavior and no exported name; call sites change from
`cfg.Travel.x` to `cfg.Travel.items.x` mechanically.

A separate package (`internal/gamedata`) is not proposed now. It would export some forty types
that the brain reads field by field, for a boundary the parts already draw. It becomes worth it
when a second consumer appears; `internal/botparty` reading spot data is the likely one.

### 3. Errand registry and activity (AC)

**AC1, one registry of errands.** Each errand declares itself once:

```go
type errand struct {
	name string
	// active reports whether the errand is under way.
	active func(b *Brain) bool
	// town marks an errand that takes the bot to a town NPC.
	town bool
	// drop gives the errand up after the step in flight.
	drop func(b *Brain)
}
```

`errandRunning`, `onErrand`, `townErrandUp`, `townVisits`, `dropTownErrands`, `statusErrand` and
the errand test of `tradeReady` become filters over the registry. The first PR changes no behavior: each list keeps exactly its
present members, written as a named set, and a test pins the members before and after. That makes
today's differences visible (F4). A second PR goes through them with the owner: for each errand a
list leaves out, either a test shows why it must be out or it goes in.

**AC2, activity.** One function answers what the bot is doing, from the state that exists:

```go
type activity uint8 // actIdle, actFarm, actFollow, actTown, actSupply, actTravel,
                    // actStore, actCraft, actWorkshop, actArena, actOlympiad,
                    // actSiege, actRound, actCarried

func (b *Brain) activity(now time.Time) activity
```

It is derived, not stored: AC2 adds no state and no transition, so it cannot disagree with the
flags. Rules that test another feature's flag to yield are rewritten to test the activity, one
feature a PR, each proving the same answer on the feature's existing tests. `Status` carries it, so
`internal/botparty` and the panel read one field where they read `Rule`, `Errand`, `NoSpot` and
`CarryTrip` today.

A duel, a fight back and a flee are not activities. They are what the reflex rows at the top of
the table do, and they interrupt any activity.

Storing the activity and making transitions explicit is a later step that this plan does not
propose. It is worth doing only if AC2 shows rules that need to know what the bot was doing
before.

### 4. What an event changed (CH)

**Today.** Fourteen calls in `Brain.handle` run before `World.Apply`. Most are there because they
read state the event is about to erase:

| Calls | What they read before `Apply` |
| --- | --- |
| `valuableSaleEvent`, `handoverEvent`, `fareEvent`, `craftGiveEvent` | the trade a `SendTradeDone` closes |
| `enteredDeadEvent`, `karmaEvent`, `deathLog`, `recordDeath` | the attackers and the spot that the bot's own `Die` clears |
| `partyLeadEvent` | the members a `PartySmallWindowDeleteAll` removes |
| `partyTripEvent` | where the party leader stood before its teleport |
| `buffLapseEvent` | the buff list of a member that a `PartySpelled` replaces |
| `meterEvent` | the stacks an `InventoryUpdate` is about to change |
| `observeWalk`, `doors.Observe` | not established by this review: the first reads the bot's own move, the second keeps the door table and may not need the earlier state at all |

`inParty` and `member` are also captured before `Apply` and passed to two hooks after it
(`spotJoinEvent`, `partyEndEvent`).

`structure.md` left the hooks as explicit calls because "its order is the contract". The order is
a contract only because the hooks need the state from before.

**CH1.** `World.Apply` returns what it changed:

```go
type Change struct {
	WasInParty, WasMember bool
	PartyBefore []int32      // the members a dispersal removed
	Trade       *TradeClosed // the trade a SendTradeDone ended: partner, both sides, done or cancelled
	Death       *OwnDeath    // the bot's own Die: the attackers and their damage at that moment
	LeaderFrom  *Point       // where the party leader stood before a teleport
	Lapsed      []BuffLapse  // the buffs a member's PartySpelled dropped
	Stacks      []StackDelta // the item counts an InventoryUpdate changed
}
```

The first PR is the audit: for each of the fourteen calls, what it reads from before, checked
against its tests; it fills the last row of the table above and fixes the fields of `Change`. Each
hook then moves after `Apply`, one a PR, reading `Change` where it read the world before. Its tests
do not change. A hook whose earlier read cannot be put in `Change` at a fair price stays where it
is and the PR says so. After CH1 the hooks that moved have one shape, `func(b *Brain, ev Event, ch
*Change, now time.Time)`, and run after the world is current. That is what FM1 needs.

`Change` is a value the brain goroutine makes and reads; nothing else sees it.

### 5. Feature modules and composed profiles (FM, TR)

**FM1, a feature is wired in one place.** A descriptor per feature, next to its code:

```go
type feature struct {
	name string
	// on reports whether the persona plays the feature.
	on    func(p *Persona, cfg *BrainConfig) bool
	rules []rule
	// event runs after World.Apply for the event kinds the feature names.
	event func(b *Brain, ev Event, ch *Change, now time.Time)
	// sent sees the packets the brain sent.
	sent  func(b *Brain, a Action, now time.Time)
	// tick runs before the rules of each decision.
	tick  func(b *Brain, now time.Time)
	// errands are the feature's entries of the errand registry (AC1).
	errands []errand
}
```

`rule` gains an `order` key. `NewBrain` builds the brain's tables from the features: the rule
table sorted by `order`, and the event, sent and tick lists in the features' listed order.
`handle`, `send` and `decide` range over the lists instead of naming each call.

FM1 changes no behavior, and it is done so that this can be checked:

- every rule gets as `order` its index in today's `playRules`, so the sorted table is today's
  table. A golden test holds the table of each preset;
- the lists are written in today's call order, and a golden test holds each list;
- every feature is `on` for every persona in FM1. The methods stay on `*Brain`.

It is one PR per hub (`decide`'s ticks, `send`'s hooks, `handle`'s hooks), each a mechanical move
with its golden file. `storeRules` takes the rows it shares with `playRules` (dead, prompt,
command, chat, store) from the same descriptors and keeps its own hand-over row.

This is the "event hooks as ordered lists" that `structure.md` considered and left out. Its
reasons were the mixed shapes of the hooks and the state read before `Apply`. CH1 removes both.

**FM2, a profile lists its features.** `on` starts to answer for real, one feature a PR. A feature
may be switched off for a persona only when a test shows that, for that persona, its rules never
match and its hooks and tick change nothing. Most features already have that test in the form of
"the zero policy does nothing". Then the brain's tables hold only the persona's features, and:

- a farmer's decision walks the rows it can match, not 75;
- a preset in `cmd/bots/persona.go` reads as a composition:

  ```go
  farmer   = profile(core, combat(RoleDamage), loot(GroundAny), farm, town, clanMember, project)
  merchant = farmer.with(store(sessions15to30), valuables)
  workshop = profile(core, combat(RoleCrafter), loot, farm, town, workshopCycle, storeSessions)
  ```

  `Persona` stays the struct it is while this lands; `profile(...)` fills it and names the
  features. The flags of `preset` (`farms`, `store`, `member`, `projects`) and the two name tests
  in `preset.brain` go away one by one.

FM2 changes one thing a test can see: rule names a persona cannot play no longer appear in its
table. It changes no packet.

**FM3, a feature owns its state.** FM1 and FM2 fix the wiring. They do not stop `shop.go` from
writing `b.train.doneLevel` (F1). FM3 does, feature by feature:

- a boundary test, in the manner of `botwire`'s `TestBoundary`: a feature's files may name its own
  sub-struct of `Brain` and the kernel (the world, the clock, the walker, the pacer, the registry
  of errands, the activity, the needs), and nothing of another feature. The test starts with an
  allowlist of today's crossings (F1's examples and the rest a pattern finds) and fails on a new
  one;
- each crossing is then removed by giving the other feature a method that says what is meant
  (`b.train.learnAgain()` for the shop's write), or by moving the shared fact into the kernel. The
  allowlist only shrinks.

FM3 has no end date. It is done at the rate features are touched, the allowlist is the measure,
and it starts with the features no open issue touches (the dyes, the Newbie Guide, the enchant
rule, the shots, the loot queue, the chat). Fields keep their names and places on `Brain`, so the
test files that read them (F10) keep compiling.

Moving a feature's methods off `*Brain` onto its own type, and the world model into its own
package, are not proposed. Both are large mechanical edits, and FM3's test gives the guarantee
they would give.

**TR1, traits instead of preset names.** `internal/botparty` asks a preset's name where it means a
capability: "seats as a healer", "keeps a warehouse", "takes orders", "never leads". `Candidate`
gains those as fields, filled by the registry from the preset in the first PR (no behavior
change) and from the profile's features after FM2. `soloSupportHealer` reads the trait the same
way. A new preset then needs no edit in `botparty`.

### 6. One errand runner (ER)

**Today.** `npcVisit` and `approach` own the walk, the selection and the talk click. After the
page opens, each errand writes its own machine. `ruleNewbie` is the shortest: if the page is open,
send the link the page offers, else shun; otherwise approach, and shun if that fails. The dyes,
the class master, the Olympiad entry, the gatekeeper and the Seven Signs priest repeat that
outline with more steps and their own log lines. The wait for a bypass's answer is already shared
for four of them (`npcVisit.waitUntil`, `trainerReplyTimeout`); the dyes, the shop, the warehouse,
the market and the trainer keep a waiting field and a timeout constant of their own. #1051 shows the cost: nobody knew which step of the trainer failed, and #1050 added a
`why` to that one errand.

**ER1, the runner.** An errand becomes data the runner plays:

```go
type errandScript struct {
	name string
	// due reports whether a visit is due and picks whom to visit.
	due func(b *Brain, now time.Time) (npcVisit, bool)
	// steps run in order once the NPC's page is open.
	steps []errandStep
	// done records the visit (the level it was made at, the time).
	done func(b *Brain, now time.Time)
}

type errandStep struct {
	name string
	// act is the step's packet: a link of the open page, or a request.
	// The result says whether the step sent, waits, is done or failed,
	// with the reason a failure is logged under.
	act func(b *Brain, now time.Time) (Action, stepResult)
	// answered reports whether ev is the server's answer to act.
	answered func(b *Brain, ev Event) (ok, refused bool)
}
```

The runner owns the visit, the click cap (`visitClicks`), the wait for an answer with one default
timeout that a step may override, the retries, the shun or back-off when a step fails, the bound
on the whole errand, and one log line and one counter when it gives up, with the errand, the step
and the reason. It is the errand's entry in the registry (AC1) and its `sent` and `event` hooks
(FM1).

It is plain data and a loop, not a coroutine. A step's state can be shown in the panel and set up
in a test.

`structure.md` left the errand machines alone: "only the outline is shared; transitions and
failures are the feature". That was nine machines. There are 33 now, eleven of them the same
outline after `approach`. The runner takes the outline and leaves the transitions to the steps.

**ER2-ER3, the ports.** One errand a PR, shortest first, each with its tests unchanged except
where they name a field that moved: the Newbie Guide, the dyes, the class master, the Olympiad
entry (ER2); then the shop, the warehouse and the trainer, which pick their NPC in their own way
and keep that in `due` (ER3). The trainer is ported only after #1051 has found its failing step,
so the port does not hide it. An errand that does not fit (the crafter's cycle, the store, the
valuables round) stays as it is; the runner is not stretched to hold it.

Behavior changes in two stated ways: every ported errand gives up with the same log line and
counter, and the reply timeouts that are 5 s under thirteen names become one constant. Each PR
names any other difference it finds.

**ER4, the multisell errands, after #776.** The shadow rental and the list 1001 exchange have
never run on a home run (#776). They are not merged, moved or ported until the gate that keeps
them from firing is found and fixed, and a home run shows them fire. After that `ruleShadow` and
`ruleExchange` become one script with two offers.

**ER5, the trade approach.** "Walk to a player, ask for a trade, wait, give up" becomes one helper
with the four present users (`handover.go`, `partyfare.go`, `partyloot.go`, `valuables_trade.go`),
and the trade-turn guard they repeat becomes one function. Four instances pass `structure.md`'s
bar of three.

### 7. Needs and sources (NR)

**Today.** Each consumable has its own "wants" function (`shotWants`, `supplyWants`, `arrowWants`,
`reagentWants`, `cubicWants`, `crystalGearWants`, `exchangeWants`, `gearWants`, `dyeWants`,
`recoveryWants`, `raiseScrollWants`, `comfortWants`, `workshopWants`, `projectLacks`, `extraWants`,
`workshopOre`, `chainLacks`, `cpShort`, `enchantNeeds`). Four places
add up different subsets (F9). The ledger then follows an item to its source by a fixed order:
sold by an NPC, crystallized, crafted, dropped, spoiled (`ledgerIndex.source`).

**NR1, one list of needs.** A feature registers what it needs:

```go
type need struct {
	item  int32
	count int32
	tier  tier   // today's six: supplies, workshop, project, gear, chain, comfort
	from  string // the feature, for the panel and the log
}
```

`shopWants`, `marketWants`, `sourcePieces` and `prepShort` become filters over one list (by tier,
by who sells the item). The first PR changes no behavior: each consumer keeps its present members
and a test pins its output on fixture brains before and after. As with AC1, the differences then
show: `prepShort` counts shots, supplies and reagents but not arrows, and whether an archer should
be held in town for arrows is a question the list makes askable.

**NR2, the cheapest source.** One function answers where an item comes from, with a cost for each
way: a merchant's price, a store's listing, a workshop's order, an exchange's ingredients, a
recipe's materials (each followed the same way, as `ledgerBuild.expand` follows them today), or a
hunt (the kills it takes at the bot's kill rate, FE1). The ledger and the gear errand take the
cheapest instead of the first. Costs are compared in adena, with time priced at the bot's earning
rate there (`earnRate`).

NR2 waits for M16's acceptance (#1060), because it edits the files M16 is still changing. Its own
acceptance is the two open economy issues: a C-grade recipe scroll a spoiler holds reaches a
workshop (#901), and a level 40 bot with adena and Expertise C gets a C-grade piece by whichever
source is cheapest (#776). NR2 changes behavior and each of its PRs says how.

### 8. Rotation from data (RS)

**RS0, derive what the datapack says.** `CompileBuild` fills from the datapack the gates
`TestBehaviorRowsShipped` already proves equal to it: a step's `From` (the skill's first level in
the class tree), its non-branch `Weapons` (`weaponsAllowed`), `Charges` and `ChargeToMax`, `Undead`
(target UNDEAD), `Within` (the cast range or radius), and a buff's `Party` or `Self` (its target).
The literals are deleted from the rows; a row keeps a gate only where it means to differ, and the
test checks that each such difference is listed (one exists today, `stunAttackReach`). About 500
literals go (estimate). No behavior changes: the test that proves the equality today is the proof.

The class-id sets that repeat the class tree (`mysticClasses`, `fighterClasses`,
`firstProfessions`, `rechargeClasses`) and the crafter's trainer lists (89 NPC ids in
`crafter.go`) are derived the same way, each with a test that the derived set equals today's
before the literal goes.

**RS1, a scorer that checks the rows.** A test-only tool. For a class, a level and a monster of
that level's spots, it scores each attack the bot knows and can cast:

```
score = expected damage of one cast / time the cast takes, with MP priced at the reserve
```

with `charmodel`'s own arithmetic (`hitDamage`, `castTime`, `LandRate`; the scorer lives in that
package), and compares the best with the step the
row casts first. It writes a table of the cases where the two differ, by row and level band. Each
difference is then one of three things: a gap in the model (the row is right), a row that is
wrong, or taste. The table is a file in the repository that a PR must update, so a row change that
goes against the model is seen.

RS1 changes nothing a bot does. It also gives FE1 its second caller: `Estimate` over the rotation
the scorer plays.

**RS2, rows that are only tactics.** A proposal for after RS1, and only if its table is short:
for a row and level band where the scorer and the row agree, the attack order is generated and the
row keeps what no data says (openers, the self heals and their percents, the PvP gates, steps on
another attacker). PQ4 asks the owner whether this is wanted. It waits for #950 (a rotation change
cannot be checked live while `TestLiveSupport` flakes) and takes #990's home run as its baseline.

Debuffs, heals and openers are not scored in RS1. Valuing a stun by the damage it prevents needs
the estimate to play the monster's side too, which is RS2's work if it happens.

### 9. Town tour (TT)

**Today.** A bot in town runs its errands in rule order: class master, Olympiad entry, trainer,
gear, market, shop, shadow, exchange, dyes, warehouse. Rule order encodes two things at once: what must come first
(the shop that buys dyes before the Symbol Maker; gear worn before the next sale) and the order of
the walk. The second is an accident of the first.

**TT1.** An errand (ER1) declares its place and what must come before it. When more than one is
due, the bot orders them by the shortest walk that respects the constraints. With at most ten
stops this is exact (dynamic programming over subsets). The distances between a town's NPCs are
computed once per process and town, since a town's spawns do not move: ten stops are 45 pairs,
and one `Distance` is 0.1 ms at the median and 3.65 ms at p99 (`navigation.md`, since #581).

TT1 waits for #640. Until routes stop cutting through buildings, distances inside a town are not
good enough to order by. It also waits for ER3, which is what gives errands a place to declare.
Whether it is worth doing at all is PQ5: it should be judged on a measurement of how much of a
town visit is walking between NPCs, which the nav metrics can give.

## Owner decisions

Nothing is decided. Proposed answers are the plan's; each becomes a numbered decision (D60 on)
only when the owner gives it.

| # | Question | Options | Proposed |
| --- | --- | --- | --- |
| PQ1 | Does a spot's value subtract the cost of dying there (#980's open question), and what does a death cost | (a) no: keep value over a fixed margin; (b) yes: time to restart, walk back and rebuff, plus the exp lost as time at that spot's rate; (c) as (b) plus a price on the risk of a death penalty level | (b). The penalty is rare since #808 (21 bots at level 1 in #980's check) |
| PQ2 | Does what bots met at a spot (FE3's table) survive a restart | (a) memory only, decayed; (b) seeded at start from the outcome log's last hours when `-outcome-log` is set; (c) a file of its own | (a) first; (b) if a morning's first hours show the deaths again |
| PQ3 | Is the feature list wanted: FM1 (hooks as lists) and FM2 (a profile lists its features), which revisit what `structure.md` left out | yes; FM1 only; no | yes, after CH1, one hub a PR, between waves of feature work |
| PQ4 | After RS1's table: may an attack order be generated where the scorer and the row agree (RS2) | yes, row by row; no, the scorer stays a check | decide on the table |
| PQ5 | Is the town tour (TT1) wanted | yes after #640; measure first; no | measure first |
| PQ6 | When does the structure work run, given M16 is open | (a) FE and GD1 now, the rest after #1060; (b) everything after #1060; (c) everything now | (a): FE1-FE3, GD1, AC1 and RS0 touch none of M16's files |
| PQ7 | The milestone | a new M17; or FE under M10, AC and FM under M14 | M17, "Composition and models" |

## Testing

No step here needs a new kind of test. Every one is covered by the unit tier: events and an
injected clock in, packets out, and table tests of pure functions. No `-race` run on the owner's
machine; CI runs the tier with it.

- **A step that changes no behavior** (FE1, GD2, AC1's first PR, CH1, FM1, TR1's first PR, NR1,
  RS0) ships with the proof that it changes none:
  - a golden file where a table or a list is rebuilt (the rule table per preset, the hook lists,
    the members of each errand list, each consumer's needs on fixture brains, the derived gates
    against today's literals);
  - the existing tests of the moved code, unchanged. A PR of this kind that needs to edit a test's
    expectation is not of this kind, and says what changed.
- **A step that changes behavior** (FE2, FE3, FE4, GD1, AC1's second PR, ER, NR2) follows Class C
  of `agents/process-skills.md`: the failing test first. FE2 uses #1068's five unit cases as
  written. FE3 gets a case with two fitting spots where the richer one has a history of deaths.
  GD1 uses #1077's point.
- **Home runs.** The owner runs #990 and #398 before FE2 lands, so there is a baseline of rest
  share, deaths per bot-hour and exp an hour by class. FE2's live acceptance is #1068's: `rest`
  under 10 % of polled time, party leaders resting under 10 %, deaths per bot-hour not above the
  baseline. FE3's is deaths per hour at unfamiliar spots back toward the familiar rate, with adena
  and exp an hour not below #980's check.
- **Live scenarios.** A PR runs the scenarios that assert what it changed, on the stack or the
  live server, never with `-race`. #950, #1074 and #1075 are open flakes in that tier; a PR that
  meets one says so and does not retry until green.
- **A recorded session as a check for refactors** is an option, not part of the plan: record one
  bot's decoded events, clock and seed for an hour on the owner's machine, and replay them through
  the brain before and after a no-behavior PR to compare the packets. It needs the shared pieces
  (spots, nav) rebuilt the same way, and a recording holds player names and chat, so it stays off
  the repository. It is listed under "Gaps".

## Delivery

Proposed milestone M17, "Composition and models". Nothing is filed. Each row is one PR unless it
says otherwise.

| PR | Scope | Needs | Changes behavior | Closes or advances |
| --- | --- | --- | --- | --- |
| FE1 | `charmodel.Estimate`; `Value`, `packFight`, `killTime`, `memberModel` on it (4 PRs) | — | no | — |
| FE2 | Rest on need: stand at the next fight's MP, melee on when the plain attack wins, the party rules, the buffer's rest | FE1; the baseline home run | rest and stand times | #1068 |
| FE3 | Deaths in a spot's value: the stays table, the blend, the kept value in `claimOrder` | FE1; PQ1, PQ2 | spot choice | #980; helps #773 |
| FE4 | The demand hunt as a filter of `claimSpot`; the organizer admits by trip cost | #1060 | a demand leader takes a trip | #1072 |
| GD1 | `escapeTown`; every `nearestTown` call named and the scroll trips fixed | — | trips that start with a scroll | #1077 |
| GD2 | `TravelMap` in named parts (about 5 PRs, one part each) | — | no | — |
| AC1 | The errand registry; the seven lists as named filters with pinned members; then the differences, with the owner | — | first PR no; second per difference | #1045 (structure) |
| AC2 | `activity`, derived; `Status.Activity`; flag tests rewritten one feature a PR | AC1 | no | — |
| CH1 | The audit of the fourteen pre-`Apply` calls; `World.Apply` returns `Change`; the hooks move after it, one a PR | — | no | — |
| FM1 | The `feature` descriptor; `decide`'s ticks, `send`'s hooks, `handle`'s hooks as lists (3 PRs); `rule.order`; `storeRules`' shared rows from the same descriptors | CH1, AC1; PQ3 | no | — |
| FM2 | `on` per feature; presets as compositions; the preset flags removed | FM1 | a persona's table lists only its rows | — |
| FM3 | The feature boundary test with its allowlist; crossings removed as features are touched | FM1 | no | — |
| TR1 | Traits on `botparty.Candidate`; from the preset first, from the profile after FM2 | — | no | — |
| ER1 | The errand runner; the Newbie Guide on it | AC1 | one give-up line and counter | — |
| ER2 | The dyes, the class master, the Olympiad entry (3 PRs) | ER1 | the same line; one reply timeout | — |
| ER3 | The shop, the warehouse, the trainer (3 PRs) | ER2; #1051's cause for the trainer | the same | #1051 (diagnosis for every errand) |
| ER4 | The shadow rental and the exchange as one script | #776's gate fixed and seen live | no | — |
| ER5 | The trade approach and the trade-turn guard, four users | — | no | — |
| NR1 | One list of needs; the four consumers as filters with pinned output | #1060 | no | — |
| NR2 | Sources with costs; the ledger and the gear errand take the cheapest (several PRs) | NR1, FE1 | where a bot gets an item | #901, #776 |
| RS0 | Derived gates and class sets; the literals removed (one PR a gate kind) | — | no | — |
| RS1 | The scorer and its table of differences | FE1 | no | — |
| RS2 | Generated attack order where the table allows | RS1, #950; PQ4 | rotation, row by row | — |
| TT1 | Errand places and constraints; the tour | ER3, #640; PQ5 | the order of a town visit | — |

Order and lanes:

1. **Now, beside M16** (PQ6): FE1, then FE2 and FE3; GD1; AC1; RS0; ER5; TR1's first PR. They
   touch `charmodel`, `danger.go`, `rules.go`'s rest rule, `spots.go`'s order, the town lookups,
   the errand lists and the kits. None is a file M16's open issues change, except `spots.go`,
   where FE3 edits `claimOrder` only.
2. **After #1060:** CH1, FM1, FM2, AC2, FE4, NR1. These edit `brain.go` and `rules.go`, which a
   quarter of the package's commits change, so they land small, one at a time and between waves of
   feature work, as `structure.md` asked of BR1.
3. **As features are touched:** FM3, ER1-ER3, GD2.
4. **When their gates open:** ER4 (#776), NR2 (NR1), RS1, then RS2 (#950, PQ4), TT1 (#640, PQ5).

At most two lanes on `internal/botclient` at once, and never two on `brain.go`.

## Risks

| Risk | What limits it |
| --- | --- |
| A "no behavior change" PR changes behavior | The golden files and the unchanged tests ("Testing"); small PRs; one hub at a time |
| FE2 makes bots rest too little and die | #1068's acceptance bounds deaths per bot-hour by the baseline; the margin on `Fight.MP` is a persona default the owner can raise; HP rest is unchanged |
| FE3's table learns from a bad night (a server fault, a GM event) | Decay; the prior's weight; the filter and the breaker stay; PQ2 starts with memory only |
| FE3 makes bots avoid every unfamiliar spot, so no spot gets a history | The prior, not zero, judges a spot with no history, so a spot the model likes is still tried; the weight of the prior is the dial |
| Feature work lands on `brain.go` while FM1 is open | FM1 is three small PRs; each is a move a rebase can redo; they land between waves |
| The feature list hides the order that `handle` shows today | The golden list per hub is that order, in one file a reviewer reads in a diff |
| The errand runner grows a knob for every errand | An errand that does not fit stays out (ER2-ER3); the runner's surface is the two structs above, and a PR that adds a field says which errands use it |
| RS0 derives a gate the row meant to differ on | A row keeps a literal where it differs and the test lists every such difference |
| NR2's cheapest source sends many bots to one store or one spot | The board's claims and the spot registry's caps already bound both; NR2 reads them as today |
| The plan is large and M16 is not closed | PQ6: only the first group runs beside M16; every later group has a named gate |

## Gaps

- **The server was not read.** "Server behavior this rests on" has rows taken from the bot's
  code and from issues. FE2 (sitting regeneration) and GD1 (the restart region) read the server
  before they are written.
- **Estimates.** The counts marked as estimates (switch-arm calls, gate fields, the share that
  repeats the datapack, test references) were made with patterns. A PR that depends on one counts
  it again.
- **F4's difference between the errand lists** may be a defect or intended. AC1's second PR
  answers it; this plan does not.
- **A whole rotation in the estimate.** FE1 prices one attack, as today. RS1 is where the rotation
  enters; until then FE2's `Fight.MP` is the MP of the kill attack alone. It undercounts a row
  that opens with a stun, and it overcounts where the plain hit ends the fight. FE2's margin and
  `MPReserve` floor are there for the first; the home run measures both.
- **Monsters that are not the spot's own.** #980 found extra deaths to aggressive monsters that
  are not from the bot's spot (1,482 to 1,885); it does not say where they come from. FE3 answers with what bots met there. Pricing them in
  the model (the aggressive spawns within reach of a spot's territory, which the datapack has) is
  not planned; file it if FE3's home run still shows the gap.
- **A recorded session as a refactor check** ("Testing") is not planned.
- **`Brain`'s methods stay on `Brain`.** FM3 bounds what a feature may touch; it does not make
  features separate types or packages. If the allowlist reaches zero and the owner wants the
  packages, that is a later plan with FM3's test as its proof.
- **Wake-ups.** `decisionAt` still merges its sources by hand. A heap of deadlines per feature
  would follow FM1 naturally and is not planned: nine sources, four of them one `alarm` loop, do
  not need one.
