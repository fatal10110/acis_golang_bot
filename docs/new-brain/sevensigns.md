# The Seven Signs member on the new brain

`internal/brain/sevensigns/` is the port of `internal/botclient/sevensigns.go` and
`sevensigns_priest.go` (#1161): rule `signs`, the handlers `signsPage`, `signsList`,
`signsInventory` and `signsMessage`, the sent hook `signsSent`. The entry is
`internal/brain/feature_sevensigns.go`, place `sevensigns`, tag `sevensigns`. With it lands
`internal/brain/multisell/trip.go`, the port of `multisell_trip.go`, with no multisell entry (the
multisell feature, the shadow and exchange errands, is another lane).

## What is the same

Rule name and attribution (`signs`, a `karma` row that `stays`), every constant (reach 4000, fresh
12 hours, cycle 7 days, ten links a visit, the 10-minute shun), the pages and how the text tells
them apart, the vote, the priest stop and its rest, the give-up records (`errand.Signs` at the
same step and reason pairs). The specs of the group are registered for the new brain
(`spec_brains_sevensigns_test.go`) and pass unchanged: twelve of the thirteen specs tagged `sevensigns`; the thirteenth is retagged (next section).

## The one spec that is retagged: `TestSpecSignsFarms`

It reads `Status().SignsEvents`, which the market's demand fields write
(`status.Hooks.Demand`: `Spoils`, `Attacks`, `SignsEvents`, `EarnHour`, `OrderKills`, `Sells`,
`Found`, one hook for the seven). The sevensigns feature must not set that hook, which the market
feature owns whole; so the spec reads a surface of the market and is tagged `sevensigns, market`
(the retag is a comment; the body is unchanged). It falls due on the new brain with the market.
Until then the answer it checks, which events the bot farms, is held by
`TestEntersFarms` (the package) and `TestSevenSignsEntry` (the spots' `SignsFarms` set). The
market's call is `peek[*sevensigns.SevenSigns](b, "sevensigns").Farms(event, now)`, nil-safe and
false when the feature is off.

## Hooks it sets, hooks it has

It sets what the packages below read of it, in its wire call:

- `trip.Hooks.SignsEnters = Enters`, `SignsRefused = Refused` (off: the trip never enters a
  dungeon gatekeeper and notes no refusal);
- `spots.Hooks.SignsFarms = Farms` (off: the dungeon spots stay shut).

It has no `Hooks` of its own: it reads the CP stock of `pvp` (`CPShort`, `CPLack`, `CPUnits`) and
the supply floor of `shop` (`Floor(TierSupplies)`), both below it. Either one off answers as that
feature off, by the design of section 1 (neither place has an always part, so each is built only
when the persona names it): no pvp feature, no CP stock, so no priest stop is due; no shop, the
floor is 0, where the present brain reads the persona's `KeepAdena` whichever features are on.
That is not a measured equivalence: the specs and the live scenarios name every feature.

`Brain.signsMode` is `view.SignsMode`; `Brain.tripChoose` is `multisell.Trip.Choose`.

## The party seam

The `Visitor` carries `Following` (the orders' follow) and, with the party off, no
`Party`: `Pick` takes every spawn and no leash. The party's wire sets `Party` on each visitor
(`feature_party.go`: `SetParty`) as `docs/new-brain.md` (section 5, corrections of #1160) says; this
package needs nothing more.

## The visit is an errand of the kernel's list (decision of 2026-12-24, #1519)

The present brain counts the Seven Signs visit in no errand list: `onErrand`, `townErrandUp`,
`townVisits`, `endOwnVisits` and `statusErrand` do not name it. The owner decided on 2026-12-24
(#1519, #1092) that the visit declines a party invitation, a party room invitation and a trade
request, and holds a member of a player's party in its leader's town, as the other town errands
do. So `Errand()` returns it (`errand.go`, name `signs`, kind `errandCounted` and `errand.Below`): `Active`
and `Town` are the visit's, `Visits` the priestess visit, `Drop` ends the visit and the priest stop
with no shun and no rest (`clear`), and the status does not name it (`Status.Errand` stays "").
This is a difference from the present brain by decision, not a defect: the spec rows
`TestSpecErrandPartyInvitationSigns`, `TestSpecErrandTradeRequestSigns` and
`TestSpecErrandHoldsInTownSigns` assert the new answer on the new brain and today's on the
present one. No preset or persona switch: a run's launch files have no Seven Signs members, and
the hold is for a player's party.

The rule runs below `follow`, so `Party.Follow` does not hold the turn for it (that would freeze
the member): it holds no slot and returns no match while the visit is the only town errand under
way (`belowOnly`), and rule `signs` takes the turn. The hold ends with the visit, a visit given up
included (it is no longer `Active`): a give-up shuns the priestess and ends it, and a member with
karma, or that is not in its leader's town (a leader that left it, a page open or a click awaited
included: the rule no longer runs), has it ended by `endOwnVisits` at once. While it holds the
member, `Party.BelowHold` keeps the rows below `follow` (`newbie`, `travel`, `spot`, `farm`, `goal`,
`idle`) from the turn, the decision in which the visit gives up included (the filter `playerTown`). The visit's own time
limits (`TalkWait`, `ReplyWait`, the clicks, `signsBypasses`) end it whenever its rule runs.

## The multisell trip helper

`multisell.Trip` is the exported port of `multisellTrip`, with the steps `None Talk Path List
Listed Chose Refused`, the methods `Start`, `Link`, `Sent`, `Page`, `Inventory`, `Message`,
`Waiting`, `Entry`, `Choose` and the getters `Step`, `Chooses`, all nil-safe, and the constants
`AnswerWait` (`errand.ReplyWait`) and `MaxAmount` (9999). `Choose` takes the world for the
unworn count (`view.CarriedLoose`). The multisell feature (shadow, exchange) will import it as it
is. It reads only `view` and `errand`.

## Copies

The seal stones (6360-6362), Ancient Adena (5575), the CP potions (5591, 5592; the units one
potion is worth is `pvp.CPUnits`), `classTier` (`datapack.ClassParent`) and the refusal system
message ids of a MultiSellChoose are local copies of botclient's, each with a comment; pvp keeps
its own unexported ones. `Seal` and its constants stay in botclient (the persona names them).

## Rewrite rate

Present: `sevensigns.go` 487, `sevensigns_priest.go` 275, `multisell_trip.go` 286 (1048 lines).
New: `sevensigns.go` 494, `sevensigns_priest.go` 289, `doc.go` 32, `trip.go` 335, the entry 65
(1215 lines), about 1.15 times; the extra is the nil-safe methods, the doc, the exported names
and the dependencies the present brain read off `Brain`. Tests: 1172 lines (package, trip, entry)
and the 12 registered specs unchanged (`TestSpecSignsFarms` retagged).
