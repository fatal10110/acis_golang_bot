# The party-matching rooms (`internal/brain/partyrooms`)

Notes of the `party-entry` lane (part of #1162). `internal/brain/partyrooms` is the port of
`internal/botclient/partymatch.go`: the rule `rooms` (a partyless support bot, or a stranded one, lists the
rooms players open near it, asks to enter one and waits for the leader's party invitation), the answer to a
room invitation (`AnswerInvite`, which rule `prompt` calls through `Prompts.SetRoom`), the answers to the
bot's room requests (`Event`) and the record of each request it sent (`Sent`). Every condition, constant and
pacing is the present one: the floors are `RoomPolicy.WithDefaults`, the list turn is
`PartyClaims.ListTurn` (500 ms per process), one join per list and per leader per `Retry`. The package starts
no goroutine, sends nothing itself and reads no clock.

## The entry

`feature_partyrooms.go`: the place `partyrooms`, `FeaturePartyRooms`, the tag `partyrooms`. It supplies the
row `rooms`, the handler `room` (PartyMatchList, PartyMatchDetail, ExClosePartyRoom and the SystemMessage
1413), the hook `roomSent` (the six room requests) and `Prompts.SetRoom`. Prompts' own hook runs first and
clears the room invitation only while partyrooms is off, so `Sent` reads `Prompts.Room.Requester` of an
accepted invitation before it clears it, as the present `roomSent` does.

## Choices

1. **The row has no stop and no always part.** The present row's stop gives the claim and the room join back
   whatever the persona names. `partyclaim`'s end call (`Claims.Release`: the claim and the room join) runs for
   every set, as its entry says, so partyrooms adds none.
2. **The room join the party claims read** (`facts.RoomAsk`, partyclaim's `Ask`) is written by `setAsked`
   with every change of the room asked, so `Claims.Tidy` keeps the claim of a room join for `Wait`
   instead of the invitation's 15 s (`TestSpecPartyRoomGivesUpAndRetries`).
3. **The errands.** The present `onErrand` is the kernel's errand fact here (`Errand().Active`: the trainer,
   class master, shop, dyes, supply and gatekeeper trips, the Newbie Guide, the warehouse, gear, enchant, the
   shadow and exchange visits, and the valuables round and the arena as their features land), and a store,
   through `Hooks.StoreOpen` (the store sets it) and `Self.StoreType`.
4. **The party's two answers** are `Party.Stranded` and `Party.StrandLeft` (nil: the party off, never
   stranded, no leader left).
5. **Exports** (`botclient/surface_partyrooms.go`, names only): `RoomsNearMe`, `RoomsLevelsMine`,
   `MsgCantEnterPartyRoom`, `RoomListAnswer`, `RoomInviteLast`.
6. **No `Rand`** draws the shortest: the first list comes at once.

## Rewrite rate

Present `partymatch.go` 482 lines (a third of them the policy type, which stays in `botclient`), new
`partyrooms` 484 lines (doc comments included) and about 290 of tests, `feature_partyrooms.go` 56.
