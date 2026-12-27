package spots

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The route question (route.go, #1564). The bot is a level 20 at (1000, 2000) of the split
// navigation (open flat ground); the spots it can claim lie east of it, and a pack of
// aggressive monsters lies on the straight walk to the nearer.

const packNPC int32 = 777

// packSpot is a spot that is a pack for the walk, not a spot for the bot (its monsters are
// level 90, none the bot fits): n aggressive monsters of aggro level aggro within 1,000 of the square
// 400 wide around x, y, in the Z band z-100..z+100.
func packSpot(name string, x, y int32, n, aggro int, z int32) datapack.Spot {
	sp := farmSpot(name, x, 90, 90)
	sp.Center.Y = y
	sp.Territory = square(x-200, x+200, y-200, y+200)
	sp.Territory.MinZ, sp.Territory.MaxZ = z-100, z+100
	sp.Area = 400 * 400
	sp.Aggressive, sp.AggroLevel, sp.AggroRange = n, aggro, 1000
	sp.Mobs = []datapack.Mob{{NPCID: packNPC, Level: aggro, Count: n}}
	return sp
}

// routeRig is a bot over [near, far, pack]: a spot 3,500 east of it, one 4,500 away to the
// north-east (its walk clear of the pack), and the pack between the bot and the first.
type routeRig struct {
	s   *Spots
	buf *bytes.Buffer
	z   int32
}

func newRouteRig(t *testing.T, pack func(z int32) datapack.Spot, extra ...datapack.Spot) *routeRig {
	t.Helper()
	probe := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
	here, ok := probe.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	spots := []datapack.Spot{farmSpot("near", 4500, 18, 22), farmSpot("far", 1000, 18, 22), pack(here.At.Z)}
	spots[1].Center.Y = 6500
	spots = append(spots, extra...)
	rig := &routeRig{buf: &bytes.Buffer{}, z: here.At.Z}
	rig.s = claimer(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20)
	rig.s.log = slog.New(slog.NewTextHandler(rig.buf, nil))
	return rig
}

func (r *routeRig) count(sub string) int { return strings.Count(r.buf.String(), sub) }

// TestRouteQuestionReadsThePacksOnTheWay holds the reading: the walk to the nearer spot
// is refused for the pack it passes when that outlevels the bot or a death taught the bot
// to pass it over, and the bot claims the other; one pack of its level is read in the line and
// refused for nothing (a crowd of them is: TestRouteCrowdedWalk). Each row changes the pack or
// the walk.
func TestRouteQuestionReadsThePacksOnTheWay(t *testing.T) {
	for _, tt := range []struct {
		name string
		pack func(z int32) datapack.Spot
		// hazard is set on the pack (a death on the way taught it) and learned the pack bound
		// of a death at a spot.
		hazard, learned bool
		want            int
		answer          string
	}{
		{"a pack above its level", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) }, false, false, 1, "hard=true"},
		{"a pack of its level, read in the line only", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) }, false, false, 0, "near=1 pack=10"},
		{"a pack under its level, read in the line only", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 10, z) }, false, false, 0, "near=1 pack=10"},
		{"a pack far under its level", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 3, z) }, false, false, 0, "near=0 pack=0"},
		{"a pack of the other floor", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z+5000) }, false, false, 0, "passes=0"},
		{"a pack out of its aggro range", func(z int32) datapack.Spot { return packSpot("pack", 2750, 3800, 10, 40, z) }, false, false, 0, "passes=0"},
		{"a small pack a death on the way taught", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, true, false, 1, "answer=refused"},
		{"a small pack a death at a spot taught", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, false, true, 1, "answer=refused"},
		{"a pack the destination stands beside, a death at a spot taught", func(z int32) datapack.Spot { return packSpot("pack", 4500, 2500, 10, 20, z) }, false, true, 0, "near=0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rig := newRouteRig(t, tt.pack)
			s := rig.s
			if tt.hazard {
				s.visit.hazard.Set(2, at(time.Hour))
			}
			if tt.learned {
				s.visit.pack = packBound{pack: 1, above: -100, until: at(time.Hour)}
			}
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != tt.want {
				t.Fatalf("farms %+v, want spot %d\n%s", f, tt.want, rig.buf)
			}
			refused := rig.count("answer=refused")
			if (tt.want == 1) != (refused == 1) || refused > 1 {
				t.Errorf("%d refusals, want %d:\n%s", refused, map[bool]int{true: 1}[tt.want == 1], rig.buf)
			}
			if tt.answer != "" && rig.count(tt.answer) != 1 {
				t.Errorf("log lacks %q once:\n%s", tt.answer, rig.buf)
			}
			// One line per claim, and a route planned once a claim, not once a candidate.
			if lines, claims := rig.count("spots: route"), 1+refused; lines != claims || len(s.visit.far) != claims {
				t.Errorf("%d lines and %d verdicts, want %d each:\n%s", lines, len(s.visit.far), claims, rig.buf)
			}
			if tt.want == 1 && !strings.Contains(rig.buf.String(), "maker=far kind=pick") {
				t.Errorf("no line for the claimed spot:\n%s", rig.buf)
			}
		})
	}
}

// TestRouteKeepsTheVerdictOfAPlan holds that a claim asks the question of the route planned
// already (the far walk's, claimFar) and plans none again: a verdict kept for the spot, from
// where the bot stands, is the answer.
func TestRouteKeepsTheVerdictOfAPlan(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) })
	s := rig.s
	here := Point{X: 1000, Y: 2000}
	// The verdict of a walk that passes nothing, which the pack would refuse were it planned.
	s.visit.far = map[int]farRoute{0: {from: here, at: Point{X: 4500, Y: 2000}, level: 20, routed: true, safe: true}}
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 || rig.count("answer=kept") != 1 || rig.count("passes=0") != 1 {
		t.Errorf("farms %+v, want the near spot on the verdict kept:\n%s", f, rig.buf)
	}
}

// TestRouteRefusalYields holds that a refused route leaves the bot a spot, as the fleet bar
// does: with no other spot to claim, the one refused is taken, its line says so, and the
// bot does not wait.
func TestRouteRefusalYields(t *testing.T) {
	pack := func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) }
	rig := newRouteRig(t, pack)
	s := rig.s
	// The far spot is full: the near one is all the bot can have.
	s.visit.avoid.Set(1, at(time.Hour))
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farms %+v, want the near spot\n%s", f, rig.buf)
	}
	if rig.count("answer=refused") != 1 || rig.count("answer=yielded") != 1 || rig.count("no spot") != 0 {
		t.Errorf("want one refusal and one yield:\n%s", rig.buf)
	}
	if s.visit.avoid.Held(0, at(0)) {
		t.Error("the spot yielded is still avoided")
	}
	// A refusal the bot is not left without a spot after is not a yield.
	rig = newRouteRig(t, pack)
	rig.s.pickSpot(at(0))
	if rig.count("answer=yielded") != 0 {
		t.Errorf("a yield with a spot to claim:\n%s", rig.buf)
	}
	if !rig.s.visit.avoid.Held(0, at(0)) || rig.s.visit.avoid.Held(0, at(routeAvoid+time.Second)) {
		t.Error("the refused spot is not avoided for routeAvoid")
	}
}

// TestRouteYieldsAfterTheSpotKeptIsLost holds that the yield outlasts the pick that refused:
// a bot that keeps the far spot of two (the near one refused, avoided for routeAvoid) and
// loses it a minute later is left no spot by the next pick, so that pick yields on the refusal
// still in force, takes the near spot at once and writes no false `no spot` line.
func TestRouteYieldsAfterTheSpotKeptIsLost(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) })
	s := rig.s
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 1 || rig.count("answer=refused") != 1 {
		t.Fatalf("farms %+v, want the far spot after one refusal\n%s", f, rig.buf)
	}
	// An idle move gives the far spot up, avoided for the hour.
	s.MoveOn(at(10*time.Second), time.Hour)
	rig.buf.Reset()
	s.pickSpot(at(time.Minute))
	if f := s.Farm(); !f.Held || f.Spot != 0 || rig.count("answer=yielded") != 1 || rig.count("no spot") != 0 {
		t.Errorf("farms %+v, want the near spot yielded without a `no spot` line:\n%s", f, rig.buf)
	}
	if len(s.visit.route.avoided) != 0 {
		t.Errorf("the yield left %d spots avoided by the route", len(s.visit.route.avoided))
	}
}

// TestRouteYieldKeepsTheAvoidOfADeath holds that a yield lifts only the avoid the route set: a
// spot yielded and died at keeps its DeathAvoid, and an avoid set since by something else (a
// later time) is kept too.
func TestRouteYieldKeepsTheAvoidOfADeath(t *testing.T) {
	pack := func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) }
	rig := newRouteRig(t, pack)
	s := rig.s
	s.visit.avoid.Set(1, at(24*time.Hour))
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 || rig.count("answer=yielded") != 1 {
		t.Fatalf("farms %+v, want the near spot yielded\n%s", f, rig.buf)
	}
	s.Died(at(time.Second))
	death := s.visit.avoid[0]
	if !s.visit.avoid.Held(0, at(routeAvoid+time.Second)) {
		t.Fatalf("the death's avoid ends with the route's: until %v", death)
	}
	s.pickSpot(at(2 * time.Minute))
	if f := s.Farm(); f.Held || !s.visit.avoid.Held(0, at(2*time.Minute)) || !s.visit.avoid[0].Equal(death) {
		t.Errorf("farms %+v, the avoid of the death was lifted (until %v, was %v):\n%s", f, s.visit.avoid[0], death, rig.buf)
	}
	// An avoid set after the refusal, to a later time, is not the route's to lift.
	rig = newRouteRig(t, pack)
	s = rig.s
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 1 {
		t.Fatalf("farms %+v, want the far spot after the refusal\n%s", f, rig.buf)
	}
	s.visit.avoid.Set(0, at(2*time.Hour))
	s.MoveOn(at(10*time.Second), time.Hour)
	s.pickSpot(at(time.Minute))
	if s.Farm().Held || !s.visit.avoid.Held(0, at(time.Hour)) {
		t.Errorf("an avoid set since by another was lifted:\n%s", rig.buf)
	}
}

// TestRouteRefusalsAreBounded holds that a pick refuses routeRefuseMax claims at most and
// keeps the next one.
func TestRouteRefusalsAreBounded(t *testing.T) {
	var behind []datapack.Spot
	for i := range 3 {
		behind = append(behind, farmSpot(fmt.Sprintf("behind%d", i), 4600+int32(i)*100, 18, 22))
	}
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) }, behind...)
	// The far spot is out of reach: every spot the bot can claim lies behind the pack.
	rig.s.visit.avoid.Set(1, at(time.Hour))
	rig.s.pickSpot(at(0))
	if !rig.s.Farm().Held {
		t.Fatalf("no spot:\n%s", rig.buf)
	}
	if rig.count("answer=refused") != routeRefuseMax || rig.count("out of refusals") != 1 || rig.count("answer=yielded") != 0 {
		t.Errorf("want %d refusals and the next kept:\n%s", routeRefuseMax, rig.buf)
	}
}

// TestRouteLearnsFromADeathOnTheWay holds point 3: a death to a monster of a spot the route
// passes, on the way to a spot, refuses the walks that pass it for DeathAvoid, its siblings
// among them, and no other.
func TestRouteLearnsFromADeathOnTheWay(t *testing.T) {
	for _, tt := range []struct {
		name    string
		npc     int32
		arrived bool
		// stale is set when the death NoteDeath noted is not the one that gave the spot back.
		stale  bool
		after  time.Duration
		refuse bool
	}{
		{"a death on the way", packNPC, false, false, time.Minute, true},
		{"another monster killed it", 888, false, false, time.Minute, false},
		{"a death by a player after one by the monster", packNPC, false, true, time.Minute, false},
		{"a death at the spot", packNPC, true, false, time.Minute, false},
		{"the window is over", packNPC, false, false, botclient.DefaultPersona().Spots.DeathAvoid + time.Minute, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sibling := farmSpot("sibling", 4600, 18, 22)
			// A small pack: no reading but the lesson makes it a risk.
			rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, sibling)
			s := rig.s
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 0 {
				t.Fatalf("farms %+v, want the near spot first\n%s", f, rig.buf)
			}
			s.visit.arrived = tt.arrived
			noted := at(time.Second)
			if tt.stale {
				noted = at(-time.Hour)
			}
			s.NoteDeath(tt.npc, noted)
			s.Died(at(time.Second))
			rig.buf.Reset()
			s.pickSpot(at(tt.after))
			f := s.Farm()
			if refused := rig.count("answer=refused"); (refused > 0) != tt.refuse {
				t.Errorf("%d refusals, want refused %v:\n%s", refused, tt.refuse, rig.buf)
			}
			if want := map[bool]int{true: 1, false: 3}[tt.refuse]; !f.Held || tt.refuse && f.Spot != want || !tt.refuse && f.Spot == 1 {
				t.Errorf("farms %+v, want %v\n%s", f, map[bool]string{true: "the far spot", false: "a spot of the pack's walk"}[tt.refuse], rig.buf)
			}
		})
	}
}

// TestRouteNotesHuntAndGoOrder holds that a go order asks the question, writes the line and
// is never refused, and that a demand hunt with a clear walk is taken, its line written.
func TestRouteNotesHuntAndGoOrder(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) })
	s := rig.s
	if moved, err := s.GoTo("near", at(0)); err != nil || !moved {
		t.Fatalf("GoTo = %v, %v", moved, err)
	}
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farms %+v after the go order", f)
	}
	i, _ := s.registry().ClaimN([]int{1}, 1)
	if !s.TakeHunt(i, Point{X: 1000, Y: 6500}, 1) {
		t.Fatalf("the hunt was refused:\n%s", rig.buf)
	}
	if f := s.Farm(); !f.Held || f.Spot != 1 {
		t.Fatalf("farms %+v after the hunt", f)
	}
	for _, line := range []string{"maker=near kind=go", "maker=far kind=hunt"} {
		if rig.count(line) != 1 {
			t.Errorf("no line %q:\n%s", line, rig.buf)
		}
	}
	if rig.count("answer=noted") != 1 || rig.count("answer=kept") != 1 || rig.count("risk=pack") != 1 {
		t.Errorf("want the go order's noted line naming the pack and the hunt's kept one:\n%s", rig.buf)
	}
}

// TestRouteHeldSpotIsNotAskedAgain holds that the spot a demand hunt took (TakeHunt) is not
// asked again, nor refused, by the pick that follows it, though its walk has since become
// one to refuse.
func TestRouteHeldSpotIsNotAskedAgain(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) })
	s := rig.s
	s.visit.avoid.Set(1, at(time.Hour))
	i, _ := s.registry().ClaimN([]int{0}, 1)
	s.TakeHunt(i, Point{X: 4500, Y: 2000}, 1)
	s.visit.hazard.Set(2, at(time.Hour))
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 || rig.count("answer=refused") != 0 || rig.count("maker=near") != 1 {
		t.Errorf("farms %+v, the hunt spot was asked again or refused:\n%s", f, rig.buf)
	}
}

// TestRouteRefusalKeepsTheHeldSpot holds that a refused claim gives back only the new claim:
// a bot holding a lower spot that picks again, with the one spot of its level behind a pack,
// keeps the spot it holds, its stay open (no StayEnd, no Left) and its arrival.
func TestRouteRefusalKeepsTheHeldSpot(t *testing.T) {
	low := farmSpot("low", 1000, 10, 12)
	low.Center.Y = 3500
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) }, low)
	s := rig.s
	// The far spot is not to be had: the only spot of its level is behind the pack.
	s.visit.avoid.Set(1, at(time.Hour))
	if moved, err := s.GoTo("low", at(0)); err != nil || !moved {
		t.Fatalf("GoTo = %v, %v", moved, err)
	}
	var ends, lefts int
	s.hooks.StayEnd = func(time.Time) { ends++ }
	s.hooks.Left = func() { lefts++ }
	s.visit.arrived = true
	rig.buf.Reset()
	for minute := range 5 {
		s.pickSpot(at(time.Duration(minute) * spotRetry))
	}
	if f := s.Farm(); !f.Held || f.Spot != 3 || !s.visit.arrived || ends != 0 || lefts != 0 {
		t.Errorf("farms %+v arrived %v after %d stay ends and %d lefts, want the lower spot kept\n%s", f, s.visit.arrived, ends, lefts, rig.buf)
	}
	if rig.count("answer=refused") == 0 || s.registry().Held(0) != 0 || s.registry().Held(3) != 1 {
		t.Errorf("the pack's walk was not asked about, or its claim not given back (%d held there, %d at the lower spot):\n%s", s.registry().Held(0), s.registry().Held(3), rig.buf)
	}
	// The refused spot is avoided for routeAvoid: five picks of a minute ask once.
	if n := rig.count("maker=near"); n != 1 {
		t.Errorf("the refused spot is asked about %d times in five picks, want once:\n%s", n, rig.buf)
	}
}

// TestRouteAsksTheSpotFarmedBeside holds that a spot a bot farms beside (every spot full) is
// asked about like any other, refused and yielded as one, and its walk is kept for what a
// death on it teaches.
func TestRouteAsksTheSpotFarmedBeside(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) })
	s := rig.s
	s.p.Spots.Beside, s.p.Spots.Overflow = true, false
	for _, i := range []int{0, 1} {
		for {
			if _, ok := s.registry().ClaimN([]int{i}, 1); !ok {
				break
			}
		}
	}
	s.pickSpot(at(0))
	f := s.Farm()
	if f.Held || !s.visit.beside || s.visit.idx != 1 {
		t.Fatalf("farms %+v beside %v at %d, want beside the far spot\n%s", f, s.visit.beside, s.visit.idx, rig.buf)
	}
	if rig.count("kind=beside") != 2 || rig.count("answer=refused") != 1 {
		t.Errorf("want a line for each spot asked, the walk past the pack refused:\n%s", rig.buf)
	}
	if !s.visit.avoid.Held(0, at(0)) || s.registry().Beside(0) != 0 || s.registry().Beside(1) != 1 {
		t.Errorf("the refused spot is not avoided or its count not given back (%d beside it, %d beside the far spot)", s.registry().Beside(0), s.registry().Beside(1))
	}
}

// TestRouteEveryClaimPathAsks holds that each path that claims a spot asks the route question of
// it before it commits it (a spot of the bot's own level is in the pick tests above): the line
// names the path, a refusal gives back only the new claim (the registry's count and the avoid
// hold it), and the bot holds nothing it was refused.
func TestRouteEveryClaimPathAsks(t *testing.T) {
	// The bot stands at (1000, 2000); the pack lies on the straight walk east, a death on that
	// walk taught it to read the pack risky (hazard).
	pack := func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }
	for _, tt := range []struct {
		name   string
		kind   string
		spot   datapack.Spot
		claim  func(s *Spots, here walk.NavPoint) bool
		prep   func(s *Spots)
		wantOK bool
	}{
		{"a lower spot", "lower", farmSpot("low", 4500, 3, 10), func(s *Spots, here walk.NavPoint) bool { return s.claimLower(here, at(0)) }, nil, true},
		{
			"an earning spot", "earn", farmSpot("hard", 4500, 25, 30), func(s *Spots, here walk.NavPoint) bool { return s.claimEarn(here, at(0)) },
			func(s *Spots) { s.w.Self.DeathPenalty = 2 }, true,
		},
		{"a starter spot", "starter", farmSpot("start", 4500, 3, 3), func(s *Spots, _ walk.NavPoint) bool {
			return s.takeStarter([]Cand{{I: 3, At: Point{X: 4500, Y: 2000}}})
		}, nil, true},
		{
			"a far spot", "far", farmSpot("far2", 7000, 18, 22), func(s *Spots, here walk.NavPoint) bool { return s.claimFar(here, at(0)) },
			func(s *Spots) { s.p.Spots.Wander, s.p.Spots.MaxTravel, s.p.Spots.FarWalk = 3000, 3000, 20000 }, true,
		},
		{
			"a spot of its own level, for a band", "own", farmSpot("own", 4500, 17, 18), func(s *Spots, here walk.NavPoint) bool { return s.claimOwn(here, at(0)) },
			func(s *Spots) {
				s.slotOf = func() botclient.Command { return botclient.Command{Kind: botclient.CommandLead, Arg: "Mate"} }
				s.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: 1, Members: []botclient.PartyMember{{ObjectID: mateID, Name: "Mate", Level: 22, HP: 100, MaxHP: 100}}}, t0)
			}, false,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rig := newRouteRig(t, pack, tt.spot)
			s := rig.s
			// Nothing else is to be claimed: the near and far spots and the pack itself.
			for _, i := range []int{0, 1, 2} {
				s.visit.avoid.Set(i, at(time.Hour))
			}
			s.visit.hazard.Set(2, at(time.Hour))
			if tt.prep != nil {
				tt.prep(s)
			}
			here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
			if !ok {
				t.Fatal("off the navigation")
			}
			s.visit.route.now = at(0)
			if got := tt.claim(s, here); got != tt.wantOK {
				t.Errorf("claim = %v, want %v\n%s", got, tt.wantOK, rig.buf)
			}
			if rig.count("kind="+tt.kind) != 1 || rig.count("answer=refused") != 1 || rig.count("risk=pack") != 1 {
				t.Errorf("want one line of kind %s, refused for the pack:\n%s", tt.kind, rig.buf)
			}
			if f := s.Farm(); f.Held || s.registry().Held(3) != 0 || !s.visit.avoid.Held(3, at(0)) || !s.visit.route.again {
				t.Errorf("farms %+v, %d held at the refused spot, avoided %v, again %v", f, s.registry().Held(3), s.visit.avoid.Held(3, at(0)), s.visit.route.again)
			}
		})
	}
}

// TestRouteKeepsEveryVerdictThatHolds holds that the verdicts of a long list of far spots are
// kept as long as they hold (the far walk meets the next ones of the list on the next picks,
// nearest first), and that the ones that do not (another level, planned too far from the bot)
// are the ones dropped.
func TestRouteKeepsEveryVerdictThatHolds(t *testing.T) {
	var spots []datapack.Spot
	for i := range 3 * routeKeep {
		spots = append(spots, farmSpot(fmt.Sprintf("far%d", i), 2000+int32(i)*10, 18, 22))
	}
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20)
	here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	for i := range spots {
		s.farSafe(i, here, 20)
	}
	if len(s.visit.far) != len(spots) {
		t.Fatalf("%d verdicts kept, want all %d", len(s.visit.far), len(spots))
	}
	for i := range spots {
		if _, ok := s.farKnown(i, here.At, 20); !ok {
			t.Fatalf("no verdict for spot %d", i)
		}
	}
	// The same bot at another level: only the plan it makes now stays.
	s.farSafe(0, here, 30)
	if len(s.visit.far) != 1 {
		t.Errorf("%d verdicts kept at another level, want the new one", len(s.visit.far))
	}
}

// TestLegReach holds the Z band of a pass: a leg reaches a spot's monsters within their
// aggro range in 3D, the leg's Z range against the territory's.
func TestLegReach(t *testing.T) {
	sp := packSpot("pack", 2000, 2000, 10, 20, 1000)
	for _, tt := range []struct {
		name string
		a, b Point
		want bool
	}{
		{"in the band", Point{X: 0, Y: 2000, Z: 1000}, Point{X: 4000, Y: 2000, Z: 1000}, true},
		{"beside it, in range", Point{X: 0, Y: 3000, Z: 1000}, Point{X: 4000, Y: 3000, Z: 1000}, true},
		{"beside it, out of range", Point{X: 0, Y: 3400, Z: 1000}, Point{X: 4000, Y: 3400, Z: 1000}, false},
		{"a floor above", Point{X: 0, Y: 2000, Z: 3000}, Point{X: 4000, Y: 2000, Z: 3000}, false},
		{"a floor above, the range shrinks", Point{X: 0, Y: 2000, Z: 1700}, Point{X: 4000, Y: 2000, Z: 1700}, true},
		{"a floor above, past the shrunk range", Point{X: 0, Y: 2900, Z: 1900}, Point{X: 4000, Y: 2900, Z: 1900}, false},
		{"a ramp into the band", Point{X: 0, Y: 2000, Z: 3000}, Point{X: 4000, Y: 2000, Z: 1000}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := legReach(&sp, tt.a, tt.b); got != tt.want {
				t.Errorf("legReach = %v, want %v", got, tt.want)
			}
		})
	}
}

// BenchmarkRoutePasses is the cost of the route question's sweep (routePasses): a walk of 60
// legs over 20,000 units against 5,000 aggressive spots spread over a 100,000 square, the
// size of the shipped map's list. The route's plan (Hierarchy.Route) is the walker's own and
// is not in it.
func BenchmarkRoutePasses(b *testing.B) {
	spots := make([]datapack.Spot, 5000)
	for i := range spots {
		x, y := int32(i%71)*1400, int32(i/71)*1400
		spots[i] = packSpot(fmt.Sprintf("s%d", i), x, y, 10, 20, 0)
	}
	s := &Spots{cfg: &botclient.BrainConfig{Spots: botclient.NewSpotRegistry(spots, 1)}}
	path := make([]Point, 61)
	for i := range path {
		path[i] = Point{X: int32(i) * 330, Y: 20000 + int32(i%7)*300}
	}
	b.ReportAllocs()
	for b.Loop() {
		s.routePasses(path, -1)
	}
}
