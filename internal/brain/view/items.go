package view

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// PotionReuse is how long the bot drinks no potion after it drank one. The
// default persona's potions (items 1060, 1061 and 1539 in the server
// datapack) each have a 10 s reuse_delay, in separate shared reuse groups,
// so the server would accept one of each in a row; but their skills (2031,
// 2032, 2037) are all a HealOverTime of stack type hp_recover, 7 ticks of
// 2 s, and each replaces the one before (aCis_datapack skills/2000-2099.xml).
// One cooldown across every persona potion, as long as the heal, keeps the
// bot from wasting the potions the heal already covers. The server also
// silently drops a UseItem while the item's reuse cools (live.ItemDisabled,
// network/inventory.go).
const PotionReuse = 14 * time.Second

// ShotRetry is how long a RequestAutoSoulShot waits for its ExAutoSoulShot
// before the bot asks again: the server ignores the request, answering
// nothing, while the character is dead, in a store or holding a request
// (handleAutoSoulShot, network/inventory.go).
const ShotRetry = 30 * time.Second

// HealingPotions are the healing potions by template id
// (aCis_datapack/data/xml/items), best first: Greater Healing Potion,
// Healing Potion and Lesser Healing Potion. The wire carries no item class
// that tells them apart from other etc items, so the persona lists them by
// id. This is the list of a bot without a datapack; with one,
// TravelMap.WithItemIndex puts the datapack's in its place. It is a second
// copy of botclient's list, which stays there for the persona and the item
// index; each call returns a list of its own.
func HealingPotions() []int32 { return slices.Clone(healingPotions) }

var healingPotions = []int32{1539, 1061, 1060}

// UseItemAction uses it. It replaces botclient's useItemAction.
func UseItemAction(it botclient.Item) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActUseItem)
	a.SetPayload(botwire.EncodeUseItem(it.ObjectID))
	a.SetItem(it.TemplateID)
	return a
}

// AutoShotAction turns auto use of the shot template templateID on, or off.
// It replaces botclient's autoShotAction.
func AutoShotAction(templateID int32, enable bool) botclient.Action {
	kind := botclient.ActAutoShot
	if !enable {
		kind = botclient.ActAutoShotOff
	}
	var a botclient.Action
	a.SetKind(kind)
	a.SetPayload(botwire.EncodeRequestAutoSoulShot(templateID, enable))
	a.SetItem(templateID)
	return a
}

// DrinkPotion is the first of potions (the persona's) the bot carries, once
// PotionReuse has run out at now since the bot drank any of them; false when
// none is. usedAt is when the brain last sent a UseItem of a template, which
// the brain's send writes (Brain.usedAt): ok false for one never sent. It
// replaces Brain.drinkPotion.
func DrinkPotion(w *botclient.World, potions []int32, usedAt func(template int32) (time.Time, bool), now time.Time) (botclient.Action, bool) {
	for _, id := range potions {
		if at, used := usedAt(id); used && now.Sub(at) < PotionReuse {
			return botclient.Action{}, false
		}
	}
	for _, id := range potions {
		if it, ok := w.Inventory.ByTemplate(id); ok && it.Count > 0 {
			return UseItemAction(it), true
		}
	}
	return botclient.Action{}, false
}
