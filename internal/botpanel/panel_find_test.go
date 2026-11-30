package botpanel

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// sighting is a bot online in a running run with players in sight.
func sighting(players ...botclient.SightedPlayer) botregistry.Status {
	return botregistry.Status{Run: botregistry.RunActive, Live: &botclient.Status{State: botclient.StateOnline, Sighted: players}}
}

// TestResolvePlayer checks the find box's resolution (#868) over the
// bots' snapshots: a name one bot holds is a hit whatever its case, the
// same player seen by several bots one id, two ids for a name a conflict,
// and a name no online bot of a running run holds a miss.
func TestResolvePlayer(t *testing.T) {
	ann := botclient.SightedPlayer{ObjectID: 268435001, Name: "Ann"}
	otherAnn := botclient.SightedPlayer{ObjectID: 268435007, Name: "ANN"}
	zed := botclient.SightedPlayer{ObjectID: 268435002, Name: "Zed"}
	offline := sighting(ann)
	offline.Live.State = botclient.StateReconnecting
	stopping := sighting(ann)
	stopping.Run = botregistry.RunStopping
	tests := []struct {
		name string
		bots []botregistry.Status
		find string
		want foundView
	}{
		{name: "hit", bots: []botregistry.Status{sighting(zed), sighting(ann)}, find: "Ann", want: foundView{Name: "Ann", State: findFound, ID: 268435001}},
		{name: "hit any case", bots: []botregistry.Status{sighting(ann)}, find: "aNN", want: foundView{Name: "Ann", State: findFound, ID: 268435001}},
		{name: "seen by two bots", bots: []botregistry.Status{sighting(ann, zed), sighting(ann)}, find: "Ann", want: foundView{Name: "Ann", State: findFound, ID: 268435001}},
		{name: "conflict", bots: []botregistry.Status{sighting(otherAnn), sighting(zed, ann)}, find: "ann", want: foundView{Name: "ann", State: findConflict, IDs: []int32{268435001, 268435007}}},
		{name: "miss", bots: []botregistry.Status{sighting(zed)}, find: "Ann", want: foundView{Name: "Ann", State: findNone}},
		{name: "no bot", find: "Ann", want: foundView{Name: "Ann", State: findNone}},
		{name: "no live snapshot", bots: []botregistry.Status{{Run: botregistry.RunActive}}, find: "Ann", want: foundView{Name: "Ann", State: findNone}},
		{name: "offline bot", bots: []botregistry.Status{offline}, find: "Ann", want: foundView{Name: "Ann", State: findNone}},
		{name: "stopping run", bots: []botregistry.Status{stopping}, find: "Ann", want: foundView{Name: "Ann", State: findNone}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolvePlayer(tt.bots, tt.find); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("resolvePlayer(%q) %+v, want %+v", tt.find, got, tt.want)
			}
		})
	}
}

// TestPanelFindPlayer checks GET /api/players/find over a running
// supervisor: a trimmed name no bot has in sight is a miss, a blank name a
// bad request, and the find saves nothing.
func TestPanelFindPlayer(t *testing.T) {
	g := newRig(t, Config{})
	var got foundView
	if err := json.Unmarshal([]byte(g.want(http.StatusOK, "GET", "/api/players/find?name=%20Ann%20", nil)), &got); err != nil {
		t.Fatal(err)
	}
	if want := (foundView{Name: "Ann", State: findNone}); !reflect.DeepEqual(got, want) {
		t.Fatalf("find %+v, want %+v", got, want)
	}
	g.want(http.StatusBadRequest, "GET", "/api/players/find?name=%20", nil)
	g.want(http.StatusBadRequest, "GET", "/api/players/find", nil)
	if s := settingsOf(t, g.want(http.StatusOK, "GET", "/api/settings", nil))["commanders"]; s.Source != sourceFlag {
		t.Fatalf("commanders %+v after a find, want the flag's", s)
	}
}
