package botclient_test

// The specs of a party member that follows its leader (docs/parties/members.md,
// "Following"; rule "follow"): its slot behind the leader, the delay it takes
// the slot after, how it matches the leader's pace, and the leader out of
// sight. The white-box tests that hold the same behaviors stay
// (follow_test.go, follow_wake_test.go).

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// followFrame is a frame the bot wrote, decoded, with the rule that wrote it.
type followFrame struct {
	at   time.Time
	rule string
	p    botwire.ClientPacket
}

// followMove is the target of frame f when it is a walk.
func (f followFrame) followMove() (botclient.Point, bool) {
	m, ok := f.p.(botwire.ClientMoveBackwardToLocation)
	return botclient.Point(m.To), ok
}

// followPlay plays s on for d and returns every frame written, each with its
// rule. With arrives the server stops the bot at the target of each walk it
// asks for, as the walker's short segments end.
func (s *spec) followPlay(d time.Duration, arrives bool) []followFrame {
	s.t.Helper()
	var out []followFrame
	end := s.now.Add(d)
	for s.now.Before(end) {
		step := min(500*time.Millisecond, end.Sub(s.now))
		sent, err := s.d.PlayUntil(s.now.Add(step))
		if err != nil {
			s.t.Fatalf("play: %v", err)
		}
		s.now = s.now.Add(step)
		var stops []botclient.Event
		for _, f := range append(s.sent, sent...) {
			p, err := botwire.DecodeClientPacket(f.Frame)
			if err != nil {
				s.t.Fatal(err)
			}
			fr := followFrame{at: f.At, rule: f.Rule, p: p}
			out = append(out, fr)
			if to, ok := fr.followMove(); ok && arrives {
				stops = append(stops, botclient.StopMove{ObjectID: selfID, Pos: to})
			}
		}
		s.sent = nil
		if len(stops) > 0 {
			s.feed(stops[len(stops)-1])
		}
	}
	return out
}

// followLast is where the last walk of frames ends, ok false for none.
func followLast(frames []followFrame) (at botclient.Point, ok bool) {
	for _, f := range frames {
		if to, moves := f.followMove(); moves {
			at, ok = to, true
		}
	}
	return at, ok
}

// followWalks counts the walks among frames.
func followWalks(frames []followFrame) int {
	n := 0
	for _, f := range frames {
		if _, ok := f.followMove(); ok {
			n++
		}
	}
	return n
}

// followRulesOf fails the spec unless every frame was written by rule.
func followRulesOf(t *testing.T, frames []followFrame, rule string) {
	t.Helper()
	for _, f := range frames {
		if _, ok := f.p.(botwire.ClientValidatePosition); ok {
			continue // the keep-alive of a walk, written by no rule
		}
		if f.rule != rule {
			t.Fatalf("frame %#v written by rule %q, want %q", f.p, f.rule, rule)
		}
	}
}

// followSlot is the slot the spec's party member is told to take: a fixed
// radius, so only the angle is drawn.
func followSlot(cfg botclient.BrainConfig, radius int32) botclient.BrainConfig {
	cfg.Persona.Follow.MinDist, cfg.Persona.Follow.MaxDist = radius, radius
	return cfg
}

// followHome is where the bot of followJoined stands: on the open ground of
// the fixture navigation, away from its edge.
var followHome = botclient.Point{X: 1000, Y: 2000}

// followAt is the point dx, dy from followHome.
func followAt(dx, dy int32) botclient.Point {
	return botclient.Point{X: followHome.X + dx, Y: followHome.Y + dy}
}

// followLeader is the player leader of the follow specs, in sight 100 east of
// followHome facing east.
func followLeader() botclient.CharInfo {
	l := leader
	l.Pos = followAt(100, 0)
	return l
}

// followJoined is a bot of cfg that took the invitation of the player leader
// in sight at the leader's spot and is the second member of its party, with
// the walk to its first slot not yet played.
func followJoined(t *testing.T, cfg botclient.BrainConfig, lead botclient.CharInfo, more ...botclient.Event) *spec {
	t.Helper()
	return followCrew(t, cfg, lead, nil, more...)
}

// followCrew is followJoined with mates in the party too, each in sight at
// the bot's side.
func followCrew(t *testing.T, cfg botclient.BrainConfig, lead botclient.CharInfo, mates []botclient.PartyMember, more ...botclient.Event) *spec {
	t.Helper()
	cfg.Nav = botclient.FixtureNav(t) // a member walks after its leader
	s := newSpec(t, cfg)
	self := me(0, 20, 0)
	self.Pos = followHome
	burst := append([]botclient.Event{self, lead}, more...)
	rows := []botclient.PartyMember{leaderRow}
	for _, m := range mates {
		burst = append(burst, botclient.CharInfo{ObjectID: m.ObjectID, Name: m.Name, Pos: followAt(0, 100), RunSpeed: 100, Running: true})
		rows = append(rows, m)
	}
	s.enter(burst...)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: rows})
	return s
}

// followSlotOff is how far off straight behind direction back the slot at
// slot is, at leader's: in radians, within (-pi, pi].
func followSlotOff(slot, lead botclient.Point, back float64) float64 {
	return math.Remainder(math.Atan2(float64(slot.Y-lead.Y), float64(slot.X-lead.X))-back, 2*math.Pi)
}

// followDist is the distance of a and b on the ground.
func followDist(a, b botclient.Point) float64 {
	return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))
}

// The bounds of a slot, as the walk ends within botclient's arrival distance
// (50) of it: the angle within 60 degrees of straight behind and the radius
// the persona fixes.
const (
	followArrive = 60
	followArc    = math.Pi/3 + 0.3
)

// Features: party.
//
// A member takes its slot behind the leader when it joins: the radius its
// policy fixes and an angle within 60 degrees of straight behind, whichever
// way the leader faces.
func TestSpecFollowTakesItsSlotBehindTheLeader(t *testing.T) {
	const radius = 200
	for _, tc := range []struct {
		name    string
		heading int32 // of the leader, 65536 to the turn
		back    float64
	}{
		{"the leader faces east", 0, math.Pi},
		{"the leader faces west", 32768, 0},
		{"the leader faces north", 16384, -math.Pi / 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lead := followLeader()
			lead.Heading = tc.heading
			s := followJoined(t, followSlot(specConfig(), radius), lead)
			frames := s.followPlay(20*time.Second, true)
			followRulesOf(t, frames, "follow")
			slot, ok := followLast(frames)
			if !ok {
				t.Fatal("no walk to a slot")
			}
			if d := followDist(slot, lead.Pos); math.Abs(d-radius) > followArrive {
				t.Errorf("slot %v is %.0f from the leader, want %d", slot, d, radius)
			}
			if off := followSlotOff(slot, lead.Pos, tc.back); math.Abs(off) > followArc {
				t.Errorf("slot %v is %.2f rad off straight behind, want within 60 degrees", slot, off)
			}
			if got := s.followPlay(10*time.Second, true); followWalks(got) != 0 {
				t.Fatalf("%d walks once at the slot, want none", followWalks(got))
			}
		})
	}
}

// Features: party.
//
// A member at its slot walks again only once the leader is Repath (250) from
// where it stood when the slot was taken, or it drifted past MaxDist plus
// Repath from it (200 plus 250 here), and takes the slot DelayMin to DelayMax
// after noticing: no walk before the delay is over, one within the regular
// tick and the delay after.
func TestSpecFollowRepathsPastTheRepathDistance(t *testing.T) {
	const (
		minDelay = 200 * time.Millisecond
		noticed  = 1500*time.Millisecond + 800*time.Millisecond // the tick and its jitter, then DelayMax
	)
	for _, tc := range []struct {
		name  string
		leads int32 // how far east the leader stops
		bot   int32 // how far west of the leader the bot is put, 0 for none
		walks bool
	}{
		{"the leader 200 on", 200, 0, false},
		{"the leader 300 on", 300, 0, true},
		{"the bot 300 from the leader", 0, 300, false},
		{"the bot 600 from the leader", 0, 600, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lead := followLeader()
			s := followJoined(t, followSlot(specConfig(), 200), lead)
			s.followPlay(20*time.Second, true)
			told := s.now
			if tc.bot != 0 {
				s.feed(botclient.StopMove{ObjectID: selfID, Pos: followAt(100-tc.bot, 0)})
			}
			if tc.leads != 0 {
				s.feed(botclient.StopMove{ObjectID: leaderID, Pos: followAt(100+tc.leads, 0)})
			}
			frames := s.followPlay(10*time.Second, true)
			if got := followWalks(frames) > 0; got != tc.walks {
				t.Fatalf("walked = %v, want %v", got, tc.walks)
			}
			if !tc.walks {
				return
			}
			followRulesOf(t, frames, "follow")
			if d := frames[0].at.Sub(told); d < minDelay || d > noticed {
				t.Fatalf("first walk %s after the leader moved, want %s to %s", d, minDelay, noticed)
			}
		})
	}
}

// Features: party.
//
// The re-path wakes the bot of its own: with a regular tick a minute apart,
// the walk to the new slot goes out within DelayMax of the tick that noticed
// the leader move, not a tick later.
func TestSpecFollowWakesForTheRepath(t *testing.T) {
	cfg := followSlot(specConfig(), 200)
	cfg.Tick = time.Minute
	s := followJoined(t, cfg, followLeader())
	// The tick that notices the join, then the walk to the first slot.
	followWakes(s, 3*time.Minute)
	s.feed(botclient.StopMove{ObjectID: leaderID, Pos: followAt(400, 0)})
	wakes := followWakes(s, 3*time.Minute)
	for i, w := range wakes {
		if w.moves == 0 {
			continue
		}
		if i == 0 {
			t.Fatal("walked at the first wake after the leader moved, want a tick to notice first")
		}
		if d := w.at.Sub(wakes[i-1].at); d < 200*time.Millisecond || d > 800*time.Millisecond {
			t.Fatalf("walk %s after the wake that noticed, want DelayMin to DelayMax", d)
		}
		return
	}
	t.Fatalf("no walk in 3 minutes, wakes %v", wakes)
}

// followWake is a wake of the brain: when, which rule decided, how many walks
// it wrote.
type followWake struct {
	at    time.Time
	rule  string
	moves int
}

// followWakes plays s on to its timer for d, wake by wake; the bot stops where
// each walk it asks for ends.
func followWakes(s *spec, d time.Duration) []followWake {
	s.t.Helper()
	var out []followWake
	end := s.now.Add(d)
	for {
		due := s.d.Due()
		if due.IsZero() || due.After(end) {
			s.now = end
			return out
		}
		s.now = due
		rule, err := s.d.Wake(due)
		if err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		w := followWake{at: due, rule: rule}
		var stop botclient.Event
		for _, f := range s.d.Sent() {
			p, err := botwire.DecodeClientPacket(f.Frame)
			if err != nil {
				s.t.Fatal(err)
			}
			if m, ok := p.(botwire.ClientMoveBackwardToLocation); ok {
				w.moves++
				stop = botclient.StopMove{ObjectID: selfID, Pos: botclient.Point(m.To)}
			}
		}
		if stop != nil {
			s.feed(stop)
		}
		out = append(out, w)
	}
}

// followToggles counts the walk/run toggles among frames and gives the times
// of each.
func followToggles(frames []followFrame) (at []time.Time) {
	for _, f := range frames {
		if a, ok := f.p.(botwire.ClientRequestActionUse); ok && a.ID == botwire.ActionWalkRun {
			at = append(at, f.at)
		}
	}
	return at
}

// Features: party.
//
// A member matches the pace of its leader, in sight or out of it: it toggles
// walk/run when the leader's differs and the server has not answered, asks
// again no sooner than two seconds later, and stops once the answer arrives.
func TestSpecFollowMatchesTheLeadersPace(t *testing.T) {
	for _, tc := range []struct {
		name       string
		leaderRuns bool
		reported   bool // the leader out of sight, its position reported
		runs       bool // the bot's own pace
		toggles    bool
	}{
		{"both run", true, false, true, false},
		{"the leader walks", false, false, true, true},
		{"the leader runs", true, false, false, true},
		{"the leader out of sight: the bot runs", false, true, false, true},
		{"the leader out of sight: the bot runs already", false, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lead := followLeader()
			lead.Running = tc.leaderRuns
			s := followSpecBeside(t, lead, tc.runs, tc.reported)
			frames := s.followPlay(10*time.Second, true)
			at := followToggles(frames)
			if (len(at) > 0) != tc.toggles {
				t.Fatalf("toggles at %v, want some: %v", at, tc.toggles)
			}
			if !tc.toggles {
				return
			}
			if len(at) < 2 {
				t.Fatalf("one toggle with no answer in 10 s, want it asked again")
			}
			for i := 1; i < len(at); i++ {
				if d := at[i].Sub(at[i-1]); d < 2*time.Second {
					t.Fatalf("toggle %s after the last unanswered, want at least 2 s", d)
				}
			}
			// The server's answer ends it.
			self := me(0, 20, 0)
			self.Pos, self.Running = followHome, !tc.runs
			s.feed(self)
			if got := followToggles(s.followPlay(10*time.Second, true)); len(got) != 0 {
				t.Fatalf("%d toggles after the answer, want none", len(got))
			}
		})
	}
}

// followSpecBeside is a member of the follow specs at its leader's side, running
// or walking by runs, the leader in sight or, with reported, out of it and
// told where it stands.
func followSpecBeside(t *testing.T, lead botclient.CharInfo, runs, reported bool) *spec {
	t.Helper()
	cfg := followSlot(specConfig(), 200)
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	self := me(0, 20, 0)
	self.Pos, self.Running = followHome, runs
	burst := []botclient.Event{self}
	if !reported {
		burst = append(burst, lead)
	}
	s.enter(burst...)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(joinedBy)
	if reported {
		s.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: lead.Pos}}})
	}
	return s
}

// Features: party.
//
// A seated member stands up before it walks after its leader.
func TestSpecFollowStandsUpFirst(t *testing.T) {
	s := followJoined(t, followSlot(specConfig(), 200), followLeader())
	s.feed(waits(botclient.WaitSitting))
	s.want(10*time.Second, "follow", sitToggle)
	s.feed(waits(botclient.WaitStanding))
	rule, p := s.next(10 * time.Second)
	if _, walks := p.(botwire.ClientMoveBackwardToLocation); rule != "follow" || !walks {
		t.Fatalf("next frame = rule %q %#v, want a walk of rule follow once standing", rule, p)
	}
}

// Features: party.
//
// A leader out of sight is followed to where the party window last reported it:
// no walk before a report, then one to a slot short of it on the bot's side,
// and none while later reports put it where it stood.
func TestSpecFollowGoesToTheLastReport(t *testing.T) {
	const radius = 200
	lead := followLeader()
	s := followSpecBeside(t, lead, true, false)
	s.followPlay(20*time.Second, true)
	s.feed(botclient.DeleteObject{ObjectID: leaderID})
	if got := s.followPlay(20*time.Second, true); followWalks(got) != 0 {
		t.Fatalf("%d walks after the leader left sight, want none before a report", followWalks(got))
	}
	report := followAt(1000, 0)
	s.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: report}}})
	frames := s.followPlay(10*time.Minute, true)
	followRulesOf(t, frames, "follow")
	slot, ok := followLast(frames)
	if !ok {
		t.Fatal("no walk after the report")
	}
	if d := followDist(slot, report); math.Abs(d-radius) > followArrive || slot.X >= report.X {
		t.Fatalf("slot %v is %.0f from the report %v, want %d short of it", slot, d, report, radius)
	}
	s.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: report}}})
	if got := s.followPlay(30*time.Second, true); followWalks(got) != 0 {
		t.Fatalf("%d walks for a report that moved nothing, want none", followWalks(got))
	}
}

// followWalking is followPlay for a server that answers each walk with its
// MoveToLocation, so the bot is on its way between two frames.
func (s *spec) followWalking(d time.Duration) []followFrame {
	s.t.Helper()
	var out []followFrame
	for end := s.now.Add(d); s.now.Before(end); {
		for _, f := range s.followPlay(100*time.Millisecond, false) {
			out = append(out, f)
			if m, ok := f.p.(botwire.ClientMoveBackwardToLocation); ok {
				s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(m.Origin), Dest: botclient.Point(m.To)})
			}
		}
	}
	return out
}

// Features: party.
//
// A member on its way to a leader out of sight turns for a report that puts the
// leader far from where it was going, as after a teleport: it does not walk the
// old way out first.
func TestSpecFollowTurnsForALeaderThatTeleported(t *testing.T) {
	s := followJoined(t, followSlot(specConfig(), 200), followLeader())
	s.followPlay(20*time.Second, true)
	s.feed(botclient.DeleteObject{ObjectID: leaderID})
	report := func(p botclient.Point) {
		s.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: p}}})
	}
	report(followAt(6000, 0))
	east, ok := followLast(s.followWalking(6 * time.Second))
	if !ok || east.X <= followHome.X+200 || east.Y > followHome.Y+100 {
		t.Fatalf("walk to %v (%v), want one east toward the first report", east, ok)
	}
	report(followAt(1500, 1800))
	frames := s.followWalking(10 * time.Second)
	followRulesOf(t, frames, "follow")
	var walks []botclient.Point
	for _, f := range frames {
		if to, moves := f.followMove(); moves {
			walks = append(walks, to)
		}
	}
	// The segment in flight runs out first, so the turn is one of the next two.
	if !slices.ContainsFunc(walks[:min(2, len(walks))], func(to botclient.Point) bool { return to.Y > followHome.Y+200 }) {
		t.Fatalf("walks %v after the leader teleported, want a turn north within two", walks)
	}
}

// The monsters of the assist and pull specs.
const (
	followFoe    int32 = 0x50000301
	followOtherF int32 = 0x50000302
)

// followFoeAt is a monster of the specs, east of the leader's spot by dx.
func followFoeAt(id, dx int32) botclient.NPCInfo {
	return monster(id, 20001, followAt(100+dx, 0))
}

// followStrikes is a hit on target by attacker, as the server tells it.
func followStrikes(attacker, target int32) botclient.Attack {
	return botclient.Attack{AttackerID: attacker, Hits: []botclient.AttackHit{{TargetID: target, Damage: 20}}}
}

// followFirstOn is the first frame of frames that selects or attacks id, with
// the rule that wrote it, ok false for none.
func followFirstOn(frames []followFrame, id int32) (followFrame, bool) {
	for _, f := range frames {
		if a, ok := f.p.(botwire.ClientAction); ok && a.ObjectID == id {
			return f, true
		}
	}
	return followFrame{}, false
}

// Features: party.
//
// A member assists its leader: the creature the leader hits, and the monster
// that hits the leader or a mate, is fought under rule "assist" AssistMin to
// AssistMax after the hit; a player hitting a mate, a hit on nobody of the
// party and an assist delay of zero start nothing.
func TestSpecFollowAssistsAndDefends(t *testing.T) {
	const (
		minDelay = 500 * time.Millisecond
		maxDelay = 1500*time.Millisecond + 1500*time.Millisecond // AssistMax, past the tick and its jitter
	)
	const player int32 = 0x10000009
	beth := member(bethID, "Beth")
	for _, tc := range []struct {
		name  string
		set   func(p *botclient.Persona)
		hits  botclient.Attack
		fires bool
	}{
		{"the leader hits a monster", nil, followStrikes(leaderID, followFoe), true},
		{"a monster hits the leader", nil, followStrikes(followFoe, leaderID), true},
		{"a monster hits a mate", nil, followStrikes(followFoe, bethID), true},
		{"a monster hits a mate of a damage member", func(p *botclient.Persona) { p.Role = botclient.RoleDamage }, followStrikes(followFoe, bethID), true},
		{"a player hits a mate", nil, followStrikes(player, bethID), false},
		{"a monster hits the bot's neighbour out of the party", nil, followStrikes(followFoe, player), false},
		{"the assist delay is zero", func(p *botclient.Persona) { p.AssistMin, p.AssistMax = 0, 0 }, followStrikes(followFoe, leaderID), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := followSlot(specConfig(), 200)
			cfg.Persona.Party.Pull = false // the pull is another rule's
			if tc.set != nil {
				tc.set(&cfg.Persona)
			}
			stranger := botclient.CharInfo{ObjectID: player, Name: "Stranger", Pos: followAt(0, 200), RunSpeed: 100, Running: true}
			s := followCrew(t, cfg, followLeader(), []botclient.PartyMember{beth}, followFoeAt(followFoe, 300), stranger)
			s.followPlay(20*time.Second, true)
			hit := s.now
			s.feed(tc.hits)
			f, ok := followFirstOn(s.followPlay(10*time.Second, true), followFoe)
			if ok != tc.fires {
				t.Fatalf("went for the monster = %v, want %v", ok, tc.fires)
			}
			if !ok {
				return
			}
			if f.rule != "assist" {
				t.Fatalf("frame %#v written by rule %q, want assist", f.p, f.rule)
			}
			if d := f.at.Sub(hit); d < minDelay || d > maxDelay {
				t.Fatalf("assisted %s after the hit, want %s to %s", d, minDelay, maxDelay)
			}
		})
	}
}

// Features: party.
//
// A damage member out of combat at its slot pulls a monster near its leader,
// under rule "pull": the one nearest the bot, of those within 600 of the
// leader, none beyond that, none with the switch off and none for a support; a leader that
// has moved on is followed first.
func TestSpecFollowPullsNearItsLeader(t *testing.T) {
	for _, tc := range []struct {
		name     string
		set      func(p *botclient.Persona)
		foes     []botclient.NPCInfo
		leads    int32 // how far east the leader moves before the monsters show, 0 for none
		pulls    int32
		followed bool // a walk to the new slot comes before the pull
	}{
		{name: "a monster near the leader", foes: []botclient.NPCInfo{followFoeAt(followFoe, 400)}, pulls: followFoe},
		{name: "the nearer of two", foes: []botclient.NPCInfo{followFoeAt(followOtherF, 550), followFoeAt(followFoe, 300)}, pulls: followFoe},
		{name: "the nearer the bot, not the leader", foes: []botclient.NPCInfo{followFoeAt(followOtherF, 150), followFoeAt(followFoe, -300)}, pulls: followFoe},
		{name: "a monster past the pull range", foes: []botclient.NPCInfo{followFoeAt(followFoe, 700)}},
		{name: "the switch off", set: func(p *botclient.Persona) { p.Party.Pull = false }, foes: []botclient.NPCInfo{followFoeAt(followFoe, 400)}},
		{name: "a support", set: func(p *botclient.Persona) { p.Role = botclient.RoleSupport }, foes: []botclient.NPCInfo{followFoeAt(followFoe, 400)}},
		{name: "a leader that moved on", foes: []botclient.NPCInfo{followFoeAt(followFoe, 700)}, leads: 400, pulls: followFoe, followed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := followSlot(specConfig(), 200)
			cfg.Persona.Role = botclient.RoleDamage
			if tc.set != nil {
				tc.set(&cfg.Persona)
			}
			s := followJoined(t, cfg, followLeader())
			s.followPlay(20*time.Second, true)
			if tc.leads != 0 {
				s.feed(botclient.StopMove{ObjectID: leaderID, Pos: followAt(100+tc.leads, 0)})
			}
			s.feed(followEvents(tc.foes)...)
			frames := s.followPlay(30*time.Second, true)
			if tc.pulls == 0 {
				for _, f := range tc.foes {
					if g, ok := followFirstOn(frames, f.ObjectID); ok {
						t.Fatalf("went for monster %#x with frame %#v of rule %q, want no pull", f.ObjectID, g.p, g.rule)
					}
				}
				return
			}
			f, ok := followFirstOn(frames, tc.pulls)
			if !ok || f.rule != "pull" {
				t.Fatalf("first frame on the monster = %#v rule %q (found %v), want a pull", f.p, f.rule, ok)
			}
			if tc.followed && followWalks(frames) == 0 || tc.followed && frames[0].rule != "follow" {
				t.Fatalf("first frame = %#v rule %q, want the walk to the new slot before the pull", frames[0].p, frames[0].rule)
			}
			for _, g := range frames {
				if g.at.Before(f.at) && g.rule == "pull" {
					t.Fatalf("frame %#v of rule pull before the first on the monster", g.p)
				}
			}
		})
	}
}

// followEvents is foes as the events that show them.
func followEvents(foes []botclient.NPCInfo) []botclient.Event {
	out := make([]botclient.Event, len(foes))
	for i, f := range foes {
		out[i] = f
	}
	return out
}

// The gatekeeper of the trip specs: where the travel map has it, its id, and
// the Scroll of Escape a member recalls with.
const (
	followGatekeeper int32 = 0x20000009
	followScroll     int32 = 736
	followAdena      int32 = 57
)

// followGate is the travel map of the trip specs: a gatekeeper at X 2000 with
// the destination TravelDest for 1000 adena, and a second town there.
func followGate() *botclient.TravelMap {
	m := botclient.FixtureTravelMap()
	botclient.CrossTownGates(m)
	return m
}

// followTripper is a member of the party the player Leader leads, at the
// gatekeeper with its leader, carrying adena. party is the slot that holds the
// bot in its party, or none for a player's party.
func followTripper(t *testing.T, adena int32, karma int32, slot botclient.Command) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Nav, cfg.Travel = botclient.FixtureNav(t), followGate()
	s := newSpec(t, cfg)
	at := botclient.Point{X: 2000}
	there := leader
	there.Pos = at
	self := me(0, 20, 0)
	self.Karma = karma
	s.enter(self, there, botclient.NPCInfo{ObjectID: followGatekeeper, NPCID: 30006, Pos: at}, itemGained(0x30000009, int32(followAdena), adena))
	if slot.Kind != 0 {
		s.slot(slot.Kind, slot.Arg)
	} else {
		s.feed(botclient.AskJoinParty{Requester: leaderName})
		s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	}
	s.feed(joinedBy)
	return s
}

// followWantWithdraw fails the spec unless frames hold, by rule "command" and
// within five seconds of from, a ClientRequestWithdrawParty (withdraws true),
// or none at all (false).
func followWantWithdraw(t *testing.T, frames []followFrame, from time.Time, withdraws bool) {
	t.Helper()
	var got bool
	for _, f := range frames {
		if _, ok := f.p.(botwire.ClientRequestWithdrawParty); !ok {
			continue
		}
		got = true
		if f.rule != "command" {
			t.Fatalf("withdrew by rule %q, want command", f.rule)
		}
		if d := f.at.Sub(from); d < 0 || d > 5*time.Second {
			t.Fatalf("withdrew %s after the leader's jump, want within 5s", d)
		}
	}
	if got != withdraws {
		t.Fatalf("withdrew from the party = %v, want %v", got, withdraws)
	}
}

// Features: party, trip.
//
// A member of a bot party that cannot take its leader's gatekeeper trip, for
// the fare or its karma, withdraws from the party within seconds of the
// leader's jump, under rule "command", with no whisper to the leader and no
// /unstuck, and plays on alone.
func TestSpecFollowLeavesAPartyItCannotFollow(t *testing.T) {
	join := botclient.Command{Kind: botclient.CommandJoin, Arg: leaderName}
	for _, tc := range []struct {
		name  string
		adena int32
		karma int32
	}{{"short of the fare", 500, 0}, {"karma", 5000, 100}} {
		t.Run(tc.name, func(t *testing.T) {
			s := followTripper(t, tc.adena, tc.karma, join)
			s.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: botclient.TravelDest}})
			jump := s.now
			frames := s.followPlay(10*time.Minute, false)
			if _, clicked := followFirstOn(frames, followGatekeeper); clicked {
				t.Fatal("clicked the gatekeeper, want the party left")
			}
			followWantWithdraw(t, frames, jump, true)
			if got := s.d.Bot().Status().PartyLeft; got != "left" {
				t.Fatalf("PartyLeft = %q, want left", got)
			}
			for _, f := range frames {
				switch f.p.(type) {
				case botwire.ClientSay2, botwire.ClientRequestUserCommand:
					t.Fatalf("frame %#v after leaving, want no whisper or /unstuck", f.p)
				}
			}
		})
	}
}

// Features: party, trip.
//
// A member of a player's party follows its leader through a gatekeeper when
// its adena pays the fare; short of it, or with karma, it stays in the party,
// whispers its leader once, and asks /unstuck once LeaderWait from the
// leader's jump is over, not before.
func TestSpecFollowTakesItsLeadersGatekeeperTrip(t *testing.T) {
	for _, tc := range []struct {
		name  string
		adena int32
		karma int32
		trip  bool
	}{
		{"the fare carried", 5000, 0, true},
		{"short of the fare", 500, 0, false},
		{"karma", 5000, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := followTripper(t, tc.adena, tc.karma, botclient.Command{})
			s.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: botclient.TravelDest}})
			jump := s.now
			wait := botclient.DefaultPersona().Recover.LeaderWait
			frames := s.followPlay(time.Minute, false)
			if f, ok := followFirstOn(frames, followGatekeeper); ok != tc.trip || ok && f.rule != "travel" {
				t.Fatalf("clicked the gatekeeper = %v by rule %q, want %v by rule travel", ok, f.rule, tc.trip)
			}
			if tc.trip {
				return
			}
			var whispers int
			for _, f := range frames {
				if say, ok := f.p.(botwire.ClientSay2); ok {
					whispers++
					if say.Target != leaderName || say.Text != botclient.DefaultPersona().Recover.FeeWhisper || f.rule != "leader" {
						t.Fatalf("whisper %#v by rule %q, want the fee whisper to the leader by rule leader", say, f.rule)
					}
				}
				if _, ok := f.p.(botwire.ClientRequestUserCommand); ok {
					t.Fatalf("/unstuck within a minute of the leader's jump, want the wait")
				}
			}
			if whispers != 1 {
				t.Fatalf("%d whispers, want one", whispers)
			}
			before := s.followPlay(wait-s.now.Sub(jump)-time.Second, false)
			var recalled bool
			for _, f := range before {
				if _, ok := f.p.(botwire.ClientRequestUserCommand); ok {
					t.Fatalf("/unstuck %s after the leader's jump, want none before LeaderWait (%s)", f.at.Sub(jump), wait)
				}
			}
			later := s.followPlay(time.Minute, false)
			for _, f := range later {
				if c, ok := f.p.(botwire.ClientRequestUserCommand); ok && c.ID == unstuck {
					if d := f.at.Sub(jump); d < wait {
						t.Fatalf("/unstuck %s after the leader's jump, want LeaderWait (%s) at least", d, wait)
					}
					recalled = true
				}
				if _, ok := f.p.(botwire.ClientSay2); ok {
					t.Fatalf("a second whisper")
				}
				if _, ok := f.p.(botwire.ClientRequestWithdrawParty); ok {
					t.Fatalf("left the party, want it kept")
				}
			}
			if !recalled {
				t.Fatalf("no /unstuck within a minute of LeaderWait (%s) from the jump", wait)
			}
		})
	}
}

// Features: party, market.
//
// A member of a player's party on its market errand, a click on a sell store
// in town spent, stops the errand when its leader leaves the town: the errand
// shows no more in its status and the market writes no frame while the leader
// is away, as it still does with the leader staying; once the leader is back
// in town, the errand starts again and clicks the store. This is the stay
// filter's doing: the market branch of dropTownErrands never runs (#1465),
// so no row can show it, and none is written for it.
func TestSpecFollowDropsTheMarketVisitWhenTheLeaderLeaves(t *testing.T) {
	marketFrames := func(frames []followFrame) (walks, clicks int) {
		for _, f := range frames {
			if f.rule != "market" {
				continue
			}
			switch p := f.p.(type) {
			case botwire.ClientMoveBackwardToLocation:
				walks++
			case botwire.ClientAction:
				if p.ObjectID == marketSeller {
					clicks++
				}
			}
		}
		return walks, clicks
	}
	for _, leaves := range []bool{false, true} {
		name := "the leader stays"
		if leaves {
			name = "the leader leaves"
		}
		t.Run(name, func(t *testing.T) {
			s := marketBot(t, marketConfig(t), leader, marketStore(marketSeller, 300))
			s.joined(botclient.Point{X: 50})
			if _, clicks := marketFrames(s.followPlay(5*time.Second, true)); clicks == 0 {
				t.Fatal("no click on the store before the leader moves, want the visit running")
			}
			if got := s.d.Bot().Status().Errand; got != "market" {
				t.Fatalf("errand %q before the leader moves, want market", got)
			}
			if leaves {
				away := botclient.Point{X: 40000}
				s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: away, Dest: away})
			}
			s.followPlay(3*time.Second, true)
			errand := s.d.Bot().Status().Errand
			walks, clicks := marketFrames(s.followPlay(20*time.Second, true))
			if !leaves {
				if errand != "market" || walks+clicks == 0 {
					t.Fatalf("leader staying: errand %q and %d market frames, want the errand running", errand, walks+clicks)
				}
				return
			}
			if errand != "" || walks+clicks != 0 {
				t.Fatalf("leader gone: errand %q and %d market frames, want none", errand, walks+clicks)
			}
			back := botclient.Point{X: 50}
			s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: back, Dest: back})
			if _, clicks := marketFrames(s.followPlay(40*time.Second, true)); clicks == 0 {
				t.Fatal("leader back in town: no click on the store, want the errand again")
			}
		})
	}
}

// followTown is the town of the recall specs, a gatekeeper far from the
// ground the bot stands on.
var followTown = botclient.Point{X: 90000}

// Features: party.
//
// A member of a player's party out of town whose leader teleported to a town
// recalls after it two seconds later, under rule "leader": it reads its
// Scroll of Escape, else asks /unstuck. In town, or with the leader landing
// in the field, it recalls nothing.
func TestSpecFollowRecallsAfterItsLeader(t *testing.T) {
	const scrollObj int32 = 0x30000010
	for _, tc := range []struct {
		name   string
		scroll bool
		sits   bool
		bot    botclient.Point
		land   botclient.Point
		recall string // "scroll", "unstuck" or ""
	}{
		{"a scroll carried", true, false, followHome, followTown, "scroll"},
		{"a scroll carried, seated", true, true, followHome, followTown, "scroll"},
		{"no scroll", false, false, followHome, followTown, "unstuck"},
		{"the leader lands in the field", true, false, followHome, botclient.Point{X: -2000}, ""},
		{"the bot in town", true, false, botclient.Point{X: followTown.X + 100}, followTown, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Nav, cfg.Travel = botclient.FixtureNav(t), botclient.FixtureTravelMap()
			botclient.MoveGatekeepers(cfg.Travel, followTown)
			s := newSpec(t, cfg)
			self := me(0, 20, 0)
			self.Pos = tc.bot
			burst := []botclient.Event{self, followLeaderAt(tc.bot)}
			if tc.scroll {
				burst = append(burst, itemGained(scrollObj, int32(followScroll), 2))
			}
			s.enter(burst...)
			s.feed(botclient.AskJoinParty{Requester: leaderName})
			s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
			s.feed(joinedBy)
			s.followPlay(20*time.Second, true)
			if tc.sits {
				s.feed(waits(botclient.WaitSitting))
			}
			jump := s.now
			s.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: tc.land}, botclient.DeleteObject{ObjectID: leaderID})
			frames := s.followPlay(10*time.Second, false)
			if tc.sits {
				var stood bool
				for _, f := range frames {
					if use, ok := f.p.(botwire.ClientUseItem); ok && use.ObjectID == scrollObj {
						t.Fatalf("read the scroll %s after the jump while seated, want the stand-up first", f.at.Sub(jump))
					}
					if f.p == botwire.ClientPacket(sitToggle) {
						if f.rule != "leader" {
							t.Fatalf("stand-up written by rule %q, want leader", f.rule)
						}
						stood = true
					}
				}
				if !stood {
					t.Fatal("no stand-up toggle while seated")
				}
				s.feed(waits(botclient.WaitStanding))
				frames = append(frames, s.followPlay(15*time.Second, false)...)
			}
			var got string
			for _, f := range frames {
				switch p := f.p.(type) {
				case botwire.ClientUseItem:
					if p.ObjectID == scrollObj {
						got = "scroll"
					}
				case botwire.ClientRequestUserCommand:
					if p.ID == unstuck {
						got = "unstuck"
					}
				default:
					continue
				}
				if f.rule != "leader" {
					t.Fatalf("frame %#v written by rule %q, want leader", f.p, f.rule)
				}
				if d := f.at.Sub(jump); d < 2*time.Second {
					t.Fatalf("recalled %s after the jump, want two seconds at least", d)
				}
			}
			if got != tc.recall {
				t.Fatalf("recalled by %q, want %q", got, tc.recall)
			}
		})
	}
}

// followLeaderAt is the player leader standing 100 east of where the bot is.
func followLeaderAt(bot botclient.Point) botclient.CharInfo {
	l := leader
	l.Pos = botclient.Point{X: bot.X + 100, Y: bot.Y}
	return l
}

// followAcross is a member of Leader's party at the origin, in the town of the
// gatekeeper at X 2000, carrying adena, whose leader stands out of sight by
// the town at TravelDest, out of its walking reach. The slot holds the bot in
// a bot party, none in a player's. A spot of the bot's level lies by the
// second town, so a bot party's member has a way back from it.
func followAcross(t *testing.T, adena int32, slot botclient.Command, spot bool) *spec {
	t.Helper()
	return followAcrossOf(t, specConfig(), adena, slot, spot)
}

// followAcrossOf is followAcross of cfg, with more in the member's entry burst.
func followAcrossOf(t *testing.T, cfg botclient.BrainConfig, adena int32, slot botclient.Command, spot bool, more ...botclient.Event) *spec {
	t.Helper()
	cfg.Nav = botclient.SplitNav(t) // the town across a wall
	if cfg.Travel == nil {
		cfg.Travel = followGate()
	}
	farm := datapack.Point{X: 100000} // far from both towns
	if spot {
		farm = datapack.Point{X: botclient.TravelDest}
	}
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "farm", Center: farm, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{
		me(0, 20, 0), leader,
		botclient.NPCInfo{ObjectID: followGatekeeper, NPCID: 30006, Pos: botclient.Point{X: 2000}},
		itemGained(0x30000009, int32(followAdena), adena),
	}, more...)...)
	if slot.Kind != 0 {
		s.slot(slot.Kind, slot.Arg)
	} else {
		s.feed(botclient.AskJoinParty{Requester: leaderName})
		s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	}
	s.feed(joinedBy, botclient.DeleteObject{ObjectID: leaderID})
	s.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: botclient.Point{X: botclient.TravelDest + 30}}}})
	return s
}

// Features: party, trip.
//
// A member whose leader stands by another town out of its reach takes the
// gatekeeper there under rule "travel", as its leader's trip: a player's
// party's member with the fare, a bot party's member with the fare and a way
// back from there. A bot party's member short of the fare, or with no way
// back from there, withdraws from its party (rule "command", within seconds);
// a player's party's member short of the fare stays in its party where it
// stands, writes no frame and does not withdraw.
func TestSpecFollowTakesAGatekeeperToItsLeadersTown(t *testing.T) {
	join := botclient.Command{Kind: botclient.CommandJoin, Arg: leaderName}
	for _, tc := range []struct {
		name  string
		adena int32
		slot  botclient.Command
		spot  bool
		trip  bool
		left  bool
	}{
		{"a player's party, the fare carried", 5000, botclient.Command{}, true, true, false},
		{"a player's party, short of the fare", 999, botclient.Command{}, true, false, false},
		{"a bot party, the fare carried", 5000, join, true, true, false},
		{"a bot party, short of the fare", 999, join, true, false, true},
		{"a bot party, no spot to farm by that town", 5000, join, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := followAcross(t, tc.adena, tc.slot, tc.spot)
			start := s.now
			frames := s.followPlay(30*time.Second, false)
			f, clicked := followFirstOn(frames, followGatekeeper)
			if clicked != tc.trip || clicked && f.rule != "travel" {
				t.Fatalf("clicked the gatekeeper = %v by rule %q, want %v by rule travel", clicked, f.rule, tc.trip)
			}
			followWantWithdraw(t, frames, start, tc.left)
			if !tc.trip && !tc.left && followWalks(frames) != 0 {
				t.Fatalf("%d walks, want the member held where it stands", followWalks(frames))
			}
			if left := s.d.Bot().Status().PartyLeft == "left"; left != tc.left {
				t.Fatalf("left the party = %v, want %v", left, tc.left)
			}
		})
	}
}
