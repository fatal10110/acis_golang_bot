package partybuffer

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of PartyBuffer on a nil receiver,
// with the zero value of every argument: none panics. The answers a caller reads
// are the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var f *PartyBuffer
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
					t.Errorf("%s on a nil PartyBuffer panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	if a, ok := f.CombatRebuff(t0); ok || a.Kind() != 0 {
		t.Errorf("CombatRebuff of a nil PartyBuffer = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := f.BuffReach(t0); ok || a.Kind() != 0 {
		t.Errorf("BuffReach of a nil PartyBuffer = %v %v, want no match", a.Kind(), ok)
	}
	if mp, ok := f.RebuffCost(kitBuffs(), t0); mp != 0 || ok {
		t.Errorf("RebuffCost of a nil PartyBuffer = %d %v, want 0 false", mp, ok)
	}
	if f.Hooks() != nil || f.BuffsMembers() || f.Stays(t0) || f.LeaderEngaged(t0) || f.AssistTarget(t0) != 0 || f.Target() != 0 {
		t.Error("a nil PartyBuffer has hooks, a stay, a buffer's kit or an assist")
	}
	if f.BuffsMissing(t0) != nil || f.BuffsLapsed(t0) != 0 || f.SlotBuffsDue(botclient.Command{}, t0) != nil {
		t.Error("a nil PartyBuffer reports a missing, lapsed or due buff")
	}
	since := map[Key]time.Time{}
	if f.BuffHold([]Key{{1, 2}}, &since, t0) {
		t.Error("a nil PartyBuffer holds the party's pulls")
	}
	if _, _, ok := f.MateAt(abelID, t0); ok {
		t.Error("a nil PartyBuffer knows where a member is")
	}
	if due, armed := f.Due(); armed || !due.IsZero() || !f.Seen().IsZero() {
		t.Error("a nil PartyBuffer has an alarm armed")
	}
	f.Drop()
	f.Spend(t0)
}
