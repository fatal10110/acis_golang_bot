package botpanel

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestInspectShadowView checks the shadow weapon line of an inspect
// (docs/multisell.md section 3): the worn shadow weapon, its mana left,
// the weapon kept for its expiry and the renewal; no key without one.
func TestInspectShadowView(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   botclient.Inspection
		want string
	}{
		{
			name: "renewed, a weapon kept",
			in:   botclient.Inspection{At: at, Shadow: &botclient.ShadowInspection{TemplateID: 70, ManaLeft: 95, Kept: 2, Renews: true}},
			want: `{"id":70,"name":"Claymore","mana_left":95,"kept":2,"kept_name":"Long Sword","renews":true}`,
		},
		{
			name: "nothing kept",
			in:   botclient.Inspection{At: at, Shadow: &botclient.ShadowInspection{TemplateID: 70, ManaLeft: 250}},
			want: `{"id":70,"name":"Claymore","mana_left":250}`,
		},
		{name: "none", in: botclient.Inspection{At: at}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(inspectViewOf(tt.in, inspectFresh, testCatalog()))
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["shadow"]); got != tt.want {
				t.Fatalf("shadow = %s, want %s", got, tt.want)
			}
		})
	}
}
