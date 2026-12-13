package botclient_test

// The rest rule (rule "rest", #1095): out of combat with HP or MP low the bot
// sits, and stands once what it sat for has recovered. A sit or a stand is one
// RequestActionUse toggle, which the server answers with ChangeWaitType.
//
// A rest also starts where MP is short of a recipe's cost (the crafter), and
// ends early when the bot is hit or its bot party's leader engages.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// restWolf is the monster of the rest specs.
const restWolf int32 = 0x20000001

// restConfig is specConfig with the support kit, and the levels the rule's
// white-box tests play: the bot sits under 40 % HP or 30 % MP, under 50 % MP
// when it knows an attack, and stands at 90 %.
func restConfig() botclient.BrainConfig {
	cfg := specConfig()
	p := &cfg.Persona
	p.AttackSkills = []int32{botclient.SkillWindStrike, botclient.SkillChillFlame, botclient.SkillLifeDrain}
	p.Heals = []botclient.Heal{{Skill: botclient.SkillBattleHeal, HP: 35}, {Skill: botclient.SkillHeal, HP: 60}}
	p.Buffs = []botclient.Buff{{Skill: botclient.SkillMight}}
	p.SitHP, p.SitMP, p.MPReserve, p.StandHP, p.StandMP = 40, 30, 50, 90, 90
	return cfg
}

// restWolfAt is the monster restWolf at distance x.
func restWolfAt(x int32) botclient.NPCInfo {
	return monster(restWolf, 20001, botclient.Point{X: x})
}

// waits is the server's ChangeWaitType of the bot.
func waits(t botclient.WaitType) botclient.ChangeWaitType {
	return botclient.ChangeWaitType{ObjectID: selfID, Type: t}
}

// sits takes rule rest's sit, which the server confirms.
func (s *spec) sits() {
	s.t.Helper()
	s.want(10*time.Second, "rest", sitToggle)
	s.feed(waits(botclient.WaitSitting))
}

// stands takes rule rest's stand, which the server confirms.
func (s *spec) stands() {
	s.t.Helper()
	s.want(10*time.Second, "rest", sitToggle)
	s.feed(waits(botclient.WaitStanding))
}

// keepsPosture fails the spec when a sit or stand goes out within d.
func (s *spec) keepsPosture(d time.Duration) {
	s.t.Helper()
	if s.says(d, sitToggle) {
		s.t.Fatalf("a sit or stand within %s", d)
	}
}

// Features: rest.
//
// The stand level holds the seat only for the resource the bot sat for, and
// for one that fell under its sit level since.
func TestSpecRestPerResource(t *testing.T) {
	type step struct {
		hp, mp int32
		stands bool
	}
	for _, tc := range []struct {
		name  string
		skill int32
		sit   step
		then  []step
	}{
		{"a fighter that sat for HP stands at StandHP, MP 60", 3, step{hp: 35, mp: 60}, []step{{80, 60, false}, {89, 60, false}, {90, 60, true}}},
		{"a mystic that sat for MP stands only at StandMP", botclient.SkillWindStrike, step{hp: 100, mp: 40}, []step{{100, 60, false}, {100, 89, false}, {100, 90, true}}},
		{"a mystic that sat for HP above its reserve stands at StandHP", botclient.SkillWindStrike, step{hp: 35, mp: 60}, []step{{90, 60, true}}},
		{"a mystic that sat for HP under its reserve waits for StandMP", botclient.SkillWindStrike, step{hp: 35, mp: 45}, []step{{95, 60, false}, {95, 90, true}}},
		{"a fighter that sat for both waits for both", 3, step{hp: 35, mp: 20}, []step{{95, 60, false}, {60, 95, false}, {95, 95, true}}},
		{"MP under its sit level while seated for HP holds it", 3, step{hp: 35, mp: 60}, []step{{80, 25, false}, {95, 60, false}, {95, 90, true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, restConfig())
			s.enter(me(0, 20, 0), knows(tc.skill))
			s.feed(vitals(tc.sit.hp, tc.sit.mp))
			s.sits()
			for _, st := range tc.then {
				s.feed(vitals(st.hp, st.mp))
				if st.stands {
					s.stands()
				} else {
					s.keepsPosture(8 * time.Second)
				}
			}
		})
	}
}

// Features: rest.
//
// A bot that knows one of its attack skills also sits under MPReserve, and
// stands only once MP is back above both StandMP and MPReserve.
func TestSpecRestUnderMPReserve(t *testing.T) {
	passive := botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.SkillWindStrike, Level: 1, Passive: true}}}
	for _, tc := range []struct {
		name    string
		persona func(*botclient.Persona)
		skills  botclient.SkillList
		mp      int32
		sits    bool
	}{
		{name: "a mystic at 40% MP sits", skills: knows(botclient.SkillWindStrike), mp: 40, sits: true},
		{name: "an orc mystic at 40% MP sits", skills: knows(botclient.SkillChillFlame), mp: 40, sits: true},
		{name: "a fighter at 40% MP does not sit", skills: knows(3), mp: 40},
		{name: "a mystic at the reserve does not sit", skills: knows(botclient.SkillWindStrike), mp: 50},
		{name: "a passive skill is no attack", skills: passive, mp: 40},
		{name: "without a reserve a mystic keeps SitMP", persona: func(p *botclient.Persona) { p.MPReserve = -1 }, skills: knows(botclient.SkillWindStrike), mp: 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := restConfig()
			if tc.persona != nil {
				tc.persona(&cfg.Persona)
			}
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), tc.skills)
			s.feed(vitals(100, tc.mp))
			if tc.sits {
				s.sits()
				return
			}
			s.keepsPosture(10 * time.Second)
		})
	}

	t.Run("a reserve above StandMP holds the stand", func(t *testing.T) {
		cfg := restConfig()
		cfg.Persona.MPReserve, cfg.Persona.StandMP = 80, 70
		s := newSpec(t, cfg)
		s.enter(me(0, 20, 0), knows(botclient.SkillWindStrike))
		s.feed(vitals(100, 40))
		s.sits()
		s.feed(vitals(100, 75))
		s.keepsPosture(8 * time.Second)
		s.feed(vitals(100, 80))
		s.stands()
	})
}

// Features: rest.
//
// The levels of the compiled class rows, no persona override: a human
// fighter and a human mystic of the support role that know no attack.
func TestSpecRestClassLevels(t *testing.T) {
	for _, tc := range []struct {
		name             string
		class            int32
		sitHP, sitMP     int32
		standHP, standMP int32
	}{
		{"human fighter", 0, 35, 15, 90, 70},
		{"human mystic", botclient.ClassHumanMystic, 50, 30, 90, 90},
	} {
		for _, res := range []struct {
			name       string
			sit, stand int32
			vitals     func(int32) botclient.StatusUpdate
		}{
			{"HP", tc.sitHP, tc.standHP, func(v int32) botclient.StatusUpdate { return vitals(v, 100) }},
			{"MP", tc.sitMP, tc.standMP, func(v int32) botclient.StatusUpdate { return vitals(100, v) }},
		} {
			t.Run(tc.name+" "+res.name, func(t *testing.T) {
				s := newSpec(t, specConfig())
				s.enter(me(tc.class, 20, 0))
				s.feed(res.vitals(res.sit))
				s.keepsPosture(8 * time.Second)
				s.feed(res.vitals(res.sit - 1))
				s.sits()
				s.feed(res.vitals(res.stand - 1))
				s.keepsPosture(8 * time.Second)
				s.feed(res.vitals(res.stand))
				s.stands()
			})
		}
	}
}

// Features: rest, send limits.
//
// A toggle the server has not answered is not sent again for 2 s: a second
// one would undo the first.
func TestSpecRestToggleWaitsForTheServer(t *testing.T) {
	s := newSpec(t, restConfig())
	s.enter(me(0, 20, 0))
	s.feed(vitals(10, 100))
	s.want(10*time.Second, "rest", sitToggle)
	s.keepsPosture(1900 * time.Millisecond)
	s.want(10*time.Second, "rest", sitToggle)
}

// Features: rest, loot, combat.
//
// In combat the rule does nothing, also once nothing is left to fight: a hurt
// bot picks up the drop before the combat stance ends, and sits after it.
func TestSpecRestWaitsForTheStance(t *testing.T) {
	s := newSpec(t, restConfig())
	s.enter(me(0, 20, 0), restWolfAt(40))
	s.feed(hitBy(restWolf)...)
	s.feed(botclient.Die{ObjectID: restWolf},
		botclient.DropItem{DropperID: restWolf, Item: botclient.GroundItem{ObjectID: dropID, TemplateID: 57, Pos: botclient.Point{X: 20}, Stackable: true, Count: 100}},
		vitals(30, 100))
	deadline := s.now.Add(10 * time.Second)
	for {
		rule, p := s.next(deadline.Sub(s.now))
		if p == botwire.ClientPacket(sitToggle) {
			t.Fatalf("sat in combat stance, rule %q", rule)
		}
		if click, ok := p.(botwire.ClientAction); ok && click.ObjectID == dropID {
			break
		}
	}
	s.feed(botclient.GetItem{PickerID: selfID, ObjectID: dropID}, botclient.DeleteObject{ObjectID: dropID},
		botclient.AutoAttackStop{ObjectID: selfID})
	s.sits()
}

// Features: rest, farming.
//
// In combat the rule does nothing: the bot sits once the fight is over.
func TestSpecRestWaitsForTheFight(t *testing.T) {
	s := newSpec(t, restConfig())
	s.enter(me(0, 20, 0), restWolfAt(40))
	s.feed(append(hitBy(restWolf), vitals(30, 100))...)
	s.keepsPosture(8 * time.Second)
	s.feed(botclient.Die{ObjectID: restWolf}, botclient.AutoAttackStop{ObjectID: selfID})
	s.sits()
}

// Features: rest, critical, combat.
//
// A hit ends a rest: the bot stands, to fight or, at critical HP, to run.
func TestSpecRestHitStands(t *testing.T) {
	for _, tc := range []struct {
		name string
		hp   int32
		rule string
	}{
		{"fights back", 90, "attacked"},
		{"runs at critical HP", 10, "critical"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A monster the bot can outrun.
			wolf := restWolfAt(40)
			wolf.RunSpeed = 50
			s := newSpec(t, restConfig())
			s.enter(me(0, 20, 0), wolf)
			s.feed(vitals(35, 100))
			s.sits()
			s.feed(append(hitBy(restWolf), vitals(tc.hp, 100))...)
			s.want(10*time.Second, tc.rule, sitToggle)
		})
	}
}

// Features: rest.
//
// A bot walking when its HP falls sits once it has arrived.
func TestSpecRestSitsAfterTheWalk(t *testing.T) {
	s := newSpec(t, restConfig())
	s.enter(me(0, 20, 0))
	// 500 units at run speed 100: 5 s on the way.
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: 500}}, vitals(10, 100))
	s.keepsPosture(4 * time.Second)
	s.sits()
}

// Features: rest.
//
// A sit the server never confirmed leaves no rest behind once the bot has
// recovered: a level between the sit and the stand one then sits nobody.
func TestSpecRestRecoveredStanding(t *testing.T) {
	s := newSpec(t, restConfig())
	s.enter(me(0, 20, 0))
	s.feed(vitals(30, 100))
	s.want(10*time.Second, "rest", sitToggle)
	s.feed(vitals(95, 100))
	s.keepsPosture(5 * time.Second)
	s.feed(vitals(60, 100))
	s.keepsPosture(10 * time.Second)
}

// Features: rest, idle.
//
// A resting bot is left seated by the idle drift; a bot seated for no rest is
// stood up by it.
func TestSpecRestHoldsAgainstIdle(t *testing.T) {
	cfg := restConfig()
	cfg.Persona.IdleChance = 1
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	s.feed(vitals(30, 100))
	s.sits()
	s.keepsPosture(30 * time.Second)

	s = newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	s.feed(waits(botclient.WaitSitting))
	s.want(time.Minute, "idle", sitToggle)
}

// Features: rest.
//
// With Relax known the bot rests by it; a bot short of MP, or with Relax on
// already, sits plainly.
func TestSpecRestRelax(t *testing.T) {
	relaxOn := botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: botclient.SkillRelax, Level: 1, Permanent: true}}}

	t.Run("casts Relax, which sits the bot", func(t *testing.T) {
		s := newSpec(t, restConfig())
		s.enter(me(0, 20, 0), knows(botclient.SkillRelax))
		s.feed(vitals(30, 100))
		s.want(10*time.Second, "rest", castOf(botclient.SkillRelax))
		// The server launched the cast and its effect has not arrived:
		// nothing more, no plain sit either.
		s.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: botclient.SkillRelax, Level: 1})
		if got := s.framesFor(1500 * time.Millisecond); len(got) != 0 {
			t.Fatalf("while Relax settles: %#v", got)
		}
		s.feed(relaxOn, waits(botclient.WaitSitting))
		s.keepsPosture(8 * time.Second)
		// Relax ran out of MP: the bot stays seated and does not cast it
		// again.
		s.feed(botclient.AbnormalStatusUpdate{}, vitals(60, 0))
		if got := s.framesFor(8 * time.Second); len(got) != 0 {
			t.Fatalf("after Relax ended: %#v", got)
		}
		s.feed(vitals(95, 100))
		s.stands()
	})

	t.Run("nothing more while the cast is in flight", func(t *testing.T) {
		s := newSpec(t, restConfig())
		s.enter(me(0, 20, 0), knows(botclient.SkillRelax))
		s.feed(vitals(30, 100))
		s.want(10*time.Second, "rest", castOf(botclient.SkillRelax))
		if got := s.framesFor(1900 * time.Millisecond); len(got) != 0 {
			t.Fatalf("Relax in flight: %#v", got)
		}
	})

	for _, tc := range []struct {
		name        string
		burst, feed []botclient.Event
	}{
		{"short of MP", nil, []botclient.Event{vitals(100, 10)}},
		{"Relax on already", []botclient.Event{relaxOn}, []botclient.Event{vitals(30, 100)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, restConfig())
			s.enter(append([]botclient.Event{me(0, 20, 0), knows(botclient.SkillRelax)}, tc.burst...)...)
			s.feed(tc.feed...)
			s.sits()
		})
	}
}

// Features: rest.
//
// The combat toggles go off before the sit: the server refuses one while
// seated. An orc mystic's Soul Cry is one.
func TestSpecRestTogglesOffFirst(t *testing.T) {
	cfg := specConfig()
	cfg.Persona.Role = botclient.RoleDamage
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassOrcMystic, 20, 0), knows(botclient.SkillSoulCry),
		botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: botclient.SkillSoulCry, Level: 1, Permanent: true}}})
	s.feed(vitals(30, 100))
	s.want(10*time.Second, "rest", castOf(botclient.SkillSoulCry))
	s.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: botclient.SkillSoulCry, Level: 1},
		botclient.AbnormalStatusUpdate{})
	s.sits()
}

// restParty is a party of the bot and Abel, hurt to hp of 100, who leads it.
func restParty(hp int32) []botclient.Event {
	abel := member(abelID, "Abel")
	abel.HP = hp
	return []botclient.Event{
		botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}},
		botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{abel}},
	}
}

// Features: rest, player's party.
//
// Rest is above the support rules: a seat for no rest is left to heal, a
// resting bot is not, a bot short of MP sits rather than heal or rebuff, and
// in combat it still heals.
func TestSpecRestAndSupport(t *testing.T) {
	const might = botclient.SkillMight
	healer := knows(botclient.SkillHeal, botclient.SkillBattleHeal)
	start := func(t *testing.T, skills botclient.SkillList, burst ...botclient.Event) *spec {
		t.Helper()
		s := newSpec(t, restConfig())
		s.enter(append([]botclient.Event{me(0, 20, 0), skills}, burst...)...)
		return s
	}
	heals := func(s *spec) {
		s.t.Helper()
		s.want(10*time.Second, "heal", botwire.ClientAction{ObjectID: abelID})
	}

	t.Run("a bot seated for no rest stands to heal", func(t *testing.T) {
		s := start(t, healer)
		s.feed(append(restParty(50), waits(botclient.WaitSitting))...)
		s.want(10*time.Second, "heal", sitToggle)
	})
	t.Run("a resting bot stays seated", func(t *testing.T) {
		s := start(t, healer)
		s.feed(vitals(100, 20))
		s.sits()
		s.feed(restParty(50)...)
		if got := s.framesFor(10 * time.Second); len(got) != 0 {
			t.Fatalf("resting with a hurt leader: %#v", got)
		}
	})
	t.Run("a bot short of MP sits rather than heal", func(t *testing.T) {
		s := start(t, healer)
		s.feed(append(restParty(50), vitals(100, 20))...)
		s.sits()
	})
	t.Run("in combat a bot short of MP still heals", func(t *testing.T) {
		s := start(t, healer)
		s.feed(append(restParty(50), botclient.AutoAttackStart{ObjectID: selfID}, vitals(100, 20))...)
		heals(s)
	})
	t.Run("a bot short of MP sits rather than rebuff", func(t *testing.T) {
		s := start(t, knows(might))
		s.feed(vitals(100, 20))
		s.sits()
		s.keepsPosture(5 * time.Second)
	})
}

// restMember is a damage dealer in the party Abel leads, beside Abel, Beth
// and a monster: under the panel's join order, a bot party, or by taking
// Abel's invitation, a player's.
func restMember(t *testing.T, cfg botclient.BrainConfig, botParty bool) *spec {
	t.Helper()
	cfg.Persona.Role = botclient.RoleDamage
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), restWolfAt(200),
		botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}, RunSpeed: 100, Running: true},
		botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: botclient.Point{Y: 50}, RunSpeed: 100, Running: true})
	if botParty {
		s.slot(botclient.CommandJoin, "Abel Beth")
	} else {
		s.feed(botclient.AskJoinParty{Requester: "Abel"})
		s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	}
	s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel"), member(bethID, "Beth")}})
	return s
}

// attackBy is attacker's hit on target.
func attackBy(attacker, target int32) botclient.Attack {
	return botclient.Attack{AttackerID: attacker, Hits: []botclient.AttackHit{{TargetID: target, Damage: 30}}}
}

// Features: rest, bot party, player's party, assist.
//
// A seated member of a bot party stands once its leader engages a monster,
// its HP and MP above their sit levels.
func TestSpecRestLeaderEngages(t *testing.T) {
	leaderHit := attackBy(abelID, restWolf)
	for _, tc := range []struct {
		name    string
		hp, mp  int32
		persona func(*botclient.Persona)
		players bool
		engage  botclient.Event
		stands  bool
	}{
		{name: "the leader attacks a monster", hp: 60, mp: 100, engage: leaderHit, stands: true},
		{name: "the leader casts at a monster", hp: 60, mp: 100, engage: botclient.MagicSkillUse{CasterID: abelID, TargetID: restWolf, SkillID: botclient.SkillWindStrike, Level: 1}, stands: true},
		{name: "no engage", hp: 60, mp: 100},
		{name: "HP under SitHP", hp: 35, mp: 100, engage: leaderHit},
		{name: "MP under SitMP", hp: 60, mp: 25, engage: leaderHit},
		{name: "a hit on a party mate", hp: 60, mp: 100, engage: attackBy(abelID, bethID)},
		{name: "a player's party", hp: 60, mp: 100, players: true, engage: leaderHit},
		{name: "assist off", hp: 60, mp: 100, persona: func(p *botclient.Persona) { p.AssistMax = 0 }, engage: leaderHit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := restConfig()
			if tc.persona != nil {
				tc.persona(&cfg.Persona)
			}
			s := restMember(t, cfg, !tc.players)
			s.feed(vitals(35, 100))
			s.sits()
			s.feed(vitals(tc.hp, tc.mp))
			s.keepsPosture(3 * time.Second)
			if tc.engage != nil {
				s.feed(tc.engage)
			}
			if !tc.stands {
				s.keepsPosture(8 * time.Second)
				return
			}
			s.want(5*time.Second, "rest", sitToggle)
		})
	}
}

// Features: rest, bot party, assist.
//
// The engage counts for 10 s: a member that recovers above its sit level
// within them stands, one that recovers later stays seated.
func TestSpecRestStaleEngage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		after  time.Duration
		stands bool
	}{
		{"recovered within the window", 8 * time.Second, true},
		{"recovered after it", 12 * time.Second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := restMember(t, restConfig(), true)
			s.feed(vitals(35, 100))
			s.sits()
			s.feed(attackBy(abelID, restWolf))
			// Under SitHP the engage stands nobody.
			s.keepsPosture(tc.after)
			s.feed(vitals(60, 100))
			if !tc.stands {
				s.keepsPosture(8 * time.Second)
				return
			}
			s.want(1900*time.Millisecond, "rest", sitToggle)
		})
	}
}

// Features: rest, bot party, assist, panel orders, chat.
//
// A commander's "assist" whisper takes the bot out of its bot party, and the
// commander's hit is no engage: the bot stays seated.
func TestSpecRestCommanderHit(t *testing.T) {
	const gm int32 = 0x10000009
	cfg := restConfig()
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gm}, Clock: botclient.NewFakeClock(specStart)})
	s := restMember(t, cfg, true)
	s.feed(botclient.CharInfo{ObjectID: gm, Name: "GM", Pos: botclient.Point{X: -50}})
	s.feed(vitals(35, 100))
	s.sits()
	s.feed(botclient.CreatureSay{ObjectID: gm, Type: botclient.ChatTell, Name: "GM", Text: "assist"})
	s.want(10*time.Second, "command", botwire.ClientRequestWithdrawParty{})
	s.feed(botclient.PartySmallWindowDeleteAll{}, vitals(60, 100))
	s.feed(attackBy(gm, restWolf))
	s.keepsPosture(8 * time.Second)
}

// restCrafter is a clan crafter that looked into its clan warehouse, found
// nothing to withdraw and has its materials with it, the craft of its plan due
// next. Its own sit level is 10 % MP, under the recipe's cost.
func restCrafter(t *testing.T, mp int32) *spec {
	t.Helper()
	const keeper int32 = 0x20000021
	cfg := specConfig()
	cfg.Persona = botclient.CrafterPersona()
	cfg.Persona.IdleChance, cfg.Persona.AutoShots, cfg.Persona.Crafter.CheckJitter = 0, false, 0
	cfg.Persona.SitMP, cfg.Persona.StandMP = 10, 90
	cfg.Travel, cfg.CraftBoard = botclient.RestCraftTravel(), botclient.NewCraftBoard()
	u := me(botclient.DwarvenFighterID, 20, 0)
	u.ClanID, u.MP = 77, mp
	s := newSpec(t, cfg)
	s.enter(u, knows(botclient.CreateItemSkill),
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.RestRecipe}},
		botclient.RecipeBookItemList{},
		botclient.ItemList{Items: []botclient.Item{stack(100, adenaItem, 1000), stack(200, botclient.RestMaterial, 10)}},
		botclient.NPCInfo{ObjectID: keeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 100}})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: keeper})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.KeeperPage(keeper))
	s.until(time.Minute, botwire.ClientRequestBypassToServer{})
	s.feed(botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse})
	return s
}

var restCraft = botwire.ClientRequestRecipeItemMakeSelf{RecipeID: botclient.RestRecipe}

// Features: rest, crafting.
//
// MP short of a recipe's cost starts a rest, held to StandMP although the MP
// is above the bot's own sit level, and above the recipe's cost before that.
func TestSpecRestCrafter(t *testing.T) {
	t.Run("short of the cost before the craft", func(t *testing.T) {
		s := restCrafter(t, botclient.RestRecipeMP-5)
		s.sits()
		s.feed(vitals(100, 89))
		s.keepsPosture(8 * time.Second)
		s.feed(vitals(100, 90))
		s.stands()
		s.want(10*time.Second, "craft", restCraft)
	})
	t.Run("the server says not enough MP", func(t *testing.T) {
		s := restCrafter(t, 60)
		s.want(10*time.Second, "craft", restCraft)
		s.feed(botclient.SystemMessage{ID: msgNotEnoughMP},
			botclient.RecipeItemMakeInfo{RecipeID: botclient.RestRecipe, Dwarven: true, MP: 60, MaxMP: 100})
		s.sits()
		s.feed(vitals(100, 89))
		s.keepsPosture(8 * time.Second)
		s.feed(vitals(100, 90))
		s.stands()
	})
}
