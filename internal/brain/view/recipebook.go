package view

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What a workshop's recipe book still takes (#1614): a recipe needs a place on its page, and enough
// other workshops must not know it already. Read by the workshop (its claim of a scroll sale and
// its roster entry), the market (its wants), the hunt (the scrolls it names) and the scroll sale
// (whom it names).

// enoughKnowers is how many other workshops that know a recipe are enough: the recipe drive's count.
const enoughKnowers = botparty.DriveKnowers

// PageFull reports whether the dwarven (else common) page of the recipe book whose ids are book, both
// pages together (a board RosterEntry's Book), has no place left. The room is the reader's
// (BookRoom): the server sends every character its configured limit, and only a skill no bot learns
// (Expand Dwarven Craft, a fishing reward) moves one character's.
func PageFull(w *botclient.World, recipes map[int32]datapack.Recipe, book []int32, dwarven bool) bool {
	room, common := BookRoom(w)
	if !dwarven {
		room = common
	}
	if len(book) < int(room) {
		return false
	}
	n := 0
	for _, id := range book {
		if r, ok := recipes[id]; ok && r.Dwarven == dwarven {
			n++
		}
	}
	return n >= int(room)
}

// Shelf is a workshop's recipe book against the board's roster: the recipes whose scroll it still
// takes (Takes). The zero Shelf takes every recipe.
type Shelf struct {
	recipes map[int32]datapack.Recipe
	// full holds, by dwarven, the pages with no place left.
	full map[bool]bool
	// knowers counts, by recipe, the roster's other workshops whose book has it.
	knowers map[int32]int
	// needs are the items a recipe of the book takes and no 100 % recipe of the book makes.
	needs map[int32]bool
	// shot is set once the book holds a shot the workshop crafts (WorkshopShot).
	shot   bool
	isShot func(product int32) bool
}

// NewShelf is the Shelf of the bot's book at travel map m against roster, the bot's own entry left
// out of the count. Without a travel map it takes every recipe.
func NewShelf(w *botclient.World, m *botclient.TravelMap, roster []botclient.RosterEntry) Shelf {
	if m == nil || m.Recipes() == nil {
		return Shelf{}
	}
	s := Shelf{
		recipes: m.Recipes(),
		knowers: make(map[int32]int),
		needs:   make(map[int32]bool),
		isShot:  func(product int32) bool { return WorkshopShot(m, product) },
	}
	for _, e := range roster {
		if e.Owner() == w.Self.ObjectID {
			continue
		}
		for _, id := range e.Book() {
			s.knowers[id]++
		}
	}
	dwarven, common := BookRoom(w)
	book := &w.Recipes
	s.full = map[bool]bool{true: len(book.Dwarven) >= int(dwarven), false: len(book.Common) >= int(common)}
	held := slices.Concat(book.Dwarven, book.Common)
	for _, id := range held {
		for _, g := range s.recipes[id].Materials {
			s.needs[g.ItemID] = true
		}
		s.shot = s.shot || s.isShot(s.recipes[id].Product.ItemID)
	}
	for _, id := range held {
		if r := s.recipes[id]; r.SuccessRate >= 100 {
			delete(s.needs, r.Product.ItemID)
		}
	}
	return s
}

// Takes reports whether the workshop takes the scroll of recipe id: a place is left on its page, and
// fewer than enoughKnowers other workshops know it. However many know it, it is still taken when it
// is the workshop's first shot recipe (every workshop starts its Crystal D chain with one,
// Project.HandoverOrder), or a 100 % recipe of an intermediate a recipe of its book needs and none of
// its recipes makes: the craft plans intermediates from the workshop's own book only.
func (s Shelf) Takes(id int32) bool {
	r, ok := s.recipes[id]
	switch {
	case !ok:
		return true
	case s.full[r.Dwarven]:
		return false
	case s.knowers[id] < enoughKnowers, !s.shot && s.isShot(r.Product.ItemID):
		return true
	}
	return r.SuccessRate >= 100 && s.needs[r.Product.ItemID]
}
