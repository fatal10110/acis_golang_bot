package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// unknown is a worn piece of a template the travel map does not know, in a ring slot.
func unknown(obj int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: 99999, Count: 1, BodySlot: part(ringLow), Equipped: true}
}

// TestWornPairs holds the piece of each worn pair Worn reports, the one a new piece
// replaces: the lower scoring, whichever object id it has; the lower object id between
// equal ones; of a known and an unknown piece the known one; no pair while a side is free.
func TestWornPairs(t *testing.T) {
	tests := []struct {
		name      string
		items     []botclient.Item
		ear, ring int32 // the object ids Worn reports
	}{
		{
			"the lower scoring piece with the higher object id",
			[]botclient.Item{wear(2, earHigh), wear(3, earLow), wear(4, ringHigh), wear(5, ringLow)},
			3, 5,
		},
		{
			"the lower scoring piece with the lower object id",
			[]botclient.Item{wear(3, earHigh), wear(2, earLow), wear(5, ringHigh), wear(4, ringLow)},
			2, 4,
		},
		{
			"equal pieces: the lower object id",
			[]botclient.Item{wear(3, earLow), wear(2, earLow), wear(5, ringLow), wear(4, ringLow)},
			2, 4,
		},
		{
			"an unknown ring: the known one",
			[]botclient.Item{wear(2, earHigh), wear(3, earLow), unknown(4), wear(5, ringLow)},
			3, 5,
		},
		{"a free side: no pair", []botclient.Item{wear(2, earHigh), wear(4, ringLow)}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, tt.items...)
			w := r.g.Worn()
			if w[slotEar].ObjectID != tt.ear || w[slotFinger].ObjectID != tt.ring {
				t.Errorf("Worn ear %d, ring %d, want %d, %d", w[slotEar].ObjectID, w[slotFinger].ObjectID, tt.ear, tt.ring)
			}
		})
	}
}

// TestJewelryBeats holds the two exports that differ on a surplus jewelry piece: with the
// bag holding as many upgrades as the slot takes, a piece on the ground beats nothing
// (BeatsWorn), and of three carried upgrades for two slots the lowest scoring is worn
// next (WearsNext) but not kept (WearsKept).
func TestJewelryBeats(t *testing.T) {
	worn := []botclient.Item{wear(1, earLow), wear(2, earLow), wear(3, ringLow), wear(4, ringLow)}
	t.Run("the bag fills the slot", func(t *testing.T) {
		r := newRig(t, fighter, fighterClass, worn...)
		if !r.g.BeatsWorn(earBest) || !r.g.BeatsWorn(ringHigh) || r.g.BeatsWorn(earLow) {
			t.Errorf("BeatsWorn(ear best) = %v, (ring high) = %v, (ear low) = %v, want true, true, false",
				r.g.BeatsWorn(earBest), r.g.BeatsWorn(ringHigh), r.g.BeatsWorn(earLow))
		}
		r.bag(carry(321, earBest), carry(322, earHigh))
		if r.g.BeatsWorn(earBest) {
			t.Error("a ground ear beats the worn pair though the bag fills both slots")
		}
		if !r.g.BeatsWorn(ringHigh) {
			t.Error("the bag's ears fill the ring slots")
		}
	})
	t.Run("a surplus piece", func(t *testing.T) {
		r := newRig(t, fighter, fighterClass, append(worn, carry(321, earBest), carry(322, earBest), carry(323, earHigh))...)
		spare, best := r.w.Inventory.Items[323], r.w.Inventory.Items[321]
		if !r.g.WearsNext(spare) || !r.g.WearsNext(best) {
			t.Error("a carried upgrade is not worn next")
		}
		if r.g.WearsKept(spare) || !r.g.WearsKept(best) {
			t.Errorf("WearsKept(spare) = %v, WearsKept(best) = %v, want false, true", r.g.WearsKept(spare), r.g.WearsKept(best))
		}
	})
	t.Run("jewelry off", func(t *testing.T) {
		r := newRig(t, fighter, fighterClass, worn...)
		r.p.Gear.Jewelry = false
		if r.g.Beats(earBest) || r.g.BeatsWorn(earBest) {
			t.Error("a jewelry piece beats what is worn with jewelry off")
		}
	})
}

// swordClass is the class entry of a sword fighter that wields the two-handed sword and a
// shield, to hold the two-handed weapon against a one-handed one and its shield.
var swordClass = botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD", "BIGSWORD"}, Shield: true}

// TestTwoHanded holds a two-handed weapon against a one-handed one and its shield, in both
// directions, with the shield worn or carried; and a worn weapon of a type the class does
// not wield, which any listed one replaces (unless it takes an unknown shield off) and no
// unlisted one replaces.
func TestTwoHanded(t *testing.T) {
	unknownShield := botclient.Item{ObjectID: 303, TemplateID: 99999, Count: 1, BodySlot: part(shieldA), Equipped: true}
	tests := []struct {
		name  string
		class botclient.GearClass
		items []botclient.Item
		id    int32
		want  bool
	}{
		{"a two-hander far above a one-hander and its shield", swordClass, []botclient.Item{wear(301, swordA), wear(303, shieldA)}, bigSword, true},
		{"a two-hander above a one-hander, no shield worn or carried", swordClass, []botclient.Item{wear(301, swordB)}, bigSword, true},
		{"a one-hander under the two-hander worn", swordClass, []botclient.Item{wear(301, bigSword)}, swordA, false},
		{"a one-hander under the two-hander worn, a shield carried", swordClass, []botclient.Item{wear(301, bigSword), carry(311, shieldA)}, swordA, false},
		{"a shield under a two-handed weapon", swordClass, []botclient.Item{wear(301, bigSword)}, shieldA, false},
		{"a class with no shield keeps the one-hander and its worn shield out of the sum", botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD", "BIGSWORD"}}, []botclient.Item{wear(301, swordA)}, bigSword, true},
		{"a type the class does not list is replaced by a listed one", swordClass, []botclient.Item{wear(301, bluntA)}, swordA, true},
		{"nothing unlisted replaces a listed weapon", swordClass, []botclient.Item{wear(301, swordA)}, bluntA, false},
		{"a listed two-hander takes a known shield off an unlisted weapon", swordClass, []botclient.Item{wear(301, bluntA), wear(303, shieldA)}, bigSword, true},
		{"but not an unknown shield", swordClass, []botclient.Item{wear(301, bluntA), unknownShield}, bigSword, false},
		{"a class that lists none keeps its weapon", botclient.GearClass{Armor: "LIGHT"}, []botclient.Item{wear(301, bluntA)}, swordA, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, tt.class, tt.items...)
			if got := r.g.Beats(tt.id); got != tt.want {
				t.Errorf("Beats(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

// TestTwoHandedShield holds the carried shield's weight in the sum: a one-handed weapon
// that falls just short of the worn two-handed one beats it once the bot carries a shield
// to wear with it (the one-handed side is valued with the best shield it would hold).
func TestTwoHandedShield(t *testing.T) {
	score := func(r *rig, id int32, it botclient.Item) float64 {
		w := r.g.Worn()
		gi := r.cfg.Travel.Gear()[id]
		return r.g.pieceScore(&w, &gi, it)
	}
	// The fixture: the two-hander is a little above the one-hander, the shield worth more.
	bare := newRig(t, fighter, swordClass, wear(301, swordB))
	with := newRig(t, fighter, swordClass, wear(301, swordB), carry(311, shieldA))
	big, one := score(bare, bigSword, carry(312, bigSword)), score(bare, swordB, bare.w.Inventory.Items[301])
	shield := score(with, shieldA, with.w.Inventory.Items[311])
	t.Logf("two-hander %v, one-hander %v, shield %v", big, one, shield)
	if gain := big - one; gain <= 0 || gain >= shield {
		t.Fatalf("fixture: the two-hander gains %v over the one-hander, the shield is worth %v: want 0 < gain < shield", gain, shield)
	}
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		id    int32
		want  bool
	}{
		{"two-hander over a one-hander, no shield", []botclient.Item{wear(301, swordB)}, bigSword, true},
		{"one-hander over the two-hander, no shield carried", []botclient.Item{wear(301, bigSword)}, swordB, false},
		{"one-hander over the two-hander, a shield carried", []botclient.Item{wear(301, bigSword), carry(311, shieldA)}, swordB, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, swordClass, tt.items...)
			if got := r.g.Beats(tt.id); got != tt.want {
				t.Errorf("Beats(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

// withShots makes the rig's gear read a real shots package, the shot factor 1.5 and the
// persona's stock of 100 soulshots, with the market listing the prices of market.
func (r *rig) withShots(market map[int32]int64) {
	r.t.Helper()
	r.p.Gear.ShotFactor = 1.5
	r.p.Shop.Soulshots = botclient.ShotStock{Min: 100, Max: 200}
	r.shots = shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.shots.Hooks().MarketPrices = func() map[int32]int64 { return market }
	r.rebuild()
}

// stack is n of the shot template id, as one stack.
func stack(obj, id, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: n}
}

// shadowWorn is the shadow weapon worn as object obj: no gear template, so it is built by
// hand with the body part of a one-handed weapon.
func shadowWorn(obj int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: shadowSword, Count: 1, BodySlot: part(swordA), Equipped: true}
}

// healer is the support build of the mystic that knows its heal.
func (r *rig) healer() {
	r.t.Helper()
	r.p.Role = botclient.RoleSupport
	r.kit = botclient.ClassKit{Gear: mysticClass, Heals: []botclient.Heal{{Skill: healSkill, HP: 70, Members: 1}}, Melee: botclient.MeleeAlone}
	r.know(healSkill, 1)
}

// TestShotIn holds the shot the model charges the wielded weapon with: none at a factor of
// 1 or less, for a weapon with no room for shots, with no source or carried shots, and for
// a tank; a soulshot for a physical attack; for a healer a blessed spiritshot when one of
// the weapon's is sourced, else the plain spiritshot.
func TestShotIn(t *testing.T) {
	tests := []struct {
		name    string
		class   int32
		gc      botclient.GearClass
		items   []botclient.Item
		market  map[int32]int64
		mod     func(r *rig)
		carried bool
		want    charmodel.Shot
	}{
		{"no source and no shots carried", fighter, fighterClass, []botclient.Item{wear(301, shotSword)}, nil, nil, true, charmodel.NoShot},
		{"shots carried count when asked to", fighter, fighterClass, []botclient.Item{wear(301, shotSword), stack(401, soulshotNone, 100)}, nil, nil, true, charmodel.Soulshot},
		{"shots carried do not count when not", fighter, fighterClass, []botclient.Item{wear(301, shotSword), stack(401, soulshotNone, 100)}, nil, nil, false, charmodel.NoShot},
		{"a source of the weapon's shots", fighter, fighterClass, []botclient.Item{wear(301, shotSwordD)}, map[int32]int64{soulshotD: 30}, nil, false, charmodel.Soulshot},
		{"a factor of 1", fighter, fighterClass, []botclient.Item{wear(301, shotSword), stack(401, soulshotNone, 100)}, nil, func(r *rig) { r.p.Gear.ShotFactor = 1 }, true, charmodel.NoShot},
		{"a weapon with no room for shots", fighter, fighterClass, []botclient.Item{wear(301, plainSwordB), stack(401, soulshotNone, 100)}, nil, nil, true, charmodel.NoShot},
		{"no weapon worn", fighter, fighterClass, []botclient.Item{stack(401, soulshotNone, 100)}, nil, nil, true, charmodel.NoShot},
		{"a tank", fighter, fighterClass, []botclient.Item{wear(301, shotSword), stack(401, soulshotNone, 100)}, nil, func(r *rig) { r.p.Role = botclient.RoleSupport }, true, charmodel.NoShot},
		{"a healer's blessed spiritshot", mystic, mysticClass, []botclient.Item{wear(301, spiritStaff)}, map[int32]int64{blessedD: 50}, func(r *rig) { r.healer() }, false, charmodel.BlessedSpiritshot},
		{"a healer's plain spiritshot", mystic, mysticClass, []botclient.Item{wear(301, spiritStaff)}, map[int32]int64{2510: 50}, func(r *rig) { r.healer() }, false, charmodel.Soulshot},
		{"a mystic that does not heal charges no spirit", mystic, mysticClass, []botclient.Item{wear(301, spiritStaff)}, map[int32]int64{blessedD: 50}, nil, false, charmodel.NoShot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, tt.gc, tt.items...)
			r.withShots(tt.market)
			if tt.mod != nil {
				tt.mod(r)
				r.rebuild()
			}
			v := r.g.valuer()
			if v == nil {
				t.Fatal("no gear model")
			}
			w := r.g.rawWorn()
			if got := r.g.shotIn(v, &w, tt.carried); got != tt.want {
				t.Errorf("shotIn = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestShotValues holds the shot factor on the weapon a model cannot see a shot in: where
// there is no model, or for a tank, the weapon the bot can keep charged has its score
// multiplied by the factor when the other cannot be; two it can or two it cannot, or a
// damage dealer's model, which sees the shot, stay as they are.
func TestShotValues(t *testing.T) {
	// gain 100 and value 200 are what the scores gave; gs 10 and cs 20 the weapons' own.
	const gs, cs, gain, value = 10.0, 20.0, 100.0, 200.0
	tests := []struct {
		name         string
		class        int32
		mod          func(r *rig)
		id, cur      int32
		wantG, wantV float64
	}{
		{"no model: the candidate backed", 99, nil, shotSword, plainSwordB, gain + gs*0.5, value},
		{"no model: the wielded one backed", 99, nil, plainSwordB, shotSword, gain, value + cs*0.5},
		{"no model: both backed", 99, nil, shotSword, shotSword, gain, value},
		{"no model: neither backed", 99, nil, plainSwordB, plainSwordB, gain, value},
		{"no model: factor 1", 99, func(r *rig) { r.p.Gear.ShotFactor = 1 }, shotSword, plainSwordB, gain, value},
		{"a tank: the candidate backed", fighter, func(r *rig) { r.p.Role = botclient.RoleSupport }, shotSword, plainSwordB, gain + gs*0.5, value},
		{"a damage dealer: the model sees the shot", fighter, nil, shotSword, plainSwordB, gain, value},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, fighterClass, wear(301, swordA), stack(401, soulshotNone, 100))
			r.withShots(nil)
			if tt.mod != nil {
				tt.mod(r)
				r.rebuild()
			}
			g, v := r.g.shotValues(tt.id, tt.cur, gs, cs, gain, value, true, true)
			if g != tt.wantG || v != tt.wantV {
				t.Errorf("shotValues = %v, %v, want %v, %v", g, v, tt.wantG, tt.wantV)
			}
		})
	}
}

// TestFallsBackWithShots holds the weapon kept to switch back to: while the wielded weapon
// is charged only by the shots the bot carries, the weapon that beats it uncharged; while a
// shadow weapon is worn, the permanent weapon it replaced (KeptWeapon), and no other.
func TestFallsBackWithShots(t *testing.T) {
	t.Run("a weapon charged by the shots carried", func(t *testing.T) {
		r := newRig(t, fighter, fighterClass, wear(301, shotSword), carry(311, swordB), carry(312, swordA), stack(401, soulshotNone, 100))
		r.withShots(nil)
		if !r.g.carriedOnly(&[]botclient.Worn{r.g.Worn()}[0]) {
			t.Fatal("the wielded weapon is not charged by carried shots alone")
		}
		if !r.g.FallsBack(r.w.Inventory.Items[311]) {
			t.Error("the stronger weapon is not kept for when the shots run out")
		}
		if r.g.FallsBack(r.w.Inventory.Items[312]) {
			t.Error("a weaker weapon is kept")
		}
	})
	t.Run("a weapon with a source of shots", func(t *testing.T) {
		r := newRig(t, fighter, fighterClass, wear(301, shotSwordD), carry(311, swordD))
		r.withShots(map[int32]int64{soulshotD: 30})
		w := r.g.Worn()
		if r.g.carriedOnly(&w) || r.g.FallsBack(r.w.Inventory.Items[311]) {
			t.Error("a weapon is kept for shots that never run out")
		}
	})
	t.Run("a shadow weapon worn", func(t *testing.T) {
		r := newRig(t, fighter, fighterClass, shadowWorn(301), carry(311, swordB), carry(312, swordA))
		w := r.g.Worn()
		if got := r.g.KeptWeapon(&w); got.ObjectID != 311 {
			t.Errorf("KeptWeapon = %d, want the better carried weapon, object 311", got.ObjectID)
		}
		if !r.g.FallsBack(r.w.Inventory.Items[311]) || r.g.FallsBack(r.w.Inventory.Items[312]) {
			t.Error("the shadow weapon's replacement is not the only one kept")
		}
	})
}
