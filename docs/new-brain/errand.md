# The errand fact and the kernel's list of errands

The notes of the groups of features start here (one file for each feature, `docs/new-brain.md`
section 1). This one is what the kernel holds so that every reader of "is an errand under way"
reads the same value (#1360, #1092; NB5 and NB6 of `docs/new-brain.md`).

## What the kernel holds

- `internal/brain/errands.go`: the list of `errand.Errand` (`Brain.errands`), the errand fact
  (`Brain.errandFact`), the status's name of the errand (`Brain.statusErrandName`) and the table
  of the names the list takes (`errandOrder`).
- A feature adds its errand from its own wire call with `b.addErrand(...)`; `trip` is the first
  (`trip.Trip.Errand`, `internal/brain/trip/errand.go`). `wireErrands` runs after every
  feature wired and sets what reads the fact: the status's `Hooks.Errand` and the prompts'
  `SetOnErrand`. Both are nil when their feature is off.
- The list is kept in `errandOrder`'s order, not in the order the features wire: train,
  classchange, shop, dyes, supply, store, and the gatekeeper trip ("travel") last. That is the
  party's `statusErrand` of the present brain (`partylead.go`), and the layers rank the same
  features otherwise (shop and supplytrip are layer 2, dyes layer 3). A name with no place in the
  table panics at wiring: a new errand feature adds its name there with its entry.

- Each name has a kind. `errandNamed` errands (the six above) are shown by the status
  (`Status.Errand`). `errandCounted` errands count in the fact (`onErrand` holds the bot for them)
  and the status does not name them: the valuables round ("valuables") and the arena ("arena");
  they sit after the store and before the trip. The Newbie Guide visit ("newbie") and the Seven
  Signs visit ("signs", #1519) are counted too, and are town errands whose rule runs below "follow":
  they implement `errand.Below`, hold a member of a player's party in its leader's town, and
  `Party.Follow` leaves the turn to them instead of holding it (`belowOnly`); `endOwnVisits` ends them
  for a member it cannot hold (karma, no leash, the leader left), and `Party.BelowHold` keeps the rows
  below "follow" from the turn while one holds the member.
  `errandGate` is the gatekeeper trip. An errand the present `onErrand` counts and `statusErrand`
  does not (warehouse, market, gear, enchant, clan, craft and the like, as their features come)
  takes `errandCounted`: showing it in `Status.Errand` would make `botparty/compose.go` hand that
  leader no stranded bot, which the present brain does.

## The fact is computed when it is read

`errandFact` is `errand.Fact(list)`, run on every read, not stored and refreshed. A rule that
starts an errand therefore sees it under way inside the same decision, after a handler, and on
the next event, with no refresh point (the four of `publishBuild`) to forget. The cost is one pass
over a list of a handful of errands, and an allocation only while an errand holds a visit.

## The present lists, and what the fact reproduces

The present brain keeps three lists on purpose (the fact is not one `Active` bool):

| Present list | Fact |
| --- | --- |
| `onErrand` (`partymatch.go`): every errand, the gatekeeper trip and the Newbie visit included; read by the invitations, the rooms, the trade, the party buffer | `Active`, and `Name` (the first under way) |
| `townErrandUp` (`party_town.go`): the errands above rule "follow", never while a gatekeeper trip is up | `Town`: the errands' own `Town()`, false while a gatekeeper trip is up (`errandGate`) |
| `statusErrand` (`partylead.go`): its own priority, with no gatekeeper trip, which the status judges (a leader's carry trip is none) | `statusErrandName`: the first under way of the `errandNamed` ones; the trip is not among them |

The veto of `Town` is the present one: the travel rule runs below "follow", so holding the member
for a town errand while its gatekeeper trip is up would freeze it. It holds for a supply trip's
own gatekeeper trip too, as `townErrandUp` has it (its `&& !trip` is global). A supply trip that
reports `Town() == true` still reads false in the fact while its trip is up; the feature that adds
the supply trip decides whether that is what it wants, and changes `errandFact` and this note
together if not. The supply trip (#1160) reports `Town() == true`, so the veto stays as it
is: it is the present `townErrandUp` (`&& !trip.v.active()`), and `errandFact` did not change.

## The trip as an errand

`trip.Trip.Errand(now)` returns the errand: name "travel", no town errand, one visit (the
gatekeeper's) while under way. `Drop` takes no time and `Trip.End` records when the trip ended
(the next plan waits `TravelPolicy.Gap` from it), so the kernel passes its clock: a dropped trip
ends at the brain's now, as `trip.end(now, 0)` does in the present brain, and shuns no gatekeeper.
A trip not under way is left alone by `Drop`. A nil `Trip` holds no errand (`Errand` returns nil,
which `errand.Fact` skips).

## Open for the next errands

- The store's name ("store") is `errandNamed` as the present `statusErrand` has it; the status
  still reads a store that opens (`Self.StoreType`) itself.
- Errands the present lists miss (the shadow rental, the exchange, the Symbol Maker) count as
  soon as their features add them.
