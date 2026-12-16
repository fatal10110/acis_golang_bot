package botclient

import "testing"

// TestAcceptTradeRoundPhase checks the errand test of acceptTrade (#1092)
// leaves a settling valuables round's pending requests to the persona, which
// the round waits for (closeStep), and declines them in the round's other
// phases, which are errands.
func TestAcceptTradeRoundPhase(t *testing.T) {
	for _, tc := range []struct {
		name  string
		phase roundPhase
		want  bool
	}{
		{"no round phase", roundIdle, true},
		{"settling", roundSettle, true},
		{"withdrawing", roundWithdraw, false},
		{"depositing", roundDeposit, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newWhisperBrain(t, swordUnit(101, 0))
			b.persona.Trade.Exempt = func(*World, int32) bool { return true }
			b.round.phase = tc.phase
			if got := b.acceptTrade(pcID, t0); got != tc.want {
				t.Errorf("acceptTrade = %v, want %v", got, tc.want)
			}
		})
	}
}
