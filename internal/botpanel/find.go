package botpanel

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// The answers of a find.
const (
	findFound    = "found"
	findNone     = "none"
	findConflict = "conflict"
)

// foundView is a character name resolved over the players the online
// bots have in sight: found with its object id, none, or a conflict
// listing every id the name has.
type foundView struct {
	Name  string  `json:"name"`
	State string  `json:"state"`
	ID    int32   `json:"id,omitempty"`
	IDs   []int32 `json:"ids,omitempty"`
}

// findPlayer answers the object id of the player named by the name query
// that a running bot has in sight, for the commanders setting (#868). It
// reads the bots' snapshots only: it sends nothing and logs nothing.
func (p *Panel) findPlayer(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeErr(w, badRequest(errors.New("no name")))
		return
	}
	bots, err := p.cfg.Supervisor.List(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resolvePlayer(bots, name))
}

// resolvePlayer resolves name, case-insensitively, over the players in
// sight of every bot online in a running run. Bots seeing the same player
// give one id; two ids for the name are a conflict, never a guess.
func resolvePlayer(bots []botregistry.Status, name string) foundView {
	v := foundView{Name: name, State: findNone}
	var ids []int32
	for _, b := range bots {
		if b.Run != botregistry.RunActive || b.Live == nil || b.Live.State != botclient.StateOnline {
			continue
		}
		for _, s := range b.Live.Sighted {
			if strings.EqualFold(s.Name, name) && !slices.Contains(ids, s.ObjectID) {
				ids = append(ids, s.ObjectID)
				v.Name = s.Name
			}
		}
	}
	switch len(ids) {
	case 0:
	case 1:
		v.State, v.ID = findFound, ids[0]
	default:
		slices.Sort(ids)
		v.State, v.Name, v.IDs = findConflict, name, ids
	}
	return v
}
