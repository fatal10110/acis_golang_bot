package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const strandFare = 1500

// strandMember is a level 5 bot at its spot (levels 3-6, x 300) carrying adena, in the
// party of the leader of leaderLevel, reported at lead; slot puts it under a join order
// (a bot party), else the party is a player's. The near town farms it, the far town does
// not, and the far town's gatekeeper back asks strandFare.
func strandMember(t *testing.T, adena int32, slot bool, leaderLevel int32, lead Point, edit ...func(*botclient.BrainConfig)) *srig {
	t.Helper()
	r := newSRig(t, 5, adena, mapOf(nil, strandGates(strandFare)...), openNav(t), spotAt("home", 300, 0, 3, 6))
	r.cfg.Persona.Spots.MaxTravel, r.cfg.Persona.Spots.Wander = 2000, 5000
	for _, f := range edit {
		f(r.cfg)
	}
	if slot {
		r.p.SetSlot(joinSlot("Leader"))
	}
	r.window(leadID, 0, row(leadID, "Leader", leaderLevel), row(mateID2, "Mate", 5))
	r.report(leadID, lead, at(time.Second))
	return r
}

// TestStrandTick checks a member below its leader's level leaves the party once its
// leader stands where it would be stranded (#933): the town nearest the leader has no
// spot of its level and its adena does not pay the fare back from there. A bot party
// member clears its slot as left; either withdraws and holds the leader.
func TestStrandTick(t *testing.T) {
	far := Point{X: farTownX - 1000}
	tests := []struct {
		name   string
		adena  int32
		slot   bool
		level  int32
		lead   *Point
		edit   func(r *srig)
		leaves bool
	}{
		{name: "leader by a town of its level", level: 20, lead: &Point{X: 3000}},
		{name: "fare back carried", adena: strandFare, level: 20, lead: &far},
		{name: "one short of the fare back", adena: strandFare - 1, level: 20, lead: &far, leaves: true},
		{
			name: "no gatekeeper back", adena: 100000, level: 20, lead: &far, leaves: true,
			edit: func(r *srig) { r.cfg.Travel = mapOf(nil, strandGates(-1)...) },
		},
		{name: "leader not above its level", level: 5, lead: &far},
		{name: "leader not reported", level: 20},
		{name: "dead", level: 20, lead: &far, edit: func(r *srig) { r.w.Self.Dead = true }},
		{name: "bot party member", slot: true, level: 20, lead: &far, leaves: true},
		{name: "bot party member with the fare", adena: strandFare, slot: true, level: 20, lead: &far},
		{
			name: "member by the leader's town", level: 20, lead: &far,
			edit: func(r *srig) { r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: farTownX - 500}}, t0) },
		},
		{
			name: "known GM leader", level: 20, lead: &far,
			edit: func(r *srig) {
				r.cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{leadID}, Clock: r.clock})
				r.w.Apply(botclient.CharInfo{ObjectID: leadID, Name: "Leader", Pos: Point{X: 100}}, t0)
			},
		},
		{name: "already withdrawing", level: 20, lead: &far, edit: func(r *srig) { r.o.Withdraw() }},
		{name: "on a trip", level: 20, lead: &far, edit: func(r *srig) { r.tr.Begin(0, botclient.Destination{}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := strandMember(t, tt.adena, tt.slot, tt.level, Point{X: 100})
			if tt.lead != nil {
				r.report(leadID, *tt.lead, at(time.Second))
			} else {
				r.w.Party.Members[leadID].PosAt = time.Time{}
			}
			if tt.edit != nil {
				tt.edit(r)
			}
			was := r.o.Withdrawing()
			now := at(2 * time.Second)
			r.p.StrandTick(now)
			if got := r.p.StrandLeft("Leader", now); got != tt.leaves {
				t.Fatalf("StrandLeft = %v, want %v", got, tt.leaves)
			}
			if got := r.o.Withdrawing(); got != (tt.leaves || was) {
				t.Fatalf("withdrawing = %v, want %v", got, tt.leaves || was)
			}
			if tt.leaves && r.p.StrandLeft("Leader", now.Add(botclient.PartyStrandHold)) {
				t.Fatal("leader still held past PartyStrandHold")
			}
			if l := r.cfg.Link(); tt.slot && tt.leaves && (l.Party().Kind != 0 || l.PartyLeft() != "left") {
				t.Fatalf("slot %+v left %q: want the slot cleared as left", l.Party(), l.PartyLeft())
			}
		})
	}
}

// The places of #1225: the Turek spot is nearest Gludin, and its map region restarts
// in Gludio.
var (
	turek       = Point{X: -63281, Y: 101365}
	gludinGK    = Point{X: -80752, Y: 149776}
	gludioGK    = Point{X: -12736, Y: 122816}
	gludioSpawn = Point{X: -14288, Y: 122752}
)

// TestStrandTickRestartTown checks strandsAt judges where a death restarts the bot as
// well as where its walk ends (#1225): the leader at the Turek spot, a level 5 bot of
// the party, one spot of its level by one of the two towns, a gatekeeper either way for
// 1000. The bot is stranded where either town has no spot and no way back its adena
// pays.
func TestStrandTickRestartTown(t *testing.T) {
	const fare = 1000
	table := &restart.Table{Points: []restart.Point{{
		Name: "gludio_castle_town", MapRegions: []location.Point{{X: 18, Y: 21}},
		Points: []location.Location{{X: int(gludioSpawn.X), Y: int(gludioSpawn.Y)}},
	}}}
	for _, tt := range []struct {
		name   string
		spot   Point
		adena  int32
		leaves bool
	}{
		{name: "the spot by the restart town, the fare short", spot: gludioGK, adena: fare - 1, leaves: true},
		{name: "the spot by the restart town, the fare in hand", spot: gludioGK, adena: fare},
		{name: "the spot by the nearest town, the fare short", spot: gludinGK, adena: fare - 1, leaves: true},
		{name: "the spot by the nearest town, the fare in hand", spot: gludinGK, adena: fare},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gs := []gate{
				{npc: gkNear, at: gludioGK, dests: []gdest{{index: 0, at: gludinGK, price: fare}}},
				{npc: gkFar, at: gludinGK, dests: []gdest{{index: 0, at: gludioGK, price: fare}}},
			}
			r := newSRig(t, 5, tt.adena, mapOf(table, gs...), nil, datapack.Spot{
				Maker: "town", Center: datapack.Point{X: tt.spot.X, Y: tt.spot.Y}, MinLevel: 3, MaxLevel: 6, MaximumNPCs: 3,
			})
			r.window(leadID, 0, row(leadID, "Leader", 20), row(mateID2, "Mate", 5))
			r.report(leadID, turek, at(time.Second))
			if r.p.side.nearestTown(turek) == nil || *r.p.side.nearestTown(turek) != gludinGK || *r.tr.EscapeTown(turek) != gludioGK {
				t.Fatalf("the Turek spot: nearest %v, restart %v; want Gludin and Gludio", r.p.side.nearestTown(turek), r.tr.EscapeTown(turek))
			}
			now := at(2 * time.Second)
			r.p.StrandTick(now)
			if got := r.p.StrandLeft("Leader", now); got != tt.leaves {
				t.Fatalf("StrandLeft = %v, want %v", got, tt.leaves)
			}
		})
	}
}

// TestStrandLeft checks a leader whose party the bot left as stranding it is held for
// PartyStrandHold only, and a nil party holds none (#933).
func TestStrandLeft(t *testing.T) {
	r := strandMember(t, 0, false, 20, Point{X: farTownX - 1000})
	now := at(2 * time.Second)
	r.p.StrandTick(now)
	for _, tt := range []struct {
		name   string
		leader string
		at     time.Time
		want   bool
	}{
		{"held", "Leader", now.Add(time.Minute), true},
		{"another leader", "Other", now, false},
		{"past the hold", "Leader", now.Add(botclient.PartyStrandHold), false},
	} {
		if got := r.p.StrandLeft(tt.leader, tt.at); got != tt.want {
			t.Errorf("%s: StrandLeft = %v, want %v", tt.name, got, tt.want)
		}
	}
	var none *Party
	if none.StrandLeft("Leader", now) {
		t.Error("a nil party holds a leader")
	}
}
