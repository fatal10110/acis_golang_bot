package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The servitor heal scenario's seed (aCis_datapack/data/xml):
//   - classWarlockID is the Warlock (classes), the summoner row (WK) whose
//     kit switches Transfer Pain on in a fight while its servitor is out;
//     classHumanMysticID the class the run character is set back to.
//   - skillTransferPain is Transfer Pain (skills/1200-1299.xml 1262), a
//     toggle: level 5 moves 50 % of every hit another creature lands on the
//     owner onto its servitor within reach, never taking the servitor
//     under 1 HP (model/actor/player/character_stats.go
//     shareDamageWithServitor).
//   - skillWindStrike is Wind Strike (skills/1100-1199.xml 1177): the
//     owner's only nuke, cast from where it stands.
//   - goraWerewolf is a level 16 monster (npcs/20000-20999.xml 20012) of
//     the server's WarriorAggressive AI (script/ai/warrior/aggressive.go):
//     it attacks the players and summons it sees.
const (
	classWarlockID     = 14
	classHumanMysticID = 10
	skillTransferPain  = 1262
	transferPainLevel  = 5
	skillWindStrike    = 1177
	goraWerewolf       = 20012
)

// healField is the Elven Forest's teleport point (teleports.xml): open
// ground out of any peace zone, far from the village starts and the
// Talking Island spots the other scenarios play, where the summoner stands
// from before its summon to the end.
var healField = botclient.Point{X: 21362, Y: 51122, Z: -3688}

// The servitor heal scenario's bounds: healWaves waves of healPack
// werewolves at most, each fought within healFight, and the heal awaited
// healWait after a wave: the owner's combat stance ends 15 s after its
// last hit, and the heal waits for it.
const (
	healWaves = 4
	healPack  = 3
	healFight = 2 * time.Minute
	healWait  = 45 * time.Second
)

// TestLiveServitorHeal runs a brain-run summoner through a fight to its
// servitor's heal (#768): a Human Mystic recalled to healField, then set
// to level 40 and Warlock by the GM and given Summon Kat the Cat level 5,
// Servitor Heal, Transfer Pain, Wind Strike and Crystal D, with Kat the Cat
// as its summon, Servitor Heal as its servitor heal, Wind Strike as its
// rotation and ServitorHealHP 100. It never walks: an owner that walks
// loses sight of its servitor (fatal10110/acis_golang#5589). Once its
// servitor is out the GM spawns aggressive werewolves on it, a wave at a
// time. Checked live:
//   - the brain's attack order (RequestActionUse 22) onto a werewolf it
//     fights, from its guard or its fight step, followed by the
//     servitor's swing at a werewolf, with no refusal (SystemMessage 1864);
//   - Servitor Heal landing on the servitor (MagicSkillLaunched on it)
//     after the servitor lost HP.
//
// No GM command hurts a servitor (network/admin_*.go), and a monster that
// takes Kat the Cat's 2673 HP under the default 50 % kills a level 40
// summoner first, so the seed is the persona's threshold: at 100 any HP
// the servitor misses is a heal once the fight is over (in combat the
// rule waits for half of it, botclient TestServitorHeal), and Transfer
// Pain moves half of what the werewolves land on the owner onto the
// servitor whichever of the two they go for.
func TestLiveServitorHeal(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 15*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	account, _ := tg.Account("sh", 1)
	f := runWatched(t, ctx, tg, account, botSetup{
		class: &botclient.HumanMystic,
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.IdleChance = 0
			p.Summons = []int32{skillSummonKat}
			p.ServitorHeal = skillServitorHeal
			p.ServitorHealHP = 100
			p.ServitorBuffs = []int32{}
			p.AttackSkills = []int32{skillWindStrike}
			// Nothing walks it off healField (fatal10110/acis_golang#5589).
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
	// Cleanups run last first: the level goes back to 1 next to the
	// character, then its class to the Human Mystic it was made as.
	t.Cleanup(func() { backToMystic(t, gm, f) })
	t.Cleanup(func() { backToLevel1(t, gm, f) })
	t.Cleanup(func() { forgetKilled(gm, f) })

	// The summoner stands on healField before it gets its summon, so the
	// summon and every fight happen where it stands.
	gmTeleport(t, ctx, gm, healField)
	if err := gm.Command(ctx, "recall "+f.name); err != nil {
		t.Fatal(err)
	}
	waitForBy(t, ctx, f.name+" recalled to the field", time.Now().Add(time.Minute), func() bool {
		return near(f.bot.Status().Position, healField, 500)
	})
	gmOn(t, ctx, gm, f,
		"set level "+fmt.Sprint(summonerLevel),
		fmt.Sprintf("set class %d", classWarlockID),
		fmt.Sprintf("skill set %d %d", skillSummonKat, summonKatLevel),
		fmt.Sprintf("skill set %d 1", skillServitorHeal),
		fmt.Sprintf("skill set %d %d", skillTransferPain, transferPainLevel),
		fmt.Sprintf("skill set %d 1", skillWindStrike),
		fmt.Sprintf("give %d 20", crystalD),
		"heal",
	)

	h := &healRun{self: f.id}
	t.Cleanup(func() {
		if t.Failed() {
			logServitorRun(t, f, h.servitor)
		}
	})
	scan := func() {
		h.scan(t, f.watch)
	}
	waitForBy(t, ctx, f.name+" summoning Kat the Cat", time.Now().Add(2*time.Minute), func() bool {
		scan()
		return h.servitor != 0
	})
	t.Logf("%s summoned servitor %d (HP %d/%d)", f.name, h.servitor, h.hp, h.maxHP)

	for wave := 1; wave <= healWaves && !h.healed(); wave++ {
		h.ordersFrom = len(f.watch.Sent())
		pack := make([]int32, 0, healPack)
		for range healPack {
			mob, err := gm.Spawn(ctx, goraWerewolf)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { gmBackFor(t, gm, f, mob) })
			pack = append(pack, mob)
		}
		h.mobs = append(h.mobs, pack...)
		waitForBy(t, ctx, fmt.Sprintf("wave %d of werewolves killed", wave), time.Now().Add(healFight), func() bool {
			scan()
			return h.allDead(pack)
		})
		forgetKilled(gm, f)
		t.Logf("wave %d killed: %d orders 22, servitor swung after one %v, servitor HP down to %d/%d, %d Transfer Pain casts",
			wave, h.orders, h.struck, h.lowest, h.maxHP, h.transferPain)
		h.await(ctx, t, f.watch, time.Now().Add(healWait))
	}
	if h.orders == 0 {
		t.Errorf("%s never sent RequestActionUse %d while a wave was out", f.name, botwire.ActionServitorAttack)
	}
	if !h.struck {
		t.Errorf("the servitor never swung at a werewolf after an order 22")
	}
	if !h.healed() {
		t.Fatalf("%s never landed Servitor Heal on its servitor after it lost HP (lowest %d/%d, %d heal casts on it)",
			f.name, h.lowest, h.maxHP, h.heals)
	}
	t.Logf("%s healed its servitor from %d/%d (lowest %d), HP after %d", f.name, h.hurtAt, h.maxHP, h.lowest, h.hp)
}

// healRun is what TestLiveServitorHeal read of its summoner self, scan
// after scan.
type healRun struct {
	self, servitor int32
	from           int
	hp, maxHP      int32
	lowest         int32
	// mobs are the werewolves spawned so far; ordersFrom the index of the
	// first packet sent since the current wave spawned.
	mobs       []int32
	ordersFrom int
	sentSeen   int
	// orders counts the 22s sent while a wave was out; struck tells a
	// servitor swing at a werewolf seen after one.
	orders, orderAt int
	struck          bool
	dead            map[int32]bool
	transferPain    int
	// hurtAt is the servitor's HP when a heal went out on it hurt; heals
	// counts the Servitor Heal casts on it; landed tells one landed on it
	// hurt.
	hurtAt int32
	heals  int
	landed bool
}

func (h *healRun) healed() bool { return h.landed }

func (h *healRun) allDead(mobs []int32) bool {
	for _, m := range mobs {
		if !h.dead[m] {
			return false
		}
	}
	return true
}

// scan reads what the summoner saw and sent since the last scan.
func (h *healRun) scan(t *testing.T, w *Watch) {
	t.Helper()
	if h.dead == nil {
		h.dead = map[int32]bool{}
		h.orderAt = -1
	}
	sent := w.Sent()
	for i := max(h.sentSeen, h.ordersFrom); i < len(sent); i++ {
		if p := sent[i]; len(h.mobs) > 0 && p.Op == botwire.OpGameRequestActionUse && p.Target == botwire.ActionServitorAttack {
			h.orders++
			if h.orderAt < 0 {
				h.orderAt = i
			}
		}
	}
	h.sentSeen = max(h.sentSeen, len(sent))
	seen := w.Seen(h.from)
	h.from += len(seen)
	for _, s := range seen {
		switch e := s.Event.(type) {
		case botclient.PetInfo:
			if e.SummonType == botclient.SummonServitor && h.servitor == 0 {
				h.servitor, h.hp, h.maxHP, h.lowest = e.ObjectID, e.CurHP, e.MaxHP, e.CurHP
				if e.TemplateID != summonKatNPC {
					t.Errorf("summoned npc %d, want Kat the Cat %d", e.TemplateID, summonKatNPC)
				}
			}
		case botclient.PetStatusUpdate:
			if h.servitor != 0 && e.ObjectID == h.servitor {
				h.hp, h.maxHP, h.lowest = e.CurHP, e.MaxHP, min(h.lowest, e.CurHP)
			}
		case botclient.Attack:
			if h.servitor != 0 && e.AttackerID == h.servitor && len(e.Hits) > 0 && slices.Contains(h.mobs, e.Hits[0].TargetID) &&
				h.orderAt >= 0 && s.SentBefore > h.orderAt {
				h.struck = true
			}
		case botclient.SystemMessage:
			if e.ID == msgPetRefusingOrder && len(h.mobs) > 0 {
				t.Fatalf("the server refused a servitor order: SystemMessage %d", e.ID)
			}
		case botclient.MagicSkillUse:
			if e.CasterID != h.self {
				break
			}
			switch {
			case e.SkillID == skillTransferPain:
				h.transferPain++
			case e.SkillID == skillServitorHeal && e.TargetID == h.servitor:
				h.heals++
				if h.hp < h.maxHP && h.hurtAt == 0 {
					h.hurtAt = h.hp
				}
			}
		case botclient.MagicSkillLaunched:
			if e.CasterID == h.self && e.SkillID == skillServitorHeal && h.hurtAt != 0 && slices.Contains(e.Targets, h.servitor) {
				h.landed = true
			}
		case botclient.Die:
			switch {
			case e.ObjectID == h.self:
				t.Fatalf("the summoner %d died", h.self)
			case h.servitor != 0 && e.ObjectID == h.servitor:
				t.Fatalf("servitor %d died", h.servitor)
			default:
				h.dead[e.ObjectID] = true
			}
		}
	}
}

// await scans w until the heal landed or due passes; it fails the test
// once ctx ends.
func (h *healRun) await(ctx context.Context, t *testing.T, w *Watch, due time.Time) {
	t.Helper()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for !h.healed() && time.Now().Before(due) {
		select {
		case <-ctx.Done():
			t.Fatalf("waiting for the servitor heal: %v", ctx.Err())
		case <-tick.C:
			h.scan(t, w)
		}
	}
}

// near reports whether p is within r of q on the ground plane.
func near(p, q botclient.Point, r int64) bool {
	dx, dy := int64(p.X-q.X), int64(p.Y-q.Y)
	return dx*dx+dy*dy <= r*r
}

// backToMystic sets f's class back to the Human Mystic its character was
// made as, the GM next to it (backToLevel1 brought it there).
func backToMystic(t *testing.T, gm *GMClient, f *farmer) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := gm.OnTarget(ctx, f.id, fmt.Sprintf("set class %d", classHumanMysticID)); err != nil {
		t.Logf("cleanup: class of %s: %v", f.name, err)
	}
}
