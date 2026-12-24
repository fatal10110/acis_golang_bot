package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/prompts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// tradeRig is a brain of the places, built for a persona that names fs and trades with the
// exempt partner gm.
func tradeRig(t *testing.T, places []string, gm int32, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Trade.Exempt = func(_ *botclient.World, id int32) bool { return id == gm }
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(places, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestTradeEntry holds the entry to its form: the feature Trade at the place trade with the tag
// trade; on, the row "handover" is supplied in both tables, the handlers, the arrival's hook and
// the sent hook are, and prompts answers through the trade; off, none of it, and a request of an
// exempt partner is declined.
func TestTradeEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "trade" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureTrade || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"trade"}) {
		t.Fatalf("the table holds %+v for trade, want the Trade feature with a wire and the tag trade", entry)
	}
	const gm = int32(0x10000777)
	places := []string{"prompts", "trade"}
	on := tradeRig(t, places, gm, botclient.FeaturePrompts, botclient.FeatureTrade)
	if peek[*trade.Trade](on.b, "trade") == nil || peek[*trade.Trade](on.b, "trade").Hooks() == nil {
		t.Fatal("the persona names trade and the brain holds none")
	}
	if _, ok := on.b.rules.play["handover"]; !ok {
		t.Error("no row handover in the play table")
	}
	if _, ok := on.b.rules.store["handover"]; !ok {
		t.Error("no row handover in the store table")
	}
	if slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == "trade" }) {
		t.Error("trade holds an errand: the present onErrand has none")
	}
	handlers := []string{"handover", "handoverArrival"}
	for _, name := range handlers {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	if h, ok := on.b.sends.hooks["tradeSent"]; !ok || len(h.kinds) != 5 {
		t.Errorf("the sent hook tradeSent is %+v, want the five trade frames", h)
	}

	// A request of an exempt partner is accepted with trade on, declined with it off.
	ask := func(r *rig) botclient.Action {
		r.b.world.Apply(botclient.CharInfo{ObjectID: gm, Name: "gm"}, t0)
		r.b.world.Apply(botclient.SendTradeRequest{SenderID: gm}, t0)
		a, ok := peek[*prompts.Prompts](r.b, "prompts").Rule(t0)
		if !ok {
			t.Fatal("the prompt did not answer a pending request")
		}
		return a
	}
	if a := ask(on); a.Object() != gm {
		t.Errorf("with trade on the request was %v for %d, want it accepted", a.Kind(), a.Object())
	}
	off := tradeRig(t, []string{"prompts"}, gm, botclient.FeaturePrompts)
	if a := ask(off); a.Kind() != botclient.ActAnswerTrade || a.Object() != 0 {
		t.Errorf("with trade off the request was %v for %d, want it declined", a.Kind(), a.Object())
	}
	bare := tradeRig(t, places, gm, botclient.FeatureTrade)
	if peek[*trade.Trade](bare.b, "trade") == nil {
		t.Error("trade without prompts holds no value")
	}
	if peek[*trade.Trade](off.b, "trade") != nil {
		t.Error("a brain whose set lacks trade holds one")
	}
	if _, ok := off.b.rules.play["handover"]; ok {
		t.Error("the row handover is supplied with the feature off")
	}
	for _, name := range handlers {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.sends.hooks["tradeSent"]; ok {
		t.Error("the sent hook tradeSent is supplied with the feature off")
	}
}
