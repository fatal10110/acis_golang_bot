package partybuffer

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// assistRig is a party whose leader Abel the bot assists, a wolf in sight.
func assistRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, nil, kitBuffs()...)
	r.party()
	r.w.Apply(botclient.NPCInfo{ObjectID: mob, NPCID: 20001, Attackable: true, Pos: Point{X: 300}}, t0)
	return r
}

// TestAssistPlan: the leader's hit on a creature the bot may fight is the plan,
// the bot assists it after the persona's assist delay while the leader's last hit
// is within the attacker window; the plan's alarm wakes the brain at the delay.
func TestAssistPlan(t *testing.T) {
	r := assistRig(t)
	r.f.LeaderHit(abelID, mob, at(time.Second))
	due, armed := r.f.Due()
	if delay := due.Sub(at(time.Second)); !armed || delay < r.cfg.Persona.AssistMin || delay > r.cfg.Persona.AssistMax {
		t.Fatalf("alarm at %v armed %v, want a wake within the assist delay %v to %v", delay, armed, r.cfg.Persona.AssistMin, r.cfg.Persona.AssistMax)
	}
	if r.f.Target() != mob || !r.f.Seen().Equal(at(time.Second)) {
		t.Fatalf("plan on %#x seen %v, want the wolf at 1 s", r.f.Target(), r.f.Seen())
	}
	if got := r.f.AssistTarget(at(time.Second)); got != 0 {
		t.Fatalf("assist target %#x before the delay, want none", got)
	}
	if got := r.f.AssistTarget(due); got != mob {
		t.Fatalf("assist target %#x after the delay, want the wolf", got)
	}
	r.f.Spend(due)
	if _, armed := r.f.Due(); armed {
		t.Fatal("the alarm is still armed after the decision at its time")
	}

	// Another hit on the same target only refreshes it, without a new delay.
	r.f.LeaderHit(abelID, mob, due.Add(5*time.Second))
	if _, armed := r.f.Due(); armed || !r.f.Seen().Equal(due.Add(5*time.Second)) {
		t.Fatal("a second hit on the target re-armed the delay or kept the old sighting")
	}
	last := r.f.Seen()
	if got := r.f.AssistTarget(last.Add(botclient.AttackerWindow)); got != mob {
		t.Fatalf("assist target %#x at the window's edge, want the wolf", got)
	}
	if got := r.f.AssistTarget(last.Add(botclient.AttackerWindow + time.Second)); got != 0 || r.f.Target() != 0 {
		t.Fatalf("assist target %#x past the window with plan %#x, want it dropped", got, r.f.Target())
	}
}

// TestLeaderHit: whose hit is a plan and on what.
func TestLeaderHit(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		by   int32
		on   int32
		want int32
	}{
		{name: "the leader's", by: abelID, on: mob, want: mob},
		{name: "another member's", by: bethID, on: mob},
		{name: "the leader's hit on a mate", by: abelID, on: bethID},
		{name: "the leader's hit on a creature unseen", by: abelID, on: 0x5002},
		{name: "assist off", edit: func(r *rig) { r.cfg.Persona.AssistMax = 0 }, by: abelID, on: mob},
		{name: "the bot leading", edit: func(r *rig) {
			r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{row(abelID, "Abel", mystic)}}, t0)
		}, by: abelID, on: mob},
		{name: "in no party", edit: func(r *rig) { r.w.Party = botclient.Party{} }, by: abelID, on: mob},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := assistRig(t)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.f.LeaderHit(tt.by, tt.on, at(time.Second))
			if got := r.f.Target(); got != tt.want {
				t.Fatalf("plan on %#x, want %#x", got, tt.want)
			}
		})
	}
}

// TestLeaderHitEvent: an Attack's first hit is the swing's target and a pole's
// others are splash; a cast's target is the hit.
func TestLeaderHitEvent(t *testing.T) {
	r := assistRig(t)
	r.w.Apply(botclient.NPCInfo{ObjectID: 0x5002, NPCID: 20001, Attackable: true, Pos: Point{X: 350}}, t0)
	r.f.Event(botclient.Attack{AttackerID: abelID}, at(time.Second))
	if r.f.Target() != 0 {
		t.Fatal("an attack with no hit is a plan")
	}
	r.f.Event(botclient.Attack{AttackerID: abelID, Hits: []botclient.AttackHit{{TargetID: mob}, {TargetID: 0x5002}}}, at(time.Second))
	if r.f.Target() != mob {
		t.Fatalf("plan on %#x after a pole's swing, want its first hit", r.f.Target())
	}
	r.f.Drop()
	r.f.Event(botclient.MagicSkillUse{CasterID: abelID, TargetID: 0x5002}, at(2*time.Second))
	if r.f.Target() != 0x5002 {
		t.Fatalf("plan on %#x after the leader's cast, want its target", r.f.Target())
	}
	r.f.Event(botclient.Die{ObjectID: abelID}, at(3*time.Second))
}

// TestLeaderEngaged: the leader of the bot's bot party hit a creature the bot may
// fight within the attacker window: rest stands for a fight the leader is in.
func TestLeaderEngaged(t *testing.T) {
	r := assistRig(t)
	if r.f.LeaderEngaged(at(time.Second)) {
		t.Fatal("engaged with no hit")
	}
	r.f.LeaderHit(abelID, mob, at(time.Second))
	if !r.f.LeaderEngaged(at(2 * time.Second)) {
		t.Fatal("not engaged by the leader's hit")
	}
	if r.f.LeaderEngaged(at(time.Second + botclient.AttackerWindow + time.Second)) {
		t.Fatal("engaged past the attacker window")
	}
	r.cfg.Link().SetParty(botclient.Command{})
	if r.f.LeaderEngaged(at(2 * time.Second)) {
		t.Fatal("engaged in a party that is no bot's")
	}
}

// TestDropPlan: an order to stay drops the plan with its alarm.
func TestDropPlan(t *testing.T) {
	r := assistRig(t)
	r.f.LeaderHit(abelID, mob, at(time.Second))
	r.f.Drop()
	if _, armed := r.f.Due(); armed || r.f.Target() != 0 || r.f.AssistTarget(at(time.Hour)) != 0 {
		t.Fatal("the plan is left after Drop")
	}
}

// TestCommanderAssist: under the panel's assist order the commander's hit is
// the plan and the party leader's is not; the commander's hit is no engage of
// the bot's party leader, and with the order gone the leader's hit is again the
// plan.
func TestCommanderAssist(t *testing.T) {
	r := assistRig(t)
	r.w.Apply(botclient.CharInfo{ObjectID: coleID, Name: "Cole", Pos: Point{X: 400}}, t0)
	r.order(botclient.CommandAssist, coleID)
	if r.f.assisted() != coleID {
		t.Fatalf("assisted %#x under an assist order on Cole, want him", r.f.assisted())
	}
	r.f.LeaderHit(abelID, mob, at(time.Second))
	if r.f.Target() != 0 {
		t.Fatalf("plan on %#x from the party leader's hit under an order on the commander", r.f.Target())
	}
	r.f.LeaderHit(coleID, mob, at(time.Second))
	if r.f.Target() != mob || r.f.AssistTarget(at(10*time.Second)) != mob {
		t.Fatalf("plan on %#x, assist target %#x after the commander's hit, want the wolf", r.f.Target(), r.f.AssistTarget(at(10*time.Second)))
	}
	if r.f.LeaderEngaged(at(2 * time.Second)) {
		t.Fatal("the commander's hit is an engage of the party's leader")
	}

	r.f.Drop()
	r.f.orders = nil
	if r.f.assisted() != abelID {
		t.Fatalf("assisted %#x with no order, want the party leader", r.f.assisted())
	}
	r.f.LeaderHit(abelID, mob, at(3*time.Second))
	if r.f.Target() != mob || !r.f.LeaderEngaged(at(4*time.Second)) {
		t.Fatal("the leader's hit is no plan or no engage once the order is gone")
	}
}
