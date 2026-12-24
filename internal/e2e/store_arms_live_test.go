package e2e

import "github.com/fatal10110/acis_golang_bot/internal/brain"

// The arm of the store's, the valuables' and the CP store's scenarios on the new brain (part of
// #1164): the scenario's own persona (the merchant's, the store bot's, the valuables merchant's,
// the buyers' cut of DefaultPersona) with the new brain's session and no persona of its own, the
// same steps and assertions as the zero arm (armPresent), so a difference between the two is the
// brain's. The suffix is the market and PvP arms' ("n"): a store scenario's account groups (st,
// ms, vm, bss, pcs) are not theirs, and an account name is at most 14 characters (a suffix is
// one).
var armStoreNewBrain = supplyArm{suffix: "n", session: brain.Session}
