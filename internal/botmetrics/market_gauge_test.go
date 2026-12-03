package botmetrics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestHandlerMarketGauges: Handler serves the market board's gauges as
// "market", read from the source at each request, and zero gauges without
// one.
func TestHandlerMarketGauges(t *testing.T) {
	r := NewRegistry()
	h := Handler(r)
	market := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, VarsPath, nil))
		var vars map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &vars); err != nil {
			t.Fatalf("decode %s: %v", rec.Body, err)
		}
		return string(vars["market"])
	}
	if got, want := market(), `{"demand_items":0,"demand_customers":0,"workshop_wants":0,"want_claims":0}`; got != want {
		t.Errorf("market without a source = %s, want %s", got, want)
	}
	g := MarketBoard{DemandItems: 3, DemandCustomers: 2, WorkshopWants: 4, WantClaims: 1}
	r.SetMarketBoard(func() MarketBoard { return g })
	if got, want := market(), `{"demand_items":3,"demand_customers":2,"workshop_wants":4,"want_claims":1}`; got != want {
		t.Errorf("market = %s, want %s", got, want)
	}
	g.WantClaims = 5
	if got, want := market(), `{"demand_items":3,"demand_customers":2,"workshop_wants":4,"want_claims":5}`; got != want {
		t.Errorf("market after a change = %s, want %s", got, want)
	}
}
