package botclient_test

import (
	"errors"
	"io"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
)

// TestDriverFromOutside checks that the external test package can build a
// driver, hand it a fake clock and name what Run returns.
func TestDriverFromOutside(t *testing.T) {
	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	rng := rand.New(rand.NewPCG(1, 2))
	ch, err := botclient.NewCharacter(botnames.DefaultMarker, "bot1", rng)
	if err != nil {
		t.Fatal(err)
	}
	clock := botclient.NewFakeClock(start.Add(-time.Hour))
	d, err := botclient.NewDriver(botclient.SessionConfig{Clock: clock}, "bot1", botclient.BotConfig{Character: ch}, rng, start, botclient.NewBrain)
	if err != nil {
		t.Fatal(err)
	}
	d.Enter(start, botclient.Self{ObjectID: 1, Name: "bot1"})
	if got := clock.Now(); !got.Equal(start) {
		t.Fatalf("clock at %s, want the driver's start %s", got, start)
	}
	if err := d.Lost(start, io.EOF); !errors.Is(err, botclient.ErrConnLost) || !errors.Is(err, io.EOF) {
		t.Fatalf("Lost = %v, want ErrConnLost wrapping EOF", err)
	}
}
