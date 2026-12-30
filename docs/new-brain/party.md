# The party's base: the lead, the slot, the players, the call and the channel (`internal/brain/party`)

Notes of the `party-lead` lane (part of #1162, NB10, group 3). `internal/brain/party/` is the port of
`internal/botclient/partylead.go`, `partyslot.go`, `partyplayers.go`, `partycall.go` and the command
channel's rule of `channel.go`. The lane has **no entry** (no `feature_party.go`, no spec registration, so
no tag becomes due): the entry is `party-entry`'s, the follow side `party-follow`'s (`follow.go`), the spot
side `party-spots`'s (`spots.go`). Rule names and attribution are unchanged (`party`, `channel`:
`FeatureParty`, after `announce`, before `shots`). The package starts no goroutine, sends no frame itself
and reads no clock (the clock is the `now` of each call).

## What is the same

Every condition of the rule `party` (invite, oust, handover), the ends of an invitation (`InviteWait`,
`InviteRetry`, the 164, the refusals by id and text), the join queue and its `freePlaces`, the slot's
set, clearing and answers, the player-led-party rule, the players' join and invite me and the handover to a
player, `partyCall`, `carryTrip` and the channel's asks. Each mutation sits on the same side of the
pacer's `Allow` as before (the timeout of an invitation ends it before `Allow`; the queue pop and the
`invitee` after it; the oust's `ousted` mark after it; the handover's `asked` and `at` after it). The
white-box tests of the present brain (`party_lead_test.go`, `party_clear_test.go`, `party_command_test.go`,
`party_players_test.go`, `channel_test.go`) are ported to package tests with the same assertions, driven by
the events, the clock and a real `orders`, `spots` and `death`; the specs of `spec_party_lead_test.go` are
untouched and stay on the present brain (all 31 are tagged `party`, which has no entry).

## The retag

None. No spec is edited, retagged or split; `TestBrainRegistration` passes with the party unregistered.

## Hooks of the package

| Hook | Set by | Off |
| --- | --- | --- |
| `StoreOpen` | the store (its `active`) | false; `Self.StoreType != 0` still reads "store" (a store left open by an earlier session) |
| `WorkshopCall(now)` | the workshop (`workshops() && (ws.town \|\| ws.until.IsZero() \|\| huntOver(now))`) | false |
| `ArenaTrip` | the arena trip (the one `pvp.Hooks.ArenaActive` reads) | false |
| `Hunted` | playerhunting (`hunted`, `engaged`) | 0, 0: no hunt |
| `FollowHooks`, `SpotsHooks` | the follow and the spot side | their own types, empty here |

`Deps` holds `Orders`, `Spots`, `Death`, `Trip`, `Pvp`, `TownHops`, `Allow` and `React`. Each nil is the
feature off: `Orders` nil makes `Withdraw`, `Reply` and the handover's withdrawal no-ops, `Spots` nil no
reweigh and no leave, `Death` nil no reset, `Trip` nil no carry trip, `Pvp` nil no arena or duel, `TownHops`
nil no town spell, `Allow` nil lets every frame through (the kernel's send checks the gate again), `React`
nil does not bring the next decision forward. `FollowDeps` and `SpotsDeps` are embedded and empty: the
lanes of the two sides add their dependencies in their files.

## What the party sets (the entry's wire call)

| Package | Hook | From |
| --- | --- | --- |
| orders | `ClearSlot`, `SetSlot`, `Unparty`, `HeardJoin`, `InviteMe` | the methods of the same names |
| death | `ClearJoin(slot)` | `ClearJoin` (the slot, `PartyLeft` "timeout", the leave, the watch's reset) |
| status | `CarryTrip`, `PartyCall(now)` | `CarryTrip`, `Call` |
| status | `Stranded`, `Carried` | the spot side's (`strand.go`, party-spots) |
| spots | `LogNoCarryTrip(now)` | the spot side's (`crew.go`, party-spots) |
| orders | `DropPlans` | follow's (the defend plan; chained after partybuffer's) |
| partybuffer | `PartyTrip`, `TownOf` | follow's |
| orders | `DropWatch` | not the party's: it is a field of `orders.Hooks`, set by `wireDeath` to death's `ResetWatch` |

`SetSlot` sets the slot, `PartyLeft` "" , a join's leader (`link.Leaders`), a lead's listed members
(`link.Listed`) and the spot's reweigh, and clears no order: the orders drop their own standing order
before the hook (the decision of #1410 round 1; `orders.go` `Command`). The maps are the process's contract
(#1091): written as the present `setPartySlot` does, made when nil and set back on the link.

## What the entry calls (handlers, sends)

| Kernel name | Method | Note |
| --- | --- | --- |
| rule `party` | `Rule(now)` | pacing stated on it |
| rule `channel` | `ChannelRule(now)` | pacing stated on it |
| handler `partyLead` (early: SystemMessage, JoinParty, PartySmallWindowDelete, DeleteAll) | `LeadEvent(ev, now)` | before `Apply`: a dispersal counts the members it drops |
| handler `slotParty` (fought: the four party windows) | `SlotEvent(ev, now)` | after `Apply` |
| handler `spotJoin` (fought: PartySmallWindowAll) | `SpotJoin(ev, wasIn)` | `wasIn` is the party's state before `Apply`, which the entry reads before it (the present `brain.go` captures `inParty` the same way) |
| send hook of ActAnswerParty | `AnswerSent(a)` | the present `b.partyAnswered`; see the choices |
| `facts.BotParty` writer | none: `view.InBotParty(w, view.Slot(cfg))` | the entry writes the fact |
| the pvp's channel mate | none: `World.Channel.Mate(id)` | pvp reads it directly (`pvp/fight.go`) |

## Choices

1. **`partyAnswered`**: `Party.AnswerSent(a)`, a method with one job, called from the entry's `sent` hook.
   Follow's `leavePartySent` gets a method of its own in `follow.go`, so the two lanes never edit one
   `switch`. (Orders' `Sent` clears the withdrawal on the answer and calls `DropWatch`: that part is
   orders'.)
2. **`logNoCarryTrip` and its two fields** (`noTrip`, `noTripAt`) are `party-spots`': the spec lane calls
   those lines "spots lane" and `spots.Hooks.LogNoCarryTrip` is its hook. `crew.go` has the method
   so the shape is fixed; `carryTrip` is ported here (`CarryTrip`) because status reads it.
3. **Panel orders off**. The present rows `command` and `reply` run for every persona, so a persona with
   the party and no panel orders still withdraws and answers a join. Here the withdrawal and the reply
   are the orders' (`Orders.Withdraw`, `Orders.Reply`, read by the orders' rule `command`): with no `Orders`
   they are no-ops, and the handover of a join bot made leader sets `left` and sends nothing. The party
   does not work around that. The decision, which `party-entry` owns the wiring of: the party **needs** the
   orders; the entry decided otherwise: see "Panel orders off (choice 3)" below. A persona with panel orders
   off and the party on is the present brain's only case that differs, and it has no spec.
4. **`hunting()`**: its ids (`hunted`, `engaged`) have no owner on the new brain (playerhunting), so
   `Hooks.Hunted` gives them and the package keeps the rule on them (target or engaged, in sight, alive).
5. **The arena trip and the store** are hooks (`ArenaTrip`, `StoreOpen`): the present `pvp.arena.active()`
   and `store.active()` have no package yet. The workshop's town spell is one hook (`WorkshopCall`), the
   rotating town bot's is `TownHops.TownSpell()` read directly.
6. **The duel** is `Pvp.DuelRef(now).Phase != DuelIdle`, a challenge asked included, as the present
   `duel(now).Phase != DuelIdle` (not `facts.Duel.Active`, which starts at the countdown).
7. **`channelMate`** is `World.Channel.Mate`, which pvp reads; **`ChannelParty.Due`** stays botclient's
   (a method of its type, shared with the present brain). The ask pacing (`ChannelAskGap`, `ChannelRetry`,
   `ChannelRefresh`) is exported from botclient, not copied, so the two brains cannot drift.
8. **Names the package copies**: `slotNames` and `slotLeader` (view's are unexported), as partybuffer did.
   `inSlotParty`, `leading`, `partyNamed`, `slotted` are view's (`InBotParty`, `Leading`,
   `PartyMateNamed`, `Slotted`); `slotAnswer` is `view.SlotAnswer`, read by the prompts.
9. **Nil-safety beyond the present code**: the present brain dereferences the panel link in `setPartySlot`,
   `oust` and `heardJoin`; the package answers a brain with no link (`cfg.Link()` nil) as one with no slot,
   and a brain with no chat log as one that sends no join reply.
10. **Writing the frames**: `Action.SetKind` and `SetPayload` with `botwire`'s encoders (as warehouse and
    prompts do), so `botclient` needs no action constructor.

## Exports added to botclient

`surface_party.go`: `MsgLeftParty`, `MsgWrongTarget`, `MsgOnlyLeaderInvites`, `MsgPartyFull`,
`MsgAlreadyInParty`, `MsgWaitingForReply`, `MsgNoSuchInvitee`, `MsgIgnoredBy`, `MsgBlockedEverything`,
`MsgS1`, `InviteDetachedText`, `InviteJailedText`, `ReplyJoinPartyFull`, `ReplyJoinAskPrefix`,
`UserCommandChannelList`, `ChannelAskGap`, `ChannelRetry`, `ChannelRefresh`, `ChatLog.JoinAllows` and
`ClipChat`: names and wrappers, no logic (PQ11: allowed). The accessors of the channel and the link were
there already.

## Hand-off to party-follow and party-spots

The base fixes the shape: `Party` holds `follow follow` and `side spotSide`, built in `New` by
`newFollow(p, d.FollowDeps)` and `newSpotSide(p, d.SpotsDeps)`; `Hooks` embeds `FollowHooks` and
`SpotsHooks`, `Deps` embeds `FollowDeps` and `SpotsDeps`. Each lane replaces the file's empty types and
adds files of its own, and edits nothing else of the package: the follow side the member that follows (the
trip it makes after its leader, the strand, the raise, `Stranded`, `Carried`, the defend plan's drop,
`PartyTrip`, `TownOf`, `leavePartySent` as a method of its own), the spot side what the leader's party tells
spots (`Crew`, `ClaimHunt`, `PartyExpRates`, `MemberDie`, `LogNoCarryTrip`). What the lead side exports
and a side may call: `p.slot()`, `p.partyNamed`, `p.leading` is `view.Leading`, `p.ClearSlot`, the
lead's `partyPlayers`.

## Hand-off to party-entry

- The kernel names are reserved (`events.go`): `partyLead`, `slotParty`, `spotJoin`; the entry reads
  `wasIn` before `Apply` for `SpotJoin` and calls `AnswerSent` from its `sent` hook.
- Deps from the kernel: `Orders`, `Spots`, `Death`, `Trip`, `Pvp`, `TownHops` (`peek` each), `Allow` the
  pacer's gate check, `React` the kernel's `wakeBy(now + reactDelay)`.
- The Hooks above, all off today for the features that do not exist yet (store, workshop, arena trip,
  playerhunting).
- Choice 3: wire the orders for the party or refuse the set.
- The wiring test of the slot (the hooks set, `feature_partybuffer_test.go`'s form) is the entry's.

## Stale after this change

`docs/new-brain.md` is not edited (it would serialize the lanes): its upward-call counts for the party row
(65) and the notes of section 5 that name the party as the future owner of the hooks above are done here.

## Rewrite rate

Present: `partylead.go` 546 (of which `LeadPolicy`, 66 lines, and `statusErrand` stay or move to the kernel's
errand fact), `partyslot.go` 207, `partyplayers.go` 105, `partycall.go` 40, `channel.go` 188 (the model and
`Due` stay). New: `party.go` 182, `lead.go` 338, `slot.go` 205, `players.go` 109, `call.go` 69, `channel.go`
68, `follow.go` 31, `spots.go` 29, `doc.go` 37 (1,068 lines), and tests of about 1,300 lines.

## The entry (`party-entry`)

`internal/brain/feature_party.go` is the entry of the package: the place `party`, the feature
`FeatureParty`, the tag `party`. The notes of `party-follow.md` and `party-spots.md` give what each side
sets and calls; this section is what the entry decided.

**Rows.** `raise`, `party`, `channel`, `assist`, `leader` (death's body, `Death.Leader`; the row is the
party's), `pull`, `follow`. `fare` and `craftgive` were absent until the party-fares lane (docs/new-brain/party-fares.md): they, `FareHold`
of trip and the keeper and receiver hooks of loot are the party's now, under the tag `fares`. The workshop,
arena, store and hunt hooks of `party.Hooks` are the owning feature's, set in its own wire (`WorkshopCall` by the
workshop, `ArenaTrip` by the arena, `StoreOpen` by the store, `Hunted` by player hunting) and off with it.

**Both sides of `World.Apply`.** Before: `holdParty` (a template name: it writes `Record.InParty` and
`Record.Member`, the membership as it stood), `partyLead` (SystemMessage, JoinParty, the two deletions),
`partyTrip` (TeleportToLocation, in the dying slot). After: `slotParty`, `spotJoin` (reads `Record.InParty`),
`partyEnd` (a template name: reads both fields of the record), `raiseProposed`, `mateHit` (every hit of an
Attack, one for a MagicSkillUse: `MateHit` and `FoughtHit`, the party's memory of the players it traded blows
with, #1604). `TestPartyHoldsTheMembershipBeforeApply` feeds a deletion and asserts the
head back is armed from the record, not from the applied world.

**The raise of a stranger** (#1604, `party/raise_stranger.go`, the new brain's alone) is rule `raise` too:
it runs with no member of the party dead ([members](../parties/members.md#events)). It reads death's combat
zone fact (`InCombatZone`) and pvp's war mark and opponent records.

**The raised bot** (#1701) is death's: rule `leave` (`death/raised.go`), the new brain's alone, the row
right after `raise` (`NewRuleNames`). Rule `raise` reads two facts of death: `Overrun` (the pack it
waits out at a corpse) and `MustLeave` (it does not hold its turn then). While a raised bot's Scroll of
Escape is under way (`Recalling`), row `escape` holds every rule below it, and the combat feature's
`Escaping` hook is the supply trip's recall or death's.

**Before the first rule.** `endJoinTrip`, `partyStrandTick`, `carryTick`, `headBackTick`, the filter
`playerTown` (`TownTick`: the errands marked stays wait) and `tripToBotLeader`, in the slots of
`beforeFirstRule`. The wake sources are the follow's re-path, the defend plan and the strand's settle.

**Send hooks.** `leavePartySent` reads two kinds, `ActLeaveParty` (`LeavePartySent`) and `ActAnswerParty`
(`AnswerSent`): the name `answerPartySent` is prompts' and a hook name has one supplier, so the answer's
record sits in the party's own name rather than a new name in `send.go`. `runToggleSent` is `FollowSent`;
`raiseSent` is `RaiseSent`, which runs before combat's `usedAtSent` records the item: `HoldCast` and
`ItemSent` write different fields, so the order does not matter (`spec_raise_test.go` holds it).

**Chains.** Spots' `Left` and orders' `DropPlans` are single functions: the party chains the one wired before
it (farming's, the party buffer's) and runs it first (`TestPartyChainsWhatWasWired`).

**The raise scrolls are the party's want.** `Party.Wants` (new, `wants.go`) is the party's provider on the
needs list: the Scrolls of Resurrection up to `Supply.RaiseScrolls`, a rider of the supplies tier, as the
present `raiseScrollWants`. A persona that does not name the party has no raise rule and now buys none
(the present brain buys them for a bot in a party whatever it names); `TestSpecShopWantsRaiseScrolls`
names `FeatureParty` in its rows' persona, its assertions as they were.

**The visitors.** Every errand visitor takes the party's answers (`Visitor.SetParty`), so the kernel keeps
each one a feature builds: `Brain.visitor(cfg)` replaces `errand.NewVisitor` in the feature files of
classchange, dyes, multisell, sevensigns, shop, training, trip and warehouse (one token each), and
`TestNoFeatureBuildsAVisitorApart` fails a feature file that builds one itself. The Newbie Guide's visitor
stays direct: it is picked by its own loop and has no party.

**The training hold.** `Hooks.Held` is the present `trainHeld` (a leader carrying a stranded member and
farming no spot, a member its party carries), written in the entry over `view.Carrying`, `Spots.Farm` and
`Party.Carried`.

**Panel orders off (choice 3).** The entry does not refuse a set with the party and no panel orders. The
orders' hooks are then nil, so a join, an invitation to the bot and a withdrawal are not heard and the bot
sends no reply, and a stranded member's withdrawal and a handover are not sent either; the party's own
rows still run. Every party persona composes the hunting core, which names the panel orders. No spec
covers a set like that.

**The specs.** The specs due with the party are registered (`spec_brains_party_test.go`,
`spec_brains_partyrooms_test.go`), the limits check on each. Retags and splits, the assertions unchanged:

- `TestSpecPartyCarryTrip` split: its member-carried row holds the leader's trip for the fare, which was the
  trade's, so it stayed unregistered, tagged `trade`; the other two rows are `TestSpecPartyNoCarryTrip`
  (registered), both over the helper `psCarryTrip`. The party-fares lane registered the whole spec.
- `TestSpecStatus` split: the 61 rows the brain covers stay in it (registered); the 14 whose histories need
  an absent feature (the fare's hold: `CarryTrip`; `EarnHour`; the workshop's `PartyCall`, `HuntTargets`,
  `Spoils`, `Attacks`; `SignsEvents`; the market's `Sells`, `Found`, `OrderKills`; `Crafter` twice;
  `Ledger` twice) are `TestSpecStatusLater`, tagged `trade, market, workshop, crafting, valuables`. A
  row is the later one's by its `later` field, and each spec plays the histories its rows name; the two
  builders of `statusLife` and `statusKept` are `newSpecBuilt` (the builder, not an assertion).
  `TestSpecStatusFields` reads the rows of both.
- `TestSpecLateAnswerOfAGivenUpSegment`, `TestSpecLateBlockedCorrectionOfAGivenUpSegment` and
  `TestSpecForeignBlockedCorrectionBeforeASegmentsAnswer` were tagged `walk`, which names a package, not a
  feature, so no entry could make them due. Retagged `kernel` (comment only), registered here: `party` was
  the tag they waited for.
- Six specs built the present brain with `newSpecOf(..., botclient.NewBrain|LoggingBrain)`; they build
  through `newSpecBuilt` and `newSpecLogged`.

**The visitors of later entries.** `Brain.visitor` sets the party's answers itself when the party is wired
already (an entry placed after `party` in the layer order), so the party's own loop is for the visitors of the
entries below it. `TestPartyReachesAVisitorOfALaterEntry` wires one after the party.
