package project

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestKeptProjectOptionOff is that a project the Bot's book kept from an earlier session does not
// withhold its scroll from the sale while the option is off, as the present brain's projectScroll reads
// the option: the scroll goes to a workshop with the other sale scrolls, and the market keeps it for
// that. With the option on, the open project keeps it and the sale leaves it.
func TestKeptProjectOptionOff(t *testing.T) {
	tests := []struct {
		name    string
		enabled bool
		want    bool
	}{
		{name: "the option off: the scroll is a sale scroll", want: true},
		{name: "the option on: the project keeps the scroll", enabled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := open(t, rProd, prod, func(p *botclient.Persona) {
				p.Project.Enabled, p.Project.SellScrolls, p.Project.SellGrade = tt.enabled, true, 1
			}, adena(5000), scrollOf(15, scProd))
			if got := r.mk.SaleScroll(scProd); got != tt.want {
				t.Errorf("market SaleScroll = %v, want %v", got, tt.want)
			}
			if got := r.pj.Keeps(scProd); got == tt.want {
				t.Errorf("project Keeps = %v, want %v", got, !tt.want)
			}
			if kept := r.mk.Keeps(scProd) || r.pj.Keeps(scProd); !kept {
				t.Error("nothing keeps the scroll: the shop may sell it as junk")
			}
			if got := slices.Contains(r.pj.saleScrolls(), scProd); got != tt.want {
				t.Errorf("the sale's scrolls hold the project's scroll = %v, want %v", got, tt.want)
			}
		})
	}
}
