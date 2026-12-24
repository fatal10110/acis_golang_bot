package market

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ScrollTracked reports whether recipe scroll item is one the demand ledger tracks. The
// workshop's finds read it. Off, or with no market board: false.
func (m *Market) ScrollTracked(item int32) bool {
	if !m.on() {
		return false
	}
	r := m.registry()
	return r != nil && r.ScrollTracked(item)
}

// NoteFound notes that the workshop found the tracked scroll item itself, at its ledger worth:
// noted and logged as a find (noteScroll). Off: nothing.
func (m *Market) NoteFound(item int32, now time.Time) {
	if !m.on() {
		return
	}
	if r := m.registry(); r != nil {
		m.noteScroll(item, botclient.ScrollFound, r.Ledger().HuntWorth(item), now)
	}
}
