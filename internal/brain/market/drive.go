package market

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The recipe drive's bot side (#1552, docs/recipe-drive.md): the organizer publishes a board in the
// store registry (botclient.DriveBoard) and the bots read it: a workshop asks only for the recipe it
// is assigned, every bot lists its kill times against the drive's monsters (its spots filtered by the
// fight model with the pack read as ReadAdded), the leader of a drive party claims its spot by the
// same reading, and a bot that holds recipe scrolls says so (NoteHeld). With no board published,
// every one of them does what it did.

const (
	// driveAbove is how many levels past the monster the bot may stand for it to report a kill time
	// against it: past HitGap the drops are cut by 18 % a level to 10 % (the level rule), and 5 levels
	// more reach the floor: a bot higher up gives a drive group nothing.
	driveAbove = 15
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

// driveHunt reports whether h is a hunt of the drive: its monster one the board watches and an item
// of it a recipe of the board.
func (m *Market) driveHunt(h *botclient.PartyHunt) bool {
	b := m.drive()
	return b != nil && b.Watches(h.NPC) && slices.ContainsFunc(h.Items, b.Managed)
}

// driveKills appends to out the bot's solo kill times against the monsters the drive watches that out
// has none of: on the first spot that holds one it may farm (open), with the spots it can walk to
// and whose pack it passes in the gear it wears with the neighbors added as attackers
// (DemandReadFits, charmodel.ReadAdded): a spot it fails is none of its Spots, so the organizer
// forms no drive party for it. A monster the bot is far over (driveAbove) or has no such spot for
// is left out.
func (m *Market) driveKills(out []botclient.OrderKill, all []datapack.Spot, open []bool, now time.Time) []botclient.OrderKill {
	b := m.drive()
	if b == nil || len(b.Watch) == 0 {
		return out
	}
	level := int(m.d.World.Self.Level)
	here, onNav := m.locate(now)
	for _, npc := range b.Watch {
		if slices.ContainsFunc(out, func(k botclient.OrderKill) bool { return k.NPC == npc }) {
			continue
		}
		var spots []botclient.OrderSpot
		first := -1
		for i := range all {
			if !open[i] {
				continue
			}
			for _, mob := range all[i].Monsters {
				if mob.NPCID != npc {
					continue
				}
				if level-mob.Level > driveAbove {
					break
				}
				if first < 0 {
					first = i
				}
				if m.d.Spots.DemandReadFits(&all[i], now) {
					spots = append(spots, botclient.OrderSpot{Spot: i})
				}
				break
			}
		}
		if first < 0 {
			continue
		}
		one := datapack.Spot{Monsters: slices.DeleteFunc(slices.Clone(all[first].Monsters), func(mob datapack.Mob) bool { return mob.NPCID != npc })}
		t, ok := m.d.Spots.KillTime(&one)
		if !ok {
			continue
		}
		k := botclient.OrderKill{NPC: npc, Seconds: t}
		if onNav {
			k.Spots = m.walkSpots(here, spots)
		}
		out = append(out, k)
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
