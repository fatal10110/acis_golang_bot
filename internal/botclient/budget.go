package botclient

import "slices"

// tier is a step of a shop visit's one budget (docs/items.md section 5):
// the visit spends on the tiers in order, each above its floor.
type tier uint8

const (
	// tierSupplies is one trip's supplies, above the reserve: the Scrolls:
	// Recovery that lift the death penalty first (recoveryWants, #491),
	// then the wanted spellbooks, the Restock rows, the shots, the HP
	// potion and Scrolls of Escape, the arrows and the Extra supplies.
	tierSupplies tier = iota
	// tierWorkshop is the workshop's own market buys (D54,
	// docs/crafter-market.md section 4): its crafts' shortfall materials,
	// each at most at its reference price, and its recipe targets' scrolls,
	// each at most at the target's capped value (want.most), never
	// MarketPolicy.MaxOverReference, in the market errand (workshopWants);
	// and in the shop errand the D-grade gear a spawned merchant sells to
	// crystallize while it lacks Crystal D (crystalGearWants, #981), then
	// its shot crafts' ore (workshopOre, #879); above the reserve floor.
	tierWorkshop
	// tierProject is the open recipe project's base materials once a known
	// workshop covers its chain (projectLacks, docs/crafter-market.md 7.4,
	// D56): the ones a spawned merchant sells in the shop errand, the
	// others in the market errand at most at their reference price, above
	// the reserve floor and at most ProjectPolicy.Share percent of the
	// adena past it a visit (projectShare).
	tierProject
	// tierGear is the gear goal and the other upgrades (gearWants), then
	// the dyes of the symbols the bot draws next (dyeWants), above the
	// reserve floor.
	tierGear
	// tierChain is the workshop chain's base materials (chainLacks): the
	// ones a spawned merchant sells in the shop errand, the others in the
	// market errand at most at their reference price, above the reserve
	// floor (docs/crafter-market.md 7.3).
	tierChain
	// tierComfort tops the supplies up (comfortWants), above the reserve
	// floor. A visit saving for the gear goal skips it.
	tierComfort
)

// want is a purchase the shop errand plans and the budget tier it is spent
// in.
type want struct {
	buyRow
	tier tier
	// whole marks a row bought in full or not at all (a symbol's dyes),
	// keep the adena its purchase leaves on top of the tier's floor (the
	// Symbol Maker's fees).
	whole bool
	keep  int64
	// most, when over 0, is the most one unit is paid in place of the
	// tier's cap (a workshop recipe scroll's capped value, offerCap).
	most int64
	// ingredient marks gear bought as an ingredient of the planned
	// exchange (exchangeWants) or to crystallize (crystalGearWants): it
	// fills no slot of its own.
	ingredient bool
	// rider marks a want that makes no visit due on its own (dueWants):
	// it is bought only in a visit another want makes due.
	rider bool
}

// reserve is the adena a shop visit never spends: ShopPolicy.KeepAdena,
// and at least the trip home, one Scroll of Escape at a merchant's base
// price, plus a clan member's deposit fees (memberFees) and a merchant's
// valuables deposit fees (valuableFees).
func (b *Brain) reserve() int64 {
	r := int64(b.persona.Shop.KeepAdena)
	if m := b.cfg.Travel; m != nil {
		r = max(r, int64(m.cheapest[scrollOfEscape]))
	}
	return r + b.memberFees() + b.valuableFees()
}

// floor is the adena the purchases of tier t never spend: the reserve, and
// for every tier past the supplies (workshop, project, gear, chain and
// comfort) at
// least GearPolicy.KeepAdena, the reserve floor that pays the next trips'
// supplies.
func (b *Brain) floor(t tier) int64 {
	if t == tierSupplies {
		return b.reserve()
	}
	return max(b.reserve(), int64(b.persona.Gear.KeepAdena))
}

// wants are the shop errand's planned purchases in budget order: the
// supplies tier (recoveryWants, the wanted spellbooks it lacks, by id, the
// restocks of its class under their minimum, in persona order, then
// shotWants, supplyWants, arrowWants, reagentWants, extraWants and
// raiseScrollWants), then the
// workshop tier (the D-grade gear to crystallize, crystalGearWants, then
// the shot crafts' ore, workshopOre), then the project tier
// (the open recipe project's base materials merchants sell, projectLacks),
// then the gear tier (gearWants, then dyeWants), then the chain tier (the
// workshop chain's base materials merchants sell, chainLacks), then, with
// comfort, the comfort tier (comfortWants).
func (b *Brain) wants(comfort bool) []want {
	p := &b.persona.Shop
	var out []want
	add := func(t tier, rows []buyRow) {
		for _, r := range rows {
			out = append(out, want{buyRow: r, tier: t})
		}
	}
	// Lifting the death penalty comes first (#491).
	add(tierSupplies, b.recoveryWants())
	if p.Books {
		var books []buyRow
		for id := range b.shop.books {
			if b.carried(id) == 0 {
				books = append(books, buyRow{Item: id, Count: 1})
			}
		}
		slices.SortFunc(books, func(a, b buyRow) int { return int(a.Item - b.Item) })
		add(tierSupplies, books)
	}
	for _, r := range p.Restock {
		if _, shot := b.shotTable()[r.Item]; !r.For.fits(b.world.Self.ClassID) || shot && !b.usableShot(r.Item) {
			continue
		}
		if have := b.carried(r.Item); have < r.Min && r.Max > have {
			add(tierSupplies, []buyRow{{Item: r.Item, Count: r.Max - have}})
		}
	}
	add(tierSupplies, b.shotWants())
	add(tierSupplies, b.supplyWants())
	add(tierSupplies, b.arrowWants())
	add(tierSupplies, b.reagentWants())
	add(tierSupplies, b.extraWants())
	for _, r := range b.raiseScrollWants() {
		out = append(out, want{buyRow: r, tier: tierSupplies, rider: true})
	}
	// The D-grade gear to crystallize goes before the shot crafts' ore: the
	// workshop plans no ore for a shot without its crystal (#981).
	for _, r := range b.crystalGearWants() {
		out = append(out, want{buyRow: r, tier: tierWorkshop, ingredient: true})
	}
	add(tierWorkshop, b.workshopOre())
	add(tierProject, b.projectLacks(true))
	for _, r := range b.exchangeWants() {
		out = append(out, want{buyRow: r, tier: tierGear, whole: true, ingredient: true})
	}
	add(tierGear, b.gearWants())
	dyes, fee := b.dyeWants()
	for _, r := range dyes {
		out = append(out, want{buyRow: r, tier: tierGear, whole: true, keep: fee})
	}
	add(tierChain, b.chainLacks(true))
	if comfort {
		add(tierComfort, b.comfortWants())
	}
	return out
}

// shopWants are the items the bot buys now and how many: the supplies,
// project, gear and chain tiers of wants, in order. The comfort tier never
// makes a visit due nor opens a list: it only tops up what a window opened
// anyway sells (buyRows). Unless anyAdena, only what the bot's adena past
// its tier's floor (for the project tier, its ProjectShare of it) buys one
// of at a merchant's base price is listed.
func (b *Brain) shopWants(anyAdena bool) []buyRow {
	var rows []buyRow
	for _, w := range b.dueWants(anyAdena) {
		rows = append(rows, w.buyRow)
	}
	return rows
}

// dueWants are shopWants with their tiers, in budget order; none when
// every one is a rider.
func (b *Brain) dueWants(anyAdena bool) []want {
	adena := int64(b.carried(adenaID))
	var out []want
	for _, w := range b.wants(false) {
		if !anyAdena && b.cfg.Travel != nil {
			price, ok := b.cfg.Travel.cheapest[w.Item]
			left := adena - b.floor(w.tier)
			if w.tier == tierProject {
				left = b.projectShare(left)
			}
			if !ok || int64(price) > left {
				continue
			}
		}
		out = append(out, w)
	}
	if !slices.ContainsFunc(out, func(w want) bool { return !w.rider }) {
		return nil
	}
	return out
}

// piece reports whether id is a weapon or armor template (wearable, or
// one that crystallizes), which never stacks: merchants sell it a row a
// unit (buyRows).
func (b *Brain) piece(id int32) bool {
	m := b.cfg.Travel
	if m == nil || m.stackable[id] {
		return false
	}
	_, gear := m.gear[id]
	return gear || m.crystals[id].count > 0
}

// buyRows is the purchase from window l, the budget spent tier by tier:
// per wanted item it sells at a price, as many as the window's stock and
// the adena past the tier's floor allow, the project tier's rows together
// at most its ProjectShare of the adena past its floor when it starts
// (projectShare); of the gear, the first piece per
// slot, a bow followed by its arrows (arrowRow) unless already wanted, and
// a piece of the planned set (gearGoal) only with the rest of the set
// still paid at its cheapest base price, wherever it is sold (but for a
// piece of the slot the open project's product fills, unsaved); a whole
// row in full only, leaving its keep; a piece (a weapon or armor) a row a
// unit. The
// comfort tier is skipped while the visit saves for the gear goal, or in
// the grade jump's window for the jump goal (jumpGoal, saves), never for a
// piece of the slot the open project's product fills (unsaved), and tops
// up nothing an earlier row bought.
func (b *Brain) buyRows(l BuyList) []buyRow {
	var spent int64
	var rows []buyRow
	var bought [slotCount]bool
	wants := b.wants(true)
	goal, set := b.gearGoal()
	if jump := b.jumpGoal(); len(jump) > 0 {
		goal = jump
	}
	// saved: the planned set's pieces the rest reserve holds.
	goal, saved := b.unsaved(goal), b.unsaved(set)
	share := int64(-1) // the project tier's adena left, set at its first row
	checked, saving := false, false
	for i := 0; i < len(wants); i++ {
		w := wants[i]
		t := w.tier
		if t == tierComfort {
			if !checked {
				checked = true
				left := int64(l.Money) - spent - b.floor(tierComfort)
				saving = b.saves(goal, left, rows)
			}
			if saving || slices.ContainsFunc(rows, func(r buyRow) bool { return r.Item == w.Item }) {
				continue
			}
		}
		slot := slotNone
		if g, ok := b.gearItem(w.Item); ok && !w.ingredient {
			if slot = slotOf(g.part); bought[slot] {
				continue
			}
			t = max(t, tierGear)
		}
		var rest int64 // the planned set's pieces still to buy after this one
		if slices.Contains(set, w.Item) {
			for _, id := range saved {
				if id != w.Item && !slices.ContainsFunc(rows, func(r buyRow) bool { return r.Item == id }) {
					rest += int64(b.cfg.Travel.cheapest[id])
				}
			}
		}
		j := slices.IndexFunc(l.Items, func(it ShopItem) bool { return it.TemplateID == w.Item })
		if j < 0 || l.Items[j].Price <= 0 {
			continue
		}
		it := l.Items[j]
		n := int64(w.Count)
		if it.Count > 0 {
			n = min(n, int64(it.Count))
		}
		n = min(n, (int64(l.Money)-spent-b.floor(t)-rest-w.keep)/int64(it.Price))
		// The server refuses a row of more than one of a non-stackable item
		// (merchant.Service.Buy, BuyQuantityExceeded): a piece goes a row a
		// unit, as many as the request's rows still allow.
		piece := b.piece(w.Item)
		if piece {
			n = min(n, int64(shopMaxRows-len(rows)))
		}
		if w.tier == tierProject {
			if share < 0 {
				share = b.projectShare(int64(l.Money) - spent - b.floor(tierProject))
			}
			n = min(n, share/int64(it.Price))
		}
		if n < 1 || w.whole && n < int64(w.Count) {
			continue
		}
		if w.tier == tierProject {
			share -= n * int64(it.Price)
		}
		bought[slot] = true
		spent += n * int64(it.Price)
		if piece {
			for range n {
				rows = append(rows, buyRow{Item: w.Item, Count: 1})
			}
		} else {
			rows = append(rows, buyRow{Item: w.Item, Count: int32(n)})
		}
		if slot == slotWeapon {
			r, ok := b.arrowRow(b.cfg.Travel.arrows[w.Item])
			if ok && !slices.ContainsFunc(wants, func(x want) bool { return x.Item == r.Item }) {
				wants = slices.Insert(wants, i+1, want{buyRow: r, tier: tierSupplies})
			}
		}
		if len(rows) == shopMaxRows {
			break
		}
	}
	return rows
}

// saves reports whether a visit that bought rows saves for gear goal
// (gearGoal), so it skips the comfort tier: part of the goal is not among
// rows and left, the adena past the reserve floor, has the adena that part
// still takes (spend) within reach (reaches).
func (b *Brain) saves(goal []int32, left int64, rows []buyRow) bool {
	var rest []int32
	for _, id := range goal {
		if !slices.ContainsFunc(rows, func(r buyRow) bool { return r.Item == id }) {
			rest = append(rest, id)
		}
	}
	return len(rest) > 0 && b.reaches(b.spend(rest), left)
}

// reaches reports whether left adena has a goal costing price within
// reach: it is at least GearPolicy.SaveFrom percent of the price, so the
// bot saves for the goal.
func (b *Brain) reaches(price, left int64) bool {
	from := int64(b.persona.Gear.SaveFrom)
	return from > 0 && left > 0 && left*100 >= price*from
}

// extraWants are the Extra supplies (SupplyPolicy.Extra) the shop errand
// buys after the bot's own (refillRow).
func (b *Brain) extraWants() []buyRow {
	var rows []buyRow
	for _, s := range b.supplies() {
		if r, ok := b.refillRow(s); ok && s.extra {
			rows = append(rows, r)
		}
	}
	return rows
}

// comfortWants are the comfort tier's purchases (ShopPolicy.Comfort): the
// bot's own supplies the use meter sizes (the HP potion, the Scrolls of
// Escape and shots without a ShotStock Max), each from a spawned merchant
// and topped up to its trip target where the supplies tier, buying only
// under Refill percent, left it short; then the build's buff potion
// (buffPotionRow).
func (b *Brain) comfortWants() []buyRow {
	if !b.persona.Shop.Comfort {
		return nil
	}
	fixedShots := b.shotStock().Max != 0
	var rows []buyRow
	for _, s := range b.supplies() {
		if _, shot := b.shotTable()[s.item]; s.extra || shot && fixedShots {
			continue
		}
		if _, ok := b.restockOf(s.item); ok || b.cfg.Travel != nil && !b.cfg.Travel.spawnedSold[s.item] {
			continue
		}
		if have := b.carried(s.item); have < s.count {
			rows = append(rows, buyRow{Item: s.item, Count: s.count - have})
		}
	}
	if r, ok := b.buffPotionRow(); ok {
		rows = append(rows, r)
	}
	return rows
}

// inKeepSet reports whether template id is in the loadout's keep set: what
// the bot buys beyond its trip targets and never sells. The Scroll of
// Escape is, the trip home, the resurrection scrolls (raiseScrolls), the build's buff potion
// (GearClass.BuffPotion), the dyes of the symbols the bot draws next
// until they are drawn (plannedDye), the Scroll: Recovery of its level
// band (keepsRecovery), and the planned exchange's gear and crystals
// (exchangeKeeps).
func (b *Brain) inKeepSet(id int32) bool {
	return id == scrollOfEscape || slices.ContainsFunc(raiseScrolls, func(r raiseScroll) bool { return r.item == id }) || id != 0 && id == b.gearClass().BuffPotion || b.plannedDye(id) || b.keepsRecovery(id) || b.exchangeKeeps(id)
}
