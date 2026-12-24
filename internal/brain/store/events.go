package store

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// ManageList takes the manage list the opening asked for; the rows price its loot once the title
// went out, as an item the server just gave can show in the list before the InventoryUpdate that
// brings it. One arriving after the list went out is the server refusing a row (FillSell): the
// opening is taken down. It is the handler "storeManageList". Off: nothing.
func (s *Store) ManageList(e botclient.PrivateStoreManageListSell) {
	if !s.on() || e.OwnerID != s.d.World.Self.ObjectID || s.kind != Sell {
		return
	}
	switch s.step {
	case askManage:
		s.candidates = sellCandidates(e)
		s.setStep(manage)
	case titled, listed:
		s.setStep(quit)
	}
}

// sellCandidates is what an opening may list: the manage list's candidates and the rows the
// server kept listed from the last session. The server keeps a sell store's list after it closes
// and leaves a listed unit out of the candidates (privatestore.ItemsToSell, RefreshSell), and a
// new list replaces the kept one (FillSell lists on the emptied list), so a listed row is a
// candidate again: a listed item the candidates hold too (a stack listed in part) counts its
// listed units; any other is added, its reference price in its price field as a candidate's.
func sellCandidates(e botclient.PrivateStoreManageListSell) []botclient.StoreItem {
	if len(e.Listed) == 0 {
		return e.Candidates
	}
	out := slices.Clone(e.Candidates)
	for _, l := range e.Listed {
		if l.Count < 1 {
			continue
		}
		if i := slices.IndexFunc(out, func(c botclient.StoreItem) bool { return c.ObjectID == l.ObjectID }); i >= 0 {
			out[i].Count += l.Count
			continue
		}
		l.Price = l.ReferencePrice
		out = append(out, l)
	}
	return out
}

// SentKinds are the frames the store's sent hook reads.
var SentKinds = []botclient.ActionKind{botclient.ActStoreManage, botclient.ActStoreTitle, botclient.ActStoreList, botclient.ActStoreQuit}

// Sent moves the store on once action a went out at now (the sent hook "storeSent"). Off: nothing.
func (s *Store) Sent(a Action, now time.Time) {
	if !s.on() {
		return
	}
	switch a.Kind() {
	case botclient.ActStoreManage:
		s.setStep(askManage)
		s.waitUntil = now.Add(ReplyTimeout)
		s.threat, s.deadline = false, s.deadlineFrom(now)
		if f := s.d.Hooks.Deadline; f != nil && (s.kind != Sell || s.products) {
			s.deadline = f(s.deadline)
		}
	case botclient.ActStoreTitle:
		s.setStep(titled)
	case botclient.ActStoreList:
		s.setStep(listed)
		s.waitUntil = now.Add(ReplyTimeout)
		s.adenaAtOpen = 0
		if f := s.d.Hooks.Listed; f != nil {
			f(now)
		}
		if it, ok := s.d.World.Inventory.ByTemplate(adenaID); ok {
			s.adenaAtOpen = int64(it.Count)
		}
	case botclient.ActStoreQuit:
		// A bot standing with no store shown, an opening's, has nothing to stand from: its
		// session ends with the quit.
		if self := &s.d.World.Self; s.standing && (self.Sitting || self.StoreType != 0) {
			s.setStep(stand)
			s.waitUntil = now.Add(ReplyTimeout)
			return
		}
		s.end(now)
	}
}

// CloseStore ends a store that closed at now, counting what it sold (the Die arm's
// "storeClose" and the open store's close). Off: nothing.
func (s *Store) CloseStore(now time.Time) {
	if !s.on() {
		return
	}
	s.countSold()
	s.end(now)
}

// Died is the handler "storeClose" of a Die: the bot's own death closes the store it keeps.
func (s *Store) Died(e botclient.Die, now time.Time) {
	if s.on() && e.ObjectID == s.d.World.Self.ObjectID && s.step != idle {
		s.CloseStore(now)
	}
}

// countSold adds what an open or listed store brought in to the session's sales, split between
// the budgets (docs/valuables/release.md "Valuables budget (D34)"): the units each listed
// valuable row sold (its object's units at listing less still carried, at most the row's) times
// its price to the valuables budget, the rest to the store's, or to the workshop's for a store of
// products (WorkshopPolicy.Budget). Each valuable row that sold units counts one store sale. A
// buy store and a workshop count their own (Hooks.Counted). Each listed row that sold units counts
// one market store sell (botmetrics.Bot.MarketStoreSell).
func (s *Store) countSold() {
	if s.kind != Sell {
		if f := s.d.Hooks.Counted; f != nil {
			f(s.kind)
		}
		return
	}
	if s.step == open || s.step == listed {
		if it, ok := s.d.World.Inventory.ByTemplate(adenaID); ok {
			gained := max(int64(it.Count)-s.adenaAtOpen, 0)
			var valuables int64
			rows := 0
			for _, l := range s.valuables {
				if sold := min(int64(l.row.Count), max(l.atList-s.kept(l.row.Object), 0)); sold > 0 {
					valuables += sold * int64(l.row.Price)
					rows++
				}
			}
			for _, l := range s.listed {
				if l.atList > s.kept(l.row.Object) {
					s.d.Metrics.MarketStoreSell()
				}
			}
			valuables = min(valuables, gained)
			if f := s.d.Hooks.ValuablesSold; f != nil {
				f(valuables, rows)
			}
			if s.products {
				s.productsSold += gained - valuables
			} else {
				s.sold += gained - valuables
			}
		}
	}
	s.valuables = nil
}

// end ends the opening or the store: the registry claim goes back, the next opening is the
// merchant's sell kind unless the town spell picks another, and no other opening starts before
// Retry.
func (s *Store) end(now time.Time) {
	s.release()
	s.setStep(idle)
	s.candidates, s.waitUntil, s.valuables, s.listed = nil, time.Time{}, nil, nil
	s.deadline, s.threat, s.standing, s.kind = time.Time{}, false, false, Sell
	if f := s.d.Hooks.Ended; f != nil {
		f()
	}
	s.products = false
	s.nextAt = now.Add(s.d.Persona.Store.Retry)
}

// release gives back the store registry's claim, which drops the store's listing from the market
// board.
func (s *Store) release() {
	if s.claimed {
		s.d.Cfg.Stores.Release(s.claim)
		s.claim, s.claimed = 0, false
	}
}

// Stop is the store row's stop: when Run ends the store place goes back (release), and the bot
// leaves the market board with its listings, demand and hand-overs (StoreRegistry.Leave): the
// present stop runs for every set, so this one does; the market's own stop forgets what the
// market published (market.Stop). Off: nothing.
func (s *Store) Stop() {
	if !s.on() {
		return
	}
	s.release()
	if m, id := s.d.Cfg.Market, s.d.World.Self.ObjectID; m != nil && id != 0 {
		m.Leave(id)
	}
}

// Errand is the store as an errand the kernel holds: its name "store" is the status' by name, it is
// no town errand (the present townErrandUp does not count it) and holds no visit. Nil for a nil
// Store.
func (s *Store) Errand() errand.Errand {
	if s == nil {
		return nil
	}
	return storeErrand{s: s}
}

type storeErrand struct{ s *Store }

// ErrandName is the errand's name.
const ErrandName = "store"

func (e storeErrand) Name() string { return ErrandName }

// Active is a store opening or open, and a store the server shows (errandRunning counts it as the
// errand it is: the prompts decline an invitation in it).
func (e storeErrand) Active() bool {
	return e.s.Active() || e.s.on() && e.s.d.World.Self.StoreType != 0
}

func (e storeErrand) Town() bool { return false }

func (e storeErrand) Visits() []*errand.Visit { return nil }

// Drop ends nothing: the party's town hold drops the town errands only, and the store is none.
func (e storeErrand) Drop() {}
