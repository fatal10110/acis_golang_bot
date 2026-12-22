package botclient_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The specs of the ground-pile line (#1391): a bot with more than a set number
// of items in sight says what they are, at most once in a while.

const (
	pileLine     = "ground pile in sight"
	pileFiller   = 1806
	pileFirstObj = 0x30001000
	pileSlack    = 30 * time.Second // beyond the tick and its jitter
)

// pileSpec is a bot that has n items in sight: adena of them adena, gear
// wearable ones, the rest filler; its log goes to buf.
func pileSpec(t *testing.T, buf *bytes.Buffer, n, adena, gear int) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Travel = botclient.GroundLogTravel()
	cfg.Persona.Loot.Ground = botclient.GroundNone
	log := slog.New(slog.NewTextHandler(buf, nil))
	var s *spec
	if onNewBrain(t) {
		// The new brain takes its logger from the configuration it is built
		// with, which the driver gives the builder.
		s = newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, _ func(botclient.Sender) botclient.Stepped) botclient.Stepped {
			cfg.SetLog(log)
			return brain.NewPartial(w, q, out, clock, cfg)
		})
	} else {
		s = newSpecOf(t, cfg, botclient.LoggingBrain(log))
	}
	s.pile(n, adena, gear)
	return s
}

// pile is the session's entry, with n items in sight (see pileSpec).
func (s *spec) pile(n, adena, gear int) {
	s.t.Helper()
	s.enter(me(0, 20, 0))
	var evs []botclient.Event
	for i := range n {
		tpl := int32(pileFiller)
		switch {
		case i < adena:
			tpl = botclient.AdenaTemplate
		case i < adena+gear:
			tpl = botclient.GroundLogGear
		}
		evs = append(evs, seen(lies(pileFirstObj+int32(i), tpl, 20)))
	}
	for len(evs) > 0 { // the queue holds a batch at a time
		k := min(len(evs), 64)
		s.feed(evs[:k]...)
		evs = evs[k:]
	}
}

// gone is the pickup of count items of a pile that began at pileFirstObj.
func gone(from, count int) []botclient.Event {
	var evs []botclient.Event
	for i := from; i < from+count; i++ {
		evs = append(evs, botclient.GetItem{ObjectID: pileFirstObj + int32(i)})
	}
	return evs
}

// Features: loot.
//
// A pile over the threshold is logged once, with what it is made of; a pile
// of exactly the threshold is not.
func TestSpecGroundLogOverThreshold(t *testing.T) {
	for _, tt := range []struct {
		name  string
		items int
		lines int
	}{
		{"at the threshold", botclient.GroundLogOver, 0},
		{"one over it", botclient.GroundLogOver + 1, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			s := pileSpec(t, &buf, tt.items, 100, 40)
			s.framesFor(time.Minute)
			if n := strings.Count(buf.String(), pileLine); n != tt.lines {
				t.Fatalf("%d lines, want %d: %s", n, tt.lines, buf.String())
			}
			if tt.lines == 0 {
				return
			}
			for _, want := range []string{
				fmt.Sprintf("items=%d", tt.items), "adena=100", "equippable=40", fmt.Sprintf("other=%d", tt.items-140),
				fmt.Sprintf("top=%d:%d,%d:100,%d:40", pileFiller, tt.items-140, botclient.AdenaTemplate, botclient.GroundLogGear),
				"at=0,0,0",
			} {
				if !strings.Contains(buf.String(), want) {
					t.Errorf("line does not say %q: %s", want, buf.String())
				}
			}
		})
	}
}

// Features: loot.
//
// A bot that stays by the pile says it again only once the spacing is up, and
// a pile that falls under the threshold is not logged at all.
func TestSpecGroundLogSpacing(t *testing.T) {
	var buf bytes.Buffer
	s := pileSpec(t, &buf, botclient.GroundLogOver+100, 0, 0)
	lines := func() int { return strings.Count(buf.String(), pileLine) }
	s.framesFor(time.Minute)
	if n := lines(); n != 1 {
		t.Fatalf("%d lines after a minute, want 1", n)
	}
	s.framesFor(botclient.GroundLogEvery - 2*time.Minute)
	if n := lines(); n != 1 {
		t.Fatalf("%d lines inside the spacing, want 1", n)
	}
	s.framesFor(2*time.Minute + pileSlack)
	if n := lines(); n != 2 {
		t.Fatalf("%d lines after the spacing, want 2", n)
	}
	// The pile falls under the threshold: the next due line is not written.
	s.feed(gone(0, 101)...)
	s.framesFor(botclient.GroundLogEvery + pileSlack)
	if n := lines(); n != 2 {
		t.Fatalf("%d lines under the threshold, want 2", n)
	}
	// It grows over again: the line is due at once.
	var evs []botclient.Event
	for i := range 2 {
		evs = append(evs, seen(lies(pileFirstObj+0x10000+int32(i), pileFiller, 20)))
	}
	s.feed(evs...)
	s.framesFor(pileSlack)
	if n := lines(); n != 3 {
		t.Fatalf("%d lines after the pile grew over again, want 3", n)
	}
}

// Features: loot.
//
// The spacing is the bot's, not the session's: a bot that reconnects into the
// pile says nothing inside the 10 minutes of its last line, and one line after.
func TestSpecGroundLogSpacingAcrossSessions(t *testing.T) {
	var buf bytes.Buffer
	n := botclient.GroundLogOver + 100
	s := pileSpec(t, &buf, n, 0, 0)
	lines := func() int { return strings.Count(buf.String(), pileLine) }
	s.framesFor(time.Minute)
	if got := lines(); got != 1 {
		t.Fatalf("%d lines in the first session, want 1", got)
	}
	s.d.End(s.now) // the connection is lost, and the bot enters again
	s.pile(n, 0, 0)
	s.framesFor(botclient.GroundLogEvery / 2)
	if got := lines(); got != 1 {
		t.Fatalf("%d lines after the reconnect inside the spacing, want 1", got)
	}
	s.framesFor(botclient.GroundLogEvery/2 + pileSlack)
	if got := lines(); got != 2 {
		t.Fatalf("%d lines after the spacing, want 2", got)
	}
}
