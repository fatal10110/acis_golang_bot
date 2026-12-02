package e2e

import (
	"fmt"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// System messages the server refuses a party invitation with
// (acis_golang internal/gameserver/network/party.go requestJoinParty,
// serverpackets/party.go).
const (
	msgInvitedWrongTarget  int32 = 152
	msgS1IsBusyTryLater    int32 = 153
	msgOnlyLeaderCanInvite int32 = 154
	msgPartyFull           int32 = 155
	msgS1IsAlreadyInParty  int32 = 160
	msgWaitingForReply     int32 = 164
	msgFirstSelectToInvite int32 = 185
)

const (
	// carryMysticLevel and carryLeaderLevel are the stranded mystic's level
	// and its leader's, 4 above (#956: 3-5).
	carryMysticLevel, carryLeaderLevel int32 = 4, 8
	// carryStrandBound bounds the mystic's spot pick in Gludio,
	// carryJoinBound its join, and carryHold is how long it stays carried.
	carryStrandBound = 5 * time.Minute
	carryJoinBound   = 2 * time.Minute
	carryHold        = 2 * time.Minute
)

// partyInviteRefused is what refuses the leader's RequestJoinParty
// (network/party.go requestJoinParty).
func partyInviteRefused(w *Watch) RefusalCheck {
	return RefusalCheck{
		From:   len(w.Sent()),
		Packet: func(s Sent) bool { return s.Op == botwire.OpGameRequestJoinParty },
		Messages: []int32{
			msgInvitedWrongTarget, msgS1IsBusyTryLater, msgOnlyLeaderCanInvite, msgPartyFull,
			msgS1IsAlreadyInParty, msgWaitingForReply, msgFirstSelectToInvite,
		},
	}
}

// TestLiveStrandedCarry is the live half of #946's carry that the stack
// can pass today (#956): a broke level 4 human mystic playing the farmer
// preset's role (Damage), with 1,000 adena, in Gludio, is stranded
// (Status.Stranded, no spot of its level within Wander and no trip its
// adena pays); it joins the bot party of a level 8 human fighter (the
// organizer's formation order, bpForm, the invitation under a refusal
// check), and its status then reads Carried, not Stranded, the carry
// reaching the organizer (#957); it stays in the party, alive, for
// carryHold. Both are fresh characters, so neither has adena or a spot
// from an earlier run. Where the party takes the mystic is not asserted:
// Gludio has no spot of level 10 or under within 57,000 and no jump
// under 1,000 adena reaches one, and a leader carrying a broke member
// takes no jump (#970).
func TestLiveStrandedCarry(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 20*time.Minute)
	spots, travel, claims := spotRegistry(t, tg), travelMap(t, tg), botclient.NewPartyClaims()
	gm := enterGM(t, ctx, tg)
	brain := func(cfg *botclient.BrainConfig) { cfg.Spots, cfg.Travel, cfg.PartyClaims = spots, travel, claims }
	mysticPersona := func() botclient.Persona {
		p := bpLeaderPersona()
		// No loot: the mystic stays as poor as the seed leaves it.
		p.Loot.Pickup = false
		return p
	}
	mysticAcc, leaderAcc := freshAccount(tg, "scm"), freshAccount(tg, "scl")
	run := func(acc string, class *botclient.StartingClass, persona func() botclient.Persona) *farmer {
		return bpRun(t, ctx, tg, acc, class, persona, brain)
	}
	mystic := run(mysticAcc, &botclient.HumanMystic, mysticPersona)
	leader := run(leaderAcc, &botclient.HumanFighter, bpLeaderPersona)
	levelTo(t, ctx, gm, mystic, carryMysticLevel)
	// The GM gives to a bot in its sight.
	gmTo(t, ctx, gm, mystic)
	gmGiveAdena(t, ctx, gm, mystic, 1000)
	levelTo(t, ctx, gm, leader, carryLeaderLevel)

	// Both recalled to Gludio and logged out, so their new brains pick from
	// there with no spot held.
	gmTeleport(t, ctx, gm, gludioLanding)
	for _, f := range []*farmer{mystic, leader} {
		recallBot(t, ctx, tg, gm, f.name)
	}
	for _, f := range []*farmer{mystic, leader} {
		waitFor(t, ctx, f.name+" in Gludio", func() bool { return within(f.bot.Status().Position, gludioLanding, 3000) })
		f.stop()
	}
	mystic = run(mysticAcc, &botclient.HumanMystic, mysticPersona)
	leader = run(leaderAcc, &botclient.HumanFighter, bpLeaderPersona)
	if a := mystic.carries(adena); a > 2000 {
		t.Fatalf("%s carries %d adena, want about 1,000", mystic.name, a)
	}

	waitForBy(t, ctx, mystic.name+" stranded in Gludio", time.Now().Add(carryStrandBound), func() bool {
		st := mystic.bot.Status()
		if st.Spot != "" {
			t.Fatalf("%s claimed %s from Gludio at level %d: not stranded", mystic.name, st.Spot, st.Level)
		}
		return st.Stranded && within(st.Position, gludioLanding, 3000)
	})
	t.Logf("%s stranded: %s", mystic.name, mystic.bot.Status().NoSpot)

	bpOrder(t, ctx, mystic.bot, botclient.CommandJoin, leader.name)
	check := partyInviteRefused(leader.watch)
	bpOrder(t, ctx, leader.bot, botclient.CommandLead, mystic.name)
	from := leader.watch.Len()
	untilServedBy(t, ctx, mystic.name+" joins "+leader.name+"'s party, carried", time.Now().Add(carryJoinBound), leader.watch, check, func() string {
		for _, s := range leader.watch.Seen(from) {
			if j, ok := s.Event.(botclient.JoinParty); ok && j.Response == 0 {
				t.Fatalf("%s declined %s's invitation", mystic.name, leader.name)
			}
		}
		st := mystic.bot.Status()
		switch {
		case st.Leader != leader.name:
			return fmt.Sprintf("leader %q", st.Leader)
		case !st.Carried || st.Stranded:
			return fmt.Sprintf("Carried %v Stranded %v", st.Carried, st.Stranded)
		}
		return ""
	})

	end := time.Now().Add(carryHold)
	waitForBy(t, ctx, mystic.name+" carried for "+carryHold.String(), end.Add(time.Minute), func() bool {
		st := mystic.bot.Status()
		switch {
		case st.MaxHP > 0 && st.HP == 0:
			t.Fatalf("%s died at %v", mystic.name, st.Position)
		case st.Leader != leader.name || !st.Carried:
			t.Fatalf("%s left the carry: leader %q Carried %v left %q", mystic.name, st.Leader, st.Carried, st.PartyLeft)
		}
		return !time.Now().Before(end)
	})
	t.Logf("%s carried by %s at %v", mystic.name, leader.name, mystic.bot.Status().Position)
}
