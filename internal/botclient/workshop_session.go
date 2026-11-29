package botclient

// sessionSelector picks the kind of a workshop's next store session
// (docs/crafter-market.md section 5, "Which kind"). Each kind registers
// whether it has work: the sell sessions (#789), the manufacture sessions
// (#790) and the buy sessions (#791) register theirs as they land, so the
// selector runs whichever kinds have; the first of them (#789) puts it in
// workshopCycle at the town spell's sessions step. It is owned by the brain
// goroutine.
type sessionSelector struct {
	// work is each kind's has-work predicate, nil for a kind not
	// registered.
	work [storeManufacture + 1]func() bool
	// last is the kind of the last session picked, picked set once one
	// was; workshop forces the next to be a workshop (manufacture) session.
	last             storeKind
	picked, workshop bool
}

// register sets hasWork as kind k's predicate.
func (s *sessionSelector) register(k storeKind, hasWork func() bool) { s.work[k] = hasWork }

// forceWorkshop makes the next session a workshop one: the session right
// after a hand-over registration (section 7.4).
func (s *sessionSelector) forceWorkshop() { s.workshop = true }

// next picks the next session's kind, false for none: a forced workshop
// session when the manufacture kind is registered; else, in order, sell,
// buy, then manufacture, the first whose predicate holds, never the kind of
// the last session while another kind has work.
func (s *sessionSelector) next() (storeKind, bool) {
	forced := s.workshop
	s.workshop = false
	if forced && s.work[storeManufacture] != nil {
		return s.pick(storeManufacture), true
	}
	var has []storeKind
	for k, f := range s.work {
		if f != nil && f() {
			has = append(has, storeKind(k))
		}
	}
	switch {
	case len(has) == 0:
		return 0, false
	case s.picked && has[0] == s.last && len(has) > 1:
		return s.pick(has[1]), true
	}
	return s.pick(has[0]), true
}

// pick records k as the last session's kind and returns it.
func (s *sessionSelector) pick(k storeKind) storeKind {
	s.last, s.picked = k, true
	return k
}
