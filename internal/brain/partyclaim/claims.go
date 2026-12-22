package partyclaim

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// Claims is one bot's part in the claim table of its process.
type Claims struct {
	table *botclient.PartyClaims
	world *botclient.World
	// ask is the room join the bot asked, written by partyrooms and read here
	// (Tidy). It is the cell of this bot's brain: nothing is shared with
	// another brain.
	ask facts.RoomAsk
}

// New returns the claims of the bot of world w over table, which a bot of a
// process with no claim table (a nil table) has none of: its methods do
// nothing. The bot's object id is read from w at each call: the world learns
// it at the entry, after the brain is built.
func New(table *botclient.PartyClaims, w *botclient.World) *Claims {
	return &Claims{table: table, world: w}
}

// active reports whether the claims have a table and a world to act on.
func (c *Claims) active() bool { return c != nil && c.table != nil && c.world != nil }

// Ask is the room join the bot asked, the fact Tidy reads: partyrooms, the
// layer above, writes its Leader when it sends a room join and clears it when
// the invitation came or its wait ran out. Nil for a nil Claims.
func (c *Claims) Ask() *facts.RoomAsk {
	if c == nil {
		return nil
	}
	return &c.ask
}

// Tidy gives back a claim the server did not answer with a party window within
// botclient.PartyInviteTimeout, so that no claim outlives its invitation: the
// invitation lapsed, or the server refused the join (a busy inviter, a full
// party). A claim the bot joined a party with is kept until that party ends
// (PartyEnded). A room join waits its own invitation and gives its claim back
// itself, so a claim held for the leader of the room join asked is kept.
func (c *Claims) Tidy(now time.Time) {
	if !c.active() || c.world.Party.In() {
		return
	}
	self := c.world.Self.ObjectID
	if leader, at, ok := c.table.HeldBy(self); ok && leader != c.ask.Asked() && now.Sub(at) >= botclient.PartyInviteTimeout {
		c.table.Release(self)
	}
}

// PartyEnded gives the claim back on PartySmallWindowDeleteAll: the bot left
// its party, the party ended, or its leader changed. The server sends a leader
// change as PartySmallWindowDeleteAll then PartySmallWindowAll to every member
// (party Registry.changeLeader), so a claim never follows a new leader: the
// bot stays in the party unclaimed unless its handover step claims the new
// leader. A pending claim is kept, its mark dropped: the window answers the
// bot's own withdrawal (party/party.go remove), and the claim lapses in Tidy
// unless the player's invitation comes.
func (c *Claims) PartyEnded() {
	if !c.active() {
		return
	}
	if c.table.Settle(c.world.Self.ObjectID) {
		return
	}
	c.Release()
}

// Release gives back the leader the bot holds and the room join it holds, if
// any: when its party ends or its leader changes, and when the brain stops.
// Giving back what is not held changes nothing, so it may run twice.
func (c *Claims) Release() {
	if !c.active() {
		return
	}
	self := c.world.Self.ObjectID
	c.table.Release(self)
	c.table.ReleaseRoom(self)
}
