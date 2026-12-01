package botclient

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerTownStuck replays the five mystics of #905 on the owner's data:
// levels 4 to 7, Orc Mystic (49) and Elven Mystic (25), solo, death
// penalty 0, the support and town presets (RoleSupport, a town bot in its
// farming spell), where the home run left them standing for 13 hours in
// Gludio, Dion and Schuttgart with 300 adena. Every spot of their level
// (or, for an orc mystic before its nuke at 7, every starter spot) lies
// past Wander, and every teleport toward one costs more than they carry
// (Gludio to the elven village 9,200): without claimFar (FarWalk 0) the
// pick finds nothing and says so (noSpotNone). With it each claims a far
// spot that fits it in its SCC and walks there, every segment one the
// geodata lets through, until it stands at the spot. It reads the owner's
// geodata, so it skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE,
// BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and BOT_NAV_DATAPACK are set.
func TestOwnerTownStuck(t *testing.T) {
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
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	travel := NewTravelMap(dp, DefaultSupplyConfig())
	for _, tc := range []struct {
		name         string
		class, level int32
		town         bool
		pos          Point
	}{
		{"hz142", 49, 5, false, Point{X: -12303, Y: 122548, Z: -3100}},
		{"hz488", 25, 4, false, Point{X: -14505, Y: 124135, Z: -3100}},
		{"hz697", 25, 4, false, Point{X: -13221, Y: 123771, Z: -3100}},
		{"hz323", 49, 7, true, Point{X: 15694, Y: 142808, Z: -2700}},
		{"hz830", 49, 4, true, Point{X: 88253, Y: -140136, Z: -1800}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stuck := func(farWalk int32) *Brain {
				p := DefaultPersona()
				if tc.town {
					p = TownPersona()
				}
				p.IdleChance, p.Role, p.Spots.FarWalk = 0, RoleSupport, farWalk
				b, _, _ := newNavBrain(t, n, p, tc.pos)
				b.cfg.Spots, b.cfg.Travel = NewSpotRegistry(dp.Spots(), 1), travel
				s := &b.world.Self
				s.ClassID, s.Level = tc.class, tc.level
				m := charmodel.Model(charmodel.Build{Class: dp.Classes[tc.class], Level: int(tc.level), Mage: true})
				s.MaxHP, s.HP, s.MaxMP, s.MP = int32(m.MaxHP), int32(m.MaxHP), int32(m.MaxMP), int32(m.MaxMP)
				s.PAtk, s.MAtk, s.PAtkSpd, s.CastSpd = int32(m.PAtk), int32(m.MAtk), int32(m.PAtkSpd), int32(m.MAtkSpd)
				s.PDef, s.MDef, s.Accuracy, s.Evasion, s.Critical = int32(m.PDef), int32(m.MDef), int32(m.Accuracy), int32(m.Evasion), int32(m.Critical)
				s.RunSpeed = int32(m.RunSpeed)
				b.world.Apply(EtcStatusUpdate{}, t0)
				b.world.Apply(ItemList{Items: []Item{adenaStack(300)}}, t0)
				b.world.Skills = map[int32]KnownSkill{}
				for _, st := range b.build().Kit.Rotation {
					b.world.Skills[st.Skill] = KnownSkill{ID: st.Skill, Level: 1}
				}
				b.farmNow(t0)
				return b
			}
			now := at(time.Second)

			b := stuck(0)
			if _, ok := b.ruleSpot(now); ok || b.spot.farming() || b.trip.v.active() {
				t.Fatalf("FarWalk 0: spot %v, trip %v, want none", b.spot.farming(), b.trip.v.active())
			}
			if why := b.spotWhy(); why != noSpotNone {
				t.Fatalf("FarWalk 0: spotWhy = %q, want %q", why, noSpotNone)
			}

			b = stuck(defaultSpotPolicy().FarWalk)
			held := tc.pos
			for i := 0; ; i++ {
				if i > 3000 {
					t.Fatalf("not at the spot after 3000 decisions, at %+v", held)
				}
				a, ok := b.ruleSpot(now)
				if !b.spot.held {
					t.Fatalf("decision %d: no spot claimed (%q, walk %q)", i, b.spotWhy(), b.walk.failed())
				}
				if i == 0 {
					sp := &b.cfg.Spots.spots[b.spot.idx]
					if !b.persona.Spots.fits(sp, int(tc.level)) {
						t.Fatalf("claimed %s (levels %d-%d), not of level %d", sp.Maker, sp.MinLevel, sp.MaxLevel, tc.level)
					}
					t.Logf("claimed %s (levels %d-%d, lower %v) %.0f away", sp.Maker, sp.MinLevel, sp.MaxLevel, b.spot.lower, dist2D(tc.pos, b.spot.at))
				}
				if b.spot.arrived {
					t.Logf("at the spot after %d segments, %v", i, now.Sub(t0))
					break
				}
				if !ok || a.kind != actMove {
					t.Fatalf("decision %d: rule took %v, kind %v (walk %q), want a move", i, ok, a.kind, b.walk.failed())
				}
				if ok, err := b.send(a, now); !ok || err != nil {
					t.Fatalf("send: sent %v, %v", ok, err)
				}
				to := moveTarget(a.payload)
				head, from := toLoc(to), toLoc(held)
				head.Z += defaultCollisionHeight
				if !n.Engine.CanMove(from.X, from.Y, from.Z, head.X, head.Y, head.Z) {
					t.Fatalf("decision %d: the server stops the bot held at %+v short of %+v", i, held, to)
				}
				ans := segAnswer(moveOrigin(a.payload), to)
				b.handle([]Event{ans}, now)
				now, held = now.Add(b.world.Self.arrival().Sub(now)+positionTick+time.Millisecond), ans.Dest
			}
		})
	}
}
