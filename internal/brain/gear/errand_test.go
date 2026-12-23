package gear

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// gradePenalty is the skill the server holds the grade penalty with (botclient's
// gradePenaltySkill).
const gradePenalty = int32(4267)

// used is the object a gear action uses: 0 for none.
func used(a botclient.Action, ok bool) int32 {
	if !ok || a.Kind() != botclient.ActUseItem {
		return 0
	}
	return a.Object()
}

// TestRule holds the errand's decisions: what it wears first, the gates that hold it
// (combat, a trade, no travel map, the persona's switch) and the hooks of the rental.
func TestRule(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		edit  func(r *rig)
		want  int32
	}{
		{name: "a better chest", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)}, want: 2},
		{name: "nothing better", items: []botclient.Item{wear(1, lightTop), carry(2, weakTop)}},
		{name: "the weapon before the armor", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop), carry(3, swordB)}, want: 3},
		{name: "the best of two chests", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop), carry(3, strongTop)}, want: 3},
		{name: "in combat", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)}, edit: func(r *rig) { r.w.Self.InCombat = true }},
		{name: "dead", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)}, edit: func(r *rig) { r.w.Self.Dead = true }},
		{name: "a trade open", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)}, edit: func(r *rig) { r.w.Trade.PartnerID = 5 }},
		{name: "the persona does not equip", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)}, edit: func(r *rig) { r.p.Gear.Equip = false }},
		{name: "no travel map", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)}, edit: func(r *rig) { r.cfg.Travel = nil }},
		{name: "a refused piece", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)}, edit: func(r *rig) { r.g.Refuse(lightTop) }},
		{
			name: "the kept weapon over a shadow one", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)},
			edit: func(r *rig) {
				r.g.d.Hooks.KeptOverShadow = func(*Worn) Item { return Item{ObjectID: 9, TemplateID: swordA} }
			}, want: 9,
		},
		{
			name: "the shadow weapon to wear", items: []botclient.Item{wear(1, weakTop), carry(2, lightTop)},
			edit: func(r *rig) {
				r.g.d.Hooks.KeptOverShadow = func(*Worn) Item { return Item{} }
				r.g.d.Hooks.ShadowToWear = func(*Worn) Item { return Item{ObjectID: 8, TemplateID: shadowSword} }
			}, want: 8,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, tt.items...)
			if tt.edit != nil {
				tt.edit(r)
			}
			a, ok := r.g.Rule(t0)
			if got := used(a, ok); got != tt.want {
				t.Errorf("uses object %d (matched %v), want %d", got, ok, tt.want)
			}
			if tt.want != 0 && (a.Item() == 0 || len(a.Payload()) == 0) {
				t.Errorf("the action has item %d and %d payload bytes, want a UseItem the wire can send", a.Item(), len(a.Payload()))
			}
		})
	}
}

// TestRuleWaits holds the wait for the answer: one UseItem in flight, the piece used
// again once after the first silent timeout and refused after the second, the wait over
// the moment the piece shows equipped.
func TestRuleWaits(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(1, weakTop), carry(2, lightTop))
	a, ok := r.g.Rule(t0)
	if used(a, ok) != 2 || r.g.InFlight() {
		t.Fatalf("first decision uses %d with a wait in flight %v, want 2 and none before it is sent", used(a, ok), r.g.InFlight())
	}
	r.g.Sent(a, t0)
	if !r.g.InFlight() || !r.g.Until().Equal(t0.Add(gearTimeout)) {
		t.Fatalf("after the send: in flight %v until %v, want the wait of %v", r.g.InFlight(), r.g.Until(), gearTimeout)
	}
	if a, ok := r.g.Rule(t0.Add(time.Second)); ok {
		t.Fatalf("decides %v while the UseItem is awaited", a.Kind())
	}
	// The first silent timeout: the piece is used again once.
	a, ok = r.g.Rule(t0.Add(6 * time.Second))
	if used(a, ok) != 2 || r.g.Refused(lightTop) {
		t.Fatalf("after the first timeout uses %d, refused %v, want 2 again and no refusal", used(a, ok), r.g.Refused(lightTop))
	}
	r.g.Sent(a, t0.Add(6*time.Second))
	if a, ok := r.g.Rule(t0.Add(12 * time.Second)); ok || !r.g.Refused(lightTop) {
		t.Fatalf("after the second timeout: matched %v (%v), refused %v, want the piece refused and nothing to use", ok, a.Kind(), r.g.Refused(lightTop))
	}
	if r.g.InFlight() {
		t.Error("a wait is still in flight after the refusal")
	}
}

// TestRuleAnswer holds the end of the wait on the answer: the piece shown equipped ends
// it at once, and a worn bow's arrows are asked of the shop (ArmedBow, off here).
func TestRuleAnswer(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(1, weakTop), carry(2, lightTop))
	a, ok := r.g.Rule(t0)
	r.g.Sent(a, t0)
	if !ok || !r.g.InFlight() {
		t.Fatal("no UseItem in flight")
	}
	chest, old := r.w.Inventory.Items[2], r.w.Inventory.Items[1]
	chest.Equipped, old.Equipped = true, false
	r.w.Inventory.Items[2], r.w.Inventory.Items[1] = chest, old
	if a, ok := r.g.Rule(t0.Add(time.Second)); ok || r.g.InFlight() {
		t.Errorf("the piece is worn: matched %v (%v), in flight %v, want the wait ended and nothing to use", ok, a.Kind(), r.g.InFlight())
	}
	if !r.g.Until().Equal(t0.Add(gearTimeout)) {
		t.Errorf("until = %v, want it left as the send set it (the party's step reads it)", r.g.Until())
	}
}

// TestRulePair holds the pair of rings: with both sides worn the lesser piece is taken off
// first (the server replaces the left one), the new one is worn in the freed side next.
func TestRulePair(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(1, ringLow), wear(2, ringHigh), carry(3, ringBest))
	a, ok := r.g.Rule(t0)
	if used(a, ok) != 1 || r.g.run.room != ringBest {
		t.Fatalf("uses %d with room %d, want the lesser ring 1 taken off for template %d", used(a, ok), r.g.run.room, ringBest)
	}
	r.g.Sent(a, t0)
	lesser := r.w.Inventory.Items[1]
	lesser.Equipped = false
	r.w.Inventory.Items[1] = lesser
	a, ok = r.g.Rule(t0.Add(time.Second))
	if used(a, ok) != 3 || r.g.run.room != 0 {
		t.Fatalf("after the take-off uses %d with room %d, want the best ring 3 worn", used(a, ok), r.g.run.room)
	}
}

// TestRuleOverGrade holds the take-off for the grade penalty: a worn piece of a grade above
// the Expertise level goes while the server holds the penalty, and waits for the item to be
// shown unequipped.
func TestRuleOverGrade(t *testing.T) {
	r := newRig(t, mystic, mysticClass, wear(1, dRobeTop))
	if a, ok := r.g.Rule(t0); ok {
		t.Fatalf("takes off %v with no penalty", a.Kind())
	}
	r.know(gradePenalty, 1)
	a, ok := r.g.Rule(t0)
	if used(a, ok) != 1 || r.g.run.room != dRobeTop {
		t.Fatalf("uses %d with room %d, want the piece taken off for the penalty", used(a, ok), r.g.run.room)
	}
	r.g.Sent(a, t0)
	piece := r.w.Inventory.Items[1]
	piece.Equipped = false
	r.w.Inventory.Items[1] = piece
	if a, ok := r.g.Rule(t0.Add(time.Second)); ok || r.g.InFlight() {
		t.Errorf("after the take-off: matched %v (%v) in flight %v, want the piece left carried (its grade is above the Expertise)", ok, a.Kind(), r.g.InFlight())
	}
}

// TestTakeOffGuard holds the take-off guard exactly as it is (#944, #1444): a piece taken off
// is held back while the stamp holds (class, level, spot, inventory), released and forgotten
// when it changes; the skills the bot learns are not in the stamp. A put-back it holds is
// warned of once per pair.
func TestTakeOffGuard(t *testing.T) {
	var buf bytes.Buffer
	r := newRig(t, fighter, fighterClass, wear(1, weakTop), carry(2, lightTop))
	r.log = slog.New(slog.NewTextHandler(&buf, nil))
	r.rebuild()
	if a, ok := r.g.Rule(t0); used(a, ok) != 2 {
		t.Fatal("does not wear the better chest")
	}
	st := r.g.stamp()
	if !r.g.heldBack(weakTop, st) || r.g.heldBack(lightTop, st) {
		t.Fatal("the piece taken off is not held back, or the one put on is")
	}
	r.know(92195, 1)
	if !r.g.heldBack(weakTop, r.g.stamp()) {
		t.Error("a skill learned freed the guard: the stamp has none (#1444)")
	}
	r.bag(carry(5, swordA))
	if r.g.heldBack(weakTop, r.g.stamp()) {
		t.Error("the guard holds after the inventory changed")
	}
	if _, kept := r.g.run.off[weakTop]; kept {
		t.Error("a released take-off is still recorded")
	}
	r.g.tookOff(&botclient.GearItem{}, &Worn{})
	gi, _ := r.g.gearItem(lightTop)
	w := r.g.worn()
	it := r.w.Inventory.Items[1]
	r.g.warnLoop(it, &gi, &w)
	r.g.warnLoop(it, &gi, &w)
	if n := strings.Count(buf.String(), "gear loop held"); n != 1 {
		t.Errorf("warned %d times of one pair, want once", n)
	}
	// A level change is another stamp.
	r2 := newRig(t, fighter, fighterClass, wear(1, weakTop), carry(2, lightTop))
	r2.g.Rule(t0)
	r2.w.Self.Level++
	if r2.g.heldBack(weakTop, r2.g.stamp()) {
		t.Error("the guard holds after a level")
	}
}

// TestErrand holds the errand as the kernel keeps it: the name, a town errand with no visit,
// active only while a UseItem is awaited, and a drop that touches nothing.
func TestErrand(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(1, weakTop), carry(2, lightTop))
	e := r.g.Errand()
	if e == nil || e.Name() != "gear" || !e.Town() || e.Visits() != nil || e.Active() {
		t.Fatalf("the errand is %v, want gear, a town errand with no visit and idle", e)
	}
	a, _ := r.g.Rule(t0)
	r.g.Sent(a, t0)
	if !e.Active() {
		t.Error("not active while a UseItem is awaited")
	}
	e.Drop()
	if !e.Active() {
		t.Error("a drop ended the wait")
	}
	// A UseItem that is not the errand's (no object) is not its wait.
	r2 := newRig(t, fighter, fighterClass)
	var other botclient.Action
	other.SetKind(botclient.ActUseItem)
	r2.g.Sent(other, t0)
	other.SetKind(botclient.ActMove)
	other.SetObject(4)
	r2.g.Sent(other, t0)
	if r2.g.InFlight() || !r2.g.Until().IsZero() {
		t.Error("a frame that is not a gear UseItem armed the wait")
	}
}

// TestHeldSwing holds how the weapon held swings: a bow is a bow's, a sword and no weapon a
// single hit's.
func TestHeldSwing(t *testing.T) {
	const bow = int32(92291)
	dp := datapackOf()
	dp.Items[bow] = itemOf(bow, "Weapon", "lrhand", "BOW", 0, 100, datapack.Stats{PAtk: 10})
	tests := []struct {
		name  string
		items []botclient.Item
		want  botclient.SwingKind
	}{
		{"no weapon", nil, botclient.SwingKind(0)},
		{"a sword", []botclient.Item{wear(1, swordA)}, botclient.SwingKind(0)},
		{"a bow", []botclient.Item{{ObjectID: 1, TemplateID: bow, Count: 1, BodySlot: part(bigSword), Equipped: true}}, botclient.SwingBow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigDP(t, dp, fighter, fighterClass, tt.items...)
			if got := r.g.HeldSwing(); got != tt.want {
				t.Errorf("HeldSwing = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestNilErrand holds the off answers of the errand's methods.
func TestNilErrand(t *testing.T) {
	var g *Gear
	var a botclient.Action
	a.SetKind(botclient.ActUseItem)
	a.SetObject(7)
	g.Sent(a, t0)
	g.Arrival()
	g.Unlinked(t0)
	g.QueueSetFetch(t0)
	if act, ok := g.Rule(t0); ok || act.Kind() != 0 && act.Kind() != botclient.ActHold {
		t.Error("a nil Gear decides")
	}
	if g.InFlight() || !g.Until().IsZero() || g.Errand() != nil || g.HeldSwing() != 0 {
		t.Error("a nil Gear has an errand in flight, an errand or a swing")
	}
	if g.GearPaid() || g.GearTown() != (Point{}) || g.PaidTowns(&Point{}) != nil {
		t.Error("a nil Gear has a town")
	}
	var w Worn
	if g.PieceScore(&w, &botclient.GearItem{}, Item{}) != 0 || g.BeatsAs(Item{}, botclient.GearItem{}, &w, true) {
		t.Error("a nil Gear scores or beats")
	}
	if gain, value := g.ShotValues(1, 2, 3, 4, 5, 6, true); gain != 5 || value != 6 {
		t.Errorf("a nil Gear changes the shot values to %v, %v", gain, value)
	}
	if _, ok := g.ModelDyes(); ok {
		t.Error("a nil Gear has a model's dyes")
	}
	if _, ok := g.DyeGain(charmodel.Attrs{}, datapack.Henna{}); ok {
		t.Error("a nil Gear values a dye")
	}
}
