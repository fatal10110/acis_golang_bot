package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// pfFareWait is the bound of a fare call a debt, partyfare.go's fareWait, written out as the specs state it.
const pfFareWait = 2 * time.Minute

// pfLeaderUnseen is pfLeader with Abel in its party window and nowhere else: not in sight, and no
// report of where it stands.
func pfLeaderUnseen(t *testing.T, claims *botclient.PartyClaims, adena int32, start time.Time) *logged {
	t.Helper()
	cfg := specConfig()
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("low", 1000, 3, 6), spotAt("far", farSpotX, 18, 22)}, 1)
	cfg.Nav, cfg.Travel = botclient.SplitNav(t), botclient.FixtureTravelMap()
	l := newLogged(t, cfg)
	l.now = start
	l.enter(me(0, hunterLevel, 0), itemGained(adenaObj, adenaID, adena))
	l.slot(botclient.CommandLead, "Abel")
	l.feed(plOwn(psAbel(20)))
	return l
}

// Features: party, trade, trip, spots, fares.
//
// A leader that is its own fare giver (it holds the adena, as it usually does) and that neither
// sees the member nor has a report of where it stands holds no turn for good (#1484): the call is
// bounded by fareWait a debt, as it is when another bot gives, and ends as every failed call does,
// with the give-up of its post and the far walk. It sends no trade request before it knows where
// the member is.
func TestSpecPartyFareGiverUnseenReceiver(t *testing.T) {
	claims := botclient.NewPartyClaims()
	claims.Carry("Abel", true, 0)
	l := pfLeaderUnseen(t, claims, 5000, specStart)

	fs := l.plPlay(pfFareWait + 30*time.Second)
	if n := l.count("party fare: calling a carried member's fare"); n != 1 {
		t.Fatalf("%d calls, want one", n)
	}
	if n := l.count("party fare: handing a carried member its fare"); n != 1 {
		t.Fatalf("%d hand-overs taken, want the leader taking its own call's debt once", n)
	}
	if got, want := l.gaveUps("fare"), []string{"post/timeout"}; !slices.Equal(got, want) {
		t.Fatalf("give-ups %v, want %v", got, want)
	}
	if far := l.records("party fare: no bot of the party pays the fare, far walk"); len(far) != 1 {
		t.Fatalf("%d far walks, want 1", len(far))
	}
	if n := fs.count(botwire.ClientTradeRequest{ObjectID: psAbelID}); n != 0 {
		t.Fatalf("%d trade requests to a member it never located, want none", n)
	}
	if _, ok := claims.Fare("Abel"); ok {
		t.Fatal("the failed call is kept")
	}
}

// Features: party, trade, trip, spots, fares.
//
// The same holds when the party window reports where the member stands, the leader reaches that place
// and the member is still out of sight: no hold of the turn for good (#1484), no trade request.
func TestSpecPartyFareGiverUnseenAtReportedPlace(t *testing.T) {
	claims := botclient.NewPartyClaims()
	claims.Carry("Abel", true, 0)
	l := pfLeaderUnseen(t, claims, 5000, specStart)
	l.feed(psReport(psAbelID, 0))

	fs := l.plPlay(pfFareWait + 30*time.Second)
	if got, want := l.gaveUps("fare"), []string{"post/timeout"}; !slices.Equal(got, want) {
		t.Fatalf("give-ups %v, want %v", got, want)
	}
	if n := fs.count(botwire.ClientTradeRequest{ObjectID: psAbelID}); n != 0 {
		t.Fatalf("%d trade requests to a member out of sight, want none", n)
	}
}
