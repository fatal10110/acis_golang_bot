package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// pullRig is a Damage member of a player's party at its slot by the leader 200 east,
// a monster in sight 150 beyond the leader.
func pullRig(t testing.TB) (*frig, Point) {
	t.Helper()
	f := newFrig(t, frigOpts{nav: true})
	f.cfg.Persona.Role = botclient.RoleDamage
	lead := Point{X: home.X + 200, Y: home.Y}
	f.join(lead, mateID2)
	f.w.Apply(botclient.CharInfo{ObjectID: mateID2, Name: names[mateID2], Pos: Point{X: lead.X, Y: lead.Y + 100}}, t0)
	f.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: mobNPC, Attackable: true, Pos: Point{X: lead.X + 150, Y: lead.Y}}, t0)
	f.p.follow.slot = followSlot{leader: leaderID, anchored: true, anchor: lead}
	return f, lead
}

// TestPullAttacksTheMonsterNearItsLeader: a Damage member at its slot pulls the
// monster nearest its leader within PullRange, and nothing when the gate is shut: pull
// off, a monster beyond PullRange, a leader moved past Repath from the slot, a role
// that is no Damage, a member still walking to its slot or in combat.
func TestPullAttacksTheMonsterNearItsLeader(t *testing.T) {
	tests := []struct {
		name string
		edit func(f *frig)
		pull bool
	}{
		{"at its slot", func(*frig) {}, true},
		{"pull off", func(f *frig) { f.cfg.Persona.Party.Pull = false }, false},
		{"not a damage dealer", func(f *frig) { f.cfg.Persona.Role = botclient.RoleSupport }, false},
		{"a monster beyond PullRange", func(f *frig) {
			f.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: mobNPC, Attackable: true, Pos: Point{X: home.X + 2000, Y: home.Y}}, t0)
		}, false},
		{"the leader moved on", func(f *frig) { f.p.follow.slot.anchor = Point{X: home.X - 500, Y: home.Y} }, false},
		{"walking to its slot", func(f *frig) { f.p.follow.slot.traveling = true }, false},
		{"in combat", func(f *frig) { f.w.Self.InCombat = true }, false},
		{"no PullRange", func(f *frig) { f.cfg.Persona.Party.PullRange = 0 }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := pullRig(t)
			tc.edit(f)
			a, ok := f.p.Pull(at(time.Second))
			if ok != tc.pull || tc.pull && a.Object() != mobID {
				t.Fatalf("Pull = kind %v object %#x %v, want a pull of %#x: %v", a.Kind(), a.Object(), ok, mobID, tc.pull)
			}
		})
	}
}

// TestPullHoldsForItsPartyGather: a member of a bot party holds its fresh pulls while
// a bot member of the slot lags behind its leader (Hooks.BotsBehind), at most
// GatherWait from when it fell behind; with no such hook it pulls at once.
func TestPullHoldsForItsPartyGather(t *testing.T) {
	f, _ := pullRig(t)
	f.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
	behind := true
	f.p.Hooks().BotsBehind = func(Command, Point, time.Time) bool { return behind }
	wait := f.cfg.Persona.Lead.WithDefaults().GatherWait
	if a, ok := f.p.Pull(at(time.Second)); ok {
		t.Fatalf("pulled at once with a member behind: %v", a.Kind())
	}
	if a, ok := f.p.Pull(at(time.Second + wait - time.Millisecond)); ok {
		t.Fatalf("pulled before GatherWait: %v", a.Kind())
	}
	if a, ok := f.p.Pull(at(time.Second + wait)); !ok || a.Object() != mobID {
		t.Fatalf("after GatherWait: %v %v, want the pull", a.Kind(), ok)
	}
	behind = false
	if _, ok := f.p.Pull(at(2*time.Second + wait)); !ok {
		t.Error("no pull with the party gathered")
	}
	f.p.Hooks().BotsBehind = nil
	f.p.follow.pull = pullHold{}
	if _, ok := f.p.Pull(at(time.Second)); !ok {
		t.Error("held for a gather with no hook")
	}
}

// TestDefendPlanAndAssistRule: a monster seen hitting a party mate is defended
// against after the assist delay, while its last hit is within AttackerWindow; the
// assist rule attacks it, a defence pending goes ahead of a pull, and the plan is
// dropped when stale, on DropPlans or out of a party.
func TestDefendPlanAndAssistRule(t *testing.T) {
	f, _ := pullRig(t)
	now := at(time.Second)
	f.p.MateHit(mobID, mateID2, now)
	if due, armed := f.p.DefendDue(); !armed || !due.Equal(now.Add(f.cfg.Persona.AssistMin)) {
		t.Fatalf("defend alarm = %v %v, want armed for the assist delay", due, armed)
	}
	if id := f.p.DefendTarget(now); id != 0 {
		t.Fatalf("defends %#x within the delay", id)
	}
	if _, ok := f.p.Assist(now); ok {
		t.Error("assist rule matched within the delay")
	}
	later := now.Add(f.cfg.Persona.AssistMin)
	if id := f.p.DefendTarget(later); id != mobID {
		t.Fatalf("defends %#x after the delay, want %#x", id, mobID)
	}
	if a, ok := f.p.Assist(later); !ok || a.Object() != mobID {
		t.Fatalf("assist = %v %#x %v, want an attack of the monster", a.Kind(), a.Object(), ok)
	}
	// A defence pending goes ahead of a pull.
	if _, ok := f.p.Pull(later); ok {
		t.Error("pulled with a defence pending")
	}
	// A second monster waits while the first is live; the first's hit renews it.
	f.p.MateHit(mobID, mateID2, later.Add(5*time.Second))
	stale := later.Add(5*time.Second + botclient.AttackerWindow + time.Second)
	if id := f.p.DefendTarget(stale); id != 0 {
		t.Errorf("defends %#x past AttackerWindow", id)
	}
	if f.p.follow.defend.target != 0 {
		t.Error("a stale plan is kept")
	}
	f.p.MateHit(mobID, mateID2, later)
	f.p.DropPlans()
	if id := f.p.DefendTarget(later.Add(time.Hour)); id != 0 {
		t.Errorf("defends %#x after the plan was dropped", id)
	}
}

// TestMateHitNeedsAMateAndAMonster: the hit of a player, or on someone else, or with
// assist off, plans nothing.
func TestMateHitNeedsAMateAndAMonster(t *testing.T) {
	f, _ := pullRig(t)
	now := at(time.Second)
	f.p.MateHit(mobID, 0x999, now)
	f.p.MateHit(mateID2, leaderID, now)
	f.cfg.Persona.AssistMax = 0
	f.p.MateHit(mobID, mateID2, now)
	if f.p.follow.defend.target != 0 {
		t.Errorf("planned a defence of %#x", f.p.follow.defend.target)
	}
}

// TestAssistFollowsTheLeadersHit: the leader's attack is the assist plan
// (partybuffer's) and rule "assist" attacks it once the delay is over, unless the bot
// is sitting (it stands first) or the target is restrained.
func TestAssistFollowsTheLeadersHit(t *testing.T) {
	f, _ := pullRig(t)
	now := at(time.Second)
	f.pb.LeaderHit(leaderID, mobID, now)
	if _, ok := f.p.Assist(now); ok {
		t.Fatal("assisted within the delay")
	}
	later := now.Add(f.cfg.Persona.AssistMax)
	f.w.Self.Sitting = true
	if a, ok := f.p.Assist(later); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("sitting: %v %v, want the stand-up", a.Kind(), ok)
	}
	f.w.Self.Sitting = false
	if a, ok := f.p.Assist(later); !ok || a.Object() != mobID {
		t.Fatalf("assist = %v %#x %v, want the leader's monster", a.Kind(), a.Object(), ok)
	}
	if _, ok := f.p.Pull(later); ok {
		t.Error("pulled with an assist pending")
	}
}
