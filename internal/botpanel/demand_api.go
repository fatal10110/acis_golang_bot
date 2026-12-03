package botpanel

import (
	"net/http"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// demandTop is how many ledger items GET /api/demand shows.
const demandTop = 50

// ledgerOf reads the demand ledger of stores, nil without a registry.
func ledgerOf(stores *botclient.StoreRegistry) func() *botclient.Ledger {
	if stores == nil {
		return nil
	}
	return stores.Ledger
}

// ledgerView is GET /api/demand: the demand ledger (DH3,
// docs/demand-hunts.md), its top items by outstanding worth. Built is when
// it was built, empty before the first build; Items counts all its items.
type ledgerView struct {
	Enabled bool             `json:"enabled"`
	Built   string           `json:"built,omitempty"`
	Items   int              `json:"items"`
	Top     []ledgerItemView `json:"top"`
}

// ledgerItemView is a ledger item: its source, the bots wanting it, the
// units wanted, supplied and outstanding, its demand worth a unit, the
// recipe making a crafted one and the monsters dropping or spoiling it.
type ledgerItemView struct {
	ID          int32   `json:"id"`
	Name        string  `json:"name"`
	Source      string  `json:"source"`
	Customers   int     `json:"customers"`
	Units       int64   `json:"units"`
	Supply      int64   `json:"supply"`
	Outstanding int64   `json:"outstanding"`
	Worth       int64   `json:"worth"`
	Recipe      int32   `json:"recipe,omitempty"`
	Monsters    []int32 `json:"monsters"`
}

// ledgerViewOf is the view of l, nil being the empty ledger, named by cat.
func ledgerViewOf(l *botclient.Ledger, cat *Catalog) ledgerView {
	v := ledgerView{Enabled: true, Top: []ledgerItemView{}}
	if l == nil {
		return v
	}
	v.Built, v.Items = l.Built.UTC().Format(time.RFC3339), len(l.Items)
	for _, it := range l.Items[:min(len(l.Items), demandTop)] {
		v.Top = append(v.Top, ledgerItemView{
			ID: it.Item, Name: cat.itemName(it.Item), Source: it.Source.String(), Customers: it.Customers,
			Units: it.Units, Supply: it.Supply, Outstanding: it.Outstanding, Worth: it.Worth, Recipe: it.Recipe, Monsters: idList(it.Monsters),
		})
	}
	return v
}

// demand serves GET /api/demand: the store registry's demand ledger, never
// a bot's brain; {"enabled": false} without a registry (no -store).
func (p *Panel) demand(w http.ResponseWriter, _ *http.Request) {
	if p.ledger == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
		return
	}
	writeJSON(w, http.StatusOK, ledgerViewOf(p.ledger(), p.cfg.Catalog))
}
