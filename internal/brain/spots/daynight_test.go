package spots

import (
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// halfSpots is a day maker at (2500, 2000) and its night twin, then a spot the
// day and night leave alone, farther off.
func halfSpots() *botclient.SpotRegistry {
	day, night := farmSpot("day", 2500, 18, 22), farmSpot("night", 2500, 18, 22)
	day.Half, night.Half = datapack.DayOnly, datapack.NightOnly
	return botclient.NewSpotRegistry([]datapack.Spot{day, night, farmSpot("always", 5000, 18, 22)}, 5)
}

// clocked is a bot of level 20 and object id id at (1000, 2000) of the split
// navigation whose CharSelected gave self's game time at t0.
func clocked(t *testing.T, reg *botclient.SpotRegistry, self botclient.Self) *Spots {
	t.Helper()
	n := splitNav(t)
	w, _ := botclient.NewWorld(self, t0)
	w.SetGround(n.Engine)
	w.Self.Level, w.Self.RunSpeed = 20, 120
	w.Apply(botclient.StopMove{ObjectID: self.ObjectID, Pos: Point{X: 1000, Y: 2000}}, t0)
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona(), Spots: reg}
	var s *Spots
	wk := walk.New(w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Dry: func() { s.Dry() }})
	s = New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Clock: fakeClock{}})
	return s
}

func gameTime(minute int32) botclient.Self {
	return botclient.Self{ObjectID: selfID, GameMinute: minute, HasGameMinute: true}
}

// farmed is the maker the bot farms, "" for none.
func farmed(s *Spots) string {
	if !s.visit.farming() {
		return ""
	}
	return s.spotAt(s.visit.idx).Maker
}

func TestPickTakesTheHalfThatIsOn(t *testing.T) {
	tests := []struct {
		name string
		self botclient.Self
		want string
	}{
		{"by day", gameTime(720), "day"},
		{"by night", gameTime(100), "night"},
		{"time not known: as before", botclient.Self{ObjectID: selfID}, "day"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := clocked(t, halfSpots(), tt.self)
			s.Rule(at(0))
			if got := farmed(s); got != tt.want {
				t.Errorf("farms %q, want %q", got, tt.want)
			}
			// With the time not known both halves are open.
			day, night := s.SpotOpen(s.spotAt(0), at(0)), s.SpotOpen(s.spotAt(1), at(0))
			if day != (!tt.self.HasGameMinute || tt.want == "day") || night != (!tt.self.HasGameMinute || tt.want == "night") {
				t.Errorf("open: day %v, night %v", day, night)
			}
		})
	}
}

// TestEarningClaimTakesTheHalfThatIsOn holds the earning mode's claim, which
// asks no SpotOpen.
func TestEarningClaimTakesTheHalfThatIsOn(t *testing.T) {
	for minute, want := range map[int32]string{720: "day", 100: "night"} {
		s := clocked(t, halfSpots(), gameTime(minute))
		s.w.Self.DeathPenalty = 2
		here, ok := s.walker.Locate(s.walker.Standing(at(0)))
		if !ok || !s.claimEarn(here, at(0)) || farmed(s) != want {
			t.Errorf("at minute %d farms %q, want %q", minute, farmed(s), want)
		}
	}
}

// TestSwitchedOffSpotIsGivenUp follows a bot over two changes: it holds its
// spot until the server has had a minute to switch the makers and its own
// delay has passed, leaves for the half that is on, and stays there until the
// next change.
func TestSwitchedOffSpotIsGivenUp(t *testing.T) {
	delay := time.Minute + switchDelay(selfID)
	const (
		nightFalls = 30 * time.Second // from minute 1437
		dayBreaks  = nightFalls + time.Hour
	)
	reg := halfSpots()
	s := clocked(t, reg, gameTime(1437))
	for _, step := range []struct {
		at   time.Duration
		want string
	}{
		{0, "day"},
		{nightFalls, "day"},
		{nightFalls + delay - time.Millisecond, "day"},
		{nightFalls + delay, "night"},
		{nightFalls + 30*time.Minute, "night"},
		{dayBreaks + delay - time.Millisecond, "night"},
		{dayBreaks + delay, "day"},
	} {
		s.Rule(at(step.at))
		if got := farmed(s); got != step.want {
			t.Fatalf("at %v: farms %q, want %q", step.at, got, step.want)
		}
	}
	if reg.Held(0) != 1 || reg.Held(1) != 0 {
		t.Error("a given up spot is still counted")
	}
}

// TestSwitchedOffBesideSpotIsGivenUp holds a bot that farms beside, with no
// claim, to the same: it leaves a switched-off spot with the pick not due.
func TestSwitchedOffBesideSpotIsGivenUp(t *testing.T) {
	reg := halfSpots()
	s := clocked(t, reg, gameTime(1437))
	if i, ok := reg.FarmBesideN([]int{0}, 1); !ok || i != 0 {
		t.Fatalf("beside: %d, %v", i, ok)
	}
	s.visit.beside, s.visit.weight, s.visit.retryAt = true, 1, at(time.Hour)
	delay := time.Minute + switchDelay(selfID)
	for _, step := range []struct {
		at   time.Duration
		want string
	}{{30*time.Second + delay - time.Millisecond, "day"}, {30*time.Second + delay, ""}} {
		s.Rule(at(step.at))
		if got := farmed(s); got != step.want {
			t.Fatalf("at %v: farms %q, want %q", step.at, got, step.want)
		}
	}
	if reg.Beside(0) != 0 {
		t.Error("the bot is still counted beside the spot")
	}
}

// TestOrderedSpotStaysUntilTheNextChange holds an order to a spot that is off:
// it stands until the half is switched off again.
func TestOrderedSpotStaysUntilTheNextChange(t *testing.T) {
	s := clocked(t, halfSpots(), gameTime(100))
	if moved, err := s.GoTo("day", at(0)); !moved || err != nil {
		t.Fatalf("GoTo = %v, %v", moved, err)
	}
	// Day breaks 260 game minutes on, night falls 1340 on.
	const (
		dayBreaks  = 2600 * time.Second
		nightFalls = 13400 * time.Second
	)
	delay := time.Minute + switchDelay(selfID)
	for _, step := range []struct {
		at   time.Duration
		want string
	}{
		{delay, "day"},
		{dayBreaks + delay, "day"},
		{nightFalls + delay - time.Millisecond, "day"},
		{nightFalls + delay, "night"},
	} {
		s.Rule(at(step.at))
		if got := farmed(s); got != step.want {
			t.Fatalf("at %v: farms %q, want %q", step.at, got, step.want)
		}
	}
	// The spot it claimed itself carries no order.
	if !s.visit.ordered.IsZero() {
		t.Error("the order outlived its spot")
	}
}

// TestOrderToTheHeldSpotStands holds that an order to the spot the bot already
// holds stands as one that moved it: given after the change, it keeps the spot
// past the bot's own give-up.
func TestOrderToTheHeldSpotStands(t *testing.T) {
	s := clocked(t, halfSpots(), gameTime(1437))
	s.Rule(at(0))
	if got := farmed(s); got != "day" {
		t.Fatalf("farms %q, want the day spot", got)
	}
	// Night falls 30 s on.
	const nightFalls = 30 * time.Second
	if moved, err := s.GoTo("day", at(nightFalls+10*time.Second)); moved || err != nil {
		t.Fatalf("GoTo = %v, %v", moved, err)
	}
	s.Rule(at(nightFalls + time.Minute + switchDelay(selfID)))
	if got := farmed(s); got != "day" {
		t.Fatalf("farms %q, want the ordered day spot", got)
	}
}

// TestSwitchDelaySpreads holds the leavers apart: ids handed out in a row or in
// a stride leave over the whole window.
func TestSwitchDelaySpreads(t *testing.T) {
	for _, stride := range []int32{1, 64, 1 << 16} {
		seconds := map[time.Duration]int{}
		halves := [2]int{}
		for i := range int32(200) {
			d := switchDelay(0x10000000 + i*stride)
			if d < 0 || d >= switchSpread {
				t.Fatalf("stride %d: delay %v outside the window", stride, d)
			}
			seconds[d.Truncate(time.Second)]++
			halves[d/(switchSpread/2)]++
		}
		most := 0
		for _, n := range seconds {
			most = max(most, n)
		}
		if most > 10 || halves[0] < 50 || halves[1] < 50 {
			t.Errorf("stride %d: up to %d of 200 leave in one second, halves %v", stride, most, halves)
		}
	}
}
