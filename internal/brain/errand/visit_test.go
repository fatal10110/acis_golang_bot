package errand

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// inSight puts the Newbie Guide at p in sight as object guide.
func (r *rig) inSight(p Point, now time.Time) {
	r.handle(now, botclient.NPCInfo{ObjectID: guide, NPCID: guideNPC, Pos: p})
}

// TestVisitClosesIn walks a bot toward an NPC in sight but far off: a click
// on the NPC walks the bot straight at it, never routed, and a closed line
// ends that walk at the first wall (creature.go, MoveToPawn), so the bot first
// walks through the walker to a stand point within talking range with an open
// line, and clicks only from there. It ports botclient's TestVisitClosesIn.
func TestVisitClosesIn(t *testing.T) {
	n := testNav(t)
	npc := Point{X: 5000}
	pocket := scenePoint(geotest.PocketInside, 0, 0)
	tests := []struct {
		name string
		// steps are the decisions in order; a step's stopAt moves the bot
		// first.
		steps []visitStep
	}{
		{
			name: "far off: a walk to a stand point, then clicks once close",
			steps: []visitStep{
				{name: "segment", at: time.Second, npc: &npc, want: ActMove},
				{name: "last segment", at: 40 * time.Second, stopAt: &Point{X: 4000}, want: ActMove, wantTo: &npc, wantWithin: visitTalkRange},
				{name: "close: select", at: 70 * time.Second, stopAt: &Point{X: 4880}, want: ActSelect},
			},
		},
		{
			// The NPC stands inside the walled pocket: no stand point the bot
			// reaches, so the clicks are tried, bounded by visitClicks.
			name: "no stand point holds: clicks",
			steps: []visitStep{
				{name: "select", at: time.Second, npc: &pocket, want: ActSelect},
			},
		},
		{
			name: "out of sight on the way: a walk to the spawn",
			steps: []visitStep{
				{name: "segment", at: time.Second, npc: &npc, want: ActMove},
				{name: "gone: a segment toward the spawn", at: 4 * time.Second, gone: true, want: ActMove},
			},
		},
		{
			name: "sitting: stands up first",
			steps: []visitStep{
				{name: "stand", at: time.Second, npc: &npc, sit: true, want: botclient.ActSitStand},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, n, Point{}, nil)
			v := NewVisit(guideNPC, npc)
			if tt.steps[0].npc != nil && *tt.steps[0].npc == pocket {
				v = NewVisit(guideNPC, pocket)
			}
			runVisitSteps(t, r, &v, tt.steps)
		})
	}
}

// visitStep is one decision of a visit.
type visitStep struct {
	name string
	at   time.Duration
	// npc puts the guide in sight there; gone deletes it; sit sits the bot;
	// stopAt stands the bot there first.
	npc    *Point
	gone   bool
	sit    bool
	stopAt *Point
	// want is the packet kind the decision sends; wantTo and wantWithin, when
	// set, hold a move's target within that range of wantTo.
	want       botclient.ActionKind
	wantTo     *Point
	wantWithin int32
}

func runVisitSteps(t *testing.T, r *rig, v *Visit, steps []visitStep) {
	t.Helper()
	for _, st := range steps {
		now := at(st.at)
		if st.stopAt != nil {
			r.stopAt(*st.stopAt, now)
		}
		if st.npc != nil {
			r.inSight(*st.npc, now)
		}
		if st.gone {
			r.handle(now, botclient.DeleteObject{ObjectID: guide})
		}
		if st.sit {
			r.world.Self.Sitting = true
		}
		a, ok := r.approach(v, now)
		if !ok || a.Kind() != st.want {
			t.Fatalf("%s: approach = %v, %v (why %v), want %v", st.name, a.Kind(), ok, v.Why(), st.want)
		}
		if st.wantTo != nil {
			if to := r.walker.Dest(); !a.Walk() || horizontal2(to, *st.wantTo) > int64(st.wantWithin)*int64(st.wantWithin) {
				t.Errorf("%s: walk %v to %+v, want a walk within %d of %+v", st.name, a.Walk(), to, st.wantWithin, *st.wantTo)
			}
		}
		if st.want == botclient.ActSitStand && r.standing != 1 {
			t.Errorf("%s: %d stand-ups asked", st.name, r.standing)
		}
	}
}

// TestVisitLooksAfterLanding has a bot land at an NPC's spawn with nothing in
// sight yet: a loading-screen teleport empties the world, and the server shows
// the objects around the landing point only after the Appearing. The visit
// waits visitLook for the NPC before it calls the NPC absent. The kernel's
// write of appearedAt on the Appearing is not covered here: the rig sets it.
func TestVisitLooksAfterLanding(t *testing.T) {
	tests := []struct {
		name  string
		steps []landStep
	}{
		{
			name: "the NPC shows: select",
			steps: []landStep{
				{name: "landed, nothing in sight", at: time.Second, land: true, wantOK: true},
				{name: "still looking", at: 3 * time.Second, wantOK: true},
				{name: "in sight", at: 3 * time.Second, shows: true, wantOK: true, want: ActSelect},
			},
		},
		{
			name: "the NPC never shows: absent",
			steps: []landStep{
				{name: "landed, nothing in sight", at: time.Second, land: true, wantOK: true},
				{name: "gone", at: time.Second + visitLook, wantOK: false, wantWhy: ReasonNotAtSpawn},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, testNav(t), Point{}, nil)
			v := NewVisit(guideNPC, Point{X: 5000})
			for _, st := range tt.steps {
				now := at(st.at)
				if st.land {
					r.stopAt(Point{X: 5000}, now)
					r.appeared = now
				}
				if st.shows {
					r.inSight(Point{X: 5100}, now)
				}
				a, ok := r.approach(&v, now)
				if ok != st.wantOK || a.Kind() != st.want || v.Why() != st.wantWhy {
					t.Fatalf("%s: approach = %v, %v (why %v), want %v, %v (why %v)", st.name, a.Kind(), ok, v.Why(), st.want, st.wantOK, st.wantWhy)
				}
			}
		})
	}
}

type landStep struct {
	name        string
	at          time.Duration
	land, shows bool
	wantOK      bool
	want        botclient.ActionKind
	wantWhy     Reason
}

// TestApproachSaysWhy checks which of its three causes an approach that fails
// reports. It ports botclient's TestApproachSaysWhy.
func TestApproachSaysWhy(t *testing.T) {
	tests := []struct {
		name  string
		visit func(r *rig) Visit
		at    time.Duration
		want  Reason
	}{
		{"not at its spawn", func(r *rig) Visit {
			return NewVisit(guideNPC, r.world.Self.Position(t0))
		}, visitLook + time.Second, ReasonNotAtSpawn},
		{"walk unreachable", func(*rig) Visit {
			return NewVisit(guideNPC, scenePoint(geotest.PocketInside, 0, 0))
		}, time.Second, ReasonUnreachable},
		{"clicks ran out", func(r *rig) Visit {
			pos := r.world.Self.Position(t0)
			r.world.Apply(botclient.NPCInfo{ObjectID: guide, NPCID: guideNPC, Pos: pos}, t0)
			v := NewVisit(guideNPC, pos)
			v.obj, v.clicks = guide, visitClicks
			return v
		}, time.Second, ReasonClicks},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, testNav(t), Point{}, nil)
			v := tt.visit(r)
			if a, ok := r.approach(&v, at(tt.at)); ok || v.Why() != tt.want {
				t.Fatalf("approach = %v %v, why %v, want a failure for %v", a.Kind(), ok, v.Why(), tt.want)
			}
		})
	}
}

// TestVisitWaitsForAnswer checks the wait a visit holds: a click that talks
// waits TalkWait for the page and a bypass ReplyWait, the visit sends nothing
// while it waits, and a silence has it click again.
func TestVisitWaitsForAnswer(t *testing.T) {
	r := newRig(t, testNav(t), Point{}, nil)
	r.inSight(Point{X: 100}, t0)
	v := NewVisit(guideNPC, Point{X: 100})
	steps := []struct {
		name string
		at   time.Duration
		want botclient.ActionKind
	}{
		{"select", time.Second, ActSelect},
		{"talk", 2 * time.Second, ActTalk},
		{"waits", 21 * time.Second, ActHold},
		{"unanswered: talks again", 22 * time.Second, ActTalk},
	}
	for _, st := range steps {
		if st.name == "talk" {
			r.world.Target = guide
		}
		if a, ok := r.approach(&v, at(st.at)); !ok || a.Kind() != st.want {
			t.Fatalf("%s: approach = %v, %v, want %v", st.name, a.Kind(), ok, st.want)
		}
	}
	if got := v.Clicks(); got != 3 {
		t.Errorf("clicks %d, want 3: a select and two talks", got)
	}
}

// TestVisitSentAndPage checks what a packet that went out and a page that
// came back do to a visit.
func TestVisitSentAndPage(t *testing.T) {
	const obj = int32(77)
	click := func(kind botclient.ActionKind, id int32) Action {
		var a Action
		a.SetKind(kind)
		a.SetObject(id)
		return a
	}
	tests := []struct {
		name       string
		act        Action
		clicks     int
		waitFor    time.Duration
		wantOpened bool
	}{
		{"select", click(botclient.ActSelect, obj), 1, 0, false},
		{"talk", click(ActTalk, obj), 1, TalkWait, false},
		{"bypass", BypassTo(obj, NPCBypass(obj, "Chat 0")), 0, ReplyWait, false},
		{"another NPC's talk", click(ActTalk, obj+1), 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := Visit{npcID: guideNPC, obj: obj, opened: true}
			v.Sent(tt.act, t0)
			if v.Clicks() != tt.clicks || v.Opened() != (tt.waitFor == 0) {
				t.Errorf("clicks %d opened %v, want %d clicks", v.Clicks(), v.Opened(), tt.clicks)
			}
			if tt.waitFor > 0 {
				if !v.Waiting(t0.Add(tt.waitFor-time.Nanosecond)) || v.Waiting(t0.Add(tt.waitFor)) {
					t.Errorf("waits until %v, want %v", v.waitUntil.Sub(t0), tt.waitFor)
				}
				if !v.InFlight(t0) {
					t.Error("not in flight while it waits")
				}
				if v.Page(botclient.NpcHtmlMessage{ObjectID: obj + 1}) || !v.Waiting(t0) {
					t.Error("another NPC's page moved the visit")
				}
				if !v.Page(botclient.NpcHtmlMessage{ObjectID: obj}) || v.Waiting(t0) || !v.Opened() {
					t.Error("the NPC's page did not open the visit and end the wait")
				}
			}
		})
	}
	t.Run("await", func(t *testing.T) {
		v := Visit{npcID: guideNPC, obj: obj}
		v.Await(t0.Add(time.Minute))
		if !v.Waiting(t0) || v.Waiting(t0.Add(time.Minute)) {
			t.Error("Await did not set the deadline")
		}
		v.Await(time.Time{})
		if v.Waiting(t0) {
			t.Error("a zero Await did not end the wait")
		}
	})
}

// TestClickPackets checks the select and talk clicks and the bypass are the
// packets botclient's own builders produce.
func TestClickPackets(t *testing.T) {
	from := Point{X: 1, Y: 2, Z: 3}
	want := botwire.EncodeAction(9, from)
	for _, a := range []Action{selectAction(9, from), talkAction(9, from)} {
		if string(a.Payload()) != string(want) || a.Object() != 9 {
			t.Errorf("%v: payload %x object %d, want %x object 9", a.Kind(), a.Payload(), a.Object(), want)
		}
	}
	if selectAction(9, from).Kind() != ActSelect || talkAction(9, from).Kind() != ActTalk {
		t.Error("click kinds")
	}
	cmd := NPCBypass(9, "Chat 1")
	b := BypassTo(9, cmd)
	if b.Kind() != botclient.ActBypass || b.Object() != 9 || string(b.Payload()) != string(botclient.BypassAction(cmd).Payload()) {
		t.Errorf("bypass %v object %d", b.Kind(), b.Object())
	}
	if got := NPCBypass(9, "Chat 1"); got != "npc_9_Chat 1" {
		t.Errorf("NPCBypass = %q", got)
	}
}

// TestVisitReplansAfterBlockedTalk has a talk click end blocked short of
// talking range (the server's blocked correction): the visit takes the news,
// clears it on the walker and walks to a stand point within talking range
// instead of clicking again from the same place.
func TestVisitReplansAfterBlockedTalk(t *testing.T) {
	r := newRig(t, testNav(t), Point{}, nil)
	npc := Point{X: 250}
	r.inSight(npc, t0)
	r.world.Target = guide
	v := NewVisit(guideNPC, npc)
	if a, ok := r.approach(&v, at(time.Second)); !ok || a.Kind() != ActTalk {
		t.Fatalf("approach = %v, %v, want a talk", a.Kind(), ok)
	}
	here := r.world.Self.Position(at(time.Second))
	r.handle(at(2*time.Second), botclient.ActionFailed{}, botclient.MoveToLocation{ObjectID: selfID, Origin: here, Dest: here})
	if !r.walker.TalkFailed() {
		t.Fatal("the blocked correction did not end the talk approach")
	}
	a, ok := r.approach(&v, at(30*time.Second))
	if !ok || a.Kind() != ActMove || r.walker.TalkFailed() {
		t.Fatalf("approach = %v, %v (talk failed %v), want a walk to a stand point", a.Kind(), ok, r.walker.TalkFailed())
	}
	if d := v.Stand(); horizontal2(d, npc) > visitTalkRange*visitTalkRange {
		t.Errorf("stand point %+v, want within %d of %+v", d, visitTalkRange, npc)
	}
}
