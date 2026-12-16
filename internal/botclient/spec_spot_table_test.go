package botclient_test

// The spot table (FE3b, #1111): what a solo stay feeds it, and that a bot
// with the table but nothing in it plays as one without.

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// tableSpec is a farming bot (farming) over a spot table, with no outcome
// queue: the table alone turns the stay's bookkeeping on.
func tableSpec(t *testing.T) (*spec, *botclient.SpotTable) {
	t.Helper()
	cfg := specConfig()
	table := botclient.NewSpotTable(1)
	cfg.SpotTable = table
	// The bot has nothing to fight in the spec: it does not give the spot up
	// for that within the spec's hours.
	cfg.Persona.Spots.Idle = 4 * time.Hour
	return farming(t, cfg, newSpec), table
}

// stays plays s on for d, a harmless event every minute, so the stay hears
// of the time that passed.
func (s *spec) stays(d time.Duration) {
	s.t.Helper()
	for range int(d / time.Minute) {
		s.framesFor(time.Minute)
		s.feed(vitals(100, 100))
	}
}

// cell is the table's hours and deaths of the spec bot's own cell: the spot
// it holds, its level and its role.
func cell(s *spec, table *botclient.SpotTable) (hours, deaths float64) {
	return table.Cell(0, 20, botclient.DefaultPersona().Role, s.now)
}

// Features: spot table, spot outcomes.
//
// A solo stay feeds the table while it runs, every few minutes, and not at its
// end alone: the hours of a survivor are in the table before it leaves.
func TestSpecSpotTableFedDuringStay(t *testing.T) {
	s, table := tableSpec(t)
	s.stays(3 * time.Minute)
	if h, _ := cell(s, table); h != 0 {
		t.Fatalf("%.3f hours after three minutes, want none before the first feed", h)
	}
	s.stays(4 * time.Minute)
	h, d := cell(s, table)
	if h < 4.9/60 || h > 8.0/60 || d != 0 {
		t.Fatalf("%.3f hours, %v deaths after seven minutes in the stay, want its first five to eight minutes and no death", h, d)
	}
	s.stays(5 * time.Minute)
	if h2, _ := cell(s, table); h2 <= h {
		t.Fatalf("%.3f hours after twelve minutes, want more than %.3f: the table is fed again", h2, h)
	}
}

// Features: spot table, death record, spots.
//
// A death to a monster is in the table when it ends the stay, with the hours
// the stay had run: the Die clears the attackers its killer is read from.
func TestSpecSpotTableMonsterDeath(t *testing.T) {
	s, table := tableSpec(t)
	s.stays(2 * time.Minute)
	s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
	s.feed(hitBy(firstWolf)...)
	s.feed(selfDie)
	h, d := cell(s, table)
	if d != 1 || h < 1.0/60 {
		t.Fatalf("%.3f hours, %v deaths, want the stay's hours and one death", h, d)
	}
}

// Features: spot table, spot outcomes.
//
// A death to a player is not the spot's: it is not in the table, though the
// stay's hours before it are.
func TestSpecSpotTablePvPDeath(t *testing.T) {
	const foe int32 = 0x10000fff
	s, table := tableSpec(t)
	s.stays(2 * time.Minute)
	s.feed(botclient.CharInfo{ObjectID: foe, Name: "Foe", PvPFlag: 1, Pos: botclient.Point{X: 30}})
	s.feed(hitBy(foe)...)
	s.feed(selfDie)
	h, d := cell(s, table)
	if d != 0 || h < 1.0/60 {
		t.Fatalf("%.3f hours, %v deaths, want the stay's hours and no death", h, d)
	}
}

// Features: spot table, spot outcomes.
//
// A death to nothing that attacked the bot (a fall, the water) is not a
// monster's.
func TestSpecSpotTableDeathWithoutAttacker(t *testing.T) {
	s, table := tableSpec(t)
	s.stays(2 * time.Minute)
	s.feed(selfDie)
	if _, d := cell(s, table); d != 0 {
		t.Fatalf("%v deaths, want none", d)
	}
}

// Features: spot table, spots.
//
// A death to nothing that attacked the bot is not a monster's even when the
// bot had a monster targeted.
func TestSpecSpotTableDeathWithTarget(t *testing.T) {
	s, table := tableSpec(t)
	s.stays(2 * time.Minute)
	s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
	s.feed(botclient.MyTargetSelected{ObjectID: firstWolf})
	s.feed(selfDie)
	if _, d := cell(s, table); d != 0 {
		t.Fatalf("%v deaths, want none: nothing hit the bot", d)
	}
}

// Features: spot table, party.
//
// A stay that was in a party is not solo: the hours before the party count
// and nothing after it, a death in it included.
func TestSpecSpotTablePartyStay(t *testing.T) {
	s, table := tableSpec(t)
	s.stays(6 * time.Minute)
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{member(abelID, "Abel")}})
	before, _ := cell(s, table)
	if before <= 0 {
		t.Fatal("the solo hours before the party are not in the table")
	}
	s.stays(10 * time.Minute)
	s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
	s.feed(hitBy(firstWolf)...)
	s.feed(selfDie)
	// The cell only decays from here on.
	if h, d := cell(s, table); h > before || d != 0 {
		t.Fatalf("%.3f hours, %v deaths, want at most %.3f hours and none: the stay was in a party", h, d, before)
	}
}

// Features: spot table, spots.
//
// A bot with a table that has met no death plays as one with none: the same
// frames from the same events, while the table gathers its hours.
func TestSpecSpotTableNoDeathChangesNothing(t *testing.T) {
	play := func(table *botclient.SpotTable) []botwire.ClientPacket {
		cfg := specConfig()
		cfg.SpotTable = table
		cfg.Persona.Spots.Idle = 4 * time.Hour
		s := farming(t, cfg, newSpec)
		var frames []botwire.ClientPacket
		for range 12 {
			frames = append(frames, s.framesFor(time.Minute)...)
			s.feed(vitals(100, 100))
		}
		s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
		s.feed(hitBy(firstWolf)...)
		return append(frames, s.framesFor(time.Minute)...)
	}
	table := botclient.NewSpotTable(1)
	with, without := play(table), play(nil)
	if h, _ := table.Cell(0, 20, botclient.DefaultPersona().Role, specStart.Add(30*time.Minute)); h <= 0 {
		t.Fatal("the table gathered nothing")
	}
	if len(with) == 0 || !reflect.DeepEqual(with, without) {
		t.Fatalf("frames differ with a table that holds hours and no death:\n%v\n%v", with, without)
	}
}

// valuedSpots are two spots of orc lieutenants the hunter fits, the near one
// at 700 with a kill worth little, the far one at 1500 worth much: the spot
// value ranks the far one first, the walk the near one.
func valuedSpots(t *testing.T, table *botclient.SpotTable, worth bool) botclient.BrainConfig {
	t.Helper()
	far := packSpot("far", 1500)
	far.Mobs[0].NPCID = 2
	far.Monsters = far.Mobs
	cfg := onSpots(t, packSpot("near", 700), far)
	if worth {
		botclient.SetKillValues(cfg.Travel, map[int32]float64{1: 10, 2: 100})
	}
	cfg.SpotTable = table
	return cfg
}

// Features: spot table, spots.
//
// The spot value a hunter claims by is scaled by the deaths an hour the
// table holds of each spot, for the hunter's level band and role: a spot
// that kills is passed over for the one that pays less, and only that. A
// table with nothing in it, one with the deaths of another band or role and
// one at a price of 0 claim as no table does, and the hunter whose spots have
// no value, ranked by the walk alone, takes the near one whatever the table
// says of it.
func TestSpecSpotTableClaim(t *testing.T) {
	role := botclient.HunterPersona().Role
	deadly := func(spot int, level int32, role botclient.Role) func(*botclient.SpotTable) {
		return func(tb *botclient.SpotTable) {
			tb.Feed(spot, level, role, 100, 5000, specStart)
			tb.Feed(1-spot, level, role, 100, 0, specStart)
		}
	}
	for _, tt := range []struct {
		name  string
		price float64
		worth bool
		feed  func(*botclient.SpotTable)
		want  int32
	}{
		{name: "no deaths: the value ranks", price: 1, worth: true, want: 1500},
		{name: "the far spot kills", price: 1, worth: true, feed: deadly(1, hunterLevel, role), want: 700},
		{name: "the near spot kills: the far one stays", price: 1, worth: true, feed: deadly(0, hunterLevel, role), want: 1500},
		{name: "the far spot kills at a price of 0", price: 0, worth: true, feed: deadly(1, hunterLevel, role), want: 1500},
		{name: "the far spot kills another band", price: 1, worth: true, feed: deadly(1, hunterLevel+10, role), want: 1500},
		{name: "the far spot kills another role", price: 1, worth: true, feed: deadly(1, hunterLevel, botclient.RoleSupport), want: 1500},
		{name: "the near spot kills and no value ranks: the walk", price: 1, feed: deadly(0, hunterLevel, role), want: 700},
		{name: "the far spot kills and no value ranks: the walk", price: 1, feed: deadly(1, hunterLevel, role), want: 700},
	} {
		t.Run(tt.name, func(t *testing.T) {
			table := botclient.NewSpotTable(tt.price)
			if tt.feed != nil {
				tt.feed(table)
			}
			s := newSpec(t, valuedSpots(t, table, tt.worth))
			s.enter(armedHunter())
			s.walksToSpot(tt.want)
		})
	}
}
