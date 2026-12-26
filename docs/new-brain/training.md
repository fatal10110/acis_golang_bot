# The trainer on the new brain

`internal/brain/training/` is the port of `internal/botclient/trainer.go` and `trainer_hop.go`
(#1161, NB10 group 2): rule `train` (rule name and attribution unchanged), the handler `train`
of the trainer's page and the skill lists, the handler `trainWarp` of the bot's own warp (the
gatekeeper hop lands on it), the handlers `booksBought` and `trainClassChanged` of the two derived
events it takes, the sent hook `trainSent`, and the visit as a named town errand of the kernel's list
(`errandNamed`, `Town()` true). The entry is `internal/brain/feature_training.go`, place `training`,
tag `training`.

## What is the same

The due test (once per level, again at the SP of the cheapest skill the visit could not afford),
the pick (the nearest trainer of the build's `Kit.Trainers` in sight, else the nearest spawn within
`Persona.TrainerReach`), the five-minute bound (`errandFor`) and its give-up, the skill requests
one at a time with `errand.ReplyWait`, the shun by object id, the give-up records, the hop (one
teleport at most, three planner searches a decision, a landing's walk memoized, `hopFutileFor`).
The hop's frames carry rule `train` because `Trip.Rule` runs inside training's rule.

## What the errand reports

`Active` is `npc != 0` (the walk to a spawn is no visit: the present `onErrand` and `statusErrand`
read the same), `Visits` are the visit and the walk, `Drop` is `reset()` with `since` left alone,
sending nothing and shunning no one (`dropTownErrands`).

## Where the upward reads went (docs/new-brain.md section 5)

| Present call | Now |
| --- | --- |
| `trainHeld` (`leading`, `carrying`, `spot.farming`, `partyStrand.carried`) | `Hooks.Held`, set by party; off is false |
| `townLeash`, `spawnWalk` | `errand.Visitor.Leash` and `SpawnWalk` (the visitor's `Party`, nil: no leash, every spawn) |
| `inBotParty` | `view.InBotParty(w, view.Slot(cfg))` |
| `b.orders.follow` | `Deps.Following` (the same closure the visitor takes) |
| `b.shop.wantBook` | `shop.Shop.WantBook`, nil-safe |
| `booksArrived` writing `doneLevel`, `again` | the derived event `facts.BookBought`, handler `booksBought` -> `Training.BooksBought` |
| `classChanged` writing `doneLevel`, `needSP` | the derived event `facts.ClassChanged`, handler `trainClassChanged` -> `Training.ClassChanged` |
| `hop.teleported(tr.step == tripGone)` | handler `trainWarp` of `facts.OwnWarp`, reading `Record.Gatekeeper` (set by `gatekeeperFlag`, which precedes it in the list) |
| `planQuery`, `searchPath`, `ruleTravel`, `trip.goal/gk/dest/price/onward`, `trip.v.active()` | `Trip.PlanQuery`, `SearchPath`, `Rule`, `Goal`, `Gatekeeper`, `Dest`, `Price`, `Onward`, `Active`; a nil trip plans nothing, so no hop |
| `navDistance` | `Spots.NavDistance` (nil-safe; false without spots, so no hop) |
| `locate`, `locatePlace`, `walker().routes/talkGround/standPoint` | `Walker.Locate`, a local `locatePlace` over `Plan()` and `Nav().Hier.LocatePlace` as spots has it, local `routes` and `talkGround` over `Plan()` and `Nav()` after `Size()` (`talkGround` copies the planner by value, as before) |
| `toggleNeverCovered` | `botclient.ToggleNeverCovered` (`surface_training.go`), a one-line export |

Training sets no hook of a package below it. Its own hook is `Held`; the party sets it.

Hand-off to party: the present `ownTrip` (`party_town.go`) also reads `!b.train.hop.driving()`, so a
member's `endOwnVisits` spares the trip the hop drives. `Training` exports nothing that answers it, and
the errand fact does not either (`Active` is `npc != 0`). When party lands it needs a nil-safe reader of
the hop's driving state (an exported `Training.HopDriving`, false on nil), or a bot that joins a player's
party mid-hop has its trip ended. Done: `Training.HopDriving` is exported and the party's own-trip test reads it
(`party/town.go`).

## Small additions to `internal/brain/errand`

The trainer is the one errand that keeps a walk to a spawn apart from its visit, and the one that
picks its NPC itself and moves the walk and the stand point for its hop. Seven exports, each nil-safe
and tested (`errand/trainer.go`, `trainer_test.go`):

- `Visitor.WalkTo(v, now)`: `Approach` with no object first looks the template up and clicks it, which
  would turn the walk to a spawn into a visit while a shunned twin stands in sight. The present code
  calls `walkTo` directly.
- `NewVisitOf(npcID, at, obj)`: the visit of an NPC the errand chose by object id (the shun is by object
  id), so `Approach` cannot pick a shunned twin and `hopStand` sees the object on the first decision.
- `Visit.SetWalkAt`, `Visit.SetStand`: what `hopWalkAt` and `hopStand` write.
- `Visitor.Leash(now)`, and `TalkRange`, `TalkReach` (the constants the hop plans its ground by).

## Kept as it is

`Sent` forwards only selects and talks to the visit (`Visit.Sent` would also take a bypass as a
reply wait of its own and clear `Opened`); a bypass on the trainer sets the errand's own `waitUntil`.
Training starts no goroutine; the brain's goroutine owns the value.

## Crystallize

A visit of the new brain learns one skill the present brain's does not (#1579): with
`Persona.LearnCrystallize`, on for the workshop, `nextSkill` asks Crystallize (248) after every
skill of the kit. The skill stays out of `Kit.Skills` and `LearnSkills`, which the present brain
reads. It is passive and takes no spellbook. SP (`classes/dwarfFighter.xml`):

| Skill | Class tree | Level | SP |
| --- | --- | --- | --- |
| Crystallize 1 (Crystal D) | Artisan | 20 | 3,700 |
| Create Item 4 | Artisan | 36 | 34,000 |
| Crystallize 2 (Crystal C) | Warsmith | 40 | 33,000 |
| Create Item 5 | Warsmith | 43 | 46,000 |
| Create Item 6 | Warsmith | 49 | 98,000 |

- Level 1 is taken as soon as it can be paid, even while a dearer Create Item level is short.
- Level 2 is taken only once the bot has Create Item 5. The server offers it from 40 and Create
  Item 5 from 43, so the order of the list alone would spend that level's SP in between. A
  Warsmith of level 40 to 42 therefore waits for level 2; Crystal D needs level 1 only. Level 2
  can come before Create Item 6, which it does not wait for.
- Levels 3 to 5 are never asked and make no visit due: nothing above C is crafted.
- A bot already past the levels is offered level 1, then level 2, in one visit. A Maestro visits
  no trainer (the crafter line names none for it).

Specs: `spec_learn_crystallize_test.go`.

## Tests

The package's tests are the visit, the due test, the spellbook, the unanswered link, the no-skills
page, the bound, the held hook, the errand, the sent filter and the hop's seams (no trip, the trip's own
teleport, the memo of planner searches), and `TestNilReceivers`. The hop's planning on a real
navigation fixture is held by `TestSpecTrainerHop` and `TestSpecTrainerHopNotTaken`, which run on
both brains. The present unit tests (`trainer_*_test.go`) stay with the present brain.
