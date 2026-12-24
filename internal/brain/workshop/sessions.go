package workshop

// Sessions picks the kind of a workshop's next store session (docs/crafter-market.md section 5,
// "Which kind"; the present sessionSelector). Each kind registers whether it has work: the sell
// sessions (#789), the manufacture sessions (#790) and the buy sessions (#791) register theirs
// from the store's wire, so the selector runs whichever kinds have; the workshop runs it at the
// town spell's sessions step. With none registered it is idle and picks nothing. It is owned by
// the brain goroutine. Every method is safe on a nil receiver.
type Sessions struct {
	// work is each kind's has-work predicate, nil for a kind not registered.
	work [Manufacture + 1]func() bool
	// last is the kind of the last session picked, picked set once one was; workshop forces the
	// next to be a workshop (manufacture) session.
	last             Kind
	picked, workshop bool
}

// Register sets hasWork as kind k's predicate.
func (s *Sessions) Register(k Kind, hasWork func() bool) {
	if s != nil && int(k) < len(s.work) {
		s.work[k] = hasWork
	}
}

// ForceWorkshop makes the next session a workshop one: the session right after a hand-over
// registration (section 7.4).
func (s *Sessions) ForceWorkshop() {
	if s != nil {
		s.workshop = true
	}
}

// Next picks the next session's kind, false for none: a forced workshop session when the
// manufacture kind is registered; else the first kind whose predicate holds in the order sell,
// buy, manufacture, counted from the kind after the last session's and around: never the last
// kind while another has work, and no kind with work waits more than two sessions (a product no
// customer buys keeps the sell kind's work, and must not keep the workshop from opening).
func (s *Sessions) Next() (Kind, bool) {
	if s == nil {
		return 0, false
	}
	forced := s.workshop
	s.workshop = false
	if forced && s.work[Manufacture] != nil {
		return s.pick(Manufacture), true
	}
	first := 0
	if s.picked {
		first = int(s.last) + 1
	}
	for i := range len(s.work) {
		k := (first + i) % len(s.work)
		if f := s.work[k]; f != nil && f() {
			return s.pick(Kind(k)), true
		}
	}
	return 0, false
}

// Idle reports whether no registered kind has work. Nil: true.
func (s *Sessions) Idle() bool {
	if s == nil {
		return true
	}
	for _, f := range s.work {
		if f != nil && f() {
			return false
		}
	}
	return true
}

// pick records k as the last session's kind and returns it.
func (s *Sessions) pick(k Kind) Kind {
	s.last, s.picked = k, true
	return k
}
