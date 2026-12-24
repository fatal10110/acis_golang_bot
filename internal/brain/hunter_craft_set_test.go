package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestNewAcceptsTheHunterCraftSet: New builds the brain of the hunter at the clan's crafting
// (botclient.HunterCraftPersona) with the clan crafter's and the clan member's values (#1164), as
// a session does (Session), with the crafting and the clan member wired on the town errands'
// warehouse, shop and multisell, and no workshop or recipe project.
func TestNewAcceptsTheHunterCraftSet(t *testing.T) {
	// The crafter's and the member's personas of the live scenarios are this one with the roles'
	// values: the crafter's cycle and invitation, the member option.
	crafter, member := botclient.HunterCraftPersona(), botclient.HunterCraftPersona()
	crafter.Role, crafter.Crafter, crafter.JoinClan = botclient.RoleCrafter, botclient.CrafterPersona().Crafter, botclient.CrafterPersona().JoinClan
	member.ClanMember = true
	for name, persona := range map[string]botclient.Persona{"hunter": botclient.HunterCraftPersona(), "crafter": crafter, "member": member} {
		t.Run(name, func(t *testing.T) {
			cfg := botclient.BrainConfig{Persona: persona}
			if err := Supports(cfg.Persona); err != nil {
				t.Fatalf("Supports = %v, want nil", err)
			}
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
			b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
			if err != nil {
				t.Fatalf("New = %v, want nil", err)
			}
			for place, wired := range map[string]bool{
				"warehouse": peek[*warehouse.Warehouse](b, "warehouse") != nil,
				"shop":      peek[*shop.Shop](b, "shop") != nil,
				"multisell": peek[*multisell.Multisell](b, "multisell") != nil,
				"crafting":  peek[*crafting.Crafting](b, "crafting") != nil,
				"clan":      peek[*clan.Clan](b, "clan") != nil,
			} {
				if !wired {
					t.Errorf("the %s feature is not wired", place)
				}
			}
			if h := peek[*crafting.Crafting](b, "crafting").Hooks(); h == nil || h.ShotGrades == nil {
				t.Error("the crafting's shot grades are not set: the crafter would publish none to the board")
			}
			if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
				t.Errorf("Session = %v, %v, want a brain", sb, err)
			}
		})
	}
}
