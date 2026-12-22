package servitor

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// orderRetry spaces the servitor orders (docs/servitors.md section 2,
// "Pacing"). Pet orders have no server gate (only the connection's 160 frames a
// second, network/clientstats.go), so the frame bucket bounds them, and on top
// of it: an attack order (22) onto one target goes out again only when no
// Attack, chase MoveToLocation or MoveToPawn of the servitor toward it arrived
// within orderRetry (World.servitorWalks), a stop order (23) goes out once per
// give-up, and a refusal (1864) holds every order for orderRetry.
const orderRetry = 2 * time.Second

// msgPetRefusingOrder is the server's refusal of an order to a servitor out of
// control (summon/command.go OutcomeRefusedOutOfControl,
// serverpackets/systemmessage.go SystemMessagePetRefusingOrder).
const msgPetRefusingOrder int32 = 1864

// orders is the record of the orders the bot gave its servitor. The brain
// goroutine owns it.
type orders struct {
	// servitor is the servitor the last order went to; target the target of
	// its last attack order since the last stop, sent at at.
	servitor, target int32
	at               time.Time
	// stopped is the target the last stop order gave up, 0 for none since the
	// last attack order: one stop per give-up.
	stopped int32
	// held holds every order until then after a refusal.
	held time.Time
}

// Order is the attack order (RequestActionUse 22) that sends the servitor onto
// id, the bot's target, at now: the server gives the servitor its owner's
// target (summon/command.go resolveAttack), so the caller selects id first.
// None (ok false) without a live servitor, when the servitor's target is id
// already (unless the last stop gave up id: a swing the server sent before it
// took the stop says nothing), when id is no monster (never a player or a
// player's summon, owner question 5), while a refusal holds the orders, or
// within orderRetry of a 22 onto id the servitor did not answer. Its bound:
// the frame bucket and orderRetry. Off: none.
func (s *Servitor) Order(id int32, now time.Time) (Action, bool) {
	if s == nil {
		return Action{}, false
	}
	v, o := view.LiveServitor(s.w), &s.orders
	switch {
	case v == nil, v.Target == id && o.stopped != id, s.w.Target != id, !s.w.Monster(id), now.Before(o.held):
		return Action{}, false
	case o.servitor == v.ObjectID && o.target == id && now.Sub(o.at) < orderRetry:
		return Action{}, false
	}
	return order(botclient.ActServitorAttack, botwire.ActionServitorAttack, id), true
}

// Stop is the stop order for whatever the servitor holds, the flee's: stop
// with no target named. Off: none.
func (s *Servitor) Stop(now time.Time) (Action, bool) {
	if s == nil {
		return Action{}, false
	}
	return s.stop(0, now)
}

// stop is the stop order (RequestActionUse 23) that recalls the servitor from
// target at now, a target the bot gives up, 0 for whatever it holds: the
// servitor goes idle and back to following its owner (summon/live_accessors.go,
// ai/summon.go). None without a live servitor holding a target, while a
// refusal holds the orders, or once one went out for this give-up. Its bound:
// the frame bucket and one per give-up.
func (s *Servitor) stop(target int32, now time.Time) (Action, bool) {
	v, o := view.LiveServitor(s.w), &s.orders
	switch {
	case v == nil, v.Target == 0, target != 0 && v.Target != target, now.Before(o.held):
		return Action{}, false
	case o.servitor == v.ObjectID && o.stopped == v.Target:
		return Action{}, false
	}
	return order(botclient.ActServitorStop, botwire.ActionServitorStop, v.Target), true
}

// order is the frame of a servitor order of kind k, request action id, about
// object.
func order(k botclient.ActionKind, id int32, object int32) Action {
	var a Action
	a.SetKind(k)
	a.SetPayload(botwire.EncodeRequestActionUse(id))
	a.SetObject(object)
	return a
}

// OrderSent records an order a sent at now (the kernel's sent hook for
// ActServitorAttack and ActServitorStop). A stop drops the servitor's target
// in the world at once: the server makes the servitor idle
// (summon/live_accessors.go), and no walk may tell the bot so: a servitor
// within its follow offset does not walk back (World.servitorWalks reads the
// follow walk of one beyond it). So a later fight on the same target still
// orders it. A refused stop gets the target back from the servitor's next
// swing. Off: nothing.
func (s *Servitor) OrderSent(a Action, now time.Time) {
	if s == nil {
		return
	}
	o, v := &s.orders, s.w.Servitor
	if v != nil {
		o.servitor = v.ObjectID
	}
	switch a.Kind() {
	case botclient.ActServitorAttack:
		o.target, o.at, o.stopped = a.Object(), now, 0
	case botclient.ActServitorStop:
		o.target, o.stopped = 0, a.Object()
		if v != nil {
			v.Target, v.Struck = 0, 0
		}
	}
}

// Message holds the orders for orderRetry after the server refused one with
// SystemMessage 1864 at now; a stop it refused may go out again after the
// hold, and a refused attack order ends the ServitorLead wait (Leading). Off:
// nothing.
func (s *Servitor) Message(e botclient.SystemMessage, now time.Time) {
	if s == nil || e.ID != msgPetRefusingOrder || s.w.Servitor == nil {
		return
	}
	o := &s.orders
	o.held, o.target, o.stopped = now.Add(orderRetry), 0, 0
}

// Leading reports whether the first attack on id waits for the servitor at now
// (ClassKit.ServitorLead): Persona.ServitorLead after its order onto id, cut
// short by its first swing at id, so the servitor holds the monster's hate. No
// order onto id (a held, refused or needless one) no wait. Off: no wait.
func (s *Servitor) Leading(id int32, now time.Time) bool {
	if s == nil {
		return false
	}
	v, o := view.LiveServitor(s.w), &s.orders
	return v != nil && o.servitor == v.ObjectID && o.target == id && v.Struck != id &&
		now.Sub(o.at) < s.p.ServitorLead
}

// RuleServitor heals the servitor first (heal), then gives it the orders no
// fight step gives (docs/servitors.md section 2, "Rule order"): it recalls the
// servitor (23) from a target the bot may no longer fight (another player's
// claim, a blacklist, a creature out of sight), and guards the bot: with the
// servitor idle and a monster hitting the bot or the servitor, the bot selects
// that monster and orders the servitor onto it (22), since the server never
// makes a servitor defend (summon/attacked.go). It waits while an attack order
// awaits its answer or a refusal holds the orders, and does nothing without a
// live servitor. Pacing: the order bounds above; the select is one click per
// target the bot does not hold. Off: no match.
func (s *Servitor) RuleServitor(now time.Time) (Action, bool) {
	if s == nil {
		return Action{}, false
	}
	v, o := view.LiveServitor(s.w), &s.orders
	if v == nil {
		return Action{}, false
	}
	if a, ok := s.heal(v, now); ok {
		return a, true
	}
	if v.Target != 0 {
		if s.combat.MayFight(v.Target, now) {
			return Action{}, false
		}
		return s.stop(v.Target, now)
	}
	if now.Before(o.held) || o.servitor == v.ObjectID && o.target != 0 && now.Sub(o.at) < orderRetry {
		return Action{}, false
	}
	id := s.guardTarget(v, now)
	if id == 0 {
		return Action{}, false
	}
	if s.w.Target != id {
		self := &s.w.Self
		if self.Casting(now) || s.combat.CastPending(now) {
			// A new selection waits for the cast in flight.
			return Action{}, false
		}
		return selectAction(id, self.Position(now)), true
	}
	return s.Order(id, now)
}

// guardTarget is the monster the guard sends the idle servitor v onto at now:
// the bot's target when it hits the bot or the servitor, else the bot's
// hardest hitter, else the servitor's last attacker, 0 for none. A target the
// bot fights already, a monster or a player, is its fight step's: the guard
// never switches the selection off it. A monster restraint holds the bot off
// (Restrained) is none: the server records the servitor as an attacker, at its
// own level (D59).
func (s *Servitor) guardTarget(v *botclient.Servitor, now time.Time) int32 {
	hitsServitor := func(id int32) bool {
		return id != 0 && id == v.AttackedBy && now.Sub(v.AttackedAt) <= botclient.AttackerWindow
	}
	if t := s.w.Target; t != 0 && s.combat.MayFight(t, now) {
		if s.combat.EngagedOn() == t || s.combat.OpenedOn() == t {
			return 0
		}
		if s.w.Monster(t) && (s.w.Attacking(t, now) || hitsServitor(t)) && !s.combat.Restrained(t) {
			return t
		}
	}
	for _, id := range s.combat.Attackers(now) {
		if s.w.Monster(id) && !s.combat.Restrained(id) {
			return id
		}
	}
	if id := v.AttackedBy; hitsServitor(id) && s.w.Monster(id) && s.combat.MayFight(id, now) && !s.combat.Restrained(id) {
		return id
	}
	return 0
}

// selectAction clicks id to select it.
func selectAction(id int32, from botclient.Point) Action {
	var a Action
	a.SetKind(botclient.ActSelect)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}
