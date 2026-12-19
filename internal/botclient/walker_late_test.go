package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// lateWalk is a brain on the open flat ground whose walk sent a first
// segment at t0 that nothing answered. The walk then goes on to a farther
// destination: the watchdog gives the first segment up at t0+walkAnswerWait
// and the second goes out then (the bot's process stalled, #1274), still
// from the origin, both unanswered.
func lateWalk(t *testing.T) (b *Brain, reg *botmetrics.Registry, first, second segment) {
	t.Helper()
	b, _, reg = newNavBrain(t, testNav(t), Persona{}, Point{})
	if a, st := walkStep(t, b, Point{X: 600}, t0); st != walkWalking || a.kind != ActMove {
		t.Fatalf("first decision: status %v kind %v (%s), want a move", st, a.kind, b.walk.reason)
	}
	first = b.walk.seg
	at := t0.Add(walkAnswerWait)
	if a, st := walkStep(t, b, Point{X: 900, Y: 300}, at); st != walkWalking || a.kind != ActMove {
		t.Fatalf("second decision: status %v kind %v (%s), want a move", st, a.kind, b.walk.reason)
	}
	second = b.walk.seg
	if !second.sentAt.Equal(at) || len(b.walk.late) != 1 {
		t.Fatalf("second segment sent at %v, late %d, want a click at %v after the first was given up",
			second.sentAt.Sub(t0), len(b.walk.late), at.Sub(t0))
	}
	if horizontal2(first.to, second.to) <= walkSlop*walkSlop {
		t.Fatalf("segments end at %v and %v, want them apart", first.to, second.to)
	}
	return b, reg, first, second
}

// alongLine is the point of the segment from a to b, frac of the way.
func alongLine(a, b Point, frac float64) Point {
	return Point{
		X: a.X + int32(float64(b.X-a.X)*frac),
		Y: a.Y + int32(float64(b.Y-a.Y)*frac),
		Z: a.Z + int32(float64(b.Z-a.Z)*frac),
	}
}

func stillAt(p Point) MoveToLocation { return MoveToLocation{ObjectID: selfID, Origin: p, Dest: p} }

// TestWalkerGivenUpBlockedCorrection feeds the server's answers to two
// clicks of which the first was given up (#1309): the server answers the
// first click, blocks its walk (a blocked correction, Origin equal to
// Dest), then takes the second click and answers that. The correction
// belongs to the first segment: it is charged to it, and the segment in
// flight keeps waiting for its own answer.
func TestWalkerGivenUpBlockedCorrection(t *testing.T) {
	tests := []struct {
		name string
		// events are what the server sends, in order, given the two segments.
		events func(first, second segment) []Event
		// blocked and desync are the counters after them; inFlight is whether
		// the second segment still waits for its own answer.
		blocked, desync uint64
		inFlight        bool
	}{
		{
			name: "the first segment's correction short of its end is charged to it",
			events: func(first, _ segment) []Event {
				return []Event{segAnswer(first.from, first.to), stillAt(alongLine(first.from, first.to, 0.5))}
			},
			blocked:  1,
			inFlight: true,
		},
		{
			name: "the correction at the first segment's end is its arrival: nothing to charge",
			events: func(first, _ segment) []Event {
				return []Event{segAnswer(first.from, first.to), stillAt(first.to)}
			},
			inFlight: true,
		},
		{
			name: "then the second segment's own answer is no desync",
			events: func(first, second segment) []Event {
				return []Event{
					segAnswer(first.from, first.to), stillAt(alongLine(first.from, first.to, 0.5)),
					segAnswer(first.from, second.to),
				}
			},
			blocked: 1,
		},
		{
			name: "a correction where the second segment started cannot be told from its own: charged to it",
			events: func(first, second segment) []Event {
				return []Event{segAnswer(first.from, first.to), stillAt(second.from)}
			},
			blocked: 1,
		},
		{
			name: "no late answer read: the correction is the second segment's",
			events: func(first, _ segment) []Event {
				return []Event{stillAt(alongLine(first.from, first.to, 0.5))}
			},
			blocked: 1,
		},
		{
			name: "after the second segment's answer the correction is its own",
			events: func(first, second segment) []Event {
				return []Event{
					segAnswer(first.from, first.to), segAnswer(first.from, second.to),
					stillAt(alongLine(second.from, second.to, 0.5)),
				}
			},
			blocked: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, reg, first, second := lateWalk(t)
			now := second.sentAt.Add(time.Second)
			if err := b.handle(tt.events(first, second), now); err != nil {
				t.Fatal(err)
			}
			s := reg.Collect(now)
			if s.NavBlocked != tt.blocked || s.NavDesync != tt.desync {
				t.Errorf("nav blocked %d desync %d, want %d, %d", s.NavBlocked, s.NavDesync, tt.blocked, tt.desync)
			}
			if got := !b.walk.seg.sentAt.IsZero() && !b.walk.seg.answered; got != tt.inFlight {
				t.Errorf("second segment waits for its answer %v, want %v", got, tt.inFlight)
			}
		})
	}
}

// TestWalkerAnsweredGivenUpCorrection gives up a segment the server
// answered but that outran its deadline, a stall of the bot's process, and
// clicks the next: the first segment's blocked correction, sent before the
// server took the second click, is the first segment's (#1309).
func TestWalkerAnsweredGivenUpCorrection(t *testing.T) {
	tests := []struct {
		name     string
		stop     func(first segment) Point
		blocked  uint64
		inFlight bool
	}{
		{name: "short of its end", stop: func(first segment) Point { return alongLine(first.from, first.to, 0.5) }, blocked: 1, inFlight: true},
		// The bot stands at the first segment's end by the model, where the
		// second starts: its own closed start cannot be told from it.
		{name: "at its end, where the second starts: charged to the second", stop: func(first segment) Point { return first.to }, blocked: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _, reg := newNavBrain(t, testNav(t), Persona{}, Point{})
			if a, st := walkStep(t, b, Point{X: 600}, t0); st != walkWalking || a.kind != ActMove {
				t.Fatalf("first decision: status %v kind %v (%s), want a move", st, a.kind, b.walk.reason)
			}
			first := b.walk.seg
			b.handleOne(t, segAnswer(first.from, first.to), t0.Add(wakeAnswerLag))
			at := b.walk.seg.deadline.Add(time.Millisecond)
			if a, st := walkStep(t, b, Point{X: 900, Y: 300}, at); st != walkWalking || a.kind != ActMove {
				t.Fatalf("second decision: status %v kind %v (%s), want a move", st, a.kind, b.walk.reason)
			}
			if b.walk.seg.answered || !b.walk.seg.sentAt.Equal(at) {
				t.Fatalf("segment in flight %+v, want the second, sent at %v and unanswered", b.walk.seg, at.Sub(t0))
			}
			b.handleOne(t, stillAt(tt.stop(first)), at.Add(time.Second))
			if s := reg.Collect(at); s.NavBlocked != tt.blocked || s.NavDesync != 0 {
				t.Errorf("nav blocked %d desync %d, want %d, 0", s.NavBlocked, s.NavDesync, tt.blocked)
			}
			if got := !b.walk.seg.sentAt.IsZero() && !b.walk.seg.answered; got != tt.inFlight {
				t.Errorf("second segment waits for its answer %v, want %v", got, tt.inFlight)
			}
		})
	}
}

// foreignWalk is a brain on the open flat ground whose walk's first segment
// went out at t0 and was then replaced by a click of another rule at
// t0+click, kind: the walk's next segment goes out at t0+click+gap, from
// where the bot stands, with nothing answered yet.
func foreignWalk(t *testing.T, kind ActionKind, click, gap time.Duration) (b *Brain, reg *botmetrics.Registry, second segment) {
	t.Helper()
	b, _, reg = newNavBrain(t, testNav(t), Persona{}, Point{})
	if a, st := walkStep(t, b, Point{X: 600}, t0); st != walkWalking || a.kind != ActMove {
		t.Fatalf("first decision: status %v kind %v (%s), want a move", st, a.kind, b.walk.reason)
	}
	b.walk.sent(Action{kind: kind, object: 9}, t0.Add(click))
	at := t0.Add(click + gap)
	if a, st := walkStep(t, b, Point{X: 900, Y: 300}, at); st != walkWalking || a.kind != ActMove {
		t.Fatalf("second decision: status %v kind %v (%s), want a move", st, a.kind, b.walk.reason)
	}
	return b, reg, b.walk.seg
}

// TestWalkerForeignClickAnswer feeds the server's answers to a click of
// another rule sent just before the walker's segment (#1309): the server
// answers the clicks in the order it takes them, so a move's start frame and
// a blocked approach's correction reach the bot ahead of the segment's
// answer and are not it. A talk or attack approach's start frame is a
// MoveToPawn, which the walker never sees.
func TestWalkerForeignClickAnswer(t *testing.T) {
	elsewhere := Point{X: 200, Y: -400}
	tests := []struct {
		name  string
		kind  ActionKind
		gap   time.Duration
		moves func(second segment) []Event
		// blocked and desync are the counters after them; inFlight is whether
		// the segment still waits for its own answer.
		blocked, desync uint64
		inFlight, held  bool
	}{
		{
			name:     "a move's start frame toward elsewhere is not the segment's answer",
			kind:     ActMove,
			moves:    func(second segment) []Event { return []Event{segAnswer(second.from, elsewhere)} },
			inFlight: true,
		},
		{
			name: "then the segment's own answer is no desync",
			kind: ActMove,
			moves: func(second segment) []Event {
				return []Event{segAnswer(second.from, elsewhere), segAnswer(second.from, second.to)}
			},
		},
		{
			name:  "a move's start frame toward the segment's end is its answer",
			kind:  ActMove,
			moves: func(second segment) []Event { return []Event{segAnswer(second.from, second.to)} },
		},
		{
			name:   "a move sent walkForeignWait before the segment is past",
			kind:   ActMove,
			gap:    walkForeignWait,
			moves:  func(second segment) []Event { return []Event{segAnswer(second.from, elsewhere)} },
			desync: 1,
			held:   true,
		},
		{
			name: "a move click's second leg is no answer either",
			kind: ActMove,
			moves: func(second segment) []Event {
				return []Event{segAnswer(second.from, elsewhere), segAnswer(elsewhere, Point{X: 300, Y: -500})}
			},
			inFlight: true,
		},
		{
			name: "then the segment's own answer after a second leg is no desync",
			kind: ActMove,
			moves: func(second segment) []Event {
				return []Event{segAnswer(second.from, elsewhere), segAnswer(elsewhere, Point{X: 300, Y: -500}), segAnswer(second.from, second.to)}
			},
		},
		{
			name:  "a routed attack approach's leg is no desync: the segment is dropped and the walker holds",
			kind:  ActAttack,
			moves: func(second segment) []Event { return []Event{segAnswer(second.from, elsewhere)} },
			held:  true,
		},
		{
			name:  "a routed talk approach's leg is no desync: the segment is dropped and the walker holds",
			kind:  ActTalk,
			moves: func(second segment) []Event { return []Event{segAnswer(second.from, elsewhere)} },
			held:  true,
		},
		{
			name:     "an attack's blocked approach is not the segment's blocked stop",
			kind:     ActAttack,
			moves:    func(second segment) []Event { return []Event{stillAt(Point{X: 40, Y: -100})} },
			inFlight: true,
		},
		{
			name:     "a talk's blocked approach is not the segment's blocked stop",
			kind:     ActTalk,
			moves:    func(second segment) []Event { return []Event{stillAt(Point{X: 40, Y: -100})} },
			inFlight: true,
		},
		{
			name:    "a correction where the segment started cannot be told from its own: charged to it",
			kind:    ActAttack,
			moves:   func(second segment) []Event { return []Event{stillAt(second.from)} },
			blocked: 1,
		},
		{
			name: "a correction after the segment's answer is its own",
			kind: ActMove,
			moves: func(second segment) []Event {
				return []Event{segAnswer(second.from, elsewhere), segAnswer(second.from, second.to), stillAt(alongLine(second.from, second.to, 0.5))}
			},
			blocked: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, reg, second := foreignWalk(t, tt.kind, 100*time.Millisecond, tt.gap)
			now := second.sentAt.Add(time.Second)
			if err := b.handle(tt.moves(second), now); err != nil {
				t.Fatal(err)
			}
			if s := reg.Collect(now); s.NavBlocked != tt.blocked || s.NavDesync != tt.desync {
				t.Errorf("nav blocked %d desync %d, want %d, %d", s.NavBlocked, s.NavDesync, tt.blocked, tt.desync)
			}
			if got := !b.walk.seg.sentAt.IsZero() && !b.walk.seg.answered; got != tt.inFlight {
				t.Errorf("segment waits for its answer %v, want %v", got, tt.inFlight)
			}
			if b.walk.held != tt.held {
				t.Errorf("walker held %v, want %v", b.walk.held, tt.held)
			}
		})
	}
}

// TestWalkerTeleportForgetsEarlierClicks checks that the bot's own teleport
// ends the answers of the clicks before it.
func TestWalkerTeleportForgetsEarlierClicks(t *testing.T) {
	b, _, first, second := lateWalk(t)
	at := second.sentAt.Add(time.Second)
	b.handleOne(t, segAnswer(first.from, first.to), at)
	b.handleOne(t, TeleportToLocation{ObjectID: selfID, Pos: first.from}, at)
	if b.walk.stale.sentAt.IsZero() && len(b.walk.late) == 0 && b.walk.foreignAt.IsZero() {
		return
	}
	t.Errorf("after a teleport: stale %+v, late %d, foreign %v, want none", b.walk.stale, len(b.walk.late), b.walk.foreignAt)
}
