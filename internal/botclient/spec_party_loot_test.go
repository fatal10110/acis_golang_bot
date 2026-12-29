package botclient_test

// The crafting loot of a finders keepers party (partyloot.go, #1008, #1020):
// the workshop of the party keeps the crafting drops, a member leaves them on
// the ground for it while it is near, and hands it what it gained of them when
// the workshop leaves or the party ends, by one trade. A hand-over that does
// not settle keeps what is owed aside. The workshop is a mate of the bot under
// test, standing for its lease on the process's GroundClaims (the claim a
// second driver would make).

import (
	"cmp"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The bounds of partyloot.go the specs state: a hand-over's requests are
// answered within plRequestWait (the server's expiry), what a failed hand-over
// leaves owed is kept aside for plAsideWait.
const (
	plRequestWait = 15 * time.Second
	plAsideWait   = 2 * time.Hour
)

// plOreObj is the stack of ore the member holds.
const plOreObj int32 = 0x30000070

// plMemberConfig is the configuration of a member of the workshop's party, on
// the workshop travel map whose recipes take the ore.
func plMemberConfig(ground *botclient.GroundClaims) botclient.BrainConfig {
	cfg := specConfig()
	cfg.Ground = ground
	cfg.Travel = botclient.WorkshopTravel(nil)
	// It picks up what it sees, so that a drop it leaves lying is its rule's.
	cfg.Persona.Loot.Ground = botclient.GroundAny
	return cfg
}

// plMemberOf is a bot of cfg that joined the party of Leader, the workshop of
// the process (its lease is renewed by plKeep), under the loot rule, holding
// what burst gives it.
func plMemberOf(t *testing.T, cfg botclient.BrainConfig, loot int32, burst ...botclient.Event) *logged {
	t.Helper()
	l := newLogged(t, cfg)
	l.enter(append([]botclient.Event{me(0, 20, 0), leader}, burst...)...)
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: loot, Members: []botclient.PartyMember{leaderRow}})
	return l
}

// plMember is a member of the finders keepers party of Leader on the process's
// ground claims, holding what burst gives it.
func plMember(t *testing.T, ground *botclient.GroundClaims, burst ...botclient.Event) *logged {
	t.Helper()
	return plMemberOf(t, plMemberConfig(ground), botclient.LootFindersKeepers, burst...)
}

// plKeep plays l on for d and renews the workshop's lease every ten seconds,
// and its give-up of the items gaveUp.
func (l *logged) plKeep(ground *botclient.GroundClaims, d time.Duration, gaveUp ...int32) plFrames {
	l.t.Helper()
	var fs plFrames
	for end := l.now.Add(d); l.now.Before(end); {
		ground.Keep(leaderID, l.now)
		for _, id := range gaveUp {
			ground.Leave(id, l.now)
		}
		fs = append(fs, l.plPlay(min(10*time.Second, end.Sub(l.now)))...)
	}
	return fs
}

// plOre is n ore in the bot's pack.
func plOre(n int32) botclient.Event { return itemGained(plOreObj, botclient.WorkshopOre, n) }

// Features: party, trade, crafting, loot, fares.
//
// A member of a finders keepers party whose mate is a workshop leaves the
// crafting drops lying near that workshop for it, and takes any other item
// and the drops the workshop gave up (too heavy for it), has no lease for,
// that lie away from it, or that it cannot take (dead, out of sight), and
// the drops of a party under another loot rule.
func TestSpecPartyLootLeavesCraftingForWorkshop(t *testing.T) {
	ore := lies(lootA, botclient.WorkshopOre, 20)
	for _, tt := range []struct {
		name string
		item botclient.GroundItem
		// keeper is whether the workshop holds its lease; gaveUp that it
		// gave the item up.
		keeper, gaveUp bool
		// byTurn is a party under another loot rule.
		byTurn bool
		// leaves is whether the workshop's lease runs out once the drop
		// lies left for it.
		leaves bool
		// after moves the workshop once the drop lies in sight.
		after func(l *logged)
		takes bool
	}{
		{name: "a crafting drop near the workshop", item: ore, keeper: true},
		{name: "a drop that is no crafting item", item: lies(lootA, adenaTemplate, 20), keeper: true, takes: true},
		{name: "a drop the workshop gave up", item: ore, keeper: true, gaveUp: true, takes: true},
		{name: "the workshop leaves its lease", item: ore, keeper: true, leaves: true, takes: true},
		{name: "no workshop in the party", item: ore, takes: true},
		{name: "a party of another loot rule", item: ore, keeper: true, byTurn: true, takes: true},
		{
			name: "the workshop away from the drop", item: ore, keeper: true, takes: true,
			after: func(l *logged) {
				l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: 5000}})
			},
		},
		{
			name: "a dead workshop", item: ore, keeper: true, takes: true,
			after: func(l *logged) { l.feed(botclient.Die{ObjectID: leaderID}) },
		},
		{
			name: "the workshop out of sight", item: ore, keeper: true, takes: true,
			after: func(l *logged) { l.feed(botclient.DeleteObject{ObjectID: leaderID}) },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			rule := int32(botclient.LootFindersKeepers)
			if tt.byTurn {
				rule = plByTurn
			}
			l := plMemberOf(t, plMemberConfig(ground), rule)
			if tt.keeper {
				l.plKeep(ground, 2*time.Second)
				if n := l.count("party loot: leaving crafting drops for the workshop"); (n == 1) != !tt.byTurn {
					t.Fatalf("%d records of leaving drops for the workshop, party of rule %d", n, rule)
				}
			}
			l.feed(seen(tt.item))
			if tt.after != nil {
				tt.after(l)
			}
			var gaveUp []int32
			if tt.gaveUp {
				gaveUp = append(gaveUp, lootA)
			}
			play := func() plFrames { return l.plKeep(ground, 20*time.Second, gaveUp...) }
			if tt.leaves {
				// The drop lies left for the workshop: the bot sets it aside
				// and takes it once the workshop is gone.
				if fs := play(); fs.count(botwire.ClientPacket(click(lootA))) != 0 {
					t.Fatal("the bot picked the drop up while the workshop was near")
				}
			}
			if !tt.keeper || tt.leaves {
				play = func() plFrames { return l.plPlay(20 * time.Second) }
			}
			var clicked bool
			for _, f := range play() {
				clicked = clicked || f.pkt == botwire.ClientPacket(click(lootA))
			}
			if clicked != tt.takes {
				t.Fatalf("picked up %v, want %v", clicked, tt.takes)
			}
		})
	}
}

// plGemObj is the stack of gems a member gains.
const plGemObj int32 = 0x30000071

// plOreRow and plGemRow are the rows of a trade: n ore, n gems.
func plOreRow(n int32) botclient.TradeItem {
	return botclient.TradeItem{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: n}
}

func plGemRow(n int32) botclient.TradeItem {
	return botclient.TradeItem{ObjectID: plGemObj, TemplateID: botclient.WorkshopGem, Count: n}
}

// plHandsOver is a member that held two ore when it met the workshop and
// gained three more and two gems since, whose party ended: its hand-over's
// trade request is out and answered, the trade open with its pack offered.
func plHandsOver(t *testing.T, ground *botclient.GroundClaims) (*logged, plFrames) {
	t.Helper()
	l := plMember(t, ground, plOre(2))
	l.plKeep(ground, 2*time.Second)
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: botclient.Item{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 5}}}}, itemGained(plGemObj, botclient.WorkshopGem, 2))
	l.plKeep(ground, 2*time.Second)
	l.feed(botclient.PartySmallWindowDeleteAll{})
	fs := l.plPlay(10 * time.Second)
	l.feed(botclient.TradeStart{PartnerID: leaderID, Items: []botclient.TradeItem{plOreRow(5), plGemRow(2)}})
	return l, fs
}

// Features: party, trade, crafting, fares.
//
// A member that gained crafting items while its workshop mate was in the party
// hands over the gain alone (not what it held when it met the workshop) by one
// trade when the party ends: it asks the workshop to trade (within its reach,
// one request), adds a row an add, once the last add is in, and confirms; the
// hand-over is over once the trade settles.
func TestSpecPartyLootHandsOverToWorkshop(t *testing.T) {
	ground := botclient.NewGroundClaims()
	l, fs := plHandsOver(t, ground)
	if w := l.record("party loot: handing crafting items to the workshop"); w["workshop"] != float64(leaderID) || w["items"] != float64(2) {
		t.Fatalf("the hand-over %v, want two items of the workshop %d", w, leaderID)
	}
	req := botwire.ClientTradeRequest{ObjectID: leaderID}
	if n, rules := fs.count(req), fs.rulesOf(req); n != 1 || rules[0] != "craftgive" {
		t.Fatalf("%d trade requests by %v, want one by craftgive", n, rules)
	}
	// The three ore it gained, not the five it carries, and not before the
	// first add is in.
	l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: plOreObj, Count: 3})
	if fs := l.plPlay(5 * time.Second); fs.count(botwire.ClientAddTradeItem{ObjectID: plGemObj, Count: 2}) != 0 || fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
		t.Fatal("the bot added the next row or confirmed before its add was in")
	}
	l.feed(botclient.TradeOwnAdd{Item: plOreRow(3)})
	l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: plGemObj, Count: 2})
	l.feed(botclient.TradeOwnAdd{Item: plGemRow(2)})
	l.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{}, botclient.SendTradeDone{Success: true},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemModified, Item: botclient.Item{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 2}},
			{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: plGemObj, TemplateID: botclient.WorkshopGem, Count: 2}},
		}})
	if why := l.record("party loot: crafting hand-over over")["why"]; why != "handed" {
		t.Fatalf("the hand-over is over for %v, want handed", why)
	}
	if fs := l.plPlay(time.Minute); fs.count(req) != 0 {
		t.Fatal("the bot asks the workshop to trade again after the hand-over settled")
	}
	if len(l.records("party loot: crafting items kept aside for a later hand-over")) != 0 {
		t.Fatal("items are kept aside after a hand-over that settled")
	}
}

// Features: party, trade, crafting, fares.
//
// A giver cancels its hand-over's trade when its partner offers anything: it
// hands over and takes nothing.
func TestSpecPartyLootGiverCancels(t *testing.T) {
	ground := botclient.NewGroundClaims()
	l, _ := plHandsOver(t, ground)
	l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: plOreObj, Count: 3})
	l.feed(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 900, TemplateID: adenaTemplate, Count: 1}})
	l.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
}

// Features: party, trade, crafting, fares.
//
// A giver's hand-over confirms only within the trade's range, which the server
// holds: its workshop out of range after it accepted, the giver adds its rows,
// walks to it and confirms once in range.
func TestSpecPartyLootGiverCloses(t *testing.T) {
	ground := botclient.NewGroundClaims()
	cfg := plMemberConfig(ground)
	cfg.Nav = botclient.FixtureFlatNav(t, botclient.Point{}, pfFar)
	l := plMemberOf(t, cfg, botclient.LootFindersKeepers)
	l.plKeep(ground, 2*time.Second)
	l.feed(plOre(3))
	l.plKeep(ground, 2*time.Second)
	l.feed(botclient.PartySmallWindowDeleteAll{})
	l.until(30*time.Second, botwire.ClientTradeRequest{ObjectID: leaderID})
	l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: 315}})
	l.feed(botclient.TradeStart{PartnerID: leaderID, Items: []botclient.TradeItem{plOreRow(3)}})
	l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: plOreObj, Count: 3})
	l.feed(botclient.TradeOwnAdd{Item: plOreRow(3)})
	fs := l.plPlay(5 * time.Second)
	if fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
		t.Fatal("the giver confirmed with its workshop out of range")
	}
	var walked bool
	for _, f := range fs {
		if m, ok := f.pkt.(botwire.ClientMoveBackwardToLocation); ok && f.rule == "prompt" && int32(m.To.X) > 150 {
			walked = true
		}
	}
	if !walked {
		t.Fatal("the giver did not walk to its workshop")
	}
	l.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 250}})
	l.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
}

// Features: party, trade, crafting, fares.
//
// A hand-over that does not settle (two requests the workshop does not answer
// or decline, or two trades that end unsettled) sets what the member still
// owes aside, within two hours: the keep ends once the member holds none of
// it, or past its bound. The give-ups name the hand-over, its step and why.
func TestSpecPartyLootAsideAfterFailedHandOver(t *testing.T) {
	for _, tt := range []struct {
		name string
		// ends plays the keep to its end and returns why it ended.
		ends func(l *logged)
		why  string
		// giveUps are the member's give-ups of the keep, as step/reason.
		giveUps []string
	}{
		{
			name: "the member gave the items away", why: "nothing left",
			ends: func(l *logged) {
				l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}}}})
				l.plPlay(10 * time.Second)
			},
		},
		{
			name: "no hand-over before the keep's bound", why: "timed out", giveUps: []string{"post/timeout"},
			ends: func(l *logged) { l.plPlay(plAsideWait + time.Minute) },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			l := plMember(t, ground)
			l.plKeep(ground, 2*time.Second)
			l.feed(plOre(3))
			l.plKeep(ground, 2*time.Second)
			l.feed(botclient.PartySmallWindowDeleteAll{})
			// The first request is not answered; the second is declined.
			l.plPlay(plRequestWait + 5*time.Second)
			l.feed(botclient.SystemMessage{ID: pfDeclined})
			l.plPlay(10 * time.Second)
			if got, want := l.gaveUps("craftgive"), []string{"request/refused"}; !slices.Equal(got, want) {
				t.Fatalf("give-ups of the hand-over %v, want %v", got, want)
			}
			aside := l.record("party loot: crafting items kept aside for a later hand-over")
			if aside["workshop"] != float64(leaderID) || aside["items"] != float64(1) {
				t.Fatalf("kept aside %v, want the ore for the workshop %d", aside, leaderID)
			}
			tt.ends(l)
			if why := l.record("party loot: crafting items no longer kept aside")["why"]; why != tt.why {
				t.Fatalf("the keep ended for %v, want %v", why, tt.why)
			}
			if got := l.gaveUps("crafthandover"); !slices.Equal(got, tt.giveUps) {
				t.Fatalf("give-ups of the keep %v, want %v", got, tt.giveUps)
			}
		})
	}
}

// plWorkshop is the workshop persona, a member of the party of Leader under
// the loot rule, which stands in sight; the claims are the process's. weight is
// the weight of an ore, 0 for none, and load how loaded the workshop is of a
// capacity of 1000.
func plWorkshop(t *testing.T, ground *botclient.GroundClaims, loot, weight, load int32) *spec {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Ground = ground
	if weight > 0 {
		botclient.SetWeights(cfg.Travel, map[int32]int32{botclient.WorkshopOre: weight})
	}
	self := me(botclient.DwarvenFighterID, 20, 0)
	self.Load, self.MaxLoad = load, 1000
	return workshopEnter(t, cfg, workshopBook(), nil, self, leader,
		botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: loot, Members: []botclient.PartyMember{leaderRow}})
}

// Features: party, trade, workshop, loot.
//
// A workshop in a finders keepers party is its party's keeper: it holds its
// lease on the process's claims, which its mates read, and picks up the
// crafting drops lying in sight, not the other items. It holds no lease in a
// party of another loot rule, and one that would take it past the half-speed
// band it leaves lying: it gives it up, for its mates. (A workshop picks the
// crafting drops up alone too: what the lease changes is its mates' side.)
func TestSpecPartyLootWorkshopKeeps(t *testing.T) {
	for _, tt := range []struct {
		name         string
		loot         int32
		weight, load int32
		// lease is whether it holds the lease, picks the ore up, and gives
		// the ore up.
		lease, picks, gives bool
	}{
		{name: "a finders keepers party", loot: botclient.LootFindersKeepers, lease: true, picks: true},
		{name: "a party of another loot rule", loot: plByTurn, picks: true},
		{name: "the ore would load it past the band", loot: botclient.LootFindersKeepers, weight: 100, load: 600, lease: true, gives: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			s := plWorkshop(t, ground, tt.loot, tt.weight, tt.load)
			s.feed(seen(lies(lootA, botclient.WorkshopOre, 20)), seen(lies(lootB, stemTemplate, 25)))
			var clicked []int32
			var gaveUp bool
			for range 6 {
				for _, f := range s.played(5 * time.Second) {
					if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && f.Rule == "loot" {
						if a, ok := p.(botwire.ClientAction); ok && !slices.Contains(clicked, a.ObjectID) {
							clicked = append(clicked, a.ObjectID)
						}
					}
				}
				gaveUp = gaveUp || ground.Left(lootA, s.now)
			}
			if got := ground.Keeper(selfID, s.now); got != tt.lease {
				t.Fatalf("keeper lease %v, want %v", got, tt.lease)
			}
			if got := slices.Contains(clicked, lootA); got != tt.picks && !tt.gives {
				t.Fatalf("picked up %v, want the ore %v", clicked, tt.picks)
			}
			if slices.Contains(clicked, lootB) {
				t.Fatalf("picked up %v, want the ore alone", clicked)
			}
			if gaveUp != tt.gives {
				t.Fatalf("ore given up %v, want %v", gaveUp, tt.gives)
			}
			if tt.gives && slices.Contains(clicked, lootA) {
				t.Fatalf("picked up %v while the ore is given up", clicked)
			}
		})
	}
}

// Features: party, trade, workshop.
//
// A workshop takes the crafting items a mate hands it by trade and nothing
// else: it accepts the request of the member whose hand-over the claims name
// as its own and no other's, cancels a trade that offers anything but crafting
// items or that would load it past the half-speed band, and confirms the
// member's offer once the member confirmed, within range.
func TestSpecPartyLootWorkshopTakes(t *testing.T) {
	ore := botclient.TradeItem{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}
	for _, tt := range []struct {
		name string
		row  botclient.TradeItem
		// gives is whether the claims name the member's hand-over, to whom
		// (0: this workshop), confirms whether the workshop confirms it.
		gives, confirms bool
		to              int32
		// weight and load of the workshop: it cancels a trade that loads it
		// past the band once the member confirmed.
		weight, load int32
		// far is where the member stands, the origin when not set.
		far *botclient.Point
	}{
		{name: "crafting items of a member that hands over", row: ore, gives: true, confirms: true},
		{name: "anything else cancels", row: botclient.TradeItem{ObjectID: plOreObj, TemplateID: adenaTemplate, Count: 3}, gives: true},
		{name: "no hand-over is declared"},
		{name: "a hand-over to another workshop", to: psTalbotID, gives: true},
		{name: "past the half-speed band cancels", row: ore, gives: true, weight: 100, load: 500},
		{name: "a member out of range waits", row: ore, gives: true, confirms: true, far: &pfFar},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			s := plWorkshop(t, ground, botclient.LootFindersKeepers, tt.weight, tt.load)
			s.played(5 * time.Second)
			if tt.gives || tt.to != 0 {
				to := cmp.Or(tt.to, selfID)
				ground.Give(leaderID, to, []int32{botclient.WorkshopOre}, s.now.Add(2*time.Minute))
			}
			s.feed(botclient.SendTradeRequest{SenderID: leaderID})
			accepts := tt.gives && tt.to == 0
			s.want(5*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: accepts})
			if !accepts {
				return
			}
			if tt.far != nil {
				s.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: *tt.far})
			}
			s.feed(botclient.TradeStart{PartnerID: leaderID}, botclient.TradeOtherAdd{Item: tt.row})
			if tt.far == nil && !tt.confirms && tt.weight == 0 {
				s.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
				return
			}
			// It waits for the member to confirm, and for the member to be in range.
			if fs := s.plPlay(5 * time.Second); fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
				t.Fatal("the workshop confirmed before the member")
			}
			s.feed(botclient.TradePressOtherOk{})
			if tt.weight > 0 {
				s.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
				return
			}
			if tt.far != nil {
				if fs := s.plPlay(5 * time.Second); fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
					t.Fatal("the workshop confirmed with the member out of range")
				}
				s.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: 50}})
			}
			s.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
		})
	}
}

// Features: party, trade, crafting, fares.
//
// A hand-over that fails keeps what is owed aside, whatever failed: a workshop
// the member lost sight of (no request goes out), or trades the workshop does
// not settle (the second request follows the first, and the second failing ends
// it). The give-up names the step and why.
func TestSpecPartyLootHandOverFails(t *testing.T) {
	for _, tt := range []struct {
		name string
		// fails plays the hand-over to its end after the party's.
		fails func(l *logged)
		want  []string
		why   string
		// requests are the trade requests the member sends.
		requests int
	}{
		{
			name: "the workshop out of sight", want: []string{"walk/unreachable"}, why: "the workshop out of sight",
			fails: func(l *logged) { l.plPlay(10 * time.Second) },
		},
		{
			name: "trades that do not settle", want: []string{"request/unsettled"}, why: "trade not settled", requests: 2,
			fails: func(l *logged) {
				for range 2 {
					l.until(30*time.Second, botwire.ClientTradeRequest{ObjectID: leaderID})
					l.feed(botclient.TradeStart{PartnerID: leaderID}, botclient.SendTradeDone{})
				}
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			l := plMember(t, ground)
			l.plKeep(ground, 2*time.Second)
			l.feed(plOre(3))
			l.plKeep(ground, 2*time.Second)
			if tt.requests == 0 {
				l.feed(botclient.DeleteObject{ObjectID: leaderID})
			}
			l.feed(botclient.PartySmallWindowDeleteAll{})
			tt.fails(l)
			if got := l.gaveUps("craftgive"); !slices.Equal(got, tt.want) {
				t.Fatalf("give-ups %v, want %v", got, tt.want)
			}
			if why := l.record("party loot: crafting hand-over over")["why"]; why != tt.why {
				t.Fatalf("the hand-over is over for %v, want %v", why, tt.why)
			}
			if aside := l.record("party loot: crafting items kept aside for a later hand-over"); aside["workshop"] != float64(leaderID) {
				t.Fatalf("kept aside %v, want the ore for the workshop", aside)
			}
		})
	}
}

// Features: party, trade, crafting, shop, fares.
//
// What a failed hand-over keeps aside is no junk: the merchant visit that
// sells the bot's other junk leaves the kept ore in its pack, where the same
// ore with no keep is sold with it.
func TestSpecPartyLootAsideIsNotSold(t *testing.T) {
	ore := stack(plOreObj, botclient.WorkshopOre, 3)
	for _, tt := range []struct {
		name string
		kept bool
		want []botclient.Item
	}{
		{name: "kept aside for the workshop", kept: true, want: []botclient.Item{skins}},
		{name: "no keep", want: []botclient.Item{skins, ore}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			cfg := shopRowConfig(t)
			cfg.Ground = ground
			botclient.WithWorkshopRecipes(cfg.Travel)
			l := newLogged(t, cfg)
			held := []botclient.Item{adena(5000), potions(20), spirits(100), skins}
			if !tt.kept {
				held = append(held, ore)
			}
			l.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(held...), leader)
			if tt.kept {
				l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: botclient.LootFindersKeepers, Members: []botclient.PartyMember{leaderRow}})
				l.plKeep(ground, 2*time.Second)
				l.feed(itemGained(plOreObj, botclient.WorkshopOre, 3))
				l.plKeep(ground, 2*time.Second)
				// The workshop is out of sight when the party ends: the hand-over
				// fails at once and the ore is kept aside.
				l.feed(botclient.DeleteObject{ObjectID: leaderID}, botclient.PartySmallWindowDeleteAll{})
				l.plPlay(10 * time.Second)
				if aside := l.record("party loot: crafting items kept aside for a later hand-over"); aside["items"] != float64(1) {
					t.Fatalf("kept aside %v, want the ore", aside)
				}
			}
			// The potions run out, and the grocer is in sight: a visit.
			l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: potions(20)}}}, grocerInSight)
			l.selectsMerchant()
			l.talksToMerchant()
			l.feed(merchantPage(grocerID, grocerList))
			l.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: sellLink(grocerID)})
			l.feed(sellWindow(skins, ore))
			l.wantShop(5*time.Second, sale(tt.want...))
		})
	}
}

// plTown is where the board's town stands: the landing of the gatekeeper's
// trip.
var plTown = botclient.Point{X: botclient.TravelDest}

// plListed is a workshop listed on the board at a place.
type plListed struct {
	owner int32
	at    botclient.Point
}

// plOtherTown is a second town of the board, far from plTown.
var plOtherTown = botclient.Point{X: 50000}

// plBoardMember is a member of the workshop's party that, after its party
// ended and its hand-over failed (the workshop out of sight), keeps the ore it
// gained aside, and then runs out of potions: its supply trip walks to the
// gatekeeper and lands in the town of board, with the workshop listed there
// next to the workshops of listed. The potions' stack and the gatekeeper's
// are those of arrivesByGatekeeper.
func plBoardMember(t *testing.T, board *botclient.StoreRegistry, listed ...plListed) (*logged, *botclient.GroundClaims) {
	t.Helper()
	const potion, coin int32 = 0x30000001, 0x30000002
	ground := botclient.NewGroundClaims()
	cfg := supplyConfig(t)
	cfg.Ground, cfg.Market = ground, board
	// A bot whose party leader is gone waits for it before its trip (rule
	// leader); the party's end is the workshop's here, not a wait.
	cfg.Persona.Recover.LeaderWait = 0
	botclient.WithWorkshopRecipes(cfg.Travel)
	l := newLogged(t, cfg)
	self := me(0, 5, 0)
	self.Pos, self.MaxLoad = botclient.GateFrom, 100000
	near := leader
	near.Pos = botclient.Point{X: botclient.GateFrom.X + 50}
	l.enter(self, itemGained(coin, adenaTemplate, 5000), itemGained(potion, botclient.LesserPotion, 20), near,
		botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: botclient.LootFindersKeepers, Members: []botclient.PartyMember{leaderRow}})
	l.plKeep(ground, 2*time.Second)
	l.feed(plOre(3))
	l.plKeep(ground, 2*time.Second)
	l.feed(botclient.DeleteObject{ObjectID: leaderID}, botclient.PartySmallWindowDeleteAll{})
	l.plPlay(10 * time.Second)
	if aside := l.record("party loot: crafting items kept aside for a later hand-over"); aside["items"] != float64(1) {
		t.Fatalf("kept aside %v, want the ore", aside)
	}
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: potion, TemplateID: botclient.LesserPotion}}}})
	l.asksGatekeeperList()
	l.asksGatekeeperTown()
	for _, w := range listed {
		botclient.BoardPublish(t, board, w.at, botclient.BoardWorkshopAt(w.owner, 5), l.now)
	}
	l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: plTown})
	return l, ground
}

// Features: party, trade, crafting, market, trip, fares.
//
// A member whose hand-over did not settle posts what it keeps aside on the
// market board at its next town visit, at price 0, naming its workshop as the
// only crafter, when that workshop has a listing in that town. With no listing
// of it there, a listing of another workshop there or its listing in another
// town, there is no post.
func TestSpecPartyLootPostsTheKeptOre(t *testing.T) {
	for _, tt := range []struct {
		name   string
		listed []plListed
		posts  bool
	}{
		{name: "the workshop listed in the town", listed: []plListed{{leaderID, plTown}}, posts: true},
		{name: "no listing"},
		{name: "another workshop listed in the town", listed: []plListed{{psTalbotID, plTown}}},
		{name: "the workshop listed in another town", listed: []plListed{{leaderID, plOtherTown}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			board := botclient.NewStoreRegistry([]botclient.Point{plTown, plOtherTown}, nil, 5, 150)
			l, _ := plBoardMember(t, board, tt.listed...)
			l.plPlay(20 * time.Second)
			posts := board.CraftPosts(l.now)
			if !tt.posts {
				if len(posts) != 0 {
					t.Fatalf("posts %+v, want none", posts)
				}
				return
			}
			want := botclient.CraftPost{Customer: selfID, Crafters: []int32{leaderID}, Rows: []botclient.BoardRow{{Item: botclient.WorkshopOre, Count: 3}}, State: "posted"}
			if len(posts) != 1 || !reflect.DeepEqual(posts[0], want) {
				t.Fatalf("posts %+v, want %+v", posts, want)
			}
		})
	}
}

// plBoardReady is a member that posted its kept ore on the board, whose
// workshop stands ready beside it in town, with its trade request sent and the
// trade open with its ore offered.
func plBoardReady(t *testing.T) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	board := botclient.NewStoreRegistry([]botclient.Point{plTown}, nil, 5, 150)
	l, _ := plBoardMember(t, board, plListed{leaderID, plTown})
	l.plPlay(20 * time.Second)
	if !board.StandReady(selfID, leaderID, plTown, l.now) {
		t.Fatalf("no post to claim: %+v", board.CraftPosts(l.now))
	}
	standing := leader
	standing.Pos = botclient.Point{X: plTown.X + 30}
	l.feed(standing)
	req := botwire.ClientTradeRequest{ObjectID: leaderID}
	// Within the request's life on the server, which the window answers.
	fs := l.plPlay(10 * time.Second)
	if n, rules := fs.count(req), fs.rulesOf(req); n != 1 || rules[0] != "handover" {
		t.Fatalf("%d trade requests by %v, want one by handover", n, rules)
	}
	l.feed(botclient.TradeStart{PartnerID: leaderID, Items: []botclient.TradeItem{plOreRow(3)}})
	return l, board
}

// Features: party, trade, crafting, market, trip, fares.
//
// The member's side of a posted crafting hand-over once its workshop stands
// ready: one trade request to it (rule handover), one add of the row, its
// confirm after the workshop's and within the trade's range; the settled trade
// ends the keep (handed) and marks the post done.
func TestSpecPartyLootBoardHandOverTrade(t *testing.T) {
	l, board := plBoardReady(t)
	l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: plOreObj, Count: 3})
	l.feed(botclient.TradeOwnAdd{Item: plOreRow(3)})
	if fs := l.plPlay(5 * time.Second); fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
		t.Fatal("the member confirmed before the workshop")
	}
	// The workshop confirms, standing out of range: the member waits for it.
	l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: plTown.X + 315}}, botclient.TradePressOtherOk{})
	if fs := l.plPlay(5 * time.Second); fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
		t.Fatal("the member confirmed with its workshop out of range")
	}
	l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: plTown.X + 30}})
	l.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.SendTradeDone{Success: true},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}}}})
	if why := l.record("party loot: crafting items no longer kept aside")["why"]; why != "handed" {
		t.Fatalf("the keep ended for %v, want handed", why)
	}
	if posts := board.CraftPosts(l.now); len(posts) != 1 || posts[0].State != "done" {
		t.Fatalf("posts %+v, want the post done", posts)
	}
}

// Features: party, trade, crafting, market, trip, fares.
//
// A member cancels a crafting hand-over's trade when its workshop offers
// anything; the trade that does not settle leaves the keep standing and the
// post ready, for the next try.
func TestSpecPartyLootBoardHandOverCancels(t *testing.T) {
	l, board := plBoardReady(t)
	l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: plOreObj, Count: 3})
	l.feed(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 900, TemplateID: adenaTemplate, Count: 1}})
	l.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
	l.feed(botclient.SendTradeDone{})
	if posts := board.CraftPosts(l.now); len(posts) != 1 || posts[0].State == "done" {
		t.Fatalf("posts %+v after a trade that did not settle, want the post not done", posts)
	}
	if n := l.count("party loot: crafting items no longer kept aside"); n != 0 {
		t.Fatalf("%d ends of the keep after a trade that did not settle, want none", n)
	}
}

// plCrafter is a workshop on its town spell's sessions step over board, with
// no keeper to look at and nothing to craft, so that its sessions start at once
// and it claims a post that names it; the member that posts stands in sight at
// the leader's place. weight is the weight of an ore, load how loaded the
// workshop is of a capacity of 1000.
func plCrafter(t *testing.T, board *botclient.StoreRegistry, weight, load int32) *logged {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Market, cfg.Stores = board, board
	if weight > 0 {
		botclient.SetWeights(cfg.Travel, map[int32]int32{botclient.WorkshopOre: weight, botclient.WorkshopGem: weight})
	}
	self := me(botclient.DwarvenFighterID, 20, 0)
	self.Load, self.MaxLoad = load, 1000
	l := newLogged(t, cfg)
	l.skipsUndecoded = true
	l.enter(workshopBurst(workshopBook(), nil, self, leader)...)
	return l
}

// plBoardPost is the board of the town at the origin, the member's post of
// rows for crafter on it.
func plBoardPost(t *testing.T, crafter int32, rows ...botclient.BoardRow) *botclient.StoreRegistry {
	t.Helper()
	board := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	if !board.PostCraftRows(leaderID, crafter, botclient.Point{}, specStart, rows...) {
		t.Fatal("the origin is in no town of the board")
	}
	return board
}

// Features: party, trade, crafting, workshop, market.
//
// A workshop in its sessions step claims a member's crafting hand-over that
// names it and whose rows are all crafting items it can take without a load
// past the half-speed band: the board shows it ready and the workshop opens no
// store meanwhile. A post it cannot take stays posted: one naming another
// workshop, one with a row that is no crafting item, one that would overload it.
func TestSpecPartyLootWorkshopClaimsCraftHandOver(t *testing.T) {
	ore, gem := botclient.BoardRow{Item: botclient.WorkshopOre, Count: 3}, botclient.BoardRow{Item: botclient.WorkshopGem, Count: 2}
	for _, tt := range []struct {
		name         string
		crafter      int32
		rows         []botclient.BoardRow
		weight, load int32
		claims       bool
	}{
		{name: "an ore", crafter: selfID, rows: []botclient.BoardRow{ore}, claims: true},
		{name: "an ore and a gem", crafter: selfID, rows: []botclient.BoardRow{ore, gem}, claims: true},
		{name: "a row that is no crafting item", crafter: selfID, rows: []botclient.BoardRow{ore, {Item: adenaTemplate, Count: 10}}},
		{name: "a post naming another workshop", crafter: psTalbotID, rows: []botclient.BoardRow{ore}},
		{name: "a load past the half-speed band", crafter: selfID, rows: []botclient.BoardRow{ore}, weight: 100, load: 500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			board := plBoardPost(t, tt.crafter, tt.rows...)
			l := plCrafter(t, board, tt.weight, tt.load)
			fs := l.plPlay(time.Minute)
			posts := board.CraftPosts(l.now)
			if len(posts) != 1 || (posts[0].State == "ready") != tt.claims || (posts[0].State == "posted") == tt.claims {
				t.Fatalf("posts %+v, want a claim %v", posts, tt.claims)
			}
			open := botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
			if opened := fs.countRaw(open) > 0; opened == tt.claims {
				t.Fatalf("workshop opened a store: %v, want %v", opened, !tt.claims)
			}
		})
	}
}

// plClaimed is a workshop (an ore weighs 100 of its 1000, and a gem too) that
// claimed the member's post of three ore and two gems and stands ready, loaded
// with load by the time the member asks for the trade, which it accepts, and
// the trade open with nothing in it.
func plClaimed(t *testing.T, load int32) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	board := plBoardPost(t, selfID, botclient.BoardRow{Item: botclient.WorkshopOre, Count: 3}, botclient.BoardRow{Item: botclient.WorkshopGem, Count: 2})
	l := plCrafter(t, board, 100, 0)
	l.plPlay(time.Minute)
	if posts := board.CraftPosts(l.now); len(posts) != 1 || posts[0].State != "ready" {
		t.Fatalf("posts %+v, want ready", posts)
	}
	if load > 0 {
		loaded := me(botclient.DwarvenFighterID, 20, 0)
		loaded.Load, loaded.MaxLoad = load, 1000
		l.feed(loaded)
	}
	l.feed(botclient.SendTradeRequest{SenderID: leaderID})
	l.want(10*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: true})
	l.feed(botclient.TradeStart{PartnerID: leaderID})
	return l, board
}

// Features: party, trade, crafting, workshop, market.
//
// A workshop that claimed a crafting hand-over takes the rows of its post and
// nothing else: it offers nothing, confirms once every row is in, once, and
// the settled trade marks the post done; an item or a count the post does not
// name, an offer of its own, or a load past the half-speed band cancels the
// trade, and a member out of range is waited for.
func TestSpecPartyLootWorkshopTakesCraftHandOver(t *testing.T) {
	oreRow, gemRow := plOreRow(3), plGemRow(2)
	confirm := botwire.ClientTradeDone{Confirm: true}
	cancel := botwire.ClientTradeDone{Confirm: false}
	t.Run("every row in", func(t *testing.T) {
		l, board := plClaimed(t, 0)
		l.feed(botclient.TradeOtherAdd{Item: oreRow})
		if fs := l.plPlay(10 * time.Second); fs.count(confirm) != 0 {
			t.Fatal("the workshop confirmed with a row missing")
		}
		l.feed(botclient.TradeOtherAdd{Item: gemRow})
		l.want(10*time.Second, "prompt", confirm)
		if fs := l.plPlay(20 * time.Second); fs.count(confirm) != 0 {
			t.Fatal("the workshop confirmed twice")
		}
		l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{}, botclient.SendTradeDone{Success: true},
			botclient.InventoryUpdate{Changes: []botclient.ItemChange{
				{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}},
				{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: plGemObj, TemplateID: botclient.WorkshopGem, Count: 2}},
			}})
		if posts := board.CraftPosts(l.now); len(posts) != 1 || posts[0].State != "done" {
			t.Fatalf("posts %+v, want the post done", posts)
		}
	})
	for _, tt := range []struct {
		name string
		play func(l *logged)
	}{
		{"an item the post does not name", func(l *logged) {
			l.feed(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 900, TemplateID: adenaTemplate, Count: 10}})
		}},
		{"more of an item than the post names", func(l *logged) { l.feed(botclient.TradeOtherAdd{Item: plOreRow(4)}) }},
		{"an offer of its own", func(l *logged) {
			l.feed(botclient.TradeOwnAdd{Item: botclient.TradeItem{ObjectID: 901, TemplateID: adenaTemplate, Count: 1}})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := plClaimed(t, 0)
			tt.play(l)
			l.want(10*time.Second, "prompt", cancel)
		})
	}
	t.Run("a load past the band", func(t *testing.T) {
		l, _ := plClaimed(t, 300)
		l.feed(botclient.TradeOtherAdd{Item: oreRow}, botclient.TradeOtherAdd{Item: gemRow})
		l.want(10*time.Second, "prompt", cancel)
	})
	t.Run("the member out of range", func(t *testing.T) {
		l, _ := plClaimed(t, 0)
		l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: pfFar}, botclient.TradeOtherAdd{Item: oreRow}, botclient.TradeOtherAdd{Item: gemRow})
		if fs := l.plPlay(10 * time.Second); fs.count(confirm) != 0 {
			t.Fatal("the workshop confirmed with the member out of range")
		}
		l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: 50}})
		l.want(10*time.Second, "prompt", confirm)
	})
}

// Features: party, trade, crafting, market, trip, fares.
//
// A member's post stands only while it carries every row: once it holds less
// than it posted (it spent some of the ore), it drops its hand-over and sends
// the workshop no trade request.
func TestSpecPartyLootBoardPostLapses(t *testing.T) {
	board := botclient.NewStoreRegistry([]botclient.Point{plTown}, nil, 5, 150)
	l, _ := plBoardMember(t, board, plListed{leaderID, plTown})
	l.plPlay(20 * time.Second)
	if posts := board.CraftPosts(l.now); len(posts) != 1 {
		t.Fatalf("posts %+v, want one", posts)
	}
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: botclient.Item{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 2}}}})
	if !board.StandReady(selfID, leaderID, plTown, l.now) {
		t.Fatalf("no post to claim: %+v", board.CraftPosts(l.now))
	}
	standing := leader
	standing.Pos = botclient.Point{X: plTown.X + 30}
	l.feed(standing)
	if fs := l.plPlay(time.Minute); fs.count(botwire.ClientTradeRequest{ObjectID: leaderID}) != 0 {
		t.Fatal("the member asks for a trade of rows it no longer carries")
	}
}
