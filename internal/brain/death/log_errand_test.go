package death

import (
	"log/slog"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// TestDiedRecordErrand holds the errand a death record names (#1690): the errand
// under way as the kernel answers it at the death, "" with none and with no answer,
// for a bot of no party.
func TestDiedRecordErrand(t *testing.T) {
	for _, tt := range []struct {
		name   string
		errand func() string
		want   string
	}{
		{name: "on an errand", errand: func() string { return "supply" }, want: "supply"},
		{name: "on none", errand: func() string { return "" }},
		{name: "not wired"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.d = New(Deps{
				World: r.w, Persona: r.persona, Cfg: r.cfg, Log: slog.New(slog.NewJSONHandler(r.log, nil)),
				Build: func() facts.Build { return facts.Build{} }, Errand: tt.errand,
			})
			r.settle()
			r.die(t0)
			if got := r.one("bot: died")["errand"]; got != tt.want {
				t.Errorf("errand = %v, want %q", got, tt.want)
			}
		})
	}
}
