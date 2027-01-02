package death

import (
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// Constants of botclient the package shares; each is a second copy of the
// unexported original, named in its comment.
const (
	// restartRetry is how long a dead bot waits for the answer to its restart
	// request or resurrection answer before it asks again (brain.go).
	restartRetry = 10 * time.Second
	// escapeRetry is how long after an /unstuck whose recall cast is not
	// running (refused, or cut short) the bot asks again (death.go).
	escapeRetry = 30 * time.Second
	// userCommandEscape is the /unstuck user command (network/usercommand.go
	// userCommandEscape): a five-minute recall cast to the nearest town.
	userCommandEscape int32 = 52
	// msgNoUnstuckPetition is the server's refusal of /unstuck where the bot
	// cannot use it (SystemMessageNoUnstuckPleaseSendPetition): asking again
	// changes nothing.
	msgNoUnstuckPetition int32 = 1043
	// msgExpelledFromParty is the system message the server sends a member the
	// leader expels from a party that outlives it (server party/party.go
	// remove).
	msgExpelledFromParty int32 = 202
	// scrollOfEscape is the Scroll of Escape's template id (usemeter.go).
	scrollOfEscape int32 = 736
	// earnMargin is the earning mode's survival bound (#527), the margin the
	// breaker judges a spot by when the build and the policy set none
	// (spots/earn.go).
	earnMargin = 1.0
)

// Why a dead bot restarts (restartReason), the "reason" of its INFO record.
const (
	restartNoParty  = "no_party"     // in no party: its death policy alone
	restartNoRaiser = "no_raiser"    // no member of its party is alive to raise it
	restartNoWait   = "no_wait"      // ResurrectWait is 0
	restartWaitOut  = "wait_elapsed" // a member lived, and none raised it in ResurrectWait
	restartPolicy   = "policy"       // its death policy, while the wait still ran
	// The two ends of a solo bot's wait for a bystander (soloReason).
	restartBystanderWaitOut = "bystander_elapsed" // a player stayed in reach, and none raised it in BystanderWait
	restartBystanderGone    = "bystander_gone"    // nobody living was left in reach before BystanderWait
)

// Hooks are what death reads from features above it (docs/new-brain.md
// section 5, the upward pairs of death). Each is a fact of the feature that
// owns it, set by the kernel when that feature is on, and read when it is
// called, not when death is wired: a feature above death is wired after it. A
// nil one is the feature off, and its comment gives the answer then.
type Hooks struct {
	// Crew is what the bot members present add to a leader's fight (party's
	// partyCrew): the zero Crew, a bot leading none.
	Crew func(now time.Time) spots.Crew
	// PartyTrip reports whether the bot is on its leader's gatekeeper trip as a
	// member (party's partyTrip), which rule "leader" leaves to rule "travel":
	// false.
	PartyTrip func() bool
	// MemberWalk is what the death record of a bot of a bot party adds of its
	// party: a join member's walk to its leader, and the fight of the leader or a
	// member (party's memberDeath), read once a death: nil.
	MemberWalk func(now time.Time) []any
	// ChaseRecall reports whether a member of a player's party recalls after its
	// leader at now, and by Scroll of Escape rather than /unstuck (party's
	// chaseRecall): neither.
	ChaseRecall func(now time.Time) (scroll, ok bool)
	// RecallAfterLeader is the next step of that recall by Scroll of Escape
	// (party's recallAfterLeader): no action.
	RecallAfterLeader func(now time.Time) Action
	// FollowsHome reports whether the bot, a join member of its bot party whose
	// leader just teleported to landing, gets there by its own Scroll of Escape
	// (party's followsHome), which rule "leave" then reads (#1732): false.
	FollowsHome func(landing botclient.Point, now time.Time) bool
	// LeaderReported reports whether a member of a player's party, its leader
	// teleported away, knows where the leader is since (party's
	// leaderReported): false.
	LeaderReported func() bool
	// ClearJoin ends the join hold of slot: it clears the panel link's party
	// slot, writes its "timeout" PartyLeft and gives the slot up (party's
	// leaveSlot, which also resets the watch for a bot in no party: ResetWatch):
	// the hold never ends, and there is no join slot to hold on with the party
	// off.
	ClearJoin func(slot botclient.Command)
	// TripActive reports whether the supply trip is under way (supplytrip's
	// active): false, so a Scroll of Escape read after a leader that
	// teleported counts as the member's recall.
	TripActive func() bool
	// Revived is called when the bot's own Revive arrives, after the death's
	// own part of it: the town preparation the supply trip arms (supplytrip's
	// armPrep): nothing.
	Revived func(now time.Time)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map, the party slot of the
	// panel's link.
	Cfg *botclient.BrainConfig
	// Log is the bot's logger, which the records of the death, the restart and
	// the revival go to; nil logs nothing.
	Log *slog.Logger
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Decision is the rule of the last decision, "" for none (the kernel's
	// fact), which the death record names.
	Decision func() string
	// Errand is the errand under way, "" for none (the kernel's fact's Name),
	// which the death record names; nil is "". Read once a death.
	Errand func() string
	// Allow reports whether the kernel's pacer lets the frame a go out at now
	// (the chat gate of the whisper to a lost leader); nil: it does, the
	// kernel's send checks the gate again at the write.
	Allow func(a Action, now time.Time) bool
	// Stand is the brain's one sit/stand toggle, shared with every feature
	// that stands the bot up.
	Stand *kit.SitStand
	// Escape is the walker's breaker of every /unstuck the bot sends; nil is
	// a breaker of its own, which no brain gives (the walker's is the one).
	Escape *walk.Breaker
	// Walker walks a raised bot out to NearestTown where it reads no Scroll of
	// Escape (rule "leave"); nil: it does not walk. StoodAt is when the bot last
	// stood up (the kernel's record); nil: never.
	Walker  *walk.Walker
	StoodAt func() time.Time
	// NearestTown is the town nearest at, nil for none; a nil func knows none.
	NearestTown func(at botclient.Point) *botclient.Point
	// Combat gives the target the bot engaged, which names its killer; nil is
	// combat off, none.
	Combat *combat.Combat
	// Spots is the spot the bot farms and judges spots by; nil is spots off.
	Spots *spots.Spots
	// Pvp gives the owner of a summon that killed the bot; nil is pvp off, no
	// summon's hit is a player's.
	Pvp *pvp.Pvp
	// Orders is whom the bot follows and whether it was told to; nil is the
	// panel orders off, the party's leader followed.
	Orders *orders.Orders
	Hooks  Hooks
}

// Death is one session's death feature: the dead bot's recovery and the
// records and breaker of its deaths, and the watch on its leader.
type Death struct {
	w       *botclient.World
	persona *botclient.Persona
	cfg     *botclient.BrainConfig
	log     *slog.Logger
	build   func() facts.Build
	rule    func() string
	errand  func() string
	allow   func(a Action, now time.Time) bool
	stand   *kit.SitStand
	escape  *walk.Breaker
	walker  *walk.Walker
	stoodAt func() time.Time
	// nearestTown is Deps.NearestTown.
	nearestTown func(at botclient.Point) *botclient.Point
	combat      *combat.Combat
	spots       *spots.Spots
	pvp         *pvp.Pvp
	orders      *orders.Orders
	hooks       Hooks

	// settled is whether the session made a decision (entrySettled): a Die
	// before it is one the bot entered the world with.
	settled bool
	// enteredDie is whether the event being handled is the bot's own Die as it
	// entered dead (EnteredDead, #853).
	enteredDie bool
	// restartedAt is the restart request or resurrection answer not yet
	// answered by a Revive.
	restartedAt time.Time
	// restarted is set once the death's restart record is written, until the
	// bot's Revive; answered is the resurrection offer the dead bot accepted
	// last (offerAnswered), for the record of the revival.
	restarted bool
	answered  answer
	// waited is set once the death held a solo bot for a player in reach
	// (Rule), and slayer is the player who killed it, "" for none, who does
	// not count among them; waited ends with the bot's Revive, slayer is set by
	// each Die.
	waited bool
	slayer string
	// combatZone is whether the server last told the bot it entered a combat
	// zone (283: an arena, a running siege's battlefield, an Olympiad
	// stadium) and not that it left it (284).
	combatZone bool
	// deaths are the bot's own deaths of the breaker's window (#773).
	deaths []mark
	trail  trail
	// lead is the party leader the bot follows and its loss (rule "leader").
	lead Watch
	// risen is the life of a bot raised where it fell (rule "leave").
	risen risen
}

// New returns the death feature for the bot of d.World.
func New(d Deps) *Death {
	if d.Escape == nil {
		d.Escape = &walk.Breaker{}
	}
	if d.Stand == nil {
		d.Stand = &kit.SitStand{}
	}
	return &Death{
		w: d.World, persona: d.Persona, cfg: d.Cfg, log: d.Log, build: d.Build, rule: d.Decision, errand: d.Errand, allow: d.Allow,
		stand: d.Stand, escape: d.Escape, combat: d.Combat, spots: d.Spots, pvp: d.Pvp, orders: d.Orders,
		hooks: d.Hooks, walker: d.Walker, stoodAt: d.StoodAt, nearestTown: d.NearestTown,
	}
}

// Hooks returns the hooks the features above set, in their own wire calls
// when the kernel wires them. nil on a nil receiver, the feature off, where
// there is nothing to set.
func (d *Death) Hooks() *Hooks {
	if d == nil {
		return nil
	}
	return &d.hooks
}

// answer is a resurrection offer the dead bot accepted: who made it and how
// long the bot had lain dead.
type answer struct {
	ok      bool
	reviver string
	dead    time.Duration
}

// info writes an INFO record, none without a logger.
func (d *Death) info(msg string, args ...any) {
	if d.log != nil {
		d.log.Info(msg, args...)
	}
}

// Rule is the rule "dead", rule 1: a dead bot answers a resurrection offer
// first (the persona's AcceptResurrection), then holds where it lies while it
// waits for a party member to raise it, or in no party for a player in reach
// (restartReason), then runs the persona's death policy, whose restart is not
// repeated within restartRetry of the last request or answer. A solo bot that
// sent its restart waits for nobody again: a player who comes into reach does
// not hold back its retry. A bot alive matches nothing. Off: no match.
func (d *Death) Rule(now time.Time) (Action, bool) {
	if d == nil || !d.w.Self.Dead {
		return Action{}, false
	}
	if o := d.w.Prompts.Resurrect; o.Open {
		return answerResurrect(o, d.persona.Recover.AcceptResurrection), true
	}
	if in := d.w.Party.In(); (in || !d.restarted) && d.restartReason(now) == "" {
		d.waited = d.waited || !in
		return Action{}, true
	}
	if d.persona.Death == nil {
		return Action{}, true
	}
	a := d.persona.Death(d.w, now)
	if a.Kind() == botclient.ActRestart && !d.restartedAt.IsZero() && now.Sub(d.restartedAt) < restartRetry {
		return Action{}, true
	}
	return a, true
}

// answerResurrect answers the open resurrection offer.
func answerResurrect(o botclient.ResurrectOffer, accept bool) Action {
	var a Action
	a.SetKind(botclient.ActDlgAnswer)
	a.SetPayload(botwire.EncodeDlgAnswer(o.MessageID, accept, o.RequesterID))
	return a
}

// escapeAction asks for /unstuck.
func escapeAction() Action {
	var a Action
	a.SetKind(botclient.ActUserCommand)
	a.SetPayload(botwire.EncodeRequestUserCommand(userCommandEscape))
	return a
}

// restartReason is why a dead bot may restart at now: "" while it still waits
// for a resurrection. A bot in a party waits Recover.ResurrectWait from its
// death while a member lives to raise it (#1277); with none alive it restarts
// at once. A bot in no party waits for a bystander (soloReason). Every restart
// gives its reason (restartLog).
func (d *Death) restartReason(now time.Time) string {
	w, r := d.w, &d.persona.Recover
	switch {
	case !w.Party.In():
		return d.soloReason(now)
	case w.MembersAlive() == 0:
		return restartNoRaiser
	case r.ResurrectWait <= 0:
		return restartNoWait
	case now.Sub(w.Prompts.Restart.At) >= r.ResurrectWait:
		return restartWaitOut
	}
	return ""
}

// RestartSent is the hook "restartSent": a restart request went out at now. It
// writes the INFO record of the restart (#1277), with the reason
// (restartReason) and the party the home run counts the death's possible
// raisers from (partyDetail), and starts restartRetry. A retry of a restart
// the server left unanswered writes none (one record a death, rearmed by the
// bot's Revive), and the restart ends the offer the bot had accepted. Off:
// nothing.
func (d *Death) RestartSent(now time.Time) {
	if d == nil {
		return
	}
	d.answered = answer{}
	if !d.restarted {
		d.restarted = true
		w := d.w
		reason := d.restartReason(now)
		if reason == "" {
			reason = restartPolicy
		}
		wait := d.persona.Recover.ResurrectWait
		if reason == restartBystanderWaitOut || reason == restartBystanderGone {
			wait = d.persona.Recover.BystanderWait
		}
		p := w.Self.Position(now)
		d.info("bot: restart", "character", w.Self.Name, "reason", reason,
			"dead_s", int(now.Sub(w.Prompts.Restart.At).Seconds()), "wait_s", int(wait.Seconds()),
			"x", p.X, "y", p.Y, "z", p.Z, "members", len(w.Party.Members), "members_alive", w.MembersAlive(),
			"party", d.partyDetail())
	}
	d.restartedAt = now
}

// DlgAnswerSent is the hook "dlgAnswerSent": a resurrection answer went out at
// now. The server closes the offer with the first answer and an accepted one
// revives the bot at once, so the offer goes and the retry clock starts. An
// accepted offer is noted for the record of the revival (Revived). Off:
// nothing.
func (d *Death) DlgAnswerSent(now time.Time) {
	if d == nil {
		return
	}
	o := d.w.Prompts.Resurrect
	d.answered = answer{}
	if o.Open && d.persona.Recover.AcceptResurrection {
		d.answered = answer{ok: true, reviver: o.Reviver, dead: now.Sub(d.w.Prompts.Restart.At)}
	}
	d.w.Prompts.Resurrect = botclient.ResurrectOffer{}
	d.restartedAt = now
}

// Revived is the handler "revived": the bot's own Revive. The restart wait
// ends, a resurrection the bot accepted is logged (#1277) with who raised it
// and how long it lay dead (a Revive after a restart request writes none: the
// restart's record came first), and Hooks.Revived runs. Another creature's
// Revive is none of its. Off: nothing.
func (d *Death) Revived(e botclient.Revive, now time.Time) {
	if d == nil || e.ObjectID != d.w.Self.ObjectID {
		return
	}
	d.restartedAt = time.Time{}
	a := d.answered
	d.answered, d.restarted = answer{}, false
	d.waited = false
	d.risen = risen{}
	if a.ok {
		d.rose(now)
		p := d.w.Self.Position(now)
		d.info("bot: resurrected", "character", d.w.Self.Name, "reviver", a.reviver,
			"dead_s", int(a.dead.Seconds()), "x", p.X, "y", p.Y, "z", p.Z, "party", d.w.Party.In())
	}
	if d.hooks.Revived != nil {
		d.hooks.Revived(now)
	}
}

// partyDetail lists the party rows as class/level/up|down, for the records the
// home run counts a death's raisers from.
func (d *Death) partyDetail() string {
	ids := slices.Sorted(maps.Keys(d.w.Party.Members))
	rows := make([]string, 0, len(ids))
	for _, id := range ids {
		m := d.w.Party.Members[id]
		state := "up"
		if m.HP <= 0 {
			state = "down"
		}
		rows = append(rows, strconv.Itoa(int(m.ClassID))+"/"+strconv.Itoa(int(m.Level))+"/"+state)
	}
	return strings.Join(rows, ",")
}

// EnteredDead is the handler "enteredDead", before the world applies an event
// and before every handler that reads its answer: whether ev is the bot's own
// Die as it entered the world dead (#853), which the server sends right after
// UserInfo for a character that was dead when its last session ended
// (network/character_flow.go, enter world), before the bot's first decision.
// Such a Die is no death of this session: its record says so (entered_dead),
// and the counters of a session's deaths skip it (the stay's, the siege's, the
// arena's, the PvP metric's and the repeated-death breaker's). The kernel
// writes the answer into the event's record. Off: false.
func (d *Death) EnteredDead(ev botclient.Event) bool {
	if d == nil {
		return false
	}
	e, ok := ev.(botclient.Die)
	s := &d.w.Self
	d.enteredDie = ok && !d.settled && e.ObjectID == s.ObjectID && !s.Dead
	return d.enteredDie
}

// Settled is the call "entrySettled" after a decision: the session made one,
// so a Die after it is a death of the session. Off: nothing.
func (d *Death) Settled() {
	if d != nil {
		d.settled = true
	}
}

// followed is whom the bot follows: the panel orders', and the party's leader
// where they are off, as a bot nobody commanded follows its leader.
func (d *Death) followed() int32 {
	if d.orders != nil {
		return d.orders.Followed()
	}
	if p := &d.w.Party; p.In() {
		return p.LeaderID
	}
	return 0
}

// following is the commander the bot was told to follow, 0 for none.
func (d *Death) following() int32 { return d.orders.Following() }

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
