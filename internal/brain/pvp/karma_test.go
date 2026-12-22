package pvp

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDiedToPlayer: a death to a player avoids it for avoidAfterDeath in the open
// world; a summon's death is its owner's; none in a duel or for a bot that entered
// dead; an arena death is the arena trip's, whose fifth within the hour ends it.
func TestDiedToPlayer(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		dead  bool
		duel  bool
		avoid string
	}{
		{"a player killed it", func(r *rig) { r.hit(foeID, t0) }, false, false, foeName},
		{"its summon killed it", func(r *rig) { r.summon(summonID, foeName, Point{X: 30}, 1, 0); r.hit(summonID, t0) }, false, false, foeName},
		{"a monster killed it", func(r *rig) { r.mob(mobID, Point{X: 30}); r.hit(mobID, t0) }, false, false, ""},
		{"in a duel", func(r *rig) {
			r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, t0)
			r.hit(foeID, t0)
		}, false, true, ""},
		{"it entered the world dead", func(r *rig) { r.hit(foeID, t0) }, true, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := guardRig(t, zones{})
			r.p.enteredDie = func() bool { return tt.dead }
			tt.setup(r)
			now := at(time.Second)
			r.p.KarmaEvent(botclient.Die{ObjectID: selfID}, now)
			if tt.avoid == "" {
				if r.p.Avoided(foeName, now) {
					t.Error("a player is avoided")
				}
				return
			}
			if !r.p.Avoided(tt.avoid, now.Add(avoidAfterDeath-time.Second)) || r.p.Avoided(tt.avoid, now.Add(avoidAfterDeath)) {
				t.Errorf("%s is not avoided for exactly %v", tt.avoid, avoidAfterDeath)
			}
		})
	}
}

// TestArenaDeaths: the arena deaths of the last hour are counted for the arena
// trip: the first four tell it it died, the fifth ends it; one out of the window
// does not count.
func TestArenaDeaths(t *testing.T) {
	z := zones{arenas: []datapack.Zone{box(-2000, 2000, -2000, 2000)}}
	r := guardRig(t, z)
	var died, ended int
	r.p.hooks.ArenaActive = func() bool { return true }
	r.p.hooks.ArenaDied = func() { died++ }
	r.p.hooks.ArenaEnd = func(time.Time) { ended++ }
	for i := range 4 {
		r.p.KarmaEvent(botclient.Die{ObjectID: selfID}, at(time.Duration(i)*time.Minute))
	}
	if died != 4 || ended != 0 {
		t.Fatalf("after four deaths: died %d ended %d, want 4 and 0", died, ended)
	}
	r.p.KarmaEvent(botclient.Die{ObjectID: selfID}, at(2*time.Hour))
	if died != 5 || ended != 0 {
		t.Fatalf("a fifth death an hour past the others: died %d ended %d, want 5 and 0", died, ended)
	}
	for i := range 4 {
		r.p.KarmaEvent(botclient.Die{ObjectID: selfID}, at(2*time.Hour+time.Duration(i+1)*time.Minute))
	}
	if ended != 1 {
		t.Errorf("five deaths within the hour ended the trip %d times, want 1", ended)
	}
}

// TestPKMode: PK mode's limits are one PK per pkEvery and none at pkCap PK kills;
// its victim is the one the last PK began on, within pkEvery, and a death of it
// ends the PK.
func TestPKMode(t *testing.T) {
	r := guardRig(t, zones{})
	if !r.p.PkAllowedNow(t0) {
		t.Fatal("PK mode is refused before any PK")
	}
	r.p.PkStart(foeID, t0)
	if r.p.PkAllowedNow(at(pkEvery - time.Second)) {
		t.Error("a second PK is allowed within pkEvery")
	}
	if !r.p.PkAllowedNow(at(pkEvery)) {
		t.Error("a PK is refused after pkEvery")
	}
	if r.p.PkVictimID(at(time.Minute)) != foeID || !r.p.pkVictimNow(foeID, at(time.Minute)) || r.p.pkVictimNow(foeID, at(pkEvery)) || r.p.pkVictimNow(0, t0) {
		t.Error("the victim is not the player the PK began on within pkEvery")
	}
	r.w.Self.PKKills = pkCap
	if r.p.PkAllowedNow(at(2 * pkEvery)) {
		t.Error("a PK is allowed at pkCap PK kills")
	}
	r.p.KarmaEvent(botclient.Die{ObjectID: foeID}, at(time.Minute))
	if r.p.PkVictimID(at(time.Minute)) != 0 {
		t.Error("the victim's death left the PK on")
	}
}

// TestPKSteps: a clean player is attacked by force only with direct damage that
// lands no effect.
func TestPKSteps(t *testing.T) {
	r := guardRig(t, zones{})
	rot := []botclient.Step{
		{Skill: deflect, Target: botclient.TargetSelf},
		{Skill: windStrike, Target: botclient.TargetEnemy},
		{Skill: stunSkill, Target: botclient.TargetEnemy},
		{Skill: dotSkill, Target: botclient.TargetEnemy},
		{Skill: 9999, Target: botclient.TargetEnemy},
	}
	var got []int32
	for _, s := range r.p.pkSteps(rot) {
		got = append(got, s.Skill)
	}
	if want := []int32{deflect, windStrike}; !slices.Equal(got, want) {
		t.Errorf("the forced steps are %v, want %v", got, want)
	}
}

// TestKarmaTick: the spots whose walk failed under karma are lifted once karma is
// back to 0, once.
func TestKarmaTick(t *testing.T) {
	r := guardRig(t, zones{})
	var lifted [][]int
	r.p.hooks.KarmaLifted = func(spots []int) { lifted = append(lifted, slices.Clone(spots)) }
	r.p.KarmaWalkFailed(3) // no karma: nothing kept
	r.w.Self.Karma = 5
	r.p.KarmaTick(t0)
	r.p.KarmaWalkFailed(3)
	r.p.KarmaWalkFailed(3)
	r.p.KarmaWalkFailed(7)
	r.p.KarmaTick(at(time.Second))
	if len(lifted) != 0 {
		t.Fatalf("lifted %v under karma", lifted)
	}
	r.w.Self.Karma = 0
	r.p.KarmaTick(at(2 * time.Second))
	r.p.KarmaTick(at(3 * time.Second))
	if len(lifted) != 1 || !slices.Equal(lifted[0], []int{3, 7}) {
		t.Errorf("lifted %v, want [3 7] once", lifted)
	}
}

// TestKarmaTickEndsTheTrip: karma ends an arena trip under way outside its arena.
func TestKarmaTickEndsTheTrip(t *testing.T) {
	z := zones{arenas: []datapack.Zone{box(5000, 6000, 5000, 6000)}}
	r := guardRig(t, z)
	var ended int
	r.p.hooks.ArenaActive = func() bool { return true }
	r.p.hooks.ArenaEnd = func(time.Time) { ended++ }
	r.p.KarmaTick(t0)
	if ended != 0 {
		t.Fatal("a bot with no karma ended the trip")
	}
	r.w.Self.Karma = 1
	r.p.KarmaTick(t0)
	if ended != 1 {
		t.Errorf("a bot with karma outside the arena ended the trip %d times, want 1", ended)
	}
}

// TestKarmaGround: with karma the walker keeps karmaClear from a town polygon,
// but not from the margin the walk starts or ends in; a flee line entering the
// margin is refused, and no karma, no margin or no town is no ground.
func TestKarmaGround(t *testing.T) {
	r := guardRig(t, zones{})
	withSkills(r, datapack.Zones{Towns: []datapack.Zone{box(0, 1000, 0, 1000)}}, nil)
	far, near := Point{X: 3000, Y: 500}, Point{X: 1400, Y: 500}
	if r.p.KarmaArea(far, Point{X: 3000, Y: 2500}) != nil || r.p.KarmaLine(far, near) {
		t.Fatal("a bot with no karma keeps off the town")
	}
	r.w.Self.Karma = 10
	area := r.p.KarmaArea(far, Point{X: 3000, Y: 2500})
	if area == nil || !area(1300, 500) || area(3000, 500) || !area(500, 500) {
		t.Error("the walk's avoid set is not the town and its margin")
	}
	if !r.p.KarmaLine(far, near) || r.p.KarmaLine(far, Point{X: 3000, Y: 2500}) {
		t.Error("a line into the margin is not refused, or one away from it is")
	}
	if got := r.p.KarmaArea(near, Point{X: 500, Y: 500}); got == nil {
		t.Error("no avoid set for a walk starting in a margin")
	} else if got(1300, 500) {
		t.Error("the margin the walk starts in is avoided")
	}
	r.cfg.Travel = nil
	r.p.karma.keep = nil
	if r.p.KarmaArea(far, near) != nil || r.p.KarmaLine(far, near) {
		t.Error("a bot with no travel map has karma ground")
	}
}
