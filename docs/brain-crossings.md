# Brain crossings

Generated: do not edit. Regenerate with

    go test ./internal/botclient -run TestBrainCrossings -update-brain-crossings

The two tables of ME1 (docs/composition.md section 8, #1131), measured on the
non-test files of `internal/botclient` by `crossings_test.go`. A feature
below is a package of the new brain (docs/new-brain.md section 1). Which file is
which one, which part of a file it is not measured apart from, and which types
are kept, is `internal/botclient/testdata/crossing_features.txt`. They are
measurements and enforce nothing.

Brain code is every method of `Brain` and, outside the core files, everything
that is not a kept type or a method of one. A count is of places in the source.
A write is an assignment to the field or into what it holds, a key of a
composite literal, or the taking of its address. A call is a method named,
called or not, or a function that takes a `*Brain`. An owner is the feature of
the file that declares the field's struct, the method or the function.

## Crossings

What the files of one feature (from) select of another's (to), `Brain`'s own fields apart.
Each name has its count: r read, w write, c call.

| from | to | reads | writes | calls | names |
| --- | --- | ---: | ---: | ---: | --- |
| arena | combat | 0 | 0 | 6 | `Brain.attackers` c1, `Brain.bowEquipped` c1, `Brain.disengage` c1, `Brain.fight` c1, `Brain.mayFight` c1, `Brain.sitDown` c1 |
| arena | errand | 0 | 0 | 2 | `npcVisit.active` c2 |
| arena | gear | 0 | 0 | 1 | `Brain.townFare` c1 |
| arena | kernel | 0 | 0 | 1 | `Brain.toggle` c1 |
| arena | party | 1 | 0 | 3 | `Brain.adena` c2, `Brain.inBotParty` c1, `partyStrand.carried` r1 |
| arena | playerhunting | 0 | 0 | 2 | `Brain.aboveStand` c1, `Brain.nearestPlayer` c1 |
| arena | pvp | 14 | 12 | 12 | `Brain.arenaAt` c6, `Brain.casting` c1, `Brain.duel` c1, `Brain.fightRule` c1, `Brain.immobile` c1, `Brain.inDuel` c1, `Brain.spiritshotCharged` c1, `Duel.Phase` r1, `arenaPos.Arena` r8, `arenaPos.Edge` r3, `guardState.escFor` r1, `pvpWorld.arena` r1 w11, `pvpWorld.guard` w1 |
| arena | spots | 1 | 0 | 6 | `Brain.leaveSpot` c1, `Brain.locate` c2, `Brain.locatePlace` c1, `Brain.navDistance` c1, `spotVisit.arrived` r1, `spotVisit.farming` c1 |
| arena | status | 0 | 0 | 2 | `Brain.nearestTown` c2 |
| arena | supplytrip | 0 | 0 | 3 | `Brain.onFoot` c2, `supplyTrip.active` c1 |
| arena | trip | 4 | 1 | 5 | `Brain.planPath` c1, `Brain.ruleTravel` c3, `Brain.wayBack` c1, `travelTrip.onward` r2 w1, `travelTrip.v` r2 |
| arena | walk | 0 | 0 | 3 | `Brain.goTo` c3 |
| buffs | combat | 0 | 0 | 1 | `Brain.attackers` c1 |
| buffs | gear | 0 | 0 | 1 | `Brain.gearClass` c1 |
| buffs | shop | 0 | 0 | 1 | `Brain.carried` c1 |
| buffs | spots | 1 | 0 | 1 | `spotVisit.arrived` r1, `spotVisit.farming` c1 |
| buffs | usemeter | 2 | 0 | 4 | `Brain.restockOf` c1, `Brain.supplies` c1, `Brain.tripCount` c1, `Brain.weightCap` c1, `supply.count` r1, `supply.item` r1 |
| chat | kernel | 2 | 2 | 1 | `Brain.between` c1, `alarm.armed` w1, `alarm.at` r2 w1 |
| chat | valuables | 2 | 1 | 2 | `Brain.ruleWhisper` c1, `Brain.whisperSent` c1, `whisperOut.to` r1, `whisperQueue.out` r1 w1 |
| clan | crafting | 6 | 0 | 0 | `CraftOrder.By` r1, `CraftOrder.Count` r1, `CraftOrder.Member` r1, `CraftOrder.Product` r1, `CrafterEntry.Recipes` r1, `CrafterEntry.ShotGrades` r1 |
| clan | gear | 0 | 0 | 3 | `Brain.keepsForSet` c1, `Brain.upgrade` c1, `Brain.worn` c1 |
| clan | project | 1 | 0 | 3 | `Brain.projectClanRows` c2, `Brain.projectToClan` c1, `projectBook.open` r1 |
| clan | shop | 0 | 0 | 1 | `Brain.keeps` c1 |
| clan | shots | 5 | 0 | 3 | `Brain.fallsBack` c1, `Brain.shotTable` c2, `shotItem.beginner` r2, `shotItem.grade` r3 |
| clan | usemeter | 5 | 0 | 1 | `Brain.supplies` c1, `supply.count` r1, `supply.extra` r1, `supply.item` r3 |
| clan | valuables | 0 | 0 | 1 | `Brain.valuable` c1 |
| clan | warehouse | 16 | 3 | 2 | `WarehouseRequest.Deposit` r2 w2, `WarehouseRequest.Withdraw` r1 w1, `WarehouseRequest.empty` c2, `WarehouseStatus.Contents` r2, `WarehouseStatus.Deposit` r1, `WarehouseStatus.Known` r2, `WarehouseStatus.Withdraw` r1, `warehouseErrand.running` r1, `warehouseErrand.status` r6 |
| classchange | errand | 9 | 1 | 11 | `Brain.approach` c1, `Brain.giveUp` c3, `Brain.pickVisit` c1, `npcVisit.active` c4, `npcVisit.obj` r6, `npcVisit.opened` r1 w1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| classchange | kernel | 0 | 0 | 2 | `Brain.build` c2 |
| classchange | olympiad | 0 | 0 | 2 | `Brain.nobleDue` c2 |
| classchange | training | 0 | 2 | 0 | `trainerVisit.doneLevel` w1, `trainerVisit.needSP` w1 |
| combat | gear | 0 | 0 | 1 | `Brain.reported` c1 |
| combat | kernel | 1 | 0 | 25 | `Brain.build` c11, `Brain.flee` c2, `Brain.stepState` c3, `Brain.toggle` c3, `Brain.wornKind` c1, `holds.held` c2, `holds.prune` c1, `holds.set` c2, `stepState.player` r1 |
| combat | olympiad | 0 | 0 | 1 | `Brain.olympiadFoe` c1 |
| combat | orders | 0 | 0 | 1 | `Brain.assisted` c1 |
| combat | party | 0 | 0 | 2 | `Brain.inBotParty` c1, `Brain.leading` c1 |
| combat | partybuffer | 1 | 0 | 7 | `Brain.buffsMembers` c1, `Brain.castOn` c6, `assistPlan.target` r1 |
| combat | partypvp | 0 | 0 | 3 | `Brain.partyFoe` c1, `Brain.selfHealer` c2 |
| combat | pvp | 0 | 0 | 33 | `Brain.castInRange` c1, `Brain.duelFoe` c1, `Brain.fightKind` c1, `Brain.fightRule` c2, `Brain.immobile` c5, `Brain.inDuel` c1, `Brain.longCastHeld` c1, `Brain.meleeInRange` c1, `Brain.moveOK` c5, `Brain.pkFightBack` c1, `Brain.poleHeld` c1, `Brain.poleReposition` c1, `Brain.pvpCast` c1, `Brain.sameArena` c1, `Brain.selectPending` c1, `Brain.skillData` c2, `Brain.spiritshotCharged` c1, `Brain.standIn` c2, `Brain.stepHeld` c3, `Brain.swingHeld` c1 |
| combat | rest | 0 | 0 | 1 | `Brain.restWithheld` c1 |
| combat | servitor | 0 | 0 | 3 | `Brain.liveServitor` c1, `Brain.servitorLeading` c1, `Brain.servitorOrder` c1 |
| combat | shop | 0 | 0 | 7 | `Brain.castReady` c7 |
| combat | siege | 0 | 0 | 2 | `Brain.sameField` c1, `Brain.siegeAlly` c1 |
| combat | spots | 2 | 0 | 0 | `spotCand.i` r2 |
| combat | walk | 13 | 0 | 16 | `Brain.goTo` c2, `Brain.standing` c2, `Brain.walker` c4, `segment.from` r1, `segment.to` r2, `walker.chaseWet` c1, `walker.lineOpen` c1, `walker.nav` r4, `walker.next` r1, `walker.plan` r1, `walker.route` r4, `walker.segmentOK` c2, `walker.sightOpen` c2, `walker.standPoint` c1, `walker.standPointWhere` c1 |
| corpse | combat | 1 | 0 | 4 | `Brain.attackers` c1, `Brain.castPending` c2, `Brain.castReach` c1, `reach.rng` r1 |
| corpse | kernel | 0 | 0 | 6 | `Brain.build` c5, `Brain.toggle` c1 |
| corpse | pvp | 0 | 0 | 5 | `Brain.bystander` c1, `Brain.radiusOf` c2, `Brain.skillData` c2 |
| corpse | servitor | 0 | 0 | 1 | `Brain.summonAffords` c1 |
| corpse | shop | 0 | 0 | 1 | `Brain.castReady` c1 |
| corpse | spoil | 1 | 0 | 0 | `spoilMark.state` r1 |
| crafting | chat | 0 | 0 | 4 | `chatLog.count` c2, `chatLog.full` c2 |
| crafting | clan | 0 | 0 | 1 | `Brain.shotGradesNow` c1 |
| crafting | gear | 0 | 0 | 1 | `Brain.gearItem` c1 |
| crafting | kernel | 0 | 0 | 4 | `Brain.between` c3, `Brain.reactDelay` c1 |
| crafting | multisell | 11 | 9 | 2 | `Brain.plannedExchange` c2, `exchangeErrand.refused` r1, `exchangeOffer.batch` r1 w1, `exchangeOffer.buy` r1 w1, `exchangeOffer.cost` w1, `exchangeOffer.crystals` r3 w1, `exchangeOffer.gear` r2 w1, `exchangeOffer.item` r1 w1, `exchangeOffer.spend` r2 w2, `exchangeOffer.src` w1 |
| crafting | orders | 13 | 5 | 1 | `Brain.askAuthority` c1, `command.count` r9 w3, `command.item` r3 w1, `command.kind` r1 w1 |
| crafting | party | 0 | 0 | 1 | `Brain.wakeBy` c1 |
| crafting | shop | 0 | 0 | 4 | `Brain.carried` c2, `Brain.floor` c2 |
| crafting | store | 8 | 0 | 2 | `Brain.buyListable` c1, `Brain.buyPrice` c1, `buyListed.gear` r1, `buyListed.row` r1, `buySession.held` r2, `buySession.rows` r1, `storeState.buy` r3 |
| crafting | warehouse | 25 | 5 | 1 | `WarehouseRequest.Deposit` w2, `WarehouseRequest.Look` w1, `WarehouseRequest.Withdraw` w1, `WarehouseRequest.empty` c1, `WarehouseStatus.Contents` r7, `WarehouseStatus.Deposit` r2, `WarehouseStatus.Known` r2, `WarehouseStatus.Withdraw` r2, `warehouseErrand.private` r4, `warehouseErrand.running` r2, `warehouseErrand.status` r6 w1 |
| crafting | workshop | 16 | 13 | 20 | `Brain.crystalLoot` c3, `Brain.crystalWorth` c1, `Brain.endWorkshopCraft` c1, `Brain.tripWorkshopCraft` c1, `Brain.unwantedGear` c1, `Brain.workshopKeep` c7, `Brain.workshopLearn` c1, `Brain.workshopReplan` c1, `Brain.workshops` c4, `workshopCycle.aged` r1 w1, `workshopCycle.bought` r4 w5, `workshopCycle.productSeen` r1 w1, `workshopCycle.shopGear` r2 w6, `workshopKeep.crystals` r3, `workshopKeep.materials` r3, `workshopKeep.products` r2 |
| death | kernel | 0 | 0 | 4 | `Brain.build` c1, `Brain.toggle` c3 |
| death | orders | 1 | 0 | 2 | `Brain.followed` c2, `orders.follow` r1 |
| death | party | 1 | 2 | 8 | `Brain.chaseRecall` c1, `Brain.leaderReported` c1, `Brain.leading` c1, `Brain.leaveSlot` c1, `Brain.partyCrew` c1, `Brain.partyDetail` c1, `Brain.partyTrip` c1, `Brain.recallAfterLeader` c1, `raiseState.answered` w1, `raiseState.restarted` r1 w1 |
| death | pvp | 0 | 0 | 2 | `Brain.killer` c1, `Brain.skillAt` c1 |
| death | servitor | 0 | 0 | 1 | `Brain.spotMargin` c1 |
| death | spots | 7 | 2 | 3 | `Brain.packFight` c1, `spotVisit.deaths` r4 w2, `spotVisit.earning` r1, `spotVisit.farming` c2, `spotVisit.idx` r2 |
| death | walk | 1 | 0 | 2 | `escapeBreaker.landed` c1, `escapeBreaker.open` c1, `escapeBreaker.walker` r1 |
| deathpenalty | combat | 0 | 0 | 1 | `Brain.attackers` c1 |
| deathpenalty | shop | 0 | 0 | 4 | `Brain.carried` c3, `Brain.floor` c1 |
| deathpenalty | trip | 0 | 0 | 1 | `Brain.tripStart` c1 |
| deathpenalty | usemeter | 0 | 0 | 1 | `Brain.soldWithin` c1 |
| duels | orders | 0 | 0 | 1 | `Brain.assisted` c1 |
| duels | party | 0 | 0 | 1 | `Brain.leading` c1 |
| duels | partybuffer | 3 | 0 | 0 | `assistPlan.seen` r1, `assistPlan.target` r2 |
| duels | playerhunting | 0 | 0 | 2 | `Brain.duelGround` c1, `Brain.nearestPlayer` c1 |
| duels | pvp | 8 | 3 | 1 | `Brain.duel` c1, `Duel.Down` r1 w1, `Duel.FightFrom` r1, `Duel.Foes` r1, `Duel.Opponent` r2 w1, `Duel.Party` r1, `Duel.Phase` r1, `Opponent.fight` w1, `pvpWorld.opponents` r1 |
| dyes | errand | 5 | 0 | 15 | `Brain.approach` c1, `Brain.giveUp` c5, `Brain.pickVisit` c1, `npcVisit.active` c6, `npcVisit.obj` r3, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.why` r1 |
| dyes | gear | 1 | 8 | 2 | `Brain.rawWorn` c1, `Brain.valuer` c1, `gearModel.build` r1, `outfit.dyes` w2, `outfit.sets` w2, `outfit.shot` w2, `outfit.w` w2 |
| dyes | kernel | 0 | 0 | 2 | `Brain.build` c2 |
| dyes | pvp | 0 | 0 | 1 | `gearModel.delta` c1 |
| dyes | shop | 0 | 0 | 10 | `Brain.carried` c7, `Brain.floor` c2, `Brain.reserve` c1 |
| dyes | shots | 0 | 0 | 1 | `Brain.shotIn` c1 |
| enchant | combat | 0 | 0 | 1 | `Brain.attackers` c1 |
| enchant | gear | 4 | 0 | 5 | `Brain.gearItem` c2, `Brain.pieceScore` c2, `Brain.worn` c1, `gearItem.grade` r3, `gearState.until` r1 |
| enchant | party | 0 | 0 | 1 | `Brain.townOf` c1 |
| enchant | store | 0 | 0 | 1 | `storeState.active` c1 |
| errand | kernel | 0 | 0 | 1 | `Brain.toggle` c1 |
| errand | orders | 1 | 0 | 0 | `orders.follow` r1 |
| errand | party | 0 | 0 | 3 | `Brain.inBotParty` c1, `Brain.spawnWalk` c1, `Brain.townLeash` c1 |
| errand | walk | 3 | 1 | 9 | `Brain.goTo` c2, `Brain.walker` c2, `walker.endedAt` r1, `walker.groundNear` c1, `walker.lineOpen` c1, `walker.standPoint` c1, `walker.talkFailed` r2 w1, `walker.talkPoint` c1, `walker.talking` c1 |
| farming | combat | 0 | 0 | 5 | `Brain.attackers` c1, `Brain.fight` c1, `Brain.mayFight` c1, `Brain.restrained` c2 |
| farming | death | 0 | 0 | 1 | `Brain.deathShuns` c1 |
| farming | kernel | 0 | 0 | 1 | `Brain.toggle` c1 |
| farming | party | 0 | 0 | 2 | `Brain.gathering` c2 |
| farming | pvp | 1 | 0 | 1 | `Brain.duel` c1, `Duel.Phase` r1 |
| farming | servitor | 0 | 0 | 2 | `Brain.freshPull` c1, `Brain.upkeepBlocks` c1 |
| farming | spots | 5 | 4 | 2 | `Brain.moveOn` c1, `spotVisit.arrived` r1, `spotVisit.farming` c1, `spotVisit.idleSeen` r1 w1, `spotVisit.idleSince` r2 w3, `spotVisit.idx` r1 |
| gear | clan | 2 | 0 | 3 | `Brain.memberActive` c1, `Brain.memberMaterials` c1, `Brain.memberShotGrades` c1, `memberState.inHold` r1, `memberState.wired` r1 |
| gear | enchant | 2 | 4 | 0 | `enchantScroll.grade` r1 w2, `enchantScroll.weapon` r1 w2 |
| gear | errand | 0 | 0 | 1 | `npcVisit.active` c1 |
| gear | kernel | 0 | 4 | 3 | `Brain.build` c3, `buildKey.class` w1, `buildKey.level` w1, `buildKey.role` w1, `buildKey.servitorLines` w1 |
| gear | loot | 0 | 0 | 4 | `Brain.gearFits` c1, `Brain.loadFits` c2, `Brain.overGrade` c1 |
| gear | market | 4 | 0 | 8 | `Brain.pieceCost` c1, `Brain.piecePrice` c2, `Brain.pieceSpend` c1, `Brain.planPieces` c2, `Brain.shopGoal` c1, `Brain.shopPlan` c1, `marketBook.items` r2, `marketBook.prices` r2 |
| gear | multisell | 4 | 0 | 7 | `Brain.isShadow` c1, `Brain.keptOverShadow` c1, `Brain.keptWeapon` c1, `Brain.merchantGoal` c1, `Brain.multisellTown` c1, `Brain.plannedExchange` c1, `Brain.shadowToWear` c1, `exchangeErrand.refused` r2, `exchangeOffer.batch` r1, `exchangeOffer.short` r1 |
| gear | party | 0 | 0 | 1 | `Brain.adena` c1 |
| gear | pvp | 0 | 1 | 3 | `Brain.gearPvP` c2, `gearModel.delta` c1, `gearPvP.values` w1 |
| gear | shop | 1 | 0 | 17 | `Brain.armedBow` c1, `Brain.arrowWants` c1, `Brain.bowWaits` c1, `Brain.carried` c4, `Brain.floor` c5, `Brain.hold` c3, `Brain.reaches` c1, `Brain.unarmedBow` c1, `shopVisit.v` r1 |
| gear | shots | 0 | 0 | 5 | `Brain.shotIn` c4, `Brain.shotValues` c1 |
| gear | spots | 1 | 0 | 3 | `Brain.locate` c1, `spotVisit.atSpot` c1, `spotVisit.farming` c1, `spotVisit.idx` r1 |
| gear | status | 0 | 0 | 1 | `Brain.travelTowns` c1 |
| gear | supplytrip | 8 | 4 | 3 | `Brain.preparing` c1, `supplyTrip.active` c1, `supplyTrip.escapeAt` r1 w1, `supplyTrip.gate` r1 w1, `supplyTrip.goal` r6, `supplyTrip.teleported` c1, `supplyTrip.town` w1, `supplyTrip.walk` w1 |
| gear | trip | 2 | 1 | 4 | `Brain.planPath` c1, `Brain.tripStart` c1, `Brain.wayBack` c2, `travelTrip.onward` r2 w1 |
| gear | usemeter | 2 | 0 | 0 | `useMeter.fought` r1, `useMeter.minutes` r1 |
| gear | valuables | 0 | 0 | 2 | `Brain.ownHold` c1, `Brain.valuableUnworn` c1 |
| gear | warehouse | 20 | 5 | 4 | `Brain.startPrivate` c2, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r1 w1, `WarehouseStatus.Contents` r3, `WarehouseStatus.Known` r6, `privateQueue.ahead` c1, `warehouseErrand.openDue` c1, `warehouseErrand.private` r7 w1, `warehouseErrand.queue` r1, `warehouseErrand.retryAt` r1, `warehouseErrand.running` r1 |
| inspect | crafting | 0 | 0 | 1 | `Brain.craftStock` c1 |
| inspect | errand | 0 | 0 | 1 | `npcVisit.active` c1 |
| inspect | kernel | 2 | 0 | 1 | `Brain.send` c1, `logoutState.pending` r1, `logoutState.requested` r1 |
| inspect | market | 0 | 0 | 2 | `Brain.recipeWorth` c1, `marketVisit.active` c1 |
| inspect | multisell | 0 | 0 | 1 | `Brain.shadowInspection` c1 |
| inspect | project | 5 | 0 | 6 | `Brain.projectCarried` c1, `Brain.projectCovers` c1, `Brain.projectInput` c1, `Brain.projectScroll` c1, `Brain.projectStored` c1, `Brain.projectsOn` c1, `projectBook.open` r5 |
| inspect | shop | 1 | 0 | 0 | `shopVisit.v` r1 |
| inspect | spots | 0 | 0 | 2 | `Brain.huntTargets` c1, `Brain.huntWants` c1 |
| inspect | store | 15 | 0 | 2 | `Brain.buyNeeds` c1, `manufactureSession.fees` r1, `manufactureSession.orders` r1, `storeState.active` c1, `storeState.adenaAtOpen` r1, `storeState.bought` r1, `storeState.craft` r2, `storeState.kind` r3, `storeState.products` r1, `storeState.productsSold` r1, `storeState.sold` r1, `storeState.spent` r1, `storeState.step` r2 |
| inspect | valuables | 10 | 0 | 0 | `valuableEntry.ask` r1, `valuableEntry.carried` r1, `valuableEntry.released` r1, `valuableEntry.rounds` r1, `valuableEntry.stored` r1, `valuableKey.enchant` r1, `valuableKey.template` r1, `valuables.entries` r3 |
| inspect | warehouse | 2 | 0 | 0 | `WarehouseStatus.Contents` r1, `warehouseErrand.private` r1 |
| inspect | workshop | 0 | 0 | 5 | `Brain.bookRoom` c1, `Brain.workshopFarms` c1, `Brain.workshopGear` c1, `Brain.workshopInput` c1, `Brain.workshops` c1 |
| kernel | arena | 0 | 0 | 4 | `Brain.arenaTeleported` c1, `Brain.ruleArena` c1, `Brain.ruleArenaFight` c1, `Brain.ruleArenaLeave` c1 |
| kernel | buffs | 0 | 0 | 1 | `Brain.ruleBuffPotion` c1 |
| kernel | chat | 0 | 1 | 3 | `Brain.chatSent` c1, `Brain.ruleChat` c2, `chatReply.alarm` w1 |
| kernel | clan | 0 | 0 | 2 | `Brain.ruleMember` c1, `Brain.wireMember` c1 |
| kernel | classchange | 0 | 0 | 3 | `Brain.classPage` c1, `Brain.ruleClassChange` c1, `classVisit.sent` c1 |
| kernel | combat | 4 | 0 | 37 | `Brain.attackers` c3, `Brain.attempt` c2, `Brain.castRefused` c1, `Brain.disengage` c1, `Brain.fight` c4, `Brain.forgetOnce` c2, `Brain.forgetSide` c2, `Brain.isToggle` c1, `Brain.landed` c2, `Brain.mayFight` c2, `Brain.mayFlee` c1, `Brain.onceCast` c1, `Brain.restrained` c4, `Brain.ruleOutnumbered` c1, `Brain.sitDown` c2, `Brain.standCaster` c1, `Brain.sustain` c2, `Brain.sustaining` c2, `Brain.turnAround` c2, `Brain.unfought` c1, `onceRecord.skills` r1, `onceRecord.target` r2, `unseenState.id` r1 |
| kernel | corpse | 0 | 0 | 5 | `Brain.corpseEvent` c4, `Brain.ruleCorpse` c1 |
| kernel | crafting | 0 | 0 | 14 | `Brain.craftEvent` c2, `Brain.craftSent` c1, `Brain.crystallizeEvent` c1, `Brain.noteShopGear` c2, `Brain.recipeEvent` c2, `Brain.releaseCraftBoard` c1, `Brain.ruleAnnounce` c1, `Brain.ruleCraft` c1, `Brain.ruleRecipe` c1, `crafterCycle.resumeFrom` c1, `recipeLearn.sent` c1 |
| kernel | death | 1 | 2 | 11 | `Brain.deathLog` c1, `Brain.enteredDeadEvent` c1, `Brain.leaderEvent` c1, `Brain.penaltyLog` c1, `Brain.recordDeath` c1, `Brain.restartLog` c1, `Brain.restartReason` c1, `Brain.ruleLeader` c1, `Brain.standDieCheck` c1, `deathTrail.observe` c1, `deathTrail.ruled` c1, `leaderWatch.escapeAt` w1, `leaderWatch.scrollAt` w1, `leaderWatch.teleported` r1 |
| kernel | deathpenalty | 0 | 0 | 1 | `Brain.ruleRecover` c1 |
| kernel | dyes | 0 | 0 | 7 | `Brain.dyeAnswered` c1, `Brain.dyeList` c1, `Brain.dyePage` c1, `Brain.dyeRefused` c1, `Brain.dyeSettled` c1, `Brain.ruleDyes` c1, `dyeVisit.sent` c1 |
| kernel | enchant | 0 | 0 | 4 | `Brain.enchantChosen` c1, `Brain.enchantResult` c1, `Brain.ruleEnchant` c1, `enchantState.sent` c1 |
| kernel | errand | 0 | 0 | 1 | `npcVisit.active` c1 |
| kernel | farming | 0 | 0 | 1 | `Brain.ruleFarm` c1 |
| kernel | gear | 1 | 0 | 5 | `Brain.gearItem` c1, `Brain.ruleGear` c1, `Brain.supplyTeleported` c1, `Brain.worn` c1, `gearItem.tmpl` r1, `gearState.sent` c1 |
| kernel | inspect | 0 | 0 | 3 | `Brain.answerInspect` c2, `Brain.inspectWake` c1 |
| kernel | loot | 0 | 0 | 12 | `Brain.lootEvent` c5, `Brain.lootFailed` c1, `Brain.lootQueued` c1, `Brain.lootRefused` c1, `Brain.ruleLoot` c1, `Brain.ruleOverweight` c1, `Brain.ruleOverweightHold` c1, `lootQueue.sent` c1 |
| kernel | market | 0 | 1 | 13 | `Brain.chainTick` c1, `Brain.demandTick` c1, `Brain.listingsTick` c1, `Brain.marketEvent` c3, `Brain.orderEvent` c3, `Brain.orderSent` c1, `Brain.readListing` c1, `Brain.ruleMarket` c1, `marketVisit.cooled` w1, `marketVisit.sent` c1 |
| kernel | multisell | 0 | 2 | 15 | `Brain.exchangeInventory` c1, `Brain.exchangeListPage` c1, `Brain.exchangeMessage` c1, `Brain.exchangePage` c1, `Brain.exchangeTeleported` c1, `Brain.ruleExchange` c1, `Brain.ruleShadow` c1, `Brain.shadowInventory` c1, `Brain.shadowList` c1, `Brain.shadowMessage` c1, `Brain.shadowPage` c1, `Brain.shadowSeen` c1, `Brain.shadowTeleported` c1, `exchangeErrand.sent` c1, `exchangeErrand.shunned` w1, `shadowErrand.sent` c1, `shadowErrand.shunned` w1 |
| kernel | newbie | 0 | 1 | 3 | `Brain.newbiePage` c1, `Brain.ruleNewbie` c1, `newbieVisit.sent` c1, `newbieVisit.shunned` w1 |
| kernel | olympiad | 0 | 0 | 6 | `Brain.inOlympiad` c1, `Brain.olympiadPage` c1, `Brain.olympiadSent` c1, `Brain.ruleOlympiad` c1, `Brain.ruleOlympiadEntry` c1, `Brain.ruleOlympiadWait` c1 |
| kernel | orders | 2 | 3 | 9 | `Brain.applyStanding` c1, `Brain.assisted` c1, `Brain.command` c1, `Brain.heard` c1, `Brain.obey` c1, `Brain.resolveOrder` c1, `Brain.ruleCommand` c2, `Brain.ruleStay` c1, `orders.reply` r1 w1, `orders.withdraw` r1 w2 |
| kernel | outcome | 0 | 0 | 2 | `Brain.stayEvent` c1, `Brain.stayPause` c1 |
| kernel | party | 0 | 5 | 35 | `Brain.carryTick` c1, `Brain.craftGiveEvent` c1, `Brain.defendTarget` c1, `Brain.endJoinTrip` c1, `Brain.fareEvent` c1, `Brain.headBackTick` c1, `Brain.inBotParty` c1, `Brain.keeperTick` c1, `Brain.mateHit` c2, `Brain.offerAnswered` c1, `Brain.partyEndEvent` c1, `Brain.partyLeadEvent` c1, `Brain.partyStrandTick` c1, `Brain.partyTripEvent` c1, `Brain.playerTownTick` c1, `Brain.purseTick` c1, `Brain.raiseProposed` c1, `Brain.raiseSent` c2, `Brain.resurrectedLog` c1, `Brain.reweighSpot` c1, `Brain.ruleChannel` c1, `Brain.ruleCraftGive` c1, `Brain.ruleFare` c1, `Brain.ruleFollow` c1, `Brain.ruleParty` c1, `Brain.rulePull` c1, `Brain.ruleRaise` c1, `Brain.slotAnswer` c1, `Brain.slotPartyEvent` c1, `Brain.spotJoinEvent` c1, `Brain.strandLeft` c1, `Brain.tripToBotLeader` c1, `Brain.wakeBy` c1, `defendPlan.alarm` w1, `followState.alarm` w1, `followState.runToggledAt` w1, `partyLead.heard` w1, `partyLead.retry` w1 |
| kernel | partybuffer | 3 | 1 | 13 | `Brain.assistTarget` c1, `Brain.buffLapseEvent` c1, `Brain.buffSent` c1, `Brain.bufferStays` c1, `Brain.castOn` c1, `Brain.heal` c1, `Brain.leaderHit` c2, `Brain.ruleAssist` c1, `Brain.ruleBuffReach` c1, `Brain.ruleCombatRebuff` c1, `Brain.ruleHeal` c1, `Brain.ruleRebuff` c1, `assistPlan.alarm` w1, `assistPlan.seen` r1, `assistPlan.target` r2 |
| kernel | partyclaim | 0 | 0 | 3 | `Brain.partyClaimEvent` c1, `Brain.releasePartyClaim` c1, `Brain.tidyPartyClaim` c1 |
| kernel | partypvp | 0 | 0 | 3 | `Brain.peels` c1, `Brain.rulePartyBuff` c1, `Brain.rulePartyFight` c1 |
| kernel | partyrooms | 0 | 1 | 4 | `Brain.answerRoomInvite` c1, `Brain.roomEvent` c1, `Brain.roomSent` c1, `Brain.ruleRooms` c1, `roomVolunteer.retry` w1 |
| kernel | playerhunting | 0 | 1 | 3 | `Brain.challengeSent` c1, `Brain.ruleChallenge` c1, `Brain.ruleHunt` c1, `findState.held` w1 |
| kernel | project | 0 | 0 | 1 | `Brain.projectTick` c1 |
| kernel | pvp | 5 | 5 | 18 | `Brain.castCool` c1, `Brain.cureSent` c1, `Brain.edgeCross` c1, `Brain.fightSent` c1, `Brain.firstSummon` c1, `Brain.guardSent` c1, `Brain.immobile` c1, `Brain.inDuel` c1, `Brain.interruptSent` c1, `Brain.interruptsDue` c1, `Brain.karmaEvent` c1, `Brain.karmaLine` c1, `Brain.karmaTick` c1, `Brain.monsterOnly` c1, `Brain.pvpEvent` c1, `Brain.pvpFoe` c1, `Brain.ruleDuel` c1, `Brain.ruleGuard` c1, `Duel.Challenged` r1, `Duel.Phase` r1, `Duel.Result` r1 w1, `Opponent.Archetype` r1, `karmaState.avoid` w1, `pvpWorld.asked` w1, `pvpWorld.duel` w1, `pvpWorld.find` w1, `pvpWorld.opponents` r1 |
| kernel | rest | 0 | 0 | 6 | `Brain.inRestGap` c1, `Brain.leaderStands` c1, `Brain.partyCarries` c1, `Brain.restLevels` c2, `Brain.winsByPlainHit` c1 |
| kernel | servitor | 0 | 0 | 11 | `Brain.petEvent` c1, `Brain.ruleServitor` c1, `Brain.ruleSummon` c1, `Brain.servitorBuffCanceled` c1, `Brain.servitorBuffStarted` c1, `Brain.servitorDied` c1, `Brain.servitorRefused` c1, `Brain.servitorSent` c1, `Brain.servitorStop` c1, `Brain.summonGate` c1, `Brain.upkeepSent` c1 |
| kernel | sevensigns | 0 | 2 | 6 | `Brain.ruleSigns` c1, `Brain.signsInventory` c1, `Brain.signsList` c1, `Brain.signsMessage` c1, `Brain.signsPage` c1, `signsErrand.refused` w1, `signsErrand.sent` c1, `signsErrand.shunned` w1 |
| kernel | shop | 0 | 1 | 6 | `Brain.castReady` c1, `Brain.ruleShop` c1, `Brain.shopEvent` c2, `shopVisit.sent` c1, `shopVisit.shunned` w1, `shopVisit.teleported` c1 |
| kernel | shots | 0 | 3 | 1 | `Brain.ruleShots` c1, `shotAsk.at` w2, `shotAsk.on` w1 |
| kernel | siege | 0 | 0 | 5 | `Brain.ruleSiege` c1, `Brain.ruleSiegeFight` c1, `Brain.ruleSiegeLeave` c1, `Brain.siegeSent` c1, `Brain.siegeTeleported` c1 |
| kernel | spoil | 0 | 0 | 5 | `Brain.ruleSweep` c1, `Brain.spoilEvent` c3, `Brain.spoilable` c1 |
| kernel | spots | 0 | 2 | 4 | `Brain.diedAtSpot` c1, `Brain.earnEvent` c1, `Brain.leaveSpot` c1, `Brain.ruleSpot` c1, `spotVisit.arrived` w1, `spotVisit.avoid` w1 |
| kernel | status | 0 | 0 | 2 | `Brain.publishStatus` c2 |
| kernel | store | 0 | 1 | 13 | `Brain.buyInventory` c1, `Brain.buyManageList` c1, `Brain.closeStore` c1, `Brain.leaveMarket` c1, `Brain.ruleStore` c2, `Brain.storeManageList` c1, `Brain.storeSent` c1, `Brain.storeThreat` c1, `Brain.workshopManageList` c1, `Brain.workshopOrder` c1, `storeState.active` c2, `storeState.stoodAt` w1 |
| kernel | supplytrip | 0 | 0 | 8 | `Brain.armPrep` c2, `Brain.escaping` c1, `Brain.ruleEscape` c1, `Brain.ruleSupply` c1, `Brain.townArrival` c1, `supplyTrip.active` c1, `supplyTrip.sent` c1 |
| kernel | townhops | 0 | 0 | 1 | `Brain.idleCenter` c1 |
| kernel | trade | 0 | 0 | 5 | `Brain.handoverEvent` c1, `Brain.ruleHandover` c1, `Brain.ruleHandoverStore` c1, `Brain.ruleTrade` c1, `Brain.tradeSent` c1 |
| kernel | training | 0 | 2 | 4 | `Brain.ruleTrain` c1, `Brain.trainEvent` c2, `trainerVisit.sent` c1, `trainerVisit.shunned` w1, `trainerVisit.walkShunned` w1 |
| kernel | trip | 2 | 1 | 4 | `Brain.ruleTravel` c1, `Brain.tripPage` c1, `Brain.tripTeleported` c1, `travelTrip.sent` c1, `travelTrip.shunned` w1, `travelTrip.step` r1, `travelTrip.v` r1 |
| kernel | usemeter | 0 | 1 | 1 | `Brain.meterEvent` c1, `useMeter.fighting` w1 |
| kernel | valuables | 0 | 0 | 8 | `Brain.endStaleRound` c1, `Brain.inviteEvent` c1, `Brain.ruleValuables` c1, `Brain.syncValuables` c1, `Brain.valuableSaleEvent` c1, `Brain.wireValuables` c1, `whisperQueue.spendWake` c1, `whisperQueue.wakeAt` c1 |
| kernel | view | 0 | 0 | 2 | `Brain.drinkPotion` c2 |
| kernel | walk | 5 | 1 | 16 | `Brain.goTo` c3, `Brain.meterSegment` c1, `Brain.observeWalk` c1, `Brain.spendWalkWake` c1, `Brain.walkWake` c1, `Brain.walker` c2, `escapeBreaker.asked` c1, `walker.asked` w1, `walker.dest` r2, `walker.inSCC` c2, `walker.nav` r1, `walker.open` c2, `walker.purpose` r1, `walker.segmentOK` c1, `walker.sent` c1, `walker.status` r1 |
| kernel | warehouse | 0 | 1 | 6 | `Brain.ruleWarehouse` c1, `Brain.warehouseEvent` c4, `warehouseErrand.sent` c1, `warehouseErrand.shunned` w1 |
| kernel | workshop | 0 | 1 | 3 | `Brain.ruleWorkshop` c1, `Brain.wireWorkshop` c1, `Brain.workshops` c1, `workshopCycle.craftHold` w1 |
| loot | combat | 0 | 0 | 2 | `Brain.attackers` c1, `Brain.unfought` c1 |
| loot | duels | 0 | 0 | 1 | `Brain.partyMateNamed` c1 |
| loot | errand | 0 | 0 | 1 | `npcVisit.active` c1 |
| loot | gear | 8 | 0 | 20 | `Brain.beats` c1, `Brain.gearItem` c5, `Brain.keepsForSet` c2, `Brain.pieceScore` c1, `Brain.spareSetPiece` c2, `Brain.upgrade` c4, `Brain.wearsNext` c1, `Brain.worn` c4, `gearItem.grade` r1, `gearItem.part` r6, `gearState.refused` r1 |
| loot | kernel | 0 | 0 | 2 | `Brain.reactDelay` c1, `Brain.toggle` c1 |
| loot | party | 0 | 0 | 6 | `Brain.craftAside` c1, `Brain.keepForKeeper` c1, `Brain.keeperFits` c1, `Brain.keeperTakes` c1, `Brain.keptForKeeper` c1, `Brain.requeueKept` c1 |
| loot | project | 0 | 0 | 1 | `Brain.saleScroll` c1 |
| loot | pvp | 1 | 0 | 3 | `Brain.fightKind` c1, `Brain.partyMate` c2, `pvpWorld.owners` r1 |
| loot | shop | 1 | 0 | 7 | `Brain.carried` c1, `Brain.hold` c1, `Brain.junk` c1, `Brain.keepsItem` c3, `Brain.uses` c1, `shopVisit.v` r1 |
| loot | shots | 0 | 0 | 1 | `Brain.fallsBack` c1 |
| loot | spots | 0 | 0 | 1 | `spotVisit.atSpot` c1 |
| loot | store | 1 | 0 | 0 | `storeState.stoodAt` r1 |
| loot | supplytrip | 0 | 0 | 1 | `Brain.preparing` c1 |
| loot | usemeter | 0 | 0 | 1 | `Brain.supplyShort` c1 |
| loot | valuables | 0 | 0 | 3 | `Brain.valuable` c2, `Brain.valuableFees` c1 |
| loot | walk | 0 | 0 | 4 | `Brain.goTo` c1, `Brain.walker` c1, `walker.pickUpOpen` c1, `walker.standPoint` c1 |
| loot | warehouse | 6 | 8 | 3 | `Brain.startPrivate` c1, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Deposit` w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.stash` w1, `WarehouseStatus.Known` r1, `privateQueue.ahead` c1, `warehouseErrand.openDue` c1, `warehouseErrand.private` r1, `warehouseErrand.queue` r1, `warehouseErrand.retryAt` r1, `warehouseErrand.running` r1, `warehouseErrand.stashed` r1 w3 |
| market | clan | 0 | 0 | 3 | `Brain.memberActive` c1, `Brain.recipeScrolls` c2 |
| market | crafting | 0 | 0 | 1 | `Brain.craftStock` c1 |
| market | death | 0 | 0 | 1 | `Brain.deathBars` c1 |
| market | errand | 25 | 9 | 19 | `Brain.closeIn` c1, `Brain.giveUp` c11, `Brain.walkTo` c1, `npcVisit.active` c6, `npcVisit.at` r2 w3, `npcVisit.obj` r22 w5, `npcVisit.why` r1 w1 |
| market | gear | 2 | 0 | 13 | `Brain.gearClass` c1, `Brain.gearGoal` c5, `Brain.gearGrade` c1, `Brain.gearItem` c3, `Brain.gearPlan` c1, `Brain.sourcePieces` c1, `Brain.worn` c1, `gearItem.kind` r1, `gearItem.part` r1 |
| market | kernel | 0 | 0 | 12 | `Brain.between` c1, `Brain.toggle` c1, `holds.held` c8, `holds.prune` c1, `holds.set` c1 |
| market | loot | 0 | 0 | 2 | `Brain.loadFits` c1, `Brain.slowed` c1 |
| market | multisell | 4 | 0 | 8 | `Brain.dualsOn` c1, `Brain.exchangeOffer` c3, `Brain.viaExchange` c3, `exchangeOffer.cost` r2, `exchangeOffer.fromStores` c1, `exchangeOffer.spend` r2 |
| market | party | 0 | 0 | 6 | `Brain.inBotParty` c1, `Brain.leadsBotMembers` c2, `Brain.mateRestrained` c1, `Brain.shareLevel` c1, `Brain.spotWeight` c1 |
| market | project | 15 | 1 | 17 | `Brain.endProject` c1, `Brain.projectKeepSet` c1, `Brain.projectLacks` c1, `Brain.projectShare` c2, `Brain.projectWorkshopOrder` c1, `Brain.projectsOn` c2, `Brain.recipeBook` c1, `Brain.saleScroll` c1, `Brain.scrollSaleOn` c2, `Brain.stepShares` c1, `Brain.storedOf` c2, `Brain.unsaved` c1, `Brain.withdrawRows` c1, `projectBook.open` r8, `projectSession.carriedAt` r1, `projectSession.due` w1, `projectSession.hunt` r2, `projectSession.lacks` r1, `projectSession.more` r1, `stepShare.short` r1, `stepShare.take` r1 |
| market | pvp | 0 | 0 | 1 | `Brain.cpShort` c1 |
| market | sevensigns | 0 | 0 | 1 | `Brain.signsFarms` c1 |
| market | shop | 16 | 17 | 44 | `Brain.carried` c25, `Brain.cubicWants` c1, `Brain.floor` c8, `Brain.junk` c4, `Brain.keepsOwn` c1, `Brain.reserve` c5, `shopVisit.v` r6, `want.buyRow` w8, `want.most` r2 w1, `want.tier` r8 w8 |
| market | shots | 0 | 0 | 2 | `Brain.shotWeapons` c1, `Brain.shotsFor` c1 |
| market | spots | 16 | 10 | 22 | `Brain.candsWhere` c2, `Brain.earnRate` c1, `Brain.huntScrolls` c1, `Brain.huntShortfall` c1, `Brain.huntValueBy` c1, `Brain.huntWants` c1, `Brain.killTime` c2, `Brain.leaveSpot` c1, `Brain.locate` c1, `Brain.lowerFits` c1, `Brain.packFits` c1, `Brain.spoilsKills` c3, `Brain.spotOpen` c2, `Brain.spotPoint` c1, `itemDrop.item` r3, `itemDrop.spoil` r1, `navPoint.at` r2, `spotCand.i` r1, `spotVisit.at` w1, `spotVisit.atSpot` c2, `spotVisit.demand` r1 w1, `spotVisit.farming` c1, `spotVisit.held` r1 w1, `spotVisit.huntAt` r1 w1, `spotVisit.idx` r4 w1, `spotVisit.refused` r1 w2, `spotVisit.refusedWhy` r1 w2, `spotVisit.weight` w1 |
| market | supplytrip | 0 | 0 | 1 | `Brain.preparing` c1 |
| market | trade | 10 | 10 | 6 | `Brain.boardTown` c2, `Brain.claimLive` c1, `Brain.claimed` c1, `Brain.forgetClaim` c1, `Brain.salePays` c1, `handoverRun.buys` r1, `handoverRun.claim` r2, `handoverRun.customer` r2, `handoverRun.failed` w1, `handoverRun.handed` w1, `handoverRun.id` w1, `handoverRun.post` r1 w1, `handoverRun.price` w1, `handoverRun.readyAt` r2 w1, `handoverRun.rows` w1, `handoverRun.sale` w1, `handoverRun.scroll` r1, `handoverRun.sells` w1, `handoverRun.sent` w1, `handoverRun.traded` r1 |
| market | trip | 0 | 1 | 1 | `Brain.tripStart` c1, `travelTrip.onward` w1 |
| market | usemeter | 4 | 0 | 2 | `Brain.refills` c1, `Brain.supplies` c1, `supply.count` r2, `supply.item` r2 |
| market | walk | 0 | 0 | 1 | `Brain.standing` c1 |
| market | warehouse | 12 | 5 | 4 | `Brain.startPrivate` c1, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r1 w1, `WarehouseRequest.empty` c1, `WarehouseStatus.Contents` r2, `WarehouseStatus.Known` r2, `privateQueue.ahead` c1, `warehouseErrand.from` r1, `warehouseErrand.openDue` c1, `warehouseErrand.private` w2, `warehouseErrand.queue` r2, `warehouseErrand.retryAt` r2, `warehouseErrand.running` r2 |
| market | workshop | 0 | 3 | 13 | `Brain.bookRoom` c1, `Brain.shotWithoutCrystal` c1, `Brain.workshopGear` c1, `Brain.workshopInput` c1, `Brain.workshopShot` c2, `Brain.workshops` c7, `workshopCycle.buys` w3 |
| multisell | crafting | 0 | 0 | 5 | `Brain.carriedLoose` c4, `Brain.crystalExchange` c1 |
| multisell | errand | 26 | 0 | 38 | `Brain.approach` c2, `Brain.giveUp` c15, `Brain.pickVisit` c3, `npcVisit.active` c14, `npcVisit.npcID` r4, `npcVisit.obj` r16, `npcVisit.opened` r2, `npcVisit.page` c2, `npcVisit.sent` c2, `npcVisit.waitUntil` r2, `npcVisit.why` r2 |
| multisell | gear | 10 | 5 | 24 | `Brain.beatsAs` c1, `Brain.gearClass` c3, `Brain.gearItem` c5, `Brain.gearPlan` c2, `Brain.jumpGoal` c1, `Brain.pieceScore` c6, `Brain.tripTown` c1, `Brain.upgrade` c2, `Brain.worn` c3, `gearItem.grade` w1, `gearItem.kind` r4 w1, `gearItem.part` r3 w1, `gearItem.tmpl` w1, `gearState.plan` w1, `gearState.planning` r1, `planCache.ids` r1, `planCache.ok` r1 |
| multisell | kernel | 0 | 0 | 6 | `holds.held` c4, `holds.set` c2 |
| multisell | loot | 0 | 0 | 2 | `Brain.loadFits` c2 |
| multisell | market | 0 | 0 | 6 | `Brain.marketPrice` c5, `Brain.pieceSpend` c1 |
| multisell | orders | 1 | 0 | 0 | `orders.follow` r1 |
| multisell | party | 0 | 0 | 1 | `Brain.inBotParty` c1 |
| multisell | shop | 0 | 4 | 18 | `Brain.bowWaits` c2, `Brain.carried` c7, `Brain.floor` c7, `Brain.reaches` c1, `Brain.unarmedBow` c1, `want.buyRow` w2, `want.tier` w2 |
| multisell | shots | 0 | 0 | 1 | `Brain.shotValues` c1 |
| multisell | store | 0 | 0 | 1 | `Brain.freeCrystals` c1 |
| multisell | walk | 0 | 0 | 2 | `walker.talking` c2 |
| newbie | errand | 7 | 5 | 10 | `Brain.approach` c1, `Brain.giveUp` c2, `Brain.nearestNPC` c1, `npcVisit.active` c4, `npcVisit.at` w2, `npcVisit.npcID` r1 w2, `npcVisit.obj` r4 w1, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.why` r1 |
| newbie | kernel | 0 | 0 | 2 | `holds.held` c1, `holds.set` c1 |
| olympiad | classchange | 1 | 0 | 0 | `classVisit.nobleAsked` r1 |
| olympiad | combat | 0 | 0 | 2 | `Brain.fight` c1, `Brain.mayFight` c1 |
| olympiad | errand | 7 | 0 | 13 | `Brain.approach` c1, `Brain.giveUp` c6, `Brain.pickVisit` c1, `npcVisit.active` c3, `npcVisit.obj` r4, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| olympiad | kernel | 0 | 0 | 1 | `Brain.toggle` c1 |
| olympiad | pvp | 0 | 0 | 4 | `Brain.pvpReact` c4 |
| orders | chat | 0 | 0 | 1 | `Brain.chatHeard` c1 |
| orders | crafting | 0 | 0 | 3 | `Brain.craftOrder` c1, `Brain.heardClan` c1, `Brain.heardCraft` c1 |
| orders | inspect | 0 | 0 | 1 | `Brain.inspectAsked` c1 |
| orders | kernel | 2 | 2 | 5 | `Brain.reactDelay` c3, `Brain.requestLogout` c2, `logoutState.commanded` w2, `logoutState.requested` r2 |
| orders | loot | 0 | 0 | 1 | `Brain.stayLeavesMateDrops` c1 |
| orders | party | 0 | 0 | 14 | `Brain.clearSlot` c5, `Brain.heardJoin` c1, `Brain.playerInviteMe` c2, `Brain.setPartySlot` c1, `Brain.slotted` c1, `Brain.unparty` c1, `Brain.wakeBy` c3 |
| orders | playerhunting | 0 | 0 | 1 | `Brain.heardDuel` c1 |
| orders | project | 0 | 0 | 1 | `Brain.abandonProject` c1 |
| orders | pvp | 0 | 0 | 1 | `Brain.takesDuels` c1 |
| orders | spots | 2 | 5 | 2 | `Brain.leaveSpot` c1, `Brain.spotDest` c1, `spotVisit.at` w1, `spotVisit.held` r1 w1, `spotVisit.idx` r1 w1, `spotVisit.retryAt` w1, `spotVisit.weight` w1 |
| orders | townhops | 0 | 0 | 1 | `Brain.farmNow` c1 |
| orders | valuables | 0 | 0 | 1 | `Brain.whisperHeard` c1 |
| outcome | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| outcome | party | 0 | 0 | 1 | `Brain.partyCrew` c1 |
| outcome | servitor | 0 | 0 | 2 | `Brain.spotMargin` c2 |
| outcome | shop | 0 | 0 | 2 | `Brain.carried` c2 |
| outcome | spots | 6 | 0 | 1 | `Brain.packFight` c1, `spotVisit.beside` r1, `spotVisit.earning` r1, `spotVisit.idx` r3, `spotVisit.lower` r1 |
| outcome | usemeter | 2 | 0 | 0 | `useMeter.fought` r2 |
| party | arena | 0 | 0 | 4 | `arenaTrip.active` c4 |
| party | chat | 0 | 0 | 1 | `chatLog.joinAllows` c1 |
| party | classchange | 3 | 4 | 0 | `classVisit.asked` w1, `classVisit.menu` w1, `classVisit.v` r3 w2 |
| party | combat | 0 | 0 | 9 | `Brain.castPending` c4, `Brain.fight` c1, `Brain.mayFight` c3, `Brain.restrained` c1 |
| party | death | 20 | 1 | 1 | `Brain.deathShuns` c1, `leaderWatch.broke` r2 w1, `leaderWatch.home` r1, `leaderWatch.id` r3, `leaderWatch.landing` r1, `leaderWatch.lost` r5, `leaderWatch.refused` r1, `leaderWatch.scrollAt` r2, `leaderWatch.seen` r2, `leaderWatch.teleported` r3 |
| party | dyes | 3 | 1 | 1 | `dyeVisit.end` c1, `dyeVisit.v` r3 w1 |
| party | enchant | 0 | 0 | 1 | `Brain.inTown` c1 |
| party | errand | 2 | 2 | 36 | `Brain.giveUp` c10, `npcVisit.active` c26, `npcVisit.at` w1, `npcVisit.npcID` w1, `npcVisit.opened` r1, `npcVisit.waitUntil` r1 |
| party | gear | 1 | 0 | 0 | `gearState.until` r1 |
| party | kernel | 9 | 5 | 22 | `Brain.between` c2, `Brain.build` c4, `Brain.reactDelay` c3, `Brain.toggle` c4, `alarm.armed` w2, `alarm.at` r5 w3, `holds.extend` c1, `holds.held` c3, `holds.prune` c3, `holds.set` c2, `rule.name` r3, `rule.stays` r1 |
| party | loot | 4 | 3 | 6 | `Brain.loadFits` c4, `Brain.lootFits` c1, `lootQueue.items` r2 w1, `lootQueue.own` r2 w2, `lootQueue.skip` c1 |
| party | market | 1 | 1 | 5 | `Brain.huntHolds` c1, `Brain.huntReceiver` c1, `Brain.partyHunt` c1, `Brain.readBoard` c1, `marketVisit.end` c1, `marketVisit.v` r1 w1 |
| party | multisell | 2 | 2 | 2 | `exchangeErrand.end` c1, `exchangeErrand.v` r1 w1, `shadowErrand.end` c1, `shadowErrand.v` r1 w1 |
| party | newbie | 1 | 1 | 0 | `newbieVisit.v` r1 w1 |
| party | orders | 6 | 8 | 4 | `Brain.followed` c3, `Brain.ruleCommand` c1, `orders.assist` r1, `orders.reply` r2 w3, `orders.stay` r1, `orders.withdraw` r2 w5 |
| party | partybuffer | 2 | 0 | 8 | `Brain.buffHold` c2, `Brain.castOn` c1, `Brain.mateAt` c3, `Brain.slotBuffsDue` c2, `assistPlan.seen` r1, `assistPlan.target` r1 |
| party | partypvp | 0 | 0 | 1 | `Brain.inParty` c1 |
| party | partyrooms | 0 | 0 | 1 | `Brain.knownGM` c1 |
| party | pvp | 7 | 0 | 5 | `Brain.arenaAt` c1, `Brain.duel` c2, `Brain.partyMate` c1, `Brain.supportAllowed` c1, `Duel.Phase` r2, `arenaPos.Arena` r1, `pvpWorld.arena` r4 |
| party | rest | 0 | 0 | 1 | `Brain.restWithheld` c1 |
| party | shop | 2 | 1 | 8 | `Brain.carried` c6, `Brain.castReady` c1, `shopVisit.teleported` c1, `shopVisit.v` r2 w1 |
| party | shots | 0 | 0 | 1 | `Brain.shotTable` c1 |
| party | spots | 14 | 4 | 14 | `Brain.ashore` c1, `Brain.huntValues` c1, `Brain.huntValuesBy` c1, `Brain.leaveSpot` c1, `Brain.locate` c3, `Brain.packFight` c1, `Brain.packOdds` c1, `earnWindow.stuck` r1, `navPoint.at` r1, `spotCand.i` r2, `spotVisit.beside` r2, `spotVisit.buffSince` w1, `spotVisit.claimWeight` c1, `spotVisit.earn` r1, `spotVisit.farming` c4, `spotVisit.gatherSince` w1, `spotVisit.held` r2, `spotVisit.idx` r3, `spotVisit.retryAt` r1 w1, `spotVisit.weight` w1, `spotVisit.why` r1 |
| party | status | 0 | 0 | 7 | `Brain.nearestTown` c6, `Brain.travelTowns` c1 |
| party | store | 1 | 0 | 2 | `storeState.active` c2, `storeState.stoodAt` r1 |
| party | supplytrip | 1 | 0 | 9 | `Brain.onFoot` c3, `Brain.safeToEscape` c2, `supplyTrip.active` c4, `townPrep.armed` r1 |
| party | townhops | 1 | 0 | 1 | `Brain.rotates` c1, `townRota.farm` r1 |
| party | trade | 8 | 8 | 7 | `Brain.boardTown` c1, `Brain.inTradeRange` c6, `handoverRun.failed` w1, `handoverRun.handed` w1, `handoverRun.id` w1, `handoverRun.post` r1 w1, `handoverRun.price` w1, `handoverRun.rows` r4 w1, `handoverRun.sale` w1, `handoverRun.sent` w1, `handoverRun.takes` r3 |
| party | training | 5 | 2 | 1 | `trainerVisit.npc` r3, `trainerVisit.reset` c1, `trainerVisit.v` r1 w1, `trainerVisit.walk` r1 w1 |
| party | trip | 39 | 20 | 13 | `Brain.planPath` c2, `Brain.planTrip` c1, `Brain.spotNear` c1, `Brain.starterTrip` c1, `Brain.wayBack` c4, `travelTrip.dest` r2 w1, `travelTrip.end` c4, `travelTrip.endedAt` r4, `travelTrip.fareAt` r3 w2, `travelTrip.fareIdle` r1 w3, `travelTrip.farePaid` r1 w2, `travelTrip.fares` r1 w2, `travelTrip.follow` r5 w3, `travelTrip.gk` w1, `travelTrip.goal` r1, `travelTrip.leaderTownAt` r1 w1, `travelTrip.onward` r1 w1, `travelTrip.price` r4, `travelTrip.regroupUntil` r2 w1, `travelTrip.step` w1, `travelTrip.unpaidUntil` r2 w1, `travelTrip.v` r11 w1 |
| party | usemeter | 1 | 0 | 1 | `Brain.supplyTargets` c1, `supply.item` r1 |
| party | valuables | 1 | 0 | 1 | `Brain.errandRunning` c1, `sessionRound.phase` r1 |
| party | walk | 0 | 0 | 9 | `Brain.goTo` c5, `Brain.standing` c1, `Brain.walker` c1, `escapeBreaker.open` c1, `walker.inSCC` c1 |
| party | warehouse | 1 | 1 | 1 | `warehouseErrand.fail` c1, `warehouseErrand.running` r1, `warehouseErrand.v` w1 |
| party | workshop | 2 | 0 | 5 | `Brain.huntOver` c1, `Brain.workshops` c4, `workshopCycle.town` r1, `workshopCycle.until` r1 |
| partybuffer | combat | 0 | 0 | 15 | `Brain.attackers` c1, `Brain.buffDue` c2, `Brain.buffDueWithin` c1, `Brain.castPending` c4, `Brain.fight` c1, `Brain.idleStep` c1, `Brain.mayFight` c2, `Brain.restrained` c1, `Brain.sightWalk` c1, `Brain.toggleCast` c1 |
| partybuffer | enchant | 0 | 0 | 1 | `Brain.inTown` c1 |
| partybuffer | kernel | 1 | 2 | 22 | `Brain.between` c1, `Brain.buffWeapon` c5, `Brain.build` c11, `Brain.classOf` c2, `Brain.toggle` c3, `alarm.armed` w1, `alarm.at` r1 w1 |
| partybuffer | orders | 3 | 0 | 2 | `Brain.assisted` c2, `orders.assist` r1, `orders.follow` r1, `orders.stay` r1 |
| partybuffer | party | 0 | 0 | 7 | `Brain.defendTarget` c1, `Brain.inBotParty` c2, `Brain.leading` c2, `Brain.partyTrip` c1, `Brain.townOf` c1 |
| partybuffer | partyrooms | 0 | 0 | 2 | `Brain.onErrand` c2 |
| partybuffer | pvp | 1 | 0 | 11 | `Brain.duel` c1, `Brain.longCastHeld` c2, `Brain.partySkillHeld` c3, `Brain.sightedBuff` c1, `Brain.skillData` c3, `Brain.supportAllowed` c1, `Duel.Phase` r1 |
| partybuffer | rest | 0 | 0 | 2 | `Brain.restWithheld` c2 |
| partybuffer | servitor | 0 | 0 | 1 | `Brain.servitorBuff` c1 |
| partybuffer | shop | 3 | 0 | 7 | `Brain.affords` c1, `Brain.carried` c1, `Brain.castReady` c4, `Brain.reagentOf` c1, `reagent.count` r1, `reagent.item` r2 |
| partybuffer | walk | 0 | 0 | 1 | `Brain.goTo` c1 |
| partyclaim | partyrooms | 2 | 0 | 0 | `roomAsk.leader` r1, `roomVolunteer.asked` r1 |
| partypvp | combat | 0 | 2 | 7 | `Brain.attackers` c1, `Brain.buffDue` c1, `Brain.castPending` c2, `Brain.fight` c1, `Brain.mayFight` c1, `Brain.sideCasting` c1, `sideCast.skill` w1, `sideCast.target` w1 |
| partypvp | kernel | 0 | 0 | 7 | `Brain.build` c3, `Brain.stepState` c2, `Brain.toggle` c2 |
| partypvp | orders | 0 | 0 | 2 | `Brain.assisted` c2 |
| partypvp | partybuffer | 0 | 2 | 5 | `Brain.assistTarget` c2, `Brain.castOn` c1, `Brain.patients` c1, `Brain.vitals` c1, `buffKey.skill` w1, `buffKey.target` w1 |
| partypvp | playerhunting | 0 | 0 | 1 | `Brain.pvpFighters` c1 |
| partypvp | pvp | 18 | 5 | 12 | `Brain.controlDue` c1, `Brain.inDuel` c1, `Brain.inReach` c1, `Brain.partyMate` c1, `Brain.pvpReact` c2, `Brain.skillAt` c1, `Brain.skillData` c3, `Brain.stepHeld` c1, `Brain.summonOwner` c1, `Opponent.Archetype` r2, `Opponent.HealedAt` r6 w1, `pvpWorld.hits` r3 w2, `pvpWorld.opponents` r4, `pvpWorld.struck` r3 w2 |
| partypvp | shop | 0 | 0 | 3 | `Brain.castReady` c3 |
| partypvp | walk | 1 | 0 | 2 | `Brain.goTo` c1, `Brain.walker` c1, `walker.nav` r1 |
| partyrooms | arena | 0 | 0 | 1 | `arenaTrip.active` c1 |
| partyrooms | classchange | 1 | 0 | 0 | `classVisit.v` r1 |
| partyrooms | dyes | 1 | 0 | 0 | `dyeVisit.v` r1 |
| partyrooms | errand | 0 | 0 | 5 | `npcVisit.active` c5 |
| partyrooms | kernel | 0 | 0 | 5 | `Brain.between` c2, `holds.held` c1, `holds.prune` c1, `holds.set` c1 |
| partyrooms | newbie | 1 | 0 | 0 | `newbieVisit.v` r1 |
| partyrooms | party | 0 | 0 | 5 | `Brain.slotted` c1, `Brain.strandLeft` c2, `Brain.stranded` c2 |
| partyrooms | pvp | 1 | 0 | 0 | `pvpWorld.arena` r1 |
| partyrooms | shop | 1 | 0 | 0 | `shopVisit.v` r1 |
| partyrooms | store | 0 | 0 | 1 | `storeState.active` c1 |
| partyrooms | supplytrip | 0 | 0 | 1 | `supplyTrip.active` c1 |
| partyrooms | training | 1 | 0 | 0 | `trainerVisit.npc` r1 |
| partyrooms | trip | 1 | 0 | 0 | `travelTrip.v` r1 |
| partyrooms | valuables | 1 | 0 | 1 | `Brain.errandRunning` c1, `sessionRound.phase` r1 |
| playerhunting | arena | 0 | 0 | 1 | `arenaTrip.active` c1 |
| playerhunting | combat | 0 | 0 | 4 | `Brain.attackers` c1, `Brain.bowEquipped` c1, `Brain.fight` c1, `Brain.mayFight` c1 |
| playerhunting | duels | 0 | 0 | 2 | `Brain.partyMayDuel` c2 |
| playerhunting | gear | 0 | 0 | 1 | `Brain.reported` c1 |
| playerhunting | kernel | 0 | 0 | 5 | `Brain.build` c2, `Brain.toggle` c1, `holds.held` c1, `holds.set` c1 |
| playerhunting | orders | 3 | 0 | 0 | `orders.assist` r1, `orders.follow` r1, `orders.stay` r1 |
| playerhunting | party | 2 | 0 | 2 | `Brain.inBotParty` c1, `Brain.leading` c1, `partyStrand.carried` r2 |
| playerhunting | partyrooms | 0 | 0 | 1 | `Brain.onErrand` c1 |
| playerhunting | pvp | 22 | 14 | 16 | `Brain.aggroDiscs` c1, `Brain.avoided` c3, `Brain.duel` c3, `Brain.fightRule` c1, `Brain.partyMate` c1, `Brain.pkHunt` c1, `Brain.pkStart` c1, `Brain.pkVictim` c1, `Brain.playerNamed` c1, `Brain.pvpReact` c1, `Brain.pvpRef` c1, `Brain.pvpRows` c1, `Duel.Challenged` r1 w1, `Duel.Name` r1 w1, `Duel.Party` r1 w1, `Duel.Phase` r3 w1, `Duel.Result` r1 w1, `Duel.Since` w1, `Opponent.Row` r1, `aggroDisc.at` r1, `aggroDisc.r` r2, `duelAsk.at` r2, `duelAsk.due` r1, `duelAsk.party` r3, `pvpWorld.arena` r1, `pvpWorld.asked` r1, `pvpWorld.duel` r1 w1, `pvpWorld.find` w7, `pvpWorld.opponents` r1, `pvpWorld.siege` r1 |
| playerhunting | siege | 1 | 0 | 0 | `siegeState.fields` r1 |
| playerhunting | spots | 0 | 0 | 1 | `spotVisit.farming` c1 |
| project | clan | 4 | 1 | 11 | `Brain.memberActive` c5, `Brain.recipeScrolls` c6, `memberState.due` w1, `memberState.project` r4 |
| project | errand | 0 | 0 | 1 | `npcVisit.active` c1 |
| project | gear | 2 | 2 | 8 | `Brain.beats` c2, `Brain.gearItem` c3, `Brain.nextGrade` c1, `Brain.townFare` c1, `Brain.worn` c1, `gearItem.part` r2, `gearState.ahead` w2 |
| project | market | 1 | 0 | 15 | `Brain.boardWorkshop` c1, `Brain.chainNeed` c2, `Brain.chainStock` c2, `Brain.itemBuyers` c1, `Brain.itemSaleOn` c1, `Brain.knownWorkshops` c2, `Brain.merchantPays` c1, `Brain.readBoard` c3, `Brain.saleItems` c1, `Brain.workshopNeed` c1, `knownWorkshop.owner` r1 |
| project | party | 0 | 0 | 1 | `Brain.craftAside` c1 |
| project | shop | 1 | 0 | 8 | `Brain.carried` c6, `Brain.floor` c1, `Brain.uses` c1, `shopVisit.v` r1 |
| project | shots | 0 | 0 | 1 | `Brain.shotTable` c1 |
| project | spots | 0 | 0 | 1 | `spotVisit.atSpot` c1 |
| project | supplytrip | 0 | 0 | 1 | `Brain.preparing` c1 |
| project | trade | 1 | 7 | 5 | `Brain.boardTown` c2, `Brain.dropHandover` c1, `Brain.handoverHanded` c1, `Brain.handoverTarget` c1, `handoverRun.failed` w1, `handoverRun.handed` w1, `handoverRun.id` w1, `handoverRun.post` r1 w1, `handoverRun.price` w1, `handoverRun.sale` w1, `handoverRun.sent` w1 |
| project | trip | 0 | 0 | 1 | `Brain.tripStart` c1 |
| project | valuables | 0 | 0 | 1 | `Brain.valuableFees` c1 |
| project | warehouse | 21 | 7 | 3 | `Brain.startPrivate` c1, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Deposit` w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r2 w2, `WarehouseStatus.Contents` r2, `WarehouseStatus.Known` r6, `privateQueue.ahead` c1, `warehouseErrand.openDue` c1, `warehouseErrand.private` r6 w1, `warehouseErrand.queue` r1, `warehouseErrand.retryAt` r1, `warehouseErrand.running` r3 |
| project | workshop | 1 | 0 | 2 | `Brain.learnableBy` c1, `Brain.workshops` c1, `workshopCycle.refused` r1 |
| pvp | arena | 0 | 1 | 4 | `Brain.arenaEnd` c2, `arenaTrip.active` c2, `arenaTrip.died` w1 |
| pvp | combat | 5 | 0 | 21 | `Brain.bowEquipped` c2, `Brain.buffDue` c1, `Brain.castPending` c1, `Brain.castReach` c3, `Brain.disengage` c1, `Brain.fight` c1, `Brain.forced` c1, `Brain.mayFight` c7, `Brain.mayFlee` c1, `Brain.tryStep` c3, `reach.rng` r5 |
| pvp | duels | 0 | 0 | 4 | `Brain.partyDuelFoe` c1, `Brain.partyDuelLive` c2, `Brain.partyMateNamed` c1 |
| pvp | gear | 16 | 2 | 6 | `Brain.rawWorn` c1, `gearInputs.key` r1, `gearItem.part` r2, `gearModel.build` r1, `gearModel.buildOf` c1, `gearModel.calib` r1, `gearModel.dressed` c1, `gearModel.in` r1, `gearModel.norm` r1, `gearModel.pvp` r4 w2, `gearModel.value` c2, `outfit.dyes` r1, `outfit.key` c1, `outfit.sets` r1, `outfit.shot` r1, `outfit.w` r2 |
| pvp | kernel | 2 | 2 | 12 | `Brain.between` c1, `Brain.build` c2, `Brain.flee` c1, `Brain.stepState` c2, `Brain.toggle` c1, `Brain.wornKind` c1, `buildKey.class` r1, `holds.held` c2, `holds.prune` c1, `holds.set` c1, `stepState.breaking` w1, `stepState.interrupt` w1, `stepState.peel` r1 |
| pvp | olympiad | 0 | 0 | 6 | `Brain.inOlympiad` c4, `Brain.olympiadEvent` c1, `Brain.olympiadFoe` c1 |
| pvp | party | 0 | 0 | 2 | `Brain.channelMate` c2 |
| pvp | partybuffer | 0 | 2 | 2 | `Brain.castOn` c1, `Brain.healSkill` c1, `buffKey.skill` w1, `buffKey.target` w1 |
| pvp | partypvp | 0 | 0 | 7 | `Brain.healSeen` c1, `Brain.launchSeen` c1, `Brain.partyAttack` c1, `Brain.partyFight` c1, `Brain.partySleep` c1, `Brain.partyStrike` c1, `Brain.sleeps` c1 |
| pvp | playerhunting | 0 | 1 | 10 | `Brain.answerDuel` c1, `Brain.engages` c1, `Brain.nearestPlayer` c1, `Brain.noHunt` c2, `Brain.pvpFighters` c3, `Brain.unableSeen` c1, `findState.hold` c1, `findState.whisper` w1 |
| pvp | sevensigns | 0 | 0 | 1 | `Brain.signsMode` c1 |
| pvp | shop | 0 | 0 | 4 | `Brain.carried` c2, `Brain.castReady` c2 |
| pvp | shots | 1 | 0 | 1 | `Brain.shotTable` c1, `shotItem.kind` r1 |
| pvp | siege | 0 | 0 | 8 | `Brain.battlefield` c1, `Brain.combatZoneSeen` c1, `Brain.fieldZone` c1, `Brain.sameField` c1, `Brain.siegeAlly` c1, `Brain.siegeDied` c1, `Brain.siegeEvent` c1, `Brain.siegeFoe` c1 |
| pvp | spots | 3 | 3 | 1 | `Brain.leaveSpot` c1, `spotVisit.avoid` w1, `spotVisit.failed` r1 w1, `spotVisit.idx` r2, `spotVisit.retryAt` w1 |
| pvp | usemeter | 2 | 0 | 4 | `Brain.refills` c1, `Brain.soldNear` c1, `Brain.supplies` c1, `Brain.weightCap` c1, `supply.count` r1, `supply.item` r1 |
| pvp | view | 0 | 0 | 1 | `Brain.drinkPotion` c1 |
| pvp | walk | 3 | 0 | 8 | `Brain.goTo` c1, `Brain.walker` c3, `walker.lineOpen` c1, `walker.nav` r3, `walker.segmentOK` c2, `walker.sightOpen` c1 |
| rest | combat | 0 | 0 | 1 | `Brain.knowsAttackSkill` c1 |
| rest | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| rest | party | 0 | 0 | 4 | `Brain.inBotParty` c1, `Brain.leading` c1, `Brain.leadsBotParty` c1, `Brain.partyCrew` c1 |
| rest | partybuffer | 0 | 0 | 2 | `Brain.buffsMembers` c1, `Brain.rebuffCost` c1 |
| rest | spots | 2 | 0 | 2 | `Brain.fitMargin` c1, `Brain.spotInput` c1, `spotVisit.held` r1, `spotVisit.idx` r1 |
| servitor | combat | 0 | 0 | 10 | `Brain.attackers` c3, `Brain.castPending` c1, `Brain.mayFight` c3, `Brain.restrained` c3 |
| servitor | corpse | 0 | 0 | 1 | `Brain.summonFrom` c1 |
| servitor | kernel | 0 | 0 | 6 | `Brain.build` c6 |
| servitor | partybuffer | 1 | 6 | 3 | `Brain.castOn` c3, `buffKey.skill` w3, `buffKey.target` r1 w3 |
| servitor | pvp | 0 | 0 | 2 | `Brain.skillData` c2 |
| servitor | rest | 0 | 0 | 1 | `Brain.restWithheld` c1 |
| servitor | shop | 9 | 6 | 4 | `Brain.carried` c2, `Brain.castReady` c2, `reagent.count` r6 w3, `reagent.item` r3 w3 |
| servitor | spots | 1 | 0 | 2 | `Brain.diedAtSpot` c1, `spotVisit.farming` c1, `spotVisit.idx` r1 |
| sevensigns | errand | 15 | 0 | 15 | `Brain.approach` c1, `Brain.giveUp` c7, `Brain.pickVisit` c1, `npcVisit.active` c4, `npcVisit.npcID` r1, `npcVisit.obj` r10, `npcVisit.opened` r2, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| sevensigns | kernel | 0 | 0 | 4 | `holds.held` c2, `holds.set` c2 |
| sevensigns | multisell | 5 | 0 | 9 | `Brain.tripChoose` c1, `multisellTrip.chooses` r1, `multisellTrip.entry` c1, `multisellTrip.inventory` c1, `multisellTrip.link` c1, `multisellTrip.message` c1, `multisellTrip.page` c1, `multisellTrip.sent` c1, `multisellTrip.start` c1, `multisellTrip.step` r4, `multisellTrip.waiting` c1 |
| sevensigns | pvp | 0 | 0 | 2 | `Brain.cpLack` c1, `Brain.cpShort` c1 |
| sevensigns | shop | 0 | 0 | 6 | `Brain.carried` c5, `Brain.floor` c1 |
| sevensigns | walk | 0 | 0 | 1 | `walker.talking` c1 |
| shop | buffs | 0 | 0 | 1 | `Brain.buffPotionRow` c1 |
| shop | clan | 0 | 0 | 1 | `Brain.memberFees` c1 |
| shop | crafting | 1 | 0 | 2 | `Brain.crystalGearWants` c1, `Brain.noteShopBuy` c1, `crystalYield.count` r1 |
| shop | deathpenalty | 0 | 0 | 2 | `Brain.keepsRecovery` c1, `Brain.recoveryWants` c1 |
| shop | dyes | 0 | 0 | 2 | `Brain.dyeWants` c1, `Brain.plannedDye` c1 |
| shop | enchant | 0 | 0 | 1 | `Brain.keepsScroll` c1 |
| shop | errand | 17 | 17 | 15 | `Brain.approach` c1, `Brain.giveUp` c3, `npcVisit.active` c9, `npcVisit.at` w2, `npcVisit.npcID` r4 w2, `npcVisit.obj` r10 w1, `npcVisit.opened` r1 w3, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1 w9, `npcVisit.why` r1 |
| shop | gear | 2 | 0 | 15 | `Brain.gearClass` c1, `Brain.gearGoal` c1, `Brain.gearItem` c2, `Brain.gearWants` c1, `Brain.jumpGoal` c1, `Brain.keepsForSet` c1, `Brain.pieceScore` c2, `Brain.spend` c1, `Brain.upgrade` c2, `Brain.worn` c3, `gearItem.part` r2 |
| shop | kernel | 0 | 0 | 5 | `Brain.build` c2, `holds.held` c1, `holds.set` c2 |
| shop | loot | 0 | 0 | 2 | `Brain.bagFull` c1, `Brain.spareJewelry` c1 |
| shop | market | 0 | 0 | 5 | `Brain.chainKeeps` c1, `Brain.chainLacks` c1, `Brain.demandKept` c1, `Brain.shopGoal` c1, `Brain.workshopOre` c1 |
| shop | multisell | 0 | 0 | 5 | `Brain.exchangeKeeps` c1, `Brain.exchangeWants` c1, `Brain.isShadow` c1, `Brain.merchantGoal` c1, `Brain.shadowNext` c1 |
| shop | party | 1 | 0 | 4 | `Brain.craftAside` c1, `Brain.raiseScrollWants` c1, `Brain.spawnWalk` c1, `Brain.townOf` c1, `raiseScroll.item` r1 |
| shop | project | 0 | 0 | 7 | `Brain.projectKeeps` c1, `Brain.projectLacks` c1, `Brain.projectShare` c2, `Brain.saleScroll` c1, `Brain.unsaved` c2 |
| shop | pvp | 0 | 0 | 1 | `Brain.keepsPvPItem` c1 |
| shop | servitor | 0 | 0 | 1 | `Brain.summonLife` c1 |
| shop | shots | 0 | 0 | 8 | `Brain.fallsBack` c1, `Brain.keepsShot` c1, `Brain.shotStock` c1, `Brain.shotTable` c3, `Brain.shotWants` c1, `Brain.usableShot` c1 |
| shop | supplytrip | 0 | 0 | 1 | `Brain.loadSendsHome` c1 |
| shop | training | 1 | 2 | 0 | `trainerVisit.again` w1, `trainerVisit.doneLevel` w1, `trainerVisit.npc` r1 |
| shop | usemeter | 10 | 0 | 6 | `Brain.refillRow` c1, `Brain.restockOf` c1, `Brain.supplies` c3, `Brain.supplyWants` c1, `supply.count` r2, `supply.extra` r2, `supply.item` r6 |
| shop | valuables | 0 | 0 | 2 | `Brain.valuable` c1, `Brain.valuableFees` c1 |
| shots | clan | 0 | 2 | 1 | `Brain.memberShotGrades` c1, `clanShots.grades` w1, `clanShots.table` w1 |
| shots | gear | 5 | 0 | 5 | `Brain.beatsBy` c1, `Brain.gearItem` c1, `Brain.rawWorn` c1, `Brain.valuer` c1, `Brain.worn` c1, `gearItem.part` r1, `gearModel.role` r2, `gearModel.tank` r2 |
| shots | market | 1 | 0 | 0 | `marketBook.prices` r1 |
| shots | multisell | 0 | 0 | 2 | `Brain.isShadow` c1, `Brain.keptWeapon` c1 |
| shots | shop | 1 | 0 | 5 | `Brain.carried` c3, `Brain.hold` c1, `Brain.nextWeapon` c1, `shopList.products` r1 |
| shots | usemeter | 3 | 1 | 6 | `Brain.refills` c1, `Brain.restockOf` c2, `Brain.shotNeed` c1, `Brain.supplies` c1, `Brain.weightCap` c1, `supply.count` r2, `supply.item` r1 w1 |
| siege | combat | 0 | 0 | 3 | `Brain.attackers` c1, `Brain.fight` c1, `Brain.mayFight` c1 |
| siege | kernel | 0 | 0 | 1 | `Brain.toggle` c1 |
| siege | olympiad | 0 | 0 | 2 | `Brain.inOlympiad` c2 |
| siege | party | 1 | 0 | 0 | `partyStrand.carried` r1 |
| siege | playerhunting | 0 | 0 | 2 | `Brain.aboveStand` c1, `Brain.nearestPlayer` c1 |
| siege | pvp | 11 | 13 | 10 | `Brain.arenaAt` c1, `Brain.fightRule` c1, `Brain.immobile` c2, `Brain.inDuel` c3, `Brain.pvpReact` c3, `Opponent.Relation` r4, `arenaPos.Arena` r1, `pvpWorld.opponents` r2, `pvpWorld.siege` r4 w13 |
| siege | spots | 0 | 0 | 1 | `Brain.leaveSpot` c1 |
| siege | walk | 0 | 0 | 2 | `Brain.goTo` c2 |
| spoil | combat | 0 | 0 | 4 | `Brain.castPending` c2, `Brain.castReach` c1, `Brain.engageWalk` c1 |
| spoil | kernel | 0 | 0 | 2 | `Brain.build` c1, `Brain.toggle` c1 |
| spoil | shop | 0 | 0 | 1 | `Brain.castReady` c1 |
| spots | combat | 3 | 0 | 1 | `Brain.undeadSpots` c1, `engageState.id` r2, `engageState.stand` r1 |
| spots | crafting | 0 | 0 | 1 | `Brain.craftStock` c1 |
| spots | death | 0 | 0 | 5 | `Brain.deathBars` c4, `Brain.deathsBroke` c1 |
| spots | errand | 0 | 0 | 2 | `npcVisit.active` c2 |
| spots | farming | 0 | 0 | 1 | `Brain.farmTarget` c1 |
| spots | gear | 0 | 0 | 1 | `Brain.reported` c1 |
| spots | kernel | 0 | 0 | 9 | `Brain.build` c4, `holds.extend` c1, `holds.held` c2, `holds.prune` c1, `holds.set` c1 |
| spots | market | 1 | 0 | 12 | `Brain.claimHuntSpot` c1, `Brain.claimWantsAt` c1, `Brain.demandCands` c1, `Brain.demandHolds` c1, `Brain.demandSettings` c1, `Brain.demandWants` c1, `Brain.huntHolds` c1, `Brain.huntMoves` c1, `Brain.overClaimed` c1, `Brain.partyHunt` c1, `Brain.recipeWorth` c1, `Brain.releaseWants` c1, `DemandSettings.Weight` r1 |
| spots | outcome | 1 | 0 | 2 | `Brain.stayArrive` c1, `Brain.stayEnd` c1, `spotStay.open` r1 |
| spots | party | 0 | 0 | 37 | `Brain.bandPackFits` c1, `Brain.botLevels` c1, `Brain.carrying` c3, `Brain.claimHunt` c1, `Brain.farmsBand` c2, `Brain.fitBand` c5, `Brain.huntLeads` c1, `Brain.inBotParty` c2, `Brain.leading` c2, `Brain.leadsBotMembers` c1, `Brain.leadsWide` c2, `Brain.logNoCarryTrip` c1, `Brain.misfit` c4, `Brain.partyCrew` c1, `Brain.partyExpRates` c1, `Brain.shareLevel` c4, `Brain.spotWeight` c3, `crew.attackers` c1, `crew.healers` c1 |
| spots | project | 1 | 0 | 0 | `projectSession.hunt` r1 |
| spots | pvp | 0 | 0 | 1 | `Brain.karmaWalkFailed` c1 |
| spots | servitor | 0 | 0 | 2 | `Brain.servitorModel` c1, `Brain.spotMargin` c1 |
| spots | sevensigns | 0 | 0 | 1 | `Brain.signsFarms` c1 |
| spots | shop | 0 | 0 | 1 | `Brain.carried` c1 |
| spots | siege | 0 | 0 | 2 | `Brain.siegeBlocks` c2 |
| spots | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| spots | supplytrip | 1 | 0 | 1 | `Brain.preparing` c1, `townPrep.armed` r1 |
| spots | townhops | 1 | 0 | 3 | `Brain.rotate` c1, `Brain.rotates` c2, `townRota.farm` r1 |
| spots | trip | 4 | 6 | 3 | `Brain.farmsNear` c1, `Brain.planTrip` c1, `Brain.starterTrip` c1, `travelTrip.onward` r1 w6, `travelTrip.unpaidUntil` r1, `travelTrip.v` r2 |
| spots | walk | 36 | 12 | 6 | `Brain.goTo` c2, `Brain.leaveWater` c1, `Brain.standing` c2, `Brain.walker` c1, `walker.breath` r4, `walker.dest` r1, `walker.from` r1 w1, `walker.nav` r13, `walker.ok` r1 w1, `walker.out` w5, `walker.pins` w1, `walker.plan` r6 w1, `walker.purpose` r2, `walker.route` r5 w1, `walker.status` r1, `walker.swamFrom` r1 w1, `walker.want` r1 w1 |
| spots | warehouse | 4 | 0 | 0 | `WarehouseStatus.Contents` r2, `warehouseErrand.private` r2 |
| spots | workshop | 0 | 6 | 8 | `Brain.shotWithoutCrystal` c1, `Brain.workshopGear` c2, `Brain.workshopInput` c2, `Brain.workshopRotate` c1, `Brain.workshops` c2, `workshopCycle.hunt` w1, `workshopCycle.targets` w1, `workshopKey.common` w1, `workshopKey.commonLevel` w1, `workshopKey.dwarven` w1, `workshopKey.dwarvenLevel` w1 |
| status | crafting | 0 | 0 | 1 | `Brain.crafterStatus` c1 |
| status | gear | 0 | 0 | 1 | `Brain.paidTowns` c1 |
| status | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| status | market | 0 | 0 | 1 | `Brain.demandStatus` c1 |
| status | orders | 2 | 0 | 0 | `orders.whispered` r1, `standing.cmd` r1 |
| status | party | 1 | 0 | 4 | `Brain.carryTrip` c1, `Brain.partyCall` c1, `Brain.statusErrand` c1, `Brain.stranded` c1, `partyStrand.carried` r1 |
| status | partybuffer | 0 | 0 | 2 | `Brain.buffsMissing` c1, `Brain.lapsesWithin` c1 |
| status | project | 0 | 0 | 1 | `projectBook.status` c1 |
| status | pvp | 0 | 0 | 1 | `Brain.pvpStatus` c1 |
| status | spots | 5 | 0 | 5 | `Brain.huntTargets` c1, `Brain.spotItems` c1, `Brain.spotWhy` c1, `earnWindow.stuck` r1, `spotVisit.earn` r1, `spotVisit.earning` r1, `spotVisit.farming` c2, `spotVisit.idx` r2 |
| status | valuables | 0 | 0 | 1 | `valuables.ledger` c1 |
| status | view | 0 | 0 | 1 | `Brain.townStatus` c1 |
| status | walk | 0 | 0 | 1 | `walker.failed` c1 |
| status | warehouse | 1 | 0 | 0 | `warehouseErrand.stashed` r1 |
| store | classchange | 1 | 0 | 0 | `classVisit.v` r1 |
| store | crafting | 0 | 0 | 15 | `Brain.buyGear` c1, `Brain.carriedLoose` c7, `Brain.craftStock` c1, `Brain.crystalDShort` c2, `Brain.gearWork` c1, `Brain.noteBought` c1, `Brain.releasedGear` c1, `Brain.stampProducts` c1 |
| store | dyes | 1 | 0 | 0 | `dyeVisit.v` r1 |
| store | errand | 0 | 0 | 5 | `npcVisit.active` c5 |
| store | gear | 0 | 0 | 4 | `Brain.keepsForSet` c1, `Brain.wearsNext` c2, `Brain.worn` c1 |
| store | kernel | 0 | 0 | 2 | `Brain.toggle` c2 |
| store | market | 0 | 0 | 1 | `Brain.readBoard` c1 |
| store | multisell | 1 | 0 | 1 | `Brain.plannedExchange` c1, `exchangeOffer.crystals` r1 |
| store | newbie | 1 | 0 | 0 | `newbieVisit.v` r1 |
| store | orders | 0 | 0 | 2 | `Brain.assisted` c1, `Brain.followed` c1 |
| store | shop | 1 | 0 | 2 | `Brain.floor` c1, `Brain.keepsItem` c1, `shopVisit.v` r1 |
| store | trade | 0 | 0 | 2 | `Brain.handoverHolds` c2 |
| store | training | 1 | 0 | 0 | `trainerVisit.npc` r1 |
| store | trip | 1 | 0 | 0 | `travelTrip.v` r1 |
| store | valuables | 4 | 2 | 12 | `Brain.ownTradeRequest` c4, `Brain.storeHeld` c1, `Brain.valuable` c2, `Brain.valuableFloor` c1, `Brain.valuablesByScore` c1, `Brain.valuablesLeft` c2, `valuableEntry.carried` r1, `valuableEntry.released` r1, `valuableKey.enchant` r1 w1, `valuableKey.template` r1 w1, `valuables.released` c1 |
| store | warehouse | 4 | 0 | 0 | `WarehouseStatus.Contents` r2, `warehouseErrand.private` r2 |
| store | workshop | 9 | 0 | 15 | `Brain.recipeScroll` c1, `Brain.shotWithoutCrystal` c1, `Brain.workshopGear` c2, `Brain.workshopInput` c2, `Brain.workshopKeep` c2, `Brain.workshopScrolls` c1, `Brain.workshopShot` c1, `Brain.workshops` c4, `sessionSelector.next` c1, `workshopCycle.refused` r1, `workshopCycle.sessions` r1, `workshopCycle.town` r1, `workshopCycle.until` r3, `workshopKeep.crystals` r1, `workshopKeep.materials` r1, `workshopKeep.products` r1 |
| supplytrip | death | 5 | 0 | 0 | `leaderWatch.home` r1, `leaderWatch.lost` r1, `leaderWatch.name` r1, `leaderWatch.seen` r1, `leaderWatch.teleported` r1 |
| supplytrip | deathpenalty | 0 | 0 | 1 | `Brain.penaltyTrip` c1 |
| supplytrip | enchant | 0 | 0 | 1 | `Brain.inTown` c1 |
| supplytrip | errand | 0 | 0 | 6 | `Brain.giveUp` c4, `npcVisit.active` c2 |
| supplytrip | gear | 0 | 2 | 3 | `Brain.gearTown` c1, `Brain.towardGoal` c2, `gearState.fetchDue` w1, `gearState.fetchLooked` w1 |
| supplytrip | kernel | 0 | 0 | 2 | `Brain.toggle` c1, `holds.set` c1 |
| supplytrip | loot | 0 | 0 | 4 | `Brain.slowed` c2, `Brain.stashOpen` c1, `Brain.stashRows` c1 |
| supplytrip | market | 0 | 1 | 3 | `Brain.buyTown` c1, `Brain.demandFound` c1, `Brain.demandTripped` c1, `craftChain.due` w1 |
| supplytrip | party | 1 | 0 | 4 | `Brain.inBotParty` c1, `Brain.leader` c1, `Brain.leading` c1, `Brain.partyTrip` c1, `leaderView.pos` r1 |
| supplytrip | project | 0 | 1 | 0 | `projectSession.due` w1 |
| supplytrip | shop | 2 | 1 | 7 | `Brain.carried` c3, `Brain.floor` c1, `Brain.junk` c1, `Brain.reagentShort` c1, `Brain.reagentWants` c1, `shopVisit.nextAt` w1, `shopVisit.rounds` r2 |
| supplytrip | shots | 0 | 0 | 3 | `Brain.shotWants` c1, `Brain.shotWeapons` c1, `Brain.shotsFor` c1 |
| supplytrip | spots | 1 | 0 | 7 | `Brain.leaveSpot` c1, `Brain.locate` c2, `Brain.locatePlace` c1, `Brain.navDistance` c1, `spotVisit.arrived` r1, `spotVisit.farming` c2 |
| supplytrip | status | 0 | 0 | 2 | `Brain.nearestTown` c1, `Brain.travelTowns` c1 |
| supplytrip | store | 1 | 0 | 0 | `storeState.stoodAt` r1 |
| supplytrip | townhops | 0 | 0 | 1 | `Brain.farmOver` c1 |
| supplytrip | trade | 0 | 1 | 0 | `handoverRun.post` w1 |
| supplytrip | trip | 5 | 1 | 8 | `Brain.farmsNear` c1, `Brain.planGoal` c1, `Brain.planPath` c2, `Brain.ruleTravel` c1, `Brain.walkInstead` c3, `travelTrip.onward` r1 w1, `travelTrip.shunned` r1, `travelTrip.step` r1, `travelTrip.v` r2 |
| supplytrip | usemeter | 0 | 0 | 7 | `Brain.firstShotRate` c1, `Brain.soldNear` c1, `Brain.supplyPotion` c2, `Brain.supplyWants` c1, `useMeter.rate` c2 |
| supplytrip | walk | 0 | 0 | 1 | `Brain.goTo` c1 |
| supplytrip | workshop | 0 | 0 | 1 | `Brain.huntOver` c1 |
| townhops | enchant | 0 | 0 | 1 | `Brain.inTown` c1 |
| townhops | errand | 0 | 2 | 0 | `npcVisit.at` w1, `npcVisit.npcID` w1 |
| townhops | kernel | 0 | 0 | 1 | `holds.held` c1 |
| townhops | spots | 0 | 0 | 2 | `Brain.hopFarms` c1, `Brain.leaveSpot` c1 |
| townhops | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| townhops | trip | 3 | 8 | 0 | `travelTrip.dest` w1, `travelTrip.gk` w1, `travelTrip.hopAt` r2 w4, `travelTrip.shunned` r1, `travelTrip.step` w1, `travelTrip.v` w1 |
| townhops | workshop | 0 | 0 | 2 | `Brain.workshops` c2 |
| trade | clan | 0 | 0 | 2 | `Brain.memberActive` c1, `Brain.recipeScrolls` c1 |
| trade | errand | 0 | 0 | 3 | `Brain.giveUp` c3 |
| trade | market | 0 | 0 | 10 | `Brain.boardWorkshop` c1, `Brain.buysItem` c1, `Brain.chainStock` c1, `Brain.postItemSale` c1, `Brain.readBoard` c3, `Brain.ruleItemBuy` c1, `Brain.wantSaleOver` c1, `Brain.workshopNeed` c1 |
| trade | party | 0 | 0 | 14 | `Brain.craftAsideDone` c1, `Brain.craftAsideStands` c1, `Brain.craftGiveFrom` c1, `Brain.craftGiveSent` c1, `Brain.craftGiveStep` c1, `Brain.craftGiveTrade` c1, `Brain.craftHandStep` c1, `Brain.craftTakeStep` c1, `Brain.fareFrom` c1, `Brain.fareSent` c1, `Brain.fareStep` c1, `Brain.fareTrade` c1, `Brain.postCraftHandover` c1, `Brain.takesCraft` c1 |
| trade | project | 6 | 0 | 9 | `Brain.buysScroll` c1, `Brain.handoverOrder` c1, `Brain.postScrollSale` c1, `Brain.projectComplete` c1, `Brain.projectOrderable` c1, `Brain.projectScroll` c2, `Brain.projectsOn` c2, `projectBook.open` r6 |
| trade | shop | 0 | 0 | 7 | `Brain.carried` c4, `Brain.floor` c1, `Brain.hold` c1, `Brain.keeps` c1 |
| trade | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| trade | store | 2 | 0 | 5 | `Brain.endSession` c1, `Brain.lootPrice` c1, `Brain.storeLoot` c1, `storeState.active` c2, `storeState.prices` r1, `storeState.step` r1 |
| trade | valuables | 0 | 0 | 6 | `Brain.agreedDeal` c1, `Brain.inviteSent` c1, `Brain.valuable` c1, `Brain.valuableGoods` c2, `Brain.valuableUnit` c1 |
| trade | walk | 0 | 0 | 2 | `Brain.goTo` c2 |
| trade | workshop | 4 | 0 | 5 | `Brain.learnable` c2, `Brain.workshops` c2, `sessionSelector.forceWorkshop` c1, `workshopCycle.refused` r1, `workshopCycle.sessions` r1, `workshopCycle.step` r1, `workshopCycle.town` r1 |
| training | errand | 14 | 5 | 12 | `Brain.approach` c1, `Brain.giveUp` c2, `Brain.walkTo` c1, `errandStep.String` c1, `giveUpReason.String` c1, `npcVisit.active` c4, `npcVisit.at` r4 w2, `npcVisit.clicks` r1, `npcVisit.npcID` r2 w2, `npcVisit.obj` r3 w1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.stand` r1, `npcVisit.walkAt` r1, `npcVisit.why` r2 |
| training | kernel | 0 | 0 | 8 | `Brain.build` c4, `holds.held` c2, `holds.set` c2 |
| training | orders | 1 | 0 | 0 | `orders.follow` r1 |
| training | party | 1 | 0 | 5 | `Brain.carrying` c1, `Brain.inBotParty` c1, `Brain.leading` c1, `Brain.spawnWalk` c1, `Brain.townLeash` c1, `partyStrand.carried` r1 |
| training | shop | 0 | 0 | 2 | `Brain.missingItem` c1, `shopVisit.wantBook` c1 |
| training | spots | 0 | 0 | 1 | `spotVisit.farming` c1 |
| training | walk | 1 | 0 | 1 | `walker.dest` r1, `walker.failed` c1 |
| trip | death | 1 | 0 | 0 | `leaderWatch.teleported` r1 |
| trip | errand | 10 | 4 | 13 | `Brain.approach` c1, `Brain.giveUp` c4, `npcVisit.active` c6, `npcVisit.at` w1, `npcVisit.npcID` w1, `npcVisit.obj` r5, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r4 w2, `npcVisit.why` r1 |
| trip | gear | 0 | 0 | 2 | `Brain.gearTown` c1, `Brain.townFare` c1 |
| trip | kernel | 0 | 0 | 3 | `holds.held` c2, `holds.set` c1 |
| trip | market | 0 | 0 | 1 | `Brain.buyTown` c1 |
| trip | party | 0 | 0 | 9 | `Brain.cannotFollowTrip` c1, `Brain.fareHold` c1, `Brain.fitBand` c1, `Brain.gatherHold` c1, `Brain.inBotParty` c1, `Brain.leadsBotMembers` c2, `Brain.regrouping` c1, `Brain.spotWeight` c1 |
| trip | project | 0 | 0 | 1 | `Brain.saleTown` c1 |
| trip | sevensigns | 0 | 0 | 3 | `Brain.signsEnters` c1, `Brain.signsMode` c1, `Brain.signsRefused` c1 |
| trip | spots | 4 | 1 | 8 | `Brain.locatePlace` c2, `Brain.navDistance` c2, `Brain.spotFitsBand` c1, `Brain.spotPoint` c1, `Brain.starterFits` c1, `Brain.starterMode` c1, `navPoint.at` r3, `spotVisit.avoid` r1, `spotVisit.retryAt` w1 |
| trip | status | 0 | 0 | 5 | `Brain.nearestTown` c5 |
| trip | supplytrip | 2 | 4 | 0 | `supplyTrip.cause` r1, `supplyTrip.goal` w3, `supplyTrip.walk` r1 w1 |
| trip | townhops | 0 | 0 | 1 | `Brain.planHop` c1 |
| usemeter | outcome | 0 | 0 | 2 | `Brain.stayDrank` c2 |
| usemeter | pvp | 0 | 0 | 2 | `Brain.supplyCures` c2 |
| usemeter | shop | 0 | 0 | 3 | `Brain.carried` c3 |
| usemeter | shots | 5 | 0 | 5 | `Brain.buyShot` c1, `Brain.shotStock` c1, `Brain.shotTable` c1, `Brain.shotWeapons` c1, `Brain.shotsFor` c1, `weapon.atkSpd` r1, `weapon.reuse` r1, `weapon.soulshots` r1, `weapon.spiritshots` r1, `weapon.swing` r1 |
| usemeter | supplytrip | 1 | 0 | 0 | `townPrep.armed` r1 |
| valuables | chat | 0 | 0 | 1 | `Brain.chatDelay` c1 |
| valuables | clan | 4 | 0 | 0 | `memberState.asked` r1, `memberState.holds` r2, `memberState.wired` r1 |
| valuables | crafting | 1 | 0 | 0 | `crafterCycle.phase` r1 |
| valuables | enchant | 1 | 0 | 0 | `enchantState.step` r1 |
| valuables | gear | 1 | 0 | 3 | `Brain.keepsForSet` c1, `Brain.upgrade` c1, `Brain.worn` c1, `gearState.obj` r1 |
| valuables | market | 0 | 0 | 1 | `marketVisit.active` c1 |
| valuables | project | 0 | 0 | 1 | `Brain.projectKeeps` c1 |
| valuables | shop | 0 | 0 | 2 | `Brain.hold` c1, `Brain.keeps` c1 |
| valuables | shots | 0 | 0 | 1 | `Brain.fallsBack` c1 |
| valuables | store | 0 | 0 | 10 | `Brain.called` c4, `Brain.storeListed` c1, `Brain.storePrice` c1, `Brain.tradeReady` c2, `storeState.active` c2 |
| valuables | trade | 0 | 2 | 0 | `tradeOffer.key` w1, `tradeOffer.row` w1 |
| valuables | walk | 0 | 0 | 3 | `Brain.goTo` c3 |
| valuables | warehouse | 37 | 11 | 11 | `Brain.startPrivate` c2, `Brain.stepWarehouse` c5, `WarehouseRequest.Anchor` w2, `WarehouseRequest.Deposit` w2, `WarehouseRequest.Look` w1, `WarehouseRequest.Private` r1 w1, `WarehouseRequest.Reach` w2, `WarehouseRequest.Withdraw` w1, `WarehouseStatus.Contents` r2, `WarehouseStatus.Known` r7, `warehouseErrand.cancelPrivate` c2, `warehouseErrand.noPrivate` r5 w1, `warehouseErrand.openDue` c2, `warehouseErrand.private` r7 w1, `warehouseErrand.req` r1, `warehouseErrand.retryAt` r2, `warehouseErrand.running` r12 |
| view | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| walk | kernel | 0 | 0 | 2 | `Brain.toggle` c2 |
| walk | pvp | 0 | 0 | 1 | `Brain.karmaArea` c1 |
| walk | siege | 0 | 0 | 1 | `Brain.siegeArea` c1 |
| walk | spots | 2 | 4 | 1 | `Brain.swimOut` c1, `navPoint.m` r2, `spotVisit.adrift` w1, `swimFor.dest` w1, `swimFor.drops` w1, `swimFor.walk` w1 |
| walk | store | 1 | 0 | 0 | `storeState.stoodAt` r1 |
| walk | supplytrip | 0 | 0 | 1 | `Brain.safeToEscape` c1 |
| warehouse | crafting | 0 | 0 | 2 | `Brain.crafting` c1, `Brain.warehouseWant` c1 |
| warehouse | errand | 14 | 12 | 16 | `Brain.approach` c2, `Brain.giveUp` c8, `npcVisit.active` c4, `npcVisit.at` w2, `npcVisit.npcID` r3 w2, `npcVisit.obj` r8 w1, `npcVisit.opened` r1 w2, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1 w5, `npcVisit.why` r1 |
| warehouse | gear | 0 | 2 | 2 | `Brain.queueSetFetch` c2, `gearState.fetchDue` w1, `gearState.fetchLooked` w1 |
| warehouse | kernel | 0 | 0 | 2 | `holds.held` c1, `holds.set` c1 |
| warehouse | loot | 0 | 0 | 1 | `Brain.queueStash` c1 |
| warehouse | market | 0 | 1 | 2 | `Brain.queueChain` c2, `craftChain.due` w1 |
| warehouse | party | 0 | 0 | 1 | `Brain.spawnWalk` c1 |
| warehouse | project | 0 | 1 | 2 | `Brain.queueProject` c2, `projectSession.due` w1 |
| warehouse | shop | 0 | 0 | 1 | `Brain.carried` c1 |
| warehouse | valuables | 0 | 0 | 1 | `valuables.markDeposited` c1 |
| workshop | clan | 0 | 0 | 1 | `Brain.recipeScrolls` c1 |
| workshop | crafting | 14 | 18 | 15 | `Brain.batchGear` c1, `Brain.craftAdvance` c1, `Brain.craftNext` c1, `Brain.craftStock` c3, `Brain.crystalTargets` c2, `Brain.crystalsDue` c1, `Brain.openBook` c1, `Brain.releasedGear` c1, `Brain.stampProducts` c1, `LearnResult.Msg` r1, `LearnResult.Outcome` r1, `LearnResult.Scroll` r2, `crafterCycle.bookAt` r2 w2, `crafterCycle.bookPending` c1, `crafterCycle.chain` w1, `crafterCycle.crystal` w1, `crafterCycle.current` c2, `crafterCycle.deadline` w1, `crafterCycle.done` w1, `crafterCycle.ended` r2 w2, `crafterCycle.own` r3 w1, `crafterCycle.pending` w1, `crafterCycle.phase` w1, `crafterCycle.plan` w1, `crafterCycle.replan` w1, `crafterCycle.step` w1, `crystalStep.own` w2, `crystalStep.want` w2, `recipeLearn.opening` r1, `recipeLearn.scroll` r1, `recipeLearn.waitUntil` r1 |
| workshop | enchant | 0 | 0 | 2 | `Brain.inTown` c2 |
| workshop | gear | 0 | 0 | 1 | `Brain.wearsNext` c1 |
| workshop | kernel | 0 | 0 | 1 | `holds.held` c1 |
| workshop | market | 0 | 0 | 3 | `Brain.readBoard` c3 |
| workshop | multisell | 1 | 0 | 2 | `Brain.exchangeKeeps` c1, `Brain.plannedExchange` c1, `exchangeOffer.crystals` r1 |
| workshop | shots | 1 | 0 | 3 | `Brain.shotTable` c3, `shotItem.beginner` r1 |
| workshop | spots | 0 | 0 | 1 | `Brain.leaveSpot` c1 |
| workshop | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| workshop | store | 2 | 0 | 8 | `Brain.buyWork` c1, `Brain.called` c1, `Brain.craftLevel` c1, `Brain.manufactureWork` c1, `Brain.pickSession` c1, `Brain.productWork` c1, `storeState.active` c2, `storeState.kind` r1, `storeState.products` r1 |
| workshop | townhops | 0 | 0 | 3 | `Brain.spell` c3 |
| workshop | trade | 0 | 0 | 5 | `Brain.boardTown` c1, `Brain.claimLive` c2, `Brain.takesHandover` c2 |
| workshop | walk | 0 | 0 | 1 | `Brain.goTo` c1 |
| workshop | warehouse | 27 | 7 | 10 | `WarehouseRequest.Anchor` w1, `WarehouseRequest.Deposit` r1 w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r3 w3, `WarehouseRequest.empty` c2, `WarehouseStatus.Contents` r4, `WarehouseStatus.Known` r1, `privateQueue.put` c8, `warehouseErrand.from` r1, `warehouseErrand.noPrivate` r1, `warehouseErrand.private` r5, `warehouseErrand.queue` r9, `warehouseErrand.running` r1, `warehouseErrand.shunned` r1 |

## Cycles of calls between features

The graph of the calls above, the kernel left out: every feature calls it and it calls
every feature.

### Groups

Within a group each feature reaches every other through calls.

- 49 features: arena, buffs, chat, clan, combat, corpse, crafting, death, deathpenalty, duels, dyes, enchant, errand, farming, gear, inspect, loot, market, multisell, olympiad, orders, outcome, party, partybuffer, partypvp, partyrooms, playerhunting, project, pvp, rest, servitor, sevensigns, shop, shots, siege, spots, status, store, supplytrip, townhops, trade, training, trip, usemeter, valuables, view, walk, warehouse, workshop

### Cycles

The 150 cycles with no call between two of their features but the cycle's own. Every
other cycle runs through all the features of one of these, and more. The names behind each
call are in the crossings. Breaking a call of one can leave a
longer cycle that it cut short.

- arena > party > arena
- arena > playerhunting > arena
- arena > pvp > arena
- buffs > shop > buffs
- chat > valuables > chat
- clan > gear > clan
- clan > project > clan
- clan > shop > clan
- clan > shots > clan
- combat > olympiad > combat
- combat > party > combat
- combat > partybuffer > combat
- combat > partypvp > combat
- combat > pvp > combat
- combat > rest > combat
- combat > servitor > combat
- combat > siege > combat
- corpse > servitor > corpse
- crafting > multisell > crafting
- crafting > orders > crafting
- crafting > shop > crafting
- crafting > store > crafting
- crafting > warehouse > crafting
- crafting > workshop > crafting
- death > party > death
- death > spots > death
- deathpenalty > shop > deathpenalty
- duels > playerhunting > duels
- duels > pvp > duels
- dyes > shop > dyes
- enchant > party > enchant
- errand > party > errand
- farming > spots > farming
- gear > loot > gear
- gear > market > gear
- gear > multisell > gear
- gear > pvp > gear
- gear > shop > gear
- gear > shots > gear
- gear > spots > gear
- gear > status > gear
- gear > supplytrip > gear
- gear > trip > gear
- gear > valuables > gear
- gear > warehouse > gear
- loot > party > loot
- loot > shop > loot
- loot > supplytrip > loot
- loot > warehouse > loot
- market > multisell > market
- market > party > market
- market > project > market
- market > shop > market
- market > spots > market
- market > supplytrip > market
- market > trade > market
- market > trip > market
- market > warehouse > market
- market > workshop > market
- multisell > party > multisell
- multisell > shop > multisell
- multisell > shots > multisell
- multisell > store > multisell
- olympiad > pvp > olympiad
- orders > party > orders
- outcome > spots > outcome
- party > partybuffer > party
- party > partyrooms > party
- party > pvp > party
- party > rest > party
- party > shop > party
- party > spots > party
- party > status > party
- party > supplytrip > party
- party > trade > party
- party > training > party
- party > trip > party
- party > warehouse > party
- partybuffer > pvp > partybuffer
- partybuffer > rest > partybuffer
- partybuffer > servitor > partybuffer
- partypvp > pvp > partypvp
- playerhunting > pvp > playerhunting
- project > shop > project
- project > trade > project
- project > trip > project
- project > valuables > project
- project > warehouse > project
- pvp > sevensigns > pvp
- pvp > shop > pvp
- pvp > siege > pvp
- pvp > spots > pvp
- pvp > usemeter > pvp
- pvp > walk > pvp
- servitor > shop > servitor
- servitor > spots > servitor
- shop > shots > shop
- shop > supplytrip > shop
- shop > usemeter > shop
- shop > valuables > shop
- shots > usemeter > shots
- siege > spots > siege
- siege > walk > siege
- spots > status > spots
- spots > supplytrip > spots
- spots > townhops > spots
- spots > trip > spots
- spots > walk > spots
- spots > workshop > spots
- status > view > status
- store > trade > store
- store > valuables > store
- store > workshop > store
- supplytrip > walk > supplytrip
- townhops > workshop > townhops
- trade > workshop > trade
- valuables > warehouse > valuables
- clan > valuables > market > clan
- combat > orders > loot > combat
- combat > orders > playerhunting > combat
- combat > orders > spots > combat
- combat > shop > enchant > combat
- duels > orders > loot > duels
- dyes > gear > party > dyes
- enchant > store > shop > enchant
- gear > party > store > gear
- gear > party > workshop > gear
- inspect > store > orders > inspect
- loot > valuables > market > loot
- outcome > party > usemeter > outcome
- party > partypvp > playerhunting > party
- project > supplytrip > status > project
- project > workshop > status > project
- arena > status > partybuffer > partyrooms > arena
- combat > orders > townhops > enchant > combat
- death > orders > inspect > market > death
- death > orders > valuables > market > death
- enchant > store > orders > townhops > enchant
- loot > project > workshop > multisell > loot
- loot > spots > sevensigns > multisell > loot
- orders > playerhunting > partyrooms > store > orders
- orders > townhops > status > partybuffer > orders
- partybuffer > partyrooms > supplytrip > status > partybuffer
- combat > orders > inspect > workshop > enchant > combat
- combat > orders > project > supplytrip > deathpenalty > combat
- combat > orders > project > supplytrip > enchant > combat
- combat > orders > project > workshop > enchant > combat
- death > orders > townhops > status > market > death
- enchant > store > orders > project > supplytrip > enchant
- inspect > workshop > status > partybuffer > orders > inspect

## Brain fields more than one feature touches

The kernel is shown and not counted among the features. A field that holds a struct of
one feature also shows in the crossings, field by field.

| field | holds | features | by feature |
| --- | --- | ---: | --- |
| `anchor` | `Point` | 2 | kernel w2, spots w2, townhops r1 |
| `assist` | `assistPlan` | 5 | combat r1, duels r1, kernel r1 w1, orders w1, party w1, partybuffer r2 w3 |
| `blacklist` | `holds[int32]` | 2 | combat r5, kernel w1, pvp r1 |
| `board` | `marketView` | 3 | market r3 w2, store r3, workshop r2 |
| `buffedAt` | `map[buffKey]time.Time` | 3 | kernel w1, partybuffer r3 w1, partypvp r1, pvp r1 |
| `castAt` | `time.Time` | 5 | combat r3 w1, corpse r1 w1, kernel w2, party w2, spoil w1, store r1 |
| `castObject` | `int32` | 3 | combat r4, corpse r1, kernel w1, party r3 w1 |
| `castSkill` | `int32` | 4 | combat r5, corpse r3, kernel w1, party r2 w1, spoil r1 |
| `cfg` | `BrainConfig` | 48 | arena r5, buffs r7, chat r3, clan r17, combat r11, corpse r2, crafting r61, death r8, deathpenalty r3, duels r1, dyes r4, errand r2, farming r2, gear r49, inspect r3, kernel r14 w1, loot r14, market r86, multisell r15, newbie r2, orders r8, outcome r4, party r81, partybuffer r1, partyclaim r3, partyrooms r9, playerhunting r9, project r45, pvp r27, rest r2, servitor r6, sevensigns r2, shop r27, shots r17, siege r9, spoil r1, spots r44, status r6, store r27, supplytrip r9, townhops r3, trade r32, training r1, trip r9, usemeter r11, valuables r74, view r1, warehouse r2, workshop r30 |
| `chain` | `craftChain` | 3 | market r6 w16, supplytrip w1, warehouse w1 |
| `class` | `classVisit` | 5 | classchange w7, kernel r1, olympiad r1, party r2 w2, partyrooms r1, store r1 |
| `clock` | `Clock` | 6 | clan r1, kernel r10 w1, market r1, multisell r1, spots r2, supplytrip r1, walk r3 |
| `craft` | `crafterCycle` | 3 | crafting r10 w29, kernel r1, valuables r1, workshop r1 w3 |
| `defend` | `defendPlan` | 2 | kernel w1, orders w1, party r1 w3 |
| `demand` | `customerDemand` | 2 | market r2 w1, store w1 |
| `dyes` | `dyeVisit` | 4 | dyes r2 w6, kernel r1, party r4 w1, partyrooms r1, store r1 |
| `ench` | `enchantState` | 2 | enchant w3, kernel r1, valuables r1 |
| `engage` | `engageState` | 2 | combat w2, spots w1 |
| `engaged` | `int32` | 5 | combat r4, death r1, kernel r4 w8, party r1, pvp r1, servitor r2 |
| `enteredDie` | `bool` | 3 | death r2, kernel w1, outcome r1, pvp r1 |
| `escape` | `escapeBreaker` | 3 | death r3, kernel r1, party r1, walk r4 |
| `exchange` | `exchangeErrand` | 4 | crafting r1, gear r2, kernel r1 w1, multisell r1 w10, party r2 w1 |
| `gear` | `gearState` | 9 | enchant r1, gear r13 w14, kernel r1, loot r1, multisell r1 w1, party r1, project w2, supplytrip w2, valuables r1, warehouse w2 |
| `hand` | `handoverRun` | 5 | market w2, party r7 w1, project w1, supplytrip w1, trade r8 w15 |
| `hunted` | `int32` | 2 | party r4, playerhunting w1 |
| `lastRule` | `string` | 3 | death r1, kernel w1, party r2, status r1 |
| `lead` | `leaderWatch` | 5 | death r3 w6, kernel r1 w4, orders w1, party r2 w8, supplytrip w1, trip r1 |
| `learn` | `recipeLearn` | 2 | crafting w4, kernel r1, workshop w1 |
| `listings` | `marketBook` | 3 | gear w2, market r4 w8, shots r1 |
| `log` | `*log/slog.Logger` | 13 | arena r1, death r6, errand r1, gear r1, kernel r2 w1, loot r1, olympiad r9, party r31, partybuffer r1, servitor r2, siege r13, spots r2, training r2, walk r11 |
| `logout` | `logoutState` | 2 | inspect w1, kernel r2 w6, orders r2 w2 |
| `loot` | `lootQueue` | 2 | kernel r1, loot r8 w22, party w2 |
| `market` | `marketVisit` | 4 | inspect r1, kernel r1 w1, market r1 w12, party r2 w1, valuables r1 |
| `member` | `memberState` | 4 | clan r2 w10, gear r2, project w2, valuables r4 |
| `meter` | `useMeter` | 4 | gear r2, kernel w1, outcome r2, supplytrip r2, usemeter r2 w1 |
| `metrics` | `*github.com/fatal10110/acis_golang_bot/internal/botmetrics.Bot` | 8 | errand r1, kernel r8 w1, market r2, partybuffer r1, pvp r6, store r3, valuables r6, walk r9, warehouse r1 |
| `newbie` | `newbieVisit` | 4 | kernel r1 w1, newbie r2 w2, party r1 w1, partyrooms r1, store r1 |
| `opened` | `int32` | 2 | combat r1, kernel r3 w4, servitor r2 |
| `orderPending` | `bool` | 2 | orders r1 w5, party w1 |
| `orders` | `orders` | 9 | death r1, errand r1, kernel r2 w3, multisell r1, orders r7 w7, party r4 w8, partybuffer w1, playerhunting w1, status r1, training r1 |
| `pace` | `pacer` | 7 | chat r1, crafting r1, death r1, kernel r4 w1, loot r1, orders r2, party r5, valuables r1 |
| `partyStrand` | `partyStrand` | 6 | arena r1, party r7 w5, playerhunting r2, siege r1, status r1, training r1 |
| `persona` | `Persona` | 46 | arena r2, chat w3, clan r2 w1, classchange w2, combat r7, crafting r13 w5, death r5 w4, deathpenalty r4, dyes r2 w2, enchant r6, farming r3, gear r22 w4, inspect r2, kernel r15 w4, loot r10 w6, market r13 w8, multisell r7 w3, newbie w1, olympiad r4 w2, orders r2, outcome r2, party r35 w7, partybuffer r6, partyrooms r5 w1, playerhunting r3, project r9, pvp r17 w1, rest r7 w2, servitor r5, sevensigns r2, shop r7 w5, shots r6, siege r1, spoil r1, spots r16 w12, status r2, store r11 w8, supplytrip r13 w1, townhops r4 w4, trade r4 w3, training r2, trip r5 w3, usemeter r14 w2, valuables r31, view r2, warehouse w1, workshop r9 w5 |
| `prep` | `townPrep` | 5 | orders w1, party r1, spots r1, supplytrip w2, usemeter r1 |
| `proj` | `projectSession` | 5 | market w2, project r2 w16, spots r1, supplytrip w1, warehouse w1 |
| `pvp` | `pvpWorld` | 9 | arena r1 w12, duels r1, kernel r1 w3, loot r1, party r4, partypvp r6 w1, partyrooms r1, playerhunting r5 w8, pvp r56 w31, siege r6 w13 |
| `raise` | `raiseState` | 2 | death r1 w2, party r7 w7 |
| `reactAt` | `time.Time` | 3 | kernel r5 w5, loot r1 w1, party r2 w1, pvp r2 w1 |
| `rng` | `*math/rand/v2.Rand` | 6 | arena r1, chat r1, combat r3, kernel r8 w1, party r2, store r4, townhops r2 |
| `rooms` | `roomVolunteer` | 2 | kernel w1, partyclaim r1, partyrooms r2 w7 |
| `rota` | `townRota` | 3 | party r1, spots r1, townhops r6 w3 |
| `round` | `sessionRound` | 3 | party r1, partyrooms r1, valuables r16 w17 |
| `shadow` | `shadowErrand` | 2 | kernel r1 w1, multisell r2 w11, party r2 w1 |
| `shop` | `shopVisit` | 11 | gear r1, inspect r1, kernel r2 w1, loot r1, market r6, party r3 w1, partyrooms r1, project r1, shop r5 w9, store r1, supplytrip r2 w1, training r1 |
| `shotOff` | `map[int32]bool` | 2 | kernel w3, olympiad w1, shots r1 |
| `side` | `sideCast` | 2 | combat r2 w4, partypvp w1 |
| `sided` | `int32` | 2 | combat r3 w2, partypvp w1 |
| `spoils` | `map[int32]spoilMark` | 2 | corpse r1, kernel w1, spoil r6 w7 |
| `spot` | `spotVisit` | 21 | arena w1, buffs w1, death r7 w1, farming r1 w2, gear r3, kernel w2, loot r1, market r5 w5, orders r2 w5, outcome w2, party r7 w5, playerhunting r1, project r1, pvp r2 w1, rest r2, servitor r2, spots r15 w25, status r6, supplytrip r3, training r1, trip w2, walk w1 |
| `stashDue` | `bool` | 2 | loot r1 w1, supplytrip w1 |
| `stay` | `spotStay` | 2 | outcome r1 w7, spots r1 |
| `store` | `storeState` | 12 | crafting w1, enchant r1, inspect w2, kernel r2 w1, loot r1, party r3, partyrooms r1, store r19 w34, supplytrip r1, trade r4, valuables r2, walk r1, workshop r1 w1 |
| `supplyTrip` | `supplyTrip` | 6 | arena r1, gear w2, kernel r2, party r4, partyrooms r1, supplytrip r1 w7, trip r1 w2 |
| `towns` | `[]Point` | 3 | gear r5, status r2 w1, trip r1 |
| `train` | `trainerVisit` | 6 | classchange w2, kernel r1 w1, party r2 w3, partyrooms r1, shop r1 w2, store r1, training w8 |
| `trip` | `travelTrip` | 10 | arena r1 w2, gear r1 w1, kernel r3 w1, market w1, party r12 w7, partyrooms r1, spots r4 w6, store r1, supplytrip w3, townhops w2, trip w5 |
| `usedAt` | `map[int32]time.Time` | 4 | buffs r1, deathpenalty r1, kernel w2, pvp r2, view r1 |
| `valuablesSold` | `int64` | 2 | store w1, valuables r1 w1 |
| `walk` | `walker` | 8 | combat w1, errand r2, kernel r1 w3, multisell r2, sevensigns r1, spots r7 w5, status r1, training r2, walk r2 w27 |
| `wh` | `warehouseErrand` | 14 | clan r7, crafting r12 w1, gear r6 w2, inspect r1, kernel r1 w1, loot r1 w2, market w4, party r2 w1, project r4 w3, spots r2, status r1, store r2, valuables r15 w5, warehouse r10 w10, workshop r6 w2 |
| `whispers` | `whisperQueue` | 2 | chat r1 w1, kernel r2, valuables r6 w2 |
| `world` | `*World` | 52 | arena r18, buffs r4, clan r13, classchange r8, combat r70, corpse r16, crafting r92, death r26, deathpenalty r7, duels r5, dyes r5, enchant r8, errand r12, farming r7, gear r56, inspect r3, kernel r45 w1, loot r50, market r51, multisell r19, newbie r4, olympiad r11, orders r11, outcome r11, party r169, partybuffer r40, partyclaim r5, partypvp r19, partyrooms r19, playerhunting r24, project r11, pvp r137, rest r9, servitor r25, sevensigns r10, shop r14, shots r5, siege r10, spoil r5, spots r32, status r1, store r51, supplytrip r14, townhops r2, trade r37, training r18, trip r14, usemeter r7, valuables r25, view r1, walk r16, warehouse r9, workshop r33 |
| `ws` | `workshopCycle` | 8 | crafting w5, kernel w1, market w3, party r2, project r1, spots w2, store r2 w1, trade r4, workshop r12 w16 |

## Surface

The 643 unexported names of kept code that brain code uses: what a brain in a package of its
own needs exported (#1151).

| kept type | names |
| --- | ---: |
| (package level, core files) | 108 |
| `Action` | 11 |
| `AdBoard` | 3 |
| `Authority` | 2 |
| `BrainConfig` | 9 |
| `Buff` | 2 |
| `ChallengeHolds` | 3 |
| `Channel` | 5 |
| `ChannelParty` | 2 |
| `ClassKind` | 1 |
| `Command` | 1 |
| `CorpseKit` | 2 |
| `CraftBoard` | 1 |
| `GearClass` | 3 |
| `GroundClaims` | 15 |
| `LeadPolicy` | 1 |
| `Ledger` | 1 |
| `MeleePolicy` | 1 |
| `Nav` | 2 |
| `Object` | 1 |
| `OlympiadPolicy` | 2 |
| `OutcomeQueue` | 1 |
| `PartyClaims` | 24 |
| `Persona` | 3 |
| `ProjectInspection` | 1 |
| `RaiseClaims` | 2 |
| `RoomPolicy` | 1 |
| `SelfState` | 9 |
| `SevenSignsPolicy` | 2 |
| `SpotPolicy` | 4 |
| `SpotRegistry` | 14 |
| `StatWeights` | 1 |
| `Step` | 3 |
| `StoreRegistry` | 26 |
| `Thresholds` | 1 |
| `Trade` | 6 |
| `TradePolicy` | 1 |
| `TravelMap` | 95 |
| `ValuablePolicy` | 2 |
| `WorkshopInspection` | 1 |
| `World` | 14 |
| `actionKind` | 73 |
| `botLink` | 10 |
| `buffPotion` | 3 |
| `clanBoard` | 1 |
| `connLost` | 2 |
| `decodeError` | 6 |
| `decodeSkipped` | 4 |
| `demandPiece` | 6 |
| `destination` | 5 |
| `gate` | 2 |
| `gatekeeper` | 5 |
| `gradePiece` | 4 |
| `handoverState` | 4 |
| `inspectState` | 6 |
| `ledgerIndex` | 2 |
| `line` | 2 |
| `mail` | 6 |
| `marketBuyRow` | 5 |
| `marketCraftRow` | 4 |
| `marketDemand` | 2 |
| `marketHandover` | 12 |
| `marketListing` | 11 |
| `marketSellRow` | 5 |
| `marketView` | 10 |
| `marketWant` | 1 |
| `motion` | 3 |
| `multisellList` | 4 |
| `multisellPage` | 2 |
| `multisellPages` | 5 |
| `multisellReach` | 4 |
| `multisellSource` | 3 |
| `pacer` | 4 |
| `partyClaim` | 1 |
| `rosterEntry` | 8 |
| `stackEffect` | 3 |
| `statusBoard` | 3 |
| `stockCount` | 3 |
| `swingKind` | 3 |
| `tell` | 5 |
| `valueScore` | 4 |
| `verdict` | 3 |
| `wantPiece` | 4 |
| `wantTotal` | 3 |

| kept type | name | kind | uses | features |
| --- | --- | --- | --- | --- |
| (package level, core files) | `actionServitorAttack` | const | r1 | servitor |
| (package level, core files) | `actionServitorStop` | const | r1 | servitor |
| (package level, core files) | `actionSitStand` | const | r1 | kernel |
| (package level, core files) | `actionWalkRun` | const | r1 | party |
| (package level, core files) | `answerClanAction` | func | r1 | kernel |
| (package level, core files) | `answerPartyAction` | func | r2 | kernel |
| (package level, core files) | `attackerWindow` | const | r11 | duels kernel party partybuffer partypvp servitor |
| (package level, core files) | `branchWeapons` | var | r1 | kernel |
| (package level, core files) | `bypassAction` | func | r1 | errand |
| (package level, core files) | `chatAll` | const | r1 | kernel |
| (package level, core files) | `chatDirs` | var | r1 | shop |
| (package level, core files) | `chatTell` | const | r1 | orders |
| (package level, core files) | `chooseLine` | func | r1 | kernel |
| (package level, core files) | `classMaster` | const | r1 | classchange |
| (package level, core files) | `composePersona` | func | r2 | kernel |
| (package level, core files) | `craftGap` | const | r5 | crafting market |
| (package level, core files) | `darkFighterKit` | var | r1 | kernel |
| (package level, core files) | `darkMysticKit` | var | r1 | kernel |
| (package level, core files) | `defaultParts` | var | r1 | kernel |
| (package level, core files) | `dist2D` | func | r14 | gear party siege spots status trip view |
| (package level, core files) | `dwarvenFighterKit` | var | r1 | kernel |
| (package level, core files) | `elvenFighterKit` | var | r1 | kernel |
| (package level, core files) | `elvenMysticKit` | var | r1 | kernel |
| (package level, core files) | `enchantLevels` | const | r1 | servitor |
| (package level, core files) | `errConnLost` | var | r1 | kernel |
| (package level, core files) | `errServerClose` | var | r1 | kernel |
| (package level, core files) | `flagged` | func | r5 | combat market pvp |
| (package level, core files) | `frameRate` | const | r6 | inspect kernel pvp |
| (package level, core files) | `handoverPostTTL` | const | r1 | project |
| (package level, core files) | `hpRecover` | const | r1 | spots |
| (package level, core files) | `humanFighterKit` | var | r1 | kernel |
| (package level, core files) | `humanMysticKit` | var | r1 | kernel |
| (package level, core files) | `huntingPart` | var | r1 | kernel |
| (package level, core files) | `indexBuffPotions` | func | r1 | trip |
| (package level, core files) | `indexMaxCharges` | func | r1 | trip |
| (package level, core files) | `indexMultisells` | func | r1 | trip |
| (package level, core files) | `indexPotions` | func | r1 | trip |
| (package level, core files) | `indexShots` | func | r1 | trip |
| (package level, core files) | `indexSkillStacks` | func | r1 | trip |
| (package level, core files) | `indexSupply` | func | r1 | trip |
| (package level, core files) | `indexWeights` | func | r1 | trip |
| (package level, core files) | `keepaliveAfter` | const | r2 | kernel |
| (package level, core files) | `leavePartyAction` | func | r1 | orders |
| (package level, core files) | `lineWeapons` | var | r1 | kernel |
| (package level, core files) | `logoutRefusalGrace` | const | r1 | kernel |
| (package level, core files) | `maxPartyMembers` | const | r3 | orders party |
| (package level, core files) | `msgChallengedNotInParty` | const | r1 | pvp |
| (package level, core files) | `msgClanS1DecidedToStopWar` | const | r1 | pvp |
| (package level, core files) | `msgCreationOfS2ForS1AtS3AdenaFail` | const | r1 | store |
| (package level, core files) | `msgDuelEndedInTie` | const | r1 | pvp |
| (package level, core files) | `msgEnteredCombatZone` | const | r2 | pvp |
| (package level, core files) | `msgLeftCombatZone` | const | r1 | pvp |
| (package level, core files) | `msgNoOpponentForDuel` | const | r1 | pvp |
| (package level, core files) | `msgOpposingPartyDeclined` | const | r1 | pvp |
| (package level, core files) | `msgOpposingPartyUnableToDuel` | const | r1 | pvp |
| (package level, core files) | `msgOtherPartyIsFrozen` | const | r1 | pvp |
| (package level, core files) | `msgS1AcceptedYourDuel` | const | r1 | pvp |
| (package level, core files) | `msgS1AcceptedYourPartyDuel` | const | r1 | pvp |
| (package level, core files) | `msgS1CannotDuelPrivateStore` | const | r1 | pvp |
| (package level, core files) | `msgS1CannotReceiveDuelTooFar` | const | r1 | pvp |
| (package level, core files) | `msgS1CreatedS2ForS3Adena` | const | r1 | market |
| (package level, core files) | `msgS1CreatedS2S3SForS4Adena` | const | r1 | market |
| (package level, core files) | `msgS1DeclinedYourDuel` | const | r1 | pvp |
| (package level, core files) | `msgS1FailedToCreateS2ForS3Adena` | const | r1 | market |
| (package level, core files) | `msgS1IsBusyTryLater` | const | r3 | party pvp valuables |
| (package level, core files) | `msgS1PartyWithdrewS2Won` | const | r1 | pvp |
| (package level, core files) | `msgS1PartyWonTheDuel` | const | r2 | pvp |
| (package level, core files) | `msgS1WithdrewS2Won` | const | r1 | pvp |
| (package level, core files) | `msgS1WonTheDuel` | const | r1 | pvp |
| (package level, core files) | `msgS2CreatedForS1ForS3Adena` | const | r1 | store |
| (package level, core files) | `msgS2S3SCreatedForS1ForS4Adena` | const | r1 | store |
| (package level, core files) | `msgTransportedToDuelSite` | const | r1 | pvp |
| (package level, core files) | `msgUnableToRequestDuel` | const | r1 | pvp |
| (package level, core files) | `msgWarAgainstS1Stopped` | const | r1 | pvp |
| (package level, core files) | `msgYouAcceptedS1Duel` | const | r1 | pvp |
| (package level, core files) | `msgYouAcceptedS1PartyDuel` | const | r1 | pvp |
| (package level, core files) | `msgYouDidS1Dmg` | const | r1 | pvp |
| (package level, core files) | `newPacer` | func | r1 | kernel |
| (package level, core files) | `normalScrolls` | var | r1 | gear |
| (package level, core files) | `orcFighterKit` | var | r1 | kernel |
| (package level, core files) | `orcMysticKit` | var | r1 | kernel |
| (package level, core files) | `partyInviteTimeout` | const | r2 | party partyclaim |
| (package level, core files) | `professionKits` | var | r2 | kernel pvp |
| (package level, core files) | `rechargeClasses` | var | r1 | partybuffer |
| (package level, core files) | `restartVillage` | const | r1 | kernel |
| (package level, core files) | `saleRosterTTL` | const | r2 | market project |
| (package level, core files) | `skillBattleRoar` | const | r1 | combat |
| (package level, core files) | `skillChantLife` | const | r1 | status |
| (package level, core files) | `skillCubicMastery` | const | r1 | partybuffer |
| (package level, core files) | `skillDivineHeal` | const | r1 | combat |
| (package level, core files) | `skillDrainHealth` | const | r1 | combat |
| (package level, core files) | `skillElementalHeal` | const | r1 | combat |
| (package level, core files) | `skillGroupHeal` | const | r1 | status |
| (package level, core files) | `skillLifeLeech` | const | r1 | combat |
| (package level, core files) | `skillMentalShield` | const | r1 | partypvp |
| (package level, core files) | `skillResurrection` | const | r1 | party |
| (package level, core files) | `skillRevival` | const | r1 | combat |
| (package level, core files) | `skillSelfHeal` | const | r1 | combat |
| (package level, core files) | `skillSpoil` | const | r2 | kernel spoil |
| (package level, core files) | `skillStealEssence` | const | r1 | combat |
| (package level, core files) | `skillSweeper` | const | r3 | kernel spoil |
| (package level, core files) | `skillTable` | var | r1 | kernel |
| (package level, core files) | `skillUltimateDefense` | const | r1 | pvp |
| (package level, core files) | `skillVampiricClaw` | const | r1 | combat |
| (package level, core files) | `skillVampiricTouch` | const | r1 | combat |
| (package level, core files) | `stopAt` | func | r1 | combat |
| (package level, core files) | `storeTownRadius` | const | r9 | gear party supplytrip |
| (package level, core files) | `swingKindOf` | func | r1 | shots |
| `Action` | `gate` | method | c9 | death kernel orders party |
| `Action` | `interrupts` | field | r1 w1 | kernel pvp |
| `Action` | `item` | field | r10 w8 | crafting dyes enchant kernel multisell party supplytrip view |
| `Action` | `kind` | field | r69 w76 | arena chat classchange combat corpse crafting death dyes enchant errand gear inspect kernel loot market multisell newbie olympiad orders party partybuffer partyrooms playerhunting pvp servitor sevensigns shop siege spoil store supplytrip trade training trip valuables view walk warehouse |
| `Action` | `learn` | field | r1 w1 | crafting |
| `Action` | `object` | field | r56 w30 | classchange combat corpse crafting dyes errand gear kernel loot market multisell newbie olympiad party partybuffer playerhunting pvp servitor sevensigns shop spoil trade training trip valuables warehouse |
| `Action` | `opens` | field | r1 w1 | combat kernel |
| `Action` | `payload` | field | r6 w76 | arena chat classchange combat corpse crafting death dyes enchant inspect kernel loot market multisell olympiad orders party partybuffer partyrooms playerhunting pvp servitor sevensigns shop siege spoil store trade training valuables view warehouse |
| `Action` | `skill` | field | r16 w5 | combat corpse kernel party partybuffer pvp servitor spoil |
| `Action` | `walk` | field | r8 w5 | combat kernel walk |
| `Action` | `yes` | field | r3 w3 | kernel partyrooms playerhunting |
| `AdBoard` | `last` | field | w1 | valuables |
| `AdBoard` | `perHour` | field | w1 | valuables |
| `AdBoard` | `regionGap` | field | w1 | valuables |
| `Authority` | `ask` | method | c1 | orders |
| `Authority` | `knowsName` | method | c1 | partyrooms |
| `BrainConfig` | `account` | field | r1 | kernel |
| `BrainConfig` | `burstSkips` | field | r1 | kernel |
| `BrainConfig` | `chat` | field | r8 w1 | chat crafting kernel party |
| `BrainConfig` | `link` | field | r51 | combat crafting death kernel market orders party partybuffer pvp status supplytrip workshop |
| `BrainConfig` | `log` | field | r29 w1 | kernel market party project spots trade workshop |
| `BrainConfig` | `markers` | field | r15 w1 | chat crafting duels kernel party partyrooms playerhunting pvp valuables |
| `BrainConfig` | `preset` | field | r2 | kernel spots |
| `BrainConfig` | `projects` | field | r34 w1 | clan inspect kernel market project status trade |
| `BrainConfig` | `valuables` | field | r46 w1 | inspect kernel status store valuables warehouse |
| `Buff` | `fits` | method | c2 | partybuffer |
| `Buff` | `fromTable` | method | c2 | kernel partybuffer |
| `ChallengeHolds` | `claim` | method | c1 | playerhunting |
| `ChallengeHolds` | `hold` | method | c1 | pvp |
| `ChallengeHolds` | `sent` | method | c1 | playerhunting |
| `Channel` | `asked` | field | w1 | party |
| `Channel` | `askedAt` | field | r2 w2 | party |
| `Channel` | `listAsked` | field | r2 w1 | party |
| `Channel` | `listed` | field | r2 | party |
| `Channel` | `listedAt` | field | r1 | party |
| `ChannelParty` | `askedAt` | field | w1 | party |
| `ChannelParty` | `due` | method | c1 | party |
| `ClassKind` | `fits` | method | c2 | shop usemeter |
| `Command` | `loot` | method | c1 | party |
| `CorpseKit` | `any` | method | c1 | corpse |
| `CorpseKit` | `has` | method | c2 | corpse |
| `CraftBoard` | `clans` | field | w1 | crafting |
| `GearClass` | `swaps` | method | c1 | gear |
| `GearClass` | `weaponRank` | method | c6 | gear multisell |
| `GearClass` | `weights` | method | c3 | gear |
| `GroundClaims` | `claim` | method | c1 | loot |
| `GroundClaims` | `drop` | method | c1 | loot |
| `GroundClaims` | `endGive` | method | c1 | party |
| `GroundClaims` | `give` | method | c3 | party |
| `GroundClaims` | `giving` | method | c1 | party |
| `GroundClaims` | `givingItems` | method | c1 | party |
| `GroundClaims` | `heldByOther` | method | c1 | loot |
| `GroundClaims` | `keep` | method | c1 | party |
| `GroundClaims` | `keepOrder` | method | c1 | party |
| `GroundClaims` | `keeper` | method | c1 | party |
| `GroundClaims` | `leave` | method | c1 | party |
| `GroundClaims` | `left` | method | c2 | party |
| `GroundClaims` | `orderItems` | method | c2 | party |
| `GroundClaims` | `release` | method | c1 | loot |
| `GroundClaims` | `unkeep` | method | c1 | party |
| `LeadPolicy` | `withDefaults` | method | c14 | party partybuffer supplytrip trip |
| `Ledger` | `huntWorth` | method | c3 | market spots |
| `MeleePolicy` | `allows` | method | c2 | combat rest |
| `Nav` | `closed` | method | c3 | spots walk |
| `Nav` | `doorChanges` | method | c2 | walk |
| `Object` | `move` | field | r4 | party pvp |
| `OlympiadPolicy` | `day` | method | c1 | olympiad |
| `OlympiadPolicy` | `open` | method | c1 | olympiad |
| `OutcomeQueue` | `ch` | field | w1 | outcome |
| `PartyClaims` | `byBot` | field | w1 | partyclaim |
| `PartyClaims` | `byLeader` | field | w1 | partyclaim |
| `PartyClaims` | `callFare` | method | c1 | party |
| `PartyClaims` | `carried` | field | w1 | partyclaim |
| `PartyClaims` | `carries` | method | c1 | party |
| `PartyClaims` | `carry` | method | c1 | party |
| `PartyClaims` | `claim` | method | c1 | partyrooms |
| `PartyClaims` | `claimPending` | method | c1 | party |
| `PartyClaims` | `claimRoom` | method | c1 | partyrooms |
| `PartyClaims` | `dropFares` | method | c2 | party |
| `PartyClaims` | `fare` | method | c2 | party |
| `PartyClaims` | `fareState` | method | c1 | party |
| `PartyClaims` | `fares` | field | w1 | partyclaim |
| `PartyClaims` | `held` | method | c4 | partyclaim partyrooms |
| `PartyClaims` | `listTurn` | method | c2 | partyrooms |
| `PartyClaims` | `openFares` | method | c1 | party |
| `PartyClaims` | `purse` | method | c1 | party |
| `PartyClaims` | `release` | method | c4 | partyclaim partyrooms |
| `PartyClaims` | `releaseRoom` | method | c3 | partyclaim partyrooms |
| `PartyClaims` | `roomJoins` | field | w1 | partyclaim |
| `PartyClaims` | `setPurse` | method | c1 | party |
| `PartyClaims` | `settle` | method | c1 | partyclaim |
| `PartyClaims` | `settleFare` | method | c2 | party |
| `PartyClaims` | `takeFare` | method | c1 | party |
| `Persona` | `has` | method | c25 | clan crafting deathpenalty kernel loot multisell orders party partyrooms project pvp spoil status store supplytrip townhops trip workshop |
| `Persona` | `openRestLevels` | method | c2 | rest |
| `Persona` | `override` | method | c1 | kernel |
| `ProjectInspection` | `clone` | method | c1 | inspect |
| `RaiseClaims` | `claim` | method | c3 | party |
| `RaiseClaims` | `release` | method | c1 | party |
| `RoomPolicy` | `withDefaults` | method | c3 | partyrooms |
| `SelfState` | `aheadLead` | method | c2 | walk |
| `SelfState` | `answerLag` | field | w1 | walk |
| `SelfState` | `arrival` | method | c4 | walk |
| `SelfState` | `castEnd` | field | r13 | arena party pvp supplytrip walk |
| `SelfState` | `coolEnd` | field | w1 | pvp |
| `SelfState` | `deathPenaltyKnown` | field | r2 | death spots |
| `SelfState` | `lag` | method | c1 | walk |
| `SelfState` | `move` | field | r5 | pvp trip usemeter walk |
| `SelfState` | `moved` | method | c1 | walk |
| `SevenSignsPolicy` | `member` | method | c1 | sevensigns |
| `SevenSignsPolicy` | `seal` | method | c1 | sevensigns |
| `SpotPolicy` | `aggroAbove` | method | c1 | spots |
| `SpotPolicy` | `fits` | method | c3 | spots trip |
| `SpotPolicy` | `fitsBand` | method | c4 | party spots |
| `SpotPolicy` | `wideBand` | method | c2 | party |
| `SpotRegistry` | `claim` | method | c1 | orders |
| `SpotRegistry` | `claimN` | method | c7 | market spots |
| `SpotRegistry` | `claimOverN` | method | c5 | market spots |
| `SpotRegistry` | `claimTiers` | method | c3 | spots |
| `SpotRegistry` | `farmBesideN` | method | c1 | spots |
| `SpotRegistry` | `hasRoomFor` | method | c3 | spots trip |
| `SpotRegistry` | `index` | method | c1 | orders |
| `SpotRegistry` | `leaveBesideN` | method | c1 | spots |
| `SpotRegistry` | `overCap` | method | c1 | market |
| `SpotRegistry` | `points` | field | r2 | spots |
| `SpotRegistry` | `releaseN` | method | c1 | spots |
| `SpotRegistry` | `reweigh` | method | c1 | party |
| `SpotRegistry` | `spots` | field | r23 w35 | combat death farming gear market outcome party rest spots status trip |
| `SpotRegistry` | `withinLimit` | method | c3 | market trip |
| `StatWeights` | `score` | method | c3 | gear |
| `Step` | `fromTable` | method | c3 | kernel |
| `Step` | `passes` | method | c7 | combat partypvp pvp |
| `Step` | `rank` | method | c9 | combat partypvp pvp |
| `StoreRegistry` | `claim` | method | c1 | store |
| `StoreRegistry` | `claimHandover` | method | c2 | market trade |
| `StoreRegistry` | `claimWant` | method | c4 | market |
| `StoreRegistry` | `doneHandover` | method | c5 | trade |
| `StoreRegistry` | `hasRoom` | method | c1 | store |
| `StoreRegistry` | `index` | field | r2 | gear market |
| `StoreRegistry` | `leave` | method | c1 | store |
| `StoreRegistry` | `postCraftHandover` | method | c1 | party |
| `StoreRegistry` | `postHandover` | method | c1 | trade |
| `StoreRegistry` | `postHandoverFor` | method | c1 | project |
| `StoreRegistry` | `postItemSale` | method | c1 | market |
| `StoreRegistry` | `publish` | method | c1 | store |
| `StoreRegistry` | `readyHandover` | method | c2 | market trade |
| `StoreRegistry` | `release` | method | c1 | store |
| `StoreRegistry` | `releaseHunt` | method | c1 | market |
| `StoreRegistry` | `releaseWant` | method | c1 | market |
| `StoreRegistry` | `setDemand` | method | c1 | market |
| `StoreRegistry` | `setNextGrade` | method | c1 | market |
| `StoreRegistry` | `setProjects` | method | c1 | market |
| `StoreRegistry` | `setRoster` | method | c2 | workshop |
| `StoreRegistry` | `setSources` | method | c1 | market |
| `StoreRegistry` | `setStock` | method | c2 | workshop |
| `StoreRegistry` | `setWants` | method | c1 | market |
| `StoreRegistry` | `snapshot` | method | c1 | market |
| `StoreRegistry` | `town` | method | c13 | market project store trade valuables workshop |
| `StoreRegistry` | `townPoint` | method | c2 | market project |
| `Thresholds` | `override` | method | c1 | kernel |
| `Trade` | `added` | field | r6 w1 | party trade |
| `Trade` | `cancelAt` | field | r2 w1 | trade |
| `Trade` | `confirmed` | field | r9 w1 | party trade |
| `Trade` | `offer` | field | r7 w2 | trade |
| `Trade` | `sale` | field | r1 w1 | trade valuables |
| `Trade` | `valuable` | field | r4 w1 | trade valuables |
| `TradePolicy` | `exempt` | method | c2 | trade |
| `TravelMap` | `aggro` | field | w1 | trip |
| `TravelMap` | `aggroOf` | method | c2 | death pvp |
| `TravelMap` | `arrows` | field | r7 w1 | combat shop trip |
| `TravelMap` | `arrowsOf` | method | c2 | pvp |
| `TravelMap` | `bosses` | field | r1 w2 | trip |
| `TravelMap` | `buffPotions` | field | r1 w1 | buffs trip |
| `TravelMap` | `castRanges` | field | r1 w1 | combat trip |
| `TravelMap` | `cheapest` | field | r29 w1 | crafting deathpenalty dyes gear market multisell project shop spots store supplytrip trade trip valuables |
| `TravelMap` | `classes` | field | r7 w1 | gear party pvp trip |
| `TravelMap` | `corpseTime` | method | c2 | corpse spoil |
| `TravelMap` | `corpseTimes` | field | w1 | trip |
| `TravelMap` | `craftItems` | field | r6 w1 | crafting spots trip workshop |
| `TravelMap` | `crystallizeWant` | method | c2 | crafting workshop |
| `TravelMap` | `crystals` | field | r10 w1 | clan crafting gear shop trip |
| `TravelMap` | `drops` | field | r3 w1 | market spots trip |
| `TravelMap` | `dualGear` | field | r4 w1 | crafting market multisell trip |
| `TravelMap` | `dungeonGates` | field | r1 w1 | trip |
| `TravelMap` | `dyes` | field | r2 | dyes valuables |
| `TravelMap` | `effectRates` | method | c2 | gear |
| `TravelMap` | `gate` | method | c5 | trip |
| `TravelMap` | `gatekeepers` | field | r7 w4 | gear party supplytrip townhops trip |
| `TravelMap` | `gear` | field | r37 w1 | crafting gear market multisell shop trip workshop |
| `TravelMap` | `grades` | field | r1 w1 | project trip |
| `TravelMap` | `guards` | field | r2 w1 | pvp trip |
| `TravelMap` | `healSps` | field | r1 w1 | gear trip |
| `TravelMap` | `heals` | field | r1 w1 | spots trip |
| `TravelMap` | `hennas` | field | r4 | dyes gear |
| `TravelMap` | `herbs` | field | r1 w1 | loot trip |
| `TravelMap` | `hopDests` | method | c1 | townhops |
| `TravelMap` | `isSet` | method | c2 | gear |
| `TravelMap` | `itemLabel` | method | c6 | valuables |
| `TravelMap` | `itemName` | method | c2 | valuables |
| `TravelMap` | `itemNames` | field | r3 w2 | crafting trip |
| `TravelMap` | `keepers` | field | r13 w1 | gear loot market project trip valuables warehouse workshop |
| `TravelMap` | `killValues` | field | r2 w1 | spots trip |
| `TravelMap` | `levelOf` | method | c2 | combat death |
| `TravelMap` | `luxuryGear` | field | r2 w1 | market multisell trip |
| `TravelMap` | `maxCharges` | field | w1 | trip |
| `TravelMap` | `maxChargesOf` | method | c2 | combat kernel |
| `TravelMap` | `monsterOf` | method | c1 | combat |
| `TravelMap` | `monsters` | field | w1 | trip |
| `TravelMap` | `multisellSources` | method | c3 | crafting multisell |
| `TravelMap` | `multisells` | field | r2 w1 | trip |
| `TravelMap` | `noSell` | field | r2 w1 | shop trip |
| `TravelMap` | `npcLevels` | field | w1 | trip |
| `TravelMap` | `npcSells` | method | c3 | gear usemeter |
| `TravelMap` | `offensive` | method | c1 | pvp |
| `TravelMap` | `potions` | field | w1 | trip |
| `TravelMap` | `prices` | field | r38 w1 | crafting gear market multisell project spots store trade trip workshop |
| `TravelMap` | `products` | field | r1 w1 | crafting trip |
| `TravelMap` | `raidBoss` | method | c1 | loot |
| `TravelMap` | `reagentOf` | method | c1 | shop |
| `TravelMap` | `reagents` | field | w1 | trip |
| `TravelMap` | `recipes` | field | r68 w1 | clan crafting market party project shots store trade trip workshop |
| `TravelMap` | `refFighter` | method | c2 | pvp |
| `TravelMap` | `refMob` | method | c1 | gear |
| `TravelMap` | `refMobs` | field | w1 | trip |
| `TravelMap` | `refStep` | method | c1 | pvp |
| `TravelMap` | `restartRegion` | method | c3 | valuables |
| `TravelMap` | `restarts` | field | r1 w1 | trip |
| `TravelMap` | `scrollSources` | field | r1 w1 | inspect trip |
| `TravelMap` | `servitors` | field | r2 w1 | servitor trip |
| `TravelMap` | `setFuncs` | method | c2 | gear |
| `TravelMap` | `setHennas` | method | c1 | trip |
| `TravelMap` | `setPieces` | field | r4 w1 | gear trip |
| `TravelMap` | `setSkills` | field | r2 w1 | gear trip |
| `TravelMap` | `sets` | field | r6 w1 | gear trip |
| `TravelMap` | `shadowWeapons` | field | r4 w1 | multisell trip |
| `TravelMap` | `shadows` | field | r2 w1 | multisell trip valuables |
| `TravelMap` | `shopGear` | field | r3 w2 | market trip |
| `TravelMap` | `shops` | field | r6 w1 | gear shop trip usemeter |
| `TravelMap` | `shots` | field | r3 w1 | crafting shots trip |
| `TravelMap` | `skillStackOf` | method | c2 | combat |
| `TravelMap` | `skillStacks` | field | w1 | trip |
| `TravelMap` | `skills` | field | r15 w1 | corpse gear party pvp servitor spots trip |
| `TravelMap` | `spawnedSold` | field | r22 w1 | buffs crafting market multisell party project shop store trip usemeter workshop |
| `TravelMap` | `spawns` | field | r19 w2 | errand gear multisell newbie shop training trip usemeter valuables warehouse workshop |
| `TravelMap` | `spoilValues` | field | r1 w1 | spots trip |
| `TravelMap` | `stackOf` | method | c1 | buffs |
| `TravelMap` | `stackable` | field | r4 w1 | shop store trip valuables |
| `TravelMap` | `stacks` | field | w1 | trip |
| `TravelMap` | `supply` | field | w1 | trip |
| `TravelMap` | `trainers` | field | r1 w1 | kernel trip |
| `TravelMap` | `tripTaken` | method | c1 | party |
| `TravelMap` | `undead` | field | w1 | trip |
| `TravelMap` | `undeadOf` | method | c1 | kernel |
| `TravelMap` | `undeadSpot` | method | c2 | combat spots |
| `TravelMap` | `unwielded` | field | w1 | trip |
| `TravelMap` | `unworn` | field | w1 | trip |
| `TravelMap` | `valueScore` | method | c5 | valuables |
| `TravelMap` | `weapons` | field | r6 w1 | market shots trip |
| `TravelMap` | `weights` | field | r27 w1 | buffs clan crafting gear loot project pvp sevensigns shots supplytrip trade trip usemeter |
| `TravelMap` | `whisperNames` | method | c3 | valuables |
| `TravelMap` | `worthCrystallizing` | method | c4 | crafting workshop |
| `TravelMap` | `zones` | field | r15 w3 | arena party playerhunting pvp siege trade trip view |
| `ValuablePolicy` | `lowered` | method | c1 | valuables |
| `ValuablePolicy` | `valuable` | method | c1 | valuables |
| `WorkshopInspection` | `clone` | method | c1 | inspect |
| `World` | `attacking` | method | c17 | combat death kernel playerhunting pvp servitor store supplytrip |
| `World` | `gen` | field | r3 | gear |
| `World` | `gradePenalty` | method | c3 | inspect loot status |
| `World` | `heldSwing` | field | w1 | kernel |
| `World` | `hitBy` | method | c1 | pvp |
| `World` | `holdSkill` | method | c3 | combat kernel party |
| `World` | `lastHit` | field | r1 | death |
| `World` | `membersAlive` | method | c2 | death |
| `World` | `monster` | method | c9 | combat farming loot party servitor |
| `World` | `motionOf` | method | c1 | combat |
| `World` | `object` | method | c88 | arena combat corpse death duels errand kernel loot market multisell party partybuffer partypvp playerhunting pvp sevensigns siege spoil spots training |
| `World` | `skillReady` | field | r2 w1 | corpse party |
| `World` | `speedOf` | method | c1 | corpse |
| `World` | `swingLength` | method | c5 | arena pvp |
| `actionKind` | `actAnnounce` | const | r2 | crafting kernel |
| `actionKind` | `actAnswer` | const | r2 | crafting kernel |
| `actionKind` | `actAnswerClan` | const | r1 | kernel |
| `actionKind` | `actAnswerParty` | const | r1 | kernel |
| `actionKind` | `actAnswerTrade` | const | r2 | trade |
| `actionKind` | `actAppear` | const | r2 | kernel |
| `actionKind` | `actAttack` | const | r6 | combat kernel pvp walk |
| `actionKind` | `actAutoShot` | const | r2 | kernel view |
| `actionKind` | `actAutoShotOff` | const | r2 | kernel view |
| `actionKind` | `actBuyItem` | const | r2 | shop |
| `actionKind` | `actBypass` | const | r16 | classchange dyes errand multisell newbie olympiad sevensigns shop training trip warehouse |
| `actionKind` | `actCast` | const | r8 | combat corpse kernel party partybuffer pvp spoil |
| `actionKind` | `actChangeLeader` | const | r1 | party |
| `actionKind` | `actChannelAsk` | const | r2 | party |
| `actionKind` | `actChatReply` | const | r2 | chat kernel |
| `actionKind` | `actCraft` | const | r2 | crafting |
| `actionKind` | `actCrystallize` | const | r2 | crafting |
| `actionKind` | `actDlgAnswer` | const | r2 | death kernel |
| `actionKind` | `actDrop` | const | r3 | loot |
| `actionKind` | `actDuelAnswer` | const | r3 | kernel playerhunting pvp |
| `actionKind` | `actDuelStart` | const | r2 | kernel playerhunting |
| `actionKind` | `actEmote` | const | r1 | kernel |
| `actionKind` | `actEnchant` | const | r2 | enchant |
| `actionKind` | `actHennaEquip` | const | r4 | dyes |
| `actionKind` | `actHennaUnequip` | const | r4 | dyes |
| `actionKind` | `actHold` | const | r11 | chat death dyes kernel orders party |
| `actionKind` | `actInviteParty` | const | r1 | party |
| `actionKind` | `actItemList` | const | r1 | inspect |
| `actionKind` | `actKeepalive` | const | r1 | kernel |
| `actionKind` | `actLearnSkill` | const | r2 | training |
| `actionKind` | `actLeaveParty` | const | r1 | kernel |
| `actionKind` | `actLogout` | const | r1 | kernel |
| `actionKind` | `actMakeInfo` | const | r2 | market |
| `actionKind` | `actMove` | const | r9 | combat kernel pvp walk |
| `actionKind` | `actMultiSellChoose` | const | r6 | multisell sevensigns |
| `actionKind` | `actOrder` | const | r3 | market |
| `actionKind` | `actOustParty` | const | r1 | party |
| `actionKind` | `actPickup` | const | r2 | loot |
| `actionKind` | `actRecipeBook` | const | r2 | crafting |
| `actionKind` | `actRestart` | const | r3 | kernel |
| `actionKind` | `actRoomAnswer` | const | r2 | partyrooms |
| `actionKind` | `actRoomExit` | const | r2 | partyrooms |
| `actionKind` | `actRoomJoin` | const | r2 | partyrooms |
| `actionKind` | `actRoomList` | const | r2 | partyrooms |
| `actionKind` | `actRoomRelist` | const | r2 | partyrooms |
| `actionKind` | `actRoomWithdraw` | const | r2 | partyrooms |
| `actionKind` | `actSay` | const | r2 | kernel valuables |
| `actionKind` | `actSelect` | const | r6 | combat errand market pvp training |
| `actionKind` | `actSellItem` | const | r2 | shop |
| `actionKind` | `actServitorAttack` | const | r3 | kernel servitor |
| `actionKind` | `actServitorStop` | const | r3 | kernel servitor |
| `actionKind` | `actSiegeList` | const | r2 | siege |
| `actionKind` | `actSitStand` | const | r3 | kernel pvp |
| `actionKind` | `actSkillInfo` | const | r2 | training |
| `actionKind` | `actStoreBuy` | const | r2 | market |
| `actionKind` | `actStoreList` | const | r2 | store |
| `actionKind` | `actStoreManage` | const | r3 | store |
| `actionKind` | `actStoreQuit` | const | r2 | store |
| `actionKind` | `actStoreSell` | const | r2 | market |
| `actionKind` | `actStoreTitle` | const | r2 | store |
| `actionKind` | `actTalk` | const | r12 | errand kernel market multisell sevensigns shop training walk warehouse |
| `actionKind` | `actTargetCancel` | const | r3 | arena pvp |
| `actionKind` | `actTell` | const | r1 | orders |
| `actionKind` | `actTradeAdd` | const | r2 | trade |
| `actionKind` | `actTradeCancel` | const | r2 | trade |
| `actionKind` | `actTradeConfirm` | const | r2 | trade |
| `actionKind` | `actTradeRequest` | const | r2 | trade valuables |
| `actionKind` | `actUseItem` | const | r9 | crafting enchant gear kernel party supplytrip view walk |
| `actionKind` | `actUserCommand` | const | r3 | death kernel walk |
| `actionKind` | `actWalkRun` | const | r2 | kernel party |
| `actionKind` | `actWarehouseDeposit` | const | r2 | warehouse |
| `actionKind` | `actWarehouseWithdraw` | const | r2 | warehouse |
| `actionKind` | `actionKind` | type | r2 | dyes kernel |
| `botLink` | `board` | field | r3 w1 | status |
| `botLink` | `crafter` | field | r1 w2 | crafting kernel |
| `botLink` | `duels` | field | r1 w3 | pvp |
| `botLink` | `leaders` | field | r2 w2 | party |
| `botLink` | `listed` | field | r3 w2 | party |
| `botLink` | `mail` | field | r1 | kernel |
| `botLink` | `order` | field | r2 w4 | orders party status |
| `botLink` | `party` | field | r42 w5 | combat death market party partybuffer status supplytrip |
| `botLink` | `partyLeft` | field | r1 w4 | death party status |
| `botLink` | `workshopHold` | field | r1 w1 | kernel workshop |
| `buffPotion` | `buffPotion` | type | r2 | buffs |
| `buffPotion` | `lasts` | field | r2 | buffs |
| `buffPotion` | `stack` | field | r1 | buffs |
| `clanBoard` | `clanBoard` | type | r1 | crafting |
| `connLost` | `connLost` | type | r1 | kernel |
| `connLost` | `err` | field | r1 | kernel |
| `decodeError` | `decodeError` | type | r2 | kernel |
| `decodeError` | `err` | field | w2 | kernel |
| `decodeError` | `key` | field | w2 | kernel |
| `decodeError` | `length` | field | w2 | kernel |
| `decodeError` | `login` | field | w1 | kernel |
| `decodeError` | `packet` | field | w2 | kernel |
| `decodeSkipped` | `decodeSkipped` | type | r1 | kernel |
| `decodeSkipped` | `err` | field | r1 | kernel |
| `decodeSkipped` | `key` | field | r1 | kernel |
| `decodeSkipped` | `length` | field | r1 | kernel |
| `demandPiece` | `demandPiece` | type | r5 | market |
| `demandPiece` | `item` | field | r8 w1 | market store workshop |
| `demandPiece` | `most` | field | w1 | market |
| `demandPiece` | `pays` | field | r3 w1 | market |
| `demandPiece` | `recipe` | field | r3 w1 | market store |
| `demandPiece` | `units` | field | r1 w2 | market |
| `destination` | `at` | field | r7 w2 | gear party townhops trip |
| `destination` | `cmd` | field | r3 w1 | trip |
| `destination` | `destination` | type | r9 | townhops trip |
| `destination` | `index` | field | r2 w1 | trip |
| `destination` | `price` | field | r10 w1 | gear party trip |
| `gate` | `gateChat` | const | r3 | chat crafting valuables |
| `gate` | `gateDrop` | const | r1 | loot |
| `gatekeeper` | `at` | field | r8 w2 | gear party supplytrip townhops trip |
| `gatekeeper` | `dests` | field | r2 w2 | gear trip |
| `gatekeeper` | `gatekeeper` | type | r4 | trip |
| `gatekeeper` | `npcID` | field | r3 w2 | party townhops trip |
| `gatekeeper` | `seal` | field | r4 w1 | trip |
| `gradePiece` | `gradePiece` | type | r4 | market |
| `gradePiece` | `item` | field | w1 | market |
| `gradePiece` | `most` | field | w1 | market |
| `gradePiece` | `pays` | field | w1 | market |
| `handoverState` | `handoverClaimed` | const | r1 | trade |
| `handoverState` | `handoverDone` | const | r2 | trade |
| `handoverState` | `handoverPosted` | const | r5 | market trade workshop |
| `handoverState` | `handoverReady` | const | r1 | trade |
| `inspectState` | `asked` | field | r1 w1 | inspect |
| `inspectState` | `deadline` | field | r2 w1 | inspect |
| `inspectState` | `due` | method | c1 | kernel |
| `inspectState` | `inspectState` | type | r2 | inspect kernel |
| `inspectState` | `replies` | field | r5 w1 | inspect |
| `inspectState` | `wakeAt` | field | r1 w3 | inspect |
| `ledgerIndex` | `gradeGoal` | method | c1 | market |
| `ledgerIndex` | `sourced` | method | c1 | gear |
| `line` | `first` | field | r5 | kernel |
| `line` | `second` | field | r3 | kernel |
| `mail` | `answer` | field | r1 | orders |
| `mail` | `cmd` | field | r1 | orders |
| `mail` | `deadline` | field | r3 | inspect |
| `mail` | `inspect` | field | r3 | inspect orders |
| `mail` | `mail` | type | r3 | inspect kernel orders |
| `mail` | `queued` | field | r1 | orders |
| `marketBuyRow` | `count` | field | w1 | store |
| `marketBuyRow` | `item` | field | r2 w1 | market store |
| `marketBuyRow` | `marketBuyRow` | type | r4 | market store |
| `marketBuyRow` | `price` | field | r1 w1 | market store |
| `marketBuyRow` | `wanted` | field | r1 w1 | market store |
| `marketCraftRow` | `fee` | field | r1 w1 | market store |
| `marketCraftRow` | `marketCraftRow` | type | r3 | project store |
| `marketCraftRow` | `product` | field | w1 | store |
| `marketCraftRow` | `recipe` | field | r2 w1 | market project store |
| `marketDemand` | `customer` | field | r3 | market |
| `marketDemand` | `marketDemand` | type | r2 | store workshop |
| `marketHandover` | `at` | field | r1 | trade |
| `marketHandover` | `crafter` | field | r6 | store trade |
| `marketHandover` | `crafters` | field | r5 | market party trade workshop |
| `marketHandover` | `customer` | field | r7 | market trade workshop |
| `marketHandover` | `id` | field | r5 | market trade |
| `marketHandover` | `item` | field | r10 | market project trade |
| `marketHandover` | `marketHandover` | type | r13 | market party project trade |
| `marketHandover` | `price` | field | r8 | market project trade workshop |
| `marketHandover` | `recipe` | field | r8 | project store trade |
| `marketHandover` | `rows` | field | r4 | trade |
| `marketHandover` | `state` | field | r7 | market trade workshop |
| `marketHandover` | `town` | field | r5 | market trade workshop |
| `marketListing` | `at` | field | r7 | market |
| `marketListing` | `buy` | field | r2 w1 | market store |
| `marketListing` | `craft` | field | r3 w1 | market project store |
| `marketListing` | `createItem` | field | r2 w2 | market project store |
| `marketListing` | `kind` | field | r6 w1 | market project store trade |
| `marketListing` | `marketListing` | type | r7 | market party project store |
| `marketListing` | `maxMP` | field | r1 w1 | market store |
| `marketListing` | `name` | field | w1 | store |
| `marketListing` | `owner` | field | r27 w1 | market party project store trade |
| `marketListing` | `sell` | field | r6 w1 | market store |
| `marketListing` | `town` | field | r7 | market party project trade |
| `marketSellRow` | `count` | field | r4 w1 | market store |
| `marketSellRow` | `enchant` | field | r1 w1 | market store |
| `marketSellRow` | `item` | field | r5 w1 | market store |
| `marketSellRow` | `marketSellRow` | type | r3 | market store |
| `marketSellRow` | `price` | field | r7 w1 | market store |
| `marketView` | `buyRows` | method | c1 | market |
| `marketView` | `demand` | field | r5 | market store workshop |
| `marketView` | `handovers` | field | r6 | market store trade workshop |
| `marketView` | `huntTotals` | method | c2 | market |
| `marketView` | `listing` | method | c3 | market |
| `marketView` | `listings` | field | r11 | market party project trade |
| `marketView` | `marketView` | type | r2 | kernel market |
| `marketView` | `roster` | field | r3 | market project |
| `marketView` | `version` | field | r1 | market |
| `marketView` | `wants` | field | r2 | market project |
| `marketWant` | `owner` | field | r7 | market project |
| `motion` | `end` | method | c2 | pvp walk |
| `motion` | `to` | field | r7 | party pvp trip usemeter |
| `motion` | `wet` | method | c1 | walk |
| `multisellList` | `id` | field | r2 | multisell |
| `multisellList` | `name` | field | r6 | crafting multisell |
| `multisellList` | `reach` | field | r8 | multisell |
| `multisellList` | `rows` | field | r4 | crafting multisell |
| `multisellPage` | `bypasses` | field | r2 | shop warehouse |
| `multisellPage` | `multisellPage` | type | r2 | shop warehouse |
| `multisellPages` | `cache` | field | w2 | shop warehouse |
| `multisellPages` | `chatPage` | method | c2 | shop warehouse |
| `multisellPages` | `html` | field | w2 | shop warehouse |
| `multisellPages` | `multisellPages` | type | r3 | shop warehouse |
| `multisellPages` | `read` | method | c2 | shop warehouse |
| `multisellReach` | `bypasses` | field | r2 | multisell |
| `multisellReach` | `inBand` | method | c4 | multisell |
| `multisellReach` | `multisellReach` | type | r4 | multisell |
| `multisellReach` | `npc` | field | r10 | multisell |
| `multisellSource` | `entry` | field | r4 | crafting multisell |
| `multisellSource` | `list` | field | r20 | crafting multisell |
| `multisellSource` | `multisellSource` | type | r8 | gear multisell |
| `pacer` | `allow` | method | c13 | chat crafting death kernel loot orders party valuables |
| `pacer` | `lastSent` | field | r2 | kernel |
| `pacer` | `pacer` | type | r1 | kernel |
| `pacer` | `sent` | method | c1 | kernel |
| `partyClaim` | `partyClaim` | type | r1 | partyclaim |
| `rosterEntry` | `book` | field | r1 w1 | project workshop |
| `rosterEntry` | `bookIs` | method | c1 | workshop |
| `rosterEntry` | `createItem` | field | r2 w1 | project workshop |
| `rosterEntry` | `owner` | field | r6 w1 | market project workshop |
| `rosterEntry` | `rosterEntry` | type | r3 | market workshop |
| `rosterEntry` | `sameHead` | method | c1 | workshop |
| `rosterEntry` | `skip` | field | r1 w1 | project workshop |
| `rosterEntry` | `town` | field | r4 w1 | market project workshop |
| `stackEffect` | `kind` | field | r4 | buffs combat |
| `stackEffect` | `order` | field | r6 | buffs combat |
| `stackEffect` | `stackEffect` | type | r1 | buffs |
| `statusBoard` | `at` | field | r1 w1 | status |
| `statusBoard` | `load` | method | c1 | status |
| `statusBoard` | `store` | method | c1 | status |
| `stockCount` | `count` | field | w1 | workshop |
| `stockCount` | `item` | field | w1 | workshop |
| `stockCount` | `stockCount` | type | r4 | workshop |
| `swingKind` | `swingBow` | const | r1 | usemeter |
| `swingKind` | `swingDual` | const | r1 | usemeter |
| `swingKind` | `swingKind` | type | r2 | core shots |
| `tell` | `clan` | field | r1 w1 | crafting |
| `tell` | `cmd` | field | r8 w2 | crafting orders |
| `tell` | `name` | field | r19 w2 | crafting orders party playerhunting |
| `tell` | `sender` | field | r3 w2 | crafting orders |
| `tell` | `tell` | type | r9 | crafting orders party playerhunting |
| `valueScore` | `r` | field | r1 | valuables |
| `valueScore` | `ref` | field | r4 | valuables |
| `valueScore` | `v` | field | r1 | valuables |
| `valueScore` | `w` | field | r2 | valuables |
| `verdict` | `ok` | field | r1 | orders |
| `verdict` | `tell` | field | r2 | orders |
| `verdict` | `verdict` | type | r3 | kernel orders |
| `wantPiece` | `item` | field | r3 w3 | gear market project |
| `wantPiece` | `price` | field | r4 w3 | gear market project |
| `wantPiece` | `units` | field | w3 | gear market |
| `wantPiece` | `wantPiece` | type | r12 | gear market |
| `wantTotal` | `found` | field | r1 | market |
| `wantTotal` | `price` | field | r2 | market |
| `wantTotal` | `room` | method | c1 | market |

## Files by feature

| feature | files |
| --- | --- |
| arena | pvp_arena.go |
| buffs | buffpotion.go |
| chat | chat.go |
| clan | clanmember.go |
| classchange | classchange.go |
| combat | cast_sight.go combat_rules.go engage.go finisher.go restraint.go rotation.go undead.go |
| core | authority.go branch.go challengeholds.go character.go clan.go clock.go combat_world.go dial.go dial_linux.go dialog.go doc.go doortable.go events.go forwards.go game.go gate.go groundclaims.go harness.go itemindex.go kits_archers.go kits_daggers.go kits_fighter.go kits_healers.go kits_heavy.go kits_mystic.go kits_nukers.go kits_profession.go kits_pvp_archers.go kits_pvp_daggers.go kits_pvp_fighter.go kits_pvp_healers.go kits_pvp_heavy.go kits_pvp_nukers.go kits_pvp_songs.go kits_pvp_tanks.go kits_pvp_tyrant.go kits_second.go kits_servitor.go kits_songs.go kits_tanks.go kits_tyrant.go ledger.go ledger_orders.go login.go marketboard.go marketboard_report.go meter.go multisell_index.go navmetrics.go navopen.go pacing.go party.go persona_parts.go pvp_wire.go raiseclaims.go reader.go recorder.go session.go skilltable.go spotregistry.go spotwater.go storemsg.go storeregistry.go supply.go valuables_score.go world.go |
| corpse | corpse.go |
| crafting | craftboard.go crafter.go crafter_make.go crafter_status.go craftorder.go crystal_c.go crystal_supply.go crystallize.go recipe.go |
| death | death.go deathbreaker.go deathlog.go deathtrail.go |
| deathpenalty | deathpenalty.go |
| duels | pvp_party_duel.go |
| dyes | dyes.go henna.go |
| enchant | enchant.go |
| errand | giveup.go visit.go |
| farming | farm.go |
| gear | gear.go gear_model.go gear_plan_cache.go gear_second.go gear_sets.go gear_town.go ledger_sources.go |
| inspect | inspect.go inspect_market.go |
| kernel | alarm.go brain.go build.go decodeskip.go holds.go hunter.go rules.go |
| loot | loot.go lootslots.go overweight.go weightpenalty.go weightstash.go |
| market | chain_withdraw.go customersale.go demandhunt.go demandparty.go market.go market_listing.go market_order.go market_peek.go market_sell.go market_trip.go |
| multisell | exchange.go multisell_counts.go multisell_town.go multisell_trip.go shadow.go |
| newbie | newbie.go |
| olympiad | pvp_olympiad.go |
| orders | command.go mailbox.go |
| outcome | outcome.go |
| party | channel.go follow.go party_danger.go party_member_fit.go party_pull.go party_town.go partycall.go partyfare.go partyhunt.go partylead.go partyloot.go partyplayers.go partyslot.go partyspot.go partystrand.go partytravel.go raise.go |
| partybuffer | party_buffer.go support.go |
| partyclaim | partyclaim.go |
| partypvp | pvp_party.go |
| partyrooms | partymatch.go |
| playerhunting | pvp_finding.go |
| project | project.go project_priority.go scrollsale.go |
| pvp | pvp_area.go pvp_breakoff.go pvp_counters.go pvp_cpstock.go pvp_gear.go pvp_ground.go pvp_guards.go pvp_karma.go pvp_layer.go pvp_refgear.go pvp_sighted.go pvp_summon.go pvp_world.go |
| rest | rest_levels.go rest_party.go |
| servitor | servitor_model.go servitor_orders.go servitor_upkeep.go servitor_world.go |
| sevensigns | sevensigns.go sevensigns_priest.go |
| shop | arrows.go budget.go reagents.go shop.go |
| shots | shotore.go shots.go |
| siege | pvp_siege.go |
| spoil | spoil.go |
| spots | danger.go earn.go earn_giveup.go hunt.go spot_value.go spotpoints.go spots.go spots_ashore.go spots_farwalk.go spots_nospot.go starter.go |
| status | status.go |
| store | store.go store_buy.go store_iterate.go store_manufacture.go store_sell.go |
| supplytrip | supplytrip.go townprep.go |
| townhops | town.go |
| trade | handover.go trade.go |
| training | trainer.go |
| trip | escape_town.go strand.go travel.go |
| usemeter | usemeter.go |
| valuables | ads.go valuables.go valuables_hold.go valuables_look.go valuables_round.go valuables_trade.go whispers.go |
| view | items.go townnames.go |
| walk | escape.go swim_budget.go walker.go walker_ahead.go walker_meter.go walker_wake.go water_escape.go |
| warehouse | warehouse.go |
| workshop | workshop.go workshop_craft.go workshop_session.go |
