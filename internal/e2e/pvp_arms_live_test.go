package e2e

import (
	"context"
	"fmt"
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

// pvpHuntWeapon is the Falchion (68: a sword, no grade, P. Atk 31 and attack speed 379): the weapon
// that lifts the level 1 fighter's engage estimate over the margin. Below level 20 the reference
// opponent is bare, and the starter gear's ratio is 2.05 (kill 33.6 s, die 69.1 s), which passes
// with no headroom; a weapon of P. Atk 31 gives about 10.8 (docs/pvp/model.md, "Engage estimate").
// It is a sword because the gear errand replaces a weapon only with one of its type (the starter
// sword): the Buzdygan (155) of the same stats is a blunt, which it never wears.
const pvpHuntWeapon = 68

// TestLivePvPHunt has a client with karma (set by the GM) stand in sight of a pvp bot (docs/pvp/
// targets.md, "Hunting"): the bot attacks it by its rule "hunt", the client never having
// attacked.
func TestLivePvPHunt(t *testing.T) {
	t.Parallel()
	livePvPHunt(t, armPresent)
}

// TestLivePvPHuntHunterPvP is TestLivePvPHunt for the hunter at the PvP modes on the present
// brain (part of #1164).
func TestLivePvPHuntHunterPvP(t *testing.T) {
	t.Parallel()
	livePvPHunt(t, armPvPPresent)
}

// TestLivePvPHuntPvPNewBrain is TestLivePvPHuntHunterPvP on the new brain (internal/brain): the
// same persona, character, steps and assertions, a bot of an account of its own.
func TestLivePvPHuntPvPNewBrain(t *testing.T) {
	t.Parallel()
	livePvPHunt(t, armPvPNewBrain)
}

// livePvPHunt is the scenario of TestLivePvPHunt for the bot of arm. The GM gives the bot the
// Falchion and waits until it is worn, so the engage estimate against the bare level 1 reference
// opponent passes; it then sets the client's karma, which makes it a target of the bot's rule
// "hunt" (not an offered duel or a fight back). The scenario ends at the bot's first hit on the
// client and takes the karma off again: the client's account is the duel scenarios' too.
func livePvPHunt(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &pvpField)
	ctx := scenarioCtx(t, 12*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	_, client := pvpAccounts(tg, "pvd", arm)
	acc, _ := pvpAccounts(tg, "pvk", arm)
	c := enter(t, ctx, tg, client, unmarkedCharacter(t, client, pvpNames), nil)
	// The PvP cut has the gear errand off (cutErrands); the hunt wants the bot to wear what the GM
	// gives it, and nothing else of the errand (no buying): Equip alone, the class table the build's.
	persona := func() botclient.Persona {
		p := arm.pvp()()
		p.Gear = botclient.GearPolicy{Equip: true}
		return p
	}
	// An unpinned base class draws its line from the hash of its account: a new account could draw
	// the Rogue line, which wields a dagger and would never put the sword on. The Warrior's line
	// (branch 1) keeps the base class's sword or blunt with a shield.
	bot := bpRunOn(t, ctx, tg, arm, acc, &botclient.HumanFighter, persona, func(cfg *botclient.BrainConfig) {
		withTravel(travel)(cfg)
		cfg.Branch = 1
	})
	// The client's account is shared: whatever happens, it leaves with no karma.
	t.Cleanup(func() {
		off, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = gm.OnTarget(off, c.Self.ObjectID, "set karma 0")
	})
	pvpMeet(t, ctx, tg, gm, c, bot)

	gmGiveGear(t, ctx, gm, bot, pvpHuntWeapon, 1)
	waitForBy(t, ctx, bot.name+" wielding the Falchion", time.Now().Add(2*time.Minute), func() bool { return bot.wields(pvpHuntWeapon) })

	self := &pvpSelf{id: c.Self.ObjectID}
	keep := keepAlive(t, ctx, gm, c, self)
	gmSetKarma(t, ctx, gm, c, 100)
	from := bot.seen()
	var rule string
	watchUntilBy(t, ctx, c, bot.name+" hunting "+c.Self.Name, time.Now().Add(2*time.Minute), func() bool {
		keep()
		if r := bot.bot.Status().Rule; r == "hunt" {
			rule = r
		}
		return seenSince(bot, from, hitOn(bot.id, c.Self.ObjectID))
	}, self.note)
	gmSetKarma(t, ctx, gm, c, 0)
	if rule != "hunt" {
		t.Errorf("%s hit %s under the rule %q, not \"hunt\"", bot.name, c.Self.Name, rule)
	}
	if seenSince(bot, 0, hitOn(c.Self.ObjectID, bot.id)) {
		t.Errorf("%s attacked %s: the hunt was a fight back, not the rule \"hunt\"", c.Self.Name, bot.name)
	}
	t.Logf("%s hunted %s, the karma player, under the rule %q", bot.name, c.Self.Name, rule)
}

// TestLivePvPChallenge has a client whisper "duel" to a pvp bot (docs/pvp/finding.md, X5, "A
// whispered duel"): the bot challenges it (the row "challenge": a RequestDuelStart the server
// relays to the client as an ExDuelAskStart naming the bot), the client accepts, and the duel
// starts and ends with no death. It is the bot-challenges-client direction TestLivePvPDuel does
// not play. The bot's own challenge, with no whisper, also needs the engage estimate to pass and
// a held spot (roams); the whisper skips both (the TestLivePvPOwnChallenge scenarios play it, #1520).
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

	var dd duelDeaths
	track := dd.note

	// The bot's reaction (PvPReactMin..PvPReactMax) then its RequestDuelStart: the client reads
	// the ask the server relays, naming the bot. The server sends a refusal of the request to its
	// challenger, the bot, so the bot's own watch is where one shows.
	from := bot.seen()
	tell(t, ctx, c, bot.name, "duel")
	var asked bool
	var refusal botclient.SystemMessage
	watchUntilBy(t, ctx, c, bot.name+" asking "+c.Self.Name+" for a duel by its whisper", time.Now().Add(60*time.Second), func() bool {
		for _, s := range bot.watch.Seen(from) {
			if m, ok := s.Event.(botclient.SystemMessage); ok && duelRefused(m.ID) {
				refusal = m
				return true
			}
		}
		return asked
	}, func(ev botclient.Event) {
		track(ev)
		if e, ok := ev.(botclient.ExDuelAskStart); ok && e.Requester == bot.name {
			asked = true
		}
	})
	if !asked {
		t.Fatalf("the server refused %s's challenge of %s: system message %d %q", bot.name, c.Self.Name, refusal.ID, refusal.Text)
	}
	playChallengedDuel(t, ctx, c, bot, &dd, "by its whisper")
}

// playChallengedDuel is the rest of a duel the bot asked c for, from c's acceptance of the ask (read
// by the caller's watch): the duel starts, both duellists attack and it ends with no death or, inside
// the duel, the death the server's under-half-a-point rule causes (#1527). dd holds the deaths the
// caller's watch noted so far; how says how the bot came to ask (the log's).
func playChallengedDuel(t *testing.T, ctx context.Context, c *Client, bot *farmer, dd *duelDeaths, how string) {
	t.Helper()
	track := dd.note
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
	t.Logf("%s challenged %s %s; the duel started (the bot's rule %q)", bot.name, c.Self.Name, how, bot.bot.Status().Rule)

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
	watchUntilBy(t, ctx, c, "the duel's end", time.Now().Add(pvpDuelBound), func() bool { return dd.ended }, track)
	dd.merge(duelDeathsRead(bot, 0))
	killed, err := dd.verdict(c.Self.ObjectID, bot.id)
	if err != nil {
		t.Fatal(err)
	}
	if killed {
		// A hit that left under half a point of HP killed a duellist inside the duel (#1527); the
		// scenario's subject, the ask and the start, is met.
		t.Logf("a duellist died inside the duel: a hit left under half a point of HP (#1527); %s %v, %s %v", c.Self.Name, dd.before[c.Self.ObjectID], bot.name, dd.before[bot.id])
		return
	}
	t.Logf("the duel ended with no death")
}

// duelDeaths sorts the deaths a stream read by the duel's ExDuelEnd (#1527): every lethal hit
// inside a duel leaves 1 HP but one that leaves under half a point of HP, which the server
// kills for (absorbCPThenReduceHP), so a Die before the end is that case and one after it is a
// defect.
type duelDeaths struct {
	ended         bool
	before, after map[int32]bool
}

// note sorts ev: an ExDuelEnd closes the duel, a Die lands before or after it.
func (d *duelDeaths) note(ev botclient.Event) {
	switch e := ev.(type) {
	case botclient.ExDuelEnd:
		d.ended = true
	case botclient.Die:
		m := &d.before
		if d.ended {
			m = &d.after
		}
		if *m == nil {
			*m = map[int32]bool{}
		}
		(*m)[e.ObjectID] = true
	}
}

// duelDeathsRead is the deaths f read from index from, sorted by its own ExDuelEnd.
func duelDeathsRead(f *farmer, from int) duelDeaths {
	var d duelDeaths
	for _, s := range f.watch.Seen(from) {
		d.note(s.Event)
	}
	return d
}

// merge adds the deaths o read: the duellists' streams each see the deaths in range of them.
func (d *duelDeaths) merge(o duelDeaths) {
	d.ended = d.ended || o.ended
	for id := range o.before {
		if d.before == nil {
			d.before = map[int32]bool{}
		}
		d.before[id] = true
	}
	for id := range o.after {
		if d.after == nil {
			d.after = map[int32]bool{}
		}
		d.after[id] = true
	}
}

// verdict reports whether one of ids died inside the duel (the tolerated case), and an error
// for one that died after its end and not before it.
func (d *duelDeaths) verdict(ids ...int32) (killed bool, err error) {
	for _, id := range ids {
		if d.before[id] {
			killed = true
		} else if d.after[id] {
			return false, fmt.Errorf("duellist %d died after the duel's end", id)
		}
	}
	return killed, nil
}
