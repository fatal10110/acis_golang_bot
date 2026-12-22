package brain

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The cost of one step of the new brain, on the input of the present brain's
// benchmarks (internal/botclient/bench_test.go; docs/composition.md section 8,
// ME4; #1136): a decision, an event batch and a send. CI runs them and prints
// them; nothing fails on a time. Each loop fails when its step stops doing the
// work it is there to measure.
//
// The brain is the hunting core: a zero persona names every feature of the
// table, so the event lists hold every handler and the rule table every row
// of it (the hunter's set is complete, #1157); no spot registry, travel map or
// navigation is configured, so a decision finds nothing to do but its own
// bookkeeping. They step the brain through the arms Run calls, as the present
// brain's do through the driver; internal/botclient's BenchmarkBrains* put the
// two on one input (docs/brain-baseline.md).

const (
	benchSelfID int32 = 0x10000001
	// benchFirstMob is the first of the monsters in sight; the rest follow it.
	benchFirstMob int32 = 0x20000001
	// benchCrowd is the monsters in sight on a busy hunting ground.
	benchCrowd = 30
)

// benchMobPos is where the i-th monster stands: rows of ten beside the bot.
func benchMobPos(i int) botclient.Point {
	return botclient.Point{X: int32(100 + 40*(i%10)), Y: int32(40 * (i / 10))}
}

// benchBrain is the brain of a bot that entered healthy at t0 with mobs
// monsters in sight, its writer counting the frames.
func benchBrain(bm *testing.B, mobs int) (*Brain, *benchOut) {
	bm.Helper()
	out := &benchOut{}
	var cfg botclient.BrainConfig
	cfg.Rand = rand.New(rand.NewPCG(1, 2))
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: benchSelfID, Name: "bot1"}, t0)
	w.Apply(botclient.UserInfo{
		ObjectID: benchSelfID, Name: "bot1", Level: 20,
		HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, InvLimit: 80,
		RunSpeed: 100, WalkSpeed: 50, Running: true,
	}, t0)
	for i := range mobs {
		w.Apply(botclient.NPCInfo{
			ObjectID: benchFirstMob + int32(i), NPCID: 20001, Attackable: true,
			Pos: benchMobPos(i), RunSpeed: 120, WalkSpeed: 50, Running: true,
		}, t0)
	}
	b := newBrain(w, botclient.NewEvents(64), out, newFakeClock(t0), cfg, features())
	b.start(t0)
	return b, out
}

// benchOut is the writer of a benchmark: it counts the frames.
type benchOut struct{ frames int }

func (o *benchOut) Send([]byte) error {
	o.frames++
	return nil
}

// BenchmarkStepDecision is one timer wake that decides: with no feature, no
// rule applies and no frame is written. About every five minutes of the bot's
// time a wake is for the keepalive, or sends it as well.
func BenchmarkStepDecision(bm *testing.B) {
	for _, bc := range []struct {
		name string
		mobs int
	}{
		{"alone", 0},
		{"crowd", benchCrowd},
	} {
		bm.Run(bc.name, func(bm *testing.B) {
			b, out := benchBrain(bm, bc.mobs)
			bm.ReportAllocs()
			for bm.Loop() {
				tick, frames := b.nextTick, out.frames
				due := b.due()
				b.clock.(*fakeClock).Advance(due.Sub(b.clock.Now()))
				if _, err := b.timerArm(nil, due, due); err != nil {
					bm.Fatal(err)
				}
				// A decision sets the next tick; the other wake is the
				// keepalive's.
				if b.nextTick.Equal(tick) && out.frames == frames {
					bm.Fatal("a wake that neither decided nor sent")
				}
			}
		})
	}
}

// benchBatch is one drain of the queue in a fight on a busy hunting ground:
// monsters moving and losing HP, swings at the bot and at each other, and the
// bot's own vitals. It names only objects of the burst, so applying it again
// replaces what the world holds and adds nothing.
func benchBatch() []botclient.Event {
	var batch []botclient.Event
	for i := range 8 {
		id, pos := benchFirstMob+int32(i), benchMobPos(i)
		batch = append(batch,
			botclient.MoveToLocation{ObjectID: id, Origin: pos, Dest: botclient.Point{X: pos.X + 30, Y: pos.Y}},
			botclient.StatusUpdate{ObjectID: id, Set: botclient.StatusHP | botclient.StatusMaxHP, HP: 60, MaxHP: 100})
	}
	for i := range 2 {
		id := benchFirstMob + int32(8+i)
		batch = append(batch,
			botclient.Attack{AttackerID: id, Pos: benchMobPos(8 + i), Hits: []botwire.AttackHit{{TargetID: benchSelfID, Damage: 3}}},
			botclient.Attack{AttackerID: id + 2, Pos: benchMobPos(10 + i), Hits: []botwire.AttackHit{{TargetID: id, Damage: 3}}})
	}
	return append(batch, botclient.StatusUpdate{
		ObjectID: benchSelfID, Set: botclient.StatusHP | botclient.StatusMaxHP | botclient.StatusMP | botclient.StatusMaxMP,
		HP: 90, MaxHP: 100, MP: 80, MaxMP: 100,
	})
}

// BenchmarkStepBatch is one queue arm over benchBatch. No timer runs between
// batches, so no decision is in the number.
func BenchmarkStepBatch(bm *testing.B) {
	b, out := benchBrain(bm, benchCrowd)
	batch := benchBatch()
	now := t0
	bm.ReportAllocs()
	for bm.Loop() {
		now = now.Add(100 * time.Millisecond)
		if err := b.queueArm(batch, now); err != nil {
			bm.Fatal(err)
		}
	}
	if out.frames != 0 {
		bm.Fatalf("a batch wrote %d frames", out.frames)
	}
}

// BenchmarkStepSend is one frame going out: the pacer's gate, the write and
// the sent list. A new brain's send takes the place of the present brain's
// here. With no feature the sent list is empty, so neither kind records
// anything of its own.
func BenchmarkStepSend(bm *testing.B) {
	attack := action(botclient.ActAttack, botwire.EncodeAction(benchFirstMob, botclient.Point{}))
	attack.SetObject(benchFirstMob)
	for _, bc := range []struct {
		name   string
		action botclient.Action
	}{
		{"keepalive", action(botclient.ActKeepalive, botwire.EncodeValidatePosition(botclient.Point{}, 0))},
		{"attack", attack},
	} {
		bm.Run(bc.name, func(bm *testing.B) {
			b, out := benchBrain(bm, benchCrowd)
			now := t0
			bm.ReportAllocs()
			for bm.Loop() {
				// One frame's refill of the bucket, so the pacer never
				// holds the frame back.
				now = now.Add(time.Second / botclient.FrameRate)
				frames := out.frames
				ok, err := b.send(bc.action, now)
				if err != nil || !ok || out.frames != frames+1 {
					bm.Fatalf("send = %v, %v, want the frame written", ok, err)
				}
			}
		})
	}
}
