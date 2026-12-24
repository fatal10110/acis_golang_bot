package botclient

import "time"

// The hand-over specs' seam (spec_handover_test.go): the board's state of a
// hand-over, which a spec reads in place of the brain's, and the system
// message that refuses a trade request.

// MsgTradeDeclined is the system message of a declined trade request (S1
// has denied your request to trade).
const MsgTradeDeclined = msgTradeDeclined

// HandoverStates are the states of the board's hand-overs at now, by post
// order: posted, claimed, ready or done.
func (r *StoreRegistry) HandoverStates(now time.Time) []string {
	v, _ := r.Snapshot(0, now)
	names := [...]string{HandoverPosted: "posted", HandoverClaimed: "claimed", HandoverReady: "ready", HandoverDone: "done"}
	var out []string
	for _, h := range v.handovers {
		out = append(out, names[h.state])
	}
	return out
}

// HandoverShieldRcp is the workshop fixture's recipe above Create Item 1, which
// a workshop cannot register.
const HandoverShieldRcp = wsShieldRcp
