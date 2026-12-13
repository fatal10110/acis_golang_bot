package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's shots.

// The weapon and the no-grade shots of the specs.
const (
	swordObj  int32 = 0x30000040
	soulObj   int32 = 0x30000041
	swordTpl  int32 = 2369
	soulshot  int32 = 1835
)

// armedWith is an inventory of the sword in the hunter's hand, when it wields
// it, and soulshots.
func armedWith(wielded bool, shots int32) botclient.ItemList {
	sword := botclient.Item{ObjectID: swordObj, TemplateID: swordTpl, Count: 1, BodySlot: rightHand, Equipped: wielded}
	l := botclient.ItemList{Items: []botclient.Item{sword}}
	if shots > 0 {
		l.Items = append(l.Items, botclient.Item{ObjectID: soulObj, TemplateID: soulshot, Count: shots, SubCategory: 5})
	}
	return l
}

// Features: shots.
//
// A hunter wielding a weapon and carrying its soulshots turns their auto use
// on, once; without the weapon in hand or without shots it asks for nothing.
func TestSpecHunterShotsTurnOn(t *testing.T) {
	for _, tt := range []struct {
		name    string
		wielded bool
		shots   int32
		on      bool
	}{
		{name: "armed", wielded: true, shots: 500, on: true},
		{name: "the sword in the bag", shots: 500},
		{name: "no shots", wielded: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t))
			s.feed(armedWith(tt.wielded, tt.shots))
			if !tt.on {
				if got := countFrames[botwire.ClientRequestAutoSoulShot](s.framesFor(10 * time.Second)); got != 0 {
					t.Fatalf("%d auto use requests", got)
				}
				return
			}
			s.want(5*time.Second, "shots", botwire.ClientRequestAutoSoulShot{TemplateID: soulshot, Enable: true})
			s.feed(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: true})
			if got := countFrames[botwire.ClientRequestAutoSoulShot](s.framesFor(30 * time.Second)); got != 0 {
				t.Fatalf("%d more auto use requests", got)
			}
		})
	}
}

// Features: shots.
//
// A request the server leaves unanswered is made again, later.
func TestSpecHunterShotsAsksAgain(t *testing.T) {
	s := newHunter(t, hunterConfig(t))
	s.feed(armedWith(true, 500))
	want := botwire.ClientRequestAutoSoulShot{TemplateID: soulshot, Enable: true}
	s.want(5*time.Second, "shots", want)
	s.quiet(5 * time.Second)
	s.want(60*time.Second, "shots", want)
}

// Features: shots.
//
// A sword taken out of the hand turns the auto use the server has on off.
func TestSpecHunterShotsTurnOff(t *testing.T) {
	s := newHunter(t, hunterConfig(t))
	s.feed(armedWith(false, 500), botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: true})
	s.want(5*time.Second, "shots", botwire.ClientRequestAutoSoulShot{TemplateID: soulshot})
}
