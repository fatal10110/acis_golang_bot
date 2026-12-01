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

// TestOwnerTownStranded replays the five mystics of #946 on the owner's
// data with the adena the home run on e6064ab showed them (125 to 1,037):
// levels 4 to 7, Orc Mystic (49) and Elven Mystic (25), in Gludio, Dion and
// Schuttgart, as Damage bots (the farmer preset) so that only the stranding
// lets them volunteer. Each gets a way out: the far walk (#915) claims a
// spot along a safe route, or, after half an hour of picks finding none,
// it is stranded (Status.Stranded), volunteers for the rooms and lists at
// once, and a party of a leader five levels above it, joined, carries it:
// led where it has no way back, it stays in the party (#946). With no
// party it stays in town with its reason. It reads the owner's geodata, so
// it skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE,
// BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and BOT_NAV_DATAPACK are set.
func TestOwnerTownStranded(t *testing.T) {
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
		adena        int32
		pos          Point
	}{
		{"hz488", 25, 4, 1022, Point{X: -14505, Y: 124135, Z: -3100}},
		{"hz697", 25, 4, 1037, Point{X: -13221, Y: 123771, Z: -3100}},
		{"hz142", 49, 5, 814, Point{X: -12303, Y: 122548, Z: -3100}},
		{"hz830", 49, 4, 1002, Point{X: 88253, Y: -140136, Z: -1800}},
		{"hz323", 49, 7, 125, Point{X: 15694, Y: 142808, Z: -2700}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := DefaultPersona()
			p.IdleChance, p.Role = 0, RoleDamage
			b, _, _ := newNavBrain(t, n, p, tc.pos)
			b.cfg.Spots, b.cfg.Travel = NewSpotRegistry(dp.Spots(), 1), travel
			b.cfg.PartyClaims = NewPartyClaims()
			s := &b.world.Self
			s.Name, s.ClassID, s.Level = tc.name, tc.class, tc.level
			m := charmodel.Model(charmodel.Build{Class: dp.Classes[tc.class], Level: int(tc.level), Mage: true})
			s.MaxHP, s.HP, s.MaxMP, s.MP = int32(m.MaxHP), int32(m.MaxHP), int32(m.MaxMP), int32(m.MaxMP)
			s.PAtk, s.MAtk, s.PAtkSpd, s.CastSpd = int32(m.PAtk), int32(m.MAtk), int32(m.PAtkSpd), int32(m.MAtkSpd)
			s.PDef, s.MDef, s.Accuracy, s.Evasion, s.Critical = int32(m.PDef), int32(m.MDef), int32(m.Accuracy), int32(m.Evasion), int32(m.Critical)
			s.RunSpeed = int32(m.RunSpeed)
			b.world.Apply(EtcStatusUpdate{}, t0)
			b.world.Apply(ItemList{Items: []Item{adenaStack(tc.adena)}}, t0)
			b.world.Skills = map[int32]KnownSkill{}
			for _, st := range b.build().Kit.Rotation {
				b.world.Skills[st.Skill] = KnownSkill{ID: st.Skill, Level: 1}
			}
			b.farmNow(t0)
			now := at(time.Second)
			for k := range 30 {
				if b.ruleSpot(now.Add(time.Duration(k) * spotRetry)); b.spot.held || b.trip.v.active() {
					break
				}
			}
			if b.trip.v.active() {
				t.Fatalf("%d adena: trip %+v, want none", tc.adena, b.trip.dest)
			}
			if b.spot.held {
				c := b.spot.far[b.spot.idx]
				if !c.safe || !c.routed {
					t.Fatalf("%d adena: far walk to %s on verdict %+v", tc.adena, b.cfg.Spots.spots[b.spot.idx].Maker, c)
				}
				t.Logf("%d adena: far walk to %s", tc.adena, b.cfg.Spots.spots[b.spot.idx].Maker)
				return
			}
			// No party: it stays in town, stranded, with its reason.
			if why := b.spotWhy(); !b.stranded() || why != noSpotRoute && why != noSpotNone {
				t.Fatalf("%d adena: stranded %v, spotWhy %q: want stranded with the adena's or the far walk's reason", tc.adena, b.stranded(), why)
			}
			late := now.Add(30 * spotRetry)
			if !b.mayVolunteer(late) {
				t.Fatal("a stranded Damage bot does not volunteer for the rooms")
			}
			if a, ok := b.ruleRooms(late); !ok || a.kind != actRoomList {
				t.Fatalf("ruleRooms = %v kind %d, want a list at once", ok, a.kind)
			}
			b.rooms = roomVolunteer{}
			// A party of a leader five levels above it, which leads it where
			// it has no way back: it is carried, not taken out.
			leader := Point{X: tc.pos.X + 60000, Y: tc.pos.Y}
			handleAt(t, b, late, PartySmallWindowAll{LeaderID: slotLeaderID, Loot: 1, Members: []PartyMember{
				{ObjectID: slotLeaderID, Name: "Leader", Level: tc.level + 5},
				{ObjectID: slotMateID, Name: "Mate", Level: tc.level + 4},
			}})
			if !b.partyStrand.carried || !b.cfg.PartyClaims.carries([]string{tc.name}) {
				t.Fatal("joined stranded, not carried")
			}
			reportLeader(t, b, late.Add(time.Second), leader)
			b.partyStrandTick(late.Add(2 * time.Second))
			if b.orders.withdraw || b.strandLeft("Leader", late.Add(2*time.Second)) {
				t.Fatal("carried member taken out of the party")
			}
		})
	}
}
