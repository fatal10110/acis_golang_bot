package botregistry

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// guardStop is the error a bot ends with when the send guard stopped it, as
// Run returns it: the sentinel wrapped with the limit, the opcode and the gap.
func guardStop() error {
	return fmt.Errorf("%w: frames, opcode 0x0a, 31 frames in 1s: the stop line is 30", botclient.ErrSendLimit)
}

// TestSupervisorSendLimit: a bot the send guard stopped is offline with the
// limit as its reason, is logged at Error with what follows, and nothing
// restarts it by itself, not even past the cool-down; a person's spawn does.
func TestSupervisorSendLimit(t *testing.T) {
	logs := &records{}
	h := startSupervisor(t, openPanel(t, t.TempDir()), newClock(), 3, withLog(logs))
	_, r := h.create(t, "town", nil)
	err := guardStop()
	r.end <- err
	s := h.settle(t, "hz1", RunActive)

	if s.Online || s.Run != RunNone || !s.StoppedAt.Equal(t0) {
		t.Fatalf("after the guard's stop: online %v run %s stopped at %v", s.Online, s.Run, s.StoppedAt)
	}
	for _, want := range []string{botclient.ErrSendLimit.Error(), "frames", "opcode 0x0a"} {
		if !strings.Contains(s.StopReason, want) {
			t.Errorf("stop reason %q lacks %q", s.StopReason, want)
		}
	}

	got := logs.find("bot ended")
	if len(got) != 1 || got[0].Level != slog.LevelError || attr(got[0], "then") != "stays offline: send guard stop; a person may spawn it" ||
		!strings.Contains(attr(got[0], "err"), botclient.ErrSendLimit.Error()) {
		t.Fatalf("bot ended records %v, want one at ERROR then the guard stop's", got)
	}

	// Nothing starts it again: not the cool-down of repeated aborts, not the
	// watch, not a restart of the panel's bots (it is not marked online).
	h.watchTick(t, CoolDown)
	h.watchTick(t, CoolDown)
	h.noRun(t)
	if err := h.sup.Respawn(t.Context(), "hz1"); !errors.Is(err, ErrOffline) {
		t.Fatalf("Respawn of the stopped bot = %v, want ErrOffline", err)
	}
	h.noRun(t)

	// A person may start it.
	if err := h.sup.Spawn(t.Context(), "hz1"); err != nil {
		t.Fatalf("Spawn after the stop: %v", err)
	}
	r2 := h.next(t)
	if r2.Account != "hz1" {
		t.Fatalf("run of %s, want hz1", r2.Account)
	}
	if s := h.list(t)["hz1"]; !s.Online || s.StopReason != "" {
		t.Fatalf("after the spawn: online %v reason %q", s.Online, s.StopReason)
	}
	h.stop(t, r2)
}
