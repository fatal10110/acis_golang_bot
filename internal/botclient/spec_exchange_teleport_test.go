package botclient_test

// A teleport that cuts a multisell visit short (shadowTeleported,
// exchangeTeleported): the merchant is left behind through no fault of its
// own, so it is not shunned and no rest follows.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: multisell.
//
// A bot at a merchant's page, teleported by a loading screen (and landed in
// another town), drops the visit: the merchant of that town is talked to at
// once, with no rest and no give-up counted, for the shadow rental and for
// the exchange alike. A fast teleport corrects the position in place and the
// visit goes on to the page's link.
func TestSpecMultisellTeleported(t *testing.T) {
	const town = 20000
	landing := botclient.Point{X: town}
	// merchant2 is the merchant of the town the bot lands in.
	const merchant2 int32 = 0x2000ff01
	tests := []struct {
		name  string
		rule  string
		visit func(t *testing.T, cfg botclient.BrainConfig) *spec
		cfg   func(t *testing.T) botclient.BrainConfig
		npc   int32
		page  botclient.Event
		link  string
		obj   int32
		self  botclient.UserInfo
	}{
		{
			name: "shadow rental", rule: "shadow", npc: botclient.ShadowMerchantNPC, obj: botclient.ShadowMerchantObj,
			cfg: func(t *testing.T) botclient.BrainConfig { return msConfig(t, botclient.ShadowTravel()) },
			visit: func(t *testing.T, cfg botclient.BrainConfig) *spec {
				return msRental(t, cfg, msAdena(200000), msWeapon(220, botclient.MultisellArtisansSword, true))
			},
			page: botclient.ShadowPage, link: "Multisell_Shadow", self: me(0, botclient.ShadowBand, 0),
		},
		{
			name: "exchange", rule: "exchange", npc: botclient.DualSmithNPC, obj: botclient.DualSmithObj,
			cfg: func(t *testing.T) botclient.BrainConfig { return msConfig(t, botclient.DualTravel()) },
			visit: func(t *testing.T, cfg botclient.BrainConfig) *spec {
				return msDual(t, cfg, msDualReady()...)
			},
			page: botclient.DualPage, link: "Link common/duals_01.htm", self: me(2, botclient.DualLevel, 0),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+"/loading screen", func(t *testing.T) {
			cfg, reg := msMetered(tt.cfg(t))
			s := tt.visit(t, cfg)
			s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: landing})
			landed := tt.self
			landed.Pos = landing
			s.feed(landed)
			// Longer than the reply the cut visit waited for: it gives up
			// and shuns its merchant, if it is not dropped.
			s.played(30 * time.Second)
			s.feed(botclient.NPCInfo{ObjectID: merchant2, NPCID: tt.npc, Pos: botclient.Point{X: town + 200}})
			s.msWant(tt.rule, time.Minute, botwire.ClientAction{ObjectID: merchant2, Origin: botwire.Point(landing)})
			if got := msGiveUps(reg, s.now); len(got) != 0 {
				t.Fatalf("give-ups = %v, want none", got)
			}
		})
		t.Run(tt.name+"/corrected in place", func(t *testing.T) {
			s := tt.visit(t, tt.cfg(t))
			s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 100}, Fast: true})
			s.feed(tt.page)
			s.msWant(tt.rule, 10*time.Second, msBypass(tt.obj, tt.link))
		})
	}
}

// Features: multisell, inspect.
//
// The panel's inspect carries the rental of a worn shadow weapon: its
// template, the mana left in minutes (counted down from the report that
// brought it), the permanent weapon kept in the bag, and whether the next
// visit renews it, which is when the mana is under the persona's renewal
// mark. A bot wearing a permanent weapon has none.
func TestSpecShadowInspection(t *testing.T) {
	kept := msWeapon(220, botclient.MultisellArtisansSword, false)
	// inspect enters the bot with items and answers the panel's inspect with
	// the item list it asks for.
	inspect := func(t *testing.T, items ...botclient.Item) (*spec, *botclient.ShadowInspection) {
		t.Helper()
		s := newSpec(t, msConfig(t, botclient.ShadowTravel()))
		list := botclient.ItemList{Items: items}
		s.enter(me(0, botclient.ShadowBand, 0), msExpertise(2), list)
		s.framesFor(5 * time.Second)
		ch := processInspect(s)
		if rule, p := s.next(time.Second); rule != "" || p != botwire.ClientPacket(botwire.ClientRequestItemList{}) {
			t.Fatalf("frame of the inspect = rule %q %#v, want RequestItemList of no rule", rule, p)
		}
		s.feed(list)
		return s, processInspection(t, ch).Shadow
	}
	t.Run("live", func(t *testing.T) {
		worn := botclient.ShadowWorn(200)
		_, got := inspect(t, kept, worn)
		want := botclient.ShadowInspection{TemplateID: worn.TemplateID, ManaLeft: 200, Kept: kept.TemplateID}
		if got == nil || *got != want {
			t.Fatalf("Shadow = %+v, want %+v", got, want)
		}
	})
	t.Run("due for renewal", func(t *testing.T) {
		if _, got := inspect(t, kept, botclient.ShadowWorn(100)); got == nil || !got.Renews {
			t.Fatalf("Shadow = %+v, want one that renews", got)
		}
	})
	t.Run("minutes pass", func(t *testing.T) {
		s, _ := inspect(t, kept, botclient.ShadowWorn(200))
		s.played(30 * time.Minute)
		// No item list answers it: the deadline does, with what the bot knows.
		ch := processInspect(s)
		s.framesFor(5 * time.Second)
		got := processInspection(t, ch).Shadow
		if got == nil || got.ManaLeft < 169 || got.ManaLeft > 170 {
			t.Fatalf("Shadow = %+v, want about 170 minutes left", got)
		}
	})
	t.Run("a permanent weapon", func(t *testing.T) {
		if _, got := inspect(t, msWeapon(220, botclient.MultisellArtisansSword, true)); got != nil {
			t.Fatalf("Shadow = %+v, want none", got)
		}
	})
}
