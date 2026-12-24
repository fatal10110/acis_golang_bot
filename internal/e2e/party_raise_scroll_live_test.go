package e2e

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	// bpScrollResurrection is the Scroll of Resurrection (737,
	// items/0700-0799.xml), which casts bpScrollSkill.
	bpScrollResurrection int32 = 737
	// bpScrollSkill is the scroll's skill (2014, skills/2000-2099.xml:
	// CORPSE_PLAYER, static hitTime 15 s, consumes one 737).
	bpScrollSkill int32 = 2014
)

// TestLiveBotPartyScrollRaise has a human fighter member of a bot party,
// which knows no raise skill, given a Scroll of Resurrection by the GM
// (#943). The GM kills the leader, and the member reads the scroll on it
// before the leader's restart: the leader's Revive follows the member's
// MagicSkillUse of the scroll's skill on it.
func TestLiveBotPartyScrollRaise(t *testing.T) {
	t.Parallel()
	liveBotPartyScrollRaise(t, armPresent)
}

// TestLiveBotPartyScrollRaiseHunterParty is TestLiveBotPartyScrollRaise for the hunter in a party
// on the present brain (#1162): the member plays its persona in the Support role.
func TestLiveBotPartyScrollRaiseHunterParty(t *testing.T) {
	t.Parallel()
	liveBotPartyScrollRaise(t, armPartyPresent)
}

// TestLiveBotPartyScrollRaiseNewBrain is TestLiveBotPartyScrollRaiseHunterParty on the new brain.
func TestLiveBotPartyScrollRaiseNewBrain(t *testing.T) {
	t.Parallel()
	liveBotPartyScrollRaise(t, armPartyNewBrain)
}

// liveBotPartyScrollRaise is the scenario of TestLiveBotPartyScrollRaise for the bots of arm.
func liveBotPartyScrollRaise(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM)
	ctx := scenarioCtx(t, 15*time.Minute)
	gm := enterGM(t, ctx, tg)

	acc := func(n int) string { a, _ := tg.Account("bprs"+arm.suffix, n); return a }
	leader := bpRunOn(t, ctx, tg, arm, acc(1), &botclient.HumanFighter, func() botclient.Persona {
		p := arm.leader()()
		// The read lands well inside it; a restart would end the
		// scenario failed, not race the member.
		p.Recover.ResurrectWait = 5 * time.Minute
		return p
	}, nil)
	member := bpRunOn(t, ctx, tg, arm, acc(2), &botclient.HumanFighter, arm.member(), nil)
	bpGather(t, ctx, tg, gm, leader, member)
	bpForm(t, ctx, leader, member)
	gmGive(t, ctx, gm, member, bpScrollResurrection, 1)

	from := leader.seen()
	if err := gm.Command(ctx, "kill "+leader.name); err != nil {
		t.Fatal(err)
	}
	bpDied(t, ctx, leader, from)
	revived := bpRevived(t, ctx, leader, from, 4*time.Minute)
	raised := false
	for _, s := range leader.watch.Seen(from)[:revived-from] {
		if m, ok := s.Event.(botclient.MagicSkillUse); ok && m.CasterID == member.id && m.TargetID == leader.id && m.SkillID == bpScrollSkill {
			raised = true
		}
	}
	if !raised {
		t.Fatalf("%s revived, but %s never read a Scroll of Resurrection on it", leader.name, member.name)
	}
	t.Logf("%s raised %s with a scroll", member.name, leader.name)
}
