package spots

import "github.com/fatal10110/acis_golang_bot/internal/craftplan"

// huntChainScrolls are the recipe scrolls of the intermediates a workshop's learned targets lack
// (view.ChainScrolls, computed with the shortfall in huntShortfall), less those it carries or
// stores (#1593): every usable one, as huntScrolls hunts every target's, since a hunt weight asks
// nobody for anything. The workshop still asks for one of them at a time (the market's plan), so
// they stay out of HuntScrolls, whose every entry is posted on the board.
func (s *Spots) huntChainScrolls() []craftplan.Target {
	s.huntShortfall()
	return s.unheld(s.lacks.chain)
}

// unheld is targets less those whose scroll the workshop carries or has in its private warehouse,
// in a new slice. It reads both at every call: neither is in the shortfall's cache key.
func (s *Spots) unheld(targets []craftplan.Target) []craftplan.Target {
	held := make(map[int32]bool)
	for _, r := range s.stored() {
		held[r.TemplateID] = true
	}
	var out []craftplan.Target
	for _, t := range targets {
		if _, ok := s.w.Inventory.ByTemplate(t.Scroll); ok || held[t.Scroll] {
			continue
		}
		out = append(out, t)
	}
	return out
}
