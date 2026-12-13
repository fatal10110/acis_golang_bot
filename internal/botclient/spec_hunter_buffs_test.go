package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the hunter's buffs: its own, and the buff potion.

// The elven fighter hunter's auras.
const (
	elvenFighter int32 = 18
	attackAura   int32 = 77
	defenseAura  int32 = 91
)

// aurora is an elven fighter hunter knowing its two auras.
func aurora(t *testing.T, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, hunterConfig(t))
	s.enter(append([]botclient.Event{me(elvenFighter, hunterLevel, 0), knows(attackAura, defenseAura)}, more...)...)
	return s
}

// held is the auras on the hunter with left to run.
func held(left time.Duration) botclient.AbnormalStatusUpdate {
	return botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{
		{SkillID: attackAura, Level: 1, Left: left}, {SkillID: defenseAura, Level: 1, Left: left},
	}}
}

// Features: buffs.
//
// The hunter keeps its own buffs up: it casts the ones it misses, or whose
// time runs out within a minute, and none that still hold.
func TestSpecHunterBuffsItself(t *testing.T) {
	for _, tt := range []struct {
		name  string
		on    []botclient.Event
		casts bool
	}{
		{name: "none on it", casts: true},
		{name: "running out", on: []botclient.Event{held(30 * time.Second)}, casts: true},
		{name: "held", on: []botclient.Event{held(20 * time.Minute)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := aurora(t, tt.on...)
			if !tt.casts {
				sent := s.framesFor(20 * time.Second)
				if n := casts(sent, attackAura) + casts(sent, defenseAura); n != 0 {
					t.Fatalf("%d casts over buffs that hold", n)
				}
				return
			}
			// Without the game data's word on the skill's target it selects
			// itself first.
			s.want(5*time.Second, "rebuff", attack(selfID))
			s.feed(botclient.MyTargetSelected{ObjectID: selfID})
			s.want(5*time.Second, "rebuff", castOf(defenseAura))
		})
	}
}

// Features: buffs, combat.
//
// In a fight the hunter puts up no buff.
func TestSpecHunterBuffsWaitForTheFight(t *testing.T) {
	s := newSpec(t, hunterConfig(t))
	s.enter(me(elvenFighter, hunterLevel, 0), wolf(wolfID, 30))
	s.feed(hitBy(wolfID)...)
	s.feed(knows(attackAura, defenseAura))
	for _, f := range s.played(10 * time.Second) {
		if f.Rule == "rebuff" {
			t.Fatalf("rebuff frame %x in a fight", f.Frame)
		}
	}
}

// The fighter's buff potion and its skill.
const (
	alacrity      int32 = 735
	alacritySkill int32 = 2012
	alacrityObj     int32 = 0x30000050
)

// potioned is a fighter hunter at its spot with Alacrity potions in its bag,
// which the game data holds.
func potioned(t *testing.T, more ...botclient.Event) *spec {
	t.Helper()
	cfg := onSpots(t, spotAt("near", 700, 18, 22))
	botclient.SetBuffPotions(cfg.Travel,
		map[int32]datapack.EtcItem{alacrity: {Kind: datapack.EtcPotion, Skills: []datapack.SkillRef{{ID: alacritySkill, Level: 1}}}},
		map[datapack.SkillRef]datapack.Skill{{ID: alacritySkill, Level: 1}: {Effects: []datapack.Effect{{Name: "Buff", StackType: "attack_time_down", StackOrder: 1, Time: 1200}}}})
	s := newHunter(t, cfg, botclient.ItemList{Items: []botclient.Item{{ObjectID: alacrityObj, TemplateID: alacrity, Count: 4}}})
	s.walksToSpot(700)
	s.feed(append([]botclient.Event{botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}}}, more...)...)
	return s
}

// Features: buffs.
//
// At its spot the hunter drinks its build's buff potion while its effect is
// not on it, and waits a few seconds for the effect before the next.
func TestSpecHunterDrinksTheBuffPotion(t *testing.T) {
	drink := botwire.ClientUseItem{ObjectID: alacrityObj}
	s := potioned(t)
	s.want(5*time.Second, "buffpotion", drink)
	s.quiet(4 * time.Second)
	s.want(5*time.Second, "buffpotion", drink)
	s.feed(botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: alacritySkill, Level: 1, Left: 20 * time.Minute}}})
	if got := countFrames[botwire.ClientUseItem](s.framesFor(30 * time.Second)); got != 0 {
		t.Fatalf("%d potions under the effect", got)
	}
}
