package orders

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
)

// TestHeardRoutes holds the line's filters and routes to the present
// Brain.heard: who is heard, which line is a command and where each goes.
func TestHeardRoutes(t *testing.T) {
	const party = botclient.FeatureParty
	tests := []struct {
		name string
		say  botclient.CreatureSay
		// slot is a party slot held, duels the persona taking duels.
		slot, duels bool
		// want: what the hooks saw, as "hook:name".
		want string
		// stays is whether the GM's line was obeyed (the bot is ordered to stay).
		stays bool
	}{
		{name: "a GM's stay is obeyed", say: whisper(gmID, gmName, "stay"), stays: true},
		{name: "a player's stay is refused and is no chat", say: whisper(pcID, pcName, "stay")},
		{name: "a plain whisper is offered to the responder", say: whisper(pcID, pcName, "hi"), want: "whisper:" + pcName},
		{name: "a GM's chat is offered too", say: whisper(gmID, gmName, "how are you"), want: "whisper:" + gmName},
		{name: "the all channel is not heard", say: botclient.CreatureSay{ObjectID: gmID, Type: botclient.ChatAll, Name: gmName, Text: "stay"}},
		{name: "the bot's own line", say: whisper(selfID, "Bot", "stay")},
		{name: "the echo of its whisper", say: whisper(gmID, "->"+gmName, "stay")},
		{name: "no speaker", say: whisper(0, gmName, "stay")},
		{name: "a join with no slot is chat", say: whisper(pcID, pcName, "join"), want: "whisper:" + pcName},
		{name: "a join with a slot goes to the party", say: whisper(pcID, pcName, "join"), slot: true, want: "join:" + pcName},
		{name: "a duel for a persona that takes none is chat", say: whisper(pcID, pcName, "duel"), want: "whisper:" + pcName},
		{name: "a duel for one that takes it", say: whisper(pcID, pcName, "duel"), duels: true, want: "duel:" + pcName},
		{name: "a craft order of any player goes to crafting", say: whisper(pcID, pcName, "craft sword 2"), want: "craft:heard " + pcName},
		{name: "a clan line goes to crafting", say: botclient.CreatureSay{ObjectID: pcID, Type: botclient.ChatClan, Name: pcName, Text: "craft sword"}, want: "clan:" + pcName},
		{name: "an invite me of a player takes the player path", say: whisper(pcID, pcName, "invite me"), want: "inviteme:" + pcName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 1<<botclient.FeaturePanelOrders|1<<party)
			if tt.duels {
				r.cfg.Persona.Features |= 1 << botclient.FeatureDuels
				r.cfg.Persona.PvP.Duels = true
			}
			if tt.slot {
				r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Mate"})
			}
			o := r.orders()
			o.Heard(tt.say, t0)
			var got string
			switch {
			case len(r.c.whispers) > 0:
				got = "whisper:" + r.c.whispers[0]
			case len(r.c.joins) > 0:
				got = "join:" + r.c.joins[0]
			case len(r.c.duels) > 0:
				got = "duel:" + r.c.duels[0]
			case len(r.c.crafts) > 0:
				got = "craft:" + r.c.crafts[0]
			case len(r.c.clan) > 0:
				got = "clan:" + r.c.clan[0]
			case len(r.c.inviteMes) > 0:
				got = "inviteme:" + r.c.inviteMes[0]
			}
			if got != tt.want {
				t.Errorf("hooks saw %q, want %q", got, tt.want)
			}
			if o.Staying() != tt.stays {
				t.Errorf("staying = %t, want %t", o.Staying(), tt.stays)
			}
		})
	}
}

// TestHeardWhisperTaken holds the responder's reply to end a plain whisper's
// route: the chat gets it only when the responder did not take it. The chat is
// a real one with a reply to give, so a reply due is a whisper that reached it.
func TestHeardWhisperTaken(t *testing.T) {
	for _, taken := range []bool{true, false} {
		r := newRig(t, 1<<botclient.FeaturePanelOrders)
		r.cfg.Persona.Chat = botclient.ChatPolicy{Replies: []string{"hi"}, DelayMin: time.Second, DelayMax: time.Second, Total: 5}
		c := chat.New(&r.cfg.Persona.Chat, botclient.NewChatLog(), botnames.Markers{botnames.DefaultMarker}, rand.New(rand.NewPCG(1, 2)), nil)
		r.c.whisperTaken = taken
		r.chat = c
		o := r.orders()
		o.Heard(whisper(pcID, pcName, "hi"), t0)
		if len(r.c.whispers) != 1 {
			t.Fatalf("taken %t: responder asked %d times, want 1", taken, len(r.c.whispers))
		}
		if _, due := c.Due(); due == taken {
			t.Errorf("taken %t: chat reply due %t, want %t", taken, due, !taken)
		}
	}
}

// TestHeardNoAuthority holds a bot with no authority to refuse every command,
// but an invite me, which takes the player path.
func TestHeardNoAuthority(t *testing.T) {
	r := newRig(t, 1<<botclient.FeaturePanelOrders)
	r.cfg.Authority = nil
	o := r.orders()
	o.Heard(whisper(gmID, gmName, "stay"), t0)
	if o.Staying() {
		t.Error("a bot with no authority obeyed")
	}
	o.Heard(whisper(gmID, gmName, "invite me"), t0)
	if len(r.c.inviteMes) != 1 {
		t.Errorf("invite me reached the player path %d times, want 1", len(r.c.inviteMes))
	}
}

// TestOrdersOffHooks holds an Orders with no hook set to the off answers of
// Hooks: every command goes on and nothing panics.
func TestOrdersOffHooks(t *testing.T) {
	r := newRig(t, 1<<botclient.FeaturePanelOrders|1<<botclient.FeatureParty)
	o := New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	for _, text := range []string{"stay", "follow", "assist", "go near", "leave", "logout", "craft sword", "abandon", "invite me", "join", "duel", "hello"} {
		o.Heard(whisper(gmID, gmName, text), t0)
	}
	o.Heard(botclient.CreatureSay{ObjectID: gmID, Type: botclient.ChatClan, Name: gmName, Text: "craft sword"}, t0)
	for _, k := range []botclient.CommandKind{botclient.CommandLead, botclient.CommandJoin, botclient.CommandUnparty, botclient.CommandLeave, botclient.CommandLogout} {
		m := botclient.CommandMail(botclient.Command{Kind: k, Arg: "Mate"}, false)
		o.Command(m, t0)
		<-m.Answer()
	}
	if a, tgt := o.Assist(); a == 0 || tgt != 0 {
		t.Errorf("Assist = %d, %d, want the commander and no target", a, tgt)
	}
}
