package botpanel

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestInspectMarketView checks the workshop and project parts of an
// inspect (docs/crafter-market.md section 9): targets, shortfall, book and
// room, store kind and the session's totals; the project's product, age
// and chain against the stock; and neither key for a bot with none.
func TestInspectMarketView(t *testing.T) {
	at := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	workshop := &botclient.WorkshopInspection{
		Targets: []botclient.WorkshopTarget{
			{Product: 70, Recipe: 900, Scroll: 901, Learned: true, Value: 90000},
			{Product: 2, Recipe: 910, Value: 1200},
		},
		Lacks:   []botclient.MaterialCount{{TemplateID: 1060, Count: 3}, {TemplateID: 57, Count: 12}},
		Dwarven: 4, Common: 1, DwarvenRoom: 20, CommonRoom: 10,
		Store: "products", Gain: 700,
		Sales: 5200, Fees: 300, Spent: 480, Bought: 12, Orders: 3,
	}
	project := &botclient.ProjectInspection{
		Recipe: 900, Product: 70, Scroll: 901, Age: 90*time.Minute + 400*time.Millisecond, MaxAge: 7 * 24 * time.Hour,
		Materials: []botclient.ProjectMaterial{{TemplateID: 901, Need: 1, Stock: 1}, {TemplateID: 1060, Need: 7, Stock: 4}},
	}
	tests := []struct {
		name string
		in   botclient.Inspection
		want map[string]any
	}{
		{
			name: "workshop and project",
			in:   botclient.Inspection{At: at, Workshop: workshop, Project: project},
			want: map[string]any{
				"workshop": `{"targets":[
					{"product":70,"name":"Claymore","recipe":900,"learned":true,"value":90000},
					{"product":2,"name":"Long Sword","recipe":910,"learned":false,"value":1200}],
					"lacks":[{"id":1060,"name":"Lesser Healing Potion","count":3},{"id":57,"name":"item #57","count":12}],
					"book":{"dwarven":4,"common":1,"dwarven_room":20,"common_room":10},
					"store":"products","gain":700,
					"session":{"sales":5200,"bought":12,"spent":480,"orders":3,"fees":300}}`,
				"project": `{"recipe":900,"product":70,"name":"Claymore","age_s":5400,"max_age_s":604800,"complete":false,
					"scroll":901,
					"materials":[{"id":901,"name":"item #901","need":1,"stock":1},
						{"id":1060,"name":"Lesser Healing Potion","need":7,"stock":4}]}`,
			},
		},
		{
			name: "a project of a bot with no workshop",
			in:   botclient.Inspection{At: at, Project: &botclient.ProjectInspection{Recipe: 900, Product: 70, Age: time.Minute}},
			want: map[string]any{
				"project": `{"recipe":900,"product":70,"name":"Claymore","age_s":60,"complete":false,"materials":[]}`,
			},
		},
		{
			name: "an idle workshop",
			in:   botclient.Inspection{At: at, Workshop: &botclient.WorkshopInspection{}},
			want: map[string]any{
				"workshop": `{"targets":[],"lacks":[],"book":{"dwarven":0,"common":0,"dwarven_room":0,"common_room":0},
					"session":{"sales":0,"bought":0,"spent":0,"orders":0,"fees":0}}`,
			},
		},
		{name: "neither", in: botclient.Inspection{At: at}, want: map[string]any{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(inspectViewOf(tt.in, inspectFresh, testCatalog()))
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"workshop", "project"} {
				want, ok := tt.want[key]
				got, has := fields[key]
				if has != ok {
					t.Errorf("view has %s: %v, want %v", key, has, ok)
					continue
				}
				if !ok {
					continue
				}
				var g, w any
				if err := json.Unmarshal(got, &g); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(want.(string)), &w); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(g, w) {
					t.Errorf("%s\n%s\nwant\n%s", key, got, want)
				}
			}
		})
	}
}
