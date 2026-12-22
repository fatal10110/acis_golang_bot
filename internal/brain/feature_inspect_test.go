package brain

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
)

// ruleSender is a Sender that keeps the frames and the rule the brain
// attributes each to (FrameRule), read while Send runs.
type ruleSender struct {
	b      *Brain
	frames [][]byte
	rules  []string
}

func (s *ruleSender) Send(p []byte) error {
	s.frames = append(s.frames, bytes.Clone(p))
	s.rules = append(s.rules, s.b.FrameRule())
	return nil
}

// inspectRig is a brain with the inspect entry alone, as every brain holds it.
func inspectRig(t *testing.T) (*Brain, *ruleSender) {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureDeath)
	var table []featureEntry
	for _, e := range features() {
		if e.place == "inspect" {
			table = append(table, e)
		}
	}
	if len(table) != 1 || table[0].feature != 0 || table[0].always != nil || table[0].wire == nil {
		t.Fatalf("the table holds %+v for inspect, want one entry with a wire, no feature and no always part", table)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 30, TemplateID: 2, Count: 1}}}, t0)
	out := &ruleSender{}
	b := newBrain(w, botclient.NewEvents(8), out, newFakeClock(t0), cfg, layered(table))
	out.b = b
	b.Start(t0)
	return b, out
}

// TestInspectEntry holds the entry to its form: the package is wired for a
// persona that names no feature, in the kernel's four places (the mail arm,
// the wake's first call, the loop's deadline, the end list), and a feature
// above finds its value to set its hooks.
func TestInspectEntry(t *testing.T) {
	b, _ := inspectRig(t)
	i := peek[*inspect.Inspect](b, "inspect")
	if i == nil || i.Hooks() == nil {
		t.Fatal("the inspect was not wired for a persona that names none of its features")
	}
	if b.inspect == nil || len(b.wakeFirst) != 1 || len(b.loopDue) != 1 || len(b.ends) != 1 {
		t.Errorf("inspect %v, %d first wakes, %d deadlines, %d end calls, want it set and one each", b.inspect != nil, len(b.wakeFirst), len(b.loopDue), len(b.ends))
	}
}

// TestInspectThroughTheKernel plays an inspect through the arms: the mail
// takes it, the next wake sends one RequestItemList of no rule, the ItemList
// answers it fresh, the deadline answers an unanswered one stale, and the end
// of the session answers one still waiting.
func TestInspectThroughTheKernel(t *testing.T) {
	deadline := 3 * time.Second
	request := botwire.EncodeRequestItemList()
	asks := func(t *testing.T, b *Brain) chan botclient.Inspection {
		t.Helper()
		m := botclient.InspectMail(b.clock.Now().Add(deadline))
		b.mail(m, b.clock.Now())
		return m.Inspect()
	}
	requests := func(out *ruleSender) (n int) {
		for i, f := range out.frames {
			if bytes.Equal(f, request) {
				n++
				if out.rules[i] != "" {
					t.Errorf("the RequestItemList is attributed to rule %q, want none", out.rules[i])
				}
			}
		}
		return n
	}
	tests := []struct {
		name  string
		run   func(t *testing.T, a *arms)
		stale bool
	}{
		{"the ItemList answers it", func(t *testing.T, a *arms) {
			a.wake(t)
			if end, err := a.r.b.QueueArm([]botclient.Event{botclient.ItemList{Items: []botclient.Item{{ObjectID: 31, TemplateID: 3, Count: 1}}}}, a.now); end || err != nil {
				t.Fatalf("the ItemList ended the session: %v", err)
			}
		}, false},
		{"the deadline answers it", func(t *testing.T, a *arms) {
			for n := 0; a.now.Before(t0.Add(deadline)); n++ {
				if n > 50 {
					t.Fatalf("the time stands at %v with the deadline at %v", a.now, t0.Add(deadline))
				}
				a.wake(t)
			}
		}, true},
		{"the session's end answers it", func(t *testing.T, a *arms) {
			a.wake(t)
			a.r.b.Finish()
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, out := inspectRig(t)
			a := &arms{r: &rig{b: b, clock: b.clock.(*fakeClock)}, now: t0}
			ch := asks(t, b)
			select {
			case <-ch:
				t.Fatal("answered by the mail")
			default:
			}
			tt.run(t, a)
			select {
			case in := <-ch:
				if in.Stale != tt.stale || len(in.Items) != 1 {
					t.Errorf("inspection stale %v with %d items, want stale %v and one item", in.Stale, len(in.Items), tt.stale)
				}
			default:
				t.Fatal("not answered")
			}
			if n := requests(out); n != 1 {
				t.Errorf("%d RequestItemList frames, want one", n)
			}
		})
	}
}

// TestInspectHeldByTheLogout holds the request while a Logout is asked: the
// kernel's logout fact is the inspect's.
func TestInspectHeldByTheLogout(t *testing.T) {
	b, out := inspectRig(t)
	m := botclient.InspectMail(t0.Add(time.Minute))
	b.RequestLogout(t0)
	b.mail(m, t0)
	if err := b.wake(t0); err != nil {
		t.Fatal(err)
	}
	for _, f := range out.frames {
		if bytes.Equal(f, botwire.EncodeRequestItemList()) {
			t.Fatal("the RequestItemList went out with a Logout asked")
		}
	}
}
