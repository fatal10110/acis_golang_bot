package store

import (
	"log/slog"
	"math/rand/v2"
	"slices"
	"time"
	"unicode/utf16"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// adenaID is adena's template.
const adenaID = 57

// Private sell store timing and limits.
const (
	// ReplyTimeout is how long an opening waits for the manage list after
	// RequestPrivateStoreManageSell, and for the UserInfo showing the store open after
	// SetPrivateStoreListSell. The server refuses a seated or standing-up player, a busy one and a
	// dead one without a word (network/privatestore.go tryOpenStore), and closes the store on a
	// list it refuses, mostly without one (setSellStoreList).
	ReplyTimeout = 5 * time.Second
	// StandSettle is how long after its stand-up the bot waits before it opens: the server
	// refuses a player still standing up, for its sitStandDelay of 2.5 s.
	StandSettle = 3 * time.Second
	// TitleMax is the longest store title in UTF-16 units: the server drops a longer one silently
	// (privatestore.MaxMessageLength).
	TitleMax = 29
)

// Store types of UserInfo and CharInfo (privatestore.OperateType) the sell store shows.
const (
	typeSell        = 1
	typePackageSell = 8
)

// The store types the buy store and the workshop show once open.
const (
	typeBuy         = 3
	typeManufacture = 5
)

// step is where an opening or an open store stands.
type step uint8

const (
	// idle: no store, no opening under way.
	idle step = iota
	// askManage waits for the manage list.
	askManage
	// manage has the manage list; the title goes out next.
	manage
	// titled sent the title; the list goes out next.
	titled
	// listed waits for the UserInfo showing the store open.
	listed
	// open is open for business.
	open
	// quit takes a failed opening's manage state down: the server refuses every later opening
	// from it.
	quit
	// stand ends a session quit for an attack or its deadline: once the server shows the store
	// closed, the bot stands up, then the place goes back (standFromStore).
	stand
)

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the store registry (Stores, the places and the board), the travel map (the
	// reference prices and the NPC shops' goods) and the market registry (Market).
	Cfg     *botclient.BrainConfig
	Log     *slog.Logger
	Metrics *botmetrics.Bot
	// Rand draws the session's markup and its deadline; nil takes the lowest markup and the
	// shortest session.
	Rand *rand.Rand
	// Shop keeps what the bot keeps rather than sell (KeepsItem); nil is the shop off, which
	// keeps nothing. WearsNext, KeepsForSet and FallsBack are gear's answers about a carried
	// item; nil: the gear off.
	Shop                              *shop.Shop
	WearsNext, KeepsForSet, FallsBack func(it Item) bool
	// KeepsFallback is gear's answer for the one carried weapon it falls back to, which the
	// workshop's products store does not list; nil: the gear off.
	KeepsFallback func(it Item) bool
	// Orders say whom the bot follows or assists (a GM's order; nil: the panel orders off, and
	// the bot's party leader only). Trade holds the hand-over's claim; nil: the trade off.
	Orders *orders.Orders
	Trade  *trade.Trade
	// Visits reports whether one of the shop, gatekeeper trip, newbie guide, class change, dyes and
	// training visits runs (the present tradeReady's six; the other errands do not hold the
	// store). Nil: none does.
	Visits func() bool
	// Cast reports whether a cast the bot asked for still waits for its answer (combat's
	// CastPending); nil: none does.
	Cast func(now time.Time) bool
	// StoodAt is when the bot last stood up, the kernel's record (the present store.stoodAt is the
	// same event's); nil is never.
	StoodAt func() time.Time
	Hooks   Hooks
}

// Store is the bot's private store (rule "store"), owned by the brain's goroutine.
type Store struct {
	d    Deps
	fact facts.Store
	// stand is the sit/stand toggle, set when the feature is wired (Wire); wired is whether the
	// store's sent hook runs, which the quit of a store the bot did not open needs.
	stand func(now time.Time) Action
	wired bool

	kind Kind
	step step
	// waitUntil is when an answer the step waits for is given up on.
	waitUntil time.Time
	// candidates are the manage list's candidates of the opening.
	candidates []botclient.StoreItem
	// claim is the store registry's claim, held while claimed.
	claim   int
	claimed bool
	// adenaAtOpen is the adena carried when the list went out; sold is the adena the session's
	// stores brought in (StorePolicy.Budget), and productsSold what its stores of products did
	// (WorkshopPolicy.Budget).
	adenaAtOpen, sold, productsSold int64
	// markup is the session's markup in percent, drawn at its first opening.
	markup int
	// prices are the unit prices of the loot templates the store sells, from the manage lists;
	// trades sell at them too.
	prices map[int32]int32
	// unsold are the loot templates the last stores that reached their deadline listed and sold
	// none of, with their lowered markup (expireStore); they outlive the sessions.
	unsold map[int32]unsoldLoot
	// awayFromTown holds the next loot store after one that reached its deadline until the bot
	// stood out of every store town (startStore).
	awayFromTown bool
	// valuables are the released valuable rows the last list carried: their sales count in the
	// valuables budget (countSold).
	valuables []listedRow
	// listed are every row the last list carried, for the market board (publishListing).
	listed []listedRow
	// nextAt is when the bot may start the next opening.
	nextAt time.Time
	// deadline is when the session quits, zero for none (StorePolicy.SessionMax).
	deadline time.Time
	// threat is a monster or a flagged player walking up to the bot during the session
	// (Threat); standing has the quit under way end in stand.
	threat, standing bool
	// products marks a workshop's sell store session of its products, apart from the merchant's
	// of its loot.
	products bool
	// bought and spent are the units the bot's buy stores took in and the adena they cost, fees
	// the adena its workshops brought in and orders the orders they took: the totals of its life,
	// which the sessions' ends keep (the inspect's workshop figures).
	bought, spent, fees int64
	orders              int
}

// listedRow is a row a sell list carried: its item and enchant, and the units of its object
// carried when it went out.
type listedRow struct {
	row     Row
	item    int32
	enchant uint16
	atList  int64
}

// New is the store of the bot d describes.
func New(d Deps) *Store { return &Store{d: d} }

// on reports whether the store can run.
func (s *Store) on() bool {
	return s != nil && s.d.World != nil && s.d.Persona != nil && s.d.Cfg != nil
}

// Hooks are the hooks of the value, which the features set in their own wire calls; nil on a nil
// receiver, the feature off, where there is nothing to set.
func (s *Store) Hooks() *Hooks {
	if s == nil {
		return nil
	}
	return &s.d.Hooks
}

// Wire tells the store its feature is wired: the stand-up toggle the quit ends with, and that the
// sent hook runs. Until then the store is the always part's only, which holds the row, its stop
// and its fact: a store the server shows that the bot did not open is quit once per Retry
// without the sent hook (Rule).
func (s *Store) Wire(stand func(now time.Time) Action) {
	if s == nil {
		return
	}
	s.stand, s.wired = stand, true
}

// Fact is the store's fact the kernel reads to choose the table; nil on a nil receiver.
func (s *Store) Fact() *facts.Store {
	if s == nil {
		return nil
	}
	return &s.fact
}

// setStep moves the store to step st, and the fact with it.
func (s *Store) setStep(st step) {
	s.step = st
	s.fact.Active = st != idle
}

// Active reports whether an opening is under way or the store is open: store mode, whatever the
// server shows yet. Off: false.
func (s *Store) Active() bool { return s.on() && s.step != idle }

// Stands reports whether the session ends with the stand-up after a quit (trade's StoreStands).
// Off: false.
func (s *Store) Stands() bool { return s.on() && s.step == stand }

// Kind is the kind of the session; Products whether it is the sell store of the workshop's
// products. Off: the loot sell store.
func (s *Store) Kind() Kind {
	if !s.on() {
		return Sell
	}
	return s.kind
}

func (s *Store) Products() bool { return s.on() && s.products }

// SetProducts marks the session the workshop's sell store of its products (startProducts).
func (s *Store) SetProducts(on bool) {
	if s.on() {
		s.products = on
	}
}

// Sold and ProductsSold are the adena the session's loot stores and product stores brought in;
// Gain is what the open store brought in since its list went out (the inspect's storeGain). Off: 0.
func (s *Store) Sold() int64 {
	if !s.on() {
		return 0
	}
	return s.sold
}

func (s *Store) ProductsSold() int64 {
	if !s.on() {
		return 0
	}
	return s.productsSold
}

// Counting reports whether the store is listed or open, whose sales are counted. Off: false.
func (s *Store) Counting() bool { return s.on() && (s.step == open || s.step == listed) }

// Gain is the adena the store brought in since its list went out: what is carried over
// adenaAtOpen. A buy store brings in none.
func (s *Store) Gain() int64 {
	if !s.on() || s.kind == Buy {
		return 0
	}
	it, ok := s.d.World.Inventory.ByTemplate(adenaID)
	if !ok {
		return 0
	}
	return max(int64(it.Count)-s.adenaAtOpen, 0)
}

// ListedPrice reports the price at which the open store lists carried object obj, a released
// valuable with units left of its row.
func (s *Store) ListedPrice(obj int32) (int64, bool) {
	if !s.on() || s.step != open {
		return 0, false
	}
	for _, l := range s.valuables {
		if it, ok := s.d.World.Inventory.Items[l.row.Object]; ok && l.row.Object == obj && it.Count > 0 {
			return int64(l.row.Price), true
		}
	}
	return 0, false
}

// packets is what the kind of the session sends: the sell store's own, the hook's for the
// other kinds and the products' title and list (the present storeKinds).
func (s *Store) packets() Packets {
	p := Packets{
		Manage: botwire.EncodeRequestPrivateStoreManageSell,
		Title: func() []byte {
			if t := s.d.Persona.Store.Title; t != "" && TitleFits(t) {
				return botwire.EncodeSetPrivateStoreMsgSell(t)
			}
			return nil
		},
		List: func() []byte {
			if rows := s.rows(); len(rows) > 0 {
				return botwire.EncodeSetPrivateStoreListSell(false, rows)
			}
			return nil
		},
		Quit: botwire.EncodeRequestPrivateStoreQuitSell,
		Open: []uint8{typeSell, typePackageSell},
	}
	if f := s.d.Hooks.Packets; f != nil && (s.kind != Sell || s.products) {
		o := f(s.kind, s.products)
		if o.Manage != nil {
			p.Manage = o.Manage
		}
		if o.Quit != nil {
			p.Quit = o.Quit
		}
		if o.Open != nil {
			p.Open = o.Open
		}
		p.Title, p.List = o.Title, o.List
	}
	return p
}

// rows is the sell list of the loot store.
func (s *Store) rows() []Row { return s.storeRows() }

// TitleFits reports whether title is short enough for a store title.
func TitleFits(title string) bool { return len(utf16.Encode([]rune(title))) <= TitleMax }

// Rule is the bot's store session: it opens a private store of its kind where the bot stands, then
// holds the bot seated in it until it closes. It also holds a bot the server shows in a store it
// did not open. A bot told to follow or assist another player leaves its store. An attack
// (attacked) or the session's deadline quits the store and stands the bot up, then hands the bot
// back to the play rules, which fight back or escape as usual; so does a workshop idling with too
// little MP (Hooks.Idle). Off: no decision.
func (s *Store) Rule(now time.Time) (Action, bool) {
	if !s.on() {
		return Action{}, false
	}
	a, ok := s.rule(now)
	if ok && !s.wired && a.Kind() == botclient.ActStoreQuit {
		// The sent hook is the feature's own and is not wired: the quit of a store the bot did not
		// open is told here, so that no decision repeats it before Retry.
		s.Sent(a, now)
	}
	return a, ok
}

func (s *Store) rule(now time.Time) (Action, bool) {
	self := &s.d.World.Self
	kind := s.packets()
	if s.called() {
		s.leave(now)
	}
	if s.step != stand {
		expired := s.pastDeadline(now)
		if expired {
			s.expire()
		}
		if s.attacked(now) || expired || s.idles(now) {
			s.EndSession()
		}
	}
	switch s.step {
	case idle:
		if self.StoreType != 0 {
			return Action{}, true
		}
		if s.d.Trade.HandoverHolds(now) {
			// A hand-over claim keeps the workshop out of any store.
			return Action{}, false
		}
		return s.start(now)
	case askManage:
		if now.After(s.waitUntil) {
			s.setStep(quit)
		}
	case manage:
		if p := kind.Title; p != nil {
			if p := p(); p != nil {
				return action(botclient.ActStoreTitle, p), true
			}
		}
		s.setStep(titled)
		return s.rule(now)
	case titled:
		var p []byte
		if kind.List != nil {
			p = kind.List()
		}
		if p == nil {
			s.setStep(quit)
			return s.rule(now)
		}
		return action(botclient.ActStoreList, p), true
	case listed:
		switch {
		case slices.Contains(kind.Open, self.StoreType):
			s.setStep(open)
			s.d.Metrics.MarketStoreSession(s.kind.label())
			s.logProducts()
			s.publish(now)
		case now.After(s.waitUntil):
			s.setStep(quit)
		}
	case open:
		if self.StoreType == 0 {
			// Sold out, or closed by a teleport: the bot stays seated.
			s.CloseStore(now)
		} else {
			s.publish(now)
		}
	case stand:
		return s.standUp(now)
	}
	if s.step == quit {
		return action(botclient.ActStoreQuit, kind.Quit()), true
	}
	return Action{}, true
}

func action(k botclient.ActionKind, payload []byte) Action {
	var a Action
	a.SetKind(k)
	a.SetPayload(payload)
	return a
}

// label is the kind's label of the market counters.
func (k Kind) label() string {
	switch k {
	case Buy:
		return botmetrics.StoreKindBuy
	case Manufacture:
		return botmetrics.StoreKindManufacture
	}
	return botmetrics.StoreKindSell
}

func (s *Store) idles(now time.Time) bool {
	f := s.d.Hooks.Idle
	return f != nil && f(now)
}

// attacked reports whether the bot is under attack at now: in combat, hit recently, or walked up
// to by a monster or a flagged player during the session (Threat).
func (s *Store) attacked(now time.Time) bool {
	w := s.d.World
	if s.threat || w.Self.InCombat {
		return true
	}
	for id := range w.Attackers {
		if w.Attacking(id, now) {
			return true
		}
	}
	return false
}

// Threat notes creature id walking up to the bot (MoveToPawn) while a store session runs or the
// server shows a store: a monster, or a player with a PvP flag or karma, is an attack coming. A
// customer walks up to a store too, so nobody else counts.
func (s *Store) Threat(id int32) {
	if !s.on() || s.step == idle && s.d.World.Self.StoreType == 0 {
		return
	}
	o := s.d.World.Objects[id]
	switch {
	case o == nil:
	case o.Kind == botclient.KindNPC && o.Attackable && !o.Summon, o.Kind == botclient.KindPlayer && (o.PvPFlag != 0 || o.Karma > 0):
		s.threat = true
	}
}

// pastDeadline reports whether the session's deadline passed at now.
func (s *Store) pastDeadline(now time.Time) bool {
	return !s.deadline.IsZero() && !now.Before(s.deadline)
}

// EndSession ends the store session for an attack or its deadline: an opening under way, an open
// store and a store the server shows that the bot did not open quit, counting what they sold, and
// the bot then stands up (stand) before the place goes back. A store that closed already only
// stands. The server leaves the owner seated after a quit (privatestore.go quitPrivateStore).
// Off: nothing.
func (s *Store) EndSession() {
	if !s.on() {
		return
	}
	switch {
	case s.step == idle && s.d.World.Self.StoreType == 0:
		return
	case s.step == open && s.d.World.Self.StoreType == 0:
		s.countSold()
		s.setStep(stand)
		return
	case s.step != quit:
		s.countSold()
		s.setStep(quit)
	}
	s.standing = true
}

// standUp is the session's last step after its quit: it waits up to ReplyTimeout for the server
// to show the store closed, stands the bot up (one toggle per toggle settle), and then ends the
// session, which gives the place back; the next decision runs the play rules.
func (s *Store) standUp(now time.Time) (Action, bool) {
	self := &s.d.World.Self
	switch {
	case self.StoreType != 0 && now.Before(s.waitUntil):
		return Action{}, true
	case self.StoreType == 0 && self.Sitting && s.stand != nil:
		return s.stand(now), true
	}
	s.end(now)
	return Action{}, false
}

// deadlineFrom draws the deadline of a session starting at now between StorePolicy.SessionMin and
// SessionMax, zero for none.
func (s *Store) deadlineFrom(now time.Time) time.Time {
	p := &s.d.Persona.Store
	if p.SessionMax <= 0 {
		return time.Time{}
	}
	d := p.SessionMin
	if p.SessionMax > p.SessionMin && s.d.Rand != nil {
		d += time.Duration(s.d.Rand.Int64N(int64(p.SessionMax-p.SessionMin) + 1))
	}
	return now.Add(d)
}

// called reports whether the bot follows or assists another player (a GM order or its party
// leader): it stays with that player, and a seated store would leave it behind. With the panel
// orders off it is the party leader, as the present followed and assisted are.
func (s *Store) called() bool {
	self := s.d.World.Self.ObjectID
	if o := s.d.Orders; o != nil {
		f := o.Followed()
		return (f != 0 && f != self) || o.Assisted() != 0
	}
	p := &s.d.World.Party
	return p.In() && p.LeaderID != self
}

// Called is called for the valuables and the workshop, which hold their errands while the bot is called
// away. Off: false.
func (s *Store) Called() bool { return s.on() && s.called() }

// leave takes the store down at now for a bot called away (called): an opening under way or an
// open store quits, counting what it sold, and so does a store the server shows that the bot did
// not open, once Retry after the last quit. The server leaves the bot seated (privatestore.go
// quitPrivateStore); once it shows the store closed, the follow and assist rules stand the bot up
// and take over. A store that closed already ends in the rule without a quit, and a session
// already quit for an attack or its deadline (stand) finishes standing up.
func (s *Store) leave(now time.Time) {
	self := &s.d.World.Self
	switch {
	case s.step == quit, s.step == stand, s.step == open && self.StoreType == 0:
	case s.step != idle:
		s.countSold()
		s.setStep(quit)
	case self.StoreType != 0 && !now.Before(s.nextAt):
		s.setStep(quit)
	}
}
