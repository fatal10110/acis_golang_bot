# The clan member (`internal/brain/clan`)

Notes of the `crafting-clan` lane (part of #1164 and #1092). `internal/brain/clan` is the port of
`internal/botclient/clanmember.go`: the clan member option (`Persona.ClanMember`, `docs/crafting.md` section 7). A bot
of a clan with a crafter on the craft board keeps what the crafters need (recipe scrolls, the materials of their
recipes, gear it would not wear, to crystallize), brings it to the clan warehouse when its supply trip lands in town,
takes what the board credits to it, and orders the shots the clan crafters can make with the ore it carries.
The crafting package is `docs/new-brain/crafting.md`.

## The entry

`feature_clan.go`: the place `clan` (after `crafting`, before `valuables`), `FeatureClanMember`, the tag `clan`. It
builds the value from the warehouse's `Running` and `Clan`, the shop's `Keeps`, the shots' `Table` and the use meter's
`Supplies` (all nil-safe method values), and the gear's worn set for `Wears`
(`Upgrade || FallsBack || KeepsForSet`). It then:

- calls `Wire()`, which wraps the persona's own copy (the brain's `cfg` is a copy by value, so the wraps never stack
  across sessions): `Holds` (the member's keep, OR-ed with the persona's), `Supply.Extra` (the ore of the shot
  orders), `Supply.InTown` (the arrival makes the visit due and counts its fees), `Supply.HandOff` (the weight of
  the next deposit) and `Warehouse.Want` (the persona's own want first, the member's visit when that is empty);
- adds the errand `member` (`Errand()`: active from the request handed to the errand until the rule settles it, a
  town errand, no visits, `Drop` does nothing: the request under way is the warehouse errand's), with `errandCounted`
  in `errandOrder` since the present `errandRunning` counted `member.asked`;
- supplies row `member` (`Rule`, after the warehouse errand): it settles the visit with the board (lowers the credited
  counts by what the withdrawal moved, posts the shot orders whose ore the deposit moved, gives the lease back) and
  **never takes the turn**;
- sets what the packages around it read: crafting's `ShotGrades`, gear's `OwnHold` and `MemberInputs` (both or none),
  trade's `MemberActive` and `RecipeScrolls`, the shop's `MemberFees`.

`ShotGrades` is not gated by the option (a crafter publishes its shot grades whatever its own persona), and the
entry sets it, so a persona with crafting but no clan member publishes none (declared difference, no preset has it).

## Hooks of the features above

`Clan.Hooks()` (nil-safe) holds what the member reads of the features that are not on the new brain: the valuables'
tests (`Valuable`, `ValuableUnworn`: off, false) and the recipe project's rows (`ProjectRows`, `ProjectOpen`,
`ProjectTo`: off, none). Those features set them in their own wire calls (`peek[*clan.Clan](b, "clan").Hooks()`).

## Pacing and ownership

The package sends nothing itself and starts no goroutine: the visit's frames are the warehouse errand's (bound by its
`MinOpenGap` and the link and request gates), and a shot order is a board entry, not a frame. The state (`due`, `asked`,
`fees`, the orders and the lease) belongs to the brain's goroutine, which runs every hook `Wire` installs. The board
and its leases are `botclient.CraftBoard`'s, under its own lock.

## What is the same

The deposit (every unequipped, unaugmented, non-quest carried item the keep hook keeps that the bot does not keep for
itself, by object, then the ore of the orders), the fee (30 per row, 80 rows at most), the withdrawal of the counts
the board credits under the board's warehouse lease, the skipped withdrawal after a timeout, the order sizing (each
wanted shot as many as the ore carried covers, taking each order's ore before sizing the next) and the settlement of
the visit. The kept helpers (`ShotRecipe`, `ShotOre`, `OreShots`, `ShotOreSupply`, `IsCrystal`) stay in `shotore.go`,
reached through wrappers in `surface_crafting.go` (no `surface_clan.go`: nothing else is exported).

## Tests

`clan_test.go`: `TestHold` (per carried item), `TestWireWraps`, `TestShotGrades`, `TestOrderSizing`, `TestVisit`,
`TestVisitLease`, `TestHandOffAndFees`, `TestGearHooks`, `TestRecipeScrolls`; `nil_test.go` calls every exported method
on a nil receiver (reflection); `feature_clan_test.go` the entry. The six registered specs are in
`spec_brains_clan_test.go`.

## Rewrite rate

Present: `clanmember.go` 486 lines. New non-test: `clan.go` 292, `shots.go` 148, `member.go` 224, `errand.go` 35,
`doc.go` 22 (721) and `feature_clan.go` 63: about 1.5 times, the extra being the nil-safety, the hooks and the docs.
