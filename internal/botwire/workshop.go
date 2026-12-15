package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// The wire sizes of a workshop recipe book entry (recipe id, index) and of
// an offered recipe (recipe id, a zero, cost).
const (
	workshopBookRowSize  = 2 * 4
	workshopOfferRowSize = 3 * 4
)

// WorkshopRecipe is one recipe of the crafter's book in its workshop
// manage window: the recipe id and its 1-based place on the book page.
type WorkshopRecipe struct{ RecipeID, Index int32 }

// WorkshopOffer is one recipe a workshop crafts and the adena a craft
// costs.
type WorkshopOffer struct{ RecipeID, Cost int32 }

// RecipeShopManageList is the bot's workshop manage window: its recipe
// book page (dwarven or common) and the recipes it offers.
type RecipeShopManageList struct {
	OwnerID int32
	Adena   int32
	// Dwarven is set for the dwarven book page (page 0), clear for the
	// common one (page 1).
	Dwarven bool
	Book    []WorkshopRecipe
	Offered []WorkshopOffer
}

// RecipeShopSellList is a workshop's window as its customer sees it.
type RecipeShopSellList struct {
	CrafterID     int32
	MP, MaxMP     int32
	CustomerAdena int32
	Offered       []WorkshopOffer
}

// RecipeShopItemInfo is one recipe of a workshop as its customer sees it
// before ordering, with the crafter's MP.
type RecipeShopItemInfo struct {
	CrafterID, RecipeID int32
	MP, MaxMP           int32
}

// RecipeShopMsg is a workshop's title.
type RecipeShopMsg struct {
	OwnerID int32
	Title   string
}

func (RecipeShopManageList) IsEvent() {}

func (RecipeShopSellList) IsEvent() {}

func (RecipeShopItemInfo) IsEvent() {}

func (RecipeShopMsg) IsEvent() {}

func recipeShopManageListEvent(p gameserver.RecipeShopManageList) Event {
	// The book's recipes are numbered from 1 in order on the wire.
	book := make([]WorkshopRecipe, len(p.Book))
	for i, id := range p.Book {
		book[i] = WorkshopRecipe{RecipeID: id, Index: int32(i) + 1}
	}
	return RecipeShopManageList{OwnerID: p.OwnerID, Adena: p.Adena, Dwarven: !p.Common, Book: book, Offered: rowsOf(p.Offered, workshopOfferOf)}
}

func recipeShopSellListEvent(p gameserver.RecipeShopSellList) Event {
	return RecipeShopSellList{CrafterID: p.CrafterID, MP: p.MP, MaxMP: p.MaxMP, CustomerAdena: p.Adena, Offered: rowsOf(p.Recipes, workshopOfferOf)}
}

func recipeShopItemInfoEvent(p gameserver.RecipeShopItemInfo) Event {
	return RecipeShopItemInfo{CrafterID: p.CrafterID, RecipeID: p.RecipeID, MP: p.MP, MaxMP: p.MaxMP}
}

func recipeShopMsgEvent(p gameserver.RecipeShopMsg) Event {
	return RecipeShopMsg{OwnerID: p.OwnerID, Title: p.Name}
}

func workshopOfferOf(m gameserver.ManufactureRecipe) WorkshopOffer {
	return WorkshopOffer{RecipeID: m.RecipeID, Cost: m.Cost}
}

// readWorkshopOffers reads an int32 row count and the offered recipes:
// recipe id, a zero, cost (serverpackets/privatestore.go
// writeManufactureItems). The loop ends at the first short read.
func readWorkshopOffers(r *wire.Reader) []WorkshopOffer {
	n := int(r.ReadInt32())
	offers := make([]WorkshopOffer, 0, capFor(r, n, workshopOfferRowSize))
	for ; n > 0 && r.Err() == nil; n-- {
		o := WorkshopOffer{RecipeID: r.ReadInt32()}
		r.Skip(4)
		o.Cost = r.ReadInt32()
		offers = append(offers, o)
	}
	return offers
}

// decodeRecipeShopManageList: owner id, adena, the book page (0 dwarven,
// 1 common), the book's recipes (id, 1-based index), then the offered
// recipes (FrameRecipeShopManageList).
func decodeRecipeShopManageList(r *wire.Reader) Event {
	l := RecipeShopManageList{OwnerID: r.ReadInt32(), Adena: r.ReadInt32(), Dwarven: r.ReadInt32() == 0}
	n := int(r.ReadInt32())
	l.Book = make([]WorkshopRecipe, 0, capFor(r, n, workshopBookRowSize))
	for ; n > 0 && r.Err() == nil; n-- {
		l.Book = append(l.Book, WorkshopRecipe{RecipeID: r.ReadInt32(), Index: r.ReadInt32()})
	}
	l.Offered = readWorkshopOffers(r)
	return l
}

// decodeRecipeShopSellList: crafter id, MP, max MP, the customer's adena,
// then the offered recipes (FrameRecipeShopSellList).
func decodeRecipeShopSellList(r *wire.Reader) Event {
	l := RecipeShopSellList{CrafterID: r.ReadInt32(), MP: r.ReadInt32(), MaxMP: r.ReadInt32(), CustomerAdena: r.ReadInt32()}
	l.Offered = readWorkshopOffers(r)
	return l
}

// decodeRecipeShopItemInfo: crafter id, recipe id, MP, max MP and a -1
// (FrameRecipeShopItemInfo).
func decodeRecipeShopItemInfo(r *wire.Reader) Event {
	info := RecipeShopItemInfo{CrafterID: r.ReadInt32(), RecipeID: r.ReadInt32(), MP: r.ReadInt32(), MaxMP: r.ReadInt32()}
	r.Skip(4)
	return info
}

// decodeRecipeShopMsg: owner id, title (frameStoreMessage).
func decodeRecipeShopMsg(r *wire.Reader) Event {
	return RecipeShopMsg{OwnerID: r.ReadInt32(), Title: r.ReadString()}
}

// The workshop senders go out through the connection's writer and its
// frame pacer (botclient.Pacer), one frame per decision, like the sell
// store's; an order (EncodeRequestRecipeShopMakeItem) has a gate of its
// own.

// EncodeRequestRecipeShopMessageSet sets the workshop title
// (DecodeStoreMessage). The server drops a title over 29 UTF-16 units
// silently (privatestore.MaxMessageLength).
func EncodeRequestRecipeShopMessageSet(title string) []byte {
	return storeMessageFrame(gameclient.OpcodeRequestRecipeShopMessageSet, title)
}

// EncodeRequestRecipeShopListSet lists the recipes the workshop crafts:
// row count (0 allowed), then per row recipe id and cost
// (DecodeRequestRecipeShopListSet). The server reads no rows past
// InventorySlots.MaxItemInPacket, and ends the connection over a recipe id
// it has not loaded (network/privatestore_dispatch.go), so a caller lists
// only recipe ids the server sent this session (epic #778).
func EncodeRequestRecipeShopListSet(rows []WorkshopOffer) []byte {
	items := make([]gameclient.RecipeShopRow, len(rows))
	for i, r := range rows {
		items[i] = gameclient.RecipeShopRow{RecipeID: r.RecipeID, Cost: r.Cost}
	}
	return clientFrame(gameclient.EncodeRequestRecipeShopListSet, gameclient.RequestRecipeShopListSet{Items: items})
}

// EncodeRequestRecipeShopManageQuit closes the workshop, or leaves its
// set-up; no body.
func EncodeRequestRecipeShopManageQuit() []byte {
	return wire.NewPacketWriter(opcode.GameClientRequestRecipeShopManageQuit).Bytes()
}

// EncodeRequestRecipeShopMakeInfo asks a workshop's window for one of its
// recipes: crafter id, recipe id (DecodeRequestRecipeShopMakeInfo).
func EncodeRequestRecipeShopMakeInfo(crafter, recipe int32) []byte {
	return clientFrame(gameclient.EncodeRequestRecipeShopMakeInfo, gameclient.RequestRecipeShopMakeInfo{CrafterID: crafter, RecipeID: recipe})
}

// EncodeRequestRecipeShopMakeItem orders one craft of recipe at the
// workshop of crafter: crafter id, recipe id and an int32 the server
// ignores, sent as 0 (DecodeRequestRecipeShopMakeItem). The server drops
// an order inside its manufacture reuse window (ManufactureDelay, shared
// with self crafts) silently (network/privatestore_dispatch.go), so a
// caller spaces its orders by that window and treats a missing reply as
// dropped.
func EncodeRequestRecipeShopMakeItem(crafter, recipe int32) []byte {
	return clientFrame(gameclient.EncodeRequestRecipeShopMakeItem, gameclient.RequestRecipeShopMakeItem{CrafterID: crafter, RecipeID: recipe})
}
