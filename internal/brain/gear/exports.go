package gear

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the features after gear read down into it (docs/new-brain/gear.md, "What the
// later lanes read"): enchant ranks by PieceScore, multisell weighs a shadow weapon by
// BeatsAs, PieceScore and ShotValues, and the dyes value a draw by the model's dyes and
// DyeGain. Each is the unexported function of the same name, with the gear item and the
// worn set the caller already holds.

// PieceScore is the score of carried item it, gear gi, worn in its slot over w: with the
// model, the value it adds over its slot left empty (a two-handed weapon's with no
// shield, a full armor's with no legs), a complete set's skills left out (SetBonus
// counts them), as a fraction of the value of what the bot wears now, its StatWeights
// score breaking ties; without, the StatWeights score of the class entry, enchant
// counted. Off: 0.
func (g *Gear) PieceScore(w *Worn, gi *botclient.GearItem, it Item) float64 {
	if !g.on() || w == nil || gi == nil {
		return 0
	}
	return g.pieceScore(w, gi, it)
}

// BeatsAs is Beats for item it weighed as gear gi over w, armor valued by the model the
// bot wears its armor with (the spot's): a shadow weapon's weighing (multisell's
// shadowWears). A worn shadow weapon is a rental: in the weapon slot it weighs as the
// permanent weapon it replaced (KeptWeapon). carried counts the shots the bot carries
// towards keeping a weapon charged. Off: false.
func (g *Gear) BeatsAs(it Item, gi botclient.GearItem, w *Worn, carried bool) bool {
	if !g.on() || w == nil {
		return false
	}
	return g.beatsAsBy(g.setValuer(), it, gi, w, carried)
}

// ShotValues are the values the beats compare for weapon template id against the worn
// one cur (their scores gs and cs, the gain the weapon adds and the value of what is
// worn), the shot factor applied when only one of the two can be kept charged
// (Shots.Backed), the values as they are otherwise. Off: gain and value as they are.
func (g *Gear) ShotValues(id, cur int32, gs, cs, gain, value float64, carried bool) (float64, float64) {
	if !g.on() {
		return gain, value
	}
	return g.shotValues(id, cur, gs, cs, gain, value, carried, carried)
}

// ModelDyes are the dye stats the gear model values the bot with (the symbols it wears
// now), and false where the model cannot value gear (no travel map, class or reference
// monster). Off: none, false.
func (g *Gear) ModelDyes() (charmodel.Attrs, bool) {
	if !g.on() {
		return charmodel.Attrs{}, false
	}
	v := g.valuer()
	if v == nil {
		return charmodel.Attrs{}, false
	}
	return v.build.Dyes, true
}

// DyeGain is the value symbol h adds to the dyes cur the bot wears, with its raw worn
// set and the shot it keeps its weapon charged with (the model's delta, the PvP value
// blended in by the policy's weight): what the dyes' draw ranks symbols by. false where
// the model cannot value gear. Off: 0, false.
func (g *Gear) DyeGain(cur charmodel.Attrs, h datapack.Henna) (float64, bool) {
	if !g.on() || g.travel() == nil {
		return 0, false
	}
	v := g.valuer()
	if v == nil {
		return 0, false
	}
	w := g.rawWorn()
	shot := g.shotIn(v, &w, true)
	return v.delta(g.travel(), outfit{w: &w, sets: true, dyes: addDye(cur, h), shot: shot}, outfit{w: &w, sets: true, dyes: cur, shot: shot}), true
}
