package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

// HennaRow is one symbol of the draw window: its id, its dye, the dyes a
// draw takes and the draw price.
type HennaRow struct {
	SymbolID, DyeID int32
	Dyes, Price     int32
}

// HennaEquipList is the Symbol Maker's draw window: the bot's adena, the
// symbol slots its class has, and the symbols its class may use whose dye
// it carries, in ascending symbol id order (symbolmaker.go Drawable).
type HennaEquipList struct {
	Adena, MaxSlots int32
	Symbols         []HennaRow
}

// WornSymbol is one symbol the bot wears: its id, and Active, the same id
// when its class can use it, else 0 (model/henna/list.go): an inactive
// symbol stays in its slot and adds nothing.
type WornSymbol struct {
	SymbolID, Active int32
}

// HennaInfo is the bot's symbols: the stats they add (INT, STR, CON, MEN,
// DEX, WIT), the slots its class has, and the symbols worn, in slot order.
type HennaInfo struct {
	INT, STR, CON, MEN, DEX, WIT uint8
	MaxSlots                     int32
	Worn                         []WornSymbol
}

func (HennaEquipList) IsEvent() {}

func (HennaInfo) IsEvent() {}

// EncodeRequestHennaEquip draws symbolID (clientpackets/henna.go: one
// int32).
func EncodeRequestHennaEquip(symbolID int32) []byte {
	return clientFrame(gameclient.EncodeRequestHennaEquip, gameclient.RequestHennaSymbol{SymbolID: symbolID})
}

// EncodeRequestHennaUnequip removes the worn symbolID
// (clientpackets/henna.go: one int32).
func EncodeRequestHennaUnequip(symbolID int32) []byte {
	return clientFrame(gameclient.EncodeRequestHennaUnequip, gameclient.RequestHennaSymbol{SymbolID: symbolID})
}

func hennaEquipListEvent(p gameserver.HennaEquipList) Event {
	return HennaEquipList{Adena: p.Adena, MaxSlots: p.MaxSlots, Symbols: rowsOf(p.Hennas, func(h gameserver.HennaOffer) HennaRow {
		return HennaRow{SymbolID: h.SymbolID, DyeID: h.DyeID, Dyes: h.DyeAmount, Price: h.Price}
	})}
}

func hennaInfoEvent(p gameserver.HennaInfo) Event {
	return HennaInfo{
		INT: p.INT, STR: p.STR, CON: p.CON, MEN: p.MEN, DEX: p.DEX, WIT: p.WIT, MaxSlots: p.MaxSlots,
		Worn: rowsOf(p.Equipped, func(s gameserver.HennaSlot) WornSymbol {
			return WornSymbol{SymbolID: s.SymbolID, Active: s.ActiveSymbolID}
		}),
	}
}
