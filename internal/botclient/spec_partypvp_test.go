package botclient_test

// The spec set of the partypvp feature (docs/new-brain.md section 2,
// docs/pvp/party.md): in a party, whoever leads it, the bot fights the
// party's enemy set (the players that hit it or a member, their healer, the
// leader's target), picks the enemy healer first, stands its healer behind
// the leader and puts up the PvP kit's self buffs against the archetypes the
// enemies play.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The party of the specs: the player leader of the prefixes, a mate, and two
// flagged enemies, ppvpFoeA ahead of the bot and ppvpFoeB beside it.
const (
	ppvpMateID int32 = 0x10000005
	ppvpFoeA   int32 = 0x10000021
	ppvpFoeB   int32 = 0x10000022
)

// The skills the specs cast or see cast: Battle Heal, Mental Shield, Deflect
// Arrow.
const (
	ppvpBattleHeal int32 = 1015
	ppvpMentalShld int32 = 1035
	ppvpDeflectArr int32 = 112
	ppvpBow        int32 = 281
	ppvpArrow      int32 = 1341
)

var ppvpSkills = map[int32]datapack.Skill{
	ppvpBattleHeal: {Type: "HEAL", Target: "ONE", Magic: true, HitTime: time.Second, Power: 100},
	ppvpMentalShld: {Type: "BUFF", Target: "ONE", Magic: true, HitTime: 4 * time.Second},
	ppvpDeflectArr: {Type: "BUFF", Target: "SELF", HitTime: time.Second},
}

// ppvpConfig is specConfig for a bot that fights flagged players, on a travel
// map that knows the specs' skills and bow.
func ppvpConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.PvP.FightFlagged = true
	cfg.Travel = botclient.FixtureTravelMap()
	for id, sk := range ppvpSkills {
		botclient.SetSkill(cfg.Travel, id, sk)
	}
	botclient.PartyPVPBow(cfg.Travel, ppvpBow, ppvpArrow)
	return cfg
}

// ppvpPlayer is a flagged player of class in sight at pos.
func ppvpPlayer(id int32, name string, class int32, pos botclient.Point) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: id, Name: name, ClassID: class, Pos: pos, PvPFlag: 1, RunSpeed: 100, Running: true}
}

// ppvpMate is the mate of the party seen standing beside the bot.
var ppvpMate = botclient.CharInfo{ObjectID: ppvpMateID, Name: "Mate", Pos: botclient.Point{X: 100}, RunSpeed: 100, Running: true}

// ppvpMateRow is the mate's row of the party window at hp of 100.
func ppvpMateRow(hp int32) botclient.PartyMember {
	return botclient.PartyMember{ObjectID: ppvpMateID, Name: "Mate", HP: hp, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20, ClassID: 4}
}

// ppvpHit is attacker's hit on target, swung from at.
func ppvpHit(attacker, target int32, at botclient.Point) botclient.Attack {
	return botclient.Attack{AttackerID: attacker, Pos: at, Hits: []botclient.AttackHit{{TargetID: target, Damage: 10}}}
}

// ppvpParty is a bot of cfg, self and sight that is a member of the leader's
// party with the mate (at mateHP of 100); the foes of the specs are in sight
// unless sight says otherwise.
func ppvpParty(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, mateHP int32, foes ...botclient.CharInfo) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	s.enter(self, leader, ppvpMate)
	for _, f := range foes {
		s.feed(f) // the enemies' records start from a CharInfo seen in play
	}
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow, ppvpMateRow(mateHP)}})
	return s
}

// ppvpFoes are the two flagged enemies: a fighter ahead of the bot and a
// second beside it, both in sight.
var ppvpFoes = []botclient.CharInfo{
	ppvpPlayer(ppvpFoeA, "FoeA", 0, botclient.Point{Y: 300}),
	ppvpPlayer(ppvpFoeB, "FoeB", 0, botclient.Point{X: 300, Y: 300}),
}

// Features: partypvp.
//
// A flagged player that hits a member of the bot's party is fought by the
// rule party fight: the bot selects it, then attacks it. The same hit outside
// a party starts no party fight.
func TestSpecPartyPvPFightsWhoHitsAMember(t *testing.T) {
	s := ppvpParty(t, ppvpConfig(), me(0, 20, 0), 100, ppvpFoes...)
	s.feed(ppvpHit(ppvpFoeA, leaderID, botclient.Point{Y: 300}))
	s.want(5*time.Second, "party fight", attack(ppvpFoeA))
	s.feed(botclient.MyTargetSelected{ObjectID: ppvpFoeA})
	s.want(5*time.Second, "party fight", attack(ppvpFoeA))

	alone := newSpec(t, ppvpConfig())
	alone.skipsUndecoded = true
	alone.enter(me(0, 20, 0), leader)
	alone.feed(ppvpFoes[0])
	alone.feed(ppvpHit(ppvpFoeA, leaderID, botclient.Point{Y: 300}))
	if got := alone.rulesFor(10 * time.Second); got["party fight"] != 0 {
		t.Fatalf("frames %v outside a party, want no party fight", got)
	}
}

// ppvpCast is the frame that casts skill id.
func ppvpCast(id int32) botwire.ClientRequestMagicSkillUse {
	return botwire.ClientRequestMagicSkillUse{SkillID: id}
}

// Features: partypvp.
//
// Of the enemies the party fights the bot takes the enemy healer first, the
// player seen healing another enemy, even where another hit the party first,
// whether the heal is seen by its cast (a heal on one target) or by its launch
// (the targets a heal lands on); with no heal seen it fights the one that hit.
func TestSpecPartyPvPEnemyHealerFirst(t *testing.T) {
	for _, tt := range []struct {
		name string
		heal string // "cast", "launch" or "" for no heal
		want int32
	}{
		{"a heal cast on the one that hit", "cast", ppvpFoeB},
		{"a heal launched on the one that hit", "launch", ppvpFoeB},
		{"no heal seen", "", ppvpFoeA},
	} {
		t.Run(tt.name, func(t *testing.T) {
			foes := []botclient.CharInfo{
				ppvpPlayer(ppvpFoeA, "FoeA", 0, botclient.Point{Y: 300}),
				ppvpPlayer(ppvpFoeB, "FoeB", 15, botclient.Point{X: 300, Y: 300}),
			}
			s := ppvpParty(t, ppvpConfig(), me(0, 20, 0), 100, foes...)
			s.feed(ppvpHit(ppvpFoeA, leaderID, foes[0].Pos))
			switch tt.heal {
			case "cast":
				s.feed(botclient.MagicSkillUse{CasterID: ppvpFoeB, TargetID: ppvpFoeA, SkillID: ppvpBattleHeal, Level: 1, HitTime: time.Second, CasterPos: foes[1].Pos})
			case "launch":
				s.feed(botclient.MagicSkillLaunched{CasterID: ppvpFoeB, SkillID: ppvpBattleHeal, Level: 1, Targets: []int32{ppvpFoeA}})
			}
			s.want(5*time.Second, "party fight", attack(tt.want))
		})
	}
}

// Features: partypvp.
//
// A member under 30 % HP pulls the party onto its attacker: of two enemies
// that hit within the window the bot fights the one that hit the weak member,
// though the other hit later; with the member at full HP it fights the latest.
func TestSpecPartyPvPPullsOnTheAttackerOfAWeakMember(t *testing.T) {
	for _, tt := range []struct {
		name   string
		mateHP int32
		want   int32
	}{
		{"a member at 20 % HP", 20, ppvpFoeB},
		{"a member at 100 % HP", 100, ppvpFoeA},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := ppvpParty(t, ppvpConfig(), me(0, 20, 0), tt.mateHP, ppvpFoes...)
			s.feed(ppvpHit(ppvpFoeB, ppvpMateID, ppvpFoes[1].Pos))
			s.played(time.Second)
			s.feed(ppvpHit(ppvpFoeA, leaderID, ppvpFoes[0].Pos))
			s.want(5*time.Second, "party fight", attack(tt.want))
		})
	}
}

// Features: partypvp.
//
// The leader's target is assisted: a flagged player that hit nobody but was
// attacked by the leader is fought by the bot, selected and then attacked.
func TestSpecPartyPvPAssistsTheLeader(t *testing.T) {
	s := ppvpParty(t, ppvpConfig(), me(0, 20, 0), 100, ppvpFoes...)
	s.feed(ppvpHit(leaderID, ppvpFoeB, botclient.Point{X: 50}))
	s.want(10*time.Second, "party fight", attack(ppvpFoeB))
	s.feed(botclient.MyTargetSelected{ObjectID: ppvpFoeB})
	s.want(5*time.Second, "party fight", attack(ppvpFoeB))
}

// Features: partypvp, duels.
//
// In a duel the party does not fight: the bot attacks its opponent by the
// rule duel and none of the flagged players that hit its party.
func TestSpecPartyPvPNoPartyFightInADuel(t *testing.T) {
	s := ppvpParty(t, ppvpConfig(), me(0, 20, 0), 100, ppvpFoes...)
	s.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{"FoeA"}},
		botclient.ExDuelReady{}, botclient.ExDuelStart{},
		duelSpecWindow(ppvpFoeA, "FoeA", 100))
	s.feed(ppvpHit(ppvpFoeB, leaderID, ppvpFoes[1].Pos))
	s.want(5*time.Second, "duel", attack(ppvpFoeA))
	for _, f := range s.played(20 * time.Second) {
		p, _ := botwire.DecodeClientPacket(f.Frame)
		if f.Rule == "party fight" {
			t.Fatalf("frame %#v of the party fight in a duel", p)
		}
		if a, ok := p.(botwire.ClientAction); ok && a.ObjectID == ppvpFoeB {
			t.Fatalf("clicked %#x, a player outside the duel", a.ObjectID)
		}
	}
}

// Features: partypvp.
//
// The bot's healer does not fight the party's enemies: it walks behind the
// leader, away from them, and attacks none of them; only a player that hits
// the healer itself is fought back, by the rule attacked.
func TestSpecPartyPvPHealerStandsBehindTheLeader(t *testing.T) {
	const cleric int32 = 15
	s := ppvpParty(t, ppvpConfig(), me(cleric, 30, 0), 100, ppvpFoes...)
	s.feed(ppvpHit(ppvpFoeA, ppvpMateID, ppvpFoes[0].Pos))
	rule, p := s.next(5 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	// The leader stands at (50, 0) and the enemies in front of it at y 300.
	if rule != "party fight" || !ok || move.To.Y >= 0 {
		t.Fatalf("frame = rule %q %#v, want a walk of the party fight behind the leader", rule, p)
	}
	for _, f := range s.played(30 * time.Second) {
		p, _ := botwire.DecodeClientPacket(f.Frame)
		if a, ok := p.(botwire.ClientAction); ok && (a.ObjectID == ppvpFoeA || a.ObjectID == ppvpFoeB) {
			t.Fatalf("the healer clicked the enemy %#x by rule %q", a.ObjectID, f.Rule)
		}
	}
	s.feed(hitsFrom(ppvpFoeA, 0, 5, 90)...)
	s.want(5*time.Second, "attacked", attack(ppvpFoeA))
}

// ppvpArcher is a flagged Rogue wielding the spec's bow: an archer by the
// game data.
func ppvpArcher() botclient.CharInfo {
	f := ppvpPlayer(ppvpFoeA, "FoeA", 7, botclient.Point{Y: 300})
	f.RHand = ppvpBow
	return f
}

// Features: partypvp.
//
// A knight puts Deflect Arrow on itself, by the rule party buff, when an
// archer of the enemy set hits a member, and not against a melee enemy; the
// buff is cast again no sooner than a minute after it.
func TestSpecPartyPvPSelfBuffAgainstArchers(t *testing.T) {
	const knight int32 = 4
	t.Run("an archer", func(t *testing.T) {
		foe := ppvpArcher()
		s := ppvpParty(t, ppvpConfig(), me(knight, 30, 0), 100, foe)
		s.feed(knows(ppvpDeflectArr))
		// The enemy hits the member again every five seconds, for 80.
		var casts []time.Duration
		for range 16 {
			s.feed(ppvpHit(ppvpFoeA, ppvpMateID, foe.Pos))
			for _, f := range s.played(5 * time.Second) {
				if f.Rule == "party buff" {
					casts = append(casts, f.At.Sub(specStart))
				}
			}
		}
		if len(casts) != 2 || casts[0] > 5*time.Second || casts[1]-casts[0] < time.Minute || casts[1]-casts[0] > 75*time.Second {
			t.Fatalf("party buff casts at %v, want one at once and one a minute or so after", casts)
		}
	})
	t.Run("a melee enemy", func(t *testing.T) {
		s := ppvpParty(t, ppvpConfig(), me(knight, 30, 0), 100, ppvpFoes[0])
		s.feed(knows(ppvpDeflectArr))
		s.feed(ppvpHit(ppvpFoeA, ppvpMateID, ppvpFoes[0].Pos))
		if got := s.rulesFor(20 * time.Second); got["party buff"] != 0 {
			t.Fatalf("frames %v against a melee enemy, want no party buff", got)
		}
	})
}

// Features: partypvp.
//
// The bot's healer puts Mental Shield on its patients against a caster of the
// enemy set: it selects a patient, then casts, by the rule party buff; against
// a melee enemy it casts none.
func TestSpecPartyPvPHealerShieldsItsPatients(t *testing.T) {
	const cleric, humanMystic int32 = 15, 10
	t.Run("a caster", func(t *testing.T) {
		foe := ppvpPlayer(ppvpFoeA, "FoeA", humanMystic, botclient.Point{Y: 300})
		s := ppvpParty(t, ppvpConfig(), me(cleric, 30, 0), 100, foe)
		s.feed(knows(ppvpMentalShld, ppvpBattleHeal))
		s.feed(ppvpHit(ppvpFoeA, ppvpMateID, foe.Pos))
		rule, p := s.next(5 * time.Second)
		pick, ok := p.(botwire.ClientAction)
		if rule != "party buff" || !ok {
			t.Fatalf("frame = rule %q %#v, want the selection of a patient by the party buff", rule, p)
		}
		s.feed(botclient.MyTargetSelected{ObjectID: pick.ObjectID})
		s.want(5*time.Second, "party buff", ppvpCast(ppvpMentalShld))
	})
	t.Run("a melee enemy", func(t *testing.T) {
		s := ppvpParty(t, ppvpConfig(), me(cleric, 30, 0), 100, ppvpFoes[0])
		s.feed(knows(ppvpMentalShld, ppvpBattleHeal))
		s.feed(ppvpHit(ppvpFoeA, ppvpMateID, ppvpFoes[0].Pos))
		if got := s.rulesFor(20 * time.Second); got["party buff"] != 0 {
			t.Fatalf("frames %v against a melee enemy, want no party buff", got)
		}
	})
}

// Features: partypvp.
//
// Only the players the bot may fight are the party's enemies: a flagged one
// when the persona fights flagged players, and not one with no flag that hit a
// member (the bot would be the one to start it).
func TestSpecPartyPvPFightsOnlyWhomItMay(t *testing.T) {
	for _, tt := range []struct {
		name    string
		flagged bool
		edit    func(*botclient.BrainConfig)
		fights  bool
	}{
		{"a flagged player", true, nil, true},
		{"a player with no flag", false, nil, false},
		{"a flagged player, the persona leaving flagged players alone", true, func(c *botclient.BrainConfig) { c.Persona.PvP.FightFlagged = false }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := ppvpConfig()
			if tt.edit != nil {
				tt.edit(&cfg)
			}
			foe := ppvpFoes[0]
			if !tt.flagged {
				foe.PvPFlag = 0
			}
			s := ppvpParty(t, cfg, me(0, 20, 0), 100, foe)
			s.feed(ppvpHit(ppvpFoeA, leaderID, foe.Pos))
			if got := s.rulesFor(10 * time.Second); (got["party fight"] != 0) != tt.fights {
				t.Fatalf("frames %v, want a party fight = %v", got, tt.fights)
			}
		})
	}
}

// Features: partypvp.
//
// A hit on the party counts for the attacker window only: the bot stops
// fighting the enemy that has not hit again within it.
func TestSpecPartyPvPForgetsTheEnemyAfterTheWindow(t *testing.T) {
	s := ppvpParty(t, ppvpConfig(), me(0, 20, 0), 100, ppvpFoes[0])
	s.feed(ppvpHit(ppvpFoeA, leaderID, ppvpFoes[0].Pos))
	if got := s.rulesFor(5 * time.Second); got["party fight"] == 0 {
		t.Fatalf("frames %v within the window, want the party fight", got)
	}
	s.played(10 * time.Second)
	if got := s.rulesFor(10 * time.Second); got["party fight"] != 0 {
		t.Fatalf("frames %v after the window, want no party fight", got)
	}
}
