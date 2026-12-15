# Brain crossings

Generated: do not edit. Regenerate with

    go test ./internal/botclient -run TestBrainCrossings -update-brain-crossings

The two tables of ME1 (docs/composition.md section 8, #1131), measured on the
non-test files of `internal/botclient` by `crossings_test.go`. Which file is
which feature, and which types are kept, is
`internal/botclient/testdata/crossing_features.txt`. They are measurements and
enforce nothing.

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
| ads | valuables | 18 | 7 | 0 | `valuableEntry.ask` r1, `valuableEntry.carried` r2, `valuableEntry.released` r1, `valuableKey.enchant` r3, `valuableKey.template` r3, `valuableRound.adAt` r2 w1, `valuableRound.ads` r2 w1, `valuableRound.first` w1, `valuableRound.named` r2 w3, `valuables.entries` r2, `valuables.round` w1 |
| arrows | gear | 1 | 0 | 6 | `Brain.gearItem` c1, `Brain.pieceScore` c2, `Brain.upgrade` c1, `Brain.worn` c2, `gearItem.part` r1 |
| arrows | shadow | 0 | 0 | 1 | `Brain.shadowNext` c1 |
| arrows | shop | 1 | 2 | 3 | `Brain.carried` c3, `shopVisit.armed` w1, `shopVisit.nextAt` w1, `shopVisit.v` r1 |
| arrows | visit | 0 | 0 | 1 | `npcVisit.active` c1 |
| buffpotion | combat | 0 | 0 | 1 | `Brain.attackers` c1 |
| buffpotion | gear | 0 | 0 | 1 | `Brain.gearClass` c1 |
| buffpotion | shop | 0 | 0 | 1 | `Brain.carried` c1 |
| buffpotion | spots | 1 | 0 | 1 | `spotVisit.arrived` r1, `spotVisit.farming` c1 |
| buffpotion | usemeter | 2 | 0 | 4 | `Brain.restockOf` c1, `Brain.supplies` c1, `Brain.tripCount` c1, `Brain.weightCap` c1, `supply.count` r1, `supply.item` r1 |
| cast | engage | 0 | 0 | 2 | `Brain.castReach` c1, `reach.stand` c1 |
| cast | pvp | 0 | 0 | 1 | `Brain.immobile` c1 |
| cast | walker | 1 | 0 | 4 | `Brain.goTo` c1, `Brain.walker` c1, `walker.nav` r1, `walker.sightOpen` c1, `walker.standPoint` c1 |
| chain | market | 10 | 3 | 4 | `Brain.chainNeed` c1, `Brain.chainStock` c1, `Brain.knownWorkshops` c1, `craftChain.due` r2 w1, `craftChain.keep` r2, `craftChain.more` w2, `craftChain.recipe` r5, `knownWorkshop.fees` r1, `knownWorkshop.lists` c1 |
| chain | project | 4 | 0 | 5 | `Brain.projectsOn` c1, `Brain.stepShares` c1, `Brain.storedOf` c2, `Brain.withdrawRows` c1, `projectBook.open` r2, `stepShare.short` r1, `stepShare.take` r1 |
| chain | shop | 1 | 0 | 2 | `Brain.carried` c1, `Brain.reserve` c1, `shopVisit.v` r1 |
| chain | spots | 0 | 0 | 2 | `spotVisit.atSpot` c2 |
| chain | townprep | 0 | 0 | 1 | `Brain.preparing` c1 |
| chain | visit | 0 | 0 | 1 | `npcVisit.active` c1 |
| chain | warehouse | 8 | 3 | 4 | `Brain.startPrivate` c1, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r1 w1, `WarehouseRequest.empty` c1, `privateQueue.ahead` c1, `warehouseErrand.from` r1, `warehouseErrand.openDue` c1, `warehouseErrand.queue` r2, `warehouseErrand.retryAt` r2, `warehouseErrand.running` r2 |
| channel | pvp | 1 | 0 | 2 | `Brain.arenaAt` c1, `Brain.inParty` c1, `arenaPos.Arena` r1 |
| chat | kernel | 2 | 2 | 1 | `Brain.between` c1, `alarm.armed` w1, `alarm.at` r2 w1 |
| chat | whispers | 2 | 1 | 2 | `Brain.ruleWhisper` c1, `Brain.whisperSent` c1, `whisperOut.to` r1, `whisperQueue.out` r1 w1 |
| clan | craft | 6 | 0 | 0 | `CraftOrder.By` r1, `CraftOrder.Count` r1, `CraftOrder.Member` r1, `CraftOrder.Product` r1, `CrafterEntry.Recipes` r1, `CrafterEntry.ShotGrades` r1 |
| clan | gear | 0 | 0 | 3 | `Brain.keepsForSet` c1, `Brain.upgrade` c1, `Brain.worn` c1 |
| clan | project | 1 | 0 | 3 | `Brain.projectClanRows` c2, `Brain.projectToClan` c1, `projectBook.open` r1 |
| clan | shop | 0 | 0 | 1 | `Brain.keeps` c1 |
| clan | shots | 5 | 0 | 3 | `Brain.fallsBack` c1, `Brain.shotTable` c2, `shotItem.beginner` r2, `shotItem.grade` r3 |
| clan | usemeter | 5 | 0 | 1 | `Brain.supplies` c1, `supply.count` r1, `supply.extra` r1, `supply.item` r3 |
| clan | valuables | 0 | 0 | 1 | `Brain.valuable` c1 |
| clan | warehouse | 16 | 3 | 2 | `WarehouseRequest.Deposit` r2 w2, `WarehouseRequest.Withdraw` r1 w1, `WarehouseRequest.empty` c2, `WarehouseStatus.Contents` r2, `WarehouseStatus.Deposit` r1, `WarehouseStatus.Known` r2, `WarehouseStatus.Withdraw` r1, `warehouseErrand.running` r1, `warehouseErrand.status` r6 |
| classchange | giveup | 0 | 0 | 3 | `Brain.giveUp` c3 |
| classchange | kernel | 0 | 0 | 2 | `Brain.build` c2 |
| classchange | pvp | 0 | 0 | 2 | `Brain.nobleDue` c2 |
| classchange | trainer | 0 | 2 | 0 | `trainerVisit.doneLevel` w1, `trainerVisit.needSP` w1 |
| classchange | visit | 9 | 1 | 8 | `Brain.approach` c1, `Brain.pickVisit` c1, `npcVisit.active` c4, `npcVisit.obj` r6, `npcVisit.opened` r1 w1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| combat | cast | 0 | 0 | 1 | `Brain.sightRefused` c1 |
| combat | engage | 0 | 0 | 4 | `Brain.attackReach` c1, `Brain.engageWalk` c3 |
| combat | kernel | 0 | 0 | 12 | `Brain.build` c5, `Brain.flee` c2, `Brain.toggle` c1, `holds.held` c2, `holds.prune` c1, `holds.set` c1 |
| combat | pvp | 0 | 0 | 22 | `Brain.duelFoe` c1, `Brain.fightKind` c1, `Brain.fightRule` c2, `Brain.immobile` c2, `Brain.meleeInRange` c1, `Brain.moveOK` c1, `Brain.olympiadFoe` c1, `Brain.partyFoe` c1, `Brain.pkFightBack` c1, `Brain.poleHeld` c1, `Brain.poleReposition` c1, `Brain.pvpCast` c1, `Brain.sameArena` c1, `Brain.sameField` c1, `Brain.selectPending` c1, `Brain.selfHealer` c1, `Brain.siegeAlly` c1, `Brain.standIn` c2, `Brain.swingHeld` c1 |
| combat | rest | 0 | 0 | 1 | `Brain.restWithheld` c1 |
| combat | restraint | 0 | 0 | 3 | `Brain.restrained` c3 |
| combat | rotation | 0 | 0 | 5 | `Brain.rotationCast` c2, `Brain.sideCasting` c2, `Brain.toggleCast` c1 |
| combat | servitor | 0 | 0 | 2 | `Brain.servitorLeading` c1, `Brain.servitorOrder` c1 |
| combat | walker | 3 | 0 | 7 | `Brain.standing` c2, `Brain.walker` c2, `walker.chaseWet` c1, `walker.nav` r2, `walker.plan` r1, `walker.segmentOK` c2 |
| command | chat | 0 | 0 | 1 | `Brain.chatHeard` c1 |
| command | craft | 0 | 0 | 3 | `Brain.craftOrder` c1, `Brain.heardClan` c1, `Brain.heardCraft` c1 |
| command | follow | 0 | 0 | 3 | `Brain.wakeBy` c3 |
| command | inspect | 0 | 0 | 1 | `Brain.inspectAsked` c1 |
| command | kernel | 2 | 2 | 5 | `Brain.reactDelay` c3, `Brain.requestLogout` c2, `logoutState.commanded` w2, `logoutState.requested` r2 |
| command | loot | 0 | 0 | 1 | `Brain.stayLeavesMateDrops` c1 |
| command | party | 0 | 0 | 11 | `Brain.clearSlot` c5, `Brain.heardJoin` c1, `Brain.playerInviteMe` c2, `Brain.setPartySlot` c1, `Brain.slotted` c1, `Brain.unparty` c1 |
| command | project | 0 | 0 | 1 | `Brain.abandonProject` c1 |
| command | pvp | 0 | 0 | 2 | `Brain.heardDuel` c1, `Brain.takesDuels` c1 |
| command | spots | 2 | 5 | 2 | `Brain.leaveSpot` c1, `Brain.spotDest` c1, `spotVisit.at` w1, `spotVisit.held` r1 w1, `spotVisit.idx` r1 w1, `spotVisit.retryAt` w1, `spotVisit.weight` w1 |
| command | town | 0 | 0 | 1 | `Brain.farmNow` c1 |
| command | whispers | 0 | 0 | 1 | `Brain.whisperHeard` c1 |
| corpse | combat | 0 | 0 | 3 | `Brain.attackers` c1, `Brain.castPending` c2 |
| corpse | engage | 1 | 0 | 1 | `Brain.castReach` c1, `reach.rng` r1 |
| corpse | kernel | 0 | 0 | 6 | `Brain.build` c5, `Brain.toggle` c1 |
| corpse | pvp | 0 | 0 | 5 | `Brain.bystander` c1, `Brain.radiusOf` c2, `Brain.skillData` c2 |
| corpse | reagents | 0 | 0 | 1 | `Brain.castReady` c1 |
| corpse | servitor | 0 | 0 | 1 | `Brain.summonAffords` c1 |
| corpse | spoil | 1 | 0 | 0 | `spoilMark.state` r1 |
| craft | chat | 0 | 0 | 4 | `chatLog.count` c2, `chatLog.full` c2 |
| craft | clan | 0 | 0 | 1 | `Brain.shotGradesNow` c1 |
| craft | command | 13 | 5 | 1 | `Brain.askAuthority` c1, `command.count` r9 w3, `command.item` r3 w1, `command.kind` r1 w1 |
| craft | crystal | 2 | 1 | 9 | `Brain.crystalLeftovers` c1, `Brain.crystalTargets` c1, `Brain.crystallizeNext` c1, `Brain.crystallizeSent` c1, `Brain.crystalsDue` c1, `Brain.notePoolGear` c2, `Brain.planCrystallize` c1, `crystalStep.rows` c1, `crystalStep.stopped` w1, `crystalStep.want` r2 |
| craft | follow | 0 | 0 | 1 | `Brain.wakeBy` c1 |
| craft | kernel | 0 | 0 | 3 | `Brain.between` c2, `Brain.reactDelay` c1 |
| craft | recipe | 3 | 0 | 0 | `recipeLearn.opening` r1, `recipeLearn.scroll` r1, `recipeLearn.waitUntil` r1 |
| craft | warehouse | 15 | 5 | 1 | `WarehouseRequest.Deposit` w2, `WarehouseRequest.Look` w1, `WarehouseRequest.Withdraw` w1, `WarehouseRequest.empty` c1, `WarehouseStatus.Contents` r2, `WarehouseStatus.Deposit` r2, `WarehouseStatus.Known` r2, `WarehouseStatus.Withdraw` r2, `warehouseErrand.running` r2, `warehouseErrand.status` r5 w1 |
| craft | workshop | 0 | 0 | 3 | `Brain.endWorkshopCraft` c1, `Brain.tripWorkshopCraft` c1, `Brain.workshopReplan` c1 |
| crystal | craft | 4 | 14 | 5 | `Brain.carriedLoose` c3, `Brain.craftFailed` c1, `Brain.tripCrafter` c1, `crafterCycle.crystal` r1 w7, `crafterCycle.fails` w1, `crafterCycle.nextAt` r1 w1, `crafterCycle.phase` r1, `crafterCycle.replan` w2, `crafterCycle.timeouts` r1 w3 |
| crystal | exchange | 11 | 9 | 2 | `Brain.plannedExchange` c2, `exchangeErrand.refused` r1, `exchangeOffer.batch` r1 w1, `exchangeOffer.buy` r1 w1, `exchangeOffer.cost` w1, `exchangeOffer.crystals` r3 w1, `exchangeOffer.gear` r2 w1, `exchangeOffer.item` r1 w1, `exchangeOffer.spend` r2 w2, `exchangeOffer.src` w1 |
| crystal | gear | 0 | 0 | 1 | `Brain.gearItem` c1 |
| crystal | kernel | 0 | 0 | 1 | `Brain.between` c1 |
| crystal | shop | 0 | 0 | 4 | `Brain.carried` c2, `Brain.floor` c2 |
| crystal | store | 8 | 0 | 2 | `Brain.buyListable` c1, `Brain.buyPrice` c1, `buyListed.gear` r1, `buyListed.row` r1, `buySession.held` r2, `buySession.rows` r1, `storeState.buy` r3 |
| crystal | warehouse | 10 | 0 | 0 | `WarehouseStatus.Contents` r5, `warehouseErrand.private` r4, `warehouseErrand.status` r1 |
| crystal | workshop | 16 | 13 | 16 | `Brain.crystalLoot` c3, `Brain.crystalWorth` c1, `Brain.unwantedGear` c1, `Brain.workshopKeep` c7, `Brain.workshops` c4, `workshopCycle.aged` r1 w1, `workshopCycle.bought` r4 w5, `workshopCycle.productSeen` r1 w1, `workshopCycle.shopGear` r2 w6, `workshopKeep.crystals` r3, `workshopKeep.materials` r3, `workshopKeep.products` r2 |
| customersale | clan | 0 | 0 | 3 | `Brain.memberActive` c1, `Brain.recipeScrolls` c2 |
| customersale | demand | 8 | 3 | 3 | `Brain.demandSettings` c3, `DemandSettings.Keep` r3, `demandHunt.kept` r4 w3, `demandHunt.pubSent` r1 |
| customersale | escape | 0 | 0 | 1 | `Brain.tripStart` c1 |
| customersale | giveup | 0 | 0 | 1 | `Brain.giveUp` c1 |
| customersale | handover | 10 | 10 | 6 | `Brain.boardTown` c2, `Brain.claimLive` c1, `Brain.claimed` c1, `Brain.forgetClaim` c1, `Brain.salePays` c1, `handoverRun.buys` r1, `handoverRun.claim` r2, `handoverRun.customer` r2, `handoverRun.failed` w1, `handoverRun.handed` w1, `handoverRun.id` w1, `handoverRun.post` r1 w1, `handoverRun.price` w1, `handoverRun.readyAt` r2 w1, `handoverRun.rows` w1, `handoverRun.sale` w1, `handoverRun.scroll` r1, `handoverRun.sells` w1, `handoverRun.sent` w1, `handoverRun.traded` r1 |
| customersale | market | 2 | 0 | 2 | `Brain.readBoard` c2, `customerDemand.sent` r2 |
| customersale | scrollsale | 0 | 0 | 1 | `Brain.saleScroll` c1 |
| customersale | shop | 0 | 0 | 2 | `Brain.carried` c1, `Brain.keepsOwn` c1 |
| customersale | weight | 0 | 0 | 2 | `Brain.loadFits` c1, `Brain.slowed` c1 |
| customersale | workshop | 0 | 0 | 4 | `Brain.workshops` c4 |
| danger | gear | 0 | 0 | 1 | `Brain.reported` c1 |
| danger | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| danger | party | 0 | 0 | 3 | `Brain.partyCrew` c1, `crew.attackers` c1, `crew.healers` c1 |
| danger | servitor | 0 | 0 | 2 | `Brain.servitorModel` c1, `Brain.spotMargin` c1 |
| danger | shop | 0 | 0 | 1 | `Brain.carried` c1 |
| death | combat | 0 | 0 | 1 | `Brain.attackers` c1 |
| death | command | 1 | 0 | 2 | `Brain.followed` c2, `orders.follow` r1 |
| death | danger | 0 | 0 | 1 | `Brain.packFight` c1 |
| death | escape | 0 | 0 | 1 | `Brain.tripStart` c1 |
| death | kernel | 1 | 0 | 6 | `Brain.build` c1, `Brain.toggle` c3, `escapeBreaker.landed` c1, `escapeBreaker.open` c1, `escapeBreaker.walker` r1 |
| death | party | 0 | 0 | 7 | `Brain.chaseRecall` c1, `Brain.leaderReported` c1, `Brain.leading` c1, `Brain.leaveSlot` c1, `Brain.partyCrew` c1, `Brain.partyTrip` c1, `Brain.recallAfterLeader` c1 |
| death | pvp | 0 | 0 | 2 | `Brain.killer` c1, `Brain.skillAt` c1 |
| death | raise | 1 | 2 | 1 | `Brain.partyDetail` c1, `raiseState.answered` w1, `raiseState.restarted` r1 w1 |
| death | servitor | 0 | 0 | 1 | `Brain.spotMargin` c1 |
| death | shop | 0 | 0 | 4 | `Brain.carried` c3, `Brain.floor` c1 |
| death | spots | 7 | 2 | 2 | `spotVisit.deaths` r4 w2, `spotVisit.earning` r1, `spotVisit.farming` c2, `spotVisit.idx` r2 |
| death | usemeter | 0 | 0 | 1 | `Brain.soldWithin` c1 |
| demand | customersale | 0 | 0 | 7 | `Brain.demandKeepTick` c1, `Brain.demandRoute` c2, `Brain.demands` c2, `Brain.itemSaleOn` c2 |
| demand | danger | 0 | 0 | 1 | `Brain.packFits` c1 |
| demand | death | 0 | 0 | 1 | `Brain.deathBars` c1 |
| demand | earn | 0 | 0 | 3 | `Brain.earnRate` c1, `Brain.killTime` c2 |
| demand | hunt | 4 | 0 | 7 | `Brain.huntScrolls` c1, `Brain.huntShortfall` c1, `Brain.huntValueBy` c1, `Brain.huntWants` c1, `Brain.spoilsKills` c3, `itemDrop.item` r3, `itemDrop.spoil` r1 |
| demand | market | 0 | 0 | 3 | `Brain.readBoard` c2, `Brain.recipeWorth` c1 |
| demand | party | 0 | 0 | 6 | `Brain.inBotParty` c1, `Brain.leadsBotMembers` c2, `Brain.mateRestrained` c1, `Brain.shareLevel` c1, `Brain.spotWeight` c1 |
| demand | scrollsale | 0 | 0 | 2 | `Brain.scrollSaleOn` c2 |
| demand | sevensigns | 0 | 0 | 1 | `Brain.signsFarms` c1 |
| demand | shop | 0 | 0 | 6 | `Brain.carried` c5, `Brain.floor` c1 |
| demand | spots | 12 | 10 | 9 | `Brain.candsWhere` c2, `Brain.leaveSpot` c1, `Brain.locate` c1, `Brain.lowerFits` c1, `Brain.spotOpen` c2, `Brain.spotPoint` c1, `navPoint.at` r2, `spotCand.i` r1, `spotVisit.at` w1, `spotVisit.demand` r1 w1, `spotVisit.farming` c1, `spotVisit.held` r1 w1, `spotVisit.huntAt` r1 w1, `spotVisit.idx` r4 w1, `spotVisit.refused` r1 w2, `spotVisit.refusedWhy` r1 w2, `spotVisit.weight` w1 |
| demand | travel | 0 | 1 | 0 | `travelTrip.onward` w1 |
| demand | walker | 0 | 0 | 1 | `Brain.standing` c1 |
| demand | workshop | 0 | 0 | 1 | `Brain.workshops` c1 |
| dyes | gear | 1 | 8 | 2 | `Brain.rawWorn` c1, `Brain.valuer` c1, `gearModel.build` r1, `outfit.dyes` w2, `outfit.sets` w2, `outfit.shot` w2, `outfit.w` w2 |
| dyes | giveup | 0 | 0 | 5 | `Brain.giveUp` c5 |
| dyes | kernel | 0 | 0 | 2 | `Brain.build` c2 |
| dyes | pvp | 0 | 0 | 1 | `gearModel.delta` c1 |
| dyes | shop | 0 | 0 | 10 | `Brain.carried` c7, `Brain.floor` c2, `Brain.reserve` c1 |
| dyes | shots | 0 | 0 | 1 | `Brain.shotIn` c1 |
| dyes | visit | 5 | 0 | 10 | `Brain.approach` c1, `Brain.pickVisit` c1, `npcVisit.active` c6, `npcVisit.obj` r3, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.why` r1 |
| earn | danger | 0 | 0 | 1 | `Brain.packFight` c1 |
| earn | death | 0 | 0 | 2 | `Brain.deathBars` c1, `Brain.deathsBroke` c1 |
| earn | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| earn | party | 0 | 0 | 1 | `Brain.shareLevel` c1 |
| earn | spots | 16 | 8 | 5 | `Brain.candsWhere` c1, `Brain.leaveSpot` c2, `packBound.covers` c1, `spotCand.d` r4, `spotCand.i` r6, `spotCand.line` r1, `spotVisit.at` w1, `spotVisit.earn` r1 w3, `spotVisit.earning` r2 w2, `spotVisit.farming` c1, `spotVisit.held` r1 w1, `spotVisit.idx` w1, `spotVisit.pack` r1 |
| earn | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| earn | travel | 0 | 1 | 0 | `travelTrip.onward` w1 |
| earn | walker | 0 | 0 | 1 | `Brain.goTo` c1 |
| enchant | combat | 0 | 0 | 1 | `Brain.attackers` c1 |
| enchant | gear | 4 | 0 | 5 | `Brain.gearItem` c2, `Brain.pieceScore` c2, `Brain.worn` c1, `gearItem.grade` r3, `gearState.until` r1 |
| enchant | party | 0 | 0 | 1 | `Brain.townOf` c1 |
| enchant | store | 0 | 0 | 1 | `storeState.active` c1 |
| engage | combat | 0 | 0 | 2 | `Brain.orStay` c2 |
| engage | kernel | 0 | 0 | 1 | `holds.set` c1 |
| engage | pvp | 0 | 0 | 6 | `Brain.immobile` c1, `Brain.inDuel` c1, `Brain.moveOK` c4 |
| engage | walker | 9 | 0 | 5 | `Brain.goTo` c1, `Brain.walker` c1, `segment.from` r1, `segment.to` r2, `walker.lineOpen` c1, `walker.nav` r1, `walker.next` r1, `walker.route` r4, `walker.sightOpen` c1, `walker.standPointWhere` c1 |
| escape | customersale | 0 | 0 | 1 | `Brain.buyTown` c1 |
| escape | gear | 0 | 0 | 1 | `Brain.gearTown` c1 |
| escape | scrollsale | 0 | 0 | 1 | `Brain.saleTown` c1 |
| escape | status | 0 | 0 | 4 | `Brain.nearestTown` c4 |
| escape | supplytrip | 2 | 4 | 0 | `supplyTrip.cause` r1, `supplyTrip.goal` w3, `supplyTrip.walk` r1 w1 |
| exchange | craft | 0 | 0 | 3 | `Brain.carriedLoose` c3 |
| exchange | crystal | 0 | 0 | 1 | `Brain.crystalExchange` c1 |
| exchange | gear | 4 | 1 | 3 | `Brain.gearClass` c1, `Brain.gearItem` c1, `Brain.gearPlan` c1, `gearItem.kind` r1, `gearState.plan` w1, `gearState.planning` r1, `planCache.ids` r1, `planCache.ok` r1 |
| exchange | giveup | 0 | 0 | 8 | `Brain.giveUp` c8 |
| exchange | kernel | 0 | 0 | 2 | `holds.held` c1, `holds.set` c1 |
| exchange | market | 0 | 0 | 5 | `Brain.marketPrice` c5 |
| exchange | multisell | 6 | 0 | 9 | `Brain.tripChoose` c1, `multisellTrip.chooses` r1, `multisellTrip.entry` c1, `multisellTrip.hop` r1, `multisellTrip.inventory` c1, `multisellTrip.link` c1, `multisellTrip.message` c1, `multisellTrip.page` c1, `multisellTrip.sent` c1, `multisellTrip.start` c1, `multisellTrip.step` r4, `multisellTrip.waiting` c1 |
| exchange | shop | 0 | 4 | 6 | `Brain.carried` c3, `Brain.floor` c3, `want.buyRow` w2, `want.tier` w2 |
| exchange | store | 0 | 0 | 1 | `Brain.freeCrystals` c1 |
| exchange | visit | 13 | 0 | 10 | `Brain.approach` c1, `Brain.pickVisit` c1, `npcVisit.active` c6, `npcVisit.npcID` r2, `npcVisit.obj` r8, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| exchange | walker | 0 | 0 | 1 | `walker.talking` c1 |
| exchange | weight | 0 | 0 | 1 | `Brain.loadFits` c1 |
| farm | combat | 0 | 0 | 3 | `Brain.attackers` c1, `Brain.fight` c1, `Brain.mayFight` c1 |
| farm | death | 0 | 0 | 1 | `Brain.deathShuns` c1 |
| farm | kernel | 0 | 0 | 1 | `Brain.toggle` c1 |
| farm | party | 0 | 0 | 2 | `Brain.gathering` c2 |
| farm | pvp | 1 | 0 | 1 | `Brain.duel` c1, `Duel.Phase` r1 |
| farm | restraint | 0 | 0 | 2 | `Brain.restrained` c2 |
| farm | servitor | 0 | 0 | 2 | `Brain.freshPull` c1, `Brain.upkeepBlocks` c1 |
| farm | spots | 5 | 4 | 2 | `Brain.moveOn` c1, `spotVisit.arrived` r1, `spotVisit.farming` c1, `spotVisit.idleSeen` r1 w1, `spotVisit.idleSince` r2 w3, `spotVisit.idx` r1 |
| finisher | gear | 0 | 0 | 1 | `Brain.reported` c1 |
| finisher | kernel | 1 | 0 | 0 | `stepState.player` r1 |
| finisher | pvp | 0 | 0 | 2 | `Brain.skillData` c1, `Brain.spiritshotCharged` c1 |
| finisher | rotation | 0 | 0 | 1 | `Brain.tryStep` c1 |
| follow | command | 0 | 0 | 1 | `Brain.followed` c1 |
| follow | kernel | 3 | 3 | 2 | `Brain.between` c1, `Brain.toggle` c1, `alarm.armed` w1, `alarm.at` r3 w2 |
| follow | party | 0 | 0 | 2 | `Brain.partyTrip` c1, `Brain.townErrand` c1 |
| follow | walker | 0 | 0 | 3 | `Brain.goTo` c1, `Brain.walker` c1, `walker.inSCC` c1 |
| gear | arrows | 0 | 0 | 3 | `Brain.armedBow` c1, `Brain.bowWaits` c1, `Brain.unarmedBow` c1 |
| gear | clan | 2 | 0 | 3 | `Brain.memberActive` c1, `Brain.memberMaterials` c1, `Brain.memberShotGrades` c1, `memberState.inHold` r1, `memberState.wired` r1 |
| gear | escape | 0 | 0 | 1 | `Brain.tripStart` c1 |
| gear | exchange | 2 | 0 | 1 | `Brain.merchantGoal` c1, `exchangeErrand.refused` r2 |
| gear | kernel | 0 | 4 | 3 | `Brain.build` c3, `buildKey.class` w1, `buildKey.level` w1, `buildKey.role` w1, `buildKey.servitorLines` w1 |
| gear | market | 4 | 0 | 8 | `Brain.pieceCost` c1, `Brain.piecePrice` c2, `Brain.pieceSpend` c1, `Brain.planPieces` c2, `Brain.shopGoal` c1, `Brain.shopPlan` c1, `marketBook.items` r2, `marketBook.prices` r2 |
| gear | multisell | 0 | 0 | 1 | `Brain.multisellTown` c1 |
| gear | party | 0 | 0 | 1 | `Brain.adena` c1 |
| gear | pvp | 0 | 1 | 3 | `Brain.gearPvP` c2, `gearModel.delta` c1, `gearPvP.values` w1 |
| gear | shadow | 0 | 0 | 4 | `Brain.isShadow` c1, `Brain.keptOverShadow` c1, `Brain.keptWeapon` c1, `Brain.shadowToWear` c1 |
| gear | shop | 1 | 0 | 11 | `Brain.carried` c3, `Brain.floor` c4, `Brain.hold` c3, `Brain.reaches` c1, `shopVisit.v` r1 |
| gear | shots | 0 | 0 | 5 | `Brain.shotIn` c4, `Brain.shotValues` c1 |
| gear | spots | 1 | 0 | 3 | `Brain.locate` c1, `spotVisit.atSpot` c1, `spotVisit.farming` c1, `spotVisit.idx` r1 |
| gear | status | 0 | 0 | 1 | `Brain.travelTowns` c1 |
| gear | strand | 0 | 0 | 2 | `Brain.wayBack` c2 |
| gear | supplytrip | 8 | 4 | 2 | `supplyTrip.active` c1, `supplyTrip.escapeAt` r1 w1, `supplyTrip.gate` r1 w1, `supplyTrip.goal` r6, `supplyTrip.teleported` c1, `supplyTrip.town` w1, `supplyTrip.walk` w1 |
| gear | townprep | 0 | 0 | 1 | `Brain.preparing` c1 |
| gear | travel | 2 | 1 | 1 | `Brain.planPath` c1, `travelTrip.onward` r2 w1 |
| gear | usemeter | 2 | 0 | 0 | `useMeter.fought` r1, `useMeter.minutes` r1 |
| gear | valuables | 0 | 0 | 2 | `Brain.ownHold` c1, `Brain.valuableUnworn` c1 |
| gear | visit | 0 | 0 | 1 | `npcVisit.active` c1 |
| gear | warehouse | 20 | 5 | 4 | `Brain.startPrivate` c2, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r1 w1, `WarehouseStatus.Contents` r3, `WarehouseStatus.Known` r6, `privateQueue.ahead` c1, `warehouseErrand.openDue` c1, `warehouseErrand.private` r7 w1, `warehouseErrand.queue` r1, `warehouseErrand.retryAt` r1, `warehouseErrand.running` r1 |
| gear | weight | 0 | 0 | 4 | `Brain.gearFits` c1, `Brain.loadFits` c2, `Brain.overGrade` c1 |
| handover | clan | 0 | 0 | 2 | `Brain.memberActive` c1, `Brain.recipeScrolls` c1 |
| handover | customersale | 0 | 0 | 3 | `Brain.buysItem` c1, `Brain.postItemSale` c1, `Brain.ruleItemBuy` c1 |
| handover | demand | 0 | 0 | 1 | `Brain.wantSaleOver` c1 |
| handover | giveup | 0 | 0 | 3 | `Brain.giveUp` c3 |
| handover | market | 0 | 0 | 6 | `Brain.boardWorkshop` c1, `Brain.chainStock` c1, `Brain.readBoard` c3, `Brain.workshopNeed` c1 |
| handover | party | 0 | 0 | 6 | `Brain.craftAsideDone` c1, `Brain.craftAsideStands` c1, `Brain.craftHandStep` c1, `Brain.craftTakeStep` c1, `Brain.postCraftHandover` c1, `Brain.takesCraft` c1 |
| handover | project | 6 | 0 | 6 | `Brain.projectComplete` c1, `Brain.projectOrderable` c1, `Brain.projectScroll` c2, `Brain.projectsOn` c2, `projectBook.open` r6 |
| handover | scrollsale | 0 | 0 | 3 | `Brain.buysScroll` c1, `Brain.handoverOrder` c1, `Brain.postScrollSale` c1 |
| handover | shop | 0 | 0 | 5 | `Brain.carried` c4, `Brain.floor` c1 |
| handover | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| handover | store | 1 | 0 | 2 | `Brain.endSession` c1, `storeState.active` c1, `storeState.step` r1 |
| handover | trade | 0 | 0 | 2 | `Brain.inTradeRange` c2 |
| handover | walker | 0 | 0 | 2 | `Brain.goTo` c2 |
| handover | workshop | 4 | 0 | 5 | `Brain.learnable` c2, `Brain.workshops` c2, `sessionSelector.forceWorkshop` c1, `workshopCycle.refused` r1, `workshopCycle.sessions` r1, `workshopCycle.step` r1, `workshopCycle.town` r1 |
| hunt | craft | 0 | 0 | 1 | `Brain.craftStock` c1 |
| hunt | demand | 1 | 0 | 2 | `Brain.demandSettings` c1, `Brain.demandWants` c1, `DemandSettings.Weight` r1 |
| hunt | earn | 0 | 0 | 2 | `Brain.killTime` c2 |
| hunt | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| hunt | market | 0 | 0 | 1 | `Brain.recipeWorth` c1 |
| hunt | party | 0 | 0 | 2 | `Brain.shareLevel` c2 |
| hunt | project | 1 | 0 | 0 | `projectSession.hunt` r1 |
| hunt | spots | 10 | 4 | 1 | `Brain.spotWorthAt` c1, `mobWorth.level` r2 w2, `mobWorth.v` r2 w2, `spotCand.i` r2, `spotWorth.drop` r1, `spotWorth.n` r2, `spotWorth.spoil` r1 |
| hunt | warehouse | 4 | 0 | 0 | `WarehouseStatus.Contents` r2, `warehouseErrand.private` r2 |
| hunt | workshop | 0 | 6 | 7 | `Brain.shotWithoutCrystal` c1, `Brain.workshopGear` c2, `Brain.workshopInput` c2, `Brain.workshops` c2, `workshopCycle.hunt` w1, `workshopCycle.targets` w1, `workshopKey.common` w1, `workshopKey.commonLevel` w1, `workshopKey.dwarven` w1, `workshopKey.dwarvenLevel` w1 |
| inspect | craft | 0 | 0 | 1 | `Brain.craftStock` c1 |
| inspect | hunt | 0 | 0 | 2 | `Brain.huntTargets` c1, `Brain.huntWants` c1 |
| inspect | kernel | 2 | 0 | 1 | `Brain.send` c1, `logoutState.pending` r1, `logoutState.requested` r1 |
| inspect | market | 0 | 0 | 2 | `Brain.recipeWorth` c1, `marketVisit.active` c1 |
| inspect | project | 5 | 0 | 6 | `Brain.projectCarried` c1, `Brain.projectCovers` c1, `Brain.projectInput` c1, `Brain.projectScroll` c1, `Brain.projectStored` c1, `Brain.projectsOn` c1, `projectBook.open` r5 |
| inspect | shadow | 0 | 0 | 1 | `Brain.shadowInspection` c1 |
| inspect | shop | 1 | 0 | 0 | `shopVisit.v` r1 |
| inspect | store | 15 | 0 | 2 | `Brain.buyNeeds` c1, `manufactureSession.fees` r1, `manufactureSession.orders` r1, `storeState.active` c1, `storeState.adenaAtOpen` r1, `storeState.bought` r1, `storeState.craft` r2, `storeState.kind` r3, `storeState.products` r1, `storeState.productsSold` r1, `storeState.sold` r1, `storeState.spent` r1, `storeState.step` r2 |
| inspect | valuables | 10 | 0 | 0 | `valuableEntry.ask` r1, `valuableEntry.carried` r1, `valuableEntry.released` r1, `valuableEntry.rounds` r1, `valuableEntry.stored` r1, `valuableKey.enchant` r1, `valuableKey.template` r1, `valuables.entries` r3 |
| inspect | visit | 0 | 0 | 1 | `npcVisit.active` c1 |
| inspect | warehouse | 2 | 0 | 0 | `WarehouseStatus.Contents` r1, `warehouseErrand.private` r1 |
| inspect | workshop | 0 | 0 | 5 | `Brain.bookRoom` c1, `Brain.workshopFarms` c1, `Brain.workshopGear` c1, `Brain.workshopInput` c1, `Brain.workshops` c1 |
| kernel | buffpotion | 0 | 0 | 1 | `Brain.ruleBuffPotion` c1 |
| kernel | cast | 1 | 0 | 0 | `unseenState.id` r1 |
| kernel | channel | 0 | 0 | 1 | `Brain.ruleChannel` c1 |
| kernel | chat | 0 | 1 | 3 | `Brain.chatSent` c1, `Brain.ruleChat` c2, `chatReply.alarm` w1 |
| kernel | clan | 0 | 0 | 2 | `Brain.ruleMember` c1, `Brain.wireMember` c1 |
| kernel | classchange | 0 | 0 | 3 | `Brain.classPage` c1, `Brain.ruleClassChange` c1, `classVisit.sent` c1 |
| kernel | combat | 0 | 0 | 21 | `Brain.attackers` c3, `Brain.attempt` c2, `Brain.castRefused` c1, `Brain.disengage` c1, `Brain.fight` c4, `Brain.landed` c2, `Brain.mayFight` c2, `Brain.mayFlee` c1, `Brain.ruleOutnumbered` c1, `Brain.standCaster` c1, `Brain.turnAround` c2, `Brain.unfought` c1 |
| kernel | command | 2 | 3 | 9 | `Brain.applyStanding` c1, `Brain.assisted` c1, `Brain.command` c1, `Brain.heard` c1, `Brain.obey` c1, `Brain.resolveOrder` c1, `Brain.ruleCommand` c2, `Brain.ruleStay` c1, `orders.reply` r1 w1, `orders.withdraw` r1 w2 |
| kernel | corpse | 0 | 0 | 5 | `Brain.corpseEvent` c4, `Brain.ruleCorpse` c1 |
| kernel | craft | 0 | 0 | 7 | `Brain.craftEvent` c2, `Brain.craftSent` c1, `Brain.releaseCraftBoard` c1, `Brain.ruleAnnounce` c1, `Brain.ruleCraft` c1, `crafterCycle.resumeFrom` c1 |
| kernel | crystal | 0 | 0 | 3 | `Brain.crystallizeEvent` c1, `Brain.noteShopGear` c2 |
| kernel | death | 1 | 2 | 12 | `Brain.deathLog` c1, `Brain.enteredDeadEvent` c1, `Brain.leaderEvent` c1, `Brain.penaltyLog` c1, `Brain.recordDeath` c1, `Brain.restartLog` c1, `Brain.restartReason` c1, `Brain.ruleLeader` c1, `Brain.ruleRecover` c1, `Brain.standDieCheck` c1, `deathTrail.observe` c1, `deathTrail.ruled` c1, `leaderWatch.escapeAt` w1, `leaderWatch.scrollAt` w1, `leaderWatch.teleported` r1 |
| kernel | decodeskip | 3 | 0 | 2 | `Brain.skipped` c2, `burstSkip.count` r1, `burstSkip.err` r1, `burstSkip.length` r1 |
| kernel | demand | 0 | 0 | 1 | `Brain.demandTick` c1 |
| kernel | dyes | 0 | 0 | 7 | `Brain.dyeAnswered` c1, `Brain.dyeList` c1, `Brain.dyePage` c1, `Brain.dyeRefused` c1, `Brain.dyeSettled` c1, `Brain.ruleDyes` c1, `dyeVisit.sent` c1 |
| kernel | earn | 0 | 0 | 1 | `Brain.earnEvent` c1 |
| kernel | enchant | 0 | 0 | 4 | `Brain.enchantChosen` c1, `Brain.enchantResult` c1, `Brain.ruleEnchant` c1, `enchantState.sent` c1 |
| kernel | exchange | 0 | 1 | 7 | `Brain.exchangeInventory` c1, `Brain.exchangeListPage` c1, `Brain.exchangeMessage` c1, `Brain.exchangePage` c1, `Brain.exchangeTeleported` c1, `Brain.ruleExchange` c1, `exchangeErrand.sent` c1, `exchangeErrand.shunned` w1 |
| kernel | farm | 0 | 0 | 1 | `Brain.ruleFarm` c1 |
| kernel | follow | 0 | 2 | 2 | `Brain.ruleFollow` c1, `Brain.wakeBy` c1, `followState.alarm` w1, `followState.runToggledAt` w1 |
| kernel | gear | 1 | 0 | 5 | `Brain.gearItem` c1, `Brain.ruleGear` c1, `Brain.supplyTeleported` c1, `Brain.worn` c1, `gearItem.tmpl` r1, `gearState.sent` c1 |
| kernel | handover | 0 | 0 | 3 | `Brain.handoverEvent` c1, `Brain.ruleHandover` c1, `Brain.ruleHandoverStore` c1 |
| kernel | inspect | 0 | 0 | 3 | `Brain.answerInspect` c2, `Brain.inspectWake` c1 |
| kernel | items | 0 | 0 | 2 | `Brain.drinkPotion` c2 |
| kernel | loot | 0 | 0 | 8 | `Brain.lootEvent` c5, `Brain.lootQueued` c1, `Brain.ruleLoot` c1, `lootQueue.sent` c1 |
| kernel | lootslots | 0 | 0 | 2 | `Brain.lootFailed` c1, `Brain.lootRefused` c1 |
| kernel | market | 0 | 1 | 12 | `Brain.chainTick` c1, `Brain.listingsTick` c1, `Brain.marketEvent` c3, `Brain.orderEvent` c3, `Brain.orderSent` c1, `Brain.readListing` c1, `Brain.ruleMarket` c1, `marketVisit.cooled` w1, `marketVisit.sent` c1 |
| kernel | newbie | 0 | 1 | 3 | `Brain.newbiePage` c1, `Brain.ruleNewbie` c1, `newbieVisit.sent` c1, `newbieVisit.shunned` w1 |
| kernel | outcome | 0 | 0 | 2 | `Brain.stayEvent` c1, `Brain.stayPause` c1 |
| kernel | party | 0 | 4 | 37 | `Brain.answerRoomInvite` c1, `Brain.buffLapseEvent` c1, `Brain.bufferStays` c1, `Brain.carryTick` c1, `Brain.craftGiveEvent` c1, `Brain.defendTarget` c1, `Brain.endJoinTrip` c1, `Brain.fareEvent` c1, `Brain.headBackTick` c1, `Brain.inBotParty` c1, `Brain.keeperTick` c1, `Brain.mateHit` c2, `Brain.partyClaimEvent` c1, `Brain.partyEndEvent` c1, `Brain.partyLeadEvent` c1, `Brain.partyStrandTick` c1, `Brain.partyTripEvent` c1, `Brain.playerTownTick` c1, `Brain.purseTick` c1, `Brain.releasePartyClaim` c1, `Brain.reweighSpot` c1, `Brain.roomEvent` c1, `Brain.roomSent` c1, `Brain.ruleBuffReach` c1, `Brain.ruleCombatRebuff` c1, `Brain.ruleCraftGive` c1, `Brain.ruleFare` c1, `Brain.ruleParty` c1, `Brain.rulePull` c1, `Brain.ruleRooms` c1, `Brain.slotAnswer` c1, `Brain.slotPartyEvent` c1, `Brain.spotJoinEvent` c1, `Brain.strandLeft` c1, `Brain.tidyPartyClaim` c1, `Brain.tripToBotLeader` c1, `defendPlan.alarm` w1, `partyLead.heard` w1, `partyLead.retry` w1, `roomVolunteer.retry` w1 |
| kernel | project | 0 | 0 | 1 | `Brain.projectTick` c1 |
| kernel | pvp | 5 | 6 | 39 | `Brain.arenaTeleported` c1, `Brain.castCool` c1, `Brain.challengeSent` c1, `Brain.cureSent` c1, `Brain.edgeCross` c1, `Brain.fightSent` c1, `Brain.firstSummon` c1, `Brain.guardSent` c1, `Brain.immobile` c1, `Brain.inDuel` c1, `Brain.inOlympiad` c1, `Brain.interruptSent` c1, `Brain.interruptsDue` c1, `Brain.karmaEvent` c1, `Brain.karmaLine` c1, `Brain.karmaTick` c1, `Brain.monsterOnly` c1, `Brain.olympiadPage` c1, `Brain.olympiadSent` c1, `Brain.peels` c1, `Brain.pvpEvent` c1, `Brain.pvpFoe` c1, `Brain.ruleArena` c1, `Brain.ruleArenaFight` c1, `Brain.ruleArenaLeave` c1, `Brain.ruleChallenge` c1, `Brain.ruleDuel` c1, `Brain.ruleGuard` c1, `Brain.ruleHunt` c1, `Brain.ruleOlympiad` c1, `Brain.ruleOlympiadEntry` c1, `Brain.ruleOlympiadWait` c1, `Brain.rulePartyBuff` c1, `Brain.rulePartyFight` c1, `Brain.ruleSiege` c1, `Brain.ruleSiegeFight` c1, `Brain.ruleSiegeLeave` c1, `Brain.siegeSent` c1, `Brain.siegeTeleported` c1, `Duel.Challenged` r1, `Duel.Phase` r1, `Duel.Result` r1 w1, `Opponent.Archetype` r1, `findState.held` w1, `karmaState.avoid` w1, `pvpWorld.asked` w1, `pvpWorld.duel` w1, `pvpWorld.find` w1, `pvpWorld.opponents` r1 |
| kernel | raise | 0 | 0 | 6 | `Brain.offerAnswered` c1, `Brain.raiseProposed` c1, `Brain.raiseSent` c2, `Brain.resurrectedLog` c1, `Brain.ruleRaise` c1 |
| kernel | reagents | 0 | 0 | 1 | `Brain.castReady` c1 |
| kernel | recipe | 0 | 0 | 4 | `Brain.recipeEvent` c2, `Brain.ruleRecipe` c1, `recipeLearn.sent` c1 |
| kernel | rest | 0 | 0 | 6 | `Brain.inRestGap` c1, `Brain.leaderStands` c1, `Brain.partyCarries` c1, `Brain.restLevels` c2, `Brain.winsByPlainHit` c1 |
| kernel | restraint | 0 | 0 | 4 | `Brain.restrained` c4 |
| kernel | rotation | 3 | 0 | 12 | `Brain.forgetOnce` c2, `Brain.forgetSide` c2, `Brain.isToggle` c1, `Brain.onceCast` c1, `Brain.sitDown` c2, `Brain.sustain` c2, `Brain.sustaining` c2, `onceRecord.skills` r1, `onceRecord.target` r2 |
| kernel | servitor | 0 | 0 | 11 | `Brain.petEvent` c1, `Brain.ruleServitor` c1, `Brain.ruleSummon` c1, `Brain.servitorBuffCanceled` c1, `Brain.servitorBuffStarted` c1, `Brain.servitorDied` c1, `Brain.servitorRefused` c1, `Brain.servitorSent` c1, `Brain.servitorStop` c1, `Brain.summonGate` c1, `Brain.upkeepSent` c1 |
| kernel | sevensigns | 0 | 2 | 6 | `Brain.ruleSigns` c1, `Brain.signsInventory` c1, `Brain.signsList` c1, `Brain.signsMessage` c1, `Brain.signsPage` c1, `signsErrand.refused` w1, `signsErrand.sent` c1, `signsErrand.shunned` w1 |
| kernel | shadow | 0 | 1 | 8 | `Brain.ruleShadow` c1, `Brain.shadowInventory` c1, `Brain.shadowList` c1, `Brain.shadowMessage` c1, `Brain.shadowPage` c1, `Brain.shadowSeen` c1, `Brain.shadowTeleported` c1, `shadowErrand.sent` c1, `shadowErrand.shunned` w1 |
| kernel | shop | 0 | 1 | 5 | `Brain.ruleShop` c1, `Brain.shopEvent` c2, `shopVisit.sent` c1, `shopVisit.shunned` w1, `shopVisit.teleported` c1 |
| kernel | shots | 0 | 3 | 1 | `Brain.ruleShots` c1, `shotAsk.at` w2, `shotAsk.on` w1 |
| kernel | spoil | 0 | 0 | 5 | `Brain.ruleSweep` c1, `Brain.spoilEvent` c3, `Brain.spoilable` c1 |
| kernel | spots | 0 | 2 | 3 | `Brain.diedAtSpot` c1, `Brain.leaveSpot` c1, `Brain.ruleSpot` c1, `spotVisit.arrived` w1, `spotVisit.avoid` w1 |
| kernel | status | 0 | 0 | 2 | `Brain.publishStatus` c2 |
| kernel | store | 0 | 1 | 13 | `Brain.buyInventory` c1, `Brain.buyManageList` c1, `Brain.closeStore` c1, `Brain.leaveMarket` c1, `Brain.ruleStore` c2, `Brain.storeManageList` c1, `Brain.storeSent` c1, `Brain.storeThreat` c1, `Brain.workshopManageList` c1, `Brain.workshopOrder` c1, `storeState.active` c2, `storeState.stoodAt` w1 |
| kernel | supplytrip | 0 | 0 | 5 | `Brain.escaping` c1, `Brain.ruleEscape` c1, `Brain.ruleSupply` c1, `supplyTrip.active` c1, `supplyTrip.sent` c1 |
| kernel | support | 3 | 1 | 9 | `Brain.assistTarget` c1, `Brain.buffSent` c1, `Brain.castOn` c1, `Brain.heal` c1, `Brain.leaderHit` c2, `Brain.ruleAssist` c1, `Brain.ruleHeal` c1, `Brain.ruleRebuff` c1, `assistPlan.alarm` w1, `assistPlan.seen` r1, `assistPlan.target` r2 |
| kernel | town | 0 | 0 | 1 | `Brain.idleCenter` c1 |
| kernel | townprep | 0 | 0 | 3 | `Brain.armPrep` c2, `Brain.townArrival` c1 |
| kernel | trade | 0 | 0 | 2 | `Brain.ruleTrade` c1, `Brain.tradeSent` c1 |
| kernel | trainer | 0 | 2 | 4 | `Brain.ruleTrain` c1, `Brain.trainEvent` c2, `trainerVisit.sent` c1, `trainerVisit.shunned` w1, `trainerVisit.walkShunned` w1 |
| kernel | travel | 2 | 1 | 4 | `Brain.ruleTravel` c1, `Brain.tripPage` c1, `Brain.tripTeleported` c1, `travelTrip.sent` c1, `travelTrip.shunned` w1, `travelTrip.step` r1, `travelTrip.v` r1 |
| kernel | usemeter | 0 | 1 | 1 | `Brain.meterEvent` c1, `useMeter.fighting` w1 |
| kernel | valuables | 0 | 0 | 6 | `Brain.endStaleRound` c1, `Brain.inviteEvent` c1, `Brain.ruleValuables` c1, `Brain.syncValuables` c1, `Brain.valuableSaleEvent` c1, `Brain.wireValuables` c1 |
| kernel | visit | 0 | 0 | 1 | `npcVisit.active` c1 |
| kernel | walker | 5 | 1 | 15 | `Brain.goTo` c3, `Brain.meterSegment` c1, `Brain.observeWalk` c1, `Brain.spendWalkWake` c1, `Brain.walkWake` c1, `Brain.walker` c2, `walker.asked` w1, `walker.dest` r2, `walker.inSCC` c2, `walker.nav` r1, `walker.open` c2, `walker.purpose` r1, `walker.segmentOK` c1, `walker.sent` c1, `walker.status` r1 |
| kernel | warehouse | 0 | 1 | 6 | `Brain.ruleWarehouse` c1, `Brain.warehouseEvent` c4, `warehouseErrand.sent` c1, `warehouseErrand.shunned` w1 |
| kernel | weight | 0 | 0 | 2 | `Brain.ruleOverweight` c1, `Brain.ruleOverweightHold` c1 |
| kernel | whispers | 0 | 0 | 2 | `whisperQueue.spendWake` c1, `whisperQueue.wakeAt` c1 |
| kernel | workshop | 0 | 1 | 3 | `Brain.ruleWorkshop` c1, `Brain.wireWorkshop` c1, `Brain.workshops` c1, `workshopCycle.craftHold` w1 |
| ledger | arrows | 0 | 0 | 1 | `Brain.arrowWants` c1 |
| ledger | enchant | 2 | 4 | 0 | `enchantScroll.grade` r1 w2, `enchantScroll.weapon` r1 w2 |
| ledger | exchange | 2 | 0 | 1 | `Brain.plannedExchange` c1, `exchangeOffer.batch` r1, `exchangeOffer.short` r1 |
| ledger | gear | 2 | 0 | 1 | `Brain.gearItem` c1, `gearItem.grade` r2 |
| ledger | shop | 0 | 0 | 2 | `Brain.carried` c1, `Brain.floor` c1 |
| loot | combat | 0 | 0 | 2 | `Brain.attackers` c1, `Brain.unfought` c1 |
| loot | gear | 0 | 0 | 2 | `Brain.beats` c1, `Brain.worn` c1 |
| loot | kernel | 0 | 0 | 2 | `Brain.reactDelay` c1, `Brain.toggle` c1 |
| loot | lootslots | 0 | 0 | 5 | `Brain.bagFills` c1, `Brain.slotsFit` c2, `lootQueue.groundPaused` c1, `lootQueue.missed` c1 |
| loot | party | 0 | 0 | 5 | `Brain.keepForKeeper` c1, `Brain.keeperFits` c1, `Brain.keeperTakes` c1, `Brain.keptForKeeper` c1, `Brain.requeueKept` c1 |
| loot | pvp | 1 | 0 | 4 | `Brain.fightKind` c1, `Brain.partyMate` c2, `Brain.partyMateNamed` c1, `pvpWorld.owners` r1 |
| loot | shop | 0 | 0 | 2 | `Brain.keepsItem` c2 |
| loot | usemeter | 0 | 0 | 1 | `Brain.supplyShort` c1 |
| loot | walker | 0 | 0 | 4 | `Brain.goTo` c1, `Brain.walker` c1, `walker.pickUpOpen` c1, `walker.standPoint` c1 |
| lootslots | gear | 4 | 0 | 6 | `Brain.gearItem` c3, `Brain.pieceScore` c1, `Brain.upgrade` c2, `gearItem.part` r4 |
| lootslots | loot | 13 | 6 | 2 | `lootQueue.clicked` r2, `lootQueue.full` r3 w2, `lootQueue.items` r2, `lootQueue.misses` r1 w2, `lootQueue.own` r2, `lootQueue.pauseUntil` r1 w1, `lootQueue.pending` r1 w1, `lootQueue.picked` r1, `lootQueue.skip` c2 |
| lootslots | store | 1 | 0 | 0 | `storeState.stoodAt` r1 |
| market | chain | 0 | 0 | 1 | `Brain.chainPending` c1 |
| market | craft | 0 | 0 | 1 | `Brain.craftStock` c1 |
| market | exchange | 4 | 0 | 8 | `Brain.dualsOn` c1, `Brain.exchangeOffer` c3, `Brain.viaExchange` c3, `exchangeOffer.cost` r2, `exchangeOffer.fromStores` c1, `exchangeOffer.spend` r2 |
| market | gear | 2 | 0 | 12 | `Brain.gearClass` c1, `Brain.gearGoal` c5, `Brain.gearGrade` c1, `Brain.gearItem` c3, `Brain.gearPlan` c1, `Brain.worn` c1, `gearItem.kind` r1, `gearItem.part` r1 |
| market | giveup | 0 | 0 | 10 | `Brain.giveUp` c10 |
| market | kernel | 0 | 0 | 12 | `Brain.between` c1, `Brain.toggle` c1, `holds.held` c8, `holds.prune` c1, `holds.set` c1 |
| market | ledger | 0 | 0 | 1 | `Brain.sourcePieces` c1 |
| market | project | 11 | 1 | 9 | `Brain.endProject` c1, `Brain.projectKeepSet` c1, `Brain.projectLacks` c1, `Brain.projectShare` c2, `Brain.projectWorkshopOrder` c1, `Brain.projectsOn` c1, `Brain.recipeBook` c1, `Brain.unsaved` c1, `projectBook.open` r6, `projectSession.carriedAt` r1, `projectSession.due` w1, `projectSession.hunt` r2, `projectSession.lacks` r1, `projectSession.more` r1 |
| market | pvp | 0 | 0 | 1 | `Brain.cpShort` c1 |
| market | reagents | 0 | 0 | 1 | `Brain.cubicWants` c1 |
| market | shop | 15 | 17 | 33 | `Brain.carried` c18, `Brain.floor` c7, `Brain.junk` c4, `Brain.reserve` c4, `shopVisit.v` r5, `want.buyRow` w8, `want.most` r2 w1, `want.tier` r8 w8 |
| market | shots | 0 | 0 | 2 | `Brain.shotWeapons` c1, `Brain.shotsFor` c1 |
| market | usemeter | 4 | 0 | 2 | `Brain.refills` c1, `Brain.supplies` c1, `supply.count` r2, `supply.item` r2 |
| market | visit | 25 | 9 | 7 | `Brain.closeIn` c1, `Brain.walkTo` c1, `npcVisit.active` c5, `npcVisit.at` r2 w3, `npcVisit.obj` r22 w5, `npcVisit.why` r1 w1 |
| market | warehouse | 4 | 2 | 0 | `WarehouseStatus.Contents` r2, `WarehouseStatus.Known` r2, `warehouseErrand.private` w2 |
| market | workshop | 0 | 3 | 8 | `Brain.bookRoom` c1, `Brain.shotWithoutCrystal` c1, `Brain.workshopGear` c1, `Brain.workshopInput` c1, `Brain.workshopShot` c2, `Brain.workshops` c2, `workshopCycle.buys` w3 |
| multisell | command | 1 | 0 | 0 | `orders.follow` r1 |
| multisell | craft | 0 | 0 | 1 | `Brain.carriedLoose` c1 |
| multisell | exchange | 5 | 0 | 1 | `Brain.exchangeReady` c1, `exchangeErrand.restUntil` r1, `exchangeErrand.shunned` r1, `exchangeErrand.v` r1, `exchangeOffer.spend` r1, `exchangeOffer.src` r1 |
| multisell | gear | 0 | 0 | 2 | `Brain.tripTown` c1, `Brain.worn` c1 |
| multisell | kernel | 0 | 0 | 2 | `holds.held` c2 |
| multisell | party | 0 | 0 | 1 | `Brain.inBotParty` c1 |
| multisell | shadow | 5 | 0 | 2 | `Brain.rental` c1, `Brain.shadowsHeld` c1, `shadowErrand.restUntil` r1, `shadowErrand.shunned` r1, `shadowErrand.v` r1, `shadowOffer.price` r1, `shadowOffer.src` r1 |
| multisell | shop | 0 | 0 | 2 | `Brain.carried` c1, `Brain.floor` c1 |
| multisell | visit | 0 | 0 | 3 | `Brain.pickVisit` c1, `npcVisit.active` c2 |
| newbie | giveup | 0 | 0 | 2 | `Brain.giveUp` c2 |
| newbie | kernel | 0 | 0 | 2 | `holds.held` c1, `holds.set` c1 |
| newbie | visit | 7 | 5 | 8 | `Brain.approach` c1, `Brain.nearestNPC` c1, `npcVisit.active` c4, `npcVisit.at` w2, `npcVisit.npcID` r1 w2, `npcVisit.obj` r4 w1, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.why` r1 |
| outcome | danger | 0 | 0 | 1 | `Brain.packFight` c1 |
| outcome | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| outcome | party | 0 | 0 | 1 | `Brain.partyCrew` c1 |
| outcome | servitor | 0 | 0 | 2 | `Brain.spotMargin` c2 |
| outcome | shop | 0 | 0 | 2 | `Brain.carried` c2 |
| outcome | spots | 6 | 0 | 0 | `spotVisit.beside` r1, `spotVisit.earning` r1, `spotVisit.idx` r3, `spotVisit.lower` r1 |
| outcome | usemeter | 2 | 0 | 0 | `useMeter.fought` r2 |
| party | chat | 0 | 0 | 1 | `chatLog.joinAllows` c1 |
| party | classchange | 4 | 4 | 0 | `classVisit.asked` w1, `classVisit.menu` w1, `classVisit.v` r4 w2 |
| party | combat | 0 | 0 | 7 | `Brain.attackers` c1, `Brain.castPending` c2, `Brain.fight` c1, `Brain.mayFight` c3 |
| party | command | 9 | 8 | 3 | `Brain.followed` c2, `Brain.ruleCommand` c1, `orders.assist` r2, `orders.follow` r1, `orders.reply` r2 w3, `orders.stay` r2, `orders.withdraw` r2 w5 |
| party | danger | 0 | 0 | 2 | `Brain.packFight` c1, `Brain.packOdds` c1 |
| party | death | 20 | 1 | 1 | `Brain.deathShuns` c1, `leaderWatch.broke` r2 w1, `leaderWatch.home` r1, `leaderWatch.id` r3, `leaderWatch.landing` r1, `leaderWatch.lost` r5, `leaderWatch.refused` r1, `leaderWatch.scrollAt` r2, `leaderWatch.seen` r2, `leaderWatch.teleported` r3 |
| party | demand | 0 | 0 | 3 | `Brain.huntHolds` c1, `Brain.huntReceiver` c1, `Brain.partyHunt` c1 |
| party | dyes | 4 | 1 | 1 | `dyeVisit.end` c1, `dyeVisit.v` r4 w1 |
| party | earn | 1 | 0 | 0 | `earnWindow.stuck` r1 |
| party | enchant | 0 | 0 | 2 | `Brain.inTown` c2 |
| party | exchange | 1 | 1 | 1 | `exchangeErrand.end` c1, `exchangeErrand.v` r1 w1 |
| party | follow | 7 | 0 | 6 | `Brain.leader` c1, `Brain.wakeBy` c5, `followState.anchor` r1, `followState.anchored` r1, `followState.leader` r1, `followState.stuck` r1, `followState.traveling` r1, `leaderView.pos` r2 |
| party | gear | 1 | 0 | 0 | `gearState.until` r1 |
| party | giveup | 0 | 0 | 10 | `Brain.giveUp` c10 |
| party | handover | 8 | 8 | 1 | `Brain.boardTown` c1, `handoverRun.failed` w1, `handoverRun.handed` w1, `handoverRun.id` w1, `handoverRun.post` r1 w1, `handoverRun.price` w1, `handoverRun.rows` r4 w1, `handoverRun.sale` w1, `handoverRun.sent` w1, `handoverRun.takes` r3 |
| party | hunt | 0 | 0 | 2 | `Brain.huntValues` c1, `Brain.huntValuesBy` c1 |
| party | kernel | 6 | 2 | 34 | `Brain.between` c3, `Brain.buffWeapon` c4, `Brain.build` c7, `Brain.classOf` c1, `Brain.reactDelay` c3, `Brain.toggle` c3, `alarm.armed` w1, `alarm.at` r2 w1, `escapeBreaker.open` c1, `holds.extend` c1, `holds.held` c4, `holds.prune` c4, `holds.set` c3, `rule.name` r3, `rule.stays` r1 |
| party | loot | 4 | 3 | 2 | `Brain.lootFits` c1, `lootQueue.items` r2 w1, `lootQueue.own` r2 w2, `lootQueue.skip` c1 |
| party | market | 1 | 1 | 2 | `Brain.readBoard` c1, `marketVisit.end` c1, `marketVisit.v` r1 w1 |
| party | newbie | 2 | 1 | 0 | `newbieVisit.v` r2 w1 |
| party | pvp | 7 | 0 | 11 | `Brain.duel` c2, `Brain.partyMate` c1, `Brain.partySkillHeld` c1, `Brain.skillData` c2, `Duel.Phase` r2, `arenaTrip.active` c5, `pvpWorld.arena` r5 |
| party | reagents | 0 | 0 | 1 | `Brain.castReady` c1 |
| party | rest | 0 | 0 | 2 | `Brain.restWithheld` c2 |
| party | restraint | 0 | 0 | 1 | `Brain.restrained` c1 |
| party | rotation | 0 | 0 | 2 | `Brain.buffDue` c1, `Brain.buffDueWithin` c1 |
| party | shadow | 1 | 1 | 1 | `shadowErrand.end` c1, `shadowErrand.v` r1 w1 |
| party | shop | 3 | 1 | 5 | `Brain.carried` c4, `shopVisit.teleported` c1, `shopVisit.v` r3 w1 |
| party | shots | 0 | 0 | 1 | `Brain.shotTable` c1 |
| party | spots | 13 | 4 | 10 | `Brain.ashore` c1, `Brain.leaveSpot` c1, `Brain.locate` c3, `navPoint.at` r1, `spotCand.i` r2, `spotVisit.beside` r2, `spotVisit.buffSince` w1, `spotVisit.claimWeight` c1, `spotVisit.earn` r1, `spotVisit.farming` c4, `spotVisit.gatherSince` w1, `spotVisit.held` r2, `spotVisit.idx` r3, `spotVisit.retryAt` r1 w1, `spotVisit.weight` w1, `spotVisit.why` r1 |
| party | status | 0 | 0 | 7 | `Brain.nearestTown` c6, `Brain.travelTowns` c1 |
| party | store | 1 | 0 | 3 | `storeState.active` c3, `storeState.stoodAt` r1 |
| party | strand | 0 | 0 | 5 | `Brain.spotNear` c1, `Brain.wayBack` c4 |
| party | supplytrip | 0 | 0 | 9 | `Brain.onFoot` c3, `Brain.safeToEscape` c1, `supplyTrip.active` c5 |
| party | support | 2 | 4 | 4 | `Brain.kitBuffDue` c1, `Brain.kitRebuff` c1, `Brain.maySupport` c1, `Brain.patients` c1, `assistPlan.seen` r1, `assistPlan.target` r1, `buffKey.skill` w2, `buffKey.target` w2 |
| party | town | 1 | 0 | 1 | `Brain.rotates` c1, `townRota.farm` r1 |
| party | townprep | 1 | 0 | 0 | `townPrep.armed` r1 |
| party | trade | 0 | 0 | 6 | `Brain.inTradeRange` c6 |
| party | trainer | 6 | 2 | 1 | `trainerVisit.npc` r4, `trainerVisit.reset` c1, `trainerVisit.v` r1 w1, `trainerVisit.walk` r1 w1 |
| party | travel | 40 | 20 | 8 | `Brain.planPath` c2, `Brain.planTrip` c1, `Brain.starterTrip` c1, `travelTrip.dest` r2 w1, `travelTrip.end` c4, `travelTrip.endedAt` r4, `travelTrip.fareAt` r3 w2, `travelTrip.fareIdle` r1 w3, `travelTrip.farePaid` r1 w2, `travelTrip.fares` r1 w2, `travelTrip.follow` r5 w3, `travelTrip.gk` w1, `travelTrip.goal` r1, `travelTrip.leaderTownAt` r1 w1, `travelTrip.onward` r1 w1, `travelTrip.price` r4, `travelTrip.regroupUntil` r2 w1, `travelTrip.step` w1, `travelTrip.unpaidUntil` r2 w1, `travelTrip.v` r12 w1 |
| party | usemeter | 1 | 0 | 1 | `Brain.supplyTargets` c1, `supply.item` r1 |
| party | valuables | 2 | 0 | 2 | `Brain.errandRunning` c2, `sessionRound.phase` r2 |
| party | visit | 2 | 2 | 31 | `npcVisit.active` c31, `npcVisit.at` w1, `npcVisit.npcID` w1, `npcVisit.opened` r1, `npcVisit.waitUntil` r1 |
| party | walker | 0 | 0 | 5 | `Brain.goTo` c4, `Brain.standing` c1 |
| party | warehouse | 1 | 1 | 1 | `warehouseErrand.fail` c1, `warehouseErrand.running` r1, `warehouseErrand.v` w1 |
| party | weight | 0 | 0 | 4 | `Brain.loadFits` c4 |
| party | workshop | 2 | 0 | 5 | `Brain.huntOver` c1, `Brain.workshops` c4, `workshopCycle.town` r1, `workshopCycle.until` r1 |
| project | clan | 4 | 1 | 5 | `Brain.memberActive` c4, `Brain.recipeScrolls` c1, `memberState.due` w1, `memberState.project` r4 |
| project | gear | 2 | 2 | 7 | `Brain.beats` c2, `Brain.gearItem` c3, `Brain.nextGrade` c1, `Brain.worn` c1, `gearItem.part` r2, `gearState.ahead` w2 |
| project | handover | 0 | 0 | 4 | `Brain.boardTown` c1, `Brain.dropHandover` c1, `Brain.handoverHanded` c1, `Brain.handoverTarget` c1 |
| project | market | 1 | 0 | 9 | `Brain.boardWorkshop` c1, `Brain.chainNeed` c2, `Brain.chainStock` c2, `Brain.knownWorkshops` c2, `Brain.readBoard` c1, `Brain.workshopNeed` c1, `knownWorkshop.owner` r1 |
| project | shop | 1 | 0 | 5 | `Brain.carried` c4, `Brain.uses` c1, `shopVisit.v` r1 |
| project | spots | 0 | 0 | 1 | `spotVisit.atSpot` c1 |
| project | townprep | 0 | 0 | 1 | `Brain.preparing` c1 |
| project | valuables | 0 | 0 | 1 | `Brain.valuableFees` c1 |
| project | visit | 0 | 0 | 1 | `npcVisit.active` c1 |
| project | warehouse | 21 | 7 | 3 | `Brain.startPrivate` c1, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Deposit` w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r2 w2, `WarehouseStatus.Contents` r2, `WarehouseStatus.Known` r6, `privateQueue.ahead` c1, `warehouseErrand.openDue` c1, `warehouseErrand.private` r6 w1, `warehouseErrand.queue` r1, `warehouseErrand.retryAt` r1, `warehouseErrand.running` r3 |
| pvp | channel | 0 | 0 | 2 | `Brain.channelMate` c2 |
| pvp | classchange | 1 | 0 | 0 | `classVisit.nobleAsked` r1 |
| pvp | combat | 0 | 0 | 29 | `Brain.attackers` c4, `Brain.castPending` c3, `Brain.disengage` c2, `Brain.fight` c6, `Brain.forced` c1, `Brain.mayFight` c12, `Brain.mayFlee` c1 |
| pvp | command | 3 | 0 | 3 | `Brain.assisted` c3, `orders.assist` r1, `orders.follow` r1, `orders.stay` r1 |
| pvp | engage | 5 | 0 | 7 | `Brain.bowEquipped` c4, `Brain.castReach` c3, `reach.rng` r5 |
| pvp | gear | 16 | 2 | 8 | `Brain.rawWorn` c1, `Brain.reported` c1, `Brain.townFare` c1, `gearInputs.key` r1, `gearItem.part` r2, `gearModel.build` r1, `gearModel.buildOf` c1, `gearModel.calib` r1, `gearModel.dressed` c1, `gearModel.in` r1, `gearModel.norm` r1, `gearModel.pvp` r4 w2, `gearModel.value` c2, `outfit.dyes` r1, `outfit.key` c1, `outfit.sets` r1, `outfit.shot` r1, `outfit.w` r2 |
| pvp | giveup | 0 | 0 | 6 | `Brain.giveUp` c6 |
| pvp | items | 0 | 0 | 1 | `Brain.drinkPotion` c1 |
| pvp | kernel | 2 | 2 | 27 | `Brain.between` c1, `Brain.build` c7, `Brain.flee` c1, `Brain.stepState` c4, `Brain.toggle` c7, `Brain.wornKind` c1, `buildKey.class` r1, `holds.held` c3, `holds.prune` c1, `holds.set` c2, `stepState.breaking` w1, `stepState.interrupt` w1, `stepState.peel` r1 |
| pvp | party | 4 | 0 | 7 | `Brain.adena` c2, `Brain.inBotParty` c2, `Brain.leading` c2, `Brain.onErrand` c1, `partyStrand.carried` r4 |
| pvp | reagents | 0 | 0 | 5 | `Brain.castReady` c5 |
| pvp | rotation | 0 | 2 | 7 | `Brain.buffDue` c2, `Brain.sideCasting` c1, `Brain.sitDown` c1, `Brain.tryStep` c3, `sideCast.skill` w1, `sideCast.target` w1 |
| pvp | sevensigns | 0 | 0 | 1 | `Brain.signsMode` c1 |
| pvp | shop | 0 | 0 | 2 | `Brain.carried` c2 |
| pvp | shots | 1 | 0 | 1 | `Brain.shotTable` c1, `shotItem.kind` r1 |
| pvp | spots | 4 | 3 | 9 | `Brain.leaveSpot` c3, `Brain.locate` c2, `Brain.locatePlace` c1, `Brain.navDistance` c1, `spotVisit.arrived` r1, `spotVisit.avoid` w1, `spotVisit.failed` r1 w1, `spotVisit.farming` c2, `spotVisit.idx` r2, `spotVisit.retryAt` w1 |
| pvp | status | 0 | 0 | 2 | `Brain.nearestTown` c2 |
| pvp | strand | 0 | 0 | 1 | `Brain.wayBack` c1 |
| pvp | supplytrip | 0 | 0 | 3 | `Brain.onFoot` c2, `supplyTrip.active` c1 |
| pvp | support | 3 | 4 | 7 | `Brain.assistTarget` c2, `Brain.castOn` c2, `Brain.healSkill` c1, `Brain.patients` c1, `Brain.vitals` c1, `assistPlan.seen` r1, `assistPlan.target` r2, `buffKey.skill` w2, `buffKey.target` w2 |
| pvp | travel | 4 | 1 | 4 | `Brain.planPath` c1, `Brain.ruleTravel` c3, `travelTrip.onward` r2 w1, `travelTrip.v` r2 |
| pvp | usemeter | 2 | 0 | 4 | `Brain.refills` c1, `Brain.soldNear` c1, `Brain.supplies` c1, `Brain.weightCap` c1, `supply.count` r1, `supply.item` r1 |
| pvp | visit | 7 | 0 | 9 | `Brain.approach` c1, `Brain.pickVisit` c1, `npcVisit.active` c5, `npcVisit.obj` r4, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| pvp | walker | 4 | 0 | 15 | `Brain.goTo` c7, `Brain.walker` c4, `walker.lineOpen` c1, `walker.nav` r4, `walker.segmentOK` c2, `walker.sightOpen` c1 |
| raise | combat | 0 | 0 | 3 | `Brain.castPending` c3 |
| raise | kernel | 0 | 0 | 3 | `Brain.build` c2, `Brain.toggle` c1 |
| raise | party | 0 | 0 | 2 | `Brain.partyTrip` c1, `Brain.townErrand` c1 |
| raise | pvp | 0 | 0 | 1 | `Brain.supportAllowed` c1 |
| raise | reagents | 0 | 0 | 1 | `Brain.castReady` c1 |
| raise | shop | 0 | 0 | 2 | `Brain.carried` c2 |
| raise | supplytrip | 0 | 0 | 1 | `Brain.safeToEscape` c1 |
| raise | support | 0 | 0 | 1 | `Brain.castOn` c1 |
| raise | walker | 0 | 0 | 1 | `Brain.goTo` c1 |
| reagents | kernel | 0 | 0 | 2 | `Brain.build` c2 |
| reagents | servitor | 0 | 0 | 1 | `Brain.summonLife` c1 |
| reagents | shop | 0 | 0 | 4 | `Brain.carried` c4 |
| recipe | craft | 0 | 0 | 2 | `Brain.craftLearn` c1, `crafterCycle.bookPending` c1 |
| recipe | workshop | 0 | 0 | 1 | `Brain.workshopLearn` c1 |
| rest | combat | 0 | 0 | 1 | `Brain.knowsAttackSkill` c1 |
| rest | danger | 0 | 0 | 2 | `Brain.fitMargin` c1, `Brain.spotInput` c1 |
| rest | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| rest | party | 0 | 0 | 6 | `Brain.buffsMembers` c1, `Brain.inBotParty` c1, `Brain.leading` c1, `Brain.leadsBotParty` c1, `Brain.partyCrew` c1, `Brain.rebuffCost` c1 |
| rest | spots | 2 | 0 | 0 | `spotVisit.held` r1, `spotVisit.idx` r1 |
| restraint | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| restraint | party | 0 | 0 | 3 | `Brain.buffsMembers` c1, `Brain.inBotParty` c1, `Brain.leading` c1 |
| restraint | pvp | 0 | 0 | 1 | `Brain.selfHealer` c1 |
| rotation | combat | 0 | 0 | 10 | `Brain.attackers` c1, `Brain.castPending` c5, `Brain.exhausted` c1, `Brain.forced` c1, `Brain.mayFight` c2 |
| rotation | command | 0 | 0 | 1 | `Brain.assisted` c1 |
| rotation | engage | 0 | 0 | 2 | `Brain.castReach` c1, `Brain.engageWalk` c1 |
| rotation | finisher | 0 | 0 | 1 | `Brain.finisherCast` c1 |
| rotation | kernel | 0 | 0 | 10 | `Brain.build` c4, `Brain.stepState` c3, `Brain.toggle` c2, `Brain.wornKind` c1 |
| rotation | pvp | 0 | 0 | 7 | `Brain.castInRange` c1, `Brain.immobile` c1, `Brain.longCastHeld` c1, `Brain.skillData` c1, `Brain.stepHeld` c3 |
| rotation | reagents | 0 | 0 | 7 | `Brain.castReady` c7 |
| rotation | restraint | 0 | 0 | 3 | `Brain.restrained` c3 |
| rotation | servitor | 0 | 0 | 1 | `Brain.liveServitor` c1 |
| rotation | support | 1 | 0 | 6 | `Brain.castOn` c6, `assistPlan.target` r1 |
| scrollsale | clan | 0 | 0 | 6 | `Brain.memberActive` c1, `Brain.recipeScrolls` c5 |
| scrollsale | customersale | 0 | 0 | 4 | `Brain.itemBuyers` c1, `Brain.itemSaleOn` c1, `Brain.merchantPays` c1, `Brain.saleItems` c1 |
| scrollsale | escape | 0 | 0 | 1 | `Brain.tripStart` c1 |
| scrollsale | gear | 0 | 0 | 1 | `Brain.townFare` c1 |
| scrollsale | handover | 1 | 7 | 1 | `Brain.boardTown` c1, `handoverRun.failed` w1, `handoverRun.handed` w1, `handoverRun.id` w1, `handoverRun.post` r1 w1, `handoverRun.price` w1, `handoverRun.sale` w1, `handoverRun.sent` w1 |
| scrollsale | market | 0 | 0 | 2 | `Brain.readBoard` c2 |
| scrollsale | party | 0 | 0 | 1 | `Brain.craftAside` c1 |
| scrollsale | project | 0 | 0 | 1 | `Brain.projectScroll` c1 |
| scrollsale | shop | 0 | 0 | 3 | `Brain.carried` c2, `Brain.floor` c1 |
| scrollsale | shots | 0 | 0 | 1 | `Brain.shotTable` c1 |
| scrollsale | workshop | 1 | 0 | 2 | `Brain.learnableBy` c1, `Brain.workshops` c1, `workshopCycle.refused` r1 |
| servitor | combat | 0 | 0 | 7 | `Brain.attackers` c3, `Brain.castPending` c1, `Brain.mayFight` c3 |
| servitor | corpse | 0 | 0 | 1 | `Brain.summonFrom` c1 |
| servitor | kernel | 0 | 0 | 6 | `Brain.build` c6 |
| servitor | pvp | 0 | 0 | 2 | `Brain.skillData` c2 |
| servitor | reagents | 9 | 6 | 2 | `Brain.castReady` c2, `reagent.count` r6 w3, `reagent.item` r3 w3 |
| servitor | rest | 0 | 0 | 1 | `Brain.restWithheld` c1 |
| servitor | restraint | 0 | 0 | 3 | `Brain.restrained` c3 |
| servitor | shop | 0 | 0 | 2 | `Brain.carried` c2 |
| servitor | spots | 1 | 0 | 2 | `Brain.diedAtSpot` c1, `spotVisit.farming` c1, `spotVisit.idx` r1 |
| servitor | support | 1 | 6 | 3 | `Brain.castOn` c3, `buffKey.skill` w3, `buffKey.target` r1 w3 |
| sevensigns | giveup | 0 | 0 | 7 | `Brain.giveUp` c7 |
| sevensigns | kernel | 0 | 0 | 4 | `holds.held` c2, `holds.set` c2 |
| sevensigns | multisell | 5 | 0 | 9 | `Brain.tripChoose` c1, `multisellTrip.chooses` r1, `multisellTrip.entry` c1, `multisellTrip.inventory` c1, `multisellTrip.link` c1, `multisellTrip.message` c1, `multisellTrip.page` c1, `multisellTrip.sent` c1, `multisellTrip.start` c1, `multisellTrip.step` r4, `multisellTrip.waiting` c1 |
| sevensigns | pvp | 0 | 0 | 2 | `Brain.cpLack` c1, `Brain.cpShort` c1 |
| sevensigns | shop | 0 | 0 | 6 | `Brain.carried` c5, `Brain.floor` c1 |
| sevensigns | visit | 15 | 0 | 8 | `Brain.approach` c1, `Brain.pickVisit` c1, `npcVisit.active` c4, `npcVisit.npcID` r1, `npcVisit.obj` r10, `npcVisit.opened` r2, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| sevensigns | walker | 0 | 0 | 1 | `walker.talking` c1 |
| shadow | arrows | 0 | 0 | 3 | `Brain.bowWaits` c2, `Brain.unarmedBow` c1 |
| shadow | gear | 6 | 4 | 19 | `Brain.beatsAs` c1, `Brain.gearClass` c2, `Brain.gearItem` c4, `Brain.gearPlan` c1, `Brain.jumpGoal` c1, `Brain.pieceScore` c6, `Brain.upgrade` c2, `Brain.worn` c2, `gearItem.grade` w1, `gearItem.kind` r3 w1, `gearItem.part` r3 w1, `gearItem.tmpl` w1 |
| shadow | giveup | 0 | 0 | 7 | `Brain.giveUp` c7 |
| shadow | kernel | 0 | 0 | 2 | `holds.held` c1, `holds.set` c1 |
| shadow | market | 0 | 0 | 1 | `Brain.pieceSpend` c1 |
| shadow | multisell | 6 | 0 | 10 | `Brain.tripChoose` c1, `multisellTrip.chooses` r1, `multisellTrip.entry` c2, `multisellTrip.hop` r1, `multisellTrip.inventory` c1, `multisellTrip.link` c1, `multisellTrip.message` c1, `multisellTrip.page` c1, `multisellTrip.sent` c1, `multisellTrip.start` c1, `multisellTrip.step` r4, `multisellTrip.waiting` c1 |
| shadow | shop | 0 | 0 | 7 | `Brain.carried` c3, `Brain.floor` c3, `Brain.reaches` c1 |
| shadow | shots | 0 | 0 | 1 | `Brain.shotValues` c1 |
| shadow | visit | 13 | 0 | 10 | `Brain.approach` c1, `Brain.pickVisit` c1, `npcVisit.active` c6, `npcVisit.npcID` r2, `npcVisit.obj` r8, `npcVisit.opened` r1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1, `npcVisit.why` r1 |
| shadow | walker | 0 | 0 | 1 | `walker.talking` c1 |
| shadow | weight | 0 | 0 | 1 | `Brain.loadFits` c1 |
| shop | arrows | 0 | 0 | 4 | `Brain.arrowRow` c1, `Brain.arrowWants` c1, `Brain.bowArrows` c1, `Brain.nextBowArrows` c1 |
| shop | buffpotion | 0 | 0 | 1 | `Brain.buffPotionRow` c1 |
| shop | clan | 0 | 0 | 1 | `Brain.memberFees` c1 |
| shop | crystal | 1 | 0 | 2 | `Brain.crystalGearWants` c1, `Brain.noteShopBuy` c1, `crystalYield.count` r1 |
| shop | customersale | 0 | 0 | 1 | `Brain.demandKept` c1 |
| shop | death | 0 | 0 | 2 | `Brain.keepsRecovery` c1, `Brain.recoveryWants` c1 |
| shop | dyes | 0 | 0 | 2 | `Brain.dyeWants` c1, `Brain.plannedDye` c1 |
| shop | enchant | 0 | 0 | 1 | `Brain.keepsScroll` c1 |
| shop | exchange | 0 | 0 | 3 | `Brain.exchangeKeeps` c1, `Brain.exchangeWants` c1, `Brain.merchantGoal` c1 |
| shop | gear | 1 | 0 | 9 | `Brain.gearClass` c1, `Brain.gearGoal` c1, `Brain.gearItem` c1, `Brain.gearWants` c1, `Brain.jumpGoal` c1, `Brain.keepsForSet` c1, `Brain.spend` c1, `Brain.upgrade` c1, `Brain.worn` c1, `gearItem.part` r1 |
| shop | giveup | 0 | 0 | 3 | `Brain.giveUp` c3 |
| shop | kernel | 0 | 0 | 3 | `holds.held` c1, `holds.set` c2 |
| shop | lootslots | 0 | 0 | 2 | `Brain.bagFull` c1, `Brain.spareJewelry` c1 |
| shop | market | 0 | 0 | 4 | `Brain.chainKeeps` c1, `Brain.chainLacks` c1, `Brain.shopGoal` c1, `Brain.workshopOre` c1 |
| shop | party | 0 | 0 | 3 | `Brain.craftAside` c1, `Brain.spawnWalk` c1, `Brain.townOf` c1 |
| shop | project | 0 | 0 | 6 | `Brain.projectKeeps` c1, `Brain.projectLacks` c1, `Brain.projectShare` c2, `Brain.unsaved` c2 |
| shop | pvp | 0 | 0 | 1 | `Brain.keepsPvPItem` c1 |
| shop | raise | 1 | 0 | 1 | `Brain.raiseScrollWants` c1, `raiseScroll.item` r1 |
| shop | reagents | 0 | 0 | 2 | `Brain.reagentWants` c1, `Brain.usesReagent` c1 |
| shop | scrollsale | 0 | 0 | 1 | `Brain.saleScroll` c1 |
| shop | shadow | 0 | 0 | 1 | `Brain.isShadow` c1 |
| shop | shots | 0 | 0 | 8 | `Brain.fallsBack` c1, `Brain.keepsShot` c1, `Brain.shotStock` c1, `Brain.shotTable` c3, `Brain.shotWants` c1, `Brain.usableShot` c1 |
| shop | supplytrip | 0 | 0 | 1 | `Brain.loadSendsHome` c1 |
| shop | trainer | 1 | 2 | 0 | `trainerVisit.again` w1, `trainerVisit.doneLevel` w1, `trainerVisit.npc` r1 |
| shop | usemeter | 10 | 0 | 6 | `Brain.refillRow` c1, `Brain.restockOf` c1, `Brain.supplies` c3, `Brain.supplyWants` c1, `supply.count` r2, `supply.extra` r2, `supply.item` r6 |
| shop | valuables | 0 | 0 | 2 | `Brain.valuable` c1, `Brain.valuableFees` c1 |
| shop | visit | 17 | 17 | 11 | `Brain.approach` c1, `npcVisit.active` c8, `npcVisit.at` w2, `npcVisit.npcID` r4 w2, `npcVisit.obj` r10 w1, `npcVisit.opened` r1 w3, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1 w9, `npcVisit.why` r1 |
| shots | arrows | 0 | 0 | 1 | `Brain.nextWeapon` c1 |
| shots | clan | 0 | 2 | 1 | `Brain.memberShotGrades` c1, `clanShots.grades` w1, `clanShots.table` w1 |
| shots | gear | 5 | 0 | 5 | `Brain.beatsBy` c1, `Brain.gearItem` c1, `Brain.rawWorn` c1, `Brain.valuer` c1, `Brain.worn` c1, `gearItem.part` r1, `gearModel.role` r2, `gearModel.tank` r2 |
| shots | market | 1 | 0 | 0 | `marketBook.prices` r1 |
| shots | shadow | 0 | 0 | 2 | `Brain.isShadow` c1, `Brain.keptWeapon` c1 |
| shots | shop | 1 | 0 | 4 | `Brain.carried` c3, `Brain.hold` c1, `shopList.products` r1 |
| shots | usemeter | 3 | 1 | 6 | `Brain.refills` c1, `Brain.restockOf` c2, `Brain.shotNeed` c1, `Brain.supplies` c1, `Brain.weightCap` c1, `supply.count` r2, `supply.item` r1 w1 |
| spoil | combat | 0 | 0 | 2 | `Brain.castPending` c2 |
| spoil | engage | 0 | 0 | 2 | `Brain.castReach` c1, `Brain.engageWalk` c1 |
| spoil | kernel | 0 | 0 | 2 | `Brain.build` c1, `Brain.toggle` c1 |
| spoil | reagents | 0 | 0 | 1 | `Brain.castReady` c1 |
| spots | danger | 0 | 0 | 2 | `Brain.packFits` c2 |
| spots | death | 0 | 0 | 2 | `Brain.deathBars` c2 |
| spots | demand | 0 | 0 | 9 | `Brain.claimHuntSpot` c1, `Brain.claimWantsAt` c1, `Brain.demandCands` c1, `Brain.demandHolds` c1, `Brain.huntHolds` c1, `Brain.huntMoves` c1, `Brain.overClaimed` c1, `Brain.partyHunt` c1, `Brain.releaseWants` c1 |
| spots | earn | 1 | 0 | 3 | `Brain.claimEarn` c1, `Brain.earnGaveUp` c1, `Brain.holdInTown` c1, `earnWindow.stuck` r1 |
| spots | engage | 3 | 0 | 0 | `engageState.id` r2, `engageState.stand` r1 |
| spots | farm | 0 | 0 | 1 | `Brain.farmTarget` c1 |
| spots | kernel | 0 | 0 | 5 | `holds.extend` c1, `holds.held` c2, `holds.prune` c1, `holds.set` c1 |
| spots | outcome | 1 | 0 | 2 | `Brain.stayArrive` c1, `Brain.stayEnd` c1, `spotStay.open` r1 |
| spots | party | 0 | 0 | 31 | `Brain.bandPackFits` c1, `Brain.botLevels` c1, `Brain.carrying` c3, `Brain.claimHunt` c1, `Brain.farmsBand` c2, `Brain.fitBand` c5, `Brain.huntLeads` c1, `Brain.inBotParty` c2, `Brain.leading` c2, `Brain.leadsBotMembers` c1, `Brain.leadsWide` c2, `Brain.logNoCarryTrip` c1, `Brain.misfit` c4, `Brain.partyExpRates` c1, `Brain.shareLevel` c1, `Brain.spotWeight` c3 |
| spots | pvp | 0 | 0 | 3 | `Brain.karmaWalkFailed` c1, `Brain.siegeBlocks` c2 |
| spots | sevensigns | 0 | 0 | 1 | `Brain.signsFarms` c1 |
| spots | starter | 0 | 0 | 4 | `Brain.claimStarter` c1, `Brain.starterFits` c1, `Brain.starterMode` c2 |
| spots | strand | 0 | 0 | 1 | `Brain.farmsNear` c1 |
| spots | town | 1 | 0 | 3 | `Brain.rotate` c1, `Brain.rotates` c2, `townRota.farm` r1 |
| spots | townprep | 1 | 0 | 1 | `Brain.preparing` c1, `townPrep.armed` r1 |
| spots | travel | 4 | 4 | 2 | `Brain.planTrip` c1, `Brain.starterTrip` c1, `travelTrip.onward` r1 w4, `travelTrip.unpaidUntil` r1, `travelTrip.v` r2 |
| spots | undead | 0 | 0 | 1 | `Brain.undeadSpots` c1 |
| spots | visit | 0 | 0 | 2 | `npcVisit.active` c2 |
| spots | walker | 36 | 12 | 5 | `Brain.goTo` c1, `Brain.leaveWater` c1, `Brain.standing` c2, `Brain.walker` c1, `walker.breath` r4, `walker.dest` r1, `walker.from` r1 w1, `walker.nav` r13, `walker.ok` r1 w1, `walker.out` w5, `walker.pins` w1, `walker.plan` r6 w1, `walker.purpose` r2, `walker.route` r5 w1, `walker.status` r1, `walker.swamFrom` r1 w1, `walker.want` r1 w1 |
| spots | workshop | 0 | 0 | 1 | `Brain.workshopRotate` c1 |
| starter | death | 0 | 0 | 1 | `Brain.deathBars` c1 |
| starter | earn | 0 | 0 | 1 | `Brain.lowestFirst` c1 |
| starter | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| starter | spots | 2 | 4 | 4 | `Brain.candsWhere` c1, `Brain.leaveSpot` c1, `Brain.spotOpen` c1, `packBound.covers` c1, `spotVisit.at` w1, `spotVisit.held` r1 w1, `spotVisit.idx` w1, `spotVisit.pack` r1, `spotVisit.weight` w1 |
| starter | travel | 0 | 1 | 0 | `travelTrip.onward` w1 |
| status | command | 2 | 0 | 0 | `orders.whispered` r1, `standing.cmd` r1 |
| status | craft | 0 | 0 | 1 | `Brain.crafterStatus` c1 |
| status | demand | 0 | 0 | 1 | `Brain.demandStatus` c1 |
| status | earn | 1 | 0 | 0 | `earnWindow.stuck` r1 |
| status | gear | 0 | 0 | 1 | `Brain.paidTowns` c1 |
| status | hunt | 0 | 0 | 2 | `Brain.huntTargets` c1, `Brain.spotItems` c1 |
| status | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| status | party | 1 | 0 | 6 | `Brain.buffsMissing` c1, `Brain.carryTrip` c1, `Brain.lapsesWithin` c1, `Brain.partyCall` c1, `Brain.statusErrand` c1, `Brain.stranded` c1, `partyStrand.carried` r1 |
| status | project | 0 | 0 | 1 | `projectBook.status` c1 |
| status | pvp | 0 | 0 | 1 | `Brain.pvpStatus` c1 |
| status | spots | 4 | 0 | 3 | `Brain.spotWhy` c1, `spotVisit.earn` r1, `spotVisit.earning` r1, `spotVisit.farming` c2, `spotVisit.idx` r2 |
| status | townnames | 0 | 0 | 1 | `Brain.townStatus` c1 |
| status | valuables | 0 | 0 | 1 | `valuables.ledger` c1 |
| status | walker | 0 | 0 | 1 | `walker.failed` c1 |
| status | warehouse | 1 | 0 | 0 | `warehouseErrand.stashed` r1 |
| store | ads | 0 | 0 | 1 | `Brain.valuablesByScore` c1 |
| store | classchange | 1 | 0 | 0 | `classVisit.v` r1 |
| store | command | 0 | 0 | 2 | `Brain.assisted` c1, `Brain.followed` c1 |
| store | craft | 0 | 0 | 8 | `Brain.carriedLoose` c7, `Brain.craftStock` c1 |
| store | crystal | 0 | 0 | 7 | `Brain.buyGear` c1, `Brain.crystalDShort` c2, `Brain.gearWork` c1, `Brain.noteBought` c1, `Brain.releasedGear` c1, `Brain.stampProducts` c1 |
| store | dyes | 1 | 0 | 0 | `dyeVisit.v` r1 |
| store | exchange | 1 | 0 | 1 | `Brain.plannedExchange` c1, `exchangeOffer.crystals` r1 |
| store | gear | 0 | 0 | 4 | `Brain.keepsForSet` c1, `Brain.wearsNext` c2, `Brain.worn` c1 |
| store | handover | 0 | 0 | 2 | `Brain.handoverHolds` c2 |
| store | kernel | 0 | 0 | 2 | `Brain.toggle` c2 |
| store | market | 0 | 0 | 1 | `Brain.readBoard` c1 |
| store | newbie | 1 | 0 | 0 | `newbieVisit.v` r1 |
| store | shop | 1 | 0 | 2 | `Brain.floor` c1, `Brain.keepsItem` c1, `shopVisit.v` r1 |
| store | trainer | 1 | 0 | 0 | `trainerVisit.npc` r1 |
| store | travel | 1 | 0 | 0 | `travelTrip.v` r1 |
| store | valuables | 4 | 2 | 11 | `Brain.ownTradeRequest` c4, `Brain.storeHeld` c1, `Brain.valuable` c2, `Brain.valuableFloor` c1, `Brain.valuablesLeft` c2, `valuableEntry.carried` r1, `valuableEntry.released` r1, `valuableKey.enchant` r1 w1, `valuableKey.template` r1 w1, `valuables.released` c1 |
| store | visit | 0 | 0 | 5 | `npcVisit.active` c5 |
| store | warehouse | 4 | 0 | 0 | `WarehouseStatus.Contents` r2, `warehouseErrand.private` r2 |
| store | workshop | 9 | 0 | 15 | `Brain.recipeScroll` c1, `Brain.shotWithoutCrystal` c1, `Brain.workshopGear` c2, `Brain.workshopInput` c2, `Brain.workshopKeep` c2, `Brain.workshopScrolls` c1, `Brain.workshopShot` c1, `Brain.workshops` c4, `sessionSelector.next` c1, `workshopCycle.refused` r1, `workshopCycle.sessions` r1, `workshopCycle.town` r1, `workshopCycle.until` r3, `workshopKeep.crystals` r1, `workshopKeep.materials` r1, `workshopKeep.products` r1 |
| strand | gear | 0 | 0 | 1 | `Brain.townFare` c1 |
| strand | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| supplytrip | customersale | 0 | 0 | 1 | `Brain.buyTown` c1 |
| supplytrip | death | 5 | 0 | 1 | `Brain.penaltyTrip` c1, `leaderWatch.home` r1, `leaderWatch.lost` r1, `leaderWatch.name` r1, `leaderWatch.seen` r1, `leaderWatch.teleported` r1 |
| supplytrip | demand | 0 | 0 | 2 | `Brain.demandFound` c1, `Brain.demandTripped` c1 |
| supplytrip | enchant | 0 | 0 | 1 | `Brain.inTown` c1 |
| supplytrip | escape | 0 | 0 | 4 | `Brain.planGoal` c1, `Brain.walkInstead` c3 |
| supplytrip | follow | 1 | 0 | 1 | `Brain.leader` c1, `leaderView.pos` r1 |
| supplytrip | gear | 0 | 0 | 3 | `Brain.gearTown` c1, `Brain.towardGoal` c2 |
| supplytrip | giveup | 0 | 0 | 4 | `Brain.giveUp` c4 |
| supplytrip | kernel | 0 | 0 | 2 | `Brain.toggle` c1, `holds.set` c1 |
| supplytrip | party | 0 | 0 | 3 | `Brain.inBotParty` c1, `Brain.leading` c1, `Brain.partyTrip` c1 |
| supplytrip | reagents | 0 | 0 | 1 | `Brain.reagentShort` c1 |
| supplytrip | shop | 0 | 0 | 3 | `Brain.carried` c2, `Brain.junk` c1 |
| supplytrip | shots | 0 | 0 | 2 | `Brain.shotWeapons` c1, `Brain.shotsFor` c1 |
| supplytrip | spots | 1 | 0 | 7 | `Brain.leaveSpot` c1, `Brain.locate` c2, `Brain.locatePlace` c1, `Brain.navDistance` c1, `spotVisit.arrived` r1, `spotVisit.farming` c2 |
| supplytrip | status | 0 | 0 | 2 | `Brain.nearestTown` c1, `Brain.travelTowns` c1 |
| supplytrip | store | 1 | 0 | 0 | `storeState.stoodAt` r1 |
| supplytrip | strand | 0 | 0 | 1 | `Brain.farmsNear` c1 |
| supplytrip | town | 0 | 0 | 1 | `Brain.farmOver` c1 |
| supplytrip | townprep | 0 | 0 | 1 | `Brain.townArrival` c1 |
| supplytrip | travel | 5 | 1 | 3 | `Brain.planPath` c2, `Brain.ruleTravel` c1, `travelTrip.onward` r1 w1, `travelTrip.shunned` r1, `travelTrip.step` r1, `travelTrip.v` r2 |
| supplytrip | usemeter | 0 | 0 | 5 | `Brain.firstShotRate` c1, `Brain.supplyPotion` c2, `useMeter.rate` c2 |
| supplytrip | visit | 0 | 0 | 2 | `npcVisit.active` c2 |
| supplytrip | walker | 0 | 0 | 1 | `Brain.goTo` c1 |
| supplytrip | weight | 0 | 0 | 4 | `Brain.slowed` c2, `Brain.stashOpen` c1, `Brain.stashRows` c1 |
| supplytrip | workshop | 0 | 0 | 1 | `Brain.huntOver` c1 |
| support | cast | 0 | 0 | 1 | `Brain.sightWalk` c1 |
| support | combat | 0 | 0 | 6 | `Brain.castPending` c3, `Brain.fight` c1, `Brain.mayFight` c2 |
| support | command | 0 | 0 | 2 | `Brain.assisted` c2 |
| support | kernel | 1 | 2 | 11 | `Brain.between` c1, `Brain.buffWeapon` c1, `Brain.build` c6, `Brain.classOf` c1, `Brain.toggle` c2, `alarm.armed` w1, `alarm.at` r1 w1 |
| support | party | 0 | 0 | 1 | `Brain.defendTarget` c1 |
| support | pvp | 1 | 0 | 8 | `Brain.duel` c1, `Brain.longCastHeld` c2, `Brain.partySkillHeld` c2, `Brain.sightedBuff` c1, `Brain.skillData` c1, `Brain.supportAllowed` c1, `Duel.Phase` r1 |
| support | reagents | 3 | 0 | 5 | `Brain.affords` c1, `Brain.castReady` c3, `Brain.reagentOf` c1, `reagent.count` r1, `reagent.item` r2 |
| support | rest | 0 | 0 | 1 | `Brain.restWithheld` c1 |
| support | restraint | 0 | 0 | 1 | `Brain.restrained` c1 |
| support | rotation | 0 | 0 | 3 | `Brain.buffDue` c1, `Brain.idleStep` c1, `Brain.toggleCast` c1 |
| support | servitor | 0 | 0 | 1 | `Brain.servitorBuff` c1 |
| support | shop | 0 | 0 | 1 | `Brain.carried` c1 |
| swim | walker | 29 | 10 | 0 | `walker.dest` r4, `walker.dry` r1 w1, `walker.nav` r7, `walker.plan` r1, `walker.reason` r2, `walker.since` r4 w3, `walker.status` r1, `walker.swimMobs` r2, `walker.swimRefused` r1, `walker.wet` r5 w4, `walker.wetGiveUp` r1 w2 |
| town | enchant | 0 | 0 | 1 | `Brain.inTown` c1 |
| town | kernel | 0 | 0 | 1 | `holds.held` c1 |
| town | spots | 0 | 0 | 2 | `Brain.hopFarms` c1, `Brain.leaveSpot` c1 |
| town | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| town | travel | 3 | 8 | 0 | `travelTrip.dest` w1, `travelTrip.gk` w1, `travelTrip.hopAt` r2 w4, `travelTrip.shunned` r1, `travelTrip.step` w1, `travelTrip.v` w1 |
| town | visit | 0 | 2 | 0 | `npcVisit.at` w1, `npcVisit.npcID` w1 |
| town | workshop | 0 | 0 | 2 | `Brain.workshops` c2 |
| townnames | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| townprep | gear | 0 | 2 | 0 | `gearState.fetchDue` w1, `gearState.fetchLooked` w1 |
| townprep | handover | 0 | 1 | 0 | `handoverRun.post` w1 |
| townprep | market | 0 | 1 | 0 | `craftChain.due` w1 |
| townprep | project | 0 | 1 | 0 | `projectSession.due` w1 |
| townprep | reagents | 0 | 0 | 1 | `Brain.reagentWants` c1 |
| townprep | shop | 2 | 1 | 2 | `Brain.carried` c1, `Brain.floor` c1, `shopVisit.nextAt` w1, `shopVisit.rounds` r2 |
| townprep | shots | 0 | 0 | 1 | `Brain.shotWants` c1 |
| townprep | usemeter | 0 | 0 | 2 | `Brain.soldNear` c1, `Brain.supplyWants` c1 |
| trade | handover | 1 | 0 | 5 | `Brain.claimLive` c1, `Brain.handoverPartner` c1, `Brain.handoverSent` c1, `Brain.handoverStep` c1, `Brain.handoverTrade` c1, `handoverRun.traded` r1 |
| trade | party | 0 | 0 | 8 | `Brain.craftGiveFrom` c1, `Brain.craftGiveSent` c1, `Brain.craftGiveStep` c1, `Brain.craftGiveTrade` c1, `Brain.fareFrom` c1, `Brain.fareSent` c1, `Brain.fareStep` c1, `Brain.fareTrade` c1 |
| trade | shop | 0 | 0 | 2 | `Brain.hold` c1, `Brain.keeps` c1 |
| trade | store | 1 | 0 | 3 | `Brain.lootPrice` c1, `Brain.storeLoot` c1, `storeState.active` c1, `storeState.prices` r1 |
| trade | valuables | 0 | 0 | 6 | `Brain.agreedDeal` c1, `Brain.inviteSent` c1, `Brain.valuable` c1, `Brain.valuableGoods` c2, `Brain.valuableUnit` c1 |
| trainer | command | 1 | 0 | 0 | `orders.follow` r1 |
| trainer | giveup | 0 | 0 | 4 | `Brain.giveUp` c2, `errandStep.String` c1, `giveUpReason.String` c1 |
| trainer | kernel | 0 | 0 | 8 | `Brain.build` c4, `holds.held` c2, `holds.set` c2 |
| trainer | party | 1 | 0 | 5 | `Brain.carrying` c1, `Brain.inBotParty` c1, `Brain.leading` c1, `Brain.spawnWalk` c1, `Brain.townLeash` c1, `partyStrand.carried` r1 |
| trainer | shop | 0 | 0 | 2 | `Brain.missingItem` c1, `shopVisit.wantBook` c1 |
| trainer | spots | 0 | 0 | 1 | `spotVisit.farming` c1 |
| trainer | visit | 14 | 5 | 8 | `Brain.approach` c1, `Brain.walkTo` c1, `npcVisit.active` c4, `npcVisit.at` r4 w2, `npcVisit.clicks` r1, `npcVisit.npcID` r2 w2, `npcVisit.obj` r3 w1, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.stand` r1, `npcVisit.walkAt` r1, `npcVisit.why` r2 |
| trainer | walker | 1 | 0 | 1 | `walker.dest` r1, `walker.failed` c1 |
| travel | death | 1 | 0 | 0 | `leaderWatch.teleported` r1 |
| travel | giveup | 0 | 0 | 4 | `Brain.giveUp` c4 |
| travel | kernel | 0 | 0 | 3 | `holds.held` c2, `holds.set` c1 |
| travel | party | 0 | 0 | 9 | `Brain.cannotFollowTrip` c1, `Brain.fareHold` c1, `Brain.fitBand` c1, `Brain.gatherHold` c1, `Brain.inBotParty` c1, `Brain.leadsBotMembers` c2, `Brain.regrouping` c1, `Brain.spotWeight` c1 |
| travel | sevensigns | 0 | 0 | 3 | `Brain.signsEnters` c1, `Brain.signsMode` c1, `Brain.signsRefused` c1 |
| travel | spots | 4 | 1 | 6 | `Brain.locatePlace` c2, `Brain.navDistance` c2, `Brain.spotFitsBand` c1, `Brain.spotPoint` c1, `navPoint.at` r3, `spotVisit.avoid` r1, `spotVisit.retryAt` w1 |
| travel | starter | 0 | 0 | 2 | `Brain.starterFits` c1, `Brain.starterMode` c1 |
| travel | town | 0 | 0 | 1 | `Brain.planHop` c1 |
| travel | visit | 10 | 4 | 9 | `Brain.approach` c1, `npcVisit.active` c6, `npcVisit.at` w1, `npcVisit.npcID` w1, `npcVisit.obj` r5, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r4 w2, `npcVisit.why` r1 |
| undead | kernel | 0 | 0 | 1 | `Brain.build` c1 |
| undead | spots | 2 | 0 | 0 | `spotCand.i` r2 |
| usemeter | outcome | 0 | 0 | 2 | `Brain.stayDrank` c2 |
| usemeter | pvp | 0 | 0 | 2 | `Brain.supplyCures` c2 |
| usemeter | shop | 0 | 0 | 3 | `Brain.carried` c3 |
| usemeter | shots | 5 | 0 | 5 | `Brain.buyShot` c1, `Brain.shotStock` c1, `Brain.shotTable` c1, `Brain.shotWeapons` c1, `Brain.shotsFor` c1, `weapon.atkSpd` r1, `weapon.reuse` r1, `weapon.soulshots` r1, `weapon.spiritshots` r1, `weapon.swing` r1 |
| usemeter | townprep | 1 | 0 | 0 | `townPrep.armed` r1 |
| valuables | ads | 0 | 0 | 3 | `Brain.adEntries` c2, `Brain.adTurn` c1 |
| valuables | clan | 4 | 0 | 0 | `memberState.asked` r1, `memberState.holds` r2, `memberState.wired` r1 |
| valuables | craft | 1 | 0 | 0 | `crafterCycle.phase` r1 |
| valuables | enchant | 1 | 0 | 0 | `enchantState.step` r1 |
| valuables | gear | 1 | 0 | 3 | `Brain.keepsForSet` c1, `Brain.upgrade` c1, `Brain.worn` c1, `gearState.obj` r1 |
| valuables | market | 0 | 0 | 1 | `marketVisit.active` c1 |
| valuables | project | 0 | 0 | 1 | `Brain.projectKeeps` c1 |
| valuables | shop | 0 | 0 | 2 | `Brain.hold` c1, `Brain.keeps` c1 |
| valuables | shots | 0 | 0 | 1 | `Brain.fallsBack` c1 |
| valuables | store | 0 | 0 | 9 | `Brain.called` c4, `Brain.storePrice` c1, `Brain.tradeReady` c2, `storeState.active` c2 |
| valuables | trade | 0 | 2 | 0 | `tradeOffer.key` w1, `tradeOffer.row` w1 |
| valuables | walker | 0 | 0 | 3 | `Brain.goTo` c3 |
| valuables | warehouse | 37 | 11 | 11 | `Brain.startPrivate` c2, `Brain.stepWarehouse` c5, `WarehouseRequest.Anchor` w2, `WarehouseRequest.Deposit` w2, `WarehouseRequest.Look` w1, `WarehouseRequest.Private` r1 w1, `WarehouseRequest.Reach` w2, `WarehouseRequest.Withdraw` w1, `WarehouseStatus.Contents` r2, `WarehouseStatus.Known` r7, `warehouseErrand.cancelPrivate` c2, `warehouseErrand.noPrivate` r5 w1, `warehouseErrand.openDue` c2, `warehouseErrand.private` r7 w1, `warehouseErrand.req` r1, `warehouseErrand.retryAt` r2, `warehouseErrand.running` r12 |
| valuables | whispers | 11 | 5 | 0 | `whisperDeal.k` w2, `whisperDeal.partner` r2 w2, `whisperPrice.agreed` r3, `whisperPrice.current` r1, `whisperTalk.deals` r4, `whisperTalk.ended` w1, `whisperTalk.to` r1 |
| visit | command | 1 | 0 | 0 | `orders.follow` r1 |
| visit | kernel | 0 | 0 | 1 | `Brain.toggle` c1 |
| visit | party | 0 | 0 | 3 | `Brain.inBotParty` c1, `Brain.spawnWalk` c1, `Brain.townLeash` c1 |
| visit | walker | 3 | 1 | 9 | `Brain.goTo` c2, `Brain.walker` c2, `walker.endedAt` r1, `walker.groundNear` c1, `walker.lineOpen` c1, `walker.standPoint` c1, `walker.talkFailed` r2 w1, `walker.talkPoint` c1, `walker.talking` c1 |
| walker | kernel | 1 | 0 | 5 | `Brain.toggle` c2, `escapeBreaker.landed` c1, `escapeBreaker.open` c2, `escapeBreaker.walker` r1 |
| walker | pvp | 0 | 0 | 2 | `Brain.karmaArea` c1, `Brain.siegeArea` c1 |
| walker | spots | 2 | 4 | 1 | `Brain.swimOut` c1, `navPoint.m` r2, `spotVisit.adrift` w1, `swimFor.dest` w1, `swimFor.drops` w1, `swimFor.walk` w1 |
| walker | store | 1 | 0 | 0 | `storeState.stoodAt` r1 |
| walker | supplytrip | 0 | 0 | 1 | `Brain.safeToEscape` c1 |
| walker | swim | 0 | 0 | 4 | `Brain.followSwim` c1, `Brain.followWater` c1, `Brain.swimMonsters` c1, `Brain.trackWet` c1 |
| warehouse | chain | 0 | 0 | 2 | `Brain.queueChain` c2 |
| warehouse | craft | 0 | 0 | 2 | `Brain.crafting` c1, `Brain.warehouseWant` c1 |
| warehouse | gear | 0 | 2 | 2 | `Brain.queueSetFetch` c2, `gearState.fetchDue` w1, `gearState.fetchLooked` w1 |
| warehouse | giveup | 0 | 0 | 8 | `Brain.giveUp` c8 |
| warehouse | kernel | 0 | 0 | 2 | `holds.held` c1, `holds.set` c1 |
| warehouse | market | 0 | 1 | 0 | `craftChain.due` w1 |
| warehouse | party | 0 | 0 | 1 | `Brain.spawnWalk` c1 |
| warehouse | project | 0 | 1 | 2 | `Brain.queueProject` c2, `projectSession.due` w1 |
| warehouse | shop | 0 | 0 | 1 | `Brain.carried` c1 |
| warehouse | valuables | 0 | 0 | 1 | `valuables.markDeposited` c1 |
| warehouse | visit | 14 | 12 | 8 | `Brain.approach` c2, `npcVisit.active` c4, `npcVisit.at` w2, `npcVisit.npcID` r3 w2, `npcVisit.obj` r8 w1, `npcVisit.opened` r1 w2, `npcVisit.page` c1, `npcVisit.sent` c1, `npcVisit.waitUntil` r1 w5, `npcVisit.why` r1 |
| warehouse | weight | 0 | 0 | 1 | `Brain.queueStash` c1 |
| weight | gear | 4 | 0 | 12 | `Brain.gearItem` c2, `Brain.keepsForSet` c2, `Brain.spareSetPiece` c2, `Brain.upgrade` c2, `Brain.wearsNext` c1, `Brain.worn` c3, `gearItem.grade` r1, `gearItem.part` r2, `gearState.refused` r1 |
| weight | loot | 1 | 0 | 0 | `lootQueue.dropped` r1 |
| weight | party | 0 | 0 | 1 | `Brain.craftAside` c1 |
| weight | scrollsale | 0 | 0 | 1 | `Brain.saleScroll` c1 |
| weight | shop | 1 | 0 | 5 | `Brain.carried` c1, `Brain.hold` c1, `Brain.junk` c1, `Brain.keepsItem` c1, `Brain.uses` c1, `shopVisit.v` r1 |
| weight | shots | 0 | 0 | 1 | `Brain.fallsBack` c1 |
| weight | spots | 0 | 0 | 1 | `spotVisit.atSpot` c1 |
| weight | townprep | 0 | 0 | 1 | `Brain.preparing` c1 |
| weight | valuables | 0 | 0 | 3 | `Brain.valuable` c2, `Brain.valuableFees` c1 |
| weight | visit | 0 | 0 | 1 | `npcVisit.active` c1 |
| weight | warehouse | 6 | 8 | 3 | `Brain.startPrivate` c1, `WarehouseRequest.Anchor` w1, `WarehouseRequest.Deposit` w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.stash` w1, `WarehouseStatus.Known` r1, `privateQueue.ahead` c1, `warehouseErrand.openDue` c1, `warehouseErrand.private` r1, `warehouseErrand.queue` r1, `warehouseErrand.retryAt` r1, `warehouseErrand.running` r1, `warehouseErrand.stashed` r1 w3 |
| whispers | ads | 0 | 0 | 2 | `Brain.adEntries` c1, `Brain.valuablesByScore` c1 |
| whispers | chat | 0 | 0 | 1 | `Brain.chatDelay` c1 |
| whispers | store | 0 | 0 | 1 | `Brain.storeListed` c1 |
| whispers | valuables | 17 | 2 | 2 | `Brain.valuableFloor` c1, `valuableEntry.ask` r2, `valuableEntry.carried` r3, `valuableEntry.stored` r2, `valuableKey.enchant` r1, `valuableRound.open` r2, `valuables.entries` r2, `valuables.released` c1, `valuables.round` r2, `valuables.talk` r3 w2 |
| workshop | clan | 0 | 0 | 1 | `Brain.recipeScrolls` c1 |
| workshop | craft | 7 | 14 | 9 | `Brain.craftAdvance` c1, `Brain.craftNext` c1, `Brain.craftStock` c3, `Brain.openBook` c1, `crafterCycle.bookAt` r2 w2, `crafterCycle.bookPending` c1, `crafterCycle.chain` w1, `crafterCycle.crystal` w1, `crafterCycle.current` c2, `crafterCycle.deadline` w1, `crafterCycle.done` w1, `crafterCycle.ended` r2 w2, `crafterCycle.own` r3 w1, `crafterCycle.pending` w1, `crafterCycle.phase` w1, `crafterCycle.plan` w1, `crafterCycle.replan` w1, `crafterCycle.step` w1 |
| workshop | crystal | 0 | 4 | 6 | `Brain.batchGear` c1, `Brain.crystalTargets` c2, `Brain.crystalsDue` c1, `Brain.releasedGear` c1, `Brain.stampProducts` c1, `crystalStep.own` w2, `crystalStep.want` w2 |
| workshop | enchant | 0 | 0 | 2 | `Brain.inTown` c2 |
| workshop | exchange | 1 | 0 | 2 | `Brain.exchangeKeeps` c1, `Brain.plannedExchange` c1, `exchangeOffer.crystals` r1 |
| workshop | gear | 0 | 0 | 1 | `Brain.wearsNext` c1 |
| workshop | handover | 0 | 0 | 5 | `Brain.boardTown` c1, `Brain.claimLive` c2, `Brain.takesHandover` c2 |
| workshop | kernel | 0 | 0 | 1 | `holds.held` c1 |
| workshop | market | 0 | 0 | 3 | `Brain.readBoard` c3 |
| workshop | recipe | 7 | 0 | 0 | `LearnResult.Msg` r1, `LearnResult.Outcome` r1, `LearnResult.Scroll` r2, `recipeLearn.opening` r1, `recipeLearn.scroll` r1, `recipeLearn.waitUntil` r1 |
| workshop | shots | 1 | 0 | 3 | `Brain.shotTable` c3, `shotItem.beginner` r1 |
| workshop | spots | 0 | 0 | 1 | `Brain.leaveSpot` c1 |
| workshop | status | 0 | 0 | 1 | `Brain.nearestTown` c1 |
| workshop | store | 2 | 0 | 8 | `Brain.buyWork` c1, `Brain.called` c1, `Brain.craftLevel` c1, `Brain.manufactureWork` c1, `Brain.pickSession` c1, `Brain.productWork` c1, `storeState.active` c2, `storeState.kind` r1, `storeState.products` r1 |
| workshop | town | 0 | 0 | 3 | `Brain.spell` c3 |
| workshop | walker | 0 | 0 | 1 | `Brain.goTo` c1 |
| workshop | warehouse | 27 | 7 | 10 | `WarehouseRequest.Anchor` w1, `WarehouseRequest.Deposit` r1 w1, `WarehouseRequest.Look` w1, `WarehouseRequest.Reach` w1, `WarehouseRequest.Withdraw` r3 w3, `WarehouseRequest.empty` c2, `WarehouseStatus.Contents` r4, `WarehouseStatus.Known` r1, `privateQueue.put` c8, `warehouseErrand.from` r1, `warehouseErrand.noPrivate` r1, `warehouseErrand.private` r5, `warehouseErrand.queue` r9, `warehouseErrand.running` r1, `warehouseErrand.shunned` r1 |

## Cycles of calls between features

The graph of the calls above, the kernel left out: every feature calls it and it calls
every feature.

### Groups

Within a group each feature reaches every other through calls.

- 70 features: arrows, buffpotion, cast, chain, channel, chat, clan, combat, command, corpse, craft, crystal, customersale, danger, death, demand, dyes, earn, enchant, engage, escape, exchange, farm, finisher, follow, gear, handover, hunt, inspect, ledger, loot, lootslots, market, multisell, outcome, party, project, pvp, raise, reagents, rest, restraint, rotation, scrollsale, servitor, sevensigns, shadow, shop, shots, spots, starter, status, store, strand, supplytrip, support, town, townnames, townprep, trade, trainer, travel, usemeter, valuables, visit, walker, warehouse, weight, whispers, workshop

### Cycles

The 170 cycles with no call between two of their features but the cycle's own. Every
other cycle runs through all the features of one of these, and more. The names behind each
call are in the crossings. Breaking a call of one can leave a
longer cycle that it cut short.

- arrows > gear > arrows
- arrows > shadow > arrows
- arrows > shop > arrows
- buffpotion > shop > buffpotion
- chain > market > chain
- chain > warehouse > chain
- channel > pvp > channel
- chat > whispers > chat
- clan > gear > clan
- clan > project > clan
- clan > shop > clan
- clan > shots > clan
- combat > engage > combat
- combat > pvp > combat
- combat > rest > combat
- combat > rotation > combat
- combat > servitor > combat
- command > craft > command
- command > follow > command
- command > party > command
- command > pvp > command
- corpse > servitor > corpse
- craft > crystal > craft
- craft > warehouse > craft
- craft > workshop > craft
- crystal > exchange > crystal
- crystal > shop > crystal
- crystal > store > crystal
- crystal > workshop > crystal
- customersale > demand > customersale
- customersale > escape > customersale
- customersale > handover > customersale
- customersale > scrollsale > customersale
- customersale > shop > customersale
- danger > party > danger
- death > party > death
- death > shop > death
- death > spots > death
- demand > hunt > demand
- demand > party > demand
- demand > spots > demand
- dyes > shop > dyes
- earn > spots > earn
- enchant > party > enchant
- engage > pvp > engage
- escape > gear > escape
- escape > scrollsale > escape
- exchange > gear > exchange
- exchange > market > exchange
- exchange > multisell > exchange
- exchange > shop > exchange
- exchange > store > exchange
- farm > spots > farm
- finisher > rotation > finisher
- follow > party > follow
- gear > market > gear
- gear > multisell > gear
- gear > pvp > gear
- gear > shadow > gear
- gear > shop > gear
- gear > shots > gear
- gear > status > gear
- gear > strand > gear
- gear > supplytrip > gear
- gear > valuables > gear
- gear > warehouse > gear
- gear > weight > gear
- handover > party > handover
- handover > project > handover
- handover > scrollsale > handover
- handover > store > handover
- handover > trade > handover
- handover > workshop > handover
- hunt > party > hunt
- loot > lootslots > loot
- loot > party > loot
- market > project > market
- market > shop > market
- market > workshop > market
- multisell > shadow > multisell
- party > pvp > party
- party > rest > party
- party > restraint > party
- party > shop > party
- party > spots > party
- party > status > party
- party > supplytrip > party
- party > support > party
- party > trade > party
- party > trainer > party
- party > travel > party
- party > visit > party
- party > warehouse > party
- party > weight > party
- project > shop > project
- project > valuables > project
- project > warehouse > project
- pvp > rotation > pvp
- pvp > sevensigns > pvp
- pvp > shop > pvp
- pvp > spots > pvp
- pvp > status > pvp
- pvp > support > pvp
- pvp > usemeter > pvp
- pvp > walker > pvp
- raise > shop > raise
- reagents > servitor > reagents
- reagents > shop > reagents
- rotation > support > rotation
- scrollsale > shop > scrollsale
- servitor > support > servitor
- shadow > shop > shadow
- shadow > shots > shadow
- shop > shots > shop
- shop > supplytrip > shop
- shop > usemeter > shop
- shop > valuables > shop
- shots > usemeter > shots
- spots > starter > spots
- spots > town > spots
- spots > travel > spots
- spots > walker > spots
- spots > workshop > spots
- status > townnames > status
- store > valuables > store
- store > workshop > store
- supplytrip > walker > supplytrip
- town > workshop > town
- valuables > warehouse > valuables
- warehouse > weight > warehouse
- command > inspect > store > command
- command > whispers > store > command
- danger > gear > spots > danger
- danger > servitor > rest > danger
- danger > servitor > spots > danger
- death > pvp > supplytrip > death
- death > raise > supplytrip > death
- demand > earn > status > demand
- demand > workshop > status > demand
- dyes > gear > party > dyes
- earn > status > hunt > earn
- enchant > store > shop > enchant
- gear > party > store > gear
- gear > party > workshop > gear
- hunt > workshop > status > hunt
- outcome > party > usemeter > outcome
- outcome > servitor > spots > outcome
- spots > strand > status > spots
- clan > valuables > market > craft > clan
- command > town > enchant > store > command
- customersale > market > pvp > supplytrip > customersale
- death > escape > status > demand > death
- death > pvp > travel > starter > death
- demand > market > pvp > supplytrip > demand
- enchant > gear > travel > town > enchant
- exchange > weight > scrollsale > workshop > exchange
- command > inspect > hunt > earn > death > command
- command > town > status > demand > death > command
- danger > gear > townprep > usemeter > outcome > danger
- danger > gear > travel > starter > death > danger
- danger > gear > travel > starter > earn > danger
- danger > servitor > pvp > supplytrip > demand > danger
- enchant > store > market > pvp > supplytrip > enchant
- market > pvp > supplytrip > weight > scrollsale > market
- market > pvp > supplytrip > weight > valuables > market
- command > loot > gear > travel > starter > death > command
- command > project > gear > travel > starter > death > command
- danger > servitor > pvp > travel > starter > earn > danger
- enchant > store > market > pvp > travel > town > enchant
- command > inspect > workshop > gear > travel > starter > death > command

## Brain fields more than one feature touches

The kernel is shown and not counted among the features. A field that holds a struct of
one feature also shows in the crossings, field by field.

| field | holds | features | by feature |
| --- | --- | ---: | --- |
| `anchor` | `Point` | 3 | earn w1, kernel w2, spots w1, town r1 |
| `assist` | `assistPlan` | 5 | command w1, kernel r1 w1, party w1, pvp r1, rotation r1, support r2 w3 |
| `blacklist` | `holds[int32]` | 3 | combat r4, engage r1, kernel w1, pvp r1 |
| `board` | `marketView` | 3 | market r3 w2, store r3, workshop r2 |
| `buffedAt` | `map[buffKey]time.Time` | 3 | kernel w1, party r1, pvp r2, support r2 w1 |
| `castAt` | `time.Time` | 5 | combat r3 w1, corpse r1 w1, kernel w2, raise w2, spoil w1, store r1 |
| `castObject` | `int32` | 4 | cast r3, corpse r1, kernel w1, raise r3 w1, rotation r1 |
| `castSkill` | `int32` | 5 | combat r3, corpse r3, kernel w1, raise r2 w1, rotation r2, spoil r1 |
| `cfg` | `BrainConfig` | 68 | ads r8, arrows r7, buffpotion r7, chain r4, chat r3, clan r17, combat r1, command r8, corpse r2, craft r46, crystal r15, customersale r11, danger r5, death r11, demand r30, dyes r4, earn r4, engage r4, escape r1, exchange r9, farm r2, finisher r1, gear r47, handover r30, hunt r9, inspect r3, kernel r14 w1, ledger r2, loot r7, lootslots r1, market r41, multisell r1, newbie r2, outcome r4, party r88, project r36, pvp r51, raise r6, reagents r5, rest r2, restraint r2, rotation r1, scrollsale r9, servitor r6, sevensigns r2, shadow r5, shop r15, shots r17, spoil r1, spots r25, starter r1, status r6, store r27, strand r2, supplytrip r6, town r3, townnames r1, townprep r3, trade r2, trainer r1, travel r6, undead r2, usemeter r11, valuables r51, visit r2, warehouse r2, weight r6, whispers r15, workshop r30 |
| `chain` | `craftChain` | 4 | chain r1 w3, market r5 w13, townprep w1, warehouse w1 |
| `class` | `classVisit` | 4 | classchange w7, kernel r1, party r3 w2, pvp r1, store r1 |
| `clock` | `Clock` | 7 | clan r1, customersale r1, hunt r1, kernel r10 w1, multisell r1, spots r1, supplytrip r1, walker r3 |
| `craft` | `crafterCycle` | 5 | craft r7 w22, crystal r2 w7, kernel r1, recipe r1, valuables r1, workshop r1 w3 |
| `defend` | `defendPlan` | 2 | command w1, kernel w1, party r1 w3 |
| `dem` | `demandHunt` | 2 | customersale r2 w1, demand r7 w8 |
| `demand` | `customerDemand` | 3 | customersale r2, market w1, store w1 |
| `dyes` | `dyeVisit` | 3 | dyes r2 w6, kernel r1, party r5 w1, store r1 |
| `ench` | `enchantState` | 2 | enchant w3, kernel r1, valuables r1 |
| `engage` | `engageState` | 2 | engage w2, spots w1 |
| `engaged` | `int32` | 5 | combat r4, death r1, kernel r4 w8, party r1, pvp r1, servitor r2 |
| `enteredDie` | `bool` | 3 | death r2, kernel w1, outcome r1, pvp r1 |
| `escape` | `escapeBreaker` | 3 | death r3, kernel r1, party r1, walker r4 |
| `exchange` | `exchangeErrand` | 5 | crystal r1, exchange r1 w9, gear r2, kernel r1 w1, multisell w1, party r2 w1 |
| `follow` | `followState` | 2 | follow w2, kernel w2, party w2 |
| `gear` | `gearState` | 9 | enchant r1, exchange r1 w1, gear r13 w14, kernel r1, party r1, project w2, townprep w2, valuables r1, warehouse w2, weight r1 |
| `hand` | `handoverRun` | 6 | customersale w2, handover r7 w15, party r7 w1, scrollsale w1, townprep w1, trade r1 |
| `hunted` | `int32` | 2 | party r4, pvp w1 |
| `lastRule` | `string` | 3 | death r1, kernel w1, party r2, status r1 |
| `lead` | `leaderWatch` | 5 | command w1, death r3 w6, kernel r1 w4, party r2 w8, supplytrip w1, travel r1 |
| `learn` | `recipeLearn` | 3 | craft w1, kernel r1, recipe w3, workshop w1 |
| `listings` | `marketBook` | 3 | gear w2, market r4 w8, shots r1 |
| `log` | `*log/slog.Logger` | 14 | death r6, decodeskip r1, gear r1, giveup r1, kernel r1 w1, loot r1, party r29, pvp r23, raise r2, servitor r2, spots r2, support r1, swim r1, trainer r2, walker r10 |
| `logout` | `logoutState` | 2 | command r2 w2, inspect w1, kernel r2 w6 |
| `loot` | `lootQueue` | 4 | kernel r1, loot r6 w19, lootslots r1 w3, party w2, weight r1 |
| `market` | `marketVisit` | 4 | inspect r1, kernel r1 w1, market r1 w12, party r2 w1, valuables r1 |
| `member` | `memberState` | 4 | clan r2 w10, gear r2, project w2, valuables r4 |
| `meter` | `useMeter` | 4 | gear r2, kernel w1, outcome r2, supplytrip r2, usemeter r2 w1 |
| `metrics` | `*github.com/fatal10110/acis_golang_bot/internal/botmetrics.Bot` | 12 | ads r1, decodeskip r1, giveup r1, kernel r7 w1, market r2, party r1, pvp r6, store r3, swim r1, valuables r4, walker r8, warehouse r1, whispers r1 |
| `newbie` | `newbieVisit` | 3 | kernel r1 w1, newbie r2 w2, party r2 w1, store r1 |
| `opened` | `int32` | 2 | combat r1, kernel r3 w4, servitor r2 |
| `orderPending` | `bool` | 2 | command r1 w5, party w1 |
| `orders` | `orders` | 8 | command r7 w7, death r1, kernel r2 w3, multisell r1, party r4 w9, pvp w1, status r1, trainer r1, visit r1 |
| `pace` | `pacer` | 8 | ads r1, channel r2, chat r1, command r2, craft r1, death r1, kernel r4 w1, party r3, weight r1 |
| `partyStrand` | `partyStrand` | 4 | party r7 w5, pvp r4, status r1, trainer r1 |
| `persona` | `Persona` | 65 | ads r2, arrows w1, chain r1, chat w3, clan r2 w1, classchange w2, combat r3, command r2, craft r10 w4, crystal r3, danger r2, death r9 w4, demand w2, dyes r2 w2, earn r1 w2, enchant r6, engage r1, exchange r1 w2, farm r3, finisher r1, follow w2, gear r22 w4, handover w1, hunt r2 w1, inspect r2, items r2, kernel r15 w4, loot r6 w6, market r12 w6, multisell r2, newbie w1, outcome r2, party r41 w6, project r7, pvp r27 w3, raise r2, reagents w1, recipe w1, rest r7 w2, restraint r1, rotation r1, scrollsale r2, servitor r5, sevensigns r2, shadow r4 w1, shop r7 w3, shots r6, spoil r1, spots r9 w9, starter r2, status r2, store r11 w8, strand w1, supplytrip r10 w1, support r3, town r4 w4, townprep r3, trade r4 w2, trainer r2, travel r5 w2, usemeter r14 w2, valuables r24, warehouse w1, weight r4, whispers r5, workshop r9 w5 |
| `prep` | `townPrep` | 5 | command w1, party r1, spots r1, townprep w2, usemeter r1 |
| `proj` | `projectSession` | 5 | hunt r1, market w2, project r2 w16, townprep w1, warehouse w1 |
| `pvp` | `pvpWorld` | 3 | kernel r1 w3, loot r1, party r5, pvp r75 w65 |
| `raise` | `raiseState` | 2 | death r1 w2, raise r7 w7 |
| `reactAt` | `time.Time` | 3 | follow r2 w1, kernel r5 w5, loot r1 w1, pvp r2 w1 |
| `rng` | `*math/rand/v2.Rand` | 6 | chat r1, combat r3, follow r2, kernel r8 w1, pvp r1, store r4, town r2 |
| `rota` | `townRota` | 3 | party r1, spots r1, town r6 w3 |
| `round` | `sessionRound` | 2 | party r2, valuables r16 w17 |
| `shadow` | `shadowErrand` | 3 | kernel r1 w1, multisell w1, party r2 w1, shadow r2 w10 |
| `shop` | `shopVisit` | 12 | arrows r1 w2, chain r1, gear r1, inspect r1, kernel r2 w1, market r5, party r4 w1, project r1, shop r4 w7, store r1, townprep r2 w1, trainer r1, weight r1 |
| `shotOff` | `map[int32]bool` | 2 | kernel w3, pvp w1, shots r1 |
| `side` | `sideCast` | 2 | pvp w1, rotation r2 w4 |
| `sided` | `int32` | 3 | combat r1, pvp w1, rotation r2 w2 |
| `spoils` | `map[int32]spoilMark` | 2 | corpse r1, kernel w1, spoil r6 w7 |
| `spot` | `spotVisit` | 22 | buffpotion w1, chain r2, command r2 w5, death r7 w1, demand r3 w5, earn r1 w4, farm r1 w2, gear r3, kernel w2, outcome w2, party r7 w5, project r1, pvp r3 w2, rest r2, servitor r2, spots r12 w20, starter r2 w1, status r6, supplytrip r3, trainer r1, travel w2, walker w1, weight r1 |
| `stashDue` | `bool` | 2 | townprep w1, weight r1 w1 |
| `stay` | `spotStay` | 2 | outcome r1 w7, spots r1 |
| `store` | `storeState` | 12 | crystal w1, enchant r1, handover r2, inspect w2, kernel r2 w1, lootslots r1, party r4, store r19 w34, supplytrip r1, trade r2, valuables r2, walker r1, workshop r1 w1 |
| `supplyTrip` | `supplyTrip` | 5 | escape r1 w2, gear w2, kernel r2, party r5, pvp r1, supplytrip r1 w7 |
| `towns` | `[]Point` | 3 | gear r5, status r2 w1, strand r1 |
| `train` | `trainerVisit` | 5 | classchange w2, kernel r1 w1, party r3 w3, shop r1 w2, store r1, trainer w8 |
| `trip` | `travelTrip` | 11 | demand w1, earn w1, gear r1 w1, kernel r3 w1, party r13 w7, pvp r1 w2, spots r4 w4, starter w1, store r1, supplytrip w3, town w2, travel w5 |
| `usedAt` | `map[int32]time.Time` | 4 | buffpotion r1, death r1, items r1, kernel w2, pvp r2 |
| `valuablesSold` | `int64` | 2 | store w1, valuables r1 w1 |
| `walk` | `walker` | 10 | engage w1, exchange r1, kernel r1 w3, sevensigns r1, shadow r1, spots r7 w5, status r1, swim w4, trainer r2, visit r2, walker r2 w23 |
| `wh` | `warehouseErrand` | 16 | chain w2, clan r7, craft r7 w1, crystal r5, gear r6 w2, hunt r2, inspect r1, kernel r1 w1, market w2, party r2 w1, project r4 w3, status r1, store r2, valuables r15 w5, warehouse r10 w10, weight r1 w2, workshop r6 w2 |
| `whispers` | `whisperQueue` | 2 | chat r1 w1, kernel r2, whispers r6 w2 |
| `world` | `*World` | 76 | ads r1, arrows r2, buffpotion r4, cast r5, chain r1, channel r3, clan r13, classchange r8, combat r35, command r11, corpse r16, craft r64, crystal r23, customersale r10, danger r4, death r33, demand r12, dyes r5, earn r6, enchant r8, engage r6, escape r4, exchange r5, farm r7, finisher r2, follow r3, gear r54, giveup r1, handover r19, hunt r7, inspect r3, items r1, kernel r45 w1, ledger r2, loot r27, lootslots r12, market r28, multisell r2, newbie r4, outcome r11, party r174, project r6, pvp r224, raise r31, reagents r2, recipe r5, rest r9, restraint r3, rotation r18, scrollsale r5, servitor r25, sevensigns r10, shadow r12, shop r10, shots r5, spoil r5, spots r12, starter r3, status r1, store r51, strand r2, supplytrip r13, support r22, swim r4, town r2, townprep r1, trade r18, trainer r18, travel r8, undead r1, usemeter r7, valuables r24, visit r11, walker r12, warehouse r9, weight r11, workshop r33 |
| `ws` | `workshopCycle` | 8 | crystal w5, handover r4, hunt w2, kernel w1, market w3, party r2, scrollsale r1, store r2 w1, workshop r12 w16 |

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
| (package level, core files) | `actionWalkRun` | const | r1 | follow |
| (package level, core files) | `answerClanAction` | func | r1 | kernel |
| (package level, core files) | `answerPartyAction` | func | r2 | kernel |
| (package level, core files) | `attackerWindow` | const | r11 | kernel party pvp servitor support |
| (package level, core files) | `branchWeapons` | var | r1 | kernel |
| (package level, core files) | `bypassAction` | func | r1 | visit |
| (package level, core files) | `chatAll` | const | r1 | kernel |
| (package level, core files) | `chatDirs` | var | r1 | shop |
| (package level, core files) | `chatTell` | const | r1 | command |
| (package level, core files) | `chooseLine` | func | r1 | kernel |
| (package level, core files) | `classMaster` | const | r1 | classchange |
| (package level, core files) | `composePersona` | func | r2 | hunter kernel |
| (package level, core files) | `craftGap` | const | r5 | craft crystal market |
| (package level, core files) | `darkFighterKit` | var | r1 | kernel |
| (package level, core files) | `darkMysticKit` | var | r1 | kernel |
| (package level, core files) | `defaultParts` | var | r1 | kernel |
| (package level, core files) | `dist2D` | func | r14 | gear party pvp spots status townnames travel |
| (package level, core files) | `dwarvenFighterKit` | var | r1 | kernel |
| (package level, core files) | `elvenFighterKit` | var | r1 | kernel |
| (package level, core files) | `elvenMysticKit` | var | r1 | kernel |
| (package level, core files) | `enchantLevels` | const | r1 | servitor |
| (package level, core files) | `errConnLost` | var | r1 | kernel |
| (package level, core files) | `errServerClose` | var | r1 | kernel |
| (package level, core files) | `flagged` | func | r5 | combat market pvp |
| (package level, core files) | `frameRate` | const | r6 | inspect kernel pvp |
| (package level, core files) | `handoverPostTTL` | const | r1 | scrollsale |
| (package level, core files) | `hpRecover` | const | r1 | danger |
| (package level, core files) | `humanFighterKit` | var | r1 | kernel |
| (package level, core files) | `humanMysticKit` | var | r1 | kernel |
| (package level, core files) | `huntingPart` | var | r1 | hunter |
| (package level, core files) | `indexBuffPotions` | func | r1 | travel |
| (package level, core files) | `indexMaxCharges` | func | r1 | travel |
| (package level, core files) | `indexMultisells` | func | r1 | travel |
| (package level, core files) | `indexPotions` | func | r1 | travel |
| (package level, core files) | `indexShots` | func | r1 | travel |
| (package level, core files) | `indexSkillStacks` | func | r1 | travel |
| (package level, core files) | `indexSupply` | func | r1 | travel |
| (package level, core files) | `indexWeights` | func | r1 | travel |
| (package level, core files) | `keepaliveAfter` | const | r2 | kernel |
| (package level, core files) | `leavePartyAction` | func | r1 | command |
| (package level, core files) | `lineWeapons` | var | r1 | kernel |
| (package level, core files) | `logoutRefusalGrace` | const | r1 | kernel |
| (package level, core files) | `maxPartyMembers` | const | r3 | command party |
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
| (package level, core files) | `normalScrolls` | var | r1 | ledger |
| (package level, core files) | `orcFighterKit` | var | r1 | kernel |
| (package level, core files) | `orcMysticKit` | var | r1 | kernel |
| (package level, core files) | `partyInviteTimeout` | const | r2 | party |
| (package level, core files) | `professionKits` | var | r2 | kernel pvp |
| (package level, core files) | `rechargeClasses` | var | r1 | support |
| (package level, core files) | `restartVillage` | const | r1 | kernel |
| (package level, core files) | `saleRosterTTL` | const | r2 | customersale scrollsale |
| (package level, core files) | `skillBattleRoar` | const | r1 | rotation |
| (package level, core files) | `skillChantLife` | const | r1 | status |
| (package level, core files) | `skillCubicMastery` | const | r1 | support |
| (package level, core files) | `skillDivineHeal` | const | r1 | rotation |
| (package level, core files) | `skillDrainHealth` | const | r1 | rotation |
| (package level, core files) | `skillElementalHeal` | const | r1 | rotation |
| (package level, core files) | `skillGroupHeal` | const | r1 | status |
| (package level, core files) | `skillLifeLeech` | const | r1 | rotation |
| (package level, core files) | `skillMentalShield` | const | r1 | pvp |
| (package level, core files) | `skillResurrection` | const | r1 | raise |
| (package level, core files) | `skillRevival` | const | r1 | rotation |
| (package level, core files) | `skillSelfHeal` | const | r1 | rotation |
| (package level, core files) | `skillSpoil` | const | r2 | kernel spoil |
| (package level, core files) | `skillStealEssence` | const | r1 | rotation |
| (package level, core files) | `skillSweeper` | const | r3 | kernel spoil |
| (package level, core files) | `skillTable` | var | r1 | kernel |
| (package level, core files) | `skillUltimateDefense` | const | r1 | pvp |
| (package level, core files) | `skillVampiricClaw` | const | r1 | rotation |
| (package level, core files) | `skillVampiricTouch` | const | r1 | rotation |
| (package level, core files) | `stopAt` | func | r1 | combat |
| (package level, core files) | `storeTownRadius` | const | r9 | gear party supplytrip |
| (package level, core files) | `swingKindOf` | func | r1 | shots |
| `Action` | `gate` | method | c9 | channel command death kernel party |
| `Action` | `interrupts` | field | r1 w1 | kernel pvp |
| `Action` | `item` | field | r10 w8 | dyes enchant items kernel multisell raise recipe supplytrip |
| `Action` | `kind` | field | r69 w76 | ads channel chat classchange combat command corpse craft crystal death dyes enchant engage exchange follow gear inspect items kernel loot market multisell newbie party pvp raise recipe rotation servitor sevensigns shadow shop spoil store supplytrip support trade trainer travel valuables visit walker warehouse weight |
| `Action` | `learn` | field | r1 w1 | recipe |
| `Action` | `object` | field | r56 w30 | classchange combat corpse crystal dyes exchange gear kernel loot market multisell newbie pvp raise rotation servitor sevensigns shadow shop spoil support trade trainer travel valuables visit warehouse |
| `Action` | `opens` | field | r1 w1 | kernel rotation |
| `Action` | `payload` | field | r6 w76 | ads channel chat classchange combat command corpse craft crystal death dyes enchant follow inspect items kernel loot market multisell party pvp raise recipe rotation servitor sevensigns shop spoil store support trade trainer valuables warehouse |
| `Action` | `skill` | field | r16 w5 | corpse kernel pvp raise rotation servitor spoil support |
| `Action` | `walk` | field | r8 w5 | engage kernel walker |
| `Action` | `yes` | field | r3 w3 | kernel party pvp |
| `AdBoard` | `last` | field | w1 | ads |
| `AdBoard` | `perHour` | field | w1 | ads |
| `AdBoard` | `regionGap` | field | w1 | ads |
| `Authority` | `ask` | method | c1 | command |
| `Authority` | `knowsName` | method | c1 | party |
| `BrainConfig` | `account` | field | r1 | kernel |
| `BrainConfig` | `burstSkips` | field | r1 | kernel |
| `BrainConfig` | `chat` | field | r8 w1 | chat craft kernel party |
| `BrainConfig` | `link` | field | r51 | command craft death demand kernel party pvp restraint status supplytrip workshop |
| `BrainConfig` | `log` | field | r29 w1 | customersale demand handover kernel party project scrollsale spots workshop |
| `BrainConfig` | `markers` | field | r15 w1 | chat craft kernel party pvp whispers |
| `BrainConfig` | `preset` | field | r2 | danger kernel |
| `BrainConfig` | `projects` | field | r34 w1 | chain clan handover inspect kernel market project status |
| `BrainConfig` | `valuables` | field | r46 w1 | ads inspect kernel status store valuables warehouse whispers |
| `Buff` | `fits` | method | c2 | party support |
| `Buff` | `fromTable` | method | c2 | kernel party |
| `ChallengeHolds` | `claim` | method | c1 | pvp |
| `ChallengeHolds` | `hold` | method | c1 | pvp |
| `ChallengeHolds` | `sent` | method | c1 | pvp |
| `Channel` | `asked` | field | w1 | channel |
| `Channel` | `askedAt` | field | r2 w2 | channel |
| `Channel` | `listAsked` | field | r2 w1 | channel |
| `Channel` | `listed` | field | r2 | channel |
| `Channel` | `listedAt` | field | r1 | channel |
| `ChannelParty` | `askedAt` | field | w1 | channel |
| `ChannelParty` | `due` | method | c1 | channel |
| `ClassKind` | `fits` | method | c2 | shop usemeter |
| `Command` | `loot` | method | c1 | party |
| `CorpseKit` | `any` | method | c1 | corpse |
| `CorpseKit` | `has` | method | c2 | corpse |
| `CraftBoard` | `clans` | field | w1 | craft |
| `GearClass` | `swaps` | method | c1 | gear |
| `GearClass` | `weaponRank` | method | c6 | gear shadow |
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
| `LeadPolicy` | `withDefaults` | method | c14 | party supplytrip travel |
| `Ledger` | `huntWorth` | method | c3 | customersale hunt |
| `MeleePolicy` | `allows` | method | c2 | combat rest |
| `Nav` | `closed` | method | c3 | spots walker |
| `Nav` | `doorChanges` | method | c2 | walker |
| `Object` | `move` | field | r4 | follow pvp |
| `OlympiadPolicy` | `day` | method | c1 | pvp |
| `OlympiadPolicy` | `open` | method | c1 | pvp |
| `OutcomeQueue` | `ch` | field | w1 | outcome |
| `PartyClaims` | `byBot` | field | w1 | party |
| `PartyClaims` | `byLeader` | field | w1 | party |
| `PartyClaims` | `callFare` | method | c1 | party |
| `PartyClaims` | `carried` | field | w1 | party |
| `PartyClaims` | `carries` | method | c1 | party |
| `PartyClaims` | `carry` | method | c1 | party |
| `PartyClaims` | `claim` | method | c1 | party |
| `PartyClaims` | `claimPending` | method | c1 | party |
| `PartyClaims` | `claimRoom` | method | c1 | party |
| `PartyClaims` | `dropFares` | method | c2 | party |
| `PartyClaims` | `fare` | method | c2 | party |
| `PartyClaims` | `fareState` | method | c1 | party |
| `PartyClaims` | `fares` | field | w1 | party |
| `PartyClaims` | `held` | method | c4 | party |
| `PartyClaims` | `listTurn` | method | c2 | party |
| `PartyClaims` | `openFares` | method | c1 | party |
| `PartyClaims` | `purse` | method | c1 | party |
| `PartyClaims` | `release` | method | c4 | party |
| `PartyClaims` | `releaseRoom` | method | c3 | party |
| `PartyClaims` | `roomJoins` | field | w1 | party |
| `PartyClaims` | `setPurse` | method | c1 | party |
| `PartyClaims` | `settle` | method | c1 | party |
| `PartyClaims` | `settleFare` | method | c2 | party |
| `PartyClaims` | `takeFare` | method | c1 | party |
| `Persona` | `has` | method | c25 | clan command craft death kernel multisell party project pvp spoil status store supplytrip town townprep travel weight workshop |
| `Persona` | `openRestLevels` | method | c2 | rest |
| `Persona` | `override` | method | c1 | kernel |
| `ProjectInspection` | `clone` | method | c1 | inspect |
| `RaiseClaims` | `claim` | method | c3 | raise |
| `RaiseClaims` | `release` | method | c1 | raise |
| `RoomPolicy` | `withDefaults` | method | c3 | party |
| `SelfState` | `aheadLead` | method | c2 | walker |
| `SelfState` | `answerLag` | field | w1 | walker |
| `SelfState` | `arrival` | method | c4 | walker |
| `SelfState` | `castEnd` | field | r13 | party pvp supplytrip walker |
| `SelfState` | `coolEnd` | field | w1 | pvp |
| `SelfState` | `deathPenaltyKnown` | field | r2 | death starter |
| `SelfState` | `lag` | method | c1 | walker |
| `SelfState` | `move` | field | r5 | escape pvp usemeter walker |
| `SelfState` | `moved` | method | c1 | walker |
| `SevenSignsPolicy` | `member` | method | c1 | sevensigns |
| `SevenSignsPolicy` | `seal` | method | c1 | sevensigns |
| `SpotPolicy` | `aggroAbove` | method | c1 | spots |
| `SpotPolicy` | `fits` | method | c3 | spots starter strand |
| `SpotPolicy` | `fitsBand` | method | c4 | party spots |
| `SpotPolicy` | `wideBand` | method | c2 | party |
| `SpotRegistry` | `claim` | method | c1 | command |
| `SpotRegistry` | `claimN` | method | c7 | demand earn spots |
| `SpotRegistry` | `claimOverN` | method | c5 | demand spots starter |
| `SpotRegistry` | `claimTiers` | method | c3 | earn spots starter |
| `SpotRegistry` | `farmBesideN` | method | c1 | spots |
| `SpotRegistry` | `hasRoomFor` | method | c3 | spots travel |
| `SpotRegistry` | `index` | method | c1 | command |
| `SpotRegistry` | `leaveBesideN` | method | c1 | spots |
| `SpotRegistry` | `overCap` | method | c1 | demand |
| `SpotRegistry` | `points` | field | r2 | spots |
| `SpotRegistry` | `releaseN` | method | c1 | spots |
| `SpotRegistry` | `reweigh` | method | c1 | party |
| `SpotRegistry` | `spots` | field | r23 w35 | death demand earn farm gear hunt outcome party rest spots status strand travel undead |
| `SpotRegistry` | `withinLimit` | method | c3 | demand travel |
| `StatWeights` | `score` | method | c3 | gear |
| `Step` | `fromTable` | method | c3 | kernel |
| `Step` | `passes` | method | c7 | pvp rotation |
| `Step` | `rank` | method | c9 | combat finisher pvp rotation |
| `StoreRegistry` | `claim` | method | c1 | store |
| `StoreRegistry` | `claimHandover` | method | c2 | customersale handover |
| `StoreRegistry` | `claimWant` | method | c4 | demand |
| `StoreRegistry` | `doneHandover` | method | c5 | handover |
| `StoreRegistry` | `hasRoom` | method | c1 | store |
| `StoreRegistry` | `index` | field | r2 | ledger market |
| `StoreRegistry` | `leave` | method | c1 | store |
| `StoreRegistry` | `postCraftHandover` | method | c1 | party |
| `StoreRegistry` | `postHandover` | method | c1 | handover |
| `StoreRegistry` | `postHandoverFor` | method | c1 | scrollsale |
| `StoreRegistry` | `postItemSale` | method | c1 | customersale |
| `StoreRegistry` | `publish` | method | c1 | store |
| `StoreRegistry` | `readyHandover` | method | c2 | customersale handover |
| `StoreRegistry` | `release` | method | c1 | store |
| `StoreRegistry` | `releaseHunt` | method | c1 | demand |
| `StoreRegistry` | `releaseWant` | method | c1 | demand |
| `StoreRegistry` | `setDemand` | method | c1 | market |
| `StoreRegistry` | `setNextGrade` | method | c1 | market |
| `StoreRegistry` | `setProjects` | method | c1 | market |
| `StoreRegistry` | `setRoster` | method | c2 | workshop |
| `StoreRegistry` | `setSources` | method | c1 | market |
| `StoreRegistry` | `setStock` | method | c2 | workshop |
| `StoreRegistry` | `setWants` | method | c1 | demand |
| `StoreRegistry` | `snapshot` | method | c1 | market |
| `StoreRegistry` | `town` | method | c13 | customersale handover market scrollsale store valuables workshop |
| `StoreRegistry` | `townPoint` | method | c2 | customersale scrollsale |
| `Thresholds` | `override` | method | c1 | kernel |
| `Trade` | `added` | field | r6 w1 | handover party trade |
| `Trade` | `cancelAt` | field | r2 w1 | trade |
| `Trade` | `confirmed` | field | r9 w1 | handover party trade |
| `Trade` | `offer` | field | r7 w2 | trade |
| `Trade` | `sale` | field | r1 w1 | trade valuables |
| `Trade` | `valuable` | field | r4 w1 | trade valuables |
| `TradePolicy` | `exempt` | method | c2 | trade |
| `TravelMap` | `aggro` | field | w1 | travel |
| `TravelMap` | `aggroOf` | method | c2 | death pvp |
| `TravelMap` | `arrows` | field | r7 w1 | arrows engage shop travel |
| `TravelMap` | `arrowsOf` | method | c2 | pvp |
| `TravelMap` | `bosses` | field | r1 w2 | travel |
| `TravelMap` | `buffPotions` | field | r1 w1 | buffpotion travel |
| `TravelMap` | `castRanges` | field | r1 w1 | engage travel |
| `TravelMap` | `cheapest` | field | r29 w1 | crystal death demand dyes exchange gear hunt market project shop store townprep trade travel valuables |
| `TravelMap` | `classes` | field | r7 w1 | gear party pvp travel |
| `TravelMap` | `corpseTime` | method | c2 | corpse spoil |
| `TravelMap` | `corpseTimes` | field | w1 | travel |
| `TravelMap` | `craftItems` | field | r6 w1 | craft crystal hunt travel workshop |
| `TravelMap` | `crystallizeWant` | method | c2 | crystal workshop |
| `TravelMap` | `crystals` | field | r10 w1 | clan crystal gear shop travel |
| `TravelMap` | `drops` | field | r3 w1 | demand hunt travel |
| `TravelMap` | `dualGear` | field | r4 w1 | crystal exchange market travel |
| `TravelMap` | `dungeonGates` | field | r1 w1 | travel |
| `TravelMap` | `dyes` | field | r2 | dyes valuables |
| `TravelMap` | `effectRates` | method | c2 | gear |
| `TravelMap` | `gate` | method | c5 | travel |
| `TravelMap` | `gatekeepers` | field | r7 w4 | gear party supplytrip town travel |
| `TravelMap` | `gear` | field | r37 w1 | crystal exchange gear market shop travel workshop |
| `TravelMap` | `grades` | field | r1 w1 | scrollsale travel |
| `TravelMap` | `guards` | field | r2 w1 | pvp travel |
| `TravelMap` | `healSps` | field | r1 w1 | gear travel |
| `TravelMap` | `heals` | field | r1 w1 | danger travel |
| `TravelMap` | `hennas` | field | r4 | dyes gear |
| `TravelMap` | `herbs` | field | r1 w1 | lootslots travel |
| `TravelMap` | `hopDests` | method | c1 | town |
| `TravelMap` | `isSet` | method | c2 | gear |
| `TravelMap` | `itemLabel` | method | c6 | ads whispers |
| `TravelMap` | `itemName` | method | c2 | whispers |
| `TravelMap` | `itemNames` | field | r3 w2 | craft travel |
| `TravelMap` | `keepers` | field | r13 w1 | chain gear project travel valuables warehouse weight workshop |
| `TravelMap` | `killValues` | field | r2 w1 | earn spots travel |
| `TravelMap` | `levelOf` | method | c2 | death restraint |
| `TravelMap` | `luxuryGear` | field | r2 w1 | exchange market travel |
| `TravelMap` | `maxCharges` | field | w1 | travel |
| `TravelMap` | `maxChargesOf` | method | c2 | combat kernel |
| `TravelMap` | `monsterOf` | method | c1 | finisher |
| `TravelMap` | `monsters` | field | w1 | travel |
| `TravelMap` | `multisellSources` | method | c3 | crystal exchange shadow |
| `TravelMap` | `multisells` | field | r2 w1 | travel |
| `TravelMap` | `noSell` | field | r2 w1 | shop travel |
| `TravelMap` | `npcLevels` | field | w1 | travel |
| `TravelMap` | `npcSells` | method | c3 | gear usemeter |
| `TravelMap` | `offensive` | method | c1 | pvp |
| `TravelMap` | `potions` | field | w1 | travel |
| `TravelMap` | `prices` | field | r38 w1 | craft crystal customersale demand exchange hunt ledger market project scrollsale store trade travel workshop |
| `TravelMap` | `products` | field | r1 w1 | craft travel |
| `TravelMap` | `raidBoss` | method | c1 | loot |
| `TravelMap` | `reagentOf` | method | c1 | reagents |
| `TravelMap` | `reagents` | field | w1 | travel |
| `TravelMap` | `recipes` | field | r68 w1 | clan craft crystal handover market party project scrollsale shots store travel workshop |
| `TravelMap` | `refFighter` | method | c2 | pvp |
| `TravelMap` | `refMob` | method | c1 | gear |
| `TravelMap` | `refMobs` | field | w1 | travel |
| `TravelMap` | `refStep` | method | c1 | pvp |
| `TravelMap` | `restartRegion` | method | c3 | ads valuables |
| `TravelMap` | `restarts` | field | r1 w1 | escape travel |
| `TravelMap` | `scrollSources` | field | r1 w1 | inspect travel |
| `TravelMap` | `servitors` | field | r2 w1 | servitor travel |
| `TravelMap` | `setFuncs` | method | c2 | gear |
| `TravelMap` | `setHennas` | method | c1 | travel |
| `TravelMap` | `setPieces` | field | r4 w1 | gear travel |
| `TravelMap` | `setSkills` | field | r2 w1 | gear travel |
| `TravelMap` | `sets` | field | r6 w1 | gear travel |
| `TravelMap` | `shadowWeapons` | field | r4 w1 | shadow travel |
| `TravelMap` | `shadows` | field | r2 w1 | shadow travel valuables |
| `TravelMap` | `shopGear` | field | r3 w2 | market travel |
| `TravelMap` | `shops` | field | r6 w1 | gear shop travel usemeter |
| `TravelMap` | `shots` | field | r3 w1 | craft shots travel |
| `TravelMap` | `skillStackOf` | method | c2 | rotation |
| `TravelMap` | `skillStacks` | field | w1 | travel |
| `TravelMap` | `skills` | field | r15 w1 | corpse danger gear hunt party pvp servitor travel |
| `TravelMap` | `spawnedSold` | field | r22 w1 | buffpotion crystal exchange market project raise reagents shop store travel usemeter workshop |
| `TravelMap` | `spawns` | field | r19 w2 | gear multisell newbie shop trainer travel usemeter valuables visit warehouse workshop |
| `TravelMap` | `spoilValues` | field | r1 w1 | spots travel |
| `TravelMap` | `stackOf` | method | c1 | buffpotion |
| `TravelMap` | `stackable` | field | r4 w1 | shop store travel valuables |
| `TravelMap` | `stacks` | field | w1 | travel |
| `TravelMap` | `supply` | field | w1 | travel |
| `TravelMap` | `trainers` | field | r1 w1 | kernel travel |
| `TravelMap` | `tripTaken` | method | c1 | party |
| `TravelMap` | `undead` | field | w1 | travel |
| `TravelMap` | `undeadOf` | method | c1 | kernel |
| `TravelMap` | `undeadSpot` | method | c2 | danger undead |
| `TravelMap` | `unwielded` | field | w1 | travel |
| `TravelMap` | `unworn` | field | w1 | travel |
| `TravelMap` | `valueScore` | method | c5 | ads valuables |
| `TravelMap` | `weapons` | field | r6 w1 | market shots travel |
| `TravelMap` | `weights` | field | r27 w1 | buffpotion clan craft gear loot project pvp sevensigns shots supplytrip trade travel usemeter weight |
| `TravelMap` | `whisperNames` | method | c3 | whispers |
| `TravelMap` | `worthCrystallizing` | method | c4 | crystal workshop |
| `TravelMap` | `zones` | field | r15 w3 | handover party pvp townnames travel |
| `ValuablePolicy` | `lowered` | method | c1 | valuables |
| `ValuablePolicy` | `valuable` | method | c1 | valuables |
| `WorkshopInspection` | `clone` | method | c1 | inspect |
| `World` | `attacking` | method | c17 | combat death kernel pvp servitor store supplytrip |
| `World` | `gen` | field | r3 | gear |
| `World` | `gradePenalty` | method | c3 | inspect status weight |
| `World` | `heldSwing` | field | w1 | kernel |
| `World` | `hitBy` | method | c1 | pvp |
| `World` | `holdSkill` | method | c3 | combat kernel raise |
| `World` | `lastHit` | field | r1 | death |
| `World` | `membersAlive` | method | c2 | death |
| `World` | `monster` | method | c9 | farm loot party restraint servitor |
| `World` | `motionOf` | method | c1 | combat |
| `World` | `object` | method | c88 | cast combat corpse death earn engage exchange kernel loot market party pvp raise sevensigns shadow spoil support trainer visit |
| `World` | `skillReady` | field | r2 w1 | corpse raise |
| `World` | `speedOf` | method | c1 | corpse |
| `World` | `swingLength` | method | c5 | pvp |
| `actionKind` | `actAnnounce` | const | r2 | craft kernel |
| `actionKind` | `actAnswer` | const | r2 | craft kernel |
| `actionKind` | `actAnswerClan` | const | r1 | kernel |
| `actionKind` | `actAnswerParty` | const | r1 | kernel |
| `actionKind` | `actAnswerTrade` | const | r2 | trade |
| `actionKind` | `actAppear` | const | r2 | kernel |
| `actionKind` | `actAttack` | const | r6 | combat kernel pvp walker |
| `actionKind` | `actAutoShot` | const | r2 | items kernel |
| `actionKind` | `actAutoShotOff` | const | r2 | items kernel |
| `actionKind` | `actBuyItem` | const | r2 | shop |
| `actionKind` | `actBypass` | const | r16 | classchange dyes multisell newbie pvp sevensigns shop trainer travel visit warehouse |
| `actionKind` | `actCast` | const | r8 | corpse kernel pvp raise rotation spoil support |
| `actionKind` | `actChangeLeader` | const | r1 | party |
| `actionKind` | `actChannelAsk` | const | r2 | channel |
| `actionKind` | `actChatReply` | const | r2 | chat kernel |
| `actionKind` | `actCraft` | const | r2 | craft recipe |
| `actionKind` | `actCrystallize` | const | r2 | craft crystal |
| `actionKind` | `actDlgAnswer` | const | r2 | death kernel |
| `actionKind` | `actDrop` | const | r3 | loot weight |
| `actionKind` | `actDuelAnswer` | const | r3 | kernel pvp |
| `actionKind` | `actDuelStart` | const | r2 | kernel pvp |
| `actionKind` | `actEmote` | const | r1 | kernel |
| `actionKind` | `actEnchant` | const | r2 | enchant |
| `actionKind` | `actHennaEquip` | const | r4 | dyes |
| `actionKind` | `actHennaUnequip` | const | r4 | dyes |
| `actionKind` | `actHold` | const | r11 | chat command death dyes kernel party |
| `actionKind` | `actInviteParty` | const | r1 | party |
| `actionKind` | `actItemList` | const | r1 | inspect |
| `actionKind` | `actKeepalive` | const | r1 | kernel |
| `actionKind` | `actLearnSkill` | const | r2 | trainer |
| `actionKind` | `actLeaveParty` | const | r1 | kernel |
| `actionKind` | `actLogout` | const | r1 | kernel |
| `actionKind` | `actMakeInfo` | const | r2 | market |
| `actionKind` | `actMove` | const | r9 | combat engage kernel pvp walker |
| `actionKind` | `actMultiSellChoose` | const | r6 | exchange multisell sevensigns shadow |
| `actionKind` | `actOrder` | const | r3 | market |
| `actionKind` | `actOustParty` | const | r1 | party |
| `actionKind` | `actPickup` | const | r2 | loot |
| `actionKind` | `actRecipeBook` | const | r2 | recipe |
| `actionKind` | `actRestart` | const | r3 | kernel |
| `actionKind` | `actRoomAnswer` | const | r2 | party |
| `actionKind` | `actRoomExit` | const | r2 | party |
| `actionKind` | `actRoomJoin` | const | r2 | party |
| `actionKind` | `actRoomList` | const | r2 | party |
| `actionKind` | `actRoomRelist` | const | r2 | party |
| `actionKind` | `actRoomWithdraw` | const | r2 | party |
| `actionKind` | `actSay` | const | r2 | ads kernel |
| `actionKind` | `actSelect` | const | r6 | combat market pvp rotation trainer visit |
| `actionKind` | `actSellItem` | const | r2 | shop |
| `actionKind` | `actServitorAttack` | const | r3 | kernel servitor |
| `actionKind` | `actServitorStop` | const | r3 | kernel servitor |
| `actionKind` | `actSiegeList` | const | r2 | pvp |
| `actionKind` | `actSitStand` | const | r3 | kernel pvp |
| `actionKind` | `actSkillInfo` | const | r2 | trainer |
| `actionKind` | `actStoreBuy` | const | r2 | market |
| `actionKind` | `actStoreList` | const | r2 | store |
| `actionKind` | `actStoreManage` | const | r3 | store |
| `actionKind` | `actStoreQuit` | const | r2 | store |
| `actionKind` | `actStoreSell` | const | r2 | market |
| `actionKind` | `actStoreTitle` | const | r2 | store |
| `actionKind` | `actTalk` | const | r12 | kernel market multisell sevensigns shop trainer visit walker warehouse |
| `actionKind` | `actTargetCancel` | const | r3 | pvp |
| `actionKind` | `actTell` | const | r1 | command |
| `actionKind` | `actTradeAdd` | const | r2 | trade |
| `actionKind` | `actTradeCancel` | const | r2 | trade |
| `actionKind` | `actTradeConfirm` | const | r2 | trade |
| `actionKind` | `actTradeRequest` | const | r2 | trade valuables |
| `actionKind` | `actUseItem` | const | r9 | enchant gear items kernel raise recipe supplytrip walker |
| `actionKind` | `actUserCommand` | const | r3 | death kernel walker |
| `actionKind` | `actWalkRun` | const | r2 | follow kernel |
| `actionKind` | `actWarehouseDeposit` | const | r2 | warehouse |
| `actionKind` | `actWarehouseWithdraw` | const | r2 | warehouse |
| `actionKind` | `actionKind` | type | r2 | dyes kernel |
| `botLink` | `board` | field | r3 w1 | status |
| `botLink` | `crafter` | field | r1 w2 | craft kernel |
| `botLink` | `duels` | field | r1 w3 | pvp |
| `botLink` | `leaders` | field | r2 w2 | party |
| `botLink` | `listed` | field | r3 w2 | party |
| `botLink` | `mail` | field | r1 | kernel |
| `botLink` | `order` | field | r2 w4 | command party status |
| `botLink` | `party` | field | r42 w5 | death demand party restraint status supplytrip |
| `botLink` | `partyLeft` | field | r1 w4 | death party status |
| `botLink` | `workshopHold` | field | r1 w1 | kernel workshop |
| `buffPotion` | `buffPotion` | type | r2 | buffpotion |
| `buffPotion` | `lasts` | field | r2 | buffpotion |
| `buffPotion` | `stack` | field | r1 | buffpotion |
| `clanBoard` | `clanBoard` | type | r1 | craft |
| `connLost` | `connLost` | type | r1 | kernel |
| `connLost` | `err` | field | r1 | kernel |
| `decodeError` | `decodeError` | type | r2 | decodeskip |
| `decodeError` | `err` | field | w2 | decodeskip |
| `decodeError` | `key` | field | w2 | decodeskip |
| `decodeError` | `length` | field | w2 | decodeskip |
| `decodeError` | `login` | field | w1 | decodeskip |
| `decodeError` | `packet` | field | w2 | decodeskip |
| `decodeSkipped` | `decodeSkipped` | type | r1 | kernel |
| `decodeSkipped` | `err` | field | r1 | kernel |
| `decodeSkipped` | `key` | field | r1 | kernel |
| `decodeSkipped` | `length` | field | r1 | kernel |
| `demandPiece` | `demandPiece` | type | r5 | customersale market |
| `demandPiece` | `item` | field | r8 w1 | customersale market store workshop |
| `demandPiece` | `most` | field | w1 | market |
| `demandPiece` | `pays` | field | r3 w1 | customersale market |
| `demandPiece` | `recipe` | field | r3 w1 | market store |
| `demandPiece` | `units` | field | r1 w2 | customersale market |
| `destination` | `at` | field | r7 w2 | gear party town travel |
| `destination` | `cmd` | field | r3 w1 | travel |
| `destination` | `destination` | type | r9 | town travel |
| `destination` | `index` | field | r2 w1 | travel |
| `destination` | `price` | field | r10 w1 | gear party travel |
| `gate` | `gateChat` | const | r3 | ads chat craft |
| `gate` | `gateDrop` | const | r1 | weight |
| `gatekeeper` | `at` | field | r8 w2 | gear party supplytrip town travel |
| `gatekeeper` | `dests` | field | r2 w2 | gear travel |
| `gatekeeper` | `gatekeeper` | type | r4 | travel |
| `gatekeeper` | `npcID` | field | r3 w2 | party town travel |
| `gatekeeper` | `seal` | field | r4 w1 | travel |
| `gradePiece` | `gradePiece` | type | r4 | market |
| `gradePiece` | `item` | field | w1 | market |
| `gradePiece` | `most` | field | w1 | market |
| `gradePiece` | `pays` | field | w1 | market |
| `handoverState` | `handoverClaimed` | const | r1 | handover |
| `handoverState` | `handoverDone` | const | r2 | handover |
| `handoverState` | `handoverPosted` | const | r5 | customersale handover workshop |
| `handoverState` | `handoverReady` | const | r1 | handover |
| `inspectState` | `asked` | field | r1 w1 | inspect |
| `inspectState` | `deadline` | field | r2 w1 | inspect |
| `inspectState` | `due` | method | c1 | kernel |
| `inspectState` | `inspectState` | type | r2 | inspect kernel |
| `inspectState` | `replies` | field | r5 w1 | inspect |
| `inspectState` | `wakeAt` | field | r1 w3 | inspect |
| `ledgerIndex` | `gradeGoal` | method | c1 | market |
| `ledgerIndex` | `sourced` | method | c1 | ledger |
| `line` | `first` | field | r5 | kernel |
| `line` | `second` | field | r3 | kernel |
| `mail` | `answer` | field | r1 | command |
| `mail` | `cmd` | field | r1 | command |
| `mail` | `deadline` | field | r3 | inspect |
| `mail` | `inspect` | field | r3 | command inspect |
| `mail` | `mail` | type | r3 | command inspect kernel |
| `mail` | `queued` | field | r1 | command |
| `marketBuyRow` | `count` | field | w1 | store |
| `marketBuyRow` | `item` | field | r2 w1 | market store |
| `marketBuyRow` | `marketBuyRow` | type | r4 | market store |
| `marketBuyRow` | `price` | field | r1 w1 | market store |
| `marketBuyRow` | `wanted` | field | r1 w1 | market store |
| `marketCraftRow` | `fee` | field | r1 w1 | market store |
| `marketCraftRow` | `marketCraftRow` | type | r3 | scrollsale store |
| `marketCraftRow` | `product` | field | w1 | store |
| `marketCraftRow` | `recipe` | field | r2 w1 | market scrollsale store |
| `marketDemand` | `customer` | field | r3 | customersale |
| `marketDemand` | `marketDemand` | type | r2 | store workshop |
| `marketHandover` | `at` | field | r1 | handover |
| `marketHandover` | `crafter` | field | r6 | handover store |
| `marketHandover` | `crafters` | field | r5 | customersale handover party workshop |
| `marketHandover` | `customer` | field | r7 | customersale handover workshop |
| `marketHandover` | `id` | field | r5 | customersale handover |
| `marketHandover` | `item` | field | r10 | customersale handover scrollsale |
| `marketHandover` | `marketHandover` | type | r13 | customersale handover party scrollsale |
| `marketHandover` | `price` | field | r8 | customersale handover scrollsale workshop |
| `marketHandover` | `recipe` | field | r8 | handover scrollsale store |
| `marketHandover` | `rows` | field | r4 | handover |
| `marketHandover` | `state` | field | r7 | customersale handover workshop |
| `marketHandover` | `town` | field | r5 | customersale handover workshop |
| `marketListing` | `at` | field | r7 | market |
| `marketListing` | `buy` | field | r2 w1 | market store |
| `marketListing` | `craft` | field | r3 w1 | market scrollsale store |
| `marketListing` | `createItem` | field | r2 w2 | market scrollsale store |
| `marketListing` | `kind` | field | r6 w1 | handover market project store |
| `marketListing` | `marketListing` | type | r7 | customersale market party scrollsale store |
| `marketListing` | `maxMP` | field | r1 w1 | market store |
| `marketListing` | `name` | field | w1 | store |
| `marketListing` | `owner` | field | r27 w1 | customersale handover market party project scrollsale store |
| `marketListing` | `sell` | field | r6 w1 | market store |
| `marketListing` | `town` | field | r7 | customersale handover market party scrollsale |
| `marketSellRow` | `count` | field | r4 w1 | market store |
| `marketSellRow` | `enchant` | field | r1 w1 | market store |
| `marketSellRow` | `item` | field | r5 w1 | market store |
| `marketSellRow` | `marketSellRow` | type | r3 | market store |
| `marketSellRow` | `price` | field | r7 w1 | market store |
| `marketView` | `buyRows` | method | c1 | market |
| `marketView` | `demand` | field | r5 | customersale store workshop |
| `marketView` | `handovers` | field | r6 | customersale handover store workshop |
| `marketView` | `huntTotals` | method | c2 | demand |
| `marketView` | `listing` | method | c3 | market |
| `marketView` | `listings` | field | r11 | customersale handover market party project scrollsale |
| `marketView` | `marketView` | type | r2 | kernel market |
| `marketView` | `roster` | field | r3 | customersale scrollsale |
| `marketView` | `version` | field | r1 | market |
| `marketView` | `wants` | field | r2 | customersale scrollsale |
| `marketWant` | `owner` | field | r7 | customersale scrollsale |
| `motion` | `end` | method | c2 | pvp walker |
| `motion` | `to` | field | r7 | escape follow pvp usemeter |
| `motion` | `wet` | method | c1 | walker |
| `multisellList` | `id` | field | r2 | exchange shadow |
| `multisellList` | `name` | field | r6 | crystal exchange |
| `multisellList` | `reach` | field | r8 | exchange multisell shadow |
| `multisellList` | `rows` | field | r4 | crystal exchange shadow |
| `multisellPage` | `bypasses` | field | r2 | shop warehouse |
| `multisellPage` | `multisellPage` | type | r2 | shop warehouse |
| `multisellPages` | `cache` | field | w2 | shop warehouse |
| `multisellPages` | `chatPage` | method | c2 | shop warehouse |
| `multisellPages` | `html` | field | w2 | shop warehouse |
| `multisellPages` | `multisellPages` | type | r3 | shop warehouse |
| `multisellPages` | `read` | method | c2 | shop warehouse |
| `multisellReach` | `bypasses` | field | r2 | exchange shadow |
| `multisellReach` | `inBand` | method | c4 | multisell shadow |
| `multisellReach` | `multisellReach` | type | r4 | exchange shadow |
| `multisellReach` | `npc` | field | r10 | exchange multisell shadow |
| `multisellSource` | `entry` | field | r4 | crystal exchange shadow |
| `multisellSource` | `list` | field | r20 | crystal exchange multisell shadow |
| `multisellSource` | `multisellSource` | type | r8 | exchange gear shadow |
| `pacer` | `allow` | method | c13 | ads channel chat command craft death kernel party weight |
| `pacer` | `lastSent` | field | r2 | kernel |
| `pacer` | `pacer` | type | r1 | kernel |
| `pacer` | `sent` | method | c1 | kernel |
| `partyClaim` | `partyClaim` | type | r1 | party |
| `rosterEntry` | `book` | field | r1 w1 | scrollsale workshop |
| `rosterEntry` | `bookIs` | method | c1 | workshop |
| `rosterEntry` | `createItem` | field | r2 w1 | scrollsale workshop |
| `rosterEntry` | `owner` | field | r6 w1 | customersale scrollsale workshop |
| `rosterEntry` | `rosterEntry` | type | r3 | customersale workshop |
| `rosterEntry` | `sameHead` | method | c1 | workshop |
| `rosterEntry` | `skip` | field | r1 w1 | scrollsale workshop |
| `rosterEntry` | `town` | field | r4 w1 | customersale scrollsale workshop |
| `stackEffect` | `kind` | field | r4 | buffpotion rotation |
| `stackEffect` | `order` | field | r6 | buffpotion rotation |
| `stackEffect` | `stackEffect` | type | r1 | buffpotion |
| `statusBoard` | `at` | field | r1 w1 | status |
| `statusBoard` | `load` | method | c1 | status |
| `statusBoard` | `store` | method | c1 | status |
| `stockCount` | `count` | field | w1 | workshop |
| `stockCount` | `item` | field | w1 | workshop |
| `stockCount` | `stockCount` | type | r4 | workshop |
| `swingKind` | `swingBow` | const | r1 | usemeter |
| `swingKind` | `swingDual` | const | r1 | usemeter |
| `swingKind` | `swingKind` | type | r2 | core shots |
| `tell` | `clan` | field | r1 w1 | craft |
| `tell` | `cmd` | field | r8 w2 | command craft |
| `tell` | `name` | field | r19 w2 | command craft party pvp |
| `tell` | `sender` | field | r3 w2 | command craft |
| `tell` | `tell` | type | r9 | command craft party pvp |
| `valueScore` | `r` | field | r1 | valuables |
| `valueScore` | `ref` | field | r4 | valuables |
| `valueScore` | `v` | field | r1 | ads |
| `valueScore` | `w` | field | r2 | valuables |
| `verdict` | `ok` | field | r1 | command |
| `verdict` | `tell` | field | r2 | command |
| `verdict` | `verdict` | type | r3 | command kernel |
| `wantPiece` | `item` | field | r3 w3 | customersale demand ledger market scrollsale |
| `wantPiece` | `price` | field | r4 w3 | customersale demand ledger market scrollsale |
| `wantPiece` | `units` | field | w3 | demand ledger market |
| `wantPiece` | `wantPiece` | type | r12 | demand ledger market |
| `wantTotal` | `found` | field | r1 | demand |
| `wantTotal` | `price` | field | r2 | demand |
| `wantTotal` | `room` | method | c1 | demand |

## Files by feature

| feature | files |
| --- | --- |
| ads | ads.go |
| arrows | arrows.go |
| buffpotion | buffpotion.go |
| cast | cast_sight.go |
| chain | chain_withdraw.go |
| channel | channel.go |
| chat | chat.go |
| clan | clanmember.go |
| classchange | classchange.go |
| combat | combat_rules.go |
| command | command.go mailbox.go |
| core | authority.go branch.go challengeholds.go character.go clan.go clock.go combat_world.go dial.go dial_linux.go dialog.go doc.go doortable.go events.go forwards.go game.go gate.go groundclaims.go harness.go itemindex.go kits_archers.go kits_daggers.go kits_fighter.go kits_healers.go kits_heavy.go kits_mystic.go kits_nukers.go kits_profession.go kits_pvp_archers.go kits_pvp_daggers.go kits_pvp_fighter.go kits_pvp_healers.go kits_pvp_heavy.go kits_pvp_nukers.go kits_pvp_songs.go kits_pvp_tanks.go kits_pvp_tyrant.go kits_second.go kits_servitor.go kits_songs.go kits_tanks.go kits_tyrant.go ledger.go ledger_orders.go login.go marketboard.go marketboard_report.go meter.go multisell_index.go navmetrics.go navopen.go pacing.go party.go persona_parts.go pvp_wire.go raiseclaims.go reader.go recorder.go session.go skilltable.go spotregistry.go spotwater.go storemsg.go storeregistry.go supply.go valuables_score.go world.go |
| corpse | corpse.go |
| craft | craftboard.go crafter.go crafter_make.go crafter_status.go craftorder.go |
| crystal | crystal_c.go crystal_supply.go crystallize.go |
| customersale | customersale.go |
| danger | danger.go |
| death | death.go deathbreaker.go deathlog.go deathpenalty.go deathtrail.go |
| decodeskip | decodeskip.go |
| demand | demandhunt.go demandparty.go |
| dyes | dyes.go henna.go |
| earn | earn.go earn_giveup.go |
| enchant | enchant.go |
| engage | engage.go |
| escape | escape_town.go |
| exchange | exchange.go |
| farm | farm.go |
| finisher | finisher.go |
| follow | follow.go |
| gear | gear.go gear_model.go gear_plan_cache.go gear_second.go gear_sets.go gear_town.go |
| giveup | giveup.go |
| handover | handover.go |
| hunt | hunt.go |
| hunter | hunter.go |
| inspect | inspect.go inspect_market.go |
| items | items.go |
| kernel | alarm.go brain.go build.go escape.go holds.go rules.go |
| ledger | ledger_sources.go |
| loot | loot.go |
| lootslots | lootslots.go |
| market | market.go market_listing.go market_order.go market_peek.go market_sell.go market_trip.go |
| multisell | multisell_counts.go multisell_town.go multisell_trip.go |
| newbie | newbie.go |
| outcome | outcome.go |
| party | party_buffer.go party_danger.go party_member_fit.go party_pull.go party_town.go partycall.go partyclaim.go partyfare.go partyhunt.go partylead.go partyloot.go partymatch.go partyplayers.go partyslot.go partyspot.go partystrand.go partytravel.go |
| project | project.go project_priority.go |
| pvp | pvp_area.go pvp_arena.go pvp_breakoff.go pvp_counters.go pvp_cpstock.go pvp_finding.go pvp_gear.go pvp_ground.go pvp_guards.go pvp_karma.go pvp_layer.go pvp_olympiad.go pvp_party.go pvp_party_duel.go pvp_refgear.go pvp_siege.go pvp_sighted.go pvp_summon.go pvp_world.go |
| raise | raise.go |
| reagents | reagents.go |
| recipe | recipe.go |
| rest | rest_levels.go rest_party.go |
| restraint | restraint.go |
| rotation | rotation.go |
| scrollsale | scrollsale.go |
| servitor | servitor_model.go servitor_orders.go servitor_upkeep.go servitor_world.go |
| sevensigns | sevensigns.go sevensigns_priest.go |
| shadow | shadow.go |
| shop | budget.go shop.go |
| shots | shotore.go shots.go |
| spoil | spoil.go |
| spots | spot_value.go spotpoints.go spots.go spots_ashore.go spots_farwalk.go spots_nospot.go |
| starter | starter.go |
| status | status.go |
| store | store.go store_buy.go store_iterate.go store_manufacture.go store_sell.go |
| strand | strand.go |
| supplytrip | supplytrip.go |
| support | support.go |
| swim | swim_budget.go |
| town | town.go |
| townnames | townnames.go |
| townprep | townprep.go |
| trade | trade.go |
| trainer | trainer.go |
| travel | travel.go |
| undead | undead.go |
| usemeter | usemeter.go |
| valuables | valuables.go valuables_hold.go valuables_look.go valuables_round.go valuables_trade.go |
| visit | visit.go |
| walker | walker.go walker_ahead.go walker_meter.go walker_wake.go water_escape.go |
| warehouse | warehouse.go |
| weight | overweight.go weightpenalty.go weightstash.go |
| whispers | whispers.go |
| workshop | workshop.go workshop_craft.go workshop_session.go |
