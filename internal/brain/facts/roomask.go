package facts

// RoomAsk is the party-matching room join the bot asked for, which the party
// claims read (docs/new-brain.md section 5, partyclaim -> partyrooms): the
// leader of the room whose invitation the bot waits for, "" for none. A room
// join waits its own invitation and gives its claim back itself, so the claim
// the bot holds for that leader does not lapse with the party invitation's 15 s.
// partyrooms writes it; the zero RoomAsk, which a brain without partyrooms
// keeps, asks no room.
type RoomAsk struct {
	Leader string
}

// Asked is the leader of the room join asked, "" for none, and for a nil
// RoomAsk (a brain without partyrooms).
func (r *RoomAsk) Asked() string {
	if r == nil {
		return ""
	}
	return r.Leader
}
