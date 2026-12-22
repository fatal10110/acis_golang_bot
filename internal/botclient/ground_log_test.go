package botclient

import "testing"

func TestTallyGround(t *testing.T) {
	const gear int32 = 7
	item := func(id, tpl int32) GroundItem { return GroundItem{ObjectID: id, TemplateID: tpl, Count: 1} }
	tests := []struct {
		name                     string
		items                    []GroundItem
		total, adena, wear, rest int
		top                      string
		n                        int
	}{
		{"empty", nil, 0, 0, 0, 0, "", 5},
		{
			"split and order", []GroundItem{
				item(1, adenaID), item(2, adenaID), item(3, gear), item(4, 5575), item(5, 5575), item(6, 5575), item(7, 9),
			}, 7, 2, 1, 4, "5575:3,57:2,7:1,9:1", 5,
		},
		{"ties by template id, capped", []GroundItem{item(1, 30), item(2, 20), item(3, 10)}, 3, 0, 0, 3, "10:1,20:1", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ground := make(map[int32]GroundItem)
			for _, it := range tt.items {
				ground[it.ObjectID] = it
			}
			p := tallyGround(ground, func(id int32) bool { return id == gear })
			if p.items != tt.total || p.adena != tt.adena || p.equippable != tt.wear || p.other != tt.rest {
				t.Fatalf("tally = %d/%d/%d/%d, want %d/%d/%d/%d", p.items, p.adena, p.equippable, p.other, tt.total, tt.adena, tt.wear, tt.rest)
			}
			if got := p.topList(tt.n); got != tt.top {
				t.Fatalf("top = %q, want %q", got, tt.top)
			}
		})
	}
}
