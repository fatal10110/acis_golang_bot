package valuables

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestLook holds the session's look (docs/valuables/ledger.md "Every session looks first"): it
// starts at an unmarked keeper in reach once the state checks hold, and never while the bot is
// busy, called away or has no keeper to ask.
func TestLook(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{name: "a keeper in reach", want: true},
		{name: "every keeper in reach marked", setup: func(r *rig) { r.wh.MarkNoPrivate(keeperTp); r.wh.MarkNoPrivate(rolfeTp) }},
		{name: "one keeper marked, the other in sight", setup: func(r *rig) {
			r.wh.MarkNoPrivate(keeperTp)
			r.world.Apply(botclient.NPCInfo{ObjectID: keeperID + 1, NPCID: rolfeTp, Pos: Point{X: 500}}, t0)
		}, want: true},
		{name: "keepers out of reach", setup: func(r *rig) { r.persona.Valuables.RoundReach = 100 }},
		{name: "in combat", setup: func(r *rig) { r.world.Self.InCombat = true }},
		{name: "dead", setup: func(r *rig) { r.world.Self.Dead = true }},
		{name: "following a player", setup: func(r *rig) { r.followed = buyerID }},
		{name: "a shop visit under way", setup: func(r *rig) { r.active["shop"] = true }},
		{name: "a market visit under way", setup: func(r *rig) { r.active["market"] = true }},
		{name: "not in a registry town", setup: func(r *rig) {
			r.world.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 90000}, Fast: true}, t0)
		}},
		{name: "the policy disabled", setup: func(r *rig) { r.persona.Valuables.Enabled = false }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, item(swordObj, sword))
			r.keeperAt(300)
			if tt.setup != nil {
				tt.setup(r)
			}
			r.v.Sync(t0)
			a, ok := r.v.Rule(t0)
			if started := r.wh.Running(); started != tt.want || ok != tt.want {
				t.Fatalf("the look runs %v, rule matched %v (%v), want %v", started, ok, a.Kind(), tt.want)
			}
		})
	}
}

// TestGoodsUnitAgreed holds the trade's offer (docs/valuables/trades.md "Trades"): while a round is
// open and the budget has some left, the row of the entry the partner agreed a price for, at its
// agreed price, no more units than the budget buys.
func TestGoodsUnitAgreed(t *testing.T) {
	rows := []botclient.TradeItem{{ObjectID: swordObj, TemplateID: sword, Count: 5}, {ObjectID: wandObj, TemplateID: wand, Count: 1}}
	setup := func(t *testing.T) *rig {
		r := newRig(t, botclient.Item{ObjectID: swordObj, TemplateID: sword, Count: 5}, item(wandObj, wand))
		r.v.Sync(t0)
		r.book.OpenRound(Point{}, t0)
		return r
	}
	t.Run("no round open", func(t *testing.T) {
		r := setup(t)
		r.book.EndRound(at(time.Minute))
		if got := r.v.Goods(buyerID, rows); got != nil {
			t.Errorf("goods %v after the round, want none", got)
		}
	})
	t.Run("the top-scored entry with no word said", func(t *testing.T) {
		r := setup(t)
		got := r.v.Goods(buyerID, rows)
		if len(got) != 1 || got[0].Key() != swordKey() || got[0].Row().ObjectID != swordObj {
			t.Fatalf("goods %v, want the sword's row", got)
		}
		// The budget 400000 buys ceil(400000 / 136000) = 3 of the five.
		if got[0].Row().Count != 3 {
			t.Errorf("units %d, want 3 (the budget's)", got[0].Row().Count)
		}
	})
	t.Run("the entry the partner agreed a price for", func(t *testing.T) {
		r := setup(t)
		wandKey := botclient.NewValuableKey(wand, 0)
		deals := map[botclient.WhisperDeal]botclient.WhisperPrice{
			botclient.NewWhisperDeal(buyerID, wandKey): botclient.NewWhisperPrice(110000, 1, true),
		}
		r.book.Talk().SetDeals(deals)
		got := r.v.Goods(buyerID, rows)
		if len(got) != 1 || got[0].Key() != wandKey {
			t.Fatalf("goods %v, want the wand's row", got)
		}
		if unit := r.v.Unit(buyerID, got[0]); unit != 110000 {
			t.Errorf("unit %d, want the agreed 110000", unit)
		}
		if unit := r.v.Unit(buyerID+1, got[0]); unit != 120000 {
			t.Errorf("another partner's unit %d, want the ask 120000", unit)
		}
		if !r.v.AgreedDeal(buyerID) || r.v.AgreedDeal(buyerID+1) {
			t.Error("AgreedDeal is not the buyer's alone")
		}
	})
	t.Run("the budget spent", func(t *testing.T) {
		r := setup(t)
		r.v.AddSold(400000)
		if got := r.v.Goods(buyerID, rows); got != nil || r.v.Left() != 0 {
			t.Errorf("goods %v, left %d with the budget spent, want none and 0", got, r.v.Left())
		}
	})
}

// TestWhisper holds the responder (docs/valuables/whispers.md): a whisper heard in a round is queued
// for the chat delay, answered with the haggle's reply, and counted once sent.
func TestWhisper(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.v.Sync(t0)
	say := botclient.CreatureSay{ObjectID: buyerID, Name: "Buyer", Text: "Sword of Watershadow 136k"}
	if r.v.Heard(say, t0) {
		t.Fatal("a whisper heard with no round open")
	}
	r.book.OpenRound(Point{}, t0)
	if !r.v.Heard(say, t0) {
		t.Fatal("a whisper heard in a round is not taken")
	}
	if _, ok := r.v.Due(); !ok {
		t.Error("the queued reply brings no decision forward")
	}
	now := at(time.Minute)
	a, ok := r.v.Whisper(now, time.Time{})
	if !ok || a.Kind() != botclient.ActChatReply {
		t.Fatalf("reply %v %v, want a whisper", a.Kind(), ok)
	}
	if want := botwire.EncodeSay2Tell("Buyer", "ok 136k, trade me"); string(a.Payload()) != string(want) {
		t.Errorf("reply payload %q, want the agreement to the ask", a.Payload())
	}
	if !r.v.WhisperSent(now) {
		t.Fatal("the reply is not the responder's")
	}
	d, ok := r.book.Talk().Deals()[botclient.NewWhisperDeal(buyerID, swordKey())]
	if !ok || d.Current() != 136000 || !d.Agreed() || r.book.Talk().Replies() != 1 || r.book.Talk().To()[buyerID] != 1 {
		t.Errorf("deal %+v ok %v, replies %d, to %v; want the agreed ask and one reply to the buyer", d, ok, r.book.Talk().Replies(), r.book.Talk().To())
	}
	if r.v.WhisperSent(now) {
		t.Error("a second WhisperSent counts a reply none was written for")
	}
	if _, ok := r.v.Due(); ok {
		t.Error("the answered reply still brings a decision forward")
	}
	// A canned reply due earlier goes first.
	r.v.Heard(botclient.CreatureSay{ObjectID: buyerID + 1, Name: "Other", Text: "price?"}, now)
	if _, ok := r.v.Whisper(now.Add(time.Hour), now); ok {
		t.Error("the responder's reply went before a canned one due earlier")
	}
	// A name with the bot marker, and a sender past the per-partner cap, get none.
	r.cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	if !r.v.Heard(botclient.CreatureSay{ObjectID: buyerID + 2, Name: "FriendBot", Text: "price?"}, now) {
		t.Error("a marked sender's whisper is not taken (it is left unanswered)")
	}
	r.v.Spend(now.Add(time.Hour))
	if _, ok := r.v.Due(); ok {
		t.Error("a spent wake still brings a decision forward")
	}
}

// TestWhisperAfterRound holds the reply after a round (docs/valuables/whispers.md "After a round"):
// only a whisper naming a held entry or asking a price, until AnswerAfter past the end, and no offer.
func TestWhisperAfterRound(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.v.Sync(t0)
	r.book.OpenRound(Point{}, t0)
	r.book.EndRound(at(time.Minute))
	if r.v.Heard(botclient.CreatureSay{ObjectID: buyerID, Name: "Buyer", Text: "hello"}, at(2*time.Minute)) {
		t.Error("a greeting after the round is taken by the responder")
	}
	if !r.v.Heard(botclient.CreatureSay{ObjectID: buyerID, Name: "Buyer", Text: "how much for the Sword of Watershadow?"}, at(2*time.Minute)) {
		t.Fatal("a price question after the round is not taken")
	}
	a, ok := r.v.Whisper(at(3*time.Minute), time.Time{})
	if want := botwire.EncodeSay2Tell("Buyer", "Sword of Watershadow not now, wts again soon"); !ok || string(a.Payload()) != string(want) {
		t.Errorf("reply %q %v, want the not-now line", a.Payload(), ok)
	}
	if r.v.Heard(botclient.CreatureSay{ObjectID: buyerID, Name: "Buyer", Text: "price?"}, at(time.Minute+r.persona.Valuables.AnswerAfter)) {
		t.Error("a whisper past AnswerAfter is taken")
	}
}

// TestInvite holds the round's trade request (docs/valuables/trades.md "Asking for a trade"): the
// nearest whispered player in reach, once, after the first ad line; sent after the walk; ended by
// the answer.
func TestInvite(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.v.Sync(t0)
	r.book.OpenRound(Point{}, t0)
	r.buyerAt(80)
	round := r.book.Round()
	round.SetAds(1)
	round.SetFirst(t0)
	r.book.Talk().SetTo(map[int32]int{buyerID: 1})
	now := at(10 * time.Second)
	if !r.v.startInvite(now) {
		t.Fatal("no invite for a whispered buyer in reach")
	}
	if iv := round.Invite(); iv.Partner() != buyerID || !round.Asked()[buyerID] {
		t.Fatalf("invite %+v asked %v, want the buyer, marked asked", iv, round.Asked())
	}
	// The walk to the buyer and the request itself are the spec's (TestSpecValuablesInvite): the
	// rig has no navigation to walk on.
	r.v.InviteSent(buyerID+1, now)
	if round.Invite().Sent() != (time.Time{}) {
		t.Fatal("a request sent to another partner is the round's")
	}
	r.v.InviteSent(buyerID, now)
	if round.Invite().Sent() != now {
		t.Fatalf("invite %+v, want the request sent at now", round.Invite())
	}
	if a, ok := r.v.inviteTurn(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("the turn awaiting the answer is %v %v, want a hold", a.Kind(), ok)
	}
	r.v.Answered(botclient.TradeStart{PartnerID: buyerID})
	if round.Invite().Partner() != 0 {
		t.Error("the trade window opening leaves the invite under way")
	}
	if r.v.startInvite(now.Add(time.Minute)) {
		t.Error("the buyer is asked a second time in the round")
	}
	// A refusal ends a request the round's end carried over.
	r.v.round.request = now
	if !r.v.OwnTradeRequest(now.Add(time.Second)) {
		t.Error("a request carried over is not awaiting its answer")
	}
	r.v.Answered(botclient.SystemMessage{ID: 119})
	if r.v.OwnTradeRequest(now.Add(time.Second)) {
		t.Error("a refusal leaves the carried request awaiting")
	}
}

// TestSold holds the budget: a settled valuables trade counts at the price the bot confirmed, an
// unsettled one or a plain trade does not.
func TestSold(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.world.Apply(botclient.TradeStart{PartnerID: buyerID}, t0)
	r.world.Trade.SetValuable(true)
	r.world.Trade.SetSale(150000)
	r.world.Trade.Own = []botclient.TradeItem{{ObjectID: swordObj, Count: 1}}
	r.v.Done(botclient.SendTradeDone{Success: false})
	if r.v.Sold() != 0 {
		t.Fatalf("sold %d after a cancelled trade, want 0", r.v.Sold())
	}
	r.v.Done(botclient.SendTradeDone{Success: true})
	if r.v.Sold() != 150000 || r.v.Left() != 250000 {
		t.Errorf("sold %d, left %d, want 150000 and 250000", r.v.Sold(), r.v.Left())
	}
	if got := r.reg.Collect(t0).ValuablesSold["trade"]; got != 1 {
		t.Errorf("trade sales in the metrics %d, want 1", got)
	}
}

// TestEndStale holds the end of a round an earlier session left open: cut as a cut-off, its entries
// stepped when it said a line, its cap run once the look is done.
func TestEndStale(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.v.Sync(t0)
	r.book.OpenRound(Point{}, t0)
	round := r.book.Round()
	round.SetAds(1)
	round.SetFirst(t0)
	// The next session's brain over the same value of the Bot.
	next := newRig(t, item(swordObj, sword))
	next.book = r.book
	next.v = New(Deps{World: next.world, Persona: next.persona, Cfg: next.cfg, Book: r.book, Warehouse: next.wh, Metrics: next.cfg.Metrics})
	next.v.Wire()
	next.v.Sync(at(time.Hour))
	next.v.EndStale(at(time.Hour))
	if round.Open() {
		t.Error("the stale round is still open")
	}
	e := r.book.Entry(swordKey())
	if e == nil || e.Rounds() != 1 {
		t.Errorf("entry %+v, want one unsold round", e)
	}
	if !r.book.CapDue() {
		t.Error("the cap is not due after a round cut after its first line")
	}
}

// TestErrand holds the errand of the round: under way for this session's keeper visits, walks back and
// closing, not while it only advertises; a town errand that drops nothing.
func TestErrand(t *testing.T) {
	r := newRig(t)
	e := r.v.Errand()
	if e.Name() != "valuables" || !e.Town() || e.Active() || e.Visits() != nil {
		t.Fatalf("errand %q town %v active %v, want valuables, a town errand, idle", e.Name(), e.Town(), e.Active())
	}
	r.v.round.phase = roundDeposit
	if !e.Active() {
		t.Error("the deposit is not an errand under way")
	}
	e.Drop()
	if !e.Active() {
		t.Error("Drop ended the round")
	}
	r.v.round.phase = roundIdle
	r.book.OpenRound(Point{}, t0)
	if e.Active() {
		t.Error("an open round that only advertises is an errand under way")
	}
}
