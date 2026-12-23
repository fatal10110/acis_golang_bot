package warehouse

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// Sent records a packet of the errand that went out at now (the sent hook whSent): a
// click or a bypass acting on the keeper, and the request. The open link starts the
// wait for its list, the request the wait for its answer. Off: nothing.
func (w *Warehouse) Sent(a Action, now time.Time) {
	if !w.on() || !w.running || w.v.Obj() == 0 || a.Object() != w.v.Obj() {
		return
	}
	v := &w.v
	v.Sent(a, now)
	switch a.Kind() {
	case botclient.ActTalk:
		w.talked = true
	case botclient.ActBypass:
		if w.next == stepOpening {
			w.step, w.openedAt, w.exempt = stepOpening, now, false
			v.Await(now.Add(replyTimeout))
		}
		w.next = stepTalk
	case botclient.ActWarehouseDeposit, botclient.ActWarehouseWithdraw:
		w.step = stepSent
		v.Await(now.Add(replyTimeout))
	}
}

// Event moves the errand on with the server's answer ev (the handler "warehouse"):
// the keeper's page, the two lists, a refusal or the warehouse's empty answer, and
// the inventory update that moves the rows. Any other event is none of its. Off:
// nothing.
func (w *Warehouse) Event(ev botclient.Event, now time.Time) {
	if !w.on() || !w.running {
		return
	}
	switch m := ev.(type) {
	case botclient.NpcHtmlMessage:
		if w.step == stepTalk && w.v.Page(m) {
			w.firstPage, w.talked = w.talked, false
		}
	case botclient.WarehouseDepositList:
		if w.step == stepOpening && w.depositing() && m.Type == w.listType() {
			w.list, w.step = m.Items, stepListed
			w.v.Await(time.Time{})
		}
	case botclient.WarehouseWithdrawList:
		if w.step == stepOpening && !w.depositing() && m.Type == w.listType() {
			w.list, w.step = m.Items, stepListed
			w.v.Await(time.Time{})
			st := w.statusOf(w.req)
			st.Contents, st.Known = slices.Clone(m.Items), true
		}
	case botclient.SystemMessage:
		w.message(m.ID, now)
	case botclient.InventoryUpdate:
		if w.step != stepSent || !w.movedRows(m) {
			return
		}
		w.timeouts = 0
		w.trackContents()
		if w.req.Private && w.depositing() {
			// The valuables round, its off-round errand and the half-speed stash deposit
			// privately; the counter counts them all, as the present brain does.
			w.d.Metrics.ValuablesDeposited()
		}
		w.endTransaction(botclient.WarehouseDone, 0, now)
	}
}

// message handles the system message id of the server's answer.
func (w *Warehouse) message(id int32, now time.Time) {
	if w.step == stepTalk && id == msgAlreadyTrading && len(w.chats) > 0 {
		// The request gate refused a "Chat" link (network/bypass.go,
		// folk_bypass.go): a refusal, not a keeper without the link.
		w.giveUp(errand.StepLink, errand.ReasonRefused)
		w.fail(botclient.WarehouseRefused, id, now)
		return
	}
	if w.step != stepOpening && w.step != stepSent {
		return
	}
	switch {
	case id == msgNoItemDepositedInW && w.step == stepOpening && !w.depositing():
		w.timeouts = 0
		st := w.statusOf(w.req)
		st.Contents, st.Known = nil, true
		w.endTransaction(botclient.WarehouseEmpty, 0, now)
	case slices.Contains(refusals, id):
		w.timeouts = 0
		w.giveUp(w.step.errandStep(), errand.ReasonRefused)
		w.endTransaction(botclient.WarehouseRefused, id, now)
	}
}

// movedRows reports whether update u moved the request's rows: a deposit changes or
// removes one of their objects, a withdrawal adds or changes an item of one of their
// templates.
func (w *Warehouse) movedRows(u botclient.InventoryUpdate) bool {
	for _, c := range u.Changes {
		for _, r := range w.rows {
			if w.depositing() && c.Item.ObjectID == r.Object || !w.depositing() && c.State != botclient.ItemRemoved && c.Item.TemplateID == r.Item {
				return true
			}
		}
	}
	return false
}

// trackContents applies the rows the server just moved to the known contents: a
// withdrawal takes its counts off, a deposit adds to a stack it merges into or adds a
// row of its kind, a private one with the item's object id and enchant (from the
// deposit list).
func (w *Warehouse) trackContents() {
	st := w.statusOf(w.req)
	if !st.Known {
		return
	}
	for _, r := range w.rows {
		if !w.depositing() {
			for i := range st.Contents {
				if st.Contents[i].ObjectID == r.Object {
					st.Contents[i].Count -= r.Count
				}
			}
			continue
		}
		if i := slices.IndexFunc(st.Contents, func(it botclient.WarehouseItem) bool { return merges(r, []botclient.WarehouseItem{it}) }); i >= 0 {
			st.Contents[i].Count += r.Count
			continue
		}
		it := botclient.WarehouseItem{TemplateID: r.Item, Count: r.Count}
		if w.req.Private {
			it.ObjectID = r.Object
			if i := slices.IndexFunc(w.list, func(l botclient.WarehouseItem) bool { return l.ObjectID == r.Object }); i >= 0 {
				it.Enchant = w.list[i].Enchant
			}
		}
		st.Contents = append(st.Contents, it)
	}
	st.Contents = slices.DeleteFunc(st.Contents, func(it botclient.WarehouseItem) bool { return it.Count <= 0 })
}
