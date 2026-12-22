package shots

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSourcesClanCrafters holds the clan crafters as a shot source: a clan
// member counts the grades a crafter of its clan makes as sourced (and buys the
// shot of one), none of a grade no crafter makes, and never a beginner's shot.
func TestSourcesClanCrafters(t *testing.T) {
	const clan = 5
	tests := []struct {
		name     string
		grades   []int
		member   bool
		inClan   bool
		sourcedD bool
		buy      int32
	}{
		{name: "a crafter making D", grades: []int{1}, member: true, inClan: true, sourcedD: true, buy: soulshotD},
		{name: "a crafter making no grade", grades: []int{0}, member: true, inClan: true},
		{name: "a crafter making grade 0 sources no beginner's shot", grades: []int{0, 1}, member: true, inClan: true, sourcedD: true, buy: soulshotD},
		{name: "not a clan member", grades: []int{1}, inClan: true},
		{name: "no clan", grades: []int{1}, member: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighterClass, func(p *botclient.Persona) { p.ClanMember = tt.member })
			board := botclient.NewCraftBoard()
			board.Publish(clan, botclient.CrafterEntry{Bot: 9, Name: "smith", ShotGrades: tt.grades})
			r.s.cfg.CraftBoard = board
			if tt.inClan {
				r.w.Clan.ID = clan
			}
			if got := r.s.Sourced(soulshotD); got != tt.sourcedD {
				t.Errorf("Sourced(D soulshot) = %v, want %v", got, tt.sourcedD)
			}
			if r.s.Sourced(soulBeginner) {
				t.Error("Sourced(beginner's soulshot) = true, want never a crafter's")
			}
			if got := r.s.BuyShot(r.s.WeaponOf(swordD)); got != tt.buy {
				t.Errorf("BuyShot(D sword) = %d, want %d", got, tt.buy)
			}
		})
	}
}
