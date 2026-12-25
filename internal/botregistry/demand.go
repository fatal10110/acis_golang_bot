package botregistry

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// DemandSource is where an organizer reads the hunt orders it forms demand
// parties for (DH5, docs/demand-hunts.md "Demand parties"): the store
// registry's demand ledger (DH3, DH4) over the spot registry's spots. Either
// nil, or no ledger built yet, forms no demand party and leaves the plans as
// they were.
type DemandSource struct {
	Stores *botclient.StoreRegistry
	Spots  *botclient.SpotRegistry
	// Travel is the travel map the recipe drive reads the recipes and their sources from (#1552);
	// nil leaves the drive with nothing to hunt.
	Travel *botclient.TravelMap
}

// demandOrders are the hunt orders of a DemandSource, read again only when
// the ledger changes: the ledger is immutable once published and rebuilt
// every demandGap, so a pass reuses its last read. The organizer's
// goroutine owns it.
type demandOrders struct {
	ledger *botclient.Ledger
	orders []botparty.HuntOrder
}

// read are src's hunt orders for policy p, highest worth first: nil with
// demand parties off (Demand.Parties 0), no source or no ledger. Each is
// priced at a whole drop share (the ledger's orders at level 1: a demand
// party's hitters stand within botparty.HitGap of the template) with its
// spoil, every spot it holds admitted (the planner admits a Seven Signs spot
// by its members' SignsEvents), and carries its hunt items with units
// outstanding and their sum.
func (d *demandOrders) read(src DemandSource, p botparty.Demand) []botparty.HuntOrder {
	if p.Parties <= 0 || src.Stores == nil || src.Spots == nil {
		return nil
	}
	l := src.Stores.Ledger()
	if l == nil {
		d.ledger, d.orders = nil, nil
		return nil
	}
	if l == d.ledger {
		return d.orders
	}
	spots := src.Spots.Spots()
	var out []botparty.HuntOrder
	for _, o := range l.Orders(spots, 1, true, nil) {
		h := botparty.HuntOrder{NPC: o.NPC, Level: int32(o.Level), Drop: o.Drop, Spoiled: o.Spoiled}
		for _, it := range l.Items {
			if it.Hunt > 0 && it.Outstanding > 0 && slices.Contains(it.Monsters, o.NPC) {
				h.Items = append(h.Items, it.Item)
				h.Units += it.Outstanding
			}
		}
		slices.Sort(h.Items)
		for _, s := range o.Spots {
			sp := &spots[s.Spot]
			h.Spots = append(h.Spots, botparty.OrderSpot{
				Spot: sp.Maker, Share: s.Share, Event: s.Event,
				Center: botparty.Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z},
			})
		}
		out = append(out, h)
	}
	d.ledger, d.orders = l, out
	return out
}

// partyHunt is the hunt a lead carries to its bot, nil for none.
func partyHunt(h *botparty.Hunt) *botclient.PartyHunt {
	if h == nil {
		return nil
	}
	return &botclient.PartyHunt{
		NPC: h.NPC, Level: h.Level, Spot: h.Spot, Items: slices.Clone(h.Items),
		NonHitters: slices.Clone(h.NonHitters), Receiver: h.Receiver,
	}
}

// orderKills are a Status's kill times as the planner reads them.
func orderKills(ks []botclient.OrderKill) []botparty.OrderKill {
	if len(ks) == 0 {
		return nil
	}
	out := make([]botparty.OrderKill, len(ks))
	for i, k := range ks {
		out[i] = botparty.OrderKill{NPC: k.NPC, Seconds: k.Seconds, Spots: slices.Clone(k.Spots)}
	}
	return out
}

// PartyHuntInfo is a demand party's order (DH5): its template and level,
// the spot its leader claims, its hunt items and their units outstanding,
// its worth an hour at the last pass, the member holding the items' sale
// route and the members marked non-hitters.
type PartyHuntInfo struct {
	NPC, Level int32
	Spot       string
	Items      []int32
	Units      int64
	Worth      float64
	Receiver   string
	NonHitters []string
}

// huntInfo is pt's order for the panel, nil for a party of no order.
func huntInfo(pt *botparty.Party) *PartyHuntInfo {
	h := pt.Hunt
	if h == nil {
		return nil
	}
	return &PartyHuntInfo{
		NPC: h.NPC, Level: h.Level, Spot: h.Spot, Items: slices.Clone(h.Items), Units: pt.Units, Worth: pt.Worth,
		Receiver: h.Receiver, NonHitters: slices.Clone(h.NonHitters),
	}
}
