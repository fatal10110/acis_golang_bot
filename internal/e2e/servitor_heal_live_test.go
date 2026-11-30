package e2e

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The servitor heal scenario's seed (aCis_datapack/data/xml):
//   - classWarlock is the Warlock (classes, id 14): its row (botclient
//     warlockKit) heals its servitor with Servitor Heal and keeps Transfer
//     Pain on while it fights with its servitor out.
//   - skillTransferPain is Transfer Pain (skills/1200-1299.xml 1262), a
//     toggle: at level 5 (power 50) the server moves half of each hit
//     another creature lands on the owner onto its servitor within 900,
//     never taking the servitor under 1 HP (model/actor/player
//     character_stats.go shareDamageWithServitor). It is the only way to
//     hurt a servitor the werewolves leave alone (TestLiveServitorOrder).
const (
	classWarlock      int32 = 14
	skillTransferPain int32 = 1262
	transferPainLevel       = 5
)

// servitorField is held by the scenarios that fight on orderField, so that
// one's werewolves never fall on another's summoner.
var servitorField sync.Mutex

// healPacks bounds the werewolf packs the GM spawns until the Warlock heals
// its servitor, healPack is a pack's size and healWait how long after a
// pack's last death the heal may take: the fight's attack stance (the brain
// heals in combat only under half of ServitorHealHP) and Servitor Heal's
// 4 s cast. Transfer Pain goes on only once the summoner fights, after its
// servitor's orders, and Kat the Cat kills a werewolf in about two seconds:
// a pack of three lasts long enough for hits to land under it. A level 40
// summoner outlives a pack of three at full HP (TestLiveServitorOrder), so
// the GM heals it before each pack and whenever it drops under
// healGuardHP percent.
const (
	healPacks    = 4
	healPack     = 3
	healWait     = time.Minute
	healGuardHP  = 50
	healGuardGap = 3 * time.Second
)

// TestLiveServitorHeal runs a brain-run Warlock through a fight that hurts
// its servitor and checks its Servitor Heal on it (#768). A fresh Human
// Mystic, recalled to orderField, is made a Warlock by the GM (//set class,
// #833), then set to level 40 and given Summon Kat the Cat level 5, Wind
// Strike, Servitor Heal, Transfer Pain level 5 and Crystal D, with Kat the
// Cat as its summon, Wind Strike as its rotation and a ServitorHealHP of
// 100; its row's Transfer Pain and Servitor Heal are the Warlock kit's. It
// never walks (fatal10110/acis_golang#5589). Once its servitor is out the
// GM spawns packs of werewolves on it, the owner GM-healed before each
// pack and under healGuardHP: they hit the owner, Transfer Pain moves half of each hit
// onto the servitor, and once the fight is over the brain casts Servitor
// Heal on the hurt servitor, seen live as the summoner's MagicSkillLaunched
// on it. The summoner or its servitor dying fails the run.
func TestLiveServitorHeal(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &servitorField)
	ctx := scenarioCtx(t, 15*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	// A class change cannot be undone: a new character each run.
	f := runWatched(t, ctx, tg, freshAccount(tg, "wl"), botSetup{
		class: &botclient.HumanMystic,
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.IdleChance = 0
			p.Summons = []int32{skillSummonKat}
			p.ServitorBuffs = []int32{}
			p.AttackSkills = []int32{skillWindStrike}
			p.ServitorHealHP = 100
			// Nothing walks it off orderField (fatal10110/acis_golang#5589).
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
		// The summon gate reads the summon's crystals and upkeep from the
		// travel map's skills, as cmd/bots' bots have it.
		brain: func(cfg *botclient.BrainConfig) { cfg.Travel = travel },
	})
	t.Cleanup(func() { forgetKilled(gm, f) })

	gmTeleport(t, ctx, gm, orderField)
	if err := gm.Command(ctx, "recall "+f.name); err != nil {
		t.Fatal(err)
	}
	waitForBy(t, ctx, f.name+" recalled to the field", time.Now().Add(time.Minute), func() bool {
		return within(f.bot.Status().Position, orderField, 500)
	})
	// The class first: //set class takes its player off the grid and back
	// (network/admin_set_fields.go adminRespawn), before it has a servitor
	// or the skills it is given next.
	gmOn(t, ctx, gm, f, "set class "+strconv.Itoa(int(classWarlock)))
	becomes(t, ctx, f, classWarlock)
	if p := f.bot.Status().Position; !within(p, orderField, 500) {
		t.Fatalf("%s at %v after its class change, want within 500 of %v", f.name, p, orderField)
	}
	gmOn(t, ctx, gm, f,
		"set level "+fmt.Sprint(summonerLevel),
		fmt.Sprintf("skill set %d %d", skillSummonKat, summonKatLevel),
		fmt.Sprintf("skill set %d 1", skillWindStrike),
		fmt.Sprintf("skill set %d 1", skillServitorHeal),
		fmt.Sprintf("skill set %d %d", skillTransferPain, transferPainLevel),
		fmt.Sprintf("give %d 20", crystalD),
		"heal",
	)

	o := &orderRun{self: f.id, dead: map[int32]bool{}, orderAt: -1}
	t.Cleanup(func() {
		if t.Failed() {
			logServitorRun(t, f, o.servitor)
		}
	})
	waitForBy(t, ctx, f.name+" summoning Kat the Cat", time.Now().Add(2*time.Minute), func() bool {
		o.scan(t, f.watch)
		return o.servitor != 0
	})
	t.Logf("%s summoned servitor %d (HP %d/%d)", f.name, o.servitor, o.hp, o.maxHP)

	o.sentFrom = len(f.watch.Sent())
	var guardAt time.Time
	for pack := 1; pack <= healPacks && !o.healed; pack++ {
		healOwner(t, ctx, gm, f)
		for range healPack {
			mob, err := gm.Spawn(ctx, goraWerewolf)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { gmBackFor(t, gm, f, mob) })
			o.mobs = append(o.mobs, mob)
		}
		waitForBy(t, ctx, fmt.Sprintf("werewolf pack %d killed", pack), time.Now().Add(orderFight), func() bool {
			o.scan(t, f.watch)
			// One guard heal per healGuardGap: the bot's HP shows the last
			// one only once its StatusUpdate is read.
			if s := f.bot.Status(); hpUnder(s.HP, s.MaxHP, healGuardHP) && time.Since(guardAt) >= healGuardGap {
				healOwner(t, ctx, gm, f)
				guardAt = time.Now()
				t.Logf("%s at HP %d/%d: healed by the GM", f.name, s.HP, s.MaxHP)
			}
			return o.allDead()
		})
		t.Logf("pack %d killed: %d Transfer Pain casts sent, servitor HP down to %d/%d, now %d",
			pack, o.pains, o.lowest, o.maxHP, o.hp)
		pollFor(ctx, healWait, func() bool {
			o.scan(t, f.watch)
			return o.healed
		})
	}
	if !o.healed {
		t.Fatalf("%s cast no Servitor Heal on servitor %d through %d packs: %d Transfer Pain casts sent, servitor HP down to %d/%d, now %d",
			f.name, o.servitor, healPacks, o.pains, o.lowest, o.maxHP, o.hp)
	}
	t.Logf("%s healed servitor %d (HP down to %d/%d)", f.name, o.servitor, o.lowest, o.maxHP)
}

// healOwner has the GM restore the summoner f's HP and MP, its servitor's
// left as they are (network/admin_manage.go acts on the named creature
// alone).
func healOwner(t *testing.T, ctx context.Context, gm *GMClient, f *farmer) {
	t.Helper()
	if err := gm.Command(ctx, "heal "+f.name); err != nil {
		t.Fatal(err)
	}
}

// hpUnder reports whether cur is under pct percent of maxV; never for an
// unknown maximum.
func hpUnder(cur, maxV int32, pct int64) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*pct
}

// pollFor polls cond every half second until it holds, d passes or ctx
// ends; unlike waitForBy it never fails the test.
func pollFor(ctx context.Context, d time.Duration, cond func() bool) {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	due := time.After(d)
	for !cond() {
		select {
		case <-ctx.Done():
			return
		case <-due:
			return
		case <-tick.C:
		}
	}
}
