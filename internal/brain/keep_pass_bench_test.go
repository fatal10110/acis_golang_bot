package brain

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
)

// keptRig is junkRig, a hunter that is no workshop and so has a customer sale
// route, with the market over a board of one buyer who posts for each of the
// first wanted loot templates, and a bag of a shadow sword worn, a
// carried sword, two bows, supplies and junkBagPieces of loot. A merchant pays
// nothing for the loot, so the market keeps the wanted ones for the buyer.
func keptRig(t testing.TB, wanted int) (*Brain, *market.Market) {
	t.Helper()
	br, _ := junkRig(t, botclient.FeatureMarket)
	br.cfg.Travel.Shadows()[junkSword2] = true
	reg := botclient.NewStoreRegistry([]botclient.Point{{}, {X: 100000}}, br.cfg.Travel, 5, 150)
	br.cfg.Market = reg
	br.cfg.Persona.Workshop = botclient.DefaultPersona().Workshop
	wants := make([]botclient.WantPiece, wanted)
	for i := range wants {
		wants[i].SetItem(junkLoot + int32(i))
		wants[i].SetUnits(10)
		wants[i].SetPrice(1000)
	}
	reg.SetWants(0x20001, wants)
	bag := []botclient.Item{
		junkStack(1, 57, 50000), junkWorn(2, junkSword2, junkRHand), junkWorn(3, junkShirt, junkChest),
		junkStack(4, junkSword, 1), junkStack(5, junkBow, 1), junkStack(6, junkBow2, 1), junkStack(7, junkArrow, 500),
		junkStack(8, junkShot, 900), junkStack(9, junkPotion, 40), junkStack(10, junkEscape, 2),
	}
	for i := range junkBagPieces {
		bag = append(bag, junkStack(100+int32(i), junkLoot+int32(i), 3))
	}
	br.world.Apply(botclient.ItemList{Items: bag}, t0)
	return br, peek[*market.Market](br, "market")
}

// BenchmarkDemandKeep is the demand tick of a bot that keeps loot for a buyer on
// the board, 4 and 16 templates of it, with the gear errand, the shots, the use
// meter and the exchange wired (#1613): each kept template is asked about every
// tick.
func BenchmarkDemandKeep(b *testing.B) {
	for _, wanted := range []int{4, 16} {
		b.Run(strconv.Itoa(wanted), func(b *testing.B) {
			_, m := keptRig(b, wanted)
			now := t0
			m.DemandTick(now)
			for i := range wanted {
				if !m.Keeps(junkLoot + int32(i)) {
					b.Fatalf("loot %d is not kept for the buyer", junkLoot+int32(i))
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				now = now.Add(5 * time.Second)
				m.DemandTick(now)
			}
		})
	}
}

// BenchmarkSaleTown is the supply trip's question for a sale's town, which lists
// the items the bot may post (#1613): every carried stack that is not worn is
// asked about.
func BenchmarkSaleTown(b *testing.B) {
	_, m := keptRig(b, 16)
	m.DemandTick(t0)
	b.ReportAllocs()
	for b.Loop() {
		m.SaleTown(t0)
	}
}
