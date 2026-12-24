package gear

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// What the recipe project reads down into gear that was unexported (docs/new-brain/project.md).

// ProjectBeats reports whether gear template product beats what the bot wears (the project's
// projectBeats): at its grade or, in the grade jump's window (nextGrade), at the next one as
// jumpGoal plans it. A bot that does not equip, or a template that is no gear piece, is none.
// Off: false.
func (g *Gear) ProjectBeats(product int32) bool {
	if !g.on() || !g.d.Persona.Gear.Equip {
		return false
	}
	if _, ok := g.gearItem(product); !ok {
		return false
	}
	w := g.worn()
	if g.beats(product, &w) {
		return true
	}
	if _, ok := g.nextGrade(); !ok {
		return false
	}
	g.ahead = true
	defer func() { g.ahead = false }()
	return g.beats(product, &w)
}

// SlotOfTemplate is the gear slot template id fills, and whether the travel map knows it as
// a wearable. Off: no slot, false.
func (g *Gear) SlotOfTemplate(id int32) (botclient.GearSlot, bool) {
	if !g.on() {
		return botclient.SlotNone, false
	}
	gi, ok := g.gearItem(id)
	if !ok {
		return botclient.SlotNone, false
	}
	return slotOf(gi.Part()), true
}
