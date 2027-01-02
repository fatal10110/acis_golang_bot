package brain

import (
	"maps"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
)

// rowFee is the deposit fee of one row (the valuables' warehouseFee).
const rowFee = 30

// rowsItemByItem is how many deposit rows the bag makes with every item asked
// on its own, as before the pass over the bag: Valuable reads the next bow's
// arrows and the supplies afresh for each. A released entry takes a row only
// with the budget spent.
func rowsItemByItem(br *Brain, v *valuables.Valuables) int {
	n := 0
	for _, it := range br.world.Inventory.Items {
		if v.Valuable(it) && (v.Left() <= 0 || !br.cfg.Valuables().Released(botclient.NewValuableKey(it.TemplateID, it.Enchant))) {
			n++
		}
	}
	return n
}

// heldCarried is the units the ledger holds as carried, by template.
func heldCarried(v *valuables.Valuables) map[int32]int64 {
	out := map[int32]int64{}
	for _, h := range v.Held() {
		if h.Carried > 0 {
			out[h.TemplateID] += h.Carried
		}
	}
	return out
}

// TestValuablesPassAnswersAsItemByItem compares Fees and Sync, which read the
// next bow's arrows and the supplies once a loop, with the answers that read
// them for each item, over random bags of one bot, one after another, so an
// answer kept from the bag before would show.
func TestValuablesPassAnswersAsItemByItem(t *testing.T) {
	br, _, v := passRig(t)
	const (
		nextArrow  = passTreasure     // sometimes the arrows of junkBow
		otherArrow = passTreasure + 1 // sometimes the arrows of junkBow2
		supply     = passTreasure + 2 // sometimes an Extra supply
		listed     = passTreasure + 3 // sometimes in Shop.Keep
		released   = passTreasure + 4 // a released entry
		plain      = passTreasure + 5
	)
	p := &br.cfg.Persona
	var extra map[int32]int32
	p.Supply.Extra = func(*botclient.World) map[int32]int32 { return extra }

	book := br.cfg.Valuables()
	br.world.Apply(botclient.ItemList{Items: []botclient.Item{junkStack(300, released, 1)}}, t0)
	v.Sync(t0)
	key := botclient.NewValuableKey(released, 0)
	e := book.Entry(key)
	if e == nil {
		t.Fatal("no entry of the treasure to release")
	}
	e.SetRounds(p.Valuables.MaxRounds)
	policy := p.Valuables
	policy.HoldRows, policy.HoldValue = 1000, math.MaxInt64
	book.CapEntries(policy, br.cfg.Travel.Stackable())
	if !book.Released(key) {
		t.Fatal("the entry is not released")
	}

	rng := rand.New(rand.NewPCG(1613, 2))
	templates := []int32{
		junkSword, junkSword2, junkBow, junkBow2, junkArrow, junkShirt, junkShot, junkLoot,
		nextArrow, otherArrow, supply, listed, released, plain, passBlade,
	}
	wornWeapons := []struct{ tpl, part int32 }{
		{}, {junkSword, junkRHand}, {junkSword2, junkRHand}, {junkBow, botclient.PartLRHand},
	}
	kept, valuable := map[int32]int{}, map[int32]int{}
	budget := p.Valuables.Budget
	for trial := range 600 {
		br.cfg.Travel.Shadows()[junkSword2] = trial%3 == 0
		br.cfg.Travel.Arrows()[junkBow] = []int32{junkArrow, nextArrow}[rng.IntN(2)]
		br.cfg.Travel.Arrows()[junkBow2] = []int32{junkArrow, otherArrow}[rng.IntN(2)]
		extra, p.Shop.Keep = nil, nil
		if rng.IntN(2) == 0 {
			extra = map[int32]int32{supply: 1}
		}
		if rng.IntN(4) == 0 {
			p.Shop.Keep = []int32{listed}
		}
		p.Valuables.Budget = []int64{0, budget}[rng.IntN(2)]
		bag := []botclient.Item{junkStack(1, 57, rng.Int32N(100000))}
		if w := wornWeapons[rng.IntN(len(wornWeapons))]; w.tpl != 0 {
			bag = append(bag, junkWorn(2, w.tpl, w.part))
		}
		for i := range rng.IntN(14) {
			bag = append(bag, junkStack(100+int32(i), templates[rng.IntN(len(templates))], 1+rng.Int32N(5)))
		}
		br.world.Apply(botclient.ItemList{Items: bag}, t0)

		if got, want := v.Fees(), int64(rowFee*rowsItemByItem(br, v)); got != want {
			t.Fatalf("trial %d, bag %v: fees %d, item by item %d", trial, bag, got, want)
		}
		want := map[int32]int64{}
		for _, it := range br.world.Inventory.Items {
			if v.Valuable(it) {
				want[it.TemplateID] += int64(it.Count)
				valuable[it.TemplateID]++
			} else if !it.Equipped {
				kept[it.TemplateID]++
			}
		}
		v.Sync(t0)
		if got := heldCarried(v); !maps.Equal(got, want) {
			t.Fatalf("trial %d, bag %v: carried %v, item by item %v", trial, bag, got, want)
		}
	}
	// Both answers came up where the pass's reads and the other keeps decide them.
	for _, tpl := range []int32{nextArrow, otherArrow, supply, listed} {
		if kept[tpl] == 0 || valuable[tpl] == 0 {
			t.Errorf("template %d was kept %d and valuable %d times, want both", tpl, kept[tpl], valuable[tpl])
		}
	}
	if kept[plain] != 0 || valuable[plain] == 0 || valuable[released] == 0 {
		t.Errorf("the plain treasure was kept %d and valuable %d times, the released one valuable %d times",
			kept[plain], valuable[plain], valuable[released])
	}
}

// TestValuablesPassReadsOncePerLoop: Fees and Sync each read the supplies and
// the next weapon once for the whole bag, where the items asked one by one read
// them once each, and what changes between two loops is seen by the second.
func TestValuablesPassReadsOncePerLoop(t *testing.T) {
	br, s, v := passRig(t)
	var supplies, nextWeapon int
	extra := map[int32]int32{passTreasure: 1}
	br.cfg.Persona.Supply.Extra = func(*botclient.World) map[int32]int32 { supplies++; return extra }
	hooks := s.Hooks()
	shadowNext := hooks.ShadowNext
	hooks.ShadowNext = func() botclient.Item { nextWeapon++; return shadowNext() }
	br.cfg.Travel.Arrows()[junkBow] = passTreasure + 1
	bag := []botclient.Item{junkStack(1, 57, 50000), junkWorn(2, junkSword, junkRHand), junkStack(3, junkBow, 1)}
	const treasures = 5
	for i := range int32(treasures) {
		bag = append(bag, junkStack(100+i, passTreasure+i, 1))
	}
	br.world.Apply(botclient.ItemList{Items: bag}, t0)

	// The supply and the next bow's arrows are kept, the three others valuable.
	if got := rowsItemByItem(br, v); got != 3 {
		t.Fatalf("%d rows item by item, want 3", got)
	}
	// Each item reads them afresh, but for the arrows' one, kept before the supplies.
	if supplies != treasures-1 || nextWeapon != treasures {
		t.Fatalf("item by item: supplies read %d times and the next weapon %d, want %d and %d", supplies, nextWeapon, treasures-1, treasures)
	}
	for name, loop := range map[string]func(){
		"Fees": func() {
			if got := v.Fees(); got != 3*rowFee {
				t.Errorf("fees %d, want %d", got, 3*rowFee)
			}
		},
		"Sync": func() {
			v.Sync(t0)
			if got := heldCarried(v); len(got) != 3 {
				t.Errorf("carried %v, want three treasures", got)
			}
		},
	} {
		supplies, nextWeapon = 0, 0
		loop()
		if supplies != 1 || nextWeapon != 1 {
			t.Errorf("%s: supplies read %d times and the next weapon %d, want once each", name, supplies, nextWeapon)
		}
	}

	extra = map[int32]int32{passTreasure: 1, passTreasure + 2: 1}
	if got := v.Fees(); got != 2*rowFee {
		t.Errorf("fees %d after a new supply, want %d", got, 2*rowFee)
	}
	br.cfg.Travel.Arrows()[junkBow] = junkArrow
	if got := v.Fees(); got != 3*rowFee {
		t.Errorf("fees %d after the next bow's arrows changed, want %d", got, 3*rowFee)
	}
	v.Sync(t0)
	want := map[int32]int64{passTreasure + 1: 1, passTreasure + 3: 1, passTreasure + 4: 1}
	if got := heldCarried(v); !maps.Equal(got, want) {
		t.Errorf("carried %v after both changed, want %v", got, want)
	}
}
