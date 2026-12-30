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
| Who asks the workshops for it | each workshop | `Market.wantPieces` reads the board the organizer publishes (`StoreRegistry.Drive`): the workshops that miss a recipe and have a place on their dwarven page, or a full one they delete a recipe from (their skips lack one of the asks; #1614), ordered by owner, take the recipes in order, one recipe each, two workshops a recipe; a workshop posts the scroll of a drive recipe only if it is its own. Only a workshop of the new brain asks: its roster entry says so (`RosterEntry.ReadsDrive`, set by `workshop.publishRoster`), the present brain's does not read the board, and `Assign` and the organizer's "someone asks for it" check (`driveState.read`) both skip an entry without it, so a recipe is never assigned to a workshop that would not post it and a recipe only present-brain workshops lack is on no board and forms no party (`-brain-new-share` below 1) |

## Recipe or part (#1575)

A C-grade armor craft takes eight (nine at level 5) of the piece's own part, its first material in
`recipes.xml` (Mithril Boots Design 1958 for recipe 96); a known recipe is no piece until its part is
found. The drive hunts the part of a recipe a workshop already knows, with the same machinery as a scroll
and the same rule for what is worth a hunt.

| Decision | Rule | Where |
| --- | --- | --- |
| Recipe or part | **Parts first.** The organizer hands the planner the parts of the known recipes ahead of the recipes: a recipe known with every other material in reach is worth more than one more recipe nobody can use, and the planner forms one party a pass in that order. A part is hunted only while a workshop wants it; once no part is wanted (or each wanted one has a find on its way), the recipes follow | `botregistry/drive.go` `read`: `out = append(parts, out...)` |
| Which parts | the part of a catalog recipe (its first material, no recipe makes it and no merchant sells it) a monster of a spot drops or spoils, for a recipe a workshop that **reads the board** knows (`RosterEntry.ReadsDrive`: a workshop of the present brain posts no want the drive reads) | `buildDriveCatalog`, `driveState.read` |
| Worth a hunt | a part nobody can craft with is worth none (the armor chain, #1574). The organizer cannot see a workshop's chain, so the workshop decides and the **board's want is the signal**: with the part on the board (`DriveBoard.Parts`), `Market.wantPieces` posts its want only when a learned gear target's chain lacks the part and, beside it, only what a spawned merchant sells (the shop errand buys it) or what monsters drop or spoil, such as Crafted Leather (`Market.readyParts`, planned once a pass for every part). The workshop asks for those materials at the same time, so the part does not wait for them: on night 6 (1d1635a) workshop hz993 waited from 23:17 to 06:35 for Crafted Leather and asked for no Karmian Stocking Design meanwhile, with dozens of bots an hour keeping one for a buyer. A want posted before the board listed the part never passed that gate, so the organizer counts a want only once the board has listed the part for `partSettle` (two minutes: twice the workshop's want gap); a part that leaves the board starts again. A piece whose chain lacks a material no spawned merchant sells and no monster gives (the Crystal D of a D-grade piece, Silver Mold, Varnish of Purity, Mithril Alloy, Blacksmith's Frame) posts no want, so no party forms: the part would be dead stock, and the want comes the day the workshop holds the material or can make it | `market/drive.go` |
| Source | the monster with the most parts an hour for the group, as for a scroll: `DriveSource.Finds` is the part's expected count a kill at the server's rates (`ItemDrop.RatedEach`: a DROP rolls `ceil(RateDropItems)` times, a SPOIL `ceil(RateDropSpoil)`), then the spot's share and the level rule; a spoil source only with a spoiler in the group (`spoilLands`). At the live rates (100, 1) the best ordinary monster of a part drops 0.5 to 5 of it a kill before the level rule (Mithril Boots Design: 0.52 a kill from npc 20751); a group 20 to 30 levels over the monster gets a tenth of that (`DropShare`), about one part in 20 kills. Dozens a kill are raid bosses only. A spoil part comes about one in two to four kills before the cut | `botparty/drive.go` `driveRate` |
| Group | the scroll's: a Damage leader and a healer, a spoiler for a spoil source, ranked hitters, the best prefix by rate; the spot choice has no price of deaths (`spots/pay.go`, #1572), the fight model bounds it | `botparty/drive.go` |
| How many (#1587) | the want is **in units**: the parts of up to three pieces (`partPieces`, the workshop's own three crafts) the workshop's stock, carried and in its private warehouse, does not hold: 24 at a part of eight, none once it holds 24. A workshop that holds one piece's parts still wants the next two pieces'. While one piece still lacks a material monsters give beside the part, the units are one piece's (8), and none once it holds them: parts for pieces that wait on another material are not bought ahead. The units are bounded by the adena past the workshop floor, the price of a unit being the part's reference price, capped at that adena: units times price stay within what the workshop can pay (at least one unit). Two targets of one part want the three pieces' parts, not six. With no board the part is a material as any other (the units one craft lacks, [demand hunts](demand-hunts.md), "The wants on the board", #1595). The planner's need is the units the readers want less the parts **covered**; it forms **a party at each source** of the part (one party a source, `hunted`), up to that need and the bots `Drive.Bots` leaves, one a pass, and none while a demand party hunts the same part. The guard is one way: a demand party may still form for a part a drive party already hunts (`planner.demand` skips drive parties) | `market/drive.go` `readyParts`, `market/demandhunt.go` `wantPieces`, `botparty/drive.go` `drive` |
| Parts held (#1587) | a bot that sells to workshops reports the units it carries of the board's parts that it would sell (`Market.noteHeldParts`, every `heldGap` and at once on a change: an in-process call, no packet; `StoreRegistry.NoteHeldParts`, counted for `HeldTTL`, taken back at the bot's stop). The organizer covers the part by them and by the finds on their way, **a bot once** (a finder with a found claim and a report counts the report's units, a claim with no report yet one unit). A part the bot keeps (its own recipe project's material) or demands itself is no cover, as it is no customer sale (`saleItems`). A workshop's own stock is no cover: its want is net of it, and a workshop reports none. A part in a warehouse of a bot that sells is not counted until a visit takes it out, since the hand-over trades what is carried (#1596, "Parts in a warehouse" below) | `botregistry/drive.go` `partsCovered`, `botclient/surface_drive.go` |
| The end | the party ends on a find (`huntFound`: the finder keeps what it found and takes its sale trip; the next party forms while the units are short), when the part leaves the organizer's list (no workshop that reads the board wants it: it holds enough, lost the recipe or its chain), when the parts held and the finds on their way cover the units (`WhyDriveCovered`), on `Demand.Hold` (the members and the source cool for `Demand.Cooldown`) and with the drive off. A recipe two workshops know does not end it |
| How the parts reach the workshop | by the ways that exist: the finder sells to the want it hunted (customer sale, hand-over). On the new brain one trade hands the units the finder carries, up to the want's ([demand hunts](demand-hunts.md), "The count of a sale", #1595); on the present brain a trade hands one unit. The count in the sale is the trade's, not the drive's, and no sender is added. With the want in units, `wantTotal.Room` lets up to twice the units short of finds hunt the part, a solo hunter too (`DemandWants`), and a hunter stops hunting a part once it carries one |

**The count in the sale (#1595)** is built on the new brain. A finder carries one part, rarely two: a
find is 1.05 to 1.29 parts on average on the dry run's groups, the party ends on it, and a hunter does not
hunt a part it carries. A bot that farms a part's monster near its own level gets the part without the
level cut (0.4 to 5 a kill) and may gather a stock, which one trade now hands over.

**Parts in a warehouse (#1596).** How a selling bot's part gets there, on the default settings:

- A valuable: none of the 31 parts of the drive's recipes reaches the price floor of the valuable test
  (10,000), so none is stored as one.
- The half-speed stash: it runs while the bot is slowed, when the keep for a buyer (`demandKept`) lets the
  part go, so it is junk the shop visit sells and the stash leaves. This holds with `shop.sell_at` over 0,
  the default; with selling off the stash deposits it.
- A recipe project whose chain has the part deposited it at each town visit, and the part stayed stored
  once the project ended.

The new brain now leaves a wanted part carried at the project's deposit and takes a stored one back on a
warehouse visit it makes anyway ([the warehouse](new-brain/warehouse.md), "Wanted materials"). A stored
part still counts for nothing: a visit may never come. Once taken out it is carried, so
`noteHeldParts` counts it like any other.

What this does not do yet: start the hunt of a part for a workshop whose piece lacks Crystal D.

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
(#1556), and does not cover wanted sources other than recipes and the parts of the known ones (#1555). The part
drive adds no goroutine, state or flag: it is a list the organizer builds each pass, a board field
(`DriveBoard.Parts`) and the workshop's own want; it is off with the drive (`-recipe-drive 0`) and
changes nothing for a bot of the present brain.

## The dry run

The parts' dry run is part of the same test: on the data of the recipe night (`run-59b103b-recipe-night`:
`market-final.json`'s wants tell which recipes the 30 workshops know, `bots-final.json` the fleet) it
prints, per known recipe, the part, the source (drop or spoil, monster, level, spot), the group's levels,
the parts an hour, the wait for the first find (the monsters killed until one gives the part, spoiled
monsters for a spoil source, and the minutes; `firstFind`) and the hours for the parts of three pieces
(24 at level 4). Its "N workshops know it" is an **estimate** (the run's workshops less those that want the scroll), far too high:
the game database on 2026-12-25 22:40 counted the characters that know each recipe as Mithril Boots 96: 19, Assault Boots 95: 21,
Chain Gaiters 98: 4, Chain Mail Shirt 97: 3, Boots of Seal 285: 1, Chain Boots 281: 1, Chain Gloves 287: 1 and Chain Hood 280: 0; of the 23
C-grade armor recipes 9 are known at all and 6 by two or more. Those are the recipes whose parts the hunt could look for, and only for
the ones a workshop of the new brain that reads the board knows and whose piece's chain the craft step can make with the part (#1583
crafts Mithril Boots); the rest have no want and no party. The organizer itself reads the roster's books, not this estimate. A drop part comes 0.5 to 5 a
kill before the level rule and about one in 20 kills for the groups of the run (level 66 to 77 against
monsters of 41 to 45; Mithril Boots Design 2.57 parts an hour), so a party yields about one part and a
piece takes about eight parties: the hours are the rate's, not the wait's. On that run's fleet the first
find comes after 2 to 20 kills of the monster, 7 to 25 minutes of fighting without the walk, and a find is
1.05 to 1.29 parts on average.

`TestDriveDryRun` (`internal/botregistry/drive_dryrun_test.go`, skipped without `BOT_DATAPACK_XML` and
`BOT_DRIVE_RUN`) plans the recipes on the data of the run 54a3822 (1000 bots, 30 workshops) and logs
aggregates only. The bots' kill times are derived by the rule the organizer publishes (`driveWatch`):
each bot reports every watched monster, whatever its level. What it assumes: the kill time (146 s, the
run's average, the same against every monster), every bot on the new brain, every bot able to sell all 23 scrolls (the board asks for 15 recipes at a time, so the real fleet forms parties for at most 15 of them at once, 30 parties); the fight model and the
walk are not applied, so every spot holding the monster is listed as walkable and passed, and a spot
the pack reading refuses is a spot the real fleet would lose.
