package botclient

// sessionSelector picks the kind of a workshop's next store session
// (docs/crafter-market.md section 5, "Which kind"). Each kind registers
// whether it has work: the sell sessions (#789), the manufacture sessions
// (#790) and the buy sessions (#791) register theirs as they land, so the
// selector runs whichever kinds have; workshopCycle runs it at the town
// spell's sessions step (pickSession). It is owned by the brain goroutine.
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
// session when the manufacture kind is registered; else the first kind
// whose predicate holds in the order sell, buy, manufacture, counted from
// the kind after the last session's and around: never the last kind while
// another has work, and no kind with work waits more than two sessions (a
// product no customer buys keeps the sell kind's work, and must not keep
// the workshop from opening).
func (s *sessionSelector) next() (storeKind, bool) {
	forced := s.workshop
	s.workshop = false
	if forced && s.work[storeManufacture] != nil {
		return s.pick(storeManufacture), true
	}
	first := 0
	if s.picked {
		first = int(s.last) + 1
	}
	for i := range len(s.work) {
		k := (first + i) % len(s.work)
		if f := s.work[k]; f != nil && f() {
			return s.pick(storeKind(k)), true
		}
	}
	return 0, false
}

// idle reports whether no registered kind has work.
func (s *sessionSelector) idle() bool {
	for _, f := range s.work {
		if f != nil && f() {
			return false
		}
	}
	return true
}

// pick records k as the last session's kind and returns it.
func (s *sessionSelector) pick(k storeKind) storeKind {
	s.last, s.picked = k, true
	return k
}
