package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The PvP scenarios (docs/pvp/README.md, X13, #420): bots playing the pvp
// persona against a scenario's own client on the real server, at most four
// characters each, the GM included. The duel, fight-back and healer
// scenarios meet at pvpGround; the arena scenario fights in the Gludin
// arena.

const (
	// pvpPress is how long the healer scenario's GM goes without a swing
	// at the leader before it attacks again, and the least time between
	// two of the GM's rescue heals.
	pvpPress = 3 * time.Second
	// pvpClientPress is the same for the healer scenario's client: each of
	// its presses lands one swing, after which the server ends its attack
	// (an ActionFailed), so at pvpPress its 31 swings in 3 min (about 2
	// damage a second) only matched the leader's CP and HP regeneration,
	// whose HP never went under 71 % (#989).
	pvpClientPress = 1200 * time.Millisecond
	// pvpHeal and pvpBattleHeal are Heal (1011) and Battle Heal (1015).
	pvpHeal       int32 = 1011
	pvpBattleHeal int32 = 1015
	// pvpArenaLevel is the arena bots' and client's level: below 10 Lucky
	// spares a death its experience anywhere (character_death_exp_karma.go),
	// from 10 only the arena does.
	pvpArenaLevel = 10
	// pvpHealerLevel is the healer scenario's client's level: a level 1
	// mystic falls to the farmer's blows before the Cleric's heal.
	pvpHealerLevel = 10
	// pvpSword is the Long Sword (2), the healer scenario's client's
	// weapon: no grade, 24 P.Atk.
	pvpSword int32 = 2
	// pvpFlagBound bounds the wait for a PvP flag to run out: 40 s after
	// the last hit or heal (PvPVsNormalTime), its blink and the reaction.
	pvpFlagBound = 90 * time.Second
	// pvpDropGrace is how long after its target's flag ends a bot's swing
	// in flight or its reaction may still land; pvpDropWatch how long after
	// it the bot must leave the player be.
	pvpDropGrace = 5 * time.Second
	pvpDropWatch = 20 * time.Second
	// pvpDuelBound bounds a duel: at most 2 minutes (duel/state.go), its
	// countdown and end.
	pvpDuelBound = 3 * time.Minute
)

var (
	// pvpGround is open ground west of Gludin village, in no peace, town,
	// arena or water zone, where duels and attacks are allowed, and over
	// 1300 from every spawn of a monster or guard with an aggro range: the
	// datapack gives Talking Island's keltirs and guards one of 1000, and a
	// bot takes no duel within that range plus 300 of one
	// (Brain.clearOfMonsters), which left no such ground on the island.
	pvpGround = botclient.Point{X: -86026, Y: 148575, Z: -3064}
	// gludinArenaMiddle is the middle of the Gludin arena (ArenaZone.xml
	// gludin_pvp); its Z is the geodata floor's (arenaFloor).
	gludinArenaMiddle = botclient.Point{X: -87920, Y: 142220, Z: -3600}
	// gludinArenaWest and gludinArenaEast are the arena bots' own spots
	// (#961): open ground outside the Gludin arena, west and east of it,
	// 5000 apart (two grid regions of 2048 and more: neither bot sees the
	// other) and over 6000 from pvpGround in Y. Their walks into the arena
	// are about 5100 and 2700 long; no monster spawns within 9000 of the
	// arena, and Gludin's guards stand over 5000 from either. Their Z is
	// the geodata floor's (arenaFloor).
	gludinArenaWest = botclient.Point{X: -90920, Y: 139220, Z: -3736}
	gludinArenaEast = botclient.Point{X: -85920, Y: 142220, Z: -3408}
	// gludinTown is a Gludin village restart point (restartPointAreas.xml
	// gludin_town), in its peace zone: the GM waits there, out of the
	// arena bots' reach.
	gludinTown = botclient.Point{X: -83520, Y: 150560, Z: -3000}
)

// inGludinArena reports whether p lies inside the Gludin arena's polygon
// (ArenaZone.xml gludin_pvp, an almost square NPoly), by its inner box.
func inGludinArena(p botclient.Point) bool {
	return p.X > -88408 && p.X < -87429 && p.Y > 141733 && p.Y < 142708 && p.Z >= -3752 && p.Z <= -3352
}

// duelRefused reports whether system message id refuses a duel challenge
// to its challenger (network/duel.go, docs/pvp/server-duels.md): 1926 no
// such player, 1931 declined, 1940 the challenger cannot duel, 2017-2028
// the target cannot or is too far.
func duelRefused(id int32) bool {
	return id == 1926 || id == 1931 || id == 1940 || id >= 2017 && id <= 2028
}

// pvpPersona is the pvp preset's persona as a scenario runs it: a Damage
// fighter (bpLeaderPersona) whose PvP modes all play, as the preset sets
// them (botclient's pvpPolicy, the registry's "pvp" preset).
func pvpPersona() botclient.Persona {
	p := bpLeaderPersona()
	p.PvP = pvpScenarioPolicy()
	return p
}

// hitOn matches an Attack of attacker with a hit on target.
func hitOn(attacker, target int32) func(botclient.Event) bool {
	return func(ev botclient.Event) bool {
		a, ok := ev.(botclient.Attack)
		return ok && a.AttackerID == attacker && slices.ContainsFunc(a.Hits, func(h botclient.AttackHit) bool { return h.TargetID == target })
	}
}

// seenSince reports whether f read an event match accepts at index from or
// later.
func seenSince(f *farmer, from int, match func(botclient.Event) bool) bool {
	return slices.ContainsFunc(f.watch.Seen(from), func(s Seen) bool { return match(s.Event) })
}

// pvpMeet brings the GM to pvpGround, recalls the bots fs and the client c
// to it and has the GM heal them all: a duel wants HP and MP at least
// half, and a heal starts every scenario from full bars.
func pvpMeet(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, c *Client, fs ...*farmer) {
	t.Helper()
	gmTeleport(t, ctx, gm, pvpGround)
	for _, f := range fs {
		recallBot(t, ctx, tg, gm, f.name)
	}
	for _, f := range fs {
		waitForBy(t, ctx, f.name+" at pvpGround", time.Now().Add(time.Minute), func() bool {
			return dist(f.bot.Status().Position, pvpGround) <= 300
		})
	}
	recallClient(t, ctx, gm, c)
	names := []string{c.Self.Name}
	for _, f := range fs {
		names = append(names, f.name)
	}
	for _, n := range names {
		if err := gm.Command(ctx, "heal "+n); err != nil {
			t.Fatal(err)
		}
	}
}

// pvpSelf follows a client's own CP, HP, MP and PvP flag from what it
// reads: its UserInfo carries the flag (character_pvpflag.go) and the
// vitals, StatusUpdate the vitals.
type pvpSelf struct {
	id           int32
	hp, maxHP    int32
	cp, mp       int32
	flagged      bool
	flaggedAt    time.Time
	unflaggedAt  time.Time
	lowest       int32
	lowestFollow bool
}

func (s *pvpSelf) note(ev botclient.Event) {
	switch e := ev.(type) {
	case botclient.UserInfo:
		if e.ObjectID != s.id {
			return
		}
		s.hp, s.maxHP, s.cp, s.mp = e.HP, e.MaxHP, e.CP, e.MP
		switch {
		case e.PvPFlag != 0 && !s.flagged:
			s.flagged, s.flaggedAt, s.unflaggedAt = true, time.Now(), time.Time{}
		case e.PvPFlag == 0 && s.flagged:
			s.flagged, s.unflaggedAt = false, time.Now()
		}
	case botclient.StatusUpdate:
		if e.ObjectID != s.id {
			return
		}
		if e.Set&botclient.StatusHP != 0 {
			s.hp = e.HP
		}
		if e.Set&botclient.StatusMaxHP != 0 {
			s.maxHP = e.MaxHP
		}
		if e.Set&botclient.StatusCP != 0 {
			s.cp = e.CP
		}
		if e.Set&botclient.StatusMP != 0 {
			s.mp = e.MP
		}
	default:
		return
	}
	if s.lowestFollow && s.hp < s.lowest {
		s.lowest = s.hp
	}
}

// keepAlive has the GM heal c whenever s shows it under half HP, at most
// every 3 s: the bot fighting it back must not kill it before its flag
// runs out. The heal sets the vitals alone (admin_manage.go healCreature).
func keepAlive(t *testing.T, ctx context.Context, gm *GMClient, c *Client, s *pvpSelf) func() {
	var healed time.Time
	return func() {
		if s.maxHP > 0 && 2*s.hp < s.maxHP && time.Since(healed) >= 3*time.Second {
			healed = time.Now()
			if err := gm.Command(ctx, "heal "+c.Self.Name); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// TestLivePvPDuel has a client challenge a pvp bot to a duel
// (docs/pvp/finding.md, X5): the bot accepts, and both fight, the client
// swinging back once the duel starts; the duel ends with no death (a
// killing hit leaves 1 HP; the one server case that kills inside the duel is played once more,
// #1527), and the server gives both the vitals they
// started it with.
func TestLivePvPDuel(t *testing.T) {
	t.Parallel()
	livePvPDuel(t, armPresent)
}

// TestLivePvPDuelHunterPvP is TestLivePvPDuel for the hunter at the PvP modes on the present brain
// (part of #1164).
func TestLivePvPDuelHunterPvP(t *testing.T) {
	t.Parallel()
	livePvPDuel(t, armPvPPresent)
}

// TestLivePvPDuelPvPNewBrain is TestLivePvPDuelHunterPvP on the new brain (internal/brain): the
// same persona, character, steps and assertions, a bot of an account of its own.
func TestLivePvPDuelPvPNewBrain(t *testing.T) {
	t.Parallel()
	livePvPDuel(t, armPvPNewBrain)
}

// duelStancePeriod is how long the server keeps a combat stance after the last swing
// (task.AttackStancePeriod).
const duelStancePeriod = 15 * time.Second

// livePvPDuel is the scenario of TestLivePvPDuel for the bot of arm.
func livePvPDuel(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &pvpField)
	ctx := scenarioCtx(t, 12*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	acc, client := pvpAccounts(tg, "pvd", arm)
	c := enter(t, ctx, tg, client, unmarkedCharacter(t, client, pvpNames), nil)
	bot := bpRunOn(t, ctx, tg, arm, acc, &botclient.HumanFighter, arm.pvp(), withTravel(travel))
	pvpMeet(t, ctx, tg, gm, c, bot)
	waitForBy(t, ctx, bot.name+" healed", time.Now().Add(time.Minute), func() bool {
		s := bot.bot.Status()
		return s.MaxHP > 0 && s.HP == s.MaxHP && s.MP == s.MaxMP
	})

	// A hit that leaves a duellist under half a point of HP kills it inside the duel, where every
	// other lethal hit leaves 1 HP (#1527): that death is read before the duel's ExDuelEnd, is
	// logged and the duel is played once more, so the vitals check still runs. A second one, or a
	// death after the end, fails.
	attempt := func() (killed bool, from int, dd duelDeaths) {
		self := &pvpSelf{id: c.Self.ObjectID}
		botLowest := int32(-1)
		var result []string
		track := func(ev botclient.Event) {
			self.note(ev)
			dd.note(ev)
			switch e := ev.(type) {
			case botclient.ExDuelUpdateUserInfo:
				if e.ObjectID == bot.id {
					if botLowest < 0 || e.HP < botLowest {
						botLowest = e.HP
					}
				}
			case botclient.SystemMessage:
				if e.ID == 1950 || e.ID == 1952 || e.ID == 1955 {
					result = append(result, fmt.Sprintf("%d %q", e.ID, e.Text[0]))
				}
			}
		}

		botStart := bot.bot.Status()
		from = bot.seen()
		if err := c.Send(ctx, botwire.EncodeRequestDuelStart(bot.name, false)); err != nil {
			t.Fatal(err)
		}
		ev, err := c.Await(ctx, 45*time.Second, func(ev botclient.Event) bool {
			track(ev)
			switch e := ev.(type) {
			case botclient.ExDuelStart:
				return true
			case botclient.SystemMessage:
				return duelRefused(e.ID)
			}
			return false
		})
		if err != nil {
			t.Fatalf("the duel of %s and %s started: %v", c.Self.Name, bot.name, err)
		}
		if m, ok := ev.(botclient.SystemMessage); ok {
			t.Fatalf("the server refused %s's challenge of %s: system message %d %q", c.Self.Name, bot.name, m.ID, m.Text)
		}
		if self.maxHP == 0 {
			t.Fatalf("%s read none of its own HP before the duel", c.Self.Name)
		}
		start, startCP, startMP := self.hp, self.cp, self.mp
		self.lowest, self.lowestFollow = start, true
		t.Logf("%s accepted the duel; %s CP %d HP %d/%d MP %d, %s CP %d HP %d/%d MP %d", bot.name,
			c.Self.Name, startCP, start, self.maxHP, startMP, bot.name, botStart.CP, botStart.HP, botStart.MaxHP, botStart.MP)

		// Duellists attack each other without force once both are Duelling;
		// a ctrl-click is as good and raises no flag in the same duel.
		for _, p := range [][]byte{botwire.EncodeAction(bot.id, c.Pos()), botwire.EncodeAttackRequest(bot.id, c.Pos())} {
			if err := c.Send(ctx, p); err != nil {
				t.Fatal(err)
			}
		}
		watchUntilBy(t, ctx, c, bot.name+" fighting "+c.Self.Name+" in the duel", time.Now().Add(time.Minute), func() bool {
			return seenSince(bot, from, hitOn(bot.id, c.Self.ObjectID))
		}, track)
		watchUntilBy(t, ctx, c, "the duel's end", time.Now().Add(pvpDuelBound), func() bool { return dd.ended }, track)
		t.Logf("the duel ended: %v; %s lowest HP %d, %s lowest HP %d", result, c.Self.Name, self.lowest, bot.name, botLowest)
		ids := []int32{c.Self.ObjectID, bot.id}
		dd.merge(duelDeathsRead(bot, from))
		if killed, err := dd.verdict(ids...); err != nil {
			t.Fatal(err)
		} else if killed {
			t.Logf("a duellist died inside the duel: a hit left under half a point of HP (#1527); %s %v, %s %v", c.Self.Name, dd.before[c.Self.ObjectID], bot.name, dd.before[bot.id])
			return true, from, dd
		}
		if self.lowest >= start && (botLowest < 0 || botLowest >= botStart.HP) {
			t.Fatalf("neither duellist lost HP (%s lowest %d of %d, %s lowest %d of %d): nothing to restore", c.Self.Name, self.lowest, start, bot.name, botLowest, botStart.HP)
		}
		// The end restores the CP, HP and MP saved at the start
		// (network/duel.go restoreDuelCondition), each player told by a
		// StatusUpdate.
		watchUntilBy(t, ctx, c, c.Self.Name+"'s and "+bot.name+"'s CP, HP and MP back", time.Now().Add(30*time.Second), func() bool {
			s := bot.bot.Status()
			return self.cp >= startCP && self.hp >= start && self.mp >= startMP &&
				s.CP >= botStart.CP && s.HP >= botStart.HP && s.MP >= botStart.MP
		}, track)
		s := bot.bot.Status()
		t.Logf("vitals back: %s CP %d HP %d MP %d, %s CP %d HP %d MP %d", c.Self.Name, self.cp, self.hp, self.mp, bot.name, s.CP, s.HP, s.MP)
		dd.merge(duelDeathsRead(bot, from))
		if _, err := dd.verdict(ids...); err != nil {
			t.Fatal(err)
		}
		return false, from, dd
	}
	killed, from, dd := attempt()
	if !killed {
		return
	}
	// The bot restarted in the village, out of the duel's range; both are brought back.
	if dd.before[c.Self.ObjectID] {
		if err := gm.Command(ctx, "res "+c.Self.Name); err != nil {
			t.Fatal(err)
		}
	}
	if dd.before[bot.id] {
		bpRevived(t, ctx, bot, from, 2*time.Minute)
	}
	// The client's combat stance outlasts its last swing by task.AttackStancePeriod (15 s) and the
	// duel's end does not clear it; a challenger in combat is refused with 1940 (network/duel.go
	// duelRefusal). The wait is read from the client, so pvpMeet's heal still reaches its
	// StatusUpdate for the second attempt.
	stanceOver := time.Now().Add(duelStancePeriod + 5*time.Second)
	watchUntilBy(t, ctx, c, c.Self.Name+"'s combat stance over", stanceOver.Add(30*time.Second), func() bool {
		return !time.Now().Before(stanceOver)
	}, nil)
	pvpMeet(t, ctx, tg, gm, c, bot)
	waitForBy(t, ctx, bot.name+" healed", time.Now().Add(time.Minute), func() bool {
		s := bot.bot.Status()
		return s.MaxHP > 0 && s.HP == s.MaxHP && s.MP == s.MaxMP
	})
	if killed, _, _ = attempt(); killed {
		t.Fatalf("a duellist died inside the duel twice running: the second duel of %s and %s", c.Self.Name, bot.name)
	}
}

// TestLivePvPFightBack has a client force-attack a pvp bot
// (docs/pvp/targets.md, X4): the bot fights back; the client stops
// swinging, its flag runs out 40 s after its last hit, and the bot drops
// it. The GM heals the client meanwhile, so the bot's blows do not kill
// it first.
func TestLivePvPFightBack(t *testing.T) {
	t.Parallel()
	livePvPFightBack(t, armPresent)
}

// TestLivePvPFightBackHunterPvP is TestLivePvPFightBack for the hunter at the PvP modes on the
// present brain (part of #1164).
func TestLivePvPFightBackHunterPvP(t *testing.T) {
	t.Parallel()
	livePvPFightBack(t, armPvPPresent)
}

// TestLivePvPFightBackPvPNewBrain is TestLivePvPFightBackHunterPvP on the new brain
// (internal/brain): the same persona, character, steps and assertions, a bot of an account of
// its own.
func TestLivePvPFightBackPvPNewBrain(t *testing.T) {
	t.Parallel()
	livePvPFightBack(t, armPvPNewBrain)
}

// livePvPFightBack is the scenario of TestLivePvPFightBack for the bot of arm.
func livePvPFightBack(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &pvpField)
	ctx := scenarioCtx(t, 12*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	acc, client := pvpAccounts(tg, "pvf", arm)
	c := enter(t, ctx, tg, client, unmarkedCharacter(t, client, pvpNames), nil)
	bot := bpRunOn(t, ctx, tg, arm, acc, &botclient.HumanFighter, arm.pvp(), withTravel(travel))
	pvpMeet(t, ctx, tg, gm, c, bot)

	self := &pvpSelf{id: c.Self.ObjectID}
	keep := keepAlive(t, ctx, gm, c, self)
	var hit time.Time
	var botHits []time.Time
	track := func(ev botclient.Event) {
		self.note(ev)
		switch {
		case hitOn(c.Self.ObjectID, bot.id)(ev):
			hit = time.Now()
		case hitOn(bot.id, c.Self.ObjectID)(ev):
			botHits = append(botHits, time.Now())
		}
	}

	from := bot.seen()
	for _, p := range [][]byte{botwire.EncodeAction(bot.id, c.Pos()), botwire.EncodeAttackRequest(bot.id, c.Pos())} {
		if err := c.Send(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	watchUntilBy(t, ctx, c, c.Self.Name+"'s first hit on "+bot.name, time.Now().Add(30*time.Second), func() bool { return !hit.IsZero() }, track)
	// A move ends the client's attack: it swings no more.
	stand := c.Pos()
	if _, err := c.Move(ctx, botclient.Point{X: stand.X + 150, Y: stand.Y, Z: stand.Z}); err != nil {
		t.Fatalf("%s stops attacking: %v", c.Self.Name, err)
	}
	watchUntilBy(t, ctx, c, bot.name+" fighting "+c.Self.Name+" back", time.Now().Add(30*time.Second), func() bool {
		keep()
		return seenSince(bot, from, hitOn(bot.id, c.Self.ObjectID))
	}, track)
	watchUntilBy(t, ctx, c, c.Self.Name+"'s flag running out", time.Now().Add(pvpFlagBound), func() bool {
		keep()
		return !self.unflaggedAt.IsZero()
	}, track)
	if self.flaggedAt.IsZero() {
		t.Fatalf("%s's hit never flagged it", c.Self.Name)
	}
	t.Logf("%s flagged %v, unflagged %v after its last hit", c.Self.Name, self.flaggedAt.Sub(hit).Round(time.Second), self.unflaggedAt.Sub(hit).Round(time.Second))

	quiet := self.unflaggedAt.Add(pvpDropGrace)
	done := quiet.Add(pvpDropWatch)
	watchUntilBy(t, ctx, c, bot.name+" leaving "+c.Self.Name+" be", done.Add(30*time.Second), func() bool {
		keep()
		return time.Now().After(done)
	}, track)
	for _, at := range botHits {
		if at.After(quiet) {
			t.Errorf("%s hit %s %v after its flag ran out", bot.name, c.Self.Name, at.Sub(self.unflaggedAt).Round(100*time.Millisecond))
		}
	}
	for _, s := range bot.watch.Sent() {
		if (s.Op == botclient.OpAction || s.Op == botclient.OpAttackRequest) && s.Target == c.Self.ObjectID && s.At.After(quiet) {
			t.Errorf("%s acted on %s %v after its flag ran out (opcode %#x)", bot.name, c.Self.Name, s.At.Sub(self.unflaggedAt).Round(100*time.Millisecond), s.Op)
		}
	}
	if self.flagged {
		t.Errorf("%s flagged again: it attacked anew", c.Self.Name)
	}
}

// arenaFloor is p on the geodata floor near its Z.
func arenaFloor(t *testing.T, tg *Target, p botclient.Point) botclient.Point {
	t.Helper()
	p.Z = int32(tg.Nav(t).Engine.Height(int(p.X), int(p.Y), int(p.Z)))
	return p
}

// arenaSpot is a spot named name centred on at, outside the Gludin arena,
// of level pvpArenaLevel and no monster: a bot farming it sets out on its
// arena trip from there (arenaReady wants a spot reached) and walks in.
func arenaSpot(name string, at botclient.Point) *botclient.SpotRegistry {
	spot := datapack.Spot{
		Maker: name,
		Territory: &datapack.Territory{Name: name, MinZ: at.Z - 300, MaxZ: at.Z + 300, Nodes: []datapack.Point{
			{X: at.X - 300, Y: at.Y - 300}, {X: at.X + 300, Y: at.Y - 300}, {X: at.X + 300, Y: at.Y + 300}, {X: at.X - 300, Y: at.Y + 300},
		}},
		Center:   datapack.Point{X: at.X, Y: at.Y},
		Z:        at.Z,
		MinLevel: pvpArenaLevel, MaxLevel: pvpArenaLevel, MaximumNPCs: 1,
	}
	return botclient.NewSpotRegistry([]datapack.Spot{spot}, 1)
}

// TestLivePvPArena has two pvp bots of a fighter row and a client fight in
// the Gludin arena (docs/pvp/guards.md, X4b, X5, X11). The arena trip is
// due at once (BrainConfig.ArenaFirst) from each bot's own spot outside the
// arena, out of the other's sight (#961): a bot is an arena target only
// inside the arena, so neither fights before both set out, and no fight
// before the trip leaves one restarted in the village, broke, with no spot
// of its level to start the trip from.
// Once both bots fought, one dies, the GM killing it unless a fight did:
// an arena death to a player costs no experience
// (character_death_exp_karma.go deathLossExemption), and the bot restarts
// in Gludin village and walks back into the arena (arenaDied).
func TestLivePvPArena(t *testing.T) {
	t.Parallel()
	livePvPArena(t, armPresent)
}

// TestLivePvPArenaHunterPvP is TestLivePvPArena for the hunter at the PvP modes on the present
// brain (part of #1164).
func TestLivePvPArenaHunterPvP(t *testing.T) {
	t.Parallel()
	livePvPArena(t, armPvPPresent)
}

// TestLivePvPArenaPvPNewBrain is TestLivePvPArenaHunterPvP on the new brain (internal/brain): the
// same persona, characters, steps and assertions, bots of accounts of their own.
func TestLivePvPArenaPvPNewBrain(t *testing.T) {
	t.Parallel()
	livePvPArena(t, armPvPNewBrain)
}

// livePvPArena is the scenario of TestLivePvPArena for the bots of arm.
func livePvPArena(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &pvpArena)
	ctx := scenarioCtx(t, 25*time.Minute)
	travel := travelMap(t, tg)
	mid := arenaFloor(t, tg, gludinArenaMiddle)
	if !inGludinArena(mid) {
		t.Fatalf("the arena's middle %v lies outside it", mid)
	}
	town := arenaFloor(t, tg, gludinTown)
	gm := enterGM(t, ctx, tg)
	acc := func(n int) string { a, _ := tg.Account("pva"+arm.suffix, n); return a }
	persona := func() botclient.Persona {
		p := arm.pvp()()
		// The GM stands at the spot to recall the bot: never too crowded.
		p.Spots.Crowd = 0
		// No raise comes: the restart need not wait for one.
		p.Recover.ResurrectWait = 5 * time.Second
		return p
	}
	spots := []botclient.Point{arenaFloor(t, tg, gludinArenaWest), arenaFloor(t, tg, gludinArenaEast)}
	run := func(n int) *farmer {
		own := arenaSpot(fmt.Sprintf("e2e_gludin_arena_%d", n), spots[n-1])
		return bpRunOn(t, ctx, tg, arm, acc(n), &botclient.HumanFighter, persona, func(cfg *botclient.BrainConfig) {
			cfg.Travel, cfg.Spots, cfg.ArenaFirst = travel, own, time.Second
		})
	}
	a, b := run(1), run(2)
	c := enter(t, ctx, tg, acc(3), character(t, acc(3), &botclient.HumanFighter), nil)
	levelTo(t, ctx, gm, a, pvpArenaLevel)
	levelTo(t, ctx, gm, b, pvpArenaLevel)

	gmTeleport(t, ctx, gm, mid)
	recallClient(t, ctx, gm, c)
	if err := gm.Select(ctx, c.Self.ObjectID); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{fmt.Sprintf("set level %d", pvpArenaLevel), "heal " + c.Self.Name, "heal " + a.name, "heal " + b.name} {
		if err := gm.OnTarget(ctx, c.Self.ObjectID, cmd); err != nil {
			t.Fatal(err)
		}
	}
	// Each bot to its own spot, then the GM out of the arena's way, where
	// the bots would take it for a target.
	for i, f := range []*farmer{a, b} {
		gmTeleport(t, ctx, gm, spots[i])
		recallBot(t, ctx, tg, gm, f.name)
	}
	gmTeleport(t, ctx, gm, town)

	trip := map[*farmer]bool{}
	onTrip := func() bool {
		for _, f := range []*farmer{a, b} {
			if r := f.bot.Status().Rule; r == "arena" || r == "arena fight" {
				trip[f] = true
			}
		}
		return trip[a] && trip[b]
	}
	// The spot retry (a minute) after an unreachable pick from where the
	// bot entered, the walk to the spot's centre, then the walk in.
	watchUntilBy(t, ctx, c, "both bots on their arena trip", time.Now().Add(4*time.Minute), onTrip, nil)
	exp := bpExpAll(a, b)
	if exp[a] < 0 || exp[b] < 0 {
		t.Fatalf("no UserInfo with the bots' exp: %s %d, %s %d", a.name, exp[a], b.name, exp[b])
	}
	from := map[*farmer]int{a: a.seen(), b: b.seen()}
	t.Logf("%s exp %d and %s exp %d on their arena trip", a.name, exp[a], b.name, exp[b])

	for _, p := range [][]byte{botwire.EncodeAction(b.id, c.Pos()), botwire.EncodeAttackRequest(b.id, c.Pos())} {
		if err := c.Send(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	ids := []int32{a.id, b.id, c.Self.ObjectID}
	fought := func(f *farmer) bool {
		return seenSince(f, from[f], func(ev botclient.Event) bool {
			at, ok := ev.(botclient.Attack)
			return ok && at.AttackerID == f.id && slices.ContainsFunc(at.Hits, func(h botclient.AttackHit) bool {
				return h.TargetID != f.id && slices.Contains(ids, h.TargetID)
			})
		})
	}
	watchUntilBy(t, ctx, c, "both bots fighting in the arena", time.Now().Add(3*time.Minute), func() bool {
		return fought(a) && fought(b)
	}, nil)

	diedAt := func(f *farmer) int {
		for i, s := range f.watch.Seen(from[f]) {
			if d, ok := s.Event.(botclient.Die); ok && d.ObjectID == f.id {
				return from[f] + i
			}
		}
		return -1
	}
	victim := a
	died := diedAt(a)
	if died < 0 {
		if died = diedAt(b); died >= 0 {
			victim = b
		}
	}
	if died < 0 {
		t.Logf("no fight killed a bot yet: the GM kills %s", a.name)
		killFrom := a.seen()
		if err := gm.Command(ctx, "kill "+a.name); err != nil {
			t.Fatal(err)
		}
		bpDied(t, ctx, a, killFrom)
		died = diedAt(a)
	}
	revived := bpRevived(t, ctx, victim, died, 2*time.Minute)
	t.Logf("%s died in the arena and restarted", victim.name)
	for _, s := range victim.watch.Seen(from[victim]) {
		if u, ok := s.Event.(botclient.UserInfo); ok && u.ObjectID == victim.id && u.Exp < exp[victim] {
			t.Fatalf("%s's arena death took experience: %d, had %d", victim.name, u.Exp, exp[victim])
		}
	}
	waitForBy(t, ctx, victim.name+" restarted out of the arena", time.Now().Add(time.Minute), func() bool {
		return !inGludinArena(victim.bot.Status().Position)
	})
	landed := victim.bot.Status().Position
	t.Logf("%s restarted at %v, %.0f from the arena's middle", victim.name, landed, dist(landed, mid))
	watchUntilBy(t, ctx, c, victim.name+" back in the arena", time.Now().Add(6*time.Minute), func() bool {
		return inGludinArena(victim.bot.Status().Position)
	}, nil)
	moves := 0
	for _, s := range sentOf(victim.watch.Sent(), botclient.OpMoveBackwardToLocation) {
		if s.At.After(victim.watch.Seen(revived)[0].At) {
			moves++
		}
	}
	if moves == 0 {
		t.Fatalf("%s came back into the arena with no move of its own", victim.name)
	}
	if got := bpExp(victim); got != exp[victim] {
		t.Errorf("%s exp %d back in the arena, had %d", victim.name, got, exp[victim])
	}
	t.Logf("%s walked back into the arena (%d moves)", victim.name, moves)
}

// TestLivePvPHealer has an M11 bot party of a farmer (the leader, Damage)
// and a support Cleric (SupportFlagged on) attacked by the GM in the open
// world, and a client heal the GM, which flags the client
// (docs/pvp/party.md, X9): the farmer turns on the enemy healer, the
// client, which flags the farmer, and the Cleric heals the flagged farmer.
// The Cleric is a new human mystic each run, levelled to 20 by the GM, that
// becomes a Cleric at Talking Island's class master (TestLiveBotPartyRaise);
// the GM gives it its heals, as //set level gives no SP to learn them.
func TestLivePvPHealer(t *testing.T) {
	t.Parallel()
	livePvPHealer(t, armPresent)
}

// TestLivePvPHealerHunterPvP is TestLivePvPHealer for the hunter at the PvP modes on the present
// brain (part of #1164): the party's PvP, the rows "party fight" and "party buff".
func TestLivePvPHealerHunterPvP(t *testing.T) {
	t.Parallel()
	livePvPHealer(t, armPvPPresent)
}

// TestLivePvPHealerPvPNewBrain is TestLivePvPHealerHunterPvP on the new brain (internal/brain):
// the same personas, characters, steps and assertions, bots of accounts of their own.
func TestLivePvPHealerPvPNewBrain(t *testing.T) {
	t.Parallel()
	livePvPHealer(t, armPvPNewBrain)
}

// livePvPHealer is the scenario of TestLivePvPHealer for the bots of arm.
func livePvPHealer(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	// The class master's lock, then the field's: every scenario takes them in this order.
	alone(t, &townNPCs)
	alone(t, &pvpField)
	ctx := scenarioCtx(t, 25*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	acc, client := pvpAccounts(tg, "pvh", arm)
	// The leader reads skill types from the travel map's skill table
	// (Brain.skillAt): without it, no cast is a heal and the client never
	// becomes the enemy healer (the fourth live run).
	leader := bpRunOn(t, ctx, tg, arm, acc, &botclient.HumanFighter, arm.leader(), withTravel(travel))
	cleric := bpRunOn(t, ctx, tg, arm, freshAccount(tg, pvpClericGroup(arm)), &botclient.HumanMystic, func() botclient.Persona {
		p := arm.member()()
		errandsOff(&p)
		p.ClassChange = botclient.DefaultPersona().ClassChange
		p.ClassChange.Builds = map[int32]int32{botclient.HumanMystic.ID: bpCleric}
		p.PvP.SupportFlagged = true
		return p
	}, withTravel(travel))

	// The class change by Talking Island's master: the human mystic's
	// start lies over its Reach (8000) from it, so the GM first brings
	// the new character to recoverGround, about 4300 from the master, as
	// TestLiveBotPartyRaise does (the first live run waited 9m on a bot
	// that never left its start).
	bpGather(t, ctx, tg, gm, cleric)
	levelTo(t, ctx, gm, cleric, 20)
	becomes(t, ctx, cleric, bpCleric)
	gmOn(t, ctx, gm, cleric, fmt.Sprintf("skill set %d 1", pvpHeal), fmt.Sprintf("skill set %d 1", pvpBattleHeal), "heal "+cleric.name)
	waitFor(t, ctx, cleric.name+" knowing its heals", func() bool { return cleric.bot.Status().Heals })

	// The client enters once the class change is done, and reads on
	// through every later wait (pump): a client that read nothing for
	// minutes cast no heal in the second live run.
	ch := unmarkedCharacter(t, client, pvpNames)
	ch.Class = botclient.HumanMystic
	c := enter(t, ctx, tg, client, ch, nil)
	pvpMeet(t, ctx, tg, gm, c, leader, cleric)
	if err := gm.Select(ctx, c.Self.ObjectID); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{fmt.Sprintf("set level %d", pvpHealerLevel), fmt.Sprintf("skill set %d 1", pvpHeal), "heal " + c.Self.Name} {
		if err := gm.OnTarget(ctx, c.Self.ObjectID, cmd); err != nil {
			t.Fatal(err)
		}
	}
	// The client's sword (24 P.Atk against a mystic's fists' 3): its
	// fists dealt about 3 a hit, which the leader's CP regeneration
	// outlasted (the eleventh live run). A hit of about 20, a critical
	// one twice that, cannot kill a 126 HP leader from the Cleric's 60 %
	// before the GM's rescue under a third.
	if err := gm.Give(ctx, c.Self.ObjectID, pvpSword, 1); err != nil {
		t.Fatal(err)
	}
	sword := int32(0)
	if _, err := c.Await(ctx, 30*time.Second, func(ev botclient.Event) bool {
		u, ok := ev.(botclient.InventoryUpdate)
		for _, ch := range u.Changes {
			if ok && ch.State != botclient.ItemRemoved && ch.Item.TemplateID == pvpSword {
				sword = ch.Item.ObjectID
			}
		}
		return sword != 0
	}); err != nil {
		t.Fatalf("%s receiving the GM's sword: %v", c.Self.Name, err)
	}
	if err := c.Send(ctx, botwire.EncodeUseItem(sword)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Await(ctx, 30*time.Second, func(ev botclient.Event) bool {
		u, ok := ev.(botclient.InventoryUpdate)
		return ok && slices.ContainsFunc(u.Changes, func(ch botclient.ItemChange) bool {
			return ch.Item.ObjectID == sword && ch.Item.Equipped
		})
	}); err != nil {
		t.Fatalf("%s wielding the sword: %v", c.Self.Name, err)
	}
	bpForm(t, ctx, leader, cleric)
	waitFor(t, ctx, cleric.name+" by "+leader.name, func() bool {
		return dist(cleric.bot.Status().Position, leader.bot.Status().Position) <= 400
	})

	// The GM's force attack flags it (PvPVsNormalTime). The GM reads on
	// through every later wait (pump): its fight sends it frames.
	//
	// The GM keeps the leader under pressure: the Cleric heals only a
	// leader losing HP, and the GM's auto attack ended after one swing
	// once the leader turned on the client (the eighth live run). Pump
	// sends the GM's attack again when it has not swung at the leader for
	// pvpPress, at most once per pvpPress (one frame in 3 s, far under the
	// frame limit), until the leader turns on the client; from then the
	// client presses its own melee attack on the leader the same way, at
	// most once per pvpClientPress (under one frame a second): the GM's
	// fists (about 5 a hit) never got through the leader's CP, which a
	// player's hits wear down first (the tenth live run: 112 damage, HP
	// never under full), and the leader hitting the client, who has no
	// karma, keeps it flagged, where its hits on the GM, who has, do not
	// (character_pvpflag.go). The GM's admin heal, which touches no flag,
	// keeps the leader alive under a third of its HP and the client
	// (keepAlive) under half.
	gmSelf, cSelf := &pvpSelf{id: gm.Self.ObjectID}, &pvpSelf{id: c.Self.ObjectID}
	t.Cleanup(func() { pvpUnflagGM(t, gm, gmSelf, leader, cleric) })
	keepClient := keepAlive(t, ctx, gm, c, cSelf)
	var swungAt, pressedAt, rescuedAt, cSwungAt, cPressedAt time.Time
	clientPress, cPresses, rescues := false, 0, 0
	lowest := int32(-1)
	note := func(ev botclient.Event) {
		gmSelf.note(ev)
		if hitOn(gm.Self.ObjectID, leader.id)(ev) {
			swungAt = time.Now()
		}
	}
	cNote := func(ev botclient.Event) {
		cSelf.note(ev)
		if hitOn(c.Self.ObjectID, leader.id)(ev) {
			cSwungAt = time.Now()
		}
	}
	pump := func() {
		if err := gm.Watch(ctx, 200*time.Millisecond, note); err != nil {
			t.Fatalf("the GM reading: %v", err)
		}
		if err := c.Watch(ctx, 100*time.Millisecond, cNote); err != nil {
			t.Fatalf("%s reading: %v", c.Self.Name, err)
		}
		if st := leader.bot.Status(); st.MaxHP > 0 && (lowest < 0 || st.HP < lowest) {
			lowest = st.HP
		}
		if st := leader.bot.Status(); st.MaxHP > 0 && 3*st.HP < st.MaxHP && time.Since(rescuedAt) >= pvpPress {
			rescuedAt = time.Now()
			rescues++
			if err := gm.Command(ctx, "heal "+leader.name); err != nil {
				t.Fatal(err)
			}
		}
		keepClient()
		switch {
		case clientPress:
			if time.Since(cSwungAt) < pvpClientPress || time.Since(cPressedAt) < pvpClientPress {
				break
			}
			cPressedAt = time.Now()
			ps := [][]byte{botwire.EncodeAttackRequest(leader.id, c.Pos())}
			if cPresses == 0 {
				ps = append([][]byte{botwire.EncodeAction(leader.id, c.Pos())}, ps...)
			}
			cPresses++
			for _, p := range ps {
				if err := c.Send(ctx, p); err != nil {
					t.Fatal(err)
				}
			}
		case !swungAt.IsZero() && time.Since(swungAt) >= pvpPress && time.Since(pressedAt) >= pvpPress:
			pressedAt = time.Now()
			if err := gm.Send(ctx, botwire.EncodeAttackRequest(leader.id, gm.Pos())); err != nil {
				t.Fatal(err)
			}
		}
	}
	from := leader.seen()
	for _, p := range [][]byte{botwire.EncodeAction(leader.id, gm.Pos()), botwire.EncodeAttackRequest(leader.id, gm.Pos())} {
		if err := gm.Send(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := gm.Await(ctx, 30*time.Second, func(ev botclient.Event) bool {
		note(ev)
		return hitOn(gm.Self.ObjectID, leader.id)(ev)
	}); err != nil {
		t.Fatalf("the GM hits %s: %v", leader.name, err)
	}
	gmFlagged := func(ev botclient.Event) bool {
		r, ok := ev.(botclient.RelationChanged)
		return ok && r.ObjectID == gm.Self.ObjectID && r.PvPFlag != 0
	}
	waitForBy(t, ctx, leader.name+" seeing the GM flagged", time.Now().Add(30*time.Second), func() bool {
		pump()
		return seenSince(leader, from, gmFlagged)
	})

	// The client's Heal on the flagged GM flags the client
	// (character_pvpflag.go skillTargetFlagsPvP). A beneficial cast on a
	// flagged player outside the caster's party needs ctrl, else the
	// server answers 109 (character_social.go beneficialCastAllowed).
	healFrom := leader.seen()
	for _, p := range [][]byte{botwire.EncodeAction(gm.Self.ObjectID, c.Pos()), botwire.EncodeRequestMagicSkillUse(pvpHeal, true)} {
		if err := c.Send(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	var trail []string
	if _, err := c.Await(ctx, 30*time.Second, func(ev botclient.Event) bool {
		switch e := ev.(type) {
		case botclient.ActionFailed:
			trail = append(trail, "action failed")
		case botclient.SystemMessage:
			trail = append(trail, fmt.Sprintf("system message %d %q", e.ID, e.Text))
		case botclient.MyTargetSelected:
			trail = append(trail, fmt.Sprintf("target %d", e.ObjectID))
		case botclient.MagicSkillUse:
			if e.CasterID == c.Self.ObjectID {
				trail = append(trail, fmt.Sprintf("cast %d on %d", e.SkillID, e.TargetID))
			}
		}
		m, ok := ev.(botclient.MagicSkillUse)
		return ok && m.CasterID == c.Self.ObjectID && m.TargetID == gm.Self.ObjectID && m.SkillID == pvpHeal
	}); err != nil {
		t.Fatalf("%s heals the GM at %v, the GM at %v: %v; read %v", c.Self.Name, c.Pos(), gm.Pos(), err, trail)
	}

	targets := func() bool {
		pump()
		return slices.ContainsFunc(leader.watch.Sent(), func(s Sent) bool {
			return (s.Op == botclient.OpAction || s.Op == botclient.OpAttackRequest) && s.Target == c.Self.ObjectID
		})
	}
	watchUntilBy(t, ctx, c, leader.name+" turning on "+c.Self.Name+", the enemy healer", time.Now().Add(time.Minute), targets, cNote)
	t.Logf("%s turned on %s", leader.name, c.Self.Name)
	clientPress = true

	// The Cleric's heal on the leader, since the client's heal, while the
	// leader's own UserInfo shows it flagged: its hits on the flagged GM
	// and client flagged it. The flag is read from before the GM's attack:
	// the leader's first hit on the GM flags it, and a flag already on
	// sends no new UserInfo (the fifth live run).
	heals := func(skill int32) bool { return skill == pvpHeal || skill == pvpBattleHeal }
	// clericRow is the leader's lowest HP on the Cleric's party row, the HP
	// its heals are gated on, and how many rows were under the Heal's 60 %:
	// a row under it with no cast is the Cleric's miss, none the press's
	// (#989).
	clericRow := func() (lowest int32, under int) {
		lowest = -1
		for _, s := range cleric.watch.Seen(0) {
			u, ok := s.Event.(botclient.PartySmallWindowUpdate)
			if !ok || u.Member.ObjectID != leader.id || u.Member.MaxHP <= 0 {
				continue
			}
			if m := u.Member; lowest < 0 || m.HP < lowest {
				lowest = m.HP
			}
			if u.Member.HP*100 < u.Member.MaxHP*60 {
				under++
			}
		}
		return lowest, under
	}
	healedFlagged := func() string {
		flagged, cast, infos, flagOn := false, 0, 0, 0
		hits, struck, karma := make(map[int32]int), 0, make(map[int32]int32)
		missed, dealt, cHits, cDealt := 0, 0, 0, 0
		for i, s := range leader.watch.Seen(from) {
			switch e := s.Event.(type) {
			case botclient.UserInfo:
				if e.ObjectID == leader.id {
					flagged = e.PvPFlag != 0
					infos++
					if flagged {
						flagOn++
					}
				}
			case botclient.RelationChanged:
				if e.ObjectID == gm.Self.ObjectID || e.ObjectID == c.Self.ObjectID {
					karma[e.ObjectID] = e.Karma
				}
			case botclient.Attack:
				if e.AttackerID == leader.id {
					for _, h := range e.Hits {
						hits[h.TargetID]++
					}
				}
				if e.AttackerID == c.Self.ObjectID {
					for _, h := range e.Hits {
						if h.TargetID == leader.id {
							cHits++
							cDealt += int(h.Damage)
						}
					}
				}
				if e.AttackerID == gm.Self.ObjectID {
					struck++
					for _, h := range e.Hits {
						if h.TargetID != leader.id {
							continue
						}
						if h.Missed() {
							missed++
						}
						dealt += int(h.Damage)
					}
				}
			case botclient.MagicSkillUse:
				if from+i < healFrom || e.CasterID != cleric.id || e.TargetID != leader.id || !heals(e.SkillID) {
					continue
				}
				if flagged {
					return ""
				}
				cast++
			}
		}
		// What the Cleric reads of the leader's flag, for a failure.
		seenFlag := int32(-1)
		for _, s := range cleric.watch.Seen(0) {
			if r, ok := s.Event.(botclient.RelationChanged); ok && r.ObjectID == leader.id {
				seenFlag = int32(r.PvPFlag)
			}
		}
		rowLowest, rowsUnder := clericRow()
		st := leader.bot.Status()
		return fmt.Sprintf("%s HP %d/%d (lowest %d; the Cleric's party row lowest %d, %d rows under 60 %%), %d GM rescues, flagged %v in %d UserInfo (%d flagged; the Cleric reads flag %d), hits %v, the GM's swings at it %d (%d missed, %d damage), %s's hits on it %d (%d damage, %d presses), karma of the GM and client %v, %d heals of it unflagged",
			leader.name, st.HP, st.MaxHP, lowest, rowLowest, rowsUnder, rescues, flagged, infos, flagOn, seenFlag, hits, struck, missed, dealt, c.Self.Name, cHits, cDealt, cPresses, karma, cast)
	}
	untilBy(t, ctx, cleric.name+" healing the flagged "+leader.name, time.Now().Add(3*time.Minute), func() string {
		if err := c.Watch(ctx, 300*time.Millisecond, cNote); err != nil {
			return err.Error()
		}
		pump()
		return healedFlagged()
	})
	if seenSince(leader, from, func(ev botclient.Event) bool { d, ok := ev.(botclient.Die); return ok && d.ObjectID == leader.id }) {
		t.Fatalf("%s died in the fight", leader.name)
	}
	rowLowest, rowsUnder := clericRow()
	t.Logf("%s healed the flagged %s: its HP lowest %d, the Cleric's party row lowest %d (%d rows under 60 %%), %d presses, %d GM rescues",
		cleric.name, leader.name, lowest, rowLowest, rowsUnder, cPresses, rescues)
}

// pvpUnflagGM logs the bots fs out, stops the GM's attack and waits, at
// most pvpFlagBound, until the GM's flag runs out: a pooled GM must not
// walk flagged into the next scenario, whose bots fight flagged players,
// and a bot it attacked would fight it back meanwhile.
func pvpUnflagGM(t *testing.T, gm *GMClient, s *pvpSelf, fs ...*farmer) {
	for _, f := range fs {
		f.stop()
	}
	ctx, cancel := context.WithTimeout(context.Background(), pvpFlagBound+30*time.Second)
	defer cancel()
	p := gm.Pos()
	if _, err := gm.Move(ctx, botclient.Point{X: p.X + 100, Y: p.Y, Z: p.Z}); err != nil {
		t.Logf("the GM stops attacking: %v", err)
	}
	if _, err := gm.Await(ctx, pvpFlagBound, func(ev botclient.Event) bool {
		s.note(ev)
		return !s.unflaggedAt.IsZero()
	}); err != nil {
		t.Logf("the GM's flag running out (flagged %v): %v", s.flagged, err)
	}
}
