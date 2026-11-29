package botclient

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Death record test NPCs: two monsters of the spot and one it does not
// spawn.
const (
	deathMobA, deathMobB, deathMobOut         = int32(0x20000101), int32(0x20000102), int32(0x20000103)
	deathTplA, deathTplB, deathTplOut         = int32(20101), int32(20102), int32(20199)
	deathLevelA, deathLevelB                  = 7, 9
	deathPenaltyMsg, deathPenaltyRaisedMsg    = "bot: died", "bot: death penalty raised"
	deathLogAccount, deathLogCharacter        = "acc1", "Hero"
	deathLogRule                              = "spot"
	deathLogSpotName                          = "deathspot"
	deathLogLevel, deathLogClass, deathLogDie = int32(12), int32(10), 3 * time.Second
)

// deathLogBrain is a spot brain whose logger writes JSON to buf with the
// session's account, its only spot spawning deathTplA and deathTplB.
func deathLogBrain(t *testing.T, buf *bytes.Buffer) *Brain {
	t.Helper()
	sp := testSpot(deathLogSpotName, 1000, 0, 1, 20, 9)
	sp.Monsters = []datapack.Mob{{NPCID: deathTplA, Level: deathLevelA, Count: 3}}
	sp.Mobs = []datapack.Mob{{NPCID: deathTplB, Level: deathLevelB, Count: 3}}
	b := newSpotBrain(t, deathLogLevel, sp)
	b.log = slog.New(slog.NewJSONHandler(buf, nil)).With("account", deathLogAccount)
	b.world.Self.Name, b.world.Self.ClassID = deathLogCharacter, deathLogClass
	for _, m := range []struct{ id, tpl int32 }{{deathMobA, deathTplA}, {deathMobB, deathTplB}, {deathMobOut, deathTplOut}} {
		b.world.Apply(NPCInfo{ObjectID: m.id, NPCID: m.tpl, Attackable: true, Pos: Point{X: 1100}}, t0)
	}
	return b
}

// deathRecords are the INFO records named msg in buf, decoded.
func deathRecords(t *testing.T, buf *bytes.Buffer, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	dec := json.NewDecoder(bytes.NewReader(buf.Bytes()))
	for dec.More() {
		var r map[string]any
		if err := dec.Decode(&r); err != nil {
			t.Fatal(err)
		}
		if r["msg"] == msg {
			out = append(out, r)
		}
	}
	return out
}

// TestDeathLog checks the bot's own Die writes one INFO record (#774) with
// its account, character, level, class, position, the spot it holds and
// the earning flag, the latest rule, the NPC it died to (its hardest NPC
// attacker, else the one it engaged) with that NPC's level at the spot,
// and the death penalty before the death; another object's Die, and a Die
// while already dead, write none.
func TestDeathLog(t *testing.T) {
	type hit struct {
		id     int32
		damage int32
	}
	tests := []struct {
		name string
		// held holds the spot, earning, before the death.
		held, earning bool
		hits          []hit
		engaged       int32
		penalty       int32
		dead          bool
		die           int32
		// want is the record's fields; nil for no record.
		want map[string]any
	}{
		{
			name: "at an earning spot, killed by a spot monster", held: true, earning: true,
			hits: []hit{{deathMobA, 50}}, penalty: 3, die: selfID,
			want: map[string]any{"spot": deathLogSpotName, "earning": true, "npc": deathTplA, "npc_level": deathLevelA, "death_penalty": 3},
		},
		{
			name: "the hardest hitter is the killer, level from the aggressive mobs", held: true,
			hits: []hit{{deathMobA, 50}, {deathMobB, 80}}, die: selfID,
			want: map[string]any{"spot": deathLogSpotName, "earning": false, "npc": deathTplB, "npc_level": deathLevelB, "death_penalty": 0},
		},
		{
			name: "no spot: the engaged NPC, level unknown", engaged: deathMobA, penalty: 14, die: selfID,
			want: map[string]any{"spot": "", "earning": false, "npc": deathTplA, "npc_level": 0, "death_penalty": 14},
		},
		{
			name: "at the spot, killed by a monster it does not spawn", held: true,
			hits: []hit{{deathMobOut, 10}}, die: selfID,
			want: map[string]any{"spot": deathLogSpotName, "npc": deathTplOut, "npc_level": 0},
		},
		{
			name: "no NPC known", die: selfID,
			want: map[string]any{"spot": "", "npc": 0, "npc_level": 0, "player": ""},
		},
		{name: "another object's Die", held: true, hits: []hit{{deathMobA, 50}}, die: deathMobA},
		{name: "already dead", dead: true, die: selfID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := deathLogBrain(t, &buf)
			now := at(deathLogDie)
			s := &b.world.Self
			s.DeathPenalty, s.deathPenaltyKnown, s.Dead = tt.penalty, true, tt.dead
			if tt.held {
				i, ok := b.cfg.Spots.claim([]int{0})
				if !ok {
					t.Fatal("spot not claimed")
				}
				b.spot.idx, b.spot.held, b.spot.earning = i, true, tt.earning
			}
			for _, h := range tt.hits {
				b.world.hitBy(h.id, h.damage, now.Add(-time.Second))
			}
			b.engaged, b.lastRule = tt.engaged, deathLogRule
			pos := s.Position(now)
			if err := b.handle([]Event{Die{ObjectID: tt.die}}, now); err != nil {
				t.Fatal(err)
			}
			got := deathRecords(t, &buf, deathPenaltyMsg)
			if tt.want == nil {
				if len(got) != 0 {
					t.Fatalf("records %v, want none", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("%d records %v, want 1", len(got), got)
			}
			want := map[string]any{
				"level": "INFO", "account": deathLogAccount, "character": deathLogCharacter,
				"char_level": deathLogLevel, "class": deathLogClass, "rule": deathLogRule,
				"x": pos.X, "y": pos.Y, "z": pos.Z,
			}
			for k, v := range tt.want {
				want[k] = v
			}
			for k, v := range want {
				if gv, ok := got[0][k]; !ok || !sameJSON(gv, v) {
					t.Errorf("%s = %v (present %v), want %v", k, gv, ok, v)
				}
			}
		})
	}
}

// sameJSON reports whether a decoded JSON value equals want.
func sameJSON(got, want any) bool {
	g, err := json.Marshal(got)
	if err != nil {
		return false
	}
	w, err := json.Marshal(want)
	return err == nil && bytes.Equal(g, w)
}

// TestDeathPenaltyRaisedLog checks a death penalty the server raises writes
// one INFO record with the level before and the new one (#774): the raise's
// self-only system message 1916 after the session's first EtcStatusUpdate,
// never the entry frame, an equal level, a lift, or a later EtcStatusUpdate
// that may be another player's broadcast.
func TestDeathPenaltyRaisedLog(t *testing.T) {
	type step struct {
		name string
		ev   Event
		// from, to are the raise the step writes; to 0 for none.
		from, to int32
	}
	raise := func(n int32) Event { return SystemMessage{ID: msgDeathPenaltyLevelAdded, Number: n} }
	tests := []struct {
		name  string
		steps []step
	}{
		{
			name: "raised, held, lifted, raised again",
			steps: []step{
				{name: "entry frame", ev: EtcStatusUpdate{DeathPenalty: 2}},
				{name: "raised", ev: raise(3), from: 2, to: 3},
				{name: "same level", ev: raise(3)},
				{name: "a broadcast frame", ev: EtcStatusUpdate{DeathPenalty: 5}},
				{name: "lifted", ev: SystemMessage{ID: msgDeathPenaltyLifted}},
				{name: "raised from none", ev: raise(1), from: 0, to: 1},
			},
		},
		{
			name: "the server's raise order: frame then message",
			steps: []step{
				{name: "entry frame", ev: EtcStatusUpdate{DeathPenalty: 14}},
				{name: "the raise's frame", ev: EtcStatusUpdate{DeathPenalty: 15}},
				{name: "the raise's message", ev: raise(15), from: 14, to: 15},
			},
		},
		{
			name: "a message before the entry frame",
			steps: []step{
				{name: "unknown level", ev: raise(4)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := deathLogBrain(t, &buf)
			b.world.Self.DeathPenalty, b.world.Self.deathPenaltyKnown = 0, false
			for i, s := range tt.steps {
				buf.Reset()
				if err := b.handle([]Event{s.ev}, at(time.Duration(i+1)*time.Second)); err != nil {
					t.Fatal(err)
				}
				got := deathRecords(t, &buf, deathPenaltyRaisedMsg)
				if s.to == 0 {
					if len(got) != 0 {
						t.Errorf("%s: records %v, want none", s.name, got)
					}
					continue
				}
				if len(got) != 1 {
					t.Fatalf("%s: %d records %v, want 1", s.name, len(got), got)
				}
				for k, v := range map[string]any{
					"account": deathLogAccount, "character": deathLogCharacter, "char_level": deathLogLevel, "from": s.from, "death_penalty": s.to,
				} {
					if !sameJSON(got[0][k], v) {
						t.Errorf("%s: %s = %v, want %v", s.name, k, got[0][k], v)
					}
				}
			}
		})
	}
}
