package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestPartyFareTwoCarried checks a leader carrying two broke members
// (#970): it is the only giver, so it hands the fares over one after
// another, the second debt untaken while the first trade runs, and the
// second taken past fareClaimWait from the call; once both hold the fee it
// walks to the gatekeeper.
func TestPartyFareTwoCarried(t *testing.T) {
	b := newPartyTripLeader(t, mate(abelID, 20), mate(bethID, 20))
	b.setPartySlot(lead("Abel Beth"))
	b.world.Self.Name = "Lead"
	b.cfg.PartyClaims = NewPartyClaims()
	b.cfg.PartyClaims.carry("Abel", true, 200)
	b.cfg.PartyClaims.carry("Beth", true, 200)
	adena := int32(9000)
	b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: adena}}
	handleAt(t, b, t0,
		CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: 50}, RunSpeed: 100, WalkSpeed: 50},
		CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{Y: 50}, RunSpeed: 100, WalkSpeed: 50})
	b.ruleSpot(at(time.Second))
	if !b.trip.v.active() || b.trip.price != 1000 {
		t.Fatalf("trip %+v: want the trip for 1000", b.trip)
	}
	runTrainerSteps(t, b, []trainerStep{{name: "the call holds the trip", at: 2 * time.Second, wantRule: "travel"}})

	names := map[int32]string{abelID: "Abel", bethID: "Beth"}
	paid := map[int32]bool{}
	// The first hand-over runs 3-7 s, the second starts past fareClaimWait
	// from the call and the first's settle.
	for _, start := range []time.Duration{3 * time.Second, 3*time.Second + 2*fareClaimWait} {
		step := func(d time.Duration) time.Time { return at(start + d) }
		rule, a := b.decide(step(0))
		to := b.give.to
		if rule != "fare" || a.kind != actTradeRequest || paid[to] || names[to] == "" {
			t.Fatalf("at %v: rule %q action %d to %d: want a trade request to the unpaid member", start, rule, a.kind, to)
		}
		if sent, err := b.send(a, step(0)); err != nil || !sent {
			t.Fatalf("send = %v, %v", sent, err)
		}
		row := botwire.TradeItem{ObjectID: 1, TemplateID: adenaID, Count: adena}
		runTrainerSteps(t, b, []trainerStep{
			{name: names[to] + ": waits for the answer", at: start + time.Second, wantRule: "fare"},
			{
				name: names[to] + ": adds the fare", at: start + 2*time.Second, events: []Event{TradeStart{PartnerID: to, Items: []TradeItem{row}}},
				wantRule: "prompt", wantKind: actTradeAdd, wantPayload: botwire.EncodeAddTradeItem(1, 800),
			},
			{
				name: names[to] + ": confirms its row", at: start + 3*time.Second, events: []Event{TradeOwnAdd{Item: TradeItem{ObjectID: 1, TemplateID: adenaID, Count: 800}}},
				wantRule: "prompt", wantKind: actTradeConfirm, wantPayload: botwire.EncodeTradeDone(true),
			},
		})
		handleAt(t, b, step(4*time.Second), TradePressOwnOk{}, TradePressOtherOk{}, SendTradeDone{Success: true})
		if d, ok := b.cfg.PartyClaims.fare(names[to]); !ok || !d.paid || b.give.name != "" {
			t.Fatalf("%s's debt %+v %v give %+v: want it paid, the giver free", names[to], d, ok, b.give)
		}
		paid[to] = true
		adena -= 800
		b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: adena}}
		b.cfg.PartyClaims.setPurse(names[to], 1000)
		if !b.trip.v.active() {
			t.Fatalf("trip ended after %s's fare", names[to])
		}
	}
	runTrainerSteps(t, b, []trainerStep{{name: "fees held: to the gatekeeper", at: 3*time.Second + 2*fareClaimWait + 6*time.Second, wantRule: "travel", wantKind: actMove}})
	if !b.trip.v.active() || !b.trip.fareAt.IsZero() || !b.trip.unpaidUntil.IsZero() {
		t.Fatalf("trip %v call %v unpaid until %v: want the trip on, the call closed", b.trip.v.active(), b.trip.fareAt, b.trip.unpaidUntil)
	}
}

// TestPartyFareOtherGiver checks the leader's hold while another bot of
// the party, the only one that can spare, hands two carried members their
// fares one after another (#970): the second debt waits untaken while the
// giver trades the first, past fareClaimWait, and the leader walks to the
// gatekeeper once both hold the fee; a second debt nobody takes in
// fareClaimWait after the first settled ends the trip.
func TestPartyFareOtherGiver(t *testing.T) {
	const giver = int32(0x30000299)
	type step struct {
		at time.Duration
		// take or settle (paid) the named member's debt as the giver; a
		// paid one's purse then holds the fee.
		take, settle string
		// want is the leader's rule and action at the step; fallback the
		// trip ended there.
		want     actionKind
		fallback bool
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{name: "one hand-over after another", steps: []step{
			{at: 3 * time.Second, take: "Abel"},
			{at: 10 * time.Second},
			{at: 20 * time.Second},
			{at: 35 * time.Second, settle: "Abel"},
			{at: 36 * time.Second, take: "Beth"},
			{at: 50 * time.Second},
			{at: 70 * time.Second, settle: "Beth", want: actMove},
		}},
		{name: "the second untaken once the first settled", steps: []step{
			{at: 3 * time.Second, take: "Abel"},
			{at: 20 * time.Second, settle: "Abel"},
			{at: 30 * time.Second},
			{at: 20*time.Second + fareClaimWait, fallback: true},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPartyTripLeader(t, mate(abelID, 20), mate(bethID, 20))
			b.setPartySlot(lead("Abel Beth"))
			b.world.Self.Name = "Lead"
			c := NewPartyClaims()
			b.cfg.PartyClaims = c
			c.carry("Abel", true, 200)
			c.carry("Beth", true, 200)
			// The leader's adena pays its own fee only: it spares nothing.
			b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: 1000}}
			b.ruleSpot(at(time.Second))
			runTrainerSteps(t, b, []trainerStep{{name: "the call holds the trip", at: 2 * time.Second, wantRule: "travel"}})
			for _, st := range tt.steps {
				if st.take != "" && !c.takeFare(st.take, "Lead", giver) {
					t.Fatalf("at %v: takeFare(%s) = false", st.at, st.take)
				}
				if st.settle != "" {
					c.settleFare(st.settle, giver, true)
					c.setPurse(st.settle, 1000)
				}
				rule, a := b.decide(at(st.at))
				if st.fallback == b.trip.v.active() || !st.fallback && (rule != "travel" || a.kind != st.want) {
					t.Fatalf("at %v: rule %q action %d trip %v: want fallback %v, rule travel action %d",
						st.at, rule, a.kind, b.trip.v.active(), st.fallback, st.want)
				}
				if a.kind != actHold {
					if sent, err := b.send(a, at(st.at)); err != nil || !sent {
						t.Fatalf("send = %v, %v", sent, err)
					}
				}
			}
		})
	}
}

// TestPartyFareGiverCloses checks the giver walks back within reach of a
// receiver that ended its walk out of the trade's range (#970, live run
// 5f2a978: the mystic accepted while it followed on and stood 315 off its
// leader, which held its confirm until the trade timed out), and confirms
// once in range.
func TestPartyFareGiverCloses(t *testing.T) {
	b := fareLeader(t, 5000, 200)
	adenaRow := botwire.TradeItem{ObjectID: 1, TemplateID: adenaID, Count: 5000}
	away := Point{X: 315}
	runTrainerSteps(t, b, []trainerStep{
		{name: "the call holds the trip", at: 2 * time.Second, wantRule: "travel"},
		{name: "trade request", at: 3 * time.Second, wantRule: "fare", wantKind: actTradeRequest},
		{
			name: "adds the fare, the receiver walked on", at: 5 * time.Second,
			events:   []Event{CharInfo{ObjectID: abelID, Name: "Abel", Pos: away, RunSpeed: 100, WalkSpeed: 50}, TradeStart{PartnerID: abelID, Items: []TradeItem{adenaRow}}},
			wantRule: "prompt", wantKind: actTradeAdd, wantPayload: botwire.EncodeAddTradeItem(1, 800),
		},
		{
			name: "out of range: walks to it", at: 6 * time.Second, events: []Event{TradeOwnAdd{Item: TradeItem{ObjectID: 1, TemplateID: adenaID, Count: 800}}},
			wantRule: "prompt", wantKind: actMove, wantTo: away, wantWithin: inviteArrive,
		},
		{
			name: "in range: confirms", at: 8 * time.Second, events: []Event{StopMove{ObjectID: selfID, Pos: Point{X: 250}}},
			wantRule: "prompt", wantKind: actTradeConfirm, wantPayload: botwire.EncodeTradeDone(true),
		},
	})
}
