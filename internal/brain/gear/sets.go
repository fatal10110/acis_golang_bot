package gear

import (
	"cmp"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// armorSet is an armor set (datapack.ArmorSet) of pieces the bot may wear: the
// template of each slot it names, the body slot its chest and the shield slot its
// shield, 0 where it names none; and the skills it grants complete, and complete
// with its shield worn (0 for none). It is the travel map's set read through its
// accessors (setOf).
type armorSet struct {
	pieces             [slotCount]int32
	skill, shieldSkill int32
}

// setSlots are the slots of a set's pieces but the shield, which the server checks
// to grant the set skill (model/armorset ContainsAll).
var setSlots = botclient.SetSlots()

// setOf is the armor set whose chest is template id, if the travel map indexed one.
func (g *Gear) setOf(chest int32) (armorSet, bool) {
	m := g.travel()
	if m == nil {
		return armorSet{}, false
	}
	s, ok := m.Sets()[chest]
	if !ok {
		return armorSet{}, false
	}
	return armorSet{pieces: s.Pieces(), skill: s.Skill(), shieldSkill: s.ShieldSkill()}, true
}

// complete reports whether w wears every piece of s but the shield: a piece s does
// not name accepts anything (model/armorset ContainsAll).
func (s *armorSet) complete(w *Worn) bool {
	for _, slot := range setSlots {
		if id := s.pieces[slot]; id != 0 && w[slot].TemplateID != id {
			return false
		}
	}
	return true
}

// setBonus is the bonus of the armor set w completes, the set shield's part counted
// when worn (the server grants the shield skill only with the set complete,
// skill/persistence.go armorSetGrants): with the model (valuer), the value its skills
// add (SetFuncs) as a fraction of the value of what the bot wears now, plus its share
// of the StatWeights score (setStat) as a tie-break (statTieBreak); without, that
// share alone. 0 without a complete set.
func (g *Gear) setBonus(w *Worn) float64 {
	m := g.travel()
	if m == nil {
		return 0
	}
	if s, ok := g.setOf(w[slotBody].TemplateID); !ok || !s.complete(w) {
		return 0
	}
	bonus := g.setStat(w) * g.statFactor()
	if v := g.valuer(); v != nil {
		shot := g.shotIn(v, w, true)
		bonus += v.gain(m, v.dressed(w, true, shot), v.dressed(w, false, shot))
	}
	return bonus
}

// SetBonus is setBonus of the arrangement w. Off: 0.
func (g *Gear) SetBonus(w *Worn) float64 {
	if !g.on() || w == nil {
		return 0
	}
	return g.setBonus(w)
}

// setStat is GearPolicy.SetBonus of the StatWeights score of the pieces of the armor
// set w completes, its enchant counted; 0 without one.
func (g *Gear) setStat(w *Worn) float64 {
	m := g.travel()
	f := max(g.d.Persona.Gear.SetBonus, 0)
	if m == nil || f == 0 {
		return 0
	}
	s, ok := g.setOf(w[slotBody].TemplateID)
	if !ok || !s.complete(w) {
		return 0
	}
	class := g.class()
	wt := class.EffectiveWeights()
	var sum float64
	for slot, id := range s.pieces {
		if id != 0 && w[slot].TemplateID == id {
			tmpl := m.Gear()[id].Tmpl()
			sum += wt.Score(&tmpl, int(w[slot].Enchant))
		}
	}
	return f * sum
}

// armorGainBy is what the armor (shield to feet) of arrangement to scores over from's,
// both whole wardrobes the bot would end in (#944), valued by model v (nil for none: the
// StatWeights difference alone): with the model, the value to adds over from, a complete
// set's skills counted on both sides, as a fraction of the value of what the bot wears
// now, plus the StatWeights difference (armorStat) as a tie-break (statTieBreak). The
// bonus of a set to completes counts only when sets is set: what piece by piece upgrades
// gain without a set (bestSet's mix). It is antisymmetric, the gain of from over to its
// negation, so a piece one arrangement wears over another is never taken off for it
// again: a set bonus gained and one lost weigh alike, and no piece weighs in an
// arrangement it does not end in. The model the bot picks its armor with is setValuer's:
// valued against the monsters of its spot once it has one (#1040).
func (g *Gear) armorGainBy(v *gearModel, to, from *Worn, sets bool) float64 {
	stat := g.armorStat(to, sets) - g.armorStat(from, true)
	if v == nil {
		return stat
	}
	return v.gain(g.travel(), v.dressed(to, sets, g.shotIn(v, to, true)), v.dressed(from, true, g.shotIn(v, from, true))) + statTieBreak*stat
}

// armorStat is the StatWeights score of the armor w wears (shield to feet), enchant
// counted, and with sets its set's share (setStat).
func (g *Gear) armorStat(w *Worn, sets bool) float64 {
	m := g.travel()
	if m == nil {
		return 0
	}
	class := g.class()
	wt := class.EffectiveWeights()
	var sum float64
	for s := slotShield; s <= slotFeet; s++ {
		if it := w[s]; it.TemplateID != 0 {
			if gi, ok := m.Gear()[it.TemplateID]; ok {
				tmpl := gi.Tmpl()
				sum += wt.Score(&tmpl, int(it.Enchant))
			}
		}
	}
	if sets {
		sum += g.setStat(w)
	}
	return sum
}

// wearing is w with gear template gi worn as item it: full armor takes the legs off.
func wearing(w *Worn, it Item, gi *botclient.GearItem) Worn {
	out := *w
	it.BodySlot = gi.Part()
	out[slotOf(gi.Part())] = it
	if gi.Part() == botclient.PartFullArmor {
		out[slotLegs] = Item{}
	}
	return out
}

// setPlan is the armor set the bot wears next, or buys and wears (bestSet): the
// template it wears in each slot the set decides, the set's shield where it counts,
// and which of them the bot neither wears nor carries.
type setPlan struct {
	pieces [slotCount]int32
	// covers are the slots the set decides: its pieces', and the legs of a full armor
	// chest.
	covers [slotCount]bool
	// missing are the pieces to buy.
	missing [slotCount]bool
}

// decides reports whether p decides what the bot wears in slot s.
func (p *setPlan) decides(s gearSlot) bool { return s < slotCount && p.covers[s] }

// otherArmor is the other non-robe armor kind of each (GearPolicy.OtherArmor).
var otherArmor = map[string]string{"HEAVY": "LIGHT", "LIGHT": "HEAVY"}

// armorKinds are the body and legs armor kinds the bot may wear: its class's
// (GearClass.Armor) first; with GearPolicy.OtherArmor and the model to value it
// (valuer), the other non-robe kind of a class that wears no shield; then each of its
// race's mystic grants (RaceProfile.MysticArmor) whose mastery it knows.
func (g *Gear) armorKinds() []string {
	bd := g.build()
	gc := &bd.Kit.Gear
	kinds := []string{gc.Armor}
	if other, ok := otherArmor[gc.Armor]; ok && g.d.Persona.Gear.OtherArmor && !gc.Shield && g.valuer() != nil {
		kinds = append(kinds, other)
	}
	for _, m := range bd.Race.MysticArmor {
		if _, ok := g.d.World.Skills[m.Mastery]; ok && !slices.Contains(kinds, m.Kind) {
			kinds = append(kinds, m.Kind)
		}
	}
	return kinds
}

// pairKind is the armor kind of what w wears in the body and legs slots: a full
// armor's, or the chest's and legs' when they match; "" for a mix, a single piece or
// none.
func (g *Gear) pairKind(w *Worn) string {
	body, ok := g.gearItem(w[slotBody].TemplateID)
	if !ok {
		return ""
	}
	if body.Part() == botclient.PartFullArmor {
		return body.Kind()
	}
	if legs, ok := g.gearItem(w[slotLegs].TemplateID); ok && legs.Kind() == body.Kind() {
		return body.Kind()
	}
	return ""
}

// pairPlans are the plans that put on a chest and legs of an armor kind the bot may
// wear (armorKinds) other than the pair it wears (pairKind): for each such kind, the
// best scoring full armor, or chest and legs together, of what it wears and pool, each
// scored by the arrangement it ends in (armorGainBy model v, bestSet's). The server
// counts a chest's or legs' kind only with the other of the same kind
// (itemcontainer/inventory.go setPaperdollItemLocked), so the bot changes kinds only
// by the pair.
func (g *Gear) pairPlans(w *Worn, pool map[int32]Item, v *gearModel) []setPlan {
	kinds := g.armorKinds()
	cur := g.pairKind(w)
	if len(kinds) == 1 && kinds[0] == cur {
		return nil
	}
	gear := g.travel().Gear()
	have := func(s gearSlot, kind string) []Item {
		var out []Item
		if it := w[s]; it.ObjectID != 0 && gear[it.TemplateID].Kind() == kind {
			out = append(out, it)
		}
		for id, it := range pool {
			if gi := gear[id]; slotOf(gi.Part()) == s && gi.Kind() == kind && id != w[s].TemplateID {
				out = append(out, it)
			}
		}
		slices.SortFunc(out, func(x, y Item) int { return cmp.Compare(x.TemplateID, y.TemplateID) })
		return out
	}
	var plans []setPlan
	for _, kind := range kinds {
		if kind == cur {
			continue
		}
		var best setPlan
		var bestScore float64
		found := false
		try := func(body, legs Item) {
			next := *w
			gb := gear[body.TemplateID]
			next[slotBody] = body
			next[slotBody].BodySlot = gb.Part()
			next[slotLegs] = legs
			if legs.TemplateID != 0 {
				next[slotLegs].BodySlot = gear[legs.TemplateID].Part()
			}
			score := g.armorGainBy(v, &next, w, true)
			if found && score <= bestScore {
				return
			}
			var p setPlan
			p.covers[slotBody], p.covers[slotLegs] = true, true
			p.pieces[slotBody], p.missing[slotBody] = body.TemplateID, body.ObjectID == 0
			if legs.TemplateID != 0 {
				p.pieces[slotLegs], p.missing[slotLegs] = legs.TemplateID, legs.ObjectID == 0
			}
			best, bestScore, found = p, score, true
		}
		legs := have(slotLegs, kind)
		for _, body := range have(slotBody, kind) {
			if gear[body.TemplateID].Part() == botclient.PartFullArmor {
				try(body, Item{})
				continue
			}
			for _, l := range legs {
				try(body, l)
			}
		}
		if found {
			plans = append(plans, best)
		}
	}
	return plans
}

// bestSet is the armor set, or armor pair, the bot wears over w from what it wears and
// pool, the eligible templates it could wear (wearPool, shopPool), each with the
// instance it would: the plan gaining the most by the arrangement it ends in (armorGain:
// its pieces worn together, its shield where that beats the best other shield, the
// set's bonus counted) over the more of what the bot wears, a worn set's bonus counted,
// and what it would wear piece by piece in the slots the plan decides, the pool's piece
// that beats the worn one most in each (beatsPiece). A set's chest fits the armor kind
// the bot wears, or its class's with none (GearClass.Armor), as in beatsPiece; a set
// that decides the legs too may also be of another kind the bot may wear (armorKinds),
// as may an armor pair (pairPlans): the bot changes armor kinds only by the pair. The
// shield counts only for a class wearing one and no two-handed weapon. A plan it wears
// whole is none: nothing is left to wear. Ties go to the lower chest id. The gains are
// model v's (armorGainBy), nil for none: the set the bot wears is picked by its spot
// (wearSet, setValuer), the one it buys by the reference monster (valuer). Over a
// complete set the bot wears, another set must gain more than setSwapBand (#1040).
func (g *Gear) bestSet(w *Worn, pool map[int32]Item, v *gearModel) (setPlan, bool) {
	m := g.travel()
	if m == nil || g.d.Persona.Gear.SetBonus <= 0 && v == nil {
		return setPlan{}, false
	}
	gear := m.Gear()
	var chests []int32
	for id := range pool {
		if _, ok := m.Sets()[id]; ok {
			chests = append(chests, id)
		}
	}
	if id := w[slotBody].TemplateID; id != 0 && pool[id].TemplateID == 0 {
		if _, ok := m.Sets()[id]; ok {
			chests = append(chests, id)
		}
	}
	pairs := g.pairPlans(w, pool, v)
	if len(chests) == 0 && len(pairs) == 0 {
		return setPlan{}, false
	}
	class := g.class()
	for s := slotShield; s <= slotFeet; s++ {
		if it := w[s]; it.ObjectID != 0 {
			if _, ok := gear[it.TemplateID]; !ok {
				return setPlan{}, false
			}
		}
	}
	// mix is what the bot wears over w piece by piece: in each slot the pool's piece
	// that beats the worn one by model v (beatsPieceBy) by the most, ties to the lower
	// template id, else the worn one.
	mix := *w
	var mixGain [slotCount]float64
	for id, it := range pool {
		gi := gear[id]
		s := slotOf(gi.Part())
		if s < slotShield || s > slotFeet || !g.beatsPieceBy(v, it, w, true) {
			continue
		}
		next := wearing(w, it, &gi)
		if x := g.armorGainBy(v, &next, w, true); mix[s].TemplateID == w[s].TemplateID || cmp.Or(cmp.Compare(mixGain[s], x), cmp.Compare(id, mix[s].TemplateID)) < 0 {
			mix[s], mixGain[s] = next[s], x
		}
	}
	have := func(s gearSlot, id int32) (Item, bool) {
		if w[s].TemplateID == id {
			return w[s], true
		}
		it, ok := pool[id]
		return it, ok
	}
	var plan setPlan
	var planGain float64
	var planChest int32
	found := false
	// wornSet is set while w wears a complete set: another set takes its place only past
	// the band (setSwapBand).
	ws, wornSet := g.setOf(w[slotBody].TemplateID)
	wornSet = wornSet && ws.complete(w)
	// consider weighs plan p, its shield left to decide when set is non-nil: the
	// arrangement it ends in (armorGain) against the more of w and the one mix ends in
	// over the slots p decides, a set mix completes left out (armorGainSets): the plan is
	// how the bot gains a set.
	consider := func(p setPlan, set *armorSet) {
		next, alt := *w, *w
		for _, s := range setSlots {
			if p.covers[s] {
				it, _ := have(s, p.pieces[s])
				it.TemplateID, it.BodySlot = p.pieces[s], gear[p.pieces[s]].Part()
				if p.pieces[s] == 0 {
					it = Item{}
				}
				next[s], alt[s] = it, mix[s]
			}
		}
		if set != nil {
			if id := set.pieces[slotShield]; id != 0 && class.Shield && w[slotWeapon].BodySlot != botclient.PartLRHand {
				if it, has := have(slotShield, id); has {
					it.TemplateID, it.BodySlot = id, gear[id].Part()
					withShield, other := next, next
					withShield[slotShield], other[slotShield] = it, mix[slotShield]
					if g.armorGainBy(v, &withShield, &other, true) > 0 {
						next, alt[slotShield] = withShield, mix[slotShield]
						p.pieces[slotShield], p.covers[slotShield], p.missing[slotShield] = id, true, it.ObjectID == 0
					}
				}
			}
		}
		if alt[slotBody].BodySlot == botclient.PartFullArmor {
			alt[slotLegs] = Item{}
		}
		worn := true
		for s, id := range p.pieces {
			if id != 0 && w[s].TemplateID != id {
				worn = false
			}
		}
		if worn {
			return
		}
		gain := g.armorGainBy(v, &next, w, true) - max(g.armorGainBy(v, &alt, w, false), 0)
		if gain <= 0 || set != nil && v != nil && wornSet && p.pieces[slotBody] != w[slotBody].TemplateID && gain <= setSwapBand {
			return
		}
		chest := p.pieces[slotBody]
		if !found || cmp.Or(cmp.Compare(planGain, gain), cmp.Compare(chest, planChest)) < 0 {
			plan, planGain, planChest, found = p, gain, chest, true
		}
	}
	kinds := g.armorKinds()
	for _, chest := range chests {
		set, _ := g.setOf(chest)
		full := gear[chest].Part() == botclient.PartFullArmor
		if !g.fitsArmor(gear[chest].Kind(), w, &class) && !((set.pieces[slotLegs] != 0 || full) && slices.Contains(kinds, gear[chest].Kind())) {
			continue
		}
		var p setPlan
		ok := true
		for _, s := range setSlots {
			id := set.pieces[s]
			if id == 0 {
				if s == slotLegs && full {
					p.covers[s] = true
				}
				continue
			}
			it, has := have(s, id)
			if !has {
				ok = false
				break
			}
			p.pieces[s], p.covers[s], p.missing[s] = id, true, it.ObjectID == 0
		}
		if ok {
			consider(p, &set)
		}
	}
	for _, p := range pairs {
		consider(p, nil)
	}
	return plan, found
}

// fitsArmor reports whether a body or legs piece of armor type kind fits w: of the type
// of the body piece the bot wears, else of its legs piece, else of the class's
// (GearClass.Armor), as beatsPiece matches them. An unknown worn piece fits nothing.
func (g *Gear) fitsArmor(kind string, w *Worn, class *botclient.GearClass) bool {
	for _, s := range [...]gearSlot{slotBody, slotLegs} {
		if it := w[s]; it.ObjectID != 0 {
			gi, ok := g.gearItem(it.TemplateID)
			return ok && gi.Kind() == kind
		}
	}
	return kind == class.Armor
}

// wearPool are the armor pieces (shield to feet) the bot carries and would wear, by
// template, each the best scoring instance: Equip on, not worn, augmented, held back
// from wearing (Hold.NoWear) or refused, and of a grade it wears.
func (g *Gear) wearPool() map[int32]Item {
	if !g.d.Persona.Gear.Equip || g.travel() == nil {
		return nil
	}
	w := g.worn()
	pool := make(map[int32]Item)
	for _, it := range g.d.World.Inventory.Items {
		gi, ok := g.gearItem(it.TemplateID)
		if s := slotOf(gi.Part()); !ok || s < slotShield || s > slotFeet || it.Equipped || it.Augmentation != 0 ||
			g.refused[it.TemplateID] || gi.Grade() > g.grade() || g.hold(it).NoWear {
			continue
		}
		if p, ok := pool[it.TemplateID]; !ok || cmp.Or(cmp.Compare(g.pieceScore(&w, &gi, p), g.pieceScore(&w, &gi, it)), cmp.Compare(it.ObjectID, p.ObjectID)) < 0 {
			pool[it.TemplateID] = it
		}
	}
	return pool
}

// shopPool is wearPool with every armor piece merchants sell, or a store lists
// (planPieces, piecePrice), that the bot does not carry, a zero object id marking it
// to buy (GearPolicy.Buy). A set piece the bot's own warehouse holds (storedPieces)
// and it does not carry is in with the warehouse's object id: owned, not bought again
// (#1040).
func (g *Gear) shopPool() map[int32]Item {
	pool := g.wearPool()
	if pool == nil || !g.d.Persona.Gear.Buy {
		return pool
	}
	for id, it := range g.storedPieces() {
		if _, ok := pool[id]; !ok {
			pool[id] = it
		}
	}
	gear := g.travel().Gear()
	for _, id := range g.planPieces() {
		gi := gear[id]
		if s := slotOf(gi.Part()); s < slotShield || s > slotFeet || g.piecePrice(id) <= 0 || g.refused[id] || gi.Grade() > g.grade() {
			continue
		}
		if _, ok := pool[id]; !ok {
			pool[id] = Item{TemplateID: id}
		}
	}
	return pool
}

// wearSet is the set the gear errand wears over w from what the bot carries (bestSet on
// wearPool), valued against the monsters of its spot (setValuer, #1040).
func (g *Gear) wearSet(w *Worn) (setPlan, bool) {
	m := g.memo
	if m == nil {
		return g.bestSet(w, g.wearPool(), g.setValuer())
	}
	if m.wornOver == nil || *m.wornOver != *w {
		over := *w
		m.worn, m.wornOK = g.bestSet(w, g.wearPool(), g.setValuer())
		m.wornOver = &over
	}
	return m.worn, m.wornOK
}

// buysPiece reports whether the gear plan buys template id, a piece alone, over w
// (#1040): the bot would wear it at its spot (beats, setValuer's model) and against
// the reference monster (beatsPieceBy, valuer's), the model the set it buys is picked
// by. A piece is bought only where it is worn at once, so it is never junk where it
// was bought, and never bought back at one spot over a piece bought at another: the
// reference gain is antisymmetric (armorGain).
func (g *Gear) buysPiece(id int32, w *Worn) bool {
	return g.beats(id, w) && g.beatsPieceBy(g.valuer(), Item{TemplateID: id}, w, true)
}

// KeepsForSet reports whether carried item it is a piece of the set the bot buys
// towards (bestSet on shopPool, valued against the reference monster as the plan
// buys), whatever adena it has now (the plan saves for the set only within reach): it
// is not junk while the rest is bought, though it beats nothing alone. A piece of
// either of the bot's two sets (rowSets) is kept too, worn or not, at any spot
// (#1040). Off: false.
func (g *Gear) KeepsForSet(it Item) bool {
	if !g.on() {
		return false
	}
	w := g.worn()
	return g.keepsForSet(it, &w)
}

func (g *Gear) keepsForSet(it Item, w *Worn) bool {
	m := g.travel()
	if m == nil || it.Equipped || !g.d.Persona.Gear.Buy || !m.ArmorSetPieces()[it.TemplateID] && len(g.armorKinds()) == 1 {
		return false
	}
	gi, _ := g.gearItem(it.TemplateID)
	s := slotOf(gi.Part())
	if p, ok := g.bestSet(w, g.shopPool(), g.valuer()); ok && p.decides(s) && p.pieces[s] == it.TemplateID {
		return true
	}
	sets, n := g.rowSets(w)
	for i := range n {
		if sets[i].decides(s) && sets[i].pieces[s] == it.TemplateID {
			return true
		}
	}
	return false
}
