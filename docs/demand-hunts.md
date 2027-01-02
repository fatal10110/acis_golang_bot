# Demand hunts (M16)

The bots hunt what a buyer posted on the market board, at the price it posted (owner request of
2026-12-03, plan decision D59, epic #1053). This page holds the epic's reasoning and design, then one
section per issue as each ships. `S/` is the server checkout (`fatal10110/acis_golang`).

## Why

Each bot values only its own wants, so a demand that the bot holding it cannot serve moves no one.

- **D shots.** 849 bots wear a D weapon, and none has a D shot (home run at 1dec008, 2026-12-03).
  - No spawned NPC sells D shots: the Sales Cat 31075 has no spawn. A workshop crafts them from recipe 20 (scroll 1804) or 317 (scroll 3032).
  - Those scrolls come only from level 21-24 monsters: as a drop at 0.07-0.19 % per kill, or as a spoil.
    - The best spoil sources, 3.6-3.9 % (Lith Witch 21167, Gigant Acolyte 21188, Catacomb Barbed Bat 21139, Hallowed Seer 21209), spawn only in Seven Signs catacombs (`ssq_*` makers, `spawnlist/18_24.xml`), so only members farm them (`spots.go`, `signsFarms`).
    - In the open world: Turek War Hound 20494 (level 24) 2.48 %, Kasha Imp Turen 21120 1.47 %, Mandragora Sapling 20155 and Ol Mahum Deserter 20548 1.29 %. For 3032: Ruin Imp Elder 20507 1.16 %, Ruin Spartoi 20054 1.14 %, Nightmare Weaver 20338 1.05 %.
  - Only workshops hunt recipe scrolls (`huntWants`). They spoil (`dwarvenFighterKit`: Spoil and Sweeper from level 10; `HuntSpoils`), but at level 31-39: on a level-24 monster they keep 64 % of the drops and spoils at level 31, and 10 % from level 34 (`dropShare`).
  - A spot ranks only when it fits the bot's band (`fitsBand`: the spot's top level is at least the bot's level minus 3). So only bots up to about level 27 even consider a level-24 spot, and they value the scroll at its sell price.
- **C-grade gear and recipes (#776, #901).** These are the same shape: the demand is real, but the source monsters are out of the band of the bots that want them.
- **Parties pick spots by exp and adena within their band**, and break past `MaxSpread`. No party ever goes down to lower monsters for an item.

## Server facts this rests on

- **Drop and spoil penalty:** `item.LevelPenaltyMultiplier` (`S/internal/gameserver/model/item/drop.go`) cuts drops by 18 % a level past `monster level + 5`, to 10 % at least, with `UseDeepBlueDropRules = True` on Oracle. `RollKillReward` (`S/.../item/reward.go`) applies it to SPOIL too.
- **Whose level counts:** `Hostile.HighestAttackerLevel` (`S/.../npc/hostile.go`, at `S/.../manager/npcs_rewards.go`), the highest level among the creatures recorded by `RecordAttacker`.
  - A creature is recorded on a hit that does damage (`hostile_hp.go`), or on an offensive skill other than the aggro-reduce types (`cast/effects.go`).
  - Heals and buffs do not record. A root or sleep does.
- **Exp falloff:** none on Oracle (`KillLevelPenaltyFactor = 1`, `PartyXpCutoffMethod = none`). The bot reads the falloff from its settings (#1039, default 5/6), and the cutoff from `party_xp_cutoff`.

## Design

1. **Published wants, with units.** Every source of demand is on the market board, with a count:
   - customers' gear goal pieces and shots (#948, today; DH1 adds the count);
   - workshops' wanted recipe scrolls at their worth, and their drop-only shortfall materials (DH1);
   - recipe projects' drop-only ingredients (DH3).
2. **The ledger** (in `internal/botclient`).
   - One ledger goroutine, started and stopped by the `cmd/bots` wiring with the `StoreRegistry`, builds it every `demandGap` on the injected clock.
   - It builds from a board snapshot, outside the registry's mutex.
   - It publishes the ledger as an immutable value behind an `atomic.Pointer`, which bots, both organizers and the panel read.
   - With no registry, there is no ledger and no demand behavior.
   - It aggregates item → outstanding units and worth per unit.
   - It expands each item by its source:
     - bought from a spawned NPC: not hunted;
     - crystallized from bought gear (Crystal D, #981): not hunted;
     - crafted: its recipe scroll while no online workshop has learned it, and its chain's drop-only materials;
     - dropped or spoiled: its source templates.
   - It subtracts listed supply.
3. **Hunt orders.** Each monster template gets an expected worth per kill at a given highest attacker level, with or without spoil. Seven Signs spots are marked as such; a brain or the organizer admits them only for a bot that can farm them.
   - In a bot party, a healer or buffer, or a member marked as a non-hitter, above the monsters' level + 5 casts nothing offensive at them. The party's drop share is then set by its hitters.
   - A ledger item's hunt worth is what a buyer posted: a workshop's want price, or a customer's `pays` (its `most` bounded by its adena).
4. **Solo bots** hunt ledger items at their hunt worth, the price a buyer posted (`demand_weight`).
   - The bot's existing lower-spot candidates (`lowerFits`) qualify when that worth an hour beats its best fitting spot.
   - A finder marks its claim found and takes a sale trip.
   - A want's units bound how many bots chase it.
   - They sell what they find to its customer.
5. **Demand parties.** The organizer (`bots ui`'s `Supervisor.partyPass` and `bots swarm`'s `Organizer.pass`, both on `botparty`) forms a party for a hunt order:
   - hitters and a spoiler within `monster level + 5`;
   - healers and buffers within D27's band, who cast nothing offensive, roots and sleeps included, at monsters below their level - 5;
   - formed under the owner's party rules as they stand: D26 (size 3, at most 4, a healer) and D27 (forms within 3 levels, breaks past 5).
   - The only new rule is the requested one: the party's spot may be below its members' level.
   - The order rides on the party order to the leader.
6. **Routing and fulfillment.** An order's items go to the order's receiver: a workshop member for crafting inputs, else the finder, who sells or hands them to the customer through the board.

## Issues

| # | Scope | Depends on |
| --- | --- | --- |
| DH1 #1054 | Workshops publish wants with units at a price they can pay; bots with a sale route hunt them (lower spots included), bounded by the units; the sale to the offering workshops | - |
| DH2 #1055 | Panel and metrics: `/api/market`, `recipeWorth`, hunt wants and hunt targets in inspect; the registry wired to the panel | DH1 #1054 |
| DH3 #1056 | The demand ledger: its goroutine and wiring, aggregate, expand by source, subtract supply; projects and next-grade pieces publish; `/api/demand` | DH1, DH2 |
| DH4 #1057 | Hunt orders; healer and buffer restraint over low monsters; the party drop share by hitters; Seven Signs marked | DH3 #1056 |
| DH5 #1058 | Demand parties in `botparty`, for both organizers, with the registry wired to them | DH4 #1057 |
| DH6 #1059 | Demand loot routing and fulfillment; the customer sale, which lets solo bots hunt customer pieces such as set parts | DH5 #1058 |
| DH7 #1060 | Acceptance: e2e and home-run checks | DH1-DH6 |
| DH8 #1061 | Further demand sources: arrows and other consumables, enchant scrolls, multisell crystals (#776) | DH3 #1056 |

## DH1: workshop wants

DH1 (#1054) ships the shot recipe hunt on its own: the workshops' wanted recipe scrolls reach the
bots that can sell them, and those bots hunt them where the scrolls drop, below their level too.

### The wants on the board

- **Wants.** Every `demandGap` a workshop computes its wants (`publishWants`, `wantPieces`). It
  sends them to the board (`StoreRegistry.setWants`) only when they changed. The wants are:
  - each recipe scroll it hunts (`huntScrolls`: a target not learned whose scroll it neither
    carries nor stores), one unit at `min(recipeWorth, adena past its workshop tier's floor)`;
  - each drop-only shortfall material (`huntShortfall`, no merchant sells it), one unit at its
    reference price bounded the same way. Materials are hunted from DH6 on, by bots with a
    customer sale route, and sold to the workshop by a customer sale at the want's price.
    On the new brain (#1575) "no merchant sells it" means no *spawned* one: a crafting
    material only the Sales Cat's lists name (31075, no spawn: Crafted Leather and most base
    materials) is wanted too when a monster drops or spoils it (`view.Finds`). One no monster
    gives (Synthetic Cokes, Silver Mold) is not: only a craft makes it. The workshop's spot value
    and a recipe project's hunt read the same rule (#1640). A find of a found-only
    material claims the want but starts no sale trip and ends no demand party (it is not in the
    status' `Found`), a drive part's included: monsters give it too often, so it is sold on the
    next trip that is due anyway. The present brain still counts the Sales Cat's lists and has
    neither rule (#1640).
    On the new brain (#1595) the want of a material is in units, not one: what one craft of a
    learned target lacks of the stock, carried and in the private warehouse (`craftLacks`: the
    most over the targets, not their sum), as many as the adena past the floor pays at the price.
    It is one unit while the warehouse was not looked at, and for a material only a plan stopped
    at its work bound lacks. A part of the recipe drive keeps the units of three pieces
    ([recipe drive](recipe-drive.md)). The units are what a seller posts and the workshop claims
    ("The count of a sale"), and what the demand ledger counts as outstanding, so a demand party's
    orders follow them too. For the hunters' room a material want is one unit, as before
    (`huntTotals`, `RoomLess`): two hunters a workshop's want.

  No adena past the floor means no wants. The bound is the hand-over claim's own test
  (`salePays`), so a workshop can pay every want it posts. The board drops the wants when the bot
  stops (`StoreRegistry.leave`).
- **Units on the demand.** A customer's demand piece carries its units: 1 for a gear piece, one
  craft's batch for shots (the recipe's product count, 156 for the D soulshot).
- **Claims.** A want claim names a bot and an item, and whether the bot found one.
  - A want of `units` takes at most `2 x units` hunting claims, less two for each find
    (`wantTotal.room`).
  - A find takes a claim even with no room left (`claimWant` with `found`).
  - A claim expires `3 x demandGap` after its last renewal; the hunter renews it every `demandGap`.
  - A renewal moves no board version: a view leaves the expiry out.
  - A hunting claim on an item no workshop wants any more is refused at its renewal and ends, so a
    lower spot's hunter re-picks within `demandGap`. A found claim keeps renewing until its sale ends.
  - All of it lives under `StoreRegistry.mu`. No packet is sent.

### Who hunts, and where

- **Who.** A bot with a scroll sale route (`scrollSaleOn`: the option on, no workshop, no clan
  member whose crafters keep its scrolls) hunts each scroll want it would sell (`saleScroll`)
  that it does not carry, did not find, is not cooling down from and has room for
  (`demandWants`).
- **Worth.** `huntWants` adds the want at its highest posted price times `demand_weight`. The
  spot value counts the item once, at the higher of that worth and its sell price. A SPOIL source
  counts for a bot that spoils (`spoilsKills`), and the drop share is the bot's level's
  (`dropShare`). With `demand_weight` 0 the bot hunts nothing for the board.
- **Band spots.** A want with room counts in the spot ranking of every bot that may hunt it.
- **Lower spots** (solo bots only). `claimSpot` also ranks the spots under the bot's level window
  (`lowerFits`, every check kept: `spotOpen`, so Seven Signs stays members' only; the pack bounds;
  the death breaker) that hold a source of such a want (`demandCands`). The new brain also asks the
  pack read with the neighbors added as attackers (`DemandFits`, #1659,
  docs/unfamiliar-spot-deaths.md, "The golem mines"). They are ranked with the
  spots of its level, by adena an hour plus the hunt items' worth an hour (`huntValuesBy`); exp is
  not converted.
  - The fallbacks (`claimLower`, the trip, the overflow, farming beside) still see only the spots
    of its level.
  - A bot in a bot party takes no lower demand spot: DH5 owns the party's demand spot.
- **The claim.** The bot that claims a spot holding a want's source takes a board claim on the
  want in the same step (`claimWantsAt`), and logs `hunt: demand spot` (spot, item, price, lower).
  - A lower spot is claimed only with its want claim: with none left to take, it is given back at
    once.
  - Leaving the spot gives the hunting claims back (`leaveSpot`, `releaseWants`).
- **The hold.** A lower spot's want claim holds the bot there (`demandHolds`).
  - The `spotRetry` re-pick (`repicks`: a fallback, `outleveled`, `misfit`) passes over it.
  - `overRisk` and `overCap` still move the bot, which gives the claim back.
  - After `demand_hold` the claim ends, the bot re-picks, and the want is worth nothing to it for
    `demand_cooldown`. These two bound the exp a demand hunt costs (D59).

### The find and the sale

- **The find.** The held count of a wanted scroll rising is a find: loot, sweep, trade or a GM
  grant (`wantChecks`, every `demandCheck`).
  - The bot marks its claim found, or takes one if it had none. The find counts against the
    units, so other bots stop valuing a want that is filled.
  - The finder stops hunting the want, since it carries the scroll.
- **The trip.** The finder takes a supply trip of its own cause, `causeSale` (`demandFound`), to
  the sale town (`saleTown`). It keeps the supply trip's pacing: `supplyTripGap`, the gatekeeper
  trip's `Travel.Gap` and `MaxPrice`.
- **The sale.** `postScrollSale` prices a wanted scroll at the highest want among the town's
  workshops that may buy it (`saleOwners`), and names only those whose want is that high
  (`scrollSale`). Any other scroll keeps the reference-price sale. `saleTown` judges the fare
  against the same price.
- **The end.** The found claim ends when the sale settles or fails (`dropHandover`), when the bot
  no longer carries the scroll, or when the bot claims its next spot after the trip.

### Settings

`demand_weight` (default 1, 0 to 100), `demand_hold` (default 60 minutes) and `demand_cooldown`
(default 60 minutes) are shared owned settings on the spot registry (`SpotRegistry.SetDemand`, as
`SetKillFalloff`). They come from the flags `-demand-weight`, `-demand-hold` and
`-demand-cooldown` ([cli](cli.md)), and the `bots ui` panel settings of the same names, the
durations in whole minutes ([panel](parties/panel.md)). The bots read them at their next spot
pick and demand check.

### The C-grade recipe scrolls (#901)

The owner decided on 2026-12-17 to run this hunt on the C-grade recipe scrolls the workshops target
(Flamberge 2297 to Heavy Doom Hammer 2304, the Create Item 4 recipes) and to measure it in the next
home run, with no new source. What run 091417a showed (log and `market-final.json`):

- **Posted and served.** Every one of the eight stood on the board as 30 workshops' want at 200,000
  (`RecipeValueMax`; a Flamberge is worth 2.29 million), and the log held 1,659 `hunt: demand spot`
  claims for them from hundreds of accounts, 1,107 of them on lower spots.
- **No find, no party.** 0 finds of the eight (the run's about 65 finds of other recipe scrolls came
  from 175,000 claims, their sources dropping far more often). A C scroll takes 1,000 to 5,000
  kills ([the table](crafter-market.md#c-grade-scrolls-901)), and a want of 200,000 at 0.03 % is
  about 60 adena a kill, which moves a spot choice only where no spot in reach pays more. The
  claims are mostly a lower spot held by a bot far above the monsters (a level 54 bot at monsters
  of level 41 to 43 keeps 10 % of their drops, `dropShare`) and end in minutes, in the run's
  deaths among them (account hz451, level 54: four deaths at its lower spots in 66 minutes). No demand party
  formed for a monster of theirs: their orders, one a monster with every item the workshops want of
  it, rank 13 to 300 of about 780 at level 42 (worth 110 to 2,450 a kill), past the top
  `orderKillsTop` a bot reports its kill time against.

None of that is a defect of the chain, so nothing in the worth, the margin or `orderKillsTop` is
changed (the owner's choice among them is #1367): they are persona and organizer settings that act on every want. What a hunt needs is more
kills at the sources by bots that keep their drops, which `RecipeValueMax` and the party margin
move and the tally below measures.

The tally: the registry keeps, for each recipe scroll of a C-grade product (`newScrollTally`), the
hunts started (a spot claim for it, `claimWantsAt`), the demand party leaders that reached their
hunt's spot and claimed it for the receiver (`partyClaims`; the organizer's `party demand formed`
line counts the parties formed) and the copies found (a hunter's found claim, `wantChecks`; a
workshop's own scroll looted, `workshopFinds`: inventory plus the private warehouse once it is known, the tick it becomes known a new baseline). The tally
is served as `scroll_hunts` of `GET /api/market` and of the `market` metrics. Each hunt or find logs
`hunt: scroll` (`item`, `name`, `worth`, `party`, `found`, and the tally); a started hunt at most
once in `scrollLogGap` (10 minutes) for the whole swarm and a party claim or a find every time. A
home run reads the finds as the sum of `found` over `scroll_hunts`.

### Tests

- `TestScrollHuntClaim`, `TestScrollHuntFind`, `TestScrollHuntLogPaced`, `TestScrollPartyHunt`,
  `TestWorkshopScrollFind`, `TestWorkshopScrollWithdrawn`, `TestWorkshopScrollStoredKnownLate`: the tally and the `hunt: scroll` line of the C scroll's claim, find,
  party and a workshop's own find; a D scroll is not tallied.
- `TestWorkshopBoardWantsC`: a level 40 workshop with a C target and no scroll posts the want at
  200,000, or at the adena past its floor (a regression spec).
- `TestPlanDemandScroll` (`botparty`): the party for the axe scroll's order forms for members
  earning little and not for members earning more.
- `TestDemandHuntRanks`: a level 27 Scavenger ranks the Turek War Hound spot over its adena-best
  spot for a want of 1804. Weight 0, full claims, another bot's find, the scroll carried, a clan
  member or no sale route rank it by adena alone.
- `TestDemandLowerSpot`: a level 34 Scavenger with a band spot takes the lower Turek spot. It
  keeps it past `spotRetry` though outlevelled, and leaves it after `demand_hold`, the want then
  cooling down. With the death breaker barring the spot, as a party leader, or at weight 0, it
  takes the band spot. A want withdrawn ends the claim and the hold within `demandGap`; a want
  claim lost between the board read and the claim gives the lower spot back at once.
- `TestDemandFind`: a find marks the claim found, fills the one unit for others and sends the
  finder on the sale trip. The sale's end gives the claim back.
- `TestDemandTrippedFind`: a found claim a sale trip took ends at the next spot claim.
- `TestWantClaims`: the `2 x units` cap, the find past it, the expiry and renewal, a renewal after
  the want is gone, and `leave`.
- `TestWorkshopBoardWants`: a workshop's wants carry units and a price `salePays` allows, and
  leave with the bot.
- `TestDemandSale`: the sale names only the workshops whose want covers its price.
- `TestDemandFlags`, `TestUIDemandSetting`, `TestPanelSettings`: the flags, the panel settings
  and the live apply.
- Live (the owner's home run, #1060): the INFO line `hunt: demand spot` with the bot, spot, item
  and price.

## DH2: the panel and metrics

DH2 (#1055) shows the board, read only, from one snapshot of the store registry and never from a
bot's brain. No packet is sent and no flag is added.

- **Wiring.** `cmd/bots` passes the `StoreRegistry`, nil without stores, to the panel
  (`botpanel.Config.Stores`) and to the metrics registry (`reportMarket`).
- **`GET /api/market`.** One `StoreRegistry.MarketReport` at the panel's time. Without a registry
  it answers `{"enabled": false}`. Otherwise `enabled` is true and it holds the board `version`
  and these lists, each sorted by item id (`id` and `name`) unless noted:
  - `demand`: per demanded item, the `customers` whose goal holds it, the `units` they want and
    the highest `most`; `customers` on top counts the customers with any demand;
  - `wants`: per wanted item, the `units` of all workshops, the highest `price` a unit, the
    `workshops` and the bots `hunting` it or with one `found` (object ids). `want_pieces` counts
    the wants by workshop and item, `claims` the claims;
  - `listings`: per item, the units the sell stores offer (`sell_units`) at the lowest
    `sell_price`, the units the buy stores still buy (`buy_units`) at the highest `buy_price`,
    and the workshops that make it (`crafts`) at the lowest `craft_fee`; each left out when no
    store lists the item so. `stores` counts the open stores;
  - `handovers`: the hand-overs not done, by id: `customer`, `crafter` once claimed, `recipe` and
    `price` (a sale's), `items` (a crafting hand-over's rows), `town` and `state` (`posted`,
    `claimed`, `ready`).

  Like every board read it drops the hand-overs and claims expired by then.
- **Dashboard.** `GET /api/dashboard` and the event stream carry a `market` summary with a
  registry: `demand_items`, `customers`, `want_items`, `want_claims`, `stores`, `handovers`.
- **Inspect, for a workshop.** Each target gains `recipe_worth`: its value up to
  `RecipeValueMax` (`recipeWorth`), left out at 0. The workshop gains `hunt_wants` (`huntWants`:
  each item with its worth a unit in adena times its weight, rounded, by id), `hunt_targets` (the
  published hunt targets, `Status.HuntTargets`, named) and `hunt_spoils`. The brain computes them
  on its own goroutine as it answers the inspect.
- **Metrics.** `/debug/vars` serves `market`, read from one board snapshot at each request:
  `demand_items`, `demand_customers`, `workshop_wants` (by workshop and item) and `want_claims`.
  Without a registry the four are 0. `botmetrics.Handler` serves it from its private map
  (`Registry.SetMarketBoard`), as it does `bots`.

### Tests

- `TestMarketReport`: a fixed board's report, the empty board's, and the expiry on a later read.
- `TestMarketRoute`, `TestDashboardMarket`, `TestInspectHuntView`: the route's JSON from a fixed
  board, an empty registry and none; the dashboard summary with and without a registry; the new
  inspect fields.
- `TestWorkshopInspectionHunt`: the recipe worth, capped and not, and the hunt wants and targets.
- `TestHandlerMarketGauges`, `TestMarketGauges`: the `market` entry with and without a source.

### What the found-only rule does to spot picks (#1640)

A datapack's 426 items only an unspawned merchant's list names; 313 of them are found only.
`TestReplayFindsHunt` (`BOT_DATAPACK_XML`, `BOT_THIN_RUN`) picks a spot twice for each solo bot with a
recipe project at a run's end and each workshop with a "workshop waits" line: wanting only what no list
names (before #1647), and what `view.Finds` hunts. Both runs below already ran with the rule.

| recipe projects | night 7 (`db26cd5`) | night 8 (`92e72e4`) |
|---|---|---|
| solo bots, with more wants, picks moved | 313, 293, 70 | 256, 239, 27 |
| deaths an hour by the model's die/kill, old to new spot | 0.22 to 0.25 (-0.02..+0.08) | 0.17 to 0.17 (-0.08..+0.07) |
| deaths an hour of the run's solo stays within 2 levels, both spots | 9 moves: 0.35 to 0.17 | 5 moves: 0.36 to 0.28 |
| their exp an hour, new less old | +633k (+86k..+1496k) | +261k (-640k..+992k) |
| their adena an hour, new less old | +213k (-52k..+512k) | +273k (-171k..+716k) |
| every stay within 8 levels, parties too: deaths an hour, new less old | 21 moves: +0.09 (-0.13..+0.31) | 10 moves: +0.04 (-0.23..+0.31) |

Workshops: 3 of 30 picks move on night 7 (model 1.08 to 0.97) and 2 of 29 on night 8 (1.14 to 0.47),
with no stay to measure them by. The moved picks are not clearly deadlier on either night, so the hunt
keeps the rule.

The moves of 2 picks or more, with the deaths an hour of all the run's stays at the old and the new
spot and their hours ("no stay": nobody stayed there):

| night | picks | move | old spot | new spot |
|---|---|---|---|---|
| 7 | 5 | `aden10_2420_43m1` -> `aden27_2518_44m1` | 0.00 (3 h) | 0.79 (29 h) |
| 7 | 4 | `dion03_2121_24` -> `dion03_2121_20` | 0.00 (2 h) | 0.00 (<0.5 h) |
| 7 | 4 | `dion18_2021_p08` -> `dion18_2021_11m1` | no stay | no stay |
| 7 | 4 | `oren21_2220_p23m1` -> `oren21_2220_30m1` | 0.00 (<0.5 h) | 0.00 (4 h) |
| 7 | 2 | `aden27_2518_44m1` -> `aden27_2418_31m1` | 0.79 (29 h) | 0.21 (42 h) |
| 7 | 2 | `dion03_2121_28s` -> `dion18_2021_p08` | 0.00 (1 h) | no stay |
| 7 | 2 | `dion18_2021_23m2` -> `dion18_2021_11m1` | no stay | no stay |
| 7 | 2 | `innadril08_05` -> `innadril08_22` | no stay | 128.36 (<0.5 h) |
| 7 | 2 | `innadril13_07` -> `innadril08_12` | 0.21 (9 h) | no stay |
| 7 | 2 | `schuttgart11_2313_30m1` -> `schuttgart11_2313_15m1` | 0.35 (11 h) | 0.00 (9 h) |
| 7 | 2 | `giran03_2221_25m1` -> `giran03_2221_27m1` (workshops) | 1.70 (1 h) | 0.00 (<0.5 h) |
| 8 | 3 | `aden10_2420_43m1` -> `aden10_2420_09m1` | 0.00 (4 h) | 2.00 (<0.5 h) |
| 8 | 2 | `aden25_2418_16m1` -> `aden27_2518_44m1` | 0.20 (10 h) | 0.24 (25 h) |
| 8 | 2 | `dion18_2021_p08` -> `dion18_2021_11m1` | no stay | no stay |
| 8 | 2 | `gludio05_1923_63m1` -> `gludio04_1923_p28m1` | no stay | 0.00 (<0.5 h) |

The commonest move of night 7 goes from a spot with no death in 3 h of stays to one with 0.79 an hour
over 29 h (on night 8 the same move, 1 pick: 0.00 over 4 h, 0.24 over 25 h). So it goes to more
measured deaths, on too few hours at the old spot to call it. A figure from under half an hour of
stays, as the 128.36 and the 2.00, is not a rate to read.

Limits: a project is taken to hold nothing (its recipe's whole chain is lacked), a workshop's scroll
hunts are left out, the walk is a straight line, each bot picks alone with no other bot holding a
spot (an empty registry, so no cap moves a pick) and as a reference fighter of its class and level,
not with its own gear, and bots in a party at the run's end (645 and 708 of those with a project)
are left out, as a crew's pick is not replayed.

## DH3: the demand ledger

DH3 (#1056) sums the board's demand into one ledger, follows each item to its source and takes
the supply off. It sends no packet and adds no flag; with no registry (no `-store`) there is no
ledger and every reader takes that as empty.

- **Ownership.** `NewStoreRegistry` takes the travel map and indexes it once, read-only after
  (`ledgerIndex`: the recipe making each product, the monsters dropping or spoiling each item, the
  cheapest set and weapon of each grade and kind). The `cmd/bots` wiring starts one goroutine per
  registry (`startLedger`, `StoreRegistry.RunLedger`) and its cleanup stops and joins it first.
  It builds the ledger at once, then every `demandGap` (1 min) on the injected clock, whatever the
  board's version does. A build copies the board under the registry's mutex (`ledgerInput`) and
  works outside it, then publishes the result through an `atomic.Pointer[Ledger]`. A `Ledger` is
  never changed once built: readers (`StoreRegistry.Ledger`, nil before the first build) share it.
- **Input.** On the board, with units:
  - the customers' demand pieces (DH1) and the workshops' wants (DH1);
  - the open recipe project's drop-only ingredients (`projectPieces`): the lacking units not come
    since the plan, at the reference price bounded by the adena past the project tier's floor;
  - the customers' next-grade pieces (`gradePieces`, below);
  - the listings' sell rows, and found want claims (one unit each, held on the way to a sale);
  - the online workshops' books (roster entries) and craft stock (`publishStock`: carried craft
    stock and private warehouse craft items, every `demandGap` when it changed, while rostered).

  Next-grade pieces, project ingredients and stock are in fields of their own, read only by the
  ledger: no brain's view copies them, so a change of them moves no board version.
- **Next-grade pieces.** A customer (not a workshop) publishes, at the grade above its Expertise
  within `GearPolicy.MaxGrade`, the pieces of one armor set and one weapon, by its own selector
  (not `gearPlan`): the cheapest set, by the sum of its pieces' reference prices, whose chest is
  its class's armor kind (its shield only for a class that wears one), and the cheapest weapon of
  its class's first weapon type, else the type it wields. A piece goes only when it has a
  reference price and a spawned merchant does not sell it but a drop, a spoil or a recipe makes
  it. Each carries `most`, its reference price, and `pays`, `most` bounded by the adena past its
  gear tier's floor (DH6's customer sale sells by it, see [DH6](#dh6-routing-and-fulfillment)). `workshopGear`, the crystallize and buy-gear skips,
  `askedShot` and the manufacture rows read only the demand pieces, so a no-grade customer's
  next-grade D pieces never stop a workshop crystallizing D gear.

  With `Persona.DemandWornGrade` (`-demand-worn-grade-share`, #1500; the new brain only, off by
  default and unread by the present brain) the customer asks for the best it can wear instead,
  slot by slot. The top grade is its Expertise's within `GearPolicy.MaxGrade`, so a level 63 bot
  of Expertise A starts at A, not at the S set and weapon it is 13 levels short of; in the grade
  jump's window (`Gear.NextGrade`: `GearPolicy.SaveBefore` levels below the level that grade's
  Expertise comes at, S at 74 and 75) the top is the next grade. From the top down to D, each
  slot takes the first piece the selector offers (the same selector, so only a piece with a
  source) that is above what the bot wears there: a slot asked at a higher grade is not asked
  again, a full armor asked or worn covers the legs, and a bot wearing the set and weapon of its
  grade, or with nothing hunted above what it wears, asks for nothing.

  Why per slot and not one grade (the ledger's numbers, run `54a3822`, `demand-final.json`, and
  `GradeGoal` with the ledger's source index over the datapack for every class of
  `defaultGearClasses`): the grades are not alike. A has sourced weapons (the A weapons the
  selector picks are 7894, 235, 288, 269, 98, 7899 and 80, their scrolls hunted from three to
  six monsters) and no sourced set armor: every piece of every A set (Dark Crystal, Tallum,
  Nightmare, Majestic) has source `none`, and so has the dual wielders' A weapon (5233) and class
  55's (170). B and C have sourced armor, each piece crafted from a recipe scroll with a drop or
  spoil source (the B robe and leather are Avadon, scrolls 4951 and 4948, with the circlet's
  4952). S has no sourced set armor and no source for the recipe scrolls of the four crafted S
  weapons (6899, 6881, 6891, 6895; 518 customers in the run), the head of the panel's list; the
  dual swords 6580 are dropped by six monsters, so a dual wielder in the window asks for them.
  One grade would leave 798 of the 856 bots of levels 61 to 75, who wear a D chest, asking for no
  armor at all: they ask the A weapon and the B armor instead, and the grades they have outgrown
  are asked only where no better piece has a source.
- **The ledger.** Per item: its source, the bots wanting it (`Customers`), `Units`, `Supply`,
  `Outstanding` and `Worth` a unit (the highest price posted, else the reference price), its
  recipe when crafted and its monsters. The posted demand is supplied first by the workshops'
  stock, then by the listings and found claims; what is left is followed by source, the first
  that holds:
  - **bought** (a spawned merchant sells it) and **crystallized** (Crystal D, #981): stop;
  - **crafted** (the lowest-level recipe making it): its recipe scroll while no online workshop
    learned the recipe, one unit worth the outstanding product units times the product's worth;
    and its chain's materials the workshops' stock lacks (`craftplan.Shortfall` of the crafts the
    outstanding units take, with the workshops' books, highest Create Item level and the stock
    left), each supplied by the listings left and followed again;
  - **dropped** or **spoiled**: stop, with the monsters that give it.

  An item already on the chain (a cycle) adds nothing. Items rank by outstanding worth. Worth is
  for ranking and display: what a bot hunts an item at is the price a buyer posted (D59, DH4).
- **`GET /api/demand`.** `{"enabled": false}` without a registry. Otherwise `enabled`, `built`
  (left out before the first build), `items` (all of them) and `top`: the first 50 by outstanding
  worth, each with `id`, `name`, `source`, `customers`, `units`, `supply`, `outstanding`, `worth`,
  `recipe` (a crafted one's) and `monsters`. With `?item=<id>`, repeated up to 50 times, `top` is
  those items of the ledger instead, in the order asked, however low they rank: a recipe scroll of
  a cheap product (a shot's) ranks far below the first 50. An id the ledger lacks is left out.

### Tests

- `TestLedgerBuild`: Soulshot D asked by three customers with no learned workshop wants scroll
  1804, Crystal D crystallized and Soul Ore bought; a listing of 100 shots takes 100 off; stock
  and a found claim supply, a learned recipe wants no scroll; a learned recipe follows only its
  lacking materials; a drop-only set piece maps to its monsters; a cycle stops; wants and
  projects add up.
- `TestLedgerRun`, `TestStartLedger`: the goroutine builds at once and then once a `demandGap`,
  not on a board change, and stops with its context; the wiring's stop joins it.
- `TestLedgerBoard`, `TestLedgerPublishStock`, `TestLedgerProjectPieces`: the ledger-only fields
  move no version, reach the ledger's input and go with the bot; the stock and project pieces.
- `TestGradePiecesWornGrade`, `TestSpecDemandGradeAsksTheWearableGrade`: with the switch on, the
  grade it can wear, the window at 74 and 75 and not at 73, the pieces not worn slot by slot (a
  full armor covers the legs), nothing of a grade worn or below it, the persona's top grade, the
  datapack's shape (the A weapon sourced, the A armor not: the A weapon and the B armor) and the
  fall to the grade below where a slot has no source above; with it off the grade above the
  Expertise's, on both brains.
- `TestLedgerNextGrade`: a level 38 fighter's next-grade pieces are the C set's and a C sword,
  reach the ledger, and leave `workshopGear`, the crystallize skip and `askedShot` unchanged; a
  no-grade customer's D pieces do not stop crystallizing D gear.
- `TestDemandRoute`: the route with a ledger, an empty registry and none.

## DH4: hunt orders, restraint and the party drop share

DH4 (#1057) prices the ledger for the hunters. It sends no packet and adds no flag or goroutine:
the orders and hunt worth are read from the immutable `Ledger` the ledger goroutine publishes.

- **Hunt worth** (`LedgerItem.Hunt`, D59). The highest price a buyer posted for a unit, kept apart
  from `Worth` (which still ranks and shows the demand): a customer's demand piece's `most` (its
  market cap), a workshop's want price (`min(recipeWorth, salePays)`, DH1), a project's price
  (bounded by its adena, DH3) and a next-grade piece's `pays` (not its `most`). An item only a
  craft chain or a missing recipe adds (its recipe scroll, its lacking materials) has none, nor a
  bought or crystallized one. The ledger never applies a persona's `RecipeValueMax`.
- **Hunt orders** (`Ledger.Orders(spots, level, spoils, open)`, `ledger_orders.go`). One order per
  monster template that drops or spoils an item of hunt worth with units outstanding:
  - `Drop` and `Spoiled`, a kill's worth without and with its SPOIL categories: per item, its
    count a kill times `dropShare(level, monster)` capped by the units outstanding, times its hunt
    worth, so an order's worth falls as its units fill and leaves with none outstanding;
  - its spots, each with the template's share of the spot's spawns and the spot's `Event`.

  Orders rank by `Worth(spoils)`: spoil worth counts only for a spoiler. The ledger is shared, so
  it decides no access: `open` admits the spots, a brain by `spotOpen` (a Seven Signs spot only
  for a member, `signsFarms`), an organizer by the candidate's `SignsEvents` (DH5). An order no
  admitted spot holds is left out.
- **Ledger hunting.** `huntWants` values the wants DH1's gate passes (`demandWants`: the sale
  route, claims and room, finds, the cooldown) at their ledger hunt worth while units are
  outstanding, times `demand_weight`, in place of the board's want price. Before the ledger's
  first build a bot hunts no want; a new price reaches the hunters with the next build
  (`demandGap`). Customer pieces and material wants join the gate in DH6 (`huntTotals`,
  `demandRoute`).
- **Restraint** (`restraint.go`, `party_restraint`). A healer or buffer member of a bot party, or
  a member its order marks a non-hitter (`Order.NonHitter`), casts and hits nothing at a monster
  whose level + 5 is below its own: the server pays drops and spoil by the highest attacker's
  level (`HighestAttackerLevel`), and records no attacker for a heal or a buff.
- **Party drop share** (`shareLevel`). While a bot leads its bot party, its spot values
  (`spotWorth`, `huntValueBy`, `earnRate`) take `dropShare` at the highest level among itself
  (unless its order marks it a non-hitter) and its members not under restraint; a solo bot's
  values are unchanged. The leader tells a restrained member by its class (`mateRestrained`: a
  Healer row or a class that buffs members, its kit no spoiler) under its own `party_restraint`,
  and a member its demand party's hunt marks a non-hitter (`PartyHunt.NonHitters`, DH5) whatever
  its class. A player member is a hitter.

### Drop rates (measured, not applied, #1556)

The orders count drops at rate 1. `TestReplayOrderRates`
(`internal/botclient/ledger_rates_replay_test.go`) replays them over a run's directory at rate 1
and at the home runs' rates; it skips without `BOT_DATAPACK_XML` and `BOT_ORDERS_RUN`. Its tables
and the recommendation are on #1556: rating them needs the rates in the orders' memo key and in the
organizer's cache, the members' `EarnHour` in the same unit, and a cap on an order's worth an hour
by its outstanding units. EarnHour counts a kill's worth twice ("What EarnHour holds").

### Tests

- `TestLedgerHuntWorth`: hunt worth from each posted price, `pays` over `most`, none for a chain's
  scroll and material or a bought item.
- `TestLedgerOrders`: worth falls as listed units fill; spoil only for a spoiler; a level 37
  attacker on level 24 monsters gets a tenth; the spots' shares and events; `open` admits.
- `TestOrdersSevenSigns`: with the 1804 want, a Necropolis spoiler tops the ledger's orders on its
  marked spot; a non-member admitting by `spotOpen` gets no marked spot, its top order the Turek
  War Hound spot.
- `TestDemandHuntLedger`: `huntWants` reads the want's ledger hunt worth: none before the first
  build, a new price from the next build, none once stock supplies it.
- `TestPartyDropShare`: hitters 27 and 37 on a level 24 monster give 0.1, hitter 27 and a
  restrained healer or buffer 37 give 1, and the spot's worth a kill follows.
- `TestRestraint*` (`restraint_test.go`, `restraint_farm_test.go`): the restraint rules.
- `TestPartyDropShare` (DH5 rows): a level 37 fighter its hunt marks a non-hitter leaves a level
  27 leader's share at 1; with restraint off it counts.

## DH5: demand parties

DH5 (#1058) has both organizers (`bots ui`'s `Supervisor.partyPass`, `bots swarm`'s
`Organizer.pass`) form a bot party for a hunt order. It sends no packet of its own: the orders it
hands are the party orders of `docs/parties/orders.md`, and the leader's claim is the spot rule's.

- **Wiring.** `cmd/bots` hands the organizer a `botregistry.DemandSource`: the store registry and
  the spot registry. Either nil (`bots swarm` with no stores and no workshops), or no ledger built
  yet, reads no order: no demand party forms, and `botparty.PlanDemand` plans as `Plan`. The
  organizer reads the ledger's orders (`Ledger.Orders` at level 1, a whole drop share, spoil
  included, every spot admitted) again only when the ledger pointer changes (every `demandGap`),
  each with its hunt items with units outstanding and their sum.
- **Candidate fields** (`botclient.Status`, `demandStatus`): `Spoils` (`spoilsKills`), `Attacks`
  (false for a class restraint covers: `mateRestrained` on its own class), `SignsEvents`
  (`signsFarms` per event), and every `demandGap` `EarnHour` (`earnRate` plus `huntValueBy` of the
  spot it farms; exp not converted), `OrderKills` (`killTime` against the template alone, on the
  first spot of each of its own top 5 orders, with the spots of the order it can walk to,
  `walkSpots`: within its spot reach and reachable on the ground, so none behind a teleport) and
  `Sells` (the wants `demandWants` passes: its sale route); `Found` are the items its want claims
  found. What the sum of `EarnHour` holds is below ("What EarnHour holds").
- **Forming** (`botparty/demand.go`). One a pass, while fewer than `demand_parties` stand, for
  the first order (highest worth first) no live party hunts and not cooling down:
  - a Damage leader that hits (`Attacks`, level at most the template's + 5, a kill time against
    it), the nearest healer, then a spoiler (when the spoil is worth more than the drop and the
    leader does not spoil), then the nearest hitters and workshops whose `HuntTargets` hold an
    item, to `Size`. Members are taken as `group` takes them: in the leader's town within
    `MaxTravel`, within `Band`, banned with none, counted by the `XPCutoff` (D26, D27). A bot that
    attacks is seated only within the template's level + 5; a healer or buffer restraint covers
    and a receiving workshop anywhere in the band. A bot whose want claim found an item of the
    order is not seated (it takes its sale trip).
  - The spot: of the order's spots within `HuntReach` (40000, the default persona's spot reach
    `max(MaxTravel, Wander)`, in straight line on the ground from the spot's center) of the leader
    that the leader can walk to (its `OrderKills` report) and whose event every member farms (a
    spot of no event admits all), the highest share. The leader plans no trip to its hunt spot
    (#1072). The receiver: a workshop receiving an item, else the first hitter
    that sells one (the leader first), else any member that does; none, no party.
  - It forms when the order's worth an hour (the hitters' `3600 / OrderKills` summed, times the
    spot's share, times a kill's worth, spoiled with a spoiling hitter) beats the members'
    `EarnHour` sum by `demand_margin` percent. The party is formed finders keepers (`Keepers`),
    and grouping never fills it.
  - The members above the template's level + 5 are its non-hitters: each one's join (or lead)
    carries `NonHitter`, and the lead carries the hunt (`Order.Hunt`: template, level, spot,
    items, non-hitters, receiver), so the leader's drop share leaves them out.
- **Rules kept.** Every break of `tend` applies as to any party (`WhySpread`, `WhyCutoff`, ...).
  The only exemption is the spot, on the leader's side.
- **The leader** (`claimHuntSpot`). With a hunt on its lead it claims the hunt's spot first, in
  reach (`candsWhere`), by `spotOpen`, `packFits` (its crew) and `deathBars`; the level window
  (`lowerFits`) and the taught packs (`pack.covers`) are not asked, so the spot may be below the
  band. On the new brain the walk there is asked as any claim's is (`TakeHunt`,
  docs/unfamiliar-spot-deaths.md, "The route risk of the walk to a spot"): refused, the leader
  takes a spot of its band or keeps its own. Its want claims go with it (`claimWantsAt`): the party's claim is the leader's. While it
  holds the hunt's spot, the `spotRetry` re-pick passes over `outleveled` and `misfit`
  (`huntHolds`); `overRisk` still moves it. It claims the whole party past the spot's cap but
  within its limit (`claimOverN`, with `SpotPolicy.Overflow`): many spots' caps are smaller than a
  demand party. It leaves for the claims only past the limit (`overClaimed`); a solo bot there sees
  the spot past its cap and looks for one with room, keeping it while it finds none. Off it, the leader looks for it every
  `spotRetry` (`huntMoves`) and keeps the spot it holds meanwhile. The carry trip and fare rules
  are unchanged. A look that claims nothing logs `party demand: hunt spot refused` with what
  stopped it (`refuseHunt`), once for each hunt and reason.
- **End** (`tendHunt`), logged `party demand: <why>` at INFO:
  - demand parties turned off (`WhyDemandOff`, first: with them off the organizer reads no
    order);
  - its order's units filled (no order on the template, or none outstanding:
    `WhyDemandFilled`);
  - a member's want claim found an item (`WhyDemandFound`): the finder takes its sale trip
    (DH1);
  - past `demand_hold` (`WhyDemandHold`): the order and its members then join no demand party
    for `demand_cooldown`, whatever `Policy.Cooldown` allows;
  - its worth an hour under the margin over its members' earnings at forming (`WhyDemandMargin`):
    its order then joins no demand party for `demand_cooldown`. A member that reports no kill
    time against the order, which may have left its top orders, keeps its last one (`rated`);
  - the leader off the hunt's spot past `NoSpotFor` (`WhyNoSpot`, as a party with no spot): its
    order then joins no demand party for `demand_cooldown`.

  The break's line carries `worth` and `earn`, and after a margin break `detail`: the spot's
  share, the order's worth a kill and each member's kill time.
- **Panel.** `/api/parties` shows a demand party's `order` (template, level, spot, items, units
  outstanding, worth an hour, receiver, non-hitters). `demand_parties` (default 2, 0 to 100) and
  `demand_margin` (percent, default 20, 0 to 1000) are settings and flags (`-demand-parties`,
  `-demand-margin`) that apply now; `demand_hold` and `demand_cooldown` are DH1's.
- **Routing** (DH6): the receiver gets the order's items whether or not it is a workshop, and
  the party's want claims are held for it; see [DH6](#dh6-routing-and-fulfillment).

### Tests

- `TestPlanDemandForms`: with a 1804 order, Scavenger 27, fighter 28 and healer 30 (restrained,
  a non-hitter) are formed, not fighter 37; the joins carry `NonHitter`, the lead the hunt.
- `TestPlanDemandNotFormed`: `demand_parties` 0, the cutoff `level 2` leaving the 27 out of the
  30's party, the margin, no sale route, a member not in the spot's event, no units: no demand
  party, and the plan is `Plan`'s.
- `TestPlanDemandEnds`: units filled, the order gone, a member's find, the margin, the leader off
  the spot past `NoSpotFor`, the hold.
- `TestPlanDemandCooldown`: after the hold neither the order nor its members join a demand party
  inside `demand_cooldown`.
- `TestPlanDemandMarginCools`, `TestPlanDemandKeepsKillTime`: a margin break cools the order
  down; a member that stops reporting a kill time keeps its last one.
- `TestHuntSpotRefused`: each refusal of the hunt's spot logs its reason once.
- `TestPlanDemandWalks`, `TestWalkSpots`, `TestOrderKillsWalkSpots`: the spot is one the leader
  reports it can walk to.
- `TestDemandPartySpot`: the leader claims the hunt's spot below the band and keeps it past
  `spotRetry` although `outleveled` and `misfit` hold.
- `TestPartyPassNoDemandRegistry`, `TestDemandOrdersNone`: no registry, no demand party.

### What EarnHour holds

`EarnHour` is the spot's earn rate (a kill's DROP and CURRENCY worth) plus the spot's whole hunt
value, which starts at `hunt_weight` times the same worth. So with `hunt_weight` 1 a kill counts
twice; a spoiler's SPOIL value counts once, and so does what a wanted item pays above its sale.
Both are at the stock rates, with the spot's death share. The organizer's bar and the drive read it:

- a demand party forms, and stays, when the order's worth an hour is over 1.2 times the members'
  sum (`Party.Earn`, fixed at forming). The order's worth is its hunt items at their whole price,
  with no adena, no other drop and no death share.
- the drive has no margin: it ranks the hitters of one level cut by `EarnHour`, cheapest first, and
  breaks equal rates by the sum.
- the organizer logs the sum as `earn`, and the status carries the figure.

The sum is kept (#1748). `TestReplayEarnOnce` (`internal/botclient/ledger_earn_replay_test.go`)
replays nights 6 and 7 (2026-12-29 and 12-30, all 1,000 bots) with a kill's worth counted once:

- the control, counted twice, forms as many parties as the replay of #1556: a party forms alone for
  1 and 2 orders of night 7 (end of night, night's posted demand) and 3 and 2 of night 6.
- counted once, no order forms a party that does not form today, at a moment or over the night's
  hourly rounds (every round reads the one end-of-night snapshot of the bots). With no bar at all
  no further order forms: reach, the top 5 kill times and the healer bind. Night 7's only change is
  the members of one party, who made more over the night (10.6 million adena an hour against 8.2)
  than those it takes today.
- once counted, a bot's figure is 0.51 (median, end of night) to 0.64 (posted demand) of today's,
  so today's 1.2 asks 1.9 to 2.4 times that.
- the counting can still decide whether a formed party stays. Night 7's ledger party broke on the
  margin (39,809 an hour against a bar of 45,842) and would likely have stayed counted once.
- neither counting is what members give up. The order's worth and `EarnHour` are at the stock
  rates. The adena the members picked up an hour in the run (session meter, no sale of a drop in
  it) is at the server's, whose adena rate is about 1000 (solo stays: 980 times the datapack's a
  kill). The units differ, so that no replayed party's order worth reaches that adena says nothing
  about which pays more.
- at the run's rates, every replayed hunt could take at least what its members made, on both nights
  (the hunt items sold and the monster's adena; p50 6 to 19 times), and on night 6 the hunt items
  alone do for 4 of the 12 and 4 of the 8 parties of the hourly rounds. This is an upper estimate
  (146 s a kill, no model of the fight) and the same under both countings, so it does not decide
  between them.
- the drive's order changes little: 1.6 to 4.7 % of the pairs of attackers within 5 levels swap.

So counting once forms no further party, and both sides of the bar are low, not only `EarnHour`. A
bar that means what members give up needs both sides at the run's rates (#1556).

## DH6: routing and fulfillment

#1059. Nothing new goes on the wire: the trades are the hand-over's and the craftgive trade's.

- **`pays` on every demand piece** (`demandPiece.pays`, `demandPieces`). A customer's piece
  carries `pays`: its `most` bounded by the adena past its gear tier's floor, as a next-grade
  piece's. `most` and its readers (`workshopGear`, `crystalWorth`, `askedShot`, the manufacture
  rows) are unchanged. A customer at its floor keeps its piece on the board at `pays` 0. The
  ledger's hunt worth of a demand piece is its `pays` (`LedgerItem.Hunt`).
- **Who hunts customer pieces and materials.** `huntTotals` adds each demand piece with a
  `pays` to the workshops' wants: its units at its `pays`. A piece at `pays` 0 adds nothing and
  draws no hunter. The claim bound (`claimWant`, `2 x units`) counts them the same way. The
  panel's wants report (`wantTotals`) is unchanged. `demandWants` and `wantChecks` read
  `huntTotals` through `demandRoute`: a scroll the bot sells to a workshop (`saleScroll`), or
  any other item for a bot with a customer sale route (`itemSaleOn`: a board, a travel map, no
  workshop, no clan member under a crafter). A bot never hunts a piece it demands itself.
- **The customer sale** (`customersale.go`). It is a board hand-over of its own kind
  (`marketHandover.item`, `StoreRegistry.postItemSale`). On a supply trip's arrival in a board
  town, a holder posts the sale of one unit of one carried item a buyer posts a price for
  (`postItemSale`), once a visit on the present brain; the new brain posts up to 4 a visit,
  one after the other, each of a count of units ("The count of a sale" below, #1595) ([new brain, market](new-brain/market.md), "A town visit's sales",
  #1667). An item the bot keeps for its own use, a project or a party's
  workshop (`keepsOwn`: `Shop.Keep`, `uses`, `projectKeeps`, `chainKeeps`, `craftAside`) is
  never posted. The new brain also posts no item gear keeps, as the junk sale takes none: a piece
  the gear errand wears next, the weapon it falls back to (the one a shadow weapon replaced) and
  a piece of the set it buys towards, and no template with one such copy (`gearKeeps`, #1677);
  the present brain posts them. The buyers named are the customers with a `pays` for it (the new
  brain leaves out a customer whose piece says it carries its units, `stocked`: the shots of one
  craft's batch, #1677) and
  the workshops of that town that want it, those at the highest price: a customer at its
  `pays`, a workshop at its want's price. The holder posts only above what a merchant pays
  (half the reference price). The post waits `saleRosterTTL` (the new brain's may wait less,
  see that section and "A sale only customers are named in", #1671; a party leader's ends after 5 min
  there, #1722, and a party member's after 2 min away from its leader, #1720). A second post of an item after its sale is a new board entry, not the done
  one (#1669).
  - A workshop claims in its town spell (`takesHandover`: `buysItem`, the new brain's
    `BuysUnits`), and `saleCalls` calls it home.
  - A customer claims in the post's town (`ruleItemBuy`, at the head of rule `handover`). It
    claims while its own published demand holds the item at that price and the adena past its
    gear floor pays it (`salePays`), and the item fits its load. It then stands ready for
    `handoverWait`. It does not claim a piece it already carries (a piece bought within
    `demandGap` of its demand's refresh). A post that names a customer at its spot calls it to
    that town: the supply trip's `causeBuy` (`buyTown`; the new brain's passes over a post
    with less than 2 min left).
  - A found item takes the supply trip to a town with a buyer (`saleTown`, as for a sale
    scroll): the own town when a buyer there offers more than a merchant pays (a customer is a
    buyer in any town), else the board town with the cheapest fare, paid from the adena past
    the gear floor, whose workshop offers more than both the fare and the merchant.
  - The trade runs the scroll sale's roles (`handoverStep`). The holder walks to the claimer
    and sends the one trade request. The claimer adds the price in adena first and confirms
    once the item is in. The holder confirms last. Pacing is the hand-over's: one request per
    claim, one add and one confirm a side, the board's TTLs.
  - Logged at INFO: `demand: item sold` (holder: item, customer, price) and
    `demand: item bought` (buyer). The new brain adds `count`, the units, to these and to
    `demand: item sale posted` and `recipe hand-over claimed`; `price` is a unit's.
  - **The count of a sale** (new brain, #1595; the present brain hands one unit a trade). A
    trade hands a count of one stack, not one unit, for the price of them all.
    - Only a stack that is no equipment and no recipe scroll (`countable`). A dear piece of
      gear, a scroll and any item that does not stack are one unit, as before.
    - The holder posts the units it carries unequipped, up to the largest open want among the
      buyers it names (one of them claims, so the wants are not summed). A workshop's want is
      open past the units on the way to it (`onWay`): those of the other holders' live sales
      it claimed, and of those still posted that name it. A want they fill is not posted to. A
      customer's demand piece is open for its units.
    - The claimer fixes the count at its claim (`BuysUnits`, `ClaimHandoverUnits`): at most the
      post's, what it still lacks (the want's units less those it bought, the piece's less
      those it carries), what its adena past the floor pays at the unit price, and what its
      load takes under the half-speed band. The holder cannot see the last two, so it does
      not bound its post by them. A claim of the present brain's takes one (`ClaimHandover`).
    - The claimer adds the price of the count in one adena row and confirms once one row of
      exactly the count is in; any other count, or a second row, cancels. The holder waits for
      that price, adds the count in one add and cancels when its stack holds fewer (the server
      drops an add of more than the stack with no answer).
- **Demand parties** (`partyloot.go`, `groundclaims.go`). At the hunt spot of a finders keepers
  demand party, its leader holds an order lease on the hunt's items for the receiver its hunt
  names (`GroundClaims.keepOrder`, `leaseOrder`). The receiver may or may not be a workshop.
  - The receiver keeps those items as #1008's keeper keeps crafting items (`keeperItem`). Its
    mates leave them on the ground for it (`keeperOf`, `recvTick`).
  - When the party ends or the receiver leaves, a mate hands over what it gained of them by the
    craftgive trade (price 0). If a workshop hand-over to the same mate runs, the items join it.
    Each item handed is logged `demand: item handed` (item, customer, price 0).
  - If a hand-over to a receiver that is no workshop does not settle, nothing is set aside: the
    member sells the items by its own customer sale. A workshop receiver's goes aside and then
    to the board's crafting hand-over, as in #1020.
  - The leader also holds the party's want claims under the receiver's id (`partyClaims`,
    every `demandGap` within each want's room). It releases the hunting ones when the hunt ends
    (`releaseHunt`). A found one stays for the receiver's sale.
- **The demand keep** (`demand_keep`, `-demand-keep`, default 2 h, 0 to a week, 0 keeps
  none). A carried item whose ledger hunt worth is over what a merchant pays is kept from the
  junk sale and every other sale round (`keeps`: `demandKept`). The new brain also reads the
  price the hunt goes out for, the board's wants and demand pays (#1657): the ledger drops an
  intermediate once a workshop can craft it, while workshops still want it. The keep lasts `demand_keep`
  from when the bot first carried it (`demandKeepTick`; on the new brain from when the bot stops
  keeping it for its own use, as for an open project's material, #1596), and only while its load
  stays under the half-speed band. After that it sells as before. It applies now and is solo-brain only:
  the organizer does not read it. On the new brain a buy store that pays over the merchant is
  not held back by it, but for a town visit's customer sales (below, #1674).
- **The buy store and the keep** (new brain, #1575, #1674). A town visit sells few units, one a
  post and at most 4, and materials drop in stacks. So a buy store that pays over the merchant's
  price takes a kept item too, also under the price it is kept for, less what the visit's customer
  sales may still take ([new brain, market](new-brain/market.md), "A buy store and the kept
  items"). The merchant still takes none.
- **Found-only materials** (new brain, #1575). A buy store takes a kept one whole, during a visit
  too. Their sales are posted after every other item's (`saleOffers`), whatever their price, so
  they hold none back.
- **Counting.** A handed or sold unit leaves the board's supply and demand at the next publish
  and ledger build, as DH3 counts them: no code of its own. Until then a workshop counts the
  units it bought against its want (`ItemBought`), and the hunt totals and the ledger count
  units, as the wants and the demand pieces do.

### Tests

- `TestCustomerSaleFlow`: a finder posts a customer's piece at its `pays`. The customer claims
  it and stands ready, adds the price first and confirms. The finder adds the piece and
  confirms last, and both sides end.
- `TestCustomerSalePost`: no post at a `pays` a merchant matches, with no buyer, for the
  finder's own demand, for a workshop finder, or for a piece the finder keeps for its own use.
  No claim when the customer is short of the price, its demand dropped, it carries the piece
  already, or it stands in another town.
- `TestCustomerBuyTrip`: a post naming a customer calls it to the post's town (the zero point
  for its own town) on a `causeBuy` supply trip. Karma, no post, or a post it does not buy:
  no call.
- `TestSaleTownItems`: a found item goes to the Giran workshop that wants it over the fare and
  the merchant. An Oren want, a customer's `pays`, a want at the fare or at the merchant's
  price, or a kept item: the own town.
- `TestDemandCustomerPieceRanks`: a Scavenger ranks the spot dropping a customer's set piece at
  the piece's `pays`. `pays` 0 (kept on the board), its own demand, a workshop, or the claims
  full: nothing.
- `TestDemandPiecesPays`: `pays` is `most` bounded by the adena past the gear floor, 0 at the
  floor, and the ledger hunts at it.
- `TestDemandKeepJunk`: kept within `demand_keep`. Junk past it, in the half-speed band, with
  keep 0, or at a merchant's price.
- `TestDemandPartyRouting`: a mate leaves the order's item for a receiver that is no workshop,
  which picks it up. At the party's end the mate trades over what it took, and the receiver
  accepts it.
- `TestDemandPartyLeader`: the leader holds the receiver's order lease and its want claim at
  the hunt's spot, and releases the claim once the hunt is gone.

## DH7: acceptance

The e2e half of #1060 plays on the server stack with GM grants, so no step waits on a drop roll
(`internal/e2e/demand_hunt_live_test.go`). The issue's cast is six characters: a customer, a
workshop, a Scavenger, a fighter, a healer and the GM. The harness keeps at most four online
(`MaxOnline`, its GM's included), so the acceptance plays as two scenarios of four:

- `TestLiveDemandParty`: the GM, a workshop wanting scroll 1804, a level 27 Scavenger and a
  level 30 Cleric. The ledger lists the scroll with a hunt worth, and the organizer (demand
  parties on, a 0 margin, party size 2, a 30,000 reach, the workshop at weight 0) forms a demand party on the
  Turek War Hound: the Scavenger leads and receives, the Cleric is its non-hitter. The GM grants
  the Scavenger the scroll; it marks its claim found, and the party ends `WhyDemandFound`. The
  Scavenger (adena for its fare and a Scroll of Escape) then takes its sale trip, and the scroll
  sale hands the scroll to the workshop, which learns recipe 20. This workshop stands in Gludio,
  where the Scroll of Escape lands a bot at the Turek (its restart region), and the bot plans its
  sale from there (#1077). It cannot stand in Gludin, the nearest town: the Gludio gatekeeper's
  fare there (7300) is over the scroll's want, so no sale trip would go. The
  fighter is left out: the forming rule does not need it, and `TestPlanDemandForms` covers a
  second hitter.
- `TestLiveDemandScrollShots`: the GM, the workshop, the Scavenger and a customer wielding a
  Saber. The Scavenger farms a lower spot east of Gludin (levels 15-16, no source of a wanted
  item; the party scenario holds the Turek order). The GM grants it the scroll there; its sale
  trip takes it to Gludin, where the scroll sale hands it to the workshop, which learns recipe
  20. Given a Crystal D and 3 Soul Ore and logged in again (a town spell crafts once, at its
  start, and the scenario's lasts an hour), the workshop crafts Soulshots D and lists them; the
  customer buys them at its store.

A demand party seats no stranded bot (its spot pick found nothing in reach and no trip its
adena pays) and no bot its preset calls back (`PartyCall`, a town spell among them), and forms
only where the order's worth an hour beats the members' `EarnHour`. So the party scenario's
Scavenger farms a lower spot 24,000 from the nearest Turek maker (level 14 monsters, no wanted
item's source: adena alone), and the Cleric has no spot registry (no earnings, never stranded).
Its spot reach (30,000) is past the nearest Turek spots: the organizer forms a party only for a
spot its leader reports it can walk to (`OrderKill.Spots`, #1174), and the leader claims the
spot only within that reach. The Scavenger wears a Brigandine Tunic over its Saber: with the
starter shirt and pants alone the kill model has a level 27 Scavenger die before it kills a
Turek (kill 38 s, die 25-32 s), so it reports no kill time against the order. Its spot margin is
4 (`SpotPolicy.Margin`): with the potions it buys it lasts 1.2 to 2.3 times a Turek kill alone, so
at the class's margin it picked the Turek spot by itself, ahead of the party, and with 4 it stays
on its lower spot until the organizer forms the party. The scenario ends on the find, before the
leader walks to the Turek spot, so no step asserts that claim. The Cleric finds no gatekeeper trip to follow the leader's
sale trip to town and leaves the party with it, so the planner reads the find before a party
with no bot member (`huntFound`): it ends on the find whichever the pass sees first. A spot of the
Scavenger's own level near the Turek (the Sobbing and Babbling Winds, 26-27) fits it by no pack
model, and with the model off it died there before its party formed.

The scroll scenario found that a bot in town past `storeTownRadius` of the gatekeepers stood in
no board town: its Scroll of Escape landed on a Gludin restart point 3,100 from them, and the
visit's scroll sale was dropped as out of town. A bot inside the town zone of the nearest town
now stands in that board town (`boardTown`, `TestScrollSaleTownZone`). The home-run half of
#1060 stays open.
