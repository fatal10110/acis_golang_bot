package botclient_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// plLowerLine is the line of a lower spot taken for a party.
const plLowerLine = "party leader: nothing of its levels to take, a lower spot taken"

// psLeaderOf is a level 40 bot leading the party of Abel, of level 40, under a
// lead order naming him, on spots, with its log.
func psLeaderOf(t *testing.T, spots ...datapack.Spot) (*spec, botclient.BrainConfig, *bytes.Buffer) {
	t.Helper()
	cfg := psConfig(t, spots...)
	cfg.Nav = botclient.SplitNav(t)
	log := &bytes.Buffer{}
	s := newSpecLogged(t, cfg, slog.New(slog.NewTextHandler(log, nil)))
	s.enter(me(0, 40, 0))
	s.slot(botclient.CommandLead, "Abel")
	s.feed(plOwn(psAbel(40)))
	return s, cfg, log
}

// Features: spots, party.
//
// A party leader of 40 with the spot of its band past a wall and none of its
// level takes the spot 20 levels under it for its party, not the nearer one 4
// under, and logs which and why.
func TestSpecPartyLowerSpotTaken(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain has no lower spot for a party")
	}
	s, cfg, log := psLeaderOf(t, spotAt("band", farSpotX, 38, 41), spotAt("near4", 400, 34, 36), spotAt("deep", 800, 18, 20))
	s.walksToSpot(800)
	if band, near4, deep := cfg.Spots.Held(0), cfg.Spots.Held(1), cfg.Spots.Held(2); band != 0 || near4 != 0 || deep != 2 {
		t.Fatalf("places held %d, %d and %d, want 0, 0 and 2", band, near4, deep)
	}
	want := plLowerLine + `" spot=deep level=40 lo=40 hi=40 spot_level=20 gap=20 places=2`
	if !strings.Contains(log.String(), want) {
		t.Fatalf("no line %q: %s", want, log)
	}
}

// Features: spots, party.
//
// A solo bot there takes the highest spot under its level window, as before.
func TestSpecPartyLowerSpotNoneForASoloBot(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain has no lower spot for a party")
	}
	cfg := psConfig(t, spotAt("band", farSpotX, 38, 41), spotAt("near4", 400, 34, 36), spotAt("deep", 800, 18, 20))
	cfg.Nav = botclient.SplitNav(t)
	log := &bytes.Buffer{}
	s := newSpecLogged(t, cfg, slog.New(slog.NewTextHandler(log, nil)))
	s.enter(me(0, 40, 0))
	s.walksToSpot(400)
	if near4, deep := cfg.Spots.Held(1), cfg.Spots.Held(2); near4 != 1 || deep != 0 || strings.Contains(log.String(), plLowerLine) {
		t.Fatalf("places held %d and %d, want 1 and 0\n%s", near4, deep, log)
	}
}

// Features: spots, party.
//
// A spot 4 to 17 levels under the party's leader is never its fallback: with no
// other it holds none.
func TestSpecPartyLowerSpotRefusedNear(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain has no lower spot for a party")
	}
	s, cfg, log := psLeaderOf(t, spotAt("band", farSpotX, 38, 41), spotAt("near4", 400, 34, 36), spotAt("near17", 800, 21, 23))
	s.played(3 * time.Minute)
	for i := range 3 {
		if held, beside := cfg.Spots.Held(i), cfg.Spots.Beside(i); held != 0 || beside != 0 {
			t.Fatalf("spot %d held %d, beside %d, want none", i, held, beside)
		}
	}
	if strings.Contains(log.String(), plLowerLine) {
		t.Fatalf("a lower spot taken: %s", log)
	}
}

// Features: spots, party.
//
// The leader keeps its lower spot over the next picks, and leaves it for a spot
// of its levels once one can be taken: here both level up to 42, which the spot
// of level 44 then fits.
func TestSpecPartyLowerSpotKeptThenLeft(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain has no lower spot for a party")
	}
	s, cfg, log := psLeaderOf(t, spotAt("deep", 800, 18, 20), spotAt("later", 1600, 42, 44))
	s.walksToSpot(800)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 800}})
	s.played(3 * time.Minute)
	if deep, later := cfg.Spots.Held(0), cfg.Spots.Held(1); deep != 2 || later != 0 {
		t.Fatalf("places held %d and %d after 3 minutes, want 2 and 0", deep, later)
	}
	if n := strings.Count(log.String(), plLowerLine); n != 1 {
		t.Fatalf("the lower spot said to be taken %d times: %s", n, log)
	}
	s.feed(me(0, 42, 0), plOwn(psAbel(42)))
	for i := 0; i < 180 && cfg.Spots.Held(1) == 0; i++ {
		s.played(time.Second)
	}
	if deep, later := cfg.Spots.Held(0), cfg.Spots.Held(1); deep != 0 || later != 2 {
		t.Fatalf("places held %d and %d at level 42, want 0 and 2", deep, later)
	}
}
