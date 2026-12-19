package nav

import "github.com/fatal10110/acis_golang/shared/model/location"

// GroundShare samples the box x0..x1, y0..y1 on a grid step world units
// apart, at the points inside takes (nil takes every one): dry counts those
// Locate snaps at the middle of the height band zlo..zhi to a walkable cell,
// wet those it snaps to a floor in water. A point without geodata, on a cell
// no walker stands on, or whose cell floor lies outside the band counts as
// neither: the server spawns a monster at the geodata height nearest the
// middle of the territory's band and draws again when that lies outside it
// (shared model/spawn randomLocation), so ground off the band holds no
// monster, however dry (the t21_24_094xx's mountain tops 4000 over their
// sea floor, #1306). The spot registry tells by it a territory that is
// mostly shore from one under water (#1276).
func (p *Planner) GroundShare(x0, y0, x1, y1, zlo, zhi, step int, inside func(x, y int) bool) (dry, wet int) {
	if step <= 0 {
		return 0, 0
	}
	s := getScratch()
	defer putScratch(s)
	z := zlo + (zhi-zlo)/2
	for x := x0; x <= x1; x += step {
		for y := y0; y <= y1; y += step {
			if inside != nil && !inside(x, y) {
				continue
			}
			c, ok := p.Locate(location.Location{X: x, Y: y, Z: z})
			switch {
			case !ok, int(c.Z) < zlo, int(c.Z) > zhi:
			case p.Water.wet(c.X, c.Y, c.Z):
				wet++
			case p.walkable(s, c):
				dry++
			}
		}
	}
	return dry, wet
}

// DryRange is the lowest and highest floor, over the points of the box
// GroundShare samples, that Locate snaps at height z to a walkable cell out
// of water, at any height, and whether there is any (a range of 0..0 is dry
// ground at height 0 when it is). The spot registry's start line shows by it
// where a territory's dry ground lies against its spawn band.
func (p *Planner) DryRange(x0, y0, x1, y1, z, step int, inside func(x, y int) bool) (low, high int, found bool) {
	if step <= 0 {
		return 0, 0, false
	}
	s := getScratch()
	defer putScratch(s)
	for x := x0; x <= x1; x += step {
		for y := y0; y <= y1; y += step {
			if inside != nil && !inside(x, y) {
				continue
			}
			c, ok := p.Locate(location.Location{X: x, Y: y, Z: z})
			if !ok || p.Water.wet(c.X, c.Y, c.Z) || !p.walkable(s, c) {
				continue
			}
			if !found {
				low, high, found = int(c.Z), int(c.Z), true
			}
			low, high = min(low, int(c.Z)), max(high, int(c.Z))
		}
	}
	return low, high, found
}
