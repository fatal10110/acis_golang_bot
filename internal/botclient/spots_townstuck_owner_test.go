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
// village costs 9,200): the pick finds nothing and says so (noSpotNone,
// noSpotUnfit for the pre-nuke orcs).
// With 20,000 adena the ones a spot fits by the model take the trip. It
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
			b := stuck(300)
			if _, ok := b.ruleSpot(now); ok || b.spot.farming() || b.trip.v.active() {
				t.Fatalf("300 adena: spot %v, trip %v, want none", b.spot.farming(), b.trip.v.active())
			}
			// An orc mystic before its nuke at 7 (preNuke) fits no spot by
			// its melee: no trip at any price, and the reason says so.
			bd := b.build()
			want := noSpotNone
			if b.preNuke(&bd) {
				want = noSpotUnfit
			}
			if why := b.spotWhy(); why != want {
				t.Fatalf("300 adena: spotWhy = %q, want %q", why, want)
			}
			// With the adena, the bots a spot of their level fits by the
			// model take the trip; an orc mystic before its nuke at 7
			// (preNuke) fits none by its melee and takes no trip at any price.
			b = stuck(20000)
			b.ruleSpot(now)
			bd = b.build()
			if trip := b.trip.v.active(); trip == b.preNuke(&bd) {
				t.Fatalf("20,000 adena: trip %v, pre-nuke %v", trip, b.preNuke(&bd))
			}
			if b.trip.v.active() {
				t.Logf("20,000 adena: teleports from %d to %+v for %d", b.trip.v.npcID, b.trip.dest.at, b.trip.dest.price)
			}
		})
	}
}
