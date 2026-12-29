package project

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The posts no workshop claimed (#1610, docs/new-brain/project.md "The scroll sale of the wanted"): a
// sale post that expired unclaimed is remembered past its visit, and the scroll is not posted again to
// the workshops it named until the board changes for one of them (a want new or higher than the one it
// had, a listing in the town where it had none) or saleRemember passed. A post every one of whose
// workshops can no longer buy the scroll is not waited for. Neither sends a frame: the first only
// names fewer workshops (offer), the second drops the customer's slot and takes the post off the board
// (the trade's DropHandover, #1658). A done entry stays to its claim's end, so no sale of its recipe is
// offered until then (entryHeld).

// saleRemember is how long an unclaimed post keeps its workshops from the scroll's next post: a
// workshop's longest hunting spell (WorkshopPolicy.HuntMax's default), so one that was out has been
// home since.
const saleRemember = time.Hour

// saleAsk is a recipe scroll a workshop was asked to buy.
type saleAsk struct{ scroll, owner int32 }

// saleAsked is what the board said of a workshop when a post named it: the post's town, the workshop's
// highest want of the scroll (0 for none) and whether it was listed in the town. until ends the memory.
type saleAsked struct {
	town   int
	want   int64
	listed bool
	until  time.Time
}

// salePost is the visit's sale post while the board holds it unclaimed: its hand-over, its scroll and
// what the board said of each workshop it named. The zero value is none.
type salePost struct {
	id     int
	scroll int32
	asked  map[int32]saleAsked
}

// listed reports whether workshop owner has a listing in town.
func listed(board *botclient.MarketView, town int, owner int32) bool {
	return slices.ContainsFunc(board.Listings(), func(l botclient.MarketListing) bool { return l.Town() == town && l.Owner() == owner })
}

// notePost keeps the post id of offer o in town, waiting ttl, as the pending one (watchPost). A workshop
// with no listing in town named on a window the visit's wait cut under SaleRosterTTL is left out of the
// memory: it may not have had the time to come, so its silence says nothing.
func (p *Project) notePost(id int, o saleOffer, town int, ttl time.Duration, now time.Time) {
	board := p.d.Market.Board(now)
	wants := p.wants(o.scroll, o.owners, now)
	asked := make(map[int32]saleAsked, len(o.owners))
	for _, w := range o.owners {
		if in := listed(board, town, w); in || ttl >= botclient.SaleRosterTTL {
			asked[w] = saleAsked{town: town, want: wants[w], listed: in}
		}
	}
	p.pending = salePost{id: id, scroll: o.scroll, asked: asked}
}

// watchPost follows the pending post on the board. Claimed, it is answered and forgotten. Gone
// unclaimed with the scroll still carried and the slot still holding it, it expired (the read comes
// before the decision's rules notice): its workshops are remembered for saleRemember. Gone with the
// slot no longer holding it, the bot took it off the board (it died or left the town,
// Trade.HandoverTick): its workshops had no whole window to claim, and nothing is remembered.
// Still unclaimed with none of its workshops able to buy the scroll (dead), the customer's slot is
// dropped at once ("no buyer"), so the next scroll may post, and the post goes off the board.
func (p *Project) watchPost(now time.Time) {
	post := p.pending
	if post.id == 0 {
		return
	}
	board := p.d.Market.Board(now)
	i := slices.IndexFunc(board.Handovers(), func(h Handover) bool { return h.ID() == post.id })
	if i < 0 {
		p.pending = salePost{}
		if p.carried(post.scroll) <= 0 || p.d.Trade.Hand().ID != post.id {
			return
		}
		if p.unsold == nil {
			p.unsold = make(map[saleAsk]saleAsked)
		}
		for w, a := range post.asked {
			a.until = now.Add(saleRemember)
			p.unsold[saleAsk{post.scroll, w}] = a
		}
		return
	}
	h := board.Handovers()[i]
	if h.State() != botclient.HandoverPosted {
		p.pending = salePost{}
		return
	}
	if p.d.Trade.Hand().ID == post.id && p.dead(board, post.scroll, h.Crafters()) {
		p.pending = salePost{}
		p.d.Trade.DropHandover("no buyer")
	}
}

// entryHeld reports whether the board holds a hand-over of the bot's own for the recipe a sale of scroll
// posts. A post of it would get that entry's id back, with its price, town and window (the registry's
// PostHandoverFor), so none is offered until the entry ends.
func (p *Project) entryHeld(scroll int32, now time.Time) bool {
	recipes, self := p.recipeScrolls()[scroll], p.d.World.Self.ObjectID
	return len(recipes) > 0 && slices.ContainsFunc(p.d.Market.Board(now).Handovers(), func(h Handover) bool {
		return h.Customer() == self && h.Recipe() == recipes[0]
	})
}

// dead reports whether no workshop of owners can buy scroll any more: each one's roster entry holds its
// recipe in the book, has no place for it (bookFull) or skips it (carried, its registration refused, or
// not taken by its shelf). A workshop off the roster may
// still buy.
func (p *Project) dead(board *botclient.MarketView, scroll int32, owners []int32) bool {
	recipes := p.recipeScrolls()[scroll]
	taught := func(id int32) bool { return slices.Contains(recipes, id) }
	return !slices.ContainsFunc(owners, func(w int32) bool {
		return !slices.ContainsFunc(board.Roster(), func(e botclient.RosterEntry) bool {
			return e.Owner() == w && (slices.ContainsFunc(e.Book(), taught) || p.shut(e, scroll, recipes) || slices.Contains(e.Skip(), scroll))
		})
	})
}

// unanswered are the workshops an unclaimed post of scroll named in town that the board has not changed
// for since: no want of the scroll above the one the post found, no listing in the town where there was
// none. What saleRemember ended is forgotten.
func (p *Project) unanswered(scroll int32, town int, now time.Time) []int32 {
	var out []int32
	for k, a := range p.unsold {
		switch {
		case !now.Before(a.until):
			delete(p.unsold, k)
		case k.scroll == scroll && a.town == town:
			out = append(out, k.owner)
		}
	}
	if len(out) == 0 {
		return nil
	}
	board := p.d.Market.Board(now)
	wants := p.wants(scroll, out, now)
	return slices.DeleteFunc(out, func(w int32) bool {
		a := p.unsold[saleAsk{scroll, w}]
		return wants[w] > a.want || !a.listed && listed(board, town, w)
	})
}
