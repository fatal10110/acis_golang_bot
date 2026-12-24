package botpanel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestBrainView: a bot's view in the list (viewOf, as GET /api/bots writes it) names its brain when the
// supervisor does, running or not, and has no brain key when it does not (a list of an older
// supervisor, a test supervisor).
func TestBrainView(t *testing.T) {
	for _, tt := range []struct {
		name  string
		brain string
		want  string
	}{
		{"new", "new", "new"},
		{"present", "present", "present"},
		{"none", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeJSON(w, http.StatusOK, viewOf(botregistry.Status{Brain: tt.brain}))
			var got map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			raw, ok := got["brain"]
			var s string
			if ok {
				_ = json.Unmarshal(raw, &s)
			}
			if s != tt.want || ok != (tt.want != "") {
				t.Errorf("brain = %s (present %v), want %q", raw, ok, tt.want)
			}
		})
	}
}
