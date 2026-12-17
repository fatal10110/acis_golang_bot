package botclient

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The cost of one step of the present brain, through the driver, on made-up
// input (docs/composition.md section 8, ME4): a decision, an event batch and a
// send. They are the numbers a new brain is held to. CI runs them and prints
// them; nothing fails on a time. Each loop fails when its step stops doing the
// work it is there to measure.

const (
	benchSelfID int32 = 0x10000001
	// benchFirstMob is the first of the monsters in sight; the rest follow it.
	benchFirstMob int32 = 0x20000001
	// benchCrowd is the monsters in sight on a busy hunting ground.
	benchCrowd = 30
)

// benchMobPos is where the i-th monster stands: rows of ten beside the bot.
func benchMobPos(i int) Point {
	return Point{X: int32(100 + 40*(i%10)), Y: int32(40 * (i / 10))}
}

// benchDriver is a bot of the default persona, its idle drift off, that entered
// healthy at t0 with mobs monsters in sight. It installs no observer: a step
// costs the brain's work and the driver's copy of each frame.
func benchDriver(bm *testing.B, mobs int) *Driver {
	bm.Helper()
	// The driver's queue arm runs the kernel spike in place of Brain.handle
	// when this is set.
	bm.Setenv(spikeEnv, "")
	rng := rand.New(rand.NewPCG(1, 2))
	ch, err := NewCharacter(botnames.DefaultMarker, "bot1", rng)
	if err != nil {
		bm.Fatal(err)
	}
	persona := DefaultPersona()
	persona.IdleChance = 0
	d, err := NewDriver(SessionConfig{}, "bot1", BotConfig{Character: ch, Brain: BrainConfig{Persona: persona}}, rng, t0, NewBrain)
	if err != nil {
		bm.Fatal(err)
	}
	burst := []Event{UserInfo{
		ObjectID: benchSelfID, Name: "bot1", Level: 20,
		HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, InvLimit: 80,
		RunSpeed: 100, WalkSpeed: 50, Running: true,
	}}
	for i := range mobs {
		burst = append(burst, NPCInfo{
			ObjectID: benchFirstMob + int32(i), NPCID: 20001, Attackable: true,
			Pos: benchMobPos(i), RunSpeed: 120, WalkSpeed: 50, Running: true,
		})
	}
	d.Enter(t0, Self{ObjectID: benchSelfID, Name: "bot1"}, burst...)
	d.Sent()
	return d
}

// BenchmarkStepDecision is one timer wake that decides: no rule applies, so
// the whole list is read and no rule writes a frame. About every five minutes
// of the bot's time a wake is for the keepalive, or sends it as well.
func BenchmarkStepDecision(bm *testing.B) {
	for _, bc := range []struct {
		name string
		mobs int
	}{
		{"alone", 0},
		{"crowd", benchCrowd},
	} {
		bm.Run(bc.name, func(bm *testing.B) {
			d := benchDriver(bm, bc.mobs)
			bm.ReportAllocs()
			for bm.Loop() {
				tick := d.brain.nextTick
				if _, err := d.Wake(d.Due()); err != nil {
					bm.Fatal(err)
				}
				sent := d.Sent()
				// A decision sets the next tick; the other wake is the
				// keepalive's.
				if d.brain.nextTick.Equal(tick) && len(sent) == 0 {
					bm.Fatal("a wake that neither decided nor sent")
				}
				for _, f := range sent {
					if f.Rule != "" {
						bm.Fatalf("rule %q wrote a frame", f.Rule)
					}
				}
			}
		})
	}
}

// benchBatch is one drain of the queue in a fight on a busy hunting ground:
// monsters moving and losing HP, swings at the bot and at each other, and the
// bot's own vitals. It names only objects of the burst, so applying it again
// replaces what the world holds and adds nothing.
func benchBatch() []Event {
	var batch []Event
	for i := range 8 {
		id, pos := benchFirstMob+int32(i), benchMobPos(i)
		batch = append(batch,
			MoveToLocation{ObjectID: id, Origin: pos, Dest: Point{X: pos.X + 30, Y: pos.Y}},
			StatusUpdate{ObjectID: id, Set: StatusHP | StatusMaxHP, HP: 60, MaxHP: 100})
	}
	for i := range 2 {
		id := benchFirstMob + int32(8+i)
		batch = append(batch,
			Attack{AttackerID: id, Pos: benchMobPos(8 + i), Hits: []botwire.AttackHit{{TargetID: benchSelfID, Damage: 3}}},
			Attack{AttackerID: id + 2, Pos: benchMobPos(10 + i), Hits: []botwire.AttackHit{{TargetID: id, Damage: 3}}})
	}
	return append(batch, StatusUpdate{
		ObjectID: benchSelfID, Set: StatusHP | StatusMaxHP | StatusMP | StatusMaxMP,
		HP: 90, MaxHP: 100, MP: 80, MaxMP: 100,
	})
}

// BenchmarkStepBatch is one queue arm over benchBatch. No timer runs between
// batches, so no decision is in the number.
func BenchmarkStepBatch(bm *testing.B) {
	d := benchDriver(bm, benchCrowd)
	batch := benchBatch()
	now := t0
	bm.ReportAllocs()
	for bm.Loop() {
		now = now.Add(100 * time.Millisecond)
		if err := d.OffSchedule().Events(now, batch...); err != nil {
			bm.Fatal(err)
		}
		if ended, err := d.Ended(); ended {
			bm.Fatalf("the session ended: %v", err)
		}
	}
	if sent := d.Sent(); len(sent) != 0 {
		bm.Fatalf("a batch wrote %d frames", len(sent))
	}
}

// BenchmarkStepSend is one frame going out: the pacer's gate, the write and
// what the brain records of it. Run has no send arm, so it calls Brain.send;
// a new brain's send takes its place here. The keepalive records nothing of
// its own; the attack records an attempt on its monster.
func BenchmarkStepSend(bm *testing.B) {
	for _, bc := range []struct {
		name   string
		action Action
	}{
		{"keepalive", Action{kind: ActKeepalive, payload: botwire.EncodeValidatePosition(Point{}, 0)}},
		{"attack", Action{kind: ActAttack, object: benchFirstMob, payload: botwire.EncodeAction(benchFirstMob, Point{})}},
	} {
		bm.Run(bc.name, func(bm *testing.B) {
			d := benchDriver(bm, benchCrowd)
			now := t0
			bm.ReportAllocs()
			for bm.Loop() {
				// One frame's refill of the bucket, so the pacer never
				// holds the frame back.
				now = now.Add(time.Second / FrameRate)
				d.at(now)
				ok, err := d.brain.send(bc.action, now)
				if err != nil || !ok {
					bm.Fatalf("send = %v, %v, want the frame written", ok, err)
				}
				if sent := d.Sent(); len(sent) != 1 {
					bm.Fatalf("wrote %d frames, want 1", len(sent))
				}
			}
		})
	}
}
