package prompts

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

const (
	leader        = "Leader"
	leaderID      = int32(0x20000001)
	selfID        = int32(0x10000001)
	findersKeeper = 0
)

type rig struct {
	w *botclient.World
	p *Prompts
	// persona is the persona the prompts read.
	persona botclient.Persona
	cfg     botclient.BrainConfig
}

func newRig(t *testing.T, mod func(*botclient.Persona)) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	r := &rig{w: w}
	if mod != nil {
		mod(&r.persona)
	}
	r.p = New(w, &r.persona, &r.cfg, slog.New(slog.DiscardHandler))
	return r
}

func joins(yes bool) func(p *botclient.Persona) {
	return func(p *botclient.Persona) {
		p.JoinParty = func(*botclient.World, string, time.Time) bool { return yes }
		p.Features |= 1 << botclient.FeatureParty
	}
}

// is reports whether a is the action of kind k with payload payload and object
// obj.
func is(a botclient.Action, k botclient.ActionKind, payload []byte, obj int32) bool {
	return a.Kind() == k && bytes.Equal(a.Payload(), payload) && a.Object() == obj
}

func TestPartyInvitation(t *testing.T) {
	tests := []struct {
		name       string
		persona    func(*botclient.Persona)
		errand     bool
		strand     bool
		wantAccept bool
	}{
		{"a persona that joins", joins(true), false, false, true},
		{"a persona that does not", joins(false), false, false, false},
		{"no policy", nil, false, false, false},
		{"a persona with no party feature", func(p *botclient.Persona) {
			p.Features = 1 << botclient.FeatureGoal
			p.JoinParty = func(*botclient.World, string, time.Time) bool { return true }
		}, false, false, false},
		{"an errand under way", joins(true), true, false, false},
		{"a leader whose party the bot left as stranding it", joins(true), false, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.persona)
			r.p.SetOnErrand(func() bool { return tt.errand })
			r.p.SetStrandLeft(func(l string, _ time.Time) bool { return tt.strand && l == leader })
			r.w.Apply(botclient.AskJoinParty{Requester: leader, Loot: findersKeeper}, t0)
			a, ok := r.p.Rule(t0.Add(time.Second))
			if !ok || !is(a, botclient.ActAnswerParty, botwire.EncodeRequestAnswerJoinParty(tt.wantAccept), 0) {
				t.Errorf("answer = %v %q %t, want accept %t", a.Kind(), a.Payload(), ok, tt.wantAccept)
			}
		})
	}
}

// TestPartySlotAnswer is the party answer of a slot that names a leader: the
// named leader is accepted ahead of the persona, another leader of this run
// is declined ahead of it, and a workshop joins only a party of finders
// keepers loot.
func TestPartySlotAnswer(t *testing.T) {
	const other = int32(1) // a loot rule other than finders keepers
	slot := botclient.Command{Kind: botclient.CommandJoin, Arg: "Leader"}
	leaders := map[string]bool{"Rival": true}
	workshop := func(p *botclient.Persona) {
		p.Features |= 1 << botclient.FeatureWorkshop
		p.Workshop.TownMax = 1
	}
	tests := []struct {
		name      string
		persona   func(*botclient.Persona)
		travel    *botclient.TravelMap
		requester string
		loot      int32
		want      bool
	}{
		{"the named leader, a persona that refuses", joins(false), nil, "Leader", findersKeeper, true},
		{"another leader of this run, a persona that accepts", joins(true), nil, "Rival", findersKeeper, false},
		{"a stranger is the persona's", joins(true), nil, "Stranger", findersKeeper, true},
		{"a workshop, finders keepers", workshop, &botclient.TravelMap{}, "Leader", findersKeeper, true},
		{"a workshop, another loot", workshop, &botclient.TravelMap{}, "Leader", other, false},
		{"another loot without the workshop", joins(false), nil, "Leader", other, true},
		{"a workshop's persona with no travel map", workshop, nil, "Leader", other, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.persona)
			r.cfg.Travel = tt.travel
			inv := botclient.PartyInvite{Open: true, Requester: tt.requester, Loot: tt.loot, At: t0}
			a := r.p.answerParty(slot, leaders, inv, t0)
			if !is(a, botclient.ActAnswerParty, botwire.EncodeRequestAnswerJoinParty(tt.want), 0) {
				t.Errorf("answer = %v %q, want accept %t", a.Kind(), a.Payload(), tt.want)
			}
		})
	}
}

func TestAnInvitationLapses(t *testing.T) {
	r := newRig(t, joins(true))
	r.w.Apply(botclient.AskJoinParty{Requester: leader}, t0)
	r.w.Apply(botclient.ExAskJoinPartyRoom{Requester: leader}, t0)
	if _, ok := r.p.Rule(t0.Add(botclient.PartyInviteTimeout)); ok {
		t.Error("the rule answered invitations past their timeout")
	}
}

func TestRoomInvitation(t *testing.T) {
	r := newRig(t, joins(true))
	r.w.Apply(botclient.ExAskJoinPartyRoom{Requester: leader}, t0)
	// Off: declined, whatever the persona's join says.
	a, ok := r.p.Rule(t0)
	if !ok || !is(a, botclient.ActRoomAnswer, botwire.EncodeAnswerJoinPartyRoom(false), 0) || a.Yes() {
		t.Errorf("off: %v %q %t, want the decline", a.Kind(), a.Payload(), ok)
	}
	// On: partyrooms' answer is the answer, and it is asked whatever the prompt.
	var asked int
	var own botclient.Action
	own.SetKind(botclient.ActRoomRelist)
	r.p.SetRoom(func(time.Time) (botclient.Action, bool) { asked++; return own, true })
	if a, ok := r.p.Rule(t0); !ok || a.Kind() != botclient.ActRoomRelist || asked != 1 {
		t.Errorf("on: %v %t asked %d, want partyrooms' action", a.Kind(), ok, asked)
	}
}

func TestClanInvitation(t *testing.T) {
	yes := func(*botclient.World, string, string, time.Time) bool { return true }
	tests := []struct {
		name      string
		join      func(*botclient.World, string, string, time.Time) bool
		requester string
		want      bool
	}{
		{"a persona that joins", yes, "Chief", true},
		{"no policy", nil, "Chief", false},
		{"a requester unknown", yes, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.JoinClan = tt.join })
			r.w.Prompts.Clan = botclient.ClanInvite{Open: true, RequesterID: leaderID, Requester: tt.requester, Clan: "Clan", At: t0}
			a, ok := r.p.Rule(t0)
			if !ok || !is(a, botclient.ActAnswerClan, botwire.EncodeRequestAnswerJoinPledge(tt.want), 0) {
				t.Errorf("answer = %v %q %t, want accept %t", a.Kind(), a.Payload(), ok, tt.want)
			}
		})
	}
}

func TestTradeRequest(t *testing.T) {
	r := newRig(t, nil)
	r.w.Apply(botclient.SendTradeRequest{SenderID: leaderID}, t0)
	a, ok := r.p.Rule(t0)
	if !ok || !is(a, botclient.ActAnswerTrade, botwire.EncodeAnswerTradeRequest(false), 0) {
		t.Errorf("off: %v %q %t, want the decline", a.Kind(), a.Payload(), ok)
	}
	var own botclient.Action
	own.SetKind(botclient.ActAnswerTrade)
	own.SetObject(leaderID)
	r.p.SetTrade(func(time.Time) (botclient.Action, bool) { return own, true })
	if a, ok := r.p.Rule(t0); !ok || a.Object() != leaderID {
		t.Errorf("on: object %d %t, want trade's answer", a.Object(), ok)
	}
}

func TestAnOpenTradeHoldsOnlyWithTrade(t *testing.T) {
	r := newRig(t, nil)
	r.w.Apply(botclient.TradeStart{PartnerID: leaderID}, t0)
	if _, ok := r.p.Rule(t0); ok {
		t.Error("an open trade held a bot whose trade feature is off")
	}
	r.p.SetTrade(func(time.Time) (botclient.Action, bool) { return botclient.Action{}, r.w.Trade.Open() })
	if _, ok := r.p.Rule(t0); !ok {
		t.Error("an open trade did not hold the bot with trade on")
	}
}

func TestRestartPrompt(t *testing.T) {
	var restart botclient.Action
	restart.SetKind(botclient.ActRestart)
	for _, tt := range []struct {
		name   string
		answer func(*botclient.World, time.Time) botclient.Action
		want   botclient.ActionKind
	}{
		{"the persona answers", func(*botclient.World, time.Time) botclient.Action { return restart }, botclient.ActRestart},
		{"no answer holds the turn", nil, botclient.ActHold},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Answer = tt.answer })
			r.w.Prompts.Restart.Open = true
			if a, ok := r.p.Rule(t0); !ok || a.Kind() != tt.want {
				t.Errorf("answer = %v %t, want %v", a.Kind(), ok, tt.want)
			}
		})
	}
}

func TestNothingOpenPasses(t *testing.T) {
	r := newRig(t, joins(true))
	if a, ok := r.p.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("answer = %v %t with no prompt open", a.Kind(), ok)
	}
}

func TestPromptsAnswerInTheOrderOfTheRule(t *testing.T) {
	r := newRig(t, joins(true))
	r.w.Apply(botclient.SendTradeRequest{SenderID: leaderID}, t0)
	r.w.Apply(botclient.ExAskJoinPartyRoom{Requester: leader}, t0)
	r.w.Apply(botclient.AskJoinParty{Requester: leader}, t0)
	var order []botclient.ActionKind
	for range 4 {
		a, ok := r.p.Rule(t0)
		if !ok {
			break
		}
		order = append(order, a.Kind())
		r.p.Sent(a)
	}
	want := []botclient.ActionKind{botclient.ActAnswerParty, botclient.ActRoomAnswer, botclient.ActAnswerTrade}
	if len(order) != len(want) {
		t.Fatalf("answered %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("answered %v, want %v", order, want)
		}
	}
}

func TestSentClosesThePromptAnswered(t *testing.T) {
	act := func(k botclient.ActionKind) botclient.Action {
		var a botclient.Action
		a.SetKind(k)
		return a
	}
	setup := func(r *rig) {
		r.w.Prompts.Party = botclient.PartyInvite{Open: true}
		r.w.Prompts.Clan = botclient.ClanInvite{Open: true}
		r.w.Prompts.Room = botclient.RoomInvite{Open: true}
		r.w.Prompts.Trade = botclient.TradeInvite{Open: true}
	}
	r := newRig(t, nil)
	setup(r)
	r.p.Sent(act(botclient.ActAnswerParty))
	r.p.Sent(act(botclient.ActAnswerClan))
	r.p.Sent(act(botclient.ActRoomAnswer))
	r.p.Sent(act(botclient.ActAnswerTrade))
	pr := r.w.Prompts
	if pr.Party.Open || pr.Clan.Open || pr.Room.Open || pr.Trade.Open {
		t.Errorf("prompts left open: %+v", pr)
	}
	// With partyrooms and trade on, their own sent calls close their prompts,
	// after reading them.
	r = newRig(t, nil)
	setup(r)
	r.p.SetRoom(func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false })
	r.p.SetTrade(func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false })
	r.p.Sent(act(botclient.ActRoomAnswer))
	r.p.Sent(act(botclient.ActAnswerTrade))
	r.p.Sent(act(botclient.ActChatReply))
	if pr := r.w.Prompts; !pr.Room.Open || !pr.Trade.Open {
		t.Errorf("the prompts of features that are on were closed: %+v", pr)
	}
}

// TestNilReceivers calls each exported method on a nil receiver: it answers as
// a prompts feature that is off.
func TestNilReceivers(t *testing.T) {
	var p *Prompts
	p.SetOnErrand(func() bool { return true })
	p.SetStrandLeft(nil)
	p.SetRoom(nil)
	p.SetTrade(nil)
	if a, ok := p.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("a nil Prompts matched: %v %t", a.Kind(), ok)
	}
	p.Sent(botclient.Action{})
}
