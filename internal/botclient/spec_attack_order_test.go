package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func init() {
	registerSpecs(TestSpecCombatAttackOrder)
}

// The Rogue's bow skills and bow.
const (
	stunningShot int32 = 101
	powerShot    int32 = 56
	rogueBow     int32 = 279
)

// attackOrderConfig is the hunter's configuration over a travel map whose
// wolves have max HP maxHP, P.Def 119: at the specs' Rogue's 200 P.Atk a
// Stunning Shot deals 194 and a Power Shot 388.
func attackOrderConfig(t *testing.T, maxHP float64) botclient.BrainConfig {
	t.Helper()
	travel := func(hp float64) *botclient.TravelMap {
		shot := func(id int32, power float64) datapack.Skill {
			return datapack.Skill{ID: id, Type: "PDAM", Power: power, HitTime: time.Second, ReuseDelay: 13 * time.Second, MPConsume: 10, CastRange: 600}
		}
		return botclient.NewTravelMap(&datapack.Datapack{
			Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
			NPCs:  map[int32]datapack.NPC{wolfNPC: {Type: "Monster", Level: 30, Combat: datapack.Combat{HP: hp, PDef: 100}}},
			Items: map[int32]datapack.Item{rogueBow: {ID: rogueBow, Type: "Weapon", Kind: "BOW", BodyPart: "lrhand", Price: 1, Reuse: 1500 * time.Millisecond}},
			Skills: map[datapack.SkillRef]datapack.Skill{
				{ID: stunningShot, Level: 1}: shot(stunningShot, 100),
				{ID: powerShot, Level: 1}:    shot(powerShot, 400),
			},
		}, botclient.SupplyConfig{})
	}
	// The template's stats scale its base HP.
	mob, _ := travel(1000).MonsterOf(wolfNPC)
	cfg := hunterConfig(t)
	cfg.Travel = travel(maxHP * 1000 / mob.MaxHP)
	return cfg
}

// Features: combat.
//
// A level 38 Rogue with a bow fights a wolf that hits it. With the attack
// order on, the new brain shoots Power Shot first at a wolf one Power Shot
// kills, where the row shoots Stunning Shot first and needs both; a wolf that
// takes both either way, and a bot with the switch off, get the row's order.
// The present brain does not read the switch.
func TestSpecCombatAttackOrder(t *testing.T) {
	led := stunningShot
	if onNewBrain(t) {
		led = powerShot
	}
	for _, tt := range []struct {
		name  string
		maxHP float64
		on    bool
		want  int32
	}{
		{"off", 300, false, stunningShot},
		{"on, one Power Shot kills", 300, true, led},
		{"on, both are needed", 500, true, stunningShot},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := attackOrderConfig(t, tt.maxHP)
			cfg.Persona.AttackOrder = tt.on
			s := newSpec(t, cfg)
			ui := me(7, 38, 0)
			ui.PAtk, ui.PAtkSpd, ui.Accuracy = 200, 333, 40
			ui.Pos = botclient.Point{X: 3000}
			bow := botclient.Item{ObjectID: 201, TemplateID: rogueBow, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot}
			s.enter(ui, botclient.ItemList{Items: []botclient.Item{bow}}, knows(stunningShot, powerShot), wolf(wolfID, 3030))
			s.feed(hitsFrom(wolfID, 3030, 5, 90)...)
			s.want(5*time.Second, "attacked", botwire.ClientAction{ObjectID: wolfID, Origin: ui.Pos})
			s.feed(botclient.MyTargetSelected{ObjectID: wolfID})
			s.want(5*time.Second, "attacked", castOf(tt.want))
		})
	}
}
