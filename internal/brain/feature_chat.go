package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
)

// The chat feature's entry (docs/new-brain.md section 1): rule "chat" in both
// tables, the wake source of its reply and the send hook that counts it. The
// whispers it answers are the orders' heard (feature_orders.go), which calls
// chat's Heard.

func init() {
	register(featureEntry{place: "chat", feature: botclient.FeatureChat, tags: []string{"chat"}, wire: wireChat})
}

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
	b.wakes = append(b.wakes, wakeSource{name: "chat", due: c.Due, spend: c.Spend})
}
