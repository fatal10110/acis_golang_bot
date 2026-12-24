package duels

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Action is botclient's, as in the other packages.
type Action = botclient.Action

// Hooks are what the duels read from the feature above them (docs/new-brain.md
// section 5, the D71 interface "answerDuel"). The field is set by that
// feature's wire; a nil one is that feature off, and its comment gives the
// answer then.
type Hooks struct {
	// Answer is the bot's answer to the open challenge for a persona that takes
	// duels (the player hunting's answerDuel): the yes at the PvP reaction when
	// the bot may duel, else the no at once, and no match outside the challenge's
	// time. Nil: the bot never accepts, and declines at once.
	Answer func(now time.Time) (Action, bool)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the names the bot's kind marks its own
	// with.
	Cfg *botclient.BrainConfig
	// Pvp is the PvP world model, whose duel and challenge the row plays; nil is
	// pvp off, and no challenge or duel is ever kept.
	Pvp *pvp.Pvp
	// Combat is combat, whose fight the row plays; nil is combat off.
	Combat *combat.Combat
	// Orders and Buffer are the panel's orders and the party buffer, which the
	// party duel's focus reads (the creature the one the bot assists hit last);
	// nil is each off, none.
	Orders *orders.Orders
	Buffer *partybuffer.PartyBuffer
	// Stand is the brain's one sit/stand toggle.
	Stand *kit.SitStand
	Hooks Hooks
}

// Duels is the duel feature of one bot: the row "duel". The brain's goroutine
// owns it.
type Duels struct {
	w       *botclient.World
	p       *botclient.Persona
	markers botnames.Markers
	pvp     *pvp.Pvp
	combat  *combat.Combat
	orders  *orders.Orders
	buffer  *partybuffer.PartyBuffer
	stand   *kit.SitStand
	hooks   Hooks
}

// New is the duels of the bot in d.World.
func New(d Deps) *Duels {
	var markers botnames.Markers
	if d.Cfg != nil {
		markers = d.Cfg.Markers()
	}
	return &Duels{
		w: d.World, p: d.Persona, markers: markers, pvp: d.Pvp, combat: d.Combat, orders: d.Orders, buffer: d.Buffer,
		stand: d.Stand, hooks: d.Hooks,
	}
}

// Hooks are the hooks of the value, which the feature above sets in its own
// wire call; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (d *Duels) Hooks() *Hooks {
	if d == nil {
		return nil
	}
	return &d.hooks
}

// active reports whether d has what a decision needs: a world and a persona.
func (d *Duels) active() bool { return d != nil && d.w != nil && d.p != nil }

// Rule is the row "duel", MayFight's rule 1 in the decision table: the decline
// of a challenge the persona does not take, the answer to one it does, and from
// the countdown to the end of its duel the attack on its opponent while
// fighting (in a party duel the foe picked as the bot fights), with the plain
// attack and casts of combat's Fight, and else a hold, every other rule below
// it waiting: a hit on any other creature, or a walk away, cancels the duel
// (docs/pvp/server-duels.md). The critical, heal and raise rules still go
// first. Off: no match.
func (d *Duels) Rule(now time.Time) (Action, bool) {
	if !d.active() {
		return Action{}, false
	}
	if a, ok := d.decline(now); ok {
		return a, true
	}
	if a, ok := d.answer(now); ok {
		return a, true
	}
	if !d.pvp.InDuel(now) {
		return Action{}, false
	}
	id := d.pvp.DuelFoe(now)
	if rec := d.pvp.DuelRef(now); rec != nil && rec.Party && rec.Phase == pvp.DuelFighting {
		id = d.partyFoe(rec, now)
	}
	switch {
	case id == 0 || !d.combat.MayFight(id, now):
		return Action{}, true
	case d.w.Self.Sitting:
		return d.toggle(now), true
	}
	return d.combat.Fight(id, now), true
}

// takes reports whether the persona takes duel challenges: it has the feature
// and its policy says so (PvPPolicy.Duels).
func (d *Duels) takes() bool { return view.TakesDuels(d.p) }

// toggle is the sit/stand toggle of the kernel, or nothing while an earlier one
// waits for the server.
func (d *Duels) toggle(now time.Time) Action {
	if d.stand == nil {
		return Action{}
	}
	return d.stand.Action(now)
}

// decline declines the open duel challenge, of either kind, at once (at the PvP
// reaction to ExDuelAskStart) when the persona takes no duels
// (PvPPolicy.Duels, docs/pvp/modes.md): one RequestDuelAnswerStart per
// challenge, as the server takes the first answer. A challenge left open lapses
// after pvp.AskOpen.
func (d *Duels) decline(now time.Time) (Action, bool) {
	if d.takes() {
		return Action{}, false
	}
	return d.no(now)
}

// answer is the answer of a persona that takes duels: the answerer's, or, with
// none, the no at once.
func (d *Duels) answer(now time.Time) (Action, bool) {
	if d.hooks.Answer != nil {
		return d.hooks.Answer(now)
	}
	return d.no(now)
}

// no is the no to the open challenge, for as long as it is open.
func (d *Duels) no(now time.Time) (Action, bool) {
	at, _, party := d.pvp.Asked()
	if at.IsZero() || now.Sub(at) > pvp.AskOpen {
		return Action{}, false
	}
	var a Action
	a.SetKind(botclient.ActDuelAnswer)
	a.SetPayload(botwire.EncodeRequestDuelAnswerStart(party, false))
	return a, true
}

// PartyDuelLive reports whether id is a foe of the bot's party duel it may
// attack at now: fighting, from FightFrom, the bot not defeated, the foe named
// by a duel window, not defeated and no bot (D38). It is pvp's
// Hooks.PartyDuelLive. Off: no.
func (d *Duels) PartyDuelLive(id int32, now time.Time) bool {
	if !d.active() {
		return false
	}
	rec := d.pvp.DuelRef(now)
	if rec == nil || !rec.Party || rec.Phase != pvp.DuelFighting || now.Before(rec.FightFrom) || rec.Down {
		return false
	}
	down, foe := rec.Foes[id]
	if !foe || down {
		return false
	}
	o := d.w.Object(id)
	return o != nil && o.Kind == botclient.KindPlayer && !o.Dead && !d.markers.Marks(o.Name)
}

// partyFoe is the foe the bot fights in party duel rec at now, 0 for none: the
// one it fights while that one stays live, else the target the one it assists
// hit within the attacker window (focus), else the nearest live foe; a new foe
// starts a fresh layer record of it. The bot defeated at 1 HP fights no more.
func (d *Duels) partyFoe(rec *pvp.Duel, now time.Time) int32 {
	s := &d.w.Self
	if s.MaxHP > 0 && s.HP <= 1 {
		rec.Down = true
	}
	if d.PartyDuelLive(rec.Opponent, now) {
		return rec.Opponent
	}
	var id int32
	if target := d.buffer.Target(); d.assisted() != 0 && now.Sub(d.buffer.Seen()) <= botclient.AttackerWindow && d.PartyDuelLive(target, now) {
		id = target
	} else {
		id = view.NearestPlayer(d.w, now, func(id int32, _ *botclient.Object) bool { return d.PartyDuelLive(id, now) })
	}
	rec.Opponent = id
	d.pvp.FreshFight(id)
	return id
}

// assisted is whom the bot assists: the commander it was told to assist, else
// the leader of its party when that is another; 0 for nobody.
func (d *Duels) assisted() int32 {
	if id := d.orders.Assisting(); id != 0 {
		return id
	}
	if p := &d.w.Party; p.In() && p.LeaderID != d.w.Self.ObjectID {
		return p.LeaderID
	}
	return 0
}
