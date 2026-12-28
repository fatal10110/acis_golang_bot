package datapack

import "testing"

// TestSpotHalf holds which half of the day a spot's maker is on: the server's
// on_day_night_spawn makers alone, by their IsNight memo.
func TestSpotHalf(t *testing.T) {
	d := &Datapack{NPCs: map[int32]NPC{1: {Type: "Monster", Level: 20}}}
	territory := &Territory{MaxZ: 100, Nodes: []Point{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 100}, {X: 0, Y: 100}}}
	tests := []struct {
		name   string
		aiType string
		params map[string]string
		want   Half
	}{
		{"a plain maker", "default_maker", nil, AllDay},
		{"a day maker", "on_day_night_spawn", map[string]string{"IsNight": "0"}, DayOnly},
		{"a night maker", "on_day_night_spawn", map[string]string{"IsNight": "1"}, NightOnly},
		{"a day and night maker with no memo", "on_day_night_spawn", nil, AllDay},
		{"the memo on a maker that does not read it", "default_maker", map[string]string{"IsNight": "1"}, AllDay},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Maker{Name: "m", AIType: tt.aiType, Params: tt.params, Territories: []*Territory{territory}, Spawns: []Spawn{{NPCID: 1, Total: 3}}}
			s, ok := d.spot(m)
			if !ok || s.Half != tt.want {
				t.Errorf("Half = %d, %v; want %d", s.Half, ok, tt.want)
			}
		})
	}
}
