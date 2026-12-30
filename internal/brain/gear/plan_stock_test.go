package gear

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The weapons of the shot stock between two trip targets (#1682): grade D swords no
// shot source charges, the stronger candidate of more shots a swing than the weaker
// one, so its target is the higher.
const (
	planWeakD   = int32(92283) // SWORD grade D, one shot a swing
	planStrongD = int32(92284) // SWORD grade D, P. Atk 80, three shots a swing
	planWornD   = int32(92285) // SWORD grade D, P. Atk 70, one shot a swing
)

// TestPlanStockBetweenTargets has a fighter carry as many grade D soulshots as back the
// weaker of two grade D swords alone: the plan names the stronger one first. With no
// weapon or one of another grade wielded (plainSwordB, P. Atk 55) neither candidate
// counts the stock: the model sees the shot in its scores, without it the shot factor
// would have the weaker one, P. Atk 50, beat the wielded sword. With a grade D sword
// wielded both count it, as it does, so the stronger one still beats it.
func TestPlanStockBetweenTargets(t *testing.T) {
	sword := func(id int32, hits int, pAtk float64) datapack.Item {
		it := itemOf(id, "Weapon", "rhand", "SWORD", 1, 30000, datapack.Stats{PAtk: pAtk})
		it.Soulshots, it.Spiritshots = hits, hits
		return it
	}
	for _, tc := range []struct {
		name  string
		worn  int32
		model bool
		weak  float64 // the weaker candidate's P. Atk
		only  bool    // the weaker one is not worth buying
	}{
		{name: "nothing wielded", model: true, weak: 60},
		{name: "another grade wielded", worn: plainSwordB, model: true, weak: 60},
		{name: "another grade wielded, no model", worn: plainSwordB, weak: 50, only: true},
		{name: "the same shots wielded", worn: planWornD, weak: 50, only: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dp := datapackOf()
			dp.Items[planWeakD], dp.Items[planStrongD] = sword(planWeakD, 1, tc.weak), sword(planStrongD, 3, 80)
			dp.Items[planWornD] = sword(planWornD, 1, 70)
			dp.BuyLists[0].Products = append(dp.BuyLists[0].Products,
				datapack.Product{ItemID: planWeakD, Price: 20000}, datapack.Product{ItemID: planStrongD, Price: 30000})
			if !tc.model {
				dp.Classes = nil
			}
			items := []botclient.Item{adena(100000)}
			r := newRigDP(t, dp, fighter, fighterClass, items...)
			if tc.worn != 0 {
				// Every one-handed weapon takes the right hand, as swordA does.
				items = append(items, botclient.Item{ObjectID: 301, TemplateID: tc.worn, Count: 1, BodySlot: part(swordA), Equipped: true})
			}
			r.know(botclient.ExpertiseSkill, 1)
			r.p.Gear.ShotFactor = 2
			r.shots = shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Meter: usemeter.New(usemeter.Deps{World: r.w, Persona: r.p, Travel: r.cfg.Travel})})
			r.rebuild()
			weak, strong := r.shots.Target(r.shots.WeaponOf(planWeakD)), r.shots.Target(r.shots.WeaponOf(planStrongD))
			if weak <= 0 || strong <= weak {
				t.Fatalf("shot targets %d and %d: want the stronger sword's the higher", weak, strong)
			}
			r.bag(append(items, stack(900, soulshotD, weak))...)

			plan, _ := r.g.Plan()
			swords := slices.DeleteFunc(slices.Clone(plan), func(id int32) bool { return id != planWeakD && id != planStrongD })
			if len(swords) == 0 || swords[0] != planStrongD || tc.only && len(swords) > 1 {
				t.Errorf("plan %v names swords %v, want the stronger one first (alone: %v)", plan, swords, tc.only)
			}
		})
	}
}

// TestPlanStockShadowRental has a shadow weapon to rent count the carried shots of
// other shots than the wielded weapon's: it is wielded once rented.
func TestPlanStockShadowRental(t *testing.T) {
	r := stockRig(t, false, carry(302, plainSwordB), stack(900, soulshotD, 100000))
	w := r.g.Worn()
	gi, ok := r.cfg.Travel.ShadowWeapons()[shadowSwordD]
	if !ok {
		t.Fatal("no shadow weapon")
	}
	if !r.g.BeatsAs(botclient.Item{TemplateID: shadowSwordD, Count: 1}, gi, &w, true) {
		t.Error("the grade D shadow sword to rent does not beat the kept sword, want it charged")
	}
}
