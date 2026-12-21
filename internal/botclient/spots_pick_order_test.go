package botclient

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// pickBeyondFar is how far, in X, the spots of pickOrderSpots that no bot
// walks to lie: past max(MaxTravel, Wander) in straight line.
const pickBeyondFar = 90000

// pickOrderSpots are fallbackSpots with two spots beyond the pick's
// straight-line reach that fit a level 14 bot by level and model.
func pickOrderSpots() []datapack.Spot {
	spots := fallbackSpots()
	for _, name := range []string{"orcs", "wolves"} {
		for _, s := range spots {
			if s.Maker == name {
				s.Maker, s.Center = name+"-far", datapack.Point{X: pickBeyondFar}
				spots = append(spots, s)
				break
			}
		}
	}
	return spots
}

// pickOrderBrains are the bots the pick-order specs run a pick for: one a
// row, each with the spot it claims and the trip it plans, recorded at 9eef66c before the
// pick's order changed.
func pickOrderBrains() []struct {
	name string
	new  func(t *testing.T) *Brain
	// spot is the held spot's maker, "" for none; trip whether a trip is planned.
	spot string
	trip bool
} {
	soloHealer := func(preset string) func(t *testing.T) *Brain {
		return func(t *testing.T) *Brain {
			b := newSpotBrain(t, 14, pickOrderSpots()...)
			b.persona.Potions = []int32{lesserHealingPotion}
			sq := squire14
			sq.pDef = 160
			setSquire(b, sq, 0)
			b.world.Self.ClassID, b.builtOK, b.cfg.preset = classHumanMystic, false, preset
			b.world.Apply(SkillList{Skills: []KnownSkill{{ID: skillHeal, Level: 1}}}, t0)
			return b
		}
	}
	leader := func(m PartyMember) func(t *testing.T) *Brain {
		return func(t *testing.T) *Brain {
			spots := []datapack.Spot{packSpot("toads", 1000, giantToad), packSpot("brutes", 2000, datapack.Combat{HP: 1500, PAtk: 60, PDef: 90, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30})}
			far := spots[0]
			far.Maker, far.Center = "toads-far", datapack.Point{X: pickBeyondFar}
			b := newLeadSpotBrain(t, 30, []PartyMember{m}, append(spots, far)...)
			setSquire(b, knight30, 0)
			fighter := humanFighterTmpl
			fighter.HPTable = []float64{80, 91.83, 103.79, 115.88, 128.1}
			b.cfg.Travel.classes = map[int32]datapack.Class{0: fighter}
			return b
		}
	}
	unknown := mate(abelID, 5)
	unknown.ClassID = 10
	return []struct {
		name string
		new  func(t *testing.T) *Brain
		spot string
		trip bool
	}{
		{"solo, potions", func(t *testing.T) *Brain {
			b := newSpotBrain(t, 14, pickOrderSpots()...)
			setSquire(b, squire14, 13)
			return b
		}, "wolves", false},
		{"leader with a crew", leader(mate(abelID, 5)), "toads", false},
		{"leader, member band without a class template", leader(unknown), "toads", false},
		{"support healer", soloHealer(presetSupport), "toads9", false},
		{"healer of another preset", soloHealer("farmer"), "orcs", false},
		{"bot with no spot", func(t *testing.T) *Brain {
			b := newSpotBrain(t, 14, pickOrderSpots()[6:]...)
			setSquire(b, squire14, 13)
			return b
		}, "", false},
		{"bot with a trip", func(t *testing.T) *Brain { return newTravelBrain(t, 5000) }, "", true},
	}
}

// TestPickOrderClaims: the spot a bot claims and the trip it plans do not
// change with the order the pick asks its checks in (#1385).
func TestPickOrderClaims(t *testing.T) {
	for _, tt := range pickOrderBrains() {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.new(t)
			b.pickSpot(at(time.Second))
			got := ""
			if b.spot.held {
				got = b.cfg.Spots.spots[b.spot.idx].Maker
			}
			if got != tt.spot || b.trip.v.active() != tt.trip {
				t.Errorf("claimed %q, trip %v, want %q, %v", got, b.trip.v.active(), tt.spot, tt.trip)
			}
		})
	}
}

// pickHere is where b stands as a pick sees it.
func pickHere(t *testing.T, b *Brain, now time.Time) navPoint {
	t.Helper()
	here, ok := b.locate(b.standing(now))
	if !ok {
		t.Fatal("the bot is not on the navigation")
	}
	return here
}

// beyondFar reports whether spot s lies past the straight-line reach of a
// pick standing at here.
func beyondFar(b *Brain, here navPoint, s *datapack.Spot) bool {
	p := &b.persona.Spots
	line := math.Sqrt(float64(horizontal2(here.at, Point{X: s.Center.X, Y: s.Center.Y})))
	return line > max(float64(p.MaxTravel), float64(p.Wander))
}

// TestPickOrderCands: the candidates of a pick are the same whichever order
// it asks its checks in, and the model is never asked of a spot beyond its
// straight-line reach (candsNear), where candsWhere asks every spot it is not
// to skip (claimHuntSpot's why reads each).
func TestPickOrderCands(t *testing.T) {
	now := at(time.Second)
	for _, tt := range pickOrderBrains() {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.new(t)
			here := pickHere(t, b, now)
			lo, hi, _ := b.fitBand()
			anyFar, anyNear := false, false
			for i := range b.cfg.Spots.spots {
				if beyondFar(b, here, &b.cfg.Spots.spots[i]) {
					anyFar = true
				} else {
					anyNear = true
				}
			}
			fits := map[string]func(*datapack.Spot, time.Time) bool{
				"band":    func(s *datapack.Spot, now time.Time) bool { return b.spotFitsBand(s, lo, hi, now) },
				"lower":   b.lowerFits,
				"starter": b.starterFits,
				"own":     b.spotFits,
			}
			for name, fit := range fits {
				var asked, farAsked int
				seen := func(s *datapack.Spot, now time.Time) bool {
					asked++
					if beyondFar(b, here, s) {
						farAsked++
					}
					return fit(s, now)
				}
				want := b.candsWhere(here, now, seen)
				if (farAsked == 0) == anyFar {
					t.Fatalf("%s: candsWhere asked %d far spots, the table has far spots: %v", name, farAsked, anyFar)
				}
				asked, farAsked = 0, 0
				got := b.candsNear(here, now, seen)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s: candsNear %+v, want %+v", name, got, want)
				}
				if farAsked != 0 || (asked == 0) == anyNear {
					t.Errorf("%s: asked %d spots, %d of them far (near spots: %v)", name, asked, farAsked, anyNear)
				}
			}
		})
	}
}

// refTripSpots is tripSpots as it asked its checks at 9eef66c: fits first.
func refTripSpots(b *Brain, l tripLabel, reach int64, walk func(float64) float64, now time.Time, fits func(int) bool, push func(tripLabel)) {
	r, v := b.cfg.Spots, &b.spot
	for i := range r.spots {
		sp := &r.spots[i]
		if v.avoid.held(i, now) || !fits(i) ||
			horizontal2(l.p.at, Point{X: sp.Center.X, Y: sp.Center.Y}) > reach {
			continue
		}
		at, ok := b.spotPoint(i, l.p)
		if !ok {
			continue
		}
		if d, ok := b.navDistance(l.p, at); ok {
			push(tripLabel{key: tripKey{kind: tripSpot, i: i}, p: at, cost: l.cost + walk(d), price: l.price, hops: l.hops, gk: l.gk, dest: l.dest})
		}
	}
}

// TestPickOrderTripSpots: the walks a trip's destination pushes are the same
// whichever order tripSpots asks its checks in, and its fit is asked of the
// spots within reach alone.
func TestPickOrderTripSpots(t *testing.T) {
	now := at(time.Second)
	const reach = 5000
	for _, tt := range pickOrderBrains() {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.new(t)
			l := tripLabel{key: tripKey{kind: tripDestination}, p: pickHere(t, b, now), gk: -1}
			lo, hi, _ := b.fitBand()
			walk := func(d float64) float64 { return d }
			run := func(trip func(*Brain, tripLabel, int64, func(float64) float64, time.Time, func(int) bool, func(tripLabel))) (pushed []tripLabel, asked, far int) {
				fits := func(i int) bool {
					asked++
					if horizontal2(l.p.at, Point{X: b.cfg.Spots.spots[i].Center.X, Y: b.cfg.Spots.spots[i].Center.Y}) > reach*reach {
						far++
					}
					return b.spotFitsBand(&b.cfg.Spots.spots[i], lo, hi, now)
				}
				trip(b, l, reach*reach, walk, now, fits, func(x tripLabel) { pushed = append(pushed, x) })
				return pushed, asked, far
			}
			want, _, refFar := run(refTripSpots)
			got, asked, far := run((*Brain).tripSpots)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("pushed %+v, want %+v", got, want)
			}
			if far != 0 {
				t.Errorf("asked %d spots, %d beyond reach", asked, far)
			}
			beyond := 0
			for _, sp := range b.cfg.Spots.spots {
				if horizontal2(l.p.at, Point{X: sp.Center.X, Y: sp.Center.Y}) > reach*reach {
					beyond++
				}
			}
			if refFar != beyond {
				t.Errorf("the reference asked %d spots beyond reach, the table has %d", refFar, beyond)
			}
		})
	}
}

// TestPickOrderMemo: a pick fights a spot once for all its asks (the spots of
// its level, the lower ones, the starter's), the same answers the fight
// gives with no memo, and a memo does not serve another instant's ask.
func TestPickOrderMemo(t *testing.T) {
	now := at(time.Second)
	for _, tt := range pickOrderBrains() {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.new(t)
			here := pickHere(t, b, now)
			plain := [][]spotCand{b.spotCands(here, now), b.lowerCands(here, now)}
			if b.spot.fights != nil {
				t.Fatal("a memo outside a pick")
			}
			opened := b.spot.openFights(now)
			if !opened {
				t.Fatal("no memo opened")
			}
			defer b.spot.closeFights(opened)
			m := b.spot.fights
			memoed := [][]spotCand{b.spotCands(here, now), b.lowerCands(here, now)}
			first := m.computed
			if first == 0 && tt.spot != "" {
				t.Fatal("the pick fought no spot")
			}
			again := [][]spotCand{b.spotCands(here, now), b.lowerCands(here, now)}
			if m.computed != first {
				t.Errorf("a second ask fought %d spots more", m.computed-first)
			}
			if !reflect.DeepEqual(memoed, plain) || !reflect.DeepEqual(again, plain) {
				t.Errorf("memoed cands %+v and %+v, want %+v", memoed, again, plain)
			}
			b.spotCands(here, now.Add(time.Second))
			if m.computed != first {
				t.Errorf("an ask at another instant took the memo: %d fights, want %d", m.computed, first)
			}
			if b.spot.openFights(now) {
				t.Error("a second memo opened inside a pick")
			}
		})
	}
}
