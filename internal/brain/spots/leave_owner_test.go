package spots

import (
	"encoding/binary"
	"log/slog"
	"math"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// ownerSpots opens the owner's navigation and datapack for a spots test, or
// skips it, as TestOwnerCutOff does.
func ownerSpots(t *testing.T) (*botclient.Nav, *botclient.BrainConfig) {
	t.Helper()
	env := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set: the owner-geodata tests run locally only", k)
		}
		return v
	}
	files := botclient.NavFiles{
		Geodata: env("BOT_NAV_GEODATA"), Geoengine: env("BOT_NAV_GEOENGINE"), Cache: env("BOT_NAV_GEODATA_CACHE"),
		NavCache: env("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	xmlDir := env("BOT_NAV_DATAPACK")
	n, closeNav, err := botclient.OpenNav(files, xmlDir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeNav)
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	list, _, _ := n.DrySpots(dp.Spots(), botclient.DefaultSpotDryShare)
	return n, &botclient.BrainConfig{Persona: botclient.DefaultPersona(), Spots: botclient.NewSpotRegistry(list, 1), Travel: botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())}
}

// TestOwnerStripDrop is the way into that basin: from the one cell wide strip
// over it, along x 65528, a follower's plan drops into the nearest abstract
// SCC, the basin, without the way-out verdicts; with them it does not.
func TestOwnerStripDrop(t *testing.T) {
	n, cfg := ownerSpots(t)
	strip, leader := Point{X: 65528, Y: -133544, Z: -4304}, Point{X: 69162, Y: -133763, Z: -2696}
	for _, judged := range []bool{false, true} {
		w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
		w.Apply(botclient.UserInfo{ObjectID: selfID, RunSpeed: 150, WalkSpeed: 50, Running: true, HP: 1000, MaxHP: 1000}, t0)
		w.Self.SwimSpeed, w.Self.CollisionHeight = 34, 23
		w.Apply(botclient.StopMove{ObjectID: selfID, Pos: strip}, t0)
		var s *Spots
		hooks := walk.Hooks{}
		if judged {
			hooks.WayFrom = func(p walk.NavPoint) bool { return s.WayFrom(p) }
		}
		wk := walk.New(w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, hooks)
		s = New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Clock: fakeClock{}})
		a, st := wk.GoTo(leader, 100, walk.Follow, at(time.Second))
		var to Point
		if a.Kind() == botclient.ActMove {
			p := a.Payload()
			to = Point{X: int32(binary.LittleEndian.Uint32(p[1:])), Y: int32(binary.LittleEndian.Uint32(p[5:])), Z: int32(binary.LittleEndian.Uint32(p[9:]))}
		}
		t.Logf("judged %v: status %v, first click %v", judged, st, to)
		basin := a.Kind() == botclient.ActMove && to.X < 65500 && to.Z < -4500
		if basin != !judged {
			t.Errorf("judged %v: click %v into the basin %v", judged, to, basin)
		}
	}
}

// TestOwnerLeaveBasin walks the six supports of the night run of build 1d1635a
// (#1684) off the basin west of 22_13_water2 on the owner's data: the /unstuck
// runs to its end with no teleport, the walk by water follows, every segment is
// one the server takes straight (CanMove, resolvePathLocked), no stretch of
// water is longer than a dwarf's whole breath at the swim speed the run logged,
// and it ends on ground with a way. It skips without the owner's data, as
// TestOwnerCutOff does.
func TestOwnerLeaveBasin(t *testing.T) {
	n, cfg := ownerSpots(t)
	const swimSpeed, dwarfBreath = 34, 48.0
	for name, pos := range map[string]Point{
		"hz215": {X: 65436, Y: -131807, Z: -4577},
		"hz288": {X: 65438, Y: -133372, Z: -4576},
		"hz359": {X: 65437, Y: -131847, Z: -4600},
		"hz542": {X: 65431, Y: -132400, Z: -4600},
		"hz553": {X: 65437, Y: -133022, Z: -4578},
		"hz734": {X: 65424, Y: -132281, Z: -4600},
	} {
		t.Run(name, func(t *testing.T) {
			now := t0
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, now)
			w.SetGround(n.Engine)
			w.SetWater(n.Water)
			w.Apply(botclient.UserInfo{ObjectID: selfID, RunSpeed: 150, WalkSpeed: 50, Running: true, HP: 1000, MaxHP: 1000}, now)
			w.Self.SwimSpeed, w.Self.CollisionHeight = swimSpeed, 23
			w.Apply(botclient.StopMove{ObjectID: selfID, Pos: pos}, now)
			var s *Spots
			wk := walk.New(w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n,
				walk.Hooks{
					WayFrom:  func(p walk.NavPoint) bool { return s.WayFrom(p) },
					GateFrom: func(p walk.NavPoint) bool { return s.GateFrom(p) },
				})
			s = New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Clock: fakeClock{}})
			feed := func(e botclient.Event) {
				wk.Observe(e, now)
				w.Apply(e, now)
			}
			a, ok := s.LeaveCutOff(now)
			if !ok || a.Kind() != botclient.ActUserCommand {
				t.Fatalf("first: %v %v, want /unstuck", a.Kind(), ok)
			}
			wk.Sent(a, now)
			feed(botclient.MagicSkillUse{CasterID: selfID, SkillID: 2099, HitTime: 5 * time.Minute})
			now = now.Add(5*time.Minute + time.Minute)
			started := time.Now()
			a, ok = s.LeaveCutOff(now)
			t.Logf("way off searched in %v", time.Since(started))
			if !ok || !s.Leaving() {
				t.Fatalf("after the recall: %v leaving %v, want the walk off", ok, s.Leaving())
			}
			wet, longest, moves, at := 0.0, 0.0, 0, pos
			for i := 0; s.Leaving(); i++ {
				if i > 4000 {
					t.Fatalf("still leaving after %d decisions, %d segments, at %v", i, moves, w.Self.Position(now))
				}
				if a.Kind() == botclient.ActMove {
					p := a.Payload()
					get := func(off int) int32 { return int32(binary.LittleEndian.Uint32(p[off:])) }
					to, from := Point{X: get(1), Y: get(5), Z: get(9)}, Point{X: get(13), Y: get(17), Z: get(21)}
					if !n.Engine.CanMove(int(from.X), int(from.Y), int(from.Z), int(to.X), int(to.Y), int(to.Z)) {
						t.Fatalf("segment %v to %v: the server's CanMove refuses it", from, to)
					}
					fl, tl := location.Location{X: int(from.X), Y: int(from.Y), Z: int(from.Z)}, location.Location{X: int(to.X), Y: int(to.Y), Z: int(to.Z)}
					if t0, t1, in := n.Water.Span(fl, tl); in {
						wet += (t1 - t0) * math.Sqrt(math.Pow(float64(to.X-from.X), 2)+math.Pow(float64(to.Y-from.Y), 2)+math.Pow(float64(to.Z-from.Z), 2))
					}
					longest = max(longest, wet)
					if !n.Water.Contains(tl.X, tl.Y, tl.Z) {
						wet = 0
					}
					moves++
					wk.Sent(a, now)
					answer := to
					answer.Z += 23
					feed(botclient.MoveToLocation{ObjectID: selfID, Origin: from, Dest: answer})
					at = to
					// The segment is walked out as the world models it.
					now = w.Self.Arrival().Add(time.Second)
				} else {
					now = now.Add(time.Second)
				}
				a, _ = s.LeaveCutOff(now)
			}
			here, ok := wk.Locate(w.Self.Position(now))
			t.Logf("%d segments, ends at %v (last click %v), longest swim %.0f", moves, here.At, at, longest)
			if !ok || !s.WayFrom(here) {
				t.Errorf("ends at %v: ground with no way", here.At)
			}
			if longest > swimSpeed*dwarfBreath {
				t.Errorf("longest swim %.0f, over a dwarf's breath %v", longest, swimSpeed*dwarfBreath)
			}
		})
	}
}
