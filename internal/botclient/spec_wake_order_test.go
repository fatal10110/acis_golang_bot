package botclient_test

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: session end, process stalls.
//
// The bot's process stalls with a Logout unanswered, and the server's answer
// is read after the Logout's deadline passed: the timer's wake and the queue
// are both ready, and the queue is applied first. The session ends as
// answered, not as unanswered (#1287).
func TestSpecQueuedEventsComeBeforeAWake(t *testing.T) {
	tests := []struct {
		name  string
		queue botclient.Event
		want  error
	}{
		{"the Logout's answer is queued", botclient.LeaveWorld{}, nil},
		{"nothing is queued", nil, botclient.ErrLogoutTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSessionSpec(t, specConfig())
			s.login()
			s.loggingOut()
			if tt.queue != nil {
				if err := s.d.Queued(tt.queue); err != nil {
					t.Fatal(err)
				}
			}
			s.run(botclient.SessionLogoutTimeout + sessionSoon)
			s.ended(tt.want)
		})
	}
}
