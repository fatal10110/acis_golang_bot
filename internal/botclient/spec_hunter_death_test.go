package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's death and of its death penalty.

// recoveryScrollD is the Scroll: Recovery of the D grade, levels 20 to 39.
const (
	scrollObj       int32 = 0x30000020
	recoveryScrollD int32 = 8595
)

// deathPenalty is the server's death penalty level on the bot.
func deathPenalty(level int32) botclient.EtcStatusUpdate {
	return botclient.EtcStatusUpdate{DeathPenalty: level}
}

// Features: death.
//
// The hunter restarts in the village when the death window offers it, and
// sends nothing for a death that offers none.
func TestSpecHunterDeathRestartsInTheVillage(t *testing.T) {
	for _, tt := range []struct {
		name    string
		village bool
		want    int
	}{
		{name: "village offered", village: true, want: 1},
		{name: "no village", village: false, want: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t))
			s.feed(botclient.Die{ObjectID: selfID, Restart: botclient.RestartPoints{Village: tt.village}})
			got := countFrames[botwire.ClientRequestRestartPoint](s.framesFor(botclient.SessionRestartRetry - time.Second))
			if got != tt.want {
				t.Fatalf("restarts asked = %d, want %d", got, tt.want)
			}
		})
	}
}

// Features: death.
//
// A restart the server leaves unanswered is asked again after the retry and
// not before; a death after a revival asks at once.
func TestSpecHunterDeathAsksAgain(t *testing.T) {
	s := newHunter(t, hunterConfig(t))
	s.feed(sessionDie(true))
	s.want(5*time.Second, "dead", sessionRestart)
	asked := s.now
	if got := countFrames[botwire.ClientRequestRestartPoint](s.framesFor(botclient.SessionRestartRetry - time.Second)); got != 0 {
		t.Fatalf("restart asked %d times inside the retry", got)
	}
	s.want(asked.Add(botclient.SessionRestartRetry+5*time.Second).Sub(s.now), "dead", sessionRestart)

	s.feed(botclient.Revive{ObjectID: selfID})
	s.feed(sessionDie(true))
	s.want(5*time.Second, "dead", sessionRestart)
}

// Features: death.
//
// The hunter accepts a resurrection offered to it, and restarts only when the
// revival does not come within the retry.
func TestSpecHunterDeathAcceptsResurrection(t *testing.T) {
	const resurrection int32 = 1510
	offer := botclient.ConfirmDlg{MessageID: resurrection, Name: strangerName, RequesterID: strangerID}
	s := newHunter(t, hunterConfig(t))
	s.feed(sessionDie(false), offer)
	s.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: resurrection, Accept: true, RequesterID: strangerID})
	answered := s.now
	s.feed(sessionDie(true))
	if got := countFrames[botwire.ClientRequestRestartPoint](s.framesFor(botclient.SessionRestartRetry - time.Second)); got != 0 {
		t.Fatalf("restarted %d times right after accepting a resurrection", got)
	}
	s.want(answered.Add(botclient.SessionRestartRetry+10*time.Second).Sub(s.now), "dead", sessionRestart)
}

// Features: death penalty.
//
// With a death penalty level the hunter reads a Scroll: Recovery of its level
// band that it carries, one in the scroll's reuse.
func TestSpecHunterReadsRecoveryScroll(t *testing.T) {
	read := botwire.ClientUseItem{ObjectID: scrollObj}
	s := newHunter(t, hunterConfig(t))
	s.feed(itemGained(scrollObj, recoveryScrollD, 2))
	s.feed(deathPenalty(1))
	s.want(5*time.Second, "recover", read)
	used := s.now
	if got := countFrames[botwire.ClientUseItem](s.framesFor(4 * time.Second)); got != 0 {
		t.Fatalf("read %d more scrolls inside the reuse", got)
	}
	s.want(used.Add(time.Minute).Sub(s.now), "recover", read)
}

// Features: death penalty.
//
// No scroll is read without a penalty level, without a scroll of the bot's
// band, in combat or seated.
func TestSpecHunterKeepsTheScroll(t *testing.T) {
	const scrollNone int32 = 8594
	for _, tt := range []struct {
		name   string
		events []botclient.Event
	}{
		{name: "no penalty", events: []botclient.Event{itemGained(scrollObj, recoveryScrollD, 1)}},
		{name: "another band's scroll", events: []botclient.Event{itemGained(scrollObj, scrollNone, 1), deathPenalty(1)}},
		{name: "in combat", events: []botclient.Event{
			botclient.AutoAttackStart{ObjectID: selfID}, itemGained(scrollObj, recoveryScrollD, 1), deathPenalty(1),
		}},
		{name: "seated", events: []botclient.Event{
			botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting},
			itemGained(scrollObj, recoveryScrollD, 1), deathPenalty(1),
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t))
			s.feed(tt.events...)
			if got := countFrames[botwire.ClientUseItem](s.framesFor(30 * time.Second)); got != 0 {
				t.Fatalf("read %d scrolls", got)
			}
		})
	}
}
