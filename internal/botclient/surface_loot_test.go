package botclient

import (
	"testing"
	"time"
)

// TestGroundLoggedAccessors holds the accessors to the field the present
// brain's ground-pile line keeps.
func TestGroundLoggedAccessors(t *testing.T) {
	at := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	l := &botLink{}
	if !l.GroundLogged().IsZero() {
		t.Fatal("a new link has logged")
	}
	l.SetGroundLogged(at)
	if got := l.GroundLogged(); !got.Equal(at) || !l.groundLogged.Equal(at) {
		t.Errorf("GroundLogged = %v, field %v, want %v", got, l.groundLogged, at)
	}
}
