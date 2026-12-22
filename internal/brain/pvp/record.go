package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// FightKind is the rule that let the bot fight a player
// (docs/pvp/targets.md "MayFight"), or FightUnfought for an attacker the
// rules refuse. FightNone is no fight; FightNPC a monster's or a summon's,
// which no opponent record holds.
type FightKind uint8

// The fight kinds, in the present brain's order.
const (
	FightNone FightKind = iota
	FightNPC
	FightDuel
	FightBack
	FightArena
	FightFlagged
	FightPK
	FightUnfought
	FightWar
	FightOlympiad
	FightSiege
)

// String is the kind's metric label (docs/pvp/modes.md).
func (k FightKind) String() string {
	switch k {
	case FightDuel:
		return "duel"
	case FightBack:
		return "fight_back"
	case FightArena:
		return "arena"
	case FightFlagged:
		return "flagged"
	case FightPK:
		return "pk"
	case FightUnfought:
		return "unfought"
	case FightWar:
		return "war"
	case FightOlympiad:
		return "olympiad"
	case FightSiege:
		return "siege"
	}
	return ""
}

// CastSeen is a player's last cast: its skill and skill level, its target,
// when its MagicSkillUse arrived and when it lands (the arrival plus its hit
// time).
type CastSeen struct {
	Skill, Level, Target int32
	At, Lands            time.Time
}

// Opponent is what the bot knows of one player in sight for PvP: its
// archetype and class tier (0 base class to 3 third profession), clan and
// alliance, the CharInfo abnormal mask, when its flag was last seen turning
// to 2 (zero while not blinking), its vitals as last reported (HP from a
// selection StatusUpdate or the duel window, CP from CharInfo or the duel
// window) less the damage the bot dealt it since (SystemMessage 35), when
// they were reported, its last cast, and the rule that let the bot fight it.
type Opponent struct {
	Archetype charmodel.Archetype
	// Row is its behavior row by class and weapon, the engage estimate's
	// reference opponent.
	Row            charmodel.Row
	Tier           int
	ClanID, AllyID int32
	Abnormal       int32
	FlagBlinkAt    time.Time
	HP, MaxHP      int32
	CP, MaxCP      int32
	SeenAt         time.Time
	LastCast       CastSeen
	Kind           FightKind
	// RootUntil is when the root the bot landed on it stops holding it
	// (docs/pvp/guards.md "Arena edge"), zero for none; the guards write it.
	RootUntil time.Time
	// HealedAt is when it was last seen healing one of the party's enemies,
	// zero for never: the enemy healer for partypvp.
	HealedAt time.Time
	// fight is the PvP layer's record of the bot's casts on it (layer.go),
	// kept while it is in sight.
	fight layerFight
	// flag is the flag state last seen, what FlagBlinkAt and a change of
	// CharInfo are told from.
	flag uint8
	// Relation is the relation bits of its last RelationChanged.
	Relation int32
	// War is the war mark (docs/pvp/war.md "War mark"): its last
	// RelationChanged held RelationMutualWar, and no war ended (1566, 1567),
	// the bot's clan id did not change and no CharInfo showed it in another
	// clan than WarClan since.
	War bool
	// WarClan is its clan id (from its last CharInfo) when War was set.
	WarClan int32
}

// DuelPhase is where the bot's duel stands.
type DuelPhase uint8

// The duel phases: asked from a challenge until the countdown (1929 or
// 1930), started from ExDuelStart until the opponent's first
// ExDuelUpdateUserInfo, fighting from then, over from the result or a 692
// until ExDuelEnd.
const (
	DuelIdle DuelPhase = iota
	DuelAsked
	DuelCountdown
	DuelStarted
	DuelFighting
	DuelOver
)

// DuelResult is how the bot's last duel ended.
type DuelResult uint8

// The duel results: DuelNoResult until a 1950 or 1952 decides one.
const (
	DuelNoResult DuelResult = iota
	DuelWon
	DuelLost
	DuelTie
)

// Duel is the bot's duel, one-on-one or a party duel (docs/pvp/wire.md
// "World model (X4)", docs/pvp/party.md "Party duels").
type Duel struct {
	Phase DuelPhase
	// Name is the opponent's name (the challenger's, or the accepted one's;
	// in a party duel the other side's leader, unknown to a member that is no
	// leader), Opponent its object id from its first ExDuelUpdateUserInfo; in
	// a party duel the opposing member the bot fights (the duels feature picks
	// it).
	Name     string
	Opponent int32
	// Party marks a party duel. Foes are the other side's members by their
	// duel windows, true once seen defeated (a window at 1 HP, or a 692 on the
	// one the bot fights); Down marks the bot's own defeat (1 HP): a duel
	// never kills, it freezes the loser until its side's end
	// (character_stats.go absorbCPThenReduceHP, network/duel.go
	// refuseFrozenDuellist).
	Party bool
	Foes  map[int32]bool
	Down  bool
	// Since is when the phase began; FightFrom is when the bot may attack: the
	// first ExDuelUpdateUserInfo plus the PvP reaction delay. The server sends
	// it from the opponent's own start step, and the bot's own Duelling state
	// comes in its own step, queued by the same loop (network/duel.go
	// startDuel, prepareToDuel).
	Since, FightFrom time.Time
	// Result is the last duel's, kept after it ends.
	Result DuelResult
	// Challenged marks a challenge the bot sent (asked phase): its decline or
	// refusal holds the bot's own challenges of that player.
	Challenged bool
}

// duelAsk is an open duel challenge: when it came, whether it is a party
// duel's, and when the PvP reaction to it is due (an acceptance waits for it).
type duelAsk struct {
	at, due time.Time
	party   bool
}
