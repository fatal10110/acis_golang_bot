package usemeter

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLastPotionIsMetered takes the last potion of a stack in combat (an
// InventoryUpdate that removes the item): the meter counts the whole stack and
// tells the stay record.
func TestLastPotionIsMetered(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	reg := botclient.NewSpotRegistry([]datapack.Spot{{Maker: "spot", MaximumNPCs: 3}}, 1)
	q := botclient.NewOutcomeQueue()
	cfg := &botclient.BrainConfig{Persona: *r.p, Outcomes: q, Spots: reg}
	o := outcome.New(outcome.Deps{World: r.w, Persona: &cfg.Persona, Cfg: cfg, Spots: spots.New(spots.Deps{World: r.w, Persona: &cfg.Persona, Cfg: cfg})})
	r.m = New(Deps{World: r.w, Persona: r.p, Travel: travelMap(), Outcome: o})
	r.m.hooks = Hooks{}
	o.Arrive(t0)
	r.m.Accrue(t0)
	r.m.Fight()
	r.m.Spent(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: potionStackID, TemplateID: lesserPotion}}}})
	o.End(at(time.Minute))
	if got := r.m.used[lesserPotion]; got != 100 {
		t.Errorf("the meter counts %v potions, want the 100 carried", got)
	}
	select {
	case rec := <-q.Records():
		if rec.Potions != 100 {
			t.Errorf("the record holds %d potions, want 100", rec.Potions)
		}
	default:
		t.Fatal("no record was handed over")
	}
}

// TestTargetsRestockCuresAndDuplicates sets a restocked item's target to the
// row's Max, adds an item two weapons buy once, and adds the cures at
// PvP.CureStock.
func TestTargetsRestockCuresAndDuplicates(t *testing.T) {
	r := newRig(t, fighterClass, func(p *botclient.Persona) {
		p.Shop.Restock = []botclient.Restock{{Item: lesserPotion, Min: 5, Max: 40}}
		p.PvP.CureStock = 6
	})
	r.m.hooks.Shots = func() []Weapon { return []Weapon{sword(nil), sword(nil)} }
	var shots, potions, antidote, bandage, other int
	var potionCount, antidoteCount int32
	for _, s := range r.m.Targets() {
		switch s.Item {
		case soulshotNG:
			shots++
		case lesserPotion:
			potions++
			potionCount = s.Count
		case 1831:
			antidote++
			antidoteCount = s.Count
		case 1833:
			bandage++
		default:
			other++
		}
	}
	if shots != 1 {
		t.Errorf("the shots a second weapon buys are %d targets, want 1", shots)
	}
	if potions != 1 || potionCount != 40 {
		t.Errorf("the restocked potion is %d targets of %d, want 1 of 40 (the row's Max)", potions, potionCount)
	}
	if antidote != 1 || antidoteCount != 6 || bandage != 1 {
		t.Errorf("antidotes %d of %d, bandages %d; want one each, 6 of the antidote", antidote, antidoteCount, bandage)
	}
}
