package botpanel

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// marketAt is the time the market tests read the board at.
var marketAt = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

// fixedBoard is a board's report: two demanded items, a want with claims,
// listings of each kind and two open hand-overs.
func fixedBoard() botclient.MarketReport {
	return botclient.MarketReport{
		Version: 42,
		Demand: []botclient.DemandReport{
			{Item: 70, Customers: 2, Units: 2, Most: 150000},
			{Item: 1060, Customers: 1, Units: 20, Most: 40},
		},
		Customers: 2,
		Wants: []botclient.WantReport{
			{Item: 500, Units: 3, Price: 3500, Workshops: []int32{4, 5}, Hunting: []int32{20}, Found: []int32{21}},
			{Item: 501, Units: 1, Price: 10, Workshops: []int32{5}},
		},
		WantPieces: 3, Claims: 2,
		Listings: []botclient.ListingReport{
			{Item: 17, SellUnits: 13, SellPrice: 5, BuyUnits: 15, BuyPrice: 4},
			{Item: 70, SellUnits: 1, SellPrice: 160000, Crafts: 1, CraftFee: 9000},
		},
		Stores:      4,
		ScrollHunts: []botclient.ScrollHuntCount{{Item: 500, Hunts: 3, Parties: 1, Found: 2}},
		Handovers: []botclient.HandoverReport{
			{ID: 1, Customer: 10, Recipe: 900, State: "posted"},
			{ID: 3, Customer: 11, Crafter: 4, Price: 250, Recipe: 910, Town: 1, State: "claimed"},
			{ID: 4, Customer: 12, Crafter: 4, Items: 2, State: "ready"},
		},
	}
}

// marketPanel is a panel whose board reads board, nil for none, at
// marketAt; get serves it a GET of path.
func marketPanel(t *testing.T, board func(time.Time) botclient.MarketReport) (p *Panel, get func(path string) string) {
	t.Helper()
	gate := botclient.NewLoginGate(botclient.SystemClock{}, rand.New(rand.NewPCG(1, 2)))
	p = &Panel{cfg: Config{Gate: gate, Metrics: botmetrics.NewRegistry(), Catalog: testCatalog()}, board: board, now: func() time.Time { return marketAt }}
	mux := http.NewServeMux()
	p.routes(mux)
	return p, func(path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
}

// sameJSON fails t unless got and want hold the same JSON value.
func sameJSON(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("decode %s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("decode want %s: %v", want, err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestMarketRoute checks GET /api/market (DH2): a fixed board's demand,
// wants with their claims, listings and open hand-overs, named by the
// catalog, read at the panel's time; an empty board of a registry; and
// {"enabled": false} without a registry.
func TestMarketRoute(t *testing.T) {
	var read []time.Time
	_, get := marketPanel(t, func(now time.Time) botclient.MarketReport {
		read = append(read, now)
		return fixedBoard()
	})
	sameJSON(t, get("/api/market"), `{"enabled":true,"version":42,"customers":2,"want_pieces":3,"claims":2,"stores":4,
		"demand":[
			{"id":70,"name":"Claymore","customers":2,"units":2,"most":150000},
			{"id":1060,"name":"Lesser Healing Potion","customers":1,"units":20,"most":40}],
		"wants":[
			{"id":500,"name":"Great Helmet","units":3,"price":3500,"workshops":[4,5],"hunting":[20],"found":[21]},
			{"id":501,"name":"item #501","units":1,"price":10,"workshops":[5],"hunting":[],"found":[]}],
		"listings":[
			{"id":17,"name":"Wooden Arrow","sell_units":13,"sell_price":5,"buy_units":15,"buy_price":4},
			{"id":70,"name":"Claymore","sell_units":1,"sell_price":160000,"crafts":1,"craft_fee":9000}],
		"handovers":[
			{"id":1,"customer":10,"recipe":900,"town":0,"state":"posted"},
			{"id":3,"customer":11,"crafter":4,"recipe":910,"price":250,"town":1,"state":"claimed"},
			{"id":4,"customer":12,"crafter":4,"items":2,"town":0,"state":"ready"}],
		"scroll_hunts":[{"id":500,"name":"Great Helmet","hunts":3,"parties":1,"found":2}]}`)
	if want := []time.Time{marketAt}; !reflect.DeepEqual(read, want) {
		t.Errorf("board read at %v, want once at %v", read, want)
	}

	_, get = marketPanel(t, marketOf(botclient.NewStoreRegistry(nil, nil, 5, 150)))
	sameJSON(t, get("/api/market"), `{"enabled":true,"version":0,"customers":0,"want_pieces":0,"claims":0,"stores":0,
		"demand":[],"wants":[],"listings":[],"handovers":[]}`)

	_, get = marketPanel(t, marketOf(nil))
	if got, want := get("/api/market"), `{"enabled":false}`; strings.TrimSpace(got) != want {
		t.Errorf("without a registry %s, want %s", got, want)
	}
}

// TestDashboardMarket: the dashboard holds the board's summary with a
// store registry and leaves it out without one.
func TestDashboardMarket(t *testing.T) {
	p, _ := marketPanel(t, func(time.Time) botclient.MarketReport { return fixedBoard() })
	raw, err := json.Marshal(p.dashboardOf(nil, 3))
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]json.RawMessage
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, string(d["market"]), `{"demand_items":2,"customers":2,"want_items":2,"want_claims":2,"stores":4,"handovers":3}`)

	p, _ = marketPanel(t, nil)
	raw, err = json.Marshal(p.dashboardOf(nil, 3))
	if err != nil {
		t.Fatal(err)
	}
	d = nil
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if m, ok := d["market"]; ok {
		t.Errorf("market %s without a registry", m)
	}
}

// TestInspectHuntView checks a workshop inspect's DH2 fields: each target's
// recipe worth, the hunt wants with their worth rounded, sorted as given,
// the hunt targets named and the spoil flag.
func TestInspectHuntView(t *testing.T) {
	w := &botclient.WorkshopInspection{
		Targets: []botclient.WorkshopTarget{
			{Product: 70, Recipe: 900, Scroll: 901, Value: 90000, RecipeWorth: 50000},
			{Product: 2, Recipe: 910, Learned: true, Value: 1200, RecipeWorth: 1200},
		},
		HuntWants:   []botclient.HuntWant{{Item: 500, Worth: 3500.4}, {Item: 901, Worth: 50000}, {Item: 1060, Worth: 22.5}},
		HuntTargets: []int32{500, 901, 1060},
		HuntSpoils:  true,
	}
	raw, err := json.Marshal(workshopViewOf(w, testCatalog()))
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, string(raw), `{"targets":[
			{"product":70,"name":"Claymore","recipe":900,"learned":false,"value":90000,"recipe_worth":50000,"scroll":901,"scroll_name":"item #901"},
			{"product":2,"name":"Long Sword","recipe":910,"learned":true,"value":1200,"recipe_worth":1200}],
		"lacks":[],"book":{"dwarven":0,"common":0,"dwarven_room":0,"common_room":0},
		"session":{"sales":0,"bought":0,"spent":0,"orders":0,"fees":0},
		"hunt_wants":[{"id":500,"name":"Great Helmet","worth":3500},{"id":901,"name":"item #901","worth":50000},
			{"id":1060,"name":"Lesser Healing Potion","worth":23}],
		"hunt_targets":[{"id":500,"name":"Great Helmet"},{"id":901,"name":"item #901"},{"id":1060,"name":"Lesser Healing Potion"}],
		"hunt_spoils":true}`)
}
