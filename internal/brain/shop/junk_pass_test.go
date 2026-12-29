package shop

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestJunkReadsOncePerPass holds that one pass over the bag asks for the weapon
// worn next, whose arrows it keeps, and for the use meter's supplies once, however
// many stacks it looks at, and that the next pass asks again: what changed in
// between is seen.
func TestJunkReadsOncePerPass(t *testing.T) {
	var shadow, extra int
	var next botclient.Item
	supply := map[int32]int32{}
	r := newRig(t, func(p *botclient.Persona) {
		p.Supply.Extra = func(*botclient.World) map[int32]int32 { extra++; return supply }
	})
	r.s.Hooks().ShadowNext = func() botclient.Item { shadow++; return next }
	bag := []botclient.Item{adena(100), stack(arrow, 50)}
	for i := range int32(20) {
		bag = append(bag, stack(9000+i, 1))
	}
	r.bag(bag...)
	ore := stack(9003, 1)
	for pass, tt := range []struct {
		name    string
		change  func()
		kept    int32
		notKept int32
	}{
		{name: "nothing next, no supply", change: func() {}, notKept: arrow},
		{name: "a bow worn next", change: func() { next = stack(bow, 1) }, kept: arrow, notKept: ore.TemplateID},
		{name: "a supply", change: func() { supply[ore.TemplateID] = 5 }, kept: ore.TemplateID, notKept: 9004},
		{name: "both gone", change: func() { next = botclient.Item{}; delete(supply, ore.TemplateID) }, notKept: ore.TemplateID},
	} {
		tt.change()
		shadow, extra = 0, 0
		junk := r.s.Junk()
		if shadow != 1 || extra != 1 {
			t.Errorf("pass %d, %s: the weapon worn next was read %d times and the supplies %d, want once each", pass, tt.name, shadow, extra)
		}
		if _, ok := junk[stack(tt.kept, 1).ObjectID]; tt.kept != 0 && ok {
			t.Errorf("pass %d, %s: %d is junk, want it kept", pass, tt.name, tt.kept)
		}
		if _, ok := junk[stack(tt.notKept, 1).ObjectID]; !ok {
			t.Errorf("pass %d, %s: %d is kept, want junk", pass, tt.name, tt.notKept)
		}
	}
	// One question reads for itself: Keeps and Uses of one template see the change too.
	supply[ore.TemplateID] = 5
	if !r.s.Uses(ore.TemplateID) || !r.s.Keeps(ore.TemplateID) || !r.s.KeepsItem(ore) {
		t.Error("Uses, Keeps and KeepsItem of a supply, want all kept")
	}
}
