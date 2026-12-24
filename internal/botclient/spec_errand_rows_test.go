package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The rows of the tables of spec_errands_test.go (a to d) for the errands that
// had none, one test for each errand and table so that a row registers with
// its own feature on the new brain. A row is an errand in the state of its
// first step: its frame sent, the leader in sight. The errands whose cell
// differs between the two brains, or that no isolated state reaches, are no
// row: the reasons are on #1092. Table (c) of each errand reads the status
// 1.5 s after the reach, the errands the status names only while a visit
// stands (a "stays" rule) and the enchant, valuables, arena and craft rounds,
// no rule of that kind, report "".

// dyesRow is the visit to the Symbol Maker after its first click: the bot
// stands in a town (callTown), a level 40 mage with three slots and 1 000 000
// adena, wearing two symbols.
var dyesRow = errandRow{
	name: "dyes",
	config: func(*testing.T) botclient.BrainConfig {
		cfg := specConfig()
		cfg.Travel = callTown()
		botclient.AddDyes(cfg.Travel)
		return cfg
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := dyeBot(t, cfg, 8, 40, 3, []botclient.WornSymbol{{SymbolID: 1}, {SymbolID: 6}}, dyeAdena(1000000))
		s.feed(leader)
		s.msNext(dyeRule, 10*time.Second)
		return s
	},
}

// warehouseRow is the request to the warehouse keeper after its first click: a
// deposit of the skins asked, the keeper 300 east in a town.
var warehouseRow = errandRow{
	name: "warehouse",
	config: func(t *testing.T) botclient.BrainConfig {
		deposit := botclient.WarehouseRequest{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}
		cfg := whConfig(t, &whAsks{reqs: []botclient.WarehouseRequest{deposit, deposit, whLook}})
		cfg.Travel = callTown()
		botclient.AddKeeper(cfg.Travel, botclient.Point{X: 300})
		return cfg
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := newSpec(t, cfg)
		s.enter(whSelf(true), botclient.ItemList{Items: whItems()},
			botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}}, leader)
		s.whWant(time.Minute, botwire.ClientAction{ObjectID: whKeeper})
		return s
	},
}

// marketRow is the visit to a sell store after its first click, its target not
// yet shown.
var marketRow = errandRow{
	name:   "market",
	config: marketConfig,
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := marketBot(t, cfg, marketStore(marketSeller, 80), leader)
		s.marketClick(10*time.Second, marketSeller)
		return s
	},
}

// newbieRow is the visit to the Newbie Guide at its page, awaited.
var newbieRow = errandRow{
	name: "newbie",
	config: func(t *testing.T) botclient.BrainConfig {
		cfg := newbieConfig(t)
		cfg.Travel = callTown()
		return cfg
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		return atGuidePage(t, cfg, me(0, 8, 0), leader)
	},
}

// signsRow is the visit to the Seven Signs priestess at her page, awaited.
var signsRow = errandRow{
	name:   "signs",
	config: signed,
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := signsVisit(t, cfg)
		s.feed(leader)
		return s
	},
}

// shadowRow is the rental of a shadow weapon at the merchant after its first
// click, the bot in a town.
var shadowRow = errandRow{
	name: "shadow",
	config: func(t *testing.T) botclient.BrainConfig {
		return msConfig(t, botclient.ShadowTown(callTown(), botclient.Point{X: 3000}))
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := newSpec(t, cfg)
		s.enter(me(0, botclient.ShadowBand, 0), msExpertise(2),
			botclient.ItemList{Items: []botclient.Item{msAdena(200000), msWeapon(220, botclient.MultisellArtisansSword, true)}},
			botclient.NPCInfo{ObjectID: botclient.ShadowMerchantObj, NPCID: botclient.ShadowMerchantNPC, Pos: botclient.Point{X: 200}}, leader)
		s.msNext("shadow", 10*time.Second)
		return s
	},
}

// exchangeRow is the dual exchange at the blacksmith after its first click,
// the bot in a town.
var exchangeRow = errandRow{
	name: "exchange",
	config: func(t *testing.T) botclient.BrainConfig {
		return msConfig(t, botclient.DualTown(callTown(), botclient.Point{X: 3000}))
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := newSpec(t, cfg)
		s.enter(me(2, botclient.DualLevel, 0), msExpertise(1), botclient.ItemList{Items: msDualReady()},
			botclient.NPCInfo{ObjectID: botclient.DualSmithObj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: 200}}, leader)
		s.msNext("exchange", 10*time.Second)
		return s
	},
}

// enchantRow is the enchant of the weapon after the scroll's use, the server's
// selection awaited, the bot in a town.
var enchantRow = errandRow{
	name: "enchant",
	config: func(*testing.T) botclient.BrainConfig {
		return enchantConfig(enchantTown, false)
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := enchantBot(t, cfg, enchantWeapon.item(), enchantScrolls(enchantScrollA, scrollWeaponD, 5))
		s.feed(leader)
		s.gearWantUse(enchantRule, enchantWithin, enchantScrollA)
		return s
	},
}

// valuablesRow is the merchant's look at its private warehouse after the first
// click on the keeper.
var valuablesRow = errandRow{
	name: "valuables",
	config: func(t *testing.T) botclient.BrainConfig {
		cfg, _ := valuablesConfig(t)
		return cfg
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		v := enterValuables(t, cfg, nil, leader)
		v.until(time.Minute, botwire.ClientAction{})
		return v.spec
	},
}

// arenaRow is the arena trip with the bot at the arena's middle.
var arenaRow = errandRow{
	name: "arena",
	config: func(t *testing.T) botclient.BrainConfig {
		return arenaSpecConfig(t)
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := arenaSpecAtSpot(t, cfg, me(0, 20, 0), leader)
		s.skipsUndecoded = true // the room list a volunteering bot asks for has no decoder here
		first, _ := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
		arenaSpecWalksIn(s, first, arenaSpecMiddle)
		return s
	},
}

// craftRow is the clan crafter's first craft sent, its ten Iron Ore withdrawn.
var craftRow = errandRow{
	name: "craft",
	config: func(*testing.T) botclient.BrainConfig {
		return craftConfig()
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s, _ := craftStarted(t, cfg, craftSelf())
		s.feed(leader)
		return s
	},
}

// workshopRow is the customer's first order at a crafter's workshop, its
// window read.
var workshopRow = errandRow{
	name:   "workshop",
	config: chainConfig,
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		s := chainOrdering(t, cfg, 300000, 300)
		s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
		s.feed(leader)
		return s
	},
}

// Features: kernel, dyes, prompts, party, partyrooms.
//
// Table (a) for the dyes visit.
func TestSpecErrandPartyInvitationDyes(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{dyesRow, false, false}})
}

// Features: kernel, warehouse, prompts, party, partyrooms.
//
// Table (a) for the warehouse request.
func TestSpecErrandPartyInvitationWarehouse(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{warehouseRow, false, false}})
}

// Features: kernel, market, prompts, party, partyrooms.
//
// Table (a) for the market visit.
func TestSpecErrandPartyInvitationMarket(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{marketRow, false, false}})
}

// Features: kernel, dyes, trade.
//
// Table (b) for the dyes visit.
func TestSpecErrandTradeRequestDyes(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{dyesRow, false}})
}

// Features: kernel, warehouse, trade.
//
// Table (b) for the warehouse request.
func TestSpecErrandTradeRequestWarehouse(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{warehouseRow, false}})
}

// Features: kernel, market, trade.
//
// Table (b) for the market visit.
func TestSpecErrandTradeRequestMarket(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{marketRow, false}})
}

// Features: kernel, dyes, status.
//
// Table (c) for the dyes visit.
func TestSpecErrandStatusDyes(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{dyesRow, "dyes"}})
}

// holdsRow is a row of table (d): where the leader stands on the X axis, and
// whether the member walks after it.
type holdsRow struct {
	row     errandRow
	leader  int32
	follows bool
}

// specErrandHoldsInTown is table (d): a member of a player's party standing in
// a town with its errand under way walks after its leader (rule "follow") only
// where the errand does not hold it.
func specErrandHoldsInTown(t *testing.T, rows []holdsRow) {
	for _, tc := range rows {
		t.Run(tc.row.name, func(t *testing.T) {
			s := tc.row.asMember(t, botclient.Point{X: tc.leader})
			if got := s.rulesFor(4 * time.Second)["follow"] > 0; got != tc.follows {
				t.Errorf("walked after its leader = %v, want %v", got, tc.follows)
			}
		})
	}
}

// Features: kernel, dyes, party.
//
// Table (d) for the dyes visit.
func TestSpecErrandHoldsInTownDyes(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{dyesRow, 600, false}})
}

// Features: kernel, warehouse, party.
//
// Table (d) for the warehouse request.
func TestSpecErrandHoldsInTownWarehouse(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{warehouseRow, 600, false}})
}

// Features: kernel, market, party.
//
// Table (d) for the market visit.
func TestSpecErrandHoldsInTownMarket(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{marketRow, 600, false}})
}

// Features: kernel, newbie, prompts, party, partyrooms.
func TestSpecErrandPartyInvitationNewbie(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{newbieRow, false, false}})
}

// Features: kernel, newbie, trade.
func TestSpecErrandTradeRequestNewbie(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{newbieRow, false}})
}

// Features: kernel, newbie, party.
//
// The owner's answer of 2026-12-24 (#1519): the visit holds a member of a player's
// party in its leader's town. The present brain ends the visit at once, so the
// member follows.
func TestSpecErrandHoldsInTownNewbie(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{newbieRow, 600, !onNewBrain(t)}})
}

// Features: kernel, sevensigns, prompts, party, partyrooms.
//
// The owner's answer of 2026-12-24 (#1519): the visit declines a party invitation and
// a room invitation. The present brain counts it in no errand list and accepts both.
func TestSpecErrandPartyInvitationSigns(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{signsRow, !onNewBrain(t), !onNewBrain(t)}})
}

// Features: kernel, sevensigns, trade.
//
// The owner's answer of 2026-12-24 (#1519): the visit declines a trade request. The
// present brain accepts it.
func TestSpecErrandTradeRequestSigns(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{signsRow, !onNewBrain(t)}})
}

// Features: kernel, sevensigns, party.
//
// The owner's answer of 2026-12-24 (#1519): the visit holds a member of a player's
// party in its leader's town. The present brain does not, so the member follows.
func TestSpecErrandHoldsInTownSigns(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{signsRow, 600, !onNewBrain(t)}})
}

// Features: kernel, multisell, prompts, party, partyrooms.
//
// Table (a) for the shadow rental, by the owner's answer of 2026-12-24 (#1519): it
// declines a party invitation and a room invitation. The present brain accepts both.
func TestSpecErrandPartyInvitationShadow(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{shadowRow, !onNewBrain(t), !onNewBrain(t)}})
}

// Features: kernel, multisell, prompts, party, partyrooms.
//
// Table (a) for the dual exchange, by the owner's answer of 2026-12-24 (#1519): it
// declines a party invitation and a room invitation. The present brain accepts both.
func TestSpecErrandPartyInvitationExchange(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{exchangeRow, !onNewBrain(t), !onNewBrain(t)}})
}

// Features: kernel, multisell, trade.
//
// Table (b) for the shadow rental (#1519): it declines a trade request. The present
// brain accepts it.
func TestSpecErrandTradeRequestShadow(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{shadowRow, !onNewBrain(t)}})
}

// Features: kernel, multisell, trade.
//
// Table (b) for the dual exchange (#1519): it declines a trade request. The present
// brain accepts it.
func TestSpecErrandTradeRequestExchange(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{exchangeRow, !onNewBrain(t)}})
}

// Features: kernel, multisell, party.
func TestSpecErrandHoldsInTownShadow(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{shadowRow, 600, false}})
}

// Features: kernel, multisell, party.
func TestSpecErrandHoldsInTownExchange(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{exchangeRow, 600, false}})
}

// Features: kernel, enchant, prompts, party, partyrooms.
func TestSpecErrandPartyInvitationEnchant(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{enchantRow, false, false}})
}

// Features: kernel, enchant, trade.
func TestSpecErrandTradeRequestEnchant(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{enchantRow, false}})
}

// Features: kernel, enchant, party.
func TestSpecErrandHoldsInTownEnchant(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{enchantRow, 600, false}})
}

// Features: kernel, valuables, prompts, party, partyrooms.
func TestSpecErrandPartyInvitationValuables(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{valuablesRow, false, false}})
}

// Features: kernel, valuables, trade.
func TestSpecErrandTradeRequestValuables(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{valuablesRow, false}})
}

// Features: kernel, arena, prompts, party, partyrooms.
func TestSpecErrandPartyInvitationArena(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{arenaRow, false, false}})
}

// Features: kernel, arena, trade.
func TestSpecErrandTradeRequestArena(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{arenaRow, false}})
}

// Features: kernel, crafting, prompts, party, partyrooms.
func TestSpecErrandPartyInvitationCraft(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{craftRow, false, false}})
}

// Features: kernel, crafting, trade.
func TestSpecErrandTradeRequestCraft(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{craftRow, false}})
}

// Features: kernel, market, prompts, party, partyrooms.
func TestSpecErrandPartyInvitationWorkshop(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{workshopRow, false, false}})
}

// Features: kernel, market, trade.
func TestSpecErrandTradeRequestWorkshop(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{workshopRow, false}})
}

// Features: kernel, arena, party.
func TestSpecErrandHoldsInTownArena(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{arenaRow, 600, false}})
}

// Features: kernel, warehouse, status.
func TestSpecErrandStatusWarehouse(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{warehouseRow, "warehouse"}})
}

// Features: kernel, newbie, status.
func TestSpecErrandStatusNewbie(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{newbieRow, "newbie"}})
}

// Features: kernel, sevensigns, status.
func TestSpecErrandStatusSigns(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{signsRow, "signs"}})
}

// Features: kernel, multisell, status.
func TestSpecErrandStatusShadow(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{shadowRow, "shadow"}})
}

// Features: kernel, multisell, status.
func TestSpecErrandStatusExchange(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{exchangeRow, "exchange"}})
}

// Features: kernel, enchant, status.
func TestSpecErrandStatusEnchant(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{enchantRow, ""}})
}

// Features: kernel, market, status.
func TestSpecErrandStatusMarket(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{marketRow, "market"}})
}

// Features: kernel, market, status.
func TestSpecErrandStatusWorkshop(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{workshopRow, "market"}})
}

// Features: kernel, valuables, status.
func TestSpecErrandStatusValuables(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{valuablesRow, ""}})
}

// Features: kernel, arena, status.
func TestSpecErrandStatusArena(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{arenaRow, ""}})
}

// Features: kernel, crafting, status.
func TestSpecErrandStatusCraft(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{craftRow, ""}})
}
