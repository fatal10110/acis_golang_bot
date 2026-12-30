package gear

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// memoPool are the templates a random bot of the memo tests wears and carries from.
var memoPool = []int32{
	lightTop, lightBottom, strongTop, weakTop, heavyTop, robeTop, robeBottom, setChest, setLegs,
	strChest, strLegs, evaChest, evaLegs, dRobeTop, dRobeBottom,
	swordA, swordB, swordD, bigSword, bluntA, shotSword, shotSwordD, plainSwordB, shadowSword, spiritStaff,
	shieldA, earHigh, earLow, earBest, ringHigh, ringLow, ringBest,
}

// memoRig is a bot drawn from seed: its class and level, what it wears and carries, its
// adena and shots, what the market sells and the spot it farms.
func memoRig(t *testing.T, rng *rand.Rand) *rig {
	t.Helper()
	class, gc := fighter, botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD", "BIGSWORD"}, Shield: true}
	if rng.IntN(3) == 0 {
		class, gc = mystic, mysticClass
	}
	r := setRig(t)
	r.w.Self.ClassID, r.w.Self.Level, r.kit.Gear = class, int32(10+rng.IntN(36)), gc
	r.p.Gear.OtherArmor = rng.IntN(2) == 0
	dp := datapackOf()
	for _, id := range []int32{shotSword, plainSwordB, shadowSword, spiritStaff, shieldA, bigSword, earHigh, ringHigh} {
		dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: id, Price: 500 + int32(rng.IntN(5000))})
	}
	r.cfg.Travel = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	var items []botclient.Item
	obj := int32(100)
	next := func() int32 { obj++; return obj }
	var taken [botclient.SlotCount]int
	for range rng.IntN(8) {
		id := memoPool[rng.IntN(len(memoPool))]
		var it botclient.Item
		if id == shadowSword {
			it = shadowWorn(next())
		} else {
			it = wear(next(), id)
		}
		// The server wears one piece a slot, two earrings and two rings.
		s := botclient.SlotOf(it.BodySlot)
		most := 1
		if s == slotEar || s == slotFinger {
			most = 2
		}
		if taken[s] < most {
			taken[s]++
			items = append(items, it)
		}
	}
	for range rng.IntN(10) {
		id := memoPool[rng.IntN(len(memoPool))]
		if id == shadowSword {
			continue
		}
		it := carry(next(), id)
		it.Enchant = uint16(rng.IntN(2) * 3)
		items = append(items, it)
	}
	if n := []int32{0, 500, 2000, 8000, 200000}[rng.IntN(5)]; n > 0 {
		items = append(items, adena(n))
	}
	for i, id := range []int32{soulshotNone, soulshotD, blessedD} {
		if n := []int32{0, 1, 150, 600}[rng.IntN(4)]; n > 0 {
			items = append(items, stack(int32(900+i), id, n))
		}
	}
	r.bag(items...)
	r.know(botclient.ExpertiseSkill, int32(rng.IntN(3)))
	if rng.IntN(4) > 0 {
		market := map[int32]int64{}
		if rng.IntN(2) == 0 {
			market[soulshotD] = 10
		}
		if rng.IntN(3) == 0 {
			market[blessedD] = 30
		}
		r.withShots(market)
		if rng.IntN(3) == 0 {
			r.p.Shop.Soulshots, r.p.Shop.Spiritshots = botclient.ShotStock{}, botclient.ShotStock{}
		}
	}
	r.rebuild()
	r.g.spot = rng.IntN(3)
	return r
}

// memoReads are the answers of the reads a plan remembers, over the arrangements the bot
// could be asked about: what it wears, with no armor, with no weapon and with nothing.
func memoReads(g *Gear) (sets []setPlan, sometimes []bool, kept []botclient.Item, shots [][]int32) {
	worn := g.worn()
	bare, unarmed, naked := worn, worn, Worn{}
	for s := slotShield; s <= slotFeet; s++ {
		bare[s] = Item{}
	}
	unarmed[slotWeapon] = Item{}
	for _, w := range []Worn{worn, bare, unarmed, naked, worn} {
		p, ok := g.wearSet(&w)
		sets = append(sets, p)
		sometimes = append(sometimes, ok)
		kept = append(kept, g.keptWeapon(&w))
	}
	for _, id := range memoPool {
		if _, ok := g.travel().Weapons()[id]; !ok || g.d.Shots == nil {
			continue
		}
		sometimes = append(sometimes, g.shotBacked(id, false), g.shotBacked(id, true), g.shotFires(id))
		shots = append(shots, g.shotsOf(id))
	}
	return sets, sometimes, kept, shots
}

// TestPlanMemoReads holds every read a plan remembers to its answer without one, over
// random bots, arrangements asked in turn.
func TestPlanMemoReads(t *testing.T) {
	for seed := range uint64(300) {
		r := memoRig(t, rand.New(rand.NewPCG(seed, 1)))
		sets, yes, kept, shots := memoReads(r.g)
		r.g.memo = &planMemo{}
		for range 2 {
			gotSets, gotYes, gotKept, gotShots := memoReads(r.g)
			if !slices.Equal(gotSets, sets) || !slices.Equal(gotYes, yes) || !slices.Equal(gotKept, kept) ||
				!slices.EqualFunc(gotShots, shots, slices.Equal) {
				t.Fatalf("seed %d: with a memo %v %v %v %v, without %v %v %v %v", seed, gotSets, gotYes, gotKept, gotShots, sets, yes, kept, shots)
			}
		}
	}
}

// TestPlanWithMemo holds the plan, computed with the memo and each piece scored once, to
// the plan computed without a memo and ordered by scoring the two pieces at every
// comparison, as before (#1613), over random bots and a jump goal's price.
func TestPlanWithMemo(t *testing.T) {
	var planned, sets int
	for seed := range uint64(1500) {
		rng := rand.New(rand.NewPCG(seed, 2))
		r := memoRig(t, rng)
		jump := []int64{0, 3000, 100000}[rng.IntN(3)]
		g := r.g
		ids, set := g.planGear(jump)
		if g.memo != nil {
			t.Fatalf("seed %d: the memo outlives the plan", seed)
		}
		g.planning = true
		refIDs, refSet := g.freshPlan(jump)
		g.planning = false
		if !slices.Equal(ids, refIDs) || !slices.Equal(set, refSet) {
			t.Fatalf("seed %d: plan %v %v, without a memo %v %v", seed, ids, set, refIDs, refSet)
		}
		// The order before: a stable sort of the pieces, in the order the plan takes
		// them (planPieces), each comparison scoring both.
		w, class, gear := g.worn(), g.class(), g.travel().Gear()
		rented := view.IsShadow(g.travel(), w[slotWeapon].TemplateID)
		var old []int32
		for _, id := range g.planPieces() {
			if slices.Contains(ids, id) {
				old = append(old, id)
			}
		}
		score := func(gi *botclient.GearItem) float64 {
			return g.pieceScoreBy(&w, gi, Item{}, !rented || slotOf(gi.Part()) != slotWeapon)
		}
		slices.SortStableFunc(old, func(x, y int32) int {
			gx, gy := gear[x], gear[y]
			return cmp.Or(cmp.Compare(slotOf(gx.Part()), slotOf(gy.Part())), cmp.Compare(score(&gy), score(&gx)), cmp.Compare(class.WeaponRank(gx.Kind()), class.WeaponRank(gy.Kind())))
		})
		if !slices.Equal(ids, old) {
			t.Fatalf("seed %d: plan order %v, scored at every comparison %v", seed, ids, old)
		}
		if len(ids) > 1 {
			planned++
		}
		if len(set) > 0 {
			sets++
		}
	}
	if planned < 200 || sets < 50 {
		t.Errorf("the random bots plan too little to tell: %d plans of two pieces or more, %d with a set", planned, sets)
	}
}

// TestPlanMemoDropped holds the memo to the one computation it was made for: a later
// ask of the changed bot reads the bot as it is.
func TestPlanMemoDropped(t *testing.T) {
	r := setRig(t)
	var naked Worn
	before, _ := r.g.wearSet(&naked)
	r.g.Plan()
	r.bag(carry(501, strChest), carry(502, strLegs))
	after, _ := r.g.wearSet(&naked)
	if r.g.memo != nil || before == after || after.pieces[slotBody] != strChest {
		t.Errorf("memo %v, the set worn %v before the bag changed and %v after it", r.g.memo, before.pieces, after.pieces)
	}
}

// TestPlanRemembers holds a computation to asking each thing once: the plan has a memo
// while it is computed, and a read asked again of it reads nothing of the bot, which the
// hooks count.
func TestPlanRemembers(t *testing.T) {
	r := setRig(t, wear(301, shotSword), carry(501, strChest), carry(502, strLegs), carry(503, swordB))
	r.withShots(nil)
	var holds, prices int
	var during bool
	r.p.Holds = func(*botclient.World, botclient.Item) botclient.Hold {
		holds++
		return botclient.Hold{}
	}
	r.shots.Hooks().MarketPrices = func() map[int32]int64 {
		prices++
		during = during || r.g.memo != nil
		return nil
	}
	r.g.Plan()
	if !during {
		t.Error("the plan was computed without a memo")
	}
	var naked Worn
	reads := func() {
		r.g.wearSet(&naked)
		r.g.keptWeapon(&naked)
		r.g.shotBacked(shotSwordD, true)
	}
	r.g.memo = &planMemo{}
	reads()
	wantHolds, wantPrices := holds, prices
	reads()
	if wantHolds == 0 || wantPrices == 0 || holds != wantHolds || prices != wantPrices {
		t.Errorf("asked again: %d holds and %d prices read, after %d and %d", holds, prices, wantHolds, wantPrices)
	}
	for _, ask := range []func(){func() { r.g.shotFires(shotSwordD) }, func() { r.g.shotsOf(shotSwordD) }} {
		if n := testing.AllocsPerRun(10, ask); n != 0 {
			t.Errorf("a remembered shot read allocates %v times", n)
		}
	}
}

// TestPlanMemoKept holds the remembered kept weapon to the arrangement it was asked in,
// the weapon slot aside: another arrangement is asked anew, though it would answer the
// same here.
func TestPlanMemoKept(t *testing.T) {
	r := setRig(t, carry(503, swordB))
	r.g.memo = &planMemo{}
	var naked Worn
	r.g.keptWeapon(&naked)
	r.g.memo.kept = botclient.Item{ObjectID: 999}
	armed := naked
	armed[slotWeapon] = carry(503, swordB)
	if got := r.g.keptWeapon(&armed); got.ObjectID != 999 {
		t.Errorf("the same arrangement but for the weapon: %v, want the remembered one", got)
	}
	armed[slotBody] = carry(501, strChest)
	if got := r.g.keptWeapon(&armed); got.ObjectID != 503 {
		t.Errorf("another arrangement: %v, want the carried sword", got)
	}
}

// BenchmarkFreshPlan is a gear plan computed, as after any input moved: a fighter with
// shots, armor of two sets and weapons in the bag.
func BenchmarkFreshPlan(b *testing.B) {
	items := []botclient.Item{wear(301, lightTop), wear(302, lightBottom), wear(311, shotSword), adena(200000), stack(900, soulshotNone, 600)}
	for i, id := range []int32{strChest, strLegs, evaChest, evaLegs, strongTop, weakTop, swordA, swordB, plainSwordB, earHigh, ringLow} {
		items = append(items, carry(400+int32(i), id))
	}
	r := newRig(b, fighter, botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}, Shield: true}, items...)
	r.withShots(nil)
	b.ReportAllocs()
	for b.Loop() {
		r.g.plan[0].ok = false
		r.g.Plan()
	}
}
