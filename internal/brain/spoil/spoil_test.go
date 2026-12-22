package spoil

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	mobID  = int32(0x20000001)
	mob2ID = int32(0x20000002)
	npcID  = int32(20001)
	nuke   = int32(1177)
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("spoil: a test sets no timer") }

// rig is a spoil as the kernel builds it: a world at t0 with the bot standing
// at the origin knowing Spoil, Sweeper and one other skill, and the build
// fact whose kit sweeps with Sweeper.
type rig struct {
	t     testing.TB
	w     *botclient.World
	stand *kit.SitStand
	c     *combat.Combat
	s     *Spoil
}

func newRig(t testing.TB, combatOn bool) *rig { return newNavRig(t, combatOn, nil, botclient.Point{}) }

// newNavRig is newRig with the bot standing at pos on the navigation n (nil
// for none: the walker then plans no route and the bot acts as it would).
func newNavRig(t testing.TB, combatOn bool, n *botclient.Nav, pos botclient.Point) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{
		{ID: botclient.SkillSpoil, Level: 1}, {ID: botclient.SkillSweeper, Level: 1}, {ID: nuke, Level: 1},
	}}, t0)
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: pos, Fast: true}, t0)
	if n != nil {
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
	}
	for _, id := range []int32{mobID, mob2ID} {
		w.Apply(botclient.NPCInfo{ObjectID: id, NPCID: npcID, Attackable: true, Pos: botclient.Point{X: 40}}, t0)
	}
	r := &rig{t: t, w: w, stand: &kit.SitStand{}}
	build := func() facts.Build {
		return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Sweep: botclient.SkillSweeper}}}
	}
	var c *combat.Combat
	if combatOn {
		p := &botclient.Persona{}
		wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Stand: r.stand.Action})
		c = combat.New(combat.Deps{World: w, Persona: p, Build: build, Walker: wk, Stand: r.stand})
	}
	r.c = c
	r.s = New(Deps{World: w, Build: build, Combat: c, Stand: r.stand})
	return r
}

// send is the frame of a cast of skill on id going out at now, the record the
// kernel's sent list makes through combat.
func (r *rig) send(skill, id int32, now time.Time) {
	r.t.Helper()
	r.c.CastSent(castAction(skill, id), now)
}

// answer is the server starting the bot's own cast, as the derived event
// reaches the handlers: combat clears its cast in flight first.
func (r *rig) answer(skill, id int32) {
	r.t.Helper()
	r.c.CastAnswered()
	r.s.OwnCast(facts.OwnCastAnswered{Use: botclient.MagicSkillUse{CasterID: selfID, TargetID: id, SkillID: skill, Level: 1}})
}

func msg(id int32) botclient.SystemMessage { return botclient.SystemMessage{ID: id} }

// state is what the spoil keeps of id: none, or its state.
func (r *rig) state(id int32) state { return r.s.marks[id].state }

// TestSpoilable: a Spoil step casts on a fresh monster nothing is known of and
// on one whose last Spoil was resisted, never on one spoiled.
func TestSpoilable(t *testing.T) {
	r := newRig(t, true)
	r.s.mark(mobID, resisted)
	r.s.mark(mob2ID, mine)
	r.s.mark(3, other)
	for _, tt := range []struct {
		name  string
		id    int32
		fresh bool
		want  bool
	}{
		{"fresh and unknown", 99, true, true},
		{"not fresh and unknown", 99, false, false},
		{"resisted, not fresh", mobID, false, true},
		{"mine", mob2ID, true, false},
		{"another player's", 3, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.s.Spoilable(tt.id, tt.fresh); got != tt.want {
				t.Errorf("Spoilable(%d, %t) = %t, want %t", tt.id, tt.fresh, got, tt.want)
			}
		})
	}
	for id, want := range map[int32]bool{mobID: false, mob2ID: true, 3: true, 99: false} {
		if got := r.s.Spoiled(id); got != want {
			t.Errorf("Spoiled(%d) = %t, want %t", id, got, want)
		}
	}
}

// TestVerdicts: what each server answer to the Spoil cast does, and what it
// does not when another cast went out before it or it was already taken.
func TestVerdicts(t *testing.T) {
	for _, tt := range []struct {
		name string
		// before holds the monster's mark before the cast.
		before state
		// then sends another cast before the verdict.
		then bool
		// other is an own MagicSkillUse of another skill (a potion, a herb, a
		// shot charge: the server shows it as a self-cast) answered between
		// the Spoil cast and its verdict, which does not drop the verdict.
		other bool
		// unanswered leaves the Spoil cast without its MagicSkillUse.
		unanswered bool
		msgs       []int32
		want       state
	}{
		{name: "612 marks it mine", msgs: []int32{msgSpoilSuccess}, want: mine},
		{name: "357 marks another's", msgs: []int32{msgAlreadySpoiled}, want: other},
		{name: "139 marks it resisted", msgs: []int32{msgResisted}, want: resisted},
		{name: "357 keeps mine", before: mine, msgs: []int32{msgAlreadySpoiled}, want: mine},
		{name: "139 keeps mine", before: mine, msgs: []int32{msgResisted}, want: mine},
		{name: "139 keeps another's", before: other, msgs: []int32{msgResisted}, want: other},
		{name: "a message of no verdict", msgs: []int32{msgNotEnoughMP}},
		{name: "a potion drunk before the verdict", other: true, msgs: []int32{msgSpoilSuccess}, want: mine},
		{name: "another cast before the verdict", then: true, msgs: []int32{msgSpoilSuccess}},
		{name: "no answer to the cast", unanswered: true, msgs: []int32{msgSpoilSuccess}},
		{name: "the verdict is taken once", msgs: []int32{msgResisted, msgSpoilSuccess}, want: resisted},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, true)
			if tt.before != 0 {
				r.s.mark(mobID, tt.before)
			}
			r.send(botclient.SkillSpoil, mobID, at(time.Second))
			if !tt.unanswered {
				r.answer(botclient.SkillSpoil, mobID)
			}
			if tt.other {
				r.s.OwnCast(facts.OwnCastAnswered{Use: botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2150, Level: 1}})
			}
			if tt.then {
				r.send(nuke, mobID, at(2*time.Second))
			}
			for _, id := range tt.msgs {
				r.s.Message(msg(id), at(3*time.Second))
			}
			want := tt.want
			if tt.then || tt.unanswered || want == 0 {
				want = tt.before
			}
			if got := r.state(mobID); got != want {
				t.Errorf("mark = %d, want %d", got, want)
			}
		})
	}
}

// TestRespoilAfterResist: a monster whose Spoil was resisted is cast on again,
// and that cast's verdict counts: the verdict is armed by each cast, not by
// its target.
func TestRespoilAfterResist(t *testing.T) {
	r := newRig(t, true)
	r.send(botclient.SkillSpoil, mobID, at(time.Second))
	r.answer(botclient.SkillSpoil, mobID)
	r.s.Message(msg(msgResisted), at(2*time.Second))
	if !r.s.Spoilable(mobID, false) {
		t.Fatal("a resisted Spoil is not cast again")
	}
	r.send(botclient.SkillSpoil, mobID, at(12*time.Second))
	r.answer(botclient.SkillSpoil, mobID)
	r.s.Message(msg(msgSpoilSuccess), at(13*time.Second))
	if got := r.state(mobID); got != mine {
		t.Errorf("mark = %d after the second cast's 612, want mine", got)
	}
}

// TestSweepWindow: the death of a monster the bot spoiled with spoil items
// opens the sweep window of twice its corpse time; any other death forgets the
// mark, and a window that ended is forgotten by the next look.
func TestSweepWindow(t *testing.T) {
	for _, tt := range []struct {
		name      string
		state     state
		sweepable bool
		kept      bool
	}{
		{name: "mine with spoil items", state: mine, sweepable: true, kept: true},
		{name: "mine with none to sweep", state: mine},
		{name: "another's", state: other, sweepable: true},
		{name: "resisted", state: resisted, sweepable: true},
		{name: "unmarked", sweepable: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, true)
			if tt.state != 0 {
				r.s.mark(mobID, tt.state)
			}
			r.s.Died(botclient.Die{ObjectID: mobID, Sweepable: tt.sweepable}, at(time.Second))
			m, ok := r.s.marks[mobID]
			if ok != tt.kept {
				t.Fatalf("mark kept = %t, want %t", ok, tt.kept)
			}
			if !tt.kept {
				return
			}
			// The template is the default corpse time (7s): twice, from the death.
			if want := at(time.Second + 14*time.Second); !m.sweepUntil.Equal(want) {
				t.Errorf("window ends %v, want %v", m.sweepUntil.Sub(t0), want.Sub(t0))
			}
			if id := r.s.target(at(time.Second + 13*time.Second)); id != mobID {
				t.Errorf("target inside the window = %d, want the corpse", id)
			}
			if id := r.s.target(at(time.Second + 14*time.Second)); id != 0 || len(r.s.marks) != 0 {
				t.Errorf("target at the window's end = %d with %d marks, want none", id, len(r.s.marks))
			}
		})
	}
}

// TestTargetOrder: the corpse whose window closes first, the lower object id
// on a tie.
func TestTargetOrder(t *testing.T) {
	s := newRig(t, true).s
	s.marks[5] = mark{state: mine, sweepUntil: at(20 * time.Second)}
	s.marks[4] = mark{state: mine, sweepUntil: at(20 * time.Second)}
	s.marks[6] = mark{state: mine, sweepUntil: at(30 * time.Second)}
	s.marks[7] = mark{state: mine} // alive: no window
	if got := s.target(at(time.Second)); got != 4 {
		t.Errorf("target = %d, want 4 (the tie goes to the lower id)", got)
	}
	delete(s.marks, 4)
	delete(s.marks, 5)
	if got := s.target(at(time.Second)); got != 6 {
		t.Errorf("target = %d, want 6", got)
	}
}

// TestSweepDropped: the bot's own Sweeper cast ends its corpse's sweep, and the
// monster deleted from the world is forgotten.
func TestSweepDropped(t *testing.T) {
	r := newRig(t, true)
	r.s.marks[mobID] = mark{state: mine, sweepUntil: at(time.Minute)}
	r.s.marks[mob2ID] = mark{state: mine, sweepUntil: at(time.Minute)}
	r.answer(botclient.SkillSweeper, mobID)
	if _, ok := r.s.marks[mobID]; ok {
		t.Error("the corpse swept is still marked")
	}
	r.s.Forget(mob2ID)
	if len(r.s.marks) != 0 {
		t.Errorf("%d marks after the monster left, want none", len(r.s.marks))
	}
}

// TestSweeperRefusals: 343 and 683 end the corpse's sweep and the cast in
// flight; a refusal for the cost or the target holds the rule for ten seconds
// while the cast is in flight and not otherwise.
func TestSweeperRefusals(t *testing.T) {
	for _, tt := range []struct {
		name string
		id   int32
		// answered ends the cast in flight before the message.
		answered bool
		kept     bool
		held     bool
		pending  bool
	}{
		{name: "343", id: msgSweepNotSpoiled},
		{name: "683", id: msgSweepNotAllowed},
		{name: "not enough MP", id: msgNotEnoughMP, kept: true, held: true, pending: true},
		{name: "not enough HP", id: msgNotEnoughHP, kept: true, held: true, pending: true},
		{name: "invalid target", id: msgInvalidTarget, kept: true, held: true, pending: true},
		{name: "cannot be used", id: msgCannotBeUsed, kept: true, held: true, pending: true},
		{name: "out of sight", id: msgCantSeeTarget, kept: true, held: true, pending: true},
		{name: "MP with no cast in flight", id: msgNotEnoughMP, answered: true, kept: true},
		{name: "a message of no refusal", id: msgSpoilSuccess, kept: true, pending: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, true)
			r.s.marks[mobID] = mark{state: mine, sweepUntil: at(time.Minute)}
			r.send(botclient.SkillSweeper, mobID, at(time.Second))
			if tt.answered {
				r.c.CastAnswered()
			}
			now := at(2 * time.Second)
			r.s.Message(msg(tt.id), now)
			if _, ok := r.s.marks[mobID]; ok != tt.kept {
				t.Errorf("corpse still marked = %t, want %t", ok, tt.kept)
			}
			if got := now.Before(r.s.held); got != tt.held {
				t.Errorf("rule held = %t, want %t", got, tt.held)
			}
			if got := r.c.CastPending(now); got != tt.pending {
				t.Errorf("cast pending = %t, want %t", got, tt.pending)
			}
			if tt.held && !r.s.held.Equal(now.Add(castRefusedHold)) {
				t.Errorf("held until %v, want %v", r.s.held.Sub(t0), now.Add(castRefusedHold).Sub(t0))
			}
		})
	}
}

// TestSweepRule steps the rule on a corpse in its window: the stand-up, the
// wait, the select, the cast, and the cases it does not match.
func TestSweepRule(t *testing.T) {
	now := at(time.Minute)
	marked := func(r *rig) { r.s.marks[mobID] = mark{state: mine, sweepUntil: now.Add(time.Minute)} }
	for _, tt := range []struct {
		name  string
		setup func(*rig)
		match bool
		kind  botclient.ActionKind
		skill int32
	}{
		{name: "no corpse", setup: func(*rig) {}},
		{name: "a corpse out of its window", setup: func(r *rig) {
			r.s.marks[mobID] = mark{state: mine, sweepUntil: now.Add(-time.Second)}
		}},
		{name: "not selected", setup: marked, match: true, kind: botclient.ActSelect},
		{name: "selected", setup: func(r *rig) { marked(r); r.w.Target = mobID }, match: true, kind: botclient.ActCast, skill: botclient.SkillSweeper},
		{name: "sitting", setup: func(r *rig) { marked(r); r.w.Self.Sitting = true }, match: true, kind: botclient.ActSitStand},
		{name: "waiting for the stand-up", setup: func(r *rig) {
			marked(r)
			r.w.Self.Sitting = true
			r.stand.Sent(now)
		}, match: true, kind: botclient.ActHold},
		{name: "a cast in flight", setup: func(r *rig) {
			marked(r)
			r.w.Target = mobID
			r.send(nuke, mobID, now.Add(-time.Second))
		}, match: true, kind: botclient.ActHold},
		{name: "the skill not ready", setup: func(r *rig) {
			marked(r)
			r.w.Target = mobID
			r.w.HoldSkill(botclient.SkillSweeper, now.Add(time.Second))
		}, match: true, kind: botclient.ActHold},
		{name: "held by a refusal", setup: func(r *rig) { marked(r); r.s.held = now.Add(time.Second) }},
		{name: "combat off", setup: func(r *rig) { marked(r); r.s.combat = nil }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, true)
			tt.setup(r)
			a, ok := r.s.Rule(now)
			if ok != tt.match || ok && (a.Kind() != tt.kind || a.Skill() != tt.skill) {
				t.Fatalf("Rule = kind %d skill %d %t, want kind %d skill %d %t", a.Kind(), a.Skill(), ok, tt.kind, tt.skill, tt.match)
			}
			if tt.kind == botclient.ActSelect && a.Object() != mobID {
				t.Errorf("selected %d, want the corpse", a.Object())
			}
			if tt.kind == botclient.ActCast && a.Object() != mobID {
				t.Errorf("cast on %d, want the corpse", a.Object())
			}
		})
	}
}

// TestSweepSkillUnknown: a kit with no Sweep, or one the bot does not know, or
// a disabled one, never matches.
func TestSweepSkillUnknown(t *testing.T) {
	now := at(time.Minute)
	for _, tt := range []struct {
		name  string
		build func() facts.Build
		off   bool
	}{
		{name: "no Sweep", build: func() facts.Build { return facts.Build{} }},
		{name: "a Sweep unknown", build: func() facts.Build { return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Sweep: 9999}}} }},
		{name: "disabled", off: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, true)
			r.s.marks[mobID] = mark{state: mine, sweepUntil: now.Add(time.Minute)}
			if tt.build != nil {
				r.s.build = tt.build
			}
			if tt.off {
				k := r.w.Skills[botclient.SkillSweeper]
				k.Disabled = true
				r.w.Skills[botclient.SkillSweeper] = k
			}
			if a, ok := r.s.Rule(now); ok {
				t.Errorf("Rule matched with kind %d", a.Kind())
			}
		})
	}
}

// TestNoCombat: with combat off a spoil keeps no verdict and sweeps nothing,
// and its marks still follow the deaths.
func TestNoCombat(t *testing.T) {
	r := newRig(t, false)
	r.s.OwnCast(facts.OwnCastAnswered{Use: botclient.MagicSkillUse{CasterID: selfID, TargetID: mobID, SkillID: botclient.SkillSpoil}})
	r.s.Message(msg(msgSpoilSuccess), at(time.Second))
	if len(r.s.marks) != 0 {
		t.Errorf("%d marks with no cast known, want none", len(r.s.marks))
	}
	r.s.marks[mobID] = mark{state: mine}
	r.s.Died(botclient.Die{ObjectID: mobID, Sweepable: true}, at(time.Second))
	if _, ok := r.s.Rule(at(2 * time.Second)); ok {
		t.Error("the sweep matched with combat off")
	}
}

// TestNilReceivers calls each exported method on a nil receiver: it answers as
// a spoil that is off.
func TestNilReceivers(t *testing.T) {
	var s *Spoil
	if s.Spoilable(mobID, true) || s.Spoiled(mobID) {
		t.Error("a nil Spoil spoils")
	}
	if a, ok := s.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("a nil Spoil swept: %v %t", a.Kind(), ok)
	}
	s.Message(msg(msgSpoilSuccess), t0)
	s.OwnCast(facts.OwnCastAnswered{})
	s.Died(botclient.Die{ObjectID: mobID}, t0)
	s.Forget(mobID)
}

// TestSweepWalksIn checks Sweeper's reach on the synthetic nav (the present
// TestSweepWalksIn): a corpse behind the U's base, its straight line closed, is
// walked to and no cast goes out.
func TestSweepWalksIn(t *testing.T) {
	self, corpse := scenePoint(geotest.UInside, 0, 0), scenePoint(geotest.UBehind, 0, 0)
	r := newNavRig(t, true, testNav(t), self)
	r.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: npcID, Attackable: true, Pos: corpse}, t0)
	r.w.Target = mobID
	now := at(time.Minute)
	r.s.marks[mobID] = mark{state: mine, sweepUntil: now.Add(time.Minute)}
	a, ok := r.s.Rule(now)
	if !ok || a.Kind() != botclient.ActMove || !a.Walk() {
		t.Fatalf("Rule = kind %d walk %v ok %v, want a walk", a.Kind(), a.Walk(), ok)
	}
}
