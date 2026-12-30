package view

import (
	"math"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// adenaID is the template id of adena, as botclient's adenaID.
const adenaID int32 = 57

// scrollOfEscape is the template id of the Scroll of Escape, as botclient's
// scrollOfEscape.
const scrollOfEscape int32 = 736

// bagNear is how many places short of the inventory limit the bag counts as
// full, as botclient's bagNear.
const bagNear = 5

// recipeBookRoom is the places of a recipe book page before the server's
// ExStorageMaxCount names them, as botclient's recipeBookRoom.
const recipeBookRoom = 50

// skillCreateItem and skillCommonCraft are the craft skills whose level a
// recipe's page asks for (dwarven and common), as botclient's.
const (
	skillCreateItem  int32 = 172
	skillCommonCraft int32 = 1320
)

// Adena is the adena the bot carries. It replaces Brain.adena.
func Adena(w *botclient.World) int64 {
	if it, ok := w.Inventory.ByTemplate(adenaID); ok {
		return int64(it.Count)
	}
	return 0
}

// BagFull reports whether the bot holds its inventory limit of items, or is
// within bagNear of it; false with the limit unknown. It replaces
// Brain.bagFull.
func BagFull(w *botclient.World) bool {
	lim := int(w.Self.InvLimit)
	return lim > 0 && len(w.Inventory.Items) >= lim-bagNear
}

// FreeSlots is how many new stacks the bag takes before it is full (BagFull), and
// no bound with the limit unknown.
func FreeSlots(w *botclient.World) int {
	lim := int(w.Self.InvLimit)
	if lim <= 0 {
		return math.MaxInt
	}
	return max(lim-bagNear-len(w.Inventory.Items), 0)
}

// Carried is how many of item template the bot carries, every stack counted.
// It replaces Brain.carried (shop.go).
func Carried(w *botclient.World, item int32) int32 {
	var n int32
	for _, it := range w.Inventory.Items {
		if it.TemplateID == item {
			n += it.Count
		}
	}
	return n
}

// CarriedLoose is how many of item template the bot carries unequipped. It
// replaces Brain.carriedLoose.
func CarriedLoose(w *botclient.World, item int32) int64 {
	var n int64
	for _, it := range w.Inventory.Items {
		if it.TemplateID == item && !it.Equipped {
			n += int64(it.Count)
		}
	}
	return n
}

// MissingItem is the first item requirement of a skill level the bot lacks,
// reporting false when it has them all. It replaces Brain.missingItem.
func MissingItem(w *botclient.World, reqs []botclient.SkillRequirement) (botclient.SkillRequirement, bool) {
	for _, r := range reqs {
		if r.ItemID > 0 && Carried(w, r.ItemID) < max(r.Count, 1) {
			return r, true
		}
	}
	return botclient.SkillRequirement{}, false
}

// Hold is the persona's keep hook's answer for carried item it
// (Persona.Holds): the zero Hold without a hook. It replaces Brain.hold
// (shop.go).
func Hold(w *botclient.World, p *botclient.Persona, it botclient.Item) botclient.Hold {
	if p.Holds == nil {
		return botclient.Hold{}
	}
	return p.Holds(w, it)
}

// BookRoom is each recipe book page's places: ExStorageMaxCount's
// (World.Self.StorageLimits) once the server sent it, else recipeBookRoom. It
// replaces Brain.bookRoom.
func BookRoom(w *botclient.World) (dwarven, common int32) {
	l := &w.Self.StorageLimits
	dwarven, common = l.DwarfRecipe, l.CommonRecipe
	if dwarven <= 0 {
		dwarven = recipeBookRoom
	}
	if common <= 0 {
		common = recipeBookRoom
	}
	return dwarven, common
}

// CraftLevel is the level of the craft of the workshop's book page: Create
// Item for the dwarven page, Common Craft for the common one. It replaces
// Brain.craftLevel.
func CraftLevel(w *botclient.World, dwarven bool) int32 {
	if dwarven {
		return w.Skills[skillCreateItem].Level
	}
	return w.Skills[skillCommonCraft].Level
}

// ManufactureWork is the manufacture kind's has-work predicate for the
// session selector: any recipe in the book. It replaces
// Brain.manufactureWork.
func ManufactureWork(w *botclient.World) bool {
	book := &w.Recipes
	return len(book.Dwarven)+len(book.Common) > 0
}

// Learnable reports whether the bot can register recipe id of recipes (the
// travel map's, TravelMap.Recipes): not in the book, its craft at the
// recipe's level or above, a place left on its page. It replaces
// Brain.learnable.
func Learnable(w *botclient.World, recipes map[int32]datapack.Recipe, id int32) bool {
	return LearnableBy(w, recipes, id, 0)
}

// LearnableBy is Learnable with the craft ahead levels higher: a recipe up to
// ahead levels above the craft passes. It replaces Brain.learnableBy.
func LearnableBy(w *botclient.World, recipes map[int32]datapack.Recipe, id, ahead int32) bool {
	r, book := recipes[id], &w.Recipes
	dwarven, common := BookRoom(w)
	lvl, page, room := CraftLevel(w, r.Dwarven), len(book.Common), common
	if r.Dwarven {
		page, room = len(book.Dwarven), dwarven
	}
	return !book.Has(id) && lvl > 0 && r.Level <= lvl+ahead && int32(page) < room
}

// LiveServitor is the bot's servitor while it is out and alive, else nil: no
// order goes to a dead or absent servitor, so a bot without one sends none
// (D24). It replaces Brain.liveServitor.
func LiveServitor(w *botclient.World) *botclient.Servitor {
	if s := w.Servitor; s != nil && !s.Dead {
		return s
	}
	return nil
}

// slowBand is the first weight band that halves the move speed (from 66.6 % of the limit), as
// botclient's slowBand.
const slowBand = 2

// weightBand is the server's weight band for load against the weight limit
// maxLoad (refreshWeightPenalty): 0 under 50 %, 1 under 66.6 %, 2 under
// 80 %, 3 under 100 %, 4 from there; 0 while the limit is unknown. The
// server subtracts a weight-reduction stat the bot does not know, so it
// is the band of the bot's whole load, never a lower one than the server's.
func weightBand(load, maxLoad int32) int32 {
	if maxLoad <= 0 {
		return 0
	}
	switch r := float64(load) / float64(maxLoad); {
	case r < .5:
		return 0
	case r < .666:
		return 1
	case r < .8:
		return 2
	case r < 1:
		return 3
	}
	return 4
}

// ImmobileBand is the first weight band the bot cannot walk in (from 100 % of
// the weight limit), as botclient's immobileBand; SlowBand is slowBand.
const (
	ImmobileBand = 4
	SlowBand     = slowBand
)

// WeightBand is weightBand: the server's weight band for load against maxLoad.
// The overweight recovery of the loot reads the bands it starts and ends in.
func WeightBand(load, maxLoad int32) int32 { return weightBand(load, maxLoad) }

// Slowed reports whether the bot's load is in a band that halves its speed.
// It replaces Brain.slowed.
func Slowed(w *botclient.World) bool {
	s := &w.Self
	return weightBand(s.Load, s.MaxLoad) >= slowBand
}

// CraftStock is the bot's crafting stock by template: its unequipped items a
// recipe uses or makes, less adena, every shot, its healing potions and
// Scrolls of Escape, which are its own supplies (craftplan.Input.Inventory).
// It replaces Brain.craftStock.
func CraftStock(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap) map[int32]int64 {
	stock := make(map[int32]int64)
	if m == nil {
		return stock
	}
	craft := m.CraftItems()
	for _, it := range w.Inventory.Items {
		t := it.TemplateID
		if it.Equipped || !craft[t] || ownSupply(p, m, t) {
			continue
		}
		stock[t] += int64(it.Count)
	}
	return stock
}

// ownSupply reports whether CraftStock leaves template t out as the bot's own
// supply: adena, every shot, its healing potions and Scrolls of Escape. It is
// Brain.ownSupply.
func ownSupply(p *botclient.Persona, m *botclient.TravelMap, t int32) bool {
	_, shot := m.Shots()[t]
	return shot || t == adenaID || t == scrollOfEscape ||
		slices.Contains(p.Shots, t) || slices.Contains(p.Potions, t)
}
