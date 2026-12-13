package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the hunter's servitor: the summon and what it is told.

// The warlock hunter's skills and its servitor.
const (
	warlock      int32 = 14
	summonKat    int32 = 1111
	servitorHeal int32 = 1127
	servitorID   int32 = 0x20000888
)

// summoner is a warlock hunter knowing Summon Kat the Cat and Servitor Heal,
// which its game data holds.
func summoner(t *testing.T, more ...botclient.Event) *spec {
	t.Helper()
	cfg := hunterConfig(t)
	botclient.SetCorpseSummon(cfg.Travel, summonKat) // a summon that takes MP alone
	botclient.SetSkill(cfg.Travel, servitorHeal, datapack.Skill{Type: "HEAL", Target: "SUMMON", CastRange: 600, MPConsume: 10})
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{me(warlock, 40, 0), knows(summonKat, servitorHeal)}, more...)...)
	return s
}

// servitorOut is the warlock's servitor beside it at hp of 1000.
func servitorOut(hp int32) botclient.PetInfo {
	return botclient.PetInfo{
		SummonType: botclient.SummonServitor, ObjectID: servitorID, TemplateID: 14111, Level: 42,
		Pos: botclient.Point{X: 20}, CurHP: hp, MaxHP: 1000, CurMP: 300, MaxMP: 300,
	}
}

// Features: servitor.
//
// A summoner without a servitor summons one while nothing fights it.
func TestSpecHunterServitorSummons(t *testing.T) {
	s := summoner(t)
	s.want(5*time.Second, "summon", castOf(summonKat))
}

// Features: servitor.
//
// With its servitor out the summoner summons no other; after the servitor
// left the world it summons again.
func TestSpecHunterServitorSummonsAgain(t *testing.T) {
	s := summoner(t, servitorOut(1000))
	if got := casts(s.framesFor(20*time.Second), summonKat); got != 0 {
		t.Fatalf("%d summons over a live servitor", got)
	}
	s.feed(botclient.PetDelete{SummonType: botclient.SummonServitor, ObjectID: servitorID})
	s.castWithin(10*time.Second, summonKat)
}

// Features: servitor.
//
// The servitor is healed under half its HP.
func TestSpecHunterServitorHeals(t *testing.T) {
	for _, tt := range []struct {
		name  string
		hp    int32
		heals bool
	}{
		{name: "hurt", hp: 300, heals: true},
		{name: "healthy", hp: 700},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := summoner(t, servitorOut(tt.hp))
			if !tt.heals {
				if got := casts(s.framesFor(10*time.Second), servitorHeal); got != 0 {
					t.Fatalf("%d heals at %d of 1000", got, tt.hp)
				}
				return
			}
			s.want(5*time.Second, "servitor", castOf(servitorHeal))
		})
	}
}

// Features: servitor.
//
// The idle servitor is ordered onto the monster that hits it: the summoner
// selects the monster and tells the servitor to attack.
func TestSpecHunterServitorGuards(t *testing.T) {
	s := summoner(t, servitorOut(1000), wolf(wolfID, 30))
	s.feed(botclient.Attack{AttackerID: wolfID, Pos: botclient.Point{X: 30}, Hits: []botclient.AttackHit{{TargetID: servitorID, Damage: 5}}})
	s.want(5*time.Second, "servitor", botwire.ClientAction{ObjectID: wolfID})
	s.feed(botclient.MyTargetSelected{ObjectID: wolfID})
	s.want(5*time.Second, "servitor", botwire.ClientRequestActionUse{ID: botwire.ActionServitorAttack})
}
