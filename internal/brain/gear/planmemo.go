package gear

// planMemo is what one computation of a gear plan (freshPlan) has worked out and would
// work out again for the next candidate: the set worn over an arrangement, which every
// armor piece asks (beatsBy), the weapon a worn shadow weapon stands for, which every
// weapon asks (beatsAsBy), and what the shots say about a weapon template, which every
// score asks (shotIn, ownShots, shotValues). No event is applied while a plan is
// computed, so the plan's own asks all get the first answer (#1613). An ask made for the
// keep hook need not: the hook comes back through features with a context of their own
// (under multisell's KeepsFallback no exchange is planned, and the sword of a Crystal C
// batch is worn like any other), so hold sets the memo aside while the hook runs.
// planGear makes one for each computation and drops it with it: outside a plan there is
// none, and each ask reads the bot as it is. Owned by the brain goroutine, like the rest
// of Gear.
type planMemo struct {
	// wornOver and worn are the last arrangement wearSet was asked over and its answer.
	wornOver *Worn
	worn     setPlan
	wornOK   bool
	// keptIn and kept are the last arrangement keptWeapon was asked in, its weapon slot
	// empty, and its answer.
	keptIn *Worn
	kept   Item
	// backed, fires and shots are the answers of the shot reads, by weapon template.
	backed map[backedAsk]bool
	fires  map[int32]bool
	shots  map[int32][]int32
}

// backedAsk is one question of Shots.Backed: a weapon template, and whether the shots
// the bot carries count.
type backedAsk struct {
	id      int32
	carried bool
}

// shotBacked is Shots.Backed of weapon template id, asked once a plan.
func (g *Gear) shotBacked(id int32, carried bool) bool {
	sh, m := g.d.Shots, g.memo
	if m == nil {
		return sh.Backed(sh.WeaponOf(id), carried)
	}
	k := backedAsk{id, carried}
	b, ok := m.backed[k]
	if !ok {
		b = sh.Backed(sh.WeaponOf(id), carried)
		if m.backed == nil {
			m.backed = make(map[backedAsk]bool)
		}
		m.backed[k] = b
	}
	return b
}

// shotFires is Shots.Fires of weapon template id, asked once a plan.
func (g *Gear) shotFires(id int32) bool {
	sh, m := g.d.Shots, g.memo
	if m == nil {
		return sh.Fires(sh.WeaponOf(id))
	}
	f, ok := m.fires[id]
	if !ok {
		f = sh.Fires(sh.WeaponOf(id))
		if m.fires == nil {
			m.fires = make(map[int32]bool)
		}
		m.fires[id] = f
	}
	return f
}

// shotsOf are Shots.ShotsFor of weapon template id, asked once a plan. The caller only
// reads them.
func (g *Gear) shotsOf(id int32) []int32 {
	sh, m := g.d.Shots, g.memo
	if m == nil {
		return sh.ShotsFor(sh.WeaponOf(id))
	}
	ids, ok := m.shots[id]
	if !ok {
		ids = sh.ShotsFor(sh.WeaponOf(id))
		if m.shots == nil {
			m.shots = make(map[int32][]int32)
		}
		m.shots[id] = ids
	}
	return ids
}
