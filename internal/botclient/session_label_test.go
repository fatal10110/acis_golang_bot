package botclient

import (
	"bytes"
	"runtime/pprof"
	"strings"
	"testing"
)

// profileLabels returns the label set of the goroutine profile record whose
// stack holds marker: the record of the calling goroutine, when marker is a
// function on its stack. The goroutine profile (debug=1) prints a record's
// labels as `# labels: {"brain":"new"}`.
func profileLabels(t *testing.T, marker string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&buf, 1); err != nil {
		t.Fatal(err)
	}
	for rec := range strings.SplitSeq(buf.String(), "\n\n") {
		if !strings.Contains(rec, marker) {
			continue
		}
		for line := range strings.Lines(rec) {
			if labels, ok := strings.CutPrefix(line, "# labels: "); ok {
				return strings.TrimSpace(labels)
			}
		}
		return ""
	}
	t.Fatalf("no goroutine record holds %q", marker)
	return ""
}

// recordLabelsHere is the marker of profileLabels: it is on the stack of the
// goroutine that calls it, and is not inlined away.
//
//go:noinline
func recordLabelsHere(t *testing.T, into *string) {
	*into = profileLabels(t, "recordLabelsHere")
}

// TestSessionProfileLabel: a bot's goroutine carries one pprof label naming
// its brain, from the constructor it has, and so does the session's reader,
// which inherits it. The label is on Run's goroutine only for the run.
func TestSessionProfileLabel(t *testing.T) {
	for _, tt := range []struct {
		name  string
		build func(t *testing.T, b *Bot, seen *string)
		want  string
	}{
		{"present brain", func(t *testing.T, b *Bot, seen *string) {
			b.newBrain = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) *Brain {
				recordLabelsHere(t, seen)
				return NewBrain(w, q, out, c, cfg)
			}
		}, `{"brain":"present"}`},
		{"new brain", func(t *testing.T, b *Bot, seen *string) {
			b.newSession = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) (SessionBrain, error) {
				recordLabelsHere(t, seen)
				return NewBrain(w, q, out, c, cfg), nil
			}
		}, `{"brain":"new"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := &fakeNet{games: []gameScript{serverCloseEnd}, cancelAt: 1}
			b, clock, ctx := startBot(t, true, n)
			var brainSide, readerSide string
			tt.build(t, b, &brainSide)
			n.games[0].lag = func(<-chan struct{}) { recordLabelsHere(t, &readerSide) }
			if err := runBot(ctx, b, clock); err != nil {
				t.Fatalf("Run = %v, want nil", err)
			}
			if brainSide != tt.want {
				t.Errorf("labels where the brain is built = %q, want %q", brainSide, tt.want)
			}
			if readerSide != tt.want {
				t.Errorf("labels on the reader = %q, want %q", readerSide, tt.want)
			}
			checkJoined(t, n)
		})
	}
}
