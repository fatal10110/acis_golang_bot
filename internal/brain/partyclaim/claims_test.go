package partyclaim

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	self   int32 = 0x10000001
	other  int32 = 0x10000002
	leader       = "Leader"
	player       = "Player"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// bot is the claims of the bot self, with a table another bot (other) shares.
func bot(t *testing.T) (*Claims, *botclient.PartyClaims, *botclient.World) {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	table := botclient.NewPartyClaims()
	return New(table, w), table, w
}

func holds(table *botclient.PartyClaims, bot int32) string {
	l, _, _ := table.HeldBy(bot)
	return l
}

func TestTidy(t *testing.T) {
	timeout := botclient.PartyInviteTimeout
	for _, tt := range []struct {
		name  string
		at    time.Duration // the claim's age at tidy
		inGrp bool
		ask   string
		hold  string // the leader the bot holds after, "" for none
	}{
		{"fresh claim kept", timeout - time.Nanosecond, false, "", leader},
		{"the timeout gives it back", timeout, false, "", ""},
		{"an old claim in a party is kept", 10 * timeout, true, "", leader},
		{"the room join asked is kept", 10 * timeout, false, leader, leader},
		{"another room's leader does not keep it", 10 * timeout, false, "Other", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, table, w := bot(t)
			table.Claim(leader, self, t0)
			if tt.inGrp {
				w.Party.LeaderID = 7
			}
			c.Ask().Leader = tt.ask
			c.Tidy(t0.Add(tt.at))
			if got := holds(table, self); got != tt.hold {
				t.Errorf("holds %q, want %q", got, tt.hold)
			}
		})
	}
}

func TestPartyEnded(t *testing.T) {
	c, table, _ := bot(t)
	table.Claim(leader, self, t0)
	c.PartyEnded()
	if table.Held() != 0 {
		t.Error("the claim outlived the party")
	}
	// A pending claim is kept, its mark dropped: it lapses like any claim.
	table.ClaimPending(player, self, t0)
	c.PartyEnded()
	if got := holds(table, self); got != player {
		t.Errorf("a pending claim holds %q after the window, want %q", got, player)
	}
	c.PartyEnded()
	if table.Held() != 0 {
		t.Error("a settled claim outlived the next window")
	}
}

func TestReleaseGivesBackTheClaimAndTheRoom(t *testing.T) {
	c, table, _ := bot(t)
	table.Claim(leader, self, t0)
	if !table.ClaimRoom(player, self, 3) {
		t.Fatal("the room join was refused")
	}
	c.Release()
	c.Release()
	if table.Held() != 0 {
		t.Error("the claim was kept")
	}
	if !table.ClaimRoom(player, other, 3) {
		t.Error("the room join was kept")
	}
}

func TestReadsTheBotsIDAtTheCall(t *testing.T) {
	// The world learns the bot's id at the entry, after the brain is built.
	w, _ := botclient.NewWorld(botclient.Self{}, t0)
	table := botclient.NewPartyClaims()
	c := New(table, w)
	w.Self.ObjectID = self
	table.Claim(leader, self, t0)
	c.Release()
	if table.Held() != 0 {
		t.Error("the claim of the bot that entered later was kept")
	}
}

// TestNilReceivers calls each exported method of the package's types on a nil
// receiver, and on claims with no table or no world: the claims of a brain
// with none do nothing.
func TestNilReceivers(t *testing.T) {
	var c *Claims
	c.Tidy(t0)
	c.PartyEnded()
	c.Release()
	if c.Ask() != nil {
		t.Error("a nil Claims has a room cell")
	}
	if got := c.Ask().Asked(); got != "" {
		t.Errorf("a nil room cell asks %q", got)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	for _, c := range []*Claims{New(nil, w), New(botclient.NewPartyClaims(), nil)} {
		c.Tidy(t0)
		c.PartyEnded()
		c.Release()
	}
}
