package botclient

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// knight30 is a level 30 human fighter (class 0, row HF, margin 2) in gear
// its level wears, as its UserInfo might carry it: the leader of a wide
// band.
var knight30 = squire{level: 30, pAtk: 120, pDef: 300, evasion: 70, accuracy: 70, atkSpd: 416, maxHP: 2000}

// packSpot is a spot at x of aggressive monsters of level 7 with combat
// stats c, in a level 5 member's reach by level (Below and AggroAbove).
func packSpot(name string, x int32, c datapack.Combat) datapack.Spot {
	s := tiToads27
	s.Maker, s.Center, s.MaximumNPCs = name, datapack.Point{X: x}, 6
	s.MinLevel, s.MaxLevel, s.AggroLevel = 7, 7, 7
	s.Mobs = []datapack.Mob{{NPCID: toadNPC, Level: 7, Count: 5, Combat: c}}
	s.Monsters = s.Mobs
	return s
}

// TestPartyWideBandPack (#1013): a level 30 leader of a level 5 human
// fighter, a wide band, fits the level 7 aggressive spots safe for level 5
// by level only while its member's own model lasts against their pack its
// margin (2) times the party's kill time: the toads, where the member lasts
// 26.3 s against the leader's 0.8 s kill, not the brutes, where it lasts 4.8
// s against a 27.0 s kill though the leader alone lasts 662.7 s. A band
// within Below plus Above, a member of a class the travel map has no
// template for, and a player member keep the leader's own fit.
func TestPartyWideBandPack(t *testing.T) {
	brute := datapack.Combat{HP: 1500, PAtk: 60, PDef: 90, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}
	spots := []datapack.Spot{packSpot("toads", 1000, giantToad), packSpot("brutes", 2000, brute)}
	toads, brutes := &spots[0], &spots[1]
	newBrain := func(t *testing.T, m PartyMember) *Brain {
		t.Helper()
		b := newLeadSpotBrain(t, 30, []PartyMember{m}, spots...)
		setSquire(b, knight30, 0)
		fighter := humanFighterTmpl
		// classes/humanFighter.xml's hpTable to level 5.
		fighter.HPTable = []float64{80, 91.83, 103.79, 115.88, 128.1}
		b.cfg.Travel.classes = map[int32]datapack.Class{0: fighter}
		return b
	}
	now := at(time.Second)
	unknown := mate(abelID, 5)
	unknown.ClassID = 10
	tests := []struct {
		name   string
		m      PartyMember
		lo, hi int
		toads  bool
		brutes bool
	}{
		{name: "a wide band", m: mate(abelID, 5), lo: 5, hi: 30, toads: true},
		{name: "a band within Below plus Above", m: mate(abelID, 5), lo: 5, hi: 7, toads: true, brutes: true},
		{name: "a member with no class template", m: unknown, lo: 5, hi: 30, toads: true, brutes: true},
		{name: "a player member", m: mate(talbotID, 5), lo: 5, hi: 30, toads: true, brutes: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBrain(t, tt.m)
			if !b.packFits(brutes, now) {
				t.Fatal("the leader alone does not fit the brutes")
			}
			if got := b.bandPackFits(toads, tt.lo, tt.hi, now); got != tt.toads {
				t.Errorf("bandPackFits(toads, %d, %d) = %v, want %v", tt.lo, tt.hi, got, tt.toads)
			}
			if got := b.bandPackFits(brutes, tt.lo, tt.hi, now); got != tt.brutes {
				t.Errorf("bandPackFits(brutes, %d, %d) = %v, want %v", tt.lo, tt.hi, got, tt.brutes)
			}
		})
	}

	b := newBrain(t, mate(abelID, 5))
	lo, hi, band := b.fitBand()
	if lo != 5 || hi != 30 || !band || !b.leadsWide() {
		t.Fatalf("fitBand %d, %d, %v, want 5, 30, a wide band", lo, hi, band)
	}
	if !b.persona.Spots.fitsBand(brutes, lo, hi) {
		t.Fatal("the brutes do not fit the band by level")
	}
	if !b.spotFitsBand(toads, lo, hi, now) {
		t.Error("the toads not fitted: the member lasts there")
	}
	if b.spotFitsBand(brutes, lo, hi, now) {
		t.Error("the brutes fitted: the member dies there before the party kills one")
	}
	for _, c := range []struct {
		s          *datapack.Spot
		kill, mdie float64
	}{{toads, 0.8, 26.3}, {brutes, 27.0, 4.8}} {
		_, kill, _, _ := b.packOdds(c.s, now)
		mdie, ok := b.lowestDie(c.s, lo)
		if !ok || math.Abs(kill-c.kill) > 0.1 || math.Abs(mdie-c.mdie) > 0.1 {
			t.Errorf("%s: kill %.1f, member lasts %.1f (%v), want %.1f and %.1f", c.s.Maker, kill, mdie, ok, c.kill, c.mdie)
		}
	}
	b.spot.retryAt = time.Time{}
	b.ruleSpot(now)
	if !b.spot.held || spots[b.spot.idx].Maker != "toads" {
		t.Fatalf("spot %+v: want the toads claimed", b.spot)
	}
}
