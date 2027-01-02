package shots

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Stock is how many shots of template id the bot keeps for its next hunt, the
// restock plan's: a Restock row's Max for id, else the Max of a ShotStock the
// persona sets, else a trip's worth of the weapons that charge id, the ones
// Keeps keeps it for (Weapons and the ones kept to fall back to,
// Hooks.FallsBack), each at its first estimate (FirstShotRate), and of the
// wielded weapon's shots at what the meter saw fired (ShotNeed) where that is
// more. Never less: the meter counts all fighting, whatever weapon was in hand,
// so the shots of a weapon just fallen back to measure next to nothing. As a
// restock's, that many are cut to what the weight left
// under SupplyPolicy.BuyLoad holds (fit), but never below the
// SupplyPolicy.Refill percent of them at which the bot would restock, so a bag
// heavy with other things keeps shots to hunt with. ok is false for a template
// no such weapon charges, or without a meter. Off: false.
func (s *Shots) Stock(id int32) (n int32, ok bool) {
	if !s.active() || s.meter == nil {
		return 0, false
	}
	weapons := s.Weapons()
	if s.hooks.FallsBack != nil {
		for _, it := range s.w.Inventory.Items {
			if s.hooks.FallsBack(it) {
				weapons = append(weapons, s.WeaponOf(it.TemplateID))
			}
		}
	}
	for _, w := range weapons {
		if slices.Contains(s.ShotsFor(w), id) {
			n, ok = max(n, view.TripCount(s.p, s.meter.FirstShotRate(s.meterWeapon(w, 0)))), true
		}
	}
	if !ok {
		return 0, false
	}
	if worn, wields := s.Worn(); wields && slices.Contains(s.ShotsFor(worn), id) {
		n = max(n, s.meter.ShotNeed(s.meterWeapon(worn, 0)))
	}
	if r, found := view.RestockOf(s.w, s.p, id); found {
		n = r.Max
	} else if st := view.ShotStock(s.w, s.p); st.Max > 0 {
		n = st.Max
	}
	low := int32(int64(n) * int64(s.p.Supply.Refill) / 100)
	return max(s.fit([]int32{id}, n), low), true
}
