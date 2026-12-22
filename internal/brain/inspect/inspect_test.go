package inspect

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

// rig is an Inspect over a world, with a send that records the frames and
// answers as the test says.
type rig struct {
	i      *Inspect
	w      *botclient.World
	logout facts.Logout
	// appearing is what the kernel's Appearing fact answers.
	appearing bool
	sent      []botclient.Action
	// paced makes send report that the frame bucket held the frame; err fails it.
	paced bool
	err   error
}

var (
	sword  = botclient.Item{ObjectID: 30, TemplateID: 2, Count: 1, Equipped: true, Enchant: 3}
	potion = botclient.Item{ObjectID: 20, TemplateID: 1060, Count: 14}
	listed = botclient.Item{ObjectID: 10, TemplateID: 57, Count: 900}
)

func newRig(t *testing.T, h Hooks) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: 7, Name: "Bot"}, t0)
	s := &w.Self
	s.ClassID, s.Level, s.HP, s.MaxHP, s.Load, s.MaxLoad = 11, 41, 90, 100, 600, 1000
	w.Apply(botclient.ItemList{Items: []botclient.Item{sword, potion}}, t0)
	r := &rig{w: w}
	r.i = New(Deps{
		World: w,
		Send: func(a botclient.Action, _ time.Time) (bool, error) {
			if r.err != nil {
				return false, r.err
			}
			if r.paced {
				return false, nil
			}
			r.sent = append(r.sent, a)
			return true, nil
		},
		Appearing: func() bool { return r.appearing },
		Logout:    &r.logout,
		Hooks:     h,
	})
	return r
}

// ask hands the inspect with deadline at to the rig at now and returns its reply.
func (r *rig) ask(now, at time.Time) chan botclient.Inspection {
	m := botclient.InspectMail(at)
	r.i.Asked(m, now)
	return m.Inspect()
}

// answered is the Inspection waiting on ch, false for none.
func answered(ch chan botclient.Inspection) (botclient.Inspection, bool) {
	select {
	case in, ok := <-ch:
		return in, ok
	default:
		return botclient.Inspection{}, false
	}
}

func (r *rig) wake(t *testing.T, now time.Time) {
	t.Helper()
	if err := r.i.Wake(now); err != nil {
		t.Fatal(err)
	}
}

// TestInspectAnswers is the table of how an inspect is answered: one
// RequestItemList, then the model once the ItemList that follows is applied,
// or the model as it stands, stale, at the deadline.
func TestInspectAnswers(t *testing.T) {
	deadline := t0.Add(3 * time.Second)
	retry := t0.Add(time.Second / botclient.FrameRate)
	tests := []struct {
		name string
		// run drives the rig with an inspect asked at t0 for the deadline,
		// and returns the reply and the instant of the answer.
		run       func(t *testing.T, r *rig, ch chan botclient.Inspection) time.Time
		deadline  time.Time
		wantSent  int
		wantStale bool
		wantItems []botclient.Item
	}{
		{
			name: "the ItemList answers it", deadline: deadline,
			run: func(t *testing.T, r *rig, ch chan botclient.Inspection) time.Time {
				r.wake(t, t0)
				if at, ok := r.i.Due(); !ok || !at.Equal(deadline) {
					t.Fatalf("due %v %v, want the deadline once asked", at, ok)
				}
				if _, ok := answered(ch); ok {
					t.Fatal("answered before the ItemList")
				}
				r.w.Apply(botclient.ItemList{Items: []botclient.Item{listed}}, t0.Add(80*time.Millisecond))
				r.i.Listed(t0.Add(80 * time.Millisecond))
				return t0.Add(80 * time.Millisecond)
			},
			wantSent: 1, wantItems: []botclient.Item{listed},
		},
		{
			name: "no ItemList: stale at the deadline", deadline: deadline,
			run: func(t *testing.T, r *rig, ch chan botclient.Inspection) time.Time {
				r.wake(t, t0)
				r.wake(t, deadline.Add(-time.Millisecond))
				if _, ok := answered(ch); ok {
					t.Fatal("answered before the deadline")
				}
				r.wake(t, deadline)
				return deadline
			},
			wantSent: 1, wantStale: true, wantItems: []botclient.Item{potion, sword},
		},
		{
			name: "a deadline past in the mailbox: stale at once, nothing sent", deadline: t0,
			run:       func(*testing.T, *rig, chan botclient.Inspection) time.Time { return t0 },
			wantStale: true, wantItems: []botclient.Item{potion, sword},
		},
		{
			name: "an ItemList before the ask answers with none sent", deadline: deadline,
			run: func(t *testing.T, r *rig, _ chan botclient.Inspection) time.Time {
				r.w.Apply(botclient.ItemList{Items: []botclient.Item{listed}}, t0)
				r.i.Listed(t0)
				r.wake(t, t0)
				return t0
			},
			wantItems: []botclient.Item{listed},
		},
		{
			name: "the frame bucket holds it: it goes out on the next wake", deadline: deadline,
			run: func(t *testing.T, r *rig, _ chan botclient.Inspection) time.Time {
				r.paced = true
				r.wake(t, t0)
				if at, ok := r.i.Due(); !ok || !at.Equal(retry) {
					t.Fatalf("due %v %v, want the retry %v", at, ok, retry)
				}
				r.wake(t, retry.Add(-time.Millisecond))
				r.paced = false
				r.wake(t, retry)
				r.w.Apply(botclient.ItemList{Items: []botclient.Item{listed}}, retry)
				r.i.Listed(retry)
				return retry
			},
			wantSent: 1, wantItems: []botclient.Item{listed},
		},
		{
			name: "the session ends first: the model as it stands, stale", deadline: deadline,
			run: func(t *testing.T, r *rig, _ chan botclient.Inspection) time.Time {
				r.wake(t, t0)
				r.i.End(t0.Add(time.Second))
				return t0.Add(time.Second)
			},
			wantSent: 1, wantStale: true, wantItems: []botclient.Item{potion, sword},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, Hooks{})
			ch := r.ask(t0, tt.deadline)
			at := tt.run(t, r, ch)
			in, ok := answered(ch)
			if !ok {
				t.Fatal("no inspection")
			}
			if !in.At.Equal(at) || in.Stale != tt.wantStale || !reflect.DeepEqual(in.Items, tt.wantItems) {
				t.Errorf("answered at %v stale %v items %v, want %v %v %v", in.At, in.Stale, in.Items, at, tt.wantStale, tt.wantItems)
			}
			if len(r.sent) != tt.wantSent {
				t.Fatalf("%d frames sent, want %d", len(r.sent), tt.wantSent)
			}
			for _, a := range r.sent {
				if a.Kind() != botclient.ActItemList || !reflect.DeepEqual(a.Payload(), botwire.EncodeRequestItemList()) {
					t.Errorf("frame %v %x, want the RequestItemList", a.Kind(), a.Payload())
				}
			}
			if _, ok := r.i.Due(); ok {
				t.Error("still due after the answer")
			}
		})
	}
}

// TestInspectTwoShareOneRequest holds that inspects waiting together send one
// RequestItemList, are due at the earliest deadline, and each get an
// Inspection that shares no slice with the others.
func TestInspectTwoShareOneRequest(t *testing.T) {
	deadline := t0.Add(3 * time.Second)
	r := newRig(t, Hooks{})
	first, second := r.ask(t0, deadline), r.ask(t0, deadline.Add(-time.Second))
	if at, ok := r.i.Due(); !ok || !at.Equal(t0) {
		t.Fatalf("due %v %v, want the send's wake", at, ok)
	}
	r.wake(t, t0)
	if at, ok := r.i.Due(); !ok || !at.Equal(deadline.Add(-time.Second)) {
		t.Fatalf("due %v %v, want the earlier deadline", at, ok)
	}
	r.i.Listed(t0)
	a, aok := answered(first)
	b, bok := answered(second)
	if !aok || !bok || len(r.sent) != 1 {
		t.Fatalf("answers %v %v, %d frames, want both and one frame", aok, bok, len(r.sent))
	}
	a.Items[0].Count = 99
	if b.Items[0].Count == 99 {
		t.Error("the inspections share their items")
	}
}

// TestInspectHeld holds the request while a logout, a landing or a shop or
// market visit holds it: it is retried at the frame rate, goes out when the
// hold ends, and the deadline answers a held one stale.
func TestInspectHeld(t *testing.T) {
	step := time.Second / botclient.FrameRate
	var shop, market bool
	h := Hooks{Shop: func() bool { return shop }, Market: func() bool { return market }}
	tests := []struct {
		name string
		hold func(r *rig, on bool)
	}{
		{"landing", func(r *rig, on bool) { r.appearing = on }},
		{"logout requested", func(r *rig, on bool) { r.logout.Requested = on }},
		{"logout pending", func(r *rig, on bool) { r.logout.Pending = on }},
		{"shop visit", func(_ *rig, on bool) { shop = on }},
		{"market visit", func(_ *rig, on bool) { market = on }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deadline := t0.Add(3 * time.Second)
			r := newRig(t, h)
			ch := r.ask(t0, deadline)
			tt.hold(r, true)
			r.wake(t, t0)
			if at, ok := r.i.Due(); len(r.sent) != 0 || !ok || !at.Equal(t0.Add(step)) {
				t.Fatalf("%d frames, due %v %v, want none and the retry at the frame rate", len(r.sent), at, ok)
			}
			tt.hold(r, false)
			r.wake(t, t0.Add(step))
			if len(r.sent) != 1 {
				t.Fatalf("%d frames after the hold ended, want the request", len(r.sent))
			}
			if _, ok := answered(ch); ok {
				t.Fatal("answered before the ItemList")
			}
		})
		t.Run(tt.name+" to the deadline", func(t *testing.T) {
			deadline := t0.Add(time.Second)
			r := newRig(t, h)
			ch := r.ask(t0, deadline)
			tt.hold(r, true)
			defer tt.hold(r, false)
			for now := t0; now.Before(deadline); now = now.Add(step) {
				r.wake(t, now)
			}
			r.wake(t, deadline)
			if in, ok := answered(ch); !ok || !in.Stale || len(r.sent) != 0 {
				t.Fatalf("answer %v %v with %d frames, want stale and none sent", ok, in.Stale, len(r.sent))
			}
		})
	}
}

// TestInspectSendError holds that a failed send ends the loop with its error
// and leaves the inspect unanswered for the session's end.
func TestInspectSendError(t *testing.T) {
	r := newRig(t, Hooks{})
	ch := r.ask(t0, t0.Add(3*time.Second))
	boom := errors.New("write")
	r.err = boom
	if err := r.i.Wake(t0); !errors.Is(err, boom) {
		t.Fatalf("Wake = %v, want the send's error", err)
	}
	r.i.End(t0)
	if in, ok := answered(ch); !ok || !in.Stale {
		t.Fatalf("answer %v %v after the end, want stale", ok, in.Stale)
	}
}

// TestInspectionHolds the model's part of the Inspection and the hooks' parts.
func TestInspectionHolds(t *testing.T) {
	ledger := []botclient.HeldValuable{{TemplateID: 2, Carried: 1}}
	workshop := botclient.WorkshopInspection{Farms: true, Sales: 5}
	project := botclient.ProjectInspection{Recipe: 8}
	shadow := botclient.ShadowInspection{}
	on := Hooks{
		Valuables: func() []botclient.HeldValuable { return ledger },
		Workshop:  func(time.Time) (botclient.WorkshopInspection, bool) { return workshop, true },
		Project:   func() (botclient.ProjectInspection, bool) { return project, true },
		Shadow:    func(time.Time) (botclient.ShadowInspection, bool) { return shadow, true },
	}
	none := Hooks{
		Workshop: func(time.Time) (botclient.WorkshopInspection, bool) { return botclient.WorkshopInspection{}, false },
		Project:  func() (botclient.ProjectInspection, bool) { return botclient.ProjectInspection{}, false },
		Shadow:   func(time.Time) (botclient.ShadowInspection, bool) { return botclient.ShadowInspection{}, false },
	}
	tests := []struct {
		name string
		h    Hooks
		want func(in botclient.Inspection) bool
	}{
		{"the features are off", Hooks{}, func(in botclient.Inspection) bool {
			return in.Valuables == nil && in.Workshop == nil && in.Project == nil && in.Shadow == nil
		}},
		{"the features have none", none, func(in botclient.Inspection) bool {
			return in.Valuables == nil && in.Workshop == nil && in.Project == nil && in.Shadow == nil
		}},
		{"the features hold", on, func(in botclient.Inspection) bool {
			return reflect.DeepEqual(in.Valuables, ledger) && reflect.DeepEqual(in.Workshop, &workshop) &&
				reflect.DeepEqual(in.Project, &project) && reflect.DeepEqual(in.Shadow, &shadow)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.h)
			r.w.Apply(botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{
				{SkillID: 1040, Level: 1, Permanent: true},
				{SkillID: 1068, Level: 2, Left: time.Minute},
			}}, t0)
			r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.ExpertiseSkill, Level: 3, Passive: true}}}, t0)
			ch := r.ask(t0, t0)
			in, _ := answered(ch)
			if !tt.want(in) {
				t.Errorf("hooks' parts %+v", in)
			}
			if in.ClassID != 11 || in.Level != 41 || in.HP != 90 || in.MaxHP != 100 || in.Load != 600 || in.MaxLoad != 1000 ||
				in.WeightPenalty != botclient.WeightBand(600, 1000) || in.Expertise != 3 {
				t.Errorf("vitals %+v", in)
			}
			if len(in.Effects) != 2 || in.Effects[0].SkillID > in.Effects[1].SkillID {
				t.Fatalf("effects %+v, want two by skill id", in.Effects)
			}
			for _, e := range in.Effects {
				if e.Permanent && e.Left != 0 || !e.Permanent && e.Left != time.Minute {
					t.Errorf("effect %+v, want Left counted from At (a minute) or permanent", e)
				}
			}
		})
	}
}

// TestInspectHooksAreSet holds that a feature above sets its fact through
// Hooks and Wake reads it at the call.
func TestInspectHooksAreSet(t *testing.T) {
	r := newRig(t, Hooks{})
	r.ask(t0, t0.Add(time.Second))
	held := true
	r.i.Hooks().Shop = func() bool { return held }
	r.wake(t, t0)
	if len(r.sent) != 0 {
		t.Fatal("sent while the shop hook holds")
	}
	held = false
	r.wake(t, t0.Add(time.Second/botclient.FrameRate))
	if len(r.sent) != 1 {
		t.Fatalf("%d frames after the hook let go, want the request", len(r.sent))
	}
}

// TestNilInspect calls every exported method of a nil *Inspect, which is the
// feature off (docs/new-brain.md section 1): none may panic, and each answers
// as a brain with no inspect: Hooks nil, Due none, the mail's reply closed.
func TestNilInspect(t *testing.T) {
	var i *Inspect
	v := reflect.ValueOf(i)
	if v.NumMethod() == 0 {
		t.Fatal("Inspect has no exported method")
	}
	for n := range v.NumMethod() {
		m := v.Type().Method(n)
		t.Run(m.Name, func(t *testing.T) {
			fn := v.Method(n)
			args := make([]reflect.Value, fn.Type().NumIn())
			for j := range args {
				args[j] = reflect.Zero(fn.Type().In(j))
			}
			fn.Call(args)
		})
	}
	if i.Hooks() != nil {
		t.Error("Hooks of a nil Inspect is not nil")
	}
	if _, ok := i.Due(); ok {
		t.Error("a nil Inspect is due")
	}
	if err := i.Wake(t0); err != nil {
		t.Errorf("Wake of a nil Inspect = %v", err)
	}
	m := botclient.InspectMail(t0.Add(time.Second))
	i.Asked(m, t0)
	if _, ok := <-m.Inspect(); ok {
		t.Error("a nil Inspect answered the mail instead of closing its reply")
	}
}
