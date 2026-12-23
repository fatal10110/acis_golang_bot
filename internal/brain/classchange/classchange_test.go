package classchange

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestStart holds when a visit is due: the build's next profession at the level
// its tier names (20 from a base class, 40 from a first profession, 76 after),
// noblesse by the hook, and neither with no entry in the build.
func TestStart(t *testing.T) {
	build := map[int32]int32{classMystic: classCleric, classCleric: classBishop}
	tests := []struct {
		name  string
		class int32
		level int32
		prof  map[int32]int32
		noble bool
		want  bool
	}{
		{name: "base class below 20", class: classMystic, level: 19, prof: build},
		{name: "base class at 20", class: classMystic, level: 20, prof: build, want: true},
		{name: "first profession below 40", class: classCleric, level: 39, prof: build},
		{name: "first profession at 40", class: classCleric, level: 40, prof: build, want: true},
		{name: "second profession, none after", class: classBishop, level: 80, prof: build},
		{name: "no build entry", class: classFighter, level: 30, prof: build},
		{name: "no professions at all", class: classMystic, level: 30},
		{name: "noblesse due, no profession", class: classBishop, level: 76, prof: build, noble: true, want: true},
		{name: "noblesse due at level 1", class: classMystic, level: 1, prof: build, noble: true, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, tc.class, tc.level, tc.prof)
			if tc.noble {
				r.c.Hooks().NobleDue = func() bool { return true }
			}
			if got := r.c.start(t0); got != tc.want || r.c.Active() != tc.want {
				t.Errorf("start = %v, active %v, want %v", got, r.c.Active(), tc.want)
			}
		})
	}
}

// TestStartNeedsAMaster holds that no master in sight or in the travel map
// starts no visit.
func TestStartNeedsAMaster(t *testing.T) {
	r := newRig(t, classMystic, 20, map[int32]int32{classMystic: classCleric})
	r.world.Apply(botclient.DeleteObject{ObjectID: masterObj}, t0)
	if r.c.start(t0) || r.c.Active() {
		t.Error("a visit started with no master")
	}
}

// TestTransfer plays a visit through: the click and the talk, the tier's menu
// asked of the first page, the build's profession asked of the menu, and the new
// class in UserInfo, which ends the visit and tells the kernel once.
func TestTransfer(t *testing.T) {
	r, now := atPage(t, classMystic, 20, map[int32]int32{classMystic: classCleric})
	r.page(now, "1stClass", "2ndClass", "3rdClass", "become_noble", "learn_skills")
	a, ok := r.rule(now)
	if !ok || a.Kind() != botclient.ActBypass || a.Object() != masterObj || !r.c.asked || !r.c.menu {
		t.Fatalf("first page: %v of %d %v, asked %v, menu %v, want the menu's bypass", a.Kind(), a.Object(), ok, r.c.asked, r.c.menu)
	}
	if a, ok = r.rule(now.Add(time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("while the menu is awaited: %v %v, want a held decision", a.Kind(), ok)
	}
	r.page(now, "change_class 15", "change_class 16")
	a, ok = r.rule(now)
	if !ok || a.Kind() != botclient.ActBypass || !r.c.asked {
		t.Fatalf("menu page: %v %v, want the profession's bypass", a.Kind(), ok)
	}
	if len(r.changed) != 0 {
		t.Fatal("the kernel was told of a change before the class changed")
	}
	r.world.Self.ClassID = classCleric
	r.rule(now.Add(time.Second))
	if len(r.changed) != 1 || !r.changed[0].Equal(now.Add(time.Second)) {
		t.Errorf("changed = %v, want one tell at the decision's time", r.changed)
	}
	if r.c.Active() || r.c.asked || r.c.menu {
		t.Errorf("after the change: active %v, asked %v, menu %v, want a clean errand", r.c.Active(), r.c.asked, r.c.menu)
	}
	r.rule(now.Add(2 * time.Second))
	if len(r.changed) != 1 {
		t.Errorf("changed = %d tells, want one", len(r.changed))
	}
}

// TestBackOff holds the ends of a visit that changed nothing: a page with neither
// link, a bypass unanswered within the reply wait, each leaving the masters alone
// for RetryAfter at the class it was taken at; a new class ends the wait.
func TestBackOff(t *testing.T) {
	prof := map[int32]int32{classMystic: classCleric, classCleric: classBishop}
	t.Run("a page with neither link", func(t *testing.T) {
		r, now := atPage(t, classMystic, 20, prof)
		r.page(now, "learn_skills")
		if a, ok := r.rule(now); ok || a.Kind() != 0 || r.c.Active() {
			t.Fatalf("on a page with no link: %v %v active %v, want the visit over", a.Kind(), ok, r.c.Active())
		}
		if _, ok := r.rule(now.Add(9 * time.Minute)); ok {
			t.Error("a visit within RetryAfter")
		}
		if _, ok := r.rule(now.Add(10 * time.Minute)); !ok {
			t.Error("no visit after RetryAfter")
		}
	})
	t.Run("unanswered", func(t *testing.T) {
		r, now := atPage(t, classMystic, 20, prof)
		r.page(now, "1stClass")
		r.rule(now)
		if a, ok := r.rule(now.Add(errand.ReplyWait - time.Second)); !ok || a.Kind() != 0 {
			t.Fatalf("within the reply wait: %v %v, want a held decision", a.Kind(), ok)
		}
		at := now.Add(errand.ReplyWait)
		if a, ok := r.rule(at); ok || r.c.Active() {
			t.Fatalf("past the reply wait: %v %v active %v, want the visit over", a.Kind(), ok, r.c.Active())
		}
		if _, ok := r.rule(at.Add(time.Minute)); ok {
			t.Error("a visit within RetryAfter")
		}
	})
	t.Run("a new class ends the wait", func(t *testing.T) {
		r, now := atPage(t, classMystic, 20, prof)
		r.page(now, "learn_skills")
		r.rule(now)
		r.world.Self.ClassID, r.world.Self.Level = classCleric, 40
		if a, ok := r.rule(now.Add(time.Second)); !ok || a.Kind() == 0 {
			t.Errorf("at the new class: %v %v, want the next visit at once", a.Kind(), ok)
		}
	})
}

// TestNoble holds noblesse: with the hook on, its link before the profession's,
// the flags it sets at the send, the page that answers it, and the hook off.
func TestNoble(t *testing.T) {
	prof := map[int32]int32{classMystic: classCleric}
	t.Run("hook off asks the profession", func(t *testing.T) {
		r, now := atPage(t, classMystic, 20, prof)
		r.page(now, "1stClass", "become_noble")
		a, _ := r.rule(now)
		if string(a.Payload()) == "" || r.c.nobleAsked || r.c.nobling {
			t.Fatalf("noble asked with the hook off")
		}
	})
	t.Run("noblesse, then the profession", func(t *testing.T) {
		r, now := atPage(t, classMystic, 20, prof)
		r.c.Hooks().NobleDue = func() bool { return true }
		r.page(now, "1stClass", "become_noble")
		if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActBypass || !r.c.nobleAsked || !r.c.nobling || !r.c.NobleAsked() {
			t.Fatalf("on the first page: %v %v noble asked %v, nobling %v, want the noble link", a.Kind(), ok, r.c.nobleAsked, r.c.nobling)
		}
		// The page that answers has no link: a profession is due, so the visit
		// talks to the master again.
		r.page(now, "x")
		if !r.c.Active() || r.c.nobling || r.c.v.Opened() || r.c.asked {
			t.Fatalf("noble page: active %v nobling %v opened %v asked %v, want the visit open for a new talk", r.c.Active(), r.c.nobling, r.c.v.Opened(), r.c.asked)
		}
		if a, ok := r.rule(now); !ok || a.Kind() != botclient.ActTalk {
			t.Errorf("after the noble page: %v %v, want a talk", a.Kind(), ok)
		}
	})
	t.Run("noblesse alone ends the visit", func(t *testing.T) {
		r, now := atPage(t, classBishop, 76, nil, func(r *rig) { r.c.Hooks().NobleDue = func() bool { return true } })
		r.page(now, "become_noble")
		r.rule(now)
		r.c.Hooks().NobleDue = func() bool { return false }
		r.page(now, "x")
		if r.c.Active() || !r.c.NobleAsked() {
			t.Errorf("active %v, noble asked %v, want the visit over and noblesse asked", r.c.Active(), r.c.NobleAsked())
		}
	})
}

// TestPageOfAnotherNPC holds that another NPC's page, and a page with no visit,
// move nothing.
func TestPageOfAnotherNPC(t *testing.T) {
	r, now := atPage(t, classMystic, 20, map[int32]int32{classMystic: classCleric})
	r.c.Page(botclient.NpcHtmlMessage{ObjectID: masterObj + 1}, now)
	if r.c.v.Opened() {
		t.Error("another NPC's page opened the visit")
	}
	var idle ClassChange
	idle.Page(botclient.NpcHtmlMessage{ObjectID: masterObj}, now)
}

// TestHoldsInCombat holds that a bot in combat has no rule and no visit starts.
func TestHoldsInCombat(t *testing.T) {
	r := newRig(t, classMystic, 20, map[int32]int32{classMystic: classCleric})
	r.world.Self.InCombat = true
	if a, ok := r.rule(t0); ok || a.Kind() != 0 || r.c.Active() {
		t.Fatalf("in combat: %v %v active %v, want no rule", a.Kind(), ok, r.c.Active())
	}
}

// TestChangedWithoutTheKernel holds that a class change with no Changed callback
// ends the visit all the same.
func TestChangedWithoutTheKernel(t *testing.T) {
	r, now := atPage(t, classMystic, 20, map[int32]int32{classMystic: classCleric})
	r.c.d.Changed = nil
	r.world.Self.ClassID = classCleric
	r.rule(now)
	if r.c.Active() {
		t.Error("the visit outlived the class change")
	}
}

// TestHooksOff holds the off answer of NobleDue: with no hook set, none is due.
func TestHooksOff(t *testing.T) {
	r := newRig(t, classBishop, 76, nil)
	if r.c.nobleDue() || r.c.start(t0) {
		t.Error("noblesse due with the olympiad off")
	}
	r.c.Hooks().NobleDue = func() bool { return true }
	if !r.c.nobleDue() || !r.c.start(t0) {
		t.Error("noblesse not due with the hook on")
	}
}

// TestErrand holds the visit as an errand: named classchange, a town errand, its
// visit while it runs, and Drop, which ends the visit, the menu and the awaited
// answer, and keeps the wait and the noblesse asked.
func TestErrand(t *testing.T) {
	r, now := atPage(t, classMystic, 20, map[int32]int32{classMystic: classCleric})
	e := r.c.Errand()
	if e.Name() != "classchange" || !e.Town() || !e.Active() || len(e.Visits()) != 1 || e.Visits()[0].NPCID() != botclient.ClassMaster {
		t.Fatalf("a visit: %q town %v active %v visits %d", e.Name(), e.Town(), e.Active(), len(e.Visits()))
	}
	if f := errand.Fact([]errand.Errand{e}); !f.Active || f.Name != "classchange" || !f.Town || len(f.Visits) != 1 {
		t.Errorf("fact %+v, want a named town errand with its visit", f)
	}
	r.page(now, "1stClass")
	r.rule(now)
	r.c.nobleAsked, r.c.nobling, r.c.retryAt = true, true, now.Add(time.Hour)
	e.Drop()
	c := r.c
	if e.Active() || c.Active() || c.asked || c.menu || !c.nobleAsked || !c.retryAt.Equal(now.Add(time.Hour)) {
		t.Errorf("after Drop: active %v asked %v menu %v noble asked %v retryAt %v", c.Active(), c.asked, c.menu, c.nobleAsked, c.retryAt)
	}
	if len(e.Visits()) != 0 {
		t.Error("a dropped errand holds a visit")
	}
	e.Drop()
}

// TestSentNoble holds the sent hook: only a bypass to the master of a visit
// under way awaits an answer, and only become_noble's payload notes noblesse.
func TestSentNoble(t *testing.T) {
	r, now := atPage(t, classMystic, 20, map[int32]int32{classMystic: classCleric})
	r.c.Sent(errand.BypassTo(masterObj+1, "become_noble"), now)
	if r.c.asked || r.c.nobleAsked {
		t.Fatal("a bypass to another object awaited an answer")
	}
	r.c.Sent(errand.BypassTo(masterObj, "1stClass"), now)
	if !r.c.asked || r.c.nobleAsked {
		t.Fatalf("asked %v noble %v, want an answer awaited, no noblesse", r.c.asked, r.c.nobleAsked)
	}
	var none ClassChange
	none.Sent(errand.BypassTo(masterObj, "become_noble"), now)
}
