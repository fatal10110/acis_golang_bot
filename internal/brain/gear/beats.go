package gear

import (
	"cmp"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Slots the beats and the plan compare by name.
const (
	slotWeapon = botclient.SlotWeapon
	slotShield = botclient.SlotShield
	slotBody   = botclient.SlotBody
	slotLegs   = botclient.SlotLegs
	slotHead   = botclient.SlotHead
	slotGloves = botclient.SlotGloves
	slotFeet   = botclient.SlotFeet
	slotNeck   = botclient.SlotNeck
	slotEar    = botclient.SlotEar
	slotFinger = botclient.SlotFinger
	slotCount  = botclient.SlotCount
)

type gearSlot = botclient.GearSlot

// slotOf is the gear slot of body part mask part.
func slotOf(part int32) gearSlot { return botclient.SlotOf(part) }

// Worn is what the bot wears now: the equipped piece of each slot, and of the
// earrings and rings, with both sides worn, the piece of the pair a new one replaces
// (paired); zero while a side is free. Off: nothing worn.
func (g *Gear) Worn() Worn {
	if !g.on() {
		return Worn{}
	}
	return g.worn()
}

func (g *Gear) worn() Worn {
	var w, first Worn
	var raw Worn
	rawOK := false
	for _, it := range g.d.World.Inventory.Items {
		if !it.Equipped {
			continue
		}
		switch s := slotOf(it.BodySlot); s {
		case botclient.SlotNone:
		case slotEar, slotFinger:
			if first[s].ObjectID == 0 {
				first[s] = it
			} else {
				if !rawOK {
					raw, rawOK = g.rawWorn(), true
				}
				w[s] = g.paired(first[s], it, &raw)
			}
		default:
			w[s] = it
		}
	}
	return w
}

// paired is the piece of the worn pair x, y a new one replaces: the lower scoring of
// the ones the gear errand may replace (known), enchant counted, each scored worn in
// ctx.
func (g *Gear) paired(x, y Item, ctx *Worn) Item {
	gx, okx := g.gearItem(x.TemplateID)
	gy, oky := g.gearItem(y.TemplateID)
	var sx, sy float64
	if okx && oky {
		sx, sy = g.pieceScore(ctx, &gx, x), g.pieceScore(ctx, &gy, y)
	}
	if c := cmp.Or(-cmpBool(okx, oky), cmp.Compare(sx, sy), cmp.Compare(x.ObjectID, y.ObjectID)); c > 0 {
		return y
	}
	return x
}

// cmpBool orders false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// Grade is the highest grade the bot wears: its Expertise level, capped by
// GearPolicy.MaxGrade; one more while the grade jump plans ahead. Off: 0.
func (g *Gear) Grade() int32 {
	if !g.on() {
		return 0
	}
	return g.grade()
}

func (g *Gear) grade() int32 {
	lvl := g.d.World.Skills[botclient.ExpertiseSkill].Level
	if g.ahead {
		lvl++
	}
	return min(lvl, g.d.Persona.Gear.MaxGrade)
}

// Beats reports whether wearing template id beats what the bot wears
// (GearPolicy.Equip): an empty weapon slot, or empty body and legs slots, give no type
// to match and take what the bot's class wears (GearPolicy.Classes). Pieces compare
// by score (PieceScore: the model's value gain, a weapon charged with the shot the
// bot can keep it charged with, else StatWeights and the shot factor, shotValues),
// the worn ones' enchant counted. Off: false.
func (g *Gear) Beats(id int32) bool {
	if !g.on() {
		return false
	}
	w := g.worn()
	return g.beats(id, &w)
}

func (g *Gear) beats(id int32, w *Worn) bool {
	return g.beatsBy(Item{TemplateID: id}, w, true)
}

// beatsBy is beats for carried item it, its enchant counted, counting the shots the
// bot carries towards keeping a weapon charged only when carried is set. In a slot the
// armor set the bot wears next decides (wearSet), only that set's piece beats what the
// bot wears; elsewhere pieces compare one by one (beatsPiece).
func (g *Gear) beatsBy(it Item, w *Worn, carried bool) bool {
	if gi, ok := g.gearItem(it.TemplateID); ok && g.travel().ArmorSetPieces() != nil {
		if s := slotOf(gi.Part()); s >= slotShield && s <= slotFeet {
			if p, ok := g.wearSet(w); ok && p.decides(s) {
				return p.pieces[s] == it.TemplateID && w[s].TemplateID != it.TemplateID
			}
		}
	}
	return g.beatsPiece(it, w, carried)
}

// beatsPiece is beatsBy for it alone: the scores of it and the worn piece, and for
// armor the arrangement the bot wears with it against w (armorGain), a set's bonus
// gained and one lost counted, so a piece that breaks a set must beat its bonus too.
func (g *Gear) beatsPiece(it Item, w *Worn, carried bool) bool {
	return g.beatsPieceBy(g.setValuer(), it, w, carried)
}

// beatsPieceBy is beatsPiece with armor valued by model v (armorGainBy): bestSet
// filters its mix by the model it ranks with (#1040).
func (g *Gear) beatsPieceBy(v *gearModel, it Item, w *Worn, carried bool) bool {
	gi, ok := g.gearItem(it.TemplateID)
	return ok && g.beatsAsBy(v, it, gi, w, carried)
}

// beatsAsBy is beatsPiece for it weighed as gear gi, with armor valued by model v
// (armorGainBy, nil for none): the model the bot wears its armor with is
// setValuer's. A worn shadow weapon is a rental: in the weapon slot it weighs as the
// permanent weapon it replaced (keptWeapon), so the gear plan ranks and keeps
// permanent weapons against that one, without the shots the bot carries: a permanent
// weapon is wielded by no one then, and a stock between two weapons' targets
// (Shots.Target, more shots for more a swing or a faster one) would charge the weaker
// of them and not the stronger, so the plan would want a weapon worse than the one it
// keeps, and the better one again as the stock moves (#1677).
func (g *Gear) beatsAsBy(v *gearModel, it Item, gi botclient.GearItem, w *Worn, carried bool) bool {
	id := it.TemplateID
	if g.refused[id] || gi.Grade() > g.grade() {
		return false
	}
	class := g.class()
	s := slotOf(gi.Part())
	switch s {
	case slotLegs:
		if w[slotBody].BodySlot == botclient.PartFullArmor {
			return false
		}
	case slotShield:
		// A shield takes a two-handed weapon off (itemcontainer/inventory.go
		// equipItemLocked).
		if !class.Shield || w[slotWeapon].BodySlot == botclient.PartLRHand {
			return false
		}
	case slotNeck, slotEar, slotFinger:
		if !g.d.Persona.Gear.Jewelry {
			return false
		}
	}
	cur := w[s]
	if s == slotWeapon && view.IsShadow(g.travel(), cur.TemplateID) {
		cur = g.keptWeapon(w)
		carried = carried && view.IsShadow(g.travel(), id)
	}
	if cur.ObjectID == 0 {
		switch s {
		case slotWeapon:
			return slices.Contains(class.Weapons, gi.Kind())
		case slotBody, slotLegs:
			other := w[slotLegs]
			if s == slotLegs {
				other = w[slotBody]
			}
			if other.ObjectID == 0 {
				return gi.Kind() == class.Armor
			}
			o, ok := g.gearItem(other.TemplateID)
			return ok && o.Kind() == gi.Kind()
		}
		return true
	}
	c, ok := g.gearItem(cur.TemplateID)
	if !ok {
		return false
	}
	if s == slotWeapon && len(class.Weapons) > 0 && !slices.Contains(class.Weapons, c.Kind()) {
		return g.leavesUnlisted(gi, w, &class)
	}
	if s >= slotShield && s <= slotFeet {
		// Armor: the arrangement it ends in against w (armorGain), full armor taking
		// the legs off (wearing).
		if c.Kind() != gi.Kind() {
			return false
		}
		if l := w[slotLegs]; gi.Part() == botclient.PartFullArmor && l.ObjectID != 0 {
			if _, ok := g.gearItem(l.TemplateID); !ok {
				return false
			}
		}
		next := wearing(w, it, &gi)
		return g.armorGainBy(v, &next, w, true) > 0
	}
	gs, cs := g.pieceScoreBy(w, &gi, it, carried), g.pieceScoreBy(w, &c, cur, carried)
	gain, value := gs, cs
	switch {
	case s == slotWeapon && c.Part() != gi.Part():
		// A two-handed weapon for a one-handed one and its shield, or the other way
		// round.
		if !class.Swaps(c.Kind(), gi.Kind()) {
			return false
		}
		// Both directions value the one-handed side with the best shield it would
		// hold, worn or carried, so the trade-off never flips.
		if gi.Part() == botclient.PartLRHand {
			var shield float64
			if sh := w[slotShield]; sh.ObjectID != 0 {
				worn, ok := g.gearItem(sh.TemplateID)
				if !ok {
					return false
				}
				shield = g.pieceScore(w, &worn, sh)
			}
			if class.Shield {
				shield = max(shield, g.carriedShield(w))
			}
			value += shield
		} else if class.Shield {
			gain += g.carriedShield(w)
		}
	case c.Kind() != gi.Kind():
		return false
	}
	if s == slotWeapon {
		gain, value = g.shotValues(id, cur.TemplateID, gs, cs, gain, value, g.ownShots(id, it, carried), carried)
	}
	return gain > value
}

// ownShots reports whether the shots the bot carries count towards keeping weapon
// id, weighed as carried item it, charged; carried as beatsAsBy has it. A weapon
// the bot does not have, to buy or fetch, counts them only when it fires the
// wielded weapon's shots, which any stock backs alike: each weapon of other shots
// has its own trip target (Shots.Target, more shots for more a swing or a faster
// one), so a stock between two would charge the weaker alone and have it bought
// before the stronger one (#1682). A shadow weapon is wielded once rented.
func (g *Gear) ownShots(id int32, it Item, carried bool) bool {
	return carried && (it.ObjectID != 0 || view.IsShadow(g.travel(), id) || g.shotFires(id))
}

// leavesUnlisted reports whether weapon gi replaces a worn weapon of a type class does
// not wield (GearClass.Weapons): gi is of a type it does, and takes no unknown shield
// off.
func (g *Gear) leavesUnlisted(gi botclient.GearItem, w *Worn, class *botclient.GearClass) bool {
	if !slices.Contains(class.Weapons, gi.Kind()) {
		return false
	}
	if sh := w[slotShield]; gi.Part() == botclient.PartLRHand && sh.ObjectID != 0 {
		_, ok := g.gearItem(sh.TemplateID)
		return ok
	}
	return true
}

// carriedShield is the score worn in w of the best shield the bot carries and would
// wear with a one-handed weapon; 0 for none.
func (g *Gear) carriedShield(w *Worn) float64 {
	var best float64
	for _, it := range g.d.World.Inventory.Items {
		gi, ok := g.gearItem(it.TemplateID)
		if ok && gi.Part() == botclient.PartLHand && !it.Equipped && it.Augmentation == 0 && !g.refused[it.TemplateID] && gi.Grade() <= g.grade() {
			best = max(best, g.pieceScore(w, &gi, it))
		}
	}
	return best
}

// Upgrade reports whether carried item it is one the gear errand wears over w: it is
// never junk. Off: false.
func (g *Gear) Upgrade(it Item, w *Worn) bool {
	if !g.on() || w == nil {
		return false
	}
	return g.upgrade(it, w)
}

func (g *Gear) upgrade(it Item, w *Worn) bool {
	p := &g.d.Persona.Gear
	return p.Equip && !it.Equipped && it.Augmentation == 0 && !g.hold(it).NoWear && g.beatsBy(it, w, true)
}

// WearsNext reports whether the gear errand wears carried item it next (an upgrade
// over what the bot wears). Off: false.
func (g *Gear) WearsNext(it Item) bool {
	if !g.on() {
		return false
	}
	return g.wearsNext(it)
}

func (g *Gear) wearsNext(it Item) bool {
	if _, ok := g.gearItem(it.TemplateID); !ok || it.Equipped {
		return false
	}
	w := g.worn()
	return g.upgrade(it, &w)
}

// WearsKept reports whether carried item it is one the gear errand wears next past the
// pieces its jewelry slot takes: an upgrade that is not spare jewelry (the present
// junk test's upgrade and not spareJewelry), so it is never junk. Off: false.
func (g *Gear) WearsKept(it Item) bool {
	if !g.on() {
		return false
	}
	w := g.worn()
	return g.upgrade(it, &w) && !g.spareJewelry(&w)[it.ObjectID]
}

// BeatsWorn reports whether ground template id is a piece that beats what the bot
// wears and whose jewelry slot its bag does not fill already (beats and not
// bagFills): the ground fit takes gear only for that. Off: false.
func (g *Gear) BeatsWorn(id int32) bool {
	if !g.on() {
		return false
	}
	w := g.worn()
	return g.beats(id, &w) && !g.bagFills(id, &w)
}

// jewelryCap is how many pieces jewelry slot s takes: one necklace, two earrings, two
// rings; 0 for a slot that is not jewelry.
func jewelryCap(s gearSlot) int {
	switch s {
	case slotNeck:
		return 1
	case slotEar, slotFinger:
		return 2
	}
	return 0
}

// bagFills reports whether the bot carries, unworn, as many pieces of the jewelry slot
// of template id that the gear errand would wear (upgrade) as the slot takes
// (jewelryCap): one more from the ground is surplus.
func (g *Gear) bagFills(id int32, w *Worn) bool {
	gi, ok := g.gearItem(id)
	if !ok {
		return false
	}
	s := slotOf(gi.Part())
	c := jewelryCap(s)
	if c == 0 {
		return false
	}
	n := 0
	for _, it := range g.d.World.Inventory.Items {
		if x, ok := g.gearItem(it.TemplateID); ok && slotOf(x.Part()) == s && g.upgrade(it, w) {
			n++
		}
	}
	return n >= c
}

// spareJewelry are the object ids of the carried jewelry pieces past what their slot
// takes: of the unworn pieces of a slot the gear errand would wear (upgrade), the best
// scoring jewelryCap are worn next and the rest are surplus, junk to sell.
func (g *Gear) spareJewelry(w *Worn) map[int32]bool {
	type piece struct {
		id    int32
		score float64
	}
	var bySlot [slotCount][]piece
	for id, it := range g.d.World.Inventory.Items {
		gi, ok := g.gearItem(it.TemplateID)
		if !ok || jewelryCap(slotOf(gi.Part())) == 0 || !g.upgrade(it, w) {
			continue
		}
		s := slotOf(gi.Part())
		bySlot[s] = append(bySlot[s], piece{id, g.pieceScore(w, &gi, it)})
	}
	var out map[int32]bool
	for s, ps := range bySlot {
		c := jewelryCap(gearSlot(s))
		if len(ps) <= c {
			continue
		}
		slices.SortFunc(ps, func(x, y piece) int {
			return cmp.Or(cmp.Compare(y.score, x.score), cmp.Compare(x.id, y.id))
		})
		if out == nil {
			out = make(map[int32]bool)
		}
		for _, p := range ps[c:] {
			out[p.id] = true
		}
	}
	return out
}

// KeptWeapon is the permanent weapon a worn shadow weapon replaced, the one the gear
// errand wears again at its expiry: the best carried weapon it would wear in an empty
// weapon slot (the errand's order, the carried shots not counted, as beatsAsBy weighs
// against it), the zero Item for none. It is never junk, sold,
// listed or offered (FallsBack). Off: none.
func (g *Gear) KeptWeapon(w *Worn) Item {
	if !g.on() || w == nil {
		return Item{}
	}
	return g.keptWeapon(w)
}

func (g *Gear) keptWeapon(w *Worn) Item {
	bare := *w
	bare[slotWeapon] = Item{}
	m := g.memo
	if m != nil && m.keptIn != nil && *m.keptIn == bare {
		return m.kept
	}
	kept := g.bestWeapon(&bare, func(it Item) bool { return g.upgrade(it, &bare) })
	if m != nil {
		in := bare
		m.keptIn, m.kept = &in, kept
	}
	return kept
}

// bestWeapon is the best carried weapon ok takes, scored in the weapon slot of w without
// the carried shots: by score, ties to the class's weapon rank and then the lower object
// id; the zero Item for none.
func (g *Gear) bestWeapon(w *Worn, ok func(Item) bool) Item {
	class := g.class()
	var best Item
	var bestG botclient.GearItem
	for _, it := range g.d.World.Inventory.Items {
		gi, known := g.gearItem(it.TemplateID)
		if !known || slotOf(gi.Part()) != slotWeapon || !ok(it) {
			continue
		}
		if best.ObjectID == 0 || cmp.Or(cmp.Compare(g.pieceScoreBy(w, &bestG, best, false), g.pieceScoreBy(w, &gi, it, false)), cmp.Compare(class.WeaponRank(gi.Kind()), class.WeaponRank(bestG.Kind())), cmp.Compare(it.ObjectID, best.ObjectID)) < 0 {
			best, bestG = it, gi
		}
	}
	return best
}

// NextWeapon is the weapon the gear errand wears next: the best carried weapon that
// beats the wielded one, by score, ties to the lower object id. Off: the zero Item.
func (g *Gear) NextWeapon() Item {
	if !g.on() {
		return Item{}
	}
	w := g.worn()
	var best Item
	var bestG botclient.GearItem
	for _, it := range g.d.World.Inventory.Items {
		gi, ok := g.gearItem(it.TemplateID)
		if !ok || slotOf(gi.Part()) != slotWeapon || !g.upgrade(it, &w) {
			continue
		}
		if best.ObjectID == 0 || cmp.Or(cmp.Compare(g.pieceScore(&w, &bestG, best), g.pieceScore(&w, &gi, it)), cmp.Compare(it.ObjectID, best.ObjectID)) < 0 {
			best, bestG = it, gi
		}
	}
	return best
}

// FallsBack reports whether carried item it is a weapon the gear errand would wear over
// the wielded one once the carried shots the wielded weapon relies on run out, or once
// the worn shadow weapon expires (the one it replaced, KeptWeapon): it is kept, not
// junk, so the bot switches back. Off: false.
func (g *Gear) FallsBack(it Item) bool {
	if !g.on() {
		return false
	}
	w := g.worn()
	return g.fallsBack(it, &w)
}

// KeepsFallback reports whether carried item it is the one object the bot holds to fall
// back to: of the weapons FallsBack keeps, the best (bestWeapon), which under a worn shadow
// weapon is KeptWeapon. The workshop asks it rather than FallsBack, which with the carried
// shots running out answers for every copy of such a weapon, so that the other copies are
// still sold and crystallized. An item with no object id, a warehouse row, is never it.
// Off: false.
func (g *Gear) KeepsFallback(it Item) bool {
	if !g.on() || it.ObjectID == 0 {
		return false
	}
	w := g.worn()
	if !g.fallsBack(it, &w) {
		return false
	}
	if view.IsShadow(g.travel(), w[slotWeapon].TemplateID) {
		return true
	}
	return g.bestWeapon(&w, func(o Item) bool { return g.fallsBack(o, &w) }).ObjectID == it.ObjectID
}

func (g *Gear) fallsBack(it Item, w *Worn) bool {
	gi, ok := g.gearItem(it.TemplateID)
	if !ok || slotOf(gi.Part()) != slotWeapon || it.Equipped || it.Augmentation != 0 || !g.d.Persona.Gear.Equip || g.hold(it).NoWear {
		return false
	}
	if view.IsShadow(g.travel(), w[slotWeapon].TemplateID) {
		return it.ObjectID == g.keptWeapon(w).ObjectID
	}
	if !g.carriedOnly(w) {
		return false
	}
	return g.beatsBy(it, w, false)
}

// carriedOnly reports whether the wielded weapon is charged only by the shots the bot
// carries: no shot source has its shots.
func (g *Gear) carriedOnly(w *Worn) bool {
	cur := w[slotWeapon]
	return cur.ObjectID != 0 && g.d.Shots.CarriedOnly(cur.TemplateID)
}

// shotIn is the shot the gear model v charges the weapon of arrangement w with
// (GearPolicy.ShotFactor): none with the factor at 1 or less, for a weapon the bot
// cannot keep charged (Shots.Backed, the shots it carries counting when carried is
// set), or for one whose shots do nothing for what the model values the bot by
// (role): a soulshot charges a physical attack, a spiritshot a magic one or a heal,
// and nothing a tank's survival (shotValues weighs a tank's weapons, so a PvP fighter
// charged too would count the shot twice). Else a soulshot, or for a mystic a blessed
// spiritshot when one of the weapon's is sourced or, with carried, carried, and a
// plain spiritshot (charmodel.Soulshot) otherwise.
func (g *Gear) shotIn(v *gearModel, w *Worn, carried bool) charmodel.Shot {
	id := w[slotWeapon].TemplateID
	m, sh := g.travel(), g.d.Shots
	if id == 0 || v.tank || g.d.Persona.Gear.ShotFactor <= 1 || m == nil {
		return charmodel.NoShot
	}
	if _, ok := m.Weapons()[id]; !ok || !g.shotBacked(id, carried) {
		return charmodel.NoShot
	}
	magic := v.role.Kind == charmodel.Support || v.role.Attack.Magic
	kinds := sh.Kinds()
	if len(kinds) == 0 {
		return charmodel.NoShot
	}
	if spirit := kinds[0] != datapack.EtcSoulshot; spirit != magic {
		return charmodel.NoShot
	}
	if !magic {
		return charmodel.Soulshot
	}
	table := sh.Table()
	for _, s := range g.shotsOf(id) {
		if table[s].Kind() == datapack.EtcBlessedSpiritshot && (sh.Sourced(s) || carried && view.Carried(g.d.World, s) > 0) {
			return charmodel.BlessedSpiritshot
		}
	}
	return charmodel.Soulshot
}

// shotValues are the values beats compares for weapon template id against the wielded
// cur, gain and value, where the scores cannot see a shot: without the gear model
// (valuer nil), whose StatWeights scores know no shots, and for a tank, whose model
// values how long it lasts alone (role), its damage unseen. The weapon's score (gs for
// id, cs for cur) of the one of the two the bot can keep charged (Shots.Backed, carried
// shots counting when carried is set) is multiplied by the shot factor
// (GearPolicy.ShotFactor) when the other is not. Between two it can keep charged, or
// two it cannot, the values stay as they are, so the factor never shifts a choice
// shots do not tell apart, such as a two-handed weapon against a one-handed one and its
// shield. For any other role the model's scores already value each weapon charged with
// its shot (pieceScore, shotIn), and the values stay as they are.
func (g *Gear) shotValues(id, cur int32, gs, cs, gain, value float64, own, carried bool) (float64, float64) {
	f := g.d.Persona.Gear.ShotFactor
	if v := g.valuer(); f <= 1 || v != nil && !v.tank {
		return gain, value
	}
	backed := func(id int32, carried bool) bool {
		_, ok := g.travel().Weapons()[id]
		return ok && g.shotBacked(id, carried)
	}
	switch gb, cb := backed(id, own), backed(cur, carried); {
	case gb && !cb:
		gain += gs * (f - 1)
	case cb && !gb:
		value += cs * (f - 1)
	}
	return gain, value
}
