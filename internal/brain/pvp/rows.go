package pvp

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// PvPRows is the engage estimate's PvP row table at the bot's level (rowTable),
// built again when its level changes. Playerhunting's engage estimate and the
// gear model's PvP side read it. Off, or without a travel map: empty.
func (p *Pvp) PvPRows() charmodel.RowTable {
	if p == nil {
		return charmodel.RowTable{}
	}
	level := max(int(p.w.Self.Level), 1)
	if p.rows == nil || p.rowsLevel != level {
		p.rows, p.rowsLevel = rowTable(p.travel(), shippedKits, level), level
	}
	return p.rows
}

// shippedKits are the kit tables whose PvP rows the row table reads.
var shippedKits = []map[int32]botclient.ClassKit{botclient.LineKits, botclient.ProfessionKits}

// tableSteps is steps with the gates their rows leave to the skill table
// (Step.FromTable).
func tableSteps(steps []botclient.Step) []botclient.Step {
	out := make([]botclient.Step, len(steps))
	for i, st := range steps {
		out[i] = st.FromTable()
	}
	return out
}

// rowTable is the PvP row table of kits at character level (docs/pvp/model.md
// "Row table"): per class with a row of its own (charmodel.OwnRow: a base class,
// a first profession, the 24 second professions of docs/pvp/rows-second.md)
// whose PvP row ships (ClassKit.PvP: the fighter rows from X7, the mystic rows
// from X8), the steps it plays against a player (pvpSteps) of RoleNone or
// RoleDamage from level on, filtered to damage, DOT and control skills, each at
// the highest skill level its class tree grants by level, Vs copied; a scout
// row's bow steps go to its bow branch, its other weapon steps to its dagger
// branch, the rest to both; a bow-paired second row (TH-HK, PW-SR, AW-PR,
// charmodel.ClassRow) keeps the steps of its own side only: the archer row its
// bow and unweaponed steps, the dagger row its other steps. Empty without a
// travel map.
func rowTable(m *botclient.TravelMap, kits []map[int32]botclient.ClassKit, level int) charmodel.RowTable {
	t := charmodel.RowTable{}
	if m == nil {
		return t
	}
	for _, table := range kits {
		for _, class := range slices.Sorted(maps.Keys(table)) {
			kit := table[class]
			own, ok := charmodel.OwnRow(class)
			if len(kit.PvP) == 0 || !ok {
				continue
			}
			row, _ := charmodel.ClassRow(class, false)
			bow, _ := charmodel.ClassRow(class, true)
			for _, st := range pvpSteps(tableSteps(kit.PvP), tableSteps(kit.Rotation)) {
				ref, ok := m.RefStep(class, st, level)
				if !ok {
					continue
				}
				rows := []charmodel.Row{row}
				switch {
				case bow == row:
				case slices.Contains(st.Weapons, "BOW"):
					rows = []charmodel.Row{bow}
				case len(st.Weapons) == 0:
					rows = append(rows, bow)
				}
				for _, r := range rows {
					if r.ID == own.ID {
						t[r] = append(t[r], ref)
					}
				}
			}
		}
	}
	return t
}
