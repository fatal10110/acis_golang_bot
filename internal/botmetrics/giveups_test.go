package botmetrics

import (
	"maps"
	"testing"
)

// TestMetricsGiveUp checks the give-up counter: by errand, step and reason, a
// name the registry was not given as "other", and kept once the bot that
// counted is removed.
func TestMetricsGiveUp(t *testing.T) {
	names := GiveUpNames{Errands: []string{"trip", "shop"}, Steps: []string{"talk", "page"}, Reasons: []string{"clicks", "lost", "refused"}}
	tests := []struct {
		name  string
		names GiveUpNames
		give  [][3]string
		want  map[string]uint64
	}{
		{"none", names, nil, map[string]uint64{}},
		{
			"each dimension apart", names,
			[][3]string{{"trip", "talk", "clicks"}, {"shop", "page", "refused"}, {"shop", "page", "refused"}, {"shop", "talk", "lost"}},
			map[string]uint64{"trip/talk/clicks": 1, "shop/page/refused": 2, "shop/talk/lost": 1},
		},
		{
			"names not given", names,
			[][3]string{{"dyes", "talk", "clicks"}, {"trip", "walk", "gone"}},
			map[string]uint64{"other/talk/clicks": 1, "trip/other/other": 1},
		},
		{"no names", GiveUpNames{}, [][3]string{{"trip", "talk", "clicks"}}, map[string]uint64{"other/other/other": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewRegistryWithNames(Names{GiveUps: tt.names})
			b := r.NewBot()
			for _, g := range tt.give {
				b.GiveUp(g[0], g[1], g[2])
			}
			if got := r.Collect(t0).ErrandGiveUps; !maps.Equal(got, tt.want) {
				t.Errorf("give-ups = %v, want %v", got, tt.want)
			}
			r.Remove(b)
			if got := r.Collect(t0).ErrandGiveUps; !maps.Equal(got, tt.want) {
				t.Errorf("give-ups after the bot's removal = %v, want %v", got, tt.want)
			}
		})
	}
	var none *Bot
	none.GiveUp("trip", "talk", "clicks")
}
