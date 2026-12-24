package brain

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"maps"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestBurstSkips: the EnterWorld burst frames NewWorld skipped are logged once
// an opcode and counted by frame, as the present brain does; a later skip in
// the world of an opcode the burst logged is counted and not logged again.
func TestBurstSkips(t *testing.T) {
	// Frames of an opcode with no body: each fails to decode.
	var burst [][]byte
	for range 300 {
		burst = append(burst, []byte{opcode.GameServerStopMove})
	}
	burst = append(burst, []byte{opcode.GameServerDie}, []byte{opcode.GameServerExtended, byte(opcode.GameServerExAutoSoulShot), 0})
	w, skips := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot", Burst: burst}, t0)
	if len(skips) != 3 {
		t.Fatalf("NewWorld skipped %d opcodes, want 3", len(skips))
	}
	var logs bytes.Buffer
	reg := botmetrics.NewRegistry()
	var cfg botclient.BrainConfig
	cfg.Metrics = reg.NewBot()
	cfg.SetLog(slog.New(slog.NewTextHandler(&logs, nil)))
	cfg.SetBurstSkips(skips)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, nil)

	want := map[string]uint64{"0x47": 300, "0x06": 1, "0xfe:0x0012": 1}
	if got := reg.Collect(t0).DecodeErrors; !maps.Equal(got, want) {
		t.Errorf("decode errors %v, want %v", got, want)
	}
	if n := strings.Count(logs.String(), "undecodable packet skipped"); n != 3 {
		t.Errorf("%d skip lines, want 3:\n%s", n, &logs)
	}
	if !strings.Contains(logs.String(), "opcode=0x47 length=1 count=300 in=burst") {
		t.Errorf("no line of the burst's StopMoves:\n%s", &logs)
	}

	// The world's skip of an opcode the burst logged is counted, not logged
	// again; one of another opcode is.
	for _, frame := range [][]byte{{opcode.GameServerStopMove}, {opcode.GameServerDie}, {opcode.GameServerAttack}} {
		if err := r.b.events([]botclient.Event{botclient.NewDecodeSkipped(frame, io.EOF)}, t0); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(logs.String(), "undecodable packet skipped"); n != 4 {
		t.Errorf("%d skip lines after the world's skips, want 4:\n%s", n, &logs)
	}
	if got := reg.Collect(t0).DecodeErrors["0x47"]; got != 301 {
		t.Errorf("0x47 counted %d, want 301", got)
	}
}

// TestRunConnLost: a lost connection ends the run with ErrConnLost, and the
// cause the session carries.
func TestRunConnLost(t *testing.T) {
	r := newRig(t, nil)
	err := r.b.events([]botclient.Event{botclient.NewConnLost(io.EOF)}, t0)
	if !errors.Is(err, botclient.ErrConnLost) || !errors.Is(err, io.EOF) {
		t.Errorf("err = %v, want ErrConnLost wrapping io.EOF", err)
	}
}
