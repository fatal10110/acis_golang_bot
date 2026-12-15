package botparty

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// npcNecro is the example order's template: a level 24 monster dropping and spoiling item 1804.
const npcNecro int32 = 21000

// order1804 is a hunt order on npcNecro for item 1804, spoil worth more than drop, with units
// units outstanding, at a spot of event ev.
func order1804(units int64, ev string) HuntOrder {
	return HuntOrder{
		NPC: npcNecro, Level: 24, Drop: 10, Spoiled: 50, Items: []int32{1804}, Units: units,
		Spots: []OrderSpot{{Spot: "necro_a", Share: 0.5, Event: ev}, {Spot: "necro_b", Share: 0.25}},
	}
}

// demander is c as a demand candidate: it attacks when hits, kills npcNecro in 36 s, earns
// 100 an hour where it farms, farms the ssq_event spots and sells item 1804 when sells.
func demander(c Candidate, hits, sells bool) Candidate {
	c.Attacks = hits
	if hits {
		c.OrderKills = []OrderKill{{NPC: npcNecro, Seconds: 36, Spots: []string{"necro_a", "necro_b"}}}
	}
	c.EarnHour = 100
	c.SignsEvents = []string{"ssq_event"}
	if sells {
		c.Sells = []int32{1804}
	}
	return c
}

// demandCands are the example: Scavenger 27 (a spoiler), fighters 28 and 37, healer 30.
func demandCands() []Candidate {
	scav := demander(farmer("Scav", 27, 30), true, false)
	scav.Spoils = true
	return []Candidate{
		demander(farmer("Fighter37", 37, 10), true, true),
		demander(farmer("Fighter28", 28, 20), true, true),
		scav,
		demander(healer("Healer", 30, 40), false, false),
	}
}

func demandPolicy() Policy {
	p := DefaultPolicy()
	p.FormPerPass = 0
	return p
}

// hunted are the live demand parties as leader name to member names.
func hunted(st State) map[string][]string {
	out := make(map[string][]string)
	for _, pt := range st.Parties {
		if pt.State != Broken && pt.Hunt != nil {
			out[pt.Leader.Character] = pt.memberNames()
		}
	}
	return out
}

func TestPlanDemandForms(t *testing.T) {
	cs := demandCands()
	st, os := PlanDemand(State{}, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0)
	if got, want := hunted(st), map[string][]string{"Fighter28": {"Healer", "Scav"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("demand parties = %v, want %v", got, want)
	}
	pt := st.Parties[0]
	want := &Hunt{NPC: npcNecro, Level: 24, Spot: "necro_a", Items: []int32{1804}, NonHitters: []string{"Healer"}, Receiver: "Fighter28"}
	if !reflect.DeepEqual(pt.Hunt, want) || !pt.Keepers || pt.Earn != 300 || pt.Units != 1 {
		t.Fatalf("party = hunt %+v keepers %v earn %v units %v; want %+v, keepers, earn 300, units 1", pt.Hunt, pt.Keepers, pt.Earn, pt.Units, want)
	}
	// Two hitters at 100 kills an hour, half the spot's spawns, spoiled at 50.
	if pt.Worth != 5000 {
		t.Errorf("worth = %v, want 5000", pt.Worth)
	}
	if got, want := strs(os), []string{"healer:join Fighter28 Scav", "scav:join Fighter28 Healer"}; !slices.Equal(got, want) {
		t.Fatalf("orders = %v, want %v", got, want)
	}
	for _, o := range os {
		if o.NonHitter != (o.Account == "healer") {
			t.Errorf("%s NonHitter = %v", o.Account, o.NonHitter)
		}
	}
	answer(cs, os, AnswerOK)
	_, os = PlanDemand(st, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0.Add(time.Second))
	if len(os) != 1 || os[0].Kind != OrderLead || os[0].Hunt != pt.Hunt || !os[0].Keepers || os[0].NonHitter {
		t.Fatalf("lead = %+v, want the hunt's keepers lead", os)
	}
}

func TestPlanDemandNotFormed(t *testing.T) {
	cutoff, err := ParseXPCutoff("level 2")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		cands  func() []Candidate
		policy func(*Policy)
		order  HuntOrder
	}{
		{name: "demand parties 0", policy: func(p *Policy) { p.Demand.Parties = 0 }},
		{name: "cutoff leaves the 27 out of the 30's party", cands: func() []Candidate {
			cs := demandCands()
			return []Candidate{cs[2], cs[3]}
		}, policy: func(p *Policy) { p.XPCutoff = cutoff }},
		{name: "under the margin", policy: func(p *Policy) { p.Demand.Margin = 10000 }},
		{name: "no sale route", cands: func() []Candidate {
			cs := demandCands()
			for i := range cs {
				cs[i].Sells = nil
			}
			return cs
		}},
		{name: "a member not in the spot's event", order: order1804(1, "ssq_seal1_twilight")},
		{name: "every spot out of the leader's reach", order: func() HuntOrder {
			o := order1804(1, "")
			for i := range o.Spots {
				o.Spots[i].Center = Point{X: HuntReach + 100}
			}
			return o
		}()},
		{name: "every hitter found an item of the order", cands: func() []Candidate {
			cs := demandCands()
			for i := range cs {
				if cs[i].Attacks {
					cs[i].Found = []int32{1804}
				}
			}
			return cs
		}},
		{name: "no units", order: order1804(0, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := demandCands()
			if tt.cands != nil {
				cs = tt.cands()
			}
			p := DefaultPolicy()
			if tt.policy != nil {
				tt.policy(&p)
			}
			o := tt.order
			if o.NPC == 0 {
				o = order1804(1, "")
			}
			if o.Spots[0].Event != "" {
				// The only spot left is the event's.
				o.Spots = o.Spots[:1]
			}
			st, os := PlanDemand(State{}, slices.Clone(cs), []HuntOrder{o}, p, t0)
			if len(hunted(st)) != 0 {
				t.Fatalf("demand parties = %v, want none", hunted(st))
			}
			// The plan is Plan's, as with no order.
			wantSt, wantOs := Plan(State{}, slices.Clone(cs), p, t0)
			if !reflect.DeepEqual(st, wantSt) || !reflect.DeepEqual(os, wantOs) {
				t.Errorf("plan = %+v %v, want Plan's %+v %v", st, strs(os), wantSt, strs(wantOs))
			}
		})
	}
}

// TestPlanDemandSevenSigns: a spot of a Seven Signs event when every member farms its spots.
func TestPlanDemandSevenSigns(t *testing.T) {
	o := order1804(1, "ssq_event")
	o.Spots = o.Spots[:1]
	st, _ := PlanDemand(State{}, demandCands(), []HuntOrder{o}, demandPolicy(), t0)
	if len(st.Parties) != 1 || st.Parties[0].Hunt == nil || st.Parties[0].Hunt.Spot != "necro_a" {
		t.Fatalf("parties = %+v, want the necro_a demand party", st.Parties)
	}
}

// left is the bot of account clearing its party slot itself, as a member does that leaves.
func left(account string) func([]Candidate) {
	return mod(account, func(c *Candidate) { c.Leader, c.Members, c.Slot = "", nil, "" })
}

func TestPlanDemandEnds(t *testing.T) {
	tests := []struct {
		name  string
		after time.Duration
		cands func([]Candidate)
		// pre runs a pass after cands, before the one at after: the timers start.
		pre    bool
		hunts  []HuntOrder
		why    string
		policy func(*Policy)
	}{
		{name: "units filled", after: time.Minute, hunts: []HuntOrder{order1804(0, "")}, why: WhyDemandFilled},
		{name: "order gone", after: time.Minute, why: WhyDemandFilled},
		{
			name: "a member found the last unit", after: time.Minute, hunts: []HuntOrder{order1804(1, "")},
			cands: mod("scav", func(c *Candidate) { c.Found = []int32{1804} }), why: WhyDemandFound,
		},
		{
			// The finder's sale trip takes the members off the party before the pass that reads the find.
			name: "a member found it and the members left", after: time.Minute, hunts: []HuntOrder{order1804(1, "")},
			cands: mods(mod("fighter28", func(c *Candidate) { c.Found = []int32{1804} }), left("scav"), left("healer")), why: WhyDemandFound,
		},
		{name: "under the margin", after: time.Minute, hunts: []HuntOrder{func() HuntOrder {
			o := order1804(1, "")
			o.Drop, o.Spoiled = 0.001, 0.001
			return o
		}()}, why: WhyDemandMargin},
		{
			name: "leader off the spot past NoSpotFor", after: 16 * time.Minute, hunts: []HuntOrder{order1804(1, "")}, pre: true,
			cands: mod("fighter28", func(c *Candidate) { c.Spot = "band_spot" }), why: WhyNoSpot,
		},
		{name: "demand parties off", after: time.Minute, why: WhyDemandOff, policy: func(p *Policy) { p.Demand.Parties = 0 }},
		{name: "past the hold", after: time.Hour, hunts: []HuntOrder{order1804(1, "")}, why: WhyDemandHold},
		{name: "kept", after: time.Minute, hunts: []HuntOrder{order1804(1, "")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := demandCands()
			st, os := PlanDemand(State{}, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0)
			answer(cs, os, AnswerOK)
			st, os = PlanDemand(st, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0.Add(time.Second))
			answer(cs, os, AnswerOK)
			// The leader leads on the hunt's spot.
			lead := find(cs, "fighter28")
			lead.Leader, lead.Members, lead.Spot = "Fighter28", []string{"Healer", "Scav"}, "necro_a"
			if tt.cands != nil {
				tt.cands(cs)
			}
			if tt.pre {
				st, _ = PlanDemand(st, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0.Add(2*time.Second))
			}
			p := demandPolicy()
			if tt.policy != nil {
				tt.policy(&p)
			}
			st, _ = PlanDemand(st, cs, tt.hunts, p, t0.Add(tt.after))
			pt := st.Parties[0]
			switch {
			case tt.why == "" && pt.State == Broken:
				t.Fatalf("party broke: %s", pt.Why)
			case tt.why != "" && (pt.State != Broken || pt.Why != tt.why):
				t.Fatalf("party %v %q, want broken %q", pt.State, pt.Why, tt.why)
			}
		})
	}
}

// TestPlanDemandCooldown: after the hold, neither the order nor its members join a demand party
// inside the cooldown, though Policy.Cooldown let them group again; past it they do.
func TestPlanDemandCooldown(t *testing.T) {
	other := order1804(1, "")
	other.NPC++
	hunts := []HuntOrder{order1804(1, ""), other}
	cs := demandCands()
	st, os := PlanDemand(State{}, cs, hunts, demandPolicy(), t0)
	answer(cs, os, AnswerOK)
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(time.Hour))
	if pt := st.Parties[0]; pt.Why != WhyDemandHold {
		t.Fatalf("party %v %q, want broken on the hold", pt.State, pt.Why)
	}
	for i := range cs {
		cs[i].Slot, cs[i].Sent, cs[i].Leader, cs[i].Members = "", Sent{}, "", nil
	}
	// Past Policy.Cooldown (5 min), inside the demand cooldown (an hour).
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(time.Hour+10*time.Minute))
	if got := hunted(st); len(got) != 0 {
		t.Fatalf("demand parties inside the cooldown = %v, want none", got)
	}
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(2*time.Hour+time.Minute))
	if got := hunted(st); len(got) != 1 {
		t.Fatalf("demand parties past the cooldown = %v, want one", got)
	}
}

// TestPlanDemandSkipsFinder: a candidate holding a found want claim on an item of the order (the
// leader's pick among them) joins no demand party for it; the others form it.
func TestPlanDemandSkipsFinder(t *testing.T) {
	cs := demandCands()
	find(cs, "fighter28").Found = []int32{1804}
	find(cs, "scav").Sells = []int32{1804}
	st, _ := PlanDemand(State{}, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0)
	got := hunted(st)
	if len(got) != 1 {
		t.Fatalf("demand parties = %v, want one", got)
	}
	for lead, ms := range got {
		if lead == "Fighter28" || slices.Contains(ms, "Fighter28") {
			t.Fatalf("demand party %s %v seats the finder", lead, ms)
		}
	}
}

// TestPlanDemandReach: the spot is the highest share in the leader's reach, not the highest one.
func TestPlanDemandReach(t *testing.T) {
	o := order1804(1, "")
	o.Spots[0].Center = Point{Y: HuntReach + 100}
	st, _ := PlanDemand(State{}, demandCands(), []HuntOrder{o}, demandPolicy(), t0)
	if len(st.Parties) != 1 || st.Parties[0].Hunt == nil || st.Parties[0].Hunt.Spot != "necro_b" {
		t.Fatalf("parties = %+v, want the necro_b demand party", st.Parties)
	}
}

// TestPlanDemandNoSpotCools: a demand party broken on no spot cools its order down, so the next
// free bots form it not again inside the cooldown; past it they do.
func TestPlanDemandNoSpotCools(t *testing.T) {
	hunts := []HuntOrder{order1804(1, "")}
	cs := demandCands()
	st, os := PlanDemand(State{}, cs, hunts, demandPolicy(), t0)
	answer(cs, os, AnswerOK)
	st, os = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(time.Second))
	answer(cs, os, AnswerOK)
	lead := find(cs, "fighter28")
	lead.Leader, lead.Members, lead.Spot = "Fighter28", []string{"Healer", "Scav"}, "band_spot"
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(2*time.Second))
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(16*time.Minute))
	if pt := st.Parties[0]; pt.Why != WhyNoSpot {
		t.Fatalf("party %v %q, want broken on no spot", pt.State, pt.Why)
	}
	for i := range cs {
		cs[i].Slot, cs[i].Sent, cs[i].Leader, cs[i].Members, cs[i].Spot = "", Sent{}, "", nil, ""
	}
	// Past Policy.Cooldown (5 min) and RePairAfter, inside the demand cooldown (an hour).
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(50*time.Minute))
	if got := hunted(st); len(got) != 0 {
		t.Fatalf("demand parties inside the cooldown = %v, want none", got)
	}
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(16*time.Minute+time.Hour+time.Minute))
	if got := hunted(st); len(got) != 1 {
		t.Fatalf("demand parties past the cooldown = %v, want one", got)
	}
}

// TestPlanDemandWalks: the spot is one the leader can walk to: not one behind a teleport, however
// near in straight line, and with none no bot leads the party.
func TestPlanDemandWalks(t *testing.T) {
	tests := []struct {
		name string
		// walk are the spots every hitter walks to.
		walk []string
		// want is the party's spot, "" for no party.
		want string
	}{
		{"both", []string{"necro_a", "necro_b"}, "necro_a"},
		{"not the best one", []string{"necro_b"}, "necro_b"},
		{"none", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := demandCands()
			for i := range cs {
				if len(cs[i].OrderKills) > 0 {
					cs[i].OrderKills[0].Spots = tt.walk
				}
			}
			st, _ := PlanDemand(State{}, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0)
			got := ""
			if len(st.Parties) == 1 && st.Parties[0].Hunt != nil {
				got = st.Parties[0].Hunt.Spot
			}
			if got != tt.want {
				t.Fatalf("hunt spot = %q, want %q", got, tt.want)
			}
		})
	}
}
