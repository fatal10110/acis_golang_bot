package botclient_test

// A merchant's page that does not lead on: the rental and the exchange give
// the visit up, count it and shun the merchant for the rest the errand takes.

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: multisell.
//
// A merchant's first page without the link the list needs (a page of another
// level, another merchant's) ends the visit as given up with no link, and a
// link the server never answers ends it after the reply timeout as
// unanswered; both shun the merchant, who is visited again after the rest.
func TestSpecMultisellLinks(t *testing.T) {
	const noLink = `<html><body>Nothing for you.</body></html>`
	tests := []struct {
		name   string
		rule   string
		visit  func(t *testing.T, cfg botclient.BrainConfig) *spec
		cfg    func(t *testing.T) botclient.BrainConfig
		obj    int32
		page   botclient.NpcHtmlMessage
		link   string
		silent bool
		gaveUp map[string]uint64
	}{
		{
			name: "rental: a page without the link", rule: "shadow", obj: botclient.ShadowMerchantObj,
			cfg:   func(t *testing.T) botclient.BrainConfig { return msConfig(t, botclient.ShadowTravel()) },
			visit: msRentalVisit, page: botclient.NpcHtmlMessage{ObjectID: botclient.ShadowMerchantObj, HTML: noLink},
			gaveUp: map[string]uint64{"shadow/page/no_link": 1},
		},
		{
			name: "rental: the link unanswered", rule: "shadow", obj: botclient.ShadowMerchantObj,
			cfg:   func(t *testing.T) botclient.BrainConfig { return msConfig(t, botclient.ShadowTravel()) },
			visit: msRentalVisit, page: botclient.ShadowPage, link: "Multisell_Shadow", gaveUp: map[string]uint64{"shadow/link/unanswered": 1},
		},
		{
			name: "exchange: a page without the link", rule: "exchange", obj: botclient.DualSmithObj,
			cfg:   func(t *testing.T) botclient.BrainConfig { return msConfig(t, botclient.DualTravel()) },
			visit: msDualVisit, page: botclient.NpcHtmlMessage{ObjectID: botclient.DualSmithObj, HTML: noLink},
			gaveUp: map[string]uint64{"exchange/page/no_link": 1},
		},
		{
			name: "exchange: the link unanswered", rule: "exchange", obj: botclient.DualSmithObj,
			cfg:   func(t *testing.T) botclient.BrainConfig { return msConfig(t, botclient.DualTravel()) },
			visit: msDualVisit, page: botclient.DualPage, link: "Link common/duals_01.htm", gaveUp: map[string]uint64{"exchange/link/unanswered": 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, reg := msMetered(tt.cfg(t))
			s := tt.visit(t, cfg)
			s.feed(tt.page)
			if tt.link != "" {
				s.msWant(tt.rule, 10*time.Second, msBypass(tt.obj, tt.link))
			}
			if !s.msSilent(tt.rule, msRestNothing-time.Minute) {
				t.Fatal("a frame of the errand within the rest")
			}
			if got := msGiveUps(reg, s.now); !maps.Equal(got, tt.gaveUp) {
				t.Fatalf("give-ups = %v, want %v", got, tt.gaveUp)
			}
			s.msWant(tt.rule, 12*time.Minute, botwire.ClientAction{ObjectID: tt.obj})
		})
	}
}

func msRentalVisit(t *testing.T, cfg botclient.BrainConfig) *spec {
	t.Helper()
	return msRental(t, cfg, msAdena(200000), msWeapon(220, botclient.MultisellArtisansSword, true))
}

func msDualVisit(t *testing.T, cfg botclient.BrainConfig) *spec {
	t.Helper()
	return msDual(t, cfg, msDualReady()...)
}

// Features: warehouse.
//
// A keeper whose pages link no private warehouse (the clan links only) is
// marked as having none for a private request: the request ends as
// unreachable and counted as given up with no link, no clan link taken, and
// the next private request finds no other keeper to walk to.
func TestSpecWarehousePrivateWithoutLink(t *testing.T) {
	req := botclient.WarehouseRequest{Private: true, Reach: 1000, Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}
	asks := &whAsks{reqs: []botclient.WarehouseRequest{req, req}}
	cfg, reg := whMetered(whConfig(t, asks))
	s := whBot(t, cfg, whSelf(true), whItems()...)
	s.feed(whPage("DepositC", "WithdrawC"))
	if !s.whSilent(whOpenGap - 10*time.Second) {
		t.Fatal("a link or a click after a page with no private warehouse link")
	}
	// The keeper is marked: the next private request finds no other to walk to.
	if got, want := whGiveUps(reg, s.now), map[string]uint64{"warehouse/page/no_link": 1, "warehouse/start/no_npc": 1}; !maps.Equal(got, want) {
		t.Fatalf("give-ups = %v, want %v", got, want)
	}
}
