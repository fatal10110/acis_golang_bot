package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The geometry of the trip tests, on the split navigation: the gatekeeper stands at x
// 2000 of the bot's side of the wall and takes it across it to x 9000 for 1000, where the
// spot of its level lies (x 8700) by the second town (x 9100).
const (
	tripGate = 2000
	tripDest = 9000
	tripFee  = 1000
)

// tripGates are the two towns' gatekeepers: the first's destination index 2 is across
// the wall, the second's takes the bot back.
func tripGates() []gate {
	return []gate{
		{npc: gkNear, at: Point{X: tripGate}, dests: []gdest{{index: 2, at: Point{X: tripDest}, price: tripFee}}},
		{npc: gkFar, at: Point{X: 9100}, dests: []gdest{{index: 0, at: Point{X: tripGate + 50}, price: 900}}},
	}
}

// memberRig is a level 20 bot carrying adena under a join order to Leader, a member of
// the party of the Leader standing at the gatekeeper in sight; farms says whether the
// spot of its level lies by the destination.
func memberRig(t *testing.T, adena int32, farms bool) *srig {
	t.Helper()
	hi := 21
	if !farms {
		hi = 5
	}
	r := newSRig(t, 20, adena, mapOf(nil, tripGates()...), splitNav(t), spotAt("far", 8700, 0, 1, hi))
	r.cfg.Persona.Travel.Gap = time.Minute
	r.p.SetSlot(joinSlot("Leader"))
	r.window(leadID, row(leadID, "Leader", 25))
	r.w.Apply(botclient.CharInfo{ObjectID: leadID, Name: "Leader", Pos: Point{X: tripGate}, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
	return r
}

// jump is the leader's TeleportToLocation to x, fed ahead of the world's Apply.
func (r *srig) jump(x int32, fast bool, now time.Time) {
	r.t.Helper()
	r.p.PartyTripEvent(botclient.TeleportToLocation{ObjectID: leadID, Pos: Point{X: x}, Fast: fast}, now)
}

// left reports whether the bot cleared its slot as left.
func (r *srig) left() bool {
	l := r.cfg.Link()
	return l.Party().Kind == 0 && l.PartyLeft() == "left"
}

// TestPartyTripEvent checks a join member answers its bot leader jumping by gatekeeper
// (#915, #946): a member carrying the fee and free of karma takes the same destination of
// the same gatekeeper, and one that cannot, or whose adena past the fee does not pay its
// way back from there, leaves the party; a carried member is asked the fee only.
func TestPartyTripEvent(t *testing.T) {
	for _, tt := range []struct {
		name    string
		adena   int32
		farms   bool
		carried bool
		edit    func(r *srig)
		x       int32
		fast    bool
		follows bool
		leaves  bool
		broke   bool
	}{
		{name: "the fee carried", adena: tripFee, farms: true, x: tripDest, follows: true},
		{name: "one short of the fee", adena: tripFee - 1, farms: true, x: tripDest, leaves: true},
		{name: "karma", adena: tripFee, farms: true, x: tripDest, leaves: true, edit: func(r *srig) { r.w.Self.Karma = 5 }},
		{name: "no way back from there", adena: tripFee, x: tripDest, leaves: true},
		{name: "no way back, carried", adena: tripFee, carried: true, x: tripDest, follows: true},
		{name: "short of the fee, carried", adena: tripFee - 1, carried: true, x: tripDest, leaves: true},
		{name: "the fare back too", adena: tripFee + 900, x: tripDest, follows: true, edit: homeByTheFirstTown},
		{name: "one short of the fare back", adena: tripFee + 899, x: tripDest, leaves: true, edit: homeByTheFirstTown},
		{name: "a teleport of no gatekeeper", adena: tripFee, farms: true, x: 50000},
		{name: "a fast teleport", adena: tripFee, farms: true, x: tripDest, fast: true},
		{name: "a player's party", adena: tripFee, farms: true, x: tripDest, edit: func(r *srig) { r.p.Unparty() }, follows: true},
		{name: "a player's party, short of the fee", adena: tripFee - 1, farms: true, x: tripDest, edit: func(r *srig) { r.p.Unparty() }, broke: true},
		{name: "a player's party, no way back", adena: tripFee, x: tripDest, edit: func(r *srig) { r.p.Unparty() }, follows: true},
		{
			name: "gatekeeper trip feature off", adena: tripFee, farms: true, x: tripDest,
			edit: func(r *srig) { r.cfg.Persona.Features = 1 << botclient.FeatureParty },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := memberRig(t, tt.adena, tt.farms)
			r.p.side.strand.carried = tt.carried
			if tt.edit != nil {
				tt.edit(r)
			}
			r.jump(tt.x, tt.fast, at(time.Second))
			if got := r.tr.Active() && r.tr.Follow(); got != tt.follows {
				t.Fatalf("follows its leader's trip = %v, want %v", got, tt.follows)
			}
			if tt.follows && r.tr.Dest().Index() != 2 {
				t.Fatalf("destination %d, want 2", r.tr.Dest().Index())
			}
			if got := r.left(); got != tt.leaves {
				t.Fatalf("left the party = %v, want %v", got, tt.leaves)
			}
			if got := r.d.Watch().Broke; got != tt.broke {
				t.Fatalf("waits out the loss = %v, want %v", got, tt.broke)
			}
		})
	}
}

// homeByTheFirstTown puts the one spot of the bot's level by the first town, where the
// second town's gatekeeper takes it back for 900.
func homeByTheFirstTown(r *srig) {
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("home", 1500, 0, 18, 21)}, 1)
}

// TestPartyTripEventOwnTrip checks a join member's own gatekeeper trip ends first (#1024):
// its leader's jump is then followed; a trip another rule owns stays.
func TestPartyTripEventOwnTrip(t *testing.T) {
	for _, tt := range []struct {
		name    string
		edit    func(r *srig)
		follows bool
	}{
		{name: "its own trip", follows: true},
		{name: "an arena trip", edit: func(r *srig) { r.arena = true }},
		{name: "its leader's trip already", edit: func(r *srig) { r.tr.End(t0, 0); r.tr.BeginFollow(0, botclient.Destination{}) }, follows: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := memberRig(t, tripFee, true)
			r.tr.Begin(0, botclient.Destination{})
			if tt.edit != nil {
				tt.edit(r)
			}
			r.jump(tripDest, false, at(time.Second))
			if got := r.tr.Active() && r.tr.Follow(); got != tt.follows {
				t.Fatalf("on its leader's trip = %v, want %v", got, tt.follows)
			}
		})
	}
}

// TestEndJoinTrip checks a gatekeeper trip of the bot's own ends once it is a join member
// of its bot party (#1024); its leader's trip, an arena trip, a leader's own trip and a
// player's party member's trip stay.
func TestEndJoinTrip(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(r *srig)
		ends bool
	}{
		{name: "its own trip", ends: true},
		{name: "its leader's trip", edit: func(r *srig) { r.tr.End(t0, 0); r.tr.BeginFollow(0, botclient.Destination{}) }},
		{name: "an arena trip", edit: func(r *srig) { r.arena = true }},
		{name: "a player's party", edit: func(r *srig) { r.p.Unparty() }},
		{name: "a lead slot", edit: func(r *srig) { r.p.SetSlot(leadSlot("Leader")) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := memberRig(t, tripFee, true)
			r.tr.Begin(0, botclient.Destination{})
			if tt.edit != nil {
				tt.edit(r)
			}
			r.p.EndJoinTrip(at(time.Second))
			if got := !r.tr.Active(); got != tt.ends {
				t.Fatalf("trip ended = %v, want %v", got, tt.ends)
			}
		})
	}
}

// TestCannotFollow checks a member of its bot party leaves it when it cannot follow its
// leader's trip, and a member of a player's party stays and waits out the loss (#941).
func TestCannotFollow(t *testing.T) {
	r := memberRig(t, 0, true)
	r.p.CannotFollow("short", tripFee)
	if !r.left() {
		t.Fatal("a bot party member stayed")
	}
	r = memberRig(t, 0, true)
	r.p.Unparty()
	r.p.CannotFollow("short", tripFee)
	if !r.d.Watch().Broke {
		t.Fatal("a player's party member did not wait out the loss")
	}
}

// tripToBotRig is memberRig with the leader reported at x, out of sight.
func tripToBotRig(t *testing.T, adena int32, x int32) *srig {
	t.Helper()
	r := memberRig(t, adena, true)
	delete(r.w.Objects, leadID)
	r.report(leadID, Point{X: x}, t0)
	return r
}

// TestTripToBotLeader checks a join member of a bot party plans the gatekeeper trip to the
// town nearest its leader (#995): while the leader is out of sight and out of walking
// reach. No path its adena pays, or a fare that leaves its way back unpaid, takes it out of
// the party.
func TestTripToBotLeader(t *testing.T) {
	for _, tt := range []struct {
		name   string
		adena  int32
		x      int32
		edit   func(r *srig)
		trips  bool
		leaves bool
	}{
		{name: "the fare carried", adena: tripFee, x: 9500, trips: true},
		{name: "one short of the fare", adena: tripFee - 1, x: 9500, leaves: true},
		{name: "the leader on foot", adena: tripFee, x: 1500},
		{name: "the leader in sight", adena: tripFee, x: 9500, edit: func(r *srig) {
			r.w.Apply(botclient.CharInfo{ObjectID: leadID, Name: "Leader", Pos: Point{X: 9500}}, t0)
		}},
		{name: "carried", adena: tripFee, x: 9500, edit: func(r *srig) { r.p.side.strand.carried = true }},
		{name: "on its leader's trip", adena: tripFee, x: 9500, edit: func(r *srig) { r.tr.BeginFollow(0, botclient.Destination{}) }},
		{name: "an arena trip", adena: tripFee, x: 9500, edit: func(r *srig) { r.arena = true }},
		{name: "a lead slot", adena: tripFee, x: 9500, edit: func(r *srig) { r.p.SetSlot(leadSlot("Leader")) }},
		{name: "within the gap of its last trip", adena: tripFee, x: 9500, edit: func(r *srig) { r.tr.End(at(-time.Second), 0) }},
		{name: "the fare back too", adena: tripFee + 900, x: 9500, edit: homeByTheFirstTown, trips: true},
		{name: "one short of the fare back", adena: tripFee + 899, x: 9500, edit: homeByTheFirstTown, leaves: true},
		{name: "no way back from its leader's town", adena: tripFee, x: 9500, edit: func(r *srig) {
			r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("far", 8700, 0, 1, 5)}, 1)
		}, leaves: true},
		{name: "the leader lost, still reported", adena: tripFee, x: 9500, edit: func(r *srig) {
			// The leader's jump, seen by the watch the party window began.
			r.d.Event(botclient.PartySmallWindowAll{}, t0)
			r.d.Event(botclient.TeleportToLocation{ObjectID: leadID, Pos: Point{X: 9500}}, t0)
			if r.d.Watch().Lost.IsZero() {
				t.Fatal("the leader is not lost")
			}
		}},
		{name: "a supply trip", adena: tripFee, x: 9500, edit: supplyTripOn},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := tripToBotRig(t, tt.adena, tt.x)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.p.TripToBotLeader(at(time.Second))
			if got := r.tr.Price() == tripFee && r.tr.Follow(); got != tt.trips {
				t.Fatalf("planned the trip to its leader's town = %v, want %v", got, tt.trips)
			}
			if got := r.left(); got != tt.leaves {
				t.Fatalf("left the party = %v, want %v", got, tt.leaves)
			}
		})
	}
}

// supplyTripOn starts a supply trip of the member, the leader in reach of it (a join
// member reads its triggers beside its leader), then brings the bot back and reports the leader out of its reach.
func supplyTripOn(r *srig) {
	st := supplytrip.New(supplytrip.Deps{
		World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Walker: r.wk, Spots: r.sp, Status: r.st,
		Trip: r.tr, Death: r.d, Stand: (&kit.SitStand{}).Action,
	})
	st.Hooks().DemandFound = func() bool { return true }
	r.p.follow.d.SupplyTrip = st
	// A Scroll of Escape to read, so the trip lasts; out of town, the leader beside it.
	adena := view.Adena(r.w)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 0x30000060, TemplateID: adenaTpl, Count: int32(adena)}, {ObjectID: 0x30000061, TemplateID: scrollOfEscape, Count: 1},
	}}, t0)
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 25000}}, t0)
	r.report(leadID, Point{X: 25500}, t0)
	st.Rule(at(time.Second))
	if !st.Active() {
		r.t.Fatal("the supply trip did not start")
	}
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{}}, t0)
	r.report(leadID, Point{X: 9500}, t0)
}

// TestRegrouping checks the leader landed from a gatekeeper trip with bot members holds at
// the landing for them (#947): until every living bot member stands within GatherRange of
// it, at most GatherWait from the landing.
func TestRegrouping(t *testing.T) {
	gather := (botclient.LeadPolicy{}).WithDefaults()
	for _, tt := range []struct {
		name  string
		abel  *Point
		dead  bool
		at    time.Duration
		holds bool
	}{
		{name: "a member behind", abel: &Point{X: 2000}, holds: true},
		{name: "a member at the landing", abel: &Point{X: 500}},
		{name: "a member not reported yet", holds: true},
		{name: "a dead member", abel: &Point{X: 2000}, dead: true},
		{name: "the wait out", abel: &Point{X: 2000}, at: gather.GatherWait},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := classed(abelID, 20, 0, 0)
			if tt.dead {
				m.HP = 0
			}
			r := leaderRig(t, m)
			r.tr.Begin(0, botclient.Destination{})
			r.tr.Warped(t0)
			if tt.abel != nil {
				r.report(abelID, *tt.abel, t0)
			}
			if got := r.p.Regrouping(t0.Add(tt.at)); got != tt.holds {
				t.Fatalf("Regrouping = %v, want %v", got, tt.holds)
			}
			if !tt.holds && !r.tr.RegroupUntil().IsZero() {
				t.Fatal("the hold not ended with it")
			}
		})
	}
	var none *Party
	if none.Regrouping(t0) {
		t.Fatal("a nil party holds")
	}
}
