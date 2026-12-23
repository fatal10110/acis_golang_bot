package warehouse

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Request is botclient's warehouse request, named here for the signatures.
type Request = botclient.WarehouseRequest

// Source is a source of private warehouse requests (docs/crafter-market.md section
// 1.1). The queue starts the lowest first. The look, the stash and valuables queue
// and start in the same call (StartPrivate), dropping a request that does not
// start, so among them the rule order decides: rule "valuables" runs before rule
// "warehouse" (the stash). The queue order binds a request that stays queued (the
// recipe project's, the customer chain's, the second armor set's and the
// workshop's) against them.
type Source uint8

// Private request sources, in queue order.
const (
	// SourceLook is the session's first look (the valuables' lookTurn).
	SourceLook Source = iota
	// SourceStash is the half-speed stash.
	SourceStash
	// SourceValuables is a round's or an off-round valuables request: a deposit
	// marks its rows (Hooks.MarkDeposited) when it starts.
	SourceValuables
	// SourceProject is the recipe project's town visit.
	SourceProject
	// SourceChain is the customer chain's withdrawal.
	SourceChain
	// SourceSet is the second armor set's look and withdrawal.
	SourceSet
	// SourceWorkshop is reserved for the workshop's look and stock.
	SourceWorkshop
	sources
)

// Queue is the private request queue: at most one request a source, started
// lowest source first, one at a time. A source re-queues from its own state each
// tick it wants a request, so one that waits while another runs loses nothing. It
// is owned by the brain goroutine.
type Queue [sources]Request

// empty reports whether r asks for nothing.
func empty(r Request) bool { return !r.Look && len(r.Withdraw) == 0 && len(r.Deposit) == 0 }

// put queues req as s's request, replacing any s queued; an empty req clears
// s's.
func (q *Queue) put(s Source, req Request) {
	if s >= sources {
		return
	}
	if empty(req) {
		q[s] = Request{}
		return
	}
	req.Private = true
	q[s] = req
}

// ahead reports whether a source before s has a request queued.
func (q *Queue) ahead(s Source) bool {
	return slices.ContainsFunc(q[:min(s, sources)], func(r Request) bool { return !empty(r) })
}

// pending reports whether any request is queued.
func (q *Queue) pending() bool { return q.ahead(sources) }

// take removes and returns the first queued request and its source; ok is false
// with none queued.
func (q *Queue) take() (req Request, s Source, ok bool) {
	for s := range sources {
		if !empty(q[s]) {
			req, q[s] = q[s], Request{}
			return req, s, true
		}
	}
	return Request{}, 0, false
}
