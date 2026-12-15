package botclient_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// wantKeys fails unless log record r has exactly the keys of want and the
// values of values.
func wantKeys(t *testing.T, r map[string]any, want string, values map[string]any) {
	t.Helper()
	keys := strings.Fields(want)
	slices.Sort(keys)
	if got := processKeys(r); !slices.Equal(got, keys) {
		t.Fatalf("record keys %q, want %q", got, keys)
	}
	for k, v := range values {
		if r[k] != v {
			t.Errorf("record %s = %v, want %v", k, r[k], v)
		}
	}
}

// Features: trainer, trainer give-up.
//
// A walk to a trainer's spawn that no route reaches says which trainer,
// from where, and why the walker stopped (#1051).
func TestSpecTrainerWalkStopRecord(t *testing.T) {
	x, y, z := geotest.PocketInside.World()
	spawn := botclient.Point{X: int32(x), Y: int32(y), Z: int32(z)}
	cfg := trainerConfig()
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Persona.TrainerReach = 1 << 20
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{botclient.TrainerNPC: {spawn}})
	l := newLogged(t, cfg)
	l.enter(me(botclient.ClassHumanMystic, 15, 200))
	l.framesFor(time.Minute)

	wantKeys(t, l.record("trainer: try failed"),
		"aim_x aim_y aim_z char_level class level npc npc_x npc_y npc_z reason sp step walk x y z",
		map[string]any{
			"step": "walk", "reason": "unreachable", "char_level": 15.0, "sp": 200.0,
			"class": float64(botclient.ClassHumanMystic), "x": 0.0, "y": 0.0,
			"npc": float64(botclient.TrainerNPC), "npc_x": float64(spawn.X), "npc_y": float64(spawn.Y),
		})
	if why, _ := l.record("trainer: try failed")["walk"].(string); !strings.HasPrefix(why, "unreachable: ") {
		t.Errorf("walk = %q, want the walker's reason", why)
	}
}

// Features: trainer, trainer give-up.
//
// A trainer whose page never opens is named with the clicks spent on it, and
// the errand's bound running out while the bot talks to another one names
// that one and the place (#1051).
func TestSpecTrainerTalkStopRecord(t *testing.T) {
	const second int32 = 0x20000002
	l := newLogged(t, trainerConfig())
	l.enter(me(botclient.ClassHumanMystic, 15, 200), trainerInSight)
	l.want(10*time.Second, "train", botwire.ClientAction{ObjectID: trainerID})
	l.feed(botclient.MyTargetSelected{ObjectID: trainerID})
	// The errand stands shunned until shortly before its 5 minute bound.
	l.framesFor(4*time.Minute + 50*time.Second)

	wantKeys(t, l.record("trainer: try failed"),
		"char_level class clicks level npc npc_x npc_y npc_z reason sp step x y z",
		map[string]any{
			"step": "talk", "reason": "clicks", "clicks": 6.0,
			"npc": float64(botclient.TrainerNPC), "npc_x": 100.0, "npc_y": 0.0,
		})

	l.feed(botclient.NPCInfo{ObjectID: second, NPCID: botclient.TrainerNPC, Pos: botclient.Point{Y: 120}})
	l.want(5*time.Second, "train", botwire.ClientAction{ObjectID: second})
	l.feed(botclient.MyTargetSelected{ObjectID: second})
	l.framesFor(time.Minute)

	wantKeys(t, l.record("trainer: giving up until the next level"),
		"after class clicks level npc npc_x npc_y npc_z sp why x y z",
		map[string]any{
			"why": "the trainer's page never opened", "level": 15.0,
			"npc": float64(botclient.TrainerNPC), "npc_x": 0.0, "npc_y": 120.0,
		})
}
