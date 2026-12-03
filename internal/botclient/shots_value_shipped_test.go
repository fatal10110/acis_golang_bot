package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// Weapons of the shipped datapack the shot valuation rows compare
// (#1004): the no-grade weapon each class wore at a home run, and the
// D-grade one a merchant sells it.
const (
	shippedZweihander    int32 = 5284
	shippedTitanSword    int32 = 7881
	shippedSwordBreaker  int32 = 219
	shippedMaingauche    int32 = 224
	shippedVipersFang    int32 = 257
	shippedBichHwa       int32 = 261
	shippedIronHammer    int32 = 87
	shippedTarbar        int32 = 158
	shippedMageStaff     int32 = 177
	shippedGoatHeadStaff int32 = 90
	shippedPriestMace    int32 = 7890
	shippedSteelSword    int32 = 7880
	shippedSaber         int32 = 123
	dBlessedSpiritshot   int32 = 3948
)

// shotValueRow is a bot of class at level in role wearing weapon worn and
// carrying weapon cand, with stacks of shots carried.
type shotValueRow struct {
	name        string
	class       int32
	level       int32
	role        Role
	worn, cand  int32
	shots       []Item
	factor      float64
	wantBeats   bool
	wantWornSh  charmodel.Shot
	wantCandSh  charmodel.Shot
	candTwoHand bool
}

// noGradeShots are 4000 of each no-grade shot, the home run's stock.
func noGradeShots() []Item {
	return []Item{shotStack(30, soulshotNoGrade, 4000), shotStack(31, spiritshotNoGrade, 4000), shotStack(32, blessedNoGrade, 4000)}
}

// TestShotValueShipped checks the gear model's shot (#1004) against the
// shipped datapack, a bot carrying 4000 of each no-grade shot (merchants
// sell them; no spawned one sells D-grade shots): each weapon is valued
// charged with the shot the bot can keep it charged with (shotIn), in the
// model's kills a minute, so an uncharged D-grade weapon beats a charged
// no-grade one exactly where the model's damage says it does. It skips
// without BOT_DATAPACK_XML.
//
// The home run's rows (#1004) that the server's formulas reverse stay with
// the charged weapon: the Destroyer's big sword mastery adds a flat P. Atk
// a soulshot doubles too, and its 546-power skill takes the soulshot's
// 2.04 on P. Atk (formulas/damage.go PhysicalSkillDamage), so a charged
// Zweihander out-damages an uncharged Titan Sword at 44; a blessed
// spiritshot quadruples M. Atk under MagicDamage's square root and cuts the
// cast to 70 %, so a Dark Wizard's charged Mage Staff out-damages an
// uncharged Goat Head Staff. With the D shots backed both switch.
func TestShotValueShipped(t *testing.T) {
	ng := noGradeShots()
	withD := append(noGradeShots(), shotStack(33, dSoulshot, 4000), shotStack(34, dBlessedSpiritshot, 4000))
	rows := []shotValueRow{
		{name: "Destroyer 44 keeps a charged Zweihander over an uncharged Titan Sword", class: classDestroyer, level: 44, role: RoleDamage, worn: shippedZweihander, cand: shippedTitanSword, shots: ng, wantWornSh: charmodel.Soulshot, candTwoHand: true},
		{name: "Destroyer 44 Titan Sword with D shots", class: classDestroyer, level: 44, role: RoleDamage, worn: shippedZweihander, cand: shippedTitanSword, shots: withD, wantBeats: true, wantWornSh: charmodel.Soulshot, wantCandSh: charmodel.Soulshot, candTwoHand: true},
		// The Assassin's model attack is a magic skill, which soulshots do
		// not charge.
		{name: "Assassin 36 Sword Breaker to Maingauche", class: classAssassin, level: 36, role: RoleDamage, worn: shippedSwordBreaker, cand: shippedMaingauche, shots: ng, wantBeats: true},
		{name: "Tyrant 40 Viper's Fang to Bich'Hwa", class: classTyrant, level: 40, role: RoleDamage, worn: shippedVipersFang, cand: shippedBichHwa, shots: ng, wantBeats: true, wantWornSh: charmodel.Soulshot},
		{name: "Scavenger 38 Iron Hammer to Tarbar", class: classScavenger, level: 38, role: RoleDamage, worn: shippedIronHammer, cand: shippedTarbar, shots: ng, wantBeats: true, wantWornSh: charmodel.Soulshot},
		{name: "Dark Wizard 36 keeps a blessed Mage Staff over an uncharged Goat Head Staff", class: classDarkWizard, level: 36, role: RoleDamage, worn: shippedMageStaff, cand: shippedGoatHeadStaff, shots: ng, wantWornSh: charmodel.BlessedSpiritshot, candTwoHand: true},
		{name: "Dark Wizard 36 Goat Head Staff with D blessed spiritshots", class: classDarkWizard, level: 36, role: RoleDamage, worn: shippedMageStaff, cand: shippedGoatHeadStaff, shots: withD, wantBeats: true, wantWornSh: charmodel.BlessedSpiritshot, wantCandSh: charmodel.BlessedSpiritshot, candTwoHand: true},
		// A Support build knowing no heal is a tank (gearRole): its model
		// charges nothing, the shot factor weighs its weapons.
		{name: "Shaman 36 support Mage Staff to Priest Mace", class: classOrcShaman, level: 36, role: RoleSupport, worn: shippedMageStaff, cand: shippedPriestMace, shots: ng, wantBeats: true},
		// TestLiveShotsByGrade's weapons at level 20.
		{name: "Orc Raider 20 keeps a charged Falchion over an uncharged Saber", class: classOrcRaider, level: 20, role: RoleDamage, worn: falchion, cand: shippedSaber, shots: ng, wantWornSh: charmodel.Soulshot},
		{name: "Orc Raider 20 Saber with D shots", class: classOrcRaider, level: 20, role: RoleDamage, worn: falchion, cand: shippedSaber, shots: withD, wantBeats: true, wantWornSh: charmodel.Soulshot, wantCandSh: charmodel.Soulshot},
		// A fighter in the Support role with no heal is a tank: its model
		// values how long it lasts, blind to damage, so its model charges
		// nothing (shotIn) and the shot factor weighs its weapons
		// (shotValues).
		{name: "tank Orc Raider 20 keeps a charged Falchion over an uncharged Saber", class: classOrcRaider, level: 20, role: RoleSupport, worn: falchion, cand: shippedSaber, shots: ng},
		{name: "tank Orc Raider 20 Saber with D shots", class: classOrcRaider, level: 20, role: RoleSupport, worn: falchion, cand: shippedSaber, shots: withD, wantBeats: true},
		{name: "charged Falchion over uncharged Steel Sword", class: classOrcRaider, level: 30, role: RoleDamage, worn: falchion, cand: shippedSteelSword, shots: ng, wantWornSh: charmodel.Soulshot, candTwoHand: true},
		{name: "Steel Sword with D shots over Falchion", class: classOrcRaider, level: 30, role: RoleDamage, worn: falchion, cand: shippedSteelSword, shots: withD, wantBeats: true, wantWornSh: charmodel.Soulshot, wantCandSh: charmodel.Soulshot, candTwoHand: true},
		{name: "factor 1 leaves shots out", class: classOrcRaider, level: 30, role: RoleDamage, worn: falchion, cand: shippedSteelSword, shots: ng, factor: 1, wantBeats: true, candTwoHand: true},
		{name: "factor 0 leaves shots out", class: classOrcRaider, level: 30, role: RoleDamage, worn: falchion, cand: shippedSteelSword, shots: ng, factor: -1, wantBeats: true, candTwoHand: true},
	}
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			part := partRHand
			if tt.worn == shippedZweihander || tt.worn == shippedMageStaff || tt.worn == shippedVipersFang {
				part = partLRHand
			}
			candPart := partRHand
			if tt.candTwoHand {
				candPart = partLRHand
			}
			items := append([]Item{wornAt(1, tt.worn, part), carried(2, tt.cand, candPart)}, tt.shots...)
			b := shippedBrain(t, tt.class, tt.level, tt.role, false, 0, items...)
			switch {
			case tt.factor < 0:
				b.persona.Gear.ShotFactor = 0
			case tt.factor > 0:
				b.persona.Gear.ShotFactor = tt.factor
			}
			v := b.valuer()
			if v == nil {
				t.Fatal("no gear model")
			}
			w := b.worn()
			cw := w
			cw[slotWeapon] = Item{ObjectID: 2, TemplateID: tt.cand, Count: 1, BodySlot: candPart}
			if got := b.shotIn(v, &w, true); got != tt.wantWornSh {
				t.Errorf("worn weapon's shot %v, want %v", got, tt.wantWornSh)
			}
			if got := b.shotIn(v, &cw, true); got != tt.wantCandSh {
				t.Errorf("candidate's shot %v, want %v", got, tt.wantCandSh)
			}
			wg, _ := b.gearItem(tt.worn)
			cg, _ := b.gearItem(tt.cand)
			ws, cs := b.pieceScore(&w, &wg, w[slotWeapon]), b.pieceScore(&w, &cg, Item{ObjectID: 2})
			t.Logf("scores: worn %.4f, candidate %.4f, ratio %.2f", ws, cs, cs/ws)
			if got := b.beats(tt.cand, &w); got != tt.wantBeats {
				t.Errorf("beats(%d) = %v, want %v", tt.cand, got, tt.wantBeats)
			}
		})
	}
}

// TestShotValueOneFunction checks that the score every weapon comparison
// reads (pieceScore: beats, the gear plan and goal, worthBefore and the
// shadow rental) values a weapon the bot can keep charged with its shot:
// above its uncharged score, and the same uncharged with the factor at 1.
// It skips without BOT_DATAPACK_XML.
func TestShotValueOneFunction(t *testing.T) {
	b := shippedBrain(t, classDestroyer, 44, RoleDamage, false, 0, append([]Item{wornAt(1, shippedZweihander, partLRHand)}, noGradeShots()...)...)
	w := b.worn()
	g, _ := b.gearItem(shippedZweihander)
	charged := b.pieceScore(&w, &g, w[slotWeapon])
	b.persona.Gear.ShotFactor = 1
	plain := b.pieceScore(&w, &g, w[slotWeapon])
	if charged <= plain {
		t.Errorf("charged Zweihander scores %v, uncharged %v: want the shot to count", charged, plain)
	}
	b.persona.Gear.ShotFactor = 2
	if got := b.pieceScore(&w, &g, w[slotWeapon]); got != charged {
		t.Errorf("score back at factor 2 = %v, want %v (the cache keyed by the shot)", got, charged)
	}
}
