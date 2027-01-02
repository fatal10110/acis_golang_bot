package spots

import (
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// farmSpot is a spot of the split navigation's west side named name at x, y 2000,
// for levels min to max.
func farmSpot(name string, x int32, min, max int) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: 2000}, MinLevel: min, MaxLevel: max, MaximumNPCs: 3}
}

// claimer is a bot of the given level standing at (1000, 2000) of the split
// navigation, on a registry of spots shared with the bots built with the same
// one.
func claimer(t *testing.T, n *botclient.Nav, reg *botclient.SpotRegistry, level int32) *Spots {
	t.Helper()
	return claimerAt(t, n, reg, level, Point{X: 1000, Y: 2000})
}

// claimerAt is claimer standing at pos, its walker's dry call the value's.
func claimerAt(t *testing.T, n *botclient.Nav, reg *botclient.SpotRegistry, level int32, pos Point) *Spots {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	w.SetGround(n.Engine)
	w.Self.Level, w.Self.RunSpeed = level, 120
	w.Apply(botclient.StopMove{ObjectID: selfID, Pos: pos}, t0)
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona(), Spots: reg}
	var s *Spots
	wk := walk.New(w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Dry: func() { s.Dry() }})
	s = New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Clock: fakeClock{}})
	return s
}

func TestPickClaimsTheNearAndSharesNothing(t *testing.T) {
	n := splitNav(t)
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("far", 5000, 18, 22), farmSpot("near", 2500, 18, 22)}, 1)
	first, second := claimer(t, n, reg, 20), claimer(t, n, reg, 20)
	for i, tt := range []struct {
		s    *Spots
		want int
		x    int32
	}{{first, 1, 2500}, {second, 0, 5000}} {
		tt.s.pickSpot(at(time.Duration(i) * time.Second))
		f := tt.s.Farm()
		if !f.Held || f.Spot != tt.want || f.At.X < tt.x-200 || f.At.X > tt.x+200 || f.Weight != 1 {
			t.Errorf("bot %d farms %+v, want spot %d near x %d", i, f, tt.want, tt.x)
		}
	}
	if reg.Held(0) != 1 || reg.Held(1) != 1 {
		t.Errorf("registry holds %d and %d, want one each", reg.Held(0), reg.Held(1))
	}
	first.Leave()
	second.Leave()
	if reg.Held(0)+reg.Held(1) != 0 || first.Farm().Held {
		t.Error("Leave left a claim")
	}
}

func TestRuleWalksThenArrives(t *testing.T) {
	n := splitNav(t)
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("near", 2500, 18, 22)}, 1)
	s := claimer(t, n, reg, 20)
	var anchored []Point
	var arrived, left int
	s.Hooks().Anchor = func(p Point) { anchored = append(anchored, p) }
	s.Hooks().Arrived = func() { arrived++ }
	s.Hooks().Left = func() { left++ }
	a, ok := s.Rule(at(time.Second))
	if !ok || a.Kind() != botclient.ActMove || !s.Farm().Held || s.Farm().Arrived {
		t.Fatalf("first decision = %v %v farm %+v, want a walk with the spot held", a.Kind(), ok, s.Farm())
	}
	// The bot stands at the spot's point: the walk is over and it arrives.
	s.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: s.Farm().At}, at(2*time.Second))
	for k := range 3 {
		if _, ok := s.Rule(at(time.Duration(3+k) * time.Second)); ok && s.Farm().Arrived {
			break
		}
	}
	if f := s.Farm(); !f.Arrived || arrived != 1 || len(anchored) != 1 {
		t.Errorf("farm %+v, arrived hook %d, anchors %v, want one arrival", f, arrived, anchored)
	}
	s.Warped(facts.OwnWarp{})
	if s.Farm().Arrived {
		t.Error("an own warp leaves the bot arrived")
	}
	s.Leave()
	if left == 0 {
		t.Error("the Left hook was not called")
	}
}

// TestRuleGates holds the gates ahead of the pick: each makes the rule match
// nothing and claim nothing.
func TestRuleGates(t *testing.T) {
	for _, tt := range []struct {
		name string
		set  func(s *Spots)
	}{
		{"in combat", func(s *Spots) { s.w.Self.InCombat = true }},
		{"a town spell", func(s *Spots) { s.Hooks().Rotate = func(time.Time) bool { return true } }},
		{"a workshop cycle", func(s *Spots) { s.Hooks().WorkshopRotate = func(time.Time) bool { return true } }},
		{"the town preparation", func(s *Spots) { s.Hooks().Preparing = func() bool { return true } }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("near", 2500, 18, 22)}, 1)
			s := claimer(t, splitNav(t), reg, 20)
			tt.set(s)
			if _, ok := s.Rule(at(time.Second)); ok || s.Farm().Held || reg.Held(0) != 0 {
				t.Errorf("the rule matched or claimed behind a gate: held %v", s.Farm().Held)
			}
		})
	}
}

func TestFailedWalksAvoidAndWait(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{
		farmSpot("a", 2000, 18, 22), farmSpot("b", 3000, 18, 22), farmSpot("c", 4000, 18, 22), farmSpot("d", 5000, 18, 22),
	}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	var karma int
	s.Hooks().KarmaWalkFailed = func(int) { karma++ }
	now := at(0)
	// spotFailMax walks in a row that end unreachable end the run: the spots are
	// avoided and the bot waits spotRetry before it picks again.
	for k := range spotFailMax {
		s.pickSpot(now)
		if !s.Farm().Held {
			t.Fatalf("walk %d: nothing claimed", k)
		}
		s.failedWalk(now)
		if s.Farm().Held || reg.Held(0)+reg.Held(1)+reg.Held(2)+reg.Held(3) != 0 {
			t.Fatalf("walk %d: the spot is still held", k)
		}
	}
	if karma != spotFailMax {
		t.Errorf("pvp told %d times, want %d", karma, spotFailMax)
	}
	if got := s.visit.retryAt; !got.Equal(now.Add(spotRetry)) {
		t.Errorf("retryAt = %v, want %v", got, now.Add(spotRetry))
	}
	if s.repicks(now) {
		t.Error("the bot picks again before spotRetry")
	}
	if !s.repicks(now.Add(spotRetry)) {
		t.Error("the bot does not pick again after spotRetry")
	}
	// The three it failed at are avoided past the retry; the fourth is not.
	later := now.Add(spotRetry)
	s.pickSpot(later)
	if f := s.Farm(); !f.Held || f.Spot != 3 {
		t.Errorf("after the retry the bot farms %+v, want the one it did not try", f)
	}
}

func TestMoveOnAvoidsForAWhile(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("near", 2000, 18, 22), farmSpot("far", 5000, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	s.pickSpot(at(0))
	s.moveOn(at(0), 10*time.Minute)
	s.visit.retryAt = time.Time{}
	s.pickSpot(at(time.Minute))
	if f := s.Farm(); !f.Held || f.Spot != 1 {
		t.Fatalf("farm %+v, want the other spot", f)
	}
	s.Leave()
	s.pickSpot(at(11 * time.Minute))
	if f := s.Farm(); f.Spot != 0 {
		t.Errorf("after the avoid ran out the bot farms %d, want the near one back", f.Spot)
	}
}

// TestDiedGivesTheSpotUpAndLearnsThePack holds the death at a spot: the claim
// goes, the spot is avoided for DeathAvoid, and the pack bound learns the packs
// like it.
func TestDiedGivesTheSpotUpAndLearnsThePack(t *testing.T) {
	pack := farmSpot("pack", 2000, 18, 22)
	pack.AggroLevel, pack.Aggressive, pack.AggroRange, pack.ClanRange, pack.RunSpeed, pack.Area = 20, 6, 1000, 300, 100, 1.3e7
	reg := botclient.NewSpotRegistry([]datapack.Spot{pack, farmSpot("quiet", 5000, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	s.pickSpot(at(0))
	if s.Farm().Spot != 0 {
		t.Fatalf("farm %+v, want the pack spot first", s.Farm())
	}
	s.Died(at(time.Second))
	if s.Farm().Held || reg.Held(0) != 0 {
		t.Error("the spot is still held after the death")
	}
	if !s.visit.pack.until.After(at(time.Second)) || s.visit.pack.pack <= 0 {
		t.Errorf("pack bound %+v, want one that runs", s.visit.pack)
	}
	if !s.visit.avoid.Held(0, at(time.Hour/2)) || s.visit.avoid.Held(0, at(time.Hour)) {
		t.Error("the spot is not avoided for DeathAvoid")
	}
}

func TestClaimLowerFallsBackUnderTheLevelWindow(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("low", 2000, 3, 10), farmSpot("lower", 3000, 3, 6)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	s.pickSpot(at(0))
	f := s.Farm()
	if !f.Held || !f.Lower || f.Spot != 0 {
		t.Fatalf("farm %+v, want the highest fallback", f)
	}
	// A fallback is looked at again every spotRetry.
	if !s.repicks(at(spotRetry)) {
		t.Error("a fallback is not picked again")
	}
}

func TestClaimEarnOpensTheWindowAndGivesUp(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("hard", 2000, 25, 30), farmSpot("easy", 3000, 25, 28)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	s.w.Self.DeathPenalty = 2
	s.pickSpot(at(0))
	f := s.Farm()
	if !f.Held || !f.Earning || s.visit.earn.since.IsZero() {
		t.Fatalf("farm %+v, window %v, want an earning spot and an open window", f, s.visit.earn.since)
	}
	p := &s.p.Spots
	if s.earnGaveUp(at(p.EarnGiveUp - time.Second)) {
		t.Error("gave up before EarnGiveUp")
	}
	if !s.earnGaveUp(at(p.EarnGiveUp)) || !s.Stuck() || s.Farm().Held {
		t.Fatalf("no give-up at EarnGiveUp: stuck %v farm %+v", s.Stuck(), s.Farm())
	}
	// Held in town until the pause ends, then the mode retries with a fresh window.
	if !s.earnGaveUp(at(p.EarnGiveUp + p.EarnRetry - time.Second)) {
		t.Error("the pause ended early")
	}
	if s.earnGaveUp(at(p.EarnGiveUp+p.EarnRetry)) || s.Stuck() {
		t.Error("the mode does not retry after the pause")
	}
	// A change of penalty ends it too.
	s.visit.earn.stuck, s.visit.earn.penalty = true, 2
	s.w.Self.DeathPenalty = 3
	if s.earnGaveUp(at(p.EarnGiveUp)) || s.Stuck() {
		t.Error("a change of penalty does not end the give-up")
	}
}

func TestEarnPause(t *testing.T) {
	const h = time.Hour
	for _, tt := range []struct {
		prev, retry, limit, want time.Duration
	}{
		{0, 2 * h, 8 * h, 2 * h},
		{2 * h, 2 * h, 8 * h, 4 * h},
		{4 * h, 2 * h, 8 * h, 8 * h},
		{8 * h, 2 * h, 8 * h, 8 * h},
		{2 * h, 3 * h, h, 3 * h},
		{h, 0, 8 * h, 0},
		{0, 0, 0, 0},
	} {
		if got := earnPause(tt.prev, tt.retry, tt.limit); got != tt.want {
			t.Errorf("earnPause(%v, %v, %v) = %v, want %v", tt.prev, tt.retry, tt.limit, got, tt.want)
		}
	}
}

func TestEarnWindowCountsKills(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("hard", 2000, 25, 30)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	const mob = int32(0x20000001)
	s.w.Apply(botclient.NPCInfo{ObjectID: mob, NPCID: 1, Pos: Point{X: 2000, Y: 2000}, Attackable: true}, t0)
	w := &s.visit.earn
	hit := botclient.Attack{AttackerID: selfID, Hits: []botwire.AttackHit{{TargetID: mob}}}
	s.Earn(hit, at(time.Minute))
	if len(w.hits) != 0 {
		t.Fatal("a hit outside the window was recorded")
	}
	w.open(at(0))
	s.Earn(hit, at(time.Minute))
	if _, ok := w.hits[mob]; !ok {
		t.Fatal("a landed hit inside the window was not recorded")
	}
	s.Earn(botclient.Die{ObjectID: mob}, at(2*time.Minute))
	if !w.since.Equal(at(2*time.Minute)) || len(w.hits) != 0 {
		t.Errorf("a kill left the window %v with %d hits, want it restarted at the kill", w.since, len(w.hits))
	}
	s.Earn(hit, at(3*time.Minute))
	s.Earn(botclient.DeleteObject{ObjectID: mob}, at(3*time.Minute))
	if len(w.hits) != 0 {
		t.Error("a deleted monster stays a hit")
	}
}

// TestHooksOfTheClaim holds each hook the claim calls to the call it stands
// for, and a nil one to the feature off.
func TestHooksOfTheClaim(t *testing.T) {
	t.Run("no spot calls the trip planner and a trip under way gives the spot back", func(t *testing.T) {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("low", 2000, 3, 4)}, 1)
		s := claimer(t, splitNav(t), reg, 5)
		// Level 5 outlevels the spot by more than Outlevel: nothing fits.
		var planned, full int
		s.Hooks().PlanTrip = func(_ walk.NavPoint, _ time.Time, f bool) {
			planned++
			if f {
				full++
			}
		}
		s.Hooks().TripActive = func() bool { return planned > 0 }
		s.visit.idx, s.visit.held = 0, true
		reg.ClaimN([]int{0}, 1)
		s.pickSpot(at(0))
		if planned != 1 || full != 0 {
			t.Errorf("PlanTrip ran %d times (full %d), want once, not full", planned, full)
		}
		if s.Farm().Held || reg.Held(0) != 0 {
			t.Error("a bot on a trip keeps the spot")
		}
	})
	t.Run("a claim ends the onward path and records the stay", func(t *testing.T) {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("near", 2000, 18, 22)}, 1)
		s := claimer(t, splitNav(t), reg, 20)
		var claimed, ended int
		s.Hooks().Claimed = func() { claimed++ }
		s.Hooks().StayEnd = func(now time.Time) {
			ended++
			if !now.Equal(t0) {
				t.Errorf("StayEnd at %v, want the clock's", now)
			}
		}
		s.pickSpot(at(0))
		if claimed != 1 {
			t.Errorf("Claimed ran %d times, want once", claimed)
		}
		s.Leave()
		if ended == 0 {
			t.Error("StayEnd did not run on leaving")
		}
	})
	t.Run("a want claim holds a lower spot and none gives it back", func(t *testing.T) {
		for _, took := range []bool{true, false} {
			reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("fit", 5000, 18, 22), farmSpot("source", 2000, 3, 10)}, 1)
			s := claimer(t, splitNav(t), reg, 20)
			here, _ := s.walker.Locate(Point{X: 1000, Y: 2000})
			at, _ := s.spotPoint(1, here)
			s.Hooks().DemandCands = func(walk.NavPoint, time.Time) []Cand {
				return []Cand{{I: 1, D: 1, Line: 1000, At: at.At}}
			}
			var released int
			s.Hooks().ClaimWantsAt = func(i int, lower bool, _ time.Time) bool { return lower && took }
			s.Hooks().ReleaseWants = func() { released++ }
			s.pickSpot(time.Time{}.Add(time.Second))
			f := s.Farm()
			if took && (!f.Held || f.Spot != 1 || !f.Demand || !f.Lower) {
				t.Errorf("took: farm %+v, want the lower spot held for a demand", f)
			}
			if !took && (f.Spot == 1 && f.Held) {
				t.Errorf("none taken: the lower spot is held %+v", f)
			}
			if released == 0 {
				t.Error("ReleaseWants did not run when a spot was claimed")
			}
		}
	})
	t.Run("the farm target is the engaged one", func(t *testing.T) {
		s := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
		if s.farmWalking(at(0)) {
			t.Error("walking to a farm target with none engaged")
		}
	})
}

func TestOffAnswers(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("near", 2000, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	if lo, hi, band := s.FitBand(); lo != 20 || hi != 20 || band {
		t.Errorf("FitBand = %d %d %v, want the bot's own level", lo, hi, band)
	}
	sp := s.Spot(0)
	if !s.Fits(sp, at(0)) || s.Fits(nil, at(0)) || !s.FitsBand(sp, 20, 20, at(0)) {
		t.Error("Fits answers wrong for the spot of its level")
	}
	if s.misfit() || s.farmsBand() || s.leadsWide() || s.huntHolds() || s.demandHolds() || s.huntMoves(at(0)) || s.carrying() {
		t.Error("a party fact is on for a bot with no party")
	}
	if s.spotWeight() != 1 || s.leadsBotMembers() || s.partyHunt() != nil {
		t.Error("a solo bot has a party's weight")
	}
	if d := s.SpotDest(0, at(0)); d.X < 1800 || d.X > 2200 {
		t.Errorf("SpotDest = %v, want near the centre", d)
	}
	if s.Why() != "" {
		t.Error("a reason before any pick")
	}
}

func TestLogNoSpotReasons(t *testing.T) {
	for _, tt := range []struct {
		name    string
		spots   []datapack.Spot
		level   int32
		n       int
		nowhere bool
		unsafe  bool
		adrift  bool
		want    string
	}{
		{"every spot full", []datapack.Spot{farmSpot("x", 2000, 18, 22)}, 20, 1, false, false, false, noSpotFull},
		{"none in reach", []datapack.Spot{farmSpot("x", 2000, 18, 22)}, 20, 0, false, false, false, noSpotNone},
		{"none fits", []datapack.Spot{farmSpot("x", 2000, 40, 45)}, 20, 0, false, false, false, noSpotUnfit},
		{"unsafe far walks", []datapack.Spot{farmSpot("x", 2000, 18, 22)}, 20, 0, false, true, false, noSpotRoute},
		{"off the navigation", nil, 20, 0, true, false, false, noSpotUnplaced},
		{"in water", nil, 20, 0, true, false, true, noSpotWater},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := claimer(t, splitNav(t), botclient.NewSpotRegistry(tt.spots, 1), tt.level)
			here, _ := s.walker.Locate(Point{X: 1000, Y: 2000})
			s.visit.farUnsafe, s.visit.adrift = tt.unsafe, tt.adrift
			h := &here
			if tt.nowhere {
				h = nil
			}
			s.logNoSpot(at(0), tt.n, h)
			if got := s.Why(); got != tt.want {
				t.Errorf("Why = %q, want %q", got, tt.want)
			}
		})
	}
}
