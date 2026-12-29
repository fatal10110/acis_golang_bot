package workshop

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestRosterSettle (#1653): for rosterSettle from its session's start a workshop with a full book
// deletes nothing and takes no scroll for the full page, whatever the roster counts; then it does.
// A shelf of a workshop never started (the other tests') waits for nothing.
func TestRosterSettle(t *testing.T) {
	for _, tt := range []struct {
		name  string
		after time.Duration
		want  bool
	}{
		{name: "at the start", after: 0},
		{name: "just before", after: rosterSettle - time.Second},
		{name: "settled", after: rosterSettle, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := fullBook(t, nil)
			r.ws.Start(t0)
			r.now = t0.Add(tt.after)
			if got := r.ws.BuysScroll(wsHelmScroll); got != tt.want {
				t.Errorf("BuysScroll = %v, want %v", got, tt.want)
			}
			if got := r.ws.Learnable(wsShieldRcp); got != tt.want {
				t.Errorf("Learnable = %v, want %v", got, tt.want)
			}
			want := int32(0)
			if tt.want {
				want = wsShieldScroll
			}
			if got := r.ws.Learn(botclient.LearnResult{}); got != want {
				t.Errorf("Learn = %d, want %d", got, want)
			}
			victim, _, ok := r.ws.Room(wsShieldScroll)
			if (victim == rcp(gearA)) != tt.want || ok != tt.want {
				t.Errorf("Room = %d, %v, want a victim %v", victim, ok, tt.want)
			}
		})
	}
}
