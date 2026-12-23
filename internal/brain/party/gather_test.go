package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestGathering checks the leader at its spot holds its next farm target for a bot member
// behind it (#949, docs/parties/spots.md): a living bot member the lead slot names,
// farther than GatherRange and no farther than FarAway, where it is in sight, else where
// the party window last reported it; a member neither in sight nor reported, a dead one,
// one in range, one beyond FarAway and a player hold nothing.
func TestGathering(t *testing.T) {
	pol := (botclient.LeadPolicy{}).WithDefaults()
	behind, ahead, far := int32(pol.GatherRange)+1000, int32(pol.GatherRange), int32(pol.FarAway)+2000
	dead := classed(abelID, 20, 0, 0)
	dead.HP = 0
	sight := func(x int32) func(r *srig) {
		return func(r *srig) {
			r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: x}, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
		}
	}
	for _, tt := range []struct {
		name    string
		members []botclient.PartyMember
		set     func(r *srig)
		holds   bool
	}{
		{name: "a member behind holds it", members: []botclient.PartyMember{classed(abelID, 20, 0, 0)}, set: func(r *srig) { r.report(abelID, Point{X: behind}, t0) }, holds: true},
		{name: "a member in range holds nothing", members: []botclient.PartyMember{classed(abelID, 20, 0, 0)}, set: func(r *srig) { r.report(abelID, Point{X: ahead}, t0) }},
		{name: "a member beyond FarAway holds nothing", members: []botclient.PartyMember{classed(abelID, 20, 0, 0)}, set: func(r *srig) { r.report(abelID, Point{X: far}, t0) }},
		{name: "a dead member holds nothing", members: []botclient.PartyMember{dead}, set: func(r *srig) { r.report(abelID, Point{X: behind}, t0) }},
		{name: "a member not reported holds nothing", members: []botclient.PartyMember{classed(abelID, 20, 0, 0)}},
		{
			name: "a stale report with the member in sight near holds nothing", members: []botclient.PartyMember{classed(abelID, 20, 0, 0)},
			set: func(r *srig) { r.report(abelID, Point{X: behind}, t0); sight(ahead - 200)(r) },
		},
		{name: "a member in sight behind holds it", members: []botclient.PartyMember{classed(abelID, 20, 0, 0)}, set: sight(behind), holds: true},
		{
			name: "a player behind holds nothing", members: []botclient.PartyMember{classed(abelID, 20, 0, 0), classed(talbotID, 20, 0, 0)},
			set: func(r *srig) { r.report(talbotID, Point{X: behind}, t0); r.report(abelID, Point{X: 100}, t0) },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := leaderRig(t, tt.members...)
			if tt.set != nil {
				tt.set(r)
			}
			if got := r.p.Gathering(t0); got != tt.holds {
				t.Fatalf("Gathering = %v, want %v", got, tt.holds)
			}
		})
	}
}

// TestGatheringWait checks the hold ends GatherWait from when it began, that giving the
// spot up (Left) starts the clock afresh, and that the trip's own clock is the one
// GatherHold writes.
func TestGatheringWait(t *testing.T) {
	wait := (botclient.LeadPolicy{}).WithDefaults().GatherWait
	r := leaderRig(t, classed(abelID, 20, 0, 0))
	r.report(abelID, Point{X: 3000}, t0)
	if !r.p.Gathering(t0) || !r.p.Gathering(t0.Add(wait-time.Millisecond)) {
		t.Fatal("the hold ended within GatherWait")
	}
	if r.p.Gathering(t0.Add(wait)) {
		t.Fatal("the hold ran past GatherWait")
	}
	r.p.Left()
	if !r.p.Gathering(t0.Add(wait)) {
		t.Fatal("the hold did not start afresh after the spot was given up")
	}
	var since time.Time
	if !r.p.GatherHold(&since, t0) || !since.Equal(t0) {
		t.Fatalf("GatherHold since %v, want it begun at %v", since, t0)
	}
	if r.p.GatherHold(&since, t0.Add(wait)) {
		t.Fatal("the gatekeeper's hold ran past GatherWait")
	}
	r.report(abelID, Point{X: 100}, t0.Add(wait))
	if r.p.GatherHold(&since, t0.Add(wait)) || !since.IsZero() {
		t.Fatalf("GatherHold with the member in range: since %v, want it cleared", since)
	}
	// follow's hook: the same lag, measured from the place the caller names.
	r.report(abelID, Point{X: 3000}, t0.Add(wait))
	if !r.p.BotsBehind(leadSlot("Abel"), Point{}, t0.Add(wait)) || r.p.BotsBehind(leadSlot("Abel"), Point{X: 3000}, t0.Add(wait)) {
		t.Fatal("BotsBehind: want a member at 3000 behind a leader at the origin and not behind one at 3000")
	}
}
