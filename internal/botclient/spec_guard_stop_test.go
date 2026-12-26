package botclient_test

// The spec of the send guard's stop (docs/composition.md, "NB9, the seam and
// the guard"), seen from the session's end: a brain that floods past the
// guard's stop line has its frame dropped, ends the session with ErrSendLimit,
// and writes nothing more, not even its Logout. The row of the session ends
// table (sessionEnds) holds the error's identity; this holds what reaches the
// connection.

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() { registerSpecs(TestSpecGuardStopWritesNothingMore) }

// Features: kernel.
//
// TestSpecGuardStopWritesNothingMore: once the guard stopped, the brain's
// Logout is dropped with ErrSendLimit, so nothing is written, and Run returns
// the stop.
func TestSpecGuardStopWritesNothingMore(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login()
	s.floodGuard()
	s.d.Logout(s.now)
	sent := s.run(sessionSoon)
	if len(sent) != 0 {
		t.Errorf("frames written = %d, want none: the flood is swallowed and the Logout dropped", len(sent))
	}
	if sessionHas(t, sent, botwire.ClientLogout{}) {
		t.Error("the Logout went out through a stopped guard")
	}
	s.ended(botclient.ErrSendLimit)
	if err := s.guard.Send([]byte{0}); !errors.Is(err, botclient.ErrSendLimit) {
		t.Errorf("a later Send = %v, want ErrSendLimit", err)
	}
}
