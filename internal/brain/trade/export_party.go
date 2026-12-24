package trade

import "time"

// Listings are the store listings of the market board at now: the market's view when it reads the
// board, else the registry's snapshot (readBoard). The party's crafting hand-over posts only where its
// workshop has one (party-fares). Off: none.
func (t *Trade) Listings(now time.Time) []Listing {
	if !t.on() {
		return nil
	}
	return t.readBoard(now).Listings()
}
