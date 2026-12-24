# The workshop, the recipe project and the scroll sale, live (`workshop-live`)

Notes of the `workshop-live` lane (part of #1163 and #1164). The workshop (`docs/new-brain/workshop.md`, #1524), the
recipe project and the scroll sale (`docs/new-brain/project.md`, #1526) and the buy, products and manufacture stores
(`docs/new-brain/storesessions.md`, #1530) are on the new brain; this lane plays them in the four live scenarios that
need them, on the new brain, beside the zero arm's unchanged tests.

## The persona

None, and no preset. The arm is the new brain's session over the scenario's own persona: `workshopPersona` (the
`WorkshopPersona` preset cut for the scenario: store sessions of `marketSession`, a one-hour town spell, no trainer, no
shop, no supplies), `projectFarmerPersona` and `saleFarmerPersona` (`DefaultPersona` cut by `customerPersona`, the
newbie spots, no errands, and the trip's hand-off hook). `brain.Supports` accepts all of them (every feature of
`DefaultPersona` has an entry now): `TestWorkshopArmPersonasAreSupported` pins it in the non-live tier, so a live run is
not refused after its login (`botclient.ErrBrainRefused`).

## The arms

`internal/e2e/workshop_arms_live_test.go`: `armWorkshopNewBrain` (suffix `n`, `brain.Session`, no persona) and
`armWorkshopCustomerPresent` (suffix `w`, the zero arm's customer on the present brain, for the mixed run). Each
scenario is a function over an arm (`liveMarketProject`, `liveMarketScrollSale`, `liveWorkshopCrystalC`,
`liveMarketWorkshopOn`), its zero arm's test unchanged (`armPresent`).

| Test | Workshop | Other bot |
| --- | --- | --- |
| `TestLiveMarketWorkshopWorkshopNewBrain` | new | the zero arm's customer, present (`mkww2`) |
| `TestLiveMarketWorkshopAllNewBrain` | new | the hunter at the market, new (`armMarketNewBrain`: `mkwn2`) |
| `TestLiveMarketProjectNewBrain` | new | the project farmer, new (`mkpn2`) |
| `TestLiveMarketScrollSaleNewBrain` | new | the sale farmer, new (`mksn2`) |
| `TestLiveWorkshopCrystalCNewBrain` | new (the only bot) | none (`wccn1`) |
| `TestLiveDemandPartyScavengerNewBrain` | the zero arm's, present (`demandWorkshop`) | the Scavenger and the healer, new (`armDemandNewBrain`, suffix `s`) |
| `TestLiveDemandScrollShotsScavengerNewBrain` | the same | the Scavenger and the customer, new (`armDemandNewBrain`) |

The workshop's own account is the group's, shared by the arms (`runWorkshop` trims what an earlier run left and
`parkAt` forgets the recipes the scenario has it learn); the arms run one at a time by the scenario's locks (`marketTI`,
`newbieSpots`), and the Crystal C arms by `giranCrystal`, a lock the zero arm now takes too (it had none: the two
Warsmiths would have shared Giran's blacksmith). `workshopSetup.sessionBrain` is the workshop's brain; it is not
`workshopSetup.session`, the length of a store session. The customer arms of `TestLiveMarketWorkshop`
(`...HunterMarket`, `...MarketNewBrain`) keep the present brain's workshop, as market-live left them.

Branch: the nil-persona arm leaves `BrainConfig.Branch` unpinned, as the zero arm does (the farmers and the workshop
play a level 15 fighter and a Dwarven Fighter, where the account draw of #1507 does not reach).

## What ran

The seven arms' results at the head that reviewed them are in the PR body (the logs `e2e-<head>*.log` of the lane's
logs directory); the table below is the first five at `21f7fe1`, before the demand arms. They ran on the live server in one
`go test -v -parallel 2` run of 2,454 s, and all passed, none skipped (log `e2e-21f7fe1.log` of the lane's logs
directory). Every session meter of the log names `brain=new` for the workshop (`mkw1`, `mkp1`, `mks1`) and the farmers
and the customer of the all-new arm, and `brain=present` for the mixed arm's customer.

| Test | Result | What it showed |
| --- | --- | --- |
| `TestLiveMarketWorkshopWorkshopNewBrain` | PASS 422 s | the sell store, the buy store and the workshop opened in turn (2 m 48 s and 2 m 54 s apart), the present customer bought the shirt, sold the textures and ordered its gaiters in 36 s |
| `TestLiveMarketWorkshopAllNewBrain` | PASS 1,434 s (it waited for `marketTI`) | the same with the hunter at the market on the new brain |
| `TestLiveMarketProjectNewBrain` | PASS 1,608 s (it waited for `marketTI`) | the project started, the scroll deposited at the first visit (5 m 58 s), the second visit withdrew it and the workshop learned the shirt by the claim and the trade (13 m 26 s, 1 m 34 s inside the 15 minute bound), the next workshop session listed it and the farmer ordered its shirt in 16 s |
| `TestLiveMarketScrollSaleNewBrain` | PASS 801 s | the farmer posted the Tower Shield scroll at the workshop's want, the trade settled (5 m 40 s), the adena rose and the workshop learned the recipe |
| `TestLiveWorkshopCrystalCNewBrain` | PASS 220 s | one `MultiSellChoose` of 1001 (34 s), one `RequestCrystallizeItem`, 784 Crystal C: the crafting's crystal supply C reads `crafting.Hooks.Workshop`, which the workshop port set (`docs/new-brain/crafting.md`) |

The zero arms were not rerun: no new arm failed, so there was no difference to separate from the server. The zero
arms' tests are the same code with `armPresent` (no brain session, the same accounts, the same persona); the one
change to a zero arm is the lock `giranCrystal` of `TestLiveWorkshopCrystalC`.

## What is left

- `saleTown`'s item half lives only in the project's entry (`docs/new-brain/project.md` decision 9): a persona with the
  market and without the project gets no goal town for a found item sale. The arms here play `DefaultPersona`'s cut, which
  has both, so the scenarios do not reach it.
- The workshop's untested branches (#1523), the stores of the bot's own (`TestLiveStoreSale` and the other store
  scenarios, store-live's) and the Olympiad (pvp-live's).
