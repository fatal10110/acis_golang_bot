package combat

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

type (
	// Point and Action are botclient's, named here for the signatures.
	Point  = botclient.Point
	Action = botclient.Action
)

// Combat timing (botclient's combat_rules.go: the same numbers, so the same
// rules give the same results). Melee clicks a target once (engaged) and the
// server repeats the swing; a cast waits for its MagicSkillUse, then out its
// hit time, and the skill its reuse from the cast's start.
const (
	// castTimeout is how long a RequestMagicSkillUse waits for the bot's own
	// MagicSkillUse before the bot acts again. The skill stays held as long,
	// so a refused cast is not asked again sooner; a refusal with a reason
	// message ends the wait at once. A cast asked during a swing is deferred
	// and still answered ActionFailed (magic_skill.go
	// handleRequestMagicSkillUse), so ActionFailed does not end the wait.
	castTimeout = 3 * time.Second
	// castStopsFrom is the shortest hit time in the bot's own MagicSkillUse
	// that proves the server stopped it before the cast (cast/request.go
	// stopForCast).
	castStopsFrom = 500 * time.Millisecond
)

// Hooks are what combat reads from features above it (docs/new-brain.md
// section 5, the upward pairs of combat). Each is a fact of the feature that
// owns it, set by the kernel when that feature is on; a nil one is the
// feature off, and its comment gives the answer then.
type Hooks struct {
	// Slot is the bot's party slot (view.Slot): the zero Command for none.
	Slot func() botclient.Command
	// Duel is the duel's state (pvp): none.
	Duel func() facts.Duel
	// OlympiadFoe is the drawn opponent of an Olympiad match, 0 for none
	// (olympiad): none.
	OlympiadFoe func(now time.Time) int32
	// Fight reports whether the bot may fight o at now, MayFight's rules
	// (pvp's fightKind): the monster rules of mayFight, and for a player the
	// party, channel and bot-marker rules and the flagged-player rule. Nil
	// answers by the fallback of mayFightKind, which leaves out the clan mate
	// and ally refusal, the arena rule and a flagged owner's summon: a set
	// without pvp must not run combat's rows against players.
	Fight func(id int32, o *botclient.Object, now time.Time) bool
	// StandIn is whom attacker id is fought as (pvp's standIn: a summon for
	// its owner): id itself.
	StandIn func(id int32, now time.Time) int32
	// MoveOK reports whether a step from from to to keeps off the arena's
	// edge and a duel's forbidden ground (pvp): true.
	MoveOK func(from, to Point, now time.Time) bool
	// CastInRange reports whether a cast of skill reaches id from where the
	// bot stands (pvp): true.
	CastInRange func(id, skill int32, now time.Time) bool
	// StepHeld reports whether the guards hold the bot's step of skill on id
	// (pvp): false.
	StepHeld func(id, skill int32, now time.Time) bool
	// LongCastHeld reports whether the long-cast rule holds the bot's heal of
	// skill (pvp): false.
	LongCastHeld func(skill int32, now time.Time) bool
	// SameArena, SameField and SiegeAlly say where player id stands with the
	// bot's arena and the running battlefield it stands in (arena, siege):
	// false.
	SameArena func(id int32, now time.Time) bool
	SameField func(id int32, now time.Time) bool
	SiegeAlly func(id int32) bool
	// Assist is the creature the bot's leader last attacked while the bot
	// assists one, and who it assists (orders): none, so a step on the
	// leader's target goes on any target.
	Assist func() (assisted, target int32)
	// SelfHealer and BuffsMembers say whether the bot is its party's healer
	// or buffs its members (partypvp, partybuffer): false.
	SelfHealer   func() bool
	BuffsMembers func() bool
	// Spoilable reports whether a Spoil step may cast on monster id, fresh
	// being the target's freshness (spoil): false.
	Spoilable func(id int32, fresh bool) bool
	// Archetype and Peels are the PvP opponent's archetype and whether it
	// attacks the bot's healer or leader (pvp): unknown, false.
	Archetype func(id int32) (charmodel.Archetype, bool)
	Peels     func(id int32, now time.Time) bool

	// What the rows of the second half read (critical, heal, outnumbered,
	// attacked, the fight and the flee). Each is a fact of the feature that
	// owns it, a nil one is that feature off, and the comment gives the answer.

	// Escaping reports whether a Scroll of Escape's recall holds the bot, so
	// no heal or drain and no run goes out meanwhile (supplytrip): false.
	Escaping func(now time.Time) bool
	// PvPFoe reports whether the bot's target is a player it fights, whose
	// flee is the PvP layer's break-off (pvp): false.
	PvPFoe func(now time.Time) bool
	// InOlympiad reports whether an Olympiad match has been called for the
	// bot (olympiad; not OlympiadFoe, the drawn opponent): false.
	InOlympiad func(now time.Time) bool
	// FirstSummon is the summon of player owner that is fought before it, 0
	// for none (pvp): none.
	FirstSummon func(owner int32, now time.Time) int32
	// DefendTarget is the monster to defend a party mate against, 0 for none
	// (party): none.
	DefendTarget func(now time.Time) int32
	// AssistTarget is the creature to assist the leader against, 0 for none
	// (partybuffer): none.
	AssistTarget func(now time.Time) int32
	// LootQueued reports whether a queued item waits for the loot rule (loot):
	// false, so a bot with nothing to fight holds the turn of rule "attacked"
	// as the present row does.
	LootQueued func(now time.Time) bool
	// PartyFoes is the party fight's pick (D71 interface 2, partypvp): none.
	PartyFoes PartyFoes
	// SupportAllowed reports whether the bot may heal or buff member o
	// (object id), the support gate of its duel, arena and PvP policy (pvp):
	// the persona's PvPPolicy.MaySupport. A party skill waits while it refuses
	// a member within partyBuffReach (partySkillHeld), which combat works out.
	SupportAllowed func(id int32, o *botclient.Object, now time.Time) bool
	// PkFightBack starts the PK of a clean attacker the bot fights back at id
	// (pvp): nothing.
	PkFightBack func(id int32, now time.Time)
	// PvPCast is the PvP layer's cast over the rotation against a player
	// (pvp): the rotation's (RotationCast).
	PvPCast func(id int32, rot []botclient.Step, underReserve bool, now time.Time) (Action, bool)
	// SelectPending reports whether a select on id is still unanswered while
	// the guards hold a swing at it (pvp): false.
	SelectPending func(id int32, now time.Time) bool
	// PoleHeld, PoleReposition and SwingHeld are the guards of a swing (pvp):
	// a pole swing that would reach a bystander is held and repositions the
	// bot, and no swing the flag guard, the arena edge or the duel follow
	// holds goes out: false, nothing, false.
	PoleHeld       func(id int32, now time.Time) bool
	PoleReposition func(id int32, now time.Time) Action
	SwingHeld      func(id int32, now time.Time) bool
	// MeleeInRange reports whether the bot's swing reaches id from where it
	// stands (pvp): false. It is read only while Ultimate Defense holds the
	// bot (a pvp cast), where false holds the swing, as the present rule's
	// "a move would only idle the bot".
	MeleeInRange func(id int32, now time.Time) bool
	// ServitorOrder is the order that sends the servitor onto target id, and
	// ServitorLeading whether the servitor takes the monster's hate first
	// (servitor): no order, no wait. ServitorStop is the order that recalls
	// the servitor from the target it holds (servitor): none. The servitor's
	// state builds the frame, so each answers with the action.
	ServitorOrder   func(id int32, now time.Time) (Action, bool)
	ServitorLeading func(id int32, now time.Time) bool
	ServitorStop    func(now time.Time) (Action, bool)
	// RestWithheld reports whether the party's gap holds off an MP rest the
	// bot would take (rest): false.
	RestWithheld func(now time.Time) bool
	// KarmaLine is the karma margin of a flee heading (pvp): enters none.
	KarmaLine facts.KarmaLine
}

// PartyFoes is the one D71 interface combat declares (docs/new-brain.md "The
// D71 interfaces", 2): partypvp implements it, the kernel wires it. A nil one
// is partypvp off.
type PartyFoes interface {
	// PartyFoe is the enemy the party fight picks for the bot, 0 for none.
	PartyFoe(now time.Time) int32
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Travel is the travel map, nil for none.
	Travel *botclient.TravelMap
	// Markers are the names the bot's kind marks its own with: a player so
	// marked is fought only once it hit the bot first.
	Markers botnames.Markers
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Walker is the walker the kernel built for the brain.
	Walker *walk.Walker
	// Stand is the brain's one sit/stand toggle, shared with every feature
	// that stands the bot up.
	Stand *kit.SitStand
	// Rand is the brain's random source, owned by its goroutine: the side
	// step, the disengage and the flee heading draw from it. Nil is a source
	// of its own.
	Rand  *rand.Rand
	Hooks Hooks
}

// Combat is the engagement and casting state of one bot.
type Combat struct {
	w       *botclient.World
	p       *botclient.Persona
	travel  *botclient.TravelMap
	markers botnames.Markers
	build   func() facts.Build
	walker  *walk.Walker
	stand   *kit.SitStand
	hooks   Hooks

	// engage is the stand point the fight walks to (engage.go); unseen the
	// cast the server refused for sight (sight.go).
	engage engageState
	unseen unseenState
	// engaged is the target the bot already attacked; it is not clicked
	// again until a refusal (ActionFailed), a move or a sit/stand toggle
	// drops the attack, or the target or combat changes.
	engaged int32
	// opened is the last target an attack of the bot went out on: a melee
	// click or an attack step's cast (Action.Opens). An Opener step casts
	// only on another.
	opened int32
	// castAt is the cast asked for and not yet answered by the bot's own
	// MagicSkillUse, zero for none (castTimeout bounds the wait); castSkill
	// is its skill, castObject its target.
	castAt     time.Time
	castSkill  int32
	castObject int32
	// once is the Once steps' record: the skills the server took a cast of on
	// the bot's target.
	once onceRecord
	// side is a step cast on another attacker than the fight's whose select
	// went out and whose cast is due once it is the bot's target; sided is
	// the last attacker one went to.
	side  sideCast
	sided int32
	// order is the attack order chosen against the bot's monster (order.go).
	order attackOrder
	// toggled is when a cast of each toggle skill last went out.
	toggled kit.SkillToggles
	// progressAt is the last sign an attack is getting somewhere: an attempt
	// sent, a swing or cast of the bot's own. Engaged and still past
	// stuckAfter, the bot side steps.
	progressAt time.Time
	// tries counts attacks and casts sent per target since one of the bot's
	// own swings or casts last landed on it; blacklist holds the targets
	// given up on until a time (Persona.BlacklistAfter).
	tries     map[int32]int
	blacklist kit.Holds[int32]
	// reported is the bot's modeled profile, for the finisher.
	reported botclient.Reported
	// rng is the random source (Deps.Rand).
	rng *rand.Rand
	// fleeing is the run away from an attacker under way (flee.go).
	fleeing fleeRun
	// usedAt is when the bot last sent a UseItem of each item template
	// (ItemSent): the potions' reuse reads it.
	usedAt map[int32]time.Time
}

// New is the combat of the bot in d.World.
func New(d Deps) *Combat {
	if d.Rand == nil {
		d.Rand = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	return &Combat{
		rng: d.Rand, usedAt: make(map[int32]time.Time),
		w: d.World, p: d.Persona, travel: d.Travel, markers: d.Markers, build: d.Build, walker: d.Walker,
		stand: d.Stand, hooks: d.Hooks, tries: make(map[int32]int), blacklist: make(kit.Holds[int32]),
	}
}

// Hooks are the facts of the features above, which each of them sets for its
// own fields when the kernel wires it (the layer order has combat built
// first). nil on a feature that is off: its callers check.
func (c *Combat) Hooks() *Hooks {
	if c == nil {
		return nil
	}
	return &c.hooks
}

// selectAction clicks id to select it.
func selectAction(id int32, from Point) Action {
	var a Action
	a.SetKind(botclient.ActSelect)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// moveAction is one MoveBackwardToLocation from from to to.
func moveAction(to, from Point) Action {
	var a Action
	a.SetKind(botclient.ActMove)
	a.SetPayload(botwire.EncodeMoveBackwardToLocation(to, from))
	return a
}

// castAction is the cast of skill on id; opens marks an attack step's.
func castAction(skill, id int32, forced, opens bool) Action {
	var a Action
	a.SetKind(botclient.ActCast)
	a.SetPayload(botwire.EncodeRequestMagicSkillUse(skill, forced))
	a.SetObject(id)
	a.SetSkill(skill)
	a.SetOpens(opens)
	return a
}

// kitOf is the class kit of the build the kernel published.
func (c *Combat) kitOf() botclient.ClassKit {
	if c.build == nil {
		return botclient.ClassKit{}
	}
	return c.build().Kit
}

func (c *Combat) thresholds() botclient.Thresholds {
	if c.build == nil {
		return botclient.Thresholds{}
	}
	return c.build().Thresholds
}

func (c *Combat) slot() botclient.Command {
	if c.hooks.Slot == nil {
		return botclient.Command{}
	}
	return c.hooks.Slot()
}

func (c *Combat) duel() facts.Duel {
	if c.hooks.Duel == nil {
		return facts.Duel{}
	}
	return c.hooks.Duel()
}

func (c *Combat) moveOK(from, to Point, now time.Time) bool {
	return c.hooks.MoveOK == nil || c.hooks.MoveOK(from, to, now)
}

func (c *Combat) castInRange(id, skill int32, now time.Time) bool {
	return c.hooks.CastInRange == nil || c.hooks.CastInRange(id, skill, now)
}

func (c *Combat) stepHeld(id, skill int32, now time.Time) bool {
	return c.hooks.StepHeld != nil && c.hooks.StepHeld(id, skill, now)
}

func (c *Combat) longCastHeld(skill int32, now time.Time) bool {
	return c.hooks.LongCastHeld != nil && c.hooks.LongCastHeld(skill, now)
}

func (c *Combat) standIn(id int32, now time.Time) int32 {
	if c.hooks.StandIn == nil {
		return id
	}
	return c.hooks.StandIn(id, now)
}

func (c *Combat) olympiadFoe(now time.Time) int32 {
	if c.hooks.OlympiadFoe == nil {
		return 0
	}
	return c.hooks.OlympiadFoe(now)
}

func (c *Combat) immobile(now time.Time) bool { return view.Immobile(c.w, now) }

// CastPending reports whether a cast asked for is still waiting for its
// MagicSkillUse at now. Off: no cast waits.
func (c *Combat) CastPending(now time.Time) bool {
	return c != nil && !c.castAt.IsZero() && now.Sub(c.castAt) < castTimeout
}

// LastCast is the skill and target of the cast asked for last, and when it
// went out (zero once its MagicSkillUse answered it or a refusal ended it).
// Off: none.
func (c *Combat) LastCast() (skill, object int32, at time.Time) {
	if c == nil {
		return 0, 0, time.Time{}
	}
	return c.castSkill, c.castObject, c.castAt
}

// KnowsAttackSkill reports whether the character knows one of its rotation's
// skills as an active skill. Off: no.
func (c *Combat) KnowsAttackSkill() bool {
	if c == nil {
		return false
	}
	for _, st := range c.kitOf().Rotation {
		if s, ok := c.w.Skills[st.Skill]; ok && !s.Passive {
			return true
		}
	}
	return false
}

// Blacklisted reports whether id is given up on at now. Off: no.
func (c *Combat) Blacklisted(id int32, now time.Time) bool {
	return c != nil && c.blacklist.Held(id, now)
}

// MayFight reports whether the bot may attack id at now: in sight, alive,
// allowed by MayFight's rules and not blacklisted. Off: no.
func (c *Combat) MayFight(id int32, now time.Time) bool {
	if c == nil {
		return false
	}
	o := c.w.Object(id)
	return o != nil && !o.Dead && c.mayFightKind(id, o, now) && !c.blacklist.Held(id, now)
}

// MayFightKind reports whether MayFight's rules let the bot fight o (object
// id) at now, apart from its being alive and not blacklisted: pvp's fact when
// pvp is on (which records the rule on the opponent), else the fallback. The
// loot's record of a blow reads it. Off: no.
func (c *Combat) MayFightKind(id int32, o *botclient.Object, now time.Time) bool {
	return c != nil && o != nil && c.mayFightKind(id, o, now)
}

// Unfought is the hardest hitter among the live creatures attacking the bot at
// now that it blacklisted, or 0 when there is none (unfought): the loot rule
// waits while one is. Off: 0.
func (c *Combat) Unfought(now time.Time) int32 {
	if c == nil {
		return 0
	}
	return c.unfought(now)
}

// mayFightKind is MayFight's rules for o (docs/pvp/targets.md): pvp's fact
// when it is on, else a fallback that is only the subset of the present
// fightRule a bot with FightFlagged alone needs: a monster that is
// attackable, and a player only when neither a party member nor a channel
// mate, not marked as a bot unless it hit the bot, and flagged (the persona's
// FightFlagged). It leaves out what the present rule adds with pvp's modes
// on: a clan mate or ally is not refused (rule 4: Object carries no clan
// ids), a player of the bot's arena is not fought for being in it (rule 3,
// Hooks.SameArena), and a flagged owner's summon is never fought (maySummon).
// A set that names combat must name pvp for any hunter that meets players;
// combat's rows must not run against players without pvp's Fight.
func (c *Combat) mayFightKind(id int32, o *botclient.Object, now time.Time) bool {
	if c.hooks.Fight != nil {
		return c.hooks.Fight(id, o, now)
	}
	if o.Kind == botclient.KindNPC {
		return !o.Summon && o.Attackable
	}
	if o.Kind != botclient.KindPlayer || view.PartyMate(c.w, id) || c.w.Channel.Mate(id) {
		return false
	}
	attacking := c.w.Attacking(id, now)
	if c.markers.Marks(o.Name) && !attacking {
		return false
	}
	return c.p.PvP.FightFlagged && botclient.Flagged(o)
}

// Attackers are the bot's attackers it may fight at now, the hardest hitter
// first (damageOf), each as the one it is fought as (standIn). Off: none.
func (c *Combat) Attackers(now time.Time) []int32 {
	if c == nil {
		return nil
	}
	var ids []int32
	for id := range c.w.Attackers {
		if !c.w.Attacking(id, now) {
			continue
		}
		if id = c.standIn(id, now); !c.MayFight(id, now) {
			continue
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(x, y int32) int {
		return cmp.Or(cmp.Compare(c.damageOf(y, now), c.damageOf(x, now)), cmp.Compare(x, y))
	})
	return ids
}

// damageOf is the damage attacker id's streak dealt the bot at now, with that
// of the summon or owner it stands in for (standIn).
func (c *Combat) damageOf(id int32, now time.Time) int64 {
	var d int64
	for k, a := range c.w.Attackers {
		if k == id || c.w.Attacking(k, now) && c.standIn(k, now) == id {
			d += a.Damage
		}
	}
	return d
}

// exhausted reports whether id used up its BlacklistAfter attempts with no
// swing or cast landing, and blacklists it for BlacklistFor if so.
func (c *Combat) exhausted(id int32, now time.Time) bool {
	n := c.p.BlacklistAfter
	if n <= 0 || c.tries[id] < n {
		return false
	}
	c.blacklist.Prune(now)
	c.blacklist.Set(id, now.Add(c.p.BlacklistFor))
	delete(c.tries, id)
	return true
}

// attempt records an attack or a cast on id sent at now.
func (c *Combat) attempt(id int32, now time.Time) {
	c.tries[id]++
	c.progressAt = now
}

// landed records a swing or a cast of the bot's own on id at now: the target
// is reachable, its attempts start over.
func (c *Combat) landed(id int32, now time.Time) {
	delete(c.tries, id)
	c.progressAt = now
}

// forced reports whether attacking id at now takes a forced attack: a player
// not attackable without force (character_social.go SocialWithoutForce), so
// not its duel or Olympiad opponent while fighting, not one in its arena or
// in the running battlefield it stands in but of its own side, and neither
// flagged nor with karma. A summon never is.
func (c *Combat) forced(id int32, now time.Time) bool {
	o := c.w.Object(id)
	if o == nil || o.Kind != botclient.KindPlayer || id == c.duel().Foe || id == c.olympiadFoe(now) || botclient.Flagged(o) {
		return false
	}
	if c.hooks.SameArena != nil && c.hooks.SameArena(id, now) {
		return false
	}
	return c.hooks.SameField == nil || !c.hooks.SameField(id, now) || c.hooks.SiegeAlly != nil && c.hooks.SiegeAlly(id)
}

// orStay is step, or a move to where the bot stands when step sends nothing.
// That move goes nowhere, so it cannot leave the floor, yet it replaces the
// attack intention like any walk (the server's movement.go startLiveMove
// replaces the intention before it simulates the walk).
func (c *Combat) orStay(step Action, now time.Time) Action {
	if step.Kind() == botclient.ActMove {
		return step
	}
	return moveAction(c.walker.Standing(now), c.w.Self.Position(now))
}

// castReady reports whether the bot may cast skill at now: the skill is ready
// (World.SkillReady) and the bot carries its reagent. Every cast the brain
// decides on reads it.
func (c *Combat) castReady(skill int32, now time.Time) bool {
	return c.w.SkillReady(skill, now) && c.affords(skill)
}

// affords reports whether the bot carries what a cast of skill consumes,
// every stack counted: the server refuses the cast of a caster carrying fewer
// with SystemMessage 113 (network/magic_skill.go, ErrNotEnoughItems), so the
// bot never asks for it.
func (c *Combat) affords(skill int32) bool {
	sk, ok := c.w.Skills[skill]
	if !ok {
		return true
	}
	r := c.travel.ReagentOf(skill, sk.Level)
	return r.Count() == 0 || view.Carried(c.w, r.Item()) >= r.Count()
}

// Affords is affords for the features above (the cubic summon's reagent). Off:
// false, as CastReady: no cast goes.
func (c *Combat) Affords(skill int32) bool { return c != nil && c.affords(skill) }

// CastReady is castReady for the features above. Off: no cast goes.
func (c *Combat) CastReady(skill int32, now time.Time) bool {
	return c != nil && c.castReady(skill, now)
}
