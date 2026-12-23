# The class change on the new brain

`internal/brain/classchange/` is the port of `internal/botclient/classchange.go` (#1161, NB10):
rule `classchange`, the handler `classPage`, the sent hook `classSent`, and the visit as a named
town errand of the kernel's list (`errandNamed`, `Town()` true, `Status.Errand` shows it). The
entry is `internal/brain/feature_classchange.go`, place `classchange`, tag `classchange`.

## What is the same

Rule name, attribution, the due test (the build's next profession at the tier's level), the
wait after a visit that changed nothing (only at the class it was taken at, #883), the give-up
records, the master pick (`errand.Visitor.Pick`, the shared `pickVisit`). The tier table is the
present brain's `transferTier`, exported as `botclient.TransferTier` (`surface_classchange.go`) so
the two brains cannot drift.

## The trainer's reset is a derived event

The present `classChanged` writes `b.train.doneLevel, b.train.needSP = 0, 0` so that a trainer
visit is due at once. The new package knows nothing of training (training is below it in the layer
order and cannot be imported from it). It calls `Deps.Changed(now)`, which the entry sets to
`b.emit(facts.ClassChanged{}, now)`, from the rule at the same point the present code writes the
fields (before `train`'s row in the same decision). The derived list is in `derivedKinds`
(`internal/brain/events.go`) and names the handler **`trainClassChanged`**. Until training lands
no handler of that name is registered and the list is empty.

For the town-training lane: register `handleKind(b, "trainClassChanged", func(facts.ClassChanged,
time.Time) {...})` and set `doneLevel = 0` and `needSP = 0` in it. The declaration test holds the
handler to the list. `TestSpecClassChangeTransfer` (tagged `classchange, training`) becomes due
when training lands.

## The olympiad's `nobleDue` is a hook that stays off

`Hooks.NobleDue func() bool` is the whole of the present `Brain.nobleDue` (object id set, not
noble, noblesse not asked, Olympiad on). Off (nil) is false: no noblesse is asked and no visit is
due for it. Olympiad, when it lands, sets it in its own wire
(`peek[*classchange.ClassChange](b, "classchange").Hooks().NobleDue`) and reads `NobleAsked()`
back. Four specs play Olympiad and cannot pass with the hook off: `TestSpecClassChangeNoble`,
`...NobleBeforeProfession`, `...NobleDue` and `...GMSetClass` (it ends at the noble link). They
are retagged `classchange, olympiad` (a comment change only) and register when olympiad does. The
GM-set-class logic (`now.Before(retryAt) && ClassID == from`) is the same; the package test
`TestBackOff` ("a new class ends the wait") covers it meanwhile.

## Errand, ported as written

`Drop` clears the visit, the menu flag and the answer awaited only (`party_town.go`), and keeps
`retryAt`, `nobling` and `nobleAsked`. `classChanged` does not clear `nobling` either, only
`backOff` does. Left as written: a `nobling` set when a visit was dropped before the noble page
stays until the next page of a later visit (an existing quirk of the present brain, not changed
here).

Every exported method is safe on a nil `*ClassChange`; `TestNilReceivers` calls each.

## Rewrite rate

Present: `classchange.go` 248 lines. New: `classchange.go` 265, `errand.go` 41, `doc.go` 30, the
entry 44 (380 lines); tests 422 (package) and 112 (entry). About 1.5 times the lines for the same
behavior.
