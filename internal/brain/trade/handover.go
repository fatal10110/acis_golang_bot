package trade

import (
	"cmp"
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The recipe scroll hand-over (docs/crafter-market.md section 7.4, "Hand-over", D57 Q8): a
// customer whose recipe project is complete and that knows no workshop listing every step
// of its chain, but a board workshop of its town that could register the scroll, posts a
// hand-over on the market board. A workshop of that town in its town spell claims it, which
// ends its store session at once, and stands ready out of any store, the board keeping where
// it stands. The customer walks there until the crafter is in its sight, then to the crafter
// itself, and sends one trade request and adds the scroll; the crafter confirms once that
// one row is in and is the claimed scroll, the customer confirms last. A crafting hand-over
// runs the same way with item rows in place of the scroll (the party's rows), a scroll sale
// and a customer sale with adena rows. Expiry on the board ends either side's part.
//
// A side that ends a sale takes it off the board (ReleaseHandover, #1658), so the other
// goes on at its next decision: the seller when its request ends without a trade, when it
// drops the sale, dies or leaves the town (HandoverTick); the claimer of a customer sale
// when it waited HandoverWait for it, a workshop while the seller is out of its sight. The
// customer asks only a crafter standing within trade range, and the workshop stands ready
// only once it stands still: neither side's confirm waits on a walk.
//
// A bot that holds its party's lead does not stand on a sale: its unclaimed one is taken off the
// board leaderSaleWait after the town visit's sales began to stand under that lead, and the visit
// posts no further one (SalesOver, #1722). A join member of a bot party that stands away from
// its leader does the same memberSaleWait after its sales began to stand so (#1720): the rules
// below, its follow and its trips among them, run again. A claimed one is traded as any.
//
// Pacing: one trade request per claim (RequestTimeout bounds the wait for its answer), one
// add (the scroll; a crafting hand-over's one a row), one confirm per side; the claim TTL
// bounds every retry. The walk to the crafter is paced as every walk.

const (
	// meetArrive is how near a crafter that is out of trade range or still on its way the
	// customer walks before its trade request: with the walker's reused destination
	// (walk.SameDest) added it stays inside the confirm's range (view.InTradeRange).
	meetArrive = 40
	// lapseAfter is how long after a trade request of a hand-over a window with its
	// crafter is still that request's: the server keeps the request answerable for
	// errand.RequestTimeout from its receipt, a little after the customer's send.
	lapseAfter = errand.RequestTimeout + 5*time.Second
	// leftTownAfter is how long the customer must stand outside every board town before
	// its hand-over counts as left behind: a walk that clips a town zone's edge is not.
	leftTownAfter = errand.RequestTimeout
	// leaderSaleWait is how long a town visit's sales may stand unclaimed once the bot leads its
	// party. The planner breaks a party whose leader has had no spot for 15 min, the trip to
	// town among them, and a leader that stands in town picks none. Of night 7's (db26cd5) such
	// breaks behind a sale standing for half of the 15 min before, every one came over 2 min
	// after this wait would have ended the sale; 10 min missed some, a shorter one sells less.
	leaderSaleWait = botclient.HandoverPostTTL
	// memberSaleWait is how long a town visit's sales may stand unclaimed while a join member
	// of a bot party stands farther than behindRange from its leader. The organizer drops a
	// member behind for 10 min (botparty.Policy.BehindFor), the way back included. In night 8
	// (92e72e4) half the sales that sold did so within 49 s, and of the 693 members dropped as
	// behind 155 had a sale standing for 2 min or more of those 10 (#1720).
	memberSaleWait = 2 * time.Minute
	// behindRange is the organizer's party range (botparty.Policy.Range), in three dimensions
	// as it measures it.
	behindRange = 1500
)

// Run is a bot's part in recipe hand-overs, as the customer and as the crafter (the present
// handoverRun). It is owned by the brain's goroutine; the board entries are the registry's
// lock's. The party's crafting hand-over, the supply trip's arrival and the market and
// project posts read and write it through Hand.
type Run struct {
	// Post is armed by a supply trip's arrival in town (Arrived): the visit may post one
	// hand-over. Further customer sales after a customer sale are the market's
	// (Hooks.PostItemSale).
	Post bool
	// LedSale is since when the town visit's sales stood with the bot holding its party's lead,
	// zero for none; a supply trip's arrival and the lead's end clear it (SalesOver).
	LedSale time.Time
	// AwaySale is since when the town visit's sales stood with the bot a join member away
	// from its bot leader, zero for none; a supply trip's arrival and the member's being with
	// its leader clear it (SalesOver).
	AwaySale time.Time
	// ID is the board id of the customer's own hand-over, 0 for none; Sent is when its one
	// trade request went out, Failed set once that request ended without a trade. Handed is
	// the recipe whose scroll changed hands: the project stays open with its scroll gone
	// while the board keeps the hand-over.
	ID     int
	Sent   time.Time
	Failed bool
	Handed int32
	// Sale is the scroll template of the customer's sale hand-over, 0 for a project's, and
	// Price its price; Sells is set when it is a customer sale's item instead (DH6).
	Sale, Price int32
	Sells       bool
	// Offered is the units the posted customer sale offers (#1595).
	Offered int32
	// Taken is set once the customer's hand-over was seen claimed: one that ends without it
	// expired unclaimed.
	Taken bool
	// Rows are the items of the customer's crafting hand-over, nil for any other.
	Rows []BuyRow
	// Claim is the board id of the hand-over the workshop claimed, 0 for none, of
	// Customer's Recipe whose scroll is template Scroll. ReadyAt is when it stood ready out
	// of any store; Traded is set once the scroll came in, Forced once the next session was
	// made a workshop one after its registration.
	Claim            int
	Customer, Recipe int32
	Scroll           int32
	ReadyAt          time.Time
	Traded, Forced   bool
	// TradedAt is when the trade ended, Held how many scrolls of the template the bag held then
	// (the trade's, put in it by a later InventoryUpdate, not among them), Seen set once it
	// held more (scrollGone).
	TradedAt time.Time
	Held     int32
	Seen     bool
	// Pays is the claimed sale's price, the adena the workshop adds; 0 for a project's
	// hand-over.
	Pays int32
	// Takes are the claimed crafting hand-over's rows, nil for a recipe's.
	Takes []BuyRow
	// Buys is set when the claim is a customer sale's (DH6): Scroll holds its item, Pays its
	// price.
	Buys bool
	// Units is the units a claimed customer sale hands (#1595), Pays the price of them all;
	// 0 for one.
	Units int32
	// Asked is the crafter of the customer's last trade request and AskedAt when it went,
	// 0 once the server ended a trade: a window with that crafter that is no hand-over's
	// any more is cancelled (lapsed). Away is since when the customer stood outside every
	// board town.
	Asked         int32
	AskedAt, Away time.Time
	// Crafter is the ready crafter of the customer's hand-over, which the scroll sale
	// passes over for its visit once the request failed: the failed hand-over is off the
	// board, which no longer shows the workshop as busy.
	Crafter int32
}

// customerErrand is what the customer's hand-over is recorded as when it gives up.
func (h *Run) customerErrand() errand.ID {
	switch {
	case h.Rows != nil:
		return errand.CraftHandover
	case h.Sells:
		return errand.ItemSale
	case h.Sale != 0:
		return errand.ScrollSale
	}
	return errand.Handover
}

// claimErrand is what the claimed hand-over is recorded as when it gives up.
func (h *Run) claimErrand() errand.ID {
	switch {
	case h.Takes != nil:
		return errand.CraftHandover
	case h.Buys:
		return errand.ItemSale
	case h.Pays > 0:
		return errand.ScrollSale
	}
	return errand.Handover
}

// Hand is the bot's part in hand-overs, for the features that post and read one. A nil Trade
// returns a Run of its own that nothing reads: the writes go nowhere, as with the feature off.
func (t *Trade) Hand() *Run {
	if t == nil {
		return &Run{}
	}
	return &t.hand
}

// Arrived arms the visit's post: a supply trip arrived in town (the derived event
// TownArrived, the hook handoverArrival). Off: nothing.
func (t *Trade) Arrived() {
	if t != nil {
		t.hand.Post, t.hand.LedSale, t.hand.AwaySale = true, time.Time{}, time.Time{}
	}
}

func (t *Trade) log() *slog.Logger {
	if t.d.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return t.d.Log
}

func (t *Trade) giveUp(e errand.ID, step errand.Step, why errand.Reason) {
	t.d.Recorder.GiveUp(e, step, why)
}

func (t *Trade) carried(item int32) int32 { return view.Carried(t.d.World, item) }

// readBoard is the market board at now: the market's view when the market reads it, else the
// registry's snapshot, taken again only when the board's version moved; empty without a
// board.
func (t *Trade) readBoard(now time.Time) *MarketView {
	if f := t.d.Hooks.ReadBoard; f != nil {
		return f(now)
	}
	if r := t.d.Cfg.Market; r != nil {
		if v, ok := r.Snapshot(t.board.Version(), now); ok {
			t.board = v
		}
	}
	return &t.board
}

// boardHandover is the board's hand-over id at now.
func (t *Trade) boardHandover(id int, now time.Time) (Handover, bool) {
	for _, h := range t.readBoard(now).Handovers() {
		if h.ID() == id {
			return h, true
		}
	}
	return Handover{}, false
}

// BoardTown is the market board's town the bot stands in at now: within the board's town
// radius of its point, or inside the town zone of the travel map's town nearest to it. A
// town zone reaches past that radius of its gatekeepers, and so do the server's restart
// points a Scroll of Escape lands on: a trip's arrival there is in town and its scroll sale
// posts there (#1060). Off: none.
func (t *Trade) BoardTown(now time.Time) (int, bool) {
	if !t.on() {
		return 0, false
	}
	r, m := t.d.Cfg.Market, t.d.Cfg.Travel
	if r == nil {
		return 0, false
	}
	at := t.d.World.Self.Position(now)
	if town, ok := r.Town(at); ok {
		return town, true
	}
	if m == nil {
		return 0, false
	}
	if t.towns == nil {
		t.towns = m.Towns()
	}
	var nearest *botclient.Point
	for i := range t.towns {
		if nearest == nil || botclient.Dist2D(at, t.towns[i]) < botclient.Dist2D(at, *nearest) {
			nearest = &t.towns[i]
		}
	}
	if nearest == nil {
		return 0, false
	}
	zones := m.Zones().Towns
	if id := view.TownAt(zones, *nearest); id == 0 || !view.InTown(zones, id, at) {
		return 0, false
	}
	return r.Town(*nearest)
}

// handoverTarget is the board workshops of town, by owner, that could register the open
// project's scroll and cover its chain over inventory inv and private warehouse stock stock
// (Hooks.WorkshopCovers): workshop listings of other bots in that town. The hand-over names
// them and only they may claim it, so the scroll goes to a crafter the customer can order
// the whole chain of. None, and the chain waits complete in the warehouse (7.4,
// "Completion" step 3, #831).
func (t *Trade) handoverTarget(town int, inv, stock StockByItem, now time.Time) []int32 {
	f := t.d.Hooks.WorkshopCovers
	if f == nil || t.d.Hooks.ProjectRecipe == nil {
		return nil
	}
	id, self := t.d.Hooks.ProjectRecipe(), t.d.World.Self.ObjectID
	var crafters []int32
	for _, l := range t.readBoard(now).Listings() {
		if !botclient.ListingManufactures(l) || l.Town() != town || l.Owner() == self || slices.Contains(crafters, l.Owner()) {
			continue
		}
		if f(l, id, inv, stock) {
			crafters = append(crafters, l.Owner())
		}
	}
	return crafters
}

// HandoverRule is the customer's part of a hand-over, rule "handover" after the town errands
// and ahead of the supply trip and the return to a spot. It posts the visit's hand-over,
// then holds the turn, and so the return leg, while its post waits unclaimed and while it is
// claimed (the board's TTLs bound both). Once the crafter stands ready it walks to it and
// sends the claim's one trade request (errand.Player); the trade is rule 2's (handoverStep).
// After the scroll changed hands it holds while the project is open, so the workshop orders
// run in town.
//
// A customer's claim of a customer sale (Hooks.ItemBuy, DH6) goes first; the visit's post may
// be a customer sale of an item the bot holds, which it runs as a scroll sale, and further
// ones may follow it (Hooks.PostItemSale). Off: no decision.
func (t *Trade) HandoverRule(now time.Time) (Action, bool) {
	if !t.on() {
		return Action{}, false
	}
	hk := &t.d.Hooks
	if hk.ItemBuy != nil {
		if a, ok := hk.ItemBuy(now); ok {
			return a, true
		}
	}
	h := &t.hand
	if _, ok := t.BoardTown(now); !ok {
		h.Post = false
	}
	if h.ID == 0 && !t.postCraft(now) && !t.postProject(now) && !t.postScrollSale(now) && !t.postItemSale(now) {
		return Action{}, false
	}
	e, ok := t.boardHandover(h.ID, now)
	h.Taken = h.Taken || ok && e.State() != botclient.HandoverPosted
	done := t.SalesOver(now)
	if !ok && h.Sells && !h.Taken && !h.Failed && hk.ItemSaleUnclaimed != nil {
		hk.ItemSaleUnclaimed(now)
	}
	if !ok && !h.Failed && h.Handed == 0 {
		// The board dropped it with no trade. A failed request is recorded already, and a
		// handed scroll's entry ends this way.
		step := errand.StepPost
		if !h.Sent.IsZero() {
			step = errand.StepRequest
		}
		t.giveUp(h.customerErrand(), step, errand.ReasonTimeout)
	}
	unwanted := ok && t.saleUnwanted(e, now)
	if !ok || e.Customer() != t.d.World.Self.ObjectID || !t.handoverStands(e) || unwanted {
		sells, why := h.Sells, "expired"
		if unwanted {
			why = "no buyer"
		}
		t.dropHandover(why)
		// The visit's next customer sale goes in this decision: a rule below could start
		// the return leg between the two.
		return Action{}, sells && t.postItemSale(now)
	}
	if done && h.Sale != 0 && e.State() == botclient.HandoverPosted {
		// Nobody claimed it and the party waits, or the member's leader is away: the rules
		// below run in this decision.
		why := "leader away"
		if view.Slot(t.d.Cfg).Kind == botclient.CommandLead {
			why = "party lead"
		}
		t.itemSaleOver(0)
		t.dropHandover(why)
		return Action{}, false
	}
	switch e.State() {
	case botclient.HandoverPosted, botclient.HandoverClaimed, botclient.HandoverDone:
		return Action{}, true
	}
	h.Crafter = e.Crafter()
	if h.Failed {
		return Action{}, false
	}
	if h.Sent.IsZero() {
		if a, held := t.meet(e.Crafter(), now); held {
			return a, !h.Failed
		}
	}
	a, v := t.player().Turn(e.Crafter(), e.At(), h.Sent, now)
	switch v {
	case errand.TurnUnanswered:
		t.handoverFailed(errand.StepRequest, errand.ReasonUnanswered)
		return Action{}, false
	case errand.TurnUnreachable:
		t.handoverFailed(errand.StepWalk, errand.ReasonUnreachable)
		return Action{}, false
	}
	return a, true
}

func (t *Trade) postCraft(now time.Time) bool {
	f := t.d.Hooks.PostCraft
	return f != nil && f(now)
}

func (t *Trade) postScrollSale(now time.Time) bool {
	f := t.d.Hooks.PostScrollSale
	return f != nil && !t.SalesOver(now) && f(now)
}

func (t *Trade) postItemSale(now time.Time) bool {
	f := t.d.Hooks.PostItemSale
	return f != nil && f(now)
}

// SalesOver reports whether the town visit's sales have had their wait at now: a sale still
// unclaimed is then withdrawn and no further one posted, the units staying in the bag for a
// later visit. Two bots stop standing on a sale, each on a clock that starts at the first
// decision that finds a sale standing so, whenever it was posted, and afresh after a supply
// trip's arrival: a bot that holds its party's lead, after leaderSaleWait (#1722), and a join
// member of a bot party away from its leader, after memberSaleWait (#1720). The lead is the
// slot's kind alone: the planner times a party with no spot from its forming, before any
// window. The lead's clock starts afresh after the lead's end, the member's once it is with
// its leader again. Off: false.
func (t *Trade) SalesOver(now time.Time) bool {
	if !t.on() {
		return false
	}
	h := &t.hand
	standing := h.ID != 0 && h.Sale != 0
	lead := saleWaited(&h.LedSale, view.Slot(t.d.Cfg).Kind == botclient.CommandLead, standing, leaderSaleWait, now)
	away := saleWaited(&h.AwaySale, t.awayFromLeader(now), standing, memberSaleWait, now)
	return lead || away
}

// saleWaited runs one clock of SalesOver: since is cleared while the clock does not apply,
// starts at the first decision that finds a sale standing while it does, and reports wait
// gone by.
func saleWaited(since *time.Time, applies, standing bool, wait time.Duration, now time.Time) bool {
	if !applies {
		*since = time.Time{}
		return false
	}
	if since.IsZero() {
		if !standing {
			return false
		}
		*since = now
	}
	return now.Sub(*since) >= wait
}

// awayFromLeader reports whether the bot is a join member of its bot party standing farther
// than behindRange from its leader, where it is in sight, else where it was last reported
// (PartyMemberPosition). A leader whose place is not known yet is not away.
func (t *Trade) awayFromLeader(now time.Time) bool {
	w := t.d.World
	// In its bot party under a lead slot the bot is the leader itself, of no place here.
	if !view.InBotParty(w, view.Slot(t.d.Cfg)) {
		return false
	}
	var at botclient.Point
	id := w.Party.LeaderID
	if o := w.Objects[id]; o != nil {
		at = o.Position(now)
	} else if m := w.Party.Members[id]; m != nil && !m.PosAt.IsZero() {
		at = m.Pos
	} else {
		return false
	}
	from := w.Self.Position(now)
	dx, dy, dz := int64(at.X-from.X), int64(at.Y-from.Y), int64(at.Z-from.Z)
	return dx*dx+dy*dy+dz*dz > behindRange*behindRange
}

// meet holds the customer's request back while partner, in its sight, walks or stands out
// of trade range: neither side of a window opened then would confirm before it timed out
// (#1658). It follows partner to within meetArrive, waits while partner walks, and gives the
// hand-over up when it cannot get in range. held is false once the approach may go on to its
// request, and for a partner out of sight or with a window open (errand.Player's turn).
func (t *Trade) meet(partner int32, now time.Time) (a Action, held bool) {
	w := t.d.World
	o := w.Objects[partner]
	if o == nil || o.Kind != botclient.KindPlayer || w.Trade.Open() || t.d.Walker == nil {
		return Action{}, false
	}
	walking := o.Moving(now)
	if !walking && view.InTradeRange(w, partner, now) {
		return Action{}, false
	}
	a, st := t.d.Walker.GoTo(o.Position(now), meetArrive, walk.Place, now)
	switch {
	case st == walk.Walking:
		return a, true
	case st == walk.Arrived && walking:
		return Action{}, true
	case st == walk.Arrived && view.InTradeRange(w, partner, now):
		return Action{}, false
	}
	// Beside it and out of range (a floor apart), or no way to it.
	t.handoverFailed(errand.StepWalk, errand.ReasonUnreachable)
	return Action{}, true
}

// handoverFailed ends the customer's one trade request without a trade, recording the
// give-up the first time, and takes the hand-over off the board.
func (t *Trade) handoverFailed(step errand.Step, why errand.Reason) {
	if h := &t.hand; !h.Failed {
		t.giveUp(h.customerErrand(), step, why)
		h.Failed = true
		t.itemSaleOver(0)
		t.endSalePost()
	}
}

// itemSaleOver tells the market that the posted customer sale, if it is one, is over.
func (t *Trade) itemSaleOver(sold int32) {
	if h, f := &t.hand, t.d.Hooks.ItemSaleOver; h.Sells && f != nil {
		f(h.Sale, sold)
	}
}

// release takes hand-over id off the board for the bot, its seller or its claimer; a done one
// stays.
func (t *Trade) release(id int) {
	if r := t.d.Cfg.Market; r != nil && id != 0 {
		r.ReleaseHandover(id, t.d.World.Self.ObjectID)
	}
}

// endSalePost takes the customer's own sale off the board (a customer sale's item, a scroll
// sale's scroll). A project's and a crafting hand-over stay to their entry's end.
func (t *Trade) endSalePost() {
	if h := &t.hand; h.Sale != 0 {
		t.release(h.ID)
	}
}

// HandoverTick ends the customer's sale, before the rules of every decision, once the
// bot died or has stood outside every board town for leftTownAfter: a rule ahead of
// "handover" may hold the turn then, or walk the bot away, while its claimer waits. An open
// trade settles or cancels first (its SendTradeDone). Off: nothing.
func (t *Trade) HandoverTick(now time.Time) {
	if !t.on() {
		return
	}
	h := &t.hand
	if h.ID == 0 || h.Sale == 0 {
		h.Away = time.Time{}
		return
	}
	if t.d.World.Trade.Open() {
		return
	}
	why := "died"
	if !t.d.World.Self.Dead {
		if _, ok := t.BoardTown(now); ok {
			h.Away = time.Time{}
			return
		}
		if h.Away.IsZero() {
			h.Away = now
		}
		if now.Sub(h.Away) < leftTownAfter {
			return
		}
		why = "left town"
	}
	t.itemSaleOver(0)
	t.dropHandover(why)
}

// lapsed reports whether the open window answers a hand-over's trade request after the
// hand-over ended: its holder cancels it rather than trade its goods as with any player.
func (t *Trade) lapsed() bool {
	h, tr := &t.hand, &t.d.World.Trade
	return h.Asked != 0 && tr.PartnerID == h.Asked && tr.At.Sub(h.AskedAt) < lapseAfter
}

// handoverStands reports whether the customer's hand-over e still stands on its side: a
// crafting hand-over's rows are still carried and kept aside for its workshop, a sale's
// scroll or item is still carried, a project's recipe is still the open project's.
func (t *Trade) handoverStands(e Handover) bool {
	hk := &t.d.Hooks
	switch h := &t.hand; {
	case h.Rows != nil:
		return hk.CraftAsideStands != nil && hk.CraftAsideStands(e)
	case h.Sale != 0:
		return t.carried(h.Sale) > 0
	}
	return t.projectsOn() && hk.ProjectRecipe != nil && hk.ProjectRecipe() == e.Recipe()
}

// saleUnwanted reports whether the posted customer sale e, still unclaimed, has no buyer
// left (Hooks.ItemSaleStands): a claimed one is the claimer's to end.
func (t *Trade) saleUnwanted(e Handover, now time.Time) bool {
	f := t.d.Hooks.ItemSaleStands
	return t.hand.Sells && e.State() == botclient.HandoverPosted && f != nil && !f(e, now)
}

func (t *Trade) projectsOn() bool {
	f := t.d.Hooks.ProjectsOn
	return f != nil && f()
}

// postProject posts the open project's hand-over once per town visit (Run.Post) and reports
// whether it did: the bot in a town of the board, no clan crafter taking the project, the
// scroll carried, the stock covering the chain, no known workshop listing every step and a
// board workshop of the town that could register the scroll and lists every other step
// (handoverTarget), which the post names as its only claimants.
func (t *Trade) postProject(now time.Time) bool {
	h, hk := &t.hand, &t.d.Hooks
	if !h.Post || !t.projectsOn() || hk.ProjectRecipe == nil || hk.ProjectRecipe() == 0 || hk.MemberActive != nil && hk.MemberActive() {
		return false
	}
	if hk.ProjectScroll == nil || hk.ProjectComplete == nil || hk.ChainStock == nil || hk.ProjectOrderable == nil {
		return false
	}
	if t.carried(hk.ProjectScroll()) <= 0 || !hk.ProjectComplete() {
		return false
	}
	town, ok := t.BoardTown(now)
	if !ok {
		return false
	}
	inv, stock := hk.ChainStock()
	if hk.ProjectOrderable(inv, stock, now) {
		return false
	}
	crafters := t.handoverTarget(town, inv, stock, now)
	if len(crafters) == 0 {
		return false
	}
	recipe := hk.ProjectRecipe()
	h.Post, h.ID, h.Sent, h.Failed, h.Handed = false, t.d.Cfg.Market.PostHandover(t.d.World.Self.ObjectID, recipe, town, crafters, 0, now), time.Time{}, false, 0
	h.Sale, h.Price = 0, 0
	t.log().Info("recipe hand-over posted", "recipe", recipe, "town", town, "crafters", len(crafters))
	return true
}

// dropHandover forgets the customer's hand-over for why; a sale's goes off the board.
func (t *Trade) dropHandover(why string) {
	h := &t.hand
	h.Away = time.Time{}
	if h.ID != 0 {
		t.log().Info("recipe hand-over over", "id", h.ID, "why", why)
		t.endSalePost()
	}
	if h.Sale != 0 {
		// The sale settled or failed: a found want claim on its scroll or item ends (DH1,
		// DH6).
		if f := t.d.Hooks.WantSaleOver; f != nil {
			f(h.Sale)
		}
	}
	h.ID, h.Sent, h.Failed, h.Handed, h.Sale, h.Price, h.Rows, h.Sells, h.Offered, h.Taken, h.Crafter = 0, time.Time{}, false, 0, 0, 0, nil, false, 0, false, 0
}

// DropHandover forgets the customer's hand-over for why: the party's crafting hand-over and
// the posts of the market and the project end one this way. While the trade its request
// opened is under way it does nothing: the trade's end settles it. Off: nothing.
func (t *Trade) DropHandover(why string) {
	if t.on() && !(t.d.World.Trade.Open() && !t.hand.Sent.IsZero() && t.d.World.Trade.PartnerID == t.hand.Asked) {
		t.dropHandover(why)
	}
}

// HandoverHanded reports whether the open project's scroll went to a workshop by a
// hand-over the board still keeps: the project's loss check holds off. Off: false.
func (t *Trade) HandoverHanded() bool {
	if !t.on() || t.d.Hooks.ProjectRecipe == nil {
		return false
	}
	h := &t.hand
	return h.Handed != 0 && h.Handed == t.d.Hooks.ProjectRecipe()
}

// ClaimLive reports whether the workshop holds a live claim at now, forgetting one the board
// dropped (expired, or its customer ended it) once no trade with the customer is open, and
// releasing a customer sale's whose holder is out of sight past HandoverWait. Off: false.
func (t *Trade) ClaimLive(now time.Time) bool { return t.on() && t.claimLive(now) }

func (t *Trade) claimLive(now time.Time) bool {
	c := &t.hand
	if c.Claim == 0 {
		return false
	}
	w := t.d.World
	if tr := &w.Trade; tr.Open() && tr.PartnerID == c.Customer && !c.Traded {
		// Its end settles the claim (Done), whatever the board says by then.
		return true
	}
	if e, ok := t.boardHandover(c.Claim, now); ok && e.Crafter() == w.Self.ObjectID {
		if !t.holderGone(now) {
			return true
		}
		t.log().Info("demand: item sale holder not in sight", "id", c.Claim, "item", c.Scroll, "holder", c.Customer)
		t.release(c.Claim)
	}
	t.log().Info("recipe hand-over claim over", "id", c.Claim, "traded", c.Traded)
	if !c.Traded {
		t.giveUp(c.claimErrand(), errand.StepClaim, errand.ReasonTimeout)
	}
	t.forgetClaim()
	return false
}

// holderGone reports whether the holder of the workshop's claimed customer sale is not coming:
// out of its sight HandoverWait after it stood ready. The holder walks to a ready claimer at
// once and waits in town for it, so it is in sight long before; past the wait the workshop may
// open a store, which refuses the holder's request, so the rest of the claim's time buys
// nothing.
func (t *Trade) holderGone(now time.Time) bool {
	c := &t.hand
	if !c.Buys || c.Traded || c.ReadyAt.IsZero() || now.Sub(c.ReadyAt) < botclient.HandoverWait {
		return false
	}
	o := t.d.World.Objects[c.Customer]
	return o == nil || o.Kind != botclient.KindPlayer
}

// forgetClaim forgets the bot's claim of a hand-over.
func (t *Trade) forgetClaim() {
	c := &t.hand
	c.Claim, c.Customer, c.Recipe, c.Scroll, c.ReadyAt, c.Traded, c.Forced, c.Pays, c.Takes, c.Buys, c.Units = 0, 0, 0, 0, time.Time{}, false, false, 0, nil, false, 0
	c.TradedAt, c.Held, c.Seen = time.Time{}, 0, false
}

// endSale forgets the claim of a sale (a price, a scroll) whose registration is over: the board keeps
// the entry, done, until its claim's end (handoverClaimTTL), and a claim held that long would keep the
// workshop from the customer's next scroll of the same visit (#1551), which the customer posts at once
// and which waits a shorter time (HandoverPostTTL). A project's hand-over, a crafting one and a
// customer sale's item keep theirs.
func (t *Trade) endSale() {
	if c := &t.hand; c.Pays > 0 && !c.Buys && c.Takes == nil {
		t.log().Info("recipe hand-over sale settled", "id", c.Claim, "recipe", c.Recipe)
		t.forgetClaim()
	}
}

// claimed records the bot's claim of posted hand-over e: a customer sale's item is the
// template it takes, units of them at e's price each, a recipe's its scroll, one.
func (t *Trade) claimed(e Handover, units int32) {
	c := &t.hand
	c.Claim, c.Customer, c.Recipe = e.ID(), e.Customer(), e.Recipe()
	c.Scroll, c.Buys = e.Item(), e.Item() != 0
	if !c.Buys {
		c.Scroll = t.d.Cfg.Travel.Recipes()[e.Recipe()].ScrollID
	}
	c.ReadyAt, c.Traded, c.Forced, c.Pays, c.Takes = time.Time{}, false, false, e.Price(), e.Rows()
	c.TradedAt, c.Held, c.Seen = time.Time{}, 0, false
	c.Units = max(units, 1)
	if c.Buys {
		c.Pays = e.Price() * c.Units
	}
	t.log().Info("recipe hand-over claimed", "id", e.ID(), "recipe", e.Recipe(), "item", e.Item(), "customer", e.Customer(), "price", e.Price(), "count", c.Units, "rows", len(e.Rows()))
}

// handoverClaim reports whether the workshop holds a live claim at now, claiming first, when
// it holds none, the oldest post of its town that names it (its listing covers the
// customer's chain) and it could register the scroll of (Hooks.Learnable), only in its town
// spell's sessions step, a shot recipe's sale first (Hooks.HandoverOrder). A sale post (a
// price) it claims when it buys the scroll and the adena past its workshop tier's floor pays
// the price.
func (t *Trade) handoverClaim(now time.Time) bool {
	if t.claimLive(now) {
		return true
	}
	m, hk := t.d.Cfg.Travel, &t.d.Hooks
	if !view.Workshops(t.d.Persona, m) || hk.WorkshopSessions == nil || !hk.WorkshopSessions() || m.Recipes() == nil || t.d.Cfg.Market == nil {
		return false
	}
	town, ok := t.BoardTown(now)
	if !ok {
		return false
	}
	self := t.d.World.Self.ObjectID
	posted := t.readBoard(now).Handovers()
	if hk.HandoverOrder != nil {
		posted = hk.HandoverOrder(posted)
	}
	for _, e := range itemSalesByPrice(posted) {
		if e.State() != botclient.HandoverPosted || e.Town() != town || e.Customer() == self || !slices.Contains(e.Crafters(), self) || !t.takesHandover(e) {
			continue
		}
		if t.claim(e, self, town, now) {
			return true
		}
	}
	return false
}

// claim has the workshop self claim posted hand-over e of town on the board, a customer
// sale's for the units it takes of it (Hooks.BuysUnits), and records it (claimed).
func (t *Trade) claim(e Handover, self int32, town int, now time.Time) bool {
	r, units := t.d.Cfg.Market, int32(1)
	if e.Item() == 0 {
		if !r.ClaimHandover(e.ID(), self, town, now) {
			return false
		}
	} else {
		got, ok := r.ClaimHandoverUnits(e.ID(), self, town, t.d.Hooks.BuysUnits(e), now)
		if !ok {
			return false
		}
		units = got
	}
	t.claimed(e, units)
	return true
}

// itemSalesByPrice is posted with its customer sales ordered among their own places, the
// highest price first and the oldest of a price first, so a cheap material's post holds back
// no crafted one's; every other post keeps its place.
func itemSalesByPrice(posted []Handover) []Handover {
	var at []int
	var sales []Handover
	for i, e := range posted {
		if e.Item() != 0 {
			at, sales = append(at, i), append(sales, e)
		}
	}
	slices.SortStableFunc(sales, func(a, b Handover) int { return cmp.Compare(b.Price(), a.Price()) })
	out := slices.Clone(posted)
	for i, e := range sales {
		out[at[i]] = e
	}
	return out
}

// takesHandover reports whether the workshop would claim posted hand-over e: a crafting
// one's when it takes its rows, a project's when it can register the scroll now, a sale's
// when it buys the scroll and the adena past its workshop tier's floor pays the price, a
// customer sale's when it wants the item at that price.
func (t *Trade) takesHandover(e Handover) bool {
	hk := &t.d.Hooks
	switch {
	case e.Item() != 0:
		return hk.BuysUnits != nil && hk.BuysUnits(e) > 0
	case len(e.Rows()) > 0:
		return hk.TakesCraft != nil && hk.TakesCraft(e.Rows())
	case e.Price() <= 0:
		return hk.Learnable != nil && hk.Learnable(e.Recipe())
	}
	return hk.BuysScroll != nil && hk.BuysScroll(t.d.Cfg.Travel.Recipes()[e.Recipe()].ScrollID) && t.salePays(e.Price())
}

// salePays reports whether the claimer's adena past its floor pays price, a workshop's
// tier's, a customer's gear tier's (DH6): the claim's test, and again before the trade's
// add, so the floor holds whatever the claimer spent since its claim.
func (t *Trade) salePays(price int32) bool {
	tier := needs.TierWorkshop
	if !view.Workshops(t.d.Persona, t.d.Cfg.Travel) {
		tier = needs.TierGear
	}
	return int64(t.carried(adenaID))-t.d.Shop.Floor(tier) >= int64(price)
}

// salePaid reports whether trade offer rows other are the sale's pay: one row of adena of at
// least price.
func salePaid(other []TradeItem, price int32) bool {
	return len(other) == 1 && other[0].TemplateID == adenaID && other[0].Count >= price
}

// HandoverStoreRule is the hand-over check of the store's rules: a claim the workshop holds,
// or makes now, ends its store session at once (Hooks.EndSession) until it stood ready for
// HandoverWait; rule "store" then quits and stands. A session started past the wait
// (HandoverHolds let it) is left alone. It never takes the turn. Off: no decision.
func (t *Trade) HandoverStoreRule(now time.Time) (Action, bool) {
	if !t.on() {
		return Action{}, false
	}
	hk := &t.d.Hooks
	if !(hk.StoreStands != nil && hk.StoreStands()) && t.handoverClaim(now) && !t.hand.Traded &&
		(t.hand.ReadyAt.IsZero() || now.Sub(t.hand.ReadyAt) < botclient.HandoverWait) && hk.EndSession != nil {
		hk.EndSession()
	}
	return Action{}, false
}

// HandoverHolds reports whether the workshop's claim keeps it out of any store at now: while
// a store session still closes; standing out of one, marked ready on the board, for
// HandoverWait or while the claimed customer's trade is open; once the scroll came in, until
// its registration ends (the book has the recipe, the scroll is gone or its learning was
// refused), which makes the next session a workshop one. A crafting hand-over's rows have no
// registration to wait for. Off: false.
func (t *Trade) HandoverHolds(now time.Time) bool {
	if !t.on() || !t.handoverClaim(now) {
		return false
	}
	c, hk, w := &t.hand, &t.d.Hooks, t.d.World
	if c.Traded {
		if c.Forced || c.Takes != nil {
			return false
		}
		refused := hk.ScrollRefused != nil && hk.ScrollRefused(c.Scroll)
		if w.Recipes.Has(c.Recipe) || t.scrollGone(now) || refused {
			c.Forced = true
			if hk.ForceWorkshop != nil {
				hk.ForceWorkshop()
			}
			t.endSale()
			return false
		}
		var scrolls map[int32][]int32
		if hk.RecipeScrolls != nil {
			scrolls = hk.RecipeScrolls()
		}
		learnable := func(r int32) bool { return hk.Learnable != nil && hk.Learnable(r) }
		if c.Pays > 0 && !slices.ContainsFunc(scrolls[c.Scroll], learnable) {
			// A bought scroll one craft level up: kept until the craft reaches it, no
			// registration to wait for.
			c.Forced = true
			t.endSale()
			return false
		}
		return true
	}
	if t.storeActive() || w.Self.StoreType != 0 {
		return true
	}
	if c.ReadyAt.IsZero() {
		if w.Self.Moving(now) {
			// Ready where it stands: a walk under way would carry it out of the
			// customer's range (#1658).
			return true
		}
		if !t.d.Cfg.Market.ReadyHandover(c.Claim, w.Self.ObjectID, w.Self.Position(now), now) {
			return false
		}
		c.ReadyAt = now
	}
	if tr := &w.Trade; tr.Open() && tr.PartnerID == c.Customer {
		return true
	}
	return now.Sub(c.ReadyAt) < botclient.HandoverWait
}

// scrollGone reports whether the scroll the workshop took is gone from its bag at now: used
// once it had been seen in it. The trade's end comes before the InventoryUpdate that puts the
// scroll in the bag (botclient.HandoverScrollWait), so an empty bag counts only once the scroll
// was seen there or the bound passed. The bag held Held scrolls of the template before the
// trade: seen is more than that, and the scroll is gone with the bag back to it; a bag that
// holds one of its own stays held until the book has the recipe, as when the scroll is not seen.
func (t *Trade) scrollGone(now time.Time) bool {
	c := &t.hand
	n := t.carried(c.Scroll)
	c.Seen = c.Seen || n > c.Held
	return c.Seen && n <= c.Held || n <= 0 && now.Sub(c.TradedAt) >= botclient.HandoverScrollWait
}

// handoverPartner reports whether partner is the customer of the claim the workshop stands
// ready for: the board-keyed exemption of accept.
func (t *Trade) handoverPartner(partner int32, now time.Time) bool {
	c := &t.hand
	return partner != 0 && partner == c.Customer && !c.Traded && !c.ReadyAt.IsZero() && t.claimLive(now)
}

// handoverTrade reports which side of a hand-over the open trade is: crafter true for the
// workshop's trade with its claimed customer, false for the customer's with the crafter of
// its ready hand-over; ok false for any other trade.
func (t *Trade) handoverTrade(now time.Time) (crafter, ok bool) {
	tr, h := &t.d.World.Trade, &t.hand
	if !tr.Open() {
		return false, false
	}
	if h.Claim != 0 && tr.PartnerID == h.Customer && !h.Traded {
		return true, true
	}
	if h.ID != 0 && h.Handed == 0 && !h.Sent.IsZero() {
		// The crafter's brain may handle its SendTradeDone first and mark the board done
		// before this one's arrives.
		if e, live := t.boardHandover(h.ID, now); live && (e.State() == botclient.HandoverReady || e.State() == botclient.HandoverDone) && e.Crafter() == tr.PartnerID {
			return false, true
		}
	}
	return false, false
}

// handoverStep is the bot's next move in a hand-over trade (7.4). The customer adds its one
// scroll, takes nothing, and confirms only after the crafter did; the crafter offers
// nothing, takes only one unit of the claimed scroll in one row, and confirms once that row
// is in. In a sale (#903) the crafter offers the price in one adena row, added first and
// only from adena past its floor (salePays), and the customer takes only that row, of at
// least its price. A customer sale of a count (#1595) runs the same with that many units of
// the item in the customer's one add and the crafter's one row, and the price of them all. A
// crafting hand-over's sides are the party's (Hooks.CraftHandStep, CraftTakeStep). Anything
// else, a timeout or a fight cancels the trade.
func (t *Trade) handoverStep(crafter bool, now time.Time) Action {
	tr, p, hk, w := &t.d.World.Trade, &t.d.Persona.Trade, &t.d.Hooks, t.d.World
	if p.Timeout > 0 && now.Sub(tr.At) >= p.Timeout {
		t.logTimedOut(crafter, now)
		return botclient.TradeCancelAction()
	}
	if w.Self.InCombat {
		return botclient.TradeCancelAction()
	}
	if crafter && t.hand.Takes != nil {
		if hk.CraftTakeStep == nil {
			return botclient.TradeCancelAction()
		}
		return hk.CraftTakeStep(now)
	}
	if !crafter && t.hand.Rows != nil {
		if hk.CraftHandStep == nil {
			return botclient.TradeCancelAction()
		}
		return hk.CraftHandStep(now)
	}
	if crafter {
		scroll, pays, units := t.hand.Scroll, t.hand.Pays, max(t.hand.Units, 1)
		if len(tr.Other) > 1 || len(tr.Other) == 1 && (tr.Other[0].TemplateID != scroll || tr.Other[0].Count != units) {
			return botclient.TradeCancelAction()
		}
		switch {
		case pays <= 0 && len(tr.Own) > 0, pays > 0 && len(tr.Own) > 0 && !salePaid(tr.Own, pays):
			return botclient.TradeCancelAction()
		case pays > 0 && tr.Added() == 0:
			if !t.salePays(pays) {
				return botclient.TradeCancelAction()
			}
			for _, row := range tr.Offerable {
				if row.TemplateID == adenaID && row.Count >= pays {
					return botclient.AddTradeItemAction(TradeItem{ObjectID: row.ObjectID, TemplateID: adenaID, Count: pays})
				}
			}
			return botclient.TradeCancelAction()
		}
		if tr.OwnOk || tr.Confirmed() || len(tr.Other) == 0 || pays > 0 && len(tr.Own) == 0 || !view.InTradeRange(w, tr.PartnerID, now) {
			return Action{}
		}
		return botclient.TradeConfirmAction()
	}
	var scroll int32
	if hk.ProjectScroll != nil {
		scroll = hk.ProjectScroll()
	}
	price, units := int32(0), int32(1)
	if h := &t.hand; h.Sale != 0 {
		scroll, price = h.Sale, h.Price
		if h.Sells {
			// The count the claimer took, which the board's entry carries; the price is of them all.
			units = t.saleUnits(h.ID, now)
			price *= units
		}
	}
	if len(tr.Own) > 1 || price <= 0 && len(tr.Other) > 0 || price > 0 && len(tr.Other) > 0 && !salePaid(tr.Other, price) {
		return botclient.TradeCancelAction()
	}
	if tr.OwnOk || tr.Confirmed() {
		return Action{}
	}
	if tr.Added() == 0 {
		if tr.OtherOk {
			return botclient.TradeCancelAction()
		}
		if price > 0 && len(tr.Other) == 0 {
			return Action{} // a sale: the crafter's price row comes first
		}
		for _, row := range tr.Offerable {
			// The server drops an add of more than the stack holds, with no answer.
			if row.TemplateID == scroll && row.Count >= units {
				return botclient.AddTradeItemAction(TradeItem{ObjectID: row.ObjectID, TemplateID: scroll, Count: units, SubCategory: row.SubCategory})
			}
		}
		return botclient.TradeCancelAction()
	}
	if len(tr.Own) == 0 || !tr.OtherOk || price > 0 && len(tr.Other) == 0 || !view.InTradeRange(w, tr.PartnerID, now) {
		return Action{}
	}
	return botclient.TradeConfirmAction()
}

// saleUnits are the units the customer sale id of the board hands at now: one with no entry.
func (t *Trade) saleUnits(id int, now time.Time) int32 {
	e, ok := t.boardHandover(id, now)
	if !ok {
		return 1
	}
	return e.Count()
}

// Done moves a hand-over on with the server's SendTradeDone, before the world applies it: a
// settled hand-over trade marks the hand-over done on the board (the customer's project
// keeps its scroll gone, HandoverHanded; the crafter registers it next), and one that ended
// without a trade ends the customer's wait (the handler "handover"). Off: nothing.
func (t *Trade) Done(e botclient.SendTradeDone, now time.Time) {
	if !t.on() {
		return
	}
	h := &t.hand
	crafter, ok := t.handoverTrade(now)
	// The server ended a trade: no request waits for a window any more.
	h.Asked = 0
	if !ok {
		if h.ID != 0 && !h.Sent.IsZero() && h.Handed == 0 {
			if !e.Success {
				t.handoverFailed(errand.StepRequest, errand.ReasonUnsettled)
			}
			h.Failed = true
			t.endSalePost()
		}
		return
	}
	if !e.Success {
		if !crafter {
			t.handoverFailed(errand.StepRequest, errand.ReasonUnsettled)
		}
		return
	}
	self, r := t.d.World.Self.ObjectID, t.d.Cfg.Market
	if r == nil {
		return
	}
	if crafter {
		h.Traded, h.TradedAt, h.Held, h.Seen = true, now, t.carried(h.Scroll), false
		r.DoneHandover(h.Claim, self, now)
		if h.Buys {
			units := max(h.Units, 1)
			t.log().Info("demand: item bought", "id", h.Claim, "item", h.Scroll, "holder", h.Customer, "price", h.Pays/units, "count", units)
			if f := t.d.Hooks.ItemBought; f != nil {
				f(h.Scroll, units, now)
			}
			t.forgetClaim()
			return
		}
		t.log().Info("recipe hand-over scroll received", "id", h.Claim, "recipe", h.Recipe, "paid", h.Pays, "rows", len(h.Takes))
		return
	}
	switch {
	case h.Rows != nil:
		r.DoneHandover(h.ID, self, now)
		if f := t.d.Hooks.CraftAsideDone; f != nil {
			f(h.Rows)
		}
		t.log().Info("crafting hand-over handed", "id", h.ID, "rows", len(h.Rows))
		t.dropHandover("handed")
	case h.Sells:
		units := t.saleUnits(h.ID, now)
		r.DoneHandover(h.ID, self, now)
		t.log().Info("demand: item sold", "id", h.ID, "item", h.Sale, "customer", t.d.World.Trade.PartnerID, "price", h.Price, "count", units)
		t.itemSaleOver(units)
		t.dropHandover("sold")
	case h.Sale != 0:
		r.DoneHandover(h.ID, self, now)
		t.log().Info("recipe scroll sold", "id", h.ID, "scroll", h.Sale, "price", h.Price)
		t.dropHandover("sold")
	default:
		if t.d.Hooks.ProjectRecipe != nil {
			h.Handed = t.d.Hooks.ProjectRecipe()
		}
		r.DoneHandover(h.ID, self, now)
		t.log().Info("recipe hand-over scroll handed", "id", h.ID, "recipe", h.Handed)
	}
}

// Message moves a hand-over on with a system message, before the world applies it: a refusal
// of the customer's trade request ends its hand-over's wait (the handler "handover"). Off:
// nothing.
func (t *Trade) Message(e botclient.SystemMessage, now time.Time) {
	if !t.on() {
		return
	}
	h := &t.hand
	if h.ID != 0 && !h.Sent.IsZero() && !t.d.World.Trade.Open() && h.Handed == 0 && botclient.TradeRequestRefused(e.ID) {
		t.handoverFailed(errand.StepRequest, errand.ReasonRefused)
	}
}

// handoverSent records the customer's trade request to partner at now.
func (t *Trade) handoverSent(partner int32, now time.Time) {
	h := &t.hand
	if h.ID == 0 || !h.Sent.IsZero() {
		return
	}
	if e, ok := t.boardHandover(h.ID, now); ok && e.Crafter() == partner {
		h.Sent, h.Asked, h.AskedAt = now, partner, now
	}
}

// logTimedOut names what a hand-over trade that ran out of time waited for: each side's
// rows and confirms, the distance to the partner and whether either side walks.
func (t *Trade) logTimedOut(crafter bool, now time.Time) {
	w := t.d.World
	id, side := t.hand.ID, "customer"
	if crafter {
		id, side = t.hand.Claim, "crafter"
	}
	dist, walking := -1.0, false
	if o := w.Objects[w.Trade.PartnerID]; o != nil {
		dist, walking = botclient.Dist2D(w.Self.Position(now), o.Position(now)), o.Moving(now)
	}
	t.log().Info("hand-over trade timed out", "id", id, "side", side, "own", len(w.Trade.Own), "other", len(w.Trade.Other),
		"own_ok", w.Trade.OwnOk, "other_ok", w.Trade.OtherOk, "distance", int(dist), "in_range", view.InTradeRange(w, w.Trade.PartnerID, now),
		"walking", w.Self.Moving(now), "partner_walking", walking)
}
