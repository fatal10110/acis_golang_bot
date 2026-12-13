package e2e

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The servitor order scenario's seed (aCis_datapack/data/xml):
//   - skillWindStrike is Wind Strike (skills/1100-1199.xml 1177): the
//     summoner's only nuke, cast from where it stands.
//   - goraWerewolf is a level 16 monster (npcs/20000-20999.xml 20012) of
//     the server's WarriorAggressive AI (script/ai/warrior/aggressive.go):
//     it attacks the players and summons it sees.
const (
	skillWindStrike = 1177
	goraWerewolf    = 20012
)

// orderField is the Elven Forest's teleport point (teleports.xml): open
// ground out of any peace zone, far from the village starts and the
// Talking Island spots the other scenarios play, where the summoner stands
// from before its summon to the end.
var orderField = botclient.Point{X: 21362, Y: 51122, Z: -3688}

// orderPack is how many werewolves the GM spawns on the summoner, and
// orderFight the bound on their fight. A level 40 summoner outlives a pack
// of two at full HP; it died to a fourth pack of three, the werewolves on it
// all along.
const (
	orderPack  = 2
	orderFight = 2 * time.Minute
)

// TestLiveServitorOrder runs a brain-run summoner through a fight with
// its servitor (#768): a Human Mystic recalled to orderField, then set to
// level 40 by the GM and given Summon Kat the Cat level 5, Wind Strike and
// Crystal D, with Kat the Cat as its summon and Wind Strike as its
// rotation. It never walks, which keeps the scenario's spot fixed. Once its servitor is out the GM
// spawns aggressive werewolves on it. Checked live: the brain's attack
// order (RequestActionUse 22) onto a werewolf, from its guard or its fight
// step, then the servitor's swing at a werewolf, with no refusal
// (SystemMessage 1864), and the pack killed with the summoner and its
// servitor alive. The werewolves never hit the servitor (2673 of 2673 HP
// through three packs): Servitor Heal on a hurt servitor is
// TestLiveServitorHeal's, whose Warlock's Transfer Pain moves the owner's
// damage onto it.
func TestLiveServitorOrder(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &servitorField)
	ctx := scenarioCtx(t, 10*time.Minute)
	travel := travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	account, _ := tg.Account("sh", 1)
	f := runWatched(t, ctx, tg, account, botSetup{
		class: &botclient.HumanMystic,
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.IdleChance = 0
			p.Summons = []int32{skillSummonKat}
			p.ServitorBuffs = []int32{}
			p.AttackSkills = []int32{skillWindStrike}
			// Nothing walks it off orderField: the spot stays fixed.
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
	t.Cleanup(func() { backToLevel1(t, gm, f) })
	t.Cleanup(func() { forgetKilled(gm, f) })

	// The summoner stands on orderField before it gets its summon, so the
	// summon and the fight happen where it stands.
	gmTeleport(t, ctx, gm, orderField)
	if err := gm.Command(ctx, "recall "+f.name); err != nil {
		t.Fatal(err)
	}
	waitForBy(t, ctx, f.name+" recalled to the field", time.Now().Add(time.Minute), func() bool {
		return within(f.bot.Status().Position, orderField, 500)
	})
	gmOn(t, ctx, gm, f,
		"set level "+fmt.Sprint(summonerLevel),
		fmt.Sprintf("skill set %d %d", skillSummonKat, summonKatLevel),
		fmt.Sprintf("skill set %d 1", skillWindStrike),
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
	for range orderPack {
		mob, err := gm.Spawn(ctx, goraWerewolf)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { gmBackFor(t, gm, f, mob) })
		o.mobs = append(o.mobs, mob)
	}
	waitForBy(t, ctx, "the servitor ordered onto the werewolves and swinging, the pack killed", time.Now().Add(orderFight), func() bool {
		o.scan(t, f.watch)
		return o.struck && o.allDead()
	})
	t.Logf("%s sent %d orders 22, the servitor swung at a werewolf after one; servitor HP down to %d/%d",
		f.name, o.orders, o.lowest, o.maxHP)
}

// orderRun is what TestLiveServitorOrder read of its summoner self, scan
// after scan.
type orderRun struct {
	self, servitor    int32
	hp, maxHP, lowest int32
	from              int
	// mobs are the spawned werewolves and dead the creatures seen dying;
	// sentFrom is the index of the first packet sent since they spawned.
	mobs     []int32
	dead     map[int32]bool
	sentFrom int
	sentSeen int
	// orders counts the 22s sent since the spawn, orderAt the index of the
	// first (-1 before it); struck tells a servitor swing at a werewolf
	// seen after it.
	orders, orderAt int
	struck          bool
	// pains counts the Transfer Pain casts sent since the spawn; healed
	// tells the summoner's Servitor Heal seen on its servitor.
	pains  int
	healed bool
}

func (o *orderRun) allDead() bool {
	for _, m := range o.mobs {
		if !o.dead[m] {
			return false
		}
	}
	return len(o.mobs) > 0
}

// scan reads what the summoner sent and saw since the last scan.
func (o *orderRun) scan(t *testing.T, w *Watch) {
	t.Helper()
	sent := w.Sent()
	for i := max(o.sentSeen, o.sentFrom); i < len(sent); i++ {
		if p := sent[i]; len(o.mobs) > 0 && p.Op == opcode.GameClientRequestActionUse && p.Target == botwire.ActionServitorAttack {
			o.orders++
			if o.orderAt < 0 {
				o.orderAt = i
			}
		}
		if p := sent[i]; p.Op == botclient.OpRequestMagicSkillUse && p.Target == skillTransferPain {
			o.pains++
		}
	}
	o.sentSeen = max(o.sentSeen, len(sent))
	seen := w.Seen(o.from)
	o.from += len(seen)
	for _, s := range seen {
		switch e := s.Event.(type) {
		case botclient.PetInfo:
			if e.SummonType == botclient.SummonServitor && o.servitor == 0 {
				o.servitor, o.hp, o.maxHP, o.lowest = e.ObjectID, e.CurHP, e.MaxHP, e.CurHP
				if e.TemplateID != summonKatNPC {
					t.Errorf("summoned npc %d, want Kat the Cat %d", e.TemplateID, summonKatNPC)
				}
			}
		case botclient.PetStatusUpdate:
			if o.servitor != 0 && e.ObjectID == o.servitor {
				o.hp, o.maxHP, o.lowest = e.CurHP, e.MaxHP, min(o.lowest, e.CurHP)
			}
		case botclient.Attack:
			if o.servitor != 0 && e.AttackerID == o.servitor && len(e.Hits) > 0 && slices.Contains(o.mobs, e.Hits[0].TargetID) &&
				o.orderAt >= 0 && s.SentBefore > o.orderAt {
				o.struck = true
			}
		case botclient.MagicSkillLaunched:
			if o.servitor != 0 && e.CasterID == o.self && e.SkillID == skillServitorHeal && slices.Contains(e.Targets, o.servitor) {
				o.healed = true
			}
		case botclient.SystemMessage:
			if e.ID == msgPetRefusingOrder && len(o.mobs) > 0 {
				t.Fatalf("the server refused a servitor order: SystemMessage %d", e.ID)
			}
		case botclient.Die:
			switch {
			case e.ObjectID == o.self:
				t.Fatalf("the summoner %d died", o.self)
			case o.servitor != 0 && e.ObjectID == o.servitor:
				t.Fatalf("servitor %d died", o.servitor)
			default:
				o.dead[e.ObjectID] = true
			}
		}
	}
}
