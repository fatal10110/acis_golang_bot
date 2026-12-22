package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// joinParty puts the bot in leaderID's party, as the kernel's list does: the
// world applies the window, then the leader handler reads it.
func (r *rig) joinParty(now time.Time) {
	r.t.Helper()
	ev := botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{r.member(leaderID, "Lead", 100)}}
	r.w.Apply(ev, now)
	r.d.Event(ev, now)
}

// leaderLeaves ends the party, which loses the bot its leader.
func (r *rig) leaderLeaves(now time.Time) {
	r.t.Helper()
	ev := botclient.PartySmallWindowDeleteAll{}
	r.w.Apply(ev, now)
	r.d.Event(ev, now)
}

// teleport applies a teleport of object id, with a loading screen, to p.
func (r *rig) teleport(id int32, p botclient.Point, now time.Time) {
	r.t.Helper()
	ev := botclient.TeleportToLocation{ObjectID: id, Pos: p}
	r.w.Apply(ev, now)
	r.d.Event(ev, now)
}

// TestWatch holds the watch on the leader: its id and name from the party, its
// loss when the party goes, and the end of the loss by a new leader.
func TestWatch(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	if got := r.d.Watch(); got.ID != leaderID || got.Name != "Lead" || !got.Lost.IsZero() {
		t.Fatalf("watch = %+v, want the leader seen and not lost", got)
	}
	r.leaderLeaves(at(time.Minute))
	if got := r.d.Watch(); got.Lost != at(time.Minute) || got.Teleported {
		t.Fatalf("watch = %+v, want the leader lost at 1 min and not teleported", got)
	}
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: mateID, Members: []botclient.PartyMember{r.member(mateID, "Mate", 100)}}, at(2*time.Minute))
	r.d.Event(botclient.PartySmallWindowAll{}, at(2*time.Minute))
	if got := r.d.Watch(); got.ID != mateID || !got.Lost.IsZero() {
		t.Errorf("watch = %+v, want the new leader and no loss", got)
	}
	r.d.ResetWatch()
	if got := r.d.Watch(); got.ID != 0 {
		t.Errorf("watch = %+v after a reset, want none", got)
	}
}

// TestWatchTeleport holds the leader's own jump: a loading screen teleport of
// the leader is a loss that ends when it is in sight again, and a correction
// in place is none; the bot's own landing in town marks it home; a
// refused /unstuck of the rule is held to until a teleport.
func TestWatchTeleport(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	r.teleport(leaderID, botclient.Point{X: 5000}, at(time.Minute))
	w := r.d.Watch()
	if w.Lost != at(time.Minute) || !w.Teleported || w.Seen || w.Landing.X != 5000 {
		t.Fatalf("watch = %+v, want a teleport lost at 1 min to x 5000", w)
	}
	r.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead"}, at(2*time.Minute))
	r.d.Event(botclient.CharInfo{ObjectID: leaderID}, at(2*time.Minute))
	if !r.d.Watch().Seen {
		t.Fatal("the leader in sight again is not seen")
	}
	r.d.Event(botclient.PartySmallWindowAdd{}, at(2*time.Minute))
	if w := r.d.Watch(); !w.Lost.IsZero() || w.Teleported {
		t.Errorf("watch = %+v, want the loss ended by the leader back", w)
	}

	r = newRig(t)
	r.joinParty(t0)
	r.d.Event(botclient.TeleportToLocation{ObjectID: leaderID, Fast: true}, at(time.Minute))
	if !r.d.Watch().Lost.IsZero() {
		t.Error("a correction in place of the leader is a loss")
	}
}

// TestWatchRefusal holds the server's petition refusal of the rule's /unstuck:
// it holds the bot until its own teleport, and the walker's ask is the walker's.
func TestWatchRefusal(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	r.leaderLeaves(at(time.Minute))
	refuse := botclient.SystemMessage{ID: msgNoUnstuckPetition}
	r.d.Event(refuse, at(time.Minute))
	if r.d.Watch().Refused {
		t.Fatal("a refusal with no /unstuck asked refuses the rule")
	}
	r.d.EscapeSent(escapeAction(), at(2*time.Minute))
	r.escape.Asked(at(2*time.Minute), true)
	r.d.Event(refuse, at(2*time.Minute))
	if r.d.Watch().Refused {
		t.Fatal("the walker's refusal refuses the rule")
	}
	r.escape.Asked(at(2*time.Minute), false)
	r.d.Event(refuse, at(2*time.Minute))
	if !r.d.Watch().Refused {
		t.Fatal("the rule's refusal is not held to")
	}
	r.teleport(selfID, botclient.Point{X: 100}, at(3*time.Minute))
	if w := r.d.Watch(); w.Refused || !w.Home {
		t.Errorf("watch = %+v, want the refusal ended and the bot home", w)
	}
	if r.escape.Open(at(3 * time.Minute)) {
		t.Error("a landing after a refused ask opened the breaker")
	}

	// A recall the rule asked that landed opens the breaker for the time.
	r = newRig(t)
	r.joinParty(t0)
	r.leaderLeaves(at(time.Minute))
	r.d.EscapeSent(escapeAction(), at(2*time.Minute))
	r.teleport(selfID, botclient.Point{X: 100}, at(3*time.Minute))
	if !r.escape.Open(at(4 * time.Minute)) {
		t.Error("a recall the rule asked that landed left the breaker closed")
	}
}

// TestWatchExpelled holds an expulsion: the leader is not lost, the bot was let
// go, so the watch forgets the leader.
func TestWatchExpelled(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	r.d.Event(botclient.SystemMessage{ID: msgExpelledFromParty}, at(time.Minute))
	if got := r.d.Watch(); got.ID != 0 {
		t.Errorf("watch = %+v after an expulsion, want none", got)
	}
	r.leaderLeaves(at(time.Minute))
	if got := r.d.Watch(); !got.Lost.IsZero() {
		t.Errorf("watch = %+v after the window cleared, want no loss", got)
	}
}

// TestLeaderRule holds the rule's steps for a leader that left: it matches
// nothing without a loss, holds for LeaderWait, whispers once through the gate,
// then asks /unstuck spaced by escapeRetry and holds where the breaker is open,
// the ask was refused or the bot casts, and is free in town once its leader is
// no longer the party's.
func TestLeaderRule(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	if _, ok := r.d.Leader(at(time.Second)); ok {
		t.Fatal("the rule matched with the leader at hand")
	}
	r.leaderLeaves(at(time.Minute))
	if a, ok := r.d.Leader(at(2 * time.Minute)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("inside LeaderWait = %v %v, want a hold", a.Kind(), ok)
	}
	late := at(time.Minute + 5*time.Minute)

	r.gate = false
	if a, ok := r.d.Leader(late); !ok || a.Kind() != botclient.ActHold || r.d.Watch().Told {
		t.Fatalf("the whisper through a closed gate = %v %v told %v, want a hold and not told", a.Kind(), ok, r.d.Watch().Told)
	}
	r.gate = true
	a, ok := r.d.Leader(late)
	if !ok || a.Kind() != botclient.ActTell || !r.d.Watch().Told {
		t.Fatalf("the whisper = %v %v told %v, want the once Tell", a.Kind(), ok, r.d.Watch().Told)
	}
	a, ok = r.d.Leader(late)
	if !ok || a.Kind() != botclient.ActUserCommand {
		t.Fatalf("after the whisper = %v %v, want /unstuck", a.Kind(), ok)
	}
	if string(a.Payload()) != string(botwire.EncodeRequestUserCommand(userCommandEscape)) {
		t.Errorf("payload %x, want the escape user command", a.Payload())
	}
	r.d.EscapeSent(a, late)
	r.escape.Asked(late, false)
	if a, ok := r.d.Leader(late.Add(escapeRetry - time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("an /unstuck inside escapeRetry = %v %v, want a hold", a.Kind(), ok)
	}
	if a, ok := r.d.Leader(late.Add(escapeRetry)); !ok || a.Kind() != botclient.ActUserCommand {
		t.Errorf("an /unstuck after escapeRetry = %v %v, want another", a.Kind(), ok)
	}
	r.escape.Asked(late, false)
	r.escape.Asked(late, false)
	if a, ok := r.d.Leader(late.Add(time.Minute)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("with the breaker open = %v %v, want a hold", a.Kind(), ok)
	}

	// In town, with no leader to wait for: free.
	r.teleport(selfID, botclient.Point{X: 100}, late.Add(2*time.Minute))
	if _, ok := r.d.Leader(late.Add(3 * time.Minute)); ok {
		t.Error("the rule holds a bot at home whose leader left the party")
	}
}

// TestLeaderRuleNoWait holds a persona with no LeaderWait, a bot told to follow
// a commander and a slot's own leader to a rule that never matches.
func TestLeaderRuleNoWait(t *testing.T) {
	r := newRig(t)
	r.persona.Recover.LeaderWait = 0
	r.joinParty(t0)
	r.leaderLeaves(at(time.Minute))
	if _, ok := r.d.Leader(at(time.Hour)); ok {
		t.Error("the rule matched with LeaderWait 0")
	}

	r = newRig(t)
	r.cfg.AttachLink()
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Bot Lead"})
	r.joinParty(t0)
	r.leaderLeaves(at(time.Minute))
	if _, ok := r.d.Leader(at(time.Hour)); ok {
		t.Error("the rule waited for a leader the slot names, a bot of the party")
	}
}

// TestLeaderFeeWhisper holds the member who could not pay its leader's
// gatekeeper trip: it whispers FeeWhisper once at once, before the wait.
func TestLeaderFeeWhisper(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	r.leaderLeaves(at(time.Minute))
	r.d.MarkBroke()
	a, ok := r.d.Leader(at(time.Minute))
	if !ok || a.Kind() != botclient.ActTell {
		t.Fatalf("a member short of the fee = %v %v, want its whisper", a.Kind(), ok)
	}
	if a, ok := r.d.Leader(at(time.Minute + time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("after the fee whisper = %v %v, want the wait", a.Kind(), ok)
	}
}

// TestLeaderParty holds the rule's calls into the party: a leader the bot goes
// after by gatekeeper is the travel rule's, a recall by scroll is the party's
// next step, and a leader reported is the follow rule's.
func TestLeaderParty(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	r.leaderLeaves(at(time.Minute))
	late := at(10 * time.Minute)

	r.hooks.PartyTrip = func() bool { return true }
	if _, ok := r.d.Leader(late); ok {
		t.Error("the rule held a bot on its leader's gatekeeper trip")
	}
	r.hooks.PartyTrip = nil

	r.hooks.LeaderReported = func() bool { return true }
	if _, ok := r.d.Leader(late); ok {
		t.Error("the rule held a bot whose leader was reported")
	}
	r.hooks.LeaderReported = nil

	var next botclient.Action
	next.SetKind(botclient.ActUseItem)
	r.hooks.ChaseRecall = func(time.Time) (bool, bool) { return true, true }
	r.hooks.RecallAfterLeader = func(time.Time) Action { return next }
	if a, ok := r.d.Leader(late); !ok || a.Kind() != botclient.ActUseItem {
		t.Errorf("a recall by scroll = %v %v, want the party's step", a.Kind(), ok)
	}
	r.hooks.ChaseRecall = func(time.Time) (bool, bool) { return false, true }
	if a, ok := r.d.Leader(late.Add(time.Second)); !ok || a.Kind() != botclient.ActUserCommand {
		t.Errorf("a recall by /unstuck with no wait = %v %v, want /unstuck", a.Kind(), ok)
	}
}

// TestScrollSent holds the Scroll of Escape read after a leader that teleported
// away: only while the supply trip is not under way, only the scroll, only
// after a jump.
func TestScrollSent(t *testing.T) {
	var scroll, other Action
	scroll.SetKind(botclient.ActUseItem)
	scroll.SetItem(scrollOfEscape)
	other.SetKind(botclient.ActUseItem)
	other.SetItem(57)
	r := newRig(t)
	r.joinParty(t0)
	r.d.ScrollSent(scroll, at(time.Second))
	if !r.d.Watch().ScrollAt.IsZero() {
		t.Fatal("a scroll read with no jump of the leader counted")
	}
	r.teleport(leaderID, botclient.Point{X: 5000}, at(time.Minute))
	r.d.ScrollSent(other, at(time.Minute))
	r.hooks.TripActive = func() bool { return true }
	r.d.ScrollSent(scroll, at(time.Minute))
	if !r.d.Watch().ScrollAt.IsZero() {
		t.Fatal("another item, or a scroll of the supply trip, counted")
	}
	r.hooks.TripActive = func() bool { return false }
	r.d.ScrollSent(scroll, at(2*time.Minute))
	if got := r.d.Watch().ScrollAt; got != at(2*time.Minute) {
		t.Errorf("ScrollAt = %v, want the read", got)
	}
}

// TestByLeaderBody holds the sit by a dead leader: the bot sits beside the body
// within the follow reach, holds seated, and stands once the leader revives.
func TestByLeaderBody(t *testing.T) {
	r := newRig(t)
	r.persona.Follow.MaxDist, r.persona.Follow.Repath = 100, 50
	r.joinParty(t0)
	body := botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: botclient.Point{X: 500}, Dead: true}
	r.w.Apply(body, t0)
	if _, ok := r.d.Leader(at(time.Second)); ok {
		t.Fatal("the bot sat down out of reach of the body")
	}
	body.Pos = botclient.Point{X: 100}
	r.w.Apply(body, at(2*time.Second))
	if a, ok := r.d.Leader(at(3 * time.Second)); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("beside the body = %v %v, want to sit", a.Kind(), ok)
	}
	r.w.Self.Sitting = true
	if a, ok := r.d.Leader(at(4 * time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("seated by the body = %v %v, want a hold", a.Kind(), ok)
	}
	body.Dead = false
	r.w.Apply(body, at(5*time.Second))
	if a, ok := r.d.Leader(at(6 * time.Second)); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("the leader revived = %v %v, want to stand", a.Kind(), ok)
	}
	r.w.Self.Sitting = false
	if _, ok := r.d.Leader(at(7 * time.Second)); ok {
		t.Error("the rule still holds the bot after it stood")
	}
	if r.d.Watch().Sat {
		t.Error("the sit by the body is not over")
	}
}

// TestJoinHold holds the join hold: a bot holding a join slot in no party holds
// where it stands, claiming nothing and whispering nothing, until JoinWait,
// then clears the slot through the party and plays on; with a party it holds
// only while it leads it.
func TestJoinHold(t *testing.T) {
	r := newRig(t)
	r.cfg.AttachLink()
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
	var cleared []botclient.Command
	r.hooks.ClearJoin = func(c botclient.Command) { cleared = append(cleared, c) }

	if a, ok := r.d.Leader(t0); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("a join slot in no party = %v %v, want a hold", a.Kind(), ok)
	}
	if a, ok := r.d.Leader(at(5 * time.Minute)); !ok || a.Kind() != botclient.ActHold || len(cleared) != 0 {
		t.Fatalf("inside JoinWait = %v %v, cleared %v, want a hold", a.Kind(), ok, cleared)
	}
	if _, ok := r.d.Leader(at(6 * time.Minute)); ok {
		t.Error("the hold outlasted JoinWait")
	}
	if len(cleared) != 1 || cleared[0].Arg != "Lead" {
		t.Errorf("cleared %v, want the join slot once", cleared)
	}

	// In a party led by another: no hold. Led by the bot (a handover): held.
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{r.member(leaderID, "Lead", 100)}}, at(7*time.Minute))
	if _, ok := r.d.Leader(at(7 * time.Minute)); ok {
		t.Error("the hold held a bot in its leader's party")
	}
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{r.member(leaderID, "Lead", 100)}}, at(8*time.Minute))
	if a, ok := r.d.Leader(at(8 * time.Minute)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("the handover's hold = %v %v, want a hold", a.Kind(), ok)
	}
}
