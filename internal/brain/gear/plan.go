package gear

import (
	"cmp"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// adenaID is adena's template id (botclient's adenaID).
const adenaID int32 = 57

// BuyRow is botwire's: one row of a purchase.
type BuyRow = botwire.BuyRow

// Wants are the pieces the shop errand buys in the gear tier, one of each: the merchant
// pieces of the plan (ShopPlan) the adena past the reserve floor buys at their cheapest
// base price, best first; the planned set's pieces only when it buys all of them, so
// the bot saves for a set rather than buy part of it. None takes the load into the
// half-speed band (gearFits): the set fits as a whole or is left out, and the other
// pieces fit on top of it, best first. Off: none.
func (g *Gear) Wants() []BuyRow {
	if !g.on() || g.travel() == nil {
		return nil
	}
	budget := int64(view.Carried(g.d.World, adenaID)) - g.d.Shop.Floor(needs.TierGear)
	if budget <= 0 {
		return nil
	}
	ids, set := g.shopPlan()
	var chosen []BuyRow
	if setRows := oneEach(set); g.spend(set) <= budget && g.loadFits(setRows...) {
		chosen = setRows
	}
	cheapest := g.travel().Cheapest()
	for _, id := range ids {
		r := BuyRow{Item: id, Count: 1}
		if !slices.Contains(set, id) && int64(cheapest[id]) <= budget && g.gearFits(chosen, r) {
			chosen = append(chosen, r)
		}
	}
	var rows []BuyRow
	for _, id := range ids {
		if r := (BuyRow{Item: id, Count: 1}); slices.Contains(chosen, r) {
			rows = append(rows, r)
		}
	}
	return rows
}

// oneEach are buy rows for one of each of ids.
func oneEach(ids []int32) []BuyRow {
	rows := make([]BuyRow, len(ids))
	for i, id := range ids {
		rows[i] = BuyRow{Item: id, Count: 1}
	}
	return rows
}

// gearFits reports whether buying rows and add on top of the load keeps it under the
// half-speed band (loadFits).
func (g *Gear) gearFits(rows []BuyRow, add BuyRow) bool {
	return g.loadFits(append(slices.Clip(rows), add)...)
}

// loadFits reports whether buying rows on top of the load keeps it under the half-speed
// band; with the weight limit or the item weights unknown it does.
func (g *Gear) loadFits(rows ...BuyRow) bool {
	s := &g.d.World.Self
	m := g.travel()
	if s.MaxLoad <= 0 || m == nil || len(m.Weights()) == 0 {
		return true
	}
	load := int64(s.Load)
	for _, r := range rows {
		load += int64(m.Weights()[r.Item]) * int64(cmp.Or(r.Count, 1))
	}
	return view.WeightBand(int32(load), s.MaxLoad) < view.SlowBand
}

// Price is the cost of one of each of ids at their cheapest base price, else their
// market price (PiecePrice). Off: 0.
func (g *Gear) Price(ids []int32) int64 {
	if !g.on() || g.travel() == nil {
		return 0
	}
	return g.price(ids)
}

func (g *Gear) price(ids []int32) int64 {
	var sum int64
	for _, id := range ids {
		sum += g.piecePrice(id)
	}
	return sum
}

// Spend is the adena one of each of ids still takes (pieceSpend): Price without the
// carried crystals' opportunity cost, what an affordability test weighs against the
// adena. Off: 0.
func (g *Gear) Spend(ids []int32) int64 {
	if !g.on() || g.travel() == nil {
		return 0
	}
	return g.spend(ids)
}

func (g *Gear) spend(ids []int32) int64 {
	var sum int64
	for _, id := range ids {
		p, _ := g.pieceSpend(id)
		sum += p
	}
	return sum
}

// Plan is what the gear errand would buy (GearPolicy.Buy): per slot without a carried
// upgrade, every piece merchants sell, or a store lists (PlanPieces, priced by
// PiecePrice), that beats the worn one, by slot then score, best first. In a slot the
// armor set the bot buys towards decides (bestSet on shopPool), the set's piece is the
// only one, a carried upgrade there notwithstanding, and set are those pieces: the ones
// the bot neither wears nor carries. The bot buys towards the set only when the adena
// past the gear tier's floor pays for them or has them within reach (reaches), so it
// saves for the set; out of reach, the set's slots take single pieces like the others.
//
// In the grade jump's window (GearPolicy.SaveBefore) every piece and set must also be
// worth its price against the jump goal's (worthBefore). Off: none.
func (g *Gear) Plan() (ids, set []int32) {
	if !g.on() {
		return nil, nil
	}
	return g.gearPlan()
}

func (g *Gear) gearPlan() (ids, set []int32) {
	return g.planGear(g.price(g.jumpGoal()))
}

// planGear is gearPlan with the grade jump's goal priced at jump; 0 for none, which
// buys every piece that beats the worn one. The last plan is returned again, copied,
// while every input it read holds (planCache); a plan computed anew asks each thing of
// the unchanged bot once (planMemo).
func (g *Gear) planGear(jump int64) (ids, set []int32) {
	p := &g.d.Persona.Gear
	if !p.Buy || !p.Equip || g.travel() == nil {
		g.plans++
		return nil, nil
	}
	c := &g.plan[g.planSlot()]
	was, memo := g.planning, g.memo
	g.planning, g.memo = true, nil
	defer func() { g.planning, g.memo = was, memo }()
	if in := g.planInputsOf(jump); !c.holds(g, &in) {
		g.memo = &planMemo{}
		ids, set := g.freshPlan(jump)
		c.keep(g, in, ids, set)
	}
	return slices.Clone(c.ids), slices.Clone(c.set)
}

// Planning reports whether a plan is being computed: the keep set it asks (the
// exchange's plannedExchange) reads the last plan kept instead of planning again. Off:
// false.
func (g *Gear) Planning() bool { return g.on() && g.planning }

// LastPlan is the pieces of the last plan kept for the bot's own grade, copied, and
// whether there is one: what a reader inside a plan takes instead of planning again
// (Planning, the exchange's gearExchange). Off: none.
func (g *Gear) LastPlan() (ids []int32, ok bool) {
	if !g.on() || !g.plan[0].ok {
		return nil, false
	}
	return slices.Clone(g.plan[0].ids), true
}

// freshPlan computes planGear's plan.
func (g *Gear) freshPlan(jump int64) (ids, set []int32) {
	g.plans++
	w := g.worn()
	gear := g.travel().Gear()
	var held [slotCount]bool
	for _, it := range g.d.World.Inventory.Items {
		if g.upgrade(it, &w) {
			gi, _ := g.gearItem(it.TemplateID)
			held[slotOf(gi.Part())] = true
		}
	}
	// The set bought is the reference monster's (valuer): the one worn is picked by spot
	// (wearSet), and buying stays off the spot (#1040). The second set (rowSets) is
	// bought once the first is owned (secondBuy).
	plan, planned := g.bestSet(&w, g.shopPool(), g.valuer())
	sets, n := g.rowSets(&w)
	budget := int64(view.Carried(g.d.World, adenaID)) - g.d.Shop.Floor(needs.TierGear)
	// unseen holds a set's purchase while one of the two sets may be stored unseen
	// (setsUnknown): its slots take no single piece either.
	unseen := false
	var missing []int32
	if planned {
		missing = missingOf(&plan)
		price := g.spend(missing)
		unseen = len(missing) > 0 && g.setsUnknown(&w, &sets, n)
		planned = unseen || (price <= budget || view.Reaches(g.d.Persona, price, budget)) && g.worthBefore(missing, &w, jump)
	}
	var second []int32
	if !planned || len(missing) == 0 {
		second = g.secondBuy(&w, &sets, n, budget, jump)
	}
	for _, id := range g.planPieces() {
		gi := gear[id]
		s := slotOf(gi.Part())
		if slices.Contains(second, id) {
			ids = append(ids, id)
			set = append(set, id)
			continue
		}
		if planned && plan.decides(s) {
			if plan.pieces[s] == id && plan.missing[s] && !unseen {
				ids = append(ids, id)
				set = append(set, id)
			}
			continue
		}
		if _, priced := g.pieceCost(id); held[s] || !priced {
			continue
		}
		if view.UnarmedBow(g.d.World, g.d.Persona, g.travel(), id) || !g.buysPiece(id, &w) || !g.worthBefore([]int32{id}, &w, jump) {
			continue
		}
		ids = append(ids, id)
	}
	class := g.class()
	// Under a worn shadow weapon the permanent weapons rank as beats weighs them, without
	// the carried shots (beatsAsBy): the first one is the goal.
	rented := view.IsShadow(g.travel(), w[slotWeapon].TemplateID)
	score := func(gi *botclient.GearItem) float64 {
		return g.pieceScoreBy(&w, gi, Item{}, !rented || slotOf(gi.Part()) != slotWeapon)
	}
	// Each piece is scored once, not at every comparison of the sort.
	scores := make(map[int32]float64, len(ids))
	if len(ids) > 1 {
		for _, id := range ids {
			gi := gear[id]
			scores[id] = score(&gi)
		}
	}
	slices.SortStableFunc(ids, func(x, y int32) int {
		gx, gy := gear[x], gear[y]
		return cmp.Or(cmp.Compare(slotOf(gx.Part()), slotOf(gy.Part())), cmp.Compare(scores[y], scores[x]), cmp.Compare(class.WeaponRank(gx.Kind()), class.WeaponRank(gy.Kind())))
	})
	return ids, set
}

// Goal is the next upgrade, the one the shop errand buys or saves for (docs/items.md
// section 5): the first of the plan's pieces, the best piece of the first slot with
// one, or every piece of the planned set to buy when that is one of them (Plan,
// docs/items.md section 6); set is that set's pieces to buy. In the grade jump's window
// it holds only the pieces worth buying before the jump, and a visit saves for the jump
// goal instead (Jump). Off: none.
func (g *Gear) Goal() (goal, set []int32) {
	if !g.on() {
		return nil, nil
	}
	ids, set := g.gearPlan()
	switch {
	case len(ids) == 0:
		return nil, set
	case slices.Contains(set, ids[0]):
		return set, set
	}
	return ids[:1], set
}

// nextGrade is the grade of the next grade jump: the grade above the one the bot wears
// (grade), when GearPolicy.MaxGrade allows it and the bot's level is within
// GearPolicy.SaveBefore levels below the level that grade's Expertise comes at
// (botclient.ExpertiseLevels).
func (g *Gear) nextGrade() (int32, bool) {
	p := &g.d.Persona.Gear
	levels := botclient.ExpertiseLevels()
	next := g.grade() + 1
	if next > p.MaxGrade || int(next) > len(levels) {
		return 0, false
	}
	lvl, at := g.d.World.Self.Level, levels[next-1]
	return next, lvl < at && at-lvl <= p.SaveBefore
}

// Jump is what a shop visit saves for in the grade jump's window (nextGrade,
// docs/items.md section 6): the next grade's core pieces the gear errand would buy once
// it wears that grade (the plan one grade ahead), weapon first: the best such weapon;
// with none, or one carried, the planned set of that grade, else its best body piece
// and, unless that is full armor, its best legs piece. Nil outside the window. They are
// saved for, never bought before the jump. Off: none.
func (g *Gear) Jump() []int32 {
	if !g.on() {
		return nil
	}
	return g.jumpGoal()
}

func (g *Gear) jumpGoal() []int32 {
	next, ok := g.nextGrade()
	if !ok || !g.d.Persona.Gear.Buy || !g.d.Persona.Gear.Equip || g.travel() == nil {
		return nil
	}
	g.ahead = true
	ids, set := g.planGear(0)
	g.ahead = false
	gear := g.travel().Gear()
	best := func(s gearSlot) (botclient.GearItem, int32, bool) {
		for _, id := range ids {
			if gi := gear[id]; slotOf(gi.Part()) == s && gi.Grade() == next {
				return gi, id, true
			}
		}
		return botclient.GearItem{}, 0, false
	}
	if _, id, ok := best(slotWeapon); ok {
		return []int32{id}
	}
	if len(set) > 0 && gear[set[0]].Grade() == next {
		return set
	}
	var goal []int32
	body, id, ok := best(slotBody)
	if ok {
		goal = append(goal, id)
	}
	if !ok || body.Part() != botclient.PartFullArmor {
		if _, id, ok := best(slotLegs); ok {
			goal = append(goal, id)
		}
	}
	return goal
}

// worthBefore reports whether buying ids before the grade jump is worth it against a
// jump goal costing jump (GearPolicy.SaveWorth): their score gain over what the bot
// wears in the slots they fill, full armor filling the legs too, is at least SaveWorth
// times the share of jump their price is, both as fractions, a weapon valued as beats
// values it (pieceScore: with the model, charged with the shot the bot can keep it
// charged with) and the set bonus left out. True with no goal (jump 0), and for pieces
// that fill empty slots.
func (g *Gear) worthBefore(ids []int32, w *Worn, jump int64) bool {
	f := g.d.Persona.Gear.SaveWorth
	if jump <= 0 || f <= 0 || len(ids) == 0 {
		return true
	}
	gear := g.travel().Gear()
	var slots [slotCount]bool
	var gain, value float64
	for _, id := range ids {
		gi := gear[id]
		gain += g.pieceScore(w, &gi, Item{})
		slots[slotOf(gi.Part())] = true
		if gi.Part() == botclient.PartFullArmor {
			slots[slotLegs] = true
		}
	}
	for s, on := range slots {
		if c, ok := g.gearItem(w[s].TemplateID); on && ok {
			value += g.pieceScore(w, &c, w[s])
		}
	}
	if value <= 0 {
		return true
	}
	return (gain-value)*float64(jump) >= f*float64(g.price(ids))*value
}
