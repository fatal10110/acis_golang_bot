package datapack

import (
	"fmt"
	"strings"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/spawn"
)

// Point is one polygon node of a territory.
type Point struct {
	X, Y int32
}

// Territory is a spawn area: a polygon on the X/Y plane between MinZ and
// MaxZ.
type Territory struct {
	Name       string
	MinZ, MaxZ int32
	Nodes      []Point
}

// Maker is one <npcmaker>: a group of spawns sharing territories.
type Maker struct {
	Name string
	// Territories are the areas its random-position spawns appear in.
	Territories []*Territory
	// Banned are areas carved out of Territories (the ban attribute).
	Banned []*Territory
	// MaximumNPCs is the declared cap of live NPCs for the maker, before
	// the server's spawn multiplier.
	MaximumNPCs int
	// Event names the event that switches the maker on; empty for an
	// always-on maker.
	Event string
	// SpawnTime is the server's reading of the spawnTime attribute, such as
	// "siege_warfare_start(8)"; its Kind is spawn.SpawnTimeNone for no
	// attribute and for one of no kind the server knows.
	SpawnTime spawn.SpawnTime
	// AIType is the last <ai type> of the maker, else its maker attribute;
	// empty for neither.
	AIType string
	// Params are the maker's AI parameters named in makerParams, as the
	// server flattens its <ai> blocks; nil for none.
	Params map[string]string
	// NeverUp is set for a maker the server never has up in normal play
	// (neverUp).
	NeverUp bool
	Spawns  []Spawn
}

// Timed reports whether the maker has a spawn time the server knows: one that
// does not spawn at start.
func (m *Maker) Timed() bool { return m.SpawnTime.Kind != spawn.SpawnTimeNone }

// makerParams are the maker <ai> parameters bots read: the event gate
// (EventName), the day or night half (IsNight), whether a linked maker
// starts at boot (on_start_spawn) and the linked set of an instant random
// maker (maker_name1 to maker_name3, maker_cnt).
var makerParams = map[string]bool{
	"EventName": true, "IsNight": true, "on_start_spawn": true,
	"maker_name1": true, "maker_name2": true, "maker_name3": true, "maker_cnt": true,
}

// Spawn is one <npc> entry of a maker.
type Spawn struct {
	NPCID int32
	// Total is the declared count, before the server's spawn multiplier
	// (which scales only spawns without Positions).
	Total int
	// Positions is empty for a spawn placed randomly in the maker's
	// territories, one fixed position, or several weighted ones.
	Positions []Position
	// Respawn is the respawn delay: 0 when absent, NoRespawn for "no".
	Respawn       time.Duration
	RespawnRandom time.Duration
	// Privates are the entry's own <privates><private> rows in file order,
	// which replace its template's NPC.Privates; nil for none.
	Privates []Private
}

// Position is one pos="x;y;z;heading[;chance%]" tuple.
type Position struct {
	X, Y, Z, Heading int32
	// Chance is the weight in percent of a weighted position; 0 for a
	// fixed one.
	Chance int
}

// NoRespawn is the Spawn.Respawn value of respawn="no": the NPC never
// respawns once killed.
const NoRespawn = -time.Second

// Spawnlist is the makers of the spawnlist files.
type Spawnlist struct {
	// Makers lists every maker in file and declaration order. Makers naming
	// a territory share one Territory.
	Makers []*Maker
}

// declaredSpawns is the server's spawn multiplier that leaves every count as
// the files declare it.
const declaredSpawns = 1

// LoadSpawnlist reads the spawnlist files under dir with the server's loader
// (sharedxml.LoadSpawnlist) and derives a Maker from every one of them. As
// on the server, a file that is not well-formed, a missing or mangled value
// the loader requires, a maker name declared twice and a spawnlist with no
// territory or no maker fail the load; a territory the server cannot build
// is left out and a maker's unknown territory name resolves to nothing, each
// reported to a sharedxml.OnProblem in opts.
func LoadSpawnlist(dir string, opts ...sharedxml.Option) (*Spawnlist, error) {
	table, err := sharedxml.LoadSpawnlist(dir, declaredSpawns, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	seen := make(map[*spawn.Territory]*Territory)
	territories := func(refs []*spawn.Territory) []*Territory {
		var out []*Territory
		for _, ref := range refs {
			t, ok := seen[ref]
			if !ok {
				t = territoryView(ref)
				seen[ref] = t
			}
			out = append(out, t)
		}
		return out
	}
	makers := table.Makers()
	sl := &Spawnlist{Makers: make([]*Maker, 0, len(makers))}
	never := neverUp(makers)
	for _, m := range makers {
		view := &Maker{
			Name:        m.Name,
			Territories: territories(m.Territories),
			Banned:      territories(m.BannedTerritories),
			MaximumNPCs: m.MaximumNPCs,
			Event:       m.Event,
			SpawnTime:   m.SpawnTime,
			AIType:      m.AIType,
			NeverUp:     never[strings.ToLower(m.Name)] != nil,
			Spawns:      make([]Spawn, 0, len(m.Entries)),
		}
		for name, value := range m.AIParams {
			if !makerParams[name] {
				continue
			}
			if view.Params == nil {
				view.Params = make(map[string]string)
			}
			view.Params[name] = value
		}
		for _, e := range m.Entries {
			view.Spawns = append(view.Spawns, spawnView(e))
		}
		sl.Makers = append(sl.Makers, view)
	}
	return sl, nil
}

// territoryView is t's polygon and height band, without the server's
// triangulation of it, which no bot reads.
func territoryView(t *spawn.Territory) *Territory {
	nodes := make([]Point, len(t.Nodes))
	for i, n := range t.Nodes {
		nodes[i] = Point{X: int32(n.X), Y: int32(n.Y)}
	}
	return &Territory{Name: t.Name, MinZ: int32(t.MinZ), MaxZ: int32(t.MaxZ), Nodes: nodes}
}

// spawnView derives the Spawn of one maker entry.
func spawnView(e spawn.Entry) Spawn {
	s := Spawn{
		NPCID:         e.NPCID,
		Total:         e.Total,
		Respawn:       e.RespawnDelay,
		RespawnRandom: e.RespawnRandom,
		Privates:      e.Privates,
	}
	for _, p := range e.Positions {
		s.Positions = append(s.Positions, Position{
			X: int32(p.Location.X), Y: int32(p.Location.Y), Z: int32(p.Location.Z),
			Heading: int32(p.Heading), Chance: p.Chance,
		})
	}
	return s
}
