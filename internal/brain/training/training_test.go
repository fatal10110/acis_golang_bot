package training

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

var (
	heal1  = botclient.AcquirableSkill{ID: skillHeal, Level: 1, Cost: 160}
	heal2  = botclient.AcquirableSkill{ID: skillHeal, Level: 2, Cost: 160}
	might1 = botclient.AcquirableSkill{ID: skillMight, Level: 1, Cost: 470}
	// anti is offered and not wanted by the kit.
	anti = botclient.AcquirableSkill{ID: 146, Level: 1, Cost: 240}
)

// TestVisit plays a visit of a level 15 mystic with SP for Heal only: select,
// talk, the page's skill list link, the cost of the first wanted skill, its learn
// and, once the list comes back, the next skill the SP does not cover, which ends
// the visit due again at that SP.
func TestVisit(t *testing.T) {
	r, now := atList(t, 200, anti, might1, heal1)
	if a := r.want(now, botclient.ActSkillInfo); string(a.Payload()) != string(infoReq(skillHeal, 1)) {
		t.Fatalf("cost request % x, want Heal 1", a.Payload())
	}
	if a, ok := r.rule(now.Add(time.Second)); !ok || a.Kind() != 0 && a.Kind() != botclient.ActHold {
		t.Errorf("waiting for the answer: %v %v, want no frame and the rule held", a.Kind(), ok)
	}
	r.event(botclient.AcquireSkillInfo{ID: skillHeal, Level: 1, Cost: 160}, now.Add(time.Second))
	if a := r.want(now.Add(time.Second), botclient.ActLearnSkill); string(a.Payload()) != string(learnReq(skillHeal, 1)) {
		t.Fatalf("learn request % x, want Heal 1", a.Payload())
	}
	// The server learned it: SP spent, the list again with Might only.
	r.world.Self.SP = 40
	r.world.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: skillHeal, Level: 1}}}, now.Add(2*time.Second))
	r.event(botclient.AcquireSkillList{Skills: []botclient.AcquirableSkill{anti, might1, heal2}}, now.Add(2*time.Second))
	r.none(now.Add(2 * time.Second))
	if r.tr.Active() || r.tr.doneLevel != 15 || r.tr.needSP != 160 {
		t.Errorf("after the visit: active %v doneLevel %d needSP %d, want over, 15 and Heal 2's 160", r.tr.Active(), r.tr.doneLevel, r.tr.needSP)
	}
}

// TestDueAgain holds when a finished visit is due again: not before the SP of the
// cheapest skill it could not afford, at the next level at once, and after a
// class change or a spellbook bought.
func TestDueAgain(t *testing.T) {
	for _, tt := range []struct {
		name string
		prep func(r *rig)
		want bool
	}{
		{"same level, SP short", func(r *rig) { r.world.Self.SP = 100 }, false},
		{"SP reaches the cheapest skipped", func(r *rig) { r.world.Self.SP = 160 }, true},
		{"next level", func(r *rig) { r.world.Self.Level = 16 }, true},
		{"class changed", func(r *rig) { r.tr.ClassChanged() }, true},
		{"book bought", func(r *rig) { r.tr.BooksBought() }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, now := atList(t, 100, heal1, might1)
			r.none(now) // both cost more than the 100 SP: the visit ends at once
			if r.tr.Active() || r.tr.needSP != 160 {
				t.Fatalf("the visit is not over: active %v needSP %d", r.tr.Active(), r.tr.needSP)
			}
			tt.prep(r)
			a, ok := r.rule(now.Add(time.Minute))
			if got := ok && a.Kind() != 0; got != tt.want {
				t.Errorf("due again = %v (%v), want %v", got, a.Kind(), tt.want)
			}
		})
	}
}

// TestSpellbook holds that a skill whose learn needs a spellbook the bot lacks is
// skipped for the visit, and that a book bought while the visit runs makes it end
// due again.
func TestSpellbook(t *testing.T) {
	r, now := atList(t, 500, heal1)
	r.want(now, botclient.ActSkillInfo)
	r.tr.BooksBought() // the book arrived while the visit runs
	r.event(botclient.AcquireSkillInfo{ID: skillHeal, Level: 1, Cost: 160, Requirements: []botclient.SkillRequirement{{Type: spellbookRequirement, ItemID: healBook, Count: 1}}}, now)
	r.none(now)
	if r.tr.Active() || r.tr.doneLevel != 0 {
		t.Errorf("after the visit: active %v doneLevel %d, want over and due again", r.tr.Active(), r.tr.doneLevel)
	}
}

// TestUnansweredTalksAgain holds that a bypass the server refused in silence is
// given up on after errand.ReplyWait, and the visit talks again.
func TestUnansweredTalksAgain(t *testing.T) {
	r := newRig(t, 200)
	r.want(t0, botclient.ActSelect)
	r.world.Apply(botclient.MyTargetSelected{ObjectID: trainerObj}, t0)
	r.want(t0, botclient.ActTalk)
	r.page(t0)
	r.want(t0, botclient.ActBypass)
	if a, ok := r.rule(t0.Add(errand.ReplyWait - time.Second)); !ok || a.Kind() != 0 && a.Kind() != botclient.ActHold {
		t.Errorf("before the wait is over: %v %v, want the rule held", a.Kind(), ok)
	}
	if a := r.want(t0.Add(errand.ReplyWait), botclient.ActTalk); a.Object() != trainerObj {
		t.Errorf("talk on object %d, want the trainer", a.Object())
	}
}

// TestNoSkillPage holds that a page with no skill list link ends the visit and
// leaves that trainer alone for errand.ShunFor.
func TestNoSkillPage(t *testing.T) {
	r := newRig(t, 200)
	r.want(t0, botclient.ActSelect)
	r.world.Apply(botclient.MyTargetSelected{ObjectID: trainerObj}, t0)
	r.want(t0, botclient.ActTalk)
	r.event(botclient.NpcHtmlMessage{ObjectID: trainerObj, HTML: `<html><body>I cannot teach you.</body></html>`}, t0)
	if r.tr.Active() {
		t.Fatal("the visit goes on past a page with no link")
	}
	r.none(t0.Add(time.Minute))
	if !r.tr.shunned.Held(trainerObj, t0.Add(errand.ShunFor-time.Second)) || r.tr.shunned.Held(trainerObj, t0.Add(errand.ShunFor)) {
		t.Error("the trainer is not shunned for exactly errand.ShunFor")
	}
}

// TestGivesUpAtTheBound holds that a visit that runs errandFor from its start
// gives up until the next level, recording it.
func TestGivesUpAtTheBound(t *testing.T) {
	r := newRig(t, 200)
	r.want(t0, botclient.ActSelect)
	// The trainer never answers; the visit keeps clicking until the bound.
	r.none(t0.Add(errandFor))
	if r.tr.Active() || r.tr.doneLevel != 15 || r.tr.needSP != 0 {
		t.Errorf("after the bound: active %v doneLevel %d needSP %d, want over for this level", r.tr.Active(), r.tr.doneLevel, r.tr.needSP)
	}
	r.none(t0.Add(errandFor + time.Hour))
	r.world.Self.Level = 16
	if a, ok := r.rule(t0.Add(errandFor + time.Hour)); !ok || a.Kind() == 0 {
		t.Error("no visit at the next level")
	}
}

// TestHeldDropsTheErrand holds that the party's hook ends a visit under way and
// starts none, and that with it off (nil) the answer is false.
func TestHeldDropsTheErrand(t *testing.T) {
	r := newRig(t, 200)
	r.want(t0, botclient.ActSelect)
	r.held = true
	r.none(t0.Add(time.Second))
	if r.tr.Active() {
		t.Error("a held visit goes on")
	}
	r.held = false
	r.want(t0.Add(2*time.Second), botclient.ActSelect)
	r.tr.Hooks().Held = nil
	if r.tr.held() {
		t.Error("an unset hook holds")
	}
}

// TestErrand holds the errand the kernel's list reads: named "train", a town
// errand, active while a visit to a trainer runs, its two visits, and Drop ending
// them without a shun.
func TestErrand(t *testing.T) {
	r := newRig(t, 200)
	e := r.tr.Errand()
	if e.Name() != "train" || !e.Town() || e.Active() || len(e.Visits()) != 2 {
		t.Fatalf("errand = %q town %v active %v visits %d", e.Name(), e.Town(), e.Active(), len(e.Visits()))
	}
	r.want(t0, botclient.ActSelect)
	if !e.Active() || !e.Visits()[0].Active() || e.Visits()[1].Active() {
		t.Errorf("under way: active %v, visit %v walk %v", e.Active(), e.Visits()[0].Active(), e.Visits()[1].Active())
	}
	e.Drop()
	if e.Active() || r.tr.shunned.Held(trainerObj, t0) {
		t.Error("Drop left the visit or shunned the trainer")
	}
	// Dropped, it starts over.
	r.want(t0.Add(time.Second), botclient.ActSelect)
}

// TestSentOfOtherNPCs holds that a click or link on another NPC is not the
// trainer visit's.
func TestSentOfOtherNPCs(t *testing.T) {
	r := newRig(t, 200)
	r.want(t0, botclient.ActSelect)
	var other Action
	other.SetKind(botclient.ActBypass)
	other.SetObject(trainerObj + 1)
	r.tr.Sent(other, t0)
	if !r.tr.waitUntil.IsZero() {
		t.Error("a bypass on another NPC awaits an answer")
	}
	other.SetObject(trainerObj)
	r.tr.Sent(other, t0)
	if r.tr.waitUntil != t0.Add(errand.ReplyWait) {
		t.Errorf("waitUntil = %v, want the reply wait", r.tr.waitUntil)
	}
}

// TestNoHopWithoutTrip holds that a walk that ended unreachable plans no hop when
// the gatekeeper trip is off, and that only the trip's own teleport lands one.
func TestNoHopWithoutTrip(t *testing.T) {
	r := newRig(t, 200)
	if r.tr.hopWanted(t0) || r.tr.hop.phase != hopNone {
		t.Error("a hop is planned with no trip")
	}
	r.tr.hop.phase = hopOut
	r.tr.Teleported(false)
	if r.tr.hop.landed {
		t.Error("a teleport of another cause landed the hop")
	}
	r.tr.Teleported(true)
	if !r.tr.hop.landed {
		t.Error("the trip's teleport did not land the hop")
	}
	// The next decision takes the landing: the errand goes on from there.
	r.tr.Rule(t0)
	if r.tr.hop.phase != hopAway || r.tr.hop.landed {
		t.Errorf("hop = phase %d landed %v, want away and the landing taken", r.tr.hop.phase, r.tr.hop.landed)
	}
}

// TestRouteMemo holds the hop's planner searches: one decision runs at most the
// searches it was given, an answer is kept for the next decision, and a search the
// decision had no room for is no answer (capped is set).
func TestRouteMemo(t *testing.T) {
	r := newRig(t, 200)
	h := &r.tr.hop
	runs := 0
	ask := func() (Point, bool) { runs++; return Point{X: 1}, true }
	a, b := hopPair{to: Point{X: 1}}, hopPair{to: Point{X: 2}}
	h.left = 1
	if _, ok := r.tr.route(a, ask); !ok || runs != 1 {
		t.Fatalf("first search: ok %v runs %d", ok, runs)
	}
	if _, ok := r.tr.route(b, ask); ok || runs != 1 || !h.capped {
		t.Errorf("a search over the limit: ok %v runs %d capped %v, want none run and capped", ok, runs, h.capped)
	}
	if _, ok := r.tr.route(a, ask); !ok || runs != 1 {
		t.Errorf("a kept answer ran the search again: runs %d", runs)
	}
	if _, ok := h.walks[b]; ok {
		t.Error("a search that did not run was kept")
	}
}
