package warehouse

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// start starts a request when one is due: none running, an open due and the first
// queued private request (Queue), else, the bot in a clan, the crafter's cycle
// (Hooks.CrafterWant) or Persona.Warehouse.Want asks for one. A valuables deposit
// marks its rows (Hooks.MarkDeposited) as it starts, so one dropped from the queue
// before (StartPrivate) marks nothing. A deposit whose carried items fail its checks
// ends before any open. The keeper of a clan request is the nearest one in sight,
// else the nearest spawn within Persona.Warehouse.Reach; of a private request the
// nearest one in sight within the request's Reach of its Anchor, else the nearest
// such spawn. It reports whether a request runs.
func (w *Warehouse) start(now time.Time) bool {
	p, h := &w.d.Persona.Warehouse, &w.d.Hooks
	var m *botclient.TravelMap
	if w.d.Cfg != nil {
		m = w.d.Cfg.Travel
	}
	crafting := h.Crafting != nil && h.Crafting()
	if w.running || (p.Want == nil && !crafting && !w.queue.pending()) || m == nil || len(m.Keepers()) == 0 ||
		!w.OpenDue(now) || now.Before(w.retryAt) {
		return false
	}
	req, src, private := w.queue.take()
	if private {
		req.Deposit = w.depositable(req.Deposit, now)
	}
	if !private && w.d.World.Clan.ID != 0 {
		req = w.want(now)
	}
	if empty(req) {
		return false
	}
	w.req, w.from, w.running, w.stashing = req, src, true, private && src == SourceStash
	if private && src == SourceValuables && len(req.Deposit) > 0 && h.MarkDeposited != nil {
		h.MarkDeposited(req.Deposit)
	}
	if w.depositing() {
		if _, o, msg := w.depositRows(w.carriedStock()); o != botclient.WarehouseNone {
			w.giveUpDeposit(errand.StepStart, o)
			w.result(o, msg, now)
			w.end()
			w.retryAt = now.Add(openGap)
			return false
		}
	}
	// A deposit at a warehouse the bot knows holds something a buyer asks for
	// opens the withdraw list first (request), the deposit after it. It is asked
	// once the deposit passed its checks: no visit starts for the take-back alone.
	if private && w.depositing() && w.private.Known && len(w.takeBack(w.private.Contents, now)) > 0 {
		req.Look, w.req.Look = true, true
	}
	best, ok := w.pick(req, m, now)
	if !ok {
		w.giveUp(errand.StepStart, errand.ReasonNoNPC)
		w.fail(botclient.WarehouseUnreachable, 0, now)
		return false
	}
	w.v = best
	return true
}

// want is the warehouse request the errand starts: the crafter's cycle owns the
// warehouse while it runs, else Persona.Warehouse.Want.
func (w *Warehouse) want(now time.Time) Request {
	if h := w.d.Hooks.CrafterWant; h != nil {
		if req, owns := h(now); owns {
			return req
		}
	}
	if want := w.d.Persona.Warehouse.Want; want != nil {
		return want(w.d.World, w.status, now)
	}
	return Request{}
}

// pick is the visit to the keeper of req: the nearest usable one in sight, else the
// nearest usable spawn the bot may walk to, within reach for a clan request.
func (w *Warehouse) pick(req Request, m *botclient.TravelMap, now time.Time) (errand.Visit, bool) {
	world, p := w.d.World, &w.d.Persona.Warehouse
	from := world.Self.Position(now)
	reach, anchorReach := int64(p.Reach)*int64(p.Reach), int64(req.Reach)*int64(req.Reach)
	keepers := m.Keepers()
	usable := func(npcID int32, at Point) bool {
		if !keepers[npcID] || w.shunned.Held(npcID, now) {
			return false
		}
		if req.Private {
			return !w.noPrivate[npcID] && dist2(req.Anchor, at) <= anchorReach
		}
		return !w.noClan[npcID]
	}
	var best errand.Visit
	var bestDist int64
	for _, o := range world.Objects {
		if o.Kind != botclient.KindNPC || o.Dead {
			continue
		}
		if at := o.Position(now); usable(o.NPCID, at) {
			if d := dist2(from, at); !best.Active() || d < bestDist {
				best, bestDist = errand.NewVisit(o.NPCID, at), d
			}
		}
	}
	if best.Active() {
		return best, true
	}
	walk := w.d.Visitor.SpawnWalk(now)
	for npcID := range keepers {
		for _, at := range m.Spawns()[npcID] {
			if !usable(npcID, at) || !walk(at) {
				continue
			}
			if d := dist2(from, at); (req.Private || d <= reach) && (!best.Active() || d < bestDist) {
				best, bestDist = errand.NewVisit(npcID, at), d
			}
		}
	}
	return best, best.Active()
}

// dist2 is the squared distance between a and b.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// StartPrivate queues req as s's private request and starts the next request. It
// reports whether s's request runs; one that does not is dropped from the queue, s
// queueing it again from its own state (the start-now contract of the look, the round
// and the stash). An empty req starts nothing. Off: false.
func (w *Warehouse) StartPrivate(s Source, req Request, now time.Time) bool {
	if !w.on() || empty(req) {
		return false
	}
	w.queue.put(s, req)
	if w.start(now) && w.req.Private && w.from == s {
		return true
	}
	w.queue.put(s, Request{})
	return false
}

// Put queues req as s's private request, replacing any s queued; an empty req clears
// s's. It starts nothing (StartPrivate does). Off: nothing.
func (w *Warehouse) Put(s Source, req Request) {
	if w != nil {
		w.queue.put(s, req)
	}
}

// Ahead reports whether a source before s has a request queued. Off: false.
func (w *Warehouse) Ahead(s Source) bool { return w != nil && w.queue.ahead(s) }

// Pending reports whether any private request is queued. Off: false.
func (w *Warehouse) Pending() bool { return w != nil && w.queue.pending() }

// Running reports whether a request runs. Off: false.
func (w *Warehouse) Running() bool { return w != nil && w.running }

// From is the source of the private request running (SourceLook for a clan request).
// Off: SourceLook.
func (w *Warehouse) From() Source {
	if w == nil {
		return SourceLook
	}
	return w.from
}

// RetryAt is when a request may start after one that ended before an open (no
// keeper, a deposit failing its checks, a failed request). Off: the zero time.
func (w *Warehouse) RetryAt() time.Time {
	if w == nil {
		return time.Time{}
	}
	return w.retryAt
}

// Private is the bot's own warehouse as the errand knows it, Clan the clan's. The
// slices are the errand's own: callers read them. Off: the zero status.
func (w *Warehouse) Private() Status {
	if w == nil {
		return Status{}
	}
	return w.private
}

// Clan is the clan warehouse as the errand knows it. Off: the zero status.
func (w *Warehouse) Clan() Status {
	if w == nil {
		return Status{}
	}
	return w.status
}

// NoPrivate reports whether keeper template npc is marked as one whose pages link
// no private warehouse; MarkNoPrivate marks it (the valuables' look hands the marks
// it learned in). Off: false and nothing.
func (w *Warehouse) NoPrivate(npc int32) bool { return w != nil && w.noPrivate[npc] }

// MarkNoPrivate marks keeper template npc as one that links no private warehouse.
func (w *Warehouse) MarkNoPrivate(npc int32) {
	if w == nil {
		return
	}
	if w.noPrivate == nil {
		w.noPrivate = make(map[int32]bool)
	}
	w.noPrivate[npc] = true
}

// AdoptNoPrivate takes m as the keeper marks of private requests, in place: the valuables'
// value hands in the map the Bot keeps across sessions, so marks survive a reconnect
// (docs/valuables/warehouse.md "Keeper marks"). The marks already made join it. A nil m
// changes nothing. Off: nothing.
func (w *Warehouse) AdoptNoPrivate(m map[int32]bool) {
	if w == nil || m == nil {
		return
	}
	for npc := range w.noPrivate {
		m[npc] = true
	}
	w.noPrivate = m
}

// CancelPrivate ends the running private request before its request packet went out
// (the round's cut-off, docs/valuables/round-end.md): at the walk, the talk, the
// open link sent or the list received. It records no result and sets no retry time;
// a sent open keeps its openedAt and its late list or empty answer is dropped
// (Event). A request already sent, or a clan request, keeps running. It reports
// whether it ended one. Off: false.
func (w *Warehouse) CancelPrivate() bool {
	if w == nil || !w.running || !w.req.Private || w.step == stepSent {
		return false
	}
	w.end()
	return true
}

// Stored is the private warehouse's contents as the rows the hunt reads (spots'
// Hooks.Stored). Off: none.
func (w *Warehouse) Stored() []Row {
	if w == nil || len(w.private.Contents) == 0 {
		return nil
	}
	rows := make([]Row, 0, len(w.private.Contents))
	for _, it := range w.private.Contents {
		rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
	}
	return rows
}

// Stash is how the last half-speed stash ended (status' Hooks.Stash): its deposit's
// result, or the outcome that kept it from starting; the zero result before one. The
// rows are the errand's own: the snapshot clones them. Off: the zero result.
func (w *Warehouse) Stash() Result {
	if w == nil {
		return Result{}
	}
	return w.stashed
}
