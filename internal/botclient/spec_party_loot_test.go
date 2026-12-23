package botclient_test

// The crafting loot of a finders keepers party (partyloot.go, #1008, #1020):
// the workshop of the party keeps the crafting drops, a member leaves them on
// the ground for it while it is near, and hands it what it gained of them when
// the workshop leaves or the party ends, by one trade. A hand-over that does
// not settle keeps what is owed aside. The workshop is a mate of the bot under
// test, standing for its lease on the process's GroundClaims (the claim a
// second driver would make).

import (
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

// plMember is a bot that joined the finders keepers party of Leader, the
// workshop of the process (its lease is renewed by plKeep), on the
// workshop travel map whose recipes take the ore.
func plMember(t *testing.T, ground *botclient.GroundClaims) *logged {
	t.Helper()
	cfg := specConfig()
	cfg.Ground = ground
	cfg.Travel = botclient.WorkshopTravel(nil)
	// It picks up what it sees, so that a drop it leaves lying is its rule's.
	cfg.Persona.Loot.Ground = botclient.GroundAny
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0), leader)
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: botclient.LootFindersKeepers, Members: []botclient.PartyMember{leaderRow}})
	return l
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

// Features: party, trade, crafting.
//
// A member of a finders keepers party whose mate is a workshop leaves the
// crafting drops lying near that workshop for it, and takes any other item
// and the drops the workshop gave up (too heavy for it) or has no lease for.
func TestSpecPartyLootLeavesCraftingForWorkshop(t *testing.T) {
	ore := lies(lootA, botclient.WorkshopOre, 20)
	for _, tt := range []struct {
		name string
		item botclient.GroundItem
		// keeper is whether the workshop holds its lease; gaveUp that it
		// gave the item up.
		keeper, gaveUp bool
		// leaves is whether the workshop's lease runs out once the drop
		// lies left for it.
		leaves bool
		takes  bool
	}{
		{name: "a crafting drop near the workshop", item: ore, keeper: true},
		{name: "a drop that is no crafting item", item: lies(lootA, adenaTemplate, 20), keeper: true, takes: true},
		{name: "a drop the workshop gave up", item: ore, keeper: true, gaveUp: true, takes: true},
		{name: "the workshop leaves its lease", item: ore, keeper: true, leaves: true, takes: true},
		{name: "no workshop in the party", item: ore, takes: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			l := plMember(t, ground)
			if tt.keeper {
				l.plKeep(ground, 2*time.Second)
				if w := l.record("party loot: leaving crafting drops for the workshop")["workshop"]; w != float64(leaderID) {
					t.Fatalf("leaves drops for %v, want the workshop %d", w, leaderID)
				}
			}
			l.feed(seen(tt.item))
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

// Features: party, trade, crafting.
//
// A member that gained crafting items while its workshop mate was in the party
// hands them over by one trade when the party ends: it asks the workshop to
// trade (within its reach, one request), adds what it owes in one row and
// confirms; the hand-over is over once the trade settles.
func TestSpecPartyLootHandsOverToWorkshop(t *testing.T) {
	ground := botclient.NewGroundClaims()
	l := plMember(t, ground)
	l.plKeep(ground, 2*time.Second)
	l.feed(plOre(3))
	l.plKeep(ground, 2*time.Second)
	l.feed(botclient.PartySmallWindowDeleteAll{})
	fs := l.plPlay(10 * time.Second)
	if w := l.record("party loot: handing crafting items to the workshop"); w["workshop"] != float64(leaderID) || w["items"] != float64(1) {
		t.Fatalf("the hand-over %v, want one item of the workshop %d", w, leaderID)
	}
	req := botwire.ClientTradeRequest{ObjectID: leaderID}
	if n, rules := fs.count(req), fs.rulesOf(req); n != 1 || rules[0] != "craftgive" {
		t.Fatalf("%d trade requests by %v, want one by craftgive", n, rules)
	}
	l.feed(botclient.TradeStart{PartnerID: leaderID, Items: []botclient.TradeItem{{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}}})
	l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: plOreObj, Count: 3})
	l.feed(botclient.TradeOwnAdd{Item: botclient.TradeItem{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}})
	l.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{}, botclient.SendTradeDone{Success: true},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}}}})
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

// Features: party, trade, crafting.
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

// plWorkshop is the workshop persona, a member of the finders keepers party of
// Leader, which stands in sight; the claims are the process's.
func plWorkshop(t *testing.T, ground *botclient.GroundClaims) *spec {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Ground = ground
	return workshopEnter(t, cfg, workshopBook(), nil, leader,
		botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: botclient.LootFindersKeepers, Members: []botclient.PartyMember{leaderRow}})
}

// Features: party, trade, workshop.
//
// A workshop in a finders keepers party is its party's keeper: it holds its
// lease on the process's claims, which its mates read, and picks up the
// crafting drops lying in sight, not the other items. (A workshop picks the
// crafting drops up alone too: what the lease changes is its mates' side.)
func TestSpecPartyLootWorkshopKeeps(t *testing.T) {
	ground := botclient.NewGroundClaims()
	s := plWorkshop(t, ground)
	s.feed(seen(lies(lootA, botclient.WorkshopOre, 20)), seen(lies(lootB, stemTemplate, 25)))
	var clicked []int32
	for _, f := range s.played(30 * time.Second) {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && f.Rule == "loot" {
			if a, ok := p.(botwire.ClientAction); ok && !slices.Contains(clicked, a.ObjectID) {
				clicked = append(clicked, a.ObjectID)
			}
		}
	}
	if !ground.Keeper(selfID, s.now) {
		t.Fatal("the workshop holds no keeper lease")
	}
	if !slices.Equal(clicked, []int32{lootA}) {
		t.Fatalf("picked up %v, want the ore %d alone", clicked, lootA)
	}
}

// Features: party, trade, workshop.
//
// A workshop takes the crafting items a mate hands it by trade and nothing
// else: it accepts the request of the member whose hand-over the claims name
// and no other's, cancels a trade that offers anything but crafting items, and
// confirms the member's offer once the member confirmed.
func TestSpecPartyLootWorkshopTakes(t *testing.T) {
	ore := botclient.TradeItem{ObjectID: plOreObj, TemplateID: botclient.WorkshopOre, Count: 3}
	for _, tt := range []struct {
		name string
		row  botclient.TradeItem
		// gives is whether the claims name the member's hand-over.
		gives, confirms bool
	}{
		{name: "crafting items of a member that hands over", row: ore, gives: true, confirms: true},
		{name: "anything else cancels", row: botclient.TradeItem{ObjectID: plOreObj, TemplateID: adenaTemplate, Count: 3}, gives: true},
		{name: "no hand-over is declared"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ground := botclient.NewGroundClaims()
			s := plWorkshop(t, ground)
			s.played(5 * time.Second)
			if tt.gives {
				ground.Give(leaderID, selfID, []int32{botclient.WorkshopOre}, s.now.Add(2*time.Minute))
			}
			s.feed(botclient.SendTradeRequest{SenderID: leaderID})
			s.want(5*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: tt.gives})
			if !tt.gives {
				return
			}
			s.feed(botclient.TradeStart{PartnerID: leaderID}, botclient.TradeOtherAdd{Item: tt.row})
			if !tt.confirms {
				s.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
				return
			}
			// It waits for the member to confirm.
			if fs := s.plPlay(5 * time.Second); fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
				t.Fatal("the workshop confirmed before the member")
			}
			s.feed(botclient.TradePressOtherOk{})
			s.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
		})
	}
}

// Features: party, trade, crafting.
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
