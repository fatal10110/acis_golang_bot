package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// The orders feature's entry (docs/new-brain.md section 1): the panel's
// commands and the GM's whispered ones. Its two rows, "command" (both tables)
// and "stay", are present for every set, as the present brain's are, and idle
// without panel orders: the value is built by the always part, but nothing
// reaches it, so a party feature that is on without panel orders sends no
// withdrawal or reply on the new brain (the present brain does: its rows run
// for every persona), as peek answers nil to the party's Reply and Withdraw.
// Everything else runs only for a persona that names panel orders: the mail arm's command, the
// verdict arm, the "heard" handler of CreatureSay (which calls chat's Heard for
// a whisper that is no command), the standing order applied at the session's
// start, the wake's "resolveOrder", the send hook of the reply and combat's
// Assist hook. The hooks of the features above the orders are set by those
// features in their own wire calls (peek[*orders.Orders](b, "orders").Hooks());
// a nil one is that feature off.
func init() {
	register(featureEntry{place: "orders", feature: botclient.FeaturePanelOrders, tags: []string{"orders"}, always: alwaysOrders, wire: wireOrders})
}

// ordersOf is the value of the place: built by the always part for every set,
// and found by wire.
func ordersOf(b *Brain) *orders.Orders {
	return valueOf(b, "orders", func() *orders.Orders {
		return orders.New(orders.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Spots: peek[*spots.Spots](b, "spots"), Chat: peek[*chat.Chat](b, "chat"),
			Verdicts: b.verdicts,
			React:    func(now time.Time) { b.wakeBy(now.Add(b.reactDelay())) },
			// The derived event is emitted from the mail and the verdict arms,
			// outside an event list: its list is the kernel's one handler,
			// which reads no record.
			Logout: func(now time.Time) { b.emit(facts.LogoutOrdered{Commanded: true}, now) },
			Allow:  func(a botclient.Action, now time.Time) bool { return b.pace.Allow(a.Gate(), now) },
		})
	})
}

// alwaysOrders supplies the rows "command" and "stay" for every set, as the
// present brain runs them whatever the persona holds.
func alwaysOrders(b *Brain) {
	o := ordersOf(b)
	r := rule{run: o.Rule}
	b.supplyRule(botclient.FeaturePanelOrders, "command", r)
	b.supplyStoreRule(botclient.FeaturePanelOrders, "command", r)
	b.supplyRule(botclient.FeaturePanelOrders, "stay", rule{run: o.StayRule})
}

func wireOrders(b *Brain) {
	o := ordersOf(b)
	b.command = o.Command
	b.verdict = o.Obey
	b.starts = append(b.starts, o.Start)
	b.supplyCall("resolveOrder", o.Resolve)
	// One hook for the three things the present send does for the orders: a
	// withdrawal or an answer to an invitation ends the withdrawal waiting,
	// and a frame of the reply's kind clears the reply (docs/brain-orders.md,
	// "send": free). The party's own hook of ActLeaveParty is its own.
	b.supplySentEvery("orderReplySent", o.Sent)
	handleKind(b, "heard", o.Heard)
	if h := peek[*combat.Combat](b, "combat").Hooks(); h != nil {
		h.Assist = o.Assist
	}
}
