package botclient

import (
	"cmp"
	"maps"
	"slices"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// statTieBreak weighs a piece's StatWeights score into its score where the
// model values gear (gearModel): the model's value gain decides, and the
// stats break its ties, such as jewelry's M. Def against a monster that
// hits only in melee, or anything a support's heal does not depend on.
const statTieBreak = 1e-6

// gearModel is the character model (internal/charmodel) the gear and dye
// errands value what the bot wears with (docs/strategy.md, Design section
// 5): the bot's class template, level, learned passives and dyes, its
// build's role, the reference monster of its level (indexRefMobs) as the
// target, and the calibration of the model against the stats UserInfo
// reports for what it wears now. It is valid while its inputs (in, skills)
// are the bot's; gen is the world's event count (World.gen) they were last
// found unchanged at, so no event since leaves them unchanged without a
// check. values holds the value of each arrangement asked for.
type gearModel struct {
	gen uint64
	in  gearInputs
	// skills are the bot's skills the model was made with: its passives
	// (passiveFuncs) and the heal or attack it values gear for (gearRole).
	skills map[int32]KnownSkill
	build  charmodel.Build
	role   charmodel.Role
	// tank values survival alone (gearRole).
	tank   bool
	target charmodel.Profile
	// mobs, when any, stand in for target: the monsters of the spot the
	// set model values against (setValuer), each by its share.
	mobs  []mobShare
	calib charmodel.Calibration
	// norm is the value of what the bot wears now (1 when that is 0):
	// value gains are fractions of it, so they compare across roles.
	norm   float64
	values map[gearValueKey]float64
	// worn and funcs are profile's buffers for the gear and stat functions
	// of the arrangement it models, reused from one call to the next.
	worn    []datapack.Item
	enchant []int
	funcs   []datapack.StatFunc
	// pvp is the PvP side of its comparisons (pvp_gear.go), nil while
	// PvPPolicy.GearWeight is 0.
	pvp *gearPvP
	// ahead is this model at the next Expertise level (gradeAhead), made
	// with the PvP side aheadOf; nil before the first asked for.
	ahead   *gearModel
	aheadOf *gearPvP
}

// gearValueKey is an arrangement the model valued: the template and
// enchant level worn in each slot, whether a complete set's skills count,
// the dyes, and the shot its weapon is charged with.
type gearValueKey struct {
	worn wornKey
	sets bool
	dyes charmodel.Attrs
	shot charmodel.Shot
}

// outfit is an arrangement as the model values it: what it wears, w, a
// complete set's skills counted when sets is set, its dyes, and the shot
// its weapon is charged with (Brain.shotIn), NoShot for none.
type outfit struct {
	w    *worn
	sets bool
	dyes charmodel.Attrs
	shot charmodel.Shot
}

// key is o's key in the model's values.
func (o outfit) key() gearValueKey {
	return gearValueKey{worn: keyOf(o.w), sets: o.sets, dyes: o.dyes, shot: o.shot}
}

// dressed is arrangement w with the bot's dyes, a complete set's skills
// counted when sets is set, its weapon charged with shot.
func (v *gearModel) dressed(w *worn, sets bool, shot charmodel.Shot) outfit {
	return outfit{w: w, sets: sets, dyes: v.build.Dyes, shot: shot}
}

// wornKey is the template and enchant level worn in each slot, what the
// model sees of an arrangement (gearModel.profile).
type wornKey [slotCount]struct{ id, enchant int32 }

// keyOf is the wornKey of arrangement w.
func keyOf(w *worn) wornKey {
	var k wornKey
	for s, it := range w {
		if it.TemplateID != 0 {
			k[s].id, k[s].enchant = it.TemplateID, int32(it.Enchant)
		}
	}
	return k
}

// gearInputs are the inputs of the gear model but the skills
// (gearModel.skills): the bot's class, level and role, what it wears now,
// the stats UserInfo and StatusUpdate report (the calibration's), and its
// dyes' sum.
type gearInputs struct {
	key      buildKey
	worn     wornKey
	reported charmodel.Profile
	dyes     charmodel.Attrs
}

// valuer is the bot's gear model now, nil where the model cannot value
// gear: without a travel map, the bot's class template or a reference
// monster for its level. Then every score is the StatWeights score alone
// and sets take GearPolicy.SetBonus, as before the model.
//
// The model, and the values it holds, last while its inputs do: an event
// that changes none of them (a move, an HP or MP update, a ground item, a
// chat line) keeps it. While the bot plans a grade ahead (gear.ahead,
// gearGrade) it is that model at the next Expertise level (gradeAhead): the
// next grade's gear is valued as worn once the bot has the grade, without the
// penalty it would pay now.
func (b *Brain) valuer() *gearModel {
	v := b.presentValuer()
	if v == nil || !b.gear.ahead {
		return v
	}
	return v.gradeAhead()
}

// gradeAhead is v at one Expertise level more, its values and its PvP
// side's its own. The calibration and the norms stay v's, which the current
// gear gave.
func (v *gearModel) gradeAhead() *gearModel {
	if v.ahead != nil && v.aheadOf == v.pvp {
		return v.ahead
	}
	a := *v
	a.build.Expertise++
	a.values, a.worn, a.enchant, a.funcs = make(map[gearValueKey]float64), nil, nil, nil
	a.ahead, a.aheadOf = nil, nil
	if v.pvp != nil {
		p := *v.pvp
		p.values = make(map[gearValueKey]float64)
		a.pvp = &p
	}
	v.ahead, v.aheadOf = &a, v.pvp
	return v.ahead
}

// presentValuer is valuer at the bot's own Expertise level.
func (b *Brain) presentValuer() *gearModel {
	v, m, s := b.gearVal, b.cfg.Travel, &b.world.Self
	key := buildKey{s.ClassID, s.Level, b.persona.Role, b.persona.ServitorLines}
	if v != nil && v.gen == b.world.gen && v.in.key == key {
		return v
	}
	b.gearVal = nil
	if m == nil {
		return nil
	}
	now := b.rawWorn()
	in := gearInputs{key: key, worn: keyOf(&now), reported: b.reported(), dyes: b.wornDyes()}
	if v != nil && v.in == in && maps.Equal(v.skills, b.world.Skills) {
		v.gen, b.gearVal = b.world.gen, v
		b.gearPvP(m, v)
		return v
	}
	cl, ok := m.classes[s.ClassID]
	if !ok {
		return nil
	}
	target, ok := m.RefMob(int(s.Level))
	if !ok {
		return nil
	}
	v = &gearModel{gen: b.world.gen, in: in, skills: maps.Clone(b.world.Skills), target: target, norm: 1, values: make(map[gearValueKey]float64)}
	v.role, v.tank = b.gearRole()
	v.build = charmodel.Build{
		Class: cl, Level: int(s.Level), Mage: charmodel.MageClass(m.classes, s.ClassID),
		Expertise: int(b.world.Skills[expertiseSkill].Level), Funcs: append(b.passiveFuncs(), b.buffRates()...), Dyes: in.dyes,
	}
	v.calib = charmodel.Calibrate(v.profile(m, &now, true, v.build.Dyes), in.reported)
	// The norm is uncharged: it holds while the shots the bot can get
	// come and go, which leave the model's inputs as they are.
	if n := v.value(m, v.dressed(&now, true, charmodel.NoShot)); n > 0 {
		v.norm = n
	}
	b.gearVal = v
	b.gearPvP(m, v)
	return v
}

// profile is the calibrated profile of arrangement w with dyes, a
// complete set's skills counted when sets is set.
func (v *gearModel) profile(m *TravelMap, w *worn, sets bool, dyes charmodel.Attrs) charmodel.Profile {
	return v.calib.Apply(charmodel.Model(v.buildOf(m, w, sets, dyes)))
}

// buildOf is the model's build wearing arrangement w with dyes, a complete
// set's skills counted when sets is set; its gear and stat functions are
// v's buffers, valid until the next call.
func (v *gearModel) buildOf(m *TravelMap, w *worn, sets bool, dyes charmodel.Attrs) charmodel.Build {
	bd := v.build
	bd.Dyes = dyes
	v.worn, v.enchant = v.worn[:0], v.enchant[:0]
	for _, it := range w {
		if g, ok := m.gear[it.TemplateID]; ok && it.TemplateID != 0 {
			v.worn = append(v.worn, g.tmpl)
			v.enchant = append(v.enchant, int(it.Enchant))
		}
	}
	bd.Worn, bd.Enchant = v.worn, v.enchant
	if sets {
		if f := m.SetFuncs(w); len(f) > 0 {
			v.funcs = append(append(v.funcs[:0], bd.Funcs...), f...)
			bd.Funcs = v.funcs
		}
	}
	return bd
}

// value is the model's value of outfit o (charmodel.Value).
func (v *gearModel) value(m *TravelMap, o outfit) float64 {
	k := o.key()
	if x, ok := v.values[k]; ok {
		return x
	}
	x := v.worth(v.profile(m, o.w, o.sets, o.dyes), o.shot)
	v.values[k] = x
	return x
}

// worth is the value of profile p against the target (worthOn), its
// attack or heal charged with shot; with mobs, the mean of its value
// against each, by share.
func (v *gearModel) worth(p charmodel.Profile, shot charmodel.Shot) float64 {
	if len(v.mobs) == 0 {
		return v.worthOn(p, shot, v.target)
	}
	var sum, n float64
	for _, mb := range v.mobs {
		sum += mb.n * v.worthOn(p, shot, mb.p)
		n += mb.n
	}
	return sum / n
}

// worthOn is the value of profile p against target t, its attack or heal
// charged with shot: for a tank, the seconds it lasts
// (charmodel.TimeToDie); else charmodel.Value while it is positive, and
// below 0 how far the fight is from paying off, so a piece that brings it
// closer still gains: a damage role's time to kill over its time to die, a
// support's survival floor over its time to die, negated.
func (v *gearModel) worthOn(p charmodel.Profile, shot charmodel.Shot, t charmodel.Profile) float64 {
	ttd := charmodel.TimeToDie(p, t).Seconds()
	if v.tank {
		return ttd
	}
	role := v.role
	role.Attack.Shot = shot
	if x := charmodel.Value(p, role, t); x > 0 {
		return x
	}
	ttd = max(ttd, 1e-3)
	if role.Kind == charmodel.Support {
		return -role.SurvivalFloor.Seconds() / ttd
	}
	return -charmodel.TimeToKill(p, role.Attack, t).Seconds() / ttd
}

// setSwapBand is the hysteresis of the armor set the bot wears (#1040): a
// complete set it wears gives way to another set only when that one gains
// more than this fraction of the value of what it wears now (bestSet). A
// set's verdict turns on the monsters it is valued against (setValuer), so
// two sets close at one spot would otherwise swap at every spot change
// that tips them.
const setSwapBand = 0.02

// mobShare is a monster kind the set model values against (gearModel.mobs)
// and its share: how many of it the spot declares.
type mobShare struct {
	p charmodel.Profile
	n float64
}

// spotModel is the set model (setValuer) and what it was made from: the
// bot's gear model and its PvP side, and the spot.
type spotModel struct {
	base *gearModel
	pvp  *gearPvP
	spot int
	v    *gearModel
}

// setSpot is the spot the bot picks its armor set by (setValuer, #1040):
// the one it farms, held or beside, from the claim on, so the one it walks
// to before it arrives; else the last one it farmed; not ok before the
// first, and the set stays the reference monster's.
func (b *Brain) setSpot() (int, bool) {
	g := &b.gear
	if b.spot.farming() {
		g.setSpot = b.spot.idx + 1
	}
	if g.setSpot == 0 || b.cfg.Spots == nil || g.setSpot > len(b.cfg.Spots.spots) {
		return 0, false
	}
	return g.setSpot - 1, true
}

// setValuer is the gear model the bot picks the armor it wears with
// (#1040): the gear model (valuer) valued against the monsters of its spot
// (setSpot, spotMobs), each kind by how many the spot declares, its norm
// the value of what the bot wears now against them; the gear model itself
// without a spot or with no monster the model can value. It lasts while
// the gear model, its PvP side and the spot do.
func (b *Brain) setValuer() *gearModel {
	v := b.valuer()
	if v == nil {
		return nil
	}
	i, ok := b.setSpot()
	if !ok {
		return v
	}
	slot := &b.gear.spotModel[b.gear.planSlot()]
	if c := *slot; c != nil && c.base == v && c.pvp == v.pvp && c.spot == i {
		return c.v
	}
	c := &spotModel{base: v, pvp: v.pvp, spot: i, v: v}
	if mobs := spotMobs(&b.cfg.Spots.spots[i]); len(mobs) > 0 {
		sv := *v
		sv.mobs, sv.values, sv.worn, sv.enchant, sv.funcs, sv.norm = mobs, make(map[gearValueKey]float64), nil, nil, nil, 1
		now := b.rawWorn()
		if n := sv.value(b.cfg.Travel, sv.dressed(&now, true, charmodel.NoShot)); n > 0 {
			sv.norm = n
		}
		c.v = &sv
	}
	*slot = c
	return c.v
}

// spotMobs are the monster kinds of spot s the model values against, each
// with how many of it the spot declares: every monster it spawns,
// aggressive or not (the bot fights both), with combat stats, by template.
func spotMobs(s *datapack.Spot) []mobShare {
	var out []mobShare
	idx := make(map[int32]int)
	for i := range s.Monsters {
		m := &s.Monsters[i]
		if m.Count <= 0 || m.Combat.HP <= 0 || m.Combat.PDef <= 0 {
			continue
		}
		if j, ok := idx[m.NPCID]; ok {
			out[j].n += float64(m.Count)
			continue
		}
		idx[m.NPCID] = len(out)
		out = append(out, mobShare{p: charmodel.Monster(datapack.NPC{Level: m.Level, Combat: m.Combat}), n: float64(m.Count)})
	}
	return out
}

// gain is the value o2 adds over o1 (delta: PvP value blended in for a
// persona that weighs it), as a fraction of the value of what the bot
// wears now.
func (v *gearModel) gain(m *TravelMap, o2, o1 outfit) float64 {
	return v.delta(m, o2, o1) / v.norm
}

// pieceScore is the score of gear template g worn as item it in the
// arrangement w: with the model (valuer), the value it adds over its slot
// left empty (a two-handed weapon's with no shield, a full armor's with no
// legs), a complete set's skills left out (setBonus counts them), as a
// fraction of the value of what the bot wears now, its StatWeights score
// breaking ties (statTieBreak); without, the StatWeights score of the
// class entry (GearClass.Weights), enchant counted. Each arrangement's
// weapon is charged with the shot the bot can keep it charged with
// (shotIn, the shots it carries counting), so a weapon is valued with its
// shot and an armor piece with the wielded weapon's.
func (b *Brain) pieceScore(w *worn, g *gearItem, it Item) float64 {
	return b.pieceScoreBy(w, g, it, true)
}

// pieceScoreBy is pieceScore counting the shots the bot carries towards
// keeping a weapon charged only when carried is set (shotsBacked).
func (b *Brain) pieceScoreBy(w *worn, g *gearItem, it Item, carried bool) float64 {
	c := b.gearClass()
	stat := c.EffectiveWeights().Score(&g.tmpl, int(it.Enchant))
	v := b.valuer()
	if v == nil {
		return stat
	}
	s := slotOf(g.part)
	base := *w
	base[s] = Item{}
	switch g.part {
	case partFullArmor:
		base[slotLegs] = Item{}
	case partLRHand:
		base[slotShield] = Item{}
	}
	with := base
	it.TemplateID, it.BodySlot = g.tmpl.ID, g.part
	with[s] = it
	shot := b.shotIn(v, &with, carried)
	baseShot := shot
	if s == slotWeapon {
		baseShot = charmodel.NoShot
	}
	return v.gain(b.cfg.Travel, v.dressed(&with, false, shot), v.dressed(&base, false, baseShot)) + statTieBreak*stat
}

// statFactor is what a StatWeights score counts for in a score: 1 without
// the model, statTieBreak with it.
func (b *Brain) statFactor() float64 {
	if b.valuer() == nil {
		return 1
	}
	return statTieBreak
}

// SetFuncs are the stat functions of the skills of the armor set w
// completes: the set skill, and the shield skill with the set's shield
// worn too (skill/persistence.go armorSetGrants); none without one.
func (m *TravelMap) SetFuncs(w *worn) []datapack.StatFunc {
	s, ok := m.sets[w[slotBody].TemplateID]
	if !ok || !s.complete(w) {
		return nil
	}
	funcs := m.skills[datapack.SkillRef{ID: s.skill, Level: 1}].Funcs
	if id := s.pieces[slotShield]; id != 0 && w[slotShield].TemplateID == id && s.shieldSkill != 0 {
		funcs = append(slices.Clip(funcs), m.skills[datapack.SkillRef{ID: s.shieldSkill, Level: 1}].Funcs...)
	}
	return funcs
}

// rawWorn is what the bot wears now as the model sees it, without the
// scores worn uses to pick the earring and ring a new one replaces: the
// first equipped piece of each slot by object id.
func (b *Brain) rawWorn() worn {
	var w worn
	for _, it := range b.world.Inventory.Items {
		if !it.Equipped {
			continue
		}
		if s := slotOf(it.BodySlot); s != slotNone && (w[s].ObjectID == 0 || it.ObjectID < w[s].ObjectID) {
			w[s] = it
		}
	}
	return w
}

// reported is the bot's profile as its last UserInfo reports it; a stat
// not reported yet is 0 and calibrates nothing (charmodel.Calibrate). The
// bow reuse and the dual swing, which UserInfo does not carry, are the
// equipped weapon template's (charmodel.BowReuse, charmodel.DualSwing),
// the weapon kind its template's, the reuse and blow rates and weapon
// vulnerabilities its skills' (withRates), unset without a travel map.
func (b *Brain) reported() charmodel.Profile {
	s := &b.world.Self
	p := charmodel.Profile{
		MaxHP: float64(s.MaxHP), MaxMP: float64(s.MaxMP), PAtk: float64(s.PAtk), MAtk: float64(s.MAtk),
		PAtkSpd: float64(s.PAtkSpd), MAtkSpd: float64(s.CastSpd), Critical: float64(s.Critical),
		Accuracy: float64(s.Accuracy), Evasion: float64(s.Evasion), PDef: float64(s.PDef), MDef: float64(s.MDef),
		RunSpeed: float64(s.RunSpeed), WeightLimit: float64(s.MaxLoad), STR: int(s.STR), DEX: int(s.DEX),
	}
	if m := b.cfg.Travel; m != nil {
		w := b.rawWorn()
		if g, ok := m.gear[w[slotWeapon].TemplateID]; ok {
			worn := []datapack.Item{g.tmpl}
			p.BowReuse, p.Dual, p.Weapon = charmodel.BowReuse(worn), charmodel.DualSwing(worn), charmodel.WeaponKind(worn)
		}
		p = b.withRates(m, &w, p)
	}
	return p
}

// maxRateSkills bounds the skills the unreported stats are modeled from.
const maxRateSkills = 16

// rateSources is what the bot's stats UserInfo does not carry come from
// (charmodel.Unreported): its class and level, its worn weapon, body and
// shield, whether they complete an armor set (the legs, head, gloves and
// feet count), and the passive skills and effects on it that change one.
type rateSources struct {
	class, level, weapon, body, shield int32
	set                                bool
	passives, buffs                    [maxRateSkills]datapack.SkillRef
}

// rateCache is the last profile of those stats modeled, and from what.
type rateCache struct {
	from rateSources
	p    charmodel.Profile
}

// withRates is p with the reuse and blow rates and weapon vulnerabilities of
// the bot's passive skills, worn armor set and effects (charmodel.WithUnreported), modeled again only
// when those change; p as it is where none has one.
func (b *Brain) withRates(m *TravelMap, w *worn, p charmodel.Profile) charmodel.Profile {
	s := &b.world.Self
	from := rateSources{
		class: s.ClassID, level: int32(s.Level), weapon: w[slotWeapon].TemplateID,
		body: w[slotBody].TemplateID, shield: w[slotShield].TemplateID,
	}
	n := 0
	for id, k := range b.world.Skills {
		ref := datapack.SkillRef{ID: id, Level: k.Level}
		if k.Passive && !k.Disabled && !m.setSkills[id] && n < maxRateSkills && slices.ContainsFunc(m.skills[ref].Funcs, unreported) {
			from.passives[n] = ref
			n++
		}
	}
	buffs := 0
	for id := range b.world.Buffs {
		ref := datapack.SkillRef{ID: id, Level: b.world.BuffLevels[id]}
		changes := slices.ContainsFunc(m.skills[ref].Effects, func(e datapack.Effect) bool {
			return slices.ContainsFunc(e.Funcs, unreported)
		})
		if changes && buffs < maxRateSkills {
			from.buffs[buffs] = ref
			buffs++
		}
	}
	set := m.SetFuncs(w)
	from.set = len(set) > 0
	if n == 0 && buffs == 0 && !slices.ContainsFunc(set, unreported) {
		return p
	}
	cl, ok := m.classes[s.ClassID]
	if !ok {
		return p
	}
	slices.SortFunc(from.passives[:n], compareSkillRefs)
	slices.SortFunc(from.buffs[:buffs], compareSkillRefs)
	if b.rates.from != from {
		bd := charmodel.Build{Class: cl, Level: int(s.Level), Mage: charmodel.MageClass(m.classes, s.ClassID)}
		if g, ok := m.gear[from.weapon]; ok {
			bd.Worn = []datapack.Item{g.tmpl}
		}
		for _, ref := range from.passives[:n] {
			bd.Funcs = append(bd.Funcs, m.skills[ref].Funcs...)
		}
		bd.Funcs = append(append(bd.Funcs, set...), m.EffectRates(from.buffs[:buffs])...)
		b.rates = rateCache{from: from, p: charmodel.WithUnreported(charmodel.Profile{}, bd)}
	}
	r := b.rates.p
	p.ReuseRate, p.MagicReuseRate, p.BlowRate, p.WeaponVuln = r.ReuseRate, r.MagicReuseRate, r.BlowRate, r.WeaponVuln
	return p
}

// unreported reports whether f changes a stat UserInfo does not carry
// (charmodel.Unreported).
func unreported(f datapack.StatFunc) bool { return charmodel.Unreported(f.Stat) }

func compareSkillRefs(x, y datapack.SkillRef) int {
	return cmp.Or(cmp.Compare(x.ID, y.ID), cmp.Compare(x.Level, y.Level))
}

// EffectRates are the stat functions of the effects of skills that change a
// stat UserInfo does not carry: the rest of what an effect does is in the
// reported stats already.
func (m *TravelMap) EffectRates(skills []datapack.SkillRef) []datapack.StatFunc {
	var funcs []datapack.StatFunc
	for _, ref := range skills {
		for _, e := range m.skills[ref].Effects {
			for _, f := range e.Funcs {
				if unreported(f) {
					funcs = append(funcs, f)
				}
			}
		}
	}
	return funcs
}

// buffRates are effectRates of the effects on the bot, in skill order.
func (b *Brain) buffRates() []datapack.StatFunc {
	refs := make([]datapack.SkillRef, 0, len(b.world.Buffs))
	for id := range b.world.Buffs {
		refs = append(refs, datapack.SkillRef{ID: id, Level: b.world.BuffLevels[id]})
	}
	slices.SortFunc(refs, compareSkillRefs)
	return b.cfg.Travel.EffectRates(refs)
}

// passiveFuncs are the stat functions of the passive skills the bot
// knows (masteries, Spellcraft), the set skills left out: the model counts
// a set's skills by what it wears (setFuncs).
func (b *Brain) passiveFuncs() []datapack.StatFunc {
	m := b.cfg.Travel
	ids := make([]int32, 0, len(b.world.Skills))
	for id, k := range b.world.Skills {
		if k.Passive && !k.Disabled && !m.setSkills[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var funcs []datapack.StatFunc
	for _, id := range ids {
		funcs = append(funcs, m.skills[datapack.SkillRef{ID: id, Level: b.world.Skills[id].Level}].Funcs...)
	}
	return funcs
}

// wornDyes are the base stat changes of the symbols the bot wears and its
// class uses (HennaInfo active), summed.
func (b *Brain) wornDyes() charmodel.Attrs {
	var a charmodel.Attrs
	for _, w := range b.world.Symbols.Worn {
		if h, ok := b.cfg.Travel.hennas[w.SymbolID]; ok && w.Active != 0 {
			a = addDye(a, h)
		}
	}
	return a
}

// addDye is a with symbol h's stat changes added.
func addDye(a charmodel.Attrs, h datapack.Henna) charmodel.Attrs {
	a.STR += h.STR
	a.CON += h.CON
	a.DEX += h.DEX
	a.INT += h.INT
	a.WIT += h.WIT
	a.MEN += h.MEN
	return a
}

// magicSkillTypes are the skill types whose damage is magic (M. Atk
// against M. Def, timed by cast speed; skill/formulas/damage.go).
var magicSkillTypes = []string{"MDAM", "DRAIN", "DEATHLINK"}

// gearRole is what the model values the bot's gear for (charmodel.Role):
// a Support build with an HP heal of type HEAL it knows and a caster's
// melee policy (not MeleeAlways), the HP a minute the first such heal
// restores (its power, M. Atk, the healSps correction a charged cast adds
// (skill.HealSpsTable.Calculate), its MP and cast time, and the rest): never
// Restore Life (HEAL_PERCENT), a HOT or an MP heal (Recharge), so the
// Bishop is valued by Greater Battle Heal; any other Support build is a
// tank, which values how long it lasts (tank): a fighter that heals, PL
// with Holy Blessing, still wears its plate and sword; any other build,
// the kills a minute of the first rotation step it knows that it kills
// with (killAttack, the spot fit's rule: not Self Heal's HEAL, and not a
// step gated on its own HP, so the sorcerer is valued by Prominence, not by
// Vampiric Touch; #676), else of its melee hits. A heal costs its
// mpInitialConsume and mpConsume as the server charges them
// (cast/controller.go CanCast); a heal that costs no MP is no heal.
func (b *Brain) gearRole() (role charmodel.Role, tank bool) {
	bd, m := b.build(), b.cfg.Travel
	known := func(id int32) (datapack.Skill, bool) {
		k, ok := b.world.Skills[id]
		if !ok || k.Disabled {
			return datapack.Skill{}, false
		}
		sk, ok := m.skills[datapack.SkillRef{ID: id, Level: k.Level}]
		return sk, ok && sk.Power > 0
	}
	if bd.Role == RoleSupport {
		for _, h := range bd.Kit.Heals {
			if sk, ok := known(h.Skill); ok && !h.MP && sk.Type == "HEAL" && sk.MPInitialConsume+sk.MPConsume > 0 && bd.Kit.Melee != MeleeAlways {
				t := charmodel.Attack{}.Timed(sk)
				return charmodel.Role{
					Kind: charmodel.Support, RestTime: charmodel.DefaultRestTime, SurvivalFloor: charmodel.DefaultSurvivalFloor,
					HealPower: sk.Power, HealMP: float64(sk.MPInitialConsume + sk.MPConsume), HealHitTime: t.HitTime, HealCoolTime: t.CoolTime, HealReuse: t.Reuse, HealMAtk: true,
					HealStaticHitTime: t.StaticHitTime, HealStaticReuse: t.StaticReuse,
					HealSps: charmodel.SpsCorrection{
						Table: m.healSps, Skill: modelskill.ID(h.Skill),
						Level: int(b.world.Skills[h.Skill].Level), MagicLevel: sk.MagicLevel,
					},
				}, false
			}
		}
		tank = true
	}
	role = charmodel.Role{Kind: charmodel.Damage, RestTime: charmodel.DefaultRestTime}
	for _, st := range bd.Kit.Rotation {
		if sk, ok := known(st.Skill); ok {
			if a, ok := killAttack(st, sk); ok {
				role.Attack = a
				break
			}
		}
	}
	return role, tank
}

// otherArmor is the other non-robe armor kind of each (GearPolicy.OtherArmor).
var otherArmor = map[string]string{"HEAVY": "LIGHT", "LIGHT": "HEAVY"}

// armorKinds are the body and legs armor kinds the bot may wear: its
// class's (GearClass.Armor) first; with GearPolicy.OtherArmor and the
// model to value it (valuer), the other non-robe kind of a class that
// wears no shield; then each of its race's mystic grants
// (RaceProfile.MysticArmor) whose mastery it knows.
func (b *Brain) armorKinds() []string {
	bd := b.build()
	g := &bd.Kit.Gear
	kinds := []string{g.Armor}
	if other, ok := otherArmor[g.Armor]; ok && b.persona.Gear.OtherArmor && !g.Shield && b.valuer() != nil {
		kinds = append(kinds, other)
	}
	for _, g := range bd.Race.MysticArmor {
		if _, ok := b.world.Skills[g.Mastery]; ok && !slices.Contains(kinds, g.Kind) {
			kinds = append(kinds, g.Kind)
		}
	}
	return kinds
}

// pairKind is the armor kind of what w wears in the body and legs slots:
// a full armor's, or the chest's and legs' when they match; "" for a mix,
// a single piece or none.
func (b *Brain) pairKind(w *worn) string {
	body, ok := b.gearItem(w[slotBody].TemplateID)
	if !ok {
		return ""
	}
	if body.part == partFullArmor {
		return body.kind
	}
	if legs, ok := b.gearItem(w[slotLegs].TemplateID); ok && legs.kind == body.kind {
		return body.kind
	}
	return ""
}

// pairPlans are the plans that put on a chest and legs of an armor kind
// the bot may wear (armorKinds) other than the pair it wears (pairKind):
// for each such kind, the best scoring full armor, or chest and legs
// together, of what it wears and pool, each scored by the arrangement it
// ends in (armorGainBy model v, bestSet's).
// The server counts a chest's or legs' kind only with the other of the
// same kind (itemcontainer/inventory.go setPaperdollItemLocked), so the
// bot changes kinds only by the pair.
func (b *Brain) pairPlans(w *worn, pool map[int32]Item, v *gearModel) []setPlan {
	kinds := b.armorKinds()
	cur := b.pairKind(w)
	if len(kinds) == 1 && kinds[0] == cur {
		return nil
	}
	m := b.cfg.Travel
	have := func(s gearSlot, kind string) []Item {
		var out []Item
		if it := w[s]; it.ObjectID != 0 && m.gear[it.TemplateID].kind == kind {
			out = append(out, it)
		}
		for id, it := range pool {
			if g := m.gear[id]; slotOf(g.part) == s && g.kind == kind && id != w[s].TemplateID {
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
			gb := m.gear[body.TemplateID]
			next[slotBody] = body
			next[slotBody].BodySlot = gb.part
			next[slotLegs] = legs
			if legs.TemplateID != 0 {
				next[slotLegs].BodySlot = m.gear[legs.TemplateID].part
			}
			score := b.armorGainBy(v, &next, w, true)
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
			if m.gear[body.TemplateID].part == partFullArmor {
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

// indexSetSkills are the skills armor sets grant: what the bot learns
// with a set worn (SkillList), which the model counts by what it wears
// instead (setFuncs).
func indexSetSkills(sets map[int32]datapack.ArmorSet) map[int32]bool {
	out := make(map[int32]bool)
	for _, s := range sets {
		for _, id := range [...]int32{s.SkillID, s.ShieldSkillID, s.Enchant6Skill} {
			if id != 0 {
				out[id] = true
			}
		}
	}
	return out
}

// indexRefMobs are the reference monsters gear is valued against
// (gearModel), by level: of the monster templates (type Monster) of each
// level with base combat stats, the median by modeled max HP, ties to the
// lower template id.
func indexRefMobs(npcs map[int32]datapack.NPC) map[int]charmodel.Profile {
	type mob struct {
		id int32
		p  charmodel.Profile
	}
	byLevel := make(map[int][]mob)
	for id, n := range npcs {
		if n.Type != "Monster" || n.Combat.HP <= 0 || n.Level <= 0 {
			continue
		}
		byLevel[n.Level] = append(byLevel[n.Level], mob{id, charmodel.Monster(n)})
	}
	out := make(map[int]charmodel.Profile, len(byLevel))
	for lvl, mobs := range byLevel {
		slices.SortFunc(mobs, func(x, y mob) int { return cmp.Or(cmp.Compare(x.p.MaxHP, y.p.MaxHP), cmp.Compare(x.id, y.id)) })
		ref := mobs[len(mobs)/2].p
		// The reference stands for a monster of the level: one template's
		// weak point or resistance would choose the weapon kind.
		ref.WeaponVuln = charmodel.WeaponVulns{}
		out[lvl] = ref
	}
	return out
}

// RefMob is the reference monster of level, else of the nearest level
// below it that has one, else of the nearest above.
func (m *TravelMap) RefMob(level int) (charmodel.Profile, bool) {
	best, ok := 0, false
	for lvl := range m.refMobs {
		switch {
		case !ok:
			best, ok = lvl, true
		case lvl <= level && (best > level || lvl > best):
			best = lvl
		case lvl > level && best > level && lvl < best:
			best = lvl
		}
	}
	return m.refMobs[best], ok
}
