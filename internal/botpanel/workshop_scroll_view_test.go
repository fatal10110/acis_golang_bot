package botpanel

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestInspectWorkshopScrolls checks the workshop inspect's book state
// (#901): the farm path's flag, and for a target not learned its missing
// scroll by name with the monsters it comes from (name, level, chance in
// percent a kill, spoil or drop), an unnamed one by its template; a
// learned target lists neither.
func TestInspectWorkshopScrolls(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	w := &botclient.WorkshopInspection{
		Targets: []botclient.WorkshopTarget{
			{Product: 70, Recipe: 900, Scroll: 1060, Value: 90000, Sources: []botclient.ScrollSource{
				{NPC: 20556, Name: "Giant Monster Eye", Level: 42, Chance: 0.03},
				{NPC: 20557, Level: 38, Chance: 0.5, Spoil: true},
			}},
			{Product: 2, Recipe: 910, Scroll: 911, Learned: true, Value: 1200},
		},
		DwarvenRoom: 20, CommonRoom: 10, Farms: true,
	}
	raw, err := json.Marshal(inspectViewOf(botclient.Inspection{At: at, Workshop: w}, inspectFresh, testCatalog()))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	want := `{"targets":[
		{"product":70,"name":"Claymore","recipe":900,"learned":false,"value":90000,
			"scroll":1060,"scroll_name":"Lesser Healing Potion","sources":[
				{"npc":20556,"name":"Giant Monster Eye","level":42,"chance":0.03},
				{"npc":20557,"name":"npc #20557","level":38,"chance":0.5,"spoil":true}]},
		{"product":2,"name":"Long Sword","recipe":910,"learned":true,"value":1200}],
		"lacks":[],"book":{"dwarven":0,"common":0,"dwarven_room":20,"common_room":10},"farms":true,
		"session":{"sales":0,"bought":0,"spent":0,"orders":0,"fees":0}}`
	var g, wv any
	if err := json.Unmarshal(fields["workshop"], &g); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wv); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, wv) {
		t.Errorf("workshop\n%s\nwant\n%s", fields["workshop"], want)
	}
}
