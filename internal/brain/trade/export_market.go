package trade

// What the market's customer sale reads and writes of the hand-over state that stays private
// here (docs/new-brain/demand.md): the claim of a customer sale, the claim forgotten and the
// adena test of the claimer. Each is nil-safe: a nil Trade is the feature off.

// Claimed records the bot's claim of units of posted hand-over e (claimed): a customer sale's
// item is the template it takes. Off: nothing.
func (t *Trade) Claimed(e Handover, units int32) {
	if t.on() {
		t.claimed(e, units)
	}
}

// ForgetClaim forgets the bot's claim of a hand-over (forgetClaim). Off: nothing.
func (t *Trade) ForgetClaim() {
	if t.on() {
		t.forgetClaim()
	}
}

// SalePays reports whether the claimer's adena past its floor pays price (salePays). Off:
// false.
func (t *Trade) SalePays(price int32) bool { return t.on() && t.salePays(price) }
