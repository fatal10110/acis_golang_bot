package orders

import (
	"errors"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// echoPrefix starts the name of the echo of the bot's own whisper (the server
// names it "->Name", network/chat.go chatTell).
const echoPrefix = "->"

// ErrOff answers a panel command given to an Orders that is off.
var ErrOff = errors.New("the bot's brain carries out no panel commands")

// Hooks are what the orders take from features above them (docs/new-brain.md
// section 5, the upward pairs of orders). Each is set by the feature that owns
// it, in its own wire, and read when it is called, not when the orders are
// wired: a feature above the orders is wired after them. A nil one is the
// feature off, and its comment gives the answer then.
type Hooks struct {
	// ClearSlot clears the party slot the panel's lead or join set, and
	// reports whether one was held (party): false, there is none.
	ClearSlot func() bool
	// SetSlot sets the party slot to the lead or join c, Unparty clears it and
	// the party the bot is in (party): nothing; the panel's lead and join are
	// refused before that, as the persona has no party. The orders have
	// already dropped their own standing order, its stay, roam, follow and
	// assist, as the present setPartySlot does, keeping the reply and the
	// withdrawal: SetSlot sets the slot, the known leader or listed members
	// and the spot's reweigh, and clears none of that.
	SetSlot func(c botclient.Command)
	Unparty func()
	// HeardJoin takes a player's whispered join, InviteMe a player's whispered
	// invite me the bot has no authority to take (party): nothing.
	HeardJoin func(t botclient.Tell, now time.Time)
	InviteMe  func(t botclient.Tell, now time.Time)
	// DropWatch resets the leader watch of a party the bot leaves or answers
	// an invitation to (party): nothing.
	DropWatch func()
	// DropPlans drops the assist plan and the defend plan an order to stay
	// ends (party, partybuffer): nothing.
	DropPlans func()
	// AssistTarget is the creature the party leader last attacked while the
	// bot assists one (partybuffer's assist plan): 0, no target.
	AssistTarget func() int32
	// StayLeavesMateDrops logs the party mates' drops a bot ordered to stay
	// leaves on the ground (loot): nothing.
	StayLeavesMateDrops func(now time.Time)
	// ToSpot is called once an order claimed another spot for the bot: it ends
	// the town preparation gate and a rotating town bot's town spell (supplytrip,
	// townhops): nothing.
	ToSpot func(now time.Time)
	// CraftOrder takes a GM's whispered craft order the authority passed,
	// HeardCraft a craft order of any player (crafting), HeardClan a line of
	// clan chat, which may be a craft order of the clan leader: nothing.
	CraftOrder func(t botclient.Tell, now time.Time)
	HeardCraft func(t botclient.Tell, now time.Time)
	HeardClan  func(e botclient.CreatureSay, now time.Time)
	// AbandonProject abandons the open recipe project (project): nothing.
	AbandonProject func()
	// HeardDuel takes a player's whispered duel ask (playerhunting): nothing.
	HeardDuel func(t botclient.Tell, now time.Time)
	// WhisperHeard reports whether the valuables' responder took a whisper
	// that is no command (valuables): false, so the chat reply gets it.
	WhisperHeard func(e botclient.CreatureSay, now time.Time) bool
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the authority, the spot registry's
	// owner and the panel's link, which holds the standing order.
	Cfg *botclient.BrainConfig
	// Spots is the value the order "go" claims a spot through; nil is spots
	// off, which refuses it as the bot with no spots (ErrNoSpots).
	Spots *spots.Spots
	// Chat takes a whisper that is no command; nil is chat off.
	Chat *chat.Chat
	// Verdicts is the channel the authority's database check answers on, read
	// by the kernel's verdict arm; nil is a brain with no authority.
	Verdicts chan<- botclient.Verdict
	// React brings the next decision forward by a reaction delay, the kernel's
	// wakeBy(now + reactDelay): it draws from the brain's rng once.
	React func(now time.Time)
	// Logout asks the kernel to log out, as a GM command does: it emits the
	// derived event LogoutOrdered{Commanded: true}.
	Logout func(now time.Time)
	// Allow reports whether the kernel's pacer lets the frame a go out at now:
	// its gate's bucket (the chat gap for a whisper).
	Allow func(a botclient.Action, now time.Time) bool
	Hooks Hooks
}

// state is the orders in force that the panel's orders replace: stay holds the
// bot where it stands (rule "stay"), roam stops it from following its party
// leader after a "go", follow and assist are the commanders it follows and
// assists in place of its party leader (0 for none), and whispered is set
// while a GM's whispered follow, assist, stay or go holds the session.
type state struct {
	stay, roam     bool
	follow, assist int32
	whispered      bool
}

// Orders is the commands in force of one bot, owned by the brain's goroutine:
// the GM's whispered ones last for the session, the panel's standing ones are
// set again at each session start (Start).
type Orders struct {
	w     *botclient.World
	p     *botclient.Persona
	cfg   *botclient.BrainConfig
	spots *spots.Spots
	chat  *chat.Chat
	hooks Hooks

	verdicts chan<- botclient.Verdict
	react    func(now time.Time)
	logout   func(now time.Time)
	allow    func(a botclient.Action, now time.Time) bool

	st state
	// reply is a one-off packet a command asks for (a whisper back, a party
	// withdrawal), sent by rule "command". It is a single slot: a later
	// command's reply replaces one not yet sent.
	reply Action
	// withdraw asks rule "command" for a party withdrawal ahead of the reply.
	// It is set only in a party, dropped unsent once the bot is found in no
	// party or answers an invitation, and kept by the resets that keep the
	// reply (docs/parties/orders.md, "Withdrawal and reply in order").
	withdraw bool
	// pending is set while a standing follow or assist waits for its player to
	// come in sight (Resolve).
	pending bool
}

// New returns the orders of a bot.
func New(d Deps) *Orders {
	return &Orders{
		w: d.World, p: d.Persona, cfg: d.Cfg, spots: d.Spots, chat: d.Chat, hooks: d.Hooks,
		verdicts: d.Verdicts, react: d.React, logout: d.Logout, allow: d.Allow,
	}
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil for a feature that is off.
func (o *Orders) Hooks() *Hooks {
	if o == nil {
		return nil
	}
	return &o.hooks
}

// reacts brings the next decision forward by a reaction delay.
func (o *Orders) reacts(now time.Time) {
	if o.react != nil {
		o.react(now)
	}
}

// Followed is whom the bot follows: the commander it was told to follow, else
// the leader of its party unless a "go" sent it elsewhere; 0 for nobody.
func (o *Orders) Followed() int32 {
	if o == nil {
		return 0
	}
	p := &o.w.Party
	switch {
	case o.st.follow != 0:
		return o.st.follow
	case o.st.roam || !p.In():
		return 0
	}
	return p.LeaderID
}

// Following is the commander the bot was told to follow, 0 for none: the
// errand's Following (errand/approach.go) reads it.
func (o *Orders) Following() int32 {
	if o == nil {
		return 0
	}
	return o.st.follow
}

// Assisted is whom the bot assists: the commander it was told to assist, else
// the leader of its party when that is another; 0 for nobody.
func (o *Orders) Assisted() int32 {
	if o == nil {
		return 0
	}
	if o.st.assist != 0 {
		return o.st.assist
	}
	if p := &o.w.Party; p.In() && p.LeaderID != o.w.Self.ObjectID {
		return p.LeaderID
	}
	return 0
}

// Assisting is the commander the bot was told to assist, 0 for none.
func (o *Orders) Assisting() int32 {
	if o == nil {
		return 0
	}
	return o.st.assist
}

// Assist is combat's hook (combat.Hooks.Assist): whom the bot assists and the
// creature that one last attacked, 0 for none while the party's assist plan is
// off.
func (o *Orders) Assist() (assisted, target int32) {
	if o == nil {
		return 0, 0
	}
	assisted = o.Assisted()
	if o.hooks.AssistTarget != nil {
		target = o.hooks.AssistTarget()
	}
	return assisted, target
}

// Staying reports whether the bot is ordered to stay where it stands.
func (o *Orders) Staying() bool { return o != nil && o.st.stay }

// Whispered reports whether a GM's whispered follow, assist, stay or go holds
// the session.
func (o *Orders) Whispered() bool { return o != nil && o.st.whispered }

// Standing is the panel's standing order of the bot, the zero Command for none
// (status reads its kind).
func (o *Orders) Standing() botclient.Command {
	if o == nil {
		return botclient.Command{}
	}
	if l := o.cfg.Link(); l != nil {
		return l.Order().Cmd()
	}
	return botclient.Command{}
}

// Withdrawing reports whether a party withdrawal waits to be sent.
func (o *Orders) Withdrawing() bool { return o != nil && o.withdraw }

// Withdraw asks rule "command" for a party withdrawal ahead of the reply: the
// party's unparty and invitation paths set it, from a party only.
func (o *Orders) Withdraw() {
	if o != nil {
		o.withdraw = true
	}
}

// Replying reports whether a reply waits to be sent.
func (o *Orders) Replying() bool { return o != nil && o.reply.Kind() != botclient.ActHold }

// Reply sets the one-off packet rule "command" sends: a later one replaces one
// not yet sent.
func (o *Orders) Reply(a Action) {
	if o != nil {
		o.reply = a
	}
}

// Rule is rule "command": it sends the one-off packet a command asked for,
// ahead of every errand: a party withdrawal first, then the reply. While the
// pacer holds it back (a whisper inside the chat gate) it passes, so the
// survival rules below it still run. A withdrawal the bot is found in no party
// for is dropped, with the leader watch: the party it was for is gone.
func (o *Orders) Rule(now time.Time) (Action, bool) {
	if o == nil {
		return Action{}, false
	}
	if o.withdraw {
		if !o.w.Party.In() {
			o.withdraw = false
			if o.hooks.DropWatch != nil {
				o.hooks.DropWatch()
			}
		} else {
			// RequestWithdrawParty has no server gate but the frame bucket
			// (server network/partymatch.go, withdrawParty).
			a := botclient.LeavePartyAction()
			if !o.permits(a, now) {
				return Action{}, false
			}
			return a, true
		}
	}
	r := o.reply
	if r.Kind() == botclient.ActHold || !o.permits(r, now) {
		return Action{}, false
	}
	return r, true
}

func (o *Orders) permits(a Action, now time.Time) bool {
	return o.allow == nil || o.allow(a, now)
}

// StayRule is rule "stay": it holds a bot told to stay where it stands: it
// stops a move under way and then sends nothing. Rules ahead of it (prompts,
// fighting back, healing, buffing) still run.
func (o *Orders) StayRule(now time.Time) (Action, bool) {
	if o == nil || !o.st.stay {
		return Action{}, false
	}
	if o.hooks.StayLeavesMateDrops != nil {
		o.hooks.StayLeavesMateDrops(now)
	}
	if s := &o.w.Self; s.Moving(now) {
		at := s.Position(now)
		return botclient.MoveAction(at, at), true
	}
	return Action{}, true
}

// Sent is the send hook of the frames the orders watch (every kind): a
// withdrawal sent, or an answer to an invitation, ends the one waiting, and
// a frame of the reply's kind is the reply gone out. The party's own hook of
// ActLeaveParty (leavePartySent) resets its leader watch; this one clears only
// the orders' flag.
func (o *Orders) Sent(a Action, _ time.Time) {
	if o == nil {
		return
	}
	switch a.Kind() {
	case botclient.ActLeaveParty:
		o.withdraw = false
	case botclient.ActAnswerParty:
		// The server takes the invitation with the first answer. A withdrawal
		// not sent yet was for a party the bot is no longer in.
		if o.withdraw {
			o.withdraw = false
			if o.hooks.DropWatch != nil {
				o.hooks.DropWatch()
			}
		}
	}
	if a.Kind() == o.reply.Kind() {
		o.reply = Action{}
	}
}

// Start gives a new session its Bot's standing order. A go to a spot now full
// leaves the bot to pick its own; a follow or an assist waits for its player to
// come in sight (Resolve).
func (o *Orders) Start(now time.Time) {
	if o == nil {
		return
	}
	l := o.cfg.Link()
	if l == nil {
		return
	}
	switch s := l.Order(); s.Cmd().Kind {
	case botclient.CommandStay:
		o.holdStill()
	case botclient.CommandGo:
		o.st.roam = true
		_ = o.goToSpot(s.Cmd().Arg, now)
	case botclient.CommandFollow, botclient.CommandAssist:
		o.pending = true
	}
}

// Resolve is the wake call "resolveOrder": it follows or assists the player of
// a standing order not resolved yet in this session once it is in sight, found
// by its object id or its name, and keeps both in the standing order.
func (o *Orders) Resolve(time.Time) {
	if o == nil || !o.pending {
		return
	}
	l := o.cfg.Link()
	if l == nil {
		return
	}
	s := l.Order()
	id, name, ok := o.playerInSight(s.ID(), s.Cmd().Arg)
	if !ok {
		return
	}
	o.pending = false
	c := s.Cmd()
	c.Arg = name
	l.Stand(c, id)
	o.orderPlayer(c.Kind, id)
}

// playerInSight finds a player in sight: the one of object id id when it is
// one, else the one named name in any case. It returns its id and name.
func (o *Orders) playerInSight(id int32, name string) (int32, string, bool) {
	if ob, ok := o.w.Objects[id]; ok && ob.Kind == botclient.KindPlayer {
		return id, ob.Name, true
	}
	for oid, ob := range o.w.Objects {
		if ob.Kind == botclient.KindPlayer && strings.EqualFold(ob.Name, name) {
			return oid, ob.Name, true
		}
	}
	return 0, "", false
}

// holdStill makes the bot stay where it stands, dropping its other orders.
func (o *Orders) holdStill() {
	o.st = state{stay: true}
	if o.hooks.DropPlans != nil {
		o.hooks.DropPlans()
	}
}

// orderPlayer makes the player id, 0 for one not seen yet, the one the bot
// follows or assists (kind), dropping its other orders.
func (o *Orders) orderPlayer(kind botclient.CommandKind, id int32) {
	o.st = state{}
	if kind == botclient.CommandFollow {
		o.st.follow = id
	} else {
		o.st.assist = id
	}
}

// slotted reports whether the bot holds a party slot, a lead or a join.
func (o *Orders) slotted() bool { return view.Slotted(view.Slot(o.cfg)) }

// takesDuels reports whether the persona takes duel challenges: it has the
// feature and its policy says so (PvPPolicy.Duels).
func (o *Orders) takesDuels() bool {
	return o.p.Has(botclient.FeatureDuels) && o.p.PvP.Duels
}

// clearSlot clears the party slot, reporting whether one was held.
func (o *Orders) clearSlot() bool {
	return o.hooks.ClearSlot != nil && o.hooks.ClearSlot()
}

// goToSpot makes the farming spot named name the bot's spot, within the
// spot's cap. It returns why it cannot (ErrNoSpots, ErrUnknownSpot,
// ErrSpotFull). An order to a spot overrides the town preparation gate and
// ends a town bot's town spell (Hooks.ToSpot): a gate left armed would top
// supplies up to their targets at the spot.
func (o *Orders) goToSpot(name string, now time.Time) error {
	moved, err := o.spots.GoTo(name, now)
	if moved && o.hooks.ToSpot != nil {
		o.hooks.ToSpot(now)
	}
	return err
}
