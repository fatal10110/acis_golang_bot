package botclient

// What the party's fares (internal/brain/party, fare.go) read of the fare table that stays
// private here (docs/new-brain/party-fares.md): the debt a leader calls and a giver takes, and
// the debt with its receiver's name, which the claim table's methods take and return. The
// debt's fields are the table's, written under PartyClaims.mu, so the package outside builds
// one with NewFareDebt and reads one through the accessors.

// FareDebt is the fare a bot party owes a carried member, and NamedDebt a debt with its
// receiver's name. StepShare is a step's share of what the chain takes from the private
// warehouse (stepShares), exported for the warehouse's chain.
type (
	FareDebt  = fareDebt
	NamedDebt = namedDebt
	StepShare = stepShare
)

// NewFareDebt is the debt a leader leader calls for the carried member receiver: amount is
// what the giver hands over, price the trip's fees and at where the trip ends. Nobody has
// taken it, and it is neither paid nor failed.
func NewFareDebt(leader string, receiver int32, amount, price int64, at Point) FareDebt {
	return fareDebt{leader: leader, receiver: receiver, amount: amount, price: price, at: at}
}

// Leader is the calling leader's name, Receiver the carried member's object id.
func (d fareDebt) Leader() string { return d.leader }

// Receiver is the carried member's object id.
func (d fareDebt) Receiver() int32 { return d.receiver }

// Amount is the adena the giver hands over, Price the trip's fees the giver keeps for its own
// jumps, and At where the trip ends.
func (d fareDebt) Amount() int64 { return d.amount }

// Price is the trip's fees.
func (d fareDebt) Price() int64 { return d.price }

// At is where the trip ends, from where the giver keeps its way back.
func (d fareDebt) At() Point { return d.at }

// Giver is the taker's object id, 0 while none took the debt.
func (d fareDebt) Giver() int32 { return d.giver }

// Paid and Failed end the debt.
func (d fareDebt) Paid() bool { return d.paid }

// Failed reports whether the debt failed.
func (d fareDebt) Failed() bool { return d.failed }

// NewNamedDebt is debt d owed to the bot named name.
func NewNamedDebt(name string, d FareDebt) NamedDebt { return namedDebt{name: name, fareDebt: d} }

// Name is the receiver's name, Debt the debt.
func (n namedDebt) Name() string { return n.name }

// Debt is the debt the name owes.
func (n namedDebt) Debt() FareDebt { return n.fareDebt }

// NewStepShare is a step's share: the warehouse stock it takes by template, and whether the
// stock falls short of it.
func NewStepShare(take map[int32]int64, short bool) StepShare {
	return stepShare{take: take, short: short}
}

// Take is the stock the step takes by template.
func (s stepShare) Take() map[int32]int64 { return s.take }

// Short reports whether the stock falls short of the step's share.
func (s stepShare) Short() bool { return s.short }
