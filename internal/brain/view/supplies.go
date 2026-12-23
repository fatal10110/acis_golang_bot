package view

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// recoveryScrolls are the Scroll: Recovery templates by character level band,
// each lifting one death penalty level (item skill 2286, effect Recovery;
// data/xml/items/8500-8599.xml). The skill's condition takes a character
// level of at least the band's floor and under the next one
// (data/xml/skills/2200-2299.xml #minLvl, #maxLvl); out of its band the
// server refuses the scroll (msg 113). A second copy of botclient's table,
// highest band first.
var recoveryScrolls = [...]struct{ minLevel, item int32 }{
	{76, 8599}, {61, 8598}, {52, 8597}, {40, 8596}, {20, 8595}, {0, 8594},
}

// RecoveryScroll is the Scroll: Recovery template a character of level reads.
// It is botclient's recoveryScroll.
func RecoveryScroll(level int32) int32 {
	for _, s := range recoveryScrolls {
		if level >= s.minLevel {
			return s.item
		}
	}
	return recoveryScrolls[len(recoveryScrolls)-1].item
}

// KeepsRecovery reports whether template id is the Scroll: Recovery of the
// bot's level band while it lifts its death penalty: the keep set holds it. A
// scroll of another band is of no use to the bot and is sold. It replaces
// Brain.keepsRecovery.
func KeepsRecovery(w *botclient.World, p *botclient.Persona, id int32) bool {
	return p.Recover.LiftDeathPenalty && id == RecoveryScroll(w.Self.Level)
}

// raiseScrolls are the resurrection scrolls (the Scroll of Resurrection and the
// Blessed one) a bot keeps whether or not it is in a party. A second copy of
// botclient's raiseScrolls.
var raiseScrolls = [...]int32{737, 3936}

// RaiseScroll reports whether template id is a resurrection scroll: the keep set
// holds it, in a party or not (the present inKeepSet reads the table too).
func RaiseScroll(id int32) bool {
	return slices.Contains(raiseScrolls[:], id)
}

// ShotStock is the restock of the bot's class's shot kind
// (ShopPolicy.Soulshots or Spiritshots). It replaces Brain.shotStock.
func ShotStock(w *botclient.World, p *botclient.Persona) botclient.ShotStock {
	if botclient.MysticClasses.Fits(w.Self.ClassID) {
		return p.Shop.Spiritshots
	}
	return p.Shop.Soulshots
}
