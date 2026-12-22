package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

const (
	// hunterLevel makes the trainer and the shop worth a visit to a persona
	// that runs errands: a fighter has skills to learn and Newbie Helper
	// buffs to take.
	hunterLevel = 8
	// hunterAdena pays for any supply trip.
	hunterAdena = 100_000
	// hunterPotions keeps a bot in its starter gear alive through most of its
	// fights: it buys none.
	hunterPotions = 50
	// gatekeeperTI is Roxxy (npc 30006), Talking Island's gatekeeper: the one
	// townsperson a hunter may deal with (the gatekeeper trip is the hunting
	// core's).
	gatekeeperTI = 30006
	// firstTownsperson is the lowest NPC id of the datapack's townspeople;
	// monsters are under it.
	firstTownsperson = 30000
	// leftVillage is how far from where it restarted the hunter has set off.
	leftVillage = 1500
)

var (
	// fighterTrainersTI and merchantsTI are the Talking Island village's
	// fighter trainers and merchants (spawnlist/17_25.xml).
	fighterTrainersTI = []int32{30026, 30027, 30028, 30029}
	merchantsTI       = []int32{30001, 30002, 30003, 30004}
)

// TestLiveHunter runs the hunter preset's persona (botclient.HunterPersona,
// #1124) as a human fighter with every reason to run errands: skill points to
// spend, adena, no shots and the GM's potions, standing in the village with a
// trainer and a merchant in sight. It claims a spot, kills, loots, is killed
// by the GM, restarts in a village, rests there and sets off for a spot
// again, and never deals with a townsperson but a gatekeeper: no errand in
// its status, no buy, sell or learn request, and no click or bypass on one.
func TestLiveHunter(t *testing.T) {
	t.Parallel()
	liveHunter(t, "h", nil)
}

// TestLiveHunterNewBrain is TestLiveHunter on the new brain (internal/brain,
// #1157): the same persona, character, steps and assertions, a bot of its own
// account, one run after the other on the newbie spots (alone).
func TestLiveHunterNewBrain(t *testing.T) {
	t.Parallel()
	liveHunter(t, "hnew", brain.Session)
}

// liveHunter is the scenario of TestLiveHunter on the brain session builds
// (nil: the present brain), with the account of group.
func liveHunter(t *testing.T, group string, session botclient.SessionBrainFunc) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &newbieSpots)
	ctx := scenarioCtx(t, 30*time.Minute)
	spots := spotRegistry(t, tg)
	travel, _ := townData(t, tg)
	gm := enterGM(t, ctx, tg)
	var f *farmer
	t.Cleanup(func() { forgetKilled(gm, f) })
	account, _ := tg.Account(group, 1)
	f = runWatched(t, ctx, tg, account, botSetup{
		class: &botclient.HumanFighter,
		persona: func() botclient.Persona {
			p := botclient.HunterPersona()
			// A village restart leaves it at 70 % HP (players.properties
			// RespawnRestoreHP): under this it sits down there.
			p.SitHP, p.StandHP = 80, 90
			return p
		},
		brain:   func(cfg *botclient.BrainConfig) { cfg.Spots, cfg.Travel = spots, travel },
		session: session,
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(f.visits())
		}
	})
	errand := func() {
		t.Helper()
		if s := f.bot.Status(); s.Errand != "" {
			t.Fatalf("%s runs the errand %q (rule %q)", f.name, s.Errand, s.Rule)
		}
	}
	farming := func() string {
		errand()
		if s := f.bot.Status(); s.Spot == "" || s.Rule != "farm" {
			return fmt.Sprintf("rule %q, spot %q (%s)", s.Rule, s.Spot, s.NoSpot)
		}
		return ""
	}

	gmOn(t, ctx, gm, f, fmt.Sprintf("set level %d", hunterLevel), fmt.Sprintf("set sp %d", trainerSP))
	gmTopUp(t, ctx, gm, f, adena, hunterAdena)
	gmTopUp(t, ctx, gm, f, healingPotion, hunterPotions)
	// Into the village, the errands' ground.
	gmTeleport(t, ctx, gm, townTI)
	recalled := f.seen()
	recallBot(t, ctx, tg, gm, f.name)
	inSight := func(ids []int32) bool {
		return slices.ContainsFunc(f.watch.Seen(0), func(s Seen) bool {
			n, ok := s.Event.(botclient.NPCInfo)
			return ok && slices.Contains(ids, n.NPCID)
		})
	}
	untilBy(t, ctx, f.name+" sees a trainer and a shop", time.Now().Add(time.Minute), func() string {
		if !inSight(fighterTrainersTI) || !inSight(merchantsTI) {
			return fmt.Sprintf("trainer %v, merchant %v since %d", inSight(fighterTrainersTI), inSight(merchantsTI), recalled)
		}
		return ""
	})

	alive := time.Now()
	keepAlive := func() {
		if time.Since(alive) > gmKeepAlive {
			gmTeleport(t, ctx, gm, townTI)
			alive = time.Now()
		}
	}
	untilBy(t, ctx, f.name+" claims a spot", time.Now().Add(8*time.Minute), func() string {
		keepAlive()
		return farming()
	})
	t.Logf("%s farms %s at %v", f.name, f.bot.Status().Spot, f.bot.Status().Position)
	untilBy(t, ctx, f.name+" kills and loots", time.Now().Add(15*time.Minute), func() string {
		keepAlive()
		errand()
		if r := readFight(f, 0); len(r.kills) == 0 || !r.pickedUp {
			return fmt.Sprintf("%d kills, %d drops of them, picked up %v", len(r.kills), r.loot, r.pickedUp)
		}
		return ""
	})
	r := readFight(f, 0)
	t.Logf("%s killed %d monsters and picked up loot", f.name, len(r.kills))

	// The GM kills it alive: a bot already dead reads no second Die.
	untilBy(t, ctx, f.name+" is up at its spot", time.Now().Add(8*time.Minute), func() string {
		keepAlive()
		return farming()
	})
	killed := f.watch.Len()
	if err := gm.Command(ctx, "kill "+f.name); err != nil {
		t.Fatal(err)
	}
	alive = time.Now()
	await := func(from int, what string, match func(botclient.Event) bool) int {
		t.Helper()
		wait, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		i, _, err := f.watch.Await(wait, from, match)
		if err != nil {
			t.Fatalf("%s %s: %v", f.name, what, err)
		}
		return i
	}
	died := await(killed, "died", func(ev botclient.Event) bool {
		d, ok := ev.(botclient.Die)
		return ok && d.ObjectID == f.id
	})
	revived := await(died, "restarted", func(ev botclient.Event) bool {
		v, ok := ev.(botclient.Revive)
		return ok && v.ObjectID == f.id
	})
	var village botclient.Point
	landed := await(revived, "teleported to the village", func(ev botclient.Event) bool {
		v, ok := ev.(botclient.TeleportToLocation)
		if ok && v.ObjectID == f.id {
			village = v.Pos
		}
		return ok && v.ObjectID == f.id
	})
	await(landed, "sat down to rest", func(ev botclient.Event) bool {
		v, ok := ev.(botwire.ChangeWaitType)
		return ok && v.ObjectID == f.id && v.Type == botwire.WaitSitting
	})
	errand()
	t.Logf("%s restarted and rests in the village", f.name)

	untilBy(t, ctx, f.name+" sets off for a spot again", time.Now().Add(8*time.Minute), func() string {
		keepAlive()
		errand()
		if s := f.bot.Status(); s.Spot == "" || dist(village, s.Position) < leftVillage {
			return fmt.Sprintf("rule %q, spot %q (%s), %.0f from where it restarted", s.Rule, s.Spot, s.NoSpot, dist(village, s.Position))
		}
		return ""
	})

	// No errand over the whole session: nothing bought, sold or learned, no
	// townsperson but the gatekeeper clicked, and no bypass but its own.
	townsfolk, gatekeepers := map[int32]int32{}, map[int32]bool{}
	for _, s := range f.watch.Seen(0) {
		if n, ok := s.Event.(botclient.NPCInfo); ok && !n.Summon && n.NPCID >= firstTownsperson {
			if n.NPCID == gatekeeperTI {
				gatekeepers[n.ObjectID] = true
			} else {
				townsfolk[n.ObjectID] = n.NPCID
			}
		}
	}
	atGatekeeper := false
	for _, p := range f.watch.Sent() {
		switch p.Op {
		case botclient.OpRequestBuyItem, botclient.OpRequestSellItem, botclient.OpRequestAcquireSkill:
			t.Errorf("%s sent the errand request %#02x", f.name, p.Op)
		case botclient.OpAction, botclient.OpAttackRequest:
			if npc, ok := townsfolk[p.Target]; ok {
				t.Errorf("%s clicked townsperson %d", f.name, npc)
			}
			atGatekeeper = atGatekeeper || gatekeepers[p.Target]
		case opBypass:
			if !atGatekeeper {
				t.Errorf("%s sent a bypass with no gatekeeper clicked: % x", f.name, p.Payload)
			}
		}
	}
}
