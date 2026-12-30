# The shadow rental and the exchange on the new brain

`internal/brain/multisell/` is the port of `internal/botclient/shadow.go`, `exchange.go`,
`exchange_blocker.go` and `multisell_town.go` (part of #1161), beside `trip.go`, the port of
`multisell_trip.go` that the sevensigns lane landed. The entry is `internal/brain/feature_multisell.go`,
place `multisell`, tag `multisell`. `multisell_counts.go` and `multisell_index.go` stay in botclient: they are
TravelMap data, read through the accessors of `surface_multisell.go`.

The merged errand of ER4 (`docs/composition.md`, one errand with two offers) is not written: the
rental and the exchange are the two rules they are, rows `shadow` and `exchange` (both `karma: true,
stays: true`), errands `shadow` and `exchange`. This PR does not wait for #776: only the merged errand (ER4, `docs/composition.md`, "The merged multisell errand waits for #776's cause") does, and porting the two as the two rules they are is the way not to wait. #776 (the cause of the exchange that
never fires, `crystals_unpriced`) stays open; the PR is `Part of #1161`.

## What is the same

Rule names and attribution, every constant (the 30-minute rests, the 5-minute retry, the 10-minute shun, the
blocker names and their cadence, the log lines "exchange: not ready", "exchange: traded", "shadow: rented"),
the visit and its links, the trip (`multisell.Trip`), the give-up records (`errand.Shadow` and
`errand.Exchange` at the same step and reason pairs). `TestBlockerNames` holds the copied blocker names equal
to `botclient.ExchangeBlockerNames()`. The 19 specs of the group are registered unchanged for the new brain
(`spec_brains_multisell_test.go`), and the limits check holds on each (the spec driver installs it).

## The builder change of four specs

`TestSpecExchangeBlocked`, `TestSpecExchangeBlockedResting`, `TestSpecExchangeLogsTrade` and
`TestSpecShadowLogsRental` built the present brain with `botclient.LoggingBrain`. They build through
`newSpecLogged` (as the gear lane's `TestSpecGearLoopRecorded` does), which sets the configuration's logger on
the new brain. `msLogged` returns the logger in place of the builder; the assertions are the ones they had.
Not due: `TestSpecCrafterCrystalCExchange` of `spec_crafting_supply_test.go` (crafting, multisell, workshop):
crafting and the workshop have no entry. No spec needs a market price: each exchange spec carries its
crystals (`msDualReady`, `LuxuryCrystalC`) or expects `crystals_unpriced` with none anywhere, so the market's
hook stays off in the registered specs and none waits for group 4.

## Declared differences from the present brain

- **The two visits count** (the owner's decision of 2026-12-24, #1519: a rental and an exchange decline a
  party invitation, a room invitation and a trade request; rows (a) and (b) in the spec file
  `spec_errand_rows_test.go`). The present `onErrand` (`partymatch.go`) and `townErrandUp` (`party_town.go`) miss both;
  `townVisits` (`party_town.go:218`) already lists `shadow.v` and `exchange.v`, so `townStep` lets an open
  rental or exchange step finish, and `Visits()` here matches it. The errands are `errandCounted` in
  `internal/brain/errands.go` (names already in `errandOrder`): `Town()` is true (an NPC in town, as the gear
  errand), `Visits()` is the NPC visit while it is active, and `Drop()` ends the visit as a loading-screen
  teleport does (no shun, no rest). The status does not name them (`Status.Errand` stays ""). Two effects of
  the counting: a party member with a rental or an exchange under way is held in the leader's town, as it is
  for the shop; and, with the prompts feature on, `Active` feeds `prompts.SetOnErrand`
  (`internal/brain/errands.go:123`), so an invitation that arrives during a rental or an exchange is met as
  one met on an errand, which the present brain does not.
- **A set naming multisell without gear rents and exchanges nothing.** The weighing of a shadow weapon and every
  price of a row come from gear (`BeatsAs`, `PieceScore`, `Plan`, `PieceSpend`); off, they answer off, where the
  present brain read them whatever features the persona named. A named persona has both.
- **The clock is injected** (`Deps.Clock`): `MultisellTown` (gear's hook) reads the rests and the shuns at
  the brain's clock, as the present `b.clock.Now()`.

## Hooks it sets

In the entry's wire call: gear's `KeptOverShadow`, `ShadowToWear`, `MerchantGoal`, `MultisellTown`,
`ExchangeOffer` (`gear.Offer{Cost, Spend}` of `OfferFor`), `ViaExchange` and `ExchangeRefused`; the shop's
`ShadowNext`, `ExchangeKeeps` and `MerchantGoal`; inspect's `Shadow`. The exchange's wants are registered on
the kernel's list with `Layer: index("gear") - 1` (`TestMultisellNeeds` holds the order exchange, gear, dyes).
`ShadowSeen` runs after inspect's answer on the inventory arm (the kernel's list order), so the answer reads the
mana stamps before they are restamped.

`gear` gained three additive exports in `exports_multisell.go`: `PieceSpend(id) (int64, bool)` (the `ok` the
rental's `weaponNear` needs: `Spend` answers 0 for an unpriced piece, which would read as free and suppress every
rental), `LoadFits` and `TripTown` (the any-town fare, which `listTown` asks).

## Hooks it has

`multisell.Hooks`, each with its off answer, read when asked:

- `MarketPrice func(id int32) int64` (market's `marketPrice`): off or 0 is no price, so a row that needs a piece
  or a crystal the bot lacks is unpriced ("no price, no plan"). The `Store` and `Short` fields of `Offer` (the
  ingredients bought from stores) stay empty without it.
- `FreeCrystals func(t int32) int64` (store's `freeCrystals`): off, every carried loose unit is free.
- `CrystalBatch func() (Offer, bool)` (crafting's `crystalExchange`, #982): off, none; `Planned` reads it.
  `Multisell.KeepsFallback` is not a hook but the other way round: it is crafting's `Deps.KeepsFallback`.

## The weapon gear falls back to (#1704)

The one weapon gear holds to fall back to (gear's `KeepsFallback`) is not one of a row's ingredients.
`multisell.Spare(w, t, kept)` is the carried unworn units of template `t` with that object left out. The Crystal C
batch (crafting's `CrystalExchange`) counts its swords with it, so it buys one more in its place, and
`exchangeChoose` sends no `MultiSellChoose` whose gear needs more than it (the carried gear may have changed since
the visit was planned).

- **Which copy the server takes.** `MultiSellChoose` names no object. For a non-stackable ingredient of a list
  without `maintainEnchantment` (list 1001), the server takes, one ingredient entry at a time, the first unworn copy
  in inventory order unless it is enchanted, then the lowest enchant (`internal/gameserver/multisell/multisell.go`
  `takeIngredients`, `unworn`, `lowestEnchanted`). With one unit more carried than the row takes, one copy of the
  template stays, the most enchanted one, whichever object it is. An augmented other copy could be the one that
  stays: the bot augments nothing.
- **The question and the plan.** Gear asks the persona's keep hook, and the workshop's asks `Planned` back. While
  `Multisell.KeepsFallback` runs, `Planned` answers none: the question does not loop, and the batch, whose swords
  the gear errand does not wear (`BatchGear`), does not hide the weapon.
- **A shadow weapon that expires (#1707).** With the weapon slot empty gear names no weapon to fall back to, so
  `KeepsFallback` remembers the object it last named with a weapon worn (forgotten when gear, with another weapon
  worn, no longer names it) and answers for it while the slot is empty:
  the batch goes on leaving it out, and the choose sends nothing that could take it. The workshop's keep hook asks
  `Multisell.HeldBare`, which reads that object only and asks gear nothing, and lets the gear errand wear it, a
  batch sword too. A bot that wore no weapon in this session holds none, and its batch swords stay unworn. The
  memory is the session's: a relog between the expiry and the equip loses it.
- **A bought sword can be the one held.** A bot under a shadow weapon with no permanent weapon as good as a batch
  sword holds one of the two it bought, so it buys a third and keeps it.
- **`priceExchange` and `Trip.Choose` are not changed.** A row of list 1001 takes single swords, and only a class
  wielding duals and nothing else gets the list from the gear plan (`dualsOn`, the default class table): for it
  no single sword is one gear wears in an empty, shadow-held or unlisted-type weapon slot, nor over a worn dual, so
  none is held (`gear` `beatsAsBy`). A luxury row takes crystals only. `Trip.Choose`'s other callers trade no gear:
  the rental's rows take adena, the Seven Signs priest's ancient adena.

## Hand-off

- **market** (group 4): set `MarketPrice`; read `OfferFor(id)` (`exchangeOffer`), `Via(id)` (`viaExchange`),
  `Offer.Cost`, `Spend`, `FromStores()`. `exchangeStoreWants` is not ported: the market builds its wants from
  `Offer.Store` (a want a template, `Count++`) and `Offer.Short` (the crystals, `multisell.CrystalIndex` gives the
  slot), tier `needs.TierGear`. The gear plan reads the same value through gear's hooks, not through the market.
- **crafting**: set `CrystalBatch` (it returns an `Offer` with `Batch`, `Src` a row of `botclient.DualList`, the
  rows `Refused()` holds being out; `botclient.ExchangeRow` reads a row as a recipe).
- **store**: set `FreeCrystals`; `spareCrystals` reads `Planned()` and `Offer.Crystals[CrystalIndex(t)]`.
- **workshop**: `Keeps(id)` is `exchangeKeeps`; the shop's hook is set here, the workshop's own keep reads it.
- **party**: both errands are on the kernel's list (`ShadowErrand`, `ExchangeErrand`). The `Visitor` the entry
  builds has no `Party` until the party lane sets it (as sevensigns's); `MultisellTown` reads the party veto
  through `view.InBotParty` and `Deps.Following` directly.

## Concurrency and pacing

One goroutine, the brain's, owns every value; the package starts none. Every frame goes through the kernel's
send (the pacer): the talk the frame pacer (`Visitor.Approach`), the links the bypass gate, the one
MultiSellChoose of a visit the multisell gate (`multiSellGap` 500 ms above the server's `MultisellDelay`,
`client_ingame.go handleMultiSellChoose`); a visit is at most one choice and one re-open (`Trip`). The bot sends
nothing the present brain did not.

## Rewrite rate

Present: `shadow.go` 591, `exchange.go` 666, `exchange_blocker.go` 222, `multisell_town.go` 104 (1583 lines,
non-test; `multisell_counts.go` and `multisell_index.go` stay). New: `multisell.go` 240, `shadow.go` 555,
`exchange.go` 596, `blocker.go` 209, `town.go` 91, the entry 124, the gear exports 34 and the botclient surface 45
(1894 lines), about 1.2 times; the extra is the nil-safe methods, the exported `Offer` the other lanes read, the
docs and the dependencies the present brain read off `Brain`. About five hours.

## Tests

Package: `TestNilMultisell`, `TestOff`, `TestBlockerNames`, `TestCrystalIndex`, `TestOffer`, `TestErrands`;
gear: `TestMultisellExports`; kernel: `TestMultisellEntry`, `TestMultisellNeeds`; botclient: `TestMultisellSurface`
and the 19 registered specs on both brains.
