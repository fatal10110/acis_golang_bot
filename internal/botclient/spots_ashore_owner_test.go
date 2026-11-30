package botclient

import (
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerSwimAshore starts the three bots of #809 the home run left in
// the sea off Talking Island (WaterZone.xml 17_25_water1) where they stood,
// on the owner's data: hz509 and hz553 1640 and 1890 units of swim from the
// nearest landing, past one breath, and hz687 at the surface 153 units over
// the sea floor, above the zone's top, about 540 from its landing. At the
// swim speed the bot reads (#850: about 20 in water) and the template's 50,
// each claims a spot that fits it, swims out and walks on until it stands
// at its spot, every segment one the server walks straight from where it
// holds the bot: the reported position for the first, the head of the
// previous segment's end after it
// (move/creature.go resolvePathLocked: CanMove, and for a swimmer a floor
// at or below the target). hz687 also walks to gludio32_1725_01m1, the spot
// whose walk ended "unreachable: blocked" on the home run, as the only spot
// it may claim. It reads the owner's geodata, so it skips unless
// BOT_NAV_GEODATA, BOT_NAV_GEOENGINE, BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE
// (the nav cache built with the datapack's water) and BOT_NAV_DATAPACK (the
// xml directory) are set.
func TestOwnerSwimAshore(t *testing.T) {
	env := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set: the owner-geodata test runs locally only", k)
		}
		return v
	}
	files := NavFiles{
		Geodata: env("BOT_NAV_GEODATA"), Geoengine: env("BOT_NAV_GEOENGINE"),
		Cache: env("BOT_NAV_GEODATA_CACHE"), NavCache: env("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	xmlDir := env("BOT_NAV_DATAPACK")
	n, closeNav, err := OpenNav(files, xmlDir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer closeNav()
	d, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	spots := d.Spots()
	for _, tc := range []struct {
		name  string
		pos   Point
		level int32
		spot  string // the only spot the bot may claim; any when empty
	}{
		{"hz509", Point{X: -78270, Y: 250063, Z: -3886}, 1, ""},
		{"hz553", Point{X: -78014, Y: 249728, Z: -4311}, 1, ""},
		{"hz687", Point{X: -79196, Y: 248933, Z: -3751}, 2, ""},
		{"hz687-01m1", Point{X: -79196, Y: 248933, Z: -3751}, 2, "gludio32_1725_01m1"},
	} {
		pick := spots
		if tc.spot != "" {
			pick = nil
			for _, sp := range spots {
				if sp.Maker == tc.spot {
					pick = append(pick, sp)
				}
			}
			if len(pick) == 0 {
				t.Fatalf("no spot %s in the datapack", tc.spot)
			}
		}
		for _, swim := range []int32{20, 50} {
			t.Run(fmt.Sprintf("%s/swim%d", tc.name, swim), func(t *testing.T) {
				ownerSwimAshore(t, n, pick, tc.pos, tc.level, swim)
			})
		}
	}
}

func ownerSwimAshore(t *testing.T, n *Nav, spots []datapack.Spot, pos Point, level, swim int32) {
	p := DefaultPersona()
	p.IdleChance = 0
	b, _, reg := newNavBrain(t, n, p, pos)
	b.world.Self.Level, b.world.Self.SwimSpeed = level, swim
	b.cfg.Spots = NewSpotRegistry(spots, 1)
	held, landed := pos, false
	now := at(time.Second)
	for i := 0; ; i++ {
		if i > 400 {
			t.Fatalf("not at the spot after 400 decisions, at %+v (ashore %v)", held, landed)
		}
		a, ok := b.ruleSpot(now)
		if !b.spot.held {
			t.Fatalf("decision %d: no spot claimed (walk %q)", i, b.walk.failed())
		}
		if b.spot.arrived {
			if !landed {
				t.Fatalf("at the spot %s, at %+v, never ashore", spots[b.spot.idx].Maker, held)
			}
			t.Logf("at the spot %s, at %+v, after %d segments", spots[b.spot.idx].Maker, held, i)
			break
		}
		if !ok || a.kind != actMove {
			t.Fatalf("decision %d: rule took %v, kind %v (walk %q), want a move", i, ok, a.kind, b.walk.failed())
		}
		if ok, err := b.send(a, now); !ok || err != nil {
			t.Fatalf("send: sent %v, %v", ok, err)
		}
		to := moveTarget(a.payload)
		head := toLoc(to)
		head.Z += defaultCollisionHeight
		from := toLoc(held)
		open := n.Engine.CanMove(from.X, from.Y, from.Z, head.X, head.Y, head.Z)
		if n.Water.Contains(from.X, from.Y, from.Z) {
			open = open && n.Engine.HasLayerAtOrBelow(head.X, head.Y, head.Z)
		}
		if !open {
			t.Fatalf("decision %d: the server stops the bot held at %+v short of %+v", i, held, to)
		}
		ans := segAnswer(moveOrigin(a.payload), to)
		b.handle([]Event{ans}, now)
		now, held = now.Add(b.world.Self.arrival().Sub(now)+positionTick+time.Millisecond), ans.Dest
		if here, ok := b.locate(b.standing(now)); ok && !landed && here.m.Kind() == nav.InSCC && !n.Water.Contains(int(here.at.X), int(here.at.Y), int(here.at.Z)) {
			landed = true
			t.Logf("ashore at %+v after %d segments, spot %s", here.at, i+1, spots[b.spot.idx].Maker)
		}
	}
	if s := reg.Collect(now); s.NavBlocked+s.NavDesync != 0 {
		t.Errorf("blocked %d desync %d, want none", s.NavBlocked, s.NavDesync)
	}
}
