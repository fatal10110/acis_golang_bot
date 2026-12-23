# The Symbol Maker errand on the new brain

`internal/brain/dyes/` is the port of `internal/botclient/dyes.go` (#1161): rule `dyes`, the handlers
`dyePage`, `dyeList`, `dyeAnswered`, `dyeSettled`, `dyeRefused` and `dyesWarp`, the sent hook `dyesSent`,
the dyes' wants on the kernel's list of needs, the shop's `PlannedDye`, and the visit as a named town
errand of the kernel's list (`errandNamed`, `Town()` true). The entry is `internal/brain/feature_dyes.go`,
place `dyes`, tag `dyes`.

## What is the same

Rule name and attribution, the plan (`plan`: the inactive symbols out, the free slots filled by the model
or the build's table), the draw loop (`draws`: slot by slot, the highest gain, ties to the cheaper and the
lower id, the adena past the gear floor), the fees (`adena` past the shop's reserve), one request per
answer and the waits (5 s: the window, or HennaInfo then the InventoryUpdate), the back-offs
(`RetryAfter`) and the give-up records (`errand.Dyes` at `StepRequest`/`StepLink`/`StepTalk`/`StepPage`/
`StepList`). The 16 specs tagged `dyes` (13) and `dyes, shop` (3) are registered for the new brain and
pass unchanged (`spec_brains_dyes_test.go`); none is retagged or split.

## What replaces each upward call (docs/new-brain.md section 5)

| Present call | New |
| --- | --- |
| `b.valuer()`, `rawWorn`, `shotIn`, `delta`, `addDye` in `dyeDraws` | `Gear.ModelDyes()` (the model's dyes, false where it cannot value gear) and `Gear.DyeGain(cur, h)`; `addDye` is a second copy (eight lines, the gear's is unexported) |
| `b.floor(tierGear)`, `b.reserve()` | `Shop.Floor(needs.TierGear)`, `Shop.Reserve()` (nil-safe: a shop that is off reserves 0) |
| `b.carried` | `view.Carried` |
| `b.pickVisit` | `Visitor.Pick`, with the entry's `Following`; `Party` stays unset until the party lane |
| `b.approach` | `Visitor.Approach` |
| `b.giveUp(errandDyes, step, why, now)` | `Recorder.GiveUp(errand.Dyes, step, why)` (the record takes no time) |
| `b.build().Kit.Dyes/DyeStats` | `Deps.Build` (the kernel's `facts.Build`) |
| `b.dyeWants()` read by the budget | `Dyes.Wants()` registered with `needsAdd("dyes", ...)`: `Tier: TierGear, Whole: true, Keep: fee` on every row, as `budget.go` had them; the layer of the place puts them after gear's (exchange, gear, dyes) |
| `b.plannedDye` read by the shop's keep set | `Dyes.PlannedDye`, set on `shop.Hooks.PlannedDye` by the entry (nil shop: nothing to set) |

`dyeSettled` is registered on the four kinds of the inventory arm (`BuyList`, `SellList`, `ItemList`,
`InventoryUpdate`), as the present brain calls it for all four. `dyesWarp` is new in the kernel's list
(`events.go`, after `exchangeWarp`: the present brain ends the visit after the shop's, the shadow rental's
and the exchange's); it ignores a correction in place (`OwnWarp.Fast`).

## Hooks, errand

The package reads nothing of the features above it, so it has no `Hooks`. The party reads the visit through
`Errand()` (`Visits()` is the visit while it runs) and ends it with `Drop`, which is `dyes.end()`: nothing
is sent, no maker is shunned and `retryAt` stays (`party_town.go` `dropTownErrands`, `townVisits`). The entry's
`Visitor` carries `Following` (orders) like the trainer's; the party's `Party` is set by that lane.

## Declared differences

- With the gear off, `ModelDyes` answers false and the plan is the build's table (the same as a persona
  with its own table). With the shop off the reserve and the floor are 0, so the fee is checked against the
  adena alone. The present brain has neither case.
- `DyeGain` recomputes the raw worn set and the shot per candidate, where `dyeDraws` did once per draw; the
  model itself is the gear's cached one. The plan runs a few times per decision at most (the rule's start,
  the needs list, the keep set), and only with a travel map, a free slot and `Symbols == nil`.
- The message ids (279, 351, 899, 900), the 5 s wait and `drawCommand` are second copies of botclient's, as
  the multisell package keeps its own; the policy types stay in botclient (`Persona.Dyes`).

## Tests

`dyes_test.go` plans each profession, starts (the table of `TestDyesDue`), plays a draw and a removal visit
frame by frame, every back-off with what it records, `Wants` (the fee, whole rows, a dye no merchant sells),
`PlannedDye` (a template that is no dye asks no plan: the recursion through the gear floor, valuables fees
and the keep set that overflowed the stack), `Errand`. `nil_test.go` calls every exported method on a nil
`*Dyes`. `feature_dyes_test.go` holds the entry on and off. The present white-box tests of `dyes.go` stay
where they are.

## Rewrite rate

Present: `dyes.go` 526 lines (the policy types, 95 of them, stay). New non-test: `dyes.go` 306, `plan.go`
225, `event.go` 52, `errand.go` 39, `doc.go` 26, the entry 66.
