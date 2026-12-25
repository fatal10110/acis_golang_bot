# The recipe drive (#1552, part of #1548)

The owner's decision of the epic #1548 (2026-12-25): the bots **earn** the C-grade recipes, there is no
gift, and the whole fleet may look for them. The drive is that: a chosen number of bots hunts the
Create Item 4 armor recipes that fewer than two workshops know, at the monster that drops the scroll
most often an hour. It is the new brain's only (PQ11) and off by default: `-recipe-drive N` (a number
of bots, 0 off), the panel setting `recipe_drive`. It sends no packet of its own: it hands party orders
(`docs/parties/orders.md`) and reads and writes the market board.

## Who decides what

| Decision | Who | Where |
| --- | --- | --- |
| The recipes in play | the organizer, each pass | `botregistry/drive.go`: the recipes of the datapack at craft level 4 (`DriveLevel`, Dwarven or common: the chain mail shirt's is Dwarven, and a workshop's roster level is its craft level) whose product is armor a bot wears |
| A recipe is done | the organizer | two workshops hold it in the roster book of the board (`DriveKnowers`), whichever brain plays them: a known recipe is crafted by either brain and a scroll sale sells to either; a scroll held, stored or found counts toward the two, before any hunt |
| The source | the planner (`botparty/drive.go`) | per recipe the source with the most expected finds an hour for the bots there are: kills an hour of the group (its members' `OrderKills`) times the scroll's rate (`Chance / 100` times the server's roll count), the share of the spot's spawns and the level rule (`LevelPenaltyMultiplier` at the group's top attacker, `UseDeepBlueDropRules` on); a spoil source counts only with a spoiler in the group, by the chance its spoil lands |
| How many bots | the planner | one party a scroll still short: a recipe short of two has two parties, each at a source of its own, and the pass forms one party. The setting is a cap; the ceiling is the smaller of two limits. The sources: a party a scroll still short, each at a source of its own, so a recipe with one source gets one party (8 of the 23 missing on the fleet of 54a3822). The workshops: a workshop asks for one recipe and a scroll no workshop asks for is on no want, so no party forms for it (it needs a member that sells the scroll); 30 workshops at two a recipe ask for 15 recipes at once, at most 30 parties, 90 bots at `-party-size` 3, however many the flag names (to 1000). The recipes beyond the 15 wait until a workshop is free. On a split run only the workshops of the new brain ask (see "Who asks the workshops for it"): half the workshops ask for half the recipes at once, and the board still lists the recipes beyond them (they wait the same way) |
| The group | the planner | a Damage leader and a healer, then hitters ranked by the loss they cost: those within `HitGap` (5) of the monster first (no cut), else the lowest levels (the least cut), then the lowest `EarnHour`; the best prefix by finds an hour; a spoiler for a spoil-only source; no earnings margin (the owner wants the recipes earned), the group at most the bots the setting leaves |
| The monsters watched | the organizer | `driveWatch`: the best 3 sources of **every** recipe still short of scrolls (need above 0), published on the board (`DriveBoard.Watch`); a covered recipe, or one no group can hunt, holds no place from the others. Every bot reports its kill times against them, so the planner needs no recipe's turn to price a source; a recipe no workshop asks for yet still forms no party (see "How many bots") |
| The spot's fit | the leader's brain | a source is a candidate only on a spot the bot reports in `OrderKill.Spots`, which `Market.orderKills` lists after `DemandReadFits` (the neighbors added, `charmodel.ReadAdded`, in the gear worn), also for a monster that is a top hunt order of the ledger; every bot reports, whatever its level over the monster: the cut the level rule makes is the planner's to price (`DropShare`). The claim asks `PackFits` with the crew and the same reading again, for **any** hunt that carries a scroll of the board (not only a watched monster: the watch list moves on while a party hunts) |
| Who asks the workshops for it | each workshop | `Market.wantPieces` reads the board the organizer publishes (`StoreRegistry.Drive`): the workshops that miss a recipe, ordered by owner, take the recipes in order, one recipe each, two workshops a recipe; a workshop posts the scroll of a drive recipe only if it is its own. Only a workshop of the new brain asks: its roster entry says so (`RosterEntry.ReadsDrive`, set by `workshop.publishRoster`), the present brain's does not read the board, and `Assign` and the organizer's "someone asks for it" check (`driveState.read`) both skip an entry without it, so a recipe is never assigned to a workshop that would not post it and a recipe only present-brain workshops lack is on no board and forms no party (`-brain-new-share` below 1) |

## Who owns the state

- The organizer's goroutine (`Organizer.Run`; in `bots ui` the supervisor's `partyPass`) owns the
  drive: its recipe list, its parties (`botparty.State`, plain values passed from pass to pass) and
  the cooldowns. No goroutine is added.
- The board between the organizer and the bots is `StoreRegistry`'s own: the drive board
  (`SetDrive`, an immutable value behind an atomic pointer), the scrolls held (`NoteHeld`, per bot,
  expiring) and the roster. The organizer writes the first and reads the others; a brain reads the
  first and writes the second.

## What stops it

- The setting to 0: the board is withdrawn, the parties end (`recipe drive off`), the workshops post
  their wants as before.
- The recipe known by two workshops, or covered (scrolls held or found plus the knowers reach two):
  the party ends and the drive moves on to the next recipe.
- A find: a party ends on the find as a demand party does (the finder takes its sale trip).
- No spot: the leader holds no claim on the source's spot (the fight model, the reach, the spot taken)
  for `NoSpotFor`: the party breaks and that source cools for `demand_cooldown`, the next best source
  or recipe is tried.
- `demand_hold` over (D59: the exp a hunt costs is bounded): the party ends, its members and its
  source cool for `demand_cooldown`.
- A bot that plays the present brain is never drawn: only candidates the run says play the new brain
  qualify.

## What it does not do

It forms no party for a recipe nobody can ask for (no workshop lacks it), does not change the
present brain's wants, the demand parties' own rules (#1172, #1177) or the hunt orders' prices
(#1556), and does not cover wanted sources other than recipes (#1555).

## The dry run

`TestDriveDryRun` (`internal/botregistry/drive_dryrun_test.go`, skipped without `BOT_DATAPACK_XML` and
`BOT_DRIVE_RUN`) plans the recipes on the data of the run 54a3822 (1000 bots, 30 workshops) and logs
aggregates only. The bots' kill times are derived by the rule the organizer publishes (`driveWatch`):
each bot reports every watched monster, whatever its level. What it assumes: the kill time (146 s, the
run's average, the same against every monster), every bot on the new brain, every bot able to sell all 23 scrolls (the board asks for 15 recipes at a time, so the real fleet forms parties for at most 15 of them at once, 30 parties); the fight model and the
walk are not applied, so every spot holding the monster is listed as walkable and passed, and a spot
the pack reading refuses is a spot the real fleet would lose.
