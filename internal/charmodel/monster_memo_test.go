package charmodel

import (
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// memoLen is how many keys the monster memo holds.
func memoLen() int {
	monsterMemo.mu.RLock()
	defer monsterMemo.mu.RUnlock()
	return len(monsterMemo.m)
}

// memoCase is one template the memo must treat as the pipeline does, named.
type memoCase struct {
	name string
	n    datapack.NPC
}

// checkMemo asks Monster for each case twice (the miss, then the hit) and
// wants the pipeline's own profile both times.
func checkMemo(t *testing.T, cases []memoCase) {
	t.Helper()
	for _, c := range cases {
		f, _, err := monster(c.n)
		if err != nil {
			f = Fighter{}
		}
		for pass := 1; pass <= 2; pass++ {
			if got := Monster(c.n); got != f.Profile {
				t.Errorf("%s: Monster pass %d = %+v, want %+v", c.name, pass, got, f.Profile)
			}
		}
	}
}

// Monster answers what the pipeline answers: for every shipped template, as
// the datapack holds it and as a spot's mob hands it over (level and Combat
// only), whose passives fit a memo key.
func TestMonsterMemoShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var cases []memoCase
	most := 0
	for id, n := range dp.NPCs {
		most = max(most, len(n.Combat.Passives))
		cases = append(cases, memoCase{"npc " + strconv.Itoa(int(id)), n}, memoCase{"npc as mob " + strconv.Itoa(int(id)), datapack.NPC{Level: n.Level, Combat: n.Combat}})
	}
	for _, s := range dp.Spots() {
		for _, m := range s.Monsters {
			most = max(most, len(m.Combat.Passives))
			cases = append(cases, memoCase{"mob " + strconv.Itoa(int(m.NPCID)), datapack.NPC{Level: m.Level, Combat: m.Combat}})
		}
	}
	if most > monsterMemoPassives {
		t.Errorf("a shipped template has %d passives, a memo key holds %d", most, monsterMemoPassives)
	}
	checkMemo(t, cases)
}

// What Monster passes through (the weapon of the right hand) is the caller's
// own on every call, not the first caller's; any other change of the key is a
// profile of its own, one passive definition at another address included.
func TestMonsterMemoKey(t *testing.T) {
	base := npc(30, 120, datapack.Combat{HP: 900, PAtk: 80, PDef: 120, MAtk: 40, MDef: 90, AtkSpd: 253, Crit: 4})
	bow, dual := base, base
	bow.Combat.BowReuse, bow.Combat.Weapon = 1500*time.Millisecond, "BOW"
	dual.Combat.Dual, dual.Combat.Weapon = true, "DUAL"
	hp, run, str := base, base, base
	hp.Combat.HP *= 2
	run.RunSpeed++
	str.Combat.STR++
	twice, thrice := base, base
	twice.Combat.Passives = []*modelskill.Definition{statPassive(4408, modelskill.FuncMul, "maxHp", 2)}
	thrice.Combat.Passives = []*modelskill.Definition{statPassive(4408, modelskill.FuncMul, "maxHp", 3)}
	nilPassive := base
	nilPassive.Combat.Passives = []*modelskill.Definition{twice.Combat.Passives[0], nil}
	broken := nilPassive
	broken.Combat.Weapon, broken.Combat.BowReuse = "BOW", 1500*time.Millisecond
	cases := []memoCase{{"base", base}, {"bow", bow}, {"dual", dual}, {"hp", hp}, {"run", run}, {"str", str}, {"twice", twice}, {"thrice", thrice}, {"one passive and a nil", nilPassive}, {"unbuildable bow", broken}, {"base again", base}}
	checkMemo(t, cases)
	if a, b := Monster(twice), Monster(thrice); a.MaxHP == b.MaxHP || a.MaxHP != 2*Monster(base).MaxHP {
		t.Errorf("same passive id, other value: HP %v and %v, bare %v", a.MaxHP, b.MaxHP, Monster(base).MaxHP)
	}
	if got := Monster(broken); got != (Profile{}) {
		t.Errorf("unbuildable template with a bow = %+v, want the zero profile", got)
	}
	if b := Monster(bow); b.BowReuse != bow.Combat.BowReuse || b.Weapon != "BOW" || b.Dual {
		t.Errorf("bow = %+v", b)
	}
	if d := Monster(dual); d.BowReuse != 0 || d.Weapon != "DUAL" || !d.Dual {
		t.Errorf("dual = %+v", d)
	}
}

// A template with more passives than a key holds is computed, not memoized.
func TestMonsterMemoManyPassives(t *testing.T) {
	n := npc(30, 120, datapack.Combat{HP: 900, PAtk: 80, PDef: 120, AtkSpd: 253, Crit: 4})
	for range monsterMemoPassives + 1 {
		n.Combat.Passives = append(n.Combat.Passives, statPassive(4408, modelskill.FuncMul, "maxHp", 1.01))
	}
	before := memoLen()
	checkMemo(t, []memoCase{{"many", n}})
	if after := memoLen(); after != before {
		t.Errorf("memo grew from %d to %d for a template with too many passives", before, after)
	}
}

// The memo never holds more than its cap, and a full one still answers.
func TestMonsterMemoBound(t *testing.T) {
	n := npc(30, 120, datapack.Combat{HP: 900, PAtk: 80, PDef: 120, AtkSpd: 253, Crit: 4})
	for i := range 2*monsterMemoCap + 5 {
		n.Combat.HP = float64(1000 + i)
		want := Monster(n)
		if got := memoLen(); got > monsterMemoCap {
			t.Fatalf("memo holds %d keys after %d, cap %d", got, i+1, monsterMemoCap)
		}
		if got := Monster(n); got != want {
			t.Fatalf("hp %v: second answer %+v, first %+v", n.Combat.HP, got, want)
		}
	}
}

// Brains' goroutines share the memo: many ask for the same and for new
// monsters at once, past the cap, and each gets the pipeline's answer.
func TestMonsterMemoConcurrent(t *testing.T) {
	base := npc(30, 120, datapack.Combat{HP: 900, PAtk: 80, PDef: 120, AtkSpd: 253, Crit: 4})
	want := make([]Profile, 16)
	for i := range want {
		n := base
		n.Combat.HP += float64(i)
		f, _, _ := monster(n)
		want[i] = f.Profile
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 2000 {
				n := base
				n.Combat.HP += float64(i % len(want))
				if got := Monster(n); got != want[i%len(want)] {
					t.Errorf("goroutine %d: hp %v = %+v, want %+v", g, n.Combat.HP, got, want[i%len(want)])
					return
				}
				if i%50 == 0 {
					// a monster no other goroutine asks for
					other := base
					other.Combat.PAtk = float64(1e6*(g+1) + i)
					Monster(other)
				}
			}
		}()
	}
	wg.Wait()
}
