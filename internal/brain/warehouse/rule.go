package warehouse

import (
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Rule is rule "warehouse", a town errand: with a request from Persona.Warehouse.Want
// (or a queued private one, Queue), the bot walks to the nearest warehouse keeper,
// talks to it, follows its pages to the clan (or private) warehouse link, opens the
// warehouse and sends one request per open, the withdrawal before the deposit. Opens
// are at least a minute apart, except the deposit after its own withdrawal, and one
// request goes out per open, after its list; links pass the bypass gate, legs and
// clicks the frame pacer, a visit spending at most the visit clicks. In combat it
// yields. Off: no match.
func (w *Warehouse) Rule(now time.Time) (Action, bool) {
	if !w.on() || w.d.World.Self.InCombat {
		return Action{}, false
	}
	h := &w.d.Hooks
	// The sources start in the present brain's order, each only while no request
	// runs: the stash, the project, the chain, the second set.
	if !w.running {
		w.queueStash(now)
	}
	for _, queue := range []func(time.Time){h.QueueProject, h.QueueChain, h.QueueSetFetch} {
		if !w.running && queue != nil {
			queue(now)
		}
	}
	if !w.running && !w.start(now) {
		return Action{}, false
	}
	from, marks := w.from, len(w.noPrivate)
	a, ok := w.Step(now)
	if !w.running && len(w.noPrivate) > marks && w.d.Unlinked != nil {
		// A keeper whose pages link no private warehouse (a freightman): the
		// source whose request it was asks again at once, as the valuables' round
		// does, and its request runs at the next keeper.
		w.d.Unlinked(from, now)
		if w.running {
			return w.Step(now)
		}
	}
	return a, ok
}

// Step steps the running request, under rule "warehouse" or the rule that started
// it, with the rule's pacing. Off, or none running: no match.
func (w *Warehouse) Step(now time.Time) (Action, bool) {
	if !w.on() || !w.running {
		return Action{}, false
	}
	v := &w.v
	switch w.step {
	case stepOpening, stepSent:
		if v.Waiting(now) {
			return Action{}, true
		}
		// Unanswered: a silent refusal. The request ends and the next open waits
		// longer.
		w.timeouts++
		w.giveUp(w.step.errandStep(), errand.ReasonUnanswered)
		w.fail(botclient.WarehouseTimeout, 0, now)
		return Action{}, false
	case stepListed:
		return w.request(now)
	}
	if v.Opened() {
		return w.link(now)
	}
	a, ok := w.d.Visitor.Approach(v, now)
	if !ok {
		w.giveUp(errand.StepTalk, v.Why())
		w.shunned.Set(v.NPCID(), now.Add(errand.ShunFor))
		w.fail(botclient.WarehouseUnreachable, 0, now)
		return Action{}, false
	}
	return a, true
}

// openLink is the link of the open page that opens the transaction under way at
// keeper obj, "" for none: the clan link, or the private deposit link (DepositP,
// exact) or the first private withdrawal link (WithdrawP, a prefix;
// folk_warehouse.go warehouseCommand).
func (w *Warehouse) openLink(obj int32) string {
	d := &w.d.World.Dialog
	if !w.req.Private {
		cmd := "WithdrawC"
		if w.depositing() {
			cmd = "DepositC"
		}
		if cmd = errand.NPCBypass(obj, cmd); d.Has(cmd) {
			return cmd
		}
		return ""
	}
	if w.depositing() {
		if cmd := errand.NPCBypass(obj, "DepositP"); d.Has(cmd) {
			return cmd
		}
		return ""
	}
	withdraw := errand.NPCBypass(obj, "WithdrawP")
	for _, l := range d.Links {
		if strings.HasPrefix(l, withdraw) {
			return l
		}
	}
	return ""
}

// link is the next link of the keeper's open page: the open link (openLink) once an
// open is due, else a "Chat" link not followed yet. A keeper whose first page leads
// to no open link has no warehouse of the kind: it is marked (noClan, noPrivate) and
// the request ends, to be asked again at another keeper. A private request ended so
// sets no retry time: no open went out.
func (w *Warehouse) link(now time.Time) (Action, bool) {
	v := &w.v
	if cmd := w.openLink(v.Obj()); cmd != "" {
		if !w.OpenDue(now) {
			return Action{}, true
		}
		w.next = stepOpening
		return errand.BypassTo(v.Obj(), cmd), true
	}
	if len(w.chats) < chatLinks {
		for _, l := range w.d.World.Dialog.Links {
			if strings.HasPrefix(l, errand.NPCBypass(v.Obj(), "Chat ")) && !strings.HasSuffix(l, " 0") && !slices.Contains(w.chats, l) {
				w.chats = append(w.chats, l)
				return errand.BypassTo(v.Obj(), l), true
			}
		}
	}
	if !w.firstPage && len(w.chats) < chatLinks {
		// A second page without the link: back to the first for the next.
		v.Reopen(false)
		return w.d.Visitor.Approach(v, now)
	}
	if w.req.Private {
		if w.noPrivate == nil {
			w.noPrivate = make(map[int32]bool)
		}
		w.noPrivate[v.NPCID()] = true
		w.giveUp(errand.StepPage, errand.ReasonNoLink)
		w.endAll(botclient.WarehouseUnreachable, 0, now)
		return Action{}, false
	}
	if w.noClan == nil {
		w.noClan = make(map[int32]bool)
	}
	w.noClan[v.NPCID()] = true
	w.giveUp(errand.StepPage, errand.ReasonNoLink)
	w.fail(botclient.WarehouseUnreachable, 0, now)
	return Action{}, false
}

// stock is an item a request may pick rows from.
type stock struct{ object, item, count int32 }

// request is the request of the fresh list, or ends the transaction when the list
// or a check leaves nothing to send.
func (w *Warehouse) request(now time.Time) (Action, bool) {
	stocks := make([]stock, 0, len(w.list))
	for _, it := range w.list {
		stocks = append(stocks, stock{it.ObjectID, it.TemplateID, it.Count})
	}
	// A private list the bot only looks at is a withdraw list: what a buyer asks
	// for comes out of it in the same open (#1596).
	if w.req.Private && w.req.Look {
		want := w.takeBack(w.list, now)
		if rows := pickRows(want, stocks); len(rows) > 0 {
			w.req.Look, w.req.Withdraw, w.taking, w.rows = false, want, true, rows
			return requestAction(botclient.ActWarehouseWithdraw, opcode.GameClientSendWarehouseWithdraw, rows, w.v.Obj()), true
		}
	}
	if w.req.Look {
		w.endTransaction(botclient.WarehouseListed, 0, now)
		return Action{}, false
	}
	if !w.depositing() {
		rows := pickRows(w.req.Withdraw, stocks)
		if len(rows) == 0 {
			w.endTransaction(botclient.WarehouseNothing, 0, now)
			return Action{}, false
		}
		w.rows = rows
		return requestAction(botclient.ActWarehouseWithdraw, opcode.GameClientSendWarehouseWithdraw, rows, w.v.Obj()), true
	}
	rows, o, msg := w.depositRows(stocks)
	if o != botclient.WarehouseNone {
		w.giveUpDeposit(errand.StepList, o)
		w.endTransaction(o, msg, now)
		return Action{}, false
	}
	w.rows = rows
	return requestAction(botclient.ActWarehouseDeposit, opcode.GameClientSendWarehouseDeposit, rows, w.v.Obj()), true
}

// requestAction is the frame of a request of rows to keeper obj.
func requestAction(kind botclient.ActionKind, op byte, rows []botwire.WarehouseRow, obj int32) Action {
	var a Action
	a.SetKind(kind)
	a.SetPayload(botwire.EncodeWarehouseRequest(op, rows))
	a.SetObject(obj)
	return a
}

// pickRows picks the rows of want from stocks, in want's order then stocks', each
// count no more than stocks holds, a row naming an object that object only, at most
// maxRows.
func pickRows(want []Row, stocks []stock) []botwire.WarehouseRow {
	var rows []botwire.WarehouseRow
	for _, r := range want {
		left := r.Count
		for _, s := range stocks {
			if s.item != r.TemplateID || s.count <= 0 || (r.Count > 0 && left <= 0) || (r.Object != 0 && s.object != r.Object) {
				continue
			}
			n := s.count
			if r.Count > 0 {
				n = min(n, left)
				left -= n
			}
			if len(rows) == maxRows {
				return rows
			}
			rows = append(rows, botwire.WarehouseRow{Object: s.object, Item: s.item, Count: n})
		}
	}
	return rows
}

// depositRows picks the deposit's rows from stocks and checks them: no open trade,
// a slot for each new kind while the warehouse contents are known (rows of new kinds
// past the free slots are left out; a clan warehouse has clanSlots, a private one
// privateSlots or, for a dwarf, dwarfSlots), and adena for the fee on top of any adena
// deposited. A failed check is its outcome.
func (w *Warehouse) depositRows(stocks []stock) ([]botwire.WarehouseRow, Outcome, int32) {
	world := w.d.World
	if world.Trade.Open() {
		return nil, botclient.WarehouseRefused, msgAlreadyTrading
	}
	rows := pickRows(w.req.Deposit, stocks)
	if len(rows) == 0 {
		return nil, botclient.WarehouseNothing, 0
	}
	if st := w.statusOf(w.req); st.Known {
		free := clanSlots - len(st.Contents)
		if w.req.Private {
			free = privateSlots - len(st.Contents)
			if world.Self.Race == botclient.RaceDwarf {
				free = dwarfSlots - len(st.Contents)
			}
		}
		kept := rows[:0]
		for _, r := range rows {
			if merges(r, st.Contents) {
				kept = append(kept, r)
			} else if free > 0 {
				free--
				kept = append(kept, r)
			}
		}
		if rows = kept; len(rows) == 0 {
			return nil, botclient.WarehouseFull, 0
		}
	}
	need := int64(fee) * int64(len(rows))
	for _, r := range rows {
		if r.Item == adenaID {
			need += int64(r.Count)
		}
	}
	if int64(view.Carried(world, adenaID)) < need {
		return nil, botclient.WarehouseShort, 0
	}
	return rows, botclient.WarehouseNone, 0
}

// merges reports whether deposit row r joins a stack the warehouse holds, taking no
// slot: a template it holds, stackable as far as the counts tell (more than one on
// either side). A count of one on both sides is counted as a new slot.
func merges(r botwire.WarehouseRow, contents []botclient.WarehouseItem) bool {
	return slices.ContainsFunc(contents, func(it botclient.WarehouseItem) bool {
		return it.TemplateID == r.Item && (it.Count > 1 || r.Count > 1)
	})
}

// carriedStock is what the bot carries that a deposit may pick from: its unequipped
// items, by object id.
func (w *Warehouse) carriedStock() []stock {
	var stocks []stock
	for _, it := range w.d.World.Inventory.Items {
		if !it.Equipped {
			stocks = append(stocks, stock{it.ObjectID, it.TemplateID, it.Count})
		}
	}
	slices.SortFunc(stocks, func(a, b stock) int { return int(a.object) - int(b.object) })
	return stocks
}
