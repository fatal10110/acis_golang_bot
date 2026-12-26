package view

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the hunt reads of the workshop's planner input (docs/new-brain.md
// section 6: "workshopInput, shotWithoutCrystal and workshopShot ... first
// needed by spots (hunt.go) and inspect").

// ShotTable is the travel map's shot templates; BuiltinShots without one.
func ShotTable(m *botclient.TravelMap) map[int32]botclient.ShotItem {
	if m != nil && len(m.Shots()) > 0 {
		return m.Shots()
	}
	return botclient.BuiltinShots
}

// WorkshopShot reports whether template id is a shot the workshop crafts for
// the market (#879, docs/crafter-market.md section 4): one of the travel map's
// shot templates, no beginner's, that no spawned merchant sells, the D-grade
// and better ones (Soulshot D, recipe 20; Spiritshot D, recipe 317), whose
// only other seller is the unspawned Sales Cat. It replaces
// Brain.workshopShot.
func WorkshopShot(m *botclient.TravelMap, id int32) bool {
	s, ok := ShotTable(m)[id]
	return ok && !s.Beginner() && !m.SpawnedSold()[id]
}

// SoldChain reports whether a gear target's chain waits for a purchase and nothing else (#1574):
// need (craftplan.Shortfall of recipe from in's stock) lacks at least one item but adena, every
// one a spawned merchant sells, and the craft step would make the piece once the shop errand has
// bought them: craftplan.Build over what the craft step will carry (in's inventory, the stock
// this chain takes and the lacks) holds a chain of recipe, with cfg, the max MP, the reference
// prices and the chains that outrank it for the parts. A chain that lacks nothing is not one (it needs no
// purchase); one that lacks a part or would not be made (a recipe over the max MP, a material
// without a reference price) is not either, so no Gemstone is bought for it.
func SoldChain(m *botclient.TravelMap, in craftplan.Input, cfg craftplan.Config, recipe int32, need craftplan.Need) bool {
	buys := false
	for _, g := range need.Lacks {
		switch {
		case g.ItemID == adenaID:
		case m.SpawnedSold()[g.ItemID]:
			buys = true
		default:
			return false
		}
	}
	if !buys {
		return false
	}
	inv := maps.Clone(in.Inventory)
	if inv == nil {
		inv = make(map[int32]int64)
	}
	for _, g := range need.Takes {
		inv[g.ItemID] += max(0, int64(g.Count)-in.Inventory[g.ItemID])
	}
	for _, g := range need.Lacks {
		if g.ItemID != adenaID {
			inv[g.ItemID] += int64(g.Count)
		}
	}
	in.Inventory, in.Stock = inv, map[int32]int64{}
	return slices.ContainsFunc(craftplan.Build(in, cfg).Chains, func(c craftplan.Chain) bool {
		return len(c.Steps) > 0 && c.Steps[len(c.Steps)-1].Recipe == recipe
	})
}

// crystalOf is the crystal of grade g (1 D to 5 S), 0 for another.
func crystalOf(g int) int32 {
	if g < 1 || g > 5 {
		return 0
	}
	return 1457 + int32(g)
}

// isCrystal reports whether item is a crystal, which only crystallizing
// makes: a shot recipe's every other material is an ore a grocer sells
// (docs/crafting.md section 6).
func isCrystal(item int32) bool { return item >= crystalOf(1) && item <= crystalOf(5) }

// ShotWithoutCrystal reports whether target product's craft lacks a crystal
// and is a workshop shot (WorkshopShot): the workshop plans a shot only from
// the Crystal D it holds, so such a craft is no material want of any kind,
// bought or hunted. It replaces Brain.shotWithoutCrystal.
func ShotWithoutCrystal(m *botclient.TravelMap, product int32, lacks []datapack.Ingredient) bool {
	return slices.ContainsFunc(lacks, func(g datapack.Ingredient) bool { return isCrystal(g.ItemID) }) && WorkshopShot(m, product)
}

// ShotDemand is the planner's demand on the workshop's shots
// (craftplan.Input.Demand): per shot of WorkshopShot, its reference price
// times WorkshopPolicy.ProductMarkupMax past 100 percent, the most its sell
// store lists one at. No merchant competes for them, and at reference prices
// the Spiritshot D craft has no margin (craftplan.Build). It replaces
// Brain.shotDemand.
func ShotDemand(p *botclient.Persona, m *botclient.TravelMap) map[int32]int64 {
	over := int64(p.Workshop.ProductMarkupMax) - 100
	if over <= 0 || !Workshops(p, m) {
		return nil
	}
	var out map[int32]int64
	for id := range ShotTable(m) {
		if d := int64(m.Prices()[id]) * over / 100; d > 0 && WorkshopShot(m, id) {
			if out == nil {
				out = make(map[int32]int64)
			}
			out[id] = d
		}
	}
	return out
}

// WorkshopInput is the planner's own-stock input (craftplan.Input.Stock):
// inventory and stock, the recipes and reference prices, the shots' demand
// (ShotDemand), the book with its room (BookRoom) and the craft levels. It
// replaces Brain.workshopInput.
func WorkshopInput(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap, inventory, stock map[int32]int64) craftplan.Input {
	book := &w.Recipes
	dwarven, common := BookRoom(w)
	return craftplan.Input{
		Inventory: inventory, Stock: stock, Recipes: m.Recipes(), Prices: m.Prices(), Demand: ShotDemand(p, m),
		Book:         slices.Concat(book.Dwarven, book.Common),
		DwarvenLevel: CraftLevel(w, true), CommonLevel: CraftLevel(w, false),
		DwarvenLimit: int(dwarven), CommonLimit: int(common),
		MaxMP: w.Self.MaxMP,
	}
}
