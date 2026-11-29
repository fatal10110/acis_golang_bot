package botclient

import (
	"os"
	"slices"
	"testing"
)

// TestMarketScenarioGoals pins, on the shipped datapack, the gear goals the
// crafter market scenarios (internal/e2e market_live_test.go,
// market_gear_live_test.go) rely on: the piece a workshop sells or crafts
// must be the customer's gear goal, or its market errand buys nothing. It
// skips without BOT_DATAPACK_XML.
func TestMarketScenarioGoals(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	shipped, err := shippedTravel()
	if err != nil {
		t.Fatal(err)
	}
	const (
		falchion, boneShield, squireShirt, squirePants  = 68, 625, 1146, 1147
		hardShirt, hardGaiters, towerShield, revolution = 27, 33, 103, 129
	)
	tests := []struct {
		name         string
		class, level int32
		expertise    int32
		adena        int32
		worn         []int32
		listed       map[int32]int64
		want         []int32
	}{
		{name: "the shirt, no store", level: 15, adena: 50589, worn: []int32{falchion, boneShield, squireShirt, squirePants}, want: []int32{hardShirt}},
		{name: "the shirt, listed under the merchant", level: 15, adena: 50589, worn: []int32{falchion, boneShield, squireShirt, squirePants}, listed: map[int32]int64{hardShirt: 40589}, want: []int32{hardShirt}},
		{name: "the gaiters once the shirt is worn", level: 15, adena: 12000, worn: []int32{falchion, boneShield, hardShirt, squirePants}, want: []int32{hardGaiters}},
		{name: "the tower shield listed", level: 40, expertise: 2, adena: 350000, worn: []int32{revolution, squireShirt, squirePants}, listed: map[int32]int64{towerShield: 283800}, want: []int32{towerShield}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := *shipped
			items := []Item{adenaStack(tt.adena)}
			for i, w := range tt.worn {
				items = append(items, Item{ObjectID: int32(i + 1), TemplateID: w, Count: 1, Equipped: true, BodySlot: bodyParts[m.gear[w].tmpl.BodyPart]})
			}
			b := newGearBrain(t, tt.expertise, items...)
			b.cfg.Travel = &m
			b.persona.Gear, b.persona.Market = DefaultPersona().Gear, DefaultPersona().Market
			for id, p := range tt.listed {
				if b.listings.prices == nil {
					b.listings.prices = make(map[int32]int64)
				}
				b.listings.prices[id] = p
				b.listings.items = append(b.listings.items, id)
			}
			b.world.Self.ClassID, b.world.Self.Level = tt.class, tt.level
			if goal, _ := b.gearGoal(); !slices.Equal(goal, tt.want) {
				t.Errorf("gearGoal = %v, want %v", goal, tt.want)
			}
		})
	}
}
