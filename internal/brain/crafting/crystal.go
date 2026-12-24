package crafting

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The cycle's crystallizing of withdrawn gear ahead of its crafts (docs/new-brain/crafting.md,
// "The crystallizing"): the port of crystallize.go of the present brain. Its code calls back
// into the cycle (the breaker's trip, the failure count, the next craft's time), which a
// Hooks field could not express without exporting the cycle, so it is methods of Crafting
// and no interface. What the travel map computes (CrystallizeWant, WorthCrystallizing) stays
// in botclient, shared by both brains.

// skillCrystallize is Crystallize, level 1 for the Artisan at 20 and 2 for the Warsmith at
// 40 (network/dispatch.go crystallizeSkillID): the grade it reaches (model/item/crystal.go
// CanCrystallize: level 1 D, 2 C, 3 B, 4 A, 5 S). A second copy of botclient's.
const skillCrystallize int32 = 248

// The crystallize answers (serverpackets/systemmessage.go): the item named broke into
// crystals (SystemMessageItemName, then the crystals' ItemObtained), or the skill is below
// its grade or not known. Second copies of botclient's.
const (
	msgCrystallizeLevelTooLow = 562
	msgItemCrystallized       = 1258
)

const (
	// crystallizeTimeout is how long a RequestCrystallizeItem waits for its answer: the
	// server answers at once, or never for an item it cannot crystallize (network/inventory.go
	// crystallizeLiveItem: a missing, hero or shadow item, no slot for the crystals).
	crystallizeTimeout = 5 * time.Second
)

// crystalStep is the crystallizing of a crafter cycle: the gear it withdraws to crystallize,
// then one RequestCrystallizeItem per item, each waiting for its answer or
// crystallizeTimeout. The brain's goroutine owns it.
type crystalStep struct {
	// want is the gear the cycle withdraws to crystallize, by template; pool the object ids
	// of the clan's gear an earlier cycle withdrew and the bot still carries
	// (CraftBoard.PoolGear); own the object ids of the rest of what the bot carried before,
	// which it never crystallizes; tried the objects asked once, never asked again.
	want  map[int32]int32
	pool  map[int32]bool
	own   map[int32]bool
	tried map[int32]bool
	// pending is set from a request's send to its answer, sentAt when it went out.
	pending bool
	sentAt  time.Time
	// stopped is set once the skill answered below an item's grade: the cycle crystallizes
	// no more.
	stopped bool
}

// crystallizeAction crystallizes the whole of item object (one RequestCrystallizeItem for
// count 1: the server drops a count of 0 or less in silence). It passes the craft gate
// (botclient.GateCraft, CraftGap), which crafts and craft orders share.
func crystallizeAction(object int32) Action {
	var a Action
	a.SetKind(botclient.ActCrystallize)
	a.SetPayload(botwire.EncodeRequestCrystallizeItem(object, 1))
	a.SetObject(object)
	return a
}

// planCrystallize picks the gear of the fresh warehouse list the cycle withdraws to
// crystallize (TravelMap.CrystallizeWant), with the weight guard's room left, and notes what
// the bot carries now as its own, less the clan's gear an earlier cycle withdrew (pool),
// which this one crystallizes or deposits.
func (c *Crafting) planCrystallize() {
	cz, s, w := &c.c.crystal, &c.d.World.Self, c.d.World
	*cz = crystalStep{pool: c.d.Cfg.CraftBoard.PoolGear(w.Clan.ID, s.ObjectID)}
	cz.own = make(map[int32]bool, len(w.Inventory.Items))
	for _, it := range w.Inventory.Items {
		if !cz.pool[it.ObjectID] {
			cz.own[it.ObjectID] = true
		}
	}
	var room int64
	if s.MaxLoad > 0 {
		if room = int64(s.MaxLoad)*crafterWeightPercent/100 - int64(s.Load); room <= 0 {
			return
		}
	}
	reserved := c.d.Cfg.CraftBoard.Reserved(w.Clan.ID, s.ObjectID)
	cz.want = c.d.Cfg.Travel.CrystallizeWant(c.clan().Contents, reserved, w.Skills[skillCrystallize].Level, room)
}

// notePoolGear notes the withdrawn gear the bot carries on the board (CraftBoard.NotePoolGear),
// so gear a cycle ends without depositing, on a deadline, a refused deposit or a reconnect, is
// the next cycle's to crystallize or deposit, never the bot's own. Nothing before the cycle's
// look planned.
func (c *Crafting) notePoolGear() {
	if c.c.crystal.own == nil {
		return
	}
	var ids []int32
	for _, it := range c.withdrawnGear() {
		ids = append(ids, it.ObjectID)
	}
	c.d.Cfg.CraftBoard.NotePoolGear(c.d.World.Clan.ID, c.d.World.Self.ObjectID, ids)
}

// rows are the withdrawal rows of the gear to crystallize.
func (cz *crystalStep) rows() []Row {
	rows := make([]Row, 0, len(cz.want))
	for _, t := range slices.Sorted(maps.Keys(cz.want)) {
		rows = append(rows, Row{TemplateID: t, Count: cz.want[t]})
	}
	return rows
}

// withdrawnGear are the carried items withdrawn to crystallize: unequipped, of a wanted
// template or an earlier cycle's (pool), not the bot's own.
func (c *Crafting) withdrawnGear() []botclient.Item {
	cz := &c.c.crystal
	if cz.own == nil {
		return nil
	}
	var out []botclient.Item
	for _, it := range c.d.World.Inventory.Items {
		if _, ok := cz.want[it.TemplateID]; (ok || cz.pool[it.ObjectID]) && !it.Equipped && !cz.own[it.ObjectID] {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b botclient.Item) int { return cmp.Compare(a.ObjectID, b.ObjectID) })
	return out
}

// crystalTargets are the withdrawn items still to crystallize: +0, unaugmented, worth it at
// the skill's level and not asked yet; none once the skill answered too low.
func (c *Crafting) crystalTargets() []botclient.Item {
	cz := &c.c.crystal
	if cz.stopped || c.d.Cfg == nil || c.d.Cfg.Travel == nil {
		return nil
	}
	level := c.d.World.Skills[skillCrystallize].Level
	var out []botclient.Item
	for _, it := range c.withdrawnGear() {
		if _, ok := c.d.Cfg.Travel.WorthCrystallizing(it.TemplateID, level); ok && it.Enchant == 0 && it.Augmentation == 0 && !cz.tried[it.ObjectID] {
			out = append(out, it)
		}
	}
	return out
}

// crystalsDue moves the crystals the cycle's crystallizing will give into the planner's
// inventory inv: from the wanted gear, out of warehouse, while the look plans
// (fromWarehouse), and from the withdrawn items carried still to crystallize, out of inv.
func (c *Crafting) crystalsDue(inv, warehouse map[int32]int64, fromWarehouse bool) {
	m, cz := c.d.Cfg.Travel, &c.c.crystal
	if fromWarehouse && c.c.phase == craftLook {
		for t, n := range cz.want {
			y := m.Crystals()[t]
			inv[y.Crystal()] += int64(n) * int64(y.Count())
			warehouse[t] = max(warehouse[t]-int64(n), 0)
		}
	}
	for _, it := range c.crystalTargets() {
		y := m.Crystals()[it.TemplateID]
		inv[y.Crystal()] += int64(y.Count())
		if inv[it.TemplateID] = max(inv[it.TemplateID]-int64(it.Count), 0); inv[it.TemplateID] == 0 {
			delete(inv, it.TemplateID)
		}
	}
}

// crystalLeftovers are the deposit rows of the withdrawn gear not crystallized (enchanted,
// refused or unanswered) nor still to crystallize (crystalTargets), one per object so the
// bot's own items of a template stay, less the crafting stock's own rows (depositRows).
func (c *Crafting) crystalLeftovers() []Row {
	due := make(map[int32]bool)
	for _, it := range c.crystalTargets() {
		due[it.ObjectID] = true
	}
	var rows []Row
	for _, it := range c.withdrawnGear() {
		if !c.d.Cfg.Travel.CraftItems()[it.TemplateID] && !due[it.ObjectID] {
			rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
		}
	}
	return rows
}

// crystallizeNext is the cycle's next crystallizing, ahead of its crafts: after the answer to
// the last or its timeout, at least CraftGap plus jitter after the last request. It reports
// false once nothing is left to crystallize. An unanswered request counts toward the timeout
// breaker (TimeoutStreak) and its item is never asked again; a re-plan follows the
// crystallizing when a request failed.
func (c *Crafting) crystallizeNext(now time.Time) (Action, bool) {
	y := &c.c
	cz := &y.crystal
	if cz.pending {
		if now.Before(cz.sentAt.Add(crystallizeTimeout)) {
			return Action{}, true
		}
		cz.pending, y.replan = false, true
		if y.timeouts++; y.timeouts >= c.d.Persona.Crafter.TimeoutStreak {
			c.trip(now)
			return Action{}, true
		}
	}
	targets := c.crystalTargets()
	if len(targets) == 0 {
		return Action{}, false
	}
	if now.Before(y.nextAt) {
		return Action{}, true
	}
	return crystallizeAction(targets[0].ObjectID), true
}

// crystallizeSent records a RequestCrystallizeItem that went out at now.
func (c *Crafting) crystallizeSent(a Action, now time.Time) {
	y := &c.c
	cz := &y.crystal
	if cz.tried == nil {
		cz.tried = make(map[int32]bool)
	}
	cz.tried[a.Object()] = true
	cz.pending, cz.sentAt = true, now
	y.nextAt = now.Add(c.between(botclient.CraftGap, botclient.CraftGap+craftJitter))
}

// CrystallizeMessage moves the crystallizing under way on with its answer, system message m
// (the handler "crystallize" of SystemMessage): ItemCrystallized, or CrystallizeLevelTooLow,
// which stops the cycle's crystallizing and counts toward the failure breaker (FailStreak).
// Off: nothing.
func (c *Crafting) CrystallizeMessage(m botclient.SystemMessage, now time.Time) {
	if !c.on() || c.d.Cfg == nil {
		return
	}
	y := &c.c
	cz := &y.crystal
	if !cz.pending {
		return
	}
	switch m.ID {
	case msgItemCrystallized:
		cz.pending, y.timeouts, y.fails = false, 0, 0
	case msgCrystallizeLevelTooLow:
		cz.pending, cz.stopped, y.timeouts, y.replan = false, true, 0, true
		c.failed(now)
	}
}
