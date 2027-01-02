package shop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// TestDueWantsSalesCat: the Sales Cat (31075) has no spawn, so what only its lists name makes no
// visit due, affordable or sold along with junk (#1640): a want no spawned merchant sells is left
// out, and a rider does not go on a visit such a want alone would make.
func TestDueWantsSalesCat(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Project.Share = 50 })
	r.provider("project", 12, want(needs.TierProject, crystalD, 5))
	r.provider("party", 9, needs.Want{Row: needs.Row{Item: lesser, Count: 2}, Tier: needs.TierSupplies, Rider: true})
	r.bag(adena(100000), stack(soe, 2))
	for _, anyAdena := range []bool{false, true} {
		if got := r.s.ShopWants(anyAdena); got != nil {
			t.Errorf("anyAdena %v: ShopWants = %v, want none: only an unspawned list sells the crystal", anyAdena, got)
		}
	}
	r.bag(adena(100000))
	for _, anyAdena := range []bool{false, true} {
		if got, w := r.s.ShopWants(anyAdena), []botwire.BuyRow{row(soe, 2), row(lesser, 2)}; !slices.Equal(got, w) {
			t.Errorf("anyAdena %v: ShopWants = %v, want %v, without the crystal", anyAdena, got, w)
		}
	}
}

// TestDueWantsMerchantInSight: a live merchant in sight that lists an item is its seller, spawn or
// not, as the visit goes to it: the want is due while it is there.
func TestDueWantsMerchantInSight(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Project.Share = 50; p.Supply.Escapes = 0 })
	r.provider("project", 12, want(needs.TierProject, crystalD, 5))
	r.bag(adena(100000))
	seller := int32(0)
	for id, lists := range r.tm.Shops() {
		if anySells(lists, []int32{crystalD}) {
			seller = id
		}
	}
	npc := &botclient.Object{Kind: botclient.KindNPC, NPCID: seller}
	r.s.d.World.Objects[900] = npc
	if got := ids(r.s.DueWants(false)); !slices.Equal(got, []int32{crystalD}) {
		t.Errorf("DueWants with the seller in sight = %v, want the crystal", got)
	}
	npc.Dead = true
	if got := r.s.DueWants(false); got != nil {
		t.Errorf("DueWants with the seller dead = %v, want none", got)
	}
}

// TestDueWantsNoTravelMap: with no travel map nothing says who sells an item, so a want is due
// as before when the adena does not matter.
func TestDueWantsNoTravelMap(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
	r.provider("project", 12, want(needs.TierProject, crystalD, 5))
	r.s.d.Travel = nil
	if got := ids(r.s.DueWants(true)); !slices.Equal(got, []int32{crystalD}) {
		t.Errorf("DueWants = %v, want the crystal", got)
	}
}
