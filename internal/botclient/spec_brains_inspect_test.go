package botclient_test

import (
	"errors"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the inspect feature on the new brain (docs/new-brain.md section
// 2; the feature is internal/brain/feature_inspect.go).
//
// TestSpecInspection, the one spec the inspect carried, cannot pass on the
// inspect alone: it asks for the valuables ledger, a workshop's market state
// and the open recipe project, which belong to the features of the same
// names. It is retagged (inspect, kernel, valuables, workshop, project, the
// comment only) and registers with the last of them, project, which also
// moves its builder from newSpecOf to newSpecBuilt. TestSpecInspectionAnswers
// is the inspect's own spec until then: it asserts the same request, answers
// and ends on the model alone, on either brain, under the limits check.
func init() {
	registerSpecs(TestSpecInspectionAnswers)
}

// Features: inspect, kernel.
//
// The panel's inspect sends one RequestItemList of no rule for every inspect
// waiting, and answers each with the model: fresh once the server's ItemList
// is applied, stale at the deadline when none came, and stale at once when the
// session ends first. The parts of the features above are none while they are
// off.
func TestSpecInspectionAnswers(t *testing.T) {
	cfg := specConfig()
	s := newSpec(t, cfg)
	self := me(botclient.SorcererID, 41, 0)
	self.HP, self.MP, self.CP, self.MaxCP, self.Load, self.MaxLoad = 90, 80, 50, 60, 600, 1000
	items := botclient.ItemList{Items: []botclient.Item{
		{ObjectID: statusSword, TemplateID: botclient.ValuableSword, Count: 1, BodySlot: botclient.RightHandSlot},
		{ObjectID: statusSword + 1, TemplateID: 57, Count: 900},
	}}
	s.enter(self, items, knows(239),
		botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: botclient.SkillMight, Level: 1, Left: time.Minute}}})
	s.framesFor(5 * time.Second)

	// Two inspects share one request, and the list answers both fresh.
	first := processInspect(s)
	second := processInspect(s)
	if rule, p := s.next(time.Second); rule != "" || p != botwire.ClientPacket(botwire.ClientRequestItemList{}) {
		t.Fatalf("frame of the inspect = rule %q %#v, want RequestItemList of no rule", rule, p)
	}
	for _, f := range s.framesFor(time.Second) {
		if f == botwire.ClientPacket(botwire.ClientRequestItemList{}) {
			t.Fatal("a second RequestItemList for the second inspect")
		}
	}
	select {
	case <-first:
		t.Fatal("answered before the ItemList")
	default:
	}
	s.feed(items)
	for _, ch := range []<-chan botclient.Inspection{first, second} {
		in := processInspection(t, ch)
		if in.Stale || len(in.Items) != 2 || in.Items[0].ObjectID > in.Items[1].ObjectID || in.Level != 41 || in.Expertise != 1 ||
			len(in.Effects) != 1 || in.Effects[0].SkillID != botclient.SkillMight || in.WeightPenalty != 1 ||
			in.Valuables != nil || in.Workshop != nil || in.Project != nil || in.Shadow != nil {
			t.Fatalf("inspection %+v, want the model, fresh, with no part of a feature that is off", in)
		}
	}

	// With no ItemList the deadline answers it, stale.
	ch := processInspect(s)
	asked := s.now
	s.framesFor(5 * time.Second)
	if in := processInspection(t, ch); !in.Stale || in.At.Sub(asked) != 3*time.Second || len(in.Items) != 2 {
		t.Fatalf("unanswered inspect: stale %v after %s with %d items, want stale at the 3s deadline", in.Stale, in.At.Sub(asked), len(in.Items))
	}

	// The session's end answers one still waiting, and between sessions there
	// is no model to read.
	ch = processInspect(s)
	s.d.End(s.now)
	if in := processInspection(t, ch); !in.Stale || len(in.Items) != 2 {
		t.Fatalf("inspect at the end: stale %v with %d items, want the model as it stands, stale", in.Stale, len(in.Items))
	}
	if _, err := s.d.Bot().Inspect(time.Second); !errors.Is(err, botclient.ErrOffline) {
		t.Fatalf("inspect between sessions: %v, want ErrOffline", err)
	}
}
