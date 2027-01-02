# Crafter market: an independent crafter and the bots that use its stores

Status: **approved** (owner, 2026-11-29): the direction decisions D52-D56 and every
[owner question](#owner-questions) answered as recommended (D57 in [`plan.md`](plan.md)). The
implementation issues are in M15, epic #778.

## Why

A level 40 Destroyer (live bot `RizaBot`, 2026-11-29) wears full D-grade gear with Expertise C,
273 M adena and no grade penalty. The gear errand buys only what NPC merchants sell (`shopPool`,
`gear_sets.go`), and no spawned merchant sells any C-grade weapon or armor: of the C-grade items
on NPC buylists (npcId > 0), none is a weapon or armor piece (arrows aside). C-grade gear comes
from 173 dwarven recipes, multisells, drops or the GM list. The clan crafter (M9,
[`crafting.md`](crafting.md)) crafts only inside a clan (`ruleCraft` returns while
`b.world.Clan.ID == 0`), from the clan warehouse, and never sells to anyone outside it.

This plan adds:

1. a **crafter outside any clan** (the `workshop` preset) that collects recipes and materials
   with high-grade products as its aim, crafts from its own stock, and runs three kinds of private
   store: a **sell store** for its products, a **buy store** for the materials it is short of, and
   a **manufacture store** (workshop) where anyone who brings the materials orders a craft for a
   fee;
2. **customer behavior** in every other preset: bots find these stores (a process registry plus
   what they see), buy products, sell their looted materials, and order crafts with materials they
   kept for their own gear goal;
3. **recipe projects**: a non-crafter bot that gets a recipe for an item it wants collects that
   recipe's ingredients first, keeping scroll and ingredients in its warehouse, then has a
   workshop craft it (D56, section 7.4).

Out of scope: the clan crafter's behavior (M9 stays as it is; the two share code, not state),
gear multisells (the D-weapon upgrade of `multisell/1001.xml` and the crystal exchanges; see
[Gaps](#gaps)), and any server change.

**Paths.** `S/` is `internal/gameserver/` of the server repository
([fatal10110/acis_golang](https://github.com/fatal10110/acis_golang)); `D/` is the datapack copy
the bots load (`aCis_datapack/data/xml`). Bot paths are relative to this repository.

## Server behavior this rests on

Read from the server code; nothing here is client lore.

### Manufacture store (workshop)

| Fact | Evidence |
| --- | --- |
| Opened by `RequestActionUse` 0x45 with action 37 (dwarven page) or 51 (common page); the server answers `RecipeShopManageList` 0xd8 {ownerId, adena, page, n × (recipeId, 1-based index), m × (recipeId, 0, fee)}. There is no `RequestRecipeShopManageList`. | `S/network/privatestore.go:17-18,35-38`, `S/network/serverpackets/privatestore.go:184-226` |
| `RequestRecipeShopMessageSet` 0xb1 {string}: over 29 UTF-16 units is dropped silently. | `S/network/clientpackets/privatestore.go:217-230`, `S/network/privatestore.go:262-270` |
| `RequestRecipeShopListSet` 0xb2 {n, n × (recipeId, fee)}. **A recipe id the server has not loaded makes the packet malformed and closes the connection.** 0 rows: NoRecipesRegistered; more than 20: UpToS1RecipesCanRegister; a recipe not in the owner's book on that page keeps the manage window. On success the owner sits and the workshop opens. | `S/network/privatestore_dispatch.go:66-82`, `S/network/recipeshop.go:20-66`, `S/privatestore/store.go:57` |
| `RequestRecipeShopManageQuit` 0xb3 {}: operate none, CharInfo broadcast, the owner stays seated. | `S/network/privatestore.go:225-228` |
| CharInfo and UserInfo carry the store type byte: 5 workshop open, 6 setting up (sell 1/2, buy 3/4, package sell 8). The title comes apart in `RecipeShopMsg` 0xdb {ownerId, title}, broadcast on opening and sent to whoever gets the owner in view. | `S/privatestore/store.go:18-28`, `S/network/serverpackets/charinfo.go:132`, `S/network/visibility.go:102` |
| A customer's click on the owner (interact) answers `RecipeShopSellList` 0xd9 {crafterId, MP, maxMP, customer adena, n × (recipeId, 0, fee)}. | `S/network/targeting.go:226,611-627`, `S/network/serverpackets/privatestore.go:206-226` |
| `RequestRecipeShopMakeInfo` 0xb5 {crafterId, recipeId} answers `RecipeShopItemInfo` 0xda {crafterId, recipeId, MP, maxMP, -1}; nothing when the target is no open workshop. | `S/network/recipeshop.go:63-66,84-91` |
| `RequestRecipeShopMakeItem` 0xb6 {crafterId, recipeId, ignored int32}: **one craft per request**; no fee field (the listed fee applies). Gated by `ManufactureDelay` (300 ms by default, shared with self crafts): an order inside it is dropped silently. | `S/network/clientpackets/privatestore.go:287-306`, `S/network/privatestore_dispatch.go:87-96` |
| An order needs the crafter in workshop state, the customer not operating a store, neither in a duel or combat (CantOperateStoreDuringCombat), the customer within 150 plus both collision radii in 3D, and the recipe listed. Then, in order: either side dead or busy, or the recipe level above the crafter's Create Item: ActionFailed **to the crafter**, the customer sees only 0xda; NotEnoughAdena; MissingS2S1ToCreate per material; NotEnoughMP. **The crafter's MP is spent before the fee is paid**, so a payment that fails after it leaves the MP spent. | `S/network/recipeshop.go:109-160`, `S/craft/craft.go:319-399` |
| **The customer supplies every material and pays the fee; the crafter spends the MP** and receives the fee. Then the roll: a failure refunds nothing. The product goes to the customer without a weight or slot check. Outcomes are system messages (S1CreatedS2ForS3Adena, S2CreatedForS1ForS3Adena, the failure pair, EarnedItem), then 0xda again. | `S/network/recipeshop.go:166-186`, `S/network/recipe.go:175-242` |
| An open workshop's owner cannot stand, move or attack; a teleport, restart or boat closes it silently; it does not survive logout (no offline store). While open the owner can neither register a recipe (BookLocked) nor craft for itself. | `S/network/targeting.go:782`, `S/network/movement.go:342`, `S/network/privatestore.go:588-594`, `S/craft/craft.go:136` |

### Buy store

| Fact | Evidence |
| --- | --- |
| `RequestPrivateStoreManageBuy` 0x90 {} (or action 28) answers `PrivateStoreManageListBuy` 0xb7 {ownerId, adena, N candidates, M listed}: candidates are the owner's inventory items, one per template (adena, quest, untradable and hidden items left out). | `S/network/clientpackets/privatestore.go:11-26`, `S/network/serverpackets/privatestore.go:100-160`, `S/privatestore/views.go:60-86` |
| `SetPrivateStoreListBuy` 0x91 {n (1-100), n × (itemId, u16 enchant, u16 skip, count, price)}. **Every row must name an item the owner already holds at that enchant** (else the store closes silently); at most `PrivateBuyStoreLimit` rows; price × count and the running total within int32; **the whole list's total must be within the owner's adena at set time** (PurchasePriceHigherThanMoney). | `S/privatestore/lists.go:75-92,164-188`, `S/network/privatestore.go:329-372` |
| The store limits reach the client in `ExStorageMaxCount`: inventory, warehouse, freight, sell store, buy store, dwarven and common recipe limits. The shipped `MaxPvtStoreSlotsDwarf` is 5. | `S/network/serverpackets/exstorage_max_count.go:18-24`, `ops/docker/config/players.properties:28` (server repo) |
| `SetPrivateStoreMsgBuy` 0x94 {string ≤ 29}; `RequestPrivateStoreQuitBuy` 0x93 {}; `PrivateStoreMsgBuy` 0xb9 {ownerId, title} on opening and on view. Store type 3 open, 4 setting up. | `S/network/privatestore.go:225-257` |
| A seller's click answers `PrivateStoreListBuy` 0xb8 {ownerId, seller adena, n × (sellerObjectId, itemId, enchant, count, refPrice, 0, bodypart, type2, price, still wanted)}: every wanted row, the seller's object id 0 and count 0 where it holds none. | `S/network/privatestore.go:551-566`, `S/privatestore/views.go:99-125` |
| `RequestPrivateStoreSell` 0x96 {ownerId, n × (objectId, itemId, u16 enchant, u16 skip, count, price)}: within 150; each row must match a listed row's item, enchant and exact price; counts within what is still wanted; all or nothing. Worn, untradable and augmented-while-casting items are refused silently; the owner's adena, weight or slots short answer the seller. The store closes itself when its list empties. | `S/network/privatestore.go:390-400,448-540`, `S/privatestore/deal.go:204-345,393-413` |

### Shared rules

| Fact | Evidence |
| --- | --- |
| All three stores share `canOpenPrivateStore`: refused fighting (combat, a duel or a PvP flag) or casting (with a message), in a no-store zone (Jail, NoStore) or the Olympiad, and silently when dead, mounted, with a pending trade, seated or still standing up. No town requirement and no store spacing rule. | `S/privatestore/open.go:44-66`, `S/network/privatestore.go:56-100`, `S/model/zone/kinds.go:117,192` |
| Switching store kind: quit (stays seated), stand (refused while a store is open), wait out the stand-up, open the other. No cooldown. | `S/network/privatestore.go:131-153`, `S/privatestore/open.go:60-63` |
| A trade is refused while either side runs or sets up a store. | `S/network/trade.go:84-91` |
| No private-store packet but 0xb6 has a reuse gate; the per-connection packet rate (160/s peak, 80/s average) disconnects past it. | `S/network/floodprotector.go:10-21`, `S/network/clientstats.go:9-14` |

### Datapack facts

| Fact | Evidence |
| --- | --- |
| 173 dwarven recipes make C-grade weapons or armor, all at 100 %: level 4 (42), 5 (81), 6 (50). Create Item 4/5/6 come at levels 36/43/49 (dwarven fighter tree; Artisan and Warsmith). | `D/recipes.xml`, `D/classes/dwarfFighter.xml:117,381-382` |
| Example: Full Plate Armor (356, reference price 2090000) is recipe 124, level 6, 165 MP: Full Plate Armor Temper 1986 ×11, Blacksmith's Frame 1892 ×4, Mithril Alloy 1890 ×36, Varnish of Purity 1887 ×12, Crystal C 1459 ×140, Gemstone C 2131 ×73. Through a workshop that is about 113 orders (Varnish 68, Mithril Alloy 36, Frame 4, Silver Mold 4, the armor 1) and about 3200 crafter MP. | `D/recipes.xml:37,40,42,126`, `D/items/0300-0399.xml:1258` |
| No spawned NPC sells a recipe scroll: Recipe: Full Plate Armor (2231) is only on the GM list. It drops or is spoiled from 10 monsters; drop chances in the XML are **within a category** (Tarlk Basilisk: category 25.2 % × 0.0928 %), and its two best sources are **spoil** categories, which the Artisan/Warsmith line can hardly use (it keeps only Spoil level 1; levels 2+ are Scavenger's). | `D/buyLists.xml:13560`, `D/npcs/20000-20999.xml:52147,64678`, `D/npcs/21000-21999.xml:70284`, `D/classes/dwarfFighter.xml:48-49,297-300` |
| Key parts like the Full Plate Armor Temper are on no buylist; they drop from ordinary monsters and a raid boss (3-9 at 54.5 %). | `D/buyLists.xml:14178`, `D/npcs/20000-20999.xml:80900`, `D/npcs/22000-22999.xml:8142`, `D/npcs/25000-25999.xml:21041` |
| Intermediates have dwarven recipes: Varnish of Purity (35, level 2), Mithril Alloy (38, level 4), Blacksmith's Frame (40, level 4). Gemstone C is sold by 9 spawned merchants (3000-3600). Crystal C comes only from crystallizing C-grade gear (a Warsmith makes the gear through list 1001, #982), and Crystal D (650) from D-grade gear (Sales Cat 31075, which sells both, is not spawned: [`items.md`](items.md)), a dwarven skill. | `D/recipes.xml:37,40,42`, `D/buyLists.xml:731,4210` |

So a C-grade chain needs a high-level crafter, a rare recipe, drop-only key parts, a long material
list and crystals only a dwarf can make. No single bot gathers that quickly; the plan spreads the
gathering over every bot through the stores.

## Owner decisions

Answered 2026-11-29 in session (entered in [`plan.md`](plan.md) with this PR):

| # | Decision | Answer |
| --- | --- | --- |
| D52 | Shape of the crafter outside a clan | **Hybrid**: a `workshop` crafter alternates a manufacture store (anyone with the materials orders) with crafting from its own stock, sold in a sell store. Customers buy products from sell stores first and order at a workshop when they carry a step's materials. Like `crafter`, it never takes part in a bot party (extends D26's list). |
| D53 | How customers find crafter stores | **Registry plus sight**: a process registry (the market board) tells bots where the process's bot stores stand and what they list; any store in sight, players' included, counts too. Players' stores are never known from outside the game. Only bots of one process share a board: `bots ui` mixes presets; a `bots swarm` gains `-workshops N` for the same (section 6). |
| D54 | Where the crafter's materials and recipes come from | **All four**: it hunts at spots chosen for its targets' drops; it runs a buy store for materials; it buys from sell stores (the market errand); customers bring materials to its workshop. |
| D55 | Where the work lands | A new milestone, **M15 - Crafter market**, with its own epic; this document is its design. |
| D56 | Non-crafter bots holding a recipe | A non-crafter bot that gets a recipe of an item it is interested in, by any means, prioritizes collecting all its ingredients; the recipe and ingredients stay in the warehouse meanwhile (section 7.4). This adds a project tier to every bot's shop budget, ahead of the gear tier ([`items.md`](items.md) section 5). |

## Design

### 1. The `workshop` preset

A new preset (Q1): a Dwarven Fighter in the Crafter role, never in a clan (`JoinClan` nil declines
every invitation, `rules.go`). D52 kept it out of bot parties; D25-D27 as amended by #1008 let it
take part by its weight during its hunt spell, in a finders keepers party only, where it collects
the crafting-related drops (section 3). It reuses the clan crafter's parts that
do not touch the clan: Create Item learning at the dwarven trainers, the class change to Artisan
(20) and Warsmith (40) through I11, the recipe errand (`ruleRecipe`), the craft loop (one 0xaf per
answer, ≥ 500 ms plus jitter, the breaker; `crafter_make.go`), crystallizing from Artisan on
(`crafting.md` section 6, from its own stock) and `craftplan`. On the new brain it also learns
Crystallize at those trainers (#1579, `Persona.LearnCrystallize`; `new-brain/training.md`,
"Crystallize"); the present brain's workshops learn Create Item only. Its persona turns **valuables off**
(`Valuables.Enabled = false`; classification is gated on `Enabled`, not the budget,
`valuables.go:401-404`): products are priced and sold by this plan, not by D31-D34 rounds.

It **rotates** between a **hunting spell** at a spot (section 3) and a **town spell**, its own
rotation, not D44's `townRota`: no gatekeeper hops (a teleport silently closes an open store,
`S/network/privatestore.go:588-594`). Its town spell is a supply trip with its own cause (CM8a adds
one beside `causeRotation`, which belongs to `townRota`, `supplytrip.go:46`) whose return leg ends
the spell. A town spell begins on the trip's arrival and runs, in order:

1. **Look and stock.** The private warehouse's first look of the session (as the valuables ledger
   does, [`valuables/ledger.md`](valuables/ledger.md) "Every session looks first"), then a private
   request: deposit what no target needs now, withdraw what this spell's crafts need. **One unit of
   every material the buy store may list stays carried** (section 5.2). The keeper is the private
   one nearest where the spell began, within the persona's `Workshop.Reach`; a town with no such
   keeper skips this step (#835).
2. **Craft.** `craftplan.Build` over its own stock (section 2), crafting the chains worth it;
   crystallize D- and C-grade gear no target or sale wants (within skill 248's grade: D from the
   Artisan on, C from the Warsmith on), one `RequestCrystallizeItem` per answer, before any store
   session; that includes a D-grade gear product unsold for `ProductAge` and the D-grade gear its
   buy store bought to crystallize (section 4, "Crystal D supply", #948) (the server refuses it while a private store is open, `S/network/inventory.go:839-880`).
3. **Store sessions**, one kind at a time (section 5), until the spell ends; then the supply trip's
   return leg sends it hunting. A store opens only within `storeTownRadius` of a gatekeeper
   (section 6), and the keeper of step 1 may stand past it (Gludin's is 3928 away), so a bot out
   of every town walks back to where the spell began first (#835, `workshopWalkBack`): through the
   walker, `workshopStepTimeout` at most; a walk that ends unreachable or times out is given up and
   the sessions go on where the bot stands.

**Farm path (#901, owner decision 2026-12-01).** A workshop whose book holds no recipe of a
target and has no scroll it can register within reach (carried or in its private warehouse,
learnable now and not refused this session, or a posted sale hand-over naming it that it would
claim) farms like a farmer to level up (`workshopFarms`): its hunting spell's end sends it home on
no workshop supply trip (`huntOver`), and a town spell it starts anyway (a farmer's supply trip, a
death) runs the look, the stock and the craft step (the new brain runs it again in the spell when a material of
a target's chain arrives after it, from a purchase or a hand-over, never while a store stands or a hand-over is
claimed, `craftAgain`, #1581; the present brain's craft step runs once a spell), then ends at the sessions step as soon as no
store session has work (`sessionsIdle`) instead of idling until the spell's end. Its craft levels
bring its targets' scrolls within reach of its hunt (section 3); no scroll is seeded. A posted
sale that names it (7.5, its roster entry) ends its hunting spell at once (`saleCalls`, #1005): the
workshop supply trip takes it home and its town spell claims the sale.

**Rule placement.** Rule 9 errand `workshop`, after `craft` in `playRules` (`rules.go:690-700`).
It never sends a warehouse or recipe packet itself: it queues a private warehouse request (section
1.1) and leaves scrolls to `ruleRecipe`, both earlier in the rule list, so they run on the next
ticks; `workshop` holds the turn only between them (walking, crafting, opening a store). Once a
store is open, `decide` switches to `storeRules` (section 5). Its state (`workshopCycle`) is owned
by the brain goroutine; every timer runs on the injected clock.

Persona defaults (D6), configurable per bot: `HuntSpell` 30-60 min, `TownSpell` 20-40 min (Q2),
`SessionMin` 10 min and `SessionMax` 20 min per store session.

#### 1.1 Private warehouse requests

`Warehouse.Want` is asked only while the bot is in a clan (`warehouse.go:626-637`), and private
requests share one slot (`privateWant`) used by the valuables look and round
(`valuables_round.go:181`, `valuables_look.go:113`) and the weight stash (`weightstash.go:120`).
This plan turns the slot into a short **private request queue** with a fixed order: the session's
first look, then the weight stash, then valuables, then recipe projects (7.4), then the customer
chain's withdrawal (7.3, #818), then the workshop's stock. One request runs at a time; a source re-queues from its own state, so nothing is lost when
another runs first. The valuables keep their start-now contract (`queueRound`,
`valuables_round.go:170-185`): their ledger marks (`markDeposited`) apply when their request
**starts**, and roll back if it is dropped, and a queued round keeps its D33 deadline. It is its
own PR (CM5), before any user.

### 2. Targets and the planner

**Targets** are the products the crafter aims at: every weapon or armor product of a recipe whose
level its Create Item reaches now or at its next Create Item level, valued at its reference price
times a demand weight. Demand comes from the market board (section 6): the gear goals customers
publish (template, the most they would pay). A target needs its recipe in the book, or is a
**recipe target** (the scroll to hunt or buy).

`craftplan` gains one input mode, not a second planner:

- `Input.Stock` is the crafter's inventory plus its private warehouse list (fresh within the town
  spell), in place of the clan warehouse; `Orders` is empty; `Demand` takes the board's weights.
- **Shortfall**: for each target whose recipe is in the book, what its chain still lacks per base
  material, intermediates crafted from below as today. It drives the buy store (5.2), the market
  wants (7.1), the keep hook and the hunt.
- **Merchant-sold lacks of a gear target (new brain, #1574).** A material a spawned merchant sells
  (Gemstone D, C) is not a market want: the market plans it as the shop errand's workshop-tier row
  (`WorkshopOre`, as a shot's ore) once nothing else of the chain lacks and the craft step would make
  the piece with them in stock (`view.SoldChain`: at least one such lack, and `craftplan.Build` over
  the stock plus the lacks holds the chain, so the max MP and the reference prices count), so no
  gemstone is bought for a piece whose parts the workshop does not hold or whose craft is never made.
  Such a chain counts as covered for the stock request after the chains the stock covers whole (its
  parts stay carried, the stored ones are withdrawn), and it stands ahead of dearer targets whose
  parts are missing in the market's best `workshopCrafts` (`readyFirst`); a chain that lacks nothing
  keeps its place by value. Mithril Boots, 126,000, is the 14th of the 23 learned targets of a
  workshop that knows every dwarven C-grade armor recipe of craft level 4 or less (13 are dearer).
  The craft follows at the next town spell. Each town spell logs one
  line a learned target of the C grade or better, `workshop waits` (`product`, `recipe`, `for`: the
  base materials its chain still lacks with their counts, `nothing` for a covered chain).
- **Intermediates of a chain (new brain, #1580, #1593).** The lack of an intermediate (Crafted
  Leather, High Grade Suede, and under a learned one its Cord and Leather: two levels below the gear
  recipe, no deeper) that a recipe the workshop could learn makes is a scroll want: the market asks
  for the one dearest such scroll at a time (`view.ChainScrolls`, `chainScroll`), at the
  intermediate's reference price times the units the craft lacks, up to `RecipeValueMax`, and posts
  it on the board while the book lacks the recipe; the sellers' sale route for the scroll of an
  ungraded intermediate opens while that want stands (`refreshInterScrolls`). Its materials are lacks once the recipe is known. The new
  brain's own hunt wants every such scroll of its learned targets too (section 3). See
  `docs/new-brain/crafting.md`, "The intermediates of a chain".

The **keep hook** (`Persona.Holds`) keeps every recipe scroll, every material in a target chain's
shortfall or stock, and the products until listed or released to crystallize (`releasedGear`,
section 4); on a workshop with Crystallize it also keeps the
gear the craft step would crystallize (`crystalLoot`: worth more as crystals, no customer asking
for it), so the merchant's sale of junk never takes a looted D-grade piece first (#948). Recipe scrolls it cannot register (book full,
Create Item too low, already known) are stock to sell (Q5). On the new brain a full page also
makes a scroll of a recipe two other workshops know stock to sell, whatever its level (#1614,
`view.Shelf.Spare`). Book room is the recipe limit
`ExStorageMaxCount` carries.

### 3. The hunt

Spot choice (`claimSpot`) gains a **hunt value** among the spots that already fit (level band and
the model). For each spot monster and each **DROP** category of its datapack list (a per-NPC drop
index on `TravelMap`, built beside `indexKillValues`, `earn.go:17-45`, which already weighs
category × drop × mean count but keeps only aggregates), and each **SPOIL** category for a bot
whose kit spoils and sweeps (`spoilsKills`: the workshop's Dwarven Fighter kit casts Spoil on a
fresh target from 10, Artisan and Warsmith keep it; #901), the expected
count per kill of each wanted item is category chance × drop chance × mean count; times the
model's kills per hour at that spot; times the item's value (reference price; a recipe scroll at
its target's value, capped by `RecipeValueMax`). Wanted items are the targets' recipe scrolls
the bot neither carries nor stores, and the drop-only shortfall materials: the base materials no
merchant sells that a learned target's chain still lacks against the inventory plus the private
warehouse (`craftplan.Shortfall`, one craft per target), so a material held in full adds no hunt
value (#826). On the new brain "no merchant sells" means no spawned one (`view.Finds`, #1640; the
present brain still counts the Sales Cat's lists), for a recipe project's ingredients too: such a
want adds the units a kill it expects times its worth above the sell price, and admits no spot
outside the level window. The shortfall is cached and planned again only when the book, a craft level or the
crafting stock changes, never on each spot pick. The new brain wants the recipe scrolls of the
intermediates those chains lack as well (#1593, `huntChainScrolls`; section 2, "Intermediates of a
chain"): every usable one, at the lack's reference price capped by `RecipeValueMax`, less those
carried or stored. They are not in `HuntScrolls`, so the board does not post them.

A scroll is worth its target's value (`craftplan.Target.Value`, the product's reference price by
its board demand), not the chain's margin (product less materials): at reference prices that
margin is often not positive, which would zero the scrolls of chains whose materials are mostly
looted rather than bought, the very chains the hunt feeds. `RecipeValueMax` caps the value so one
expensive product does not swamp every other spot (owner decision on #826).

The hunt value orders the candidates before distance, weighted by `HuntWeight` (default 1); a spot
with no hunt value keeps today's order. Since #980 it is part of every farmer's spot value
(`docs/strategy.md` Design section 11, "Spot value"): the adena an hour by `HuntWeight`, the
SPOIL tables for a bot that spoils, plus the wanted items, each counted once at the higher of its
wanted worth and its sell price. The hunt never picks a spot the model rejects, never claims
a held spot (the spot registry is unchanged), and still earns XP: the crafter has to reach 49 for a
level 6 recipe. Raid and grand bosses are never in the spot registry
(`internal/datapack/spots.go:87`), so the Temper's raid drop is not hunted.

Rates and the spoil (#901): both kinds count at rate 1 (the present brain, always; the new brain at the stock
`-drop-rate-*` flags, [rates](#drop-rates-1549)), the server's level penalty
(`dropShare`) cuts both (`S/model/item/reward.go` `RollKillReward` rolls every category with it),
and a SPOIL category counts by the chance the kill ends spoiled (`spoilKill`). One cast lands at
`spoilLands`, the server's `MagicSuccessRate` in `S/skill/formulas/rate.go`: a 1 % resist up to
the skill's `magicLvl` + `lvlDepend`, growing 16.6 % a level past it, 99 % at most. A resisted
Spoil is cast again at the skill's reuse (10 s for Spoil) while the monster lives, so a fight of
the model's kill time holds 1 + kill time / reuse casts, rounded down. Spoil level 1 (`magicLvl`
10) lands about one cast in three on the level 38 Ogre (about 60 % over a 15 s fight) and one in
a hundred from level 45.
The C-grade scrolls drop from monsters of level 40-45 and the Silver Axe's is spoil only (Ogre,
38), so they enter a workshop's fitting spots from about level 40; a 0.03 % drop of a C scroll then
moves the choice whenever no spot in reach is worth more an hour. No level gate is added: below 40
a D target's scroll that drops in the band keeps its weight (#788).

<a id="drop-rates-1549"></a>**Drop rates (#1549).** The live server runs `RateDropItems` 100, `RateDropSpoil` 1 and
`RateDropCurrency` 1000, and rolls a category once per unit of its kind's rate (`ceil(rate)`: 1.5
rolls twice, 0 none), each roll a pass of the category's chance times the level penalty, then one
pick by weight among a DROP or CURRENCY category's items and each item of a SPOIL one on its own
(`shared/model/item/drop.go`). So a unit of an item is `ceil(rate)` times as likely a kill as at rate 1,
the level penalty (`dropShare`, by the highest attacker's level: a bot party's top member) staying
outside. The **new brain** counts it so, from the `-drop-rate-items`, `-drop-rate-spoil` and
`-drop-rate-currency` flags of `bots swarm` and `bots ui` (default 1, today's numbers; the
registry's `DropRates`): the spot worth, the earn rate and the hunt value
(`TravelMap.RatedKillValues`, `RatedSpoilValues`, `ItemDrop.RatedEach`) and the sources of the
inspect (`RatedScrollSources`, a chance past 100 being scrolls a kill in percent). The present brain,
`indexDrops` and `indexScrollSources` keep rate 1.

**One monster** (datapack-xml, through the code): at the live rates a Crokian Lad (level 41) is
worth 743,137 adena a kill at the level penalty's 1 (895 at rate 1: the adena counts 1000 times, its
drop items 100), a Karmian Tunic recipe 0.278 of a scroll a kill (3.6 kills a find, 359 at rate 1; 36 at
the penalty's 0.1) and a spoiled kill's 538 stays 538. A hunt for a scroll worth 200,000 is then
`0.278 x 200,000` = 55,700 a kill against the spot's 743,137 of adena (at rate 1 it was 557 against 895), and a
spoil hunt of the same chance is worth a hundredth of a drop hunt.

**The choice, on the wants posted in run 54a3822** (`market-final.json` `.wants`: 515 recipe wants, the
highest price 200,000; each want at its best source among the monsters of datapack-xml, npc ids
25000-30000 left out, against that monster's plain kill, the level penalty cancelling, a Spoil that always
lands; figures mine, not measured in the run): at rate 1 the best source is a spoil one for 265 wants,
a drop one for 129 and none for 121 (not dropped by a monster of the table), and 200 wants are worth more
a kill than the monster's plain kill. At 100 / 1 / 1000 the best source is a drop one for 379, a spoil one
for 15 and none for 121, and one want is worth more than its monster's plain kill (Dwarven Chain Gaiters,
200,000, a level 45 monster: 1.74 plain kills). So a drop hunt overtakes a spoil hunt, and almost no hunt
outbids plain farming: the adena a kill gives counts 1000 times and a scroll's chance 100 times, so the
hunt breaks ties between spots of near plain worth until `RecipeValueMax` (a persona default) is raised.

**Rated since #1556:** the supply ceiling `S` of a valuable's rarity (`addDrops`, `TravelMap.RatedSupply`,
`RatedValueScore`: DROP times the item rolls, SPOIL times the spoil rolls), which the new brain's
valuables read; and the three rates are panel settings (`drop_rate_items`, `drop_rate_spoil`,
`drop_rate_currency`), the run's flags their start values.

**Truncated categories (#1556).** A DROP or CURRENCY category makes one pick a roll over the running sum
of its drops' chances in file order, so a category whose chances sum past 100 cuts the share of the drops
after the sum reaches 100: the one that crosses it gets what is left, the rest drop never
(`shared/model/item/drop.go` `rollOrdered`; a SPOIL category rolls each drop on its own and is never cut).
`dropChances` applies it to every reader of a category's chances: `indexDrops`, `indexScrollSources`, the
kill and spoil values and the supply ceiling, for both brains (the datapack has two such categories: Bearded
Keltir 18003, whose adena at 100 leaves its four other drops none, and Gigantic Chaos Golem 25512, 85 and
15 for its two items); `TestDropCutSharedRoll` holds it against `item.RollKillReward`.

**Not rated yet (#1556):** the hunt orders (`Ledger.Orders`) the organizer weighs a demand party by
and `demandhunt.go`'s `wantSources`. A new-brain bot reports its `EarnHour` to the
organizer at rate 1 (`earnHour` takes `EarnRateStock` and `HuntValueStock`), the orders' unit, so the
demand parties form as at rate 1; the rated `EarnRate` and `HuntValue` rank the bot's own spots.

<a id="c-grade-scrolls-901"></a>**Kills a C scroll takes (#901).** One over the chance a kill drops it
(`TravelMap.scrollSources`, rate 1, [rated](#drop-rates-1549) for the new brain), before the level penalty (`dropShare`) and the
source's share of its spot's spawns; a spoil source counts only for a bot that spoils, by the chance
`spoilKill` says its Spoil lands. Sources with no spot in the registry are left out.

| Scroll | Drop sources (kills a scroll) | Spoil sources |
| --- | --- | --- |
| Flamberge 2297 | Dire Wyrm L42 3,780 | Ricenseo L43 170 |
| Stormbringer 2298 | Crokian Lad L41 2,170 | none |
| Big Hammer 2299 | Mordeo L42 2,270, Zaken's Archer L44 3,440, Great White Shark L42 4,490 | none |
| Scythe 2300 | Crokian Lad Warrior L43 1,830, Tamlin Orc Archer L42 3,380 | none |
| Battle Axe 2301 | Catacomb Gargoyle L43 990 (Seven Signs catacomb spots only), Taik Orc Warrior L42 3,560 | none |
| Silver Axe 2302 | none | Ogre L38 390 |
| Skull Graver 2303 | Blade Stakato Worker L42 2,470, Rotting tree L43 4,200, Zaken's Seer L45 5,990 | none |
| Heavy Doom Hammer 2304 | Blade Stakato Worker L42 2,460 | Tamlin Orc L41 290 |

A want of 200,000 at these chances is 35 to 200 adena a kill, which the spot value
(`huntValueBy`) adds to a spot's adena: it moves the choice where no spot in reach pays more, and
the level penalty cuts it for a bot far above the monster.
`RecipeValueMax` (a persona default) is the lever that moves it, and a Flamberge is worth 2.29
million; the hunt's tally says what it yields ([demand hunts](demand-hunts.md#the-c-grade-recipe-scrolls-901)).

**In a bot party (#1008).** A workshop takes part in bot parties by its weight during its hunt
spell, only in a party formed finders keepers (D27). As the leader it values the spots that fit the
party's band by the same hunt targets at the party's kill rate: the model's kill time with its bot
members present (`claimHunt`, `crewKill`), and for a wide band that value ranks ahead of the
party's exp an hour. In the party it collects every crafting-related drop, a recipe scroll or an
ingredient of any recipe: its bot mates leave those on the ground for it, it gives up one that
would take it past the half-speed band to its mates, and a mate hands it what it gained of them by
a trade at price 0 when the party ends or the workshop leaves, by a board hand-over later when that
trade does not settle (7.4, #1020; [members](parties/members.md)).

A bot with a scroll sale route hunts the workshops' scroll wants on the board too, at the price
the workshop posted, its lower spots included and bounded by the want's units
([demand hunts](demand-hunts.md#dh1-workshop-wants), #1054).

### 4. Pricing (persona defaults, D6; Q3)

- **Products** in the sell store: `ProductMarkup` 90-120 % of the reference price, drawn per
  session as the merchant's markup is. Customers pay up to `MarketPolicy.MaxOverReference` (150 %),
  so the store is inside every bot's cap. A product with a merchant price (D-grade and below) lists
  under that price, or not at all; only a spawned merchant's price counts, as for the buyers' cap
  (the Sales Cat never spawns, #908). **Crystal D and Crystal C** it does not need are products too,
  priced the same way: customers' chains (Soulshot D, the D-grade dual upgrade, Full Plate) have
  no other source of them. Each is cut to its own spare units: carried, less what the learned
  targets' chains take of it, net of what the private warehouse holds (#892).
- **Soulshot D and Spiritshot D** are products too (#879), priced the same way. No spawned merchant
  sells D-grade or better shots, so the stores are every non-clan bot's source of them. The
  targets' candidates hold the shots no spawned merchant sells (`workshopShot`), each target
  valued per craft (reference price × count, so 156 Soulshot D are worth 1560) times the demand weight:
  every customer whose wielded, next or goal weapon charges a shot no spawned merchant sells
  publishes that shot as a board demand piece (`demandShots`, #948), so the shot recipe's scroll is
  worth one craft per asking customer, up to `RecipeValueMax`, in the hunt and on the market. Beside the
  `workshopCrafts` gear crafts, the workshop plans one craft per learned shot recipe **only when
  it holds the crystal**, carried or stored. A shot lacking its crystal is no material want at
  all: the shop errand, the buy store and the hunt never seek its crystal or ore
  (`shotWithoutCrystal`). The Crystal D comes from crystallizing (#892; "Crystal D supply" below). The shot recipe's ore, sold by a spawned grocer, is bought on the
  shop errand in the workshop tier (`workshopOre`), with the workshop's own adena, never the
  clan's (D19). The planner values the shots at the top markup (`ProductMarkupMax`): at reference
  prices the Spiritshot D craft (100 × 18 for 3 × 400 + 650) has no margin. The keep hook holds
  one Crystal D per learned shot recipe back from the sell store.
- **Crystal D supply** (#948, #981, owner decisions 2026-12-02). No spawned merchant sells Crystal
  D, and the workshop never buys it (`shotWithoutCrystal` stays). Beside the looted D-grade gear
  its keep hook holds to crystallize (`crystalLoot`), three sources feed the craft step's
  crystallizing; all only for D-grade gear worth more as crystals (`dGear`) that no customer asks
  for on the board:
  - **Aged products.** The town spell stamps each carried D-grade gear product when it first sees
    it (`stampProducts`, at the craft step and the sell session's start); one carried
    `WorkshopPolicy.ProductAge` since (default **2 hours**: two rotations at the shortest, about
    one at the longest, so one or two town spells' sell sessions offer it first; 0 never) leaves
    the products (`releasedGear`): the sell store no longer lists it and the next craft step
    crystallizes it, never a fresh unit of its template. The stamps are the brain's and start
    again on a new game session.
  - **Fighters' replaced gear.** While the workshop holds less Crystal D, carried and stored, than
    one craft of each learned target's chain takes (`crystalDShort`), the buy store is work
    (`gearWork`) and its rows left after the materials take one +0 unit of each D-grade gear
    template among its candidates (`buyGear`) at `BuyMarkup` (over the merchant's 50 % buy-back,
    so the fighters' sale errand sells their junk there; under the crystals' worth). The server
    names only templates the owner holds in the candidates, worn ones included
    (`S/privatestore/views.go:60-86`), and refuses a row whose template's first instance is at
    another enchant (`S/privatestore/lists.go:78-89`), so the rows are the workshop's own gear,
    products and kept loot at +0. The objects it did not carry at listing are bought
    (`noteBought`) and crystallized at the next craft step, a product template's too. The session
    ends once no material row lacks and no gear row still buys.
  - **Merchants' D gear** (#981). While the workshop lacks Crystal D (`crystalDLack`: one craft of
    each learned target's chain and the planned Crystal C batch's, below, less what it holds,
    carried and stored, and what the D-grade gear it holds to crystallize gives), its shop errand
    buys D-grade gear a spawned merchant sells (`crystalGearWants`), first in the workshop tier,
    before the shot crafts' ore: the piece cheapest per crystal at the merchants' cheapest base
    price, the smallest of equal ones (every one of the 126 spawned-sold D pieces costs about 605
    adena a crystal; Leather Boots and Crafted Leather Gloves, 22,990 for 38, are the smallest),
    as many as the lack takes, rounded up to a whole piece, within the adena past the workshop
    tier's floor (the workshop's own, never the clan's, D19). The row fills no gear slot. The
    objects it got are marked bought on the InventoryUpdate after the RequestBuyItem
    (`noteShopGear`), so the next craft step crystallizes them, a product template's too, and the
    gear errand never wears them (the hook's `NoWear`). Gear before ore follows from
    `shotWithoutCrystal`: no ore is planned until the crystals are held. Pacing is the shop
    errand's (one RequestBuyItem a window) and the craft step's (one RequestCrystallizeItem an
    answer).
- **Crystal C supply** (#982, owner decision 2026-12-02, "keep a stock floor"). No spawned merchant
  sells Crystal C or C-grade gear. A Warsmith's workshop (Crystallize 2: the server crystallizes C
  only past level 1, `S/model/item/crystal.go` `CanCrystallize`) whose Crystal C, carried and
  stored, with what the C-grade gear it holds to crystallize gives, is below one craft of each
  learned target's chain (`crystalCShort`) plans one batch of list 1001 (`crystalExchange`): the
  C-grade dual it crystallizes at a gain made of two D-grade swords spawned merchants sell and
  Crystal D, cheapest per Crystal C with its Crystal D at what the merchants' D gear makes it for
  (`crystalDCost`, 605): Crimson Sword × Crimson Sword, 2 × 1,063,700 and 54 × 605 for 784 Crystal
  C, about 2,755 adena a crystal (Saber × Sword of Revolution's pair is cheaper per crystal, but
  takes 362 Crystal D); the fewest Crystal D of equal ones. It is a
  planned exchange like a gear plan's (`plannedExchange`, docs/multisell.md section 4): the gear
  tier buys both swords in one visit (`exchangeWants`) only when the adena past the floor pays
  them, the Crystal D comes from the sources above (the batch's count joins `crystalDLack`; the
  stock request withdraws and keeps it), the keep set holds the swords and the crystals, the
  hook never lets the craft step crystallize a sword nor the gear errand wear one, and with all
  carried the rule 9 errand `exchange` trades them in at a blacksmith within `Shop.Reach`. The
  dual carried counts toward the floor, so no second batch starts before the craft step
  crystallizes it (one batch at a time). Pacing: the shop errand's buy, the trip's one
  MultiSellChoose a visit (multisell gate), the craft step's RequestCrystallizeItem. Live:
  `TestLiveWorkshopCrystalC` (`internal/e2e/crystal_sources_live_test.go`).
- **The shot rows.** Each workshop shot customers ask for on the board (`demandShots`) takes a row
  of the sell list (`sellRowLimit`, 5 for a Dwarf) ahead of the price ranking (`askedShot`, #948,
  #1777): Soulshot D's reference price (10) ranks it under most products. The new brain lists of a
  shot only the units past what the workshop keeps to hunt with
  (`docs/new-brain/workshop.md` "Shots for sale"); the present brain lists the stack whole and
  reserves one row.
- **The market as a shot source.** A shot that a sell store lists within the bot's price cap (the
  listing cache: the board's sell listings in every registry town and the stores read in sight,
  a gone listing held `ListingTTL`) backs a weapon of its grade: the gear model values the weapon
  charged (`marketShots`, `shotIn`, docs/items.md section 3). The market errand then buys it there as a supply.
- **Materials** in the buy store: `BuyMarkup` 60-80 % of reference: above the NPC buy-back (50 %),
  so a bot gains by selling there instead of to a merchant, under what the crafter values them at.
- **The workshop's own market buys** (D54): its shortfall materials and recipe targets feed
  `marketWants` as a **workshop tier** after supplies, capped at the planner's value: reference
  price for a material, the capped margin for a recipe scroll; never `MaxOverReference`.
- **Workshop fee** per recipe: `FeePercent` 2 % of the product's reference price, at least
  `FeeMin` 100 adena; a product with no reference price lists at `FeeMin`.

Adena moves only through server deals; a bot-to-bot loop (farmer sells a material at 70 %, buys
the product at 100 %) moves adena between bots and mints nothing.

### 5. Store sessions

**Store generalization (CM4, before any session).** Today `decide` runs `storeRules` whenever the
bot's store type is not 0, and `storeRules` holds only `ruleStore`, which knows the sell store
alone: at `storeIdle` with a store open it holds and can only send the sell quit 0x76
(`rules.go:712-727`, `store.go:137-182`). It has no attack reaction. CM4 gives `storeState` a
**kind** (sell, buy, manufacture) with its own open, list, quit (0x76, 0x93, 0xb3) and expected
store type, a session deadline, and an **attacked** step: on damage or an aggressive target it
quits, stands and hands back to `playRules` (escape and fight-back as usual). The merchant's sell
store becomes the sell kind, behavior unchanged otherwise.

Every session opens at a place the store registry grants (`StoreRegistry.claim`, per-town and
spacing limits), with **one place per town reserved for workshops** within `-stores-per-town`
(Q10) when that flag is at least 2 (with 1 nothing is reserved), so merchant loot stores cannot
starve them. Each session: stand-up settle, open, wait for
the manage list, send title and list, wait for UserInfo with the store type, hold until the
deadline (`SessionMin`-`SessionMax`), an attack, a call (`called()`) or nothing left to do; quit;
stand; release the place. A kind switch waits for the stand-up (`storeStandSettle`).

**Which kind** (the selector, CM8a; each kind registers a has-work predicate). At each session
start, in order: **sell** while it carries unlisted products;
**buy** while a shortfall material it holds a unit of is listable and the adena past the reserve
covers at least one row, or D-grade gear to crystallize while Crystal D is short (section 4); else **workshop** (any recipe in the book). The order counts from the
kind after the last session's and around (#799): never the same kind twice in a row while another
kind has work, and no kind with work waits more than two sessions, so a product no customer buys
(the sell kind's work stays) does not keep the workshop from opening. The server keeps a sell
store's list after it closes and leaves the listed units out of the next manage list's candidates;
a new list replaces it, so the kept rows are candidates again. The session right after a hand-over registration is always a
**workshop** (7.4). A claimed hand-over ends the current session at once (CM18 adds a hand-over check to
`storeRules`, which today reads no board, `rules.go:712-718`) and keeps the bot out of any store
for `HandoverWait` (2 min) or until the trade ends.

#### 5.1 Sell store (products)

The sell kind, fed product rows (`storeRows` gains a product source beside loot), at
`ProductMarkup`, under the session budget `WorkshopBudget` (Q4), up to the sell store limit of
`ExStorageMaxCount`, the list cut so the owner's adena plus every row's price stays within int32
(the server's sell-list cap, `S/privatestore/lists.go:101-108`). Crystal D and C rows list only their spare
units (section 4). One row goes first to a shot customers ask for on the board (section 4, "The
shot row"); a D-grade gear product released to crystallize is never listed. Sold rows are counted from the
inventory as today (`countSold`).

#### 5.2 Buy store (materials)

- Opens with 0x90 and waits for 0xb7; **lists only tradable templates the 0xb7 candidates show** (a
  row the owner holds none of closes the store silently; the candidates include sellable but
  untradable items, which the server refuses with ExceededTheMaximum,
  `S/privatestore/views.go:76-78`, `S/privatestore/lists.go:170-171`), at most the buy store limit of
  `ExStorageMaxCount`, the shortfall's most valuable drop-only materials first. **NPC-sold
  materials are never listed** (Gemstone C, ores): the shop errand buys those.
- Count per row: the shortfall's need; price `BuyMarkup` of reference; **the list's total is cut
  to the adena past the reserve floor** before sending.
- While Crystal D is short, the rows left take D-grade gear to crystallize (section 4, "Crystal D
  supply").
- Closes when the server empties it (store type back to 0), at the deadline, or when the shortfall
  is met and no gear row still buys (re-checked on each InventoryUpdate).

#### 5.3 Workshop (manufacture)

- Opens with action 37 and waits for 0xd8; **lists only recipe ids the server named this session**
  (0xd8 or `RecipeBookItemList`; an unknown id disconnects); up to 20: recipes paired for a
  hand-over customer (7.4) first, then target recipes and their intermediates, then recipes the
  board's demand names, then the rest of the book by product value. Fee per section 4.
- While open it waits seated (MP regenerates). It decodes the crafter-side system messages
  (S2CreatedForS1ForS3Adena and the failure one) to count orders and fees; it sends nothing per
  order.
- Ends at the deadline, after `MPIdle` (5 min) with MP under the cheapest listed recipe's cost and
  no order, or on an attack.

### 6. The market board (process registry)

`StoreRegistry` grows into the **market board**: one per process, one mutex, copies out, released
on bot stop (the stop path that releases store places today).

- **Listings.** Each bot store publishes its kind, owner object id and name, town and position,
  and its rows: sell (item, enchant, count, price), buy (item, count, price, still wanted),
  workshop (recipe, product, fee, the crafter's Create Item and max MP). Updated on open, on each
  counted sale or order, and removed on close; each listing carries its update time.
- **Demand.** Customers publish their gear goal pieces with the most they pay, the recipe each
  would need and the units (1 a piece), and the workshop-made shots their weapons charge
  (`demandShots`, #948; one craft's batch a unit); crafters read it for targets and the workshop
  list.
- **Wants and want claims** (#1054, [demand hunts](demand-hunts.md#dh1-workshop-wants)): each
  workshop publishes the recipe scrolls it hunts and its drop-only shortfall materials, one unit
  each at a price its adena past the workshop tier's floor pays (`publishWants`, every
  `demandGap` on a change); a bot hunting one holds a claim on it, at most twice its units, a find
  marking it found; claims expire unless renewed.
- **Hand-overs** (7.4): customer, crafter, the workshops that may claim, recipe, state, claim expiry.
- **Roster** (#1005): each workshop's entry apart from its store listings: its board town (the
  one it stands in, else the one nearest to it, where its trip home lands), its Create Item level,
  its book's recipes and the recipe scrolls it buys on no sale (one it carries or had its
  registration refused, `rosterSkips`). The workshop keeps it at every rotation decision, in town and hunting,
  and sends it only when it changed (`publishRoster`); the board drops it when the bot stops. A
  scroll sale (7.5) names a workshop from it with no store of it open.
- **Reads.** The board keeps a version counter; a brain copies only when the version moved and
  only where a market, trip, target or hand-over decision runs, never on every tick.
- Only bot stores and bot demand: a player's store is known only when a bot sees it (D53).
- **Wiring.** Built for every preset in `bots ui`; `bots swarm` runs one preset, so it gains
  `-workshops N` (the last N bots play `workshop`, as `-support N` does, `swarm.go`) and builds the
  board whenever a swarm mixes them.
- In memory only, as the craft board; bots in another process do not see it.

### 7. Customers (every other preset)

#### 7.1 Gear from stores

`gearPlan` ranks only `shopGear` today, and every price path reads `Travel.cheapest`: `price()`,
the `cheapest <= 0` skip (`gear.go:786-791,845-849`), `gearPaid` (`supplytrip.go:509-517`),
`buyRows` and `marketRows` (`budget.go:166-172`, `market.go:268-273`), `reaches` and
`worthBefore`. A store-only piece would price at 0.

- **Seen listings.** Store rows are unknown until the owner is clicked. A bot with spare adena past
  the reserve and an Expertise grade with no merchant gear above what it wears **peeks**: it clicks
  a sell store in sight (`sellsToBot`, store type 1) at most once per `PeekGap` (2 min), each owner
  once per `MarketPolicy.Cooldown`, and caches the rows it reads for `ListingTTL` (30 min). Board
  listings are read without a click.
- **Price source.** A per-item price for market pieces: the cheapest live listing (cache or board)
  within `marketCap` (150 % of reference). `price()`, `reaches` and `worthBefore` read it where
  `cheapest` has none. Market pieces stay **out of** `gearPaid`, `planTown` and the shop errand's
  `buyRows`: the goal those read is filtered to merchant pieces before `gearPaid` calls the shared
  `price()` (`supplytrip.go:509-517`), so no supply trip fires for a store-only piece, the shop
  never chases one, and merchant upgrades in other slots go on.
- **Goal.** A market piece joins `gearPlan` and `bestSet` like a merchant one; saving
  (`SaveFrom`, `jumpGoal`) applies. To stop flip-flops a market goal holds until its last listing
  has been gone for `ListingTTL`; a test drives a listing appearing and vanishing.
- The market errand buys it where the listing stands: in sight as today; on the board, a supply
  trip in that town walks to it (legs, frame pacer, `visitClicks`). Choosing a farther town is
  backlog (`planTown` unchanged).

**This step alone lets the Destroyer buy C-grade gear as soon as any bot or player sells it.**

#### 7.2 Selling materials to buy stores

A step of the market errand: a bot carrying junk (what it would sell to a merchant: not kept, not
worn; on the new brain also what is kept for a customer sale no town visit will post, #1674,
[new brain, market](new-brain/market.md), "A buy store and the kept items") that a buy store wants at a price over the NPC buy-back walks there, clicks (0xb8), and sends
one `RequestPrivateStoreSell` with its matching rows at the listed price exactly, counts within
what is still wanted. Buy stores are found on the board, or by peeking a store type 3 in sight
(same `PeekGap`); one request per list the server opened; the owner is cooled down per
`Cooldown`. It runs before the shop errand sells junk to the merchant. A buy store the board lists in
the town the bot stands in, its owner out of sight, is walked to as in 7.1 (legs, frame pacer,
`visitClicks`; the listing replaces a peek), and the sale goes on once the owner is in sight: the
0x96 is built only from the 0xb8 rows the click opened (#811). A farther town only for selling is
backlog.

#### 7.3 Workshop orders

A **known workshop** is a board listing, or a store type 5 in sight that the bot peeked (0xd9,
same `PeekGap` and `Cooldown` as 7.1). A seen player workshop shows its recipes and MP but not its
Create Item, so it counts only for the steps it already lists; Create Item comes from board
listings alone.

A customer whose gear goal piece is a product a known workshop lists, and which no store offers
within its cap, plans the chain with `craftplan` over its own inventory and private warehouse, the
workshop's listed recipes and Create Item:

- the **keep hook** keeps the chain's materials, so its looted materials stop going to merchants;
- base materials a spawned merchant sells are bought on the supply trip (the extra supply hook),
  and the chain's other materials (Crystal D and C among them) join `marketWants` as a **chain tier**
  after the gear tier, at most at reference price;
- when it carries a step's full materials and the fee, it visits the workshop: a board workshop in the
  town the bot stands in, its owner out of sight, is walked to as in 7.1 (legs, frame pacer,
  `visitClicks`; #817; a farther town is backlog, and a workshop only seen in sight has no place to
  walk to); click (0xd9), then
  one 0xb6 per craft, bottom-up, waiting for the outcome messages and 0xda before the next, at
  least `ManufactureDelay` (300 ms) plus 200-400 ms jitter apart; at most `MaxOrders` (40) orders
  per visit, separate from `visitClicks`.
- **MP.** Before each order it reads the crafter's MP from the last 0xd9 or 0xda; under the step's
  cost it waits beside the workshop up to `MPWait` (3 min) for the next 0xda (sent with every
  0xb5, at most one 0xb5 per 10 s), then leaves and cools the crafter down.
- MissingS2S1 re-plans; a reply timeout (5 s) ends the visit; a failed roll is counted and the
  chain re-planned. Crystal D and C come through the chain tier from a workshop's sell store (section 4), or
  the chain waits.
- As built (#793): orders go `craftGap` (500 ms, the craft gate the self crafts use, over
  `ManufactureDelay`) plus 200-400 ms apart, and at least 400 ms after the last 0xda so the
  craft's inventory change is in. A 0xda with no outcome message (a busy, dead or under-levelled
  crafter: ActionFailed or nothing, `craft.MakeFor`) or NotEnoughAdena ends the visit, as does a
  second MissingS2S1 for the same step. The customer's failed roll is message 1150
  (S1FailedToCreateS2ForS3Adena), not 719. The chain's merchant-sold base materials are bought by
  the shop errand in the chain tier, after the gear tier, rather than as Extra supplies in the
  supplies tier, so a chain never starves the bot's own supplies or its gear.
- A customer without the scroll keeps what it loots for the chain but does not change spots for it
  (Q6).
- **Stored materials (#818).** The chain is planned over the private warehouse too, so a town visit
  (a supply trip's arrival) withdraws the stored materials of its next steps through the private
  request queue (1.1) before the workshop visit, as a project's completion does (7.4): each step's
  share, bottom-up, the carried stock and the earlier steps' products used first, a stack's count
  split so a surplus stays stored. It takes the longest run of steps the stock covers in full whose
  fees the adena past the reserve pays and whose materials keep the bot out of the half-speed band
  within the request's row cap; a step the band stops is withdrawn at the next visit after the
  workshop visit ends. Never more than those steps use. The workshop visit waits while the
  withdrawal is due with chain materials stored, queued or running, even when the bot already
  carries a step, so the visit orders the withdrawn steps too; the next open consumes a due
  withdrawal, so one that yields nothing holds orders no longer than that. A recipe project's chain
  stays the project's withdrawal. The weight stash deposits the materials the chain keeps like any
  kept weighted item: the chain is planned over the warehouse, and the withdrawal brings back each
  step's share within the half-speed band, so a surplus the steps do not use never holds the bot
  in the band.

#### 7.4 Recipe projects (non-crafter bots holding a recipe)

D56: a non-crafter bot that gets a recipe scroll by any means (loot, a store, a trade) for an item
it is interested in makes collecting that recipe's ingredients a priority, and keeps the scroll and
the ingredients in the warehouse while it collects.

- **Interest.** A carried recipe scroll starts a **project** when its product is (a) a gear piece
  that would beat what the bot wears at its grade or the next grade's jump (`beats` with the grade
  cap one ahead, as `jumpGoal` plans), or (b) a product whose chain margin at reference prices is
  over `ProjectMinGain` (100000 adena) when no gear piece qualifies. One project at a time; a
  scroll of higher value (gear before margin, then value) replaces it, and the old one's scroll and
  stock fall back to ordinary handling. A project's hold wins over a valuable (Q9, D57): a scroll
  or ingredient of the open project is never offered, listed or stored as a valuable, although D31
  puts a valuable ahead of the clan member's hold.
- **Ingredients.** The project's chain is the recipe graph to base materials (`craftplan`, every
  step's recipe whatever the bot can craft: a workshop crafts it). Its **need** is each base
  material's and intermediate's count; its **stock** is what the bot carries plus its warehouse
  holds of them.
- **Warehouse.** The keep hook keeps the scroll and every needed ingredient (never sold, listed or
  offered). Each town visit queues a private deposit (1.1). The visit belongs to the arrival: it
  still runs after the spot rule has claimed the next spot, and stops only once the bot is back
  at that spot. When the nearest keeper has no private warehouse (a freightman such as Rant in
  Talking Island), the visit marks that keeper and moves on to the next one at once, as the
  valuables' round does. A clan member with a clan crafter on
  the board also keeps them in its **private** warehouse while collecting: the M9 planner takes
  from the shared pool and could use a partial stock for its own chains
  (`internal/craftplan/craftplan.go:139-157`). Only once the stock covers the need does it deposit
  everything to the clan warehouse and post the M9 order for the product (`crafting.md` sections 3
  and 7).
- **Persistence.** A project outlives the session in the bot registry, as the valuables ledger
  does ([`valuables/ledger.md`](valuables/ledger.md) "Across restarts"): recipe, product, start
  time and play time so far, published in `Status` and stored when the run ends. A session
  rebuilds stock from its first warehouse look; a project whose scroll is neither carried nor
  stored ends. `bots swarm` keeps it in memory only: a swarm restart drops the project, and
  its stock falls back to ordinary handling.
- **Priority** while the project is open:
  - spot choice adds the project's drop-only ingredients to the hunt value of section 3
    (`ProjectHuntWeight` 2);
  - **buying waits for a capable workshop**: only once a known workshop (7.3) covers every step does the
    bot buy ingredients: a board listing by Create Item and by listing every step but the project's
    own recipe (the hand-over registers only that one, #831), a seen player workshop only by
    listing every step; until then it hunts
    and keeps what it loots;
  - then the shop errand buys NPC-sold ingredients in a **project tier** between supplies and gear
    (`budget.go` tiers), bounded by `ProjectShare` (50 %) of the adena past the floor, and the
    market errand wants them from sell stores (at most reference price);
  - the bot does not sell needed ingredients to buy stores and skips the gear tier's saving for the
    slot the product fills.
- **Completion.** When stock covers the need, the next town visit withdraws the scroll and the
  ingredients (by steps, bottom-up, when the whole chain would pass the half-speed band), then:
  1. a workshop (board or sight) already listing every step's recipe: order it (7.3);
  2. else a bot workshop on the board whose crafter could register the scroll (Create Item and max
     MP) and whose listing (or the window a click on it read since) lists every other step of the
     chain: **hand it over by trade** (Q8), below. The crafter registers only the handed scroll, so
     a step it does not list could never be ordered after the trade (#831); the board publishes no
     book beyond the listing's rows;
  3. else the project waits complete in the warehouse and re-checks each town visit.
- **Hand-over.** The customer posts a hand-over on the board when it reaches a town, naming the
  board workshops of step 2 as its only claimants: a workshop the post does not name never claims
  it, so the scroll never goes to a crafter whose listing misses a step (#831). Only a named
  workshop **in its town spell in the same town** may claim it (claim TTL 10 min); the claim ends
  the workshop's current session at once (section 5) and it marks itself ready. The customer's
  supply trip holds its return leg while its post waits unclaimed, at most `HandoverPost` (5 min;
  a sale naming a workshop with no listing in the town, `saleRosterTTL`, 7.5),
  and while it is claimed, at most the claim TTL; the workshop holds its own return leg (its town
  spell's end) while it holds a live claim, at most the claim TTL. The
  customer walks to the workshop, sends one trade request and adds the scroll (one row); the
  crafter confirms only after that row arrives and matches the claim (the server refuses an add
  once the partner has confirmed, `S/network/trade.go:234-237`), and the customer confirms last.
  The crafter accepts a trade only from the claimed customer and only that scroll (a **board-keyed
  exemption** to `trade.go:155-161`, where a non-exempt partner may offer adena alone). The crafter registers the scroll (`ruleRecipe`) and
  lists the recipe first in its next session, always a workshop one; the customer then orders as 7.3. A claim or
  wait that expires drops the hand-over to step 3.
  On the new brain a **sale** (a scroll sale, a customer sale) its seller ends leaves the board at once,
  and a customer sale's claim ends after 2 min when its holder is not in sight; its sides ask and stand
  ready only standing still and in range ([new brain, market](new-brain/market.md), #1658).
- **Crafting hand-over (#1020).** A party member whose direct hand-over of crafting items to the
  party's workshop did not settle ([members](parties/members.md)) uses the same board hand-over
  with item rows in place of the scroll: price 0, recipe none, naming that workshop alone, posted
  only in a town where that workshop has a listing. The workshop claims it in its town spell when
  the items are crafting items and keep it under its half-speed band (`takesCraft`). The member adds
  one row an add, and the workshop confirms only once every row is in with no item or count past
  them (`craftTakeStep`). The member confirms last. The workshop has nothing to register, so its
  sessions go on after the trade. The member keeps the items out of every sale, stash and valuables
  round until they are handed, 2 posts went up, or 2 hours passed since the failed trade.
- **Abandon.** A project ends, releasing its scroll and stock to ordinary handling, when its
  product no longer interests the bot (it outgrew it or wears better), after `ProjectMaxAge` (7
  days of play, counted in the registry) without completion, or by a GM command. The stock stays
  where it is; only its keep mark goes.

#### 7.5 Scroll sales (#903)

A bot that is no workshop, and no clan member whose crafters keep every scroll, keeps the recipe
scrolls of a product at `ProjectPolicy.SellGrade` or above (default D, #1003) out of junk: the
product's grade is its `crystal_type`, whatever the product's type, so the Soulshot D and
Spiritshot D recipes' scrolls (20 and 317, which no spawned merchant sells) and the D-grade and up
Elixirs' are kept too, though neither crystallizes. It never sells
them to a merchant, a buy store, a valuables round or the weight stash. The open project's scroll
stays the project's.

On a supply trip's arrival in a board town (within `storeTownRadius` of its gatekeepers, or inside
the town zone of the nearest one, where a Scroll of Escape may land: Gludin's restart points stand
up to about 4,600 from its gatekeepers, #1060) it posts a **sale hand-over** of one such scroll at its
reference price: the first that some workshop of the town may buy, a shot recipe's scroll before
the others and then the lowest template, so a scroll no one there takes never blocks another. It
names the town's workshops whose Create Item level is at most one below the recipe's and that hold none of its recipes: the owners of the town's workshop
listings that list no row of it (every workshop listing carries its Create Item level for this),
and the board's roster entries of the town (section 6, #1005) whose book has none of them, so a
workshop with no store open, out hunting or on the farm path, is named too. A workshop whose
roster entry's book has one of the recipes, or whose entry skips the scroll (it carries one or had
it refused), is named neither by its entry nor by its listing (#1611): a listing carries no book,
so one with a sell or buy store open is left out by its roster entry. A seller of the new brain also
leaves out a roster entry whose book has no place for the recipe, unless it is a new brain's: a
workshop of the new brain names in its skip every scroll it takes no recipe of, and with a full book
it deletes a recipe others know for one it does not skip (#1614, `new-brain/workshop.md`, "A full
book and a known recipe").

A post that names a workshop with no listing in the town waits `saleRosterTTL` (20 min) instead of
`HandoverPost`: long enough for a workshop out hunting to come and claim it. Such a workshop, seeing
a posted sale in its roster town that it would claim, ends its hunting spell at once (`saleCalls`);
the spell's end sends it home on the workshop supply trip (no farm path while the sale is in
reach, `scrollInReach`, and the trip waits `supplyTripGap` after its last), and its town spell
claims the sale at the sessions step. The customer holds in town while the post waits, at most
that window; a named workshop that cannot pay the price or no longer buys the scroll never comes,
and the post goes at its end.

A workshop in its town spell claims the post when it can register the scroll now or at its next
craft level and its adena past the workshop tier's floor pays the price. A workshop whose book holds
no shot recipe tries the town's sales of a shot recipe's scroll before the other posts: a learned
shot recipe starts its Crystal D chain (`crystalDShort`, #981). The hand-over trade
carries the price:
- the crafter adds one adena row of the price first, only while its adena past the floor still pays
  it, and confirms once the scroll is in;
- the customer adds the scroll only once that row is in, and confirms last (#1015).

A scroll the craft reaches now is registered and forces a workshop session, as after a project
hand-over. A scroll one craft level up stays carried until the craft reaches it (`spareScroll`; on the new
brain not one two other workshops know while its page is full, #1614). A buy store
cannot take this role: it lists only templates its owner already carries.

A scroll no workshop of the bot's own town takes goes to a workshop of another board town (#920):
a supply trip a restock or the load started, while no workshop of the town it would reach may buy
any carried sale scroll, goes on by gatekeeper to the board town where a workshop may buy one
whose price is over the fare (the cheapest such fare, within `Travel.MaxPrice`, paid by the adena
past the gear floor; a bot with karma stays), as a gear goal's trip does (docs/items.md section
7). Its arrival posts the sale there, naming that town's workshops. The sale starts no trip of
its own, and the bot is never held in a town where no workshop may buy the scroll: with none
there on arrival nothing is posted. Pacing stays the hand-over's and the supply trip's.

### 8. Pacing and safety

Every new sender and the limit that bounds it:

| Sender | Bound |
| --- | --- |
| 0xb6 order (customer) | Server `ManufactureDelay` 300 ms (silent drop) + 200-400 ms jitter; one in flight; `MaxOrders` per visit; per-crafter cooldown. |
| 0xb5 make info (customer) | One per 10 s while waiting for MP; only beside an open workshop. |
| Peek clicks (customer) | One per `PeekGap` (2 min); each owner once per `Cooldown`; frame pacer. |
| 0x96 sell to a buy store | One per list opened (0xb8); per-owner `Cooldown`. |
| Trade request, add item, confirm (hand-over) | One trade request per claim; one add (the scroll), or one add a row (a crafting hand-over, #1020); one confirm; the claim TTL bounds retries; a crafting hand-over posts at most 2 times within 2 hours. |
| Action 37, 0x90, 0x91, 0x93, 0x94, 0xb1, 0xb2, 0xb3 (workshop) | One session per `SessionMin`; each step waits for its answer or `storeReplyTimeout`; `Retry` after a failed opening. |
| Clicks and legs to stores | The frame pacer, as `ruleMarket`. |

- **Disconnect guard:** 0xb2 carries only recipe ids the server sent this session; 0x91 only
  templates of the 0xb7 candidates; 0x96 only object ids and prices of the 0xb8 rows.
- **CPU:** no new goroutine; the board is read on version change where a decision runs (section 6).
- No offline store: a stopping bot quits its store (a logout closes it on the server anyway).
- Bot-to-bot trade is allowed (D6); stores need no D38 exception (no combat).

### 9. Panel and metrics

The inspect view shows a workshop bot's targets, shortfall, book size, current store kind and the
session's sales, buys, orders and fees, and any bot's open project. Counters:
`market_store_sessions_total{kind}`, `market_orders_total{outcome}`, `market_store_sells_total`,
`market_peeks_total`. A board page is backlog.

Built (CM19): the inspect answer carries `workshop` for a bot that plays the workshop (the ten best
targets with their value and whether the recipe is learned, the shortfall the buy store lists, the
book's recipes and places per page, the opening or open store's kind (`sell`, `products`, `buy`,
`manufacture`) with the adena it has brought in so far, and the session's totals: sales, buys and
their cost, orders and fees, counted as each store closes except the orders) and `project` for any
bot with an open project (product, age against `MaxAge`, each item of its chain with the units it
needs and the units carried and stored). The counters fold into the metrics snapshot with every
label present: `market_store_sessions_total{kind=sell|buy|manufacture}` when the server shows a
store open (a sell store of products is `sell`), `market_orders_total{outcome=made|failed|missing|
no_adena|no_mp|silent}` for the orders the bot places as a customer, at the order's `0xda`,
`market_store_sells_total` per listed row of a closed sell store that sold units, and
`market_peeks_total` per peek visit started. A workshop's own orders show in the inspect view, not
in `market_orders_total`, so two bots of ours on both sides of an order count it once.

The workshop part also shows the book's state (#901): `farms` while the workshop is on the farm
path (section 1), and for each target not learned its missing scroll by name with its sources, the
monsters whose DROP or SPOIL categories name it, from the datapack (name, level and the chance in
percent a kill, category × drop chance; six at most, the likeliest first). The panel's inspect
renders them in a "Workshop" section: the book ("empty" with no recipe) and one row per missing
scroll.

The board itself shows at `GET /api/market`, and the workshop part adds each target's
`recipe_worth` and the workshop's hunt wants and hunt targets (DH2,
[demand hunts](demand-hunts.md#dh2-the-panel-and-metrics)).

## Owner questions

All answered **as recommended** (owner, 2026-11-29, D57); the design above already assumes each
recommended answer.

1. **Preset.** *Answered: as recommended.* A new `workshop` preset (recommended), or a mode of `crafter` that plays the
   independent cycle while clanless? The new preset keeps D20 (a clanless `crafter` joins any
   clan) intact.
2. **Rotation.** *Answered: as recommended.* Hunting spells 30-60 min and town spells 20-40 min (recommended; longer than D44's
   10-20 min town spells because store sessions run in them)?
3. **Prices.** *Answered: as recommended.* Products 90-120 % of reference, buy store 60-80 %, workshop fee 2 % (min 100), the
   workshop's own market buys at most at reference (recommended)?
4. **Budget.** *Answered: as recommended.* The merchant's `-store-budget` (50000 per session) caps loot sales. A separate
   `-workshop-budget` for product sales, default 5000000 per session (recommended: one C-grade
   piece is worth hundreds of thousands to millions)?
5. **Spare recipe scrolls.** *Answered: as recommended.* Sell the ones the workshop cannot register (recommended), or keep
   them?
6. **Customers without a scroll.** *Answered: as recommended.* A recipe project hunts its drop-only parts (D56). Should a
   customer without the scroll, whose gear goal a workshop lists, hunt its chain's parts too, or
   only keep what it loots (recommended)?
7. **Grades above C.** *Answered: as recommended.* Targets are whatever Create Item reaches (B-grade at 7, A at 8, S at 9)
   (recommended), or C only?
8. **Recipe hand-over.** *Answered: as recommended.* A recipe holder with no workshop listing the recipe trades the scroll to a
   bot workshop paired through the board, which registers and lists it (recommended); or it sells
   the scroll to the crafter at reference price; or it only waits for a workshop that already lists
   it?
9. **Project or valuable.** *Answered: as recommended.* A recipe scroll that starts a project may also score as a valuable
   (D31), which a merchant would sell in rounds. Should the project hold win (recommended: the bot
   wants the product), or the valuable?
10. **Store places.** *Answered: as recommended.* Reserve one of each town's `-stores-per-town` places for workshops
    (recommended), or let workshops compete with merchant loot stores?
11. **Project defaults.** *Answered: as recommended.* One project at a time, `ProjectShare` 50 % of spare adena, hunt weight 2,
    buying only once a capable workshop is known, abandoned after 7 days of play or when the product
    stops being an upgrade (recommended)?

## Implementation issues (M15, epic #778)

| PR | Scope | Depends on |
| --- | --- | --- |
| CM1 #779 | **Gear from stores** (7.1): peeks and the listing cache, the per-item price source, market pieces in `gearPlan` and `bestSet` but out of `gearPaid`/`planTown`/`buyRows`, the flip-flop hold; buying in sight. The Destroyer buys C-grade from any store. | - |
| CM2 #780 | botwire: workshop codecs (client 0xb1, 0xb2, 0xb3, 0xb5, 0xb6; server 0xd8, 0xd9, 0xda, 0xdb) with recorded fixtures; the order system messages; action 37 through `RequestActionUse`. | - |
| CM3 #781 | botwire: buy store codecs (client 0x90, 0x91, 0x93, 0x94, 0x96; server 0xb7, 0xb8, 0xb9) and `ExStorageMaxCount`, with fixtures; the limits in the world model. | - |
| CM4 #782 | Store generalization (section 5): a per-kind table in `storeState` and `ruleStore`, session deadline, attack step; the merchant's sell store as the sell kind (CM11 and CM12 fill the other kinds). | - |
| CM5 #783 | Private request queue (1.1) replacing `privateWant`, with its order; valuables (marks on start, roll back on drop, D33 deadline kept) and the weight stash moved onto it. | - |
| CM6 #784 | Market board (section 6): listings, demand, hand-overs, version counter, lifecycle release; `bots ui` wiring and `swarm -workshops N`; the reserved workshop place. | - |
| CM7 #785 | `craftplan` own-stock mode, targets and shortfall (section 2). | - |
| CM8a #786 | `workshop` preset skeleton: no clan, valuables off, rotation without hops and its supply-trip cause, look and stock through the queue, targets, keep hook, the session selector with a predicate per kind (sections 1, 2, 5). | CM5, CM7 |
| CM8b #787 | Own-stock craft driver reusing the `crafter_make.go` loop (the clan cycle needs the board and a clan, `crafter.go:217-219,262-276`), and crystallizing from own stock. | CM8a |
| CM9 #788 | Hunt value in spot choice: a per-NPC drop index on `TravelMap` beside `indexKillValues` (`earn.go:17-45`), DROP categories, category × drop × mean count (section 3). | CM8a |
| CM10 #789 | Workshop sell sessions for products and Crystal C, published on the board (5.1). Amended by #892: Crystal D too (#776 owner question 4). | CM4, CM6, CM8b |
| CM11 #790 | Workshop manufacture sessions, the manufacture kind (5.3). | CM2, CM4, CM6, CM8a |
| CM12 #791 | Workshop buy sessions, the buy kind, tradable templates only, one unit kept per listable material (5.2). | CM3, CM4, CM6, CM8a |
| CM13 #792 | Customers sell junk to buy stores, board and peek (7.2). | CM1, CM3, CM6 |
| CM14 #793 | Customers order at workshops: peeks at type 5, chain plan, keep hook, chain tier in `marketWants`, visit, MP wait, order cap (7.3). | CM1, CM2, CM6, CM7 |
| CM15 #794 | Board-listed stores on supply trips; the workshop tier in `marketWants` at the planner's value (7.1, D54). | CM1, CM6, CM8a |
| CM16 #795 | Recipe projects: interest, need and stock, keep hook, private deposits through the queue, clan deposit only when complete, registry persistence, abandon (7.4). | CM5, CM7 |
| CM17 #796 | Project priority: buying gated on a capable workshop, project tier in the shop and market errands, project hunt weight. | CM6, CM9, CM14, CM16 |
| CM18 #797 | Project completion: withdraw by steps, workshop order, the board-paired hand-over with the crafter's trade exemption, the hand-over check in `storeRules`, both sides' held return legs. | CM11, CM14, CM16 |
| CM19 #798 | Panel inspect and metrics (section 9). | CM10-CM12, CM16 |
| CM20 #799 | e2e, in one process with farmer and workshop bots: a GM-seeded workshop (recipe, materials) sells, buys and crafts for a customer; a customer buys a C-grade piece from a bot sell store and wears it; a farmer given a recipe scroll deposits it, collects GM-seeded ingredients, hands the scroll over and gets the product. | CM10-CM14, CM18 |
| #981 | Crystal D from D-grade gear spawned merchants sell, bought on the shop errand's workshop tier and crystallized (section 4, "Crystal D supply"). | #948 |
| #982 | Crystal C through list 1001: the Warsmith's stock floor, a sword pair exchanged at a blacksmith and the dual crystallized (section 4, "Crystal C supply"). | #887, #889, #981 |

## Gaps

- **Gear multisells** (the D-weapon upgrade with D crystals and adena, `D/multisell/1001.xml`; the
  crystal and quest-item exchanges) are another C-grade source the bots do not use. Not in this
  plan: #776 (M8).
- **No offline store** on the server: not needed here (bots stay online while their store runs),
  so not filed as a server gap.
- **Recipe scrolls are on no spawned NPC's list**: the datapack's choice, not a server gap; the
  hunt and the stores are this plan's answer.
- **Spoil sources** of recipes and parts count in the hunt of a bot that spoils (section 3), by
  the chance its Spoil casts of the fight land: Spoil level 1 for the workshop line, which seldom lands past level
  40. A spoiler persona feeding buy stores is backlog.
- Crystal C (140 per Full Plate) comes only from crystallizing C-grade gear, and Crystal D (one per
  Soulshot D craft) only from D-grade gear; throughput stays low until enough graded gear
  circulates. That is the economy, not a defect. The workshop widens the Crystal D side with its
  aged D products and the fighters' replaced D gear its buy store takes (section 4, #948).
