package facts

import "time"

// PenaltyMark is the bot's death penalty level as the world knew it before an
// event, which the penalty log compares with the level after it.
type PenaltyMark struct {
	Level int32
	// Known is whether the server ever told the level.
	Known bool
}

// Record is what one event's handlers pass to each other, from a hook to a
// later one: the values today's handle keeps in locals and in brain fields
// for the length of one event (docs/new-brain.md section 3, "Values from
// hook to hook"). The kernel owns it and resets it for each event, not for
// a batch: a record is the zero Record when an event starts, so a new
// Record is the reset state.
type Record struct {
	// PvPAt is when the PvP handler wants the brain to react, the zero time
	// for none; the kernel arms reactAt from it after the lists.
	PvPAt time.Time
	// Penalty is the death penalty before the event; the death log reads it
	// before the world applies the event and the penalty log after.
	Penalty PenaltyMark
	// Gatekeeper is whether a gatekeeper trip was under way and gone when a
	// TeleportToLocation of the bot arrived, read before the trip's end
	// clears it.
	Gatekeeper bool
	// EnteredDie is whether the event is the bot's own Die as it entered the
	// world dead.
	EnteredDie bool
	// InParty and Member are the bot's party membership captured before the
	// world applies the event: in a party, and in one it does not lead.
	InParty, Member bool
	// Stop is set by a session's end: it ends the event's list and the
	// batch.
	Stop bool
}
