package rest

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// hold is the resources a rest is held for, a set of holdHP and holdMP. 0 is
// both: the hold of a rest set outside the rule (the crafter's short MP).
type hold uint8

const (
	holdHP hold = 1 << iota
	holdMP
	// holdKept marks a rest set outside the rule: the leader standing ends
	// none.
	holdKept
	// holdLeft is a rest the member left to stand with its leader: only HP
	// under its sit level holds it from here.
	holdLeft
)

// Hooks are what rest reads from features above it (docs/new-brain.md section
// 5, the upward pairs of rest). Each is a fact of the feature that owns it,
// set by the kernel when that feature is on, and read when it is called, not
// when rest is wired: a feature above rest is wired after it. A nil one is the
// feature off, and its comment gives the answer then.
type Hooks struct {
	// Slot is the bot's party slot (view.Slot): the zero Command for none.
	Slot func() botclient.Command
	// BuffsMembers reports whether the bot's kit puts a buff on other members
	// (partybuffer): false, so no rest stands on the next rebuff.
	BuffsMembers func() bool
	// RebuffCost is the MP one round of the buffs kit costs at now, ok false
	// for a round that cannot be priced (partybuffer): 0, false, the build's
	// stand level.
	RebuffCost func(kit []botclient.Buff, now time.Time) (mp int, ok bool)
	// LeaderEngaged reports whether the leader of the bot's bot party attacked
	// or cast at a creature the bot may fight within the attacker window of
	// now: the assist plan the party's leaderHit keeps (party, partybuffer's
	// assist). A commander's hit, a player's party and assist off are no
	// engage. false: a member stands only once it recovered.
	LeaderEngaged func(now time.Time) bool
	// FarmSpell reports whether a rotating town bot is in its farming spell
	// (townhops' townRota.farm): false, the town spell the rotation starts
	// with.
	FarmSpell func() bool
	// InWater reports whether the bot stands in water (walker's InWater):
	// false.
	InWater func(now time.Time) bool
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the spot
	// registry and the travel map.
	Cfg *botclient.BrainConfig
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Stand is the brain's one sit/stand toggle, shared with every feature
	// that stands the bot up.
	Stand *kit.SitStand
	// Combat sits the bot with its toggles off and Relax first; nil is combat
	// off, a plain sit.
	Combat *combat.Combat
	// Spots is the spot the bot holds, which a rest on need is judged by; nil
	// is spots off, no spot held.
	Spots *spots.Spots
	Hooks Hooks
}

// Rest is the rest state of one bot: whether it sits for a rest, what the rest
// holds it for, the MP level it stands at and what it last decided by.
type Rest struct {
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	build  func() facts.Build
	stand  *kit.SitStand
	combat *combat.Combat
	spots  *spots.Spots
	hooks  Hooks

	// held finds the fight a rest is judged by (heldFight) and pack judges it
	// (charmodel.PackFight): fields so a test judges a fixed input.
	held func(bd *facts.Build, now time.Time) (charmodel.FightInput, bool)
	pack func(charmodel.FightInput) (charmodel.Fight, bool)

	// resting is set while a rest is under way; holds what it is held for.
	resting bool
	holds   hold
	// standMP is the MP percent the rest under way stands at, 0 for the
	// build's level (restLevels).
	standMP int
	// why is the cause of the last decision.
	why why
	// stoodWithLeader is when a member of a bot party last stood with its
	// leader: it takes no MP rest for the gap after.
	stoodWithLeader time.Time
}

// New is the rest of the bot in d.World.
func New(d Deps) *Rest {
	r := &Rest{
		w: d.World, p: d.Persona, cfg: d.Cfg, build: d.Build, stand: d.Stand, combat: d.Combat, spots: d.Spots,
		hooks: d.Hooks, pack: charmodel.PackFight,
	}
	r.held = r.heldFight
	return r
}

// Hooks are the facts of the features above, which each of them sets for its
// own fields when the kernel wires it. nil on a nil receiver, the feature off,
// where there is nothing to set.
func (r *Rest) Hooks() *Hooks {
	if r == nil {
		return nil
	}
	return &r.hooks
}

// Resting reports whether a rest is under way, one of the rule's own or one
// another rule set (Keep). Off: false.
func (r *Rest) Resting() bool { return r != nil && r.resting }

// Keep starts a rest another rule sets (the crafter's short MP): the rule only
// keeps it, at the build's levels and with no hold of its own, and the leader
// standing ends none. Off: nothing.
func (r *Rest) Keep() {
	if r != nil {
		r.resting = true
	}
}

// Withheld reports whether the gap holds off an MP rest the bot would take: it
// is in the gap with MP under its sit level. It then fights as one under the
// reserve and casts nothing of its own accord, as it would sitting: no rebuff,
// summon or pull, and no skill at a monster unless one attacks it. Off: false.
func (r *Rest) Withheld(now time.Time) bool {
	if r == nil || !r.inRestGap(now) {
		return false
	}
	bd := r.built()
	sit, _ := r.levels(&bd, now, false)
	return below(r.w.Self.MP, r.w.Self.MaxMP, sit)
}

// Cause is the name of the cause of the last decision of Rule
// (RestCauseNames), the one the dashboard counts it by. Off: "".
func (r *Rest) Cause() string {
	if r == nil {
		return ""
	}
	return r.why.String()
}

// built is the build fact; the zero Build without one.
func (r *Rest) built() facts.Build {
	if r.build == nil {
		return facts.Build{}
	}
	return r.build()
}

// slot is the bot's party slot (view.Slot): the zero Command for none.
func (r *Rest) slot() botclient.Command {
	if r.hooks.Slot == nil {
		return botclient.Command{}
	}
	return r.hooks.Slot()
}

// inBotParty reports whether the bot is in its own bot party.
func (r *Rest) inBotParty() bool { return view.InBotParty(r.w, r.slot()) }

// toggle is the sit/stand toggle, or nothing while an earlier toggle waits for
// the server's ChangeWaitType.
func (r *Rest) toggle(now time.Time) Action {
	if r.stand == nil {
		return Action{}
	}
	return r.stand.Action(now)
}

// sitDown sits the bot to rest at now: with combat its combat toggles off
// first (the server refuses a toggle while seated, SystemMessage 31), then
// Relax, else a plain sit; nothing while a cast is in flight. A persona that
// names no combat sits with the plain toggle.
func (r *Rest) sitDown(now time.Time) Action {
	if r.combat != nil {
		return r.combat.SitDown(now)
	}
	if r.w.Self.Casting(now) {
		return Action{}
	}
	return r.toggle(now)
}

// Rule is rule "rest": out of combat with HP or MP low, sit until the
// resources it sat for recover, then stand, by the build's thresholds (#976):
// HP under SitHP holds the seat to StandHP, MP under its sit level to StandMP;
// a resource above its sit level holds nothing. It sits with Relax where the
// kit has it, its combat toggles off first (sitDown). A bot that knows one of
// its rotation's skills also sits under MPReserve: there fight casts no
// attack, and the next pull would be all melee. A member of a bot party whose
// leader engages (LeaderEngaged) stands before it recovered, once HP and MP
// are above their sit levels. A persona with RestOnNeed stands from an MP rest
// it started itself at the MP its next kills take (levels), a buffer with
// RestForRebuff at the MP its next rebuff takes. One with RestPlainHit that
// wins with the plain hit sits for no MP of its own (winsByPlainHit): it
// starts no MP rest, and MP joins no rest it sits for HP alone. RestWithParty
// removes holds in a bot party (rest_party.go): its leader takes no MP rest
// while the party is healthy (partyCarries), and a member sitting with its HP
// and MP above their sit levels stands once its leader is seen standing, then
// takes no MP rest for restGap. Every decision it matches has a cause (Cause).
// A bot in water takes no rest and stands up from one: its breath runs out and
// it drowns faster than it recovers, so a rest held it there all night, below
// the rows that swim it out (#1678). Off: no match.
func (r *Rest) Rule(now time.Time) (Action, bool) {
	if r == nil {
		return Action{}, false
	}
	s, bd := &r.w.Self, r.built()
	p := bd.Thresholds
	if s.InCombat {
		return Action{}, false
	}
	if r.hooks.InWater != nil && r.hooks.InWater(now) {
		r.resting, r.holds, r.standMP = false, 0, 0
		if s.Sitting {
			r.why = whyStand
			return r.toggle(now), true
		}
		return Action{}, false
	}
	sitMP, standMP := r.levels(&bd, now, false)
	lowHP, lowMP := below(s.HP, s.MaxHP, p.SitHP), below(s.MP, s.MaxMP, sitMP)
	// The leader standing is no reason to stand with MP this low, whether or
	// not it holds a rest below.
	underSitMP := lowMP
	// Judged only where low MP would start a rest or join one for HP: a rest
	// for MP, or one another rule started (holds 0), keeps its MP.
	if lowMP && (!r.resting || r.holds == holdHP) && (r.winsByPlainHit(&bd, now) || r.partyCarries(&bd, now)) {
		lowMP = false
	}
	// A rest set outside the rule keeps its MP through the gap too.
	if lowMP && (!r.resting || r.holds != 0 && r.holds&holdKept == 0) && r.inRestGap(now) {
		lowMP = false
	}
	if r.resting {
		c := r.holds
		if c == 0 {
			c = holdHP | holdMP | holdKept
		}
		if lowHP {
			c |= holdHP
		}
		if lowMP {
			c |= holdMP
		}
		r.holds = c
		held := c&holdHP != 0 && below(s.HP, s.MaxHP, p.StandHP) ||
			c&holdMP != 0 && below(s.MP, s.MaxMP, standMP)
		stay := held && (lowHP || lowMP || !r.leaderEngaged(now))
		if stay && !lowHP && !underSitMP && c&holdKept == 0 && r.leaderStands() {
			r.holds, r.stoodWithLeader, stay = holdLeft, now, false
		}
		if stay {
			r.why = r.heldWhy(c, lowHP, lowMP)
			if !s.Sitting && !s.Moving(now) {
				return r.sitDown(now), true
			}
			return Action{}, true
		}
		if s.Sitting {
			r.why = whyStand
			return r.toggle(now), true
		}
		r.resting, r.holds, r.standMP = false, 0, 0
		return Action{}, false
	}
	if !lowHP && !lowMP {
		return Action{}, false
	}
	// Priced once a rest, also one for HP, which MP may join later.
	_, r.standMP = r.levels(&bd, now, true)
	r.resting, r.holds = true, 0
	if lowHP {
		r.holds |= holdHP
	}
	if lowMP {
		r.holds |= holdMP
	}
	r.why = whyMP
	if lowHP {
		r.why = whyHP
	}
	if s.Sitting || s.Moving(now) {
		return Action{}, true
	}
	return r.sitDown(now), true
}

// leaderEngaged reports whether the leader of the bot's bot party engaged a
// creature the bot may fight: the hook's.
func (r *Rest) leaderEngaged(now time.Time) bool {
	return r.hooks.LeaderEngaged != nil && r.hooks.LeaderEngaged(now)
}

// below reports whether cur is under pct percent of maxV; never for an
// unknown maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}
