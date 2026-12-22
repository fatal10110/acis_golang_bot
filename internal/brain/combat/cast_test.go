package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// kitWith is the build fact of a class kit.
func kitWith(k botclient.ClassKit) facts.Build { return facts.Build{Build: botclient.Build{Kit: k}} }

// fought is a rig with one attackable monster in sight, targeted, and the
// skills known.
func fought(t *testing.T, hooks Hooks, skills ...int32) *rig {
	t.Helper()
	r := newRig(t, nil, Point{}, nil, travelMap(), hooks)
	r.mob(mobID, Point{X: 100})
	r.w.Target = mobID
	r.know(skills...)
	return r
}

// ownCast is the bot's MagicSkillUse of skill on id, the server's answer to the
// cast in flight.
func ownCast(skill, id int32, hit time.Duration) botclient.MagicSkillUse {
	return botclient.MagicSkillUse{CasterID: selfID, TargetID: id, SkillID: skill, HitTime: hit}
}

// TestCastOn is the cast action every caster uses: stand up, wait out a cast in
// flight, select, then cast, and the toggle waits for its answer.
func TestCastOn(t *testing.T) {
	r := fought(t, Hooks{}, windStrike)
	now := at(time.Second)
	r.w.Self.Sitting = true
	a := r.c.CastOn(mobID, windStrike, true, now)
	if a.Kind() != botclient.ActSitStand {
		t.Fatalf("sitting: %v, want the stand-up toggle", a.Kind())
	}
	r.send(a, now)
	if got := r.c.CastOn(mobID, windStrike, true, now.Add(time.Second)); got.Kind() != botclient.ActHold {
		t.Errorf("a second toggle within the settle window: %v, want nothing", got.Kind())
	}
	r.stand.Settled() // the kernel's handler of the server's answer
	if got := r.c.CastOn(mobID, windStrike, true, now.Add(time.Second)); got.Kind() != botclient.ActSitStand {
		t.Errorf("after the server's answer: %v, want the toggle again", got.Kind())
	}
	r.w.Self.Sitting = false
	r.w.Target = mob2ID
	if got := r.c.CastOn(mobID, windStrike, true, now); got.Kind() != botclient.ActSelect || got.Object() != mobID {
		t.Errorf("another target: %v on %d, want to select the mob", got.Kind(), got.Object())
	}
	if got := r.c.CastOn(mobID, windStrike, false, now); got.Kind() != botclient.ActCast {
		t.Errorf("select not asked: %v, want the cast", got.Kind())
	}
	r.w.Target = mobID
	cast := r.c.CastOn(mobID, windStrike, true, now)
	if cast.Kind() != botclient.ActCast || cast.Skill() != windStrike || cast.Object() != mobID || cast.Opens() {
		t.Fatalf("selected: kind %v skill %d on %d opens %v, want the cast", cast.Kind(), cast.Skill(), cast.Object(), cast.Opens())
	}
	r.send(cast, now)
	if !r.c.CastPending(now.Add(time.Second)) || r.c.CastPending(now.Add(castTimeout)) {
		t.Error("the cast waits for its MagicSkillUse for castTimeout and no longer")
	}
	if got := r.c.CastOn(mobID, windStrike, true, now.Add(time.Second)); got.Kind() != botclient.ActHold {
		t.Errorf("a cast in flight: %v, want nothing", got.Kind())
	}
	if r.w.SkillReady(windStrike, now.Add(castTimeout-time.Millisecond)) {
		t.Error("the skill is ready before castTimeout: a refused cast would be asked again at once")
	}
	if s, o, when := r.c.LastCast(); s != windStrike || o != mobID || !when.Equal(now) {
		t.Errorf("LastCast = %d %d %v, want the cast sent", s, o, when)
	}
}

// TestOwnCastAnswered: the server's MagicSkillUse answers the cast in flight:
// the wait ends, the target is reachable (its attempts start over), the Once
// record keeps the skill, and a cast long enough to stop the bot stands it
// where the cast came from.
func TestOwnCastAnswered(t *testing.T) {
	p := &botclient.Persona{BlacklistFor: time.Minute, BlacklistAfter: 2}
	r := newRig(t, nil, Point{}, p, travelMap(), Hooks{})
	r.mob(mobID, Point{X: 100})
	r.w.Target = mobID
	r.know(windStrike)
	now := at(time.Second)
	cast := castAction(windStrike, mobID, false, true)
	r.send(cast, now)
	if r.c.OpenedOn() != mobID {
		t.Error("an attack step's cast uses up the opener")
	}
	e := ownCast(windStrike, mobID, time.Second)
	e.CasterPos = Point{X: 40, Y: 5}
	if !r.c.Own(e) || r.c.Own(botclient.MagicSkillUse{CasterID: mobID}) {
		t.Fatal("Own tells the bot's cast from another's")
	}
	later := now.Add(300 * time.Millisecond)
	r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Origin: Point{}, Dest: Point{X: 900}}, now)
	if !r.w.Self.Moving(later) {
		t.Fatal("the bot does not walk before its cast is answered")
	}
	r.c.StandCaster(e)
	if r.w.Self.Moving(later) || r.w.Self.Position(later) != e.CasterPos {
		t.Errorf("after a cast long enough to stop it the bot is at %+v (moving %v), want it standing at %+v", r.w.Self.Position(later), r.w.Self.Moving(later), e.CasterPos)
	}
	r.c.OnceCast(e, later)
	r.c.CastAnswered()
	r.c.Seen(e)
	r.c.CastLanded(e, later)
	if r.c.CastPending(later) {
		t.Error("the cast is still pending after its MagicSkillUse")
	}
	if len(r.c.once.skills) != 1 || r.c.once.target != mobID {
		t.Errorf("once = %+v, want the skill on the mob", r.c.once)
	}
	if r.c.tries[mobID] != 0 {
		t.Errorf("tries = %d, want 0: the cast landed", r.c.tries[mobID])
	}
	// A cast too short to stop the bot, another skill's, and one the bot did not
	// ask for leave its walk alone.
	walking := func(rr *rig) {
		rr.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Origin: Point{}, Dest: Point{X: 900}}, now)
	}
	for _, tt := range []struct {
		name string
		ask  bool
		e    botclient.MagicSkillUse
	}{
		{"short", true, botclient.MagicSkillUse{CasterID: selfID, TargetID: mobID, SkillID: windStrike, HitTime: castStopsFrom - time.Millisecond, CasterPos: Point{X: 40}}},
		{"another skill", true, botclient.MagicSkillUse{CasterID: selfID, TargetID: mobID, SkillID: shortNuke, HitTime: time.Second, CasterPos: Point{X: 40}}},
		{"not asked for", false, botclient.MagicSkillUse{CasterID: selfID, TargetID: mobID, SkillID: windStrike, HitTime: time.Second, CasterPos: Point{X: 40}}},
	} {
		rr := fought(t, Hooks{}, windStrike)
		walking(rr)
		if tt.ask {
			rr.send(cast, now)
		}
		rr.c.StandCaster(tt.e)
		if !rr.w.Self.Moving(later) {
			t.Errorf("%s: the bot was stopped", tt.name)
		}
	}
	// A cast answered after castTimeout is no record: the server may have refused it.
	r2 := fought(t, Hooks{}, windStrike)
	r2.send(cast, now)
	r2.c.OnceCast(e, now.Add(castTimeout))
	if len(r2.c.once.skills) != 0 {
		t.Error("a cast answered after castTimeout counts for Once")
	}
}

// TestCastStepGivesUp: a target that took BlacklistAfter attempts with no swing
// or cast landing is blacklisted for BlacklistFor, and the cast holds.
func TestCastStepGivesUp(t *testing.T) {
	p := &botclient.Persona{BlacklistFor: time.Minute, BlacklistAfter: 2}
	r := newRig(t, nil, Point{}, p, travelMap(), Hooks{})
	r.mob(mobID, Point{X: 100})
	r.know(windStrike)
	now := at(time.Second)
	for range 2 {
		a := r.c.castStep(mobID, windStrike, true, now)
		if a.Kind() != botclient.ActCast {
			t.Fatalf("attempt: %v, want the cast", a.Kind())
		}
		r.send(a, now)
		r.c.CastAnswered()
		now = now.Add(5 * time.Second)
	}
	if a := r.c.castStep(mobID, windStrike, true, now); a.Kind() != botclient.ActHold {
		t.Errorf("after the attempts: %v, want a hold", a.Kind())
	}
	if !r.c.Blacklisted(mobID, now) || r.c.MayFight(mobID, now) {
		t.Error("the target is not blacklisted")
	}
	if r.c.Blacklisted(mobID, now.Add(2*time.Minute)) {
		t.Error("the blacklist outlasts BlacklistFor")
	}
}

// TestMayFight: a monster is fought when it is attackable and alive, a player
// only when flagged under FightFlagged, and the facts of pvp replace the rules.
func TestMayFight(t *testing.T) {
	const player = int32(0x30000001)
	p := &botclient.Persona{BlacklistFor: time.Minute}
	r := newRig(t, nil, Point{}, p, travelMap(), Hooks{})
	r.mob(mobID, Point{X: 100})
	r.w.Apply(botclient.NPCInfo{ObjectID: mob2ID, NPCID: 20001, Attackable: false, Pos: Point{X: 100}}, t0)
	r.w.Apply(botclient.CharInfo{ObjectID: player, Name: "Alden", Pos: Point{X: 100}}, t0)
	now := at(time.Second)
	for _, tt := range []struct {
		name string
		id   int32
		want bool
	}{
		{"a monster", mobID, true}, {"a town NPC", mob2ID, false}, {"a clean player", player, false}, {"nobody", 7, false},
	} {
		if got := r.c.MayFight(tt.id, now); got != tt.want {
			t.Errorf("%s: MayFight = %v, want %v", tt.name, got, tt.want)
		}
	}
	p.PvP.FightFlagged = true
	r.w.Objects[player].PvPFlag = 1
	if !r.c.MayFight(player, now) {
		t.Error("a flagged player under FightFlagged is not fought")
	}
	r.w.Party.Members = map[int32]*botclient.PartyMate{player: {}}
	if r.c.MayFight(player, now) {
		t.Error("a party member is fought")
	}
	r.c.Hooks().Fight = func(id int32, _ *botclient.Object, _ time.Time) bool { return id == mob2ID }
	if r.c.MayFight(mobID, now) || !r.c.MayFight(mob2ID, now) {
		t.Error("the fact of pvp does not replace the rules")
	}
}

// TestAttackers: the attackers the bot may fight, the hardest hitter first.
func TestAttackers(t *testing.T) {
	r := fought(t, Hooks{}, windStrike)
	r.mob(mob2ID, Point{X: 150})
	now := at(time.Second)
	r.w.HitBy(mobID, 10, now)
	r.w.HitBy(mob2ID, 30, now)
	got := r.c.Attackers(now)
	if len(got) != 2 || got[0] != mob2ID || got[1] != mobID {
		t.Errorf("Attackers = %v, want the hardest hitter first", got)
	}
	r.c.Hooks().StandIn = func(id int32, _ time.Time) int32 { return mobID }
	if got := r.c.Attackers(now); len(got) != 1 || got[0] != mobID {
		t.Errorf("Attackers with both standing in for one = %v, want it once", got)
	}
}
