package crafting

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestOwnCraftLogged (#1614): a craft of the workshop's own cycle that makes a graded piece logs one
// line, a success and a failed roll; a refusal, an ungraded product and a clan's craft log none.
func TestOwnCraftLogged(t *testing.T) {
	answer := func(status int32, msgs ...int32) []botclient.Event {
		var out []botclient.Event
		for _, m := range msgs {
			out = append(out, botclient.SystemMessage{ID: m})
		}
		return append(out, madeInfo(status))
	}
	for _, tt := range []struct {
		name   string
		grade  int
		clan   bool
		events []botclient.Event
		want   string
	}{
		{name: "made", grade: 1, events: answer(botclient.RecipeMadeSuccess), want: "result=made"},
		{name: "a failed roll", grade: 2, events: answer(botclient.RecipeMadeFailed, msgItemMixingFailed), want: "result=failed"},
		{name: "a missing material", grade: 1, events: answer(botclient.RecipeMadeFailed, msgMissingS2S1ToCreate)},
		{name: "an ungraded product", events: answer(botclient.RecipeMadeSuccess)},
		{name: "a clan craft", grade: 1, clan: true, events: answer(botclient.RecipeMadeSuccess)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, rigOpts{dp: func(dp *datapack.Datapack) {
				dp.Items = map[int32]datapack.Item{steel: {ID: steel, Type: "Armor", BodyPart: "head", Price: 100}}
				it := dp.Items[steel]
				for range tt.grade {
					it.Grade++
				}
				dp.Items[steel] = it
			}}, adena(1000), carriedOre)
			r.c.c.plan = craftplan.Plan{Chains: []craftplan.Chain{{Product: steel, Count: 3, Order: -1, Steps: []craftplan.Step{{Recipe: steelRecipe, Times: 3}}}}}
			r.c.startMake(t0)
			var out bytes.Buffer
			r.c.d.Log = slog.New(slog.NewTextHandler(&out, nil))
			// The workshop's persona keeps the clan cycle off; a clan's craft is a crafter's.
			if !tt.clan {
				r.c.d.Persona.Crafter.CheckEvery, r.c.c.own = 0, true
			}
			ownCraft(r, at(time.Second))
			r.feed(at(time.Second+100*time.Millisecond), tt.events...)
			var lines []string
			for _, l := range strings.Split(out.String(), "\n") {
				if strings.Contains(l, `msg="workshop craft"`) {
					lines = append(lines, l)
				}
			}
			switch {
			case tt.want == "" && len(lines) != 0:
				t.Fatalf("logged %q, want no line", lines)
			case tt.want != "" && (len(lines) != 1 || !strings.Contains(lines[0], tt.want) || !strings.Contains(lines[0], "level=INFO") ||
				!strings.Contains(lines[0], "product=1880") || !strings.Contains(lines[0], "recipe=9001")):
				t.Fatalf("logged %q, want one line with the product, the recipe and %s", lines, tt.want)
			}
		})
	}
}
