package botclient

import (
	"cmp"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// armorSet is an armor set (datapack.ArmorSet) of pieces the bot may wear:
// the template of each slot it names, the body slot its chest and the
// shield slot its shield, 0 where it names none; and the skills it grants
// complete, and complete with its shield worn (0 for none).
type armorSet struct {
	pieces             [slotCount]int32
	skill, shieldSkill int32
}

// setSlots are the slots of a set's pieces but the shield, which the
// server checks to grant the set skill (model/armorset ContainsAll).
var setSlots = [...]gearSlot{slotBody, slotLegs, slotHead, slotGloves, slotFeet}

// indexSets indexes the armor sets whose every named piece is gear
// (indexGear) of the slot it names, by chest: a set with a piece the bot
// never wears never completes. A full armor chest with legs named would
// never complete either (the server takes the legs off). A shield that is
// not gear is dropped from its set, which still completes without it.
// pieces holds every template the indexed sets name.
func indexSets(sets map[int32]datapack.ArmorSet, gear map[int32]gearItem) (map[int32]armorSet, map[int32]bool) {
	out := make(map[int32]armorSet)
	pieces := make(map[int32]bool)
next:
	for chest, s := range sets {
		var a armorSet
		for i, id := range [...]int32{s.Chest, s.Legs, s.Head, s.Gloves, s.Feet} {
			if id == 0 {
				continue
			}
			if g, ok := gear[id]; !ok || slotOf(g.part) != setSlots[i] {
				continue next
			}
			a.pieces[setSlots[i]] = id
		}
		if a.pieces[slotBody] == 0 || a.pieces[slotLegs] != 0 && gear[s.Chest].part == partFullArmor {
			continue
		}
		if g, ok := gear[s.Shield]; ok && g.part == partLHand {
			a.pieces[slotShield], a.shieldSkill = s.Shield, s.ShieldSkillID
		}
		a.skill = s.SkillID
		out[chest] = a
		for _, id := range a.pieces {
			if id != 0 {
				pieces[id] = true
			}
		}
	}
	return out, pieces
}

// complete reports whether w wears every piece of s but the shield: a
// piece s does not name accepts anything (model/armorset ContainsAll).
func (s *armorSet) complete(w *worn) bool {
	for _, slot := range setSlots {
		if id := s.pieces[slot]; id != 0 && w[slot].TemplateID != id {
			return false
		}
	}
	return true
}

// setBonus is the bonus of the armor set w completes, the set shield's
// part counted when worn (the server grants the shield skill only with the
// set complete, skill/persistence.go armorSetGrants): with the model
// (valuer), the value its skills add (setFuncs) as a fraction of the value
// of what the bot wears now, plus its share of the StatWeights score
// (setStat) as a tie-break (statTieBreak); without, that share alone. 0
// without a complete set.
func (b *Brain) setBonus(w *worn) float64 {
	m := b.cfg.Travel
	if m == nil {
		return 0
	}
	if s, ok := m.sets[w[slotBody].TemplateID]; !ok || !s.complete(w) {
		return 0
	}
	bonus := b.setStat(w) * b.statFactor()
	if v := b.valuer(); v != nil {
		shot := b.shotIn(v, w, true)
		bonus += v.gain(m, v.dressed(w, true, shot), v.dressed(w, false, shot))
	}
	return bonus
}

// setStat is GearPolicy.SetBonus of the StatWeights score of the pieces
// of the armor set w completes, its enchant counted; 0 without one.
func (b *Brain) setStat(w *worn) float64 {
	m := b.cfg.Travel
	f := max(b.persona.Gear.SetBonus, 0)
	if m == nil || f == 0 {
		return 0
	}
	s, ok := m.sets[w[slotBody].TemplateID]
	if !ok || !s.complete(w) {
		return 0
	}
	class := b.gearClass()
	wt := class.EffectiveWeights()
	var sum float64
	for slot, id := range s.pieces {
		if id != 0 && w[slot].TemplateID == id {
			g := m.gear[id]
			sum += wt.Score(&g.tmpl, int(w[slot].Enchant))
		}
	}
	return f * sum
}

// armorGain is what the armor (shield to feet) of arrangement to scores
// over from's, both whole wardrobes the bot would end in (#944): with the
// model (valuer), the value to adds over from, a complete set's skills
// counted on both sides, as a fraction of the value of what the bot wears
// now, plus the StatWeights difference (armorStat) as a tie-break
// (statTieBreak); without, that difference alone. It is antisymmetric, the
// gain of from over to its negation, so a piece one arrangement wears over
// another is never taken off for it again: a set bonus gained and one
// lost weigh alike, and no piece weighs in an arrangement it does not end
// in.
// The model is the one the bot picks its armor with (setValuer): valued
// against the monsters of its spot once it has one (#1040).
func (b *Brain) armorGain(to, from *worn) float64 {
	return b.armorGainBy(b.setValuer(), to, from, true)
}

// armorGainBy is armorGain valued by model v (nil for none: the
// StatWeights difference alone), with the bonus of a set to completes
// counted only when sets is set: what piece by piece upgrades gain without
// a set (bestSet's mix).
func (b *Brain) armorGainBy(v *gearModel, to, from *worn, sets bool) float64 {
	stat := b.armorStat(to, sets) - b.armorStat(from, true)
	if v == nil {
		return stat
	}
	return v.gain(b.cfg.Travel, v.dressed(to, sets, b.shotIn(v, to, true)), v.dressed(from, true, b.shotIn(v, from, true))) + statTieBreak*stat
}

// armorStat is the StatWeights score of the armor w wears (shield to
// feet), enchant counted, and with sets its set's share (setStat).
func (b *Brain) armorStat(w *worn, sets bool) float64 {
	m := b.cfg.Travel
	if m == nil {
		return 0
	}
	class := b.gearClass()
	wt := class.EffectiveWeights()
	var sum float64
	for s := slotShield; s <= slotFeet; s++ {
		if it := w[s]; it.TemplateID != 0 {
			if g, ok := m.gear[it.TemplateID]; ok {
				sum += wt.Score(&g.tmpl, int(it.Enchant))
			}
		}
	}
	if sets {
		sum += b.setStat(w)
	}
	return sum
}

// wearing is w with gear template g worn as item it: full armor takes the
// legs off.
func wearing(w *worn, it Item, g *gearItem) worn {
	out := *w
	it.BodySlot = g.part
	out[slotOf(g.part)] = it
	if g.part == partFullArmor {
		out[slotLegs] = Item{}
	}
	return out
}

// setPlan is the armor set the bot wears next, or buys and wears
// (bestSet): the template it wears in each slot the set decides, the set's
// shield where it counts, and which of them the bot neither wears nor
// carries.
type setPlan struct {
	pieces [slotCount]int32
	// covers are the slots the set decides: its pieces', and the legs of a
	// full armor chest.
	covers [slotCount]bool
	// missing are the pieces to buy.
	missing [slotCount]bool
}

// decides reports whether p decides what the bot wears in slot s.
func (p *setPlan) decides(s gearSlot) bool { return s < slotCount && p.covers[s] }

// bestSet is the armor set, or armor pair, the bot wears over w from what
// it wears and pool, the eligible templates it could wear (wearPool,
// shopPool), each with the instance it would: the plan gaining the most
// by the arrangement it ends in (armorGain: its pieces worn together, its
// shield where that beats the best other shield, the set's bonus counted)
// over the more of what the bot wears, a worn set's bonus counted, and
// what it would wear piece by piece in the slots the plan decides, the
// pool's piece that beats the worn one most in each (beatsPiece). A set's chest fits the armor
// kind the bot wears, or its class's with none (GearClass.Armor), as in
// beatsPiece; a set that decides the legs too may also be of another kind
// the bot may wear (armorKinds), as may an armor pair (pairPlans): the bot
// changes armor kinds only by the pair. The shield counts only for a class
// wearing one and no two-handed weapon. A plan it wears whole is none:
// nothing is left to wear. Ties go to the lower chest id. The gains are
// model v's (armorGainBy), nil for none: the set the bot wears is picked
// by its spot (wearSet, setValuer), the one it buys by the reference
// monster (valuer). Over a complete set the bot wears, another set must
// gain more than setSwapBand (#1040).
func (b *Brain) bestSet(w *worn, pool map[int32]Item, v *gearModel) (setPlan, bool) {
	m := b.cfg.Travel
	if m == nil || b.persona.Gear.SetBonus <= 0 && v == nil {
		return setPlan{}, false
	}
	var chests []int32
	for id := range pool {
		if _, ok := m.sets[id]; ok {
			chests = append(chests, id)
		}
	}
	if id := w[slotBody].TemplateID; id != 0 && pool[id].TemplateID == 0 {
		if _, ok := m.sets[id]; ok {
			chests = append(chests, id)
		}
	}
	pairs := b.pairPlans(w, pool, v)
	if len(chests) == 0 && len(pairs) == 0 {
		return setPlan{}, false
	}
	class := b.gearClass()
	for s := slotShield; s <= slotFeet; s++ {
		if it := w[s]; it.ObjectID != 0 {
			if _, ok := m.gear[it.TemplateID]; !ok {
				return setPlan{}, false
			}
		}
	}
	// mix is what the bot wears over w piece by piece: in each slot the
	// pool's piece that beats the worn one by model v (beatsPieceBy) by the
	// most, ties to the lower template id, else the worn one.
	mix := *w
	var mixGain [slotCount]float64
	for id, it := range pool {
		g := m.gear[id]
		s := slotOf(g.part)
		if s < slotShield || s > slotFeet || !b.beatsPieceBy(v, it, w, true) {
			continue
		}
		next := wearing(w, it, &g)
		if x := b.armorGainBy(v, &next, w, true); mix[s].TemplateID == w[s].TemplateID || cmp.Or(cmp.Compare(mixGain[s], x), cmp.Compare(id, mix[s].TemplateID)) < 0 {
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
	// wornSet is set while w wears a complete set: another set takes its
	// place only past the band (setSwapBand).
	ws, wornSet := m.sets[w[slotBody].TemplateID]
	wornSet = wornSet && ws.complete(w)
	// consider weighs plan p, its shield left to decide when set is
	// non-nil: the arrangement it ends in (armorGain) against the more of
	// w and the one mix ends in over the slots p decides, a set mix
	// completes left out (armorGainSets): the plan is how the bot gains a
	// set.
	consider := func(p setPlan, set *armorSet) {
		next, alt := *w, *w
		for _, s := range setSlots {
			if p.covers[s] {
				it, _ := have(s, p.pieces[s])
				it.TemplateID, it.BodySlot = p.pieces[s], m.gear[p.pieces[s]].part
				if p.pieces[s] == 0 {
					it = Item{}
				}
				next[s], alt[s] = it, mix[s]
			}
		}
		if set != nil {
			if id := set.pieces[slotShield]; id != 0 && class.Shield && w[slotWeapon].BodySlot != partLRHand {
				if it, has := have(slotShield, id); has {
					it.TemplateID, it.BodySlot = id, m.gear[id].part
					withShield, other := next, next
					withShield[slotShield], other[slotShield] = it, mix[slotShield]
					if b.armorGainBy(v, &withShield, &other, true) > 0 {
						next, alt[slotShield] = withShield, mix[slotShield]
						p.pieces[slotShield], p.covers[slotShield], p.missing[slotShield] = id, true, it.ObjectID == 0
					}
				}
			}
		}
		if alt[slotBody].BodySlot == partFullArmor {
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
		gain := b.armorGainBy(v, &next, w, true) - max(b.armorGainBy(v, &alt, w, false), 0)
		if gain <= 0 || set != nil && v != nil && wornSet && p.pieces[slotBody] != w[slotBody].TemplateID && gain <= setSwapBand {
			return
		}
		chest := p.pieces[slotBody]
		if !found || cmp.Or(cmp.Compare(planGain, gain), cmp.Compare(chest, planChest)) < 0 {
			plan, planGain, planChest, found = p, gain, chest, true
		}
	}
	kinds := b.armorKinds()
	for _, chest := range chests {
		set := m.sets[chest]
		full := m.gear[chest].part == partFullArmor
		if !b.fitsArmor(m.gear[chest].kind, w, &class) && !((set.pieces[slotLegs] != 0 || full) && slices.Contains(kinds, m.gear[chest].kind)) {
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

// fitsArmor reports whether a body or legs piece of armor type kind fits
// w: of the type of the body piece the bot wears, else of its legs piece,
// else of the class's (GearClass.Armor), as beatsPiece matches them. An
// unknown worn piece fits nothing.
func (b *Brain) fitsArmor(kind string, w *worn, class *GearClass) bool {
	for _, s := range [...]gearSlot{slotBody, slotLegs} {
		if it := w[s]; it.ObjectID != 0 {
			g, ok := b.gearItem(it.TemplateID)
			return ok && g.kind == kind
		}
	}
	return kind == class.Armor
}

// wearPool are the armor pieces (shield to feet) the bot carries and would
// wear, by template, each the best scoring instance: Equip on, not worn,
// augmented, held back from wearing (Hold.NoWear) or refused, and of a
// grade it wears.
func (b *Brain) wearPool() map[int32]Item {
	if !b.persona.Gear.Equip || b.cfg.Travel == nil {
		return nil
	}
	w := b.worn()
	pool := make(map[int32]Item)
	for _, it := range b.world.Inventory.Items {
		g, ok := b.gearItem(it.TemplateID)
		if s := slotOf(g.part); !ok || s < slotShield || s > slotFeet || it.Equipped || it.Augmentation != 0 ||
			b.gear.refused[it.TemplateID] || g.grade > b.gearGrade() || b.hold(it).NoWear {
			continue
		}
		if p, ok := pool[it.TemplateID]; !ok || cmp.Or(cmp.Compare(b.pieceScore(&w, &g, p), b.pieceScore(&w, &g, it)), cmp.Compare(it.ObjectID, p.ObjectID)) < 0 {
			pool[it.TemplateID] = it
		}
	}
	return pool
}

// shopPool is wearPool with every armor piece merchants sell, or a store
// lists (planPieces, piecePrice), that the bot does not carry, a zero
// object id marking it to buy (GearPolicy.Buy). A set piece the bot's own
// warehouse holds (storedPieces) and it does not carry is in with the
// warehouse's object id: owned, not bought again (#1040).
func (b *Brain) shopPool() map[int32]Item {
	pool := b.wearPool()
	if pool == nil || !b.persona.Gear.Buy {
		return pool
	}
	for id, it := range b.storedPieces() {
		if _, ok := pool[id]; !ok {
			pool[id] = it
		}
	}
	m := b.cfg.Travel
	for _, id := range b.planPieces() {
		g := m.gear[id]
		if s := slotOf(g.part); s < slotShield || s > slotFeet || b.piecePrice(id) <= 0 || b.gear.refused[id] || g.grade > b.gearGrade() {
			continue
		}
		if _, ok := pool[id]; !ok {
			pool[id] = Item{TemplateID: id}
		}
	}
	return pool
}

// wearSet is the set the gear errand wears over w from what the bot
// carries (bestSet on wearPool), valued against the monsters of its spot
// (setValuer, #1040).
func (b *Brain) wearSet(w *worn) (setPlan, bool) {
	return b.bestSet(w, b.wearPool(), b.setValuer())
}

// buysPiece reports whether the gear plan buys template id, a piece alone,
// over w (#1040): the bot would wear it at its spot (beats, setValuer's
// model) and against the reference monster (beatsPieceBy, valuer's), the
// model the set it buys is picked by. A piece is bought only where it is
// worn at once, so it is never junk where it was bought, and never bought
// back at one spot over a piece bought at another: the reference gain is
// antisymmetric (armorGain).
func (b *Brain) buysPiece(id int32, w *worn) bool {
	return b.beats(id, w) && b.beatsPieceBy(b.valuer(), Item{TemplateID: id}, w, true)
}

// keepsForSet reports whether carried item it is a piece of the set the
// bot buys towards (bestSet on shopPool, valued against the reference
// monster as freshPlan buys), whatever adena it has now
// (gearPlan saves for the set only within reach): it is not junk while the
// rest is bought, though it beats nothing alone. A piece of either of the
// bot's two sets (rowSets) is kept too, worn or not, at any spot (#1040).
func (b *Brain) keepsForSet(it Item, w *worn) bool {
	if b.cfg.Travel == nil || it.Equipped || !b.persona.Gear.Buy || !b.cfg.Travel.setPieces[it.TemplateID] && len(b.armorKinds()) == 1 {
		return false
	}
	g, _ := b.gearItem(it.TemplateID)
	s := slotOf(g.part)
	if p, ok := b.bestSet(w, b.shopPool(), b.valuer()); ok && p.decides(s) && p.pieces[s] == it.TemplateID {
		return true
	}
	sets, n := b.rowSets(w)
	for i := range n {
		if sets[i].decides(s) && sets[i].pieces[s] == it.TemplateID {
			return true
		}
	}
	return false
}
