package botclient_test

// The orders around the bot's own death (docs/brain-orders.md).

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// logged is a spec whose bot's log records are kept.
type logged struct {
	*spec
	log *bytes.Buffer
}

func newLogged(t *testing.T, cfg botclient.BrainConfig) *logged {
	t.Helper()
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(buf, nil))
	if onNewBrain(t) {
		// The new brain takes its logger from the configuration it is built
		// with, which the driver gives the builder.
		return &logged{spec: newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, _ func(botclient.Sender) botclient.Stepped) botclient.Stepped {
			cfg.SetLog(log)
			return brain.NewPartial(w, q, out, clock, cfg)
		}), log: buf}
	}
	return &logged{spec: newSpecOf(t, cfg, botclient.LoggingBrain(log)), log: buf}
}

// record is the one record of msg.
func (l *logged) record(msg string) map[string]any {
	l.t.Helper()
	var found []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(l.log.String()), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			l.t.Fatalf("log line %q: %v", line, err)
		}
		if r["msg"] == msg {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		l.t.Fatalf("%d records %q, want 1", len(found), msg)
	}
	return found[0]
}

var selfDie = botclient.Die{ObjectID: selfID}

// settle plays the bot past its entry: a Die before its first decision is one
// it entered the world with.
func (s *spec) settle() {
	s.t.Helper()
	s.framesFor(5 * time.Second)
}

// hereSpot is the maker name of the spot the farming bot stands on.
const hereSpot = "here"

// farming makes cfg a bot of level 20 whose one spot lies where it enters the
// world, and plays it until it farms there.
func farming(t *testing.T, cfg botclient.BrainConfig, build func(*testing.T, botclient.BrainConfig) *spec) *spec {
	t.Helper()
	spots := botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	cfg.Spots, cfg.Nav = spots, botclient.FixtureNav(t)
	s := build(t, cfg)
	s.enter(me(0, 20, 0))
	s.framesFor(10 * time.Second)
	if spots.Held(0) != 1 {
		t.Fatal("the bot holds no spot")
	}
	return s
}

// Features: death, spots.
//
// The death record names the spot the bot died at, so it is written before
// the death gives the spot up.
func TestSpecOrderDeathLogBeforeSpotLeave(t *testing.T) {
	var l *logged
	s := farming(t, specConfig(), func(t *testing.T, cfg botclient.BrainConfig) *spec {
		l = newLogged(t, cfg)
		return l.spec
	})
	s.feed(selfDie)
	if got := l.record("bot: died")["spot"]; got != hereSpot {
		t.Fatalf("the record's spot = %v, want %q", got, hereSpot)
	}
}

// Features: outcome, spots.
//
// A spot stay counts the death that ends it: the death is read into the stay
// before the spot is given up.
func TestSpecOrderStayDeathBeforeSpotLeave(t *testing.T) {
	q := botclient.NewOutcomeQueue()
	cfg := specConfig()
	cfg.Outcomes = q
	s := farming(t, cfg, newSpec)
	s.feed(selfDie)
	select {
	case o := <-q.Records():
		if o.Deaths != 1 {
			t.Fatalf("the stay has %d deaths, want 1", o.Deaths)
		}
	default:
		t.Fatal("no stay record")
	}
}

// Features: death.
//
// A character that enters the world dead died in no session: that is read
// from the state before its Die, and before the death's record is written.
func TestSpecOrderEnteredDeadBeforeDeathRecord(t *testing.T) {
	l := newLogged(t, specConfig())
	l.enter(me(0, 20, 0))
	l.feed(selfDie)
	if got := l.record("bot: died")["entered_dead"]; got != true {
		t.Fatalf("entered_dead = %v", got)
	}
}

// Features: death, combat.
//
// The record names who killed the bot, read from the attackers the Die
// clears.
func TestSpecOrderDeathLogBeforeApply(t *testing.T) {
	l := newLogged(t, specConfig())
	l.enter(me(0, 20, 0))
	l.settle()
	l.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
	l.feed(hitBy(firstWolf)...)
	l.feed(selfDie)
	if got := l.record("bot: died")["npc"]; got != float64(20001) {
		t.Fatalf("npc = %v, want 20001", got)
	}
}

// Features: death, farming.
//
// The breaker keeps the bot off the spot it died at. It records the death
// from the state before the Die: after it the bot is dead already and its
// attackers are gone.
func TestSpecOrderDeathBreakerBeforeApply(t *testing.T) {
	for _, tt := range []struct {
		name    string
		run     int
		returns bool
	}{{name: "no breaker", returns: true}, {name: "breaker", run: 1}} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			// No spot is avoided for the death alone, so the breaker is
			// what keeps the bot away.
			cfg.Persona.Spots.DeathRun, cfg.Persona.Spots.DeathPenalty, cfg.Persona.Spots.DeathAvoid = tt.run, 0, 0
			s := farming(t, cfg, newSpec)
			s.feed(selfDie)
			s.feed(botclient.Revive{ObjectID: selfID}, vitals(100, 100))
			s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
			if got := actsOn(s.framesFor(5*time.Minute), firstWolf); got != tt.returns {
				t.Fatalf("back to farming the spot it died at: %v, want %v", got, tt.returns)
			}
		})
	}
}

// Features: death, combat, pvp, guard.
//
// A death to a player is counted by who hit the bot, which the Die forgets.
func TestSpecOrderKarmaBeforeApply(t *testing.T) {
	const foe int32 = 0x10000005
	reg := botmetrics.NewRegistry()
	cfg := specConfig()
	cfg.Metrics = reg.NewBot()
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	s.settle()
	s.feed(botclient.CharInfo{ObjectID: foe, Name: "Foe", PvPFlag: 1, Pos: botclient.Point{X: 30}})
	s.feed(hitBy(foe)...)
	s.feed(selfDie)
	var deaths uint64
	for _, n := range reg.Collect(s.now).PvPDeaths {
		deaths += n
	}
	if deaths != 1 {
		t.Fatalf("%d deaths to a player counted, want 1", deaths)
	}
}

// Features: deathpenalty, death.
//
// A raised penalty is told by comparing the level the server's message wrote
// with the one before it.
func TestSpecOrderPenaltyLogAfterApply(t *testing.T) {
	l := newLogged(t, specConfig())
	l.enter(me(0, 20, 0))
	l.feed(botclient.EtcStatusUpdate{}, botclient.SystemMessage{ID: 1916, Number: 1})
	if got := l.record("bot: death penalty raised")["death_penalty"]; got != float64(1) {
		t.Fatalf("death_penalty = %v, want 1", got)
	}
}

// Features: death.
//
// The trail holds the HP each event left, so it is sampled once the event is
// applied: a death's record ends on the last HP the bot had.
func TestSpecOrderTrailAfterApply(t *testing.T) {
	l := newLogged(t, specConfig())
	l.enter(me(0, 20, 0))
	l.settle()
	l.feed(vitals(50, 100))
	l.feed(vitals(10, 100))
	l.feed(selfDie)
	trail, _ := l.record("bot: died")["hp_trail"].(string)
	if last := trail[strings.LastIndex(trail, ",")+1:]; !strings.HasPrefix(last, "10@") {
		t.Fatalf("hp_trail = %q, want to end at 10", trail)
	}
}
