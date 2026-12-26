package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// GuardedSender is a send guard over out that starts to play at now, for the
// specs of the session's ends (spec_session_test.go, spec_guard_stop_test.go):
// the guard Bot.play puts between the brain and the connection.
func GuardedSender(out Sender, clock Clock, now time.Time, m *botmetrics.Bot) Sender {
	return newSendGuard(out, clock, now, m, nil)
}
