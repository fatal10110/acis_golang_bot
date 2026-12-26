package botclient_test

// The specs of how a session starts and ends, and what Run returns for each
// end (docs/composition.md section 1, BT4): the session acts on that error
// (afterSession), so a brain that returns another one for a kick retries a
// login that fights the account's other holder.

import (
	"errors"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	sessionClanID int32 = 77
	// sessionItem is any item template.
	sessionItem int32 = 1
	// sessionSoon bounds a bot's reaction: the reaction delay and the tick
	// are both under it.
	sessionSoon = 5 * time.Second
)

// errSessionWrite is the error of a connection that takes no more frames.
var errSessionWrite = errors.New("write failed")

// sessionSpec is a spec with what the session specs reach besides.
type sessionSpec struct {
	*spec
	// brain is the session's brain, for Run.
	brain botclient.Stepped
	// broken makes every later frame fail to go out.
	broken bool
	// guard is the send guard between the brain and the connection, as
	// Bot.play puts it; swallow makes the frames that reach the connection
	// vanish, so that a flood to the guard (floodGuard) is not written.
	guard   botclient.Sender
	swallow bool
}

type sessionSender struct {
	s   *sessionSpec
	out botclient.Sender
}

func (w sessionSender) Send(p []byte) error {
	if w.s.broken {
		return errSessionWrite
	}
	if w.s.swallow {
		return nil
	}
	return w.out.Send(p)
}

// newSessionSpec is a bot with cfg that has not entered the world.
func newSessionSpec(t *testing.T, cfg botclient.BrainConfig) *sessionSpec {
	t.Helper()
	s := &sessionSpec{}
	s.spec = newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, brain func(botclient.Sender) botclient.Stepped) botclient.Stepped {
		// The session's guard, a full bucket at entry as in Bot.play.
		s.guard = botclient.GuardedSender(sessionSender{s, out}, clock, clock.Now(), nil)
		s.brain = brain(s.guard)
		return s.brain
	})
	return s
}

// login starts a session of a level 10 bot: its own info, then burst.
func (s *sessionSpec) login(burst ...botclient.Event) {
	s.enter(append([]botclient.Event{me(0, 10, 0)}, burst...)...)
}

// run wakes the brain for d more, or until the session ends, and returns the
// frames not yet read.
func (s *sessionSpec) run(d time.Duration) []botclient.Sent {
	s.now = s.now.Add(d)
	// An end is checked by ended.
	sent, _ := s.d.PlayUntil(s.now)
	sent = append(s.sent, sent...)
	s.sent = nil
	return sent
}

// play is run for a session that goes on.
func (s *sessionSpec) play(d time.Duration) []botclient.Sent {
	s.t.Helper()
	sent := s.run(d)
	if over, err := s.d.Ended(); over {
		s.t.Fatalf("the session ended with %v", err)
	}
	return sent
}

// sessionHas reports whether want is one of sent.
func sessionHas(t *testing.T, sent []botclient.Sent, want botwire.ClientPacket) bool {
	t.Helper()
	for _, f := range sent {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			t.Fatal(err)
		}
		if reflect.DeepEqual(p, want) {
			return true
		}
	}
	return false
}

// loggingOut asks for the session's end as a shutdown does, and plays until
// the Logout is out.
func (s *sessionSpec) loggingOut() {
	s.t.Helper()
	s.d.Logout(s.now)
	s.want(sessionSoon, "", botwire.ClientLogout{})
}

// commandedOut queues a GM's logout command from the panel and plays until
// the Logout is out.
func (s *sessionSpec) commandedOut() {
	s.t.Helper()
	if _, err := s.d.Bot().Command(botclient.Command{Kind: botclient.CommandLogout}); err != nil {
		s.t.Fatal(err)
	}
	if err := s.d.Mail(s.now); err != nil {
		s.t.Fatal(err)
	}
	s.want(sessionSoon, "", botwire.ClientLogout{})
}

// ended fails unless Run returned, with want by identity (nil for none).
func (s *sessionSpec) ended(want error) {
	s.t.Helper()
	over, err := s.d.Ended()
	if !over || !errors.Is(err, want) {
		s.t.Fatalf("Ended = %v, %v, want true, %v", over, err, want)
	}
}

// floodGuard sends frames past the guard's stop line, at one instant, as a
// brain that floods would, and does not write them to the connection. The
// guard is then stopped: the next frame the brain sends gets ErrSendLimit.
func (s *sessionSpec) floodGuard() {
	s.t.Helper()
	s.swallow = true
	defer func() { s.swallow = false }()
	var err error
	for range 3 * (botclient.FrameBurst + 2) {
		if err = s.guard.Send([]byte{opcode.GameClientRequestItemList}); err != nil {
			break
		}
	}
	if !errors.Is(err, botclient.ErrSendLimit) {
		s.t.Fatalf("a flood of frames ended with %v, want ErrSendLimit", err)
	}
}

// sessionEnd is one way a session ends.
type sessionEnd struct {
	name string
	// end brings the session to it.
	end func(s *sessionSpec)
	// want is what Run returns, nil for none.
	want error
}

// sessionEnds are the ends of a session: a row of the table each
// (docs/composition.md, BT4).
func sessionEnds() []sessionEnd {
	// The frame that ends a session is fed to the driver itself: feed takes
	// an end for a failure, and ended checks it.
	answered := func(s *sessionSpec) { _ = s.d.Events(s.now, botclient.LeaveWorld{}) }
	unanswered := func(s *sessionSpec) { s.run(botclient.SessionLogoutTimeout + time.Second) }
	return []sessionEnd{
		{"the bot's own logout", func(s *sessionSpec) {
			s.loggingOut()
			answered(s)
		}, nil},
		{"the session told to stop", func(s *sessionSpec) { s.d.End(s.now) }, nil},
		{"a GM's logout command", func(s *sessionSpec) {
			s.commandedOut()
			answered(s)
		}, botclient.ErrCommandedLogout},
		{"ServerClose", func(s *sessionSpec) { _ = s.d.Events(s.now, botclient.ServerClose{}) }, botclient.ErrServerClose},
		{"a LeaveWorld nobody asked for", answered, botclient.ErrLeftWorld},
		{"the reader losing the connection", func(s *sessionSpec) { _ = s.d.Lost(s.now, syscall.ETIMEDOUT) }, botclient.ErrConnLost},
		{"a logout never answered", func(s *sessionSpec) {
			s.loggingOut()
			unanswered(s)
		}, botclient.ErrLogoutTimeout},
		{"a commanded logout never answered", func(s *sessionSpec) {
			s.commandedOut()
			unanswered(s)
		}, botclient.ErrLogoutTimeout},
		{"the send guard's stop", func(s *sessionSpec) {
			s.floodGuard()
			s.d.Logout(s.now)
			s.run(sessionSoon)
		}, botclient.ErrSendLimit},
		{"a frame that does not go out", func(s *sessionSpec) {
			s.broken = true
			s.d.Logout(s.now)
			s.run(sessionSoon)
		}, errSessionWrite},
	}
}

// Features: kernel, orders.
//
// TestSpecSessionEndsWith: what Run returns for each end of a session, which
// is what the session does next: nil ends it cleanly, ErrCommandedLogout
// and ErrSendLimit (the send guard's stop) stop the bot, a ServerClose or a LeaveWorld marks it kicked, a lost
// connection is read for its cause, and any other error counts toward the
// abort limit.
func TestSpecSessionEndsWith(t *testing.T) {
	// The errors the session tells apart.
	named := []error{botclient.ErrCommandedLogout, botclient.ErrServerClose, botclient.ErrLeftWorld, botclient.ErrConnLost, botclient.ErrLogoutTimeout, botclient.ErrSendLimit}
	for _, e := range sessionEnds() {
		t.Run(e.name, func(t *testing.T) {
			s := newSessionSpec(t, specConfig())
			s.login()
			e.end(s)
			s.ended(e.want)
			_, err := s.d.Ended()
			if e.want == nil && err != nil {
				t.Errorf("Run returned %v, want nil", err)
			}
			for _, other := range named {
				if other != e.want && errors.Is(err, other) {
					t.Errorf("Run returned %v, which is %v too", err, other)
				}
			}
		})
	}
}

// Features: kernel.
//
// TestSpecSessionLostCarriesCause: the session reads why the connection was
// lost, so the reader's error stays in the chain.
func TestSpecSessionLostCarriesCause(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login()
	err := s.d.Lost(s.now, syscall.EHOSTUNREACH)
	if !errors.Is(err, botclient.ErrConnLost) || !errors.Is(err, syscall.EHOSTUNREACH) {
		t.Fatalf("Lost = %v, want ErrConnLost wrapping EHOSTUNREACH", err)
	}
}

// sessionHold is something a bot holds that other bots of the process see.
type sessionHold struct {
	name string
	// hold enters the world with a bot that takes it, and returns what
	// reports whether the registry still holds anything of that bot.
	hold func(t *testing.T) (s *sessionSpec, held func() bool)
}

func sessionHolds() []sessionHold {
	return []sessionHold{
		{"a party claim", func(t *testing.T) (*sessionSpec, func() bool) {
			claims := botclient.NewPartyClaims()
			cfg := specConfig()
			claims.Apply(&cfg)
			b := newSessionSpec(t, cfg)
			b.login(leader)
			b.feed(botclient.AskJoinParty{Requester: leaderName, Loot: 1})
			b.want(sessionSoon, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
			return b, func() bool { return claims.Held() != 0 }
		}},
		{"a spot", func(t *testing.T) (*sessionSpec, func() bool) {
			spots := botclient.NewSpotRegistry([]datapack.Spot{
				{Maker: "near", Center: datapack.Point{X: 4000}, MinLevel: 8, MaxLevel: 12, MaximumNPCs: 9},
			}, 1)
			cfg := specConfig()
			cfg.Spots, cfg.Nav = spots, botclient.FixtureNav(t)
			b := newSessionSpec(t, cfg)
			b.login()
			for range 300 {
				if spots.Held(0) != 0 {
					break
				}
				b.play(time.Second)
			}
			return b, func() bool { return spots.Held(0) != 0 }
		}},
		{"a store place", func(t *testing.T) (*sessionSpec, func() bool) {
			stores := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
			cfg := specConfig()
			cfg.Persona.Store.Budget, cfg.Persona.Store.MinMarkup, cfg.Persona.Store.MaxMarkup = 1000, 140, 140
			cfg.Travel, cfg.Stores = botclient.SessionStoreTravel(), stores
			b := newSessionSpec(t, cfg)
			b.login(botclient.ItemList{Items: botclient.SessionStoreGoods()})
			for range 60 {
				if stores.Open() != 0 {
					break
				}
				b.play(time.Second)
			}
			return b, func() bool { return stores.Open() != 0 }
		}},
		{"a market board entry", func(t *testing.T) (*sessionSpec, func() bool) {
			board := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
			cfg := specConfig()
			cfg.Market = board
			b := newSessionSpec(t, cfg)
			b.login()
			board.SessionDemand(selfID, sessionItem)
			return b, func() bool { return board.MarketReport(b.now).Customers != 0 }
		}},
		// The bot's lease and crafter entry are written through the board:
		// the history that leads to them is a crafter's cycle, which is the
		// crafting feature's to spec.
		{"a craft board lease", func(t *testing.T) (*sessionSpec, func() bool) {
			board := botclient.NewCraftBoard()
			cfg := specConfig()
			cfg.CraftBoard = board
			b := newSessionSpec(t, cfg)
			b.login()
			if !board.TakeLease(sessionClanID, selfID, b.now) {
				t.Fatal("lease refused on an empty board")
			}
			return b, func() bool { return board.HoldsLease(sessionClanID, selfID, b.now) }
		}},
		{"a crafter entry", func(t *testing.T) (*sessionSpec, func() bool) {
			board := botclient.NewCraftBoard()
			cfg := specConfig()
			cfg.CraftBoard = board
			b := newSessionSpec(t, cfg)
			b.login()
			board.Publish(sessionClanID, botclient.CrafterEntry{Bot: selfID, Name: "bot1"})
			return b, func() bool { return len(board.Crafters(sessionClanID)) != 0 }
		}},
	}
}

// Features: kernel, prompts, inspect, orders, partyclaim, spots, store, market, crafting.
//
// TestSpecSessionReleasesAtEachEnd: after any end nothing in the process's
// registries is left to the bot, and the inspect still waiting is answered.
func TestSpecSessionReleasesAtEachEnd(t *testing.T) {
	for _, e := range sessionEnds() {
		t.Run(e.name, func(t *testing.T) {
			for _, h := range sessionHolds() {
				t.Run(h.name, func(t *testing.T) {
					b, held := h.hold(t)
					if !held() {
						t.Fatal("nothing held before the end")
					}
					reply, err := b.d.Bot().Inspect(time.Minute)
					if err != nil {
						t.Fatal(err)
					}
					if err := b.d.Mail(b.now); err != nil {
						t.Fatal(err)
					}
					e.end(b)
					b.ended(e.want)
					if held() {
						t.Error("still held after the end")
					}
					select {
					case <-reply:
					default:
						t.Error("the inspect is not answered")
					}
				})
			}
		})
	}
}

// Features: kernel, prompts, inspect, partyclaim, spots, store, market, crafting.
//
// TestSpecSessionRunReleasesBeforeItReturns: Run gives back what the bot
// holds before it returns, so before the session closes the connection. The
// driver runs its own copy of those releases; this is Run's.
func TestSpecSessionRunReleasesBeforeItReturns(t *testing.T) {
	for _, h := range sessionHolds() {
		t.Run(h.name, func(t *testing.T) {
			b, held := h.hold(t)
			if !held() {
				t.Fatal("nothing held before Run")
			}
			reply, err := b.d.Bot().Inspect(time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if err := b.d.Mail(b.now); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			close(done)
			if err := b.brain.Run(done, nil); err != nil {
				t.Fatalf("Run = %v, want nil", err)
			}
			if held() {
				t.Error("still held after Run returned")
			}
			select {
			case <-reply:
			default:
				t.Error("the inspect is not answered")
			}
		})
	}
}

// Features: kernel, prompts, status.
//
// TestSpecSessionEnter: entering sends nothing and shows the bot online; the
// first decision follows within its reaction, on what the burst told: an
// invitation already waiting is answered.
func TestSpecSessionEnter(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login(leader, botclient.AskJoinParty{Requester: leaderName, Loot: 1})
	if len(s.sent) != 0 {
		t.Errorf("entering sent %v", s.sent)
	}
	if st := s.d.Bot().Status(); st.State != botclient.StateOnline {
		t.Errorf("state %v after entering, want online", st.State)
	}
	s.want(sessionSoon, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
}

// Features: death.
//
// TestSpecSessionEnterDead: the first decision is taken on what the burst
// told, so a bot that enters dead restarts.
func TestSpecSessionEnterDead(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login(sessionDie(true))
	s.want(sessionSoon, "dead", sessionRestart)
}

// Features: kernel.
//
// TestSpecSessionLogoutHoldsDecisions: while a Logout waits for its answer
// the bot sends nothing else, a party invitation included.
func TestSpecSessionLogoutHoldsDecisions(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login(leader)
	s.loggingOut()
	s.feed(botclient.AskJoinParty{Requester: leaderName, Loot: 1})
	if sent := s.play(botclient.SessionLogoutTimeout - time.Second); len(sent) != 0 {
		t.Errorf("sent %v while the Logout waits", sent)
	}
}

// Features: kernel, prompts.
//
// TestSpecSessionLogoutRefused: an ActionFailed refuses the Logout: the bot
// plays on, asks again after the retry pause, and ends cleanly on the answer.
func TestSpecSessionLogoutRefused(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login(leader)
	s.loggingOut()
	refused := s.now
	s.feed(botclient.ActionFailed{})
	s.play(botclient.SessionLogoutRefusalGrace + time.Second)
	s.feed(botclient.AskJoinParty{Requester: leaderName, Loot: 1})
	pause := botclient.SessionLogoutRefusalGrace + botclient.SessionLogoutRetry
	sent := s.play(refused.Add(pause - time.Second).Sub(s.now))
	if !sessionHas(t, sent, botwire.ClientRequestAnswerJoinParty{Accept: true}) {
		t.Errorf("the invitation is not answered after the refusal; sent %v", sent)
	}
	if sessionHas(t, sent, botwire.ClientLogout{}) {
		t.Fatalf("Logout again within %s of the refusal", pause-time.Second)
	}
	sent = s.play(refused.Add(pause + time.Second).Sub(s.now))
	if !sessionHas(t, sent, botwire.ClientLogout{}) {
		t.Fatalf("no second Logout within %s of the refusal; sent %v", pause+time.Second, sent)
	}
	_ = s.d.Events(s.now, botclient.LeaveWorld{})
	s.ended(nil)
}

// Features: kernel.
//
// TestSpecSessionLogoutRefusedToTheLimit: a server that refuses every Logout
// does not keep the session: it ends as unanswered at the logout's limit.
func TestSpecSessionLogoutRefusedToTheLimit(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login()
	start := s.now
	s.loggingOut()
	for range 10 {
		if over, _ := s.d.Ended(); over {
			break
		}
		s.feed(botclient.ActionFailed{})
		s.run(botclient.SessionLogoutRefusalGrace + botclient.SessionLogoutRetry + time.Second)
	}
	s.ended(botclient.ErrLogoutTimeout)
	// The loop's last step reaches past the end by at most one retry.
	if took := s.now.Sub(start); took > botclient.SessionLogoutLimit+botclient.SessionLogoutRetry+time.Second {
		t.Errorf("still open %s after the logout was asked, want the limit %s", took, botclient.SessionLogoutLimit)
	}
}

// sessionRestart is the restart a dead bot asks for.
var sessionRestart = botwire.ClientRequestRestartPoint{Kind: botwire.RestartVillage}

// sessionDie is the bot's own death, with or without the village offered.
func sessionDie(village bool) botclient.Die {
	return botclient.Die{ObjectID: selfID, Restart: botclient.RestartPoints{Village: village}}
}

// Features: death.
//
// TestSpecSessionDeathRestarts: a dead bot restarts in the village; a death
// after a revival restarts at once; and while the server leaves a restart
// unanswered the bot asks again only after the retry.
func TestSpecSessionDeathRestarts(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login()
	s.feed(sessionDie(true))
	s.want(sessionSoon, "dead", sessionRestart)
	// Revived and dead again inside the retry: the ask before does not hold
	// this death's back.
	s.feed(botclient.Revive{ObjectID: selfID})
	s.feed(sessionDie(true))
	s.want(sessionSoon, "dead", sessionRestart)
	asked := s.now
	quiet := botclient.SessionRestartRetry - time.Second
	if sessionHas(t, s.play(quiet), sessionRestart) {
		t.Fatalf("restart asked again within %s", quiet)
	}
	if !sessionHas(t, s.play(asked.Add(botclient.SessionRestartRetry+sessionSoon).Sub(s.now)), sessionRestart) {
		t.Fatalf("restart not asked again %s after the last", botclient.SessionRestartRetry+sessionSoon)
	}
}

// Features: death.
//
// TestSpecSessionDeathWithNoVillage: with no village offered the bot waits.
func TestSpecSessionDeathWithNoVillage(t *testing.T) {
	s := newSessionSpec(t, specConfig())
	s.login()
	s.feed(sessionDie(false))
	if sent := s.play(2 * botclient.SessionRestartRetry); len(sent) != 0 {
		t.Errorf("sent %v with no restart offered", sent)
	}
}

// Features: death, party.
//
// TestSpecSessionDeathInPartyWaits: a dead bot in a party waits for a
// resurrection before it restarts.
func TestSpecSessionDeathInPartyWaits(t *testing.T) {
	const wait = time.Minute
	cfg := specConfig()
	cfg.Persona.Recover.ResurrectWait = wait
	s := newSessionSpec(t, cfg)
	s.login(leader, botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: 1, Members: []botclient.PartyMember{leaderRow}})
	died := s.now
	s.feed(sessionDie(true))
	if sessionHas(t, s.play(wait-time.Second), sessionRestart) {
		t.Fatal("restarted before the wait for a resurrection ran out")
	}
	if !sessionHas(t, s.play(died.Add(wait+sessionSoon).Sub(s.now)), sessionRestart) {
		t.Fatalf("no restart %s after the death", wait+sessionSoon)
	}
}

// Features: prompts, trade, death.
//
// TestSpecSessionPrompts: a bot answers each prompt of the server as its
// persona says.
func TestSpecSessionPrompts(t *testing.T) {
	const resurrection int32 = 1510
	offer := botclient.ConfirmDlg{MessageID: resurrection, Name: leaderName, RequesterID: leaderID}
	joinsParty := func(yes bool) func(p *botclient.Persona) {
		return func(p *botclient.Persona) {
			p.JoinParty = func(*botclient.World, string, time.Time) bool { return yes }
		}
	}
	party := botclient.AskJoinParty{Requester: leaderName, Loot: 1}
	clan := botclient.AskJoinPledge{RequesterID: leaderID, Clan: "Clan"}
	trade := botclient.SendTradeRequest{SenderID: leaderID}
	tests := []struct {
		name    string
		persona func(p *botclient.Persona)
		events  []botclient.Event
		rule    string
		want    botwire.ClientPacket
	}{
		{
			"a party invitation accepted", joinsParty(true),
			[]botclient.Event{party},
			"prompt",
			botwire.ClientRequestAnswerJoinParty{Accept: true},
		},
		{
			"a party invitation declined", joinsParty(false),
			[]botclient.Event{party},
			"prompt",
			botwire.ClientRequestAnswerJoinParty{},
		},
		{
			"a room invitation declined", joinsParty(false),
			[]botclient.Event{botclient.ExAskJoinPartyRoom{Requester: leaderName}},
			"prompt",
			botwire.ClientAnswerJoinPartyRoom{},
		},
		{
			"a clan invitation accepted",
			func(p *botclient.Persona) {
				p.JoinClan = func(*botclient.World, string, string, time.Time) bool { return true }
			},
			[]botclient.Event{clan},
			"prompt",
			botwire.ClientRequestAnswerJoinPledge{Accept: true},
		},
		{
			"a clan invitation with no policy declined", nil,
			[]botclient.Event{clan},
			"prompt",
			botwire.ClientRequestAnswerJoinPledge{},
		},
		{
			"a trade with nothing to sell declined", nil,
			[]botclient.Event{trade},
			"prompt",
			botwire.ClientAnswerTradeRequest{},
		},
		{
			"an exempt partner's trade accepted",
			func(p *botclient.Persona) { p.Trade.Exempt = func(*botclient.World, int32) bool { return true } },
			[]botclient.Event{trade},
			"prompt",
			botwire.ClientAnswerTradeRequest{Accept: true},
		},
		{
			"a resurrection accepted",
			func(p *botclient.Persona) { p.Recover.AcceptResurrection = true },
			[]botclient.Event{sessionDie(false), offer},
			"dead",
			botwire.ClientDlgAnswer{MessageID: resurrection, Accept: true, RequesterID: leaderID},
		},
		{
			"a resurrection declined",
			func(p *botclient.Persona) { p.Recover.AcceptResurrection = false },
			[]botclient.Event{sessionDie(false), offer},
			"dead",
			botwire.ClientDlgAnswer{MessageID: resurrection, RequesterID: leaderID},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			if tc.persona != nil {
				tc.persona(&cfg.Persona)
			}
			s := newSessionSpec(t, cfg)
			s.login(leader)
			s.feed(tc.events...)
			s.want(sessionSoon, tc.rule, tc.want)
		})
	}
}
