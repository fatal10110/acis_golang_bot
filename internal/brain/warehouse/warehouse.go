package warehouse

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
)

// The names of botclient's warehouse types, here for the signatures.
type (
	Action  = botclient.Action
	Item    = botclient.Item
	Point   = botclient.Point
	Row     = botclient.WarehouseRow
	Status  = botclient.WarehouseStatus
	Result  = botclient.WarehouseResult
	Outcome = botclient.WarehouseOutcome
)

// ErrandName is the errand's name, which the kernel's list takes (errandOrder).
const ErrandName = "warehouse"

// Clan warehouse errand limits.
const (
	// openGap is MinOpenGap: the least time between two warehouse opens of a bot
	// (docs/crafting.md, "Pacing"), except the deposit that follows its own
	// withdrawal. Every unanswered open or request in a row doubles it, up to
	// backoffMax.
	openGap    = 60 * time.Second
	backoffMax = 30 * time.Minute
	// replyTimeout is how long an open or a request waits for its answer. The
	// server refuses in silence a keeper out of reach or not last talked to,
	// karma, a withdrawal without the privilege, and a withdrawal row with a
	// stale object id or a count above what is held (network/warehouse.go
	// warehouseRequestGate, clanWithdrawGate).
	replyTimeout = 5 * time.Second
	// fee is the fee of a deposit, per requested row, rows the server then skips
	// included (network/warehouse.go depositFeePerItem).
	fee = 30
	// maxRows is MaxItemInPacket on the shipped config: a request of more rows is
	// discarded in silence (clientpackets/warehouse.go decodeExactItemRequestBatch).
	maxRows = 80
	// clanSlots is MaximumWarehouseSlotsForClan, the Go server's default (aCis
	// ships 200): the lower bound, so a deposit never counts on slots the server
	// may not have.
	clanSlots = 150
	// privateSlots and dwarfSlots are WarehouseNoDwarf and WarehouseDwarf, a
	// private warehouse's slots (model/actor/player/character_storage_limits.go);
	// the whLimit stat, which the bot does not see, is left out, so the count only
	// undercounts.
	privateSlots = 100
	dwarfSlots   = 120
	// chatLinks is how many "Chat" links a visit follows looking for the keeper's
	// warehouse links: some keepers link them from a second page
	// (data/html/warehouse/30083.htm), some not at all.
	chatLinks = 3
)

// The warehouse types of a list (serverpackets/warehouse.go WarehousePrivate,
// WarehouseClan).
const (
	privateType uint16 = 1
	clanType    uint16 = 2
)

// System messages of the warehouse (serverpackets/systemmessage.go).
const (
	msgSlotsFull          = 129
	msgAlreadyTrading     = 142
	msgNotEnoughAdena     = 279
	msgNoItemDepositedInW = 282
	msgWeightLimit        = 422
	msgNoRightClanWH      = 709
	msgClanLevelForWH     = 710
	msgOverCapacity       = 1036
	msgLeaderOnlyWithdraw = 1039
)

// refusals are the system messages that answer a warehouse open or request with a
// refusal (network/clan_warehouse.go clanWarehouseBypass and clanWithdrawGate;
// network/warehouse.go warehouseRequestGate and sendStoreOutcome).
var refusals = []int32{
	msgSlotsFull, msgAlreadyTrading, msgNotEnoughAdena, msgWeightLimit, msgNoRightClanWH,
	msgClanLevelForWH, msgOverCapacity, msgLeaderOnlyWithdraw,
}

// step is where a warehouse transaction stands.
type step uint8

const (
	// stepTalk talks to the keeper and follows its pages to the open link.
	stepTalk step = iota
	// stepOpening waits for the list the open link opens.
	stepOpening
	// stepListed has the fresh list: the request goes out.
	stepListed
	// stepSent waits for the request's answer.
	stepSent
)

// errandStep is the give-up step of an awaited answer: the open link's
// (stepOpening) or the request's (stepSent).
func (s step) errandStep() errand.Step {
	if s == stepOpening {
		return errand.StepLink
	}
	return errand.StepRequest
}

// Hooks are what the warehouse reads from the features above it (docs/new-brain.md
// section 5, the upward pairs of warehouse). Each is a fact, an event or a call of
// the feature that owns it, set by the kernel when that feature is on and read when
// it is called, not when the warehouse is wired: a feature above is wired after it.
// A nil one is that feature off, and its comment gives the answer then. The stash
// reads the first eight to tell what a bot keeps for itself (the shop's keeps and
// the persona's keep hook it reads itself).
type Hooks struct {
	// Upgrade reports whether carried item it is one the gear errand wears over
	// what is worn (gear's upgrade): never stashed. false.
	Upgrade func(it Item) bool
	// FallsBack reports whether carried item it is a weapon the gear errand falls
	// back to (gear's fallsBack): false.
	FallsBack func(it Item) bool
	// KeepsForSet reports whether carried item it is a piece of the set the bot
	// buys towards or of either of its two sets (gear's keepsForSet), and
	// SpareSetPiece whether it is a piece of the spare set, which the stash does
	// deposit (gear's spareSetPiece): false and false.
	KeepsForSet   func(it Item) bool
	SpareSetPiece func(it Item) bool
	// Valuable reports whether carried item it is a valuable the bot never sells
	// (valuables' valuable, D33): false.
	Valuable func(it Item) bool
	// ValuableFees is the adena a merchant's valuables deposit fees take
	// (valuables' valuableFees), which the stash leaves: 0.
	ValuableFees func() int64
	// SaleScroll reports whether template id is a recipe scroll kept for a sale to
	// a workshop (project's saleScroll, #903), and CraftAside a crafting item kept
	// aside for a later hand-over (crafting's craftAside, #1020): false and false.
	SaleScroll func(id int32) bool
	CraftAside func(id int32) bool
	// Crafting reports whether the crafter's cycle can run (crafting's crafting):
	// false, so only Persona.Warehouse.Want and the queue start a request.
	Crafting func() bool
	// CrafterWant is the request the crafter's cycle asks while it owns the
	// warehouse, owns false while it is idle (crafting's warehouseWant): none, and
	// Persona.Warehouse.Want is asked.
	CrafterWant func(now time.Time) (req Request, owns bool)
	// MarkDeposited is told the rows a valuables deposit takes as it starts
	// (valuables' markDeposited): nothing.
	MarkDeposited func(rows []Row)
	// QueueProject, QueueChain and QueueSetFetch queue and start the recipe
	// project's, the customer chain's and the second armor set's private request
	// (project's queueProject, chain's queueChain, gear's queueSetFetch), each
	// through StartPrivate; they are called in this order, after the stash's, from
	// the rule, each while no request runs: the start-now contract, so the call
	// order decides who starts. Nothing.
	QueueProject, QueueChain, QueueSetFetch func(now time.Time)
	// Wanted reports whether a workshop asks for material template id at now
	// (market's WantedForSale, #1596): a private deposit leaves it carried. false.
	Wanted func(id int32, now time.Time) bool
	// TakeBack are the rows of the private warehouse's stored rows a visit takes
	// out for a customer sale (market's TakeBack): it changes nothing. None.
	TakeBack func(stored []Row, now time.Time) []Row
	// TookBack is told the rows such a withdrawal moved (market's TookBack):
	// nothing.
	TookBack func(rows []Row, now time.Time)
}

// Deps is what New takes. A nil package is that feature off.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map the keepers and their spawns are read from (nil:
	// no keeper is known, and no request starts).
	Cfg *botclient.BrainConfig
	// Visitor takes the visit on to the keeper's page. Its Following and Party
	// stay as the kernel sets them: the keeper is picked by the package's own
	// loop, which reads the visitor's SpawnWalk.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Metrics counts a private deposit of valuables; nil counts none.
	Metrics *botmetrics.Bot
	// Shop gives what the bot uses and what the shop visit sells; Trip the
	// preparation gate; Spots the spot the bot farms.
	Shop  *shop.Shop
	Trip  *supplytrip.SupplyTrip
	Spots *spots.Spots
	// Unlinked is told that a private request of source s ended because the keeper
	// it went to has no private warehouse link, and is marked: the source asks again
	// for the next keeper (the kernel emits the derived event of the source); nil
	// tells none.
	Unlinked func(s Source, now time.Time)
	Hooks    Hooks
}

// Warehouse is the warehouse errand of one bot, clan or private, and the stash,
// owned by the brain's goroutine. One transaction is one open (a clan or private
// link of the keeper's page) and one request.
type Warehouse struct {
	d Deps

	v   errand.Visit
	req Request
	// queue holds the private requests waiting for the next start, ahead of the
	// clan's; from is the source of the private request running, stashing whether
	// it is the half-speed stash's.
	queue    Queue
	from     Source
	stashing bool
	// running is set while a request runs, taking while the withdrawal sent is
	// the take-back's (Hooks.TakeBack).
	running bool
	taking  bool
	step    step
	// next is the step the bypass the rule returned starts once sent.
	next step
	// chats are the "Chat" links the visit followed; talked is set from a talk to
	// the keeper until its page, and firstPage while the open page is the one a
	// talk opened.
	chats     []string
	talked    bool
	firstPage bool
	// list is the fresh list of the open; rows the request sent.
	list []botclient.WarehouseItem
	rows []botwire.WarehouseRow
	// openedAt is the bot's last open, zero before; exempt lets the deposit after
	// its own withdrawal open at once; timeouts counts unanswered opens and
	// requests in a row, reset only by an answer that ends a transaction (a list is
	// none).
	openedAt time.Time
	exempt   bool
	timeouts int
	// status is the clan warehouse's, private the bot's own.
	status, private Status
	// stashed is how the last half-speed stash ended, zero before one: its
	// deposit's result, or the outcome that kept it from starting; stashDue is set
	// by a supply trip's arrival in town until the stash is decided.
	stashed  Result
	stashDue bool
	// shunned are the keeper templates not at their spawn, until a time; noClan
	// the ones whose pages link no clan warehouse, noPrivate no private one.
	shunned   kit.Holds[int32]
	noClan    map[int32]bool
	noPrivate map[int32]bool
	// retryAt is when a request may start after one that ended before an open: no
	// keeper, or a deposit failing its checks.
	retryAt time.Time
}

// New is the warehouse errand of the bot d describes.
func New(d Deps) *Warehouse {
	return &Warehouse{d: d, shunned: make(kit.Holds[int32])}
}

// Hooks are the hooks of the value, which the features above set in their own wire
// calls; nil on a nil receiver, the feature off, where there is nothing to set.
func (w *Warehouse) Hooks() *Hooks {
	if w == nil {
		return nil
	}
	return &w.d.Hooks
}

// on reports whether w has a world and a persona to read.
func (w *Warehouse) on() bool { return w != nil && w.d.World != nil && w.d.Persona != nil }

// giveUp records that the errand stopped at s, and why.
func (w *Warehouse) giveUp(s errand.Step, why errand.Reason) {
	w.d.Recorder.GiveUp(errand.Warehouse, s, why)
}

// giveUpDeposit records a deposit that cannot go out at s, outcome o of
// depositRows: nothing to deposit is no give-up.
func (w *Warehouse) giveUpDeposit(s errand.Step, o Outcome) {
	var why errand.Reason
	switch o {
	case botclient.WarehouseRefused:
		why = errand.ReasonRefused
	case botclient.WarehouseFull:
		why = errand.ReasonFull
	case botclient.WarehouseShort:
		why = errand.ReasonUnaffordable
	default:
		return
	}
	w.giveUp(s, why)
}

// depositing reports whether the transaction under way is the deposit.
func (w *Warehouse) depositing() bool { return len(w.req.Withdraw) == 0 && !w.req.Look }

// statusOf is the status of req's warehouse: the bot's own for a private request,
// else the clan's.
func (w *Warehouse) statusOf(req Request) *Status {
	if req.Private {
		return &w.private
	}
	return &w.status
}

// listType is the warehouse type of the lists the request under way opens.
func (w *Warehouse) listType() uint16 {
	if w.req.Private {
		return privateType
	}
	return clanType
}

// OpenDue reports whether an open may go out at now: a minute after the last,
// doubled per timeout in a row, or at once for an exempt deposit. Off: false.
func (w *Warehouse) OpenDue(now time.Time) bool {
	if w == nil {
		return false
	}
	if w.exempt || w.openedAt.IsZero() {
		return true
	}
	gap := openGap
	for range min(w.timeouts, 5) {
		gap *= 2
	}
	return !now.Before(w.openedAt.Add(min(gap, backoffMax)))
}

// result records the end of the transaction under way.
func (w *Warehouse) result(o Outcome, msg int32, now time.Time) {
	r := Result{Outcome: o, Msg: msg, At: now}
	if o == botclient.WarehouseDone {
		for _, row := range w.rows {
			r.Rows = append(r.Rows, Row{TemplateID: row.Item, Count: row.Count, Object: row.Object})
		}
	}
	if st := w.statusOf(w.req); w.depositing() {
		st.Deposit = r
		if w.stashing {
			w.stashed = r
		}
	} else {
		st.Withdraw = r
	}
}

// endTransaction ends the transaction under way with outcome o; after a withdrawal
// the deposit, if any, runs next on the same keeper.
func (w *Warehouse) endTransaction(o Outcome, msg int32, now time.Time) {
	w.result(o, msg, now)
	if w.taking && o == botclient.WarehouseDone && w.d.Hooks.TookBack != nil {
		w.d.Hooks.TookBack(w.statusOf(w.req).Withdraw.Rows, now)
	}
	w.taking = false
	w.step, w.list, w.rows, w.chats, w.talked, w.firstPage = stepTalk, nil, nil, nil, false, false
	w.v.Reopen(false)
	w.v.Await(time.Time{})
	if !w.depositing() {
		w.req.Withdraw, w.req.Look = nil, false
		w.exempt = len(w.req.Deposit) > 0
		if w.exempt {
			return
		}
	}
	w.end()
}

// end ends the request.
func (w *Warehouse) end() {
	w.v, w.req, w.running, w.exempt, w.stashing, w.taking = errand.Visit{}, Request{}, false, false, false, false
	w.step, w.list, w.rows, w.chats, w.talked, w.firstPage = stepTalk, nil, nil, nil, false, false
}

// fail ends the whole request with outcome o (and system message msg) for each part
// left; the next request waits a minute.
func (w *Warehouse) fail(o Outcome, msg int32, now time.Time) {
	w.retryAt = now.Add(openGap)
	w.endAll(o, msg, now)
}

// endAll ends the whole request with outcome o (and system message msg) for each
// part left, setting no retry time.
func (w *Warehouse) endAll(o Outcome, msg int32, now time.Time) {
	st := w.statusOf(w.req)
	if len(w.req.Withdraw) > 0 || w.req.Look {
		st.Withdraw = Result{Outcome: o, Msg: msg, At: now}
	}
	if len(w.req.Deposit) > 0 {
		st.Deposit = Result{Outcome: o, Msg: msg, At: now}
		if w.stashing {
			w.stashed = st.Deposit
		}
	}
	w.end()
}
