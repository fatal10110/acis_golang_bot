package party

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Party on a nil receiver, with the
// zero value of every argument: none panics. The answers a caller reads are the off
// answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var p *Party
	v := reflect.ValueOf(p)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Party panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}

	if a, ok := p.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Party = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := p.ChannelRule(t0); ok || a.Kind() != 0 {
		t.Errorf("ChannelRule of a nil Party = %v %v, want no match", a.Kind(), ok)
	}
	if p.Hooks() != nil || p.ClearSlot() || p.CarryTrip() || p.Call(t0) != "" || p.Stranded() || p.Carried() {
		t.Error("a nil Party has hooks, clears a slot, carries a trip, holds the preset's call or is stranded")
	}
}

// TestZeroPartyIsOff: a Party with no world, persona or configuration answers as a nil
// one does.
func TestZeroPartyIsOff(t *testing.T) {
	p := &Party{}
	p.SetSlot(Command{Kind: botclient.CommandLead})
	p.SlotEvent(botclient.PartySmallWindowAll{}, t0)
	p.LeadEvent(botclient.PartySmallWindowDeleteAll{}, t0)
	p.SpotJoin(botclient.PartySmallWindowAll{}, false)
	if _, ok := p.Rule(t0); ok || p.ClearSlot() || p.CarryTrip() || p.Call(t0) != "" {
		t.Error("a zero Party is not off")
	}
}
