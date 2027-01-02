package brain

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// holdSender is a writer whose write holds the brain.
type holdSender struct {
	*recorder
	hold func()
}

func (s holdSender) Send(p []byte) error {
	s.hold()
	return s.recorder.Send(p)
}

// queueFrames has the present reader queue what a game server sends: a
// handshake with no cipher, then the frames, then a hang-up.
func queueFrames(t *testing.T, q *botclient.Events, frames ...[]byte) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	served := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			served <- err
			return
		}
		defer conn.Close()
		var head [2]byte
		if _, err := io.ReadFull(conn, head[:]); err != nil {
			served <- err
			return
		}
		if _, err := io.CopyN(io.Discard, conn, int64(binary.LittleEndian.Uint16(head[:]))-2); err != nil {
			served <- err
			return
		}
		// VersionCheck: accepted, a key nobody uses, the cipher off.
		version := []byte{0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0}
		for _, f := range append([][]byte{version}, frames...) {
			out := binary.LittleEndian.AppendUint16(nil, uint16(len(f)+2))
			if _, err := conn.Write(append(out, f...)); err != nil {
				served <- err
				return
			}
		}
		served <- nil
	}()
	g, err := botclient.DialGame(context.Background(), ln.Addr().String(), 746, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if err := g.ReadEvents(q, make(chan struct{})); err == nil {
		t.Fatal("ReadEvents = nil after the hang-up, want the read error")
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}

// TestSpecLoopLateWakeupStep holds the brain once, somewhere in a timer arm:
// the line of the late wakeup after it names the step that held it, whatever
// rule won, and the next line owes it nothing.
func TestSpecLoopLateWakeupStep(t *testing.T) {
	const held = 30 * time.Second
	tests := []struct {
		name string
		// slow names what holds the brain, once. won is the row that matches
		// and sends a frame, "" for none.
		slow, won  string
		stored     bool
		rule, step string
	}{
		{name: "a slow first call", slow: "projectTick", won: "loot", rule: "loot", step: "wake..chainTick"},
		{name: "a slow tick", slow: "demandTick", won: "loot", rule: "loot", step: "demandTick"},
		{name: "a slow party tick", slow: "keeperTick", won: "loot", rule: "loot", step: "summonGate..keeperTick"},
		{name: "a slow filter", slow: "playerTown", won: "loot", rule: "loot", step: "headBackTick..tripToBotLeader"},
		{name: "a slow early rule that did not match", slow: "heal", won: "loot", rule: "loot", step: `"rows dead..corpse"`},
		{name: "a slow rule that did not match", slow: "rebuff", won: "loot", rule: "loot", step: `"rows party fight..rebuff"`},
		{name: "a slow rule that did not match, none wins", slow: "rebuff", rule: `""`, step: `"rows party fight..rebuff"`},
		{name: "the slow rule that won", slow: "loot", won: "loot", rule: "loot", step: `"rows buff reach..loot"`},
		{name: "a slow last rule", slow: "idle", won: "idle", rule: "idle", step: `"rows valuables..idle"`},
		{name: "a slow store rule", slow: "store", won: "store", stored: true, rule: "store", step: `"rows store"`},
		{name: "a slow send", slow: "write", won: "loot", rule: "loot", step: "send"},
		{name: "a slow hook on the frame sent", slow: "hook", won: "loot", rule: "loot", step: "rest"},
		{name: "a slow first call after the rules", slow: "entrySettled", won: "loot", rule: "loot", step: "entrySettled..publishStatus"},
		{name: "a slow call after the rules", slow: "publishStatus", won: "loot", rule: "loot", step: "entrySettled..publishStatus"},
		{name: "a slow call after the rules, nothing sent", slow: "publishStatus", rule: `""`, step: "entrySettled..publishStatus"},
		{name: "slow queued events", slow: "events", won: "loot", rule: "loot", step: "events"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var r *rig
			spent := false
			hold := func(name string) {
				if name == tc.slow && !spent {
					spent = true
					r.clock.Advance(held)
				}
			}
			row := func(name string) rule {
				return rule{run: func(time.Time) (botclient.Action, bool) {
					hold(name)
					return ruleMove(), name == tc.won
				}}
			}
			call := func(name string) func(time.Time) {
				return func(time.Time) { hold(name) }
			}
			_, logged, configure := lateConfig()
			r = ruleRig(t, configure,
				ruleEntry(botclient.FeatureCombat, func(b *Brain) {
					b.supplyRule(botclient.FeatureCombat, "heal", row("heal"))
					for _, name := range []string{"projectTick", "demandTick", "keeperTick"} {
						b.supplyCall(name, call(name))
					}
					b.supplyFilter("playerTown", func(time.Time) skipSet { hold("playerTown"); return nil })
					for _, name := range []string{"entrySettled", "publishStatus"} {
						b.supplyAfter(name, func(string, botclient.Action, time.Time) { hold(name) })
					}
					b.sentHooks = append(b.sentHooks, func(botclient.Action, time.Time) { hold("hook") })
				}),
				ruleEntry(botclient.FeatureBuffs, func(b *Brain) { b.supplyRule(botclient.FeatureBuffs, "rebuff", row("rebuff")) }),
				ruleEntry(botclient.FeatureLoot, func(b *Brain) { b.supplyRule(botclient.FeatureLoot, "loot", row("loot")) }),
				ruleEntry(botclient.FeatureIdle, func(b *Brain) { b.supplyRule(botclient.FeatureIdle, "idle", row("idle")) }),
				ruleEntry(botclient.FeatureStore, func(b *Brain) { b.supplyStoreRule(botclient.FeatureStore, "store", row("store")) }),
			)
			r.b.out = holdSender{r.out, func() { hold("write") }}
			r.b.before = func(botclient.Event) []handler {
				return []handler{func(botclient.Event, time.Time) { hold("events") }}
			}
			if tc.stored {
				r.b.world.Self.StoreType = 1
			}
			l := newLoopSteps(t, r)
			if tc.slow == "events" {
				// A Die: the dead object's id and six flags.
				die := make([]byte, 1+7*4)
				die[0], die[5] = opcode.GameServerDie, 1
				queueFrames(t, r.b.queue, die)
			}
			l.timer()
			if got, want := r.out.count(), len(tc.won); (got == 0) != (want == 0) {
				t.Fatalf("frames = %d with %q won", got, tc.won)
			}
			l.timer()
			wantLine(t, logged, "late=29s", "arm=timer", "arm_took=30s", "rule="+tc.rule, "step="+tc.step, "step_took=30s")

			logged.Reset()
			r.clock.Advance(botmetrics.WakeWarnEvery)
			l.timer()
			wantLine(t, logged, "arm=timer", "arm_took=0s", "step=rest", "step_took=0s")
		})
	}
}

// TestSpecLoopLateWakeupStepBeforeASend: what runs between the last step and
// a frame's write is none of the write's: here the walk's edge, before a
// keepalive.
func TestSpecLoopLateWakeupStepBeforeASend(t *testing.T) {
	r, _, logged := lateRig(t)
	r.decisions(botclient.Action{})
	l := newLoopSteps(t, r)
	r.b.pace = botclient.NewPacer(t0.Add(-botclient.KeepaliveAfter))
	spent := false
	r.b.edge = func(time.Time) time.Time {
		if !spent {
			spent = true
			r.clock.Advance(30 * time.Second)
		}
		return time.Time{}
	}
	l.timer()
	if r.out.count() != 1 {
		t.Fatalf("frames = %d, want the keepalive", r.out.count())
	}
	l.timer()
	wantLine(t, logged, "arm=timer", "arm_took=30s", "step=rest", "step_took=30s")
}

// TestSpecLoopLateWakeupStepOfAnotherArm: any arm but the timer's is one
// step, under its own name.
func TestSpecLoopLateWakeupStepOfAnotherArm(t *testing.T) {
	r, _, logged := lateRig(t)
	r.decisions(botclient.Action{})
	r.b.before = func(botclient.Event) []handler {
		return []handler{func(botclient.Event, time.Time) { r.clock.Advance(30 * time.Second) }}
	}
	l := newLoopSteps(t, r)
	l.events(botclient.UserInfo{})
	l.timer()
	wantLine(t, logged, "arm=events", "step=events", "step_took=30s")
}

// TestRulesStepsNameTheirEnds: each step of the late-wakeup line that is a
// group is named by the first and the last call or row it runs.
func TestRulesStepsNameTheirEnds(t *testing.T) {
	named := func(first, last string) string {
		if first == last {
			return first
		}
		return first + ".." + last
	}
	first, open := "wake", 0
	for i, s := range beforeFirstRule {
		if s.step == "" {
			continue
		}
		if want := named(first, s.name); s.step != want {
			t.Errorf("step %q ends with the slot %q, want the name %q", s.step, s.name, want)
		}
		if open = i + 1; open < len(beforeFirstRule) {
			first = beforeFirstRule[open].name
		}
	}
	if open != len(beforeFirstRule) {
		t.Errorf("%d slots after the last step", len(beforeFirstRule)-open)
	}
	play, from := rowNames(playTable), 0
	for _, s := range rowSteps {
		i := slices.Index(play, s.last)
		if i < from {
			t.Fatalf("step %q ends with %q, out of order", s.step, s.last)
		}
		if want := "rows " + named(play[from], s.last); s.step != want {
			t.Errorf("step %q, want the name %q", s.step, want)
		}
		from = i + 1
	}
	if from != len(play) {
		t.Errorf("%d rows after the last step", len(play)-from)
	}
	if want := named(wakeAfter[0], wakeAfter[len(wakeAfter)-1]); stepAfter != want {
		t.Errorf("step %q after the rules, want the name %q", stepAfter, want)
	}
}
