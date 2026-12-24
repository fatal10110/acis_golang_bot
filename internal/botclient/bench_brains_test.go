package botclient_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The two brains side by side on one input (docs/composition.md section 8,
// ME4; #1157): the hunter's persona and the hunter with supplies, the same burst, the same batch, each
// stepped through the driver as the spec suite steps it, so each pays the
// driver's copy of a frame alike. The new brain is brain.New's, the one a
// session plays. CI runs them and prints them; nothing fails on a time. The
// per-step benchmarks of each package (BenchmarkStep* in internal/botclient
// and internal/brain) stay the numbers a regression is read from.

const (
	cmpSelfID    int32 = 0x10000001
	cmpFirstMob  int32 = 0x20000001
	cmpCrowd           = 30
	cmpBatchMobs       = 8
)

var cmpStart = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func cmpMobPos(i int) botclient.Point {
	return botclient.Point{X: int32(100 + 40*(i%10)), Y: int32(40 * (i / 10))}
}

// cmpBrains are the brains compared, by the name the benchmark prints.
var cmpBrains = []struct {
	name  string
	build func(*botclient.World, *botclient.Events, botclient.Sender, botclient.Clock, botclient.BrainConfig) (botclient.Stepped, error)
}{
	{"present", func(w *botclient.World, q *botclient.Events, out botclient.Sender, c botclient.Clock, cfg botclient.BrainConfig) (botclient.Stepped, error) {
		return botclient.Stepping(botclient.NewBrain(w, q, out, c, cfg)), nil
	}},
	{"new", func(w *botclient.World, q *botclient.Events, out botclient.Sender, c botclient.Clock, cfg botclient.BrainConfig) (botclient.Stepped, error) {
		return brain.New(w, q, out, c, cfg)
	}},
}

// cmpPersonas are the personas compared, by the name the benchmark prints: the
// hunter's (#1157) and the hunter with supplies (#1160), the hunter with the town errands (#1161), the hunter in a party (#1162), the hunter at the market (#1163) and the farmer preset's (#1165).
var cmpPersonas = []struct {
	name    string
	persona func() botclient.Persona
}{
	{"hunter", botclient.HunterPersona},
	{"supplies", botclient.HunterSuppliesPersona},
	{"town", botclient.HunterTownPersona},
	{"party", botclient.HunterPartyPersona},
	{"market", botclient.HunterMarketPersona},
	{"farmer", cmpFarmerPersona},
}

// cmpFarmerPersona is the farmer preset's persona as cmd/bots builds it (damagePersona, which
// botclient cannot import): the default persona in the Damage role, picking up any ground item.
func cmpFarmerPersona() botclient.Persona {
	p := botclient.DefaultPersona()
	p.Role = botclient.RoleDamage
	p.Loot.Ground = botclient.GroundAny
	return p
}

// cmpDriver is a bot of persona that entered healthy at cmpStart with mobs
// monsters in sight, on the brain build makes.
func cmpDriver(bm *testing.B, persona botclient.Persona, mobs int, build func(*botclient.World, *botclient.Events, botclient.Sender, botclient.Clock, botclient.BrainConfig) (botclient.Stepped, error)) *botclient.Driver {
	bm.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	ch, err := botclient.NewCharacter(botnames.DefaultMarker, "bot1", rng)
	if err != nil {
		bm.Fatal(err)
	}
	d, err := botclient.NewDriverOf(botclient.SessionConfig{}, "bot1", botclient.BotConfig{Character: ch, Brain: botclient.BrainConfig{Persona: persona}}, rng, cmpStart,
		func(w *botclient.World, q *botclient.Events, out botclient.Sender, c botclient.Clock, cfg botclient.BrainConfig) botclient.Stepped {
			s, err := build(w, q, out, c, cfg)
			if err != nil {
				bm.Fatal(err)
			}
			return s
		})
	if err != nil {
		bm.Fatal(err)
	}
	burst := []botclient.Event{botclient.UserInfo{
		ObjectID: cmpSelfID, Name: "bot1", Level: 20,
		HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, InvLimit: 80,
		RunSpeed: 100, WalkSpeed: 50, Running: true,
	}}
	for i := range mobs {
		burst = append(burst, botclient.NPCInfo{
			ObjectID: cmpFirstMob + int32(i), NPCID: 20001, Attackable: true,
			Pos: cmpMobPos(i), RunSpeed: 120, WalkSpeed: 50, Running: true,
		})
	}
	d.Enter(cmpStart, botclient.Self{ObjectID: cmpSelfID, Name: "bot1"}, burst...)
	d.Sent()
	return d
}

// BenchmarkBrainsDecision is one timer wake of the hunter, and of the hunter
// with supplies, on each brain. The bot has no spot registry, no navigation and
// no travel map (so no shop to visit), so a decision reads the table and writes
// what the world gives it (frames/op).
func BenchmarkBrainsDecision(bm *testing.B) {
	for _, p := range cmpPersonas {
		for _, mobs := range []struct {
			name string
			n    int
		}{{"alone", 0}, {"crowd", cmpCrowd}} {
			for _, c := range cmpBrains {
				bm.Run(p.name+"/"+mobs.name+"/"+c.name, func(bm *testing.B) {
					d := cmpDriver(bm, p.persona(), mobs.n, c.build)
					frames := 0
					bm.ReportAllocs()
					for bm.Loop() {
						if _, err := d.Wake(d.Due()); err != nil {
							bm.Fatal(err)
						}
						frames += len(d.Sent())
					}
					bm.ReportMetric(float64(frames)/float64(bm.N), "frames/op")
				})
			}
		}
	}
}

// BenchmarkBrainsBatch is one queue arm of the hunter, and of the hunter with
// supplies, on each brain over a fight's batch: monsters moving and losing HP, swings at the bot and at each
// other, and the bot's own vitals.
func BenchmarkBrainsBatch(bm *testing.B) {
	var batch []botclient.Event
	for i := range cmpBatchMobs {
		id, pos := cmpFirstMob+int32(i), cmpMobPos(i)
		batch = append(batch,
			botclient.MoveToLocation{ObjectID: id, Origin: pos, Dest: botclient.Point{X: pos.X + 30, Y: pos.Y}},
			botclient.StatusUpdate{ObjectID: id, Set: botclient.StatusHP | botclient.StatusMaxHP, HP: 60, MaxHP: 100})
	}
	for i := range 2 {
		id := cmpFirstMob + int32(cmpBatchMobs+i)
		batch = append(batch,
			botclient.Attack{AttackerID: id, Pos: cmpMobPos(cmpBatchMobs + i), Hits: []botwire.AttackHit{{TargetID: cmpSelfID, Damage: 3}}},
			botclient.Attack{AttackerID: id + 2, Pos: cmpMobPos(cmpBatchMobs + 2 + i), Hits: []botwire.AttackHit{{TargetID: id, Damage: 3}}})
	}
	batch = append(batch, botclient.StatusUpdate{
		ObjectID: cmpSelfID, Set: botclient.StatusHP | botclient.StatusMaxHP | botclient.StatusMP | botclient.StatusMaxMP,
		HP: 90, MaxHP: 100, MP: 80, MaxMP: 100,
	})
	for _, p := range cmpPersonas {
		for _, c := range cmpBrains {
			bm.Run(p.name+"/"+c.name, func(bm *testing.B) {
				d := cmpDriver(bm, p.persona(), cmpCrowd, c.build)
				now := cmpStart
				bm.ReportAllocs()
				for bm.Loop() {
					now = now.Add(100 * time.Millisecond)
					if err := d.OffSchedule().Events(now, batch...); err != nil {
						bm.Fatal(err)
					}
					if ended, err := d.Ended(); ended {
						bm.Fatalf("the session ended: %v", err)
					}
					d.Sent()
				}
			})
		}
	}
}
