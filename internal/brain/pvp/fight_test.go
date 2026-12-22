package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// arena is one arena box 2000 to each side of the origin, which the bot
// stands in.
var arena = zones{arenas: []datapack.Zone{box(-2000, 2000, -2000, 2000)}}

// mutualWar is the relation bits of a clan at war with the bot's.
const mutualWar = botwire.RelationMutualWar | botwire.RelationOneSidedWar

// in the duel of the tests: accepted at t0, started five seconds on, the foe's
// window a second after it; the bot may attack from then and the reaction
// delay (at most 600 ms) later.
func (r *rig) duelFighting() time.Time {
	r.t.Helper()
	r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, t0)
	r.feed(botclient.ExDuelReady{}, at(5*time.Second))
	r.feed(botclient.ExDuelStart{}, at(5*time.Second))
	r.feed(botclient.ExDuelUpdateUserInfo{Name: foeName, ObjectID: foeID, HP: 100, MaxHP: 100}, at(6*time.Second))
	return at(7 * time.Second)
}

// TestFightRule: each branch of MayFight's rules (docs/pvp/targets.md): the
// kind it names, or none, for the player or monster id.
func TestFightRule(t *testing.T) {
	flagged := botclient.PvPPolicy{FightFlagged: true}
	tests := []struct {
		name   string
		policy botclient.PvPPolicy
		zones  zones
		hooks  Hooks
		setup  func(r *rig)
		id     int32
		at     time.Duration
		want   FightKind
	}{
		// Rule 0.
		{
			name: "olympiad: the drawn opponent", policy: flagged,
			hooks: Hooks{InOlympiad: func(time.Time) bool { return true }, OlympiadFoe: func(time.Time) int32 { return foeID }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0) }, id: foeID, want: FightOlympiad,
		},
		{
			name: "olympiad: a flagged player that is not the opponent", policy: flagged,
			hooks: Hooks{InOlympiad: func(time.Time) bool { return true }, OlympiadFoe: func(time.Time) int32 { return thirdID }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 1, 0) }, id: foeID, want: FightNone,
		},
		{
			name: "olympiad: a monster", policy: flagged,
			hooks: Hooks{InOlympiad: func(time.Time) bool { return true }, OlympiadFoe: func(time.Time) int32 { return foeID }},
			setup: func(r *rig) { r.mob(mobID, Point{X: 30}) }, id: mobID, want: FightNone,
		},
		{
			name: "olympiad: no opponent drawn", policy: flagged,
			hooks: Hooks{InOlympiad: func(time.Time) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 1, 0) }, id: foeID, want: FightNone,
		},
		// Rule 1.
		{
			name: "duel: the opponent while fighting", policy: flagged,
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0); r.duelFighting() }, id: foeID, at: 7 * time.Second, want: FightDuel,
		},
		{
			name: "duel: the opponent before the reaction delay is over", policy: flagged,
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0); r.duelFighting() }, id: foeID, at: 6*time.Second + 100*time.Millisecond, want: FightNone,
		},
		{
			name: "duel: a flagged player that is not the opponent", policy: flagged,
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 0, 0)
				r.player(thirdID, "third", Point{X: 30}, 1, 0)
				r.duelFighting()
			}, id: thirdID, at: 7 * time.Second, want: FightNone,
		},
		{
			name: "duel: a monster", policy: flagged,
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 0, 0)
				r.mob(mobID, Point{X: 30})
				r.duelFighting()
			}, id: mobID, at: 7 * time.Second, want: FightNone,
		},
		{
			name: "duel: the opponent is a clan mate", policy: flagged,
			setup: func(r *rig) {
				r.w.Clan.ID = 7
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 7, Pos: Point{X: 30}}, t0)
				r.duelFighting()
			}, id: foeID, at: 7 * time.Second, want: FightDuel,
		},
		{
			name: "duel: a foe of the party duel", policy: flagged,
			hooks: Hooks{PartyDuelLive: func(id int32, _ time.Time) bool { return id == thirdID }},
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 0, 0)
				r.player(thirdID, "third", Point{X: 30}, 0, 0)
				r.duelFighting()
			}, id: thirdID, at: 7 * time.Second, want: FightDuel,
		},
		// Monsters and summons.
		{name: "an attackable monster", setup: func(r *rig) { r.mob(mobID, Point{X: 30}) }, id: mobID, want: FightNPC},
		{
			name: "a monster that is not attackable",
			setup: func(r *rig) {
				r.feed(botclient.NPCInfo{ObjectID: mobID, NPCID: 20001, Pos: Point{X: 30}}, t0)
			}, id: mobID, want: FightNone,
		},
		// Rule 2.
		{
			name: "a flagged party member", policy: flagged,
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 1, 0)
				r.w.Party = botclient.Party{LeaderID: foeID, Members: map[int32]*botclient.PartyMate{foeID: {}}}
			}, id: foeID, want: FightNone,
		},
		{
			name: "a flagged channel mate", policy: flagged,
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 1, 0)
				r.w.Channel = botclient.Channel{Open: true, Parties: map[int32]*botclient.ChannelParty{thirdID: {Members: map[int32]bool{foeID: true}}}}
			}, id: foeID, want: FightNone,
		},
		{
			name: "a party member in the bot's arena", policy: flagged, zones: arena,
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 0, 0)
				r.w.Party = botclient.Party{LeaderID: foeID, Members: map[int32]*botclient.PartyMate{foeID: {}}}
			}, id: foeID, want: FightNone,
		},
		// Rule 3.
		{
			name: "a clean player in the bot's arena", zones: arena,
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0) }, id: foeID, want: FightArena,
		},
		{
			name: "a clan mate in the bot's arena", zones: arena,
			setup: func(r *rig) {
				r.w.Clan.ID = 7
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 7, Pos: Point{X: 30}}, t0)
			}, id: foeID, want: FightArena,
		},
		{
			name: "a bot in the bot's arena", zones: arena,
			setup: func(r *rig) { r.player(foeID, "foeBot", Point{X: 30}, 0, 0) }, id: foeID, want: FightArena,
		},
		{
			name: "a player outside the bot's arena", zones: arena,
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 3000}, 0, 0) }, id: foeID, want: FightNone,
		},
		{
			name: "a player in an arena the bot is not in", zones: zones{arenas: []datapack.Zone{box(2500, 4000, -2000, 2000)}},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 3000}, 0, 0) }, id: foeID, want: FightNone,
		},
		// Rule 4.
		{
			name: "a flagged clan mate", policy: flagged,
			setup: func(r *rig) {
				r.w.Clan.ID = 7
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 7, PvPFlag: 1, Pos: Point{X: 30}}, t0)
			}, id: foeID, want: FightNone,
		},
		{
			name: "a flagged ally", policy: flagged,
			setup: func(r *rig) {
				r.w.Self.AllyID = 5
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, AllyID: 5, PvPFlag: 1, Pos: Point{X: 30}}, t0)
			}, id: foeID, want: FightNone,
		},
		{
			name: "a flagged player of another clan", policy: flagged,
			setup: func(r *rig) {
				r.w.Clan.ID = 7
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 8, PvPFlag: 1, Pos: Point{X: 30}}, t0)
			}, id: foeID, want: FightFlagged,
		},
		{
			name: "no clan on either side is no clan mate", policy: flagged,
			setup: func(r *rig) {
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, PvPFlag: 1, Pos: Point{X: 30}}, t0)
			}, id: foeID, want: FightFlagged,
		},
		// Rule 5.
		{
			name: "a flagged bot that has not hit the bot", policy: flagged,
			setup: func(r *rig) { r.player(foeID, "foeBot", Point{X: 30}, 1, 0) }, id: foeID, want: FightNone,
		},
		{
			name: "a flagged bot that hit the bot", policy: flagged,
			setup: func(r *rig) { r.player(foeID, "foeBot", Point{X: 30}, 1, 0); r.hit(foeID, t0) }, id: foeID, want: FightBack,
		},
		// Rule 3b.
		{
			name: "a battlefield foe that hit the bot, with no flag", policy: flagged,
			hooks: Hooks{SameField: func(int32, time.Time) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0); r.hit(foeID, t0) }, id: foeID, want: FightBack,
		},
		{
			name: "a battlefield foe the bot takes part against", policy: flagged,
			hooks: Hooks{SameField: func(int32, time.Time) bool { return true }, SiegeFoe: func(int32, time.Time) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0) }, id: foeID, want: FightSiege,
		},
		{
			name: "a battlefield player the bot does not take part against", policy: flagged,
			hooks: Hooks{SameField: func(int32, time.Time) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0) }, id: foeID, want: FightNone,
		},
		{
			name: "a battlefield ally that hit the bot", policy: flagged,
			hooks: Hooks{SameField: func(int32, time.Time) bool { return true }, SiegeAlly: func(int32) bool { return true }, SiegeFoe: func(int32, time.Time) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0); r.hit(foeID, t0) }, id: foeID, want: FightNone,
		},
		{
			name: "a flagged battlefield ally falls to the flag rule", policy: flagged,
			hooks: Hooks{SameField: func(int32, time.Time) bool { return true }, SiegeAlly: func(int32) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 1, 0) }, id: foeID, want: FightFlagged,
		},
		// Rule 6.
		{
			name: "a flagged player", policy: flagged,
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 1, 0) }, id: foeID, want: FightFlagged,
		},
		{
			name: "a player with karma", policy: flagged,
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 100) }, id: foeID, want: FightFlagged,
		},
		{
			name: "a flagged player that hit the bot", policy: flagged,
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 1, 0); r.hit(foeID, t0) }, id: foeID, want: FightBack,
		},
		{
			name:  "a flagged player with the policy off",
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 1, 0) }, id: foeID, want: FightNone,
		},
		{
			name:  "a clean player that hit the bot",
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0); r.hit(foeID, t0) }, id: foeID, want: FightNone,
		},
		// Rule 6b.
		{
			name: "a war enemy", policy: botclient.PvPPolicy{FightWar: true},
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 0, 0)
				r.feed(botclient.RelationChanged{ObjectID: foeID, Relation: mutualWar}, t0)
			}, id: foeID, want: FightWar,
		},
		{
			name: "a war enemy that hit the bot", policy: botclient.PvPPolicy{FightWar: true},
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 0, 0)
				r.feed(botclient.RelationChanged{ObjectID: foeID, Relation: mutualWar}, t0)
				r.hit(foeID, t0)
			}, id: foeID, want: FightBack,
		},
		{
			name: "a war enemy with War mode off", policy: flagged,
			setup: func(r *rig) {
				r.player(foeID, foeName, Point{X: 30}, 0, 0)
				r.feed(botclient.RelationChanged{ObjectID: foeID, Relation: mutualWar}, t0)
			}, id: foeID, want: FightNone,
		},
		// Rule 7.
		{
			name: "PK mode: the victim", policy: botclient.PvPPolicy{ForceAttack: true},
			hooks: Hooks{PkVictim: func(id int32, _ time.Time) bool { return id == foeID }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0) }, id: foeID, want: FightPK,
		},
		{
			name: "PK mode: a clean attacker of a karma bot within the limits", policy: botclient.PvPPolicy{ForceAttack: true},
			hooks: Hooks{PkAllowed: func(time.Time) bool { return true }},
			setup: func(r *rig) { r.w.Self.Karma = 50; r.player(foeID, foeName, Point{X: 30}, 0, 0); r.hit(foeID, t0) }, id: foeID, want: FightPK,
		},
		{
			name: "PK mode: a clean attacker past the limits", policy: botclient.PvPPolicy{ForceAttack: true},
			hooks: Hooks{PkAllowed: func(time.Time) bool { return false }},
			setup: func(r *rig) { r.w.Self.Karma = 50; r.player(foeID, foeName, Point{X: 30}, 0, 0); r.hit(foeID, t0) }, id: foeID, want: FightNone,
		},
		{
			name: "PK mode: a clean attacker of a bot with no karma", policy: botclient.PvPPolicy{ForceAttack: true},
			hooks: Hooks{PkAllowed: func(time.Time) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0); r.hit(foeID, t0) }, id: foeID, want: FightNone,
		},
		{
			name: "PK mode: a clean player that is nobody's victim", policy: botclient.PvPPolicy{ForceAttack: true},
			hooks: Hooks{PkAllowed: func(time.Time) bool { return true }},
			setup: func(r *rig) { r.w.Self.Karma = 50; r.player(foeID, foeName, Point{X: 30}, 0, 0) }, id: foeID, want: FightNone,
		},
		{
			name: "a victim with PK mode off", policy: flagged,
			hooks: Hooks{PkVictim: func(int32, time.Time) bool { return true }},
			setup: func(r *rig) { r.player(foeID, foeName, Point{X: 30}, 0, 0) }, id: foeID, want: FightNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.policy, tt.zones, tt.hooks)
			tt.setup(r)
			if got := r.kind(tt.id, at(tt.at)); got != tt.want {
				t.Errorf("kind = %q (%d), want %q (%d)", got, got, tt.want, tt.want)
			}
			if got := r.p.Fight(tt.id, r.w.Object(tt.id), at(tt.at)); got != (tt.want != FightNone) {
				t.Errorf("Fight = %v, want %v", got, tt.want != FightNone)
			}
		})
	}
}

// TestFightRecordsTheKind: a player's record keeps the rule that let the bot
// fight it, FightUnfought for an attacker the rules refuse, and a player
// seen and refused with no attack leaves it as it was.
func TestFightRecordsTheKind(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.player(thirdID, "third", Point{X: 30}, 1, 0)
	if r.kind(foeID, t0) != FightNone || r.p.Opponent(foeID).Kind != FightNone {
		t.Errorf("a refused player seen only: record kind %v", r.p.Opponent(foeID).Kind)
	}
	r.hit(foeID, t0)
	if r.kind(foeID, t0) != FightNone || r.p.Opponent(foeID).Kind != FightUnfought {
		t.Errorf("a refused attacker: record kind %v, want unfought", r.p.Opponent(foeID).Kind)
	}
	if r.kind(thirdID, t0) != FightFlagged || r.p.Opponent(thirdID).Kind != FightFlagged {
		t.Errorf("a flagged player: record kind %v", r.p.Opponent(thirdID).Kind)
	}
	r.hit(thirdID, t0)
	if r.kind(thirdID, t0) != FightBack || r.p.Opponent(thirdID).Kind != FightBack {
		t.Errorf("a flagged attacker: record kind %v", r.p.Opponent(thirdID).Kind)
	}
	// Seeing a player is not fighting it: the sighted check names no kind.
	r.player(summonID+1, "fourth", Point{X: 30}, 1, 0)
	if !r.p.SightedFoe(summonID+1, t0) || r.p.Opponent(summonID+1).Kind != FightNone {
		t.Errorf("SightedFoe recorded %v", r.p.Opponent(summonID+1).Kind)
	}
}

// TestFightKindLabels: the metric labels of the kinds are the present
// brain's.
func TestFightKindLabels(t *testing.T) {
	for k, want := range map[FightKind]string{
		FightNone: "", FightNPC: "", FightDuel: "duel", FightBack: "fight_back", FightArena: "arena", FightFlagged: "flagged",
		FightPK: "pk", FightUnfought: "unfought", FightWar: "war", FightOlympiad: "olympiad", FightSiege: "siege",
	} {
		if got := k.String(); got != want {
			t.Errorf("FightKind(%d) = %q, want %q", k, got, want)
		}
	}
}
