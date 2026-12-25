package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDropRates (#1549): the drop rates in effect are the spot registry's, the
// stock 1s without one.
func TestDropRates(t *testing.T) {
	cfg := &botclient.BrainConfig{}
	if got := DropRates(cfg); got != botclient.DefaultDropRates() {
		t.Errorf("rates %+v without a registry, want the stock ones", got)
	}
	cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	cfg.Spots.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if got := DropRates(cfg); got != (botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}) {
		t.Errorf("rates %+v with a registry, want its own", got)
	}
}
