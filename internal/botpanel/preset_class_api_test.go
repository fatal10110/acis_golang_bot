package botpanel

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPanelPresetClass checks the crafter and workshop presets, which fix
// the Dwarven Fighter: the presets list carries the class, a create with no
// class takes it and one with another is refused, and a preset change to
// them is refused to a bot off the crafter line or of a class not known yet
// (#846).
func TestPanelPresetClass(t *testing.T) {
	df := botclient.DwarvenFighter.ID
	g := newRig(t, Config{Presets: []Preset{
		{Name: "support", Help: "farms"},
		{Name: "crafter", Help: "crafts", Class: &df},
		{Name: "workshop", Help: "stocks", Class: &df},
	}})

	var p struct {
		Presets []Preset `json:"presets"`
	}
	if err := json.Unmarshal([]byte(g.want(http.StatusOK, "GET", "/api/presets", nil)), &p); err != nil {
		t.Fatal(err)
	}
	for _, o := range p.Presets {
		if fixes := o.Name != "support"; fixes != (o.Class != nil) || fixes && *o.Class != df {
			t.Fatalf("listed preset %s class %v", o.Name, o.Class)
		}
	}

	for _, preset := range []string{"workshop", "crafter"} {
		if b := g.want(http.StatusBadRequest, "POST", "/api/bots", map[string]any{"preset": preset, "class": botclient.HumanMystic.ID}); !strings.Contains(b, "fixes class 53") {
			t.Fatalf("%s of class 10 answered %s", preset, b)
		}
	}
	var made []*run
	for _, preset := range []string{"workshop", "crafter"} {
		var b botregistry.Bot
		if err := json.Unmarshal([]byte(g.want(http.StatusCreated, "POST", "/api/bots", map[string]any{"preset": preset})), &b); err != nil {
			t.Fatal(err)
		}
		r := g.next()
		if b.Class == nil || *b.Class != df || r.Character.Class != botclient.DwarvenFighter {
			t.Fatalf("new %s bot %+v, character %+v: want the Dwarven Fighter", preset, b, r.Character)
		}
		made = append(made, r)
	}

	// hz3 plays support; its class changes through what its runs learn.
	g.want(http.StatusCreated, "POST", "/api/bots", map[string]any{"preset": "support", "class": df})
	r := g.next()
	become := func(name string, class int32) {
		t.Helper()
		r.Learned(name, class)
		g.learned("hz3", name)
	}
	changed := func(preset string) {
		t.Helper()
		g.want(http.StatusOK, "POST", "/api/bots/hz3/preset", map[string]any{"preset": preset})
		endOnCancel(r)
		r = g.next()
		if r.Account != "hz3" || r.Preset != preset {
			t.Fatalf("run after the change to %s: %s %s", preset, r.Account, r.Preset)
		}
	}
	refused := func(account, preset string) {
		t.Helper()
		if b := g.want(http.StatusBadRequest, "POST", "/api/bots/"+account+"/preset", map[string]any{"preset": preset}); !strings.Contains(b, "preset does not play the bot's class") {
			t.Fatalf("%s to %s answered %s", account, preset, b)
		}
	}
	changed("workshop")
	changed("support")
	become("Scavenger", 54)
	refused("hz3", "workshop")
	refused("hz3", "crafter")
	become("Mystic", botclient.HumanMystic.ID)
	refused("hz3", "workshop")
	become("Artisan", 56)
	changed("workshop")

	g.want(http.StatusOK, "POST", "/api/import", map[string]any{"prefix": "hy", "count": 1})
	refused("hy1", "crafter")
	if v := g.bots()["hy1"]; v.Preset != botregistry.ImportPreset {
		t.Fatalf("refused hy1 %+v", v)
	}
	if v := g.bots()["hz3"]; v.Preset != "workshop" || !slices.Contains(botclient.CrafterLine(), *v.Class) {
		t.Fatalf("hz3 %+v", v)
	}
	g.stop(append(made, r)...)
}
