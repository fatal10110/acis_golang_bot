package nav

import "github.com/fatal10110/acis_golang/shared/model/location"

// GroundShare samples the box x0..x1, y0..y1 on a grid step world units
// apart, at the points inside takes (nil takes every one): dry counts those
// Locate snaps at height z to a walkable cell, wet those it snaps to a floor
// in water. A point without geodata, or on a cell no walker stands on, counts
// as neither. The spot registry tells by it a territory that is mostly shore
// from one under water (#1276).
func (p *Planner) GroundShare(x0, y0, x1, y1, z, step int, inside func(x, y int) bool) (dry, wet int) {
	if step <= 0 {
		return 0, 0
	}
	s := getScratch()
	defer putScratch(s)
	for x := x0; x <= x1; x += step {
		for y := y0; y <= y1; y += step {
			if inside != nil && !inside(x, y) {
				continue
			}
			c, ok := p.Locate(location.Location{X: x, Y: y, Z: z})
			switch {
			case !ok:
			case p.Water.wet(c.X, c.Y, c.Z):
				wet++
			case p.walkable(s, c):
				dry++
			}
		}
	}
	return dry, wet
}
