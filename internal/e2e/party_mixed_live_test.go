package e2e

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLiveBotPartyMixedNewLeader forms one bot party of both brains (#1162, #1091): the leader
// runs on the new brain and its two mystic members on the present brain and the new one, the
// hunter in a party for all three, the process's one claim table between them. The party forms in
// the organizer's order, the members follow the leader to its spot and its kills pay each of them
// exp, as TestLiveBotPartyForms asserts of one brain.
func TestLiveBotPartyMixedNewLeader(t *testing.T) {
	t.Parallel()
	liveBotPartyMixed(t, "mxa", armPartyNewBrain, armPartyPresent, armPartyNewBrain)
}

// TestLiveBotPartyMixedPresentLeader is TestLiveBotPartyMixedNewLeader with the leader on the
// present brain and its members on the new brain and the present one.
func TestLiveBotPartyMixedPresentLeader(t *testing.T) {
	t.Parallel()
	liveBotPartyMixed(t, "mxb", armPartyPresent, armPartyNewBrain, armPartyPresent)
}

// liveBotPartyMixed is TestLiveBotPartyForms for a leader of arm lead and two members of arms m1
// and m2, accounts of the group and 1-3. The accounts hold no arm suffix: a bot's arm is its brain.
func liveBotPartyMixed(t *testing.T, group string, lead, m1, m2 supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 15*time.Minute)
	gm := enterGM(t, ctx, tg)
	spots, travel, claims := spotRegistry(t, tg), travelMap(t, tg), botclient.NewPartyClaims()
	acc := func(n int) string { a, _ := tg.Account(group, n); return a }
	leader := bpRunOn(t, ctx, tg, lead, acc(1), &botclient.HumanFighter, lead.leader(), func(cfg *botclient.BrainConfig) {
		cfg.Spots, cfg.Travel = spots, travel
		claims.Apply(cfg)
	})
	a := bpRunOn(t, ctx, tg, m1, acc(2), &botclient.HumanMystic, m1.member(), claims.Apply)
	b := bpRunOn(t, ctx, tg, m2, acc(3), &botclient.HumanMystic, m2.member(), claims.Apply)
	bpGather(t, ctx, tg, gm, leader, a, b)
	bpForm(t, ctx, leader, a, b)

	from := bpExpAll(leader, a, b)
	bpGains(t, ctx, "the leader's kills paying every member exp", leader, from, leader, a, b)
	at := leader.bot.Status().Position
	for _, m := range []*farmer{a, b} {
		d := dist(m.bot.Status().Position, at)
		t.Logf("%s gained %d exp, %.0f from the leader", m.name, bpExp(m)-from[m], d)
		if d > 2*bpPartyRange {
			t.Errorf("%s stands %.0f from the leader, want it following", m.name, d)
		}
	}
}
