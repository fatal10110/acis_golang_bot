package project

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// Inspection is the open project as an inspection shows it (inspect's Hooks.Project); false for a bot
// with none. While the option is off it is the bare project: no scroll, no materials. Off: none.
func (p *Project) Inspection() (botclient.ProjectInspection, bool) {
	if !p.on() {
		return botclient.ProjectInspection{}, false
	}
	o := p.d.Book.Open()
	if o.Recipe == 0 {
		return botclient.ProjectInspection{}, false
	}
	in := botclient.ProjectInspection{Recipe: o.Recipe, Product: o.Product, Age: o.Played, MaxAge: p.d.Persona.Project.MaxAge}
	if !p.On() {
		return in, true
	}
	in.Scroll = p.Scroll()
	inv, stock := rowCounts(p.carriedStock()), rowCounts(p.stored())
	in.Complete = p.covers(inv, stock)
	need, ok := craftplan.Shortfall(p.input(inv, stock), craftplan.DefaultConfig(), o.Recipe, 1)
	if !ok {
		return in, true
	}
	uses := map[int32]int64{}
	if in.Scroll != 0 {
		uses[in.Scroll] = 1
	}
	for _, g := range slices.Concat(need.Takes, need.Lacks) {
		uses[g.ItemID] += int64(g.Count)
	}
	for _, id := range slices.Sorted(maps.Keys(uses)) {
		in.Materials = append(in.Materials, botclient.ProjectMaterial{TemplateID: id, Need: uses[id], Stock: inv[id] + stock[id]})
	}
	return in, true
}
