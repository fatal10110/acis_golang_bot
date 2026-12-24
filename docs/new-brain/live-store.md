# The store's, the valuables' and the CP store's live scenarios on the new brain

Notes of the `store-live` lane (part of #1164; leaves #1092, #1150, #1523, #1531 and the other open items of the group
open). The form is the town, market, craft and PvP lanes': a function over an arm per scenario, the original test
unchanged as the zero arm (the scenario's own persona on the present brain), no `-race`, no default changed.

## The persona

There is none. With every feature of `botclient.Feature` ported, the new brain accepts `DefaultPersona()` and the cuts the
scenarios make of it (`TestNewAcceptsTheStoreLivePersonas`, brain: the merchant, the store bot, the valuables merchant,
the CP buyer, the skin seller and the commanded store bot each pass `Supports`, `New` and `Session` with the travel map,
store registry and ad board the helpers set). The new arm is therefore a session and nothing else:
`armStoreNewBrain = supplyArm{suffix: "n", session: brain.Session}` (`internal/e2e/store_arms_live_test.go`), its persona
nil, so each scenario's helper builds the persona it always did, and `botSetup.session` runs the new brain on it.
No persona, preset or `internal/botclient` change (PQ11).

## The scenarios

Table and reasons: `docs/e2e-live.md`, "The store's, the valuables' and the CP store's scenarios". The arm's account
group is the zero arm's beside the suffix (`stn`, `msn`, `vmn`, `bssn`, `pcsn`); the scripted clients of a scenario are
accounts of that group too.

- `storeBot` (`helpers_m4_live_test.go`) takes the session through `storeSetup.session`; the sale, the follow and the
  merchant swarm call it. `valuablesMerchant` takes the session as a parameter.
- `TestLiveBuyStoreSale` and `TestLivePvPCPStore` run their bot with `runTownBotOn` and the arm; both put a client's store
  on `openGround`, where a bot buys or sells at any store in sight, so their shared functions take `openGroundStore`
  (the lock `TestLiveStoreBuy`'s arms hold) and the two brains' arms of the three scenarios run one at a time. The zero
  arm gains the lock too: harness only, its steps and assertions are unchanged.
- The valuables' buyer is one account for every arm (`vb`, number 1); the three valuables scenarios hold `townNPCs`, which
  serializes all their arms.
- The store, the follow and the merchant scenarios hold `townNPCs` as before.

## Run

See the PR body for the result of each arm at the pushed head. Logs: `e2e-<sha>-a.log` (the store, follow, swarm, buy
store and CP store arms) and `e2e-<sha>-b.log` (the valuables arms), in the lane's `logs` directory. A failure the brain
causes is fixed inside its package if small, else filed.
