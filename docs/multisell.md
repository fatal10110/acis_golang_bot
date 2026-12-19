# NPC multisells as a gear source

Status: **approved** by the owner on 2026-11-30 (#776 comment): all six
[owner questions](#owner-questions) answered as recommended, recorded as decision D58 in
[`plan.md`](plan.md). The [implementation issues](#implementation-issues-m8-epic-166) are #886-#891.

## Why

A level 40 Destroyer (live bot `RizaBot`, 2026-11-29) wears full D-grade with Expertise C and holds
273 M adena. The gear errand buys only what NPC buylists sell (`shopPool`,
`internal/botclient/gear_sets.go:332`; `piecePrice`, `internal/botclient/market_listing.go:167`),
and no spawned merchant sells a C-grade weapon or armor piece ([`crafter-market.md`](crafter-market.md),
"Why"). The M15 crafter market makes stores a C-grade source. This plan covers the other NPC route:
**multisell exchanges** that a bot can open, pay for and repeat.

The survey also found a gap the issue did not name: **no spawned merchant sells any dual sword
(weapon type `DUAL`), D-grade or C-grade.** The DUAL classes (Gladiator 2, Bladedancer 34, Duelist
88, Spectral Dancer 107; `internal/botclient/gear.go:232`) list only `DUAL`, so the gear errand
never buys them a weapon at all. Multisells are the only NPC source of dual swords.

Scope: NPC multisells only. Stores and crafting are M15 (#778,
[`crafter-market.md`](crafter-market.md)). No server change.

**Paths.** `S/` is `internal/gameserver/` of the server repository
([fatal10110/acis_golang](https://github.com/fatal10110/acis_golang)); `D/` is the datapack copy
the bots load (`aCis_datapack/data/xml`), `H/` its html (`aCis_datapack/data/html`). Bot paths are
relative to this repository. The datapack numbers below were computed by a script over `D/`
(`multisell/*.xml`, `spawnlist/*.xml`, `buyLists.xml`, `items/*.xml`); "spawned" means an
`npcmaker` without an `event` attribute places the NPC.

## Corrections to the issue

| Issue text | Datapack | Evidence |
| --- | --- | --- |
| `1001.xml`: "a D weapon plus D crystals plus adena gives a C weapon (Stormbringer from Shamshir)" | 1001 is **Blacksmith Dual Sword**: **two** one-handed weapons (a pair or one twice) plus Crystal D give a **dual sword** (25 D, 35 C). Stormbringer and Shamshir are C-grade *ingredients* of C duals. The adena is a tax ingredient on a list that applies no tax, so **it costs nothing** on this server. | `D/multisell/1001.xml`; `S/model/multisell/multisell.go:106-130,205-212`; `S/data/xml/multisell.go:76` |
| `3173xxxxx`-`3182xxxxx`: "quest-item exchanges (Angel's Soul, Egg of Earth)" | They are the Adventure Guildsman **Life Crystal** lists (Skull of the Dead, Dragon's Heart, Egg of Earth, Nucleus of Life, Angel's Soul, ids 8158-8171). No buylist sells those; only raid bosses drop them. The guildsmen are spawned (49 of the 53 ids on 317325001/2; all on the town lists). | `D/multisell/317325001.xml`, `318055002.xml`; `D/npcs/25000-25999.xml` |
| `310922001`, `3112625xx`: "Ancient Adena exchanges" | 310922001 (Black Marketeer of Mammon, spawned) **removes a weapon's SA** for Ancient Adena: the ingredient is the SA weapon, so it makes no new gear. 3112625xx belong to the Blacksmith of Mammon (31126), placed only by Seven Signs seal events. | `D/multisell/310922001.xml`; `D/spawnlist/18_10.xml`, `24_20.xml`; `S/data/manager/npcs_makers.go:31-33` |

## Server behavior this rests on

| Fact | Evidence |
| --- | --- |
| An html link `bypass -h npc_%objectId%_multisell <list>` opens list `<list>` at that NPC. A merchant also answers `Multisell`, `Exc_Multisell` (inventory-only) and `Newbie_Exc_Multisell` (low-level newbies only). | `S/model/actor/npc/folk_bypass.go:473-474,679-696` |
| `Multisell_Shadow` answers a page by the talker's level: under 40 a text-only page, 40-45 `shadow_item_mi_c.htm` (list 319463001), 46-51 `shadow_item_hi_c.htm` (319463002), 52 and up `shadow_item_b.htm` (319463003). | `S/model/actor/npc/folk_bypass.go:697-708`; `H/common/shadow_item_*.htm` |
| A list's **wire id** is not its file name number: it is the 31-polynomial string hash of the file name without `.xml` (int32 wraparound), e.g. `"500"` -> 52469, `"1001"` -> 1507424, `"319463001"` -> -1899248645, `"300974001"` -> 1399408846. The html bypass `multisell <name>` sends the name; `MultiSellList` carries the hash and `MultiSellChoose` must send it back. | `S/data/xml/multisell.go:71`; `S/multisell/multisell.go:72,213-214`; `S/network/serverpackets/multisell.go:25`; `internal/commons/legacyhash.go:20` (server repository) |
| Opening sends the `MultiSellList` pages (0xd0) and remembers the list as the one shown. An unknown list, or an NPC the list does not name, opens nothing (an empty NPC list allows any NPC). | `S/network/multisell.go:16-28`; `S/multisell/multisell.go:68-80`; `S/model/multisell/multisell.go:221` |
| Prices as shown: every adena ingredient of an entry is merged into one adena ingredient at the end. A **tax ingredient** adds its count times the castle tax rate of the NPC's castle, rounded half up, and only on a list with `applyTaxes="true"`; elsewhere it adds 0. The castle collects the tax. | `S/model/multisell/multisell.go:106-130,205-212`; `S/network/multisell.go:17,92-94` |
| `MultiSellChoose` (0xa7: list id, entry id 1-based, amount) is rate-gated by `MultisellDelay` (100 ms default). A choice inside the window drops the shown list **without a word**, so every later choice is silent too. | `S/network/client_ingame.go:217-228`; `S/network/multisell.go:30-44` |
| `Choose` also drops the list silently on: amount below 1 or above 9999, a list id other than the shown one, an entry out of range, no NPC selected, an NPC the list does not name, the NPC out of interaction reach, or amount above 1 for a non-stackable product. Weight, slots and missing ingredients answer system messages; success answers "Successfully traded" with the consumed and earned items. | `S/multisell/multisell.go:24,213-305` |
| Ingredients are taken only from **unworn** items, the lowest enchant first; products come unenchanted. | `S/multisell/multisell.go:360-420` |
| Shadow items: their mana (minutes) decays one second per second **only while equipped**; every equip after the first costs 60 s more; at 0 the item is unequipped and destroyed. Thresholds warn at 10, 5 and 1 minutes left. The client sees the mana in minutes. Shadow items can never be crystallized. | `S/task/shadowitem.go:40-49,73-83,125-150`; `S/network/serverpackets/itemlist.go:61`; `S/network/serverpackets/inventoryupdate.go:40-42`; `S/model/item/crystal.go:103` |
| Crystallize: level 1 (Artisan, 20) reaches D, level 2 (Warsmith, 40) reaches C. | `internal/botclient/crystallize.go` (`skillCrystallize`), `S/model/item/crystal.go` (`CanCrystallize`) |

No server gap was found: every behavior a source below needs is ported.

### Datapack survey

85 lists in `D/multisell/`. Only these can give a bot a weapon or armor piece; the rest exchange
teleport, fishing, pet, newbie, quest-reward or manor goods (002, 003, 009, 010, 101, 102, 426,
500, 999-1004, 6281-6282, 7834, 7897, 31522, 313750001-313880001, 320540001, 350980001-9).

| List | NPC (spawned?) | Products | Ingredients | Verdict |
| --- | --- | --- | --- | --- |
| **319463001-3** Buy Shadow Weapons | 13 merchants on the list, all spawned; 11 link `Multisell_Shadow` from their page: Giran 30084/30085 (`D/spawnlist/22_22.xml:248-249`, `H/merchant/30084.htm:5`), Aden 30837, Heine 30890/30891, Goddard 31256/31257, Rune 31300/31301, Schuttgart 31945/31946. Oren 30178 and Hunters Village 30684 are listed but their pages do not link it. | 001: 9 C weapons; 002: 19 C; 003: 19 C + 10 B. Every weapon type, magic ones included. Mana 300 minutes. | Adena only: 87,600 (84,500 for ten of the 002/003 C weapons, 102,235 Stormbringer, 93,500 each B), `applyTaxes="true"`, so ×(1 + castle tax). | **Reachable, adena only.** Not sellable, not tradable, not droppable (`D/items/8800-8899.xml`), template price 0. |
| **1001** Blacksmith Dual Sword | 15 blacksmiths, all spawned (Altran 30283 Talking Island, Brunon 30526 and others); trainer page `H/trainer/30526.htm:3` links `common/duals_01.htm`, whose line 11 opens 1001. | 25 D, 35 C dual swords. | Two one-handed weapons + Crystal D (54-954); the adena is a tax ingredient on an untaxed list, so 0. | **Reachable** for a bot holding two weapons and the crystals. |
| **300974001** Galladucci (Giran luxury shop) | 30097, spawned (`22_22.xml:476`, `H/merchant/30097.htm:5`). | 15 C weapons, one or two per weapon type, no dual. | Crystal C 573 + D 2,865 (reference 2.29 M items) or C 1,075 + D 5,375 (4.30 M items). No adena. | Reachable only with crystals in bulk. |
| **300984001** Alexandria (Giran luxury shop) | 30098, spawned (`22_22.xml:477`, `H/merchant/30098.htm:5`). | 23 C armor pieces, jewels and shields. | Crystal C 26-360 + D 130-1,800 (Composite Armor: 360 + 1,800). | As above. |
| 306893001-3 Shadow Weapon Exchange | 90 NPCs, spawned. | D and C shadow weapons. | Exchange coupons 8869/8870 (quest rewards). | No coupon source. |
| 317325001, 317885009-318375005 Life Crystals | Adventure Guildsmen, spawned. | C and B weapons and armor. | Life Crystals 8158-8171, raid-boss drops only. | Out: no farmable source. |
| 507-509 Coins of Magic | 30232, spawned. | 12 C items. | Quest 336 coins. | Out: quest items. |
| 1005 SA, 1002/1003 Unseal/Reseal B | Blacksmiths, spawned. | SA or unsealed versions of a held weapon or armor. | The held item plus gemstones or soul crystals. | Not a source of new gear. |
| 306781001, 308461001 Helton, Wilbert | Spawned. | B duals. | C swords + stamps or Stone of Purity. | B-grade, later. |
| 310922001 Black Marketeer of Mammon | 31092, spawned at 11 places. | Plain C/B/A weapons. | The same weapon with an SA + Ancient Adena. | Not a source. |
| 311262511 Blacksmith of Mammon, Weapon Upgrade | 31126, **seal-event spawn only** (`D/spawnlist/18_10.xml`, `24_20.xml`). | C weapons from D (e.g. Claymore → Flamberge). | One weapon + 588,000 Ancient Adena. | Out: conditional spawn and Ancient Adena in bulk. |
| 350980001-9 Castle Blacksmith | 35098 etc., spawned; `H/castleblacksmith/` has a refusal page for outsiders. | Materials, crystals B, scrolls. | Manor crops + adena. | Out: no gear; manor crops. |

### Ingredient sources

| Ingredient | Sources a bot has | Evidence |
| --- | --- | --- |
| Adena | Farming. | - |
| One-handed D weapons for 1001 | Spawned weaponsmiths sell Saber (449,900), Bastard Sword and Artisan's Sword (708,400), Crimson Sword and Elven Sword (1,063,700), Sword of Revolution (1,540,000). Spinebone Sword, Knight's Sword and Elven Long Sword are on no spawned list. | `D/buyLists.xml` |
| C weapons for the C×C duals of 1001 | None from merchants; M15 stores or drops. | `D/buyLists.xml` |
| Crystal D (1458) | No spawned seller (list 5720 is the unspawned Sales Cat 31075, 300534 the GM shop) and no monster drops it. Only crystallizing D gear: buying D gear at merchants and crystallizing costs about 605 adena per crystal (Brigandine Gaiters 205,700 → 340); crystallizing a looted D piece gives up its NPC sale, at best about 275 adena per crystal. Only an Artisan or Warsmith crystallizes. | `D/buyLists.xml`; `D/npcs/*.xml`; `internal/botclient/crystallize.go` |
| Crystal C (1459) | No spawned seller and no merchant-sold C gear: only crystallizing looted C gear (Warsmith), about 1,250 adena of forgone sale per crystal. Or a C dual of 1001 made from merchant D swords and crystallized, about 2,755 adena a crystal with its Crystal D (#982). M15 sells it from workshops (CM10 #789). | [`crafter-market.md`](crafter-market.md) "Datapack facts", "Gaps" |

Worked prices, as a bot would pay them:

- **Crimson Sword × Crimson Sword** (C dual 2551, reference 1.96 M): 2 × 1,063,700 + 54 Crystal D
  (about 33,000) ≈ 2.16 M. The cheapest C dual from merchant-sold weapons; Crimson × Elven Sword
  (2552) and Elven × Elven (2555) cost the same.
- **Saber × Saber** (D dual 2516): 2 × 449,900 + 145 Crystal D (about 88,000) ≈ 0.99 M.
- **Flamberge** at Galladucci: 573 C (about 716,000) + 2,865 D (about 1.73 M) ≈ 2.45 M of crystals
  for a 2.29 M reference weapon: no bargain, and the crystals are the hard part.
- **Shadow Pa'agrian Sword** (C, 46-51): 84,500 × (1 + tax) per 300 minutes worn, about 17,000
  adena per hour of play at no tax.

What the sources give the motivating Destroyer (class 46, `BIGBLUNT`, `BIGSWORD`; `gear.go:234`):
at 40-45 nothing (list 319463001's only two-handed blunt, Cursed Staff, is magic); at 46-51 the
shadow Pa'agrian Sword; from 52 also the shadow Great Sword (B, needs Expertise B). 1001 never
serves it. The luxury list's Flamberge serves it only with crystals.

## Design

### 1. Sources, in order

1. **Shadow weapons** (319463001-3): adena only, spawned merchants in seven towns, the level band
   picks the list. They expire, so they are a **stop-gap** for a weapon slot no permanent upgrade
   fills: bought only when the gear plan has no affordable or within-reach permanent weapon upgrade
   (section 3).
2. **Dual-sword upgrade** (1001): for the DUAL classes only, the permanent dual sword the gear
   errand cannot buy otherwise. Needs two one-handed weapons (merchant-bought) and Crystal D.
3. **Luxury crystal lists** (300974001, 300984001): only once Crystal C and D have a market price
   (M15), as one more priced source beside merchants and stores.

Out of scope: Mammon, Life Crystal, coupon, quest-coin and castle lists (no farmable ingredient,
conditional spawn, or no gear product).

### 2. Index (datapack, offline)

`internal/datapack` gains a multisell reader: list name (the file name without `.xml`, what the
html bypass `multisell <name>` sends), wire id (the string hash of that name, section "Server
behavior this rests on"; the bot's own copy of the hash, tested on the fixed vectors there), `applyTaxes`, NPC
ids, and entries (products, ingredients with `isTaxIngredient`). `TravelMap` indexes, per product template,
its **multisell sources**: list, entry index, ingredients, and the spawned NPCs whose page reaches
the list. Reachability is read from the html, as the bot plays it: a list counts only when a page
of a spawned NPC links it (`multisell <id>` directly, `Link common/duals_01.htm` then `multisell
1001`, or `Multisell_Shadow` with the level band of `folk_bypass.go:697-708`). An unspawned NPC or a
page without the link never counts (the Oren and Hunters Village merchants of 319463xxx, the
seal-event Mammon blacksmith).

MS1 (#886) reads the first chat page from the NPC type's html folder as `npc/folk_chat.go` does
(`merchant/`, `trainer/`, `fisherman/`, `adventurer_guildsman/`, and `default/` for the `Folk`
blacksmiths), follows `Chat <n>`, `Link <path>` and a merchant's `Multisell_Shadow` up to three pages
deep, and records per NPC the dialog commands to send and the level band. The inventory-only and
newbie commands (`exc_multisell`, `Exc_Multisell`, `Newbie_Exc_Multisell`) do not count, nor do the
types whose first page is game state (Seven Signs priests, castle NPCs). The wire id is
`botwire.MultiSellListID` (#882).

The offline index plans; the trip trusts only the received `MultiSellList` (section 5).

### 3. Price model

A source's price is the value of its ingredients for one product:

- adena at face value, times (1 + the NPC castle's tax rate) on a taxed list; the plan assumes the
  highest tax rate the bot saw at that NPC, else no tax, and the trip re-checks the shown price;
- a weapon or armor ingredient at `piecePrice` (merchants' cheapest, else the market price);
- Crystal D or C: held crystals at their opportunity cost (section "Ingredient sources"), missing
  ones at their market price (M15 listings, `marketPrice`); with neither, the source is
  **unpriced** and never planned.

`piecePrice` gains the multisell price as a third source: a piece's price is the lowest of the
merchants' cheapest, its market price and its cheapest priced multisell source. `storeOnly` stays
"no merchant sells it"; a multisell-only piece is marked so the shop errand routes it to the
multisell trip, not a buylist.

A **shadow weapon** is not a piece the planner ranks against permanent gear: it is a rental. The
gear errand may rent one when (a) the class wields its type (`GearClass.Weapons`, magic kinds as
`kind/MAGIC`), (b) it beats the worn weapon, and (c) the weapon slot has no permanent upgrade that
is affordable or within reach. Its price is the shown adena per 300 minutes; it never makes the bot
save. At most one shadow weapon is held, and it is never unequipped while worn except for a
permanent upgrade (each re-equip costs a minute).

- **The replaced weapon is kept.** At 0 mana the server unequips and destroys the shadow weapon
  (`S/task/shadowitem.go`), so the bot must not be left weaponless. While a rental is worn, the
  permanent weapon it replaced stays in the **keep set** (never junk: the junk rule would otherwise
  sell it, since it no longer beats what is worn), and the bot re-equips it as soon as the shadow
  weapon disappears from the inventory.
- **Renewal is decided at the errand visit**, not in the field: the bot renews when the mana left
  (`ManaLeft`, minutes, decoded in `internal/botwire/items.go:77`) is under the expected time until
  its next errand visit, else lets the rental run out and falls back to the kept weapon.
- **As built (MS3, `internal/botclient/shadow.go`).** `GearPolicy.Shadow` (on) and
  `GearPolicy.ShadowRenew` (120 minutes, the expected time to the next visit) are persona
  defaults. The kept weapon is the best carried permanent weapon the gear errand would wear in an
  empty weapon slot; while a shadow weapon is worn, permanent weapons are weighed against it, so
  the gear plan still ranks permanent upgrades. A permanent weapon that beats the shadow weapon
  itself puts it away; one that beats only the kept weapon waits for the expiry. A renewal is
  bought at the visit and carried unworn (its mana does not tick) until the worn one expires, so
  at most one live shadow weapon is held besides a worn one due for renewal. The server sends no
  mana update while it ticks, so the bot counts the minutes worn since the last `ManaLeft` it was
  sent. The rental visits a merchant within `Shop.Reach`. With no gear goal paid and none there,
  a farmer holding no live shadow weapon whose rental is due takes a supply trip (`causeGear`) to
  the town renting at its level whose gatekeepers take it there for the least adena, the fare paid
  on top of the rental from the adena past the gear floor (`rentalTown`, #913). A renewal sends no
  trip, nor does a rental resting after a visit that rented nothing (`shadowRest`, read on the
  brain's clock) or whose merchants are shunned.

### 4. Fit with the shop errand's tiers and M15

- **Tier.** A multisell piece is a candidate of tier 4, the **gear goal** ([`items.md`](items.md)
  section 5): it may be the next upgrade and the bot saves for it like any other. A shadow rental
  is bought in tier 4 too, but only from the adena past the tier's floor and never saved for.
- **Keep.** While a plan holds a 1001 entry, its two weapons and its Crystal D are in the **keep
  set** (`items.md` section 5, keep hook): never sold as junk, listed or offered, and never worn
  (the server takes only unworn ingredients; a DUAL class does not wear one-handed swords anyway).
- **Order of a visit.** The supplies tier first, then the gear tier buys the ingredients at
  merchants, then the multisell trip. One multisell trip per errand visit.
- **Shadow weapons and junk.** They cannot be sold, traded, dropped or crystallized, and the
  valuables already skip them (`internal/botclient/valuables.go:351`, `indexShadows`). The junk
  rule must skip them too; an expired one simply disappears, and the kept permanent weapon goes
  back on (section 3).
- **M15.** Crystal D and C come from the market (customers' market errand, CM1 #779, priced by
  `marketPrice`) and from crafter bots that crystallize (CM8b #787 crystallizes own stock, CM10 #789
  sells Crystal C, #892 adds Crystal D to the workshop's sell sessions). A C piece both a store
  lists and a multisell makes is bought where it is cheaper.
- **As built (MS4, `internal/botclient/dual.go`, now `exchange.go`).** For a class whose `GearClass.Weapons` lists
  `DUAL`, with `GearPolicy.Buy` and `Equip` (no flag of its own), the dual swords of 1001
  (`TravelMap.dualGear`) join the pieces the gear plan ranks. `pieceCost` prices one at the adena
  its cheapest row still takes: carried unworn weapons count for nothing, carried Crystal D at its
  opportunity cost (MS5 below), a missing weapon at a spawned merchant's base price, missing
  Crystal D at its market price; a missing weapon no spawned merchant sells (the C one-handers) or
  missing crystals no store lists leave the row unpriced, so it is never planned. A store listing
  the dual for less wins (`viaDual`). The market errand buys the missing Crystal D first, once the
  adena past the gear floor pays the whole row; the gear tier then buys the weapons at merchants,
  all in one visit or none (`dualWants`); the supply trip's goal is those weapons
  (`merchantGoal`). The planned row's weapons and Crystal D are in the keep set (`dualKeeps`).
  With every ingredient carried, the rule 9 errand `exchange` (named `dual` in MS4) visits a blacksmith within
  `Shop.Reach`, follows `Link common/duals_01.htm` and `multisell 1001`, and chooses the row by
  product and ingredients, refusing more Crystal D than planned or adena past the gear floor. A
  refusal, a second silent drop or a list without the row refuses the row for the brain's life,
  like `gear.refused`.
- **As built (MS5, #890, `internal/botclient/exchange.go`).** The 1001 offer became an
  exchange offer covering list 1001 and the luxury lists 300974001/300984001
  (`TravelMap.luxuryGear`, ranked for every class with `GearPolicy.Buy` and `Equip`, a piece no
  merchant sells nor store lists). A row's price splits in two: the **adena it still takes**
  (`spend`: missing gear at a spawned merchant's cheapest base price, else at its market price;
  missing Crystal D and C at their market price; the row's adena) and its **plan price** (`cost`:
  `spend` plus every carried crystal it takes at its opportunity cost). The opportunity cost of a
  carried crystal is the sale the bot gives up, the higher of its market price and a merchant's
  price, half the reference price (650 for D, 3,000 for C: 325 and 1,500; the server's
  `inventory/sell.go`). A missing gear piece or crystal with no price leaves the row unpriced:
  no price, no plan. `pieceCost` and `viaExchange` weigh `cost`; every adena test (the market
  errand's, the gear tier's, the trip's readiness, the shadow rental's `weaponNear` through
  `pieceSpend`) weighs `spend`. The market errand buys the missing crystals and the gear no spawned
  merchant sells (the C one-handers of the C×C duals) first, once the adena past the gear floor
  pays the whole row; the gear tier then buys the merchants' gear. The keep set holds the planned
  row's gear and both crystals; the trip matches the row by product and ingredients and refuses
  more Crystal D or C than planned. The errand reaches a list's NPC within `Shop.Reach`. With
  none there, no gear goal paid and no rental due, a ready exchange (`exchangeReady`) takes a
  supply trip to the town of an NPC opening its list (the luxury shop is in Giran alone, list
  1001's blacksmiths in most towns) whose gatekeepers take the bot there for the least adena, the
  fare paid from the adena past the gear floor (`exchangeTown`, #925); none while the exchange
  rests.
- **1001 as a crystal source (#982).** A Warsmith's workshop (no DUAL class, so `dualsOn` is off
  for it) short of Crystal C plans one row of 1001 as a batch (`crystalExchange`,
  [`crafter-market.md`](crafter-market.md) section 4, "Crystal C supply"): the C dual cheapest
  per Crystal C (its Crystal D counted at about 605 a crystal) from two D swords spawned merchants
  sell and Crystal D, crystallized at its next
  craft step rather than worn. It runs through the same planned exchange: `exchangeWants` buys the
  swords, the keep set holds them and the crystals, `exchangeReady` waits for every ingredient,
  the crystals too, carried unworn, and the errand and trip are unchanged. Its Crystal D comes
  from the workshop's own sources, never a store.
- **As built (MS6, #891, `internal/e2e/multisell_live_test.go`).** Two live scenarios on the
  shared stack, inside the harness GM scope (no new command). `TestLiveShadowRental`: a level 46
  Human Fighter wearing a Short Sword, given Expertise C and 150,000 adena, recalled in front of
  Graham (30084), rents a C shadow weapon from list 319463002 and wears it; the Short Sword stays
  carried. Its gear buys are off, so the seeded adena goes to the rental alone (`weaponNear` is the
  unit tests'). `TestLiveDualExchange`: a level 46 Gladiator given Expertise C, 54 Crystal D and,
  after its class change, two Crimson Swords, recalled in front of Giran's blacksmiths (Pushkin
  30300, Rupio 30471), exchanges them for Crimson Sword*Crimson Sword (2551) from list 1001 and
  wears it; its shadow rental is off. Each choice runs under a refusal check on `MultiSellChoose`
  (NotEnoughItems, weight, slots, quantity); a silent drop fails at the step's deadline.

### 5. Wire and the trip

**No new codec.** `MultiSellList` is decoded (`internal/botwire/multisell.go`, opcodes in
the shared module's `opcode` package, events at `internal/botclient/brain.go:884`) and
`EncodeMultiSellChoose` exists (used at `internal/botclient/sevensigns_priest.go:186`). The list's
wire id is `botwire.MultiSellListID(name)`, the bot's copy of the server's name hash; the priest
trip uses it since #882 (it sent the raw number 500 before), and the driver below uses it too.

A **multisell trip driver** generalizes the Dusk Priestess trip
(`internal/botclient/sevensigns_priest.go`): walk to the NPC, talk, follow the page's links to the
list (`Link` steps included), wait for every page of `MultiSellList` whose list id is the wire id
of the name it asked for, pick the entry, send `MultiSellChoose` with that wire id, and confirm by
the inventory change and "Successfully traded".

- The entry is matched by **product template and ingredient set** in the received list, never by a
  stored entry number. Its shown ingredient counts and adena (tax included) are checked against
  what the bot holds and what the plan allows before choosing.
- **Amount 1** for gear (a non-stackable product with amount above 1 drops the list).
- A refusal message (weight, slots, not enough items) ends the trip and marks the source refused
  for the session, like `gear.refused`. No answer within a bounded wait means a silent drop: the
  driver re-opens the list through the page at most once, then gives up and marks it refused.

The driver is `multisellTrip` (`internal/botclient/multisell_trip.go`, MS2 #887); the priest stop
runs on it. A choice is confirmed by the `InventoryUpdate` reporting one of its products, so the
next choice counts on the server's holdings; "Successfully traded" (1656) without that update
counts as confirmed once the wait is over, and is never re-opened as a drop. The refusals are
system messages 422, 129, 1036, 212, 236, 1860 and 351 (`requestMultiSellChoose`). Pages are
taken only for the asked wire id, in page order, row ids rising; a list missing a page is never
traded and its wait runs out like a drop.

### 6. Pacing

| Sender | Limit that bounds it |
| --- | --- |
| Talk to the NPC | the existing interact path and its gates |
| Page bypasses (`Link`, `Multisell_Shadow`, `multisell <id>`) | `bypassGap` |
| `MultiSellChoose` | `multiSellGap`, 500 ms, against the server's 100 ms `MultisellDelay` (`internal/botclient/pacing.go:40-44`, `gateMultiSell`) |

One trip per errand visit, one product per gear trip (a 1001 upgrade or one shadow weapon), and a
re-open at most once per trip: at most a handful of packets per visit.

### 7. Safety

- The bot sends only a bypass the last page linked, and only lists the received `MultiSellList`
  holds.
- Spending is capped by the gear tier's floor (`items.md` section 5); a shadow rental never dips
  into the reserve or supplies.
- Ingredients are checked unworn before choosing; a worn ingredient is never unequipped for an
  exchange.
- Persona defaults (which sources are on) are configurable (D6) and are not a safety boundary; the
  pacing and caps above are.

### 8. Testing

- Unit: the list-name hash on the fixed vectors of section "Server behavior this rests on"; the
  multisell reader on a fixture list (taxed and untaxed, pages, NPC filter); the html
  reachability index (shadow level bands, the duals `Link` step, an unlinked page); pricing (tax,
  crystals unpriced, shadow rent); the trip driver as events and an injected clock in, packets out
  (pages, entry matching, refusal messages, a silent drop and its one re-open), on `MultiSellList`
  frames recorded from the server (the frames in `internal/botwire/multisell_test.go` follow the
  header and row layout of the server's `FrameMultiSellList` with the wire id 52469, #882, but
  their rows are hand-built: entry ids are not 500.xml positions); the gear plan choosing a shadow
  rental only when no permanent weapon upgrade is affordable or within reach; a shadow rental
  expiring (the kept weapon re-equipped, not sold) and renewed or not at a visit by the mana left;
  a Gladiator planning 1001.
- e2e on the shared stack: a level 46 fighter with GM-seeded adena rents a shadow weapon at a Giran
  merchant (30084) and wears it; a Gladiator with two GM-seeded Crimson Swords and 54 Crystal D
  exchanges them at a 1001 blacksmith and wears the dual. Each step under test with a refusal
  check ([`e2e-live.md`](e2e-live.md), "Refusal checks").

## Why the exchange does not start

A bot of a class that wields duals (the exchange of list 1001) that is not ready for an exchange logs
`exchange: not ready` with `blocker=<name>` at INFO when the name changes or every ten minutes, and the
dashboard counts each such line in `exchange_blocked_total` (once per bot per window, never per tick).
The names, first unmet condition first: `persona_gear_off` (GearPolicy.Buy or Equip off),
`no_dual_index` (no 1001 dual indexed), `crystals_unpriced` (every row takes Crystal D or C the bot
does not carry and no store lists: no price, no plan), `pieces_unpriced` (the same for a sword no
merchant sells), `rows_refused`, `not_in_plan` (a row is priced, the gear plan takes none),
`swords_to_buy` (the shop errand buys the swords first), `gear_at_stores` and `crystals_at_stores`
(the market errand buys them first), `adena_short`, then the visit's own `resting`, `npcs_shunned`
and `no_npc_in_reach`. A confirmed exchange logs `exchange: traded`, a confirmed rental
`shadow: rented`.

## Risks

- **Silent drop.** A choice too early or not matching kills the list without a word; the driver
  must re-open, never loop. Covered by `multiSellGap` and the bounded re-open.
- **Wrong list id.** The wire id is the hash of the list name, not the name's number; a driver that
  sends the number is dropped silently (the priest trip before #882). `MultiSellListID` is tested
  on the server's fixed vectors; MS2 drives from recorded frames.
- **Left weaponless.** An expiring shadow weapon is destroyed; the replaced permanent weapon stays
  in the keep set and goes back on (section 3).
- **Wrong entry.** Entry ids are positions in the list as prepared for the talker; matching by
  product and ingredients guards against a datapack reload or an inventory-only list.
- **Spending on a rental.** A shadow weapon lasts 300 minutes of wear; renting must never stall
  saving for a permanent piece (rule (c) in section 3).
- **Losing ingredients.** The keep set must hold the 1001 weapons from the first purchase to the
  exchange, across sessions (they are plain items in the inventory or warehouse).
- **Castle tax** raises a taxed list's adena; the trip re-checks the shown price against the plan.
- **Crystal D starvation.** Without an M15 Crystal D seller, 1001 stays rare. The home run 091417a
  showed it is not rare but never: no bot carried a crystal, no store listed one, so no 1001 row had
  a price (D58: no price, no plan) and the exchange rule hit 0 times in 29 hours, while the 55 dual
  bots wore rented shadow swords. The owner (2026-12-17) no longer accepts that as the economy: the
  exchange errand names the condition that holds it (`exchange: not ready` at INFO, the dashboard's
  `exchange_blocked_total`, `exchange_blocker.go`), and the Crystal D supply that feeds the price
  is #1364 (M15): a dual bot publishes no crystal demand while unpriced and no supplier lists
  Crystal D, which #901 (workshops that learn recipes) does not change.

## Owner questions

Each has a recommended answer; the design above assumes it. The owner approved all six as
recommended (2026-11-30, D58).

1. **Which sources?** *Recommended:* shadow weapons and the 1001 dual upgrade now; the luxury
   crystal lists only once crystals have a market price (M15); Mammon, Life Crystal, coupon, quest
   and castle lists out.
2. **Shadow weapon rule.** *Recommended:* rent only when no permanent weapon upgrade is affordable
   or within reach, at most one held, the replaced weapon kept and re-equipped at expiry, renewed at
   an errand visit only when the mana left is under the expected time until the next visit, never
   saved for; on by
   default for every class whose weapon type a list offers (persona default, D6).
3. **Crystal prices.** *Recommended:* held crystals at their opportunity cost, missing ones at the
   M15 market price; no price, no plan.
4. **Crystal D for 1001.** *Recommended:* a DUAL bot plans 1001 only when it holds the Crystal D or
   a store lists it; add Crystal D to the workshop's sell sessions in M15 (an amendment to CM10
   #789), which would also give the cubic summons their reagent (#636 stays deferred until then).
5. **Castle tax.** *Recommended:* price the tax in from the shown list and pick the cheapest
   reachable NPC only when the errand's town choice is free; no other avoidance.
6. **Where the work lands.** *Recommended:* M8 (#776's milestone), PRs MS1-MS6 under epic #166.

## Implementation issues (M8, epic #166)

Filed on approval as #886-#891.

| PR | Scope | Depends on |
| --- | --- | --- |
| MS1 #886 | `internal/datapack` multisell reader (list name, wire id as the name's string hash with fixed-vector tests, `applyTaxes`, NPCs, entries, tax ingredients) and the `TravelMap` index of multisell sources with html reachability (direct links, `Link` steps, `Multisell_Shadow` level bands, spawned NPCs only). | - |
| MS2 #887 | Multisell trip driver generalizing the priest trip (folds in or follows the list-id fix #882): talk, page links, all `MultiSellList` pages of the asked list's wire id, `MultiSellChoose` with that wire id, entry matching by product and ingredients, amount 1, confirmation, refusal and silent-drop handling, pacing; table tests with an injected clock. | MS1 |
| MS3 #888 | Shadow weapon rental: the rule of section 3, the replaced weapon in the keep set and re-equipped at expiry, renewal decided at the errand visit from `ManaLeft`, junk and crystallize skip, panel line; tests for expiry and renewal. | MS1, MS2 |
| MS4 #889 | Dual-sword upgrade for the DUAL classes: 1001 as a priced source in `piecePrice`, ingredient purchase in the gear tier, keep set, the exchange trip. | MS1, MS2 |
| MS5 #890 | Crystals as ingredients: Crystal D/C priced from the market and own stock; the luxury lists 300974001/300984001 as sources once priced. | MS4, CM1 #779, CM10 #789 |
| MS6 #891 | e2e on the shared stack: shadow rental at Giran 30084, 1001 exchange with GM-seeded swords and Crystal D. | MS3, MS4 |

The approval is decision D58 in [`plan.md`](plan.md).

## Gaps

- **No server gap.** Multisell opening, choosing, tax, the reuse gate and shadow mana are ported.
- **The priest trip sent list id 500** where the server uses the name hash 52469, so it never
  traded on the real server: fixed by #882 (M13), `botwire.MultiSellListID`.
- **DUAL classes have no merchant weapon** (section "Why"): MS3 and MS4 are the answer; until they
  land, Gladiators and Bladedancers keep whatever weapon they hold.
- **Crystal D has no seller** (D49): MS5 and the CM10 amendment of owner question 4. #636 stays
  deferred.
