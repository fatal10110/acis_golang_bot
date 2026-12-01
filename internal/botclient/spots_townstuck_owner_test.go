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
// Gludio, Dion and Schuttgart. Every spot of their level (or, for an orc
// mystic before its nuke at 7, every starter spot) lies past Wander, and
// with 300 adena no teleport toward one is paid (Gludio to the elven
// village costs 9,200). The far walk (#915) claims one past Wander only
// along a route that passes no aggressive spot outlevelling the bot: the
// claimed walk is checked again here; else, after half an hour of picks
// (spotRetry), the pick says why (noSpotRoute
// when a route was found and every one was unsafe, noSpotNone otherwise).
// With 20,000 adena every one takes the trip, the pre-nuke orcs toward a
// starter spot (starterTrip, #915). A party member led there with 300
// adena would be stranded, with 20,000 not (strandsAt, #933). It
// reads the owner's geodata, so it skips unless BOT_NAV_GEODATA,
// BOT_NAV_GEOENGINE, BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and
// BOT_NAV_DATAPACK are set.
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
			stuck := func(adena int32) *Brain {
				p := DefaultPersona()
				if tc.town {
					p = TownPersona()
				}
				p.IdleChance, p.Role = 0, RoleSupport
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
				b.world.Apply(ItemList{Items: []Item{adenaStack(adena)}}, t0)
				b.world.Skills = map[int32]KnownSkill{}
				for _, st := range b.build().Kit.Rotation {
					b.world.Skills[st.Skill] = KnownSkill{ID: st.Skill, Level: 1}
				}
				b.farmNow(t0)
				return b
			}
			now := at(time.Second)
			// A pick routes farRoutes far spots it has no verdict on; the
			// picks of the next half hour route the rest.
			b := stuck(300)
			// A member a party led here would be stranded (#933): the town
			// nearest has no spot of its level, and 300 adena pays no way
			// back from it, so it leaves such a party (partyStrandTick).
			if !b.strandsAt(tc.pos) {
				t.Fatal("300 adena: strandsAt = false, want a party member led here stranded")
			}
			for k := range 30 {
				if b.ruleSpot(now.Add(time.Duration(k) * spotRetry)); b.spot.held || b.trip.v.active() {
					break
				}
			}
			if b.trip.v.active() {
				t.Fatalf("300 adena: trip %+v, want none", b.trip.dest)
			}
			if b.spot.held {
				// The far walk: the route it claimed by is safe.
				here, _ := b.locate(tc.pos)
				c := b.spot.far[b.spot.idx]
				sp := &b.cfg.Spots.spots[b.spot.idx]
				if !c.safe || !c.routed {
					t.Fatalf("300 adena: far walk to %s on verdict %+v", sp.Maker, c)
				}
				t.Logf("300 adena: far walk to %s (%d,%d) levels %d-%d, %.0f off", sp.Maker, sp.Center.X, sp.Center.Y, sp.MinLevel, sp.MaxLevel,
					dist2D(here.at, Point{X: sp.Center.X, Y: sp.Center.Y}))
			} else if why := b.spotWhy(); why != noSpotRoute && why != noSpotNone {
				t.Fatalf("300 adena: spotWhy = %q, want the far walk's or the adena's reason", why)
			} else {
				t.Logf("300 adena: %s (%d far routes planned)", why, len(b.spot.far))
			}
			// With the adena every one takes the trip, a pre-nuke orc
			// (preNuke) toward a starter spot.
			b = stuck(20000)
			town := b.nearestTown(tc.pos)
			back, ok := b.wayBack(*town)
			if b.strandsAt(tc.pos) {
				t.Fatalf("20,000 adena: way back from %+v %d %v: a party member led here stranded", *town, back, ok)
			}
			t.Logf("20,000 adena: way back from %+v for %d", *town, back)
			b.ruleSpot(now)
			if !b.trip.v.active() {
				t.Fatalf("20,000 adena: no trip, spotWhy %q", b.spotWhy())
			}
			bd := b.build()
			t.Logf("20,000 adena: pre-nuke %v teleports from %d to %+v for %d", b.preNuke(&bd), b.trip.v.npcID, b.trip.dest.at, b.trip.dest.price)
		})
	}
}
