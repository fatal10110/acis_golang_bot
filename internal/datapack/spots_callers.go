package datapack

import "slices"

// markHelperGround sets Spot.HelperCaller on each spot with a place within
// the caller's aggro range of a territory where a helper caller
// (CallsHelpers) spawns, in the plane gap and the Z gap together, as the
// neighbors are read (neighborsOf). The helpers it calls are on no spawnlist
// row: they stay where they were called, after their caller died too, and
// attack on sight, so not picking the caller does not keep a bot at such a
// spot alive (callers.go). The caller's makers are read from the spawnlist
// directly: they are quest makers, which Spots and the neighbors leave out. A
// maker with a spawn time or one the server never has up calls nothing.
func (d *Datapack) markHelperGround(spots []Spot) {
	for _, m := range d.Spawnlist.Makers {
		if m.Timed() || m.NeverUp {
			continue
		}
		for _, sp := range m.Spawns {
			if !CallsHelpers(sp.NPCID) {
				continue
			}
			reach := float64(d.NPCs[sp.NPCID].AggroRange)
			for _, t := range m.Territories {
				ground := newShape(t)
				for i := range spots {
					smp := newSpotSamples(&spots[i])
					if slices.ContainsFunc(smp.pts, func(p Point) bool { return ground.reaches(&smp, p, reach) }) {
						spots[i].HelperCaller = sp.NPCID
					}
				}
			}
		}
	}
}
