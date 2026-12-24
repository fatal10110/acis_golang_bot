package clan

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Wire installs the clan member option on the brain's persona: it wraps the keep hook (Holds),
// the supply trip's hooks (Extra, InTown, HandOff) and the warehouse errand's Want, each after
// the persona's own. The hooks do nothing unless the option is active (MemberActive). The
// persona is the brain's own copy (a brain builds from the Bot's unwrapped configuration), so
// the wraps never stack across sessions. Off: nothing.
func (c *Clan) Wire() {
	if !c.on() {
		return
	}
	p := c.d.Persona
	holds, extra, inTown, handOff, want := p.Holds, p.Supply.Extra, p.Supply.InTown, p.Supply.HandOff, p.Warehouse.Want
	c.st.holds, c.st.wired = holds, true
	p.Holds = func(w *botclient.World, it Item) Hold {
		var h Hold
		if holds != nil {
			h = holds(w, it)
		}
		m := c.hold(it)
		return Hold{Keep: h.Keep || m.Keep, NoWear: h.NoWear || m.NoWear}
	}
	p.Supply.Extra = func(w *botclient.World) map[int32]int32 {
		out := make(map[int32]int32)
		if extra != nil {
			maps.Copy(out, extra(w))
		}
		for id, n := range c.ore(w) {
			out[id] = int32(min(int64(out[id])+int64(n), maxInt32))
		}
		return out
	}
	p.Supply.InTown = func(w *botclient.World) {
		if inTown != nil {
			inTown(w)
		}
		if c.MemberActive() {
			c.st.due = true
			c.st.fees = depositFees(append(c.deposit(c.orders()), c.projectRows()...))
		}
	}
	p.Supply.HandOff = func(w *botclient.World) int64 {
		var n int64
		if handOff != nil {
			n = max(handOff(w), 0)
		}
		return n + c.handOff()
	}
	p.Warehouse.Want = func(w *botclient.World, st Status, now time.Time) Request {
		if want != nil {
			if r := want(w, st, now); !empty(r) {
				return r
			}
		}
		return c.want(now)
	}
}

// empty reports whether req asks for nothing (WarehouseRequest.empty).
func empty(req Request) bool { return !req.Look && len(req.Withdraw) == 0 && len(req.Deposit) == 0 }

// deposit is what the member's visit deposits: every unequipped item its keep hook keeps that the
// bot does not keep for its own use (Keeps), quest items aside, by object; then the ore of
// orders.
func (c *Clan) deposit(orders map[int32]int64) []Row {
	var rows []Row
	materials := c.memberMaterials()
	for _, it := range c.d.World.Inventory.Items {
		if it.Equipped || it.Augmentation != 0 || it.SubCategory == botclient.SubCategoryQuest || c.st.inHold ||
			c.d.Keeps != nil && c.d.Keeps(it.TemplateID) || !c.keep(it, materials).Keep {
			continue
		}
		rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
	}
	slices.SortFunc(rows, func(x, y Row) int { return int(x.Object - y.Object) })
	ore := make(map[int32]int64)
	for _, shot := range slices.Sorted(maps.Keys(orders)) {
		if r, ok := botclient.ShotRecipe(c.d.Cfg.Travel.Recipes(), shot); ok {
			for item, n := range botclient.ShotOre(r, orders[shot]) {
				ore[item] += n
			}
		}
	}
	for _, item := range slices.Sorted(maps.Keys(ore)) {
		rows = append(rows, Row{TemplateID: item, Count: int32(min(ore[item], maxInt32))})
	}
	return rows
}

// handOff is the weight the member's next visit deposits (SupplyPolicy.HandOff), so the supply
// trip's load trigger counts the materials and gear it keeps.
func (c *Clan) handOff() int64 {
	if !c.MemberActive() {
		return 0
	}
	var w int64
	weights := c.d.Cfg.Travel.Weights()
	for _, r := range c.deposit(c.orders()) {
		w += int64(r.Count) * int64(weights[r.TemplateID])
	}
	return w
}

// MemberFees are the deposit fees of the member's visit due or asked, none without one: the shop
// visit leaves them (shop's Hooks.MemberFees). The shop's reserve runs on every tick, so this
// never plans the visit. Off: 0.
func (c *Clan) MemberFees() int64 {
	if c == nil {
		return 0
	}
	return c.st.fees
}

// depositFees are the fees of depositing rows, warehouseFee a row up to warehouseMaxRows.
func depositFees(rows []Row) int64 {
	return int64(warehouseFee) * int64(min(len(rows), warehouseMaxRows))
}

// want is the member's warehouse visit, once a supply trip's arrival made it due: a withdrawal of
// the counts the board credits to it (Owned) under the board's warehouse lease, then a deposit of
// what it keeps for the clan with the ore of the shot orders it posts once the deposit is in
// (Rule). Without the lease, or after a visit whose withdrawal went unanswered, it deposits only.
func (c *Clan) want(now time.Time) Request {
	st := &c.st
	if !st.due || st.asked {
		return Request{}
	}
	st.due, st.fees = false, 0
	if !c.MemberActive() {
		return Request{}
	}
	board, clan, self := c.d.Cfg.CraftBoard, c.d.World.Clan.ID, c.d.World.Self.ObjectID
	var req Request
	lease := false
	if owned := board.Owned(clan, c.d.World.Self.Name); len(owned) > 0 && !st.skipWithdraw {
		if lease = board.TakeLease(clan, self, now); lease {
			for _, item := range slices.Sorted(maps.Keys(owned)) {
				req.Withdraw = append(req.Withdraw, Row{TemplateID: item, Count: int32(min(owned[item], maxInt32))})
			}
		}
	}
	st.skipWithdraw = false
	orders := c.orders()
	req.Deposit = c.deposit(orders)
	st.project = 0
	if rows := c.projectRows(); len(rows) > 0 {
		req.Deposit = append(req.Deposit, rows...)
		if h := c.hooks.ProjectOpen; h != nil {
			st.project = h()
		}
	}
	if empty(req) {
		if lease {
			board.ReleaseLease(clan, self)
		}
		return Request{}
	}
	st.asked, st.askedAt, st.orders, st.lease = true, now, orders, lease
	st.fees = depositFees(req.Deposit)
	return req
}

// Rule is rule "member", after the warehouse errand: once the visit's request ended it settles it
// with the board. It lowers the member's credited counts by what the withdrawal moved, posts the
// shot orders whose ore the deposit moved with their materials in and the recipe project's order
// (Hooks.ProjectTo), and gives the warehouse lease back. It never takes the turn. Off: it does
// not match.
func (c *Clan) Rule(time.Time) (botclient.Action, bool) {
	if !c.on() {
		return botclient.Action{}, false
	}
	st := &c.st
	if !st.asked || c.running() {
		return botclient.Action{}, false
	}
	board, clan, name := c.d.Cfg.CraftBoard, c.d.World.Clan.ID, c.d.World.Self.Name
	wh := c.clan()
	if r := wh.Withdraw; !r.At.Before(st.askedAt) && st.lease {
		if r.Outcome == botclient.WarehouseDone {
			for _, row := range r.Rows {
				board.Take(clan, name, row.TemplateID, int64(row.Count))
			}
		}
		st.skipWithdraw = r.Outcome == botclient.WarehouseTimeout
	}
	if st.lease {
		board.ReleaseLease(clan, c.d.World.Self.ObjectID)
	}
	if r := wh.Deposit; !r.At.Before(st.askedAt) && r.Outcome == botclient.WarehouseDone {
		moved := make(map[int32]int64)
		for _, row := range r.Rows {
			moved[row.TemplateID] += int64(row.Count)
		}
		for _, shot := range slices.Sorted(maps.Keys(st.orders)) {
			rc, ok := botclient.ShotRecipe(c.d.Cfg.Travel.Recipes(), shot)
			if !ok {
				continue
			}
			n := min(st.orders[shot], botclient.OreShots(rc, moved))
			if n <= 0 {
				continue
			}
			for item, cnt := range botclient.ShotOre(rc, n) {
				moved[item] -= cnt
			}
			if id, ok := board.Post(clan, name, shot, n); ok {
				board.MaterialsIn(clan, id)
			}
		}
		if h := c.hooks.ProjectTo; h != nil {
			h(moved)
		}
	}
	st.asked, st.orders, st.lease, st.fees, st.project = false, nil, false, 0, 0
	return botclient.Action{}, false
}
