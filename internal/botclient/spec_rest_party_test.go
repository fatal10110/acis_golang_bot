package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// restLead is a damage dealer with the party switch on, told to lead Abel and
// Beth, with the data to price a kill at the toad spot and their heals.
func restLead(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Role = botclient.RoleDamage
	cfg.Persona.RestWithParty = true
	cfg.Spots = botclient.NewSpotRegistry(botclient.RestSpot(), 1)
	cfg.Travel, cfg.Nav = botclient.RestPartyTravel(), botclient.FixtureNav(t)
	return cfg
}

// crewMember is a level 14 member of class with mp MP.
func crewMember(id int32, name string, class, mp int32) botclient.PartyMember {
	m := member(id, name)
	m.ClassID, m.Level, m.MP, m.MaxMP = class, 14, mp, max(mp, 300)
	return m
}

// leads has the bot lead crew, each beside it, and take its spot.
func leads(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, crew ...botclient.PartyMember) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(self, knows(botclient.SkillMortalBlow))
	s.slot(botclient.CommandLead, "Abel Beth")
	for _, m := range crew {
		s.feed(botclient.CharInfo{ObjectID: m.ObjectID, Name: m.Name, Pos: botclient.Point{X: 50}, ClassID: m.ClassID})
	}
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: crew})
	s.framesFor(10 * time.Second)
	return s
}

// feebleRogue is rogueSelf too weak to win with no skill, healed or not.
func feebleRogue() botclient.UserInfo {
	u := rogueSelf()
	u.PAtk, u.PDef = 1, 10
	return u
}

// Features: rest, party.
//
// A damage leader takes no MP rest while each healer's MP pays for the heals
// one fight needs and the fight passes with the plain hit; else it rests as
// today.
func TestSpecRestPartyLeader(t *testing.T) {
	mystic := func(mp int32) botclient.PartyMember {
		return crewMember(abelID, "Abel", botclient.ClassHumanMystic, mp)
	}
	for _, tc := range []struct {
		name  string
		set   func(p *botclient.Persona)
		self  func() botclient.UserInfo
		crew  []botclient.PartyMember
		rests bool
	}{
		{name: "a healer at full MP", self: strongRogue, crew: []botclient.PartyMember{mystic(300)}},
		{name: "a healer with the MP of one cast", self: strongRogue, crew: []botclient.PartyMember{mystic(17)}},
		{name: "a healer short of one cast", self: strongRogue, crew: []botclient.PartyMember{mystic(16)}, rests: true},
		{name: "one healer of two short", self: strongRogue, crew: []botclient.PartyMember{
			mystic(300), crewMember(bethID, "Beth", botclient.ClassHumanMystic, 16),
		}, rests: true},
		{name: "no healer", self: strongRogue, crew: []botclient.PartyMember{crewMember(abelID, "Abel", 0, 300)}, rests: true},
		{name: "the fight does not pass without the kill step", self: feebleRogue, crew: []botclient.PartyMember{mystic(10000)}, rests: true},
		{name: "the switch off", set: func(p *botclient.Persona) { p.RestWithParty = false }, self: strongRogue, crew: []botclient.PartyMember{mystic(300)}, rests: true},
		{name: "sit levels of its own", set: func(p *botclient.Persona) { p.SitMP = 20 }, self: strongRogue, crew: []botclient.PartyMember{mystic(300)}, rests: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := restLead(t)
			if tc.set != nil {
				tc.set(&cfg.Persona)
			}
			s := leads(t, cfg, tc.self(), tc.crew...)
			s.keepsPosture(2 * time.Second)
			s.feed(vitals(100, 19))
			if tc.rests {
				s.sits()
				return
			}
			s.keepsPosture(8 * time.Second)
		})
	}
}

// Features: rest, party.
//
// The healer's MP falling short later sits the leader, and the rest it takes
// runs to the stand level also once the healer recovers.
func TestSpecRestPartyLeaderHealerRunsDry(t *testing.T) {
	heals := func(mp int32) botclient.PartySmallWindowUpdate {
		return botclient.PartySmallWindowUpdate{Member: crewMember(abelID, "Abel", botclient.ClassHumanMystic, mp)}
	}
	s := leads(t, restLead(t), strongRogue(), crewMember(abelID, "Abel", botclient.ClassHumanMystic, 300))
	s.feed(vitals(100, 19))
	s.keepsPosture(8 * time.Second)
	s.feed(heals(0))
	s.sits()
	s.feed(heals(300))
	s.keepsPosture(8 * time.Second)
	s.feed(vitals(100, rogueRowStand))
	s.stands()
}

// partyRogue is a damage dealer with the party switch on, a rogue (it sits
// under 20 % MP and 40 % HP, stands at 80 and 90) who also knows an attack
// spell under a reserve below its sit level.
func partyRogue() botclient.BrainConfig {
	cfg := specConfig()
	p := &cfg.Persona
	p.Role = botclient.RoleDamage
	p.RestWithParty = true
	p.AttackSkills = []int32{botclient.SkillWindStrike}
	p.Buffs = []botclient.Buff{{Skill: botclient.SkillMight, Party: true}}
	p.MPReserve = 10
	return cfg
}

// behind is the bot of cfg in the party Abel leads, standing beside it, with a
// monster 200 away: a bot party, or a player's. Might is on it already.
func behind(t *testing.T, cfg botclient.BrainConfig, botParty bool, skills ...int32) *spec {
	t.Helper()
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(rogueSelf(), knows(skills...), restWolfAt(200),
		botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}, RunSpeed: 100, Running: true})
	if botParty {
		s.slot(botclient.CommandJoin, "Abel")
	} else {
		s.feed(botclient.AskJoinParty{Requester: "Abel"})
		s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	}
	s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel")}})
	return s
}

// leaderPosture is the server's ChangeWaitType of the leader.
func leaderPosture(t botclient.WaitType) botclient.ChangeWaitType {
	return botclient.ChangeWaitType{ObjectID: abelID, Type: t}
}

// Features: rest, party.
//
// A seated member stands once its leader is seen standing, unless its own HP
// or MP is under its sit level.
func TestSpecRestPartyMember(t *testing.T) {
	for _, tc := range []struct {
		name    string
		set     func(p *botclient.Persona)
		players bool
		hp, mp  int32
		leader  []botclient.Event
		stands  bool
	}{
		{name: "the leader stands", hp: 100, mp: 20, stands: true},
		{name: "the leader sits", hp: 100, mp: 79, leader: []botclient.Event{leaderPosture(botclient.WaitSitting)}},
		{name: "the leader sat and stood up", hp: 100, mp: 20, leader: []botclient.Event{leaderPosture(botclient.WaitSitting), leaderPosture(botclient.WaitStanding)}, stands: true},
		{name: "the leader out of sight", hp: 100, mp: 79, leader: []botclient.Event{botclient.DeleteObject{ObjectID: abelID}}},
		{name: "the leader dead", hp: 100, mp: 79, leader: []botclient.Event{botclient.Die{ObjectID: abelID}}},
		{name: "MP under the sit level", hp: 100, mp: 19},
		{name: "HP under the sit level", hp: 39, mp: 19},
		{name: "a player's party", players: true, hp: 100, mp: 79},
		{name: "the switch off", set: func(p *botclient.Persona) { p.RestWithParty = false }, hp: 100, mp: 79},
		{name: "a support", set: func(p *botclient.Persona) { p.Role = botclient.RoleSupport }, hp: 100, mp: 79},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := partyRogue()
			cfg.Persona.Buffs = nil
			if tc.set != nil {
				tc.set(&cfg.Persona)
			}
			s := behind(t, cfg, !tc.players, botclient.SkillWindStrike)
			// The leader sits while the member sits down.
			s.feed(leaderPosture(botclient.WaitSitting), vitals(100, 19))
			s.sits()
			s.feed(leaderPosture(botclient.WaitStanding))
			s.keepsPosture(3 * time.Second)
			s.feed(tc.leader...)
			s.feed(vitals(tc.hp, tc.mp))
			if !tc.stands {
				s.keepsPosture(8 * time.Second)
				return
			}
			s.stands()
		})
	}
}

// Features: rest, party.
//
// Having stood with its leader, a member takes no MP rest for restGap. An HP
// rest it still takes; with MP under its sit level it stands from it at
// StandHP, not with the leader, and no new gap starts.
func TestSpecRestPartyGap(t *testing.T) {
	for _, tc := range []struct {
		name     string
		gap      time.Duration
		for_     time.Duration
		hpInside bool
	}{
		{name: "30 s unset", for_: 30 * time.Second},
		{name: "the persona's own", gap: 10 * time.Second, for_: 10 * time.Second},
		{name: "an HP rest inside it", for_: 30 * time.Second, hpInside: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := partyRogue()
			cfg.Persona.Buffs, cfg.Persona.RestGap = nil, tc.gap
			s := behind(t, cfg, true, botclient.SkillWindStrike)
			s.feed(leaderPosture(botclient.WaitSitting), vitals(100, 19))
			s.sits()
			s.feed(leaderPosture(botclient.WaitStanding), vitals(100, 20))
			s.stands()
			stood := s.now
			s.feed(vitals(100, 19))
			if tc.hpInside {
				s.feed(vitals(39, 19))
				s.sits()
				// The leader stands all the while.
				s.feed(vitals(40, 5))
				s.keepsPosture(10 * time.Second)
				s.feed(vitals(89, 5))
				s.keepsPosture(time.Second)
				s.feed(vitals(90, 5))
				s.stands()
			}
			// The gap still runs from the stand with the leader.
			if s.says(stood.Add(tc.for_-2*time.Second).Sub(s.now), sitToggle) {
				t.Fatalf("a sit within %s of standing with the leader", tc.for_)
			}
			s.want(5*time.Second, "rest", sitToggle)
		})
	}
}

// Features: rest, party, buffs.
//
// In the gap with MP under its sit level a member follows and assists with the
// plain hit and casts nothing, as it would sitting; at its sit level it casts.
func TestSpecRestPartyGapCastsNothing(t *testing.T) {
	const might = botclient.SkillMight
	// start is the member in the gap with mp MP, knowing skills.
	start := func(t *testing.T, mp int32, skills ...int32) *spec {
		t.Helper()
		s := behind(t, partyRogue(), true, skills...)
		s.feed(leaderPosture(botclient.WaitSitting), vitals(100, 19))
		s.sits()
		s.feed(leaderPosture(botclient.WaitStanding), vitals(100, 20))
		s.stands()
		s.feed(vitals(100, mp))
		return s
	}
	// assists has the leader hit the wolf and the server select it for the
	// member, and counts the member's hits and casts.
	assists := func(s *spec) (hits int, casts []int32) {
		s.feed(attackBy(abelID, restWolf))
		s.framesFor(3 * time.Second)
		s.feed(botclient.MyTargetSelected{ObjectID: restWolf})
		for _, p := range s.framesFor(3 * time.Second) {
			switch p := p.(type) {
			case botwire.ClientAction:
				if p.ObjectID == restWolf {
					hits++
				}
			case botwire.ClientRequestMagicSkillUse:
				casts = append(casts, p.SkillID)
			}
		}
		return hits, casts
	}

	t.Run("no rebuff under the sit level", func(t *testing.T) {
		s := start(t, 19, botclient.SkillWindStrike, might)
		if s.says(5*time.Second, castOf(might)) {
			t.Fatal("a rebuff with its MP rest held off")
		}
	})
	t.Run("a rebuff at the sit level", func(t *testing.T) {
		s := start(t, 20, botclient.SkillWindStrike, might)
		if !s.says(5*time.Second, castOf(might)) {
			t.Fatal("no rebuff")
		}
	})
	t.Run("the plain hit under the sit level", func(t *testing.T) {
		hits, casts := assists(start(t, 19, botclient.SkillWindStrike))
		if hits == 0 || len(casts) != 0 {
			t.Fatalf("assisting: %d hits, casts %v; want the plain hit alone", hits, casts)
		}
	})
	// Its reserve (10 %) is under its sit level (20 %): in the gap it fights
	// as under the reserve all the same.
	t.Run("attacked, no attack skill under the sit level", func(t *testing.T) {
		s := start(t, 19, botclient.SkillWindStrike)
		s.feed(hitBy(restWolf)[:2]...)
		if hits, casts := assists(s); hits == 0 || len(casts) != 0 {
			t.Fatalf("attacked: %d hits, casts %v; want the plain hit alone", hits, casts)
		}
	})
	t.Run("its skill at the sit level", func(t *testing.T) {
		if _, casts := assists(start(t, 20, botclient.SkillWindStrike)); len(casts) == 0 {
			t.Fatal("no cast on the leader's target")
		}
	})
	t.Run("it follows", func(t *testing.T) {
		s := start(t, 19, botclient.SkillWindStrike)
		s.feed(botclient.MoveToLocation{ObjectID: abelID, Origin: botclient.Point{X: 50}, Dest: botclient.Point{X: 600}})
		var moves int
		for _, p := range s.framesFor(10 * time.Second) {
			if _, ok := p.(botwire.ClientMoveBackwardToLocation); ok {
				moves++
			}
		}
		if moves == 0 {
			t.Fatal("no move after the leader")
		}
	})
}

// Features: rest, party, combat.
//
// In the gap with MP under its sit level a member assisting turns no toggle on
// and casts no sustain step at a monster that is not on it, as it would
// sitting; one the monster attacks defends itself.
func TestSpecRestPartyGapAssistsUncast(t *testing.T) {
	const drain, fortress = botclient.SkillDrainHealth, botclient.SkillShieldFortress
	for _, tc := range []struct {
		name     string
		mp       int32
		attacked bool
		casts    []int32
	}{
		{"under the sit level", 40, false, nil},
		{"at the sit level", 50, false, []int32{fortress, drain}},
		{"attacked under the sit level", 40, true, []int32{drain}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The toggle's cover is the toggle spec's (spec_toggle_cover_test.go).
			botclient.NoToggleCover(t)
			cfg := partyRogue()
			// Its sit level is the reserve, over the toggle's 30 %.
			cfg.Persona.Buffs, cfg.Persona.AttackSkills, cfg.Persona.MPReserve = nil, nil, 50
			cfg.Nav = botclient.FixtureNav(t)
			s := newSpec(t, cfg)
			// Level 64, where its row has the toggle from.
			s.enter(me(botclient.ClassDarkAvenger, 64, 0), knows(drain, fortress), restWolfAt(50),
				botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
			s.slot(botclient.CommandJoin, "Abel")
			s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel")}},
				leaderPosture(botclient.WaitSitting), vitals(100, 49))
			s.sits()
			s.feed(leaderPosture(botclient.WaitStanding), vitals(100, 50))
			s.stands()
			s.feed(vitals(50, tc.mp), attackBy(abelID, restWolf))
			if tc.attacked {
				s.feed(hitBy(restWolf)[:2]...)
			}
			s.feed(botclient.MyTargetSelected{ObjectID: restWolf})
			var casts []int32
			for range 3 {
				for _, p := range s.framesFor(time.Second) {
					p, ok := p.(botwire.ClientRequestMagicSkillUse)
					if !ok || slices.Contains(casts, p.SkillID) {
						continue
					}
					casts = append(casts, p.SkillID)
					// The server takes the cast, which frees the next one.
					s.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: p.SkillID, Level: 1})
					if p.SkillID == fortress {
						s.feed(botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: fortress, Level: 1, Permanent: true}}})
					}
				}
			}
			if !slices.Equal(casts, tc.casts) {
				t.Fatalf("casts %v, want %v", casts, tc.casts)
			}
		})
	}
}

// Features: rest, party.
//
// A member pulls rested: in the gap with MP under its sit level it pulls
// nothing.
func TestSpecRestPartyGapPullsNothing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mp    int32
		pulls bool
	}{{"under the sit level", 19, false}, {"at the sit level", 20, true}} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := partyRogue()
			cfg.Persona.Buffs = nil
			s := behind(t, cfg, true)
			s.feed(leaderPosture(botclient.WaitSitting), vitals(100, 19))
			s.sits()
			// Seated, the member stands with its leader and at once loses MP.
			s.feed(leaderPosture(botclient.WaitStanding), vitals(100, 20))
			s.stands()
			s.feed(vitals(100, tc.mp))
			if got := actsOn(s.framesFor(10*time.Second), restWolf); got != tc.pulls {
				t.Fatalf("pulled = %v, want %v", got, tc.pulls)
			}
		})
	}
}

// Features: rest, party, servitor.
//
// In the gap with MP under its sit level a member summons nothing.
func TestSpecRestPartyGapSummonsNothing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mp      int32
		summons bool
	}{{"under the sit level", 29, false}, {"at the sit level", 30, true}} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := partyRogue()
			cfg.Persona.Buffs, cfg.Persona.AttackSkills = nil, nil
			cfg.Travel = botclient.SummonerTravel()
			cfg.Nav = botclient.FixtureNav(t)
			s := newSpec(t, cfg)
			s.enter(me(botclient.ClassWarlock, 40, 0), knows(botclient.SkillSummonKatTheCat),
				botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
			s.slot(botclient.CommandJoin, "Abel")
			s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel")}},
				leaderPosture(botclient.WaitSitting), vitals(100, 10))
			s.sits()
			s.feed(leaderPosture(botclient.WaitStanding), vitals(100, 60))
			s.stands()
			s.feed(vitals(100, tc.mp))
			if got := s.says(5*time.Second, castOf(botclient.SkillSummonKatTheCat)); got != tc.summons {
				t.Fatalf("summoned = %v, want %v", got, tc.summons)
			}
		})
	}
}

// Features: rest, party, partybuffer.
//
// In the gap with MP under its sit level a member walks to nobody for a buff.
func TestSpecRestPartyGapReachesNobody(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mp    int32
		walks bool
	}{{"under the sit level", 19, false}, {"at the sit level", 20, true}} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := partyRogue()
			// A buff for the human mystic alone, who is out of sight.
			cfg.Persona.Buffs = []botclient.Buff{{Skill: botclient.SkillMight, Members: []int32{botclient.ClassHumanMystic}}}
			cfg.Nav = botclient.FixtureNav(t)
			s := newSpec(t, cfg)
			s.enter(rogueSelf(), knows(botclient.SkillMight),
				botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
			s.slot(botclient.CommandJoin, "Abel Beth")
			beth := member(bethID, "Beth")
			beth.ClassID = botclient.ClassHumanMystic
			s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel"), beth}},
				leaderPosture(botclient.WaitSitting), vitals(100, 19))
			s.sits()
			s.feed(leaderPosture(botclient.WaitStanding), vitals(100, 20))
			s.stands()
			s.feed(vitals(100, tc.mp), botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: bethID, Pos: botclient.Point{X: 900}}}})
			var walked bool
			for _, p := range s.framesFor(5 * time.Second) {
				_, moves := p.(botwire.ClientMoveBackwardToLocation)
				walked = walked || moves
			}
			if walked != tc.walks {
				t.Fatalf("walked = %v, want %v", walked, tc.walks)
			}
		})
	}
}

// Features: rest, party, crafting.
//
// A rest set outside rule rest keeps its stand level beside a standing leader.
func TestSpecRestPartyCraftRest(t *testing.T) {
	cfg := partyRogue()
	cfg.Persona.Buffs = nil
	// keep starts the rest crafting starts short of a recipe's MP, on the brain the spec runs on.
	var keep func()
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, _ func(botclient.Sender) botclient.Stepped) botclient.Stepped {
		if onNewBrain(t) {
			b := brain.NewPartial(w, q, out, clock, cfg)
			keep = b.KeepRest
			return b
		}
		b := botclient.NewBrain(w, q, out, clock, cfg)
		keep = func() { botclient.CraftRest(b) }
		return botclient.Stepping(b)
	})
	s.enter(rogueSelf(), botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
	s.slot(botclient.CommandJoin, "Abel")
	s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel")}}, vitals(100, 50))
	keep()
	s.sits()
	s.keepsPosture(8 * time.Second)
	s.feed(vitals(100, rogueRowStand))
	s.stands()
}

// Features: rest, party.
//
// A leader that sits and stands every few seconds toggles a member twice in a
// restGap at most; with the switch off the member stays seated through it.
func TestSpecRestPartyToggles(t *testing.T) {
	play := func(t *testing.T, on bool) (toggles []time.Duration) {
		t.Helper()
		cfg := partyRogue()
		cfg.Persona.Buffs, cfg.Persona.RestWithParty = nil, on
		s := behind(t, cfg, true)
		var sitting bool
		posture := botclient.WaitStanding
		for sec := range 240 {
			if sec%3 == 0 {
				posture = botclient.WaitSitting + botclient.WaitStanding - posture
				s.feed(leaderPosture(posture))
			}
			// Its MP is at the sit level seated and under it on its feet.
			mp := int32(19)
			if sitting {
				mp = 20
			}
			s.feed(vitals(100, mp))
			for _, p := range s.framesFor(time.Second) {
				if p != botwire.ClientPacket(sitToggle) {
					continue
				}
				toggles = append(toggles, time.Duration(sec)*time.Second)
				sitting = !sitting
				kind := botclient.WaitStanding
				if sitting {
					kind = botclient.WaitSitting
				}
				s.feed(waits(kind))
			}
		}
		return toggles
	}

	got := play(t, true)
	if len(got) < 12 {
		t.Fatalf("%d toggles in 4 min, want a rest ended by the leader again and again: %v", len(got), got)
	}
	for i := 2; i < len(got); i++ {
		if d := got[i] - got[i-2]; d < 29*time.Second {
			t.Fatalf("three toggles within %s: %v", d, got)
		}
	}
	if got := play(t, false); len(got) != 1 {
		t.Fatalf("switch off: toggles at %v, want the one sit", got)
	}
}
