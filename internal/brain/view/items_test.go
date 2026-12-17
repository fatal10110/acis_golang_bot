package view

import (
	"bytes"
	"cmp"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func TestUseItemAction(t *testing.T) {
	a := UseItemAction(botclient.Item{ObjectID: 9001, TemplateID: 1060, Count: 3})
	if a.Kind() != botclient.ActUseItem || a.Item() != 1060 || !bytes.Equal(a.Payload(), botwire.EncodeUseItem(9001)) {
		t.Errorf("UseItemAction = kind %v item %d payload % x", a.Kind(), a.Item(), a.Payload())
	}
}

func TestAutoShotAction(t *testing.T) {
	tests := []struct {
		name   string
		enable bool
		kind   botclient.ActionKind
	}{
		{"on", true, botclient.ActAutoShot},
		{"off", false, botclient.ActAutoShotOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := AutoShotAction(1463, tt.enable)
			if a.Kind() != tt.kind || a.Item() != 1463 || !bytes.Equal(a.Payload(), botwire.EncodeRequestAutoSoulShot(1463, tt.enable)) {
				t.Errorf("AutoShotAction = kind %v item %d payload % x", a.Kind(), a.Item(), a.Payload())
			}
		})
	}
}

// TestDrinkPotion checks the first carried persona potion goes out, and none
// while any persona potion was used within PotionReuse.
func TestDrinkPotion(t *testing.T) {
	potions := []int32{1539, 1061, 1060}
	tests := []struct {
		name  string
		carry map[int32]int32         // template -> count
		used  map[int32]time.Duration // template -> when it was used, from t0
		now   time.Duration           // the asked time, from t0 (5 s when 0)
		want  int32                   // template drunk, 0 for none
	}{
		{name: "nothing carried"},
		{name: "best carried first", carry: map[int32]int32{1060: 5, 1061: 2}, want: 1061},
		{name: "only the lesser one", carry: map[int32]int32{1060: 1}, want: 1060},
		{name: "an empty stack does not count", carry: map[int32]int32{1539: 0, 1060: 1}, want: 1060},
		{name: "not a persona potion", carry: map[int32]int32{57: 100}},
		{name: "used just now", carry: map[int32]int32{1061: 2}, used: map[int32]time.Duration{1061: 0}},
		{name: "another potion used just now", carry: map[int32]int32{1061: 2}, used: map[int32]time.Duration{1539: 5 * time.Second}},
		{name: "still cooling a tick before PotionReuse", carry: map[int32]int32{1061: 2}, used: map[int32]time.Duration{1061: 0}, now: PotionReuse - 1},
		{name: "the cooldown ends at PotionReuse", carry: map[int32]int32{1061: 2}, used: map[int32]time.Duration{1061: 0}, now: PotionReuse, want: 1061},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			obj := int32(100)
			for tpl, n := range tt.carry {
				obj++
				carry(w, obj, tpl, n, false)
			}
			now := t0.Add(cmp.Or(tt.now, 5*time.Second))
			usedAt := func(id int32) (time.Time, bool) {
				d, ok := tt.used[id]
				return t0.Add(d), ok
			}
			a, ok := DrinkPotion(w, potions, usedAt, now)
			if ok != (tt.want != 0) || ok && a.Item() != tt.want || ok && a.Kind() != botclient.ActUseItem {
				t.Errorf("DrinkPotion = item %d kind %v ok %v, want template %d", a.Item(), a.Kind(), ok, tt.want)
			}
		})
	}
}

func TestHealingPotions(t *testing.T) {
	got := HealingPotions()
	if !slices.Equal(got, []int32{1539, 1061, 1060}) {
		t.Fatalf("HealingPotions = %v, want best first: 1539, 1061, 1060", got)
	}
	got[0] = 0
	if HealingPotions()[0] != 1539 {
		t.Error("HealingPotions shares its list with the caller")
	}
}
