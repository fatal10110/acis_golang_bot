package botclient

import (
	"testing"
	"time"
)

// TestRestPerResource checks rule "rest"'s hysteresis per resource (#976):
// the stand level holds the seat only for the resource the bot sat for. A
// fighter that sat for HP stands at StandHP whatever its MP; a mystic that
// sat for MP still stands only at StandMP; one that sat for both waits for
// both; MP under its sit level while seated holds the seat too.
func TestRestPerResource(t *testing.T) {
	type step struct {
		hp, mp   int32
		wantKind actionKind
	}
	sit, hold, stand := actSitStand, actionKind(0), actSitStand
	tests := []struct {
		name   string
		skills []int32
		steps  []step
	}{
		{
			name: "a fighter that sat for HP stands at StandHP, MP 60", skills: []int32{3},
			steps: []step{{35, 60, sit}, {80, 60, hold}, {90, 60, stand}},
		},
		{
			name: "a mystic that sat for MP stands only at StandMP", skills: []int32{skillWindStrike},
			steps: []step{{100, 40, sit}, {100, 60, hold}, {100, 89, hold}, {100, 90, stand}},
		},
		{
			name: "a mystic that sat for HP above its reserve stands at StandHP", skills: []int32{skillWindStrike},
			steps: []step{{35, 60, sit}, {90, 60, stand}},
		},
		{
			name: "a mystic that sat for HP under its reserve waits for StandMP", skills: []int32{skillWindStrike},
			steps: []step{{35, 45, sit}, {95, 60, hold}, {95, 90, stand}},
		},
		{
			name: "a fighter that sat for both waits for both", skills: []int32{3},
			steps: []step{{35, 20, sit}, {95, 60, hold}, {60, 95, hold}, {95, 95, stand}},
		},
		{
			name: "MP under its sit level while seated for HP holds it", skills: []int32{3},
			steps: []step{{35, 60, sit}, {80, 25, hold}, {95, 60, hold}, {95, 90, stand}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := DefaultPersona()
			p.IdleChance = 0
			b, _ := newTestBrain(t, p)
			var skills []KnownSkill
			for _, id := range tc.skills {
				skills = append(skills, KnownSkill{ID: id, Level: 1})
			}
			b.world.Apply(SkillList{Skills: skills}, t0)
			for i, st := range tc.steps {
				// Seated once it sat; each decision past the toggle's settle.
				b.world.Self.HP, b.world.Self.MP, b.world.Self.Sitting = st.hp, st.mp, i > 0
				rule, a := b.decide(at(time.Duration(i+1) * 10 * time.Second))
				if rule != "rest" || a.kind != st.wantKind {
					t.Fatalf("step %d (HP %d MP %d): decide = rule %q action %d, want rule rest action %d", i, st.hp, st.mp, rule, a.kind, st.wantKind)
				}
			}
		})
	}
}

// TestRestLeaderEngages checks a seated member of a bot party (#976, owner
// decision 2026-12-02): once its leader attacks a monster it stands to join
// before it recovered, with HP and MP above their sit levels. Low HP or MP,
// no engage or a stale one, a hit on a party mate, a commander's hit, a
// player's party and assist off keep it seated.
func TestRestLeaderEngages(t *testing.T) {
	leaderHit := func(target int32) Event {
		return Attack{AttackerID: abelID, Hits: []AttackHit{{TargetID: target, Damage: 30}}}
	}
	tests := []struct {
		name   string
		hp, mp int32
		setup  func(b *Brain)
		evs    []Event
		// d is when the bot decides, the leader's hit arriving at 1 s.
		d         time.Duration
		wantStand bool
	}{
		{name: "the leader attacks a monster", hp: 60, mp: 100, evs: []Event{leaderHit(pullNear)}, d: 2 * time.Second, wantStand: true},
		{
			name: "the leader casts at a monster", hp: 60, mp: 100, d: 2 * time.Second, wantStand: true,
			evs: []Event{MagicSkillUse{CasterID: abelID, TargetID: pullNear, SkillID: skillWindStrike, Level: 1}},
		},
		{name: "no engage", hp: 60, mp: 100, d: 2 * time.Second},
		{name: "HP under SitHP", hp: 35, mp: 100, evs: []Event{leaderHit(pullNear)}, d: 2 * time.Second},
		{name: "MP under SitMP", hp: 60, mp: 25, evs: []Event{leaderHit(pullNear)}, d: 2 * time.Second},
		{name: "a stale engage", hp: 60, mp: 100, evs: []Event{leaderHit(pullNear)}, d: 12 * time.Second},
		{name: "a hit on a party mate", hp: 60, mp: 100, evs: []Event{leaderHit(bethID)}, d: 2 * time.Second},
		{name: "a player's party", hp: 60, mp: 100, setup: func(b *Brain) { b.cfg.link = nil }, evs: []Event{leaderHit(pullNear)}, d: 2 * time.Second},
		{name: "assist off", hp: 60, mp: 100, setup: func(b *Brain) { b.persona.AssistMax = 0 }, evs: []Event{leaderHit(pullNear)}, d: 2 * time.Second},
		{
			name: "a commander's hit", hp: 60, mp: 100, setup: func(b *Brain) { b.orders.assist = talbotID }, d: 2 * time.Second,
			evs: []Event{Attack{AttackerID: talbotID, Hits: []AttackHit{{TargetID: pullNear, Damage: 30}}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPullBrain(t, RoleDamage)
			b.cfg.link = newSlotLink(standing{})
			b.setPartySlot(Command{Kind: CommandJoin, Arg: "Abel Beth"})
			spawn(b, pullNear, 600)
			if tt.setup != nil {
				tt.setup(b)
			}
			b.world.Self.HP, b.world.Self.MP, b.world.Self.Sitting = tt.hp, tt.mp, true
			b.resting, b.restFor = true, restHP
			for _, ev := range tt.evs {
				b.handleOne(t, ev, at(time.Second))
			}
			rule, a := b.decide(at(tt.d))
			if stood := a.kind == actSitStand; rule != "rest" || stood != tt.wantStand {
				t.Fatalf("decide = rule %q action %d, want rule rest and a stand %v", rule, a.kind, tt.wantStand)
			}
		})
	}
}
