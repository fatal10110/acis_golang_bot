package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
)

// TestPartyBufferEntry holds the entry to its form: the feature PartyBuffer at the
// place partybuffer with the tag partybuffer; on, the rows "combat rebuff" and
// "buff reach", the filter "bufferStays", the handlers "buffLapse" and
// "leaderHit", the plan's wake source and the hooks it sets on combat, rest,
// status, orders and buffs are supplied; off, none of them is.
func TestPartyBufferEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "partybuffer" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeaturePartyBuffer || entry.wire == nil || !slices.Equal(entry.tags, []string{"partybuffer"}) {
		t.Fatalf("the table holds %+v for partybuffer, want the PartyBuffer feature with a wire and the tag partybuffer", entry)
	}
	places := []string{"combat", "spots", "rest", "servitor", "usemeter", "outcome", "buffs", "orders", "status", "partybuffer"}
	set := []botclient.Feature{botclient.FeatureCombat, botclient.FeatureRest, botclient.FeatureBuffs, botclient.FeaturePanelOrders}
	on := placesRig(t, places, append(set, botclient.FeaturePartyBuffer)...)
	pb := peek[*partybuffer.PartyBuffer](on.b, "partybuffer")
	if pb == nil {
		t.Fatal("the persona names partybuffer and the brain holds none")
	}
	for _, row := range []string{"combat rebuff", "buff reach"} {
		if _, ok := on.b.rules.play[row]; !ok {
			t.Errorf("no row %q is supplied", row)
		}
	}
	if _, ok := on.b.rules.filters["bufferStays"]; !ok {
		t.Error("no filter bufferStays is supplied")
	}
	for _, name := range []string{"buffLapse", "leaderHit"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %q is supplied", name)
		}
	}
	if len(on.b.wakes) == 0 {
		t.Error("the assist plan's alarm is no wake source")
	}
	if h := peek[*combat.Combat](on.b, "combat").Hooks(); h.BuffsMembers == nil || h.AssistTarget == nil {
		t.Error("combat's BuffsMembers or AssistTarget is not set by the party buffer")
	}
	if h := peek[*rest.Rest](on.b, "rest").Hooks(); h.BuffsMembers == nil || h.RebuffCost == nil || h.LeaderEngaged == nil {
		t.Error("rest's BuffsMembers, RebuffCost or LeaderEngaged is not set by the party buffer")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h.BuffsMissing == nil || h.BuffsLapsed == nil {
		t.Error("status' BuffsMissing or BuffsLapsed is not set by the party buffer")
	}
	if h := peek[*buffs.Buffs](on.b, "buffs").Hooks(); h.MateAt == nil {
		t.Error("buffs' MateAt is not set by the party buffer")
	}
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h.AssistTarget == nil || h.DropPlans == nil {
		t.Error("the orders' AssistTarget or DropPlans is not set by the party buffer")
	}
	if h := pb.Hooks(); h == nil || h.PartyTrip != nil || h.TownOf != nil {
		t.Error("the party's hooks of the buffer are set with no party")
	}
	if got := on.b.rules.filters["bufferStays"](t0); got != nil {
		t.Errorf("bufferStays = %v with no party's town, want none", got)
	}

	off := placesRig(t, places, set...)
	if peek[*partybuffer.PartyBuffer](off.b, "partybuffer") != nil {
		t.Error("a brain whose set lacks partybuffer holds one")
	}
	for _, row := range []string{"combat rebuff", "buff reach"} {
		if _, ok := off.b.rules.play[row]; ok {
			t.Errorf("the row %q is supplied with the feature off", row)
		}
	}
	if _, ok := off.b.rules.filters["bufferStays"]; ok {
		t.Error("the filter bufferStays is supplied with the feature off")
	}
	for _, name := range []string{"buffLapse", "leaderHit"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %q is supplied with the feature off", name)
		}
	}
	if h := peek[*combat.Combat](off.b, "combat").Hooks(); h.BuffsMembers != nil || h.AssistTarget != nil {
		t.Error("combat's hooks of the party buffer are set with it off")
	}
	if h := peek[*rest.Rest](off.b, "rest").Hooks(); h.BuffsMembers != nil || h.RebuffCost != nil || h.LeaderEngaged != nil {
		t.Error("rest's hooks of the party buffer are set with it off")
	}
	if h := peek[*status.Status](off.b, "status").Hooks(); h.BuffsMissing != nil || h.BuffsLapsed != nil {
		t.Error("status' hooks of the party buffer are set with it off")
	}
	if h := peek[*buffs.Buffs](off.b, "buffs").Hooks(); h.MateAt != nil {
		t.Error("buffs' MateAt is set with the party buffer off")
	}
	if h := peek[*orders.Orders](off.b, "orders").Hooks(); h.AssistTarget != nil || h.DropPlans != nil {
		t.Error("the orders' hooks of the party buffer are set with it off")
	}
}

// TestPartyBufferDropPlans: the orders' DropPlans drops the assist plan a
// leader's hit made, and still runs the hook set before the buffer's wire (the
// party's chain after it).
func TestPartyBufferDropPlans(t *testing.T) {
	var table []featureEntry
	var before int
	for _, e := range features() {
		switch e.place {
		case "combat", "spots", "rest", "servitor", "usemeter", "outcome", "buffs", "orders", "partybuffer":
		case "status":
			// Wired after orders and before the buffer: the hook the buffer finds.
			wire := e.wire
			e.wire = func(b *Brain) {
				wire(b)
				peek[*orders.Orders](b, "orders").Hooks().DropPlans = func() { before++ }
			}
		default:
			continue
		}
		table = append(table, e)
	}
	var cfg botclient.BrainConfig
	for _, f := range []botclient.Feature{botclient.FeatureCombat, botclient.FeatureRest, botclient.FeatureBuffs, botclient.FeaturePanelOrders, botclient.FeaturePartyBuffer} {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.AssistMin, cfg.Persona.AssistMax = time.Second, time.Second
	cfg.AttachLink()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	pb := peek[*partybuffer.PartyBuffer](r.b, "partybuffer")
	hooks := peek[*orders.Orders](r.b, "orders").Hooks()
	if pb == nil || hooks.DropPlans == nil {
		t.Fatal("the brain holds no party buffer or the orders' DropPlans is not set")
	}
	const leader, wolf = int32(0x10000009), int32(0x5001)
	w.Apply(botclient.CharInfo{ObjectID: leader, Name: "Lead", Pos: botclient.Point{X: 100}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: wolf, NPCID: 20001, Attackable: true, Pos: botclient.Point{X: 200}}, t0)
	w.Apply(botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{{ObjectID: leader, Name: "Lead", HP: 100, MaxHP: 100}}}, t0)
	pb.LeaderHit(leader, wolf, t0)
	if pb.Target() == 0 {
		t.Fatal("the leader's hit makes no plan on this rig's world")
	}
	hooks.DropPlans()
	if pb.Target() != 0 || before != 1 {
		t.Fatalf("after DropPlans the plan is on %#x and the earlier hook ran %d times, want none and once", pb.Target(), before)
	}
}

// TestPartyBufferOnErrand: the buffer's stay is held while an errand of the
// kernel's list is under way: a buffer that would stay with its party starts
// none, and once it is on one, the errand finishes.
func TestPartyBufferOnErrand(t *testing.T) {
	places := []string{"combat", "spots", "rest", "servitor", "usemeter", "outcome", "buffs", "orders", "status", "partybuffer"}
	r := placesRig(t, places, botclient.FeatureCombat, botclient.FeatureRest, botclient.FeatureBuffs, botclient.FeaturePanelOrders, botclient.FeaturePartyBuffer)
	b := r.b
	b.cfg.AttachLink()
	b.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
	b.world.Apply(botclient.PartySmallWindowAll{LeaderID: 0x10000009, Members: []botclient.PartyMember{{ObjectID: 0x10000009, Name: "Lead", HP: 100, MaxHP: 100}}}, t0)
	b.built = facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Buffs: []botclient.Buff{{Skill: 1068}}}}}
	peek[*partybuffer.PartyBuffer](b, "partybuffer").Hooks().TownOf = func(botclient.Point) (botclient.Point, bool) { return botclient.Point{}, false }
	if got := b.rules.filters["bufferStays"](t0); got == nil {
		t.Fatal("a buffer of a join party out of town stays with it on no errand: bufferStays holds nothing")
	}
	b.errands = []errand.Errand{&fakeErrand{name: "shop", active: true}}
	if got := b.rules.filters["bufferStays"](t0); got != nil {
		t.Fatalf("bufferStays = %v on an errand under way, want none", got)
	}
}
