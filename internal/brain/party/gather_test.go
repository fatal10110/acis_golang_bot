package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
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

// bufferRig is a level 30 bot at x 2000 leading the party of Beth, a fighter, and Cole, a
// level 20 Human Mystic buffer, reported at x; own are the effects on the bot, beth those on
// Beth, all of them lasting an hour.
func bufferRig(t *testing.T, coleClass int32, x int32, own, beth []botclient.Effect) *srig {
	t.Helper()
	r := leaderRig(t, classed(bethID, 1, 0, 0), classed(coleID, 20, coleClass, 0))
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 2000}}, t0)
	hour := mysticBuffs(t)
	if own == nil {
		own = hour
	}
	r.w.Apply(botclient.AbnormalStatusUpdate{Effects: own}, t0)
	r.w.Apply(botclient.PartySpelled{ObjectID: bethID, Effects: beth}, t0)
	r.w.Apply(botclient.PartySpelled{ObjectID: coleID, Effects: hour}, t0)
	r.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: bethID, Pos: Point{X: 2500}}, {ObjectID: coleID, Pos: Point{X: x}}}}, t0)
	return r
}

// mysticBuffs are the effects of every buff a level 20 Human Mystic buffer casts on members,
// lasting an hour.
func mysticBuffs(t *testing.T) []botclient.Effect {
	t.Helper()
	var out []botclient.Effect
	for _, bf := range view.ClassBuffs(10, 20) {
		out = append(out, botclient.Effect{SkillID: bf.Skill, Left: time.Hour})
	}
	if len(out) < 2 {
		t.Fatal("a level 20 Human Mystic puts fewer than two buffs on members")
	}
	return out
}

// TestBufferGatherHold checks the leader at its spot picks no fresh farm target while a
// buffer member is farther than BuffReachRange (1000) from it, or while a buff of a living
// buffer member is due on the party (a member's list stripped by its death, then its town
// restart's walk back), each for at most GatherWait (#949); a member rebuffed frees it at
// once. A buff that never lands ends only its own hold: a later strip holds again.
func TestBufferGatherHold(t *testing.T) {
	type step struct {
		d      time.Duration
		holds  bool
		strip  bool // Beth's list stripped at d
		rebuff bool // Beth rebuffed at d
	}
	hour := func(t *testing.T) []botclient.Effect { return mysticBuffs(t) }
	tests := []struct {
		name  string
		class int32 // Cole's class
		x     int32 // Cole's reported X; the bot stands at 2000
		strip bool  // Beth's list stripped (her death)
		own   func(t *testing.T) []botclient.Effect
		steps []step
	}{
		{name: "a buffer at 1100 holds it 60 s", class: 10, x: 3100, steps: []step{{d: 2 * time.Second, holds: true}, {d: 61 * time.Second, holds: true}, {d: 62 * time.Second}}},
		{name: "a buffer at 900 holds nothing", class: 10, x: 2900, steps: []step{{d: 2 * time.Second}}},
		{name: "a fighter at 1100 holds nothing", class: 0, x: 3100, steps: []step{{d: 2 * time.Second}}},
		{name: "a stripped member holds it until rebuffed", class: 10, x: 2900, strip: true, steps: []step{
			{d: 2 * time.Second, holds: true},
			{d: 3 * time.Second, rebuff: true},
		}},
		{name: "a stripped member never rebuffed holds it 60 s", class: 10, x: 2900, strip: true, steps: []step{
			{d: 2 * time.Second, holds: true}, {d: 61 * time.Second, holds: true}, {d: 62 * time.Second},
		}},
		{name: "the leader's own list empty holds it", class: 10, x: 2900, own: func(*testing.T) []botclient.Effect { return []botclient.Effect{} }, steps: []step{{d: 2 * time.Second, holds: true}}},
		{name: "a buff never landing ends only its own hold", class: 10, x: 2900, own: func(t *testing.T) []botclient.Effect { return hour(t)[1:] }, steps: []step{
			{d: 2 * time.Second, holds: true},
			{d: 61 * time.Second, holds: true},
			{d: 62 * time.Second},
			{d: 63 * time.Second, strip: true, holds: true},
			{d: 122 * time.Second, holds: true},
			{d: 123 * time.Second},
		}},
		{name: "a stripped member with no buffer holds nothing", class: 0, x: 2900, strip: true, steps: []step{{d: 2 * time.Second}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var own []botclient.Effect
			if tt.own != nil {
				own = tt.own(t)
			}
			beth := mysticBuffs(t)
			if tt.strip {
				beth = nil
			}
			r := bufferRig(t, tt.class, tt.x, own, beth)
			for _, s := range tt.steps {
				now := at(s.d)
				if s.strip {
					r.w.Apply(botclient.PartySpelled{ObjectID: bethID}, now)
				}
				if s.rebuff {
					r.w.Apply(botclient.PartySpelled{ObjectID: bethID, Effects: mysticBuffs(t)}, now)
				}
				if got := r.p.Gathering(now); got != s.holds {
					t.Fatalf("at %v: Gathering = %v, want %v", s.d, got, s.holds)
				}
			}
		})
	}
}
