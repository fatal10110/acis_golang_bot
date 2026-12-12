package botclient_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDriverObserve checks that the hook sees exactly the frames Sent
// returns, in order, with their rules and instants.
func TestDriverObserve(t *testing.T) {
	s := newSpec(t, specConfig())
	var seen []botclient.Sent
	s.d.Observe(func(f botclient.Sent) { seen = append(seen, f) })
	s.enter(me(0, 20, 0))
	s.feed(vitals(10, 100))
	sent, err := s.d.PlayUntil(specStart.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(sent) == 0 || !reflect.DeepEqual(seen, sent) {
		t.Fatalf("observed %v, sent %v", seen, sent)
	}
}
