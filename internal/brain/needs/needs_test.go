package needs

import (
	"reflect"
	"slices"
	"testing"
)

// rows is a provider's wants of one tier, one per item.
func rows(tier Tier, items ...int32) func() []Want {
	return func() []Want {
		var out []Want
		for _, it := range items {
			out = append(out, Want{Row: Row{Item: it, Count: 1}, Tier: tier})
		}
		return out
	}
}

func items(ws []Want) []int32 {
	var out []int32
	for _, w := range ws {
		out = append(out, w.Item)
	}
	return out
}

// TestWantsOrder holds the order: by tier, then by the provider's layer; a
// provider's rows keep their order and providers on one layer keep their
// registration order. Registration order differs from layer order on
// purpose. The order is not today's order inside a tier (the present brain's
// wants lists deathpenalty before shots before usemeter, though the layer
// order has usemeter first): a reader lane that ports a provider picks its
// layer to hold the frames.
func TestWantsOrder(t *testing.T) {
	multi := func(items ...Want) func() []Want { return func() []Want { return items } }
	tests := []struct {
		name string
		add  []Provider
		want []int32
	}{
		{"none", nil, nil},
		{"empty list adds nothing", []Provider{{Feature: "a", Wants: rows(TierSupplies)}}, nil},
		{"by layer in one tier", []Provider{
			{Feature: "high", Layer: 30, Wants: rows(TierGear, 3)},
			{Feature: "low", Layer: 10, Wants: rows(TierGear, 1)},
			{Feature: "mid", Layer: 20, Wants: rows(TierGear, 2)},
		}, []int32{1, 2, 3}},
		{"by tier before layer", []Provider{
			{Feature: "low", Layer: 1, Wants: rows(TierChain, 5)},
			{Feature: "high", Layer: 40, Wants: rows(TierSupplies, 1)},
		}, []int32{1, 5}},
		{"rows of one provider keep their order", []Provider{
			{Feature: "a", Layer: 5, Wants: rows(TierSupplies, 9, 7, 8)},
			{Feature: "b", Layer: 4, Wants: rows(TierSupplies, 2)},
		}, []int32{2, 9, 7, 8}},
		{"one provider across tiers", []Provider{
			{Feature: "a", Layer: 5, Wants: multi(
				Want{Row: Row{Item: 4}, Tier: TierComfort},
				Want{Row: Row{Item: 1}, Tier: TierSupplies},
				Want{Row: Row{Item: 3}, Tier: TierProject},
				Want{Row: Row{Item: 2}, Tier: TierSupplies},
			)},
			{Feature: "b", Layer: 6, Wants: rows(TierWorkshop, 7)},
		}, []int32{1, 2, 7, 3, 4}},
		{"one layer keeps registration order", []Provider{
			{Feature: "first", Layer: 5, Wants: rows(TierGear, 1)},
			{Feature: "second", Layer: 5, Wants: rows(TierGear, 2)},
		}, []int32{1, 2}},
		{"a provider that only keeps wants nothing", []Provider{
			{Feature: "loot", Layer: 1, Keeps: func(int32) bool { return true }},
			{Feature: "a", Layer: 2, Wants: rows(TierGear, 1)},
		}, []int32{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l List
			for _, p := range tt.add {
				l.Add(p)
			}
			got := items(l.Wants())
			if !slices.Equal(got, tt.want) {
				t.Errorf("order = %v, want %v", got, tt.want)
			}
			if tt.want == nil && l.Wants() != nil {
				t.Error("an empty list answers a slice, want nil")
			}
		})
	}
}

// TestWantsCarryTheAskingFeature holds that a want comes out with every field
// the provider gave and the feature that asked, and that the provider's own
// slice is not written.
func TestWantsCarryTheAskingFeature(t *testing.T) {
	given := []Want{{
		Row: Row{Item: 1234, Count: 7}, Tier: TierGear, Whole: true, Keep: 5000, Most: 300,
		Ingredient: true, Rider: true, Feature: "forged",
	}}
	var l List
	l.Add(Provider{Feature: "dyes", Layer: 3, Wants: func() []Want { return given }})
	got := l.Wants()
	want := given[0]
	want.Feature = "dyes"
	if len(got) != 1 || got[0] != want {
		t.Errorf("wants = %+v, want %+v", got, want)
	}
	if given[0].Feature != "forged" {
		t.Errorf("the provider's slice was written: %+v", given[0])
	}
}

// TestWantsReadAtDecisionTime holds that the list asks the provider when it
// is read, not when it is registered.
func TestWantsReadAtDecisionTime(t *testing.T) {
	var l List
	n := int32(0)
	l.Add(Provider{Feature: "a", Wants: func() []Want {
		return []Want{{Row: Row{Item: n}}}
	}})
	n = 4
	if got := items(l.Wants()); !slices.Equal(got, []int32{4}) {
		t.Errorf("wants = %v, want the state at the read", got)
	}
	n = 9
	if got := items(l.Wants()); !slices.Equal(got, []int32{9}) {
		t.Errorf("wants = %v, want the state at the second read", got)
	}
}

// TestKeeps holds that an item is kept when any provider keeps it, and that a
// nil function and an empty list keep nothing.
func TestKeeps(t *testing.T) {
	keeps := func(ids ...int32) func(int32) bool {
		return func(id int32) bool { return slices.Contains(ids, id) }
	}
	tests := []struct {
		name string
		add  []Provider
		item int32
		want bool
	}{
		{"no provider", nil, 1, false},
		{"one keeps it", []Provider{{Feature: "a", Keeps: keeps(1)}}, 1, true},
		{"none keeps it", []Provider{{Feature: "a", Keeps: keeps(2)}, {Feature: "b", Keeps: keeps(3)}}, 1, false},
		{"the second keeps it", []Provider{{Feature: "a", Keeps: keeps(2)}, {Feature: "b", Keeps: keeps(1)}}, 1, true},
		{"a nil keeps is skipped", []Provider{{Feature: "a", Wants: rows(TierGear, 1)}, {Feature: "b", Keeps: keeps(1)}}, 1, true},
		{"a provider of wants keeps nothing", []Provider{{Feature: "a", Wants: rows(TierGear, 1)}}, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l List
			for _, p := range tt.add {
				l.Add(p)
			}
			if got := l.Keeps(tt.item); got != tt.want {
				t.Errorf("Keeps(%d) = %v, want %v", tt.item, got, tt.want)
			}
		})
	}
}

// TestAddSkipsAProviderWithNothing holds that a provider with neither
// function is not kept.
func TestAddSkipsAProviderWithNothing(t *testing.T) {
	var l List
	l.Add(Provider{Feature: "off"})
	if len(l.providers) != 0 {
		t.Errorf("providers = %d, want none", len(l.providers))
	}
}

// TestNilReceivers calls each exported method of List on a nil receiver, with
// the zero value of every argument: none panics, and the answers are the off
// answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var l *List
	v := reflect.ValueOf(l)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil List panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}
	l.Add(Provider{Feature: "a", Wants: rows(TierGear, 1)})
	if l.Wants() != nil || l.Keeps(1) {
		t.Error("a nil List answers as a list with providers")
	}
}
