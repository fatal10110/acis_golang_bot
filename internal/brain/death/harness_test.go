package death

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID   = int32(0x10000001)
	leaderID = int32(0x10000002)
	mateID   = int32(0x10000003)
	foeID    = int32(0x10000009)
	wolfID   = int32(0x20000001)
	wolfNPC  = int32(20001)
	boarID   = int32(0x20000002)
	boarNPC  = int32(20002)
)

// rig is a Death over a world at t0 with the bot standing at the origin, a
// persona the test sets, and the records the logger wrote.
type rig struct {
	t       testing.TB
	w       *botclient.World
	persona *botclient.Persona
	cfg     *botclient.BrainConfig
	log     *bytes.Buffer
	escape  *walk.Breaker
	stand   *kit.SitStand
	hooks   *Hooks
	d       *Death
	// build, spots and pvp are what a test that needs them sets before it calls
	// rebuild; the defaults are the feature off.
	build func() facts.Build
	spots *spots.Spots
	pvp   *pvp.Pvp
	// told are the whispers the gate was asked about; gate is its answer.
	told []Action
	gate bool
}

func newRig(t testing.TB) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Bot", RunSpeed: 200, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.Level, w.Self.ClassID = 20, 13
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	r := &rig{
		t: t, w: w, persona: &botclient.Persona{}, cfg: &botclient.BrainConfig{}, log: &bytes.Buffer{},
		escape: &walk.Breaker{}, stand: &kit.SitStand{}, gate: true,
	}
	r.persona.Recover = botclient.RecoverPolicy{
		AcceptResurrection: true, ResurrectWait: 5 * time.Minute, SitByLeader: true, LeaderWait: 5 * time.Minute,
		Whisper: "where did you go?", FeeWhisper: "can't pay that teleport", JoinWait: 6 * time.Minute,
	}
	r.persona.Spots.DeathWindow = time.Hour
	r.build = func() facts.Build { return facts.Build{} }
	r.rebuild()
	return r
}

// rebuild makes the Death again from the rig's fields, before the test's first
// event: a test sets persona, config, build, spots and pvp first.
func (r *rig) rebuild() {
	r.d = New(Deps{
		World: r.w, Persona: r.persona, Cfg: r.cfg, Log: slog.New(slog.NewJSONHandler(r.log, nil)),
		Build: func() facts.Build { return r.build() }, Decision: func() string { return "farm" },
		Allow: func(a Action, _ time.Time) bool { r.told = append(r.told, a); return r.gate },
		Stand: r.stand, Escape: r.escape, Spots: r.spots, Pvp: r.pvp,
	})
	r.hooks = r.d.Hooks()
}

// restart is the persona's death policy: a restart request.
func restart(*botclient.World, time.Time) Action {
	var a Action
	a.SetKind(botclient.ActRestart)
	return a
}

// die applies the bot's own death the way the kernel's lists do: the entered
// mark and the handlers before the world applies the Die, then the world.
func (r *rig) die(now time.Time) {
	r.t.Helper()
	e := botclient.Die{ObjectID: selfID}
	r.d.EnteredDead(e)
	r.d.Died(e, now)
	r.d.Record(e, now)
	r.w.Apply(e, now)
}

// settle is the session's first decision made.
func (r *rig) settle() { r.d.Settled() }

// monster puts the hostile monster id of template npc in sight and has it hit
// the bot for damage at now.
func (r *rig) monster(id, npc int32, damage int64, now time.Time) {
	r.t.Helper()
	r.w.Apply(botclient.NPCInfo{ObjectID: id, NPCID: npc, Attackable: true, Pos: botclient.Point{X: 30}}, now)
	r.w.Apply(botclient.Attack{AttackerID: id, Pos: botclient.Point{X: 30}, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: int32(damage)}}}, now)
}

// party puts the bot in a party led by leaderID with the members given.
func (r *rig) party(members ...botclient.PartyMember) {
	r.t.Helper()
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: members}, t0)
}

func (r *rig) member(id int32, name string, hp int32) botclient.PartyMember {
	return botclient.PartyMember{ObjectID: id, Name: name, HP: hp, MaxHP: 100, ClassID: 10, Level: 20}
}

// records are the log's records with message msg, in order.
func (r *rig) records(msg string) []map[string]any {
	r.t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(r.log.String()), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			r.t.Fatalf("log line %q: %v", line, err)
		}
		if rec["msg"] == msg {
			out = append(out, rec)
		}
	}
	return out
}

// one is the one record with message msg.
func (r *rig) one(msg string) map[string]any {
	r.t.Helper()
	got := r.records(msg)
	if len(got) != 1 {
		r.t.Fatalf("%d records %q, want 1", len(got), msg)
	}
	return got[0]
}
