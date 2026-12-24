package e2e

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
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
	// and its leader's, 25 above (#1045: the home run's carries, a level 4-5
	// mystic and a level 27-30 leader, with the panel's party spread 25).
	carryMysticLevel, carryLeaderLevel int32 = 4, 29
	// carryStrandBound bounds the mystic's spot pick in Gludio,
	// carryJoinBound its join, carryFareBound the leader's fare call and
	// hand-over, carryFarmBound the party's way to a spot of the band, and
	// carryHold is how long the mystic farms there carried.
	carryStrandBound = 5 * time.Minute
	carryJoinBound   = 2 * time.Minute
	carryFareBound   = 4 * time.Minute
	carryFarmBound   = 12 * time.Minute
	carryHold        = 2 * time.Minute
	// carryLeaderAdena is what the GM gives the leader once the party
	// formed: its own fees on a path within TravelPolicy.MaxPrice (50,000)
	// and the mystic's fare on it.
	carryLeaderAdena int32 = 100_000
	// carryAway is how far from the Gludio landing the spot the party
	// farms lies at least: none of the band is nearer (#970).
	carryAway = 10_000
	// carryNear is how near its leader the mystic farms.
	carryNear = 2_000
)

// Trade request refusals (network/trade.go handleTradeRequest): declined,
// not in the requester's sight, already trading, busy, a store set up or
// running.
const (
	msgTradeDeclined    int32 = 119
	msgTargetIncorrect  int32 = 144
	msgAlreadyTrading   int32 = 142
	msgStoreUnderWay    int32 = 340
	msgTradeInStoreMode int32 = 1065
)

// tradeRequestRefused is what refuses the leader's TradeRequest.
func tradeRequestRefused(w *Watch) RefusalCheck {
	return RefusalCheck{
		From:   len(w.Sent()),
		Packet: func(s Sent) bool { return s.Op == opcode.GameClientTradeRequest },
		Messages: []int32{
			msgTradeDeclined, msgTargetIncorrect, msgAlreadyTrading, msgS1IsBusyTryLater, msgStoreUnderWay, msgTradeInStoreMode,
		},
	}
}

// partyInviteRefused is what refuses the leader's RequestJoinParty
// (network/party.go requestJoinParty).
func partyInviteRefused(w *Watch) RefusalCheck {
	return RefusalCheck{
		From:   len(w.Sent()),
		Packet: func(s Sent) bool { return s.Op == opcode.GameClientRequestJoinParty },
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
// adena pays); it joins the bot party of a level 29 human fighter, 25
// levels above it (#1045), with no class master errand (the
// organizer's formation order, bpForm, the invitation under a refusal
// check), and its status then reads Carried, not Stranded, the carry
// reaching the organizer (#957). Gludio has no spot of level 10 or under
// within 57,000 and no jump under 1,000 adena reaches one: the GM gives
// the leader adena, and the leader hands the mystic the fare it lacks by a
// trade inside the party (#970, under a refusal check), the party jumps
// together, and the mystic farms a spot of the band carryAway from Gludio
// within carryNear of its leader, alive and carried, for carryHold. It
// never dies on the way. Both are fresh characters, so neither has adena
// or a spot from an earlier run.
func TestLiveStrandedCarry(t *testing.T) {
	t.Parallel()
	liveStrandedCarry(t, "sc", armPresent)
}

// TestLiveStrandedCarryHunterMarket is TestLiveStrandedCarry for the hunter at the market on the
// present brain (#1162, #1163): the mystic and its leader both play the arm's persona, the
// leader's fare hand-over a trade.
func TestLiveStrandedCarryHunterMarket(t *testing.T) {
	t.Parallel()
	liveStrandedCarry(t, "sc", armMarketPresent)
}

// TestLiveStrandedCarryMarketNewBrain is TestLiveStrandedCarryHunterMarket on the new brain.
func TestLiveStrandedCarryMarketNewBrain(t *testing.T) {
	t.Parallel()
	liveStrandedCarry(t, "sc", armMarketNewBrain)
}

// liveStrandedCarry is the scenario of TestLiveStrandedCarry for a mystic and a leader of arm,
// fresh accounts of the group, a role letter and the arm's suffix (the name takes seven digits: at most
// four characters of the three).
func liveStrandedCarry(t *testing.T, group string, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 20*time.Minute)
	spots, travel, claims := spotRegistry(t, tg), travelMap(t, tg), botclient.NewPartyClaims()
	gm := enterGM(t, ctx, tg)
	brain := func(cfg *botclient.BrainConfig) { cfg.Spots, cfg.Travel, cfg.PartyClaims = spots, travel, claims }
	mysticPersona := func() botclient.Persona {
		p := arm.leader()()
		// No loot: the mystic stays as poor as the seed leaves it.
		p.Loot.Pickup = false
		return p
	}
	mysticAcc, leaderAcc := freshAccount(tg, group+"m"+arm.suffix), freshAccount(tg, group+"l"+arm.suffix)
	run := func(acc string, class *botclient.StartingClass, persona func() botclient.Persona) *farmer {
		return bpRunOn(t, ctx, tg, arm, acc, class, persona, brain)
	}
	leaderPersona := func() botclient.Persona {
		p := arm.leader()()
		// A level 29 fighter would first visit a class master: the carry is
		// the scenario's, not the class change.
		p.ClassChange = botclient.ClassChangePolicy{}
		return p
	}
	mystic := run(mysticAcc, &botclient.HumanMystic, mysticPersona)
	leader := run(leaderAcc, &botclient.HumanFighter, leaderPersona)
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
	leader = run(leaderAcc, &botclient.HumanFighter, leaderPersona)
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

	alive := func() {
		st := mystic.bot.Status()
		switch {
		case st.MaxHP > 0 && st.HP == 0:
			t.Fatalf("%s died at %v", mystic.name, st.Position)
		case st.Leader != leader.name || !st.Carried:
			t.Fatalf("%s left the carry: leader %q Carried %v left %q", mystic.name, st.Leader, st.Carried, st.PartyLeft)
		}
	}

	// The leader's fees and the mystic's fare (#970).
	gmTo(t, ctx, gm, leader)
	gmGiveAdena(t, ctx, gm, leader, carryLeaderAdena)
	trade := tradeRequestRefused(leader.watch)
	seen := mystic.watch.Len()
	// The leader's status reads its carry trip while it stands (#1045): the
	// organizer holds the party's no-spot timer on it.
	carryTrip := false
	untilServedBy(t, ctx, leader.name+" hands "+mystic.name+" its fare", time.Now().Add(carryFareBound), leader.watch, trade, func() string {
		alive()
		carryTrip = carryTrip || leader.bot.Status().CarryTrip
		for _, s := range mystic.watch.Seen(seen) {
			if d, ok := s.Event.(botclient.SendTradeDone); ok && d.Success {
				return ""
			}
		}
		return fmt.Sprintf("no settled trade, %s carries %d adena", mystic.name, mystic.carries(adena))
	})
	t.Logf("%s holds the fare: %d adena", mystic.name, mystic.carries(adena))

	var (
		spot  string
		level int
	)
	waitForBy(t, ctx, mystic.name+" at a spot of its level with "+leader.name, time.Now().Add(carryFarmBound), func() bool {
		alive()
		ls, ms := leader.bot.Status(), mystic.bot.Status()
		carryTrip = carryTrip || ls.CarryTrip
		spot, level = ls.Spot, int(ms.Level)
		return spot != "" && !within(ms.Position, gludioLanding, carryAway) && within(ms.Position, ls.Position, carryNear)
	})
	if !carryTrip {
		t.Fatalf("%s's status never read its carry trip", leader.name)
	}
	// The spot is the mystic's, not one of the leader's level the party
	// would hold without it (claimOwn).
	all := spots.Statuses()
	i := slices.IndexFunc(all, func(s botclient.SpotStatus) bool { return s.Name == spot })
	if i < 0 {
		t.Fatalf("%s's spot %q is not in the spot table", leader.name, spot)
	}
	s := all[i]
	if level < s.MinLevel || level > s.MaxLevel {
		t.Fatalf("%s farms %s (levels %d-%d) with %s: not a spot of its level %d", mystic.name, spot, s.MinLevel, s.MaxLevel, leader.name, level)
	}
	t.Logf("%s, level %d, farms %s (levels %d-%d, aggressive %d) with %s", mystic.name, level, spot, s.MinLevel, s.MaxLevel, s.AggroLevel, leader.name)

	end := time.Now().Add(carryHold)
	waitForBy(t, ctx, mystic.name+" farms carried for "+carryHold.String(), end.Add(time.Minute), func() bool {
		alive()
		return !time.Now().Before(end)
	})
	t.Logf("%s farmed carried by %s at %v", mystic.name, leader.name, mystic.bot.Status().Position)
}
