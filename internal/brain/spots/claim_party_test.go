package spots

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const mateID = int32(0x10000002)

// leader is claimer as the leader of a bot party whose one bot member, Mate, is
// of level mate, the party slot a lead listing it.
func leader(t *testing.T, n *botclient.Nav, reg *botclient.SpotRegistry, level, mate int32) *Spots {
	t.Helper()
	s := claimer(t, n, reg, level)
	s.slotOf = func() botclient.Command { return botclient.Command{Kind: botclient.CommandLead, Arg: "Mate"} }
	s.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: 1, Members: []botclient.PartyMember{{ObjectID: mateID, Name: "Mate", Level: mate, HP: 100, MaxHP: 100}}}, t0)
	return s
}

// logTo makes s log its lines, at every level, to the returned buffer.
func logTo(s *Spots) *bytes.Buffer {
	var buf bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return &buf
}

// TestLeaderOfABand holds a leader of bot members: its claim has the party's
// weight, it seeks the members' band, and with none of it in reach it falls back
// to its own level (claimOwn): it keeps, claims, or farms beside a spot of its own
// level, and gives back one that fits neither.
func TestLeaderOfABand(t *testing.T) {
	// Leader 20 with Mate 22: the band is 20 to 22, a spot of MaxLevel 19 to 22 fits
	// it, and one of 17 or 18 only the leader's own level.
	band := farmSpot("band", 9000, 19, 22) // east of the wall: out of reach
	bandNear := farmSpot("bandNear", 3000, 19, 22)
	own := farmSpot("own", 2500, 17, 18)
	own.MaximumNPCs = 9 // room for 3
	high := farmSpot("high", 3500, 29, 31)
	for _, tt := range []struct {
		name  string
		spots []datapack.Spot
		setup func(s *Spots, reg *botclient.SpotRegistry)
		// want is the spot held, -1 for none, beside for one farmed beside.
		want   int
		beside bool
		weight int
		// logged is the level of the band line the pick logs, "" for none.
		logged string
		held   int // registry count of the spot wanted
	}{
		{name: "a spot of the band in reach: claimed with the party's weight", spots: []datapack.Spot{bandNear, own}, want: 0, weight: 2, held: 2},
		{name: "none of the band in reach: its own level, the party's weight", spots: []datapack.Spot{band, own}, want: 1, weight: 2, held: 2, logged: "DEBUG"},
		{
			name: "a held spot of its own level is kept", spots: []datapack.Spot{band, own},
			setup: func(s *Spots, _ *botclient.SpotRegistry) { s.pickSpot(at(0)) },
			want:  1, weight: 2, held: 2, logged: "DEBUG",
		},
		{
			name: "a spot that fits neither is given back for one of its own level", spots: []datapack.Spot{band, own, high},
			setup: func(s *Spots, reg *botclient.SpotRegistry) {
				reg.ClaimN([]int{2}, 2)
				s.visit.idx, s.visit.held, s.visit.weight = 2, true, 2
			},
			want: 1, weight: 2, held: 2, logged: "DEBUG",
		},
		{
			name: "a spot that fits neither, none of its level: given back", spots: []datapack.Spot{band, high},
			setup: func(s *Spots, reg *botclient.SpotRegistry) {
				reg.ClaimN([]int{1}, 2)
				s.visit.idx, s.visit.held, s.visit.weight = 1, true, 2
			},
			want: -1, logged: "INFO",
		},
		{
			name: "its own level's spot full: farms beside it", spots: []datapack.Spot{band, own},
			setup: func(s *Spots, reg *botclient.SpotRegistry) {
				s.p.Spots.Overflow = false
				reg.ClaimN([]int{1}, 3)
			},
			want: 1, beside: true, weight: 2, held: 3, logged: "DEBUG",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry(tt.spots, 1)
			s := leader(t, splitNav(t), reg, 20, 22)
			buf := logTo(s)
			if tt.setup != nil {
				tt.setup(s, reg)
			}
			s.pickSpot(at(time.Second))
			f := s.Farm()
			switch {
			case tt.want < 0:
				if f.Held || f.Beside {
					t.Fatalf("farm %+v, want the spot given back", f)
				}
				if got := reg.Held(1); got != 0 {
					t.Errorf("the spot given back is still held %d", got)
				}
			default:
				if f.Spot != tt.want || f.Held == tt.beside || f.Beside != tt.beside || f.Weight != tt.weight {
					t.Fatalf("farm %+v, want spot %d beside %v weight %d", f, tt.want, tt.beside, tt.weight)
				}
				if got := reg.Held(tt.want); got != tt.held {
					t.Errorf("spot %d held %d, want %d", tt.want, got, tt.held)
				}
				if tt.beside && reg.Beside(tt.want) != tt.weight {
					t.Errorf("spot %d farmed beside %d, want %d", tt.want, reg.Beside(tt.want), tt.weight)
				}
			}
			line := buf.String()
			if has := strings.Contains(line, "no spot of its band in reach"); has != (tt.logged != "") || tt.logged != "" && !strings.Contains(line, "level="+tt.logged) {
				t.Errorf("log %q, want the band line at %q", line, tt.logged)
			}
		})
	}
}

// TestStarterClaim holds a pre-nuke mystic's starter claim (claimStarter,
// takeStarter): the lowest monsters first, never an avoided spot or one above its
// band, past the cap only with Overflow, and none for a bot that is not in the
// mode.
func TestStarterClaim(t *testing.T) {
	spots := []datapack.Spot{farmSpot("mid", 2500, 3, 4), farmSpot("low", 3000, 3, 3), farmSpot("high", 2000, 3, 5), farmSpot("above", 1500, 8, 9)}
	for _, tt := range []struct {
		name     string
		setup    func(s *Spots, reg *botclient.SpotRegistry)
		want     int
		overflow bool
		held     int
	}{
		{name: "the lowest monsters first, not the nearest", want: 1, overflow: true, held: 1},
		{name: "an avoided spot is passed over", setup: func(s *Spots, _ *botclient.SpotRegistry) { s.visit.avoid.Set(1, at(time.Hour)) }, want: 0, overflow: true, held: 1},
		{name: "every spot full: past the cap with Overflow", setup: func(_ *Spots, reg *botclient.SpotRegistry) {
			for i := range 3 {
				reg.ClaimN([]int{i}, 1)
			}
		}, want: 1, overflow: true, held: 2},
		{name: "every spot full, Overflow off: none", setup: func(_ *Spots, reg *botclient.SpotRegistry) {
			for i := range 3 {
				reg.ClaimN([]int{i}, 1)
			}
		}, want: -1},
		{name: "holding a spot: not in the mode", setup: func(s *Spots, _ *botclient.SpotRegistry) { s.visit.held = true }, want: -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry(spots, 1)
			s := claimer(t, splitNav(t), reg, 3)
			s.w.Self.ClassID = 49
			s.p.Role, s.p.Spots.Overflow = botclient.RoleDamage, tt.overflow
			s.w.Apply(botclient.EtcStatusUpdate{}, t0)
			var cache kit.BuildCache
			s.build = func() facts.Build { return cache.Get(s.w.Self.ClassID, s.w.Self.Level, s.p, s.cfg) }
			if tt.setup != nil {
				tt.setup(s, reg)
			}
			here, ok := s.walker.Locate(s.walker.Standing(at(0)))
			if !ok {
				t.Fatal("off the navigation")
			}
			got := s.claimStarter(here, at(time.Second))
			if got != (tt.want >= 0) {
				t.Fatalf("claimStarter = %v, want %v", got, tt.want >= 0)
			}
			if tt.want < 0 {
				return
			}
			if f := s.Farm(); !f.Held || f.Spot != tt.want || f.Weight != 1 || reg.Held(tt.want) != tt.held {
				t.Errorf("farm %+v, registry holds %d, want spot %d with weight 1 and %d held", f, reg.Held(tt.want), tt.want, tt.held)
			}
		})
	}
}

// TestHoldInTown holds the stuck bot of the earning give-up: it walks to the
// nearest town and the walk's end moves the anchor there; with no town known it
// holds where it stands.
func TestHoldInTown(t *testing.T) {
	town := Point{X: 2500, Y: 2000}
	for _, tt := range []struct {
		name string
		town *Point
		want Point
	}{{"a nearest town", &town, town}, {"none known", nil, Point{X: 1000, Y: 2000}}} {
		t.Run(tt.name, func(t *testing.T) {
			s := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
			var anchors []Point
			s.Hooks().Anchor = func(p Point) { anchors = append(anchors, p) }
			s.Hooks().NearestTown = func(Point) *Point { return tt.town }
			if tt.town != nil {
				a, ok := s.holdInTown(at(time.Second))
				if !ok || a.Kind() != botclient.ActMove || len(anchors) != 0 || s.visit.earn.home {
					t.Fatalf("first call = %v %v, anchors %v: want a walk to the town, no anchor yet", a.Kind(), ok, anchors)
				}
				s.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: *tt.town}, at(2*time.Second))
			}
			if a, ok := s.holdInTown(at(3 * time.Second)); ok || a.Kind() != 0 {
				t.Fatalf("the hold sent %v %v, want nothing", a.Kind(), ok)
			}
			if len(anchors) != 1 || horizontal2(anchors[0], tt.want) > 100*100 || !s.visit.earn.home {
				t.Errorf("anchors %v home %v, want one anchor at %+v", anchors, s.visit.earn.home, tt.want)
			}
			if a, ok := s.holdInTown(at(4 * time.Second)); ok || a.Kind() != 0 || len(anchors) != 1 {
				t.Errorf("a second hold sent %v %v with anchors %v, want nothing more", a.Kind(), ok, anchors)
			}
		})
	}
}

// TestCrowded holds the crowd test: players count, party members and the other
// bots holding the spot do not, nor players beyond the leash; a crowded spot is
// given up and avoided for AvoidFor.
func TestCrowded(t *testing.T) {
	spot := Point{X: 4000, Y: 2000}
	for _, tt := range []struct {
		name    string
		players int
		far     bool // the players stand beyond the leash
		mates   bool // the players are the party's
		holders int  // other bots holding the spot
		want    bool
	}{
		{name: "four players", players: 4, want: true},
		{name: "three players", players: 3},
		{name: "co-holders under the cap are no crowd", players: 5, holders: 2},
		{name: "players beyond the leash", players: 4, far: true},
		{name: "party members", players: 4, mates: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry([]datapack.Spot{crowdSpot()}, 1)
			s := claimer(t, splitNav(t), reg, 20)
			s.pickSpot(at(0))
			if !s.Farm().Held {
				t.Fatal("no spot claimed")
			}
			for range tt.holders {
				reg.ClaimN([]int{0}, 1)
			}
			s.w.Party.Members = map[int32]*botclient.PartyMate{}
			for i := range int32(tt.players) {
				p := spot
				if tt.far {
					p.Y += 1600
				}
				s.w.Apply(botclient.CharInfo{ObjectID: selfID + 1 + i, Name: "p", Pos: p}, t0)
				if tt.mates {
					s.w.Party.Members[selfID+1+i] = &botclient.PartyMate{}
				}
			}
			if got := s.crowded(spot, at(time.Second)); got != tt.want {
				t.Errorf("crowded = %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("the rule moves on for AvoidFor", func(t *testing.T) {
		reg := botclient.NewSpotRegistry([]datapack.Spot{crowdSpot()}, 1)
		s := claimer(t, splitNav(t), reg, 20)
		s.pickSpot(at(0))
		s.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: s.Farm().At}, at(time.Second))
		for i := range int32(4) {
			s.w.Apply(botclient.CharInfo{ObjectID: selfID + 1 + i, Name: "p", Pos: spot}, t0)
		}
		now := at(2 * time.Second)
		if _, ok := s.Rule(now); !ok || s.Farm().Held || reg.Held(0) != 0 {
			t.Fatalf("the rule matched %v, farm %+v: want the crowded spot given back", ok, s.Farm())
		}
		avoid := s.p.Spots.AvoidFor
		if !s.visit.avoid.Held(0, now.Add(avoid-time.Second)) || s.visit.avoid.Held(0, now.Add(avoid+time.Second)) {
			t.Errorf("the spot is not avoided for exactly AvoidFor (%v)", avoid)
		}
	})
}

// TestTableScaleOrdersTheClaim holds the spot table's scaling: a leader of a
// wide band ranks its spots by the exp an hour the party earns, which the table
// scales by what each spot killed; with nothing known, or no table, the walk
// orders them.
func TestTableScaleOrdersTheClaim(t *testing.T) {
	for _, tt := range []struct {
		name  string
		table func(level int32, role botclient.Role) *botclient.SpotTable
		want  []int
	}{
		{name: "no table", want: []int{0, 1}},
		{name: "a table that knows nothing", table: func(int32, botclient.Role) *botclient.SpotTable { return botclient.NewSpotTable(1) }, want: []int{0, 1}},
		{name: "a deadly spot ranks last", table: func(level int32, role botclient.Role) *botclient.SpotTable {
			tb := botclient.NewSpotTable(1)
			tb.Feed(0, level, role, 10, 10, at(0))
			tb.Feed(1, level, role, 10, 0, at(0))
			return tb
		}, want: []int{1, 0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("a", 2000, 18, 22), farmSpot("b", 3000, 18, 22)}, 1)
			s := leader(t, splitNav(t), reg, 20, 30)
			if !s.leadsWide() {
				t.Fatal("the leader does not lead a wide band")
			}
			if tt.table != nil {
				s.cfg.SpotTable = tt.table(s.w.Self.Level, s.p.Role)
			}
			s.Hooks().PartyExpRates = func([]Cand, time.Time) map[int]float64 { return map[int]float64{0: 100, 1: 100} }
			order, _ := s.claimOrder([]Cand{{I: 0, D: 100, Line: 100}, {I: 1, D: 200, Line: 200}}, at(0))
			if len(order) != 2 || order[0] != tt.want[0] || order[1] != tt.want[1] {
				t.Errorf("order %v, want %v", order, tt.want)
			}
		})
	}
	t.Run("tableScale keeps the keys and handles a nil map", func(t *testing.T) {
		s := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
		s.cfg.SpotTable = botclient.NewSpotTable(1)
		s.cfg.SpotTable.Feed(0, 20, s.p.Role, 10, 10, at(0))
		s.cfg.SpotTable.Feed(1, 20, s.p.Role, 10, 0, at(0))
		values := map[int]float64{0: 100, 1: 100}
		s.tableScale(values, at(0))
		if len(values) != 2 || !(values[0] < values[1]) || values[1] <= 0 || values[1] > 100 {
			t.Errorf("scaled values %v, want the deadly spot below the other, both kept", values)
		}
		var none map[int]float64
		s.tableScale(none, at(0))
		if none != nil {
			t.Errorf("a nil map became %v", none)
		}
	})
}

// TestLeaveClearsTheDemandFlag holds the claim for a want: a lower spot held for
// one is a demand claim, and giving the spot back clears the flag whether or not
// market's hooks are on, so an ordinary claim after it is not held by a want.
func TestLeaveClearsTheDemandFlag(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("low", 2500, 5, 8), farmSpot("fits", 3000, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	s.Hooks().DemandCands = func(walk.NavPoint, time.Time) []Cand {
		return []Cand{{I: 0, D: 10, Line: 10, At: Point{X: 2500, Y: 2000}}}
	}
	s.Hooks().ClaimWantsAt = func(int, bool, time.Time) bool { return true }
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 || !f.Lower || !f.Demand {
		t.Fatalf("farm %+v, want the lower spot held for a want", f)
	}
	s.Leave()
	if f := s.Farm(); f.Held || f.Demand || f.Lower {
		t.Fatalf("farm %+v after Leave, want nothing held and no demand", f)
	}
	s.Hooks().DemandCands, s.Hooks().ClaimWantsAt = nil, nil
	s.pickSpot(at(time.Second))
	if f := s.Farm(); !f.Held || f.Spot != 1 || f.Demand || f.Lower {
		t.Errorf("farm %+v after an ordinary claim, want spot 1 with no demand", f)
	}
}

// crowdSpot is a spot with room for three bots at 4000, 2000.
func crowdSpot() datapack.Spot {
	sp := farmSpot("spot", 4000, 18, 22)
	sp.MaximumNPCs = 9
	return sp
}
