package datapack

import (
	"cmp"
	"fmt"
	"slices"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/buylist"
	"github.com/fatal10110/acis_golang/shared/model/item"
)

// BuyList is one merchant buylist (buyLists.xml <buyList>): the products
// NPC template NPCID sells under list id ID. The server sells a list only
// at its NPC (buylist.List.AllowsNPC); a list with NPCID 0 or less is a
// game master's.
type BuyList struct {
	ID, NPCID int32
	Products  []Product
}

// Product is one item a buylist sells (<product>).
type Product struct {
	ItemID int32
	// Price is the base unit price in adena, before the castle tax.
	Price int32
	// Count is the limited stock a restock refills, -1 for unlimited.
	Count int32
}

// LoadBuyLists reads buyLists.xml at path with the server's loader: every
// buylist by ascending id. As on the server, a product naming an item with
// no template in items fails the load (nil items checks none), and a
// product repeating an item of its list takes the earlier one's place.
func LoadBuyLists(path string, items *item.Table, opts ...sharedxml.Option) ([]BuyList, error) {
	table, err := sharedxml.LoadBuyLists(path, items, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	lists := make([]buylist.List, 0, table.Len())
	table.Each(func(l buylist.List) { lists = append(lists, l) })
	slices.SortFunc(lists, func(a, b buylist.List) int { return cmp.Compare(a.ID, b.ID) })
	out := make([]BuyList, 0, len(lists))
	for _, l := range lists {
		var n narrower
		view := BuyList{ID: n.int32("id", l.ID), NPCID: n.int32("npcId", l.NPCID), Products: make([]Product, 0, len(l.Products))}
		for _, p := range l.Products {
			view.Products = append(view.Products, Product{ItemID: p.ItemID, Price: n.int32("price", p.Price), Count: n.int32("count", p.MaxCount)})
		}
		if n.err != nil {
			return nil, fmt.Errorf("datapack: %s: buyList %d: %w", path, l.ID, n.err)
		}
		out = append(out, view)
	}
	return out, nil
}
