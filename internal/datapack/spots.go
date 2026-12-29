package datapack

import (
	"math"
	"strings"
)

// Spot is a farming spot: the territory of one spawnlist maker and the
// levels of the monsters it spawns there.
type Spot struct {
	// Maker is the maker's name.
	Maker string
	// Event is the Seven Signs event that switches the maker on
	// (SevenSignsEvent), empty for a maker that no event switches.
	Event string
	// Half is the half of the in-game day the maker's monsters are spawned in.
	Half Half
	// Territory is the maker's first territory; Center is a point inside it
	// near its middle and Z the middle of its height band.
	Territory *Territory
	Center    Point
	Z         int32
	// MinLevel and MaxLevel bound the levels of its monsters.
	MinLevel, MaxLevel int
	// AggroLevel is the highest level of an aggressive monster (AggroRange
	// above 0) among them, 0 when none is aggressive.
	AggroLevel int
	// MaximumNPCs is the maker's declared cap, before the server's spawn
	// multiplier.
	MaximumNPCs int
	// Area is the territory's area on the X/Y plane.
	Area float64
	// Aggressive is the number of aggressive monsters the maker keeps, its
	// declared totals capped at MaximumNPCs, and the minions of those (the
	// pack that draws on a bot); AggroRange, ClanRange and RunSpeed are the
	// largest aggro range, clan call range and run speed among the monsters
	// themselves, not their minions.
	Aggressive, AggroRange, ClanRange int
	RunSpeed                          float64
	// Mobs are its aggressive monsters, one per spawn: what a bot weighs a
	// fight there with.
	Mobs []Mob
	// Minions are the escorts of its aggressive monsters (<private> rows),
	// one row per kind a monster has, its Count that monster's spawn total.
	// They fight beside their master and add to the damage a bot takes
	// there, and count in the pack size; a bot does not choose to kill them
	// and weighs neither the earnings nor the levels by them, so they are in
	// neither Mobs nor Monsters (#1234).
	Minions []Mob
	// Neighbors are the threats about the spot that are no target: the
	// aggressive monsters of other makers within their aggro range of the
	// territory, and the aggressive FeedableBeasts, the maker's own among
	// them (#1627), each kind with how many a bot at the spot has about it
	// on average (Neighbor, spots_neighbors.go). They hit a bot there as
	// the spot's own monsters do, so they add to the damage it takes and
	// count in the pack size; a bot does not choose to kill them, so they
	// are in neither Mobs nor Monsters (#1110).
	Neighbors []Neighbor
	// NeighborPrivates are the minions of the Neighbors' monsters (<private>
	// rows), each kind with how many a bot at the spot has about it: its
	// masters' counts summed, as Spot.Minions are the spot's own. A Troop
	// Leader counts in Neighbors and its three privates here. They hit a bot
	// as the neighbors do, but are not in Neighbors, NeighborCount or the
	// pack size, whose numbers they leave as they are: a reading of the pack
	// opts in to them (charmodel.FightInput.NeighborPrivates).
	NeighborPrivates []Neighbor
	// Monsters are all its monsters, aggressive or not, one per spawn: what
	// a bot weighs the spot's earnings with (#527).
	Monsters []Mob
	// Gated is the residence id behind whose siege gates the spot lies, so a
	// bot that walks in cannot walk out (brain/spots MarkGated, #1633), 0 for
	// none. It is read from the geodata, so Spots leaves it unset.
	Gated int
	// HelperCaller is the helper caller (CallsHelpers) on whose ground the
	// spot lies, so the helpers it has called stand about it (#1628,
	// spots_callers.go), 0 for none.
	HelperCaller int32
}

// Unfarmable reports whether the new brain never farms the spot, whatever
// the bot: it lies behind siege gates (Gated) or on a helper caller's ground
// (HelperCaller). The present brain does not ask it.
func (s *Spot) Unfarmable() bool { return s.Gated != 0 || s.HelperCaller != 0 }

// Mob is one kind of monster a spot spawns: its template, its level, its
// combat stats, how many of it the spawn declares and the exp a kill
// rewards (NPC.Exp).
type Mob struct {
	NPCID        int32
	Level, Count int
	Combat       Combat
	Exp          float64
}

// Spots lists the makers of d fit for farming, in spawnlist order. It
// leaves out a maker that an event other than a Seven Signs dungeon event
// switches on (event=, SevenSignsEvent), that has a spawn time (Maker.Timed:
// a clan hall or castle siege, a door; the server spawns none of them at
// start, #1639), that the server never has up (Maker.NeverUp, #1645), that
// carves areas out of its territories (ban=), that has no territory, or that
// spawns a raid or grand boss, or that likely spawns quest mobs (questMaker);
// of the rest it counts only the monsters (Type "Monster") that are not
// likely quest mobs (questMob), and keeps a maker with at least one. An
// aggressive FeedableBeast is a threat there (Neighbors, Minions), never one
// of the monsters that make a spot (beastThreat).
//
// Whether a spot fits a given bot (its level against the monsters', the
// aggressive ones above it) is the caller's choice: Spot carries the levels.
func (d *Datapack) Spots() []Spot {
	var spots []Spot
	var owners []*Maker
	for _, m := range d.Spawnlist.Makers {
		if s, ok := d.spot(m); ok {
			spots = append(spots, s)
			owners = append(owners, m)
		}
	}
	nm := d.newNeighborMakers()
	for i := range spots {
		spots[i].Neighbors, spots[i].NeighborPrivates = nm.neighborsOf(&spots[i], owners[i])
	}
	d.markHelperGround(spots)
	return spots
}

// spot is m as a farming spot, if it is one (see Spots).
func (d *Datapack) spot(m *Maker) (Spot, bool) {
	if (m.Event != "" && !SevenSignsEvent(m.Event)) || m.Timed() || m.NeverUp || len(m.Banned) > 0 || len(m.Territories) == 0 || len(m.Territories[0].Nodes) < 3 || questMaker(m) {
		return Spot{}, false
	}
	t := m.Territories[0]
	s := Spot{Maker: m.Name, Event: m.Event, Half: m.half(), Territory: t, Center: t.inner(), Z: t.MinZ + (t.MaxZ-t.MinZ)/2, MaximumNPCs: m.MaximumNPCs, Area: t.area()}
	monsters, minions := 0, 0
	for _, sp := range m.Spawns {
		npc, ok := d.NPCs[sp.NPCID]
		if !ok {
			continue
		}
		switch npc.Type {
		case "RaidBoss", "GrandBoss":
			return Spot{}, false
		case "Monster":
		default:
			continue
		}
		if questMob(npc, sp) {
			continue
		}
		if monsters == 0 || npc.Level < s.MinLevel {
			s.MinLevel = npc.Level
		}
		s.MaxLevel = max(s.MaxLevel, npc.Level)
		mob := Mob{NPCID: sp.NPCID, Level: npc.Level, Count: sp.Total, Combat: npc.Combat, Exp: npc.Exp}
		if sp.Total > 0 {
			s.Monsters = append(s.Monsters, mob)
		}
		if npc.AggroRange > 0 {
			s.Minions, minions = d.minionsOf(sp, npc, s.Minions, minions)
			s.AggroLevel = max(s.AggroLevel, npc.Level)
			s.Aggressive += sp.Total
			s.AggroRange = max(s.AggroRange, npc.AggroRange)
			s.ClanRange = max(s.ClanRange, npc.ClanRange)
			s.RunSpeed = max(s.RunSpeed, npc.RunSpeed)
			if sp.Total > 0 {
				s.Mobs = append(s.Mobs, mob)
			}
		}
		monsters++
	}
	if m.MaximumNPCs > 0 {
		s.Aggressive = min(s.Aggressive, m.MaximumNPCs)
	}
	// The cap is the maker's declared spawns; its minions are more NPCs.
	s.Aggressive += minions
	return s, monsters > 0
}

// minionsOf appends to out the minions of spawn sp of template npc, one Mob
// for each <private> row of a template that fights beside it (escorts) the
// datapack has, sp's own rows replacing npc's (Spawn.Privates), and adds
// their count to n. The
// server places one private per row for each master; a row's weight is only
// a script weight point (CreatePrivates), not a count. It counts every row,
// as the datapack carries no AI parameter that says whether the master
// summons its privates, the side of the bot's safety (supply.go does the
// same for drops).
func (d *Datapack) minionsOf(sp Spawn, npc NPC, out []Mob, n int) ([]Mob, int) {
	if sp.Total <= 0 {
		return out, n
	}
	privates := sp.Privates
	if len(privates) == 0 {
		privates = npc.Privates
	}
	for _, pr := range privates {
		mn, ok := d.NPCs[pr.NPCID]
		if !ok || !escorts(mn) {
			continue
		}
		out = append(out, Mob{NPCID: pr.NPCID, Level: mn.Level, Count: sp.Total, Combat: mn.Combat, Exp: mn.Exp})
		n += sp.Total
	}
	return out, n
}

// beastThreat reports whether npc is an aggressive FeedableBeast: the server
// attacks with it as with a monster (npc hostile_target.go, Aggressive), but
// no bot hunts it, so it is a threat that is no target (#1627).
func beastThreat(npc NPC) bool { return npc.Type == "FeedableBeast" && npc.AggroRange > 0 }

// escorts reports whether a <private> of template npc is one that hits a bot
// beside its master: a monster, or an aggressive FeedableBeast.
func escorts(npc NPC) bool { return npc.Type == "Monster" || beastThreat(npc) }

// SevenSignsEvent reports whether event switches on the monsters of a
// Seven Signs dungeon, a catacomb or a necropolis: ssq_event during
// recruitment and the competition, and during seal validation
// ssq_seal1_<owner> in the necropolises (the Seal of Avarice) and
// ssq_seal2_<owner> in the catacombs (the Seal of Gnosis), by the seal's
// owner: dawn, twilight (Dusk) or none. Only a Seven Signs member enters
// those dungeons (server sevensigns/dungeon.go), so the caller keeps
// their spots for one.
func SevenSignsEvent(event string) bool { return strings.HasPrefix(event, "ssq_") }

// questMaker reports whether a maker likely spawns quest mobs: the
// spawnlist names quest monster makers <area>_qm<region>_<n> (the tutorial
// gremlins of gludio32_qm1725_00m1, for one).
func questMaker(m *Maker) bool {
	return strings.Contains(m.Name, "_qm")
}

// questMob reports whether a monster spawn is likely a quest mob. The
// datapack has no marker for one, so it is a heuristic: a template in the
// 27000-27999 block (the quest monster block of the NPC tables) or a spawn
// that never respawns (respawn="no", spawned once for a scene).
func questMob(npc NPC, sp Spawn) bool {
	return (npc.ID >= 27000 && npc.ID <= 27999) || sp.Respawn == NoRespawn
}

// Contains reports whether p lies inside the territory's polygon on the
// X/Y plane (even-odd rule).
func (t *Territory) Contains(p Point) bool {
	in := false
	n := len(t.Nodes)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := t.Nodes[i], t.Nodes[j]
		if (a.Y > p.Y) == (b.Y > p.Y) {
			continue
		}
		// X of the edge at p.Y.
		x := float64(a.X) + float64(p.Y-a.Y)*float64(b.X-a.X)/float64(b.Y-a.Y)
		if float64(p.X) < x {
			in = !in
		}
	}
	return in
}

// area is the territory's area on the X/Y plane (shoelace formula).
func (t *Territory) area() float64 {
	var a int64
	n := len(t.Nodes)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a += int64(t.Nodes[j].X)*int64(t.Nodes[i].Y) - int64(t.Nodes[i].X)*int64(t.Nodes[j].Y)
	}
	return math.Abs(float64(a)) / 2
}

// innerGrid is the number of grid cells per side inner scans.
const innerGrid = 16

// inner is a point inside the polygon near the mean of its nodes: the mean
// itself when inside (any convex polygon), else the nearest cell centre of
// an innerGrid grid over the bounding box that is inside, else the first
// node.
func (t *Territory) inner() Point {
	var sx, sy int64
	lo := Point{X: math.MaxInt32, Y: math.MaxInt32}
	hi := Point{X: math.MinInt32, Y: math.MinInt32}
	for _, n := range t.Nodes {
		sx, sy = sx+int64(n.X), sy+int64(n.Y)
		lo.X, lo.Y = min(lo.X, n.X), min(lo.Y, n.Y)
		hi.X, hi.Y = max(hi.X, n.X), max(hi.Y, n.Y)
	}
	mean := Point{X: int32(sx / int64(len(t.Nodes))), Y: int32(sy / int64(len(t.Nodes)))}
	if t.Contains(mean) {
		return mean
	}
	best, bestD := t.Nodes[0], int64(-1)
	w, h := int64(hi.X-lo.X), int64(hi.Y-lo.Y)
	for i := range int64(innerGrid) {
		for j := range int64(innerGrid) {
			p := Point{
				X: lo.X + int32((2*i+1)*w/(2*innerGrid)),
				Y: lo.Y + int32((2*j+1)*h/(2*innerGrid)),
			}
			if !t.Contains(p) {
				continue
			}
			dx, dy := int64(p.X-mean.X), int64(p.Y-mean.Y)
			if d := dx*dx + dy*dy; bestD < 0 || d < bestD {
				best, bestD = p, d
			}
		}
	}
	return best
}
