package party

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// raiseScrollLevel is the level from which a bot with no raise skill keeps Scrolls of
// Resurrection: the level the mystic classes learn Resurrection at (classes/
// humanMystic.xml, elvenMystic.xml, darkMystic.xml; #943).
const raiseScrollLevel = 20

// Wants are the Scrolls of Resurrection the shop errand buys up to Supply.RaiseScrolls
// (#943), the party's provider on the kernel's list of needs: for a bot of
// raiseScrollLevel or over that knows no raise skill, only while in a party, from a
// spawned merchant. A rider at the end of the supplies tier, so it is bought only in a
// visit due anyway and from the adena the bot's own supplies left. The Blessed scroll
// is never bought. Off: none.
func (p *Party) Wants() []needs.Want {
	if !p.active() {
		return nil
	}
	n := int32(p.p.Supply.RaiseScrolls)
	if n <= 0 || p.w.Self.Level < raiseScrollLevel || !p.w.Party.In() || p.knowsRaise() {
		return nil
	}
	if t := p.cfg.Travel; t != nil && !t.SpawnedSold()[scrollResurrection] {
		return nil
	}
	if have := view.Carried(p.w, scrollResurrection); have < n {
		return []needs.Want{{Row: needs.Row{Item: scrollResurrection, Count: n - have}, Tier: needs.TierSupplies, Rider: true}}
	}
	return nil
}
