package errand

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// What the trainer errand (training, #1161) needs of the approach beyond Pick
// and Approach: it keeps a walk to a spawn of its own, whose Visit never picks
// an NPC in sight (WalkTo), starts a visit at an NPC it chose itself by object
// id (NewVisitOf), points the walk and the stand point for its gatekeeper hop
// (SetWalkAt, SetStand) and reads the party's leash (Leash).

// TalkRange is how far from an NPC a visit's stand point may lie (the server's
// interaction distance), and TalkReach how far one with no open line to it
// may: the constants of the approach, which the trainer's hop plans its
// ground by.
const (
	TalkRange = visitTalkRange
	TalkReach = talkReach
)

// NewVisitOf is a visit to NPC object obj of template npcID standing at at: one
// the errand picked itself, among the NPCs in sight, by object id.
func NewVisitOf(npcID int32, at botclient.Point, obj int32) Visit {
	return Visit{npcID: npcID, at: at, obj: obj}
}

// SetWalkAt points the walk toward the spawn at p, where the bot can talk: the
// ground beside the spawn instead of the spawn's own cell or the cell of its
// SCC nearest it. The zero point has the walk choose.
func (v *Visit) SetWalkAt(p botclient.Point) {
	if v != nil {
		v.walkAt = p
	}
}

// SetStand gives the visit the stand point stand for the NPC standing at
// standFor, with no open line to it when noLine is set: the approach walks
// there before it clicks, and picks another only once the NPC has moved.
func (v *Visit) SetStand(stand, standFor botclient.Point, noLine bool) {
	if v != nil {
		v.stand, v.standFor, v.noLine = stand, standFor, noLine
	}
}

// Leash is where the bot stands toward its leader's town at now: none without
// a party, or for a nil Visitor.
func (r *Visitor) Leash(now time.Time) Leash {
	if r == nil {
		return LeashNone
	}
	return r.leash(now)
}

// WalkTo is the next segment of visit v toward its NPC's spawn through the
// walker, whether or not an NPC of its template is in sight: the walk of an
// errand that has picked none (Approach looks one up first and clicks it). It
// reports false once the bot is within the arrival distance of the spawn and
// the NPC is not there, or when the walk there is unreachable (v.Why says
// which). A nil Visitor or Visit ends the walk.
func (r *Visitor) WalkTo(v *Visit, now time.Time) (botclient.Action, bool) {
	if r == nil || v == nil {
		return botclient.Action{}, false
	}
	return r.walkTo(v, now)
}
