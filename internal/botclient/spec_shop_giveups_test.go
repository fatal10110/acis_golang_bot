package botclient_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	otherSellerID   int32 = 0x20000041
	otherSellerList int32 = 900
)

// sellerConfig is shopConfig with the travel map built as the game builds it,
// from a datapack of the grocer and another seller of template npc and type
// typ, whose list sells the same potion, and of pages, the html directory's
// files by name (none for no directory).
func sellerConfig(t *testing.T, npc int32, typ string, pages map[string]string) botclient.BrainConfig {
	t.Helper()
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		NPCs:      map[int32]datapack.NPC{grocerNPC: {ID: grocerNPC, Type: "Merchant"}, npc: {ID: npc, Type: typ}},
		BuyLists: []datapack.BuyList{grocerBuyList, {ID: otherSellerList, NPCID: npc, Products: []datapack.Product{
			{ItemID: botclient.LesserPotion, Price: 50},
		}}},
	}
	if pages != nil {
		dir := t.TempDir()
		for name, body := range pages {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("<html><body>"+body+"</body></html>"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		html, _, err := sharedxml.LoadHTML(dir)
		if err != nil {
			t.Fatal(err)
		}
		dp.HTML = html
	}
	cfg := shopConfig(t)
	cfg.Travel = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	return cfg
}

func pageLink(cmd string) string {
	return `<a action="bypass -h npc_%objectId%_` + cmd + `">` + cmd + `</a><br>`
}

// Features: shop.
//
// A visit goes past a seller the bot could get nothing from, though it is
// nearer than the grocer: a castle's or a hall's NPC, a merchant whose page
// does not link its list, and, with only junk to sell, one whose page does
// not buy (#1259).
func TestSpecShopSellerChoice(t *testing.T) {
	grocerPage := pageLink("Buy "+strconv.Itoa(int(grocerList))) + pageLink("Sell")
	ticketPage := pageLink("Buy " + strconv.Itoa(int(otherSellerList)))
	grocerPages := func(other string) map[string]string {
		return map[string]string{"merchant/30004.htm": grocerPage, "merchant/30047.htm": other}
	}
	tests := []struct {
		name  string
		npc   int32
		typ   string
		pages map[string]string
		items []botclient.Item
		want  int32
	}{
		{name: "a chamberlain, a potion wanted", npc: 35142, typ: "CastleChamberlain", items: shopLow, want: grocerID},
		{name: "a chamberlain, only junk to sell", npc: 35142, typ: "CastleChamberlain", items: shopJunk, want: grocerID},
		{name: "a clan hall manager", npc: 35384, typ: "ClanHallManagerNpc", items: shopJunk, want: grocerID},
		{name: "a mercenary manager", npc: 35144, typ: "MercenaryManagerNpc", items: shopJunk, want: grocerID},
		{name: "a manor manager", npc: 35644, typ: "ManorManagerNpc", items: shopLow, want: grocerID},
		{name: "a page without the list's link", npc: 30047, typ: "Merchant", pages: grocerPages(pageLink("Sell")), items: shopLow, want: grocerID},
		{name: "a page that buys nothing, only junk to sell", npc: 30047, typ: "Merchant", pages: grocerPages(ticketPage), items: shopJunk, want: grocerID},
		{name: "a page that buys nothing, a potion wanted", npc: 30047, typ: "Merchant", pages: grocerPages(ticketPage), items: shopLow, want: otherSellerID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, sellerConfig(t, tc.npc, tc.typ, tc.pages))
			s.meetsMerchant(leader, carrying(tc.items...), botclient.NPCInfo{ObjectID: otherSellerID, NPCID: tc.npc, Pos: botclient.Point{X: 60}})
			s.wantShop(10*time.Second, botwire.ClientAction{ObjectID: tc.want})
		})
	}
}

// Features: shop.
//
// A sell link is sent as the page writes it: the server reads it in any case,
// its whitelist only as written.
func TestSpecShopSellLinkCase(t *testing.T) {
	s := newSpec(t, shopRowConfig(t))
	s.meetsMerchant(leader, carrying(shopJunk...))
	s.selectsMerchant()
	s.talksToMerchant()
	cmd := "npc_" + strconv.Itoa(int(grocerID)) + "_sell"
	s.feed(botclient.NpcHtmlMessage{ObjectID: grocerID, HTML: `<html><body><a action="bypass -h ` + cmd + `">Sell</a></body></html>`})
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: cmd})
}

// Features: shop.
//
// A page that opens after the bot came to want nothing on it ends the visit
// without a give-up, and the merchant is visited again as soon as a visit is
// due. A page without the link the visit came for is given up and the
// merchant left alone longer.
func TestSpecShopPageWithNothingToAsk(t *testing.T) {
	tests := []struct {
		name   string
		met    bool
		page   botclient.NpcHtmlMessage
		gaveUp uint64
	}{
		{name: "the want is met before the page", met: true, page: merchantPage(grocerID, grocerList)},
		{name: "the page lacks the list's link", page: merchantPage(grocerID), gaveUp: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
			cfg := shopRowConfig(t)
			cfg.Metrics = reg.NewBot()
			s := newSpec(t, cfg)
			s.meetsMerchant(leader, carrying(shopLow...))
			s.selectsMerchant()
			s.talksToMerchant()
			if tc.met {
				s.feed(carrying(adena(5000), potions(20), spirits(100)))
			}
			s.feed(tc.page)
			s.shopSends(time.Second, false)
			s.feed(carrying(shopLow...))
			// Past shopRetry, short of the time a failed merchant is left
			// alone.
			s.shopSends(8*time.Minute, tc.gaveUp == 0)
			if got := reg.Collect(s.now).ErrandGiveUps["shop/page/no_link"]; got != tc.gaveUp {
				t.Fatalf("pages given up = %d, want %d", got, tc.gaveUp)
			}
		})
	}
}

// shopSends plays s on for d and fails the spec unless rule "shop" wrote a
// frame in it exactly when want says so.
func (s *spec) shopSends(d time.Duration, want bool) {
	s.t.Helper()
	sent := s.played(d)
	got := slices.ContainsFunc(sent, func(f botclient.Sent) bool { return f.Rule == "shop" })
	if got != want {
		s.t.Fatalf("the shop wrote a frame within %s = %t, want %t", d, got, want)
	}
}
