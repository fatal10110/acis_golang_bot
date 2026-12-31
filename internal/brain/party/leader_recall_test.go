package party

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The recall tests shrink Spots.MaxTravel to 1000: the member at x 0 then stands
// farther from the gatekeeper at x 2000 than its trip search walks, and its Scroll of
// Escape lands it by that gatekeeper's town.
const (
	shortReach = 1000
	soeObj     = 0x30000061
)

// strandedRig is tripToBotRig with the member out of every gatekeeper's reach,
// carrying adena and, with scroll, one Scroll of Escape.
func strandedRig(t *testing.T, adena int32, scroll bool) *srig {
	t.Helper()
	r := tripToBotRig(t, adena, 9500)
	r.cfg.Persona.Spots.MaxTravel = shortReach
	if scroll {
		r.pack(adena, 1)
	}
	return r
}

// pack gives the bot adena and scrolls Scrolls of Escape, nothing else.
func (r *srig) pack(adena, scrolls int32) {
	items := []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaTpl, Count: adena}}
	if scrolls > 0 {
		items = append(items, botclient.Item{ObjectID: soeObj, TemplateID: scrollOfEscape, Count: scrolls})
	}
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

// reads reports whether rule "follow" reads the Scroll of Escape at now, and sends
// the use through the hook when it does.
func (r *srig) reads(now time.Time) bool {
	a, _ := r.p.Follow(now)
	if a.Kind() != botclient.ActUseItem || a.Item() != scrollOfEscape {
		return false
	}
	r.p.RecallSent(a, now)
	return true
}

// TestStrandedRecall checks a join member too far from every gatekeeper reads one
// Scroll of Escape toward its leader's town instead of leaving the party, holds while it
// casts, and takes the gatekeeper trip from where it lands (#1720).
func TestStrandedRecall(t *testing.T) {
	r := strandedRig(t, tripFee, true)
	r.p.TripToBotLeader(at(time.Second))
	if r.left() || r.tr.Active() {
		t.Fatalf("left = %v, trip = %v before the recall", r.left(), r.tr.Active())
	}
	if !r.reads(at(time.Second)) {
		t.Fatal("rule follow read no Scroll of Escape")
	}
	// The cast runs, one scroll spent of the two: it holds, reads no other and stays.
	r.pack(tripFee, 1)
	r.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2013, Level: 1, HitTime: 20 * time.Second}, at(time.Second))
	for _, d := range []time.Duration{2 * time.Second, 22 * time.Second, 40 * time.Second} {
		r.p.TripToBotLeader(at(d))
		if a, ok := r.p.Follow(at(d)); !ok || a.Kind() != (Action{}).Kind() {
			t.Fatalf("at %v rule follow = %v %v, want a hold", d, a.Kind(), ok)
		}
		if r.left() {
			t.Fatalf("left the party at %v, the recall under way", d)
		}
	}
	// It lands by the gatekeeper.
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: tripGate - 100}, Fast: true}, at(41*time.Second))
	r.p.TripToBotLeader(at(42 * time.Second))
	if r.left() || !r.tr.Follow() || r.tr.Price() != tripFee {
		t.Fatalf("after the recall: left = %v, follows = %v, price = %d", r.left(), r.tr.Follow(), r.tr.Price())
	}
	if n := strings.Count(r.logs.String(), "recalling to take a gatekeeper"); n != 1 {
		t.Fatalf("recall lines = %d, want 1", n)
	}
}

// TestStrandedRecallGate checks when a stranded member recalls, waits, or leaves with
// its reason.
func TestStrandedRecallGate(t *testing.T) {
	attacked := func(r *srig) {
		r.w.Apply(botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, at(time.Second))
	}
	for _, tt := range []struct {
		name   string
		adena  int32
		scroll bool
		edit   func(r *srig)
		reads  bool
		logs   string // the leave line's reason, none for a member that stays
	}{
		{name: "a scroll and the fare", adena: tripFee, scroll: true, reads: true},
		{name: "no scroll", adena: tripFee, logs: "reason=no_gatekeeper_in_reach"},
		{name: "one short of the fare from where it lands", adena: tripFee - 1, scroll: true, logs: "reason=no_gatekeeper_in_reach"},
		{
			name: "one short of the way back", adena: tripFee + 899, scroll: true, edit: homeByTheFirstTown,
			logs: "reason=no_gatekeeper_in_reach",
		},
		{name: "the way back too", adena: tripFee + 900, scroll: true, edit: homeByTheFirstTown, reads: true},
		{name: "a landing in walking reach of the leader's town", scroll: true, reads: true, edit: func(r *srig) {
			// Across the wall, its leader's town lies in walking reach of the town the
			// scroll lands it in.
			r.cfg.Persona.Spots.MaxTravel = 5000
			r.cfg.Travel = mapOf(nil, gate{npc: gkNear, at: Point{X: 8600}, dests: []gdest{{index: 1, at: Point{X: 12500}, price: 1}}},
				gate{npc: gkFar, at: Point{X: 12500}, dests: []gdest{{index: 0, at: Point{X: 8600}, price: 1}}})
			r.report(leadID, Point{X: 13500}, t0)
		}},
		{name: "karma", adena: tripFee, scroll: true, edit: func(r *srig) { r.w.Self.Karma = 1 }, logs: "reason=karma"},
		{name: "under attack", adena: tripFee, scroll: true, edit: attacked},
		{name: "a trip under way", adena: tripFee, scroll: true, edit: func(r *srig) { r.tr.Begin(0, botclient.Destination{}) }},
		{name: "a supply trip", adena: tripFee, scroll: true, edit: func(r *srig) {
			supplyTripOn(r)
			r.pack(tripFee, 1)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := strandedRig(t, tt.adena, tt.scroll)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.p.TripToBotLeader(at(time.Second))
			if got := r.reads(at(time.Second)); got != tt.reads {
				t.Fatalf("read the scroll = %v, want %v", got, tt.reads)
			}
			if got := r.left(); got != (tt.logs != "") {
				t.Fatalf("left the party = %v, want %v:\n%s", got, tt.logs != "", r.logs.String())
			}
			if !strings.Contains(r.logs.String(), tt.logs) {
				t.Fatalf("log lacks %q:\n%s", tt.logs, r.logs.String())
			}
		})
	}
}

// TestStrandedRecallSteps checks the recall stands a seated member up first, reads no
// more once its leader is in sight again, and takes the member out of the party when it
// took it nowhere.
func TestStrandedRecallSteps(t *testing.T) {
	t.Run("seated", func(t *testing.T) {
		r := strandedRig(t, tripFee, true)
		r.w.Self.Sitting = true
		r.p.TripToBotLeader(at(time.Second))
		a, ok := r.p.Follow(at(time.Second))
		if want := (&kit.SitStand{}).Action(at(time.Second)); !ok || a.Kind() != want.Kind() {
			t.Fatalf("rule follow = %v %v, want the stand up", a.Kind(), ok)
		}
	})
	t.Run("the leader back in sight", func(t *testing.T) {
		r := strandedRig(t, tripFee, true)
		r.p.TripToBotLeader(at(time.Second))
		r.w.Apply(botclient.CharInfo{ObjectID: leadID, Name: "Leader", Pos: Point{X: 9500}}, t0)
		r.p.TripToBotLeader(at(2 * time.Second))
		if r.reads(at(2 * time.Second)) {
			t.Fatal("read the scroll, the leader in sight")
		}
	})
	t.Run("nowhere", func(t *testing.T) {
		r := strandedRig(t, tripFee, true)
		r.p.TripToBotLeader(at(time.Second))
		if !r.reads(at(time.Second)) {
			t.Fatal("read no scroll")
		}
		r.p.TripToBotLeader(at(time.Second + escapeRetry))
		if !r.left() || !strings.Contains(r.logs.String(), "recalled=true") {
			t.Fatalf("left = %v:\n%s", r.left(), r.logs.String())
		}
		if view.Adena(r.w) != tripFee {
			t.Fatal("the adena changed")
		}
	})
}

// TestWhyNoTrip checks the reason of each search that plans nothing.
func TestWhyNoTrip(t *testing.T) {
	town := Point{X: 9100}
	across := []gate{
		{npc: gkNear, at: Point{X: 9100}, dests: []gdest{{index: 1, at: Point{X: 12000}, price: 10}}},
		{npc: gkFar, at: Point{X: 12000}, dests: []gdest{{index: 0, at: Point{X: 9100}, price: 10}}},
	}
	for _, tt := range []struct {
		name  string
		adena int32
		town  Point
		edit  func(r *srig)
		want  noTrip
	}{
		{name: "fare", adena: tripFee - 1, town: town, want: noTrip{reason: noTripFare, fare: tripFee}},
		{
			name: "over MaxPrice", adena: tripFee, town: town,
			edit: func(r *srig) { r.cfg.Persona.Travel.MaxPrice = tripFee - 1 },
			want: noTrip{reason: noTripFare, fare: tripFee},
		},
		{
			name: "no trips", adena: tripFee, town: town,
			edit: func(r *srig) { r.cfg.Persona.Travel.MaxPrice = 0 },
			want: noTrip{reason: noTripOff},
		},
		{
			name: "karma", adena: tripFee, town: town,
			edit: func(r *srig) { r.w.Self.Karma = 1 },
			want: noTrip{reason: noTripKarma},
		},
		{
			name: "out of reach", adena: tripFee, town: town,
			edit: func(r *srig) { r.cfg.Persona.Spots.MaxTravel = shortReach },
			want: noTrip{reason: noTripReach, gatekeeper: tripGate},
		},
		{
			name: "shunned", adena: tripFee, town: town,
			edit: func(r *srig) { r.cfg.Persona.Spots.MaxTravel = 3000; r.tr.Shun(0, at(time.Hour)) },
			want: noTrip{reason: noTripShunned},
		},
		{name: "no teleport lands there", adena: tripFee, town: Point{X: 30000}, want: noTrip{reason: noTripTown}},
		{
			name: "no way", adena: tripFee, town: Point{X: 12000},
			edit: func(r *srig) {
				r.cfg.Travel = mapOf(nil, across...)
				r.cfg.Persona.Spots.MaxTravel = 20000
			},
			want: noTrip{reason: noTripWay},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := tripToBotRig(t, tt.adena, 9500)
			if tt.edit != nil {
				tt.edit(r)
			}
			here, ok := r.wk.Locate(r.w.Self.Position(t0))
			if !ok {
				t.Fatal("the bot is off the navigation")
			}
			if got := r.p.whyNoTrip(here, at(time.Second), tt.town, 0); got != tt.want {
				t.Fatalf("whyNoTrip = %+v, want %+v", got, tt.want)
			}
		})
	}
}
