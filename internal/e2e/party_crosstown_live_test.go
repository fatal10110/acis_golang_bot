package e2e

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// gludinLanding is where Gludio's gatekeeper lands a traveller in Gludin
// (teleports.xml, npc 30256, 7,300 adena), in town.
var gludinLanding = botclient.Point{X: -80826, Y: 149775, Z: -3043}

const (
	// crossLevel is the healer's level and its leader's: a human mystic
	// heals from 7.
	crossLevel int32 = 8
	// crossAdena is what the GM gives the healer: the fare to Gludin, its
	// way back from there to a spot of its level, and its errands in
	// Gludio meanwhile, all well within.
	crossAdena int32 = 200_000
	// crossPaidBound bounds the healer's status reading the paid trip,
	// crossJoinBound its join, and crossTripBound its trip and its walk
	// to its leader.
	crossPaidBound = time.Minute
	crossJoinBound = 2 * time.Minute
	crossTripBound = 12 * time.Minute
)

// TestLiveBotPartyCrossTown is #995's member trip live: a level 8 human
// mystic healer in Gludio and a level 8 human fighter leader in Gludin,
// 68,000 apart. Given the adena, the healer's Status.PaidTowns holds Gludin;
// it holds a join slot for the fighter, which leads it: the server takes
// the invitation across towns (network/party.go requestJoinParty asks no
// distance, under a refusal check). The healer plays with no spot
// registry, so it neither leaves Gludio for a spot of its own nor joins
// stranded (carried, #946). In the party the healer takes the
// gatekeeper from Gludio to Gludin and walks to its leader, slot kept
// (never PartyLeft "left"), and stands within party range of it. Both are
// fresh characters, so neither carries adena or a spot from an earlier
// run.
func TestLiveBotPartyCrossTown(t *testing.T) {
	t.Parallel()
	liveBotPartyCrossTown(t, armPresent)
}

// TestLiveBotPartyCrossTownHunterParty is TestLiveBotPartyCrossTown for the hunter in a party on
// the present brain (#1162): the healer plays its persona in the Support role.
func TestLiveBotPartyCrossTownHunterParty(t *testing.T) {
	t.Parallel()
	liveBotPartyCrossTown(t, armPartyPresent)
}

// TestLiveBotPartyCrossTownNewBrain is TestLiveBotPartyCrossTownHunterParty on the new brain.
func TestLiveBotPartyCrossTownNewBrain(t *testing.T) {
	t.Parallel()
	liveBotPartyCrossTown(t, armPartyNewBrain)
}

// liveBotPartyCrossTown is the scenario of TestLiveBotPartyCrossTown for the bots of arm.
func liveBotPartyCrossTown(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 20*time.Minute)
	spots, travel, claims := spotRegistry(t, tg), travelMap(t, tg), botclient.NewPartyClaims()
	gm := enterGM(t, ctx, tg)
	brain := func(cfg *botclient.BrainConfig) { cfg.Spots, cfg.Travel, cfg.PartyClaims = spots, travel, claims }
	// The healer runs with no spot registry: stranded in Gludio with no
	// adena, it would join carried (#946), which its leader takes instead.
	healerBrain := func(cfg *botclient.BrainConfig) { cfg.Travel, cfg.PartyClaims = travel, claims }
	healerAcc, leaderAcc := freshAccount(tg, "xth"+arm.suffix), freshAccount(tg, "xtl"+arm.suffix)
	runHealer := func() *farmer {
		return bpRunOn(t, ctx, tg, arm, healerAcc, &botclient.HumanMystic, arm.member(), healerBrain)
	}
	runLeader := func() *farmer {
		return bpRunOn(t, ctx, tg, arm, leaderAcc, &botclient.HumanFighter, arm.leader(), brain)
	}
	healer, leader := runHealer(), runLeader()
	levelTo(t, ctx, gm, healer, crossLevel)
	levelTo(t, ctx, gm, leader, crossLevel)

	// Each recalled to its town and logged out, so its new brain starts
	// there with no spot held.
	gmTeleport(t, ctx, gm, gludioLanding)
	recallBot(t, ctx, tg, gm, healer.name)
	gmTeleport(t, ctx, gm, gludinLanding)
	recallBot(t, ctx, tg, gm, leader.name)
	for _, c := range []struct {
		f    *farmer
		at   botclient.Point
		town string
	}{{healer, gludioLanding, "Gludio"}, {leader, gludinLanding, "Gludin"}} {
		waitFor(t, ctx, c.f.name+" in "+c.town, func() bool { return within(c.f.bot.Status().Position, c.at, 3000) })
		c.f.stop()
	}
	healer, leader = runHealer(), runLeader()

	// The join hold keeps the healer in Gludio, claiming nothing, until
	// its leader's invitation.
	bpOrder(t, ctx, healer.bot, botclient.CommandJoin, leader.name)
	gmTo(t, ctx, gm, healer)
	gmGiveAdena(t, ctx, gm, healer, crossAdena)
	waitForBy(t, ctx, healer.name+" reads a paid trip to Gludin", time.Now().Add(crossPaidBound), func() bool {
		return slices.ContainsFunc(healer.bot.Status().PaidTowns, func(p botclient.Point) bool { return within(p, gludinLanding, 3000) })
	})
	t.Logf("%s in Gludio pays the trip to %v", healer.name, healer.bot.Status().PaidTowns)

	check := partyInviteRefused(leader.watch)
	bpOrder(t, ctx, leader.bot, botclient.CommandLead, healer.name)
	from := leader.watch.Len()
	untilServedBy(t, ctx, healer.name+" joins "+leader.name+"'s party from Gludio", time.Now().Add(crossJoinBound), leader.watch, check, func() string {
		for _, s := range leader.watch.Seen(from) {
			if j, ok := s.Event.(botclient.JoinParty); ok && j.Response == 0 {
				t.Fatalf("%s declined %s's invitation", healer.name, leader.name)
			}
		}
		if st := healer.bot.Status(); st.Leader != leader.name {
			return fmt.Sprintf("leader %q", st.Leader)
		}
		return ""
	})
	if hs, ls := healer.bot.Status(), leader.bot.Status(); within(hs.Position, ls.Position, 20_000) {
		t.Fatalf("%s joined at %v, %s at %v: want them in two towns", healer.name, hs.Position, leader.name, ls.Position)
	}

	waitForBy(t, ctx, healer.name+" by gatekeeper to "+leader.name+" in Gludin", time.Now().Add(crossTripBound), func() bool {
		hs, ls := healer.bot.Status(), leader.bot.Status()
		switch {
		case hs.PartyLeft != "" || hs.Party == "":
			t.Fatalf("%s left its slot (%q) at %v, adena %d", healer.name, hs.PartyLeft, hs.Position, healer.carries(adena))
		case hs.MaxHP > 0 && hs.HP == 0:
			t.Fatalf("%s died at %v", healer.name, hs.Position)
		}
		return hs.Leader == leader.name && !within(hs.Position, gludioLanding, 20_000) && within(hs.Position, ls.Position, bpPartyRange)
	})
	t.Logf("%s stands by %s at %v, %d adena left", healer.name, leader.name, healer.bot.Status().Position, healer.carries(adena))
}
