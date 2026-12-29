package market

import (
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The customer's demand on the market board (docs/crafter-market.md section 6, DH3, DH6, DH8;
// the present market_trip.go and ledger_sources.go): a bot with a gear goal publishes the
// pieces it pays for, its next grade's, its project's ingredients and its ledger sources, so
// the workshops craft for it and the hunters hunt for it. The board is in memory: nothing here
// sends a packet, and the publish is bounded by demandGap, once per call of a visit's plan
// (the demand tick publishes the workshop's wants, not this).

const (
	// demandGap is how often the demand is computed and the board's copy refreshed
	// (market_trip.go demandGap).
	demandGap = time.Minute
	// unitsMax bounds a unit count to what the board's int32 holds.
	unitsMax = 1<<31 - 1
)

// publishedDemand is what a customer last published to the board's demand: its next-grade
// pieces, its project's ingredients and its source pieces. The brain's goroutine owns it.
type publishedDemand struct {
	next     time.Time
	sent     []botclient.DemandPiece
	grade    []botclient.GradePiece
	projects []botclient.WantPiece
	sources  []botclient.WantPiece
}

// registry is the market board (Config.Market), nil for none.
func (m *Market) registry() *botclient.StoreRegistry {
	if m.d.Cfg == nil {
		return nil
	}
	return m.d.Cfg.Market
}

// log is the logger of the demand lines.
func (m *Market) log() *slog.Logger {
	if m.d.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return m.d.Log
}

// now is the brain's clock, the zero time without one.
func (m *Market) now() time.Time {
	if m.d.Now == nil {
		return time.Time{}
	}
	return m.d.Now()
}

// workshops reports whether the brain plays the workshop (view.Workshops).
func (m *Market) workshops() bool { return view.Workshops(m.d.Persona, m.travel()) }

// scrollSaleOn and itemSaleOn report the two sale routes (view.ScrollSaleOn, view.ItemSaleOn).
func (m *Market) scrollSaleOn() bool { return view.ScrollSaleOn(m.d.World, m.d.Persona, m.d.Cfg) }
func (m *Market) itemSaleOn() bool   { return view.ItemSaleOn(m.d.World, m.d.Persona, m.d.Cfg) }

// floor is the adena the bot keeps back for a tier (the shop's floor); 0 with no shop.
func (m *Market) floor(t needs.Tier) int64 { return m.d.Shop.Floor(t) }

// PublishDemand publishes, at now, a bot's recipe project's drop-only ingredients, and a
// customer's gear goal pieces to the market board's demand, its next-grade pieces (DH3) and
// its ledger source pieces (DH8), each computed once per demandGap and sent only when they
// changed. A workshop is no customer. The board drops them when the bot stops
// (Stop, StoreRegistry.Leave). The visit's plan calls it (startMarket). Off: nothing.
func (m *Market) PublishDemand(now time.Time) {
	if !m.on() {
		return
	}
	r, d := m.registry(), &m.pub
	if r == nil || m.d.World.Self.ObjectID == 0 || now.Before(d.next) {
		return
	}
	self := m.d.World.Self.ObjectID
	d.next = now.Add(demandGap)
	if p := m.projectPieces(); !slices.Equal(p, d.projects) {
		r.SetProjects(self, p)
		d.projects = p
	}
	if m.workshops() {
		return
	}
	if g := m.gradePieces(); !slices.Equal(g, d.grade) {
		r.SetNextGrade(self, g)
		d.grade = g
	}
	if s := m.sourcePieces(); !slices.Equal(s, d.sources) {
		r.SetSources(self, s)
		d.sources = s
	}
	pieces := m.demandPieces()
	if slices.Equal(pieces, d.sent) {
		return
	}
	r.SetDemand(self, pieces)
	d.sent = pieces
}

// gradePieces are a customer's next-grade pieces (DH3, docs/demand-hunts.md), by their own
// selector, not the gear plan's: at the grade above its Expertise's, within
// GearPolicy.MaxGrade, the pieces of one armor set of its class's armor kind and one weapon
// of its class's first weapon type (else the one it wields) whose source is a drop, a spoil
// or a craft. Each is at its reference price as most, and pays it bounded by the adena past
// its gear tier's floor. Only the ledger reads them. Persona.DemandWornGrade (#1500) has it
// ask for the best grade the bot can wear instead (wornGradePieces).
func (m *Market) gradePieces() []botclient.GradePiece {
	if m.d.Persona.DemandWornGrade {
		return m.wornGradePieces()
	}
	r, t := m.registry(), m.travel()
	next := m.d.World.Skills[botclient.ExpertiseSkill].Level + 1
	if r == nil || t == nil || next > m.d.Persona.Gear.MaxGrade || int(next) > len(botclient.ExpertiseLevels()) {
		return nil
	}
	return m.gradeGoal(r, t, next)
}

// wornGradePieces are the next-grade pieces under Persona.DemandWornGrade (#1500): per slot,
// the best grade the bot can wear that has a piece to ask for and is above what it wears there.
// The grade it can wear is its Expertise's within GearPolicy.MaxGrade, or, in the grade jump's
// window (GearPolicy.SaveBefore levels below the level that grade comes at, Gear.NextGrade),
// the next one. From it down to D the selector (gradeGoal) answers the pieces of a grade that
// have a source, and a slot takes the first it is offered: one asked at a higher grade is not
// asked again, a full armor asked covers the legs, and a slot worn at that grade or above
// (wornAtGrade) is not asked at it or below. The datapack has the A weapons hunted and no A
// armor set (every piece of Dark Crystal, Tallum, Nightmare and Majestic has no source), the B
// and C sets crafted from hunted scrolls: a level 63 bot in D gear so asks the A weapon and the
// B armor, never the S pieces it cannot wear and never nothing. A bot wearing the set and weapon
// of its grade asks for nothing, and so does one with no grade (level 0 of the skill, outside
// the first window: the no-grade gear is not asked for) or with nothing hunted above what it
// wears. Sorted by item.
func (m *Market) wornGradePieces() []botclient.GradePiece {
	r, t := m.registry(), m.travel()
	if r == nil || t == nil {
		return nil
	}
	top := min(m.d.World.Skills[botclient.ExpertiseSkill].Level, m.d.Persona.Gear.MaxGrade)
	if next, ok := m.d.Gear.NextGrade(); ok {
		top = next
	}
	worn, gear := m.d.Gear.Worn(), t.Gear()
	asked := map[botclient.GearSlot]bool{}
	var ids []int32
	for grade := top; grade >= 1; grade-- {
		for _, id := range m.gradeItems(r, t, grade) {
			gi, ok := gear[id]
			if !ok {
				continue
			}
			slot := botclient.SlotOf(gi.Part())
			if asked[slot] || wornAtGrade(&worn, gear, slot) >= grade {
				continue
			}
			asked[slot] = true
			if gi.Part() == botclient.PartFullArmor {
				asked[botclient.SlotLegs] = true
			}
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return m.gradePiecesOf(t, ids)
}

// wornAtGrade is the grade of what covers slot in worn: the piece worn there, and for the
// legs a full armor worn over them (grade 0 for none, or one gear does not know).
func wornAtGrade(worn *botclient.Worn, gear map[int32]botclient.GearItem, slot botclient.GearSlot) int32 {
	grade := gear[worn[slot].TemplateID].Grade()
	if slot == botclient.SlotLegs {
		if body := gear[worn[botclient.SlotBody].TemplateID]; body.Part() == botclient.PartFullArmor {
			grade = max(grade, body.Grade())
		}
	}
	return grade
}

// gradeItems are the items of the selector (ledgerIndex.GradeGoal) at grade, for the bot's
// class and the weapon it plays (its class's first weapon type, else the one it wields).
func (m *Market) gradeItems(r *botclient.StoreRegistry, t *botclient.TravelMap, grade int32) []int32 {
	var build facts.Build
	if m.d.Build != nil {
		build = m.d.Build()
	}
	cls := view.GearClass(build)
	weapon := ""
	if len(cls.Weapons) > 0 {
		weapon = cls.Weapons[0]
	} else if g, ok := t.Gear()[m.d.Gear.Worn()[botclient.SlotWeapon].TemplateID]; ok {
		weapon = g.Kind()
	}
	return r.LedgerIndex().GradeGoal(grade, cls.Armor, cls.Shield, weapon)
}

// gradeGoal are the pieces of the selector at grade (gradeItems).
func (m *Market) gradeGoal(r *botclient.StoreRegistry, t *botclient.TravelMap, grade int32) []botclient.GradePiece {
	return m.gradePiecesOf(t, m.gradeItems(r, t, grade))
}

// gradePiecesOf are the items as grade pieces, each at its reference price as most and paying
// it bounded by the adena past its gear tier's floor.
func (m *Market) gradePiecesOf(t *botclient.TravelMap, ids []int32) []botclient.GradePiece {
	left := max(int64(m.carried(adenaID))-m.floor(needs.TierGear), 0)
	var out []botclient.GradePiece
	for _, id := range ids {
		most := int64(t.Prices()[id])
		var p botclient.GradePiece
		p.SetItem(id)
		p.SetMost(most)
		p.SetPays(min(most, left))
		out = append(out, p)
	}
	return out
}

// projectPieces are the open recipe project's drop-only ingredients the bot still lacks
// (Hooks.ProjectUnits), by item (DH3): the units not come since the plan, at the reference
// price bounded by the adena past the project tier's floor. None with none.
func (m *Market) projectPieces() []botclient.WantPiece {
	t := m.travel()
	if m.d.Hooks.ProjectUnits == nil || t == nil {
		return nil
	}
	units := m.d.Hooks.ProjectUnits()
	if len(units) == 0 {
		return nil
	}
	left := max(int64(m.carried(adenaID))-m.floor(needs.TierProject), 0)
	var out []botclient.WantPiece
	for _, id := range slices.Sorted(maps.Keys(units)) {
		if n := units[id]; n > 0 {
			out = append(out, wantPiece(id, n, min(int64(t.Prices()[id]), left)))
		}
	}
	return out
}

// wantPiece is n units of item at price a unit.
func wantPiece(item, n int32, price int64) botclient.WantPiece {
	var w botclient.WantPiece
	w.SetItem(item)
	w.SetUnits(n)
	w.SetPrice(price)
	return w
}

// demandPieces are the gear goal's pieces (Gear.Goal) as board demand: the most the bot pays
// for each (marketCap), the recipe that makes it (recipeFor) and one unit, then the shots the
// workshops craft for its weapons (demandShots) the same way, one craft's batch of them a
// unit (the recipe's product count). A piece with no cap is left out: no store sells it to
// the bot. Each pays its most bounded by the adena past the gear tier's floor (DH6); a piece
// at pays 0 stays. One the bot carries the units of already is stocked: it stays too, and no
// customer sale names the bot for it (itemOffers).
func (m *Market) demandPieces() []botclient.DemandPiece {
	goal, _ := m.d.Gear.Goal()
	shotIDs := m.demandShots(goal)
	left := max(int64(m.carried(adenaID))-m.floor(needs.TierGear), 0)
	var out []botclient.DemandPiece
	for _, id := range slices.Concat(goal, shotIDs) {
		most, ok := m.marketCap(id, 0)
		if !ok || most <= 0 {
			continue
		}
		var p botclient.DemandPiece
		p.SetItem(id)
		p.SetMost(most)
		p.SetPays(min(most, left))
		p.SetRecipe(m.recipeFor(id))
		p.SetUnits(1)
		if slices.Contains(shotIDs, id) && p.Recipe() != 0 {
			p.SetUnits(max(m.travel().Recipes()[p.Recipe()].Product.Count, 1))
		}
		p.SetStocked(m.stocked(p))
		out = append(out, p)
	}
	return out
}

// demandShots are the shot templates the bot asks the workshops for (#948), lowest first:
// per weapon it wields or wears next and per weapon of its gear goal, the shots it charges
// (ShotsFor) that a workshop crafts (no spawned merchant sells them) and a recipe makes. Each
// such customer adds one to the shot's demand weight, so the workshops value its recipe by
// the fighters that need it, not by one craft's 156 shots.
func (m *Market) demandShots(goal []int32) []int32 {
	st, t := m.d.Shots, m.travel()
	ws := st.Weapons()
	for _, id := range goal {
		if _, ok := t.Weapons()[id]; ok {
			ws = append(ws, st.WeaponOf(id))
		}
	}
	var out []int32
	for _, w := range ws {
		for _, id := range st.ShotsFor(w) {
			if !slices.Contains(out, id) && view.WorkshopShot(t, id) && m.recipeFor(id) != 0 {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return out
}

// recipeFor is the recipe making product: the lowest level one, then the lowest id; 0 for
// none.
func (m *Market) recipeFor(product int32) int32 {
	var best int32
	var level int32
	for _, r := range m.travel().Recipes() {
		if r.Product.ItemID != product {
			continue
		}
		if best == 0 || r.Level < level || r.Level == level && r.ID < best {
			best, level = r.ID, r.Level
		}
	}
	return best
}

// The crystals an exchange lacks, by Offer.Short's index (Crystal D, Crystal C).
var exchangeCrystals = [2]int32{botclient.CrystalD, botclient.CrystalC}

// sourcePieces are a customer's ledger source pieces (DH8), by item: the arrows the shop
// errand would buy (ArrowWants), at the supplies tier; the plain enchant scrolls its worn gear
// lacks to its safe level (enchantNeeds), and the crystals its planned exchange lacks (not a
// workshop's Crystal C batch), at the gear tier. Only the sourced ones (ledgerIndex.Sourced)
// are published, each at its reference price, bounded so its units take at most the adena past
// its tier's floor. The present ledger_sources.go's sourcePieces: the feature table puts it
// in gear, but gear has no ledger, so it is the market's, which publishes it (docs/new-brain/
// demand.md).
func (m *Market) sourcePieces() []botclient.WantPiece {
	r, t := m.registry(), m.travel()
	if r == nil || t == nil {
		return nil
	}
	units := make(map[int32]int64)
	price := make(map[int32]int64)
	put := func(id int32, n int64, tier needs.Tier) {
		if id == 0 || n <= 0 || !r.LedgerIndex().Sourced(id) {
			return
		}
		left := max(int64(m.carried(adenaID))-m.floor(tier), 0)
		units[id] += n
		price[id] = max(price[id], min(int64(t.Prices()[id]), left/n))
	}
	for _, w := range m.d.Shop.ArrowWants() {
		put(w.Item, int64(w.Count), needs.TierSupplies)
	}
	for id, n := range m.enchantNeeds() {
		put(id, n, needs.TierGear)
	}
	if o, ok := m.d.Multisell.Planned(); ok && !o.Batch {
		for i, n := range o.Short {
			put(exchangeCrystals[i], n, needs.TierGear)
		}
	}
	var out []botclient.WantPiece
	for _, id := range slices.Sorted(maps.Keys(units)) {
		out = append(out, wantPiece(id, int32(min(units[id], unitsMax)), price[id]))
	}
	return out
}

// enchantNeeds are the plain enchant scrolls the worn enchantable graded pieces take to their
// safe level, +3, +4 for full-body armor, whatever EnchantPolicy.Risk says (past it a scroll
// may break the piece), less the scrolls of each kind and grade carried (plain, blessed or
// crystal: the enchant plan uses any), by scroll template.
func (m *Market) enchantNeeds() map[int32]int64 {
	type kind struct {
		weapon bool
		grade  int32
	}
	need := make(map[kind]int64)
	gear := m.travel().Gear()
	for _, it := range m.d.World.Inventory.Items {
		if !it.Equipped || !botclient.Enchantable(it.TemplateID) {
			continue
		}
		g, ok := gear[it.TemplateID]
		if !ok || g.Grade() <= 0 {
			continue
		}
		safe := botclient.EnchantSafeMax
		if it.BodySlot == botclient.PartFullArmor {
			safe = botclient.EnchantSafeMaxFull
		}
		if n := safe - int(it.Enchant); n > 0 {
			need[kind{botclient.SlotOf(it.BodySlot) == botclient.SlotWeapon, g.Grade()}] += int64(n)
		}
	}
	for _, it := range m.d.World.Inventory.Items {
		if weapon, grade, ok := botclient.EnchantScroll(it.TemplateID); ok {
			need[kind{weapon, grade}] -= int64(it.Count)
		}
	}
	out := make(map[int32]int64)
	for k, n := range need {
		if id := botclient.NormalScroll(k.weapon, k.grade); id != 0 && n > 0 {
			out[id] = n
		}
	}
	return out
}
