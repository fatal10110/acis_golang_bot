package spots

import "github.com/fatal10110/acis_golang_bot/internal/craftplan"

// HuntScrolls are a workshop's targets whose recipe scroll it hunts: not learned, the scroll
// neither carried nor in its private warehouse (market's Hooks.HuntScrolls, set by the workshop).
// Off: none.
func (s *Spots) HuntScrolls() []craftplan.Target {
	if !s.active() || !s.workshops() {
		return nil
	}
	return s.huntScrolls()
}

// HuntShortfall is the set of base materials the bot's learned targets' chains lack against its
// crafting stock and its private warehouse's craft items (market's Hooks.HuntShortfall, set by the
// workshop): computed again only when the book, a craft level or that stock changed. Off: none.
func (s *Spots) HuntShortfall() map[int32]bool {
	if !s.active() || !s.workshops() {
		return nil
	}
	return s.huntShortfall()
}
