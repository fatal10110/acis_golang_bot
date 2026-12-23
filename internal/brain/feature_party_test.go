package brain

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/farming"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// everyPlace is the table of every entry the brain has, in the layer order: a brain over it
// plays what the persona names.
func everyPlace() []string {
	var out []string
	for _, e := range features() {
		out = append(out, e.place)
	}
	return out
}

// namesAll is every feature of the table but the ones given.
func namesAll(t *testing.T, but ...botclient.Feature) []botclient.Feature {
	t.Helper()
	var out []botclient.Feature
	for _, e := range features() {
		if e.feature != 0 && !slices.Contains(but, e.feature) {
			out = append(out, e.feature)
		}
	}
	return out
}

// TestPartyEntry holds the entry to its form: the feature Party at the place party with the tag
// party; on, the rows of the play table, the handlers on both sides of World.Apply, the calls and
// the filter before the first rule, the send hooks and the hooks it sets on the packages below are
// supplied; off, none of them is. The rows "fare" and "craftgive" run inside the trade (group 4)
// and are absent on purpose: no set supplies them.
func TestPartyEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "party" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureParty || entry.wire == nil || !slices.Equal(entry.tags, []string{"party"}) {
		t.Fatalf("the table holds %+v for party, want the Party feature with a wire and the tag party", entry)
	}
	on := placesRig(t, everyPlace(), namesAll(t)...)
	if peek[*party.Party](on.b, "party") == nil {
		t.Fatal("the persona names party and the brain holds none")
	}
	rows := []string{"raise", "party", "channel", "assist", "leader", "pull", "follow"}
	for _, row := range rows {
		if _, ok := on.b.rules.play[row]; !ok {
			t.Errorf("no row %q is supplied", row)
		}
	}
	for _, row := range []string{"fare", "craftgive"} {
		if _, ok := on.b.rules.play[row]; ok {
			t.Errorf("the row %q is supplied: it runs inside the trade and stays absent until it lands", row)
		}
	}
	for _, name := range []string{"holdParty", "partyLead", "partyTrip", "slotParty", "spotJoin", "partyEnd", "raiseProposed", "mateHit"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %q is supplied", name)
		}
	}
	for _, name := range []string{"endJoinTrip", "partyStrandTick", "carryTick", "headBackTick", "tripToBotLeader"} {
		if _, ok := on.b.rules.calls[name]; !ok {
			t.Errorf("no call %q is supplied", name)
		}
	}
	if _, ok := on.b.rules.filters["playerTown"]; !ok {
		t.Error("no filter playerTown is supplied")
	}
	for _, name := range []string{"leavePartySent", "runToggleSent", "raiseSent"} {
		if _, ok := on.b.sends.hooks[name]; !ok {
			t.Errorf("no send hook %q is supplied", name)
		}
	}
	if !on.b.sends.hooks["leavePartySent"].reads(botclient.ActAnswerParty) {
		t.Error("the party's hook of a withdrawal does not read the answer to an invitation")
	}
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h.ClearSlot == nil || h.SetSlot == nil || h.Unparty == nil || h.HeardJoin == nil || h.InviteMe == nil || h.DropPlans == nil {
		t.Error("an orders' hook of the party is not set")
	}
	if h := peek[*death.Death](on.b, "death").Hooks(); h.Crew == nil || h.PartyTrip == nil || h.ChaseRecall == nil || h.RecallAfterLeader == nil || h.LeaderReported == nil || h.ClearJoin == nil {
		t.Error("a death's hook of the party is not set")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h.Stranded == nil || h.Carried == nil || h.CarryTrip == nil || h.PartyCall == nil {
		t.Error("a status' hook of the party is not set")
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h.Crew == nil || h.ClaimHunt == nil || h.PartyExpRates == nil || h.MemberDie == nil || h.LogNoCarryTrip == nil || h.Left == nil {
		t.Error("a spots' hook of the party is not set")
	}
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h.GatherHold == nil || h.Regrouping == nil || h.CannotFollow == nil || h.FareHold != nil {
		t.Error("a trip's hook of the party is not set, or the fare hold is: it is the trade's")
	}
	if peek[*farming.Farming](on.b, "farming").Hooks().Gathering == nil || peek[*combat.Combat](on.b, "combat").Hooks().DefendTarget == nil ||
		peek[*training.Training](on.b, "training").Hooks().Held == nil {
		t.Error("farming's Gathering, combat's DefendTarget or training's Held is not set by the party")
	}
	if h := peek[*partybuffer.PartyBuffer](on.b, "partybuffer").Hooks(); h.PartyTrip == nil || h.TownOf == nil {
		t.Error("the party buffer's hooks of the party are not set")
	}
	if len(on.b.visitors) == 0 {
		t.Error("the errand features' visitors were not kept, so the party sets its answers on none")
	}

	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureParty, botclient.FeaturePartyRooms)...)
	if peek[*party.Party](off.b, "party") != nil {
		t.Error("a brain whose set lacks party holds one")
	}
	for _, row := range append(rows, "rooms") {
		if _, ok := off.b.rules.play[row]; ok {
			t.Errorf("the row %q is supplied with the feature off", row)
		}
	}
	for _, name := range []string{"holdParty", "partyLead", "slotParty", "spotJoin", "partyEnd", "mateHit", "room"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %q is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.rules.filters["playerTown"]; ok {
		t.Error("the filter playerTown is supplied with the feature off")
	}
	if h := peek[*orders.Orders](off.b, "orders").Hooks(); h.ClearSlot != nil || h.SetSlot != nil || h.HeardJoin != nil {
		t.Error("the orders' hooks of the party are set with it off")
	}
	if h := peek[*spots.Spots](off.b, "spots").Hooks(); h.Crew != nil {
		t.Error("the spots' hooks of the party are set with it off")
	}
}

// TestPartyChainsWhatWasWired: spots' Left and orders' DropPlans are single functions, so the
// party's wire chains the one wired before it (farming's, the party buffer's) and runs it too.
func TestPartyChainsWhatWasWired(t *testing.T) {
	var drops, lefts int
	var table []featureEntry
	for _, e := range features() {
		switch e.place {
		case "status":
			// Wired after orders and before the party: the hook the party finds.
			wire := e.wire
			e.wire = func(b *Brain) {
				wire(b)
				peek[*orders.Orders](b, "orders").Hooks().DropPlans = func() { drops++ }
			}
		case "farming":
			wire := e.wire
			e.wire = func(b *Brain) {
				wire(b)
				h := peek[*spots.Spots](b, "spots").Hooks()
				prev := h.Left
				h.Left = func() {
					prev()
					lefts++
				}
			}
		}
		table = append(table, e)
	}
	var cfg botclient.BrainConfig
	cfg.AttachLink()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, layered(table))
	peek[*orders.Orders](b, "orders").Hooks().DropPlans()
	peek[*spots.Spots](b, "spots").Hooks().Left()
	if drops != 1 || lefts != 1 {
		t.Fatalf("the earlier DropPlans ran %d times and the earlier Left %d, want once each: the party's wire replaced them", drops, lefts)
	}
}

// TestPartyReachesAVisitorOfALaterEntry: a visitor an entry wired after the party builds
// through Brain.visitor gets the party's answers as it is built (the party's own wire has run
// by then), as one wired before it does: a member of a player's party leaves no NPC out of its
// leader's town to the later errand either.
func TestPartyReachesAVisitorOfALaterEntry(t *testing.T) {
	var before, after *errand.Visitor
	var table []featureEntry
	for _, e := range features() {
		wire := e.wire
		switch e.place {
		case "training":
			e.wire = func(b *Brain) {
				wire(b)
				before = b.visitor(errand.Config{})
			}
		case "partyrooms":
			e.wire = func(b *Brain) {
				wire(b)
				after = b.visitor(errand.Config{})
			}
		}
		table = append(table, e)
	}
	var cfg botclient.BrainConfig
	cfg.AttachLink()
	for _, f := range namesAll(t) {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Follow = botclient.FollowPolicy{MinDist: 50, MaxDist: 300}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, layered(table))
	if before == nil || after == nil {
		t.Fatalf("the visitors were not built: before %v, after %v", before, after)
	}
	const leader = int32(0x10000009)
	if err := b.events([]botclient.Event{
		botclient.CharInfo{ObjectID: leader, Name: "Lead", Pos: botclient.Point{X: 100}},
		botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{{ObjectID: leader, Name: "Lead", HP: 100, MaxHP: 100}}},
	}, t0); err != nil {
		t.Fatal(err)
	}
	away := botclient.Point{X: 5000}
	if before.SpawnWalk(t0)(away) {
		t.Fatal("the visitor wired before the party walks out of its leader's town: the party is not in a player's party in this rig")
	}
	if after.SpawnWalk(t0)(away) {
		t.Error("the visitor wired after the party walks to a spawn out of its leader's town: the party's answers did not reach it")
	}
}

// TestPartyHoldsTheMembershipBeforeApply: the record the kernel resets for each event holds the
// bot's party membership as it stood before World.Apply, which "partyEnd" and "spotJoin" read
// after it (docs/brain-orders.md, TestSpecOrderSpotJoinAfterApply).
func TestPartyHoldsTheMembershipBeforeApply(t *testing.T) {
	r := placesRig(t, everyPlace(), namesAll(t)...)
	b := r.b
	const leader = int32(0x10000009)
	b.world.Apply(botclient.CharInfo{ObjectID: leader, Name: "Lead", Pos: botclient.Point{X: 100}}, t0)
	b.world.Apply(botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{{ObjectID: leader, Name: "Lead", HP: 100, MaxHP: 100}}}, t0)
	if err := b.events([]botclient.Event{botclient.PartySmallWindowDeleteAll{}}, t0); err != nil {
		t.Fatal(err)
	}
	if !b.rec.InParty || !b.rec.Member {
		t.Fatalf("the membership captured before the event is in a party %v, member %v, want both", b.rec.InParty, b.rec.Member)
	}
	if b.world.Party.In() {
		t.Error("the party's deletion did not end it after Apply")
	}
	if _, armed := peek[*party.Party](b, "party").StrandDue(); !armed {
		t.Error("partyEnd did not arm the head back: it read the membership after the world had applied the event")
	}
}

// TestNoFeatureBuildsAVisitorApart: the party sets its answers on every errand visitor the
// features build, and only the ones built through Brain.visitor are its: a feature file that
// calls errand.NewVisitor itself leaves its errand out of the party's town leash. The Newbie
// Guide's is built apart on purpose (it is picked by its own loop).
func TestNoFeatureBuildsAVisitorApart(t *testing.T) {
	files, err := filepath.Glob("feature_*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "feature_newbie.go" || f == "feature_party.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "errand.NewVisitor(") {
			t.Errorf("%s builds a visitor with errand.NewVisitor: use b.visitor, so the party's answers reach it", f)
		}
	}
}
