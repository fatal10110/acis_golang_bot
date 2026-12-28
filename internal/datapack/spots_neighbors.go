package datapack

import (
	"math"
	"sort"
)

// Neighbor is one kind of aggressive monster around a spot that a bot farming
// there meets and does not hunt: what other makers keep within their aggro
// range of it, though the spot does not spawn them (or not these) (#1110),
// and aggressive FeedableBeasts, the spot's own maker's too (#1627).
type Neighbor struct {
	NPCID int32
	Level int
	// Combat is the template's combat stats, shared by every spot that has
	// the kind as a neighbor.
	Combat *Combat
	// Count is how many of the kind a bot at the spot has about it at any
	// moment, on average over the spot: each neighbor maker's declared
	// total, capped at its MaximumNPCs, times the share of the monsters
	// within aggro range of a point (those of its territories spread evenly
	// over them) times the share of the spot that is within reach of any of
	// its territories.
	Count float64
}

// NeighborCount is how many neighbor monsters a bot at the spot has about
// it on average (Neighbor.Count summed): the neighbors' part of the pack.
func (s *Spot) NeighborCount() float64 {
	var n float64
	for i := range s.Neighbors {
		n += s.Neighbors[i].Count
	}
	return n
}

// ownShareFloor keeps OwnShare above zero: a spot whose own monsters reach
// nothing still has them in a threat mean, weighed far below any neighbor.
const ownShareFloor = 1e-6

// OwnShare is the share of the spot's own aggressive monsters a bot there has
// about it: those spread evenly over the territory within the aggro range
// plus the clan call range of the bot (the unit Neighbor.Count is in).
// Spot.Mobs counts are territory totals, so a mean that mixes them with the
// neighbors scales them by it. At least ownShareFloor, and 1 for a spot with
// no area.
func (s *Spot) OwnShare() float64 {
	if s.Area <= 0 {
		return 1
	}
	r := float64(s.AggroRange + s.ClanRange)
	return max(ownShareFloor, min(1, math.Pi*r*r/s.Area))
}

const (
	// neighborGrid is the number of sample points per side over a spot's
	// bounding box; the ones inside its territory weigh the share of it a
	// neighbor reaches.
	neighborGrid = 8
	// neighborCell is the side of a cell of the index of the neighbor
	// makers' territories.
	neighborCell = 4096
	// neighborMinCount drops a neighbor kind that adds less than this to a
	// spot, as noise.
	neighborMinCount = 0.01
	// driftRange is the distance a monster of a maker with no territory
	// strays from its spawn point (npc hostile.go defaultDriftRange).
	driftRange = 200
)

// neighborMakers holds every maker's aggressive monsters, indexed by where
// they roam, for the neighbors of the spots.
type neighborMakers struct {
	makers []*neighborMaker
	cells  map[[2]int32][]int32
	// reach is the largest distance from a maker's territory or position at
	// which one of its monsters sees a target.
	reach float64
	seen  []uint32
	stamp uint32
}

// neighborMaker is a maker's aggressive monsters: its spawn rows and where
// they roam.
type neighborMaker struct {
	maker *Maker
	rows  []neighborRow
	// shapes are the territories of the maker that make a polygon.
	shapes []shape
	area   float64
}

// neighborRow is the aggressive monsters of one spawn of a maker.
type neighborRow struct {
	kind  Neighbor
	count float64
	// beast is set for a FeedableBeast (beastThreat): a neighbor of its own
	// maker's spot too.
	beast bool
	// privates are the minions each of its monsters brings, one entry for
	// each <private> row of a monster template (Count 1: per master).
	privates []Neighbor
	// reach is how far from where they roam they see a target.
	reach float64
	// points are the spawn's fixed positions with their share of its count,
	// none for a spawn placed in the maker's territories.
	points []neighborPoint
}

type neighborPoint struct {
	at    Position
	count float64
}

// shape is a territory with its bounding box.
type shape struct {
	t      *Territory
	lo, hi Point
}

func newShape(t *Territory) shape {
	lo := Point{X: math.MaxInt32, Y: math.MaxInt32}
	hi := Point{X: math.MinInt32, Y: math.MinInt32}
	for _, n := range t.Nodes {
		lo.X, lo.Y = min(lo.X, n.X), min(lo.Y, n.Y)
		hi.X, hi.Y = max(hi.X, n.X), max(hi.Y, n.Y)
	}
	return shape{t: t, lo: lo, hi: hi}
}

// newNeighborMakers indexes the aggressive monsters of d's makers: every
// maker the server spawns, whatever else keeps it out of Spots (an event,
// banned areas, a boss, a quest maker), since its monsters hit a bot at a
// spot all the same; only a maker with a spawn time (Maker.Timed) or one the
// server never has up (Maker.NeverUp), whose monsters are not there, and the
// spawns that are likely quest mobs (questMob) are left out, as Spots leaves
// them out.
func (d *Datapack) newNeighborMakers() *neighborMakers {
	nm := &neighborMakers{cells: map[[2]int32][]int32{}}
	kinds := map[int32]*Neighbor{}
	kind := func(id int32, n NPC) Neighbor {
		k, ok := kinds[id]
		if !ok {
			c := n.Combat
			k = &Neighbor{NPCID: id, Level: n.Level, Combat: &c}
			kinds[id] = k
		}
		return *k
	}
	for _, m := range d.Spawnlist.Makers {
		if m.Timed() || m.NeverUp {
			continue
		}
		var shapes []shape
		var area float64
		for _, t := range m.Territories {
			if len(t.Nodes) >= 3 {
				shapes = append(shapes, newShape(t))
				area += t.area()
			}
		}
		var rows []neighborRow
		var total int
		for _, sp := range m.Spawns {
			npc, ok := d.NPCs[sp.NPCID]
			if !ok || npc.AggroRange <= 0 || sp.Total <= 0 || questMob(npc, sp) {
				continue
			}
			beast := beastThreat(npc)
			switch {
			case beast, npc.Type == "Monster", npc.Type == "RaidBoss", npc.Type == "GrandBoss":
			default:
				continue
			}
			row := neighborRow{kind: kind(sp.NPCID, npc), count: float64(sp.Total), beast: beast, reach: float64(npc.AggroRange)}
			row.privates = d.neighborPrivates(sp, npc, kind)
			if len(sp.Positions) > 0 {
				row.points = positionShares(sp)
				if len(shapes) == 0 {
					row.reach += driftRange
				}
			} else if len(shapes) == 0 {
				continue
			}
			total += sp.Total
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			continue
		}
		scale := 1.0
		if m.MaximumNPCs > 0 && total > m.MaximumNPCs {
			scale = float64(m.MaximumNPCs) / float64(total)
		}
		nmk := &neighborMaker{maker: m, rows: rows, shapes: shapes, area: area}
		for i := range rows {
			r := &nmk.rows[i]
			r.count *= scale
			for j := range r.points {
				r.points[j].count *= scale
			}
			nm.reach = max(nm.reach, r.reach)
		}
		idx := int32(len(nm.makers))
		nm.makers = append(nm.makers, nmk)
		nm.index(idx, nmk)
	}
	nm.seen = make([]uint32, len(nm.makers))
	return nm
}

// neighborPrivates are the minions of spawn sp of template npc, one entry for
// each <private> row of a template that fights beside it (escorts) the
// datapack has, sp's own rows replacing npc's (Spawn.Privates), as minionsOf
// counts a spot's own: the server places one private per row for each master
// (CreatePrivates), and the datapack says nothing of whether the master
// summons it. kind is the shared Neighbor of a template.
func (d *Datapack) neighborPrivates(sp Spawn, npc NPC, kind func(int32, NPC) Neighbor) []Neighbor {
	privates := sp.Privates
	if len(privates) == 0 {
		privates = npc.Privates
	}
	var out []Neighbor
	for _, pr := range privates {
		mn, ok := d.NPCs[pr.NPCID]
		if !ok || !escorts(mn) {
			continue
		}
		k := kind(pr.NPCID, mn)
		k.Count = 1
		out = append(out, k)
	}
	return out
}

// positionShares is the fixed positions of sp with their share of its
// total: one position takes all, several take their chance in percent, or
// an equal share when none has a chance.
func positionShares(sp Spawn) []neighborPoint {
	sum := 0
	for _, p := range sp.Positions {
		sum += p.Chance
	}
	out := make([]neighborPoint, len(sp.Positions))
	for i, p := range sp.Positions {
		share := 1.0 / float64(len(sp.Positions))
		if sum > 0 {
			share = float64(p.Chance) / float64(sum)
		}
		out[i] = neighborPoint{at: p, count: float64(sp.Total) * share}
	}
	return out
}

// index files maker i under every cell its territories and positions cover.
func (nm *neighborMakers) index(i int32, m *neighborMaker) {
	add := func(lo, hi Point) {
		for cx := floorDiv(lo.X, neighborCell); cx <= floorDiv(hi.X, neighborCell); cx++ {
			for cy := floorDiv(lo.Y, neighborCell); cy <= floorDiv(hi.Y, neighborCell); cy++ {
				c := [2]int32{cx, cy}
				if l := nm.cells[c]; len(l) == 0 || l[len(l)-1] != i {
					nm.cells[c] = append(l, i)
				}
			}
		}
	}
	for _, s := range m.shapes {
		add(s.lo, s.hi)
	}
	for _, r := range m.rows {
		for _, p := range r.points {
			add(Point{X: p.at.X, Y: p.at.Y}, Point{X: p.at.X, Y: p.at.Y})
		}
	}
}

func floorDiv(a, b int32) int32 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// spotSamples are points inside a spot's territory, spread evenly over it:
// the places a bot there stands, weighing the share of it a neighbor reaches.
type spotSamples struct {
	lo, hi   Point
	zlo, zhi int32
	pts      []Point
}

func newSpotSamples(s *Spot) spotSamples {
	t := s.Territory
	sh := newShape(t)
	out := spotSamples{lo: sh.lo, hi: sh.hi, zlo: t.MinZ, zhi: t.MaxZ}
	w, h := int64(sh.hi.X-sh.lo.X), int64(sh.hi.Y-sh.lo.Y)
	for i := range int64(neighborGrid) {
		for j := range int64(neighborGrid) {
			p := Point{
				X: sh.lo.X + int32((2*i+1)*w/(2*neighborGrid)),
				Y: sh.lo.Y + int32((2*j+1)*h/(2*neighborGrid)),
			}
			if t.Contains(p) {
				out.pts = append(out.pts, p)
			}
		}
	}
	if len(out.pts) == 0 {
		out.pts = append(out.pts, s.Center)
	}
	return out
}

// neighborsOf are the neighbors of spot s of maker owner: the aggressive
// monsters of the other makers, and owner's aggressive FeedableBeasts, that
// roam within their aggro range of its territory (3D, as the server's aggro
// test is a sphere around the monster: the plane gap and the gap between the
// Z ranges together), at most once a kind, by template id. A maker the spot's
// is not on with is left out: one an event other than the spot's switches on,
// and the other half of a day and night pair (IsNight).
//
// privates are the minions of those neighbors: each neighbor monster a bot
// has about it brings one of each private kind its spawn carries, so a kind's
// Count is the sum of its masters' counts. They follow their master, so they
// are as near the bot as it is and are not capped again by the maker's
// MaximumNPCs (as Spot.Minions are not); a kind that is also a neighbor in its
// own right is in both, each count its own.
func (nm *neighborMakers) neighborsOf(s *Spot, owner *Maker) (out, privates []Neighbor) {
	smp := newSpotSamples(s)
	pad := int32(nm.reach)
	nm.stamp++
	at, atPriv := map[int32]int{}, map[int32]int{}
	for cx := floorDiv(smp.lo.X-pad, neighborCell); cx <= floorDiv(smp.hi.X+pad, neighborCell); cx++ {
		for cy := floorDiv(smp.lo.Y-pad, neighborCell); cy <= floorDiv(smp.hi.Y+pad, neighborCell); cy++ {
			for _, i := range nm.cells[[2]int32{cx, cy}] {
				if nm.seen[i] == nm.stamp {
					continue
				}
				nm.seen[i] = nm.stamp
				m := nm.makers[i]
				if !together(owner, m.maker) {
					continue
				}
				for ri := range m.rows {
					r := &m.rows[ri]
					if m.maker == owner && !r.beast {
						continue // the spot's own monsters are its Mobs
					}
					c := m.countAt(r, &smp)
					if c < neighborMinCount {
						continue
					}
					j, ok := at[r.kind.NPCID]
					if !ok {
						j = len(out)
						at[r.kind.NPCID] = j
						out = append(out, r.kind)
					}
					out[j].Count += c
					for _, p := range r.privates {
						j, ok := atPriv[p.NPCID]
						if !ok {
							j = len(privates)
							atPriv[p.NPCID] = j
							p.Count = 0
							privates = append(privates, p)
						}
						privates[j].Count += c
					}
				}
			}
		}
	}
	byID := func(l []Neighbor) func(a, b int) bool {
		return func(a, b int) bool { return l[a].NPCID < l[b].NPCID }
	}
	sort.Slice(out, byID(out))
	sort.Slice(privates, byID(privates))
	return out, privates
}

// together reports whether makers a and b are on at once: neither is
// switched on by an event the other is not, and they are not the day and
// the night half of a pair. An all-day spot takes both halves of a pair: no
// fit verdict of a shipped spot differs for it (#1644,
// docs/new-brain/day-night-spots.md).
func together(a, b *Maker) bool {
	if b.Event != "" && b.Event != a.Event {
		return false
	}
	na, oka := a.Params["IsNight"]
	nb, okb := b.Params["IsNight"]
	return !(oka && okb && na != nb)
}

// countAt is how many of row r's monsters a bot at the sampled spot has
// about it on average: 0 when none of its territories or positions is within
// reach of a sample.
func (m *neighborMaker) countAt(r *neighborRow, smp *spotSamples) float64 {
	if len(r.points) > 0 {
		var n float64
		for _, p := range r.points {
			n += p.count * m.reached(smp, func(pt Point) bool { return pointReach(smp, pt, p.at, r.reach) })
		}
		return n
	}
	share := m.reached(smp, func(pt Point) bool {
		for i := range m.shapes {
			if m.shapes[i].reaches(smp, pt, r.reach) {
				return true
			}
		}
		return false
	})
	if share == 0 {
		return 0
	}
	// Spread evenly over the maker's territories, those within r of a point.
	density := 1.0
	if m.area > 0 {
		density = min(1, math.Pi*r.reach*r.reach/m.area)
	}
	return r.count * density * share
}

// reached is the share of smp's points for which in holds.
func (m *neighborMaker) reached(smp *spotSamples, in func(Point) bool) float64 {
	n := 0
	for _, p := range smp.pts {
		if in(p) {
			n++
		}
	}
	return float64(n) / float64(len(smp.pts))
}

// zGap is the distance between the Z ranges [a0, a1] and [b0, b1], 0 when
// they overlap.
func zGap(a0, a1, b0, b1 int32) float64 {
	return float64(max(0, max(a0, b0)-min(a1, b1)))
}

// pointReach reports whether a monster at the fixed position at sees a
// target at p anywhere in the spot's Z range, within r.
func pointReach(smp *spotSamples, p Point, at Position, r float64) bool {
	dz := zGap(smp.zlo, smp.zhi, at.Z, at.Z)
	dx, dy := float64(p.X-at.X), float64(p.Y-at.Y)
	return dx*dx+dy*dy+dz*dz < r*r
}

// reaches reports whether a monster roaming the territory sees a target at p
// anywhere in the spot's Z range, from some place of it.
func (s shape) reaches(smp *spotSamples, p Point, r float64) bool {
	dz := zGap(smp.zlo, smp.zhi, s.t.MinZ, s.t.MaxZ)
	if dz >= r {
		return false
	}
	budget := math.Sqrt(r*r - dz*dz)
	if float64(p.X) < float64(s.lo.X)-budget || float64(p.X) > float64(s.hi.X)+budget ||
		float64(p.Y) < float64(s.lo.Y)-budget || float64(p.Y) > float64(s.hi.Y)+budget {
		return false
	}
	if s.t.Contains(p) {
		return true
	}
	n := len(s.t.Nodes)
	b2 := budget * budget
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		if segDist2(p, s.t.Nodes[j], s.t.Nodes[i]) < b2 {
			return true
		}
	}
	return false
}

// segDist2 is the squared distance from p to the segment ab on the plane.
func segDist2(p, a, b Point) float64 {
	px, py := float64(p.X), float64(p.Y)
	ax, ay := float64(a.X), float64(a.Y)
	dx, dy := float64(b.X)-ax, float64(b.Y)-ay
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = max(0, min(1, ((px-ax)*dx+(py-ay)*dy)/l2))
	}
	ex, ey := px-(ax+t*dx), py-(ay+t*dy)
	return ex*ex + ey*ey
}

// NeighborPrivateCount is how many minions of the neighbors a bot at the spot
// has about it on average (Spot.NeighborPrivates summed): the pack the
// readings that sum the attackers add to NeighborCount.
func (s *Spot) NeighborPrivateCount() float64 {
	var n float64
	for i := range s.NeighborPrivates {
		n += s.NeighborPrivates[i].Count
	}
	return n
}
