package view

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What a workshop's recipe book still takes (#1614): a recipe needs a place on its page, or one the
// workshop can make by deleting a recipe others hold, and enough other workshops must not know it
// already. Read by the workshop (its claim of a scroll sale and
// its roster entry), the market (its wants), the hunt (the scrolls it names) and the scroll sale
// (whom it names).

// EnoughKnowers is how many other workshops that know a recipe are enough: the recipe drive's count.
// A scroll of a recipe fewer know is short, and a recipe that many others know may be deleted.
const EnoughKnowers = botparty.DriveKnowers

// BookSum tells the recipe book apart from another of the same size: a deletion and a learn leave
// the counts as they were. It does not depend on the order of the pages' recipes.
func BookSum(book *botclient.RecipeBook) uint64 {
	var sum uint64
	for _, page := range [][]int32{book.Dwarven, book.Common} {
		for _, id := range page {
			// The finalizer of splitmix64, so that no two books of ids this small add up alike.
			x := uint64(uint32(id))
			x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
			x = (x ^ x>>27) * 0x94d049bb133111eb
			sum += x ^ x>>31
		}
	}
	return sum
}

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
	// held are the book's recipes, levels the craft level of each page, by dwarven.
	held   []int32
	levels map[bool]int32
	// victims are, by dwarven, the recipes of a full page the workshop may delete (MakingRoom).
	victims map[bool][]int32
	// madeBy lists the recipes by product, makers counts the book's ones (MakingRoom).
	madeBy map[int32][]int32
	makers map[int32]int
	// knowers counts, by recipe, the roster's other workshops whose book has it.
	knowers map[int32]int
	// needs are the items a recipe of the book takes and no 100 % recipe of the book makes.
	needs map[int32]bool
	// given reports whether a monster drops or spoils an item (Given), nil when not told.
	given func(item int32) bool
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
	s.held, s.levels = held, map[bool]int32{true: CraftLevel(w, true), false: CraftLevel(w, false)}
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

// Given is the shelf told which items a monster drops or spoils: on a full page it then also makes
// room for an intermediate its book waits for that no monster gives (waits), however many other
// workshops know it (#1614).
func (s Shelf) Given(given func(item int32) bool) Shelf {
	s.given = given
	return s
}

// waits reports whether recipe id is of an intermediate the book can only wait for: the recipe never
// fails, a recipe of the book takes its product and no 100 % recipe of the book makes it (needs),
// and no monster gives it (Given).
func (s Shelf) waits(id int32) bool {
	r := s.recipes[id]
	return r.SuccessRate >= 100 && s.needs[r.Product.ItemID] && s.given != nil && !s.given(r.Product.ItemID)
}

// Takes reports whether the workshop takes the scroll of recipe id. With a place left on its page it
// does while fewer than EnoughKnowers other workshops know it; however many know it, it is still
// taken when it is the workshop's first shot recipe (every workshop starts its Crystal D chain with
// one, Project.HandoverOrder), or a 100 % recipe of an intermediate a recipe of its book needs and
// none of its recipes makes: the craft plans intermediates from the workshop's own book only. On a
// full page it takes only what it makes room for (MakesRoom).
func (s Shelf) Takes(id int32) bool {
	r, ok := s.recipes[id]
	switch {
	case !ok:
		return true
	case s.full[r.Dwarven]:
		return s.MakesRoom(id)
	case s.knowers[id] < EnoughKnowers, !s.shot && s.isShot(r.Product.ItemID):
		return true
	}
	return r.SuccessRate >= 100 && s.needs[r.Product.ItemID]
}

// Spare reports whether the book has no use for the scroll of recipe id (#1614): it holds the
// recipe, or its page is full, EnoughKnowers other workshops or more know it and the book does not
// wait for it (waits), so the workshop never makes room for it (MakesRoom). It is narrower
// than !Takes, which also answers for a full page with no recipe to delete or a recipe above the
// craft: both keep the scroll. An unknown recipe and the zero Shelf are not spare.
func (s Shelf) Spare(id int32) bool {
	r, ok := s.recipes[id]
	return ok && (slices.Contains(s.held, id) || s.full[r.Dwarven] && s.knowers[id] >= EnoughKnowers && !s.waits(id))
}

// Full reports whether the dwarven (else common) page has no place left.
func (s Shelf) Full(dwarven bool) bool { return s.full[dwarven] }

// Needed reports whether a recipe of the book takes item and no 100 % recipe of the book makes it.
func (s Shelf) Needed(item int32) bool { return s.needs[item] }

// MakingRoom is the shelf of a workshop that may delete a recipe (#1614): on a full page it takes a
// short scroll (MakesRoom) while the page has a recipe to delete (VictimsFor): one EnoughKnowers
// other workshops or more know and keep does not name. keep is asked only of such recipes of a full
// page. madeBy lists the recipes by product, the steps of a chain (ChainItems).
func (s Shelf) MakingRoom(keep func(id int32) bool, madeBy map[int32][]int32) Shelf {
	s.victims, s.madeBy, s.makers = make(map[bool][]int32), madeBy, make(map[int32]int)
	for _, id := range s.held {
		s.makers[s.recipes[id].Product.ItemID]++
		if r, ok := s.recipes[id]; ok && s.full[r.Dwarven] && s.knowers[id] >= EnoughKnowers && !keep(id) {
			s.victims[r.Dwarven] = append(s.victims[r.Dwarven], id)
		}
	}
	return s
}

// VictimsFor are the recipes the workshop may delete to learn recipe id: those of its full page
// (MakingRoom) but the ones id's own chain needs, the book's only recipe of an item it takes, and,
// for an intermediate the book waits for (waits), the ones whose chain takes its product: the
// pieces it is learned for.
func (s Shelf) VictimsFor(id int32) []int32 {
	r := s.recipes[id]
	if len(s.victims[r.Dwarven]) == 0 {
		return nil
	}
	chain, waited := ChainItems(s.recipes, s.madeBy, id), s.waits(id)
	return slices.DeleteFunc(slices.Clone(s.victims[r.Dwarven]), func(v int32) bool {
		p := s.recipes[v].Product.ItemID
		return chain[p] && s.makers[p] == 1 || waited && ChainItems(s.recipes, s.madeBy, v)[r.Product.ItemID]
	})
}

// MakesRoom reports whether the workshop learns recipe id by deleting one: its page is full, the
// book lacks id, the craft reaches its level now, fewer than EnoughKnowers other workshops know it
// or the book waits for it (waits), and the page has a recipe to delete for it (VictimsFor).
func (s Shelf) MakesRoom(id int32) bool {
	r, ok := s.recipes[id]
	if !ok || !s.full[r.Dwarven] || slices.Contains(s.held, id) {
		return false
	}
	lvl := s.levels[r.Dwarven]
	return lvl > 0 && r.Level <= lvl && (s.knowers[id] < EnoughKnowers || s.waits(id)) && len(s.VictimsFor(id)) > 0
}

// ChainItems are the items the recipes of ids take, and down their whole chains the items every
// recipe that makes one of those takes, in a book or not. madeBy lists the recipes by product.
func ChainItems(recipes map[int32]datapack.Recipe, madeBy map[int32][]int32, ids ...int32) map[int32]bool {
	items := make(map[int32]bool)
	var add func(id int32)
	add = func(id int32) {
		for _, g := range recipes[id].Materials {
			if items[g.ItemID] {
				continue
			}
			items[g.ItemID] = true
			for _, m := range madeBy[g.ItemID] {
				add(m)
			}
		}
	}
	for _, id := range ids {
		add(id)
	}
	return items
}
