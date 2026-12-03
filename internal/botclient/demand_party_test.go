package botclient

import (
	"testing"
	"time"
)

// TestDemandPartySpot checks a demand party's leader (DH5): with the hunt
// on its lead it claims the hunt's spot below its members' band, and keeps
// it past spotRetry although it outlevels it and the band misfits it; with
// the lead's hunt gone the same spot is re-picked, and a lead with no hunt
// claims the band's spot.
func TestDemandPartySpot(t *testing.T) {
	band, low := testSpot("band", 1000, 0, 32, 35, 9), testSpot("low", 3000, 0, 22, 24, 9)
	hunt := Command{Kind: CommandLead, Arg: "Abel Beth Cole", Hunt: &PartyHunt{NPC: 20001, Level: 24, Spot: "low"}}
	t.Run("hunt spot held", func(t *testing.T) {
		b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34)}, band, low)
		b.setPartySlot(hunt)
		b.pickSpot(at(time.Second))
		v := &b.spot
		if !v.held || v.idx != 1 {
			t.Fatalf("spot %+v: want the hunt's spot claimed", v)
		}
		later := at(spotRetry + time.Minute)
		if !b.outleveled() || !b.misfit() || b.repicks(later) {
			t.Fatalf("outleveled %v misfit %v repicks %v past spotRetry, want the hunt's spot kept", b.outleveled(), b.misfit(), b.repicks(later))
		}
		b.ruleSpot(later)
		if !v.held || v.idx != 1 {
			t.Fatalf("spot %+v after the rule past spotRetry: want the hunt's spot kept", v)
		}
		b.setPartySlot(lead("Abel Beth Cole"))
		if !b.repicks(later) {
			t.Fatal("no re-pick with the hunt gone")
		}
	})
	t.Run("no hunt", func(t *testing.T) {
		b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34)}, band, low)
		b.pickSpot(at(time.Second))
		if v := &b.spot; !v.held || v.idx != 0 {
			t.Fatalf("spot %+v: want the band's spot", v)
		}
	})
	t.Run("moves to the hunt's spot", func(t *testing.T) {
		b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34)}, band, low)
		spotAt(b, 0, false, 2)
		b.setPartySlot(hunt)
		now := at(time.Second)
		if !b.repicks(now) {
			t.Fatal("no re-pick off the hunt's spot")
		}
		b.pickSpot(now)
		if v := &b.spot; !v.held || v.idx != 1 {
			t.Fatalf("spot %+v: want the hunt's spot claimed", v)
		}
		wantCounts(t, b, "moved", 0, 0, 0)
	})
	t.Run("hunt only on a lead", func(t *testing.T) {
		if c := (Command{Kind: CommandJoin, Arg: "Abel", Hunt: hunt.Hunt}); c.valid() {
			t.Fatal("a join with a hunt is valid")
		}
		if !hunt.valid() {
			t.Fatal("a lead with a hunt is invalid")
		}
	})
}
