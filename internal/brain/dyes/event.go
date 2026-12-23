package dyes

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// Page moves the visit on with the maker's page (the handler dyePage). Off: nothing.
func (d *Dyes) Page(ev botclient.NpcHtmlMessage) {
	if d.Active() {
		d.v.Page(ev)
	}
}

// List takes the draw window the Draw link asked for (the handler dyeList). Off:
// nothing.
func (d *Dyes) List(ev botclient.HennaEquipList) {
	if d.Active() && d.asked == botclient.ActBypass {
		d.listed, d.list, d.asked, d.waitUntil = true, ev.Symbols, botclient.ActHold, time.Time{}
	}
}

// Answered takes the HennaInfo a draw or a removal answers: the visit then waits for the
// InventoryUpdate behind it (the handler dyeAnswered). Off: nothing.
func (d *Dyes) Answered() {
	if d.Active() && (d.asked == botclient.ActHennaEquip || d.asked == botclient.ActHennaUnequip) {
		d.answered = true
	}
}

// Settled ends the wait of an answered draw or removal once the inventory shows what it
// spent and gave (the handler dyeSettled). Off: nothing.
func (d *Dyes) Settled() {
	if d != nil && d.answered {
		d.asked, d.waitUntil, d.answered = botclient.ActHold, time.Time{}, false
	}
}

// Refused ends the visit on a system message refusing its pending draw or removal: the
// server sends no HennaInfo after one (the handler dyeRefused). Off: nothing.
func (d *Dyes) Refused(id int32, now time.Time) {
	if !d.on() || !d.v.Active() || d.asked != botclient.ActHennaEquip && d.asked != botclient.ActHennaUnequip || d.answered {
		return
	}
	switch id {
	case msgCantDrawSymbol, msgSymbolsFull, msgNotEnoughAdena, msgNotEnoughItems:
		d.giveUp(errand.StepRequest, errand.ReasonRefused)
		d.backOff(now, d.d.Persona.Dyes.RetryAfter)
	}
}
