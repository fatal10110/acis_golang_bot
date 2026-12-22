package servitor

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Model is the servitor the spot model counts as the bot's second attacker
// (docs/servitors.md section 3, "TimeToKill"): one the bot has out or can
// summon. While one is out and alive, its template's stats with the live P.Atk,
// P.Def, attack speed and max HP of its PetInfo; else, while the bot can summon
// one (Ready), the template its summon skill level names (npcId). A dead or
// expired servitor counts through Ready: the bot re-summons it out of combat
// after its PetDelete, a wait of seconds that does not matter for spot choice,
// so the spot it holds does not flip on each death (section 3: only two deaths
// within ServitorDeathWindow make a spot too hard). Not ok with neither,
// without a travel map or when the template is not a servitor's: the bot then
// counts itself alone, as before servitors. The spots' margin (SpotMargin)
// widens by the same condition. Off: not ok.
func (s *Servitor) Model() (charmodel.Profile, bool) {
	if s == nil || s.travel == nil {
		return charmodel.Profile{}, false
	}
	servitors := s.travel.Servitors()
	if v := view.LiveServitor(s.w); v != nil {
		if n, ok := servitors[v.TemplateID]; ok {
			return charmodel.Servitor(n, charmodel.ServitorLive{
				MaxHP: float64(v.MaxHP), PAtk: float64(v.PAtk), PDef: float64(v.PDef), PAtkSpd: float64(v.PAtkSpd),
			}), true
		}
	}
	if s.ready == (datapack.SkillRef{}) {
		return charmodel.Profile{}, false
	}
	n, ok := servitors[s.travel.Skills()[s.ready].NPCID]
	if !ok {
		return charmodel.Profile{}, false
	}
	return charmodel.Servitor(n, charmodel.ServitorLive{}), true
}
