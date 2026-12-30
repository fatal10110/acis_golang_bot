package gear

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
)

// Wire sets the hooks of the packages below that gear owns, in full: the shop's
// GearGoal, ShopGoal (the gear pieces the visit's merchant is picked by), JumpGoal, Spend, NextWeapon, WearsNext (the one that spares no surplus
// jewelry, WearsKept), FallsBack and KeepsForSet, loot's BeatsWorn, WearsNext (every
// upgrade), FallsBack and KeepsForSet, and shots' FallsBack. The hooks of the town side (the
// supply trip's GearPaid, the status's PaidTowns, the trip's GearTown) come from the
// gear errand's any-town trip, and the entry sets them. The hooks read gear's value at
// call time. A nil package is that feature off, with no hook to set. Off: nothing.
func (g *Gear) Wire(sh *shop.Shop, l *loot.Loot, st *shots.Shots) {
	if g == nil {
		return
	}
	if h := sh.Hooks(); h != nil {
		h.GearGoal = g.Goal
		h.ShopGoal = g.ShopGoal
		h.JumpGoal = g.Jump
		h.Spend = g.Spend
		h.NextWeapon = g.NextWeapon
		h.WearsNext = g.WearsKept
		h.FallsBack = g.FallsBack
		h.KeepsForSet = g.KeepsForSet
	}
	if h := l.Hooks(); h != nil {
		h.BeatsWorn = g.BeatsWorn
		h.WearsNext = g.WearsNext
		h.FallsBack = g.FallsBack
		h.KeepsForSet = g.KeepsForSet
	}
	if h := st.Hooks(); h != nil {
		h.FallsBack = g.FallsBack
	}
}
