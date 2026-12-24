package pvp

import (
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// Point, Action and the event types are botclient's, as in the other
// packages.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// Hooks are what pvp reads from the features above it and from the modes, and
// what its own thirds set for each other. Each is a
// fact or a call of the feature that owns it, set by that feature's entry when
// the kernel wires it (the layer order has pvp built before them); a nil one
// is that feature off, and its comment gives the answer then. The fight rule
// and the world model call them at the point the present brain calls the
// function the field replaces, so the order of the writes is the present
// brain's.
type Hooks struct {
	// Olympiad (olympiad). InOlympiad reports whether a match has been called
	// for the bot, OlympiadFoe is the drawn opponent while it fights, 0 for
	// none: false, none. Rule 0 of the fight rule.
	InOlympiad  func(now time.Time) bool
	OlympiadFoe func(now time.Time) int32

	// PartyDuelLive reports whether player id is a foe of the bot's party duel
	// that is still on its feet at now (duels): false. Rule 1.
	PartyDuelLive func(id int32, now time.Time) bool

	// SameField, SiegeAlly and SiegeFoe say where player id stands with the
	// running battlefield the bot stands in, whether it is of the bot's side
	// (or shows Ally) and whether it is a foe the bot takes part against
	// (siege): false. Rule 3b. CombatZone is the system message that the bot
	// entered or left a combat zone (siege): none.
	SameField  func(id int32, now time.Time) bool
	SiegeAlly  func(id int32) bool
	SiegeFoe   func(id int32, now time.Time) bool
	CombatZone func(entered bool, now time.Time)

	// DuelRefused is the refusal or decline of the bot's own challenge to
	// player name (playerhunting: the process-wide holds are pvp's own, the
	// bot's find state is its): none. UnableToDuel is the server's "unable to
	// request a duel" (playerhunting): none. WhisperDropped is the bot's
	// auto-attack start, which drops a whispered duel waiting for its
	// reaction (playerhunting): none.
	DuelRefused    func(name string, now time.Time)
	UnableToDuel   func(now time.Time)
	WhisperDropped func()

	// PartyStrike records attacker's hit or offensive cast on target at now,
	// and reports whether it was a party hit on a member other than the bot
	// (partypvp): false. HealSeen marks the enemy healer from a cast of caster
	// on targets and reports whether it did (partypvp): false.
	PartyStrike func(attacker, target int32, now time.Time) bool
	HealSeen    func(caster, skill, level int32, targets []int32, now time.Time) bool

	// BuffedAt is when the bot last cast skill on target (partybuffer, the
	// record support.go keeps): never, so only the stack rule limits a
	// sighted buff.
	BuffedAt func(target, skill int32) time.Time

	// The guards, the break-off and the karma (the second third of pvp), which
	// Wire sets from the package's own methods. PkVictim and PkAllowed are PK mode's victim and its limits (rule 7):
	// false. SummonPays reports whether killing summon id before its owner
	// pays off, FirstSummon is the summon of player owner fought before it, 0
	// for none: false, none. PetHealSeen records a summon healing its owner:
	// none.
	PkVictim    func(id int32, now time.Time) bool
	PkAllowed   func(now time.Time) bool
	SummonPays  func(id, owner int32, now time.Time) bool
	FirstSummon func(owner int32, now time.Time) int32
	PetHealSeen func(e botclient.MagicSkillUse, now time.Time)
	// RootCast keeps the bot's own cast e, its target fixed to the player it
	// was cast at, as the root's landing a later CharInfo confirms; RootSeen
	// keeps r's root from player id's CharInfo abnormal mask (r still holds
	// the mask before it); RootResisted ends the root a 139 says did not land
	// (guards): none.
	RootCast     func(e botclient.MagicSkillUse, now time.Time)
	RootSeen     func(id int32, r *Opponent, abnormal int32, now time.Time)
	RootResisted func()
	// GuardClicked is the object the bot last clicked while a guard held a
	// frozen duellist (guards): 0. InterruptEnded ends the interrupt of r a
	// cancel of its cast answers and DuelDecided counts a duel's result
	// (counters): none.
	GuardClicked   func() int32
	InterruptEnded func(r *Opponent, now time.Time)
	DuelDecided    func(r DuelResult)
	// DamageHeld reports whether the flag guard or the arena edge holds the
	// bot's damage step of skill on id at now (guards): false.
	DamageHeld func(id, skill int32, now time.Time) bool

	// The siege, the arena trip, the party fight, the spots and the duel ground
	// the second third reads. FieldHolds reports whether pos lies in the
	// running battlefield the bot stands in (siege): false. FieldSeen reports
	// whether pos lies in a siege zone of a siege the bot saw run, wherever the
	// bot stands (the siege; the duel ground forbids it): false. SiegeDied keeps the
	// bot's death for the siege and ArenaDied for its arena trip, which
	// ArenaActive says is under way and ArenaEnd ends (the arena trip): nothing,
	// no trip. PartyFight reports whether the bot is in a party and not in a
	// duel, PartySleep is the side sleep of a party fight (the sleep a party
	// never casts on the bot's own target) and Sleeps whether skill is a sleep
	// (partypvp): false, none, false. KarmaLifted is the spots' side of a karma
	// back to 0: the spots the walk failed under karma are avoided no longer
	// (spots). DuelGroundStop reports whether the bot must drop its intention
	// on duel opponent id, whose intention the guards keep, for the duel's
	// ground (the last third, ground.go): false.
	FieldHolds     func(pos Point, now time.Time) bool
	FieldSeen      func(pos Point, now time.Time) bool
	SiegeDied      func()
	ArenaActive    func() bool
	ArenaEnd       func(now time.Time)
	ArenaDied      func()
	PartyFight     func(now time.Time) bool
	PartySleep     func(id int32, rot []botclient.Step, underReserve bool, now time.Time) (Action, bool)
	Sleeps         func(skill int32) bool
	KarmaLifted    func(spots []int)
	DuelGroundStop func(id int32, intent bool, now time.Time) bool

	// The gear and the duel ground (the last third of pvp, which Wire sets from
	// the package's own methods). DuelGround reports whether a step from from to
	// to keeps off a duel's forbidden ground and clear of aggressive monsters
	// (outside a duel always): true. DuelHeld reports whether the server's follow
	// toward duel opponent id would walk the bot onto forbidden ground: false.
	// GearSeen keeps the opponent's class row for the gear scores, and Event runs
	// first on every event the world model keeps (gear): none.
	DuelGround func(from, to Point, now time.Time) bool
	DuelHeld   func(id int32, now time.Time) bool
	GearSeen   func(e botclient.CharInfo, row charmodel.Row, now time.Time)
	Event      func(ev botclient.Event, now time.Time)

	// What partypvp keeps per object in sight: Forget drops what it holds of
	// object id (it left sight), ForgetPet what it holds of summon id (it is a
	// non-summon now), ForgetAll everything (the bot's own warp behind a loading
	// screen): none.
	Forget    func(id int32)
	ForgetPet func(id int32)
	ForgetAll func()
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map, the names the bot's
	// kind marks its own with, the reaction delay and the process-wide
	// challenge holds.
	Cfg *botclient.BrainConfig
	// Combat is the combat of the brain, which pvp's fight rule is the
	// fact of.
	Combat *combat.Combat
	// Walker is the walker of the brain, which PoleReposition reads.
	Walker *walk.Walker
	// Rand is the brain's random source, owned by its goroutine: the
	// reaction delay draws from it. Nil is a source of its own.
	Rand *rand.Rand
	// Build is the kernel's build fact, which the cast order reads the PvP row
	// and the spot margin of; nil is the empty build.
	Build func() facts.Build
	// Metrics counts the fights, the deaths, the duels and the interrupts; nil
	// counts none. Duels and SetDuels read and write the run's duel tally the
	// bot's panel link keeps; nil keeps none.
	Metrics  *botmetrics.Bot
	Duels    func() botclient.DuelTally
	SetDuels func(botclient.DuelTally)
	// WakeBy brings the next decision forward to a time (the guard's stop waits
	// for the cast that lands); EnteredDie reports whether the Die being handled
	// is the bot's own as it entered the world dead. Nil: no wake, never.
	WakeBy     func(t time.Time)
	EnteredDie func() bool
	// Meter is the supply meter, which the CP stock reads the refill threshold
	// and the weight left of; nil is the supply feature off, and the stock asks
	// for nothing.
	Meter *usemeter.Meter
	Hooks Hooks
}

// Pvp is the PvP world model of one bot: the players in sight, their owners'
// summons, its duel and its arena, and the layer's record of its casts.
type Pvp struct {
	w       *botclient.World
	p       *botclient.Persona
	cfg     *botclient.BrainConfig
	markers botnames.Markers
	combat  *combat.Combat
	walker  *walk.Walker
	rng     *rand.Rand
	hooks   Hooks
	// wakes are the other features' events' wake times, the earliest of which
	// and Keep's own is the PvP reaction (AddWake).
	wakes []func(ev botclient.Event, now time.Time) time.Time

	// opponents are the opponent records of the players in sight.
	opponents map[int32]*Opponent
	// owners are the owners' names of the summons and pets in sight (the
	// NPCInfo title, network/visibility.go summon NPCInfo).
	owners map[int32]string
	// radii are the decoded collision radii of the players, summons and NPCs
	// in sight, what the area rule reaches them by.
	radii map[int32]float64
	// clan is the bot's clan id the war marks were set under: a change clears
	// them all (warClear).
	clan int32
	duel Duel
	// asked is the duel challenge open for an answer, of either kind.
	asked duelAsk
	// stand is the pole wielder's last reposition (area.go).
	stand poleStand
	// last is the bot's own last cast at a player, the PvP layer's
	// (layer.go).
	last ownLast

	// The second third (docs/pvp/guards.md, karma.md, layer.md): the guards'
	// memory, the bot's last root, the effects a cure went for, the summons'
	// heals, the kite's stand point, the death and karma memory and the
	// reference opponents of the cast order. All are owned by the brain
	// goroutine.
	build      func() facts.Build
	metrics    *botmetrics.Bot
	duels      func() botclient.DuelTally
	setDuels   func(botclient.DuelTally)
	wakeBy     func(t time.Time)
	enteredDie func() bool
	guard      guardState
	root       rootCast
	cured      map[int32]time.Time
	petHeals   map[int32]time.Time
	kite       Point
	karma      karmaState
	refs       map[refKey]charmodel.Fighter
	refsLevel  int

	// The last third (docs/pvp/model.md, cp-potions.md): the supply meter the CP
	// stock reads, the mix table the gear model weighs PvP value by, and the PvP
	// row table at level rowsLevel.
	meter     *usemeter.Meter
	mix       mixTable
	rows      charmodel.RowTable
	rowsLevel int
}

// New is the PvP world model of the bot in d.World.
func New(d Deps) *Pvp {
	if d.Rand == nil {
		d.Rand = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	return &Pvp{
		w: d.World, p: d.Persona, cfg: d.Cfg, markers: d.Cfg.Markers(), combat: d.Combat, walker: d.Walker,
		rng: d.Rand, hooks: d.Hooks, build: d.Build, metrics: d.Metrics, duels: d.Duels, setDuels: d.SetDuels, wakeBy: d.WakeBy, enteredDie: d.EnteredDie, meter: d.Meter,
		karma:     karmaState{avoid: make(kit.Holds[string])},
		opponents: make(map[int32]*Opponent), owners: make(map[int32]string), radii: make(map[int32]float64),
	}
}

// Hooks are the facts of the features above and of the modes, which each of
// them sets for its own fields when the kernel wires it, and of pvp's own
// thirds, which Wire sets. Off: nil.
func (p *Pvp) Hooks() *Hooks {
	if p == nil {
		return nil
	}
	return &p.hooks
}

// AddWake adds a source of the PvP reaction: after the world model keeps an
// event, the reaction is due at the earliest of its own time and each source's,
// zero for none (the Olympiad's, the siege's and the guards' wake, which each
// of those features adds). Off: nothing.
func (p *Pvp) AddWake(f func(ev botclient.Event, now time.Time) time.Time) {
	if p == nil {
		return
	}
	p.wakes = append(p.wakes, f)
}

// react is when a reaction to a PvP event at now is due: PvPReactMin to
// PvPReactMax later (D35).
func (p *Pvp) react(now time.Time) time.Time {
	return now.Add(view.Between(p.rng, p.cfg.PvPReactMin, p.cfg.PvPReactMax))
}

func (p *Pvp) travel() *botclient.TravelMap { return p.cfg.Travel }

func (p *Pvp) inOlympiad(now time.Time) bool {
	return p.hooks.InOlympiad != nil && p.hooks.InOlympiad(now)
}

func (p *Pvp) olympiadFoe(now time.Time) int32 {
	if p.hooks.OlympiadFoe == nil {
		return 0
	}
	return p.hooks.OlympiadFoe(now)
}

func (p *Pvp) partyDuelLive(id int32, now time.Time) bool {
	return p.hooks.PartyDuelLive != nil && p.hooks.PartyDuelLive(id, now)
}

func (p *Pvp) sameField(id int32, now time.Time) bool {
	return p.hooks.SameField != nil && p.hooks.SameField(id, now)
}

func (p *Pvp) siegeAlly(id int32) bool { return p.hooks.SiegeAlly != nil && p.hooks.SiegeAlly(id) }

func (p *Pvp) siegeFoe(id int32, now time.Time) bool {
	return p.hooks.SiegeFoe != nil && p.hooks.SiegeFoe(id, now)
}

func (p *Pvp) pkVictim(id int32, now time.Time) bool {
	return p.hooks.PkVictim != nil && p.hooks.PkVictim(id, now)
}

func (p *Pvp) pkAllowed(now time.Time) bool {
	return p.hooks.PkAllowed != nil && p.hooks.PkAllowed(now)
}

func (p *Pvp) summonPays(id, owner int32, now time.Time) bool {
	return p.hooks.SummonPays != nil && p.hooks.SummonPays(id, owner, now)
}

func (p *Pvp) firstSummon(owner int32, now time.Time) int32 {
	if p.hooks.FirstSummon == nil {
		return 0
	}
	return p.hooks.FirstSummon(owner, now)
}

func (p *Pvp) duelGround(from, to Point, now time.Time) bool {
	return p.hooks.DuelGround == nil || p.hooks.DuelGround(from, to, now)
}

// Wire sets the hooks the guards, the break-off, the karma, the duel ground and
// the gear's mix table own from the package's own methods, as the feature's entry does when the kernel wires it:
// each is the answer pvp's world model, fight rule and duel read at the point
// the present brain calls the function the field replaces. Hooks of another
// feature are left alone. Off: nothing.
func (p *Pvp) Wire() {
	if p == nil {
		return
	}
	h := &p.hooks
	h.PkVictim = p.pkVictimNow
	h.PkAllowed = p.pkAllowedNow
	h.SummonPays = p.summonPaysOff
	h.FirstSummon = p.FirstSummon
	h.PetHealSeen = p.petHealSeen
	h.RootCast = p.rootCasted
	h.RootSeen = p.rootSeen
	h.RootResisted = func() { p.root.resisted = true }
	h.GuardClicked = p.guardClickedOn
	h.InterruptEnded = p.interruptEnded
	h.DuelDecided = p.duelCounted
	h.DamageHeld = p.stepDamageHeld
	h.DuelGround = p.DuelGround
	h.DuelHeld = p.DuelHeld
	h.DuelGroundStop = p.DuelGroundStop
	h.GearSeen = p.mixSee
	h.Event = p.mixClock
}
