package botclient_test

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The tables of what an errand under way blocks (docs/composition.md section 1,
// BT4), one a question, a row for an errand in each of its states. The bot
// kept seven hand-kept lists of "is an errand running" (F4), and a row records
// what the bot does: where the answers of two rows or two questions disagree,
// the difference is an owner question on #1092, and the six asked so far are
// answered (2026-12-15), the rows following the answers. A feature's spec set
// adds its errands' rows.

// errandRow is an errand in one of its states.
type errandRow struct {
	name string
	// config is the brain configuration of the errand's history.
	config func(t *testing.T) botclient.BrainConfig
	// reach plays a bot of cfg into the state, leader in sight and in no
	// party with it.
	reach func(t *testing.T, cfg botclient.BrainConfig) *spec
}

// trainerRow is the trainer errand stopped after steps of its history.
func trainerRow(name string, steps int) errandRow {
	return errandRow{
		name:   name,
		config: func(*testing.T) botclient.BrainConfig { return trainerConfig() },
		reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
			t.Helper()
			s := newSpec(t, cfg)
			s.meetsTrainer(leader)
			heal := botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: botclient.SkillHeal, Level: 1}
			play := []func(){
				s.selectsTrainer,
				s.talksToTrainer,
				func() {
					s.feed(trainerPage)
					s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
				},
				func() {
					s.feed(trainerList)
					s.want(10*time.Second, "train", heal) // asks the cost
				},
				func() {
					s.feed(trainerCost)
					heal.Op = opcode.GameClientRequestAcquireSkill
					s.want(10*time.Second, "train", heal) // learns it
				},
			}
			for _, step := range play[:steps] {
				step()
			}
			return s
		},
	}
}

// The trainer's answers of trainerRow's history after its first page.
var (
	trainerList = botclient.AcquireSkillList{Skills: []botclient.AcquirableSkill{{ID: botclient.SkillHeal, Level: 1, Cost: 160}}}
	trainerCost = botclient.AcquireSkillInfo{ID: botclient.SkillHeal, Level: 1, Cost: 160}
)

// supplyRow is a supply trip that takes a gatekeeper, stopped by play.
func supplyRow(name string, play func(s *spec)) errandRow {
	return errandRow{
		name:   name,
		config: supplyConfig,
		reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
			t.Helper()
			s := newSpec(t, cfg)
			// The frames a party room list adds depend on the driver's draws.
			s.skipsUndecoded = true
			s.runsOutOfPotions(leader)
			play(s)
			return s
		},
	}
}

// hunterNoErrand is the hunter with no errand: it plays no party, so it
// declines what the other rows' bots are asked.
var hunterNoErrand = errandRow{
	name:   "hunter: no errand",
	config: hunterConfig,
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		return newHunter(t, cfg, leader)
	},
}

// keeperRow is the hunter's gatekeeper trip to its spot, stopped after steps
// of its history (spec_hunter_trip_test.go).
func keeperRow(name string, steps int) errandRow {
	return errandRow{
		name:   name,
		config: keeperConfig,
		reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
			t.Helper()
			s := newHunter(t, cfg, leader, itemGained(adenaObj, adenaID, 5000))
			for _, step := range []func(){s.walksToKeeper, s.talksToKeeper, s.asksKeeperList, s.asksKeeperTeleport}[:steps] {
				step()
			}
			return s
		},
	}
}

var (
	keeperWalking = keeperRow("gatekeeper trip: walking to it", 1)
	keeperTalking = keeperRow("gatekeeper trip: awaiting its page", 2)
	keeperListing = keeperRow("gatekeeper trip: awaiting its list", 3)
	keeperLeaving = keeperRow("gatekeeper trip: the teleport asked", 4)
)

// The rows: no errand, then each errand in each state a history here reaches.
var (
	noErrand = errandRow{
		name:   "no errand",
		config: func(*testing.T) botclient.BrainConfig { return trainerConfig() },
		reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
			t.Helper()
			s := newSpec(t, cfg)
			s.enter(me(botclient.ClassHumanMystic, 15, 200), leader)
			return s
		},
	}
	trainerSelecting = trainerRow("trainer: selecting it", 1)
	trainerTalking   = trainerRow("trainer: awaiting its page", 2)
	trainerListing   = trainerRow("trainer: awaiting the skill list", 3)
	trainerCosting   = trainerRow("trainer: awaiting a skill's cost", 4)
	trainerLearning  = trainerRow("trainer: learning a skill", 5)
	supplyWalking    = supplyRow("supply trip: walking to the gatekeeper", func(s *spec) {
		s.until(time.Minute, botwire.ClientMoveBackwardToLocation{})
	})
	supplyAtGate  = supplyRow("supply trip: at the gatekeeper", (*spec).asksGatekeeperList)
	supplyLeaving = supplyRow("supply trip: the destination asked", func(s *spec) {
		s.asksGatekeeperList()
		s.asksGatekeeperTown()
	})
	storeOpening = errandRow{
		name: "private store: opening",
		config: func(*testing.T) botclient.BrainConfig {
			cfg := specConfig()
			cfg.Persona.Store.Budget, cfg.Persona.Store.MinMarkup, cfg.Persona.Store.MaxMarkup = 1000, 140, 140
			cfg.Travel, cfg.Stores = botclient.SessionStoreTravel(), botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
			return cfg
		},
		reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
			t.Helper()
			s := newSpec(t, cfg)
			s.enter(me(0, 10, 0), leader, botclient.ItemList{Items: botclient.SessionStoreGoods()})
			for range 60 {
				if cfg.Stores.Open() != 0 {
					return s
				}
				s.rulesFor(time.Second)
			}
			t.Fatal("no store opened")
			return nil
		},
	}
)

// volunteering makes a bot that would take both kinds of invitation: a
// support healer that volunteers for party match rooms.
func volunteering(cfg *botclient.BrainConfig) {
	cfg.Persona.Role = botclient.RoleSupport
	cfg.Persona.Rooms.Join = true
	botclient.NewPartyClaims().Apply(cfg)
}

// The three tables below (a, b and c) are one test for each errand, with the
// same rows and expectations: a spec registers on the new brain once each
// feature its tags name exists, so an errand's rows run as soon as its own
// feature does, and not when the last errand's does. Each runs one shared
// function, the table's loop. The tags are what a row proves: the invitation
// rows need prompts, the party and its rooms (the hunter plays neither, so its
// rows decline both and need only prompts), the trade rows need trade (with it
// off every request is declined and a row proves nothing), the status rows
// need status.

// partyInvitationRow is a row of table (a): whether the bot answers a direct
// invitation (party) and an invitation into a party match room (room) with
// yes.
type partyInvitationRow struct {
	row         errandRow
	party, room bool
}

// (a) Does a bot on the errand accept a party invitation? Neither kind: a
// direct invitation, answered by the persona, and an invitation into a party
// match room are both declined on every errand (onErrand). A bot party's named
// leader is no row: its join is accepted ahead of the persona (slotAnswer, D29).
// Owner question 1 on #1092, answered 2026-12-15.
func specErrandPartyInvitation(t *testing.T, rows []partyInvitationRow) {
	for _, tc := range rows {
		t.Run(tc.row.name, func(t *testing.T) {
			reach := func() *spec {
				cfg := tc.row.config(t)
				volunteering(&cfg)
				return tc.row.reach(t, cfg)
			}
			s := reach()
			s.feed(botclient.AskJoinParty{Requester: leaderName})
			got := s.heard(10*time.Second, botwire.ClientRequestAnswerJoinParty{})
			if want := (botwire.ClientRequestAnswerJoinParty{Accept: tc.party}); got != want {
				t.Errorf("party invitation answered %+v, want %+v", got, want)
			}
			s = reach()
			s.feed(botclient.ExAskJoinPartyRoom{Requester: leaderName})
			got = s.heard(20*time.Second, botwire.ClientAnswerJoinPartyRoom{})
			if want := (botwire.ClientAnswerJoinPartyRoom{Accept: tc.room}); got != want {
				t.Errorf("room invitation answered %+v, want %+v", got, want)
			}
		})
	}
}

// Features: kernel, training, prompts, party, partyrooms.
//
// Table (a) for the trainer, and for a bot with no errand, which takes both
// kinds (it holds the trainer's persona).
func TestSpecErrandPartyInvitationTrainer(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{
		{noErrand, true, true},
		{trainerSelecting, false, false},
		{trainerTalking, false, false},
		{trainerListing, false, false},
		{trainerCosting, false, false},
		{trainerLearning, false, false},
	})
}

// Features: kernel, supplytrip, shop, trip, prompts, party, partyrooms.
//
// Table (a) for the supply trip.
func TestSpecErrandPartyInvitationSupply(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{
		{supplyWalking, false, false},
		{supplyAtGate, false, false},
		{supplyLeaving, false, false},
	})
}

// Features: kernel, store, prompts, party, partyrooms.
//
// Table (a) for the private store's opening.
func TestSpecErrandPartyInvitationStore(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{
		{storeOpening, false, false},
	})
}

// Features: kernel, shop, prompts, party, partyrooms.
//
// Table (a) for the shop visit.
func TestSpecErrandPartyInvitationShop(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{
		{shopWalking, false, false},
		{shopSelecting, false, false},
		{shopTalking, false, false},
		{shopAsksSell, false, false},
		{shopSelling, false, false},
		{shopAsksBuy, false, false},
		{shopBuying, false, false},
	})
}

// Features: kernel, trip, spots, prompts.
//
// Table (a) for the hunter, with no errand and on its gatekeeper trip: it plays
// no party and no party room, so it declines what the other rows' bots are
// asked, whatever its errand.
func TestSpecErrandPartyInvitationHunter(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{
		{hunterNoErrand, false, false},
		{keeperWalking, false, false},
		{keeperTalking, false, false},
		{keeperListing, false, false},
		{keeperLeaving, false, false},
	})
}

// tradeRequestRow is a row of table (b): whether the bot accepts a trade
// request.
type tradeRequestRow struct {
	row    errandRow
	accept bool
}

// (b) Does a bot on the errand answer a trade? It declines one on every errand,
// a partner the persona exempts included (onErrand); the hand-over, the fare
// and the crafting give belong to errands themselves and a valuables round's
// agreed partner to its round, which no row here is. Owner question 2 on
// #1092, answered 2026-12-15. An opening store is no row: the server delivers
// no trade request to a bot managing a store or in store mode
// (network/trade.go handleTradeRequest).
func specErrandTradeRequest(t *testing.T, rows []tradeRequestRow) {
	for _, tc := range rows {
		t.Run(tc.row.name, func(t *testing.T) {
			cfg := tc.row.config(t)
			if cfg.Persona.Features != 0 {
				// A set that names its features answers a request only when it names trade
				// (docs/new-brain/trade.md); one that names none plays them all.
				cfg.Persona.Features |= 1 << botclient.FeatureTrade
			}
			cfg.Persona.Trade.Exempt = func(*botclient.World, int32) bool { return true }
			s := tc.row.reach(t, cfg)
			s.feed(botclient.SendTradeRequest{SenderID: leaderID})
			got := s.until(10*time.Second, botwire.ClientAnswerTradeRequest{})
			if want := (botwire.ClientAnswerTradeRequest{Accept: tc.accept}); got != want {
				t.Errorf("trade request answered %+v, want %+v", got, want)
			}
		})
	}
}

// Features: kernel, training, trade.
//
// Table (b) for the trainer, and for a bot with no errand, which accepts.
func TestSpecErrandTradeRequestTrainer(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{
		{noErrand, true},
		{trainerSelecting, false},
		{trainerTalking, false},
		{trainerListing, false},
		{trainerCosting, false},
		{trainerLearning, false},
	})
}

// Features: kernel, supplytrip, shop, trip, trade.
//
// Table (b) for the supply trip.
func TestSpecErrandTradeRequestSupply(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{
		{supplyWalking, false},
		{supplyAtGate, false},
		{supplyLeaving, false},
	})
}

// Features: kernel, shop, trade.
//
// Table (b) for the shop visit.
func TestSpecErrandTradeRequestShop(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{
		{shopWalking, false},
		{shopSelecting, false},
		{shopTalking, false},
		{shopAsksSell, false},
		{shopSelling, false},
		{shopAsksBuy, false},
		{shopBuying, false},
	})
}

// Features: kernel, trip, spots, trade.
//
// Table (b) for the hunter, which accepts with no errand and declines on its
// gatekeeper trip. With trade off every request is declined, so its rows are
// tagged trade.
func TestSpecErrandTradeRequestHunter(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{
		{hunterNoErrand, true},
		{keeperWalking, false},
		{keeperTalking, false},
		{keeperListing, false},
		{keeperLeaving, false},
	})
}

// errandStatusRow is a row of table (c): the errand Status().Errand reports.
type errandStatusRow struct {
	row    errandRow
	errand string
}

// (c) Does the status report the errand? The trainer visit, the shop visit, the
// supply trip, the store opening and the gatekeeper trip to a spot are, the
// supply trip's own gatekeeper trip as "supply". Owner questions 3 and 5 on
// #1092, answered 2026-12-15.
func specErrandStatus(t *testing.T, rows []errandStatusRow) {
	for _, tc := range rows {
		t.Run(tc.row.name, func(t *testing.T) {
			s := tc.row.reach(t, tc.row.config(t))
			s.rulesFor(1500 * time.Millisecond) // a status is published once a second
			if got := s.d.Bot().Status().Errand; got != tc.errand {
				t.Errorf("Status().Errand = %q, want %q", got, tc.errand)
			}
		})
	}
}

// Features: kernel, training, status.
//
// Table (c) for the trainer, and for a bot with no errand.
func TestSpecErrandStatusTrainer(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{
		{noErrand, ""},
		{trainerSelecting, "train"},
		{trainerTalking, "train"},
		{trainerListing, "train"},
		{trainerCosting, "train"},
		{trainerLearning, "train"},
	})
}

// Features: kernel, supplytrip, shop, trip, status.
//
// Table (c) for the supply trip.
func TestSpecErrandStatusSupply(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{
		{supplyWalking, "supply"},
		{supplyAtGate, "supply"},
		{supplyLeaving, "supply"},
	})
}

// Features: kernel, store, status.
//
// Table (c) for the private store's opening.
func TestSpecErrandStatusStore(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{
		{storeOpening, "store"},
	})
}

// Features: kernel, shop, status.
//
// Table (c) for the shop visit.
func TestSpecErrandStatusShop(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{
		{shopWalking, "shop"},
		{shopSelecting, "shop"},
		{shopTalking, "shop"},
		{shopAsksSell, "shop"},
		{shopSelling, "shop"},
		{shopAsksBuy, "shop"},
		{shopBuying, "shop"},
	})
}

// Features: kernel, trip, spots, status.
//
// Table (c) for the hunter: no errand, and the gatekeeper trip to its spot,
// which the status shows as "travel".
func TestSpecErrandStatusHunter(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{
		{hunterNoErrand, ""},
		{keeperWalking, "travel"},
		{keeperTalking, "travel"},
		{keeperListing, "travel"},
		{keeperLeaving, "travel"},
	})
}

// Features: kernel, training, shop, supplytrip, party.
//
// The hunter joins no party, so this table and the next hold no row of its.
//
// (d) Does a bot on the errand hold its party in town? A member of a player's
// party, its leader farther off in the same town, walks after the leader
// (rule "follow") only with no errand: the errand's rule keeps the turn, and
// where it yields it, "follow" holds no slot (townErrand). The rows are the
// states in which the bot stands in the town: the supply trip still walking
// to it is not one. The private store is no row here or below: no history
// here has a led member open one.
func TestSpecErrandHoldsInTown(t *testing.T) {
	for _, tc := range []struct {
		row     errandRow
		leader  int32 // where the leader stands on the X axis
		follows bool
	}{
		{noErrand, 600, true},
		{trainerSelecting, 600, false},
		{trainerTalking, 600, false},
		{trainerListing, 600, false},
		{trainerCosting, 600, false},
		{trainerLearning, 600, false},
		{supplyAtGate, 1400, false},
		{supplyLeaving, 1400, false},
		{shopWalking, 600, false},
		{shopSelecting, 600, false},
		{shopTalking, 600, false},
		{shopAsksSell, 600, false},
		{shopSelling, 600, false},
		{shopAsksBuy, 600, false},
		{shopBuying, 600, false},
	} {
		t.Run(tc.row.name, func(t *testing.T) {
			s := tc.row.asMember(t, botclient.Point{X: tc.leader})
			if got := s.rulesFor(4 * time.Second)["follow"] > 0; got != tc.follows {
				t.Errorf("walked after its leader = %v, want %v", got, tc.follows)
			}
		})
	}
}

// Features: kernel, training, shop, supplytrip, party.
//
// (e) Does a bot on the errand drop it when the party calls? A member of a
// player's party whose leader leaves the town drops its trainer visit, its
// shop visit and its supply trip, at once while it walks to or selects the NPC
// and else after the step in flight: a shop visit awaiting a window or an
// answer ends with that wait, called or not, and a supply trip's gatekeeper
// visit likewise, its teleport asked of the gatekeeper being a step that lands
// it in town (TestSpecErrandPartyCallLanding). With the leader staying, every
// row still reports its errand at the same moments. Owner question 4 on #1092,
// answered 2026-12-15.
func TestSpecErrandPartyCall(t *testing.T) {
	const soon = 3 * time.Second
	for _, tc := range []struct {
		row errandRow
		// town is the X of the leader before it leaves; late is a moment the
		// errand with the leader staying still runs at.
		town int32
		late time.Duration
		// errand is Status().Errand with the leader staying; atSoon and atLate
		// after it left.
		errand, atSoon, atLate string
	}{
		{trainerSelecting, 50, soon, "train", "", ""},
		{trainerTalking, 50, 30 * time.Second, "train", "train", ""},
		{trainerListing, 50, 30 * time.Second, "train", "train", ""},
		{trainerCosting, 50, 30 * time.Second, "train", "train", ""},
		{trainerLearning, 50, 30 * time.Second, "train", "train", ""},
		{supplyAtGate, 1950, 30 * time.Second, "supply", "supply", ""},
		{supplyLeaving, 1950, 5 * time.Second, "supply", "supply", "supply"},
		{shopWalking, 50, soon, "shop", "", ""},
		{shopSelecting, 50, soon, "shop", "", ""},
		{shopTalking, 50, 30 * time.Second, "shop", "shop", ""},
		{shopAsksSell, 50, soon, "shop", "shop", "shop"},
		{shopSelling, 50, soon, "shop", "shop", "shop"},
		{shopAsksBuy, 50, soon, "shop", "shop", "shop"},
		{shopBuying, 50, soon, "shop", "shop", "shop"},
	} {
		t.Run(tc.row.name, func(t *testing.T) {
			errand := func(leaves bool) (atSoon, atLate string) {
				s := tc.row.asMember(t, botclient.Point{X: tc.town})
				if leaves {
					away := botclient.Point{X: 40000}
					s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: away, Dest: away})
				}
				s.rulesFor(soon)
				atSoon = s.d.Bot().Status().Errand
				s.rulesFor(tc.late - soon)
				return atSoon, s.d.Bot().Status().Errand
			}
			if atSoon, atLate := errand(false); atSoon != tc.errand || atLate != tc.errand {
				t.Fatalf("leader staying: errand %q then %q, want %q", atSoon, atLate, tc.errand)
			}
			if atSoon, atLate := errand(true); atSoon != tc.atSoon || atLate != tc.atLate {
				t.Errorf("leader gone: errand %q then %q, want %q then %q", atSoon, atLate, tc.atSoon, tc.atLate)
			}
		})
	}
}

// Features: kernel, supplytrip, trip, party.
//
// A member of a player's party whose leader left the town it stands in has
// asked the gatekeeper of its supply trip for the teleport: the call waits for
// the teleport, which lands the bot in town and ends the trip, no trip left
// over.
func TestSpecErrandPartyCallLanding(t *testing.T) {
	s := supplyLeaving.asMember(t, botclient.Point{X: 1950})
	away := botclient.Point{X: 40000}
	s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: away, Dest: away})
	s.rulesFor(3 * time.Second)
	if got := s.d.Bot().Status().Errand; got != "supply" {
		t.Fatalf("leader gone, the teleport asked: errand %q, want %q", got, "supply")
	}
	landed := me(0, 5, 0)
	landed.Pos = botclient.Point{X: botclient.TravelDest}
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: landed.Pos}, landed)
	s.rulesFor(10 * time.Second)
	if got := s.d.Bot().Status().Errand; got != "" {
		t.Errorf("landed in town: errand %q, want none", got)
	}
}

// asMember reaches the row's state with navigation and then puts the bot in
// the party of the leader, who stands at at. The bot declines an invitation on
// an errand (table (a), TestSpecErrandPartyInvitation...): it took this one before the
// errand began, and the party window of joined is what the server sent then.
func (r errandRow) asMember(t *testing.T, at botclient.Point) *spec {
	t.Helper()
	cfg := r.config(t)
	if cfg.Nav == nil {
		cfg.Nav = botclient.FixtureNav(t) // a member walks after its leader
	}
	s := r.reach(t, cfg)
	s.joined(at)
	return s
}

// heard plays s on to the next frame of want's type and fails the spec when
// none comes within the bound. It passes over the frames the suite has no
// decoder for, which some histories of these tables write.
func (s *spec) heard(within time.Duration, want botwire.ClientPacket) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && reflect.TypeOf(p) == reflect.TypeOf(want) {
				return p
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no %T within %s", want, within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// joins puts s in the party of the player leader, who stands at at.
func (s *spec) joins(at botclient.Point) {
	s.t.Helper()
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.until(10*time.Second, botwire.ClientRequestAnswerJoinParty{})
	s.joined(at)
}

// joined is the server's answer to an accepted invitation: the party's window
// and the leader at at.
func (s *spec) joined(at botclient.Point) {
	s.t.Helper()
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}},
		botclient.MoveToLocation{ObjectID: leaderID, Origin: at, Dest: at})
}

// played plays s on for d and returns every frame written, undecoded: some
// histories of these tables write frames the suite has no decoder for.
func (s *spec) played(d time.Duration) []botclient.Sent {
	s.t.Helper()
	sent, err := s.d.PlayUntil(s.now.Add(d))
	if err != nil {
		s.t.Fatalf("play: %v", err)
	}
	s.now = s.now.Add(d)
	sent = append(s.sent, sent...)
	s.sent = nil
	return sent
}

// rulesFor plays s on for d and counts the frames by the rule that wrote them.
func (s *spec) rulesFor(d time.Duration) map[string]int {
	s.t.Helper()
	rules := make(map[string]int)
	for _, f := range s.played(d) {
		rules[f.Rule]++
	}
	return rules
}

// The exclusive states: a duel, a private store and a bot party each stop
// other features. One table a state says what a bot in it still does and no
// longer does, each on the same deeds. A free bot does every deed but where
// its row says otherwise, so a deed a state stops is one the history can show.

// The other player of the deeds, and what they feed.
const (
	strangerID   int32 = 0x10000003
	strangerName       = "Stranger"
	wolfID       int32 = 0x20000001
	potionID     int32 = 0x30000001
	dropID       int32 = 0x30000002
	adenaStackID int32 = 0x30000003
)

// deed is one thing a bot does on a stimulus.
type deed struct {
	name string
	// config changes the brain configuration of stateConfig, nil for none.
	config func(cfg *botclient.BrainConfig)
	// split plays the deed on the split navigation (botclient.SplitNav).
	split bool
	// class and level are the bot's where the deed needs another build than
	// the table's level 15 human mystic, level 0 for that one.
	class, level int32
	// prepare brings a free bot to where the stimulus of done finds it, nil
	// for none. It runs before the state's history, so a state is asked only
	// about the deed and not about what leads up to it.
	prepare func(s *spec)
	// done feeds the stimulus and reports whether the bot did the deed.
	done func(s *spec) bool
	// free is whether a bot in no exclusive state does it.
	free bool
}

// self is the bot of the deed as the server shows it on entering the world.
func (d deed) self() botclient.UserInfo {
	if d.level == 0 {
		return me(botclient.ClassHumanMystic, 15, 200)
	}
	return me(d.class, d.level, 0)
}

// stateConfig is a bot that would do every deed: it has a trainer to visit,
// takes duels and clan invitations, exempts a trade partner and replies to a
// whisper.
func stateConfig(t *testing.T) botclient.BrainConfig {
	cfg := trainerConfig()
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Persona.PvP.Duels = true
	cfg.Persona.JoinClan = func(*botclient.World, string, string, time.Time) bool { return true }
	cfg.Persona.Trade.Exempt = func(*botclient.World, int32) bool { return true }
	cfg.Persona.Chat.Replies = []string{"hi"}
	return cfg
}

// attacked is a monster beside the bot, slower than it, hitting it, the
// bot's HP at hp.
func attacked(hp int32) []botclient.Event {
	wolf := monster(wolfID, 20001, botclient.Point{X: 30})
	wolf.RunSpeed = 50
	return append([]botclient.Event{wolf}, append(hitBy(wolfID), vitals(hp, 100))...)
}

// does plays s on for d and reports whether it wrote a frame match takes.
func (s *spec) does(d time.Duration, match func(rule string, p botwire.ClientPacket) bool) bool {
	s.t.Helper()
	for _, f := range s.played(d) {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && match(f.Rule, p) {
			return true
		}
	}
	return false
}

// says is does of the one frame want.
func (s *spec) says(d time.Duration, want botwire.ClientPacket) bool {
	s.t.Helper()
	return s.does(d, func(_ string, p botwire.ClientPacket) bool { return reflect.DeepEqual(p, want) })
}

// deeds are the rows of the state tables.
var deeds = []deed{
	{name: "takes a party invitation", free: true, done: func(s *spec) bool {
		s.feed(botclient.AskJoinParty{Requester: strangerName})
		return s.says(5*time.Second, botwire.ClientRequestAnswerJoinParty{Accept: true})
	}},
	{name: "takes a party room invitation", free: true, config: volunteering, done: func(s *spec) bool {
		s.feed(botclient.ExAskJoinPartyRoom{Requester: strangerName})
		return s.says(15*time.Second, botwire.ClientAnswerJoinPartyRoom{Accept: true})
	}},
	{name: "takes a clan invitation", free: true, done: func(s *spec) bool {
		s.feed(botclient.AskJoinPledge{RequesterID: strangerID, Clan: "Clan"})
		return s.says(5*time.Second, botwire.ClientRequestAnswerJoinPledge{Accept: true})
	}},
	{name: "takes an exempt partner's trade", free: true, done: func(s *spec) bool {
		s.feed(botclient.SendTradeRequest{SenderID: strangerID})
		return s.says(5*time.Second, botwire.ClientAnswerTradeRequest{Accept: true})
	}},
	{name: "replies to a whisper", free: true, done: func(s *spec) bool {
		s.feed(botclient.CreatureSay{ObjectID: strangerID, Type: botclient.ChatTell, Name: strangerName, Text: "hello"})
		return s.does(30*time.Second, func(_ string, p botwire.ClientPacket) bool {
			_, ok := p.(botwire.ClientSay2)
			return ok
		})
	}},
	{name: "drinks a potion at critical HP", free: true, done: func(s *spec) bool {
		s.feed(append([]botclient.Event{itemGained(potionID, botclient.LesserPotion, 5)}, attacked(10)...)...)
		return s.does(5*time.Second, func(_ string, p botwire.ClientPacket) bool {
			use, ok := p.(botwire.ClientUseItem)
			return ok && use.ObjectID == potionID
		})
	}},
	{name: "runs from its attacker at critical HP", free: true, done: func(s *spec) bool {
		s.feed(attacked(10)...)
		return s.does(5*time.Second, func(rule string, p botwire.ClientPacket) bool {
			_, moves := p.(botwire.ClientMoveBackwardToLocation)
			return rule == "critical" && moves
		})
	}},
	{name: "fights the monster that hits it", free: true, done: func(s *spec) bool {
		s.feed(attacked(100)...)
		return s.says(5*time.Second, botwire.ClientAction{ObjectID: wolfID})
	}},
	{name: "sits down to rest", free: true, done: func(s *spec) bool {
		s.feed(vitals(10, 100))
		return s.says(10*time.Second, sitToggle)
	}},
	{name: "picks up a monster's drop", free: true, done: func(s *spec) bool {
		// The drop of a monster that hit the bot and died.
		s.feed(append(attacked(100), botclient.Die{ObjectID: wolfID}, botclient.AutoAttackStop{ObjectID: selfID})...)
		s.feed(botclient.DropItem{DropperID: wolfID, Item: botclient.GroundItem{ObjectID: dropID, TemplateID: 57, Pos: botclient.Point{X: 20}, Stackable: true, Count: 100}})
		return s.does(10*time.Second, func(_ string, p botwire.ClientPacket) bool {
			c, ok := p.(botwire.ClientAction)
			return ok && c.ObjectID == dropID
		})
	}},
	{name: "visits its trainer", free: true, done: func(s *spec) bool {
		s.feed(trainerInSight)
		return s.says(10*time.Second, botwire.ClientAction{ObjectID: trainerID})
	}},
	{name: "visits its trainer, the leader out of town", free: true, done: func(s *spec) bool {
		away := botclient.Point{X: 40000}
		s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: away, Dest: away}, trainerInSight)
		return s.says(10*time.Second, botwire.ClientAction{ObjectID: trainerID})
	}},
	{name: "visits a merchant in sight", free: true, config: shopping, done: func(s *spec) bool {
		s.feed(itemGained(adenaStackID, adenaItem, 5000), grocerInSight)
		return s.says(10*time.Second, botwire.ClientAction{ObjectID: grocerID})
	}},
	{name: "walks to a spot of its own", free: true, config: farming4000, done: func(s *spec) bool {
		return s.does(time.Minute, func(rule string, p botwire.ClientPacket) bool {
			_, moves := p.(botwire.ClientMoveBackwardToLocation)
			return rule == "spot" && moves
		})
	}},
	// The deeds of the hunter's features.
	{name: "turns its shots on", free: true, done: func(s *spec) bool {
		sword := botclient.Item{ObjectID: swordObj, TemplateID: swordTpl, Count: 1, BodySlot: rightHand, Equipped: true}
		shots := botclient.Item{ObjectID: soulObj, TemplateID: spiritshot, Count: 500, SubCategory: 5}
		s.feed(botclient.ItemList{Items: []botclient.Item{sword, shots}})
		return s.says(5*time.Second, botwire.ClientRequestAutoSoulShot{TemplateID: spiritshot, Enable: true})
	}},
	{name: "buffs itself", free: true, config: selfShield, done: func(s *spec) bool {
		s.feed(knows(soulShield))
		return s.does(10*time.Second, func(rule string, _ botwire.ClientPacket) bool { return rule == "rebuff" })
	}},
	{name: "heals itself in a fight", free: true, done: func(s *spec) bool {
		s.feed(append([]botclient.Event{knows(botclient.SkillHeal)}, attacked(50)...)...)
		return s.does(5*time.Second, func(rule string, _ botwire.ClientPacket) bool { return rule == "heal" })
	}},
	{name: "summons a servitor", free: true, config: summoning, done: func(s *spec) bool {
		s.feed(knows(summonKat))
		return s.says(5*time.Second, castOf(summonKat))
	}},
	{name: "drops a stack too heavy to move with", free: true, config: weighing, done: func(s *spec) bool {
		s.feed(botclient.StatusUpdate{ObjectID: selfID, Set: botwire.StatusLoad | botwire.StatusMaxLoad, Load: 1000, MaxLoad: 1000},
			itemGained(heavyObj, heavyTpl, 5))
		return s.says(5*time.Second, botwire.ClientRequestDropItem{ObjectID: heavyObj, Count: 5})
	}},
	// No bystander wait (#1604, the new brain's): the leader and the stranger in sight would hold a bot in no
	// party, which is not what the states here end or keep.
	{name: "restarts at once after its death", free: true, config: func(cfg *botclient.BrainConfig) { cfg.Persona.Recover.BystanderWait = 0 }, done: func(s *spec) bool {
		s.feed(botclient.Die{ObjectID: selfID, Restart: botclient.RestartPoints{Village: true}})
		return s.does(5*time.Second, func(_ string, p botwire.ClientPacket) bool {
			_, ok := p.(botwire.ClientRequestRestartPoint)
			return ok
		})
	}},
	{name: "takes a gatekeeper to its spot", free: true, config: byGatekeeper, split: true, done: func(s *spec) bool {
		s.feed(itemGained(adenaStackID, adenaItem, 5000))
		return s.does(30*time.Second, func(rule string, _ botwire.ClientPacket) bool { return rule == "travel" })
	}},
	{
		name: "sweeps the corpse it spoiled", free: true, class: botclient.DwarvenFighterID, level: hunterLevel,
		prepare: spoilsMonster,
		done: func(s *spec) bool {
			s.feed(botclient.Die{ObjectID: wolfID, Sweepable: true}, botclient.AutoAttackStop{ObjectID: selfID})
			return s.says(10*time.Second, castOf(botclient.SkillSweeper))
		},
	},
	{name: "drains a corpse", free: true, class: darkAvenger, level: 40, config: draining, done: func(s *spec) bool {
		s.feed(knows(lifeScavenge), monster(wolfID, wolfNPC, botclient.Point{X: 30}), vitals(50, 100),
			botclient.Die{ObjectID: wolfID})
		if !s.does(5*time.Second, selects("corpse", wolfID)) {
			return false
		}
		s.feed(botclient.MyTargetSelected{ObjectID: wolfID})
		return s.says(5*time.Second, castOf(lifeScavenge))
	}},
	{name: "heals its servitor", free: true, class: warlock, level: 40, config: servitorHealing, done: func(s *spec) bool {
		s.feed(knows(servitorHeal), servitorOut(300))
		return s.says(5*time.Second, castOf(servitorHeal))
	}},
	{name: "sends its servitor onto the servitor's attacker", free: true, class: warlock, level: 40, done: func(s *spec) bool {
		s.feed(servitorOut(1000), wolf(wolfID, 30), botclient.Attack{
			AttackerID: wolfID, Pos: botclient.Point{X: 30},
			Hits: []botclient.AttackHit{{TargetID: servitorID, Damage: 5}},
		})
		if !s.does(5*time.Second, selects("servitor", wolfID)) {
			return false
		}
		s.feed(botclient.MyTargetSelected{ObjectID: wolfID})
		return s.says(5*time.Second, botwire.ClientRequestActionUse{ID: botwire.ActionServitorAttack})
	}},
	{name: "drinks its buff potion", free: true, config: hasting, prepare: arrives, done: func(s *spec) bool {
		s.feed(itemGained(hasteObj, hastePotion, 4))
		return s.says(5*time.Second, botwire.ClientUseItem{ObjectID: hasteObj})
	}},
	{name: "stops its attack on a player whose flag ends", free: true, prepare: attacksFoe, done: func(s *spec) bool {
		s.feed(botclient.RelationChanged{ObjectID: foeID})
		return s.does(3*time.Second, func(rule string, p botwire.ClientPacket) bool {
			_, moves := p.(botwire.ClientMoveBackwardToLocation)
			return rule == "guard" && moves
		})
	}},
	{name: "reads a Scroll: Recovery", free: true, done: func(s *spec) bool {
		s.feed(itemGained(scrollObj, recoveryScrollNG, 2), deathPenalty(1))
		return s.says(5*time.Second, botwire.ClientUseItem{ObjectID: scrollObj})
	}},
	{name: "acts on its goal", free: true, config: waving, done: func(s *spec) bool {
		// A goal acts at every turn: what it wrote before now does not count.
		s.played(0)
		return s.says(5*time.Second, botwire.ClientRequestSocialAction{ID: waveEmote})
	}},
	{name: "drifts while idle", free: true, config: idling, done: func(s *spec) bool {
		// As the goal, and what the drift does is drawn: only its rule counts.
		s.played(0)
		return s.does(30*time.Second, func(rule string, _ botwire.ClientPacket) bool { return rule == "idle" })
	}},
}

// What the deeds of a sweep, a corpse cast, a buff potion, a PvP guard and a
// Scroll: Recovery take: the dark avenger and its drain, the mystic's Magic
// Haste Potion and its skill, a flagged player and the no grade scroll.
const (
	darkAvenger      int32 = 6
	lifeScavenge     int32 = 46
	hastePotion      int32 = 6035
	hasteSkill       int32 = 2169
	hasteObj         int32 = 0x30000060
	foeID            int32 = 0x10000004
	recoveryScrollNG int32 = 8594
)

func draining(cfg *botclient.BrainConfig) {
	botclient.SetCorpseTime(cfg.Travel, wolfNPC, 2*time.Minute)
	botclient.SetSkill(cfg.Travel, lifeScavenge, datapack.Skill{Type: "DRAIN", Target: "CORPSE_MOB", CastRange: 600, MPConsume: 10})
}

func servitorHealing(cfg *botclient.BrainConfig) {
	botclient.SetSkill(cfg.Travel, servitorHeal, datapack.Skill{Type: "HEAL", Target: "SUMMON", CastRange: 600, MPConsume: 10})
}

// hasting gives the bot a spot of its level and the data of its buff potion.
func hasting(cfg *botclient.BrainConfig) {
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("near", 700, 13, 17)}, 1)
	botclient.SetBuffPotions(cfg.Travel,
		map[int32]datapack.EtcItem{hastePotion: {Kind: datapack.EtcPotion, Skills: []datapack.SkillRef{{ID: hasteSkill, Level: 1}}}},
		map[datapack.SkillRef]datapack.Skill{{ID: hasteSkill, Level: 1}: {Effects: []datapack.Effect{{Name: "Buff", StackType: "cast_time_down", StackOrder: 1, Time: 1200}}}})
}

func waving(cfg *botclient.BrainConfig) {
	cfg.Persona.Goal = botclient.GoalEmote(waveEmote)
}

func idling(cfg *botclient.BrainConfig) {
	cfg.Persona.IdleChance = 1
	cfg.Persona.Emotes = []int32{waveEmote}
}

// selects takes the selection of id written by rule.
func selects(rule string, id int32) func(string, botwire.ClientPacket) bool {
	return func(got string, p botwire.ClientPacket) bool {
		a, ok := p.(botwire.ClientAction)
		return got == rule && ok && a.ObjectID == id
	}
}

// spoilsMonster has the dwarf hit by a monster, attack it and spoil it.
func spoilsMonster(s *spec) {
	s.t.Helper()
	s.feed(knows(botclient.SkillSpoil, botclient.SkillSweeper), monster(wolfID, wolfNPC, botclient.Point{X: 30}))
	s.feed(hitBy(wolfID)...)
	s.want(firstSoon, "attacked", botwire.ClientAction{ObjectID: wolfID})
	s.feed(botclient.MyTargetSelected{ObjectID: wolfID})
	s.castWithin(5*time.Second, botclient.SkillSpoil)
	s.feed(answered(botclient.SkillSpoil, wolfID), botclient.SystemMessage{ID: msgSpoilSuccess})
}

// arrives walks the bot to the spot it claims and stops it there.
func arrives(s *spec) {
	s.t.Helper()
	s.walksToSpot(700)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
}

// attacksFoe has a flagged player hit the bot, and the bot attack it: the
// first Action selects the player, the second attacks.
func attacksFoe(s *spec) {
	s.t.Helper()
	s.feed(botclient.CharInfo{ObjectID: foeID, Name: "Foe", Pos: botclient.Point{X: 30}, RunSpeed: 100, Running: true, PvPFlag: 1})
	s.feed(hitsFrom(foeID, 30, 5, 90)...)
	s.want(5*time.Second, "attacked", botwire.ClientAction{ObjectID: foeID})
	s.feed(botclient.MyTargetSelected{ObjectID: foeID})
	s.want(5*time.Second, "attacked", botwire.ClientAction{ObjectID: foeID})
}

// What the deeds of the hunter's features take: a self buff, a summon that
// takes MP alone, the weight of the heavy stack and the ground of the
// gatekeeper trip.
const (
	soulShield int32 = 1040
)

func selfShield(cfg *botclient.BrainConfig) {
	cfg.Persona.Buffs = []botclient.Buff{{Skill: soulShield, Self: true}}
}

func summoning(cfg *botclient.BrainConfig) {
	cfg.Persona.Summons = []int32{summonKat}
	botclient.SetCorpseSummon(cfg.Travel, summonKat)
}

func weighing(cfg *botclient.BrainConfig) {
	botclient.SetWeights(cfg.Travel, map[int32]int32{heavyTpl: 100})
}

// byGatekeeper gives the bot a spot of its level past the split navigation's
// wall, which only a gatekeeper takes it to.
func byGatekeeper(cfg *botclient.BrainConfig) {
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("low", 1000, 3, 6), spotAt("far", farSpotX, 13, 17)}, 1)
}

// shopping puts the grocer and shopConfig's stock on a bot of stateConfig,
// which carries no potion.
func shopping(cfg *botclient.BrainConfig) {
	cfg.Persona.Shop.Restock = []botclient.Restock{{Item: botclient.LesserPotion, Min: 5, Max: 20}}
	botclient.AddShops(cfg.Travel, nil, grocerBuyList)
}

// farming4000 gives the bot a farming spot of its level to take, 4000 away.
func farming4000(cfg *botclient.BrainConfig) {
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "near", Center: datapack.Point{X: 4000}, MinLevel: 13, MaxLevel: 17, MaximumNPCs: 9},
	}, 1)
}

// stateTable plays every deed twice: by a free bot, and by one that history
// brought into the state. stopped names the deeds the state ends; a deed in
// none is one the state cannot meet, and says why.
func stateTable(t *testing.T, history func(s *spec, self botclient.UserInfo), in map[string]bool, none map[string]string) {
	t.Helper()
	for _, d := range deeds {
		t.Run(d.name, func(t *testing.T) {
			if why, ok := none[d.name]; ok {
				t.Logf("no row: %s", why)
				return
			}
			want, ok := in[d.name]
			if !ok {
				t.Fatal("the state's table has no row for this deed")
			}
			for _, state := range []bool{false, true} {
				cfg := stateConfig(t)
				if d.split {
					cfg.Nav = botclient.SplitNav(t)
				}
				if d.config != nil {
					d.config(&cfg)
				}
				s := newSpec(t, cfg)
				s.enter(d.self(), leader,
					botclient.CharInfo{ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 60}})
				if d.prepare != nil {
					d.prepare(s)
				}
				expect := d.free
				if state {
					history(s, d.self())
					expect = want
				}
				if got := d.done(s); got != expect {
					t.Errorf("in the state %v: did it = %v, want %v", state, got, expect)
				}
			}
		})
	}
}

// Features: duels, prompts, trade, chat, combat, rest, loot, training, shop, spots, shots, buffs,
// servitor, death, trip, spoil, corpse, pvp, deathpenalty, goal, idle.
//
// In a duel the bot still answers prompts, drinks its
// potions, heals itself and its servitor and restarts after a death; it runs
// from nothing, fights no monster, sends its servitor onto none and starts
// nothing else.
// The server cancels a duel a monster disturbs (duel/duel.go disturbed), so
// the rows with a monster say what the bot does until ExDuelEnd arrives.
func TestSpecStateDuel(t *testing.T) {
	stateTable(t, func(s *spec, _ botclient.UserInfo) {
		s.feed(botclient.ExDuelAskStart{Requester: strangerName})
		s.answersDuel()
		s.feed(botclient.ExDuelReady{}, botclient.ExDuelStart{})
	}, map[string]bool{
		"takes a party invitation":                        true,
		"takes a party room invitation":                   true,
		"takes a clan invitation":                         true,
		"takes an exempt partner's trade":                 true,
		"replies to a whisper":                            false,
		"drinks a potion at critical HP":                  true,
		"runs from its attacker at critical HP":           false,
		"fights the monster that hits it":                 false,
		"sits down to rest":                               false,
		"picks up a monster's drop":                       false,
		"visits its trainer":                              false,
		"visits its trainer, the leader out of town":      false,
		"visits a merchant in sight":                      false,
		"walks to a spot of its own":                      false,
		"turns its shots on":                              false,
		"buffs itself":                                    false,
		"heals itself in a fight":                         true,
		"summons a servitor":                              false,
		"drops a stack too heavy to move with":            false,
		"restarts at once after its death":                true,
		"takes a gatekeeper to its spot":                  false,
		"drains a corpse":                                 false,
		"heals its servitor":                              true,
		"sends its servitor onto the servitor's attacker": false,
		"drinks its buff potion":                          false,
		"reads a Scroll: Recovery":                        false,
		"acts on its goal":                                false,
		"drifts while idle":                               false,
	}, map[string]string{
		"sweeps the corpse it spoiled":                 noDuelInFight,
		"stops its attack on a player whose flag ends": noDuelInFight,
	})
}

// noDuelInFight is why no duel row follows a fight of the bot's own.
const noDuelInFight = "no duel starts on a bot in a fight: it declines, and the server refuses one (duel/eligibility.go CanDuel)"

// answersDuel plays s on until it accepts the duel asked. The answer is
// compared as bytes: the suite has no decoder for it.
func (s *spec) answersDuel() {
	s.t.Helper()
	want := botwire.EncodeRequestDuelAnswerStart(false, true)
	for _, f := range s.played(5 * time.Second) {
		if f.Rule == "duel" && bytes.Equal(f.Frame, want) {
			return
		}
	}
	s.t.Fatal("the duel was not accepted")
}

// Features: store, prompts, chat, combat, rest, loot, training, shop, spots, shots, buffs,
// servitor, death, trip, spoil, corpse, pvp, deathpenalty, goal, idle.
//
// While the server shows it in its store the bot still answers prompts and
// whispers, and does nothing else. The store is an errand under way, so it
// declines a party invitation as it declines a room invitation (owner
// question 1 on #1092). The history is the server seating the bot
// in a sell store (UserInfo, ChangeWaitType). Attacked, it leaves the store
// and fights: the other deeds are stopped only until the store closes.
func TestSpecStateStore(t *testing.T) {
	inStore := func(s *spec, self botclient.UserInfo) {
		self.StoreType = 1
		s.feed(self, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	}
	t.Run("leaves it when attacked, then fights", func(t *testing.T) {
		s := newSpec(t, stateConfig(t))
		s.enter(me(botclient.ClassHumanMystic, 15, 200))
		inStore(s, me(botclient.ClassHumanMystic, 15, 200))
		s.feed(attacked(100)...)
		quit := botwire.EncodeRequestPrivateStoreQuitSell()
		if !slices.ContainsFunc(s.played(5*time.Second), func(f botclient.Sent) bool { return bytes.Equal(f.Frame, quit) }) {
			t.Fatal("attacked in its store, the bot did not quit it")
		}
		s.feed(me(botclient.ClassHumanMystic, 15, 200))
		if !s.says(5*time.Second, sitToggle) {
			t.Fatal("the bot did not stand up from its closed store")
		}
		s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
		s.feed(hitBy(wolfID)...)
		if !s.says(5*time.Second, botwire.ClientAction{ObjectID: wolfID}) {
			t.Error("the bot did not fight back once it left its store")
		}
	})
	stateTable(t, inStore, map[string]bool{
		"takes a party invitation":                        false,
		"takes a party room invitation":                   false,
		"takes a clan invitation":                         true,
		"replies to a whisper":                            true,
		"drinks a potion at critical HP":                  false,
		"runs from its attacker at critical HP":           false,
		"fights the monster that hits it":                 false,
		"sits down to rest":                               false,
		"picks up a monster's drop":                       false,
		"visits its trainer":                              false,
		"visits its trainer, the leader out of town":      false,
		"visits a merchant in sight":                      false,
		"walks to a spot of its own":                      false,
		"turns its shots on":                              false,
		"buffs itself":                                    false,
		"heals itself in a fight":                         false,
		"summons a servitor":                              false,
		"drops a stack too heavy to move with":            false,
		"restarts at once after its death":                true,
		"takes a gatekeeper to its spot":                  false,
		"drains a corpse":                                 false,
		"heals its servitor":                              false,
		"sends its servitor onto the servitor's attacker": false,
		"drinks its buff potion":                          false,
		"reads a Scroll: Recovery":                        false,
		"acts on its goal":                                false,
		"drifts while idle":                               false,
	}, map[string]string{
		"takes an exempt partner's trade":              "the server delivers no trade request to a bot in store mode (network/trade.go handleTradeRequest)",
		"sweeps the corpse it spoiled":                 "the server opens no store for a player in a fight (privatestore/open.go CanOpen), so no spoil of the bot's is open in one",
		"stops its attack on a player whose flag ends": "the server opens no store for a player in a fight or with a PvP flag (privatestore/open.go CanOpen)",
	})
}

// Features: party, prompts, trade, chat, combat, rest, loot, training, shop, spots, shots, buffs,
// servitor, death, trip, spoil, corpse, pvp, deathpenalty, goal, idle.
//
// A join member of its bot party beside its leader takes no room invitation
// and no spot of its own, by walking or by gatekeeper, and waits for a
// resurrection before it restarts. Having given its spot up it drinks its buff
// potion beside its leader instead (TestSpecBuffPotionMember; owner question 6
// on #1092, answered 2026-12-15), and holding by its leader's side it acts on no
// goal and drifts nowhere. It keeps every other deed. It keeps its trainer
// visit with its leader out of town, which a member of a player's party drops
// (TestSpecErrandPartyCall).
func TestSpecStateBotParty(t *testing.T) {
	stateTable(t, func(s *spec, _ botclient.UserInfo) {
		s.slot(botclient.CommandJoin, leaderName)
		s.joins(leader.Pos)
	}, map[string]bool{
		"takes a party room invitation":                   false,
		"takes a clan invitation":                         true,
		"takes an exempt partner's trade":                 true,
		"replies to a whisper":                            true,
		"drinks a potion at critical HP":                  true,
		"runs from its attacker at critical HP":           true,
		"fights the monster that hits it":                 true,
		"sits down to rest":                               true,
		"picks up a monster's drop":                       true,
		"visits its trainer":                              true,
		"visits its trainer, the leader out of town":      true,
		"visits a merchant in sight":                      true,
		"walks to a spot of its own":                      false,
		"turns its shots on":                              true,
		"buffs itself":                                    true,
		"heals itself in a fight":                         true,
		"summons a servitor":                              true,
		"drops a stack too heavy to move with":            true,
		"restarts at once after its death":                false,
		"takes a gatekeeper to its spot":                  false,
		"sweeps the corpse it spoiled":                    true,
		"drains a corpse":                                 true,
		"heals its servitor":                              true,
		"sends its servitor onto the servitor's attacker": true,
		"drinks its buff potion":                          true,
		"stops its attack on a player whose flag ends":    true,
		"reads a Scroll: Recovery":                        true,
		"acts on its goal":                                false,
		"drifts while idle":                               false,
	}, map[string]string{
		"takes a party invitation": "the server invites no player who is in a party",
	})
}
