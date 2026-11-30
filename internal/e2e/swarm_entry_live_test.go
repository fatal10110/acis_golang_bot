package e2e

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// swarmEntryBots is the swarm TestLiveSwarmEntry starts: every place a
// scenario has (MaxOnline).
const swarmEntryBots = MaxOnline

// TestLiveSwarmEntry starts a swarm of bots at once on the run's spaced
// gate, with the servers' accept filters on: every bot enters with no dial
// closed at accept, its game dial spaced only from the previous game dial,
// so the swarm enters in about one login spacing per bot (#854). A dial
// closed at accept would keep every bot of the run from dialing for the
// gate's quiet, which outlasts the scenario's bound.
func TestLiveSwarmEntry(t *testing.T) {
	t.Parallel()
	tg := Live(t)
	if tg.gate.MinSpacing() == 0 {
		t.Skip("the run's gate is allowlisted (" + EnvAllowlisted + "): the scenario checks the spaced gate")
	}
	ctx := scenarioCtx(t, 5*time.Minute)
	var closed atomic.Int32
	log := slog.New(closedCounter{Handler: slog.NewTextHandler(os.Stderr, nil), n: &closed})
	setup := botSetup{persona: partyPersona, log: log}
	start := time.Now()
	bots := make([]*botclient.Bot, swarmEntryBots)
	for i := range bots {
		acc, _ := tg.Account("se", i+1)
		bots[i] = runBotWith(t, ctx, tg, acc, setup)
	}
	due := start.Add(3 * time.Minute)
	for _, b := range bots {
		waitForBy(t, ctx, "the bot online", due, online(b))
		tg.Own(b.Status().Character, 0)
	}
	took := time.Since(start)
	if n := closed.Load(); n != 0 {
		t.Fatalf("%d dials closed at accept", n)
	}
	t.Logf("%d bots online in %s (%s each), login spacing %s, no dial closed at accept",
		len(bots), took.Round(time.Millisecond), (took / time.Duration(len(bots))).Round(time.Millisecond), tg.gate.Spacing())
}

// closedCounter counts the bots' "closed at accept" log lines
// (botclient.Bot logs one per dial closed at accept) and passes every line on.
type closedCounter struct {
	slog.Handler
	n *atomic.Int32
}

func (h closedCounter) Handle(ctx context.Context, r slog.Record) error {
	if strings.HasPrefix(r.Message, "closed at accept") {
		h.n.Add(1)
	}
	return h.Handler.Handle(ctx, r)
}

func (h closedCounter) WithAttrs(attrs []slog.Attr) slog.Handler {
	return closedCounter{Handler: h.Handler.WithAttrs(attrs), n: h.n}
}

func (h closedCounter) WithGroup(name string) slog.Handler {
	return closedCounter{Handler: h.Handler.WithGroup(name), n: h.n}
}
