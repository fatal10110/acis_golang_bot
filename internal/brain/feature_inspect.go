package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
)

// inspect is one of the five packages every brain holds (docs/new-brain.md
// section 1): its entry has no feature, wire runs for every set, and it has no
// always part. Its calls are the brain's part of botclient's inspect.go.
func init() {
	register(featureEntry{
		place: "inspect",
		tags:  []string{"inspect"},
		wire:  wireInspect,
	})
}

// wireInspect wires the panel's inspect: the mail arm's inspect, the wake's
// first call that sends its RequestItemList or answers it stale, the loop's
// deadline, the ItemList that answers it fresh, and the answer when the
// session ends. The facts of the features above (the visits that hold the
// request, the ledger, the workshop, the project, the shadow) are the hooks
// those features set through peek[*inspect.Inspect](b, "inspect").Hooks().
//
// The request goes through the kernel's send as any frame does, so the
// pacer's frame bucket bounds it, and it is of no rule: the wake that sends it
// is no decision. "inspect" is the first handler of the inventory arm: the
// answer reads the shadow's mana stamps before the shadow restamps them.
func wireInspect(b *Brain) {
	i := valueOf(b, "inspect", func() *inspect.Inspect {
		return inspect.New(inspect.Deps{
			World:     b.world,
			Send:      b.send,
			Appearing: func() bool { return b.appearing },
			Logout:    &b.logout.Logout,
		})
	})
	b.inspect = i.Asked
	b.wakeFirst = append(b.wakeFirst, i.Wake)
	b.loopDue = append(b.loopDue, i.Due)
	// The name sits in the arm the four inventory kinds share: the handler
	// declares all four and answers on the ItemList alone.
	b.handle("inspect", func(ev any, now time.Time) {
		if _, ok := ev.(botclient.ItemList); ok {
			i.Listed(now)
		}
	}, botclient.ItemList{}, botclient.BuyList{}, botclient.SellList{}, botclient.InventoryUpdate{})
	b.ends = append(b.ends, i.End)
}
