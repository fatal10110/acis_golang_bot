package botclient_test

// The specs of a buffer that stays with its bot party (docs/parties/members.md,
// "Buffers", #949): it walks to a member out of its reach, renews between
// swings in a long fight, holds its party's fresh pulls while a buff is due,
// and keeps its errands in town. The white-box tests that hold the same
// behaviors stay (party_buffer_test.go).

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The bot party of the buffer specs: the leader Abel in sight, Beth out of
// sight, and Cole, a buffer of the party too.
const bufferColeID int32 = 0x10000005

// bufferHour is the effects of the two buffs a level 20 Human Mystic puts on
// members (Might and Shield), lasting an hour.
func bufferHour() []botclient.Effect {
	return []botclient.Effect{
		{SkillID: botclient.SkillMight, Left: time.Hour},
		{SkillID: botclient.SkillShield, Left: time.Hour},
	}
}

// bufferMate is the party row of a level 20 member of class.
func bufferMate(id int32, name string, class int32) botclient.PartyMember {
	m := member(id, name)
	m.Level, m.ClassID = 20, class
	return m
}

// bufferParty is a level 20 Human Mystic that knows Heal, Might and Shield,
// with both buffs on it, a join member of Abel's bot party with Beth, with
// the mates, out of sight and reported at reports: its leader Abel in sight
// 200 east of it, every buff lasting an hour. strip lists the members whose
// buffs are gone.
func bufferParty(t *testing.T, cfg botclient.BrainConfig, mates []botclient.PartyMember, strip ...int32) *spec {
	t.Helper()
	return bufferPartyAs(t, cfg, me(botclient.ClassHumanMystic, 20, 0), mates, strip...)
}

// bufferPartyAs is bufferParty for the character self.
func bufferPartyAs(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, mates []botclient.PartyMember, strip ...int32) *spec {
	t.Helper()
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	self.Pos = followHome
	s.enter(self, knows(botclient.SkillHeal, botclient.SkillMight, botclient.SkillShield),
		botclient.AbnormalStatusUpdate{Effects: bufferHour()},
		botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: followAt(200, 0), RunSpeed: 100, Running: true})
	s.slot(botclient.CommandJoin, "Abel Beth Cole")
	rows := []botclient.PartyMember{bufferMate(abelID, "Abel", 0)}
	rows = append(rows, mates...)
	s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: rows})
	for _, m := range rows {
		effects := bufferHour()
		for _, id := range strip {
			if id == m.ObjectID {
				effects = nil
			}
		}
		s.feed(botclient.PartySpelled{ObjectID: m.ObjectID, Effects: effects})
	}
	return s
}

// bufferReport is the party window's report of where the members stand.
func bufferReport(at map[int32]botclient.Point) botclient.PartyMemberPosition {
	var out botclient.PartyMemberPosition
	for id, pos := range at {
		out.Members = append(out.Members, botclient.PartyMemberAt{ObjectID: id, Pos: pos})
	}
	return out
}

// Features: partybuffer, party.
//
// A buffer walks to a member out of its reach whose buff is due, under rule
// "buff reach", to within 500 of it; rule "rebuff" casts once the member is in
// sight. A member farther than the gather range plus the reach (2200), one
// buffed and one dead are not walked to.
func TestSpecBufferWalksToAMemberOutOfReach(t *testing.T) {
	beth := bufferMate(bethID, "Beth", 0)
	for _, tc := range []struct {
		name   string
		x      int32 // Beth's reported place east of the bot
		strip  []int32
		dead   bool
		walks  bool
		rebuff bool
	}{
		{"a stripped member out of sight", 1200, []int32{bethID}, false, true, true},
		{"a member out of range", 3000, []int32{bethID}, false, false, false},
		{"a member buffed", 1200, nil, false, false, false},
		{"a dead member", 1200, []int32{bethID}, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := bufferParty(t, specConfig(), []botclient.PartyMember{beth}, tc.strip...)
			s.feed(bufferReport(map[int32]botclient.Point{bethID: followAt(tc.x, 0)}))
			if tc.dead {
				dead := beth
				dead.HP = 0
				s.feed(botclient.PartySmallWindowUpdate{Member: dead})
			}
			frames := s.followPlay(2*time.Minute, true)
			var reach []followFrame
			for _, f := range frames {
				if f.rule == "buff reach" {
					reach = append(reach, f)
				}
			}
			if got := len(reach) > 0; got != tc.walks {
				t.Fatalf("walked by buff reach = %v, want %v (frames %v)", got, tc.walks, followWalks(frames))
			}
			if !tc.walks {
				return
			}
			end, ok := followLast(reach)
			if !ok || followDist(end, followAt(tc.x, 0)) > 600 {
				t.Fatalf("walk ended at %v, want within reach of Beth at %v", end, followAt(tc.x, 0))
			}
			// Beth is in sight at last: the cast is rule rebuff's.
			s.feed(botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: followAt(tc.x, 0), RunSpeed: 100, Running: true})
			rule, p := s.next(10 * time.Second)
			if a, ok := p.(botwire.ClientAction); !ok || a.ObjectID != bethID || rule != "rebuff" {
				t.Fatalf("next frame = rule %q %#v, want rule rebuff selecting Beth", rule, p)
			}
			s.feed(botclient.MyTargetSelected{ObjectID: bethID})
			s.castWithin(10*time.Second, botclient.SkillMight)
		})
	}
}

// Features: partybuffer, party.
//
// A member's death strips its buffs: each kit buff it held counts as lapsed
// (Status.BuffsLapsed), the buffer leaves it alone while it lies dead, and
// once it is up in reach it heals it first, under rule "heal", then casts
// each buff it lacks under rule "rebuff", Might then Shield.
func TestSpecBufferRebuffsAMemberAfterItsDeath(t *testing.T) {
	beth := bufferMate(bethID, "Beth", 0)
	s := bufferParty(t, specConfig(), []botclient.PartyMember{beth})
	s.feed(botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: followAt(-300, 0), RunSpeed: 100, Running: true})
	s.followPlay(10*time.Second, true)
	dead := beth
	dead.HP = 0
	s.feed(botclient.Die{ObjectID: bethID}, botclient.PartySmallWindowUpdate{Member: dead}, botclient.PartySpelled{ObjectID: bethID})
	if _, acts := followFirstOn(s.followPlay(20*time.Second, true), bethID); acts {
		t.Fatal("went for Beth while she lay dead")
	}
	if got := s.d.Bot().Status().BuffsLapsed; got != 2 {
		t.Fatalf("lapsed buffs = %d, want Might and Shield", got)
	}
	hurt := beth
	hurt.HP = 20
	s.feed(botclient.Revive{ObjectID: bethID}, botclient.PartySmallWindowUpdate{Member: hurt})
	var casts []string
	for len(casts) < 3 {
		rule, p := s.next(30 * time.Second)
		switch p := p.(type) {
		case botwire.ClientAction:
			s.feed(botclient.MyTargetSelected{ObjectID: p.ObjectID})
		case botwire.ClientRequestMagicSkillUse:
			casts = append(casts, rule+":"+bufferSkillName(p.SkillID))
			s.feed(answered(p.SkillID, bethID))
			if p.SkillID == botclient.SkillHeal {
				healed := beth
				s.feed(botclient.PartySmallWindowUpdate{Member: healed})
			}
		}
	}
	if want := []string{"heal:heal", "rebuff:might", "rebuff:shield"}; casts[0] != want[0] || casts[1] != want[1] || casts[2] != want[2] {
		t.Fatalf("casts %v, want %v", casts, want)
	}
}

// bufferSkillName is the name of a skill of the buffer specs.
func bufferSkillName(id int32) string {
	switch id {
	case botclient.SkillHeal:
		return "heal"
	case botclient.SkillMight:
		return "might"
	case botclient.SkillShield:
		return "shield"
	}
	return "other"
}

// Features: partybuffer, party, combat.
//
// In a long fight a buffer renews between swings, under rule "combat rebuff":
// in combat with nothing hitting it, in a party. With a monster hitting it, it
// fights it, and with no party there is nobody to renew.
func TestSpecBufferRebuffsBetweenSwings(t *testing.T) {
	for _, tc := range []struct {
		name   string
		party  bool
		hit    bool
		rebuff bool
	}{
		{"nothing hitting it", true, false, true},
		{"a monster hitting it", true, true, false},
		{"no party", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Role = botclient.RoleSupport
			cfg.Travel, cfg.Nav = botclient.RebuffTravel(chants(12, 13)), botclient.FixtureNav(t)
			s := newSpec(t, cfg)
			burst := []botclient.Event{me(botclient.ClassOrcShaman, 20, 0), knows(botclient.SkillChantBattle)}
			if tc.party {
				burst = append(burst, restParty(100)...)
			}
			s.enter(burst...)
			s.feed(botclient.AutoAttackStart{ObjectID: selfID}, vitals(100, 100))
			if tc.hit {
				s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
				s.feed(hitBy(firstWolf)...)
			}
			var cast *followFrame
			for _, f := range s.followPlay(8*time.Second, false) { // inside the window a hit counts for
				if f.p == botwire.ClientPacket(castOf(botclient.SkillChantBattle)) {
					cast = &f
					break
				}
			}
			if (cast != nil) != tc.rebuff {
				t.Fatalf("cast the chant = %v, want %v", cast != nil, tc.rebuff)
			}
			if cast != nil && cast.rule != "combat rebuff" {
				t.Fatalf("chant cast by rule %q, want combat rebuff", cast.rule)
			}
		})
	}
}

// Features: partybuffer, party.
//
// A damage member of a bot party holds its fresh pulls while a buffer of the
// party is farther than 1000 from the leader, or a buff of one is due on the
// party, at most GatherWait (60 s); a fighter that far, or a buffer near the
// leader with every buff up, holds nothing.
func TestSpecBufferHoldsAMemberPulls(t *testing.T) {
	const wait = 60 * time.Second
	cole := func(class int32) []botclient.PartyMember {
		return []botclient.PartyMember{bufferMate(bufferColeID, "Cole", class)}
	}
	for _, tc := range []struct {
		name  string
		class int32
		x     int32 // Cole's place east of the leader
		strip bool
		holds bool
	}{
		{"a buffer 1100 from the leader", botclient.ClassHumanMystic, 1100, false, true},
		{"a buffer 500 from the leader", botclient.ClassHumanMystic, 500, false, false},
		{"a buffer whose buffs lapsed", botclient.ClassHumanMystic, 500, true, true},
		{"a fighter 1100 from the leader", 0, 1100, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Role = botclient.RoleDamage
			var strip []int32
			if tc.strip {
				strip = []int32{bufferColeID}
			}
			s := bufferPartyAs(t, cfg, me(0, 20, 0), cole(tc.class), strip...)
			// The hold of a buff due runs from the join, the one of a buffer
			// left behind from its report.
			start := s.now
			s.followPlay(20*time.Second, true)
			s.feed(bufferReport(map[int32]botclient.Point{bufferColeID: followAt(200+tc.x, 0)}), followFoeAt(followFoe, 500))
			if !tc.strip {
				start = s.now
			}
			f, ok := followFirstOn(s.followPlay(3*wait, true), followFoe)
			if !ok {
				t.Fatal("never pulled the monster")
			}
			if f.rule != "pull" {
				t.Fatalf("frame %#v written by rule %q, want pull", f.p, f.rule)
			}
			d := f.at.Sub(start)
			if tc.holds && (d < wait-5*time.Second || d > wait+10*time.Second) {
				t.Fatalf("pulled %s after the hold began, want it held until GatherWait (%s)", d, wait)
			}
			if !tc.holds && d > 20*time.Second {
				t.Fatalf("pulled %s on, want no hold", d)
			}
		})
	}
}

// Features: partybuffer, party, training.
//
// A buffer of a bot party starts none of the errands that would take it from
// its party (here the trainer's) while it and its leader are out of town; in
// town, or with its leader in town, or with no buff for others, it does.
func TestSpecBufferKeepsItsErrandsForTown(t *testing.T) {
	away := botclient.Point{X: 40000}
	for _, tc := range []struct {
		name    string
		town    botclient.Point
		leader  botclient.Point // where the leader stands, in sight
		buffs   []botclient.Buff
		visited bool
	}{
		{"out of town with its leader", wilds, botclient.Point{X: 50}, []botclient.Buff{{Skill: 1068}}, false},
		{"in town", botclient.Point{}, botclient.Point{X: 50}, []botclient.Buff{{Skill: 1068}}, true},
		{"its leader in town", away, away, []botclient.Buff{{Skill: 1068}}, true},
		{"no buff for others", wilds, botclient.Point{X: 50}, []botclient.Buff{{Skill: 1068, Self: true}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := errandConfig(tc.town)
			cfg.Persona.Buffs = tc.buffs
			s := newSpec(t, cfg)
			s.enter(me(botclient.ClassHumanMystic, 15, 200), botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
			s.slot(botclient.CommandJoin, "Abel Beth")
			s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel"), member(bethID, "Beth")}})
			s.feed(botclient.MoveToLocation{ObjectID: abelID, Origin: tc.leader, Dest: tc.leader},
				botclient.NPCInfo{ObjectID: trainerID, NPCID: botclient.TrainerNPC, Pos: botclient.Point{X: 100}})
			if got := visits(s.framesFor(30 * time.Second)); got != tc.visited {
				t.Fatalf("visited the trainer = %v, want %v", got, tc.visited)
			}
		})
	}
}
