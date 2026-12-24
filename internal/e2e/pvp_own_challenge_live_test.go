package e2e

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// pvpOwnSpotMin and pvpOwnSpotMax are the levels of the own-challenge scenario's spot: a level 1 bot fits a spot
// of at most its level plus SpotPolicy.Below (2) and at least its level minus SpotPolicy.Above.
const (
	pvpOwnSpotMin = 1
	pvpOwnSpotMax = 3
)

// duelChallengedMsg is the system message the server sends a challenger when its request goes out
// (SystemMessageS1ChallengedToDuel, docs/pvp/server-duels.md "Duel challenge").
const duelChallengedMsg = 1927

// pvpOwnSpot is the one-spot registry of the own-challenge scenario: a spot named name of 600 by
// 600 centred on at, of levels pvpOwnSpotMin to pvpOwnSpotMax and no monster, so a level 1 bot
// holds it (arenaSpot's, of level 1 to 3 rather than 10: no GM level change moves the engage
// estimate) and nothing in it draws the bot off or puts a monster's aggro over the ground.
func pvpOwnSpot(name string, at botclient.Point) *botclient.SpotRegistry {
	spot := datapack.Spot{
		Maker: name,
		Territory: &datapack.Territory{Name: name, MinZ: at.Z - 300, MaxZ: at.Z + 300, Nodes: []datapack.Point{
			{X: at.X - 300, Y: at.Y - 300}, {X: at.X + 300, Y: at.Y - 300}, {X: at.X + 300, Y: at.Y + 300}, {X: at.X - 300, Y: at.Y + 300},
		}},
		Center:   datapack.Point{X: at.X, Y: at.Y},
		Z:        at.Z,
		MinLevel: pvpOwnSpotMin, MaxLevel: pvpOwnSpotMax, MaximumNPCs: 1,
	}
	return botclient.NewSpotRegistry([]datapack.Spot{spot}, 1)
}

// TestLivePvPOwnChallengeHunterPvP has a pvp bot that holds a spot challenge a client that walks
// into its sight, with no whisper (docs/pvp/finding.md "Sources": the bot's own challenge, the row
// "challenge"), for the hunter at the PvP modes on the present brain (part of #1164). The whispered
// scenario (TestLivePvPChallenge) skips the two gates this one passes: the bot holds a spot
// (roams) and the engage estimate against the client's class passes (engages). There is no zero
// arm: the scenario is new, with no earlier form to keep.
func TestLivePvPOwnChallengeHunterPvP(t *testing.T) {
	t.Parallel()
	livePvPOwnChallenge(t, armPvPPresent)
}

// TestLivePvPOwnChallengePvPNewBrain is TestLivePvPOwnChallengeHunterPvP on the new brain
// (internal/brain): the same persona, character, steps and assertions, a bot of an account of its
// own.
func TestLivePvPOwnChallengePvPNewBrain(t *testing.T) {
	t.Parallel()
	livePvPOwnChallenge(t, armPvPNewBrain)
}

// livePvPOwnChallenge is the scenario of TestLivePvPOwnChallengeHunterPvP for the bot of arm. The
// bot holds a spot at pvpGround with no monster in it, wears the Falchion (the engage estimate's
// headroom, pvpHuntWeapon) and is healed. The client, the duel scenarios' (the group pvd, number
// 2; the scenarios run one at a time, pvpField), logs in where the last of them left it, at
// pvpGround and in the bot's sight, so it is recalled to Gludin's town (a peace zone out of
// duelRange) and healed there before the bot starts; only the last recall brings it next to the
// bot, so the first player the bot can challenge is the client (the GM's name is marked). The
// client reads the ExDuelAskStart naming the bot (its rule "challenge"), never having whispered,
// accepts and plays the duel out (playChallengedDuel).
func livePvPOwnChallenge(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &pvpField)
	ctx := scenarioCtx(t, 15*time.Minute)
	travel := travelMap(t, tg)
	ground := arenaFloor(t, tg, pvpGround)
	gm := enterGM(t, ctx, tg)
	_, client := pvpAccounts(tg, "pvd", arm)
	acc, _ := pvpAccounts(tg, "pvo", arm)
	c := enter(t, ctx, tg, client, unmarkedCharacter(t, client, pvpNames), nil)
	persona := func() botclient.Persona {
		p := arm.pvp()()
		// The engage estimate wants the Falchion worn, and nothing else of the gear errand.
		p.Gear = botclient.GearPolicy{Equip: true}
		// The GM stands in the spot to recall the bot, and the client comes into it: never crowded.
		p.Spots.Crowd = 0
		return p
	}
	// The client out of the bot's reach, healed (a duel wants at least half its bars), before the
	// bot starts: it logs in at pvpGround, where the bot would ask it before the setup below ends.
	gmTeleport(t, ctx, gm, arenaFloor(t, tg, gludinTown))
	recallClient(t, ctx, gm, c)
	if err := gm.Command(ctx, "heal "+c.Self.Name); err != nil {
		t.Fatal(err)
	}
	// Branch 1, the Warrior's line, as in the hunt scenario: an unpinned base class could draw the
	// Rogue's dagger line, which never wears the sword.
	bot := bpRunOn(t, ctx, tg, arm, acc, &botclient.HumanFighter, persona, func(cfg *botclient.BrainConfig) {
		cfg.Travel, cfg.Spots, cfg.Branch = travel, pvpOwnSpot("e2e_pvp_own_challenge", ground), 1
	})

	// The bot to the spot, alone, and armed.
	gmTeleport(t, ctx, gm, ground)
	recallBot(t, ctx, tg, gm, bot.name)
	waitForBy(t, ctx, bot.name+" at pvpGround", time.Now().Add(time.Minute), func() bool {
		return dist(bot.bot.Status().Position, ground) <= 300
	})
	gmGiveGear(t, ctx, gm, bot, pvpHuntWeapon, 1)
	waitForBy(t, ctx, bot.name+" wielding the Falchion", time.Now().Add(2*time.Minute), func() bool { return bot.wields(pvpHuntWeapon) })
	// The spot retry is a minute after a pick the bot could not walk to from where it entered.
	waitForBy(t, ctx, bot.name+" holding its spot", time.Now().Add(3*time.Minute), func() bool { return bot.bot.Status().Spot != "" })
	if err := gm.Command(ctx, "heal "+bot.name); err != nil {
		t.Fatal(err)
	}
	waitForBy(t, ctx, bot.name+" healed", time.Now().Add(time.Minute), func() bool {
		s := bot.bot.Status()
		return s.MaxHP > 0 && s.HP == s.MaxHP && s.MP == s.MaxMP
	})

	// The client healed again (the bars may have moved since), then in the bot's sight. The GM
	// stays: the recall brings the client to it, and its name carries the bot marker, which no bot
	// challenges. The bot has asked no one so far (checked below); after the recall the server
	// relays the bot's request to the client as an ExDuelAskStart naming the bot, and sends a
	// refusal of it to the bot, whose watch shows it.
	if err := gm.Command(ctx, "heal "+c.Self.Name); err != nil {
		t.Fatal(err)
	}
	var dd duelDeaths
	var asked bool
	note := func(ev botclient.Event) {
		dd.note(ev)
		if e, ok := ev.(botclient.ExDuelAskStart); ok && e.Requester == bot.name {
			asked = true
		}
	}
	from := bot.seen()
	if slices.ContainsFunc(bot.watch.Seen(0), func(s Seen) bool {
		m, ok := s.Event.(botclient.SystemMessage)
		return ok && m.ID == duelChallengedMsg
	}) {
		t.Fatalf("%s challenged someone before the client came into its sight", bot.name)
	}
	recallClient(t, ctx, gm, c)
	var refusal botclient.SystemMessage
	if !asked {
		watchUntilBy(t, ctx, c, bot.name+" asking "+c.Self.Name+" for a duel on its own", time.Now().Add(90*time.Second), func() bool {
			for _, s := range bot.watch.Seen(from) {
				if m, ok := s.Event.(botclient.SystemMessage); ok && duelRefused(m.ID) {
					refusal = m
					return true
				}
			}
			return asked
		}, note)
	}
	if !asked {
		t.Fatalf("the server refused %s's challenge of %s: system message %d %q", bot.name, c.Self.Name, refusal.ID, refusal.Text)
	}
	// The ask itself is the proof: the scenario sends no whisper, so only the bot's own row writes
	// it (the rule "challenge" lasts one tick, which a poll of Status may miss).
	t.Logf("%s asked %s with no whisper", bot.name, c.Self.Name)
	playChallengedDuel(t, ctx, c, bot, &dd, "on its own, with no whisper")
}
