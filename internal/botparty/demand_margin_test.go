package botparty

import (
	"strings"
	"testing"
	"time"
)

// formedHunt is the example's demand party of order1804, formed and led, with its candidates.
func formedHunt(t *testing.T) (State, []Candidate, []HuntOrder) {
	t.Helper()
	hunts := []HuntOrder{order1804(1, "")}
	cs := demandCands()
	st, os := PlanDemand(State{}, cs, hunts, demandPolicy(), t0)
	answer(cs, os, AnswerOK)
	st, os = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(time.Second))
	answer(cs, os, AnswerOK)
	lead := find(cs, "fighter28")
	lead.Leader, lead.Members, lead.Spot = "Fighter28", []string{"Healer", "Scav"}, "necro_a"
	if len(st.Parties) != 1 || st.Parties[0].Hunt == nil {
		t.Fatalf("parties = %+v, want one demand party", st.Parties)
	}
	return st, cs, hunts
}

// TestPlanDemandMarginCools: a demand party broken on the margin cools its order down, so it is
// not formed again at once, and says what its worth was computed from.
func TestPlanDemandMarginCools(t *testing.T) {
	st, cs, hunts := formedHunt(t)
	poor := []HuntOrder{order1804(1, "")}
	poor[0].Drop, poor[0].Spoiled = 0.1, 0.5
	st, _ = PlanDemand(st, cs, poor, demandPolicy(), t0.Add(2*time.Second))
	pt := st.Parties[0]
	if pt.Why != WhyDemandMargin {
		t.Fatalf("party %v %q, want broken on the margin", pt.State, pt.Why)
	}
	if want := "share=0.50 drop=0 spoiled=0 Fighter28:36.0s"; !strings.HasPrefix(pt.Detail, want) {
		t.Errorf("detail = %q, want it to start %q", pt.Detail, want)
	}
	for i := range cs {
		cs[i].Slot, cs[i].Sent, cs[i].Leader, cs[i].Members = "", Sent{}, "", nil
	}
	tests := []struct {
		name string
		at   time.Duration
		want int
	}{
		{"past Policy.Cooldown, inside the demand cooldown", 10 * time.Minute, 0},
		{"past the demand cooldown", time.Hour + time.Minute, 1},
	}
	for _, tt := range tests {
		st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(tt.at))
		if got := hunted(st); len(got) != tt.want {
			t.Errorf("%s: demand parties = %v, want %d", tt.name, got, tt.want)
		}
	}
}

// TestPlanDemandKeepsKillTime: members that no longer report a kill time against the hunt's
// monster (it left their top orders) keep their last one, so the party stands.
func TestPlanDemandKeepsKillTime(t *testing.T) {
	st, cs, hunts := formedHunt(t)
	for i := range cs {
		cs[i].OrderKills = nil
	}
	st, _ = PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(2*time.Second))
	if pt := st.Parties[0]; pt.State == Broken || pt.Worth != 5000 {
		t.Fatalf("party %v %q worth %v, want it standing at 5000", pt.State, pt.Why, pt.Worth)
	}
}

// TestPlanDemandKeepsInput: a pass changes no kill time of the state it is given.
func TestPlanDemandKeepsInput(t *testing.T) {
	st, cs, hunts := formedHunt(t)
	want := st.Parties[0].Kills["fighter28"]
	for i := range cs {
		if len(cs[i].OrderKills) > 0 {
			cs[i].OrderKills = []OrderKill{{NPC: npcNecro, Seconds: 99}}
		}
	}
	next, _ := PlanDemand(st, cs, hunts, demandPolicy(), t0.Add(2*time.Second))
	if got := st.Parties[0].Kills["fighter28"]; got != want {
		t.Errorf("input kill time = %v, want %v", got, want)
	}
	if got := next.Parties[0].Kills["fighter28"]; got != 99 {
		t.Errorf("new kill time = %v, want 99", got)
	}
}
