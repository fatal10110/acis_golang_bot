package kit

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func TestBuffWeapon(t *testing.T) {
	gated := []botclient.Buff{{}, {Weapons: []string{"SWORD"}}}
	tests := []struct {
		name  string
		buffs []botclient.Buff
		want  string
		reads int
	}{
		{name: "no buffs", want: "", reads: 0},
		{name: "no gate", buffs: []botclient.Buff{{}, {}}, want: "", reads: 0},
		{name: "a gated buff reads the kind", buffs: gated, want: "BOW", reads: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reads := 0
			got := BuffWeapon(tt.buffs, func() string { reads++; return "BOW" })
			if got != tt.want || reads != tt.reads {
				t.Errorf("BuffWeapon = %q after %d reads, want %q after %d", got, reads, tt.want, tt.reads)
			}
		})
	}
}
