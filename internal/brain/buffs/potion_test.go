package buffs

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// potionKit is the kit of a build drinking the Alacrity potion.
func potionKit(potion int32) botclient.ClassKit {
	return botclient.ClassKit{Gear: botclient.GearClass{BuffPotion: potion}}
}

// potion is a stack of the Alacrity potion in the bag.
var potion = botclient.Item{ObjectID: 0x30000021, TemplateID: alacrityPotion, Count: 4}

// beside is a rig of a member of a bot party standing 500 from its leader,
// carrying the potion: the member drinks where its leader is.
func beside(t *testing.T, k botclient.ClassKit) *rig {
	t.Helper()
	r := newRig(t, k, nil)
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "alpha"})
	r.w.Party.LeaderID = leaderID
	r.w.Party.Members = map[int32]*botclient.PartyMate{leaderID: {PartyMember: botclient.PartyMember{ObjectID: leaderID, Name: "alpha", Level: 40, HP: 100, MaxHP: 100}}}
	r.f.Hooks().MateAt = func(id int32, _ time.Time) (Point, bool) { return Point{X: 500}, id == leaderID }
	r.carry(potion)
	return r
}

// TestPotionRule holds when the bot drinks its build's buff potion: out of
// combat and standing, where its party is, with no effect of the potion's stack
// type of an equal or higher order on it.
func TestPotionRule(t *testing.T) {
	tests := []struct {
		name  string
		build botclient.ClassKit
		edit  func(r *rig)
		want  bool
	}{
		{name: "beside its leader", build: potionKit(alacrityPotion), want: true},
		{name: "in combat", build: potionKit(alacrityPotion), edit: func(r *rig) { r.w.Self.InCombat = true }},
		{name: "sitting", build: potionKit(alacrityPotion), edit: func(r *rig) { r.w.Self.Sitting = true }},
		{name: "a build with no potion", build: botclient.ClassKit{}},
		{name: "a potion the travel map does not know", build: potionKit(1)},
		{name: "none in the bag", build: potionKit(alacrityPotion), edit: func(r *rig) { r.carry() }},
		{name: "the leader out of reach", build: potionKit(alacrityPotion), edit: func(r *rig) {
			r.f.Hooks().MateAt = func(int32, time.Time) (Point, bool) { return Point{X: 1001}, true }
		}},
		{name: "the leader's place unknown", build: potionKit(alacrityPotion), edit: func(r *rig) { r.f.Hooks().MateAt = nil }},
		{name: "the party on a trip", build: potionKit(alacrityPotion), edit: func(r *rig) { r.f.Hooks().PartyTrip = func() bool { return true } }},
		{name: "the leader of the party", build: potionKit(alacrityPotion), edit: func(r *rig) {
			r.w.Party.LeaderID = selfID
			r.w.Party.Members = map[int32]*botclient.PartyMate{}
		}},
		{name: "a player's party", build: potionKit(alacrityPotion), edit: func(r *rig) {
			r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "beta"})
		}},
		{name: "no slot", build: potionKit(alacrityPotion), edit: func(r *rig) { r.cfg.Link().SetParty(botclient.Command{}) }},
		{name: "an equal haste on it", build: potionKit(alacrityPotion), edit: func(r *rig) { effect(r, skillHaste, 1, 10*time.Minute) }, want: false},
		{name: "a higher haste on it", build: potionKit(alacrityPotion), edit: func(r *rig) { effect(r, skillHaste, 2, 10*time.Minute) }},
		{name: "its own effect", build: potionKit(alacrityPotion), edit: func(r *rig) { effect(r, skillAlacrit, 1, 10*time.Minute) }},
		{name: "an effect that ran out", build: potionKit(alacrityPotion), edit: func(r *rig) { effect(r, skillHaste, 2, -time.Second) }, want: true},
		{name: "another stack type", build: potionKit(alacrityPotion), edit: func(r *rig) { effect(r, skillSelf, 1, 10*time.Minute) }, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := beside(t, tt.build)
			if tt.edit != nil {
				tt.edit(r)
			}
			a, ok := r.f.PotionRule(t0)
			if ok != tt.want || ok && (a.Kind() != botclient.ActUseItem || a.Item() != alacrityPotion) {
				t.Errorf("PotionRule = %v %v, want a UseItem of the potion: %v", a.Kind(), ok, tt.want)
			}
		})
	}
}

// effect puts skill at level on the bot with left to run.
func effect(r *rig, skill, level int32, left time.Duration) {
	r.w.Buffs = botclient.Buffs{skill: t0.Add(left)}
	r.w.BuffLevels = map[int32]int32{skill: level}
}

// TestPotionGate holds the potion to one UseItem, then none for buffPotionWait
// unless its effect shows; the use is combat's record of the items used.
func TestPotionGate(t *testing.T) {
	r := beside(t, potionKit(alacrityPotion))
	a, ok := r.f.PotionRule(t0)
	if !ok {
		t.Fatal("PotionRule does not drink")
	}
	r.c.ItemSent(a, t0)
	for _, d := range []time.Duration{0, time.Second, buffPotionWait - time.Millisecond} {
		if a, ok := r.f.PotionRule(at(d)); ok {
			t.Errorf("PotionRule at %v drinks %v, want none within the wait", d, a.Kind())
		}
	}
	if _, ok := r.f.PotionRule(at(buffPotionWait)); !ok {
		t.Errorf("PotionRule after the wait does not drink again")
	}
}

// TestPotionAtAttack holds the potion back while a monster hits the bot.
func TestPotionAtAttack(t *testing.T) {
	r := beside(t, potionKit(alacrityPotion))
	const mob = int32(0x20000001)
	r.w.Apply(botclient.NPCInfo{ObjectID: mob, NPCID: 1, Attackable: true, Pos: Point{X: 50}}, t0)
	r.w.Apply(botclient.Attack{AttackerID: mob, Pos: Point{X: 50}, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 3}}}, t0)
	if a, ok := r.f.PotionRule(t0); ok {
		t.Errorf("PotionRule with a monster on the bot = %v, want none", a.Kind())
	}
}

// TestPotionRow holds the comfort tier's purchase: a trip's worth of the
// potion, less what the bot carries, within the weight left, none for a Restock
// row's or a potion no spawned merchant sells.
func TestPotionRow(t *testing.T) {
	tests := []struct {
		name  string
		build botclient.ClassKit
		mod   func(*botclient.Persona)
		edit  func(r *rig)
		want  int32
	}{
		// 60 minutes of a 20-minute effect.
		{name: "a trip's worth", build: potionKit(alacrityPotion), want: 3},
		{name: "less what it carries", build: potionKit(alacrityPotion), edit: func(r *rig) {
			r.carry(botclient.Item{ObjectID: 4, TemplateID: alacrityPotion, Count: 2})
		}, want: 1},
		{name: "enough carried", build: potionKit(alacrityPotion), edit: func(r *rig) {
			r.carry(botclient.Item{ObjectID: 4, TemplateID: alacrityPotion, Count: 3})
		}},
		{name: "within the weight left", build: potionKit(alacrityPotion), mod: func(p *botclient.Persona) { p.Supply.BuyLoad = 45 }, edit: func(r *rig) {
			r.w.Self.MaxLoad, r.w.Self.Load = 1000, 440
		}, want: 2},
		{name: "a restock row buys it", build: potionKit(alacrityPotion), mod: func(p *botclient.Persona) {
			p.Shop.Restock = []botclient.Restock{{Item: alacrityPotion, Min: 1, Max: 9}}
		}},
		{name: "not from an unspawned merchant", build: potionKit(unsoldPotion)},
		{name: "a build with no potion", build: botclient.ClassKit{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.build, tt.mod)
			if tt.edit != nil {
				tt.edit(r)
			}
			row, ok := r.f.PotionRow()
			if want := (usemeter.Row{Item: r.kit.Gear.BuffPotion, Count: tt.want}); ok != (tt.want > 0) || ok && row != want {
				t.Errorf("PotionRow = %v %v, want %v for %d", row, ok, want, tt.want)
			}
		})
	}
}
