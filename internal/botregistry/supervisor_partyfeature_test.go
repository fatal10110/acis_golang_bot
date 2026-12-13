package botregistry

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A bot whose persona plays no party (Status.PartyOff) is no candidate of the
// organizer, is out of the free pool and is refused by a hand-formed party
// with the named error.
func TestSupervisorPartyFeatureOff(t *testing.T) {
	c := partyCandidate("a", "farmer", botclient.Status{PartyOff: true}, &partyLink{})
	if c.PlaysParty {
		t.Error("a persona without the party plays in one")
	}
	h, _, f := partyRig(t, farmerBot("Farm"), supportBot("Heal"), farmerBot("Solo"))
	f["hz3"].set(func(s *botclient.Status) { s.PartyOff = true })
	ctx := t.Context()
	ps, err := h.sup.Parties(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range ps.Free {
		if b.Account == "hz3" {
			t.Errorf("free pool %+v holds the bot without the party", ps.Free)
		}
	}
	for _, members := range [][2]string{{"hz1", "hz3"}, {"hz3", "hz2"}} {
		for _, pin := range []bool{false, true} {
			_, err := h.sup.FormParty(ctx, members[0], []string{members[1]}, pin)
			if !errors.Is(err, botclient.ErrNoPartyFeature) || !errors.Is(err, ErrPartyRefused) {
				t.Errorf("FormParty(%s, %s, pin %v) = %v, want the refusal", members[0], members[1], pin, err)
			}
		}
	}
	h.partyPass(t)
	wantHanded(t, "a pass", f["hz3"])
}
