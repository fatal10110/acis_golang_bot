package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestStartLedger (DH3): the wiring's ledger goroutine has built a ledger
// by the time its stop returns, and stop ends and joins it; without a
// registry nothing starts.
func TestStartLedger(t *testing.T) {
	startLedger(nil, botclient.SystemClock{})()
	stores := botclient.NewStoreRegistry(nil, nil, 5, 150)
	stop := startLedger(stores, botclient.SystemClock{})
	stop()
	if stores.Ledger() == nil {
		t.Fatal("no ledger built")
	}
}
