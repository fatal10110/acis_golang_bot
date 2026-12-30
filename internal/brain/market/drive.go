package market

import (
	"maps"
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
// same reading, and a bot that holds recipe scrolls or parts says so (NoteHeld, noteHeldParts). With no board published,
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
// the board, those with a place on their dwarven page and those with a full one that take one of the
// asks, roomFor, #1614): its ask, nil for none, and the board, nil with no drive.
func (m *Market) driveAsk(now time.Time) (*botclient.DriveBoard, *botclient.DriveAsk) {
	b := m.drive()
	if b == nil {
		return nil, nil
	}
	roster := m.readBoard(now).Roster()
	if t := m.travel(); t != nil {
		roster = slices.DeleteFunc(slices.Clone(roster), func(e botclient.RosterEntry) bool {
			return view.PageFull(m.d.World, t.Recipes(), e.Book(), true) && !roomFor(e, b.Asks)
		})
	}
	scroll := b.Assign(roster)[m.d.World.Self.ObjectID]
	i := slices.IndexFunc(b.Asks, func(a botclient.DriveAsk) bool { return a.Scroll == scroll })
	if scroll == 0 || i < 0 {
		return b, nil
	}
	return b, &b.Asks[i]
}

// roomFor reports whether a workshop with a full dwarven page takes one of asks all the same: a
// workshop of the new brain names in its roster entry's skips every scroll it takes none of, so it
// takes one it does not skip by deleting a recipe (#1614). Assign passes over the others (no
// ReadsDrive, the recipe in the book), and every workshop reads the same roster, so they assign alike.
func roomFor(e botclient.RosterEntry, asks []botclient.DriveAsk) bool {
	return slices.ContainsFunc(asks, func(a botclient.DriveAsk) bool { return !slices.Contains(e.Skip(), a.Scroll) })
}

// shelf is the workshop's book against the board's roster at now (view.Shelf, #1614): the
// workshop's own (Hooks.Shelf) when it is set, else one that deletes nothing; it takes every recipe
// without a board.
func (m *Market) shelf(now time.Time) view.Shelf {
	if m.registry() == nil {
		return view.Shelf{}
	}
	if f := m.d.Hooks.Shelf; f != nil {
		return f()
	}
	return view.NewShelf(m.d.World, m.travel(), m.readBoard(now).Roster())
}

// driveHunt reports whether h is a hunt of the drive: an item of it a recipe of the board. It does
// not ask the watch list: the list moves on while a party hunts, and the pack reading of the claim
// is a gate that must not depend on it.
func (m *Market) driveHunt(h *botclient.PartyHunt) bool {
	b := m.drive()
	return b != nil && slices.ContainsFunc(h.Items, func(it int32) bool { return b.Managed(it) || b.HasPart(it) })
}

// partPieces is how many pieces of one target the want of a part counts parts for (#1587): the
// parts of three pieces, the bound the workshop's own plan keeps (workshopCrafts).
const partPieces = 3

// readyParts are the parts of the drive's board a learned gear target of the workshop makes its
// piece with once they are found (#1575), each with the units the workshop wants of it (#1587): the
// target's chain, planned from the stock the craft step reads (carried and the private warehouse's),
// lacks the part, and beside it only what a spawned merchant sells (the shop errand buys it, the
// armor chain, #1574) or what monsters give (the workshop's want of it stands at the same time,
// craftLacks and the hook's shortfall). A chain that lacks a material no merchant sells and no
// monster gives (the Crystal D of a D-grade piece, an intermediate never made) has no ready part:
// its part is worth no hunt.
//
// The units are what a chain of partPieces pieces lacks of the part when one piece's chain lacks
// the part alone, or no unsold item: the stock that holds one piece's parts leaves the want for the
// next two. While one piece still lacks something a monster gives beside the part, they are one
// piece's: parts for pieces that wait on another material are not bought ahead. Two targets of one
// part want the most of them, not the sum: the pieces are the same three. Every target is planned
// once, whatever the parts asked about. Nil before the private warehouse was looked at.
func (m *Market) readyParts(board *botclient.DriveBoard) map[int32]int32 {
	in, ok := m.stockInput()
	if !ok {
		return nil
	}
	t := m.travel()
	ready := make(map[int32]int32)
	for _, tg := range craftplan.Targets(in, m.workshopGear()) {
		if !tg.Learned {
			continue
		}
		need, ok := craftplan.Shortfall(in, craftConfig(), tg.Recipe, 1)
		if !ok || need.Exhausted {
			continue
		}
		lacks := unsoldLacks(t, need)
		// The pieces' plan: a chain that lacks nothing unsold for one piece may lack the part for the
		// next two, and a chain that lacks the part for one lacks it more for three.
		many, ok := craftplan.Shortfall(in, craftConfig(), tg.Recipe, partPieces)
		pieces := ok && !many.Exhausted
		if pieces && len(lacks) == 0 {
			lacks = unsoldLacks(t, many)
		}
		for _, p := range lacks {
			if !board.HasPart(p.ItemID) || slices.ContainsFunc(lacks, func(g datapack.Ingredient) bool {
				return g.ItemID != p.ItemID && !m.given(g.ItemID)
			}) {
				continue
			}
			units := p.Count
			if pieces && len(lacks) == 1 {
				units = max(units, lackOf(many, p.ItemID))
			}
			ready[p.ItemID] = max(ready[p.ItemID], units)
		}
	}
	return ready
}

// given reports whether a monster drops or spoils item id: a find can bring it.
func (m *Market) given(id int32) bool {
	d := &m.hunt
	if d.given == nil {
		d.given = make(map[int32]bool)
		for _, drops := range m.travel().Drops() {
			for _, x := range drops {
				d.given[x.Item()] = true
			}
		}
	}
	return d.given[id]
}

// stockInput is a craft plan's input from the crafting stock carried and in the private warehouse,
// false without a travel map or before the warehouse was looked at.
func (m *Market) stockInput() (craftplan.Input, bool) {
	t, st := m.travel(), m.d.Warehouse.Private()
	if t == nil || !st.Known {
		return craftplan.Input{}, false
	}
	stock := make(map[int32]int64)
	for _, r := range st.Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	return view.WorkshopInput(m.d.World, m.d.Persona, t, view.CraftStock(m.d.World, m.d.Persona, t), stock), true
}

// craftLacks are the units of each item one craft of a learned gear target lacks of the stock, the
// most over the targets and not their sum: the units a workshop wants of a material (#1595). The
// targets are those Spots.HuntShortfall plans, a plan that stopped at its work bound left out. Nil
// before the warehouse was looked at.
func (m *Market) craftLacks() map[int32]int32 {
	in, ok := m.stockInput()
	if !ok {
		return nil
	}
	t := m.travel()
	lacks := make(map[int32]int32)
	for _, tg := range craftplan.Targets(in, m.workshopGear()) {
		if !tg.Learned {
			continue
		}
		need, ok := craftplan.Shortfall(in, craftConfig(), tg.Recipe, 1)
		if !ok || need.Exhausted || view.ShotWithoutCrystal(t, tg.Product, need.Lacks) {
			continue
		}
		for _, g := range need.Lacks {
			lacks[g.ItemID] = max(lacks[g.ItemID], g.Count)
		}
	}
	return lacks
}

// unsoldLacks are need's lacks no spawned merchant sells (and no adena).
func unsoldLacks(t *botclient.TravelMap, need craftplan.Need) (out []datapack.Ingredient) {
	for _, g := range need.Lacks {
		if g.ItemID != adenaID && !t.SpawnedSold()[g.ItemID] {
			out = append(out, g)
		}
	}
	return out
}

// lackOf is how many of item need lacks.
func lackOf(need craftplan.Need, item int32) int32 {
	for _, g := range need.Lacks {
		if g.ItemID == item {
			return g.Count
		}
	}
	return 0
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

// noteHeldParts reports to the drive's board the units of its parts the bot carries (#1587), every
// demand tick: the drive counts them against a workshop's want before it sends a group to hunt the
// part. Only the carried ones count, as the hand-over trades them and a find is noted by them
// (wantChecks), only those the bot would sell (saleItems: an unequipped stack that sells, so not
// what its own recipe project keeps, not what it demands itself), and not a workshop's, whose want
// is net of its own stock. Only the carried parts are asked about (#1613): what the bot keeps costs
// too much to ask of the whole bag each tick. It tells
// the registry when the units changed and every heldGap otherwise (the registry counts a report for
// HeldTTL); the report is an in-process call, no packet. A bot with no sale route (itemSaleOn: no workshop) holds a
// part for no workshop. Off: nothing.
func (m *Market) noteHeldParts(now time.Time) {
	r, d := m.registry(), &m.hunt
	if r == nil {
		return
	}
	var held map[int32]int32
	if b := m.drive(); b != nil && m.itemSaleOn() {
		for _, id := range b.Parts {
			if view.CarriedLoose(m.d.World, id) > 0 && m.sells(id) {
				if held == nil {
					held = make(map[int32]int32)
				}
				held[id] = m.carried(id)
			}
		}
	}
	if len(held) == 0 && len(d.partsSent) == 0 || maps.Equal(held, d.partsSent) && now.Sub(d.partsAt) < heldGap {
		return
	}
	d.partsSent, d.partsAt = held, now
	r.NoteHeldParts(m.d.World.Self.ObjectID, held, now)
}
