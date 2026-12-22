package brain

import (
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The chat feature's entry (docs/new-brain.md section 1): rule "chat" in both
// tables, the wake source of its reply, the send hook that counts it and the
// handler of the whispers it answers.

func init() {
	register(featureEntry{place: "chat", feature: botclient.FeatureChat, tags: []string{"chat"}, wire: wireChat})
}

// echoPrefix starts the name of the echo of the bot's own whisper
// (botclient's echoPrefix, command.go).
const echoPrefix = "->"

func wireChat(b *Brain) {
	c := valueOf(b, "chat", func() *chat.Chat {
		log := b.cfg.Chat()
		if log == nil {
			log = botclient.NewChatLog()
		}
		return chat.New(&b.cfg.Persona.Chat, log, b.cfg.Markers(), b.rng, func(now time.Time) bool {
			return b.pace.Allow(botclient.GateChat, now)
		})
	})
	r := rule{run: c.Rule}
	b.supplyRule(botclient.FeatureChat, "chat", r)
	b.supplyStoreRule(botclient.FeatureChat, "chat", r)
	b.supplySent("chatSent", []botclient.ActionKind{botclient.ActChatReply}, func(_ botclient.Action, now time.Time) { c.Sent(now) })
	b.wakes = append(b.wakes, wakeSource{due: c.Due, spend: c.Spend})
	// heard is the orders' (docs/brain-crossings.md c1: orders calls chat's
	// Heard), which is not written yet: until it lands the chat takes the
	// line itself, with the filters of the present Brain.heard that decide
	// whether a whisper is chat. The orders' PR takes the name over and
	// removes this call.
	handleKind(b, "heard", func(e botclient.CreatureSay, now time.Time) {
		if e.ObjectID == 0 || e.ObjectID == b.world.Self.ObjectID || strings.HasPrefix(e.Name, echoPrefix) || e.Type != botwire.ChatTell {
			return
		}
		p := &b.cfg.Persona
		takesDuels := p.Has(botclient.FeatureDuels) && p.PvP.Duels
		if botclient.WhisperIsCommand(e.Text, view.Slotted(view.Slot(&b.cfg)), takesDuels) {
			return
		}
		c.Heard(e, now)
	})
}
