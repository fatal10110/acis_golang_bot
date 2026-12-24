# The enchanting on the new brain

`internal/brain/enchant/` is the port of `internal/botclient/enchant.go` (#1161): rule `enchant`, the handlers
`enchantChosen` and `enchantResult`, the sent hook `enchSent`, and the exchange as a counted town errand of
the kernel's list (`errandCounted`: it counts for `errandRunning`, the status does not name it; `Town()` is
true because `townErrandUp` reads `errandRunning`). The entry is `internal/brain/feature_enchant.go`, place
`enchant`, tag `enchant`.

## What is the same

Rule name and attribution, the exchange (UseItem, ChooseInventoryItem, RequestEnchantItem, EnchantResult,
the InventoryUpdate that shows the level, 5 s for each answer), the plan (weapon first, then armor by
`PieceScore` gain, the body piece first on a tie; plain and crystal scrolls before blessed ones; the safe
level 3, 4 for a full-body armor; no cap with `Risk`), every back-off (`RetryAfter`), the target-gone and
level-changed rules. The 11 specs tagged `enchant` (9 alone, `WaitsForTheGear` with gear, `KeepsTheScrolls
OfTheGradeItWears` with shop) are registered for the new brain and pass unchanged
(`spec_brains_enchant_test.go`); `EnchantWaitsForTheGear` is the one gear.md held back until this feature.

## What replaces each upward call (docs/new-brain.md section 5)

| Present call | New |
| --- | --- |
| `b.worn()`, `b.pieceScore(&w, &g, it)` | `Gear.Worn()`, `Gear.PieceScore(&w, &g, it)` (nil-safe: 0 for a gear that is off, so the order is slot order) |
| `b.gearItem(id)` | `Travel.Gear()[id]` (as the shop's `keepsScroll`) |
| `b.gear.until` | `Gear.Until()` |
| `b.attackers(now)` | `Combat.Attackers(now)` (nil: none) |
| `b.store.active()` | `Hooks.StoreActive`, which the store lane sets; nil is false |
| `b.inTown(now)` | `Enchant.InTown(now)` (below) |
| `enchantScrolls[id]` | `botclient.EnchantScroll(id)` (weapon, grade) and the new `botclient.EnchantBlessed(id)` |
| `enchantable`, `enchantSafeMax(Full)`, `partFullArmor` | `botclient.Enchantable`, `EnchantSafeMax`, `EnchantSafeMaxFull` (`surface_enchant.go`), `PartFullArmor` |
| `keepsScroll` | the shop's already (`shop/keeps.go`) |

## The town test

`InTown` is `view.TownOf` (#1469): the zone of a town of the travel map holding the bot's ground plan,
then the circle of `StoreTownRadius` around a town (`townOf`), not `view.InTown`, which is banded by height
(`TestSpecEnchantOnlyInTown`, `TestInTown`). The one body is in `view`; the supply trip, the town hops, the
shop, the party and enchant read it, each with the towns it reads once. A lane never reads
`peek[*enchant.Enchant]`'s `InTown` for another feature: enchant may be off on its persona.

## Hooks, errand

`Hooks.StoreActive` is the one hook (the store's `storeState.active`, row `enchant | store`); the store
feature sets it with `peek[*enchant.Enchant](b, "enchant").Hooks()`. The entry sets none below it. The errand
is active from the scroll's UseItem to the settled inventory (`step != idle`: the present `errandRunning`);
`Drop` does nothing, as the present `dropTownErrands` and `endOwnVisits` leave the exchange alone.

## Declared differences

- With the gear off, `PieceScore` answers 0 and the weapon is enchanted first, then armor in slot order, with
  no model: a persona with enchant and no gear is not in the present brain. With the combat off there is no
  attacker. With the store off nothing blocks.

## Rewrite rate

Present: `enchant.go` 335 lines (the policy types and the table, 90 of them, stay). New non-test:
`enchant.go` 342, `town.go` 41, `errand.go` 30, `doc.go` 31, the entry 42, `surface_enchant.go` 25.
