package e2e

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The Temple Knight's cubics (datapack skills/0000-0099.xml, classes
// elvenFighter.xml): Summon Storm Cubic (cubic 1) and Summon Life Cubic
// (cubic 3), 5 and 6 Crystal: D-Grade a cast at level 1; Cubic Mastery
// level 1, learned at 43, raises the cap to two cubics. The knight plays
// at 45: the experience its death loses never takes it under 43, where its
// row keeps Storm Cubic only.
const (
	classTempleKnight int32 = 20
	cubicKnightLevel        = 45
	skillStormCubic   int32 = 10
	skillLifeCubic    int32 = 67
	skillCubicMastery int32 = 143
	cubicStorm        int32 = 1
	cubicLife         int32 = 3
	// cubicCrystals lasts the two summons, their re-summons after the
	// death and a refused one's retry: 11 a pair.
	cubicCrystals = 60
	// cubicSummons bounds both summons: two 6 s casts, a stand-up, the
	// UserInfo after each.
	cubicSummons = 2 * time.Minute
	// cubicHold is how long both cubics listed are watched drawing no
	// summon.
	cubicHold = 45 * time.Second
)

// cubicRun is what a scenario saw of a bot's cubics: the last UserInfo's
// list and the summons it sent, by skill, since the scan began.
type cubicRun struct {
	from, sentSeen int
	cubics         []int32
	casts          map[int32]int
	died           bool
}

// scan reads the bot's events and sent frames since the last scan.
func (c *cubicRun) scan(f *farmer) {
	seen := f.watch.Seen(c.from)
	c.from += len(seen)
	for _, s := range seen {
		switch e := s.Event.(type) {
		case botclient.UserInfo:
			c.cubics = e.Cubics
		case botclient.Die:
			if e.ObjectID == f.id {
				c.died, c.cubics = true, nil
			}
		}
	}
	sent := f.watch.Sent()
	for i := c.sentSeen; i < len(sent); i++ {
		if p := sent[i]; p.Op == botclient.OpRequestMagicSkillUse && (p.Target == skillStormCubic || p.Target == skillLifeCubic) {
			c.casts[p.Target]++
		}
	}
	c.sentSeen = len(sent)
}

// keeps waits until the bot's UserInfo lists both cubics, each summoned.
func (c *cubicRun) keeps(t *testing.T, ctx context.Context, f *farmer, what string) {
	t.Helper()
	waitForBy(t, ctx, f.name+" "+what, time.Now().Add(cubicSummons), func() bool {
		c.scan(f)
		return c.casts[skillStormCubic] > 0 && c.casts[skillLifeCubic] > 0 &&
			slices.Contains(c.cubics, cubicStorm) && slices.Contains(c.cubics, cubicLife)
	})
}

// TestLiveCubics runs a brain-run Temple Knight keeping its two cubics up
// (#636, docs/strategy.md row TK). A fresh Elven Fighter, recalled to
// orderField, is made a Temple Knight by the GM (//set class), set to level
// 45 and given Summon Storm Cubic, Summon Life Cubic, Cubic Mastery and
// Crystal D. Out of combat it summons both, and its UserInfo lists cubics
// 1 and 3; while both are listed it sends no summon for cubicHold. Killed
// by the GM (a death stops every cubic with no packet, network/cubic.go
// removeAllCubics), it restarts and summons both again. No GM command the
// harness allows shortens a cubic's 15 min life: a UserInfo that drops an
// expired cubic is unit tested (botclient TestCubicSequence).
func TestLiveCubics(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &servitorField)
	ctx := scenarioCtx(t, 12*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	// A class change cannot be undone: a new character each run.
	f := runWatched(t, ctx, tg, freshAccount(tg, "cb"), botSetup{
		class: &botclient.ElvenFighter,
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.IdleChance = 0
			p.Loot.Pickup = false
			p.Gear.Buy = false
			p.Shop.Reach = 0
			p.TrainerReach = 0
			p.ClassChange = botclient.ClassChangePolicy{}
			p.Newbie = botclient.NewbiePolicy{}
			p.Supply = botclient.SupplyPolicy{}
			p.Travel = botclient.TravelPolicy{}
			return p
		},
		// The reagent gate reads the summons' Crystal D from the travel
		// map's skills, as cmd/bots' bots have it.
		brain: func(cfg *botclient.BrainConfig) { cfg.Travel = travel },
	})

	gmTeleport(t, ctx, gm, orderField)
	if err := gm.Command(ctx, "recall "+f.name); err != nil {
		t.Fatal(err)
	}
	waitForBy(t, ctx, f.name+" recalled to the field", time.Now().Add(time.Minute), func() bool {
		return within(f.bot.Status().Position, orderField, 500)
	})
	// The class first: //set class takes its player off the grid and back
	// (network/admin_set_fields.go adminRespawn).
	gmOn(t, ctx, gm, f, "set class "+strconv.Itoa(int(classTempleKnight)))
	becomes(t, ctx, f, classTempleKnight)
	c := &cubicRun{from: len(f.watch.Seen(0)), sentSeen: len(f.watch.Sent()), casts: map[int32]int{}}
	gmOn(t, ctx, gm, f,
		"set level "+strconv.Itoa(cubicKnightLevel),
		fmt.Sprintf("skill set %d 1", skillStormCubic),
		fmt.Sprintf("skill set %d 1", skillLifeCubic),
		fmt.Sprintf("skill set %d 1", skillCubicMastery),
		fmt.Sprintf("give %d %d", crystalD, cubicCrystals),
		"heal",
	)
	c.keeps(t, ctx, f, "keeps Storm and Life Cubic")
	t.Logf("%s summoned its cubics: %v listed, casts %v, %d Crystal D left", f.name, c.cubics, c.casts, f.carries(crystalD))

	held := maps.Clone(c.casts)
	start := time.Now()
	waitForBy(t, ctx, f.name+" holds its cubics", start.Add(cubicHold+30*time.Second), func() bool {
		c.scan(f)
		for _, id := range []int32{skillStormCubic, skillLifeCubic} {
			if c.casts[id] != held[id] && slices.Contains(c.cubics, cubicStorm) && slices.Contains(c.cubics, cubicLife) {
				t.Fatalf("%s summoned skill %d again with both cubics listed %v", f.name, id, c.cubics)
			}
		}
		return time.Since(start) >= cubicHold
	})

	if err := gm.Command(ctx, "kill "+f.name); err != nil {
		t.Fatal(err)
	}
	waitForBy(t, ctx, f.name+" dies", time.Now().Add(time.Minute), func() bool {
		c.scan(f)
		return c.died
	})
	c.casts = map[int32]int{}
	c.keeps(t, ctx, f, "summons both cubics again after its death")
	t.Logf("%s summoned its cubics again: %v listed, casts %v, %d Crystal D left", f.name, c.cubics, c.casts, f.carries(crystalD))
}
