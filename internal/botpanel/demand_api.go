package botpanel

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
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
// docs/demand-hunts.md), its top items by outstanding worth, or the items
// asked for by ?item=. Built is when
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
// Its Top is the first demandTop items, or, with ids, those of ids l holds,
// in the order asked.
func ledgerViewOf(l *botclient.Ledger, cat *Catalog, ids []int32) ledgerView {
	v := ledgerView{Enabled: true, Top: []ledgerItemView{}}
	if l == nil {
		return v
	}
	v.Built, v.Items = l.Built.UTC().Format(time.RFC3339), len(l.Items)
	shown := l.Items[:min(len(l.Items), demandTop)]
	if len(ids) > 0 {
		shown = nil
		for _, id := range ids {
			if i := slices.IndexFunc(l.Items, func(it botclient.LedgerItem) bool { return it.Item == id }); i >= 0 {
				shown = append(shown, l.Items[i])
			}
		}
	}
	for _, it := range shown {
		v.Top = append(v.Top, ledgerItemView{
			ID: it.Item, Name: cat.itemName(it.Item), Source: it.Source.String(), Customers: it.Customers,
			Units: it.Units, Supply: it.Supply, Outstanding: it.Outstanding, Worth: it.Worth, Recipe: it.Recipe, Monsters: idList(it.Monsters),
		})
	}
	return v
}

// demand serves GET /api/demand: the store registry's demand ledger, never
// a bot's brain; {"enabled": false} without a registry (no -store). ?item=,
// at most demandTop times, shows those items instead of the top ones, one
// ranked below them too.
func (p *Panel) demand(w http.ResponseWriter, r *http.Request) {
	ids, err := itemIDs(r.URL.Query()["item"])
	if err != nil {
		writeErr(w, badRequest(err))
		return
	}
	if p.ledger == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
		return
	}
	writeJSON(w, http.StatusOK, ledgerViewOf(p.ledger(), p.cfg.Catalog, ids))
}

// itemIDs are the item ids of the ?item= values, at most demandTop.
func itemIDs(values []string) ([]int32, error) {
	if len(values) > demandTop {
		return nil, fmt.Errorf("item: at most %d", demandTop)
	}
	ids := make([]int32, len(values))
	for i, v := range values {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("item %q: not an item id", v)
		}
		ids[i] = int32(n)
	}
	return ids, nil
}
