package e2e

import (
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The arms of the PvP scenarios (part of #1164): the hunter at the PvP modes
// (botclient.HunterPvPPersona) on the present brain and on the new one, the same persona and the
// same steps and assertions on both, so a difference between the two is the brain's; the zero arm
// (armPresent) is the scenario's own persona (pvpPersona, bpLeaderPersona, DefaultPersona) on the
// present brain, its test unchanged. The suffixes are the party arms': a PvP scenario's account
// groups are not theirs, and an account name is at most 14 characters (a suffix is one).
//
// The scenarios keep their own PvP policy on every arm (pvpScenarioPolicy, the pvp preset's modes
// as they were): the persona is the arm's, the policy is the scenario's, as a scenario's cut of
// DefaultPersona is.
var (
	armPvPPresent  = supplyArm{suffix: "h", persona: botclient.HunterPvPPersona}
	armPvPNewBrain = supplyArm{suffix: "n", persona: botclient.HunterPvPPersona, session: brain.Session}
)

var (
	// pvpField keeps the scenarios that meet at pvpGround apart (the duel, the challenge, the
	// fight back and the healer scenarios, each on three arms): a PvP bot takes duels and hunts
	// the flagged, so another scenario's client in its sight would be one it duels or hunts, and
	// the clients are one account of each group on every arm (the candidate names of pvpNames
	// are few: a character name is taken once server-wide), which a second login would evict.
	// The healer scenario takes townNPCs (the class master) first and this second: every scenario
	// takes them in that order.
	pvpField sync.Mutex
	// pvpArena keeps the arena scenario's three arms apart: inside an arena a bot fights every
	// player and bot in it (D38), so two arms would fight each other.
	pvpArena sync.Mutex
)

// pvpScenarioPolicy is the PvP policy the PvP scenarios run their bots with: the pvp preset's modes
// as botclient's pvpPolicy sets them, every one of them a persona default (D6), not a safety limit.
func pvpScenarioPolicy() botclient.PvPPolicy {
	return botclient.PvPPolicy{FightFlagged: true, Duels: true, Hunt: true, Arenas: true, SupportFlagged: true}
}

// pvp is the persona of a PvP scenario's bot: pvpPersona on the zero arm; else the arm's leader
// persona (the arm's persona cut as partyPersona is, in the Damage role, the supplies off) with
// the scenario's PvP policy.
func (a supplyArm) pvp() func() botclient.Persona {
	if a.persona == nil {
		return pvpPersona
	}
	return func() botclient.Persona {
		p := a.leader()()
		p.PvP = pvpScenarioPolicy()
		return p
	}
}

// pvpAccounts are the accounts of a PvP scenario of group on arm: the bot's, of an account of its
// own per arm (group and suffix, number 1), and the client's, the scenario's own on every arm
// (group, number 2).
func pvpAccounts(tg *Target, group string, arm supplyArm) (bot, client string) {
	bot, _ = tg.Account(group+arm.suffix, 1)
	client, _ = tg.Account(group, 2)
	return bot, client
}

// pvpClericGroup is the group of the healer scenario's Cleric's fresh account: pvhc on the zero arm,
// pc and the suffix else (freshAccount adds seven digits to the group and the prefix, and an account
// name is at most 14 characters: pvhc and the suffix would be 15).
func pvpClericGroup(arm supplyArm) string {
	if arm.suffix == "" {
		return "pvhc"
	}
	return "pc" + arm.suffix
}

// TestLivePvPChallenge has a client whisper "duel" to a pvp bot (docs/pvp/finding.md, X5, "A
// whispered duel"): the bot challenges it (the row "challenge": a RequestDuelStart the server
// relays to the client as an ExDuelAskStart naming the bot), the client accepts, and the duel
// starts and ends with no death. It is the bot-challenges-client direction TestLivePvPDuel does
// not play; the bot's own challenge, with no whisper, waits for the engage estimate to pass, which
// two fighters of one level and class do not (docs/e2e-live.md).
func TestLivePvPChallenge(t *testing.T) {
	t.Parallel()
	livePvPChallenge(t, armPresent)
}

// TestLivePvPChallengeHunterPvP is TestLivePvPChallenge for the hunter at the PvP modes on the
// present brain (part of #1164).
func TestLivePvPChallengeHunterPvP(t *testing.T) {
	t.Parallel()
	livePvPChallenge(t, armPvPPresent)
}

// TestLivePvPChallengePvPNewBrain is TestLivePvPChallengeHunterPvP on the new brain
// (internal/brain): the same persona, character, steps and assertions, a bot of an account of its
// own.
func TestLivePvPChallengePvPNewBrain(t *testing.T) {
	t.Parallel()
	livePvPChallenge(t, armPvPNewBrain)
}

// livePvPChallenge is the scenario of TestLivePvPChallenge for the bot of arm. Its client is the
// duel scenario's (the group pvd, number 2): the scenarios run one at a time (pvpField).
func livePvPChallenge(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &pvpField)
	ctx := scenarioCtx(t, 12*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	_, client := pvpAccounts(tg, "pvd", arm)
	acc, _ := pvpAccounts(tg, "pvc", arm)
	c := enter(t, ctx, tg, client, unmarkedCharacter(t, client, pvpNames), nil)
	bot := bpRunOn(t, ctx, tg, arm, acc, &botclient.HumanFighter, arm.pvp(), withTravel(travel))
	pvpMeet(t, ctx, tg, gm, c, bot)
	waitForBy(t, ctx, bot.name+" healed", time.Now().Add(time.Minute), func() bool {
		s := bot.bot.Status()
		return s.MaxHP > 0 && s.HP == s.MaxHP && s.MP == s.MaxMP
	})

	died := map[int32]bool{}
	var ended bool
	track := func(ev botclient.Event) {
		switch e := ev.(type) {
		case botclient.Die:
			died[e.ObjectID] = true
		case botclient.ExDuelEnd:
			ended = true
		}
	}

	// The bot's reaction (PvPReactMin..PvPReactMax) then its RequestDuelStart: the client reads
	// the ask the server relays, naming the bot.
	tell(t, ctx, c, bot.name, "duel")
	ev, err := c.Await(ctx, 60*time.Second, func(ev botclient.Event) bool {
		track(ev)
		switch e := ev.(type) {
		case botclient.ExDuelAskStart:
			return e.Requester == bot.name
		case botclient.SystemMessage:
			return duelRefused(e.ID)
		}
		return false
	})
	if err != nil {
		t.Fatalf("%s asked for a duel by %s's whisper: %v", bot.name, c.Self.Name, err)
	}
	if m, ok := ev.(botclient.SystemMessage); ok {
		t.Fatalf("the server refused %s's challenge of %s: system message %d %q", bot.name, c.Self.Name, m.ID, m.Text)
	}
	if err := c.Send(ctx, botwire.EncodeRequestDuelAnswerStart(false, true)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Await(ctx, 45*time.Second, func(ev botclient.Event) bool {
		track(ev)
		_, ok := ev.(botclient.ExDuelStart)
		return ok
	}); err != nil {
		t.Fatalf("the duel of %s and %s started: %v", bot.name, c.Self.Name, err)
	}
	t.Logf("%s challenged %s by its whisper; the duel started (the bot's rule %q)", bot.name, c.Self.Name, bot.bot.Status().Rule)

	// Duellists attack each other without force once both are Duelling (TestLivePvPDuel).
	from := bot.seen()
	for _, p := range [][]byte{botwire.EncodeAction(bot.id, c.Pos()), botwire.EncodeAttackRequest(bot.id, c.Pos())} {
		if err := c.Send(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	watchUntilBy(t, ctx, c, bot.name+" fighting "+c.Self.Name+" in the duel", time.Now().Add(time.Minute), func() bool {
		return seenSince(bot, from, hitOn(bot.id, c.Self.ObjectID))
	}, track)
	watchUntilBy(t, ctx, c, "the duel's end", time.Now().Add(pvpDuelBound), func() bool { return ended }, track)
	if died[c.Self.ObjectID] || died[bot.id] || seenSince(bot, 0, func(ev botclient.Event) bool {
		d, ok := ev.(botclient.Die)
		return ok && (d.ObjectID == bot.id || d.ObjectID == c.Self.ObjectID)
	}) {
		t.Fatalf("a duellist died: %s %v, %s %v", c.Self.Name, died[c.Self.ObjectID], bot.name, died[bot.id])
	}
	t.Logf("the duel ended with no death")
}
