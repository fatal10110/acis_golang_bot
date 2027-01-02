package death

import (
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Watch is the party leader the bot follows and its loss, owned by the brain
// goroutine (rule "leader"). The features above read it as a copy (Watch) and
// write it through the methods below.
type Watch struct {
	// ID and Name are the party leader other than the bot it last saw, 0 and ""
	// for none.
	ID   int32
	Name string
	// Lost is when the leader left the party, logged out or teleported away,
	// zero while it has not; Teleported marks the latter, which ends when the
	// leader is in sight again (Seen).
	Lost       time.Time
	Teleported bool
	Seen       bool
	// Told is set once the whisper went out; EscapeAt is the last /unstuck the
	// rule sent; Refused is set by the server's petition refusal of it, which
	// asking again does not change, until the bot is teleported or the loss
	// ends (the bot holds where it was refused meanwhile); Home is set once the
	// bot landed in town.
	Told     bool
	EscapeAt time.Time
	Refused  bool
	Home     bool
	// Broke is set when a member of a player's party saw its leader jump by
	// gatekeeper and could not pay or take that trip (MarkBroke): it whispers
	// FeeWhisper once and waits out the loss. ScrollAt is the last Scroll of
	// Escape the member read after its leader (ScrollSent).
	Broke    bool
	ScrollAt time.Time
	// Landing is where the leader's teleport took it (TeleportToLocation's
	// destination): a member recalls after it only to a town.
	Landing botclient.Point
	// Sat is set while the bot sits by its dead leader.
	Sat bool
	// Partyless is when the bot, holding a join slot, found itself in no party,
	// zero while it is in one or holds no join slot (the join hold's JoinWait
	// counts from it).
	Partyless time.Time
}

// Watch returns a copy of the watch on the leader. Off: the zero Watch.
func (d *Death) Watch() Watch {
	if d == nil {
		return Watch{}
	}
	return d.lead
}

// ResetWatch forgets the leader and its loss: the bot left its party on its
// own, a party slot was left, or a stay it was told ends the watch. Off:
// nothing.
func (d *Death) ResetWatch() {
	if d != nil {
		d.lead = Watch{}
	}
}

// MarkBroke notes that a member of a player's party saw its leader jump by
// gatekeeper and could not pay or take that trip (party's partyTripEvent).
// Off: nothing.
func (d *Death) MarkBroke() {
	if d != nil {
		d.lead.Broke = true
	}
}

// ScrollSent is the hook "escapeScrollSent": a use of an item went out at
// now. A Scroll of Escape read while the bot's leader teleported away and the
// supply trip is not under way (Hooks.TripActive) is the member's recall after
// it, which Hooks.ChaseRecall times by it. Any other item is none of its. Off:
// nothing.
func (d *Death) ScrollSent(a Action, now time.Time) {
	if d != nil && d.risen.on && a.Item() == scrollOfEscape {
		// A raised bot's recall, whichever rule read it (Recalling).
		d.risen.asked = now
	}
	if d == nil || a.Item() != scrollOfEscape || d.hooks.TripActive != nil && d.hooks.TripActive() || !d.lead.Teleported {
		return
	}
	d.lead.ScrollAt = now
}

// EscapeSent is the hook "escapeSent": an /unstuck went out at now. One the
// rule asked (not the walker's, which the walker's own Sent counts against the
// breaker) is the rule's last, which escapeRetry spaces the next from. Off:
// nothing.
func (d *Death) EscapeSent(a Action, now time.Time) {
	if d != nil && !a.Walk() {
		d.lead.EscapeAt = now
	}
}

// watchLeader updates the watch from the party: a leader that is no longer the
// party's (the party disbanded, or the bot leads it now) is lost; the lost
// leader leading the bot again, or a new leader, ends the loss. A join member
// the server made leader keeps its slot for the handover, so it counts no
// leader lost (docs/parties/leader.md, "Handover").
func (d *Death) watchLeader(now time.Time) {
	v, w, slot := &d.lead, d.w, view.Slot(d.cfg)
	if slot.Kind == botclient.CommandJoin && w.Party.In() && w.Party.LeaderID == w.Self.ObjectID {
		*v = Watch{}
		return
	}
	switch {
	case w.Party.In() || slot.Kind != botclient.CommandJoin:
		v.Partyless = time.Time{}
	case v.Partyless.IsZero():
		v.Partyless = now
	}
	var cur int32
	if p := &w.Party; p.In() && p.LeaderID != w.Self.ObjectID {
		cur = p.LeaderID
	}
	if !v.Lost.IsZero() {
		back := cur == v.ID && (!v.Teleported || v.Seen)
		if !back && (cur == 0 || cur == v.ID) {
			return
		}
		*v = Watch{}
	}
	switch {
	case cur != 0:
		if v.ID != cur {
			*v = Watch{ID: cur}
		}
		if m := w.Party.Members[cur]; m != nil && m.Name != "" {
			v.Name = m.Name
		}
	case v.ID != 0:
		v.Lost = now
	}
}

// Event is the handler "leader", after the world applied an event: it notes
// the followed party leader's own teleport, a loading screen jump that takes
// it out of the bot's sight, and its coming back in sight; the bot's
// expulsion from the party; the bot's own landing in town once its leader is
// lost; and the server's refusal of the rule's /unstuck. Off: nothing.
func (d *Death) Event(ev botclient.Event, now time.Time) {
	if d == nil {
		return
	}
	v, self := &d.lead, d.w.Self.ObjectID
	switch e := ev.(type) {
	case botclient.TeleportToLocation:
		switch {
		case e.ObjectID == self && !e.Fast && !v.Lost.IsZero():
			if !v.EscapeAt.IsZero() && !v.Refused {
				// The recall the rule asked landed (#335).
				d.escape.Landed(now)
			}
			v.Home, v.Refused = true, false
		case e.ObjectID == v.ID && v.ID != 0 && !e.Fast && v.Lost.IsZero():
			v.Lost, v.Teleported, v.Seen, v.Landing = now, true, false, e.Pos
			d.goAfter(e.Pos, now)
		}
	case botclient.CharInfo:
		if e.ObjectID == v.ID && v.Teleported {
			v.Seen = true
		}
	case botclient.SystemMessage:
		switch e.ID {
		case botclient.MsgEnteredCombatZone:
			d.combatZone = true
		case botclient.MsgLeftCombatZone:
			d.combatZone = false
		}
		// The leader expelling the bot from a party of three or more sends
		// this before PartySmallWindowDeleteAll: the bot was let go, its
		// leader is not lost.
		if e.ID == msgExpelledFromParty {
			*v = Watch{}
		}
		// The server refuses /unstuck in the olympiad, observer mode, the
		// festival, jail and boss zones (network/usercommand.go
		// userCommandEscape). The refusal of the walker's ask is the walker's.
		if e.ID == msgNoUnstuckPetition && !d.escape.ByWalker() && !v.EscapeAt.IsZero() && !v.Lost.IsZero() && !v.Refused {
			v.Refused = true
			if d.log != nil {
				d.log.Warn("unstuck refused: the bot holds by its lost leader's last place until a teleport")
			}
		}
	case botclient.PartySmallWindowAll, botclient.PartySmallWindowAdd, botclient.PartySmallWindowDelete, botclient.PartySmallWindowDeleteAll:
		d.watchLeader(now)
	}
}

// Leader is the rule "leader", which the party feature supplies as its row. It
// handles the edge cases of the leader the bot follows. A leader lying dead in
// sight: the bot sits by the body once there (rule "follow" takes it there)
// and stands when the leader revives. A party leader that left the party,
// logged out or teleported away: the bot holds where it stands for LeaderWait,
// whispers Whisper to it once, then casts /unstuck and holds until the recall
// lands it in town; a leader teleported away is waited for there, while one
// that left frees the bot. A leader back or a new leader ends it. While told
// to follow a commander, only the body matters. A bot holding a join slot in
// no party holds in the join hold instead (joinHold).
//
// A member of a player's party whose leader teleported away does not wait
// (#941): out of town, it recalls after leaderRecallDelay (Hooks.ChaseRecall),
// by Scroll of Escape (Hooks.RecallAfterLeader) else /unstuck; once a
// PartyMemberPosition shows where the leader went (Hooks.LeaderReported), rule
// "follow" walks it there. One short of its leader's gatekeeper fee whispers
// FeeWhisper once and waits out the loss. On its leader's gatekeeper trip
// (Hooks.PartyTrip) the rule leaves it to rule "travel".
//
// The whisper passes the chat gate (Deps.Allow). /unstuck (RequestUserCommand)
// has no server gate: escapeRetry spaces a repeat while no recall cast runs,
// the walker's breaker (shared with the walker) allows at most three in ten
// minutes and none for ten minutes after a recall the bot asked landed, and
// the server's petition refusal stops the rule's asks until a teleport or the
// loss ends (#335). Off: no match.
func (d *Death) Leader(now time.Time) (Action, bool) {
	if d == nil {
		return Action{}, false
	}
	d.watchLeader(now)
	if a, ok := d.byLeaderBody(now); ok {
		return a, true
	}
	if d.joinHold(now) {
		return Action{}, true
	}
	v, p, s := &d.lead, &d.persona.Recover, &d.w.Self
	if v.Lost.IsZero() || p.LeaderWait <= 0 || d.following() != 0 || d.slotLeaderLost() || d.partyTrip() {
		return Action{}, false
	}
	scroll, chase := d.chaseRecall(now)
	switch {
	case v.Broke && !v.Told && p.FeeWhisper != "" && v.Name != "":
		return d.tellLeader(p.FeeWhisper, now), true
	case chase && scroll:
		return d.recallAfterLeader(now), true
	case !chase && d.leaderReported():
		return Action{}, false
	case !chase && now.Before(v.Lost.Add(p.LeaderWait)):
		return Action{}, true
	case !chase && !v.Told && p.Whisper != "" && v.Name != "":
		return d.tellLeader(p.Whisper, now), true
	case v.Home:
		// In town: wait there for a leader still the party's.
		return Action{}, d.followed() == v.ID
	case v.Refused || d.escape.Open(now):
		return Action{}, true
	case s.Casting(now) || !v.EscapeAt.IsZero() && now.Sub(v.EscapeAt) < escapeRetry:
		return Action{}, true
	case s.Sitting:
		return d.stand.Action(now), true
	}
	return escapeAction(), true
}

// The party's calls, each answered as the party being off when it sets none.

func (d *Death) partyTrip() bool { return d.hooks.PartyTrip != nil && d.hooks.PartyTrip() }

func (d *Death) chaseRecall(now time.Time) (scroll, ok bool) {
	if d.hooks.ChaseRecall == nil {
		return false, false
	}
	return d.hooks.ChaseRecall(now)
}

func (d *Death) recallAfterLeader(now time.Time) Action {
	if d.hooks.RecallAfterLeader == nil {
		return Action{}
	}
	return d.hooks.RecallAfterLeader(now)
}

func (d *Death) leaderReported() bool {
	return d.hooks.LeaderReported != nil && d.hooks.LeaderReported()
}

// tellLeader whispers text to the lost leader once (Watch.Told), through the
// chat gate.
func (d *Death) tellLeader(text string, now time.Time) Action {
	a := botclient.TellAction(d.lead.Name, text)
	if d.allow != nil && !d.allow(a, now) {
		return Action{}
	}
	d.lead.Told = true
	return a
}

// joinHold reports whether the join hold keeps the bot where it stands
// (docs/parties/members.md, "Join hold"): holding a join slot in no party, it
// waits for its leader's invitation, claiming nothing, for any loss of its
// leader and between invitations; it neither whispers nor casts /unstuck. It
// holds a join member the server made leader the same way while its handover
// runs (rule "party"), so the bot neither follows itself nor claims a spot.
// The rules ahead of "leader" (attacked, heal, rest, rebuff, the errands) still
// run. JoinWait after the bot found itself partyless the brain clears the slot
// (Hooks.ClearJoin: Status.PartyLeft "timeout") and resets the leader watch,
// ending the hold: the bot plays its persona where it stands.
func (d *Death) joinHold(now time.Time) bool {
	slot, v := view.Slot(d.cfg), &d.lead
	if slot.Kind != botclient.CommandJoin {
		return false
	}
	if d.w.Party.In() {
		return view.Leading(d.w)
	}
	w := d.persona.Recover.JoinWait
	if w <= 0 || v.Partyless.IsZero() || now.Before(v.Partyless.Add(w)) {
		return true
	}
	if d.hooks.ClearJoin == nil {
		return true
	}
	d.hooks.ClearJoin(slot)
	if d.log != nil {
		d.log.Info("join hold timed out: party slot cleared", "leader", slotLeader(slot), "wait", w)
	}
	return false
}

// slotLeaderLost reports whether the lost leader is a bot the party slot
// names: bots of a bot party never whisper each other (docs/plan.md, D29), and
// a join member the server made leader keeps its slot for the handover instead
// of waiting (docs/parties/members.md, "Clearing from no party").
func (d *Death) slotLeaderLost() bool {
	slot := view.Slot(d.cfg)
	return slot.Kind != 0 && d.lead.Name != "" && slices.Contains(strings.Fields(slot.Arg), d.lead.Name)
}

// slotLeader is the leader a join names, its first name.
func slotLeader(c botclient.Command) string {
	name, _, _ := strings.Cut(c.Arg, " ")
	return name
}

// byLeaderBody sits the bot by the body of the leader it follows, within the
// follow policy's MaxDist+Repath of it (anywhere when it follows from no
// distance), and stands it up once the leader is no longer dead.
func (d *Death) byLeaderBody(now time.Time) (Action, bool) {
	v, s, f := &d.lead, &d.w.Self, &d.persona.Follow
	id := d.followed()
	o := d.w.Objects[id]
	if !d.persona.Recover.SitByLeader || id == 0 || id == s.ObjectID || o == nil || !o.Dead {
		if v.Sat {
			if s.Sitting {
				return d.stand.Action(now), true
			}
			v.Sat = false
		}
		return Action{}, false
	}
	reach := max(int64(f.MaxDist)+int64(f.Repath), 0)
	if s.Moving(now) || f.MaxDist > 0 && dist2(s.Position(now), o.Position(now)) > reach*reach {
		return Action{}, false
	}
	v.Sat = true
	if !s.Sitting {
		return d.stand.Action(now), true
	}
	return Action{}, true
}
