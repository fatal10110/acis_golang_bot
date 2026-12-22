package buffs

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Buffs on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var f *Buffs
	v := reflect.ValueOf(f)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Buffs panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	if a, ok := f.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Buffs = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := f.PotionRule(t0); ok || a.Kind() != 0 {
		t.Errorf("PotionRule of a nil Buffs = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := f.KitRebuff([]botclient.Buff{{Skill: skillSelf}}, t0); ok || a.Kind() != 0 {
		t.Errorf("KitRebuff of a nil Buffs = %v %v, want no match", a.Kind(), ok)
	}
	if row, ok := f.PotionRow(); ok || row.Count != 0 {
		t.Errorf("PotionRow of a nil Buffs = %v %v, want none", row, ok)
	}
	if f.Hooks() != nil || !f.BuffedAt(1, 2).Equal(time.Time{}) {
		t.Error("a nil Buffs has hooks or a cast on record")
	}
	f.Sent(botclient.Action{}, t0)
}

// TestWithoutCombat holds the rows to no match with combat off: neither a cast
// nor the record of the potion drunk could bound them.
func TestWithoutCombat(t *testing.T) {
	r := newRig(t, botclient.ClassKit{Buffs: []botclient.Buff{{Skill: skillSelf}}}, nil, skillSelf)
	r.f.combat = nil
	if a, ok := r.f.Rule(t0); ok {
		t.Errorf("Rule with combat off = %v, want none", a)
	}
	if a, ok := r.f.PotionRule(t0); ok {
		t.Errorf("PotionRule with combat off = %v, want none", a)
	}
}
