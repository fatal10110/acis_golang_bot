package gear

import (
	"maps"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// pvpSide is the PvP side of the gear model's comparisons (docs/pvp/model.md
// "Blend"): the persona's weight, the mix rows it was made for and their shares
// with their reference opponents (the class template at the bot's level), the
// PvP row table, and the PvP value of what the bot wears now (norm) and of each
// arrangement asked for. version and tier are the mix table's version and the
// bot's profession tier it was last checked at.
type pvpSide struct {
	weight  float64
	version uint64
	tier    int
	rows    map[pvp.MixRow]int
	mix     []charmodel.Share
	table   charmodel.RowTable
	norm    float64
	values  map[valueKey]float64
}

// classTier is class id's profession tier: 0 for a base class, 1 to 3 for the
// first to third profession, the depth of its parent chain (the profession table,
// datapack.ClassParent). An id the table does not hold is 0. It is the pvp
// package's, which keeps its own unexported.
func classTier(id int32) int {
	tier := 0
	for {
		parent, ok := datapack.ClassParent(id)
		if !ok || parent < 0 {
			return tier
		}
		tier++
		id = parent
	}
}

// pvpSide keeps v's PvP side: none while PvPPolicy.GearWeight is 0 (or the pvp
// package is off, which has no mix to weigh); made again when the mix rows change
// (Pvp.MixRows). The rows are read again only when the mix table's version or the
// bot's profession tier (the rows with nobody seen) moved since the last check, so
// an own event that bumps the world's generation costs no more than with no PvP
// side (#494). A player seen in a CharInfo reaches the PvP side at the next event
// that does.
func (g *Gear) pvpSide(m *botclient.TravelMap, v *gearModel) {
	weight := g.d.Persona.PvP.GearWeight
	if weight <= 0 || g.d.Pvp == nil {
		v.pvp = nil
		return
	}
	version := g.d.Pvp.MixVersion()
	tier := classTier(g.d.World.Self.ClassID)
	if p := v.pvp; p != nil && p.weight == weight && p.version == version && p.tier == tier {
		return
	}
	rows := g.d.Pvp.MixRows()
	if p := v.pvp; p != nil && p.weight == weight && maps.Equal(p.rows, rows) {
		p.version, p.tier = version, tier
		return
	}
	p := &pvpSide{weight: weight, version: version, tier: tier, rows: rows, mix: g.d.Pvp.MixShares(rows, v.build.Level), table: g.d.Pvp.PvPRows(), values: make(map[valueKey]float64)}
	v.pvp = p
	now := g.rawWorn()
	p.norm = v.pvpValue(m, v.dressed(&now, true, charmodel.NoShot))
}

// pvpValue is PvP value (charmodel.PvPValue) of outfit o over v's mix, cached like
// value.
func (v *gearModel) pvpValue(m *botclient.TravelMap, o outfit) float64 {
	p := v.pvp
	k := o.key()
	if x, ok := p.values[k]; ok {
		return x
	}
	x := charmodel.PvPValue(v.fighter(m, o), p.mix, p.table)
	p.values[k] = x
	return x
}

// fighter is the bot as a PvP fighter wearing outfit o: its calibrated profile, CP,
// CON, MEN and the vulnerabilities and PvP bonuses of what it wears (a complete
// set's skills counted when o.sets is set), its class's row by the weapon (a bow
// makes a scout an archer), and o's shot.
func (v *gearModel) fighter(m *botclient.TravelMap, o outfit) charmodel.Fighter {
	f := charmodel.ModelFighter(v.buildOf(m, o.w, o.sets, o.dyes))
	f.Profile = v.calib.Apply(f.Profile)
	f.Shot = o.shot
	_, bow := m.ArrowsOf(o.w[slotWeapon].TemplateID)
	f.Row, _ = charmodel.ClassRow(v.in.key.Class, bow)
	return f
}

// delta is what outfit o2 adds over o1, in value's unit: the value difference,
// blended with the PvP value difference by PvPPolicy.GearWeight while it is above 0
// (charmodel.Blend, the value of what the bot wears now the norm).
func (v *gearModel) delta(m *botclient.TravelMap, o2, o1 outfit) float64 {
	dv := v.value(m, o2) - v.value(m, o1)
	p := v.pvp
	if p == nil {
		return dv
	}
	dp := v.pvpValue(m, o2) - v.pvpValue(m, o1)
	return charmodel.Blend(v.norm, dv, p.norm, dp, p.weight)
}
