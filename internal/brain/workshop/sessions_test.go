package workshop

import "testing"

// TestSessions checks the store session's kind with fake predicates: sell, buy, then manufacture
// in order; never the last kind again while another has work; the forced workshop session.
func TestSessions(t *testing.T) {
	type pick struct {
		work   [3]bool
		force  bool
		want   Kind
		wantOK bool
	}
	tests := []struct {
		name       string
		registered []Kind
		picks      []pick
	}{
		{name: "none registered", picks: []pick{{work: [3]bool{true, true, true}}}},
		{
			name: "order", registered: []Kind{Sell, Buy, Manufacture},
			picks: []pick{
				{work: [3]bool{true, true, true}, want: Sell, wantOK: true},
				{work: [3]bool{false, true, true}, want: Buy, wantOK: true},
				{work: [3]bool{false, false, true}, want: Manufacture, wantOK: true},
				{work: [3]bool{false, false, false}},
			},
		},
		{
			name: "no repeat while another has work", registered: []Kind{Sell, Buy, Manufacture},
			picks: []pick{
				{work: [3]bool{true, false, true}, want: Sell, wantOK: true},
				{work: [3]bool{true, false, true}, want: Manufacture, wantOK: true},
				{work: [3]bool{true, false, true}, want: Sell, wantOK: true},
				{work: [3]bool{true, false, false}, want: Sell, wantOK: true},
			},
		},
		{
			name: "every kind in turn while all have work", registered: []Kind{Sell, Buy, Manufacture},
			picks: []pick{
				{work: [3]bool{true, true, true}, want: Sell, wantOK: true},
				{work: [3]bool{true, true, true}, want: Buy, wantOK: true},
				{work: [3]bool{true, true, true}, want: Manufacture, wantOK: true},
				{work: [3]bool{true, true, true}, want: Sell, wantOK: true},
				{work: [3]bool{false, true, true}, want: Buy, wantOK: true},
				{work: [3]bool{true, false, true}, want: Manufacture, wantOK: true},
			},
		},
		{
			name: "forced workshop", registered: []Kind{Sell, Manufacture},
			picks: []pick{
				{work: [3]bool{true, false, false}, force: true, want: Manufacture, wantOK: true},
				{work: [3]bool{true, false, true}, want: Sell, wantOK: true},
			},
		},
		{
			name: "forced without the manufacture kind", registered: []Kind{Sell},
			picks: []pick{{work: [3]bool{true, false, false}, force: true, want: Sell, wantOK: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s Sessions
			var work [3]bool
			for _, k := range tt.registered {
				s.Register(k, func() bool { return work[k] })
			}
			for i, p := range tt.picks {
				work = p.work
				if p.force {
					s.ForceWorkshop()
				}
				if k, ok := s.Next(); ok != p.wantOK || ok && k != p.want {
					t.Fatalf("pick %d: Next = %d, %v, want %d, %v", i, k, ok, p.want, p.wantOK)
				}
			}
		})
	}
}

// TestSessionsIdle: no registered kind with work is idle; one with work is not; a kind that is
// out of range registers nothing.
func TestSessionsIdle(t *testing.T) {
	var s Sessions
	if !s.Idle() {
		t.Fatal("a selector with nothing registered is not idle")
	}
	work := false
	s.Register(Buy, func() bool { return work })
	s.Register(Manufacture+1, func() bool { return true })
	if !s.Idle() {
		t.Fatal("a kind with no work, and one out of range, make it busy")
	}
	work = true
	if s.Idle() {
		t.Fatal("a kind with work leaves it idle")
	}
}
