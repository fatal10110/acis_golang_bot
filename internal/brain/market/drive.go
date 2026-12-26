package market

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The recipe drive's bot side (#1552, docs/recipe-drive.md): the organizer publishes a board in the
// store registry (botclient.DriveBoard) and the bots read it: a workshop asks only for the recipe it
// is assigned, every bot lists its kill times against the drive's monsters (its spots filtered by the
// fight model with the pack read as ReadAdded), the leader of a drive party claims its spot by the
// same reading, and a bot that holds recipe scrolls says so (NoteHeld). With no board published,
// every one of them does what it did.

const (
	// heldGap is how often a bot reports the scrolls it holds when they did not change: a third of
	// the time the registry counts a report for (botclient.HeldTTL).
	heldGap = botclient.HeldTTL / 3
)

// drive is the drive's board, nil with no registry or none published (the drive off).
func (m *Market) drive() *botclient.DriveBoard {
	if r := m.registry(); r != nil {
		return r.Drive()
	}
	return nil
}

// driveAsk is the recipe the drive assigns the workshop at now (DriveBoard.Assign over the roster of
// the board): its ask, nil for none, and the board, nil with no drive.
func (m *Market) driveAsk(now time.Time) (*botclient.DriveBoard, *botclient.DriveAsk) {
	b := m.drive()
	if b == nil {
		return nil, nil
	}
	scroll := b.Assign(m.readBoard(now).Roster())[m.d.World.Self.ObjectID]
	i := slices.IndexFunc(b.Asks, func(a botclient.DriveAsk) bool { return a.Scroll == scroll })
	if scroll == 0 || i < 0 {
		return b, nil
	}
	return b, &b.Asks[i]
}

// driveHunt reports whether h is a hunt of the drive: an item of it a recipe of the board. It does
// not ask the watch list: the list moves on while a party hunts, and the pack reading of the claim
// is a gate that must not depend on it.
func (m *Market) driveHunt(h *botclient.PartyHunt) bool {
	b := m.drive()
	return b != nil && slices.ContainsFunc(h.Items, func(it int32) bool { return b.Managed(it) || b.HasPart(it) })
}

// readyParts are the parts a learned gear target of the workshop makes its piece with once the part
// is found (#1575): the target's chain, planned from the stock the craft step reads (carried and the
// private warehouse's), lacks nothing but the part and what a spawned merchant sells, which the shop
// errand buys (the armor chain, #1574). A chain that lacks a base material no merchant sells (the
// Crystal D of a D-grade piece, while no workshop crystallizes) or an intermediate never made has no
// ready part: its part is worth no hunt. Every target is planned once, whatever the parts asked
// about. Nil before the private warehouse was looked at.
func (m *Market) readyParts() map[int32]bool {
	t, st := m.travel(), m.d.Warehouse.Private()
	if t == nil || !st.Known {
		return nil
	}
	stock := make(map[int32]int64)
	for _, r := range st.Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	in := view.WorkshopInput(m.d.World, m.d.Persona, t, view.CraftStock(m.d.World, m.d.Persona, t), stock)
	ready := make(map[int32]bool)
	for _, tg := range craftplan.Targets(in, m.workshopGear()) {
		if !tg.Learned {
			continue
		}
		need, ok := craftplan.Shortfall(in, craftConfig(), tg.Recipe, 1)
		if !ok || need.Exhausted {
			continue
		}
		// The one item of the chain no merchant sells is the part this target waits for.
		var part int32
		unsold := 0
		for _, g := range need.Lacks {
			if g.ItemID != adenaID && g.ItemID != part && !t.SpawnedSold()[g.ItemID] {
				part, unsold = g.ItemID, unsold+1
			}
		}
		if unsold == 1 {
			ready[part] = true
		}
	}
	return ready
}

// driveKills sets in out the bot's solo kill times against the monsters the drive watches, on the
// first spot that holds one it may farm (open), whatever its level over the monster: the planner
// weighs the cut the level rule makes (botparty.DropShare). Its Spots are those it can walk to
// (walkSpots) and whose pack it passes in the gear it wears with the neighbors added as attackers
// (DemandReadFits, charmodel.ReadAdded): a spot it fails is none of its Spots, so the organizer
// forms no drive party for it. A monster out already has (a top hunt order) keeps its kill time and
// loses the Spots that fail the reading. A monster the bot has no open spot for is left out.
func (m *Market) driveKills(out []botclient.OrderKill, all []datapack.Spot, open []bool, now time.Time) []botclient.OrderKill {
	b := m.drive()
	if b == nil || len(b.Watch) == 0 {
		return out
	}
	here, onNav := m.locate(now)
	for _, npc := range b.Watch {
		var holds []botclient.OrderSpot
		for i := range all {
			if open[i] && slices.ContainsFunc(all[i].Monsters, func(mob datapack.Mob) bool { return mob.NPCID == npc }) {
				holds = append(holds, botclient.OrderSpot{Spot: i})
			}
		}
		if len(holds) == 0 {
			continue
		}
		// The reach is judged before the reading: the reading is the costly part.
		var makers []string
		if onNav {
			for _, o := range holds {
				if w := m.walkSpots(here, []botclient.OrderSpot{o}); len(w) == 1 && m.d.Spots.DemandReadFits(&all[o.Spot], now) {
					makers = append(makers, w[0])
				}
			}
		}
		if j := slices.IndexFunc(out, func(k botclient.OrderKill) bool { return k.NPC == npc }); j >= 0 {
			out[j].Spots = slices.DeleteFunc(out[j].Spots, func(maker string) bool { return !slices.Contains(makers, maker) })
			continue
		}
		one := datapack.Spot{Monsters: slices.DeleteFunc(slices.Clone(all[holds[0].Spot].Monsters), func(mob datapack.Mob) bool { return mob.NPCID != npc })}
		t, ok := m.d.Spots.KillTime(&one)
		if !ok {
			continue
		}
		out = append(out, botclient.OrderKill{NPC: npc, Seconds: t, Spots: makers})
	}
	return out
}

// NoteHeld reports to the drive's board which recipe scrolls the bot holds, carried or stored in its
// private warehouse (the project's scroll sale reads them): the drive counts a held scroll before it
// sends a group to hunt it. It tells the registry when the set changed and every heldGap otherwise.
// Off: nothing.
func (m *Market) NoteHeld(held map[int32]bool, now time.Time) {
	if !m.on() || m.registry() == nil {
		return
	}
	r := m.registry()
	ids := make([]int32, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	d := &m.hunt
	if slices.Equal(ids, d.heldSent) && now.Sub(d.heldAt) < heldGap {
		return
	}
	d.heldSent, d.heldAt = ids, now
	r.NoteHeld(m.d.World.Self.ObjectID, ids, now)
}
