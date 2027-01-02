package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// passTreasure is the first of the passTreasures materials no merchant sells,
	// each priced as a valuable, and passBlade a sword priced as one.
	passTreasure  = int32(6000)
	passTreasures = 16
	passBlade     = int32(6100)
)

// passRig is junkRig with the valuables feature, its policy on, and the
// treasures and the blade in the datapack. Its HoldRows is 0, so Fees is the
// fee of the rows alone.
func passRig(t testing.TB) (*Brain, *shop.Shop, *valuables.Valuables) {
	t.Helper()
	br, s := junkRigOn(t, func(dp *datapack.Datapack) {
		for i := range int32(passTreasures) {
			id := passTreasure + i
			dp.Items[id] = datapack.Item{ID: id, Type: "EtcItem", Price: 200000}
			dp.Prices[id] = 200000
		}
		dp.Items[passBlade] = datapack.Item{ID: passBlade, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 300000, Soulshots: 1}
		dp.Prices[passBlade] = 300000
	}, botclient.FeatureValuables)
	br.cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
	br.cfg.Persona.Valuables.HoldRows = 0
	return br, s, peek[*valuables.Valuables](br, "valuables")
}
