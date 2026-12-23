package enchant

import "github.com/fatal10110/acis_golang_bot/internal/brain/errand"

// Errand returns the exchange as the errand the kernel holds (errand.Errand,
// docs/new-brain/errand.md): nil for a nil Enchant, which holds none. It is a town errand
// the kernel counts and the status does not name, as the present errandRunning counts an
// enchant exchange (a step other than idle); it holds no NPC visit.
func (e *Enchant) Errand() errand.Errand {
	if e == nil {
		return nil
	}
	return enchantErrand{e: e}
}

// enchantErrand is the exchange as an errand.
type enchantErrand struct{ e *Enchant }

func (x enchantErrand) Name() string { return ErrandName }

func (x enchantErrand) Active() bool { return x.e.Active() }

// Town is true: the party's townErrandUp reads errandRunning, which counts the exchange.
func (x enchantErrand) Town() bool { return true }

func (x enchantErrand) Visits() []*errand.Visit { return nil }

// Drop does nothing: the present dropTownErrands and endOwnVisits leave the exchange alone,
// which is no NPC visit and ends with its answer, a timeout or a cancel.
func (x enchantErrand) Drop() {}
