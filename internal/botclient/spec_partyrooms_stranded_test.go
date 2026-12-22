package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// pmStranded builds a support bot of level 20 whose registry holds only a
// level 70 to 75 spot: it finds no spot to farm and is stranded. Nothing
// holds it back from volunteering, so it may volunteer from its first wake,
// before the spot rule found out it is stranded (#1335).
func pmStranded(t *testing.T, listEvery time.Duration) *spec {
	t.Helper()
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	cfg.Persona.Role = botclient.RoleSupport
	cfg.Persona.Rooms = botclient.RoomPolicy{Join: true, ListEvery: listEvery, Wait: time.Minute, Retry: 2 * time.Minute}
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "high", MinLevel: 70, MaxLevel: 75, MaximumNPCs: 3}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	return s
}

// Features: partyrooms.
//
// A bot stranded from its first wake, which no claim holds back, lists the
// rooms within seconds, not a random part of ListEvery later (#1335).
func TestSpecPartyRoomStrandedFromFirstWakeListsAtOnce(t *testing.T) {
	s := pmStranded(t, 10*time.Minute)
	first := s.wantRoom(time.Minute, "rooms", "list")
	if d := first.At.Sub(specStart); d > 10*time.Second {
		t.Errorf("the stranded bot listed %s in, want within seconds", d)
	}
}

// Features: partyrooms.
//
// A stranded bot lists at once only the first time: ListEvery to half as much
// again bounds its next list, which it does not bring forward at each wake.
func TestSpecPartyRoomStrandedListsOnItsCadenceAfterwards(t *testing.T) {
	s := pmStranded(t, 30*time.Second)
	first := s.wantRoom(time.Minute, "rooms", "list")
	if d := first.At.Sub(specStart); d > 10*time.Second {
		t.Errorf("the stranded bot listed %s in, want within seconds", d)
	}
	// The server does not answer: the bot leaves the waiting list.
	s.wantRoom(10*time.Second, "rooms", "exit")
	second := s.wantRoom(2*time.Minute, "rooms", "list")
	if d := second.At.Sub(first.At); d < 30*time.Second || d > 46*time.Second {
		t.Errorf("the second list came %s after the first, want 30 s to 45 s", d)
	}
}
