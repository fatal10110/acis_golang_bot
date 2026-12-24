package store

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// ValuableRows are the released valuables' rows of the opening (docs/valuables/release.md
// "Valuables budget (D34)"; Hooks.ValuableRows): by score, each candidate of a released entry the
// bot carries at the entry's floor, a row's units at most ceil(left / floor) of the valuables budget
// left, the listed value then taken off left and off room; at most MaxRows, none once left is spent.
// Off: none.
func (ss *Sessions) ValuableRows(candidates []botclient.StoreItem, room *int64) []Row {
	if !ss.on() {
		return nil
	}
	s := ss.s
	if !s.d.Persona.Valuables.Enabled || s.d.Cfg.Travel == nil || ss.r.ByScore == nil || ss.r.ValuableFloor == nil {
		return nil
	}
	left := s.valuablesLeft()
	var rows []Row
	keep := func(e *botclient.ValuableEntry) bool { return e.Released() && e.Carried() > 0 }
	for _, k := range ss.r.ByScore(keep) {
		floor := ss.r.ValuableFloor(k)
		for _, c := range candidates {
			if left <= 0 || len(rows) >= s.d.Persona.Store.MaxRows {
				return rows
			}
			it, ok := s.d.World.Inventory.Items[c.ObjectID]
			if !ok || it.TemplateID != k.Template() || it.Enchant != k.Enchant() || !s.released(it) || floor <= 0 {
				continue
			}
			n := min(int64(c.Count), ceilDiv(left, floor), *room/floor)
			if n < 1 {
				continue
			}
			rows = append(rows, Row{Object: c.ObjectID, Count: int32(n), Price: int32(floor)})
			left -= n * floor
			*room -= n * floor
		}
	}
	return rows
}

// ceilDiv is a divided by b, rounded up, for positive b.
func ceilDiv(a, b int64) int64 { return (a + b - 1) / b }

// ValuablesSold tells the valuables budget what the valuable rows of a closed store sold (Hooks.
// ValuablesSold): adena of them in rows rows, each of which counts one store sale in the metrics,
// none when the sales brought no adena. add is the valuables' AddSold. Off: nothing.
func (ss *Sessions) ValuablesSold(adena int64, rows int) {
	if !ss.on() || ss.r.AddSold == nil {
		return
	}
	ss.r.AddSold(adena)
	for ; adena > 0 && rows > 0; rows-- {
		ss.s.d.Metrics.ValuablesSold(botmetrics.ViaStore)
	}
}
