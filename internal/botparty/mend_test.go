package botparty

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// TestPlanHealerFirst (#1718): a live party with no healer member takes the free healer of its
// town before a new group does, and no other party gets that priority.
func TestPlanHealerFirst(t *testing.T) {
	waiting := DefaultPolicy()
	waiting.FormPerPass = 0
	short := []Candidate{farmer("F", 20, 0), support("S", 20, 100)}
	free := []Candidate{farmer("G", 20, 3000), healer("H", 20, 300)}
	tests := []struct {
		name  string
		p     Policy
		party []Candidate
		free  []Candidate
		st    func(*State)
		// ends is the account whose run ends after a first pass, for a second one.
		ends string
		want map[string][]string
		why  map[string]string
	}{
		{
			name:  "a healer a waiting group would hold",
			p:     waiting,
			party: short, free: free,
			want: map[string][]string{"F": {"H", "S"}},
		},
		{
			name:  "a healer a new group of this pass would take",
			p:     DefaultPolicy(),
			party: short, free: free,
			want: map[string][]string{"F": {"H", "S"}},
		},
		{
			name:  "a party at Size takes it as its fourth",
			p:     waiting,
			party: []Candidate{farmer("F", 20, 0), support("S", 20, 100), support("T", 20, 200)}, free: free,
			want: map[string][]string{"F": {"H", "S", "T"}},
		},
		{
			name:  "a party with a healer leaves a waiting group's healer",
			p:     waiting,
			party: []Candidate{farmer("F", 20, 0), healer("Own", 20, 100)}, free: free,
			want: map[string][]string{"F": {"Own"}},
			why:  map[string]string{"h": WhySeatWaits},
		},
		{
			name: "a dead healer holds its seat",
			p:    waiting,
			party: []Candidate{farmer("F", 20, 0), func() Candidate {
				c := healer("Own", 20, 100)
				c.HP = 0
				return c
			}()}, free: free,
			want: map[string][]string{"F": {"Own"}},
			why:  map[string]string{"h": WhySeatWaits},
		},
		{
			name:  "a healer out of range holds its seat",
			p:     waiting,
			party: []Candidate{farmer("F", 20, 0), healer("Own", 20, 5000)}, free: free,
			want: map[string][]string{"F": {"Own"}},
			why:  map[string]string{"h": WhySeatWaits},
		},
		{
			name:  "a healer whose run ended holds its seat",
			p:     waiting,
			party: []Candidate{farmer("F", 20, 0), healer("Own", 20, 100)}, free: free,
			ends: "own",
			want: map[string][]string{"F": {"Own"}},
			why:  map[string]string{"h": WhySeatWaits},
		},
		{
			name:  "a banned healer is passed over for another",
			p:     waiting,
			party: short, free: []Candidate{healer("H", 20, 100), healer("I", 20, 9000)},
			st:   func(st *State) { st.PairBans[pairKey("f", "h")] = t0.Add(time.Hour) },
			want: map[string][]string{"F": {"I", "S"}},
			why:  map[string]string{"h": WhySeatNone},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, cs := established(append([]Candidate(nil), tt.party...)...)
			cs = append(cs, tt.free...)
			if tt.st != nil {
				tt.st(&st)
			}
			st, _ = Plan(st, cs, tt.p, t0)
			if tt.ends != "" {
				cs = slices.DeleteFunc(cs, func(c Candidate) bool { return c.Account == tt.ends })
				st, _ = Plan(st, cs, tt.p, t0.Add(30*time.Second))
			}
			if got := sortedParties(st); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parties %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(st.Unseated, tt.why) {
				t.Errorf("unseated %v, want %v", st.Unseated, tt.why)
			}
		})
	}
}

// TestPlanHealerFirstOrder: with one healer for two parties that lack one, the party of the
// higher leader takes it, wherever its record stands.
func TestPlanHealerFirstOrder(t *testing.T) {
	low, lowCs := established(farmer("F", 19, 0), support("S", 19, 100))
	high, highCs := established(farmer("G", 20, 200), support("T", 20, 300))
	high.Parties[0].ID = 2
	low.Parties, low.NextID = append(low.Parties, high.Parties...), 3
	cs := append(append(lowCs, highCs...), healer("H", 20, 400))
	st, _ := Plan(low, cs, DefaultPolicy(), t0)
	want := map[string][]string{"F": {"S"}, "G": {"H", "T"}}
	if got := sortedParties(st); !reflect.DeepEqual(got, want) {
		t.Errorf("parties %v, want %v", got, want)
	}
}

// TestPlanHealerReplaced is the home runs' largest no healer break mended (#1718): the healer
// never comes within range, the party drops it after BehindFor and takes a waiting one, and it
// lasts past NoHealerFor.
func TestPlanHealerReplaced(t *testing.T) {
	p := DefaultPolicy()
	p.FormPerPass = 0
	st, cs := established(farmer("F", 20, 0), healer("H", 20, 5000), support("S", 20, 100))
	cs = append(cs, farmer("G", 20, 3000), healer("I", 20, 300))
	for _, at := range []time.Duration{0, 10 * time.Minute, 10*time.Minute + 30*time.Second} {
		var os []Order
		st, os = Plan(st, cs, p, t0.Add(at))
		answer(cs, os, AnswerOK)
	}
	want := map[string][]string{"F": {"I", "S"}}
	if got := sortedParties(st); !reflect.DeepEqual(got, want) {
		t.Fatalf("parties %v, want %v", got, want)
	}
	cs[0].Members, cs[3+1].Leader = []string{"S", "I"}, "F"
	st, _ = Plan(st, cs, p, t0.Add(25*time.Minute))
	if pt := partyByID(st, 1); pt == nil || pt.State == Broken {
		t.Errorf("party %+v, want it live past NoHealerFor", pt)
	}
}

// TestPlanMissing (#1718): a party broken on no healer or on no bot member names the member it
// lacks and what that was doing when it was lost.
func TestPlanMissing(t *testing.T) {
	type pass struct {
		at     time.Duration
		change func([]Candidate) []Candidate
	}
	change := func(account string, f func(*Candidate)) func([]Candidate) []Candidate {
		return func(cs []Candidate) []Candidate { f(find(cs, account)); return cs }
	}
	remove := func(account string) func([]Candidate) []Candidate {
		return func(cs []Candidate) []Candidate {
			return slices.DeleteFunc(cs, func(c Candidate) bool { return c.Account == account })
		}
	}
	behind := func(c *Candidate) { c.Position, c.Rule, c.Errand = Point{X: 5000}, "errand", "shop" }
	left := func(c *Candidate) { c.Slot, c.PartyLeft, c.Rule = "", LeftLeft, "idle" }
	dead := func(c *Candidate) { c.HP, c.Rule = 0, "dead" }
	duo := []Candidate{farmer("F", 20, 0), healer("H", 20, 100), support("S", 20, 200)}
	tests := []struct {
		name   string
		party  []Candidate
		free   []Candidate
		st     func(*State)
		passes []pass
		why    string
		want   Absent
	}{
		{
			name: "no healer: the one dropped behind", party: duo, why: WhyNoHealer,
			passes: []pass{{change: change("h", behind)}, {at: 10 * time.Minute}, {at: 20 * time.Minute}},
			want:   Absent{Account: "h", Cause: AbsentBehind, Rule: "errand", Errand: "shop", Distance: 5000, At: t0.Add(10 * time.Minute)},
		},
		{
			name: "no healer: the one that left", party: duo, why: WhyNoHealer,
			passes: []pass{{change: change("h", left)}, {at: 10 * time.Minute}},
			want:   Absent{Account: "h", Cause: LeftLeft, Rule: "idle", Distance: 100, At: t0},
		},
		{
			name: "no healer: a member still dead", party: duo, why: WhyNoHealer,
			passes: []pass{{change: change("h", dead)}, {at: 10 * time.Minute}},
			want:   Absent{Account: "h", Cause: AbsentDead, Dead: true, Rule: "dead", Distance: 100, At: t0.Add(10 * time.Minute)},
		},
		{
			name: "no healer: a member offline, its distance stale", party: duo, why: WhyNoHealer,
			passes: []pass{{change: change("h", dead)}, {at: 8 * time.Minute, change: change("h", func(c *Candidate) { c.Online = false })}, {at: 10 * time.Minute}},
			want:   Absent{Account: "h", Cause: AbsentOffline, Dead: true, Rule: "dead", Distance: -1, At: t0.Add(10 * time.Minute)},
		},
		{
			name: "no healer: the run ended, the other member lost after it", why: WhyNoHealer,
			party: append(append([]Candidate(nil), duo...), support("T", 20, 300)),
			passes: []pass{
				{},
				{at: 30 * time.Second, change: remove("h")},
				{at: 6 * time.Minute},
				{at: 7 * time.Minute, change: change("s", left)},
				{at: 11 * time.Minute},
			},
			want: Absent{Account: "h", Cause: AbsentGone, Distance: -1, At: t0.Add(6 * time.Minute)},
		},
		{
			name: "no healer: a member with no run, the other member lost after it", why: WhyNoHealer,
			party: append(append([]Candidate(nil), duo...), support("T", 20, 300)),
			passes: []pass{
				{change: change("h", dead)},
				{at: 6 * time.Minute, change: remove("h")},
				{at: 7 * time.Minute, change: change("s", left)},
				{at: 10 * time.Minute},
			},
			want: Absent{Account: "h", Cause: AbsentOffline, Distance: -1, At: t0.Add(10 * time.Minute)},
		},
		{
			name: "no healer: the replacement, not the first", party: duo, why: WhyNoHealer,
			free: []Candidate{healer("I", 20, 300)},
			passes: []pass{
				{change: change("h", left)},
				{at: 30 * time.Second},
				{at: time.Minute, change: change("i", left)},
				{at: 11 * time.Minute},
			},
			want: Absent{Account: "i", Cause: LeftLeft, Rule: "idle", Distance: 300, At: t0.Add(time.Minute)},
		},
		{
			name: "no bot member: the last one dropped", why: WhyNoMember,
			party: []Candidate{farmer("F", 20, 0), support("S", 20, 200)},
			passes: []pass{{change: change("s", func(c *Candidate) {
				c.PartyCall, c.Rule = "store", "store"
			})}},
			want: Absent{Account: "s", Cause: AbsentIneligible, Rule: "store", Distance: 200, At: t0},
		},
		{
			name: "no bot member: a pin's last one left it", why: WhyNoMember,
			party: []Candidate{farmer("F", 20, 0), support("S", 20, 200)},
			st: func(st *State) {
				st.Parties[0].Pinned, st.Parties[0].Group = true, "Pin"
			},
			passes: []pass{{change: change("s", left)}},
			want:   Absent{Account: "s", Cause: AbsentLeftPin, Rule: "idle", Distance: 200, At: t0},
		},
		{
			name: "no bot member: the last one strayed into a player's party", why: WhyNoMember,
			party: []Candidate{farmer("F", 20, 0), support("S", 20, 200)},
			st:    func(st *State) { st.Parties[0].Await = map[string]bool{"s": true} },
			passes: []pass{{change: change("s", func(c *Candidate) {
				c.Slot, c.Leader, c.Members, c.Rule = "", "Player", []string{c.Character}, "idle"
			})}},
			want: Absent{Account: "s", Cause: AbsentStrayed, Rule: "idle", Distance: 200, At: t0},
		},
		{
			name: "another break names none", party: duo, why: WhyLeaderGone,
			passes: []pass{{change: change("f", func(c *Candidate) { c.Online = false })}, {at: 5 * time.Minute}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, cs := established(append([]Candidate(nil), tt.party...)...)
			cs = append(cs, tt.free...)
			if tt.st != nil {
				tt.st(&st)
			}
			for _, s := range tt.passes {
				if s.change != nil {
					cs = s.change(cs)
				}
				var os []Order
				st, os = Plan(st, cs, DefaultPolicy(), t0.Add(s.at))
				answer(cs, os, AnswerOK)
			}
			pt := partyByID(st, 1)
			if pt == nil || pt.Why != tt.why {
				t.Fatalf("party %+v, want broken on %q", pt, tt.why)
			}
			if pt.Missing != tt.want {
				t.Errorf("missing %+v, want %+v", pt.Missing, tt.want)
			}
		})
	}
}
