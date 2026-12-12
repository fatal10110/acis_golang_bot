package botpanel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDemandRoute (DH3): GET /api/demand shows the ledger's top items,
// named, in its order; an empty ledger before the first build; and
// {"enabled": false} without a registry.
func TestDemandRoute(t *testing.T) {
	p, get := marketPanel(t, nil)
	l := &botclient.Ledger{Built: marketAt, Items: []botclient.LedgerItem{
		{Item: 70, Source: botclient.SourceCrafted, Customers: 3, Units: 3, Supply: 1, Outstanding: 2, Worth: 160000, Recipe: 900},
		{Item: 500, Source: botclient.SourceDropped, Customers: 1, Units: 1, Outstanding: 1, Worth: 20000, Monsters: []int32{20001, 20002}},
		{Item: 17, Source: botclient.SourceBought, Customers: 2, Units: 13, Supply: 13, Worth: 5},
	}}
	p.ledger = func() *botclient.Ledger { return l }
	sameJSON(t, get("/api/demand"), `{"enabled":true,"built":"2026-12-03T10:00:00Z","items":3,"top":[
		{"id":70,"name":"Claymore","source":"crafted","customers":3,"units":3,"supply":1,"outstanding":2,"worth":160000,"recipe":900,"monsters":[]},
		{"id":500,"name":"Great Helmet","source":"dropped","customers":1,"units":1,"supply":0,"outstanding":1,"worth":20000,"monsters":[20001,20002]},
		{"id":17,"name":"Wooden Arrow","source":"bought","customers":2,"units":13,"supply":13,"outstanding":0,"worth":5,"monsters":[]}]}`)

	// ?item= shows the items asked, in that order, however low they rank;
	// one the ledger lacks is left out.
	sameJSON(t, get("/api/demand?item=17&item=999&item=70"), `{"enabled":true,"built":"2026-12-03T10:00:00Z","items":3,"top":[
		{"id":17,"name":"Wooden Arrow","source":"bought","customers":2,"units":13,"supply":13,"outstanding":0,"worth":5,"monsters":[]},
		{"id":70,"name":"Claymore","source":"crafted","customers":3,"units":3,"supply":1,"outstanding":2,"worth":160000,"recipe":900,"monsters":[]}]}`)
	for _, q := range []string{"item=x", "item=", strings.Repeat("item=1&", demandTop+1)} {
		rec := httptest.NewRecorder()
		mux := http.NewServeMux()
		p.routes(mux)
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/demand?"+q, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET /api/demand?%.20s = %d %s, want 400", q, rec.Code, rec.Body)
		}
	}

	p.ledger = ledgerOf(botclient.NewStoreRegistry(nil, nil, 5, 150))
	sameJSON(t, get("/api/demand"), `{"enabled":true,"items":0,"top":[]}`)

	p.ledger = ledgerOf(nil)
	if got, want := get("/api/demand"), `{"enabled":false}`; strings.TrimSpace(got) != want {
		t.Errorf("without a registry %s, want %s", got, want)
	}
}
