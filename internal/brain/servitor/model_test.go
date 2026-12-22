package servitor

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestModel checks the servitor the model counts: the live one's template with
// its PetInfo numbers, else the template the summon the bot can cast names (also
// for a dead one); none without either, with a dead servitor and no summon, an
// unknown template or no travel map.
func TestModel(t *testing.T) {
	live := charmodel.Servitor(kaiCat, charmodel.ServitorLive{MaxHP: 1100, PAtk: 260, PDef: 210, PAtkSpd: 300})
	tmpl := charmodel.Servitor(kaiCat, charmodel.ServitorLive{})
	kai := datapack.SkillRef{ID: skillSummonKai, Level: 1}
	out := func(r *rig) *botclient.Servitor {
		info := kaiInfo(1100)
		info.MaxHP, info.PAtk, info.PDef, info.PAtkSpd = 1100, 260, 210, 300
		return r.out(info)
	}
	tests := []struct {
		name string
		set  func(r *rig)
		want charmodel.Profile
		ok   bool
	}{
		{"none", func(*rig) {}, charmodel.Profile{}, false},
		{"out", func(r *rig) { out(r) }, live, true},
		{"out and summonable: the live one", func(r *rig) { out(r); r.s.ready = kai }, live, true},
		{"summonable", func(r *rig) { r.s.ready = kai }, tmpl, true},
		{"dead", func(r *rig) { out(r).Dead = true }, charmodel.Profile{}, false},
		{"dead, summonable: the template", func(r *rig) { out(r).Dead = true; r.s.ready = kai }, tmpl, true},
		{"out with an unknown template", func(r *rig) { out(r).TemplateID = 14999 }, charmodel.Profile{}, false},
		{"summonable, a skill naming no servitor", func(r *rig) { r.s.ready = datapack.SkillRef{ID: windStrike, Level: 1} }, charmodel.Profile{}, false},
		{"out, no travel map", func(r *rig) { out(r); r.s.travel = nil }, charmodel.Profile{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, summonerKit, true)
			tt.set(r)
			got, ok := r.s.Model()
			if ok != tt.ok || got != tt.want {
				t.Fatalf("Model = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
