package spots

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the price of a death at a spot with escorts (#1572, deathsAtRatioOneEscorted), over
// payBot: a level 14 squire and spots of five toads. An escort of P. Atk next to nothing leaves the
// odds about what they are without it, so the price alone moves the pick: the squire lasts 4.4 kills
// against the toads of P. Atk 15, which pays without escorts and nothing with them (4.75 kills).

// escortSpot is paySpot with one escort by the master.
func escortSpot(name string, x int32, mob int, atk float64) datapack.Spot {
	s := paySpot(name, x, mob, atk)
	toad := giantToad
	toad.PAtk = 0.001
	s.Minions = []datapack.Mob{{NPCID: payOreMob + 1, Level: mob, Count: 1, Combat: toad}}
	return s
}

func TestEscortShare(t *testing.T) {
	escorts, plain := escortSpot("escorts", 2500, 14, 15), paySpot("plain", 3000, 14, 15)
	price := payPrice{death: defaultDeathSeconds, escorted: deathsAtRatioOneEscorted}
	for _, tt := range []struct {
		name  string
		price payPrice
		sp    *datapack.Spot
		alone bool
		want  float64
	}{
		{"alone at a spot with escorts", price, &escorts, true, 1 - 19*900./3600*10/100},
		{"a party there", price, &escorts, false, 1 - 14*900./3600*10/100},
		{"alone at a spot without", price, &plain, true, 1 - 14*900./3600*10/100},
		{"no escort price", payPrice{death: defaultDeathSeconds}, &escorts, true, 1 - 14*900./3600*10/100},
		{"no price of a death", payPrice{escorted: deathsAtRatioOneEscorted}, &escorts, true, 1},
	} {
		if got := tt.price.shareOn(tt.sp, tt.alone, 10, 100); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: share %v, want %v", tt.name, got, tt.want)
		}
	}
	if defaultPrice.escorted != deathsAtRatioOneEscorted {
		t.Errorf("the default price of a death at a spot with escorts is %v, want %v", defaultPrice.escorted, deathsAtRatioOneEscorted)
	}
}

// TestEscortPick holds that a bot alone takes a lower spot that pays in place of one of its level
// whose escorts make it pay nothing, and that with a party member, a healer or a hitter, the spot
// is priced as one without escorts.
func TestEscortPick(t *testing.T) {
	// Neither member changes the odds (no heal to cast, no stats to hit with), so the price alone
	// decides.
	healer := Crew{Healers: []charmodel.CrewHealer{{}}}
	hitter := Crew{Attackers: []charmodel.CrewAttacker{{}}}
	for _, tt := range []struct {
		name string
		spot datapack.Spot
		crew *Crew
		want string
	}{
		{"no escorts", paySpot("mid", 2500, 14, 15), nil, "mid"},
		{"escorts, alone", escortSpot("mid", 2500, 14, 15), nil, "deep"},
		{"escorts, a healer in the party", escortSpot("mid", 2500, 14, 15), &healer, "mid"},
		{"escorts, a hitter in the party", escortSpot("mid", 2500, 14, 15), &hitter, "mid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := payBot(t, false, tt.spot, paySpot("deep", 3000, 6, 5))
			if tt.crew != nil {
				c := *tt.crew
				s.Hooks().Crew = func(time.Time) Crew { return c }
			}
			s.pickSpot(at(0))
			if !s.Farm().Held {
				t.Fatal("the bot holds no spot")
			}
			if got := s.spotAt(s.Farm().Spot).Maker; got != tt.want {
				t.Errorf("claimed %s, want %s", got, tt.want)
			}
		})
	}
}

// TestEscortWorth holds that the pick's value and the earning mode price the deaths at a spot with
// escorts by the escorts' price: each is its worth times what that price leaves of the hour at its
// own odds (the row's margin, and margin 1).
func TestEscortWorth(t *testing.T) {
	spots := []datapack.Spot{escortSpot("safe", 2500, 14, 5)}
	s := payBot(t, false, spots...)
	cands, now := []Cand{{I: 0}}, at(0)
	_, kill, die, ok := s.PackOdds(&spots[0], now)
	ekill, edie, eok := s.killOdds(&spots[0])
	if !ok || !eok {
		t.Fatal("no odds")
	}
	s.price = payPrice{}
	hunt := s.HuntValues(cands, now)[0]
	earn, _ := s.EarnRate(&spots[0])
	s.price = payPrice{death: defaultDeathSeconds, escorted: deathsAtRatioOneEscorted}
	for _, c := range []struct {
		name             string
		got, worth, odds float64
	}{
		{"the pick's value", s.HuntValues(cands, now)[0], hunt, die / kill},
		{"the earning mode's rate", first(s.EarnRate(&spots[0])), earn, edie / ekill},
	} {
		want := c.worth * (1 - 19*900./3600/c.odds)
		if c.worth <= 0 || want <= 0 || math.Abs(c.got-want) > 1e-6*want {
			t.Errorf("%s: %v at die/kill %.2f, want %v of %v", c.name, c.got, c.odds, want, c.worth)
		}
	}
}

func first(v float64, _ bool) float64 { return v }
