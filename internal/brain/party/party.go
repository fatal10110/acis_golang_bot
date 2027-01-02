package party

import (
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/townhops"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// Action, Command and Point are botclient's, as in the other packages.
type (
	Action  = botclient.Action
	Command = botclient.Command
	Point   = botclient.Point
)

// Hooks are what the party reads from features above it (docs/new-brain.md
// section 5, the upward pairs of party). Each is a fact of the feature that
// owns it, set by that feature's wire and read when it is called, not when the
// party is wired: a feature above is wired after it. A nil one is that feature
// off, and its comment gives the answer then. The hooks of the follow side and
// of the spot side are their own types, embedded: FollowHooks (follow.go) and
// SpotsHooks (spots.go).
type Hooks struct {
	// StoreOpen reports whether a private store session is opening or open (the
	// store's active): false. A store left open by an earlier session still
	// counts, whatever this hook says (Self.StoreType).
	StoreOpen func() bool
	// WorkshopCall reports whether a workshop's town spell holds the bot at now:
	// its town spell, before its first spell, or with its hunting spell over
	// (the present workshops() && (ws.town || ws.until.IsZero() || huntOver)):
	// false.
	WorkshopCall func(now time.Time) bool
	// ArenaTrip reports whether the bot's arena trip is under way (pvp's arena
	// trip, the one pvp reads as Hooks.ArenaActive): false.
	ArenaTrip func() bool
	// Hunted is the player the bot hunts (the fight rule "hunt") and the one it
	// attacked last, 0 for none (playerhunting's hunted and engaged): 0, 0.
	Hunted func() (hunted, engaged int32)

	FollowHooks
	SpotsHooks
	FareHooks
}

// Deps is what New takes. FollowDeps and SpotsDeps are the dependencies of the
// two sides in their own files.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the panel's link (the party slot, the
	// leaders and listed members, why the slot was cleared), the claim table,
	// the markers and the chat log.
	Cfg *botclient.BrainConfig
	// Orders carries the withdrawal and the reply the party asks for; nil is
	// orders off, and both are then no-ops: nothing is sent for them (the
	// panel-orders hand-off, docs/new-brain/party.md).
	Orders *orders.Orders
	// Spots reweighs and gives back the spot; nil is spots off, neither.
	Spots *spots.Spots
	// Death resets the leader watch; nil is death off, nothing to reset.
	Death *death.Death
	// Trip says whether the bot's gatekeeper trip is planned or under way and
	// whether it is a member's; nil is trip off, none.
	Trip *trip.Trip
	// Pvp says whether the bot stands in an arena and which phase its duel is
	// in; nil is pvp off, neither.
	Pvp *pvp.Pvp
	// TownHops says whether a rotating town bot is in its town spell; nil is
	// townhops off, it never is.
	TownHops *townhops.TownHops
	// Allow reports whether the kernel's pacer lets the frame a go out at now
	// (its gate's bucket); nil: it does, the kernel's send checks the gate
	// again at the write.
	Allow func(a Action, now time.Time) bool
	// React brings the next decision forward by a reaction delay, the kernel's
	// wakeBy(now + reactDelay): nil does nothing.
	React func(now time.Time)

	FollowDeps
	SpotsDeps
	FareDeps
}

// Party is the party feature of one bot: the lead, the slot, the players, the
// call and the channel here, the follow side and the spot side in follow.go and
// spots.go. The brain's goroutine owns it, and every value it keeps; the panel's
// link maps it writes (the slot, the leaders, the listed members) are the
// process's contract (#1091): the link has no lock on them, the brain's goroutine
// is their only reader and writer, and the panel sees them through the published
// status board, never by reading these fields.
type Party struct {
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	orders *orders.Orders
	spots  *spots.Spots
	death  *death.Death
	trip   *trip.Trip
	pvp    *pvp.Pvp
	hops   *townhops.TownHops
	allow  func(a Action, now time.Time) bool
	react  func(now time.Time)
	hooks  Hooks

	// lead is a lead bot's invitations and oustings, its join queue and a join
	// bot's handover (lead.go). It lasts the session: a new session invites its
	// listed members afresh and starts with an empty join queue.
	lead lead
	// answered is set when the bot sent an answer to an invitation and cleared by
	// the next party window (slot.go): a slot cleared on a window with no answer of
	// its own is a handover to a player.
	answered bool

	follow follow
	side   spotSide
	fare   fareSide
	// member is where a join member has stood against its leader (memberwalk.go).
	member memberWalk
	// away is what a join member did since it was last in range of its leader
	// (behindlog.go).
	away behindLog
	// fight is what a bot of a bot party saw of its party's fight, read by its
	// death record (fightlog.go).
	fight fightLog
}

// New is the party of the bot in d.World. The holds are made here: kit.Holds
// writes into its map.
func New(d Deps) *Party {
	p := &Party{
		w: d.World, p: d.Persona, cfg: d.Cfg, orders: d.Orders, spots: d.Spots, death: d.Death, trip: d.Trip,
		pvp: d.Pvp, hops: d.TownHops, allow: d.Allow, react: d.React,
		lead: lead{heard: kit.Holds[string]{}, retry: kit.Holds[string]{}},
	}
	p.follow = newFollow(p, d.FollowDeps)
	p.side = newSpotSide(p, d.SpotsDeps)
	p.fare.d = d.FareDeps
	return p
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (p *Party) Hooks() *Hooks {
	if p == nil {
		return nil
	}
	return &p.hooks
}

// active reports whether p has what a decision needs: a world, a persona and
// the configuration.
func (p *Party) active() bool { return p != nil && p.w != nil && p.p != nil && p.cfg != nil }

// permits reports whether the pacer lets a go out at now.
func (p *Party) permits(a Action, now time.Time) bool {
	return p.allow == nil || p.allow(a, now)
}

// reacts brings the next decision forward by a reaction delay.
func (p *Party) reacts(now time.Time) {
	if p.react != nil {
		p.react(now)
	}
}

// slot is the bot's party slot: the lead or join its panel link holds, the zero
// Command for none and for a brain with no link.
func (p *Party) slot() Command {
	if l := p.cfg.Link(); l != nil {
		return l.Party()
	}
	return Command{}
}

// slotNames reports whether slot names name: a join's leader or listed member,
// or a lead's listed member (a copy of view's, as partybuffer's).
func slotNames(slot Command, name string) bool {
	return slices.Contains(strings.Fields(slot.Arg), name)
}

// slotLeader is the leader a join names, its first name (a copy of view's).
func slotLeader(c Command) string {
	name, _, _ := strings.Cut(c.Arg, " ")
	return name
}
