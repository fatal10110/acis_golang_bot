package botclient

import (
	"testing"
	"time"
)

// readyFor posts customer b's hand-over and has the first crafter it names
// claim it and stand ready at at.
func readyFor(t *testing.T, b *Brain, at_ Point) MarketHandover {
	t.Helper()
	now := at(time.Second)
	b.ruleHandover(now)
	e, ok := b.boardHandover(b.hand.id, now)
	if !ok || !b.cfg.Market.ClaimHandover(e.id, e.crafters[0], e.town, now) || !b.cfg.Market.ReadyHandover(e.id, e.crafters[0], at_, now) {
		t.Fatalf("hand-over %+v not ready: %+v", b.hand, e)
	}
	return e
}

// saleHolder is drPair's holder, its item sale ready and its trade request
// out at 2 s.
func saleHolder(t *testing.T) *Brain {
	t.Helper()
	holder, _, _ := drPair(t)
	e := readyFor(t, holder, Point{X: 20})
	holder.handoverSent(e.crafters[0], at(2*time.Second))
	return holder
}

// saleClaim is drPair's item sale posted, claimed by the customer, which it
// returns.
func saleClaim(t *testing.T) *Brain {
	t.Helper()
	holder, cust, _ := drPair(t)
	holder.ruleHandover(at(time.Second))
	cust.ruleHandover(at(2 * time.Second))
	if cust.hand.claim == 0 {
		t.Fatalf("customer %+v, want the sale claimed", cust.hand)
	}
	return cust
}

// projectCustomer is newHandoverPair's customer, its hand-over ready and its
// trade request out.
func projectCustomer(t *testing.T) *Brain {
	t.Helper()
	p := newHandoverPair(t)
	e := readyFor(t, p.cust, Point{X: 20})
	p.cust.handoverSent(e.crafters[0], at(2*time.Second))
	return p.cust
}

// craftClaim is drPair's customer, claiming the crafting hand-over the
// holder posts to it.
func craftClaim(t *testing.T) *Brain {
	t.Helper()
	_, cust, r := drPair(t)
	now := at(time.Second)
	id := r.PostCraftHandover(selfID, hoCustomer, 0, []buyRow{{Item: drPiece, Count: 1}}, now)
	e, ok := cust.boardHandover(id, now)
	if !ok || !r.ClaimHandover(id, hoCustomer, e.town, now) {
		t.Fatalf("crafting hand-over %+v not claimed", e)
	}
	cust.claimed(e)
	return cust
}

// pastWall is a point no walk from gateFrom reaches, across the split
// navigation's wall.
var pastWall = Point{X: travelDest}

// walledOff puts b at gateFrom on the split navigation.
func walledOff(t *testing.T, b *Brain) {
	t.Helper()
	walkSplit(t, b)
	b.world.Self.move = StopAt(gateFrom)
}

// TestGiveUpHandover checks the market board hand-over's give-ups.
func TestGiveUpHandover(t *testing.T) {
	ignore := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	// expire runs the customer's rule once every board TTL has passed.
	expire := func(b *Brain) { b.ruleHandover(at(time.Hour)) }
	runGiveUps(t, []giveUpCase{
		{name: "item sale unclaimed", brain: func(t *testing.T) *Brain {
			holder, _, _ := drPair(t)
			holder.ruleHandover(at(time.Second))
			return holder
		}, drive: expire, want: []string{"itemsale/post/timeout"}},
		{name: "scroll sale unclaimed", brain: func(t *testing.T) *Brain {
			p := newSalePair(t, 3, saleListing)
			p.cust.ruleHandover(at(time.Second))
			return p.cust
		}, drive: expire, want: []string{"scrollsale/post/timeout"}},
		{name: "project hand-over unclaimed", brain: func(t *testing.T) *Brain {
			p := newHandoverPair(t)
			p.cust.ruleHandover(at(time.Second))
			return p.cust
		}, drive: expire, want: []string{"handover/post/timeout"}},
		{name: "crafting hand-over unclaimed", brain: func(t *testing.T) *Brain {
			holder, _, r := drPair(t)
			rows := []buyRow{{Item: drPiece, Count: 1}}
			holder.hand.id, holder.hand.rows = r.PostCraftHandover(selfID, hoCustomer, 0, rows, at(time.Second)), rows
			return holder
		}, drive: expire, want: []string{"crafthandover/post/timeout"}},
		{name: "scroll handed, entry expired", brain: func(t *testing.T) *Brain {
			b := projectCustomer(t)
			b.hand.handed = b.cfg.projects.open.Recipe
			return b
		}, drive: expire},
		{name: "request unanswered, then expired", brain: saleHolder, drive: func(b *Brain) {
			b.ruleHandover(at(2*time.Second + tradeRequestTimeout))
			b.ruleHandover(at(3*time.Second + tradeRequestTimeout))
			expire(b)
		}, want: []string{"itemsale/request/unanswered"}},
		{name: "no walk to the crafter", brain: func(t *testing.T) *Brain {
			holder, _, _ := drPair(t)
			readyFor(t, holder, pastWall)
			walledOff(t, holder)
			hoDeliver(t, holder, t0, CharInfo{ObjectID: hoCustomer, Name: "customer", Pos: pastWall})
			return holder
		}, drive: func(b *Brain) { b.ruleHandover(at(time.Minute)) }, want: []string{"itemsale/walk/unreachable"}},
		{name: "request refused", brain: projectCustomer, drive: func(b *Brain) {
			ignore(b.handle([]Event{SystemMessage{ID: msgTradeDeclined}}, at(3*time.Second)))
		}, want: []string{"handover/request/refused"}},
		{name: "trade unsettled", brain: saleHolder, drive: func(b *Brain) {
			ignore(b.handle([]Event{TradeStart{PartnerID: hoCustomer}, SendTradeDone{}}, at(3*time.Second)))
		}, want: []string{"itemsale/request/unsettled"}},
		{name: "another trade unsettled", brain: saleHolder, drive: func(b *Brain) {
			ignore(b.handle([]Event{SendTradeDone{}}, at(3*time.Second)))
		}, want: []string{"itemsale/request/unsettled"}},
		{name: "workshop claim over", brain: func(t *testing.T) *Brain {
			p := newHandoverPair(t)
			e := readyFor(t, p.cust, Point{X: 20})
			p.ws.claimed(e)
			return p.ws
		}, drive: func(b *Brain) {
			b.claimLive(at(time.Hour))
			b.claimLive(at(2 * time.Hour))
		}, want: []string{"handover/claim/timeout"}},
		{name: "traded claim over", brain: func(t *testing.T) *Brain {
			p := newHandoverPair(t)
			p.ws.claimed(readyFor(t, p.cust, Point{X: 20}))
			p.ws.hand.traded = true
			return p.ws
		}, drive: func(b *Brain) { b.claimLive(at(time.Hour)) }},
		{name: "scroll sale claim over", brain: func(t *testing.T) *Brain {
			p := newSalePair(t, 3, saleListing)
			p.ws.claimed(readyFor(t, p.cust, Point{X: 20}))
			return p.ws
		}, drive: func(b *Brain) { b.claimLive(at(time.Hour)) }, want: []string{"scrollsale/claim/timeout"}},
		{name: "crafting claim over", brain: craftClaim, drive: func(b *Brain) {
			b.claimLive(at(time.Hour))
		}, want: []string{"crafthandover/claim/timeout"}},
		{name: "expired with its request out", brain: saleHolder, drive: expire, want: []string{"itemsale/request/timeout"}},
		{name: "item sale claim waited out", brain: saleClaim, drive: func(b *Brain) {
			b.ruleHandover(at(2*time.Second + handoverWait))
			b.ruleHandover(at(3*time.Second + handoverWait))
		}, want: []string{"itemsale/claim/timeout"}},
		{name: "item sale claim over", brain: saleClaim, drive: func(b *Brain) {
			b.claimLive(at(time.Hour))
		}, want: []string{"itemsale/claim/timeout"}},
	})
}

// TestGiveUpFare checks the party fare's give-ups, the giver's and the
// leader's.
func TestGiveUpFare(t *testing.T) {
	// caller is the leader, its carried member's fare called; giver is one
	// that took it and sent its trade request at 3 s.
	caller := func(adena int32) func(t *testing.T) *Brain {
		return func(t *testing.T) *Brain {
			b := fareLeader(t, adena, 200)
			runTrainerSteps(t, b, []trainerStep{{name: "the call holds the trip", at: 2 * time.Second, wantRule: "travel"}})
			return b
		}
	}
	giver := func(t *testing.T) *Brain {
		b := caller(5000)(t)
		runTrainerSteps(t, b, []trainerStep{{name: "trade request", at: 3 * time.Second, wantRule: "fare", wantKind: ActTradeRequest}})
		return b
	}
	done := func(evs ...Event) func(b *Brain) {
		return func(b *Brain) {
			if err := b.handle(evs, at(4*time.Second)); err != nil {
				panic(err)
			}
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "no answer", brain: giver, drive: func(b *Brain) { b.ruleFare(at(3*time.Second + tradeRequestTimeout)) }, want: []string{"fare/request/unanswered"}},
		{name: "no walk to the member", brain: func(t *testing.T) *Brain {
			b := caller(5000)(t)
			b.cfg.PartyClaims.TakeFare("Abel", "Lead", selfID)
			b.give = fareGive{name: "Abel", to: abelID, amount: 800}
			walledOff(t, b)
			b.world.Objects[abelID].move = StopAt(pastWall)
			return b
		}, drive: func(b *Brain) { b.ruleFare(at(3 * time.Second)) }, want: []string{"fare/walk/unreachable"}},
		{name: "request refused", brain: giver, drive: done(SystemMessage{ID: msgTradeDeclined}), want: []string{"fare/request/refused"}},
		{name: "trade unsettled", brain: giver, drive: done(TradeStart{PartnerID: abelID}, SendTradeDone{}), want: []string{"fare/request/unsettled"}},
		{name: "left the party", brain: giver, drive: func(b *Brain) {
			b.world.Party = Party{}
			b.ruleFare(at(4 * time.Second))
		}},
		{name: "leader: nobody takes the debt", brain: caller(5000), drive: func(b *Brain) {
			b.fareHold(at(2*time.Second + fareClaimWait))
		}, want: []string{"fare/post/timeout"}},
		{name: "leader: the debt failed", brain: caller(5000), drive: func(b *Brain) {
			c := b.cfg.PartyClaims
			c.TakeFare("Abel", "Lead", hoStranger)
			c.SettleFare("Abel", hoStranger, false)
			b.fareHold(at(3 * time.Second))
		}, want: []string{"fare/post/unsettled"}},
	})
}

// TestGiveUpCraftGive checks the crafting items' give-ups: the direct
// hand-over's and the keep's.
func TestGiveUpCraftGive(t *testing.T) {
	// member owes the workshop ore, its hand-over out of tries tries.
	member := func(tries int) func(t *testing.T) *Brain {
		return func(t *testing.T) *Brain {
			_, b := craftLootPair(t)
			b.world.Apply(ItemList{Items: []Item{lootStack(cfOre, wsOre, 5)}}, t0)
			c := &b.ploot
			c.to, c.owed, c.until = pcID, map[int32]int32{wsOre: 5}, at(craftGiveWait)
			c.at = b.world.Self.Position(t0)
			if tries > 0 {
				c.sent, c.tries = at(time.Second), tries
			}
			return b
		}
	}
	rule := func(now time.Duration) func(b *Brain) {
		return func(b *Brain) { b.ruleCraftGive(at(now)) }
	}
	done := func(evs ...Event) func(b *Brain) {
		return func(b *Brain) {
			if err := b.handle(evs, at(2*time.Second)); err != nil {
				panic(err)
			}
		}
	}
	unanswered := time.Second + tradeRequestTimeout
	kept := func(posts int) func(t *testing.T) *Brain {
		return func(t *testing.T) *Brain {
			b := member(0)(t)
			c := &b.ploot
			c.to = 0
			c.aside, c.asideTo, c.asideUntil, c.posts = map[int32]int32{wsOre: 5}, pcID, at(time.Hour), posts
			return b
		}
	}
	runGiveUps(t, []giveUpCase{
		{name: "timed out walking", brain: member(0), drive: rule(craftGiveWait), want: []string{"craftgive/walk/timeout"}},
		{name: "timed out with its request out", brain: member(1), drive: rule(craftGiveWait), want: []string{"craftgive/request/timeout"}},
		{name: "a try left", brain: member(1), drive: rule(unanswered)},
		{name: "tries spent unanswered", brain: member(craftGiveTries), drive: rule(unanswered), want: []string{"craftgive/request/unanswered"}},
		{name: "tries spent refused", brain: member(craftGiveTries), drive: done(SystemMessage{ID: msgTradeDeclined}), want: []string{"craftgive/request/refused"}},
		{name: "tries spent unsettled", brain: member(craftGiveTries), drive: done(TradeStart{PartnerID: pcID}, SendTradeDone{}), want: []string{"craftgive/request/unsettled"}},
		{name: "workshop not where it stood", brain: func(t *testing.T) *Brain {
			b := member(0)(t)
			walledOff(t, b)
			delete(b.world.Objects, pcID)
			b.ploot.at = gateFrom
			return b
		}, drive: rule(time.Second), want: []string{"craftgive/walk/lost"}},
		{name: "no walk to the workshop", brain: func(t *testing.T) *Brain {
			b := member(0)(t)
			walledOff(t, b)
			delete(b.world.Objects, pcID)
			b.ploot.at = pastWall
			return b
		}, drive: rule(time.Second), want: []string{"craftgive/walk/unreachable"}},
		{name: "keep timed out", brain: kept(0), drive: func(b *Brain) { b.craftAsideTick(at(time.Hour)) }, want: []string{"crafthandover/post/timeout"}},
		{name: "keep out of posts", brain: kept(craftAsidePosts), drive: func(b *Brain) {
			b.craftAsideTick(at(time.Second))
			b.craftAsideTick(at(2 * time.Second))
		}, want: []string{"crafthandover/post/tries"}},
		{name: "keep with nothing left", brain: kept(0), drive: func(b *Brain) {
			b.world.Inventory.Items = map[int32]Item{}
			b.craftAsideTick(at(time.Hour))
		}},
	})
}

// TestGiveUpSupply checks the supply trip's give-ups.
func TestGiveUpSupply(t *testing.T) {
	// gated is a supply trip on its gatekeeper leg.
	gated := func(b *Brain) *Brain {
		b.supplyTrip.since, b.supplyTrip.walk, b.supplyTrip.gate, b.supplyTrip.town = t0, true, true, town
		return b
	}
	rule := func(now time.Duration) func(b *Brain) {
		return func(b *Brain) { b.ruleSupply(at(now)) }
	}
	runGiveUps(t, []giveUpCase{
		{name: "no town", brain: func(t *testing.T) *Brain {
			b := newGateTripBrain(t, 0)
			b.cfg.Travel.gatekeepers = nil
			return b
		}, drive: rule(time.Minute), want: []string{"supply/start/no_route"}},
		{
			name: "town out of reach, no fare", brain: func(t *testing.T) *Brain { return newGateTripBrain(t, 0) },
			drive: rule(time.Minute), want: []string{"supply/walk/unreachable"},
		},
		{
			name: "no gatekeeper trip to take", brain: func(t *testing.T) *Brain { return gated(newGateTripBrain(t, 0)) },
			drive: rule(time.Minute), want: []string{"supply/start/no_route"},
		},
		{name: "gatekeeper not talked to", brain: func(t *testing.T) *Brain {
			b := gated(newGateTripBrain(t, 5000))
			b.trip.v, b.trip.dest = spentVisit(b, townGK, giveUpObj), Destination{index: 2}
			return b
		}, drive: rule(time.Minute), want: []string{"trip/talk/clicks", "supply/talk/no_route"}},
		{name: "teleport unanswered", brain: func(t *testing.T) *Brain {
			b := gated(newGateTripBrain(t, 5000))
			b.trip.v, b.trip.step = spentVisit(b, townGK, giveUpObj), tripGone
			return b
		}, drive: rule(time.Minute), want: []string{"trip/request/unanswered", "supply/request/unanswered"}},
		{name: "arrived", brain: func(t *testing.T) *Brain {
			b := newTripBrain(t)
			b.supplyTrip.since, b.supplyTrip.walk, b.supplyTrip.town = t0, true, b.world.Self.Position(t0)
			return b
		}, drive: rule(time.Minute)},
	})
}
