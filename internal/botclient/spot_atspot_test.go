package botclient

import "testing"

// TestSpotVisitAtSpot checks that the bot is back at a spot only once it
// arrived at one it holds or farms beside, not on the claim alone.
func TestSpotVisitAtSpot(t *testing.T) {
	tests := []struct {
		name                  string
		held, beside, arrived bool
		want                  bool
	}{
		{name: "no spot"},
		{name: "arrived flag without a spot", arrived: true},
		{name: "held, not arrived", held: true},
		{name: "beside, not arrived", beside: true},
		{name: "held and arrived", held: true, arrived: true, want: true},
		{name: "beside and arrived", beside: true, arrived: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := spotVisit{held: tt.held, beside: tt.beside, arrived: tt.arrived}
			if got := v.atSpot(); got != tt.want {
				t.Fatalf("atSpot() = %v, want %v", got, tt.want)
			}
		})
	}
}
