package botclient

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Death trail test effects: a poison, a buff and an expired poison.
const (
	trailPoison, trailBuff, trailOldPoison = int32(4082), int32(1040), int32(4083)
	trailTplLevelA, trailTplLevelOut       = 99, 31
)

// TestDeathLogNPCLevel checks the death record's killer level (#852): the
// spot's level for one of its mobs, the template's off the spot or with no
// spot held, 0 for a template the map lacks or no map; npc_of_spot only for
// a mob of the held spot, npc_aggro for an aggressive template.
func TestDeathLogNPCLevel(t *testing.T) {
	tests := []struct {
		name    string
		held    bool
		noMap   bool
		hit     int32
		engaged int32
		want    map[string]any
	}{
		{
			name: "killer of the spot: the spot's level", held: true, hit: deathMobA,
			want: map[string]any{"npc": deathTplA, "npc_level": deathLevelA, "npc_of_spot": true, "npc_aggro": false},
		},
		{
			name: "killer off the spot: its template's level", held: true, hit: deathMobOut,
			want: map[string]any{"npc": deathTplOut, "npc_level": trailTplLevelOut, "npc_of_spot": false, "npc_aggro": true},
		},
		{
			name: "no spot held: the template's level", engaged: deathMobA,
			want: map[string]any{"npc": deathTplA, "npc_level": trailTplLevelA, "npc_of_spot": false, "npc_aggro": false},
		},
		{
			name: "template the map lacks", engaged: deathMobB,
			want: map[string]any{"npc": deathTplB, "npc_level": 0, "npc_of_spot": false},
		},
		{
			name: "no map", noMap: true, engaged: deathMobOut,
			want: map[string]any{"npc": deathTplOut, "npc_level": 0, "npc_of_spot": false, "npc_aggro": false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := deathLogBrain(t, &buf)
			if !tt.noMap {
				b.cfg.Travel = &TravelMap{
					npcLevels: map[int32]int{deathTplA: trailTplLevelA, deathTplOut: trailTplLevelOut},
					aggro:     map[int32]int{deathTplOut: 300},
				}
			}
			now := at(deathLogDie)
			if tt.held {
				i, ok := b.cfg.Spots.claim([]int{0})
				if !ok {
					t.Fatal("spot not claimed")
				}
				b.spot.idx, b.spot.held = i, true
			}
			if tt.hit != 0 {
				b.world.hitBy(tt.hit, 10, now.Add(-time.Second))
			}
			b.engaged = tt.engaged
			got := dieRecord(t, b, &buf, now)
			checkRecord(t, got, tt.want)
		})
	}
}

// TestDeathLogTrail checks the death record's trail of the life it ends
// (#853): the last hpTrailLen HP values with how long before the death
// each came, the poison and bleed effects still on, the last attacker even
// past attackerWindow, the last rule taken, and the Z dropped within
// zDropWindow; the last attacker is forgotten with the death.
func TestDeathLogTrail(t *testing.T) {
	type step struct {
		at time.Duration
		ev Event
	}
	self := func(hp int32, z int32) UserInfo {
		return UserInfo{
			ObjectID: selfID, Name: deathLogCharacter, ClassID: deathLogClass, Level: deathLogLevel,
			HP: hp, MaxHP: 100, RunSpeed: 100, WalkSpeed: 50, Running: true, Pos: Point{X: 500, Z: z},
		}
	}
	status := func(hp int32) StatusUpdate { return StatusUpdate{ObjectID: selfID, Set: StatusHP, HP: hp} }
	die := 20 * time.Second
	tests := []struct {
		name     string
		steps    []step
		hit      int32
		hitAt    time.Duration
		poisoned bool
		combat   bool
		rules    []step
		want     map[string]any
	}{
		{
			name: "a drain: even HP steps, a poison, no attacker",
			steps: []step{
				{die - 10*time.Second, status(90)},
				{die - 8*time.Second, status(80)},
				{die - 6*time.Second, status(60)},
				{die - 4*time.Second, status(40)},
				{die - 2*time.Second, status(20)},
				{die - 2*time.Second + time.Millisecond, status(20)},
				{die - 100*time.Millisecond, status(0)},
			},
			poisoned: true, combat: true,
			want: map[string]any{
				"hp_trail": "80@-8s,60@-6s,40@-4s,20@-2s,0@-100ms", "debuffs": "4082:POISON",
				"in_combat": true, "moving": false, "npc": 0,
				"last_attacker": 0, "last_attacker_npc": 0, "last_attacker_ago": "", "z_drop": 0,
				"last_rule": "", "last_rule_ago": "",
			},
		},
		{
			name:  "a fall: one drop as the Z drops",
			steps: []step{{die - 3*time.Second, self(100, 2000)}, {die - 500*time.Millisecond, self(0, 1200)}},
			want: map[string]any{
				"hp_trail": "100@-3s,0@-500ms", "z_drop": 800, "z": 1200, "debuffs": "",
				"in_combat": false, "last_attacker": 0,
			},
		},
		{
			name:  "a Z drop older than the window",
			steps: []step{{die - 9*time.Second, self(100, 2000)}, {die - 500*time.Millisecond, self(0, 1200)}},
			want:  map[string]any{"z_drop": 0, "z": 1200},
		},
		{
			name: "the last attacker past attackerWindow, the last rule taken",
			hit:  deathMobOut, hitAt: die - 30*time.Second,
			rules: []step{{at: die - 12*time.Second, ev: nil}},
			want: map[string]any{
				"npc": 0, "last_attacker": deathMobOut, "last_attacker_npc": deathTplOut, "last_attacker_ago": "30s",
				"last_rule": deathLogRule, "last_rule_ago": "12s", "rule": "",
			},
		},
		{
			name: "a player hit it last",
			hit:  pcID, hitAt: die - 2*time.Second,
			want: map[string]any{"last_attacker": pcID, "last_attacker_npc": 0, "last_attacker_ago": "2s"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := deathLogBrain(t, &buf)
			b.cfg.Travel = &TravelMap{skills: map[datapack.SkillRef]datapack.Skill{
				{ID: trailPoison, Level: 1}:    {Type: "POISON"},
				{ID: trailOldPoison, Level: 1}: {Type: "POISON"},
				{ID: trailBuff, Level: 1}:      {Type: "BUFF"},
			}}
			now := at(die)
			for _, st := range tt.steps {
				if err := b.handle([]Event{st.ev}, at(st.at)); err != nil {
					t.Fatal(err)
				}
			}
			if tt.poisoned {
				if b.world.Buffs == nil {
					b.world.Buffs, b.world.BuffLevels = map[int32]time.Time{}, map[int32]int32{}
				}
				for skill, end := range map[int32]time.Time{trailPoison: now.Add(5 * time.Second), trailOldPoison: now.Add(-time.Second), trailBuff: {}} {
					b.world.Buffs[skill], b.world.BuffLevels[skill] = end, 1
				}
			}
			if tt.hit != 0 {
				b.world.hitBy(tt.hit, 10, at(tt.hitAt))
			}
			for _, r := range tt.rules {
				b.trail.ruled(deathLogRule, at(r.at))
				b.trail.ruled("", at(r.at+time.Second))
			}
			b.world.Self.InCombat = tt.combat
			b.lastRule = ""
			checkRecord(t, dieRecord(t, b, &buf, now), tt.want)
			if b.world.lastHit != (lastHit{}) {
				t.Errorf("last hit %+v kept past the death", b.world.lastHit)
			}
		})
	}
}

// dieRecord hands b its own Die at now and returns the one death record.
func dieRecord(t *testing.T, b *Brain, buf *bytes.Buffer, now time.Time) map[string]any {
	t.Helper()
	if err := b.handle([]Event{Die{ObjectID: selfID}}, now); err != nil {
		t.Fatal(err)
	}
	got := deathRecords(t, buf, deathPenaltyMsg)
	if len(got) != 1 {
		t.Fatalf("%d records %v, want 1", len(got), got)
	}
	return got[0]
}

// checkRecord reports every field of want the record lacks or differs on.
func checkRecord(t *testing.T, got, want map[string]any) {
	t.Helper()
	for k, v := range want {
		if gv, ok := got[k]; !ok || !sameJSON(gv, v) {
			t.Errorf("%s = %v (present %v), want %v", k, gv, ok, v)
		}
	}
}

// TestStandDieLine checks the stand-and-die line (#853): standDieTicks
// decisions in a row sending nothing while in combat, HP never rising and
// ending lower, write one INFO line, at most one per standDieEvery; a rule
// that acts, leaving combat or a heal restarts the count. A hold counts only
// with no creature attacking the bot, no rule matched with or without one.
func TestStandDieLine(t *testing.T) {
	type tick struct {
		rule   string
		combat bool
		hp     int32
		// act is a rule's action other than a hold.
		act bool
	}
	falling := func(n int, from int32) []tick {
		out := make([]tick, n)
		for i := range out {
			out[i] = tick{combat: true, hp: from - int32(i)*5}
		}
		return out
	}
	held := func(n int, from int32) []tick {
		out := falling(n, from)
		for i := range out {
			out[i].rule = "attacked"
		}
		return out
	}
	tests := []struct {
		name  string
		ticks []tick
		// every is the time between two ticks.
		every time.Duration
		// hit has a creature attacking the bot throughout.
		hit  bool
		want int
	}{
		{name: "falling HP for standDieTicks ticks", ticks: falling(standDieTicks, 100), every: time.Second, want: 1},
		{name: "one tick short", ticks: falling(standDieTicks-1, 100), every: time.Second},
		{name: "steady HP", ticks: []tick{{"", true, 80, false}, {"", true, 80, false}, {"", true, 80, false}, {"", true, 80, false}, {"", true, 80, false}, {"", true, 80, false}}, every: time.Second},
		{
			name:  "a rule taken restarts the count",
			ticks: []tick{{"", true, 100, false}, {"", true, 95, false}, {"attacked", true, 90, true}, {"", true, 85, false}, {"", true, 80, false}, {"", true, 75, false}, {"", true, 70, false}},
			every: time.Second,
		},
		{
			name:  "out of combat",
			ticks: []tick{{"", false, 100, false}, {"", false, 95, false}, {"", false, 90, false}, {"", false, 85, false}, {"", false, 80, false}},
			every: time.Second,
		},
		{
			name:  "a heal restarts the count",
			ticks: []tick{{"", true, 100, false}, {"", true, 95, false}, {"", true, 99, false}, {"", true, 95, false}, {"", true, 90, false}, {"", true, 85, false}},
			every: time.Second,
		},
		{name: "rate limited within standDieEvery", ticks: falling(15, 100), every: time.Second, want: 1},
		{name: "again past standDieEvery", ticks: falling(15, 100), every: standDieEvery / 10, want: 2},
		{name: "no rule while hit", ticks: falling(standDieTicks, 100), every: time.Second, hit: true, want: 1},
		{name: "a hold with no attacker", ticks: held(standDieTicks, 100), every: time.Second, want: 1},
		{name: "a hold while hit", ticks: held(standDieTicks, 100), every: time.Second, hit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b, _ := newTestBrain(t, DefaultPersona())
			b.log = slog.New(slog.NewJSONHandler(&buf, nil))
			for i, tk := range tt.ticks {
				now := at(time.Duration(i) * tt.every)
				b.world.Self.InCombat, b.world.Self.HP = tk.combat, tk.hp
				if tt.hit {
					b.world.Attackers = map[int32]*Attacker{npcID: {Last: now}}
				}
				var a Action
				if tk.act {
					a.kind = actAttack
				}
				b.standDieCheck(tk.rule, a, now)
			}
			got := deathRecords(t, &buf, "bot: standing in combat")
			if len(got) != tt.want {
				t.Fatalf("%d lines %v, want %d", len(got), got, tt.want)
			}
			if tt.want > 0 {
				attackers := 0
				if tt.hit {
					attackers = 1
				}
				checkRecord(t, got[0], map[string]any{"hp_from": 100, "hp": 100 - 5*(standDieTicks-1), "ticks": standDieTicks, "attackers": attackers})
			}
		})
	}
}

// TestIndexNPCLevels checks every NPC template's level is indexed, and
// levelOf gives 0 for one the map lacks or no map.
func TestIndexNPCLevels(t *testing.T) {
	m := &TravelMap{npcLevels: indexNPCLevels(map[int32]datapack.NPC{20101: {ID: 20101, Level: 7}, 20102: {ID: 20102, Level: 0}})}
	var none *TravelMap
	for _, tt := range []struct {
		m    *TravelMap
		npc  int32
		want int
	}{{m, 20101, 7}, {m, 20102, 0}, {m, 20199, 0}, {none, 20101, 0}} {
		if got := tt.m.levelOf(tt.npc); got != tt.want {
			t.Errorf("levelOf(%d) = %d, want %d", tt.npc, got, tt.want)
		}
	}
}

// TestStandDieWake drives the stand-and-die line and last_rule through the
// brain's own decisions (#853): a bot low on MP rests out of combat, then
// stands in combat with no attacker, potion or heal while its HP falls, so
// rule "attacked" holds it for standDieTicks wakes; it writes one line, and
// its death record names the rule it last took.
func TestStandDieWake(t *testing.T) {
	var buf bytes.Buffer
	p := DefaultPersona()
	p.IdleChance = 0
	b, _ := newTestBrain(t, p)
	b.log = slog.New(slog.NewJSONHandler(&buf, nil))
	b.world.Self.MP = 20
	decideAt(t, b, 0)
	if b.lastRule != "rest" {
		t.Fatalf("rule %q out of combat on low MP, want rest", b.lastRule)
	}
	b.world.Self.InCombat = true
	for i := range standDieTicks + 2 {
		now := time.Second + time.Duration(i)*time.Second
		if err := b.handle([]Event{StatusUpdate{ObjectID: selfID, Set: StatusHP, HP: int32(100 - 5*i)}}, at(now)); err != nil {
			t.Fatal(err)
		}
		decideAt(t, b, now)
		if b.lastRule != "attacked" {
			t.Fatalf("wake %d took rule %q in combat, want attacked", i, b.lastRule)
		}
	}
	lines := deathRecords(t, &buf, "bot: standing in combat")
	if len(lines) != 1 {
		t.Fatalf("%d stand lines %v, want 1", len(lines), lines)
	}
	checkRecord(t, lines[0], map[string]any{
		"rule": "attacked", "hp_from": 100, "hp": 100 - 5*(standDieTicks-1), "ticks": standDieTicks,
		"attackers": 0, "last_rule": "attacked", "last_rule_ago": "0s",
	})
	die := time.Duration(standDieTicks+3) * time.Second
	got := dieRecord(t, b, &buf, at(die))
	checkRecord(t, got, map[string]any{"rule": "attacked", "last_rule": "attacked", "last_rule_ago": "1s", "in_combat": true})
	if b.trail.hpN != 0 || b.trail.zN != 0 {
		t.Errorf("trail after the death holds %d HP and %d Z samples, want an empty trail", b.trail.hpN, b.trail.zN)
	}
}
