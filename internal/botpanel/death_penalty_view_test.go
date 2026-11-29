package botpanel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestDeathPenaltyView checks a bot's live view as GET /api/bots writes it
// (viewOf) carries its death penalty level (#774), 0 included.
func TestDeathPenaltyView(t *testing.T) {
	at := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	for _, want := range []int32{0, 1, 15} {
		st := botregistry.Status{Live: &botclient.Status{At: at, Level: 40, DeathPenalty: want}}
		w := httptest.NewRecorder()
		writeJSON(w, http.StatusOK, viewOf(st))
		var got struct {
			Live map[string]json.RawMessage `json:"live"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		raw, ok := got.Live["death_penalty"]
		var n int32
		if !ok || json.Unmarshal(raw, &n) != nil || n != want {
			t.Errorf("death_penalty = %s (present %v), want %d", raw, ok, want)
		}
	}
}
