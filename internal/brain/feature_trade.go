package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/prompts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// The trade's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/trade.md): rule 2's
// trade (the answer to a request and the open trade, which prompts calls through SetTrade),
// rule "handover" in both tables (the customer's part in the play table, the workshop's check
// of its claim in the store table, which never takes the turn), the handler "handover" of the
// server's SendTradeDone and system messages (before the world applies them), the handler
// "handoverArrival" of a supply trip's arrival, and the sent hook of the trade's packets.
//
// The party's fares and crafting hand-over are the party's (peek "party": the trade is above it), set on
// the trade's hooks here (wireFares); the pieces that read the trade's hand-over are closures over it, which
// hand the party the rows it needs.
//
// The trade adds no errand to the kernel's list (the present onErrand has none). It offers
// Hooks to the features above it, which set them from their own wire calls (the party's fares
// from the trade's wire, from party methods once they exist: docs/new-brain/trade.md); nil is
// the feature off, and answers as the present brain does with it off. It sets no hook of a
// package below it.
func init() {
	register(featureEntry{place: "trade", feature: botclient.FeatureTrade, tags: []string{"trade"}, wire: wireTrade})
}

func wireTrade(b *Brain) {
	sh := peek[*shop.Shop](b, "shop")
	var wearsNext, keepsForSet, fallsBack func(it botclient.Item) bool
	if g := peek[*gear.Gear](b, "gear"); g != nil {
		wearsNext, keepsForSet, fallsBack = g.WearsNext, g.KeepsForSet, g.FallsBack
	}
	t := valueOf(b, "trade", func() *trade.Trade {
		return trade.New(trade.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Walker: b.walker(),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics),
			Errand:   func() bool { return b.errandFact().Active },
			Shop:     sh, WearsNext: wearsNext, KeepsForSet: keepsForSet, FallsBack: fallsBack, Rand: b.rng, Log: b.log,
		})
	})
	peek[*prompts.Prompts](b, "prompts").SetTrade(t.Rule)
	wireFares(b, t)
	b.supplyCall("handoverTick", t.HandoverTick)
	b.supplyRule(botclient.FeatureTrade, "handover", rule{run: t.HandoverRule})
	b.supplyStoreRule(botclient.FeatureTrade, "handover", rule{run: t.HandoverStoreRule})
	// The settled trade and the refusal of the customer's request are told before the world
	// applies the event: SendTradeDone clears the trade it counts.
	b.handle("handover", func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.SendTradeDone:
			t.Done(e, now)
		case botclient.SystemMessage:
			t.Message(e, now)
		}
	}, botclient.SendTradeDone{}, botclient.SystemMessage{})
	handleKind(b, "handoverArrival", func(facts.TownArrived, time.Time) { t.Arrived() })
	b.supplySent("tradeSent", []botclient.ActionKind{
		botclient.ActAnswerTrade, botclient.ActTradeAdd, botclient.ActTradeConfirm, botclient.ActTradeCancel, botclient.ActTradeRequest,
	}, t.Sent)
}

// wireFares sets the trade's hooks of the party's fares and crafting hand-over from the party's methods, and
// the party's two hooks from the trade (docs/new-brain/party-fares.md): with the party off none is set, and
// the trade answers as the present brain does with the fares off. The party is below the trade in the layer
// order, so the party cannot read the trade's hand-over (Hand): the closures pass its rows in, and write
// into it what the party posted.
func wireFares(b *Brain, t *trade.Trade) {
	pt := peek[*party.Party](b, "party")
	if pt == nil {
		return
	}
	h := t.Hooks()
	h.PartnerTaken, h.Step, h.Sent = pt.PartnerTaken, pt.TradeStep, pt.TradeSent
	h.PostCraft = func(now time.Time) bool {
		hand := t.Hand()
		if !hand.Post {
			return false
		}
		town, ok := t.BoardTown(now)
		if !ok {
			return false
		}
		id, rows, posted := pt.PostCraftHandover(town, t.Listings(now), now)
		if !posted {
			return false
		}
		hand.Post, hand.ID, hand.Sent, hand.Failed, hand.Handed, hand.Sale, hand.Price, hand.Rows = false, id, time.Time{}, false, 0, 0, 0, rows
		return true
	}
	h.CraftHandStep = func(now time.Time) botclient.Action { return pt.CraftHandStep(t.Hand().Rows, now) }
	h.CraftTakeStep = func(now time.Time) botclient.Action { return pt.CraftTakeStep(t.Hand().Takes, now) }
	h.CraftAsideStands = func(e botclient.MarketHandover) bool { return pt.CraftAsideStands(e, t.Hand().Rows) }
	h.CraftAsideDone, h.TakesCraft = pt.CraftAsideDone, pt.TakesCraft

	ph := pt.Hooks()
	ph.Trading = true
	ph.HandLive = func() bool { return t.Hand().Rows != nil }
}
