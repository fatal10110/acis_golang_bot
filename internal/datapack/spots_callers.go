package datapack

import "math"

// helperCallers are the NPC templates whose server script calls more monsters
// when they are hit, and whose helpers no spawnlist row and no datapack
// attribute shows: the Imperial Gravekeeper, which calls four Imperial Slaves
// (27180) at 80, 40 and 20 % of its HP (server
// script/ai/individual/imperial_gravekeeper.go, #1628). It is a list of
// templates, not of spots: which spots one reaches is read from the makers
// (markCallers).
var helperCallers = []int32{27181}

// markCallers sets Spot.Caller on each spot within the aggro range of a
// territory one of helperCallers spawns in. An aggressive monster attacks a
// bot there on sight (server npc hostile_target.go, Aggressive), so the bot
// answers it whatever it chose to hunt. The range is the server's sphere: the
// plane gap between the two territories and the gap between their Z ranges
// together. A caller with no aggro range marks none: it waits to be hit.
func (d *Datapack) markCallers(spots []Spot) {
	for _, id := range helperCallers {
		npc, ok := d.NPCs[id]
		if !ok || npc.AggroRange <= 0 {
			continue
		}
		var homes []*Territory
		for _, m := range d.Spawnlist.Makers {
			for _, sp := range m.Spawns {
				if sp.NPCID != id {
					continue
				}
				for _, t := range m.Territories {
					if len(t.Nodes) >= 3 {
						homes = append(homes, t)
					}
				}
				break
			}
		}
		r := float64(npc.AggroRange)
		for i := range spots {
			for _, home := range homes {
				if territoriesWithin(spots[i].Territory, home, r) {
					spots[i].Caller = id
					break
				}
			}
		}
	}
}

// territoriesWithin reports whether some place of a lies within r of some
// place of b: their gap on the plane (0 when one holds a vertex of the other)
// and the gap between their Z ranges, together.
func territoriesWithin(a, b *Territory, r float64) bool {
	dz := zGap(a.MinZ, a.MaxZ, b.MinZ, b.MaxZ)
	if dz >= r {
		return false
	}
	return planeNear(a, b, math.Sqrt(r*r-dz*dz)) || planeNear(b, a, math.Sqrt(r*r-dz*dz))
}

// planeNear reports whether a vertex of a lies inside b's polygon, or within r
// of one of its edges.
func planeNear(a, b *Territory, r float64) bool {
	for _, p := range a.Nodes {
		if b.Contains(p) {
			return true
		}
		for i, j := 0, len(b.Nodes)-1; i < len(b.Nodes); j, i = i, i+1 {
			if segDist2(p, b.Nodes[j], b.Nodes[i]) < r*r {
				return true
			}
		}
	}
	return false
}
