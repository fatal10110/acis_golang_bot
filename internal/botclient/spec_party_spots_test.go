package botclient_test

// The specs of a party's spots: the leader's gather gate at its spot, the
// stranding of a member far from a spot of its level, the carry of a member
// that joined stranded and the way home of one whose party ended
// (docs/parties/spots.md, members.md, rooms.md; D26, D27). Fares and their
// hand-over belong to the trade. The white-box tests of the same code stay
// beside it (party_gather_test.go, party_strand_test.go, party_carry_test.go).

import (
	"bytes"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// psAbelID is the bot member of the leaders of these specs; psTalbotID a
// player their slot does not name.
// psRetryBound is spotRetry: how long a leader may sit on a spot it misfits.
const psRetryBound = time.Minute

const (
	psAbelID   int32 = 0x100000c1
	psTalbotID int32 = 0x100000c2
)

// psAbel and psTalbot are their rows of a party window, at level lvl.
func psAbel(lvl int32) botclient.PartyMember {
	m := plMate(psAbelID, "Abel")
	m.Level = lvl
	return m
}

func psTalbot(lvl int32) botclient.PartyMember {
	m := plMate(psTalbotID, "Talbot")
	m.Level = lvl
	return m
}

// psReport is the party's report of where member id stands.
func psReport(id int32, x int32) botclient.PartyMemberPosition {
	return botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: id, Pos: botclient.Point{X: x}}}}
}

// psConfig is specConfig on the ground of spots: the default persona, which
// leads parties, farming spots on the shared navigation.
func psConfig(t *testing.T, spots ...datapack.Spot) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Spots, cfg.Nav = botclient.NewSpotRegistry(spots, 1), botclient.FixtureNav(t)
	return cfg
}

// psLeaderAtSpot is a level 20 bot leading the party of members under a
// lead order naming Abel, at its spot around x 700, having walked there.
func psLeaderAtSpot(t *testing.T, members ...botclient.PartyMember) *spec {
	t.Helper()
	s := newSpec(t, psConfig(t, spotAt("near", 700, 18, 22)))
	s.enter(me(0, 20, 0))
	s.slot(botclient.CommandLead, "Abel")
	s.feed(plOwn(members...))
	s.walksToSpot(700)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
	s.played(10 * time.Second)
	return s
}

// psFarms is how many of the frames attack or select the wolf by rule farm.
func (fs plFrames) psFarms() int {
	n := 0
	for _, f := range fs {
		if a, ok := f.pkt.(botwire.ClientAction); ok && f.rule == "farm" && a.ObjectID == wolfID {
			n++
		}
	}
	return n
}

// Features: spots, party.
//
// At its spot a leader picks no new farm target while a living bot member is
// farther from it than GatherRange (1200) and no farther than FarAway
// (10000), for at most GatherWait (60 s), and the wait is no idle stretch: it
// does not move on to another spot. A member in range or beyond FarAway, a
// dead one, one not reported yet and a player the order does not name hold
// nothing; a member in sight is measured where it stands, not where it was
// reported.
func TestSpecPartyGatherGate(t *testing.T) {
	abelAt := func(x int32) botclient.CharInfo {
		return botclient.CharInfo{ObjectID: psAbelID, Name: "Abel", Pos: botclient.Point{X: x}, RunSpeed: 100, WalkSpeed: 50, Running: true}
	}
	dead := psAbel(20)
	dead.HP = 0
	for _, tt := range []struct {
		name    string
		members []botclient.PartyMember
		events  []botclient.Event
		holds   bool
	}{
		{name: "a member at 2000 holds it", members: []botclient.PartyMember{psAbel(20)}, events: []botclient.Event{psReport(psAbelID, 2700)}, holds: true},
		{name: "a member at 1000 holds nothing", members: []botclient.PartyMember{psAbel(20)}, events: []botclient.Event{psReport(psAbelID, 1700)}},
		{name: "a member at 12000 holds nothing", members: []botclient.PartyMember{psAbel(20)}, events: []botclient.Event{psReport(psAbelID, 12700)}},
		{name: "a dead member holds nothing", members: []botclient.PartyMember{dead}, events: []botclient.Event{psReport(psAbelID, 2700)}},
		{name: "a member not reported holds nothing", members: []botclient.PartyMember{psAbel(20)}},
		{name: "a stale report at 2000 with the member in sight near holds nothing", members: []botclient.PartyMember{psAbel(20)}, events: []botclient.Event{psReport(psAbelID, 2700), abelAt(1200)}},
		{name: "a member in sight at 2000 holds it", members: []botclient.PartyMember{psAbel(20)}, events: []botclient.Event{abelAt(2700)}, holds: true},
		{name: "a player at 2000 holds nothing", members: []botclient.PartyMember{psAbel(20), psTalbot(20)}, events: []botclient.Event{psReport(psTalbotID, 2700), psReport(psAbelID, 700)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := psLeaderAtSpot(t, tt.members...)
			s.feed(append([]botclient.Event{wolf(wolfID, 800)}, tt.events...)...)
			if !tt.holds {
				if fs := s.plPlay(5 * time.Second); fs.psFarms() == 0 {
					t.Fatalf("no farm frame within 5 s of a member that holds nothing")
				}
				return
			}
			if fs := s.plPlay(55 * time.Second); fs.psFarms() != 0 || fs.byRule("spot") != 0 {
				t.Fatalf("%d farm and %d spot frames within the gather wait, want none", fs.psFarms(), fs.byRule("spot"))
			}
			if fs := s.plPlay(15 * time.Second); fs.psFarms() == 0 {
				t.Fatal("no farm frame once the gather wait is out")
			}
		})
	}
}

// The levels of the stranding specs: a bot of psLow, its leader above it.
const (
	psLow  int32 = 5
	psHigh int32 = 20
)

// psMemberConfig is the configuration of a level psLow bot with a spot of its
// level at x 300 and adena enough only where its fare is: the near town farms
// it (X 4000, a walk of Wander away), the far town of botclient.StrandTravel
// does not, and its gatekeeper back asks back (none for a negative back).
func psMemberConfig(t *testing.T, back int32, tweak ...func(*botclient.BrainConfig)) botclient.BrainConfig {
	t.Helper()
	cfg := psConfig(t, spotAt("home", 300, 3, 6))
	cfg.Travel = botclient.StrandTravel(back)
	cfg.Persona.Spots.MaxTravel, cfg.Persona.Spots.Wander = 2000, 5000
	for _, f := range tweak {
		f(&cfg)
	}
	return cfg
}

// psLeaderRow is the row of the player Leader of level lvl.
func psLeaderRow(lvl int32) botclient.PartyMember {
	m := leaderRow
	m.Level = lvl
	return m
}

// psMemberOf is a bot of psLow carrying adena, at its spot, that joined the
// party of Leader at level lvl, reported at x: a player's party, or a bot
// party under the join order when join is set.
func psMemberOf(t *testing.T, cfg botclient.BrainConfig, adena int32, join bool, lvl int32, reported *int32) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	burst := []botclient.Event{me(0, psLow, 0)}
	if adena > 0 {
		burst = append(burst, itemGained(adenaObj, adenaID, adena))
	}
	s.enter(burst...)
	if join {
		// A member under the join order claims no spot.
		s.slot(botclient.CommandJoin, leaderName)
	} else {
		s.walksToSpot(300)
		s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 300}})
	}
	s.played(10 * time.Second)
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{psLeaderRow(lvl)}})
	if reported != nil {
		s.feed(psReport(leaderID, *reported))
	}
	return s
}

// psWithdrawals are the frames that withdraw the bot from its party.
func (fs plFrames) psWithdrawals() plFrames {
	var out plFrames
	for _, f := range fs {
		if _, ok := f.pkt.(botwire.ClientRequestWithdrawParty); ok {
			out = append(out, f)
		}
	}
	return out
}

// Features: party, spots.
//
// A bot below its leader's level, in a party led where it would be stranded
// (the town nearest the leader has no spot of its level, and its adena does
// not pay the fare back from there), withdraws once. Where the leader stands
// by a town that farms, with the fare in hand, with no level above the bot's,
// with no report yet, or where the bot stands by the same town, it stays.
func TestSpecPartyStrandWithdraws(t *testing.T) {
	far := psStrandX(-1000)
	near, stand := int32(3000), psStrandX(-500)
	for _, tt := range []struct {
		name     string
		adena    int32
		back     int32
		level    int32
		reported *int32
		stand    *int32
		leaves   bool
	}{
		{name: "leader by a town of its level", back: botclient.StrandFare, level: psHigh, reported: &near},
		{name: "fare back carried", adena: botclient.StrandFare, back: botclient.StrandFare, level: psHigh, reported: &far},
		{name: "one short of the fare back", adena: botclient.StrandFare - 1, back: botclient.StrandFare, level: psHigh, reported: &far, leaves: true},
		{name: "no gatekeeper back", adena: 100000, back: -1, level: psHigh, reported: &far, leaves: true},
		{name: "leader not above its level", back: botclient.StrandFare, level: psLow, reported: &far},
		{name: "leader not reported", back: botclient.StrandFare, level: psHigh},
		{name: "the bot by the leader's town", back: -1, level: psHigh, reported: &far, stand: &stand},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := psMemberOf(t, psMemberConfig(t, tt.back), tt.adena, false, tt.level, tt.reported)
			if tt.stand != nil {
				s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: *tt.stand}})
			}
			if !tt.leaves {
				if fs := s.plPlay(10 * time.Second); len(fs.psWithdrawals()) != 0 {
					t.Fatalf("%d withdrawals, want none", len(fs.psWithdrawals()))
				}
				return
			}
			if rule := s.psWithdraws(10 * time.Second); rule != "command" {
				t.Fatalf("the withdrawal is rule %q, want command", rule)
			}
			// The server answers the withdrawal: the party's window is gone.
			s.feed(botclient.PartySmallWindowDeleteAll{})
			if fs := s.plPlay(30 * time.Second); len(fs.psWithdrawals()) != 0 {
				t.Fatalf("%d more withdrawals after the party's window cleared", len(fs.psWithdrawals()))
			}
		})
	}
}

// psWithdraws plays s on until the bot withdraws from its party, within the
// bound, and returns the rule that wrote it.
func (s *spec) psWithdraws(within time.Duration) string {
	s.t.Helper()
	deadline := s.now.Add(within)
	for s.now.Before(deadline) {
		rule, p := s.next(deadline.Sub(s.now))
		if _, ok := p.(botwire.ClientRequestWithdrawParty); ok {
			return rule
		}
	}
	s.t.Fatalf("no withdrawal within %s", within)
	return ""
}

// psStrandX is the x d from the far town of botclient.StrandTravel.
func psStrandX(d int32) int32 { return botclient.StrandTownX + d }

// Features: party, spots.
//
// A bot of a bot party (under the join order) that is stranded where its
// leader leads it clears its order as left, which the organizer reads to drop
// it; one that carries the fare back keeps its order.
func TestSpecPartyStrandBotMemberClearsItsOrder(t *testing.T) {
	far := psStrandX(-1000)
	for _, tt := range []struct {
		name  string
		adena int32
		left  bool
	}{
		{name: "short of the fare", left: true},
		{name: "with the fare", adena: botclient.StrandFare},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := psMemberOf(t, psMemberConfig(t, botclient.StrandFare), tt.adena, true, psHigh, &far)
			fs := s.plPlay(10 * time.Second)
			if n := len(fs.psWithdrawals()); !tt.left && n != 0 {
				t.Fatalf("%d withdrawals of a member that carries the fare, want none", n)
			}
			st := s.d.Bot().Status()
			if got := st.PartyLeft == "left"; got != tt.left || (!tt.left && st.Party != "join "+leaderName) {
				t.Fatalf("party order %q left %q, want left %v", st.Party, st.PartyLeft, tt.left)
			}
		})
	}
}

// Features: party, spots.
//
// A bot that left a party as stranded does not join the leader of it again
// within partyStrandHold (15 minutes): it declines the leader's invitation,
// and answers one past the hold.
func TestSpecPartyStrandHoldsTheLeader(t *testing.T) {
	far := psStrandX(-1000)
	s := psMemberOf(t, psMemberConfig(t, botclient.StrandFare), 0, false, psHigh, &far)
	s.psWithdraws(10 * time.Second)
	s.feed(botclient.PartySmallWindowDeleteAll{})
	s.played(30 * time.Second)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: false})
	s.played(15 * time.Minute)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
}

// psStranded is a level psLow bot with no spot of its level on the map and no
// adena, in a process with claims: it finds none at its first pick and is
// stranded (Status.Stranded) before it joins a party. It joins the party of
// Leader (level psHigh, reported far from every town that farms), a bot
// party's under the join order when join is set.
func psStranded(t *testing.T, claims *botclient.PartyClaims, join bool) *spec {
	t.Helper()
	cfg := psConfig(t, datapack.Spot{Maker: "high", MinLevel: 70, MaxLevel: 75, MaximumNPCs: 3})
	cfg.Travel = botclient.StrandTravel(-1)
	claims.Apply(&cfg)
	s := newSpec(t, cfg)
	s.enter(me(0, psLow, 0))
	s.played(10 * time.Second)
	if join {
		// The organizer hands a stranded bot to a party.
		s.slot(botclient.CommandJoin, leaderName)
	}
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{psLeaderRow(psHigh)}}, psReport(leaderID, botclient.StrandTownX-1000))
	return s
}

// Features: party, spots.
//
// A bot that joins a party stranded (no spot of its level in reach, no trip
// its adena pays) is carried, a bot party's or a player's: the party is its
// way out, so a leader leading it where it has no way back does not take it
// out of the party, and its carrier's process knows it by name. One that joins
// from a spot of its level is no such bot, and leaves.
func TestSpecPartyCarriedJoinsStranded(t *testing.T) {
	for _, join := range []bool{false, true} {
		name := "a player's party"
		if join {
			name = "a bot party"
		}
		t.Run(name, func(t *testing.T) {
			claims := botclient.NewPartyClaims()
			s := psStranded(t, claims, join)
			fs := s.plPlay(30 * time.Second)
			if st := s.d.Bot().Status(); !st.Carried || st.PartyLeft != "" || !claims.Carries([]string{"bot1"}) {
				t.Fatalf("carried %v (claims %v), left %q: want carried and not left", st.Carried, claims.Carries([]string{"bot1"}), st.PartyLeft)
			}
			if n := len(fs.psWithdrawals()); n != 0 {
				t.Fatalf("%d withdrawals of a carried bot, want none", n)
			}
		})
	}
	t.Run("not stranded", func(t *testing.T) {
		claims := botclient.NewPartyClaims()
		far := psStrandX(-1000)
		cfg := psMemberConfig(t, botclient.StrandFare, claims.Apply)
		s := psMemberOf(t, cfg, 0, false, psHigh, &far)
		s.psWithdraws(10 * time.Second)
		if st := s.d.Bot().Status(); st.Carried || claims.Carries([]string{"bot1"}) {
			t.Fatal("a bot that joined from a spot is carried")
		}
	})
}

// Features: party, spots.
//
// A carried bot's carry ends with its party: it stands for partyEndSettle
// (2 s) after the party's windows are gone, which a leader change resets too,
// and is dropped from the process's claims after.
func TestSpecPartyCarriedEndsWithTheParty(t *testing.T) {
	claims := botclient.NewPartyClaims()
	s := psStranded(t, claims, false)
	s.played(5 * time.Second)
	s.feed(botclient.PartySmallWindowDeleteAll{})
	s.played(time.Second)
	if !claims.Carries([]string{"bot1"}) {
		t.Fatal("the carry ended a second after the party's windows were gone")
	}
	s.played(2 * time.Second)
	if claims.Carries([]string{"bot1"}) {
		t.Fatal("the carry stands three seconds after the party's windows were gone")
	}
}

// Features: party, spots.
//
// A leader change (the server resets the party's windows: the DeleteAll, then
// the new window) keeps a carried bot carried.
func TestSpecPartyCarriedLeaderChange(t *testing.T) {
	claims := botclient.NewPartyClaims()
	s := psStranded(t, claims, false)
	s.played(5 * time.Second)
	mate := psTalbot(psHigh)
	s.feed(botclient.PartySmallWindowDeleteAll{})
	s.played(500 * time.Millisecond)
	s.feed(botclient.PartySmallWindowAll{LeaderID: psTalbotID, Members: []botclient.PartyMember{psLeaderRow(psHigh), mate}})
	s.played(5 * time.Second)
	if st := s.d.Bot().Status(); !st.Carried || !claims.Carries([]string{"bot1"}) {
		t.Fatalf("carried %v (claims %v) after the leader changed, want carried", st.Carried, claims.Carries([]string{"bot1"}))
	}
}

// psTripLeader is a level 20 bot with 5000 adena whose only spot of its level
// lies past a wall, near the gatekeeper's destination: it leads Abel's party
// (level 20) under a lead order, or goes solo when members is empty. Its
// window is on the first read, so no invitation goes out.
func psTripLeader(t *testing.T, members ...botclient.PartyMember) *spec {
	t.Helper()
	return psTripLeaderOf(t, func(*botclient.BrainConfig) {}, members...)
}

// psTripLeaderOf is psTripLeader under a configuration tweak.
func psTripLeaderOf(t *testing.T, tweak func(*botclient.BrainConfig), members ...botclient.PartyMember) *spec {
	t.Helper()
	cfg := specConfig()
	tweak(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("low", 1000, 3, 6), spotAt("far", farSpotX, 18, 22)}, 1)
	cfg.Nav, cfg.Travel = botclient.SplitNav(t), botclient.FixtureTravelMap()
	s := newSpec(t, cfg)
	s.enter(me(0, hunterLevel, 0), itemGained(adenaObj, adenaID, 5000))
	if len(members) > 0 {
		s.slot(botclient.CommandLead, "Abel")
		s.feed(plOwn(members...))
	}
	return s
}

// psToKeeperList takes the leader's trip to the gatekeeper's list page.
func (s *spec) psToKeeperList() {
	s.t.Helper()
	s.walksToKeeper()
	s.talksToKeeper()
	s.asksKeeperList()
}

// Features: trip, party, spots.
//
// A leader with no spot in walking reach takes its gatekeeper trip as a solo
// bot does, and holds the link to the destination while a bot member stands
// beyond GatherRange (1200) and within FarAway (10000), at most GatherWait
// (60 s); a member near, past FarAway or none holds nothing.
func TestSpecPartyTripGathersAtTheGatekeeper(t *testing.T) {
	for _, tt := range []struct {
		name    string
		members []botclient.PartyMember
		at      int32
		holds   bool
	}{
		{name: "a member near: the link at once", members: []botclient.PartyMember{psAbel(20)}, at: 1500},
		{name: "a member behind: waits for it", members: []botclient.PartyMember{psAbel(20)}, at: -2000, holds: true},
		{name: "a member past FarAway: the link at once", members: []botclient.PartyMember{psAbel(20)}, at: -12000},
		{name: "solo: the link at once"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := psTripLeader(t, tt.members...)
			if len(tt.members) > 0 {
				s.feed(psReport(psAbelID, tt.at))
			}
			s.psToKeeperList()
			s.feed(botclient.NpcHtmlMessage{ObjectID: keeperID, HTML: botclient.GatekeeperList(keeperID, teleportTo)})
			link := keeperBypass("teleport " + strconv.Itoa(teleportTo))
			if !tt.holds {
				s.want(5*time.Second, "travel", link)
				return
			}
			if fs := s.plPlay(55 * time.Second); len(fs) != 0 {
				t.Fatalf("%d frames while the member is behind, the first of rule %q: %x", len(fs), fs[0].rule, fs[0].raw)
			}
			s.want(10*time.Second, "travel", link)
		})
	}
}

// psSpotWalks are the frames that walk the bot to a spot, by rule spot.
func (fs plFrames) psSpotWalks() int {
	n := 0
	for _, f := range fs {
		if _, ok := f.pkt.(botwire.ClientMoveBackwardToLocation); ok && f.rule == "spot" {
			n++
		}
	}
	return n
}

// Features: trip, party, spots.
//
// Landed from its gatekeeper trip, a leader hunts nothing and walks to no
// spot while a bot member, reported at the trip's start or not reported yet,
// is farther than GatherRange from it, at most GatherWait; it goes to its spot
// once the member is within GatherRange, and a solo bot at once.
func TestSpecPartyTripRegroupsAtTheLanding(t *testing.T) {
	// The member of a trip's first leg is past FarAway: it holds the link not.
	startedAt := psReport(psAbelID, -12000)
	for _, tt := range []struct {
		name    string
		members []botclient.PartyMember
		report  botclient.Event
		// arrives is when Abel comes in sight near the landing, 0 for never.
		arrives time.Duration
		// hunts is the latest the walk to the spot comes, from the landing.
		hunts time.Duration
		// holds is how long the leader waits at least.
		holds time.Duration
	}{
		{name: "a member at the start: waits it out", members: []botclient.PartyMember{psAbel(20)}, report: startedAt, holds: 55 * time.Second, hunts: 70 * time.Second},
		{name: "a member not reported: waits it out", members: []botclient.PartyMember{psAbel(20)}, holds: 55 * time.Second, hunts: 70 * time.Second},
		{name: "a member lands: hunts", members: []botclient.PartyMember{psAbel(20)}, report: startedAt, arrives: 10 * time.Second, holds: 8 * time.Second, hunts: 25 * time.Second},
		{name: "solo: hunts at once", hunts: 10 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := psTripLeader(t, tt.members...)
			if tt.report != nil {
				s.feed(tt.report)
			}
			s.reachesGatekeeper()
			s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: landingX}})
			s.want(5*time.Second, "", botwire.ClientAppearing{})
			if tt.arrives > 0 {
				if fs := s.plPlay(tt.arrives); fs.psSpotWalks() != 0 {
					t.Fatalf("a walk to the spot %s after landing, before the member came", tt.arrives)
				}
				s.feed(botclient.CharInfo{ObjectID: psAbelID, Name: "Abel", Pos: botclient.Point{X: landingX + 300}, RunSpeed: 100, WalkSpeed: 50, Running: true})
				tt.hunts -= tt.arrives
				tt.holds -= tt.arrives
			}
			if fs := s.plPlay(max(tt.holds, 0)); fs.psSpotWalks() != 0 && tt.arrives == 0 {
				t.Fatalf("a walk to the spot within %s of landing with a member behind", tt.holds)
			}
			if fs := s.plPlay(tt.hunts - max(tt.holds, 0)); fs.psSpotWalks() == 0 {
				t.Fatalf("no walk to the spot within %s of landing", tt.hunts)
			}
		})
	}
}

// Features: party, trip, spots.
//
// A leader of a bot party that carries a stranded member takes its gatekeeper
// trip to a spot of its party's band as a carry trip (Status.CarryTrip, which
// holds its organizer's no-spot timer); a member of another party carried, or
// none, is no carry.
func TestSpecPartyCarryTrip(t *testing.T) {
	for _, tt := range []struct {
		name    string
		carried string
		trip    bool
	}{
		{name: "nobody carried"},
		{name: "its member carried", carried: "Abel", trip: true},
		{name: "another party's member carried", carried: "Zed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewPartyClaims()
			if tt.carried != "" {
				botclient.CarryStranded(claims, tt.carried)
			}
			s := psTripLeaderOf(t, claims.Apply, psAbel(20))
			fs := s.plPlay(15 * time.Second)
			if got := s.d.Bot().Status().CarryTrip; got != tt.trip {
				t.Fatalf("carry trip %v, want %v", got, tt.trip)
			}
			// A carry trip waits for the fare of its carried member (the
			// trade's, #970): only the trip of a party that carries none
			// walks to the gatekeeper at once.
			if !tt.trip && fs.byRule("travel") == 0 {
				t.Fatal("no frame of rule travel: the leader takes no trip")
			}
		})
	}
}

// psLeads is a bot of level lvl leading the party of members under a lead
// order naming Abel, its window on the first read; with no members it leads
// none.
func psLeads(t *testing.T, cfg botclient.BrainConfig, lvl int32, members ...botclient.PartyMember) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(0, lvl, 0))
	if len(members) > 0 {
		s.slot(botclient.CommandLead, "Abel")
		s.feed(plOwn(members...))
	}
	return s
}

// Features: spots, party.
//
// A leader of a bot party claims a spot that fits its bot members' levels:
// Below and AggroAbove against the lowest, Above against the highest, a band
// wider than Below plus Above the spots safe for its lowest. A player in its
// window counts for no level, but for a place at the spot.
func TestSpecPartySpotFitsTheBand(t *testing.T) {
	spots := []datapack.Spot{spotAt("top11", 300, 9, 11), spotAt("top12", 800, 10, 12), spotAt("top13", 1300, 11, 13)}
	for _, tt := range []struct {
		name    string
		level   int32
		members []botclient.PartyMember
		x       int32
		held    int
	}{
		{name: "solo 10: the near one it fits", level: 10, x: 300, held: 1},
		{name: "bots at 10 and 15", level: 10, members: []botclient.PartyMember{psAbel(15)}, x: 800, held: 2},
		{name: "bots at 15 and 10", level: 15, members: []botclient.PartyMember{psAbel(10)}, x: 800, held: 2},
		{name: "bots at 10 and 16: safe for 10", level: 10, members: []botclient.PartyMember{psAbel(16)}, x: 300, held: 2},
		{name: "bots at 16 and 10: safe for 10", level: 16, members: []botclient.PartyMember{psAbel(10)}, x: 300, held: 2},
		{name: "a player at 30 changes nothing", level: 10, members: []botclient.PartyMember{psAbel(15), psTalbot(30)}, x: 800, held: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := psConfig(t, spots...)
			s := psLeads(t, cfg, tt.level, tt.members...)
			s.walksToSpot(tt.x)
			for i, sp := range spots {
				want := 0
				if sp.Center.X == tt.x {
					want = tt.held
				}
				if got := cfg.Spots.Held(i); got != want {
					t.Fatalf("spot %s held %d, want %d", sp.Maker, got, want)
				}
			}
		})
	}
}

// Features: spots, party.
//
// A leader's claim at its spot weighs its window, players included: a window
// add or delete, and the party's end, re-weigh the places it holds in one step,
// and it keeps the spot.
func TestSpecPartySpotWeighsItsWindow(t *testing.T) {
	cfg := psConfig(t, spotAt("home", 300, 18, 22))
	s := psLeads(t, cfg, 20, psAbel(20))
	s.walksToSpot(300)
	beth := psTalbot(20)
	for _, step := range []struct {
		name string
		ev   botclient.Event
		held int
	}{
		{name: "the window as it joined", held: 2},
		{name: "a player added", ev: botclient.PartySmallWindowAdd{LeaderID: selfID, Loot: plByTurn, Member: beth}, held: 3},
		{name: "a player left", ev: botclient.PartySmallWindowDelete{ObjectID: beth.ObjectID, Name: beth.Name}, held: 2},
		{name: "the party ended", ev: botclient.PartySmallWindowDeleteAll{}, held: 1},
	} {
		if step.ev != nil {
			s.feed(step.ev)
		}
		if got := cfg.Spots.Held(0); got != step.held {
			t.Fatalf("%s: %d places held, want %d", step.name, got, step.held)
		}
	}
}

// Features: spots, party.
//
// A leader holding a spot its band no longer fits, as a member's level falls
// below it, looks for a spot that fits and takes its whole party there, after
// spotRetry at most.
func TestSpecPartySpotMisfitMoves(t *testing.T) {
	cfg := psConfig(t, spotAt("s16", 300, 14, 16), spotAt("s13", 800, 11, 13))
	beth := plMate(plBethID, "Beth")
	beth.Level = 14
	s := newSpec(t, cfg)
	s.enter(me(0, 15, 0))
	s.slot(botclient.CommandLead, "Abel Beth")
	s.feed(plOwn(psAbel(14), beth))
	s.walksToSpot(300)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 300}})
	s.played(5 * time.Second)
	if got := cfg.Spots.Held(0); got != 3 {
		t.Fatalf("%d places held at the first spot, want 3", got)
	}
	// Beth falls to 12 (a death penalty, a level lost): the band is 12 to 15.
	beth.Level = 12
	s.feed(botclient.PartySmallWindowUpdate{Member: beth})
	for {
		rule, p := s.next(2 * psRetryBound)
		if move, ok := p.(botwire.ClientMoveBackwardToLocation); ok && rule == "spot" && move.To.X > 600 {
			break
		}
	}
	if h0, h1 := cfg.Spots.Held(0), cfg.Spots.Held(1); h0 != 0 || h1 != 3 {
		t.Fatalf("places held %d and %d, want the party of three moved to the second spot", h0, h1)
	}
}

// Features: spots, party.
//
// A leader whose band fits a spot only beyond its reach (across a wall) falls
// back to a spot of its own level for its whole party, and says at DEBUG that
// no spot of its band was in reach.
func TestSpecPartySpotOwnLevelFallback(t *testing.T) {
	var log bytes.Buffer
	cfg := psConfig(t, spotAt("band", farSpotX, 11, 13), spotAt("own", 800, 14, 16))
	cfg.Nav = botclient.SplitNav(t)
	s := newSpecOf(t, cfg, botclient.LoggingBrain(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	s.enter(me(0, 15, 0))
	s.slot(botclient.CommandLead, "Abel")
	s.feed(plOwn(psAbel(12)))
	s.walksToSpot(800)
	if h0, h1 := cfg.Spots.Held(0), cfg.Spots.Held(1); h0 != 0 || h1 != 2 {
		t.Fatalf("places held %d and %d, want the party of two at the spot of its own level", h0, h1)
	}
	if !strings.Contains(log.String(), "party leader: no spot of its band in reach") {
		t.Fatalf("no no-band line logged: %s", log.String())
	}
}

// psInParty is a level 20 bot with adena and no spot in walking reach, the
// gatekeeper one trip from its spot (psTripLeader's ground), five seconds into
// the party of Leader, or into the one it leads when leads is set.
func psInParty(t *testing.T, adena int32, leads bool) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("low", 1000, 3, 6), spotAt("far", farSpotX, 18, 22)}, 1)
	cfg.Nav, cfg.Travel = botclient.SplitNav(t), botclient.FixtureTravelMap()
	cfg.Persona.Spots.MaxTravel, cfg.Persona.Spots.Wander = 2000, 3000
	s := newSpec(t, cfg)
	s.enter(me(0, hunterLevel, 0), itemGained(adenaObj, adenaID, adena))
	if leads {
		s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{leaderRow}})
	} else {
		s.feed(joinedBy)
	}
	s.played(5 * time.Second)
	return s
}

// Features: party, trip, spots.
//
// A bot whose party ended with it a member, far from a spot that fits it,
// plans its gatekeeper trip home at once (Status.Errand "travel"), while it
// carries the fare, ahead of the town preparation that would spend it. Short of
// the fare it plans none, one that led the party does not count the party's
// end, and none is planned within partyEndSettle of it.
func TestSpecPartyHeadBackWhenItEnds(t *testing.T) {
	for _, tt := range []struct {
		name  string
		adena int32
		leads bool
		after time.Duration
		trip  bool
	}{
		{name: "the fare in hand", adena: 1000, after: 5 * time.Second, trip: true},
		{name: "one short of the fare", adena: 999, after: 5 * time.Second},
		{name: "it led the party", adena: 1000, leads: true, after: 5 * time.Second},
		{name: "within the settle", adena: 1000, after: 1900 * time.Millisecond},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := psInParty(t, tt.adena, tt.leads)
			s.feed(botclient.PartySmallWindowDeleteAll{})
			s.played(tt.after)
			if got := s.d.Bot().Status().Errand == "travel"; got != tt.trip {
				t.Fatalf("errand %q, want a gatekeeper trip %v", s.d.Bot().Status().Errand, tt.trip)
			}
		})
	}
}

// Features: party, trip, spots.
//
// The party windows' reset on a leader change (DeleteAll, then the new window)
// sends no member home.
func TestSpecPartyHeadBackNotOnLeaderChange(t *testing.T) {
	s := psInParty(t, 1000, false)
	s.feed(botclient.PartySmallWindowDeleteAll{})
	s.played(100 * time.Millisecond)
	s.feed(botclient.PartySmallWindowAll{LeaderID: psTalbotID, Members: []botclient.PartyMember{psLeaderRow(psHigh), psTalbot(psHigh)}})
	s.played(10 * time.Second)
	if st := s.d.Bot().Status(); st.Errand == "travel" {
		t.Fatalf("errand %q after a leader change, want no trip home", st.Errand)
	}
}

// Features: party, trip, spots.
//
// A leader carrying a stranded member that has no trip its adena pays to a
// spot of its party's band, and no safe far walk, takes no carry trip, and
// says why at INFO, once; a repeat of the same reason is said at DEBUG.
func TestSpecPartyCarryNoTripSaysWhy(t *testing.T) {
	const line = "party leader: carrying a stranded member, no carry trip: none its adena pays, no safe far walk"
	var log bytes.Buffer
	claims := botclient.NewPartyClaims()
	botclient.CarryStranded(claims, "Abel")
	cfg := specConfig()
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("low", 1000, 3, 6), spotAt("far", farSpotX, 18, 22)}, 1)
	cfg.Nav, cfg.Travel = botclient.SplitNav(t), botclient.FixtureTravelMap()
	claims.Apply(&cfg)
	s := newSpecOf(t, cfg, botclient.LoggingBrain(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	s.enter(me(0, hunterLevel, 0))
	s.slot(botclient.CommandLead, "Abel")
	s.feed(plOwn(psAbel(20)))
	fs := s.plPlay(3 * time.Minute)
	if n := fs.byRule("travel"); n != 0 {
		t.Fatalf("%d frames of rule travel, want no carry trip with no adena", n)
	}
	if n := strings.Count(log.String(), "level=INFO msg=\""+line); n != 1 {
		t.Fatalf("%d INFO lines %q, want 1: %s", n, line, log.String())
	}
	if n := strings.Count(log.String(), "level=DEBUG msg=\""+line); n == 0 {
		t.Fatalf("no DEBUG repeat of %q: %s", line, log.String())
	}
	if s.d.Bot().Status().CarryTrip {
		t.Fatal("a carry trip is reported with none planned")
	}
}
