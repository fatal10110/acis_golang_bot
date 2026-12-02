package botclient

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestPartyKeepersCommand checks Command.Keepers (#1008): valid on a lead
// only, and a Keepers lead invites under loot rule 0, finders keepers, where
// a plain one invites by turn (D27).
func TestPartyKeepersCommand(t *testing.T) {
	for _, tt := range []struct {
		c    Command
		want bool
	}{
		{Command{Kind: CommandLead, Arg: "Abel", Keepers: true}, true},
		{Command{Kind: CommandJoin, Arg: "Abel", Keepers: true}, false},
		{Command{Kind: CommandUnparty, Keepers: true}, false},
		{Command{Kind: CommandStay, Keepers: true}, false},
	} {
		if got := tt.c.valid(); got != tt.want {
			t.Errorf("%+v valid = %v, want %v", tt.c, got, tt.want)
		}
	}
	for _, tt := range []struct {
		keepers bool
		loot    int32
	}{{false, lootByTurn}, {true, lootFindersKeepers}} {
		b, _, out := clearBrain(t, Command{Kind: CommandLead, Arg: "Abel", Keepers: tt.keepers}, nil, Persona{})
		decideAt(t, b, 0, 2*time.Second)
		fs := framesOf(out, opGameRequestJoinParty)
		if want := botwire.EncodeRequestJoinParty("Abel", tt.loot); len(fs) != 1 || !bytes.Equal(fs[0], want) {
			t.Fatalf("keepers %v: invitations % x, want one % x", tt.keepers, fs, want)
		}
	}
}

// TestPartyWorkshopJoinsKeepersOnly checks a workshop accepts its join
// slot's leader's invitation under finders keepers only, never a by-turn
// one (#1008); another bot accepts either.
func TestPartyWorkshopJoinsKeepersOnly(t *testing.T) {
	for _, tt := range []struct {
		name     string
		workshop bool
		loot     int32
		want     []byte
	}{
		{"workshop, finders keepers", true, lootFindersKeepers, acceptFrame},
		{"workshop, by turn", true, lootByTurn, declineFrame},
		{"farmer, by turn", false, lootByTurn, acceptFrame},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newTripBrain(t)
			if tt.workshop {
				b = newWorkshopBrain(t, 30*time.Minute, 20*time.Minute)
			}
			l := newSlotLink(standing{})
			l.party = Command{Kind: CommandJoin, Arg: "Lead"}
			b.cfg.link = l
			now := at(time.Second)
			b.world.Prompts.Party = PartyInvite{Open: true, Requester: "Lead", Loot: tt.loot, At: now}
			a, ok := b.rulePrompt(now)
			if !ok || !bytes.Equal(a.payload, tt.want) {
				t.Fatalf("rulePrompt = % x, %v; want % x", a.payload, ok, tt.want)
			}
		})
	}
}

// TestPartyCall checks why a preset holds the bot out of its farming phase
// (Status.PartyCall, #1008): a workshop before its first spell, in its town
// spell or with its hunting spell over, not in its hunting spell; a store; a
// pvp bot's arena trip or hunt.
func TestPartyCall(t *testing.T) {
	const hunt, town = 30 * time.Minute, 20 * time.Minute
	now := at(time.Second)
	tests := []struct {
		name string
		ws   bool
		set  func(b *Brain)
		at   time.Time
		want string
	}{
		{name: "workshop before its first spell", ws: true, set: func(*Brain) {}, at: now, want: "town spell"},
		{name: "workshop in its hunting spell", ws: true, set: func(b *Brain) { b.ws.until = now.Add(hunt) }, at: now},
		{name: "workshop with its hunting spell over", ws: true, set: func(b *Brain) { b.ws.until = now.Add(hunt) }, at: now.Add(hunt), want: "town spell"},
		{name: "workshop in its town spell", ws: true, set: func(b *Brain) { b.ws.town, b.ws.until = true, now.Add(town) }, at: now, want: "town spell"},
		{name: "farmer", set: func(*Brain) {}, at: now},
		{name: "store", set: func(b *Brain) { b.world.Self.StoreType = 1 }, at: now, want: "store"},
		{name: "arena trip", set: func(b *Brain) { b.pvp.arena.since = now }, at: now, want: "arena"},
		{name: "hunt", set: func(b *Brain) { b.lastRule = "hunt" }, at: now, want: "hunt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTripBrain(t)
			if tt.ws {
				b = newWorkshopBrain(t, hunt, town)
			}
			tt.set(b)
			if got := b.partyCall(tt.at); got != tt.want {
				t.Fatalf("partyCall = %q, want %q", got, tt.want)
			}
		})
	}
}
