package clan

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls every exported method of a nil Clan with zero arguments: none panics, and
// each answers as a feature that is off.
func TestNilReceivers(t *testing.T) {
	var c *Clan
	v := reflect.ValueOf(c)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Clan panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if c.Hooks() != nil || c.MemberActive() || c.MemberFees() != 0 || c.RecipeScrolls() != nil || c.ShotGrades(craftplanInput()) != nil || c.Errand() != nil {
		t.Error("a nil Clan is on")
	}
	if a, ok := c.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Clan = %+v %v, want no match", a, ok)
	}
	var off Clan
	off.Wire()
	if off.MemberActive() || off.MemberInputs().Active {
		t.Error("a Clan with no world is on")
	}
}
