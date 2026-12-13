package botclient_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's answers: the prompts of the server and the
// orders of the panel.

// Features: prompts.
//
// The hunter declines every invitation and trade: it plays no party and no
// clan, and has nothing to sell.
func TestSpecHunterDeclinesPrompts(t *testing.T) {
	for _, tt := range []struct {
		name  string
		event botclient.Event
		want  botwire.ClientPacket
	}{
		{"party", botclient.AskJoinParty{Requester: strangerName}, botwire.ClientRequestAnswerJoinParty{}},
		{"party room", botclient.ExAskJoinPartyRoom{Requester: strangerName}, botwire.ClientAnswerJoinPartyRoom{}},
		{"clan", botclient.AskJoinPledge{RequesterID: strangerID, Clan: "Clan"}, botwire.ClientRequestAnswerJoinPledge{}},
		{"trade", botclient.SendTradeRequest{SenderID: strangerID}, botwire.ClientAnswerTradeRequest{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t), botclient.CharInfo{ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 60}})
			s.feed(tt.event)
			s.want(5*time.Second, "prompt", tt.want)
		})
	}
}

// Features: prompts.
//
// A duel challenge is declined too: the hunter takes no duels.
func TestSpecHunterDeclinesADuel(t *testing.T) {
	s := newHunter(t, hunterConfig(t))
	s.feed(botclient.ExDuelAskStart{Requester: strangerName})
	decline := botwire.EncodeRequestDuelAnswerStart(false, false)
	for _, f := range s.played(5 * time.Second) {
		if f.Rule == "duel" && bytes.Equal(f.Frame, decline) {
			return
		}
	}
	t.Fatal("the duel was not declined")
}

// order gives the bot the panel's order, and returns the bot's refusal.
func (s *spec) order(c botclient.Command) error {
	s.t.Helper()
	answer, err := s.d.Bot().Command(c)
	if err != nil {
		return err
	}
	if err := s.d.Mail(s.now); err != nil {
		s.t.Fatal(err)
	}
	select {
	case err := <-answer:
		return err
	default:
		s.t.Fatalf("the order %s was not answered", c)
		return nil
	}
}

// Features: panel orders.
//
// The party's orders are refused: the hunter plays without a party. A leave
// finds none to leave.
func TestSpecHunterRefusesPartyOrders(t *testing.T) {
	for _, tt := range []struct {
		c    botclient.Command
		want error
	}{
		{botclient.Command{Kind: botclient.CommandFollow, Arg: strangerName}, botclient.ErrNoPartyFeature},
		{botclient.Command{Kind: botclient.CommandAssist, Arg: strangerName}, botclient.ErrNoPartyFeature},
		{botclient.Command{Kind: botclient.CommandLead, Arg: strangerName}, botclient.ErrNoPartyFeature},
		{botclient.Command{Kind: botclient.CommandJoin, Arg: strangerName}, botclient.ErrNoPartyFeature},
		{botclient.Command{Kind: botclient.CommandLeave}, botclient.ErrNoParty},
	} {
		t.Run(tt.c.Kind.String(), func(t *testing.T) {
			s := newHunter(t, hunterConfig(t), botclient.CharInfo{ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 60}})
			if err := s.order(tt.c); !errors.Is(err, tt.want) {
				t.Fatalf("order %s = %v, want %v", tt.c, err, tt.want)
			}
		})
	}
}

// Features: panel orders.
//
// A stay stops a move under way, and the hunter then starts none.
func TestSpecHunterStayStops(t *testing.T) {
	s := newHunter(t, hunterConfig(t))
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: 2000}})
	if err := s.order(botclient.Command{Kind: botclient.CommandStay}); err != nil {
		t.Fatal(err)
	}
	rule, p := s.next(5 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "stay" || !ok || move.To != move.Origin {
		t.Fatalf("frame = rule %q %#v, want a move to where it stands by stay", rule, p)
	}
}

// Features: panel orders, combat.
//
// A stayed hunter still fights what hits it.
func TestSpecHunterStayStillFightsBack(t *testing.T) {
	s := newHunter(t, hunterConfig(t), wolf(wolfID, 30))
	if err := s.order(botclient.Command{Kind: botclient.CommandStay}); err != nil {
		t.Fatal(err)
	}
	s.feed(hitBy(wolfID)...)
	s.want(10*time.Second, "attacked", attack(wolfID))
}

// Features: panel orders, spots.
//
// A go to a spot of the hunter's ground walks it there; an unknown spot is
// refused and nothing moves.
func TestSpecHunterGoesToASpot(t *testing.T) {
	for _, tt := range []struct {
		name, spot string
		want       error
	}{
		{name: "a known spot", spot: "near"},
		{name: "an unknown spot", spot: "nowhere", want: botclient.ErrUnknownSpot},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := hunterConfig(t)
			farming4000(&cfg)
			s := newHunter(t, cfg)
			if err := s.order(botclient.Command{Kind: botclient.CommandGo, Arg: tt.spot}); !errors.Is(err, tt.want) {
				t.Fatalf("go %s = %v, want %v", tt.spot, err, tt.want)
			}
			if tt.want != nil {
				return
			}
			// The walk is long: every leg of it is rule spot's, and it ends
			// near the spot.
			for range 50 {
				rule, p := s.next(time.Minute)
				walk, ok := p.(botwire.ClientMoveBackwardToLocation)
				if rule != "spot" || !ok {
					t.Fatalf("frame = rule %q %#v, want a walk of rule spot", rule, p)
				}
				s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(walk.Origin), Dest: botclient.Point(walk.To)})
				if walk.To.X >= 3800 && walk.To.X <= 4200 {
					return
				}
			}
			t.Fatal("the hunter did not reach the spot")
		})
	}
}

// Features: panel orders.
//
// A logout asks the server to log out, once.
func TestSpecHunterLogsOutOnOrder(t *testing.T) {
	s := newHunter(t, hunterConfig(t))
	if err := s.order(botclient.Command{Kind: botclient.CommandLogout}); err != nil {
		t.Fatal(err)
	}
	if got := countFrames[botwire.ClientLogout](s.framesFor(5 * time.Second)); got != 1 {
		t.Fatalf("logouts = %d, want 1", got)
	}
}
