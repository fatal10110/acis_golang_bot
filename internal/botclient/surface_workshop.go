package botclient

import "slices"

// What the new brain's workshop tests read of the market board that no production code does
// (docs/new-brain/workshop.md, #1164): a workshop's craft stock on the board and its items.
// Wrappers, no logic of their own.

// StockOf returns a copy of workshop owner's craft stock on the board, none for no entry.
func (r *StoreRegistry) StockOf(owner int32) []StockCount {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.board.stock[owner])
}

// Item returns the template of the stock count.
func (s *StockCount) Item() int32 { return s.item }

// Count returns the units of the stock count.
func (s *StockCount) Count() int64 { return s.count }
