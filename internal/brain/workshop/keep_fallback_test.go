package workshop

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestUnwantedGearKeepsFallback: under a worn shadow weapon the workshop keeps one of the two
// copies of the sword it replaced and crystallizes the other.
func TestUnwantedGearKeepsFallback(t *testing.T) {
	const shadow int32 = 9106
	r := newRigWith(t, func(dp *datapack.Datapack) {
		dGear(dp)
		it := dp.Items[wsSword]
		it.Stats = datapack.Stats{PAtk: 50}
		dp.Items[wsSword] = it
		it.ID, it.Duration = shadow, 120
		dp.Items[shadow] = it
	})
	r.w.Skills[248] = botclient.KnownSkill{ID: 248, Level: 1}
	r.w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: 1}
	r.cfg.Persona.Gear = botclient.GearPolicy{Equip: true, MaxGrade: 5}
	gi, ok := r.cfg.Travel.Gear()[wsSword]
	if !ok {
		t.Fatal("fixture: the sword is no gear")
	}
	worn := Item{ObjectID: 39, TemplateID: shadow, Count: 1, BodySlot: gi.Part(), Equipped: true}
	kept := Item{ObjectID: 40, TemplateID: wsSword, Count: 1, BodySlot: gi.Part()}
	spare := Item{ObjectID: 41, TemplateID: wsSword, Count: 1, BodySlot: gi.Part()}
	r.w.Apply(botclient.ItemList{Items: []Item{worn, spare, kept}}, t0)
	r.w.Recipes.Dwarven = []int32{wsHelmRcp}
	if !r.ws.unwantedGear(kept) {
		t.Fatal("fixture: with no gear errand the carried sword is kept")
	}
	r.ws.d.Gear = gear.New(gear.Deps{
		World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg,
		Build: func() facts.Build {
			return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Weapons: []string{"SWORD"}}}}}
		},
	})
	if r.ws.unwantedGear(kept) {
		t.Error("the sword kept for the shadow weapon's expiry is unwanted")
	}
	if !r.ws.unwantedGear(spare) {
		t.Error("the spare copy is kept")
	}
	if !r.ws.unwantedGear(Item{TemplateID: wsSword, Count: 1}) {
		t.Error("a warehouse row of the sword is kept")
	}
}
