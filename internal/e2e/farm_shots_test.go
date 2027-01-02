package e2e

import (
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestReadFightSoulshots pins which soulshots the farm scenario counts: either
// no-grade one the server turned on, spent when that one's stock falls (#1764).
func TestReadFightSoulshots(t *testing.T) {
	const otherGrade int32 = 1463 // Soulshot: D-grade
	on := func(tmpl int32) botclient.Event {
		return botclient.ExAutoSoulShot{TemplateID: tmpl, Enabled: true}
	}
	// carried is the ItemList of a farmer with 10 shots of each template.
	carried := botclient.ItemList{Items: []botclient.Item{
		{ObjectID: beginnerSoulshot, TemplateID: beginnerSoulshot, Count: 10},
		{ObjectID: soulshotNG, TemplateID: soulshotNG, Count: 10},
		{ObjectID: otherGrade, TemplateID: otherGrade, Count: 10},
	}}
	change := func(state botclient.ItemState, tmpl, count int32) botclient.Event {
		return botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: state, Item: botclient.Item{ObjectID: tmpl, TemplateID: tmpl, Count: count}},
		}}
	}
	shot := func(tmpl int32) botclient.Event { return change(botclient.ItemModified, tmpl, 9) }

	for _, tt := range []struct {
		name      string
		events    []botclient.Event
		on, spent []int32
	}{
		{
			name: "beginners' shots", events: []botclient.Event{carried, on(beginnerSoulshot), shot(beginnerSoulshot)},
			on: []int32{beginnerSoulshot}, spent: []int32{beginnerSoulshot},
		},
		{
			name: "plain shots", events: []botclient.Event{carried, on(soulshotNG), shot(soulshotNG)},
			on: []int32{soulshotNG}, spent: []int32{soulshotNG},
		},
		{
			name: "the last beginners' shot, then plain ones turned on", events: []botclient.Event{
				carried, on(beginnerSoulshot),
				change(botclient.ItemRemoved, beginnerSoulshot, 0), on(soulshotNG), on(soulshotNG),
			},
			on: []int32{beginnerSoulshot, soulshotNG}, spent: []int32{beginnerSoulshot},
		},
		{
			name: "beginners' on, plain fall", events: []botclient.Event{carried, on(beginnerSoulshot), shot(soulshotNG)},
			on: []int32{beginnerSoulshot},
		},
		{
			name: "plain on, beginners' fall", events: []botclient.Event{carried, on(soulshotNG), shot(beginnerSoulshot)},
			on: []int32{soulshotNG},
		},
		{name: "turned off", events: []botclient.Event{
			carried,
			botclient.ExAutoSoulShot{TemplateID: beginnerSoulshot},
			shot(beginnerSoulshot),
		}},
		{name: "another grade", events: []botclient.Event{carried, on(otherGrade), shot(otherGrade)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &farmer{watch: NewWatch(newParkClock())}
			for _, ev := range tt.events {
				f.watch.seen = append(f.watch.seen, Seen{Event: ev})
			}
			r := readFight(f, 0)
			if !slices.Equal(r.shotsOn, tt.on) || !slices.Equal(r.shotsSpent, tt.spent) {
				t.Errorf("enabled %v spent %v, want %v and %v", r.shotsOn, r.shotsSpent, tt.on, tt.spent)
			}
			missing := r.missing()
			for _, w := range []struct {
				text string
				want bool
			}{
				{"ExAutoSoulShot enabling soulshots [5789 1835]", tt.on == nil},
				{"soulshots spent (InventoryUpdate) of the enabled ", tt.spent == nil},
			} {
				if got := strings.Contains(missing, w.text); got != w.want {
					t.Errorf("missing %q: has %q %t, want %t", missing, w.text, got, w.want)
				}
			}
		})
	}
	// The missing text names the template that is on and not spent.
	f := &farmer{watch: NewWatch(newParkClock())}
	f.watch.seen = []Seen{{Event: carried}, {Event: on(beginnerSoulshot)}}
	if missing, want := readFight(f, 0).missing(), "of the enabled [5789]"; !strings.Contains(missing, want) {
		t.Errorf("missing %q, want %q in it", missing, want)
	}
}
