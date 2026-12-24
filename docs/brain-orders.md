# The orders of the brain

What must run before what in the three places where the brain calls one feature after another:
`Brain.handle` (an event), `Brain.decide` (a decision) and `Brain.send` (a frame). It is the input
of the new brain's event lists and rule table (`docs/composition.md` section 1, BT4, NB3, NB4).

**Verdicts.** A place is **matters** when a swap loses something for good (state destroyed, a
one-shot mark read before it is made) or changes what the bot sends or records beyond a delay. It
is **free** when the two hooks act on different events or different state, commute, or the later
reader runs again and reads the same state, so a swap only delays by one of its own periods.

A spec of an order names both features (`// Features:` over `TestSpecOrder...`, in
`internal/botclient/spec_orders*_test.go`): in phase 2 it runs for a brain only when both are in its
list. A change that adds a hook to one of the three functions adds its row here.

## `handle`: before `World.Apply`

In call order. `World.Apply` replaces or clears what these read.

| # | Hook | Acts on | Verdict | Why, and the spec |
| --- | --- | --- | --- | --- |
| 1 | `meterEvent` | every event (time), `InventoryUpdate` | matters | reads the count a stack had before this update. `TestSpecOrderMeterBeforeApply` |
| 1a | `meterEvent` before `meter.fighting =` (after Apply) | every event | matters | the stretch since the last event is counted under the combat state it ran in. `TestSpecOrderMeterBeforeCombatState` |
| 1b | `meterEvent` before the hooks that pause or end a spot stay (`stayPause`, `leaveSpot`, `diedAtSpot`) | every event | matters | they read the fighting minutes into the stay's record. `TestSpecOrderMeterBeforeStayEnd` |
| 2 | `observeWalk` | walk answers, `TeleportToLocation`, two more | free | it stores the answer's lag (`Self.answerLag`), which `Apply` reads only to choose whether the same answer retargets the move in progress or starts afresh: run late, that one answer's modeled arrival shifts, a delay |
| 3 | `doors.Observe` | door frames | free | writes the shared door table only; no hook of `handle` reads it |
| 4 | `partyLeadEvent` | `JoinParty`, `SystemMessage`, party window delete | matters | a disbanded party's member names are read before `Apply` clears them. `TestSpecOrderPartyLeadBeforeApply` |
| 5 | `valuableSaleEvent` | `SendTradeDone` | matters | `Apply` clears the trade it counts. `TestSpecOrderValuableSaleBeforeApply` |
| 6 | `handoverEvent` | `SendTradeDone`, `SystemMessage` | matters | the hand-over is told by the open trade's partner. `TestSpecOrderHandoverBeforeApply` |
| 7 | `fareEvent` | `SendTradeDone`, `SystemMessage` | matters | the fare is told by the trade's partner. `TestSpecOrderFareBeforeApply` |
| 8 | `craftGiveEvent` | `SendTradeDone`, `SystemMessage` | matters | the crafting hand-over is told by the trade's partner. `TestSpecOrderCraftGiveBeforeApply` |
| 9 | `enteredDeadEvent` sets `enteredDie` | `Die` | matters | reads `Self.Dead` before `Apply` sets it; `karmaEvent`, `deathLog`, `recordDeath`, `stayDeathEvent` and `stayEvent` read the mark, so it is set before all five. `TestSpecOrderEnteredDeadBeforeDeathRecord` |
| 10 | `karmaEvent` | `Die`, `DeleteObject` | matters | the killer is read from the attackers, which the bot's own `Die` clears. `TestSpecOrderKarmaBeforeApply` |
| 11 | `partyTripEvent` | the leader's `TeleportToLocation` | matters | the gatekeeper is told by where the leader stood. `TestSpecOrderPartyTripBeforeApply` |
| 12 | `deathLog`, returns the penalty mark | `Die`; the mark on every event | matters | the record reads the attackers and `Self.Dead`; the mark is the penalty before `Apply`. `TestSpecOrderDeathLogBeforeApply` |
| 13 | `recordDeath` | `Die` | matters | the breaker's record reads the attackers and `Self.Dead`: after `Apply` the bot is dead and nothing is recorded. `TestSpecOrderDeathBreakerBeforeApply` |
| 13a | `stayDeathEvent` | `Die` | matters | the bot's own death to a monster: the `Die` clears the attackers the stay's killer kind is read from (`killer`, `attackerNPC`), so it notes `monsterDied` before `Apply`; it reads `enteredDie` (row 9), so it follows 9. `TestSpecOrderStayDeathBeforeSpotLeave`. The new brain: the handler `stayDeath` in the `Die` slot after `recordDeath` (`events.go`) |
| 14 | `buffLapseEvent` | `PartySpelled` | matters | the lapses are the buffs the member's old list had. `TestSpecOrderBuffLapseBeforeApply` |
| - | `inParty`, `member` captured | every event | matters | `spotJoinEvent` and `partyEndEvent` compare membership before and after. `TestSpecOrderSpotJoinAfterApply` |

Among themselves, apart from 9, these are free: they act on different events, or on the same event
with disjoint state. `handoverEvent` and `craftGiveEvent` both take `SendTradeDone`, but one trade
window belongs to one errand, so only one of them finds its own trade. `observeWalk` and
`leaderEvent` both land the escape breaker, which is idempotent.

## `handle`: after `World.Apply`, before the switch

| Hook | Acts on | Verdict | Why, and the spec |
| --- | --- | --- | --- |
| `World.Apply` before every row below | | | each row says whether it reads what `Apply` wrote |
| `trail.observe` | every event while alive | matters | samples the HP this event set; `deathLog` of a later death prints it. `TestSpecOrderTrailAfterApply` |
| `penaltyLog` | every event | matters | compares the applied penalty with `deathLog`'s mark. `TestSpecOrderPenaltyLogAfterApply` |
| `petEvent` | `PetInfo` | free | reads the event alone and writes a log-once flag |
| `pvpEvent` | PvP, siege, Olympiad and guard events | matters | builds opponents and guard targets from the applied world, and drops the war marks when the bot's own clan there has changed. Its return, `pvpAt`, is read by the tail below. `TestSpecOrderPvPAfterApply` |
| `meter.fighting =` | every event | matters | see 1a |
| `leaderEvent` | teleport, `CharInfo`, `SystemMessage`, party windows | matters | the watch on the leader is taken from the applied party. `TestSpecOrderLeaderWatchAfterApply` |
| `slotPartyEvent` | party windows | matters | reads the new leader from the applied party. `TestSpecOrderSlotPartyAfterApply` |
| `spotJoinEvent` | `PartySmallWindowAll` | matters | the applied party against the captured `inParty`. `TestSpecOrderSpotJoinAfterApply` |
| `partyEndEvent` | every event | matters | the applied party against the captured `inParty`, `member`: a stranded bot that joins a party is carried by it. `TestSpecOrderPartyEndAfterApply` |
| `partyClaimEvent` | `PartySmallWindowDeleteAll` | free | reads only the bot's own id, which no event changes |
| `inviteEvent` | `TradeStart`, `SystemMessage` | free | reads the event alone |
| `roomEvent` | party room frames, one message | free | reads the event and the bot's own id |
| `reweighSpot` | every event | matters | weighs the spot claim by the applied party. `TestSpecOrderSpotWeightAfterApply` |
| `stayEvent` | every event while a stay runs | matters | reads the applied HP. `TestSpecOrderStayAfterApply`. Before the switch: the bot's own `Die` ends the stay in `diedAtSpot`, so the death is counted first. `TestSpecOrderStayDeathBeforeSpotLeave` |
| `earnEvent` | blows, `Die`, `DeleteObject` | free | reads an object's kind and flags, which those events do not change |

Among themselves they are free. `slotPartyEvent`, `spotJoinEvent` and `reweighSpot` all touch the
spot claim, and releasing a claim before or after reweighing it releases the same weight.
`leaderEvent` and `slotPartyEvent` both see the slot's party, but `slotPartyEvent` clears the slot
only when a stranger leads, where the watch does not depend on it. `spotJoinEvent` before
`partyEndEvent` changes nothing: a bot that holds a spot has no reason for holding none, so it is
not stranded before or after leaving it.

## `handle`: the switch

Every arm runs after all the rows above. The arm hooks act on what `pvpEvent` recorded from the
same event only through the duel, war and Olympiad state, which a blow does not change.

| Arm | Order | Verdict | Why, and the spec |
| --- | --- | --- | --- |
| `LeaveWorld`, `ServerClose`, `connLost` | they return after every row above | free | no hook follows them |
| `ActionFailed` | `engaged` cleared, `lootFailed`, logout refusal | free | three separate states |
| `SystemMessage` | `spoilEvent` before `castRefused` | matters | a refused Sweeper counts only while its cast is in flight, which `castRefused` ends; without the sweep's own hold the sweep rule keeps the decision for the skill hold. `TestSpecOrderSpoilBeforeCastRefused` |
| | `corpseEvent` before `castRefused` | matters | on 109 the corpse is dropped only while the cast is in flight. `TestSpecOrderCorpseBeforeCastRefused` |
| | `spoilEvent` and `corpseEvent` | free | `spoilEvent` acts only while the last cast was Spoil or Sweeper, `corpseEvent` only while it was a kit's corpse skill, and neither is both |
| | `castRefused` before the thirteen after it | free | `raiseProposed` takes a message `castRefused` ignores; none of the other twelve reads `castAt` or a skill hold |
| | `raiseProposed` to `exchangeMessage` | free | each takes its own messages while its own errand step runs and writes that errand's state; where two take one id (not enough adena, MP or slots) they write different state |
| `ExAutoSoulShot` | one write | free | |
| `MyTargetSelected`, `TargetUnselected`, `AutoAttackStop`, `ChangeWaitType` | plain writes | free | separate fields |
| `MoveToPawn` | `storeThreat` | free | one call |
| `TeleportToLocation` | `gk` read before `tripTeleported` | matters | `tripTeleported` ends the trip the flag is read from; the arena and supply trips tell their own gatekeeper landing by it. `TestSpecOrderGatekeeperFlagBeforeTripEnd` |
| | `lootEvent`, the marks, `stayPause`, `arenaTeleported`, `siegeTeleported`, `shop.teleported`, `shadowTeleported`, `exchangeTeleported` | free | separate errands, separate state |
| | `tripTeleported` and `supplyTeleported` | free | `tripTeleported` keeps the `onward` count `supplyTeleported` reads |
| | `shop.teleported` and `townArrival` | free | both leave the shop due now and keep its round count |
| `UserInfo`, `Revive` | plain writes | free | separate fields |
| `Attack` | `landed`, `leaderHit`, `mateHit`, `lootEvent` | free | separate state; `mayFight` in two of them only expires timed state |
| `MagicSkillUse` | `standCaster` before `castAt` is cleared | matters | it stops the caster only for the cast in flight. `TestSpecOrderStandCasterBeforeCastEnd` |
| | `onceCast` before `castAt` is cleared | matters | it records the skill only for the cast in flight. `TestSpecOrderOnceCastBeforeCastEnd` |
| | `servitorBuffStarted` and the clear | free | it reads the event, the servitor and its own state, never `castAt` |
| | `spoilEvent` and `corpseEvent` | free | they delete from different maps (spoil marks, corpses) and read no `castAt` here |
| | `unseen`, `landed`, `leaderHit`, `mateHit`, `lootEvent` | free | separate state |
| `MagicSkillCanceled`, `DropItem`, `SpawnItem`, `GetItem` | one call | free | |
| `Die` | `corpseEvent` before `spoilEvent` | matters | `spoilEvent` forgets the spoil mark of a dead monster that cannot be swept, and `corpseEvent` leaves a spoiled one alone by that mark. `TestSpecOrderCorpseBeforeSpoilOnDie` |
| | `deathLog` (before Apply) before `diedAtSpot` | matters | the record names the spot `diedAtSpot` leaves. `TestSpecOrderDeathLogBeforeSpotLeave` |
| | `servitorDied` and `diedAtSpot` | free | one `Die` names the servitor or the bot, not both |
| | the clears, `forgetOnce`, `forgetSide`, `closeStore` | free | separate state |
| `DeleteObject` | all seven | free | each drops the object from its own table |
| `NpcHtmlMessage` | the eleven page hooks | free | each takes only the page of its own NPC visit's step and writes that visit |
| `AcquireSkill*`, `CreatureSay` | one call | free | |
| the four item lists | `answerInspect` first | free | the inspection reads the shadow mana stamps before `shadowSeen` restamps them; the server restamps a worn shadow item every minute, so no whole minute elapses |
| | `noteShopGear`, `buyInventory`, `noteShopGear` | free | a buy store and a shop visit never run together, and both add to one set |
| | `shadowSeen` to `warehouseEvent` | free | each errand reads its own step; `shopEvent`, `marketEvent`, `orderEvent` and `warehouseEvent` write their own visits |
| `Warehouse*List`, `RecipeBookItemList`, `RecipeItemMakeInfo`, `HennaEquipList`, `HennaInfo`, `ChooseInventoryItem`, `EnchantResult`, store and workshop manage lists, `PrivateStoreListBuy`, `RecipeShop*` | one call | free | |
| `MultiSellList` | `signsList`, `shadowList`, `exchangeListPage` | free | three errands, each with its own trip |
| `PrivateStoreListSell` | `marketEvent`, `readListing` | free | the visit and the listing table are separate |

**The tail.** It runs after the arm and reads `pvpAt`: a PvP event's reaction moves an armed one
earlier and never later. The other hooks that arm `reactAt` (`lootEvent`, `partyEndEvent`) only
arm it when it is unarmed or later, so their order with the tail is free.

## `decide`: the calls before the first rule

The table (play or store) is chosen first, from the store's state. Every call below runs before
the first rule.

| Call | Verdict | Why, and the spec |
| --- | --- | --- |
| `projectTick` | free | `chainTick` and `demandTick` read the project on their own timers: a swap plans one period late |
| `syncValuables` | free | `endStaleRound`, `chainTick` and `demandTick` read the ledger again at their next pass |
| `endStaleRound` | free | releases are read again at the next replan |
| `listingsTick` | free | the planners read listings again at their next replan |
| `chainTick` | free | what it publishes is read again at the next `demandTick` |
| `demandTick` | free | rate limited by its own timer |
| `summonReady = summonGate()` | free | `headBackTick` and the rules read the gate again at the next decision |
| `karmaTick` | free | it acts when a karma bot's karma clears; the calls after it see the released spot one decision later |
| `groundLogTick` | free | it only writes the ground-pile line (#1391) and changes nothing the bot does; its own spacing and the Bot's keep it from writing twice |
| `endJoinTrip` before `tripToBotLeader` | matters | with the member's own gatekeeper trip still on, `tripToBotLeader` can plan no path and the member leaves the party. `TestSpecOrderJoinTripBeforeFollowTrip` |
| `partyStrandTick` | free | if `tripToBotLeader` ran first it would find no way back itself and leave the party too; the others read the party it left at the next decision |
| `carryTick`, `purseTick` | free | `carryTick` removes the claim a purse hangs on, whichever runs first |
| `keeperTick` | free | nothing after it reads the loot orders |
| `headBackTick` | free | it needs no party, the two after it need one |
| `karma` (read) and `stays = bufferStays` | matters | the first filter: computed before the rows, or no row is skipped. `TestSpecOrderKarmaFilterBeforeRules`, `TestSpecOrderBufferStaysBeforeRules` |
| `stays = playerTownTick \|\| stays` | matters | the second filter. It runs first in the `\|\|` so its own upkeep is never short-circuited. `TestSpecOrderPlayerTownBeforeRules` |
| `tripToBotLeader` | free | the travel rule reads the trip it planned at this or the next decision |

`bufferStays` and `playerTownTick` share only a cache of towns. `playerTownTick` and
`tripToBotLeader` take a player's and a bot's party, never both.

## `send`: after a frame

Every hook runs after `pace.allow` and `out.Send`: a frame the pacer refused leaves no record, so
the errand asks again. `TestSpecOrderSendBeforeRecord`. The limits themselves are the limit
check's (#1089).

| Hook | Acts on | Verdict | Why, and the spec |
| --- | --- | --- | --- |
| `pace.sent`, `metrics.Sent` | every frame | free | read by the pacer's next probe and the registry |
| `guardSent` before `fightSent` | attack, cast | matters | `fightSent` counts a cast as a blow only by the mark `guardSent` sets for this cast. `TestSpecOrderGuardBeforeFightCount` |
| switch: `engaged`, `opened`, `attempt` | attack | free | separate state |
| switch: cast marks, `skillToggledAt`, `attempt`, `holdSkill`, `buffSent`, `upkeepSent`, `raiseSent`, `interruptSent` | cast | free | each writes its own record from the action; `raiseSent` holds the skill only for an item |
| switch: `servitorSent`, the move and sit writes, `challengeSent`, the appear, restart and prompt answers, `escape.asked`, the party and clan answers, shots, walk and run, `chatSent`, the announce pop | one kind each | free | one action has one kind |
| switch: `usedAt`, `supplyTrip.sent`, the `scrollAt` mark, `cureSent`, `raiseSent` | item use | free | `supplyTrip.sent` stamps the escape and does not change whether the trip is active, which the mark reads |
| `orders.reply` cleared | the reply's kind | free | no later hook reads it |
| `metrics.NavSegment`, `meterSegment` | walk, talk | free | `meterSegment` reads the segment about to be taken, which `walk.sent` copies and does not change |
| `walk.sent` | walk, move, talk, escape | free | writes the walker only |
| `roomSent`, `tradeSent` | room and trade frames | free | different kinds |
| `train.sent`, `trip.sent`, `newbie.sent`, `signs.sent`, `shadow.sent`, `exchange.sent`, `class.sent`, `olympiadSent`, `siegeSent`, `dyes.sent`, `ench.sent`, `shop.sent`, `market.sent`, `orderSent`, `wh.sent`, `learn.sent`, `craftSent`, `gear.sent`, `storeSent`, `loot.sent` | their own marked actions | free | each takes only the action its own rule marked and writes its own errand; `newbie.sent` reads the level and `learn.sent` the recipe books, which no hook of `send` writes |

## Around the three

`wake` calls `tidyPartyClaim` and `resolveOrder` before `decide`, and `standDieCheck`,
`publishStatus`, `send` and `edgeCross` after it. They are outside this list.
