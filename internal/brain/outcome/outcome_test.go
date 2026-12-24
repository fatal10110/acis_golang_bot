package outcome

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID  = int32(0x10000001)
	mob1    = int32(0x7000001)
	mob2    = int32(0x7000002)
	player  = int32(0x1000009)
	potion  = int32(1060)
	adenaID = int32(57)
)

// rig is an outcome over a world with two monsters in sight, a stay open and
// running since t0 on the spot index 3, as the arrival at a spot leaves it
// (Arrive needs a spot registry, which the specs play).
type rig struct {
	t *testing.T
	w *botclient.World
	o *Outcome
	q *botclient.OutcomeQueue
}

func newRig(t *testing.T) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.Exp = 100, 100, 5000
	w.Apply(botclient.NPCInfo{ObjectID: mob1, NPCID: 20001, Attackable: true}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: mob2, NPCID: 20001, Attackable: true}, t0)
	p := botclient.DefaultPersona()
	p.Potions = []int32{potion}
	q := botclient.NewOutcomeQueue()
	cfg := &botclient.BrainConfig{Persona: p, Outcomes: q}
	o := New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	o.stay = stay{open: true, idx: 3, since: t0, hp: 100, exp: 5000}
	return &rig{t: t, w: w, o: o, q: q}
}

// feed applies ev to the world at d and hands it to the stay, as the kernel's
// "stay" handler does after Apply.
func (r *rig) feed(d time.Duration, ev botclient.Event) {
	r.t.Helper()
	r.w.Apply(ev, at(d))
	r.o.Event(ev, at(d))
}

func (r *rig) records() []botclient.Outcome {
	var out []botclient.Outcome
	for {
		select {
		case o := <-r.q.Records():
			out = append(out, o)
		default:
			return out
		}
	}
}

func hitOn(attacker, target int32) botclient.Attack {
	return botclient.Attack{AttackerID: attacker, Hits: []botclient.AttackHit{{TargetID: target, Damage: 10}}}
}

// TestStayKills follows two kills, one a second attacker shared, a missed swing
// that follows nothing, and the HP the bot lost.
func TestStayKills(t *testing.T) {
	r := newRig(t)
	r.feed(10*time.Second, hitOn(selfID, mob1))
	r.feed(20*time.Second, botclient.StatusUpdate{ObjectID: selfID, Set: botclient.StatusHP, HP: 70})
	r.feed(30*time.Second, botclient.StatusUpdate{ObjectID: selfID, Set: botclient.StatusHP, HP: 90})
	r.feed(40*time.Second, botclient.Die{ObjectID: mob1})
	r.feed(45*time.Second, botclient.Attack{AttackerID: selfID, Hits: []botclient.AttackHit{{TargetID: mob2, Flags: botclient.HitMiss}}})
	if len(r.o.stay.hits) != 0 {
		t.Fatalf("a missed swing followed %v", r.o.stay.hits)
	}
	// Another player hit mob2 before the bot did: its kill is shared.
	r.w.Apply(botclient.CharInfo{ObjectID: player, Name: "other"}, t0)
	r.feed(50*time.Second, hitOn(player, mob2))
	r.feed(55*time.Second, hitOn(selfID, mob2))
	r.feed(70*time.Second, botclient.Die{ObjectID: mob2})

	st := &r.o.stay
	if st.rec.Kills != 2 || st.rec.Shared != 1 {
		t.Errorf("kills %d shared %d, want 2 and 1", st.rec.Kills, st.rec.Shared)
	}
	if st.rec.HPLost != 30 {
		t.Errorf("HPLost %d, want 30 (the heal is not subtracted)", st.rec.HPLost)
	}
	if st.killSum != 30+15 || st.soloSum != 30 {
		t.Errorf("killSum %v soloSum %v, want 45 and 30", st.killSum, st.soloSum)
	}
}

// TestStayEndHandsTheRecord ends a stay: the record is the queue's, with the
// means computed, and no stay is open after it.
func TestStayEndHandsTheRecord(t *testing.T) {
	r := newRig(t)
	o := r.o
	o.hooks.Fought = func() float64 { return 4 }
	r.feed(10*time.Second, hitOn(selfID, mob1))
	r.feed(20*time.Second, botclient.StatusUpdate{ObjectID: selfID, Set: botclient.StatusHP, HP: 60})
	r.feed(40*time.Second, botclient.Die{ObjectID: mob1})
	r.w.Self.Exp = 5600
	o.End(at(2 * time.Minute))

	got := r.records()
	if len(got) != 1 {
		t.Fatalf("%d records, want 1", len(got))
	}
	rec := got[0]
	if rec.Minutes != 2 || rec.Combat != 4 || rec.Exp != 600 || rec.Kills != 1 || rec.HPLost != 40 {
		t.Errorf("record %+v, want 2 minutes, 4 fighting, 600 exp, 1 kill, 40 HP lost", rec)
	}
	if rec.HPPerCombatMinute != 10 || rec.KillSeconds != 30 || rec.SoloKillSeconds != 30 {
		t.Errorf("means %v %v %v, want 10, 30 and 30", rec.HPPerCombatMinute, rec.KillSeconds, rec.SoloKillSeconds)
	}
	if o.stay.open {
		t.Error("the stay is still open after End")
	}
	o.End(at(3 * time.Minute))
	if len(r.records()) != 0 {
		t.Error("End without a stay queued a record")
	}
}

// TestPauseStopsTheStretch pauses at a teleport: what happens while paused
// counts for nothing and the monsters followed are forgotten.
func TestPauseStopsTheStretch(t *testing.T) {
	r := newRig(t)
	r.feed(10*time.Second, hitOn(selfID, mob1))
	r.o.Pause(at(time.Minute))
	st := &r.o.stay
	if st.running() || st.rec.Minutes != 1 || st.hits != nil {
		t.Fatalf("after Pause running %v, minutes %v, hits %v; want paused at 1 minute with none followed", st.running(), st.rec.Minutes, st.hits)
	}
	r.feed(2*time.Minute, botclient.StatusUpdate{ObjectID: selfID, Set: botclient.StatusHP, HP: 10})
	if st.rec.HPLost != 0 {
		t.Errorf("HPLost %d while paused", st.rec.HPLost)
	}
	r.o.Pause(at(3 * time.Minute))
	if st.rec.Minutes != 1 {
		t.Errorf("a second Pause added minutes: %v", st.rec.Minutes)
	}
}

// TestDrank counts the persona's HP potions of a running stay, and nothing else.
func TestDrank(t *testing.T) {
	tests := []struct {
		name    string
		id      int32
		running bool
		want    int64
	}{
		{"an HP potion", potion, true, 3},
		{"another item", 1835, true, 0},
		{"a paused stay", potion, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if !tt.running {
				r.o.stay.since = time.Time{}
			}
			r.o.Drank(tt.id, 3)
			if got := r.o.stay.rec.Potions; got != tt.want {
				t.Errorf("Potions %d, want %d", got, tt.want)
			}
		})
	}
}

// TestOwnDeath counts the bot's own death once, unless it entered the world
// dead, and feeds the spot table's deaths only for a monster's.
func TestOwnDeath(t *testing.T) {
	tests := []struct {
		name        string
		entered     bool
		monsterDied bool
		wantDeaths  int
		wantFed     int
	}{
		{"killed by a monster", false, true, 1, 1},
		{"killed by a player", false, false, 1, 0},
		{"entered the world dead", true, true, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.o.entered = func() bool { return tt.entered }
			r.o.stay.monsterDied = tt.monsterDied
			r.feed(time.Second, botclient.Die{ObjectID: selfID})
			if got := r.o.stay.rec.Deaths; got != tt.wantDeaths {
				t.Errorf("Deaths %d, want %d", got, tt.wantDeaths)
			}
			if got := r.o.stay.deaths; got != tt.wantFed {
				t.Errorf("deaths to feed %d, want %d", got, tt.wantFed)
			}
		})
	}
}

// TestKiller reads the player who killed the bot from its attackers: the
// hardest hitting player, a summon by its owner's name, and no monster.
func TestKiller(t *testing.T) {
	now := at(time.Second)
	tests := []struct {
		name  string
		hits  map[int32]int64
		owner func(int32) string
		wantK string
		wantN int32
	}{
		{"a monster alone", map[int32]int64{mob1: 50}, nil, "", 20001},
		{"a player and a monster", map[int32]int64{mob1: 50, player: 20}, nil, "other", 20001},
		{"nobody", nil, nil, "", 0},
		{"a summon of no known owner", map[int32]int64{summonID: 40}, nil, "", 0},
		{"a summon of a player", map[int32]int64{summonID: 40}, func(int32) string { return "owner" }, "owner", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.w.Apply(botclient.CharInfo{ObjectID: player, Name: "other"}, t0)
			r.w.Apply(botclient.NPCInfo{ObjectID: summonID, NPCID: 14001, Summon: true, Attackable: true}, t0)
			for id, dmg := range tt.hits {
				r.w.Apply(botclient.Attack{AttackerID: id, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: int32(dmg)}}}, now)
			}
			r.o.hooks.SummonOwner = tt.owner
			if got := r.o.killer(now); got != tt.wantK {
				t.Errorf("killer = %q, want %q", got, tt.wantK)
			}
			if got := r.o.attackerNPC(now); got != tt.wantN {
				t.Errorf("attackerNPC = %d, want %d", got, tt.wantN)
			}
		})
	}
}

const summonID = int32(0x7000099)

// TestFeedGate holds the spot table's feed to its gates: the first hours wait
// for feedEvery, a pause forces them, and a party ends the feed for good.
func TestFeedGate(t *testing.T) {
	r := newRig(t)
	table := botclient.NewSpotTable(botclient.DefaultDeathHours)
	r.o.cfg.SpotTable = table
	r.w.Self.Level = 20
	r.o.feed(at(4*time.Minute), false)
	if r.o.stay.fedMin != 0 {
		t.Fatalf("fed %v minutes under feedEvery", r.o.stay.fedMin)
	}
	r.o.feed(at(5*time.Minute), false)
	if r.o.stay.fedMin != 5 {
		t.Fatalf("fed %v minutes at feedEvery, want 5", r.o.stay.fedMin)
	}
	r.o.Pause(at(7 * time.Minute))
	if r.o.stay.fedMin != 7 {
		t.Fatalf("a pause fed %v minutes, want 7", r.o.stay.fedMin)
	}
	r.o.stay.grouped = true
	r.o.stay.since = at(7 * time.Minute)
	r.o.feed(at(20*time.Minute), true)
	if r.o.stay.fedMin != 7 {
		t.Errorf("a grouped stay fed %v minutes, want none more", r.o.stay.fedMin)
	}
}

// TestNilReceivers calls each exported method of Outcome on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var o *Outcome
	v := reflect.ValueOf(o)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Outcome panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if o.Hooks() != nil {
		t.Error("a nil Outcome has hooks")
	}
}

// TestNoStayWithoutASpot opens nothing: no spots (off), or no queue and no
// table.
func TestNoStayWithoutASpot(t *testing.T) {
	r := newRig(t)
	r.o.stay = stay{}
	r.o.Arrive(t0)
	if r.o.stay.open {
		t.Error("a stay opened with no spots")
	}
	r.o.cfg.Outcomes = nil
	r.o.Arrive(t0)
	if r.o.stay.open {
		t.Error("a stay opened with no queue and no table")
	}
}

// TestStayEndStampsTheBrain: a stay the new brain ends carries the brain of the queue view the bot
// hands it (botclient.OutcomeQueue.For), not one of its own.
func TestStayEndStampsTheBrain(t *testing.T) {
	r := newRig(t)
	r.o.cfg.Outcomes = r.q.For("new")
	r.o.End(at(time.Minute))
	got := r.records()
	if len(got) != 1 || got[0].Brain != "new" {
		t.Errorf("records = %+v, want one of brain new", got)
	}
}
