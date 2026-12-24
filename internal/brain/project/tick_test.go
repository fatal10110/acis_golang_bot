package project

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestTickStarts is the project's start: a carried scroll starts one when its product beats what the
// bot wears or its chain leaves a margin over ProjectMinGain; a gear piece before a margin; a recipe
// abandoned in this process, the option off and a scroll no recipe teaches start none.
func TestTickStarts(t *testing.T) {
	tests := []struct {
		name  string
		mod   func(*botclient.Persona)
		items []botclient.Item
		kept  *botclient.Project
		want  int32
	}{
		{name: "a shirt beats the naked bot", items: []botclient.Item{scrollOf(400, scShirt)}, want: rShirt},
		{name: "a margin over ProjectMinGain", items: []botclient.Item{scrollOf(400, scProd)}, want: rProd},
		{
			name: "a margin under ProjectMinGain", items: []botclient.Item{scrollOf(400, scProd)},
			mod: func(p *botclient.Persona) { p.Project.MinGain = 600000 },
		},
		{name: "a gear piece before a margin", items: []botclient.Item{scrollOf(400, scProd), scrollOf(401, scShirt)}, want: rShirt},
		{
			name: "the shirt is no gear without Equip", items: []botclient.Item{scrollOf(400, scShirt)},
			mod: func(p *botclient.Persona) { p.Gear.Equip = false },
		},
		{
			name: "option off", items: []botclient.Item{scrollOf(400, scShirt)},
			mod: func(p *botclient.Persona) { p.Project.Enabled = false },
		},
		{name: "a template no recipe teaches", items: []botclient.Item{scrollOf(400, matA)}},
		{name: "no scroll", items: nil},
		{name: "the kept project stays while its scroll is carried", items: []botclient.Item{scrollOf(400, scShirt)}, kept: &botclient.Project{Recipe: rShirt, Product: shirt}, want: rShirt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.kept, tt.mod, tt.items...)
			r.tick(at(time.Second))
			if got := r.opened(); got != tt.want {
				t.Fatalf("project recipe %d, want %d", got, tt.want)
			}
			if tt.want != 0 && !r.logged("recipe project started", `"recipe":`+itoa(tt.want)) && tt.kept == nil {
				t.Errorf("log %s, want the start of recipe %d", &r.log, tt.want)
			}
		})
	}
}

// TestTickReplaces is the project's replacement: a scroll that ranks above the open project's (gear
// before a margin, the greater value first) replaces it, one that ranks below does not.
func TestTickReplaces(t *testing.T) {
	r := newRig(t, nil, nil, scrollOf(400, scProd))
	r.tick(at(time.Second))
	if r.opened() != rProd {
		t.Fatalf("project %d, want the margin project", r.opened())
	}
	r.carry(scrollOf(400, scProd), scrollOf(401, scShirt))
	r.tick(at(2 * time.Second))
	if r.opened() != rShirt || !r.logged("recipe project ended", `"why":"replaced"`) {
		t.Fatalf("project %d, log %s, want the shirt's, the margin project replaced", r.opened(), &r.log)
	}
	r.carry(scrollOf(400, scProd), scrollOf(401, scShirt))
	r.tick(at(3 * time.Second))
	if r.opened() != rShirt {
		t.Fatalf("project %d, want the shirt's kept: the margin project ranks below it", r.opened())
	}
}

// TestTickPlayTime is the play time the open project counts: the time since the decision before,
// capped at tickCap, none for a clock that went back.
func TestTickPlayTime(t *testing.T) {
	r := newRig(t, nil, nil, scrollOf(400, scShirt))
	for _, now := range []time.Duration{time.Second, 11 * time.Second, 10 * time.Minute, 5 * time.Minute} {
		r.tick(at(now))
	}
	// 10 s, then a gap of 590 s counted for a minute, then a step back counted for nothing.
	if got, want := r.book.Open().Played, 10*time.Second+tickCap; got != want {
		t.Fatalf("played %v, want %v", got, want)
	}
}

// TestTickMaxAge ends a project past its age, drops its recipe for this process, and starts no other
// from the same scroll again.
func TestTickMaxAge(t *testing.T) {
	r := newRig(t, &botclient.Project{Recipe: rShirt, Product: shirt, Played: 7 * 24 * time.Hour}, nil, scrollOf(400, scShirt))
	r.tick(at(time.Second))
	if r.opened() != 0 || !r.book.Dropped(rShirt) || !r.logged("recipe project ended", `"why":"max age"`) {
		t.Fatalf("project %d, dropped %v, log %s, want it ended for age and dropped", r.opened(), r.book.Dropped(rShirt), &r.log)
	}
	r.tick(at(2 * time.Second))
	if r.opened() != 0 {
		t.Fatal("an abandoned recipe started a project again")
	}
}

// TestTickNoLongerInteresting ends a project that stopped interesting the bot once its verdict is judged
// again, and keeps it before: the verdict holds for rejudge.
func TestTickNoLongerInteresting(t *testing.T) {
	r := newRig(t, nil, nil, scrollOf(400, scProd))
	r.tick(at(time.Second))
	r.p.Project.MinGain = 600000
	r.tick(at(time.Minute))
	if r.opened() != rProd {
		t.Fatal("the project ended before its verdict was judged again")
	}
	r.tick(at(rejudge + 2*time.Second))
	if r.opened() != 0 || !r.logged("recipe project ended", `"why":"no longer interesting"`) {
		t.Fatalf("project %d, log %s, want it ended: no longer interesting", r.opened(), &r.log)
	}
	if r.book.Dropped(rProd) {
		t.Error("a project that stopped interesting the bot was dropped: only age and a GM drop one")
	}
}

// TestTickScrollLost ends a project whose scroll is neither carried, stored nor handed: the warehouse
// known, no request running. Each of those keeps it.
func TestTickScrollLost(t *testing.T) {
	kept := &botclient.Project{Recipe: rShirt, Product: shirt}
	tests := []struct {
		name  string
		know  bool
		items []botclient.Item
		store []botclient.WarehouseItem
		moved map[int32]int64
		want  int32
	}{
		{name: "carried", know: true, items: []botclient.Item{scrollOf(400, scShirt)}, want: rShirt},
		{name: "stored", know: true, store: []botclient.WarehouseItem{stored(900, scShirt, 1)}, want: rShirt},
		{name: "an empty stack stored is none", know: true, store: []botclient.WarehouseItem{stored(900, scShirt, 0)}},
		{name: "another template stored", know: true, store: []botclient.WarehouseItem{stored(900, matA, 5)}},
		{name: "the warehouse unknown", want: rShirt},
		{name: "moved by a clan deposit", know: true, moved: map[int32]int64{scShirt: 1}, want: rShirt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, kept, nil, tt.items...)
			if tt.know {
				r.know(tt.store...)
			}
			r.pj.clanMoved = tt.moved
			r.tick(at(time.Second))
			if got := r.opened(); got != tt.want {
				t.Fatalf("project %d, want %d", got, tt.want)
			}
			if tt.want == 0 && !r.logged("recipe project ended", `"why":"scroll lost"`) {
				t.Errorf("log %s, want the project ended for a lost scroll", &r.log)
			}
		})
	}
}

// TestEnd is the end the market's order asks and the GM's abandon: both end the open project, the
// abandon drops its recipe, the order's end does not; each clears the stock marks and the plan.
func TestEnd(t *testing.T) {
	r := newRig(t, nil, nil, scrollOf(400, scProd))
	r.tick(at(time.Second))
	if len(r.pj.keepSet()) == 0 || r.pj.planFor == 0 {
		t.Fatal("no keep set or plan for the open project")
	}
	r.pj.more, r.pj.clanStep = true, true
	r.pj.End("completed")
	if r.opened() != 0 || r.book.Dropped(rProd) || !r.logged("recipe project ended", `"why":"completed"`) {
		t.Fatalf("project %d, dropped %v, log %s, want it ended, not dropped", r.opened(), r.book.Dropped(rProd), &r.log)
	}
	if p := r.pj; p.keep != nil || p.keepFor != 0 || p.more || p.clanStep || p.planFor != 0 || p.hunt != nil {
		t.Errorf("the ended project's marks are left: %+v", p)
	}
	r.pj.End("again")
	if r.logged("recipe project ended", `"why":"again"`) {
		t.Error("a project that was not open ended")
	}
	r.tick(at(2 * time.Second))
	if r.opened() != rProd {
		t.Fatal("the scroll started no project again after the order's end")
	}
	r.pj.Abandon()
	if r.opened() != 0 || !r.book.Dropped(rProd) || !r.logged("recipe project ended", `"why":"abandoned by a GM"`) {
		t.Fatalf("project %d, dropped %v, want it abandoned and dropped", r.opened(), r.book.Dropped(rProd))
	}
	r.tick(at(3 * time.Second))
	if r.opened() != 0 {
		t.Fatal("an abandoned recipe started a project again")
	}
}

func itoa(n int32) string { return strconv.Itoa(int(n)) }
