package gear

import (
	"cmp"
	"maps"
	"math"
	"slices"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// statTieBreak weighs a piece's StatWeights score into its score where the model
// values gear (gearModel): the model's value gain decides, and the stats break
// its ties, such as jewelry's M. Def against a monster that hits only in melee, or
// anything a support's heal does not depend on.
const statTieBreak = 1e-6

// gearModel is the character model (internal/charmodel) the gear and dye errands
// value what the bot wears with (docs/strategy.md, Design section 5): the bot's
// class template, level, learned passives and dyes, its build's role, the
// reference monster of its level (botclient.TravelMap.RefMob) as the target, and
// the calibration of the model against the stats UserInfo reports for what it
// wears now. It is valid while its inputs (in, skills) are the bot's; gen is the
// world's event count (World.Gen) they were last found unchanged at, so no event
// since leaves them unchanged without a check. values holds the value of each
// arrangement asked for.
type gearModel struct {
	gen uint64
	in  gearInputs
	// skills are the bot's skills the model was made with: its passives
	// (passiveFuncs) and the heal or attack it values gear for (role).
	skills map[int32]botclient.KnownSkill
	build  charmodel.Build
	role   charmodel.Role
	// tank values survival alone (role).
	tank   bool
	target charmodel.Profile
	// mobs, when any, stand in for target: the monsters of the spot the set model
	// values against (setValuer), each by its share.
	mobs  []mobShare
	calib charmodel.Calibration
	// norm is the value of what the bot wears now (1 when that is 0): value gains
	// are fractions of it, so they compare across roles.
	norm   float64
	values map[valueKey]float64
	// worn and funcs are profile's buffers for the gear and stat functions of the
	// arrangement it models, reused from one call to the next.
	worn    []datapack.Item
	enchant []int
	funcs   []datapack.StatFunc
	// pvp is the PvP side of its comparisons (pvp.go), nil while
	// PvPPolicy.GearWeight is 0 (or the pvp package is off): no PvP value is
	// blended in.
	pvp *pvpSide
	// ahead is this model at the next Expertise level (gradeAhead), made with the
	// PvP side aheadOf; nil before the first asked for.
	ahead   *gearModel
	aheadOf *pvpSide
	// arms is this model uncalibrated, for weapons and shields (armsValuer),
	// made with the PvP side armsOf; nil before the first asked for.
	arms   *gearModel
	armsOf *pvpSide
}

// valueKey is an arrangement the model valued: the template and enchant level
// worn in each slot, whether a complete set's skills count, the dyes, and the
// shot its weapon is charged with.
type valueKey struct {
	worn wornKey
	sets bool
	dyes charmodel.Attrs
	shot charmodel.Shot
}

// outfit is an arrangement as the model values it: what it wears, w, a complete
// set's skills counted when sets is set, its dyes, and the shot its weapon is
// charged with (Gear.shotIn), NoShot for none.
type outfit struct {
	w    *botclient.Worn
	sets bool
	dyes charmodel.Attrs
	shot charmodel.Shot
}

// key is o's key in the model's values.
func (o outfit) key() valueKey {
	return valueKey{worn: keyOf(o.w), sets: o.sets, dyes: o.dyes, shot: o.shot}
}

// dressed is arrangement w with the bot's dyes, a complete set's skills counted
// when sets is set, its weapon charged with shot.
func (v *gearModel) dressed(w *botclient.Worn, sets bool, shot charmodel.Shot) outfit {
	return outfit{w: w, sets: sets, dyes: v.build.Dyes, shot: shot}
}

// wornKey is the template and enchant level worn in each slot, what the model
// sees of an arrangement (gearModel.profile).
type wornKey [botclient.SlotCount]struct{ id, enchant int32 }

// keyOf is the wornKey of arrangement w.
func keyOf(w *botclient.Worn) wornKey {
	var k wornKey
	for s, it := range w {
		if it.TemplateID != 0 {
			k[s].id, k[s].enchant = it.TemplateID, int32(it.Enchant)
		}
	}
	return k
}

// gearInputs are the inputs of the gear model but the skills (gearModel.skills):
// the bot's class, level and role, what it wears now, the stats UserInfo and
// StatusUpdate report (the calibration's), and its dyes' sum.
type gearInputs struct {
	key      facts.BuildKey
	worn     wornKey
	reported charmodel.Profile
	dyes     charmodel.Attrs
}

// valuer is the bot's gear model now, nil where the model cannot value gear:
// without a travel map, the bot's class template or a reference monster for its
// level. Then every score is the StatWeights score alone and sets take
// GearPolicy.SetBonus, as before the model.
//
// The model, and the values it holds, last while its inputs do: an event that
// changes none of them (a move, an HP or MP update, a ground item, a chat line)
// keeps it. While the bot plans a grade ahead (Gear.ahead, grade) it is that model
// at the next Expertise level (gradeAhead): the next grade's gear is valued as
// worn once the bot has the grade, without the penalty it would pay now.
func (g *Gear) valuer() *gearModel {
	v := g.presentValuer()
	if v == nil || !g.ahead {
		return v
	}
	return v.gradeAhead()
}

// gradeAhead is v at one Expertise level more, its values and its PvP side's its
// own. The calibration and the norms stay v's, which the current gear gave.
func (v *gearModel) gradeAhead() *gearModel {
	if v.ahead != nil && v.aheadOf == v.pvp {
		return v.ahead
	}
	a := *v
	a.build.Expertise++
	a.values, a.worn, a.enchant, a.funcs = make(map[valueKey]float64), nil, nil, nil
	a.ahead, a.aheadOf = nil, nil
	if v.pvp != nil {
		p := *v.pvp
		p.values = make(map[valueKey]float64)
		a.pvp = &p
	}
	v.ahead, v.aheadOf = &a, v.pvp
	return v.ahead
}

// armsValuer is the model the bot's weapons and shields are valued by
// (pieceScore): the gear model without what comes and goes on the bot, its
// calibration by the reported stats and the effects on it (buffRates). The
// order of two weapons follows whichever of HP and MP limits the kill
// (charmodel.Value), which a buff that moves the bot's defence or MaxMP tips:
// valued as the stats stand, two bows changed places with every such buff, and
// every shot spent frees the take-off guard (errandState.off), so the bot
// swapped them all night (#1687). The class, level, passives, worn gear and
// dyes still count, and its norms hold whichever weapon is wielded (armsNorms).
// Armor stays on the calibrated model (valuer, setValuer).
func (g *Gear) armsValuer() *gearModel {
	v := g.presentValuer()
	if v == nil {
		return nil
	}
	switch {
	case v.arms == nil || v.armsOf != v.pvp:
		v.arms, v.armsOf = g.uncalibrated(v), v.pvp
	case v.arms.gen != v.gen:
		g.armsNorms(v.arms, v.gen)
	}
	if g.ahead {
		return v.arms.gradeAhead()
	}
	return v.arms
}

// uncalibrated is v uncalibrated and without the effects on the bot, its
// values and its norms its own (armsNorms).
func (g *Gear) uncalibrated(v *gearModel) *gearModel {
	a := *v
	a.calib, a.build.Funcs = charmodel.Calibration{}, g.passiveFuncs()
	a.values, a.worn, a.enchant, a.funcs = make(map[valueKey]float64), nil, nil, nil
	a.ahead, a.aheadOf, a.arms, a.armsOf = nil, nil, nil, nil
	if v.pvp != nil {
		p := *v.pvp
		p.values = make(map[valueKey]float64)
		a.pvp = &p
	}
	g.armsNorms(&a, v.gen)
	return &a
}

// armsNorms sets arms model a's norms at world generation gen, those of the
// best of the weapons the bot has, wielded or in the bag, with no shield: the
// same whichever it wields. The PvP side is blended by the ratio of the two
// (delta), so norms of the wielded weapon alone put two weapons in another
// order with each of them wielded, and a bot that weighs PvP swapped them
// (#1687). The norm is the size of the best value, also where no weapon's
// fight pays off (worthOn, common unbuffed): the PvE side stays a fraction
// next to the PvP one.
func (g *Gear) armsNorms(a *gearModel, gen uint64) {
	m := g.travel()
	a.gen = gen
	bare := g.rawWorn()
	bare[botclient.SlotWeapon], bare[botclient.SlotShield] = botclient.Item{}, botclient.Item{}
	value := func(w *botclient.Worn) (float64, float64) {
		o := a.dressed(w, true, charmodel.NoShot)
		if a.pvp == nil {
			return a.value(m, o), 0
		}
		return a.value(m, o), a.pvpValue(m, o)
	}
	best, pvp := value(&bare)
	for _, it := range g.d.World.Inventory.Items {
		if _, ok := m.Weapons()[it.TemplateID]; !ok {
			continue
		}
		w := bare
		w[botclient.SlotWeapon] = it
		x, p := value(&w)
		best, pvp = max(best, x), max(pvp, p)
	}
	norm := math.Abs(best)
	if norm == 0 {
		norm = 1
	}
	if norm == a.norm && (a.pvp == nil || pvp == a.pvp.norm) {
		return
	}
	a.norm, a.ahead = norm, nil
	if a.pvp != nil {
		a.pvp.norm = pvp
	}
}

// presentValuer is valuer at the bot's own Expertise level.
func (g *Gear) presentValuer() *gearModel {
	v, m, s := g.val, g.travel(), &g.d.World.Self
	key := facts.BuildKey{Class: s.ClassID, Level: s.Level, Role: g.d.Persona.Role, ServitorLines: g.d.Persona.ServitorLines}
	if v != nil && v.gen == g.d.World.Gen() && v.in.key == key {
		return v
	}
	g.val = nil
	if m == nil {
		return nil
	}
	now := g.rawWorn()
	in := gearInputs{key: key, worn: keyOf(&now), reported: g.reported.Of(g.d.World, m), dyes: g.wornDyes()}
	if v != nil && v.in == in && maps.Equal(v.skills, g.d.World.Skills) {
		v.gen, g.val = g.d.World.Gen(), v
		g.pvpSide(m, v)
		return v
	}
	cl, ok := m.Classes()[s.ClassID]
	if !ok {
		return nil
	}
	target, ok := m.RefMob(int(s.Level))
	if !ok {
		return nil
	}
	v = &gearModel{gen: g.d.World.Gen(), in: in, skills: maps.Clone(g.d.World.Skills), target: target, norm: 1, values: make(map[valueKey]float64)}
	v.role, v.tank = g.role()
	v.build = charmodel.Build{
		Class: cl, Level: int(s.Level), Mage: charmodel.MageClass(m.Classes(), s.ClassID),
		Expertise: int(g.d.World.Skills[botclient.ExpertiseSkill].Level), Funcs: append(g.passiveFuncs(), g.buffRates()...), Dyes: in.dyes,
	}
	v.calib = charmodel.Calibrate(v.profile(m, &now, true, v.build.Dyes), in.reported)
	// The norm is uncharged: it holds while the shots the bot can get come and go,
	// which leave the model's inputs as they are.
	if n := v.value(m, v.dressed(&now, true, charmodel.NoShot)); n > 0 {
		v.norm = n
	}
	g.val = v
	g.pvpSide(m, v)
	return v
}

// profile is the calibrated profile of arrangement w with dyes, a complete set's
// skills counted when sets is set.
func (v *gearModel) profile(m *botclient.TravelMap, w *botclient.Worn, sets bool, dyes charmodel.Attrs) charmodel.Profile {
	return v.calib.Apply(charmodel.Model(v.buildOf(m, w, sets, dyes)))
}

// buildOf is the model's build wearing arrangement w with dyes, a complete set's
// skills counted when sets is set; its gear and stat functions are v's buffers,
// valid until the next call.
func (v *gearModel) buildOf(m *botclient.TravelMap, w *botclient.Worn, sets bool, dyes charmodel.Attrs) charmodel.Build {
	bd := v.build
	bd.Dyes = dyes
	v.worn, v.enchant = v.worn[:0], v.enchant[:0]
	for _, it := range w {
		if it.TemplateID == 0 {
			continue
		}
		if tmpl, ok := m.WornTemplate(it.TemplateID); ok {
			v.worn = append(v.worn, tmpl)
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
func (v *gearModel) value(m *botclient.TravelMap, o outfit) float64 {
	k := o.key()
	if x, ok := v.values[k]; ok {
		return x
	}
	x := v.worth(v.profile(m, o.w, o.sets, o.dyes), o.shot)
	v.values[k] = x
	return x
}

// worth is the value of profile p against the target (worthOn), its attack or
// heal charged with shot; with mobs, the mean of its value against each, by share.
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

// worthOn is the value of profile p against target t, its attack or heal charged
// with shot: for a tank, the seconds it lasts (charmodel.TimeToDie); else
// charmodel.Value while it is positive, and below 0 how far the fight is from
// paying off, so a piece that brings it closer still gains: a damage role's time
// to kill over its time to die, a support's survival floor over its time to die,
// negated.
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

// setSwapBand is the hysteresis of the armor set the bot wears (#1040): a complete
// set it wears gives way to another set only when that one gains more than this
// fraction of the value of what it wears now (bestSet). A set's verdict turns on
// the monsters it is valued against (setValuer), so two sets close at one spot
// would otherwise swap at every spot change that tips them.
const setSwapBand = 0.02

// mobShare is a monster kind the set model values against (gearModel.mobs) and its
// share: how many of it the spot declares.
type mobShare struct {
	p charmodel.Profile
	n float64
}

// spotModel is the set model (setValuer) and what it was made from: the bot's gear
// model and its PvP side, and the spot.
type spotModel struct {
	base *gearModel
	pvp  *pvpSide
	spot int
	v    *gearModel
}

// setSpot is the spot the bot picks its armor set by (setValuer, #1040): the one it
// farms, held or beside, from the claim on, so the one it walks to before it
// arrives; else the last one it farmed; not ok before the first, and the set stays
// the reference monster's.
func (g *Gear) setSpot() (int, bool) {
	if f := g.d.Spots.Farm(); f.Held || f.Beside {
		g.spot = f.Spot + 1
	}
	if g.spot == 0 || g.d.Cfg == nil || g.d.Cfg.Spots == nil || g.spot > g.d.Cfg.Spots.Len() {
		return 0, false
	}
	return g.spot - 1, true
}

// setValuer is the gear model the bot picks the armor it wears with (#1040): the
// gear model (valuer) valued against the monsters of its spot (setSpot, spotMobs),
// each kind by how many the spot declares, its norm the value of what the bot wears
// now against them; the gear model itself without a spot or with no monster the
// model can value. It lasts while the gear model, its PvP side and the spot do.
func (g *Gear) setValuer() *gearModel {
	v := g.valuer()
	if v == nil {
		return nil
	}
	i, ok := g.setSpot()
	if !ok {
		return v
	}
	slot := &g.spotModel[g.planSlot()]
	if c := *slot; c != nil && c.base == v && c.pvp == v.pvp && c.spot == i {
		return c.v
	}
	c := &spotModel{base: v, pvp: v.pvp, spot: i, v: v}
	if mobs := spotMobs(&g.d.Cfg.Spots.Spots()[i]); len(mobs) > 0 {
		sv := *v
		sv.mobs, sv.values, sv.worn, sv.enchant, sv.funcs, sv.norm = mobs, make(map[valueKey]float64), nil, nil, nil, 1
		now := g.rawWorn()
		if n := sv.value(g.travel(), sv.dressed(&now, true, charmodel.NoShot)); n > 0 {
			sv.norm = n
		}
		c.v = &sv
	}
	*slot = c
	return c.v
}

// spotMobs are the monster kinds of spot s the model values against, each with how
// many of it the spot declares: every monster it spawns, aggressive or not (the bot
// fights both), with combat stats, by template.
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

// gain is the value o2 adds over o1 (delta: PvP value blended in for a persona that
// weighs it), as a fraction of the value of what the bot wears now.
func (v *gearModel) gain(m *botclient.TravelMap, o2, o1 outfit) float64 {
	return v.delta(m, o2, o1) / v.norm
}

// pieceScore is the score of gear template gi worn as item it in the arrangement
// w: with the model (valuer), the value it adds over its slot left empty (a
// two-handed weapon's with no shield, a full armor's with no legs), a complete
// set's skills left out (setBonus counts them), as a fraction of the value of what
// the bot wears now, its StatWeights score breaking ties (statTieBreak); without,
// the StatWeights score of the class entry (GearClass.Weights), enchant counted.
// Each arrangement's weapon is charged with the shot the bot can keep it charged
// with (shotIn, the shots it carries counting), so a weapon is valued with its shot
// and an armor piece with the wielded weapon's.
func (g *Gear) pieceScore(w *botclient.Worn, gi *botclient.GearItem, it botclient.Item) float64 {
	return g.pieceScoreBy(w, gi, it, true)
}

// pieceScoreBy is pieceScore counting the shots the bot carries towards keeping a
// weapon charged only when carried is set (Shots.Backed).
func (g *Gear) pieceScoreBy(w *botclient.Worn, gi *botclient.GearItem, it botclient.Item, carried bool) float64 {
	c := g.class()
	tmpl := gi.Tmpl()
	stat := c.EffectiveWeights().Score(&tmpl, int(it.Enchant))
	v := g.valuer()
	if botclient.SlotOf(gi.Part()) == botclient.SlotWeapon || gi.Part() == botclient.PartLHand {
		v = g.armsValuer()
	}
	if v == nil {
		return stat
	}
	s := botclient.SlotOf(gi.Part())
	base := *w
	base[s] = botclient.Item{}
	switch gi.Part() {
	case botclient.PartFullArmor:
		base[botclient.SlotLegs] = botclient.Item{}
	case botclient.PartLRHand:
		base[botclient.SlotShield] = botclient.Item{}
	}
	with := base
	it.TemplateID, it.BodySlot = tmpl.ID, gi.Part()
	with[s] = it
	if s == botclient.SlotWeapon {
		carried = g.ownShots(tmpl.ID, it, carried)
	}
	shot := g.shotIn(v, &with, carried)
	baseShot := shot
	if s == botclient.SlotWeapon {
		baseShot = charmodel.NoShot
	}
	return v.gain(g.travel(), v.dressed(&with, false, shot), v.dressed(&base, false, baseShot)) + statTieBreak*stat
}

// statFactor is what a StatWeights score counts for in a score: 1 without the
// model, statTieBreak with it.
func (g *Gear) statFactor() float64 {
	if g.valuer() == nil {
		return 1
	}
	return statTieBreak
}

// rawWorn is what the bot wears now as the model sees it, without the scores worn
// uses to pick the earring and ring a new one replaces: the first equipped piece of
// each slot by object id.
func (g *Gear) rawWorn() botclient.Worn {
	var w botclient.Worn
	for _, it := range g.d.World.Inventory.Items {
		w.PutEquipped(it)
	}
	return w
}

// compareSkillRefs orders skill refs by id, then level.
func compareSkillRefs(x, y datapack.SkillRef) int {
	return cmp.Or(cmp.Compare(x.ID, y.ID), cmp.Compare(x.Level, y.Level))
}

// buffRates are EffectRates of the effects on the bot, in skill order.
func (g *Gear) buffRates() []datapack.StatFunc {
	refs := make([]datapack.SkillRef, 0, len(g.d.World.Buffs))
	for id := range g.d.World.Buffs {
		refs = append(refs, datapack.SkillRef{ID: id, Level: g.d.World.BuffLevels[id]})
	}
	slices.SortFunc(refs, compareSkillRefs)
	return g.travel().EffectRates(refs)
}

// passiveFuncs are the stat functions of the passive skills the bot knows
// (masteries, Spellcraft), the set skills left out: the model counts a set's
// skills by what it wears (SetFuncs).
func (g *Gear) passiveFuncs() []datapack.StatFunc {
	m := g.travel()
	ids := make([]int32, 0, len(g.d.World.Skills))
	for id, k := range g.d.World.Skills {
		if k.Passive && !k.Disabled && !m.ArmorSetSkills()[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var funcs []datapack.StatFunc
	for _, id := range ids {
		funcs = append(funcs, m.Skills()[datapack.SkillRef{ID: id, Level: g.d.World.Skills[id].Level}].Funcs...)
	}
	return funcs
}

// wornDyes are the base stat changes of the symbols the bot wears and its class
// uses (HennaInfo active), summed.
func (g *Gear) wornDyes() charmodel.Attrs {
	var a charmodel.Attrs
	for _, w := range g.d.World.Symbols.Worn {
		if h, ok := g.travel().Hennas()[w.SymbolID]; ok && w.Active != 0 {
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

// role is what the model values the bot's gear for (charmodel.Role): a Support
// build with an HP heal of type HEAL it knows and a caster's melee policy (not
// MeleeAlways), the HP a minute the first such heal restores (its power, M. Atk,
// the healSps correction a charged cast adds (skill.HealSpsTable.Calculate), its MP
// and cast time, and the rest): never Restore Life (HEAL_PERCENT), a HOT or an MP
// heal (Recharge), so the Bishop is valued by Greater Battle Heal; any other
// Support build is a tank, which values how long it lasts (tank): a fighter that
// heals, PL with Holy Blessing, still wears its plate and sword; any other build,
// the kills a minute of the first rotation step it knows that it kills with
// (botclient.KillAttack, the spot fit's rule: not Self Heal's HEAL, and not a step
// gated on its own HP, so the sorcerer is valued by Prominence, not by Vampiric
// Touch; #676), else of its melee hits. A heal costs its mpInitialConsume and
// mpConsume as the server charges them (cast/controller.go CanCast); a heal that
// costs no MP is no heal.
func (g *Gear) role() (role charmodel.Role, tank bool) {
	bd, m := g.build(), g.travel()
	known := func(id int32) (datapack.Skill, bool) {
		k, ok := g.d.World.Skills[id]
		if !ok || k.Disabled {
			return datapack.Skill{}, false
		}
		sk, ok := m.Skills()[datapack.SkillRef{ID: id, Level: k.Level}]
		return sk, ok && sk.Power > 0
	}
	if bd.Role == botclient.RoleSupport {
		for _, h := range bd.Kit.Heals {
			if sk, ok := known(h.Skill); ok && !h.MP && sk.Type == "HEAL" && sk.MPInitialConsume+sk.MPConsume > 0 && bd.Kit.Melee != botclient.MeleeAlways {
				t := charmodel.Attack{}.Timed(sk)
				return charmodel.Role{
					Kind: charmodel.Support, RestTime: charmodel.DefaultRestTime, SurvivalFloor: charmodel.DefaultSurvivalFloor,
					HealPower: sk.Power, HealMP: float64(sk.MPInitialConsume + sk.MPConsume), HealHitTime: t.HitTime, HealCoolTime: t.CoolTime, HealReuse: t.Reuse, HealMAtk: true,
					HealStaticHitTime: t.StaticHitTime, HealStaticReuse: t.StaticReuse,
					HealSps: charmodel.SpsCorrection{
						Table: m.HealSps(), Skill: modelskill.ID(h.Skill),
						Level: int(g.d.World.Skills[h.Skill].Level), MagicLevel: sk.MagicLevel,
					},
				}, false
			}
		}
		tank = true
	}
	role = charmodel.Role{Kind: charmodel.Damage, RestTime: charmodel.DefaultRestTime}
	for _, st := range bd.Kit.Rotation {
		if sk, ok := known(st.Skill); ok {
			if a, ok := botclient.KillAttack(st, sk); ok {
				role.Attack = a
				break
			}
		}
	}
	return role, tank
}
