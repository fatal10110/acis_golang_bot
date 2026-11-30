package botpanel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestTownView checks a bot's live view as GET /api/bots writes it
// (viewOf) carries its town's point, name and whether it is in the town
// (#844), the name and the flag absent when unset.
func TestTownView(t *testing.T) {
	giran := &botclient.Point{X: 83400, Y: 147900, Z: -3400}
	tests := []struct {
		name string
		st   botclient.Status
		want string
	}{
		{
			name: "in", st: botclient.Status{Town: giran, TownName: "Giran", InTown: true},
			want: `"town":{"x":83400,"y":147900,"z":-3400},"town_name":"Giran","in_town":true,`,
		},
		{
			name: "near", st: botclient.Status{Town: giran, TownName: "Giran"},
			want: `"town":{"x":83400,"y":147900,"z":-3400},"town_name":"Giran",`,
		},
		{
			name: "far", st: botclient.Status{Town: giran},
			want: `"town":{"x":83400,"y":147900,"z":-3400},"preset"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.st.Preset = "fighter"
			w := httptest.NewRecorder()
			writeJSON(w, http.StatusOK, viewOf(botregistry.Status{Live: &tt.st}))
			if body := w.Body.String(); !strings.Contains(body, tt.want) {
				t.Fatalf("view %s\nwant it to hold %s", body, tt.want)
			}
		})
	}
}
