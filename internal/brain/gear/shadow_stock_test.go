package gear

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The weapons of the shot stock under a shadow weapon (#1677): two grade D swords no shot
// source charges, the better one of more shots a swing, so its trip target is the higher,
// and a grade D shadow sword weaker than the no-grade plainSwordB but for its shot.
const (
	strongSwordD = int32(92281) // SWORD grade D, P. Atk 80, three shots a swing
	shadowSwordD = int32(92282) // SWORD grade D shadow weapon, P. Atk 40
)

// stockRig is a level 20 fighter wearing a shadow weapon and carrying items, its shots and
// their trip targets real. It carries as many D soulshots as back shotSwordD alone, and
// so not strongSwordD; with stock false it carries none.
func stockRig(t *testing.T, stock bool, items ...botclient.Item) *rig {
	t.Helper()
	dp := datapackOf()
	sword := func(id int32, shots int, pAtk float64) datapack.Item {
		it := itemOf(id, "Weapon", "rhand", "SWORD", 1, 30000, datapack.Stats{PAtk: pAtk})
		it.Soulshots, it.Spiritshots = shots, shots
		return it
	}
	dp.Items[strongSwordD] = sword(strongSwordD, 3, 80)
	rented := sword(shadowSwordD, 1, 40)
	rented.Duration = 120
	dp.Items[shadowSwordD] = rented
	dp.BuyLists[0].Products = append(dp.BuyLists[0].Products,
		datapack.Product{ItemID: shotSwordD, Price: 20000}, datapack.Product{ItemID: strongSwordD, Price: 30000})
	r := newRigDP(t, dp, fighter, fighterClass, append(items, shadowWorn(301), adena(100000))...)
	r.know(botclient.ExpertiseSkill, 1)
	r.p.Gear.ShotFactor = 2
	r.shots = shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Meter: usemeter.New(usemeter.Deps{World: r.w, Persona: r.p, Travel: r.cfg.Travel})})
	r.rebuild()
	weak, strong := r.shots.Target(r.shots.WeaponOf(shotSwordD)), r.shots.Target(r.shots.WeaponOf(strongSwordD))
	if weak <= 0 || strong <= weak {
		t.Fatalf("shot targets %d and %d: want the better sword's the higher", weak, strong)
	}
	if stock {
		r.bag(append(items, shadowWorn(301), adena(100000), stack(900, soulshotD, weak))...)
		if !r.shots.Backed(r.shots.WeaponOf(shotSwordD), true) || r.shots.Backed(r.shots.WeaponOf(strongSwordD), true) {
			t.Fatal("the stock is not between the two targets")
		}
	}
	return r
}

// TestShadowStockPlan keeps the carried shots out of the permanent weapons under a worn
// shadow weapon (#1677): a stock between two weapons' targets would charge the weaker one
// alone, so the plan wanted it, over the better one it keeps too, and the errand would put
// neither on.
func TestShadowStockPlan(t *testing.T) {
	weak := carry(302, shotSwordD)
	strong := botclient.Item{ObjectID: 303, TemplateID: strongSwordD, Count: 1, BodySlot: part(swordA)}
	for _, tc := range []struct {
		name    string
		stock   bool
		carried []botclient.Item
		plan    []int32 // the two swords in the plan, the goal first
		kept    int32
	}{
		{name: "none carried, no shots", plan: []int32{strongSwordD, shotSwordD}},
		{name: "none carried, shots between the targets", stock: true, plan: []int32{strongSwordD, shotSwordD}},
		{name: "the better one carried", stock: true, carried: []botclient.Item{strong}, kept: strongSwordD},
		{name: "both carried", stock: true, carried: []botclient.Item{weak, strong}, kept: strongSwordD},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := stockRig(t, tc.stock, tc.carried...)
			w := r.g.Worn()
			plan, _ := r.g.Plan()
			swords := slices.DeleteFunc(slices.Clone(plan), func(id int32) bool { return id != shotSwordD && id != strongSwordD })
			if !slices.Equal(swords, tc.plan) {
				t.Errorf("plan %v holds swords %v, want %v", plan, swords, tc.plan)
			}
			if got := r.g.KeptWeapon(&w).TemplateID; got != tc.kept {
				t.Errorf("kept weapon %d, want %d", got, tc.kept)
			}
			if a, ok := r.g.Rule(t0); ok {
				t.Errorf("the errand wrote %v over the shadow weapon, want nothing", a.Kind())
			}
		})
	}
}

// TestShadowStockRental still counts the carried shots for a shadow weapon weighed against
// the permanent one it would replace: it is wielded once rented.
func TestShadowStockRental(t *testing.T) {
	for _, tc := range []struct {
		name  string
		shots int32
		want  bool
	}{{name: "no shots"}, {name: "shots carried", shots: 100000, want: true}} {
		t.Run(tc.name, func(t *testing.T) {
			items := []botclient.Item{carry(302, plainSwordB)}
			if tc.shots > 0 {
				items = append(items, stack(900, soulshotD, tc.shots))
			}
			r := stockRig(t, false, items...)
			w := r.g.Worn()
			gi, ok := r.cfg.Travel.ShadowWeapons()[shadowSwordD]
			if !ok {
				t.Fatal("no shadow weapon")
			}
			if got := r.g.BeatsAs(botclient.Item{ObjectID: 400, TemplateID: shadowSwordD, Count: 1}, gi, &w, true); got != tc.want {
				t.Errorf("the grade D shadow sword beats the kept sword: %v, want %v", got, tc.want)
			}
		})
	}
}
