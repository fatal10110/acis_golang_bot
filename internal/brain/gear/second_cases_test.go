package gear

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spots of the spot tests, by index in the registry.
const (
	spotHarmless = iota
	spotDeadly
)

// spotMob is a level 20 monster hitting with P. Atk pAtk, count of it spawned.
func spotMob(npc int32, pAtk float64, count int) datapack.Mob {
	return datapack.Mob{NPCID: npc, Level: 20, Count: count, Combat: datapack.Combat{
		HP: 150, PAtk: pAtk, PDef: 20, MDef: 50, AtkSpd: 250, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
	}}
}

// setRig is a fighter carrying both the STR set (+4 STR) and the evasion set (+4 evasion
// and 80 max HP), with the spots a harmless and a deadly one. The model values the
// evasion set higher against the reference monster and the deadly spot, the STR set
// against the harmless one.
func setRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	if len(items) == 0 {
		items = []botclient.Item{carry(501, strChest), carry(502, strLegs), carry(511, evaChest), carry(512, evaLegs)}
	}
	both := items
	// The merchant sells the pieces of the two sets alone (the robe set of the base data
	// would take the plan's first place, which a fighter cannot wear).
	dp := datapackOf()
	dp.BuyLists[0].Products = nil
	for _, id := range []int32{strChest, strLegs, evaChest, evaLegs} {
		dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: id, Price: 2000})
	}
	r := newRigDP(t, dp, fighter, fighterClass, both...)
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		spotHarmless: {Maker: "harmless", Monsters: []datapack.Mob{spotMob(90001, 0, 6)}},
		spotDeadly:   {Maker: "deadly", Monsters: []datapack.Mob{spotMob(90002, 400, 4), spotMob(90003, 300, 2)}},
	}, 1)
	r.rebuild()
	return r
}

// TestSetSpotPick holds the set the bot wears by the spot it farms: the reference
// monster's set with no spot, each spot's own at it, and the last one farmed after it
// leaves. g.spot is what a held spot leaves (setSpot stores the farming spot there).
func TestSetSpotPick(t *testing.T) {
	tests := []struct {
		name string
		spot int // the index of the spot farmed, -1 for none
		want int32
	}{
		{"no spot: the reference monster", -1, evaChest},
		{"the harmless spot", spotHarmless, strChest},
		{"the deadly spot", spotDeadly, evaChest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := setRig(t)
			r.g.spot = tt.spot + 1
			var naked Worn
			plan, ok := r.g.wearSet(&naked)
			if !ok || plan.pieces[slotBody] != tt.want || plan.missing[slotBody] {
				t.Errorf("wearSet = %v, %v, want the set of chest %d held", plan.pieces, ok, tt.want)
			}
		})
	}
}

// TestSetValuer holds the model of a spot: the gear model itself with no spot, a spot
// past the registry or a spot with no monster the model values; else a model of its own
// over the spot's monsters that lasts while the gear model, its PvP side and the spot do.
func TestSetValuer(t *testing.T) {
	r := setRig(t)
	base := r.g.valuer()
	if i, ok := r.g.setSpot(); ok || r.g.setValuer() != base {
		t.Errorf("no spot: setSpot = %d, %v, setValuer is the gear model = %v", i, ok, r.g.setValuer() == base)
	}
	r.g.spot = spotDeadly + 1
	if i, ok := r.g.setSpot(); !ok || i != spotDeadly {
		t.Errorf("setSpot = %d, %v, want %d", i, ok, spotDeadly)
	}
	deadly := r.g.setValuer()
	if deadly == base || len(deadly.mobs) != 2 {
		t.Fatalf("the deadly spot's model is the gear model, or has %d kinds, want its own with 2", len(deadly.mobs))
	}
	if r.g.setValuer() != deadly {
		t.Error("the spot's model was made again with nothing changed")
	}
	r.g.spot = spotHarmless + 1
	if harmless := r.g.setValuer(); harmless == deadly || len(harmless.mobs) != 1 {
		t.Error("another spot has the model of the first")
	}
	r.g.spot = 9
	if _, ok := r.g.setSpot(); ok || r.g.setValuer() != base {
		t.Error("a spot past the registry has a model of its own")
	}
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "empty"}}, 1)
	r.rebuild()
	r.g.spot = 1
	if _, ok := r.g.setSpot(); !ok || r.g.setValuer() != r.g.valuer() {
		t.Error("a spot with no monster has a model of its own")
	}
	r.cfg.Spots = nil
	r.g.spot = 1
	if _, ok := r.g.setSpot(); ok {
		t.Error("a spot with no registry")
	}
}

// TestSpareSetPiece holds the piece of a second set the bot carries: spare while the set
// is not worn at all, as the bot wears its best set; a piece of a set with a piece worn,
// the worn set's own and an item of no set are not.
func TestSpareSetPiece(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		obj   int32
		want  bool
	}{
		{"the second set carried whole: its chest", []botclient.Item{wear(511, evaChest), wear(512, evaLegs), carry(501, strChest), carry(502, strLegs)}, 501, true},
		{"its legs", []botclient.Item{wear(511, evaChest), wear(512, evaLegs), carry(501, strChest), carry(502, strLegs)}, 502, true},
		{"a piece of the worn set carried", []botclient.Item{wear(511, evaChest), carry(512, evaLegs), carry(501, strChest), carry(502, strLegs)}, 512, false},
		{"a piece of the second set with another worn", []botclient.Item{wear(511, evaChest), wear(512, evaLegs), wear(501, strChest), carry(502, strLegs)}, 502, false},
		{"an item of no set", []botclient.Item{wear(511, evaChest), wear(512, evaLegs), carry(501, strChest), carry(502, strLegs), carry(601, weakTop)}, 601, false},
		{"one set only", []botclient.Item{wear(511, evaChest), wear(512, evaLegs), carry(601, weakTop)}, 601, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := setRig(t, tt.items...)
			if got := r.g.SpareSetPiece(r.w.Inventory.Items[tt.obj]); got != tt.want {
				w := r.g.Worn()
				_, n := r.g.rowSets(&w)
				t.Errorf("SpareSetPiece = %v, want %v (%d sets)", got, tt.want, n)
			}
		})
	}
}

// TestJumpArmor holds the grade jump's goal where the best piece a grade ahead is not a
// weapon: the planned set, and body plus legs; none of them for a piece the merchant
// does not sell.
func TestJumpArmor(t *testing.T) {
	tests := []struct {
		name string
		sell []int32
		want []int32
	}{
		{"the planned set", []int32{dSetChest, dSetLegs}, []int32{dSetChest, dSetLegs}},
		{"body and legs", []int32{dRobeTop, dRobeBottom}, []int32{dRobeTop, dRobeBottom}},
		{"nothing sold of the grade", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dp := datapackOf()
			// The merchant sells the grade D pieces alone: the grade 0 set it sells in the
			// base data would be the plan's set, one grade short of the jump.
			dp.BuyLists[0].Products = nil
			for _, id := range tt.sell {
				dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: id, Price: 8000})
			}
			r := newRigDP(t, dp, mystic, mysticClass, wear(301, robeTop), wear(302, robeBottom), adena(500000))
			r.p.Gear.SaveBefore = 5
			r.w.Self.Level = 18
			got := slices.Clone(r.g.Jump())
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Jump = %v, want %v", got, tt.want)
			}
			if r.g.ahead {
				t.Error("the plan stays ahead")
			}
		})
	}
}

// TestHealerRole holds the role of a support that knows its heal: the healer's, with the
// heal's power and MP, and not a tank.
func TestHealerRole(t *testing.T) {
	r := newRig(t, mystic, mysticClass)
	r.healer()
	r.rebuild()
	role, tank := r.g.role()
	if role.Kind != charmodel.Support || tank || role.HealPower != 100 || role.HealMP != 20 {
		t.Errorf("healer role = %v, power %v, MP %v, tank %v, want a support healing 100 for 20 MP", role.Kind, role.HealPower, role.HealMP, tank)
	}
	r.w.Skills = nil
	if role, tank = r.g.role(); role.Kind != charmodel.Damage || !tank {
		t.Errorf("a support that forgot its heal: role %v, tank %v, want the damage role of a tank", role.Kind, tank)
	}
}
