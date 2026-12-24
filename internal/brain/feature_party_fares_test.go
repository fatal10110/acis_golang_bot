package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPartyFaresHooks holds the hooks of the fares and the crafting hand-over to their wires: with the
// party and the trade on, the party sets trip's FareHold, loot's keeper hooks and the warehouse's
// CraftAside, and the trade's wire sets the trade's hooks of the party and the party's two hooks of the
// trade; with the party off the trade's hooks stay nil, its off answers; with the trade off the party's
// bot sends no trade request (Trading).
func TestPartyFaresHooks(t *testing.T) {
	on := placesRig(t, everyPlace(), namesAll(t)...)
	pt := peek[*party.Party](on.b, "party")
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h.FareHold == nil {
		t.Error("trip's FareHold is not set by the party")
	}
	if h := peek[*loot.Loot](on.b, "loot").Hooks(); h.KeeperTakes == nil || h.KeptForKeeper == nil || h.KeepForKeeper == nil || h.KeeperFits == nil || h.RequeueKept == nil {
		t.Error("a loot's keeper hook is not set by the party")
	}
	if h := peek[*warehouse.Warehouse](on.b, "warehouse").Hooks(); h.CraftAside == nil {
		t.Error("the warehouse's CraftAside is not set by the party")
	}
	h := peek[*trade.Trade](on.b, "trade").Hooks()
	if h.PartnerTaken == nil || h.Step == nil || h.Sent == nil || h.PostCraft == nil || h.CraftHandStep == nil ||
		h.CraftTakeStep == nil || h.CraftAsideStands == nil || h.CraftAsideDone == nil || h.TakesCraft == nil {
		t.Error("a trade's hook of the party's fares is not set by the trade's wire")
	}
	if ph := pt.Hooks(); !ph.Trading || ph.HandLive == nil {
		t.Error("the party's hooks of the trade are not set by the trade's wire")
	}
	tr := peek[*trade.Trade](on.b, "trade")
	if pt.Hooks().HandLive() {
		t.Error("a hand-over is live with none posted")
	}
	tr.Hand().Rows = []botwire.BuyRow{{Item: 1, Count: 1}}
	if !pt.Hooks().HandLive() {
		t.Error("the party does not see the trade's hand-over rows")
	}
	if h.PostCraft(t0) {
		t.Error("a crafting hand-over was posted with no post armed and nothing kept aside")
	}

	noParty := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureParty, botclient.FeaturePartyRooms)...)
	if h := peek[*trade.Trade](noParty.b, "trade").Hooks(); h.PartnerTaken != nil || h.Step != nil || h.Sent != nil || h.PostCraft != nil ||
		h.CraftHandStep != nil || h.CraftTakeStep != nil || h.CraftAsideStands != nil || h.CraftAsideDone != nil || h.TakesCraft != nil {
		t.Error("the trade's hooks of the fares are set with the party off")
	}

	noTrade := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureTrade)...)
	if ph := peek[*party.Party](noTrade.b, "party").Hooks(); ph.Trading || ph.HandLive != nil {
		t.Error("the party's hooks of the trade are set with the trade off")
	}
}

// TestPartyFaresPostCraft holds the trade's closure of the crafting hand-over to its wire: a member that kept
// items aside for a workshop whose listing is in its town posts the hand-over, and the closure writes the
// board id and the rows into the trade's hand-over and ends the post (so the member does not post again
// while the first is live, HandLive); a closure with no post armed or no listing writes nothing.
func TestPartyFaresPostCraft(t *testing.T) {
	const (
		ws     = int32(0x100000c1)
		scroll = int32(1001)
	)
	var cfg botclient.BrainConfig
	for _, f := range namesAll(t) {
		cfg.Persona.Features |= 1 << f
	}
	claims := botclient.NewGroundClaims()
	market := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 4, 0)
	cfg.Ground, cfg.Market = claims, market
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		Recipes: map[int32]datapack.Recipe{1: {ID: 1, ScrollID: scroll, Product: datapack.Ingredient{ItemID: 1003, Count: 1}}},
	}, botclient.SupplyConfig{})
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Mate"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(features()))
	pt, tr := peek[*party.Party](r.b, "party"), peek[*trade.Trade](r.b, "trade")
	post := tr.Hooks().PostCraft

	// The workshop leads a finders keepers party (loot rule 0) and keeps its loot; the member gains a scroll, the party
	// ends, and the hand-over that finds no keeper in sight times out and sets the scroll aside.
	w.Apply(botclient.PartySmallWindowAll{LeaderID: ws, Loot: 0, Members: []botclient.PartyMember{{ObjectID: ws, Name: "Wsh", HP: 100, MaxHP: 100, Level: 20}}}, t0)
	claims.Keep(ws, t0)
	pt.KeeperTick(t0)
	w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x30000001, TemplateID: scroll, Count: 2}}}}, t0.Add(time.Second))
	w.Apply(botclient.PartySmallWindowDeleteAll{}, t0.Add(2*time.Second))
	claims.Unkeep(ws)
	pt.KeeperTick(t0.Add(2 * time.Second))
	pt.CraftGiveRule(t0.Add(3 * time.Minute))
	if !pt.CraftAside(scroll) {
		t.Fatal("the failed hand-over kept nothing aside")
	}
	now := t0.Add(4 * time.Minute)
	hand := tr.Hand()

	if post(now) {
		t.Fatal("posted with no post armed")
	}
	hand.Post = true
	if post(now) || !hand.Post {
		t.Fatal("posted with no listing of the workshop on the board")
	}
	claim, _ := market.Claim(botclient.Point{}, true)
	var l botclient.MarketListing
	l.SetOwner(ws)
	market.Publish(claim, l, now)
	if !post(now) {
		t.Fatal("the closure did not post with the workshop listed in the member's town")
	}
	if hand.Post || hand.ID == 0 || !slices.Equal(hand.Rows, []botwire.BuyRow{{Item: scroll, Count: 2}}) {
		t.Fatalf("hand-over Post %v ID %d Rows %v, want the post ended with the board id and the scroll's row", hand.Post, hand.ID, hand.Rows)
	}
	if !pt.Hooks().HandLive() {
		t.Error("the party does not see the posted hand-over live")
	}
	view, _ := market.Snapshot(0, now)
	if hs := view.Handovers(); len(hs) != 1 || hs[0].ID() != hand.ID {
		t.Errorf("the board holds %v, want the hand-over of id %d", hs, hand.ID)
	}
}
