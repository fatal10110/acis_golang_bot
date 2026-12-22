package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
)

// status is one of the five packages every brain holds (docs/new-brain.md
// section 1): its entry has no feature, wire runs for every set, and it has no
// always part. Its calls are the brain's part of botclient's status.go: the
// snapshot published after every decision (the last of the calls after the
// rules, so it reads the decision the rules and the calls before it settled)
// and once at the session's start, and nearestTown, which spots call (and trip
// will). The facts of the features above it are the hooks those features set
// through peek[*status.Status](b, "status").Hooks().
func init() {
	register(featureEntry{
		place: "status",
		tags:  []string{"status"},
		wire:  wireStatus,
	})
}

// wireStatus wires the snapshot: the forced publish at the session's start,
// which runs after the starts of the layers below (the orders' standing order
// among them), and the publish after each decision. The brain builds no walker
// for it: the walker's failure is read from the kernel's own if a feature below
// built one.
func wireStatus(b *Brain) {
	st := valueOf(b, "status", func() *status.Status {
		return status.New(status.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Build: func() facts.Build { return b.built },
			Walk: func() string {
				if w := b.kernelValues().walker; w != nil {
					return w.Failed()
				}
				return ""
			},
			Stays:  staysRows.has,
			Spots:  peek[*spots.Spots](b, "spots"),
			Orders: peek[*orders.Orders](b, "orders"),
		})
	})
	b.starts = append(b.starts, st.Start)
	b.supplyAfter("publishStatus", st.Publish)
	// The town nearest to a point, which a bot given up on the earning mode
	// holds in.
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.NearestTown = st.NearestTown
	}
}
