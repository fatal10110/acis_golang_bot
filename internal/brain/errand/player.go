package errand

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// RequestTimeout is how long the server keeps a trade request answerable (the request
// book's RequestTimeout, 15 s): an answer sent later reaches no request.
const RequestTimeout = botclient.TradeRequestTimeout

// InviteArrive is how near its partner the bot walks to send a trade request.
const InviteArrive = botclient.TradeInviteArrive

// Verdict is what one turn of the approach to a player decided.
type Verdict uint8

const (
	// TurnHold: the turn is held, and the Action (a walk segment, or none while the bot
	// waits) is what it sends.
	TurnHold Verdict = iota
	// TurnRequest: the Action is the one trade request; the caller sends it and marks it
	// sent (Player.Turn is given that time next turn).
	TurnRequest
	// TurnUnreachable: the walk to the partner gave up. Nothing is sent.
	TurnUnreachable
	// TurnUnanswered: the request went out and RequestTimeout passed with no trade. Nothing
	// is sent.
	TurnUnanswered
)

// Player is ER5, the approach to a player for a trade with its turn guard: the pattern the
// hand-over's customer, the fare's giver and a valuables round's invitation repeat. It
// holds no state: what an approach remembers (the request's time, the place to walk to)
// is its errand's. It is owned by the brain's goroutine.
type Player struct {
	World  *botclient.World
	Walker *walk.Walker
}

// Turn is one decision of the approach to partner. A trade open holds the turn; so does
// a request out (sent is when it went) until RequestTimeout, which ends it TurnUnanswered;
// partner out of sight (or no player) walks to last, the place it was last known at,
// and holds the turn there whatever the walk says; in sight it walks within
// InviteArrive of it, then asks for the trade once (Request), and a walk that gave up
// is Unreachable. The one request is bounded by RequestTimeout (the server has no gate
// on TradeRequest but its busy refusals and that expiry); the walk's segments are paced
// as every walk's. Nil Player: TurnHold with no action.
func (p *Player) Turn(partner int32, last botclient.Point, sent, now time.Time) (botclient.Action, Verdict) {
	if p == nil || p.World == nil || p.Walker == nil {
		return botclient.Action{}, TurnHold
	}
	if p.World.Trade.Open() {
		return botclient.Action{}, TurnHold
	}
	if !sent.IsZero() {
		if now.Sub(sent) < RequestTimeout {
			return botclient.Action{}, TurnHold
		}
		return botclient.Action{}, TurnUnanswered
	}
	o := p.World.Objects[partner]
	if o == nil || o.Kind != botclient.KindPlayer {
		if a, st := p.Walker.GoTo(last, InviteArrive, walk.Place, now); st == walk.Walking {
			return a, TurnHold
		}
		return botclient.Action{}, TurnHold
	}
	a, st := p.Walker.GoTo(o.Position(now), InviteArrive, walk.Place, now)
	switch st {
	case walk.Walking:
		return a, TurnHold
	case walk.Arrived:
		return botclient.TradeRequestAction(partner), TurnRequest
	}
	return botclient.Action{}, TurnUnreachable
}
