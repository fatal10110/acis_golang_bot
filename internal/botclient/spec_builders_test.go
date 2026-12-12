package botclient_test

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// The builders of the events many specs feed.

// me is the bot's own character of class classID and level, at the origin
// with full HP and MP.
func me(classID, level, sp int32) botclient.UserInfo {
	return botclient.UserInfo{
		ObjectID: selfID, Name: "bot1", BaseClass: classID, ClassID: classID, Level: level, SP: sp,
		HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, InvLimit: 80,
		RunSpeed: 100, WalkSpeed: 50, Running: true,
	}
}

// monster is an attackable NPC of template npcID in sight at pos.
func monster(objectID, npcID int32, pos botclient.Point) botclient.NPCInfo {
	return botclient.NPCInfo{ObjectID: objectID, NPCID: npcID, Attackable: true, Pos: pos, RunSpeed: 120, WalkSpeed: 50, Running: true}
}

// vitals is the bot's own HP and MP, out of a full 100 each.
func vitals(hp, mp int32) botclient.StatusUpdate {
	return botclient.StatusUpdate{
		ObjectID: selfID, Set: botclient.StatusHP | botclient.StatusMaxHP | botclient.StatusMP | botclient.StatusMaxMP,
		HP: hp, MaxHP: 100, MP: mp, MaxMP: 100,
	}
}

// itemGained is count of template templateID arriving in the inventory as
// the item objectID.
func itemGained(objectID, templateID, count int32) botclient.InventoryUpdate {
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemAdded, Item: botclient.Item{ObjectID: objectID, TemplateID: templateID, Count: count},
	}}}
}
