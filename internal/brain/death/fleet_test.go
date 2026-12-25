package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDiedFleetRecord holds what the bot's own death writes into the fleet's
// record of the spot it holds (#1564): a death to a monster, and none to a
// player (the GM's included), to nothing that attacked the bot, one the bot
// entered the world with or one at no spot.
func TestDiedFleetRecord(t *testing.T) {
	for _, tt := range []struct {
		name   string
		hold   bool
		set    func(r *rig)
		deaths int
	}{
		{"a monster's", true, func(r *rig) { r.monster(wolfID, wolfNPC, 30, at(-time.Second)) }, 1},
		{"a monster's and a player's hit: the player killed it", true, func(r *rig) {
			r.monster(wolfID, wolfNPC, 30, at(-time.Second))
			r.w.Apply(botclient.CharInfo{ObjectID: foeID, Name: "GM", Pos: botclient.Point{X: 20}}, t0)
			r.w.Apply(botclient.Attack{AttackerID: foeID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 10}}}, at(-time.Second))
		}, 0},
		{"nothing attacked it (a fall, the water, a GM's admin kill)", true, func(*rig) {}, 0},
		{"at no spot", false, func(r *rig) { r.monster(wolfID, wolfNPC, 30, at(-time.Second)) }, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			reg := botclient.NewSpotRegistry([]datapack.Spot{{Maker: "azit", MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
			r.cfg.Spots = reg
			r.spots = spots.New(spots.Deps{World: r.w, Persona: r.persona, Cfg: r.cfg, Build: r.build})
			r.rebuild()
			r.settle()
			if tt.hold {
				reg.ClaimN([]int{0}, 1)
				r.spots.TakeHunt(0, botclient.Point{}, 1)
			}
			tt.set(r)
			r.die(t0)
			if got := reg.FleetBar(&reg.Spots()[0], 20, false, at(time.Second)).Deaths; got != tt.deaths {
				t.Errorf("%d deaths in the record, want %d", got, tt.deaths)
			}
		})
	}
	t.Run("a death the bot entered the world with", func(t *testing.T) {
		r := newRig(t)
		reg := botclient.NewSpotRegistry([]datapack.Spot{{Maker: "azit", MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
		r.cfg.Spots = reg
		r.spots = spots.New(spots.Deps{World: r.w, Persona: r.persona, Cfg: r.cfg, Build: r.build})
		r.rebuild()
		reg.ClaimN([]int{0}, 1)
		r.spots.TakeHunt(0, botclient.Point{}, 1)
		r.monster(wolfID, wolfNPC, 30, at(-time.Second))
		r.die(t0) // before settle: the Die is the entry's
		if got := reg.FleetBar(&reg.Spots()[0], 20, false, at(time.Second)).Deaths; got != 0 {
			t.Errorf("%d deaths in the record, want none for an entered-dead bot", got)
		}
	})
}
