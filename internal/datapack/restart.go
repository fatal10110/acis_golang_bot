package datapack

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
)

// RestartPoint is one <point> of restartPointAreas.xml: its name, the map
// tiles it covers (a player standing on one of them is in the point's restart
// region), the places a restart or a Scroll of Escape lands on and the race
// it turns away.
type RestartPoint struct {
	Name string
	// Tiles are its <set name="map" val="X;Y"/> tiles in file order; nil for
	// none.
	Tiles []MapTile
	// Spawns are its <set name="point" val="x;y;z"/> places in file order,
	// where a character without karma lands (the server draws one); nil for
	// none. The chaoPoint places of a character with karma are not read.
	Spawns []location.Location
	// HasBannedRace is set by a <set name="bannedRace"/>: a character created
	// as BannedRace lands at the point named BannedPoint instead.
	HasBannedRace bool
	BannedRace    player.Race
	BannedPoint   string
}

// MapTile is one map tile (region) of the world grid, by its X and Y index.
type MapTile struct {
	X, Y int
}

type restartFile struct {
	Areas  []restartAreaElement  `xml:"area"`
	Points []restartPointElement `xml:"point"`
}

// restartAreaElement is one <area>: a polygon (its nodes) over a Z band that
// sends each race it lists to a named restart point.
type restartAreaElement struct {
	Attrs    []xml.Attr     `xml:",any,attr"`
	Nodes    []attrsElement `xml:"node"`
	Restarts []attrsElement `xml:"restart"`
}

type restartPointElement struct {
	Sets []setElement `xml:"set"`
}

// LoadRestartPoints reads the restart points and restart areas of
// restartPointAreas.xml at path, each in file order, the way the server's
// loader does (shared data/xml/restart.go buildRestartPoint and
// buildRestartArea): every map value is "X;Y" and every point value "x;y;z",
// base-10 numbers, a point's name is required, and an area needs minZ, maxZ,
// a polygon and known races. The other point values are not read. A file that
// is not well-formed or a mangled value fails the load.
func LoadRestartPoints(path string) ([]RestartPoint, []restart.Area, error) {
	var f restartFile
	if err := decodeFile(path, &f); err != nil {
		return nil, nil, err
	}
	out := make([]RestartPoint, 0, len(f.Points))
	for i, el := range f.Points {
		p, err := buildRestartPoint(el)
		if err != nil {
			return nil, nil, fmt.Errorf("datapack: %s: point #%d: %w", path, i+1, err)
		}
		out = append(out, p)
	}
	var areas []restart.Area
	for i, el := range f.Areas {
		a, err := buildRestartArea(el)
		if err != nil {
			return nil, nil, fmt.Errorf("datapack: %s: area #%d: %w", path, i+1, err)
		}
		areas = append(areas, a)
	}
	return out, areas, nil
}

func buildRestartPoint(el restartPointElement) (RestartPoint, error) {
	var p RestartPoint
	vals := make(map[string]string, len(el.Sets))
	for _, s := range el.Sets {
		switch s.Name {
		case "map":
			tile, err := parseMapTile(s.Val)
			if err != nil {
				return RestartPoint{}, err
			}
			p.Tiles = append(p.Tiles, tile)
		case "point":
			loc, err := restart.ParseLocationValue(s.Val)
			if err != nil {
				return RestartPoint{}, fmt.Errorf("point %q: %w", s.Val, err)
			}
			p.Spawns = append(p.Spawns, loc)
		default:
			vals[s.Name] = s.Val
		}
	}
	a := &attrReader{vals: vals}
	p.Name = a.str("name")
	if a.err != nil {
		return RestartPoint{}, a.err
	}
	if raw, ok := vals["bannedRace"]; ok {
		race, point, err := restart.ParseBannedRace(raw)
		if err != nil {
			return RestartPoint{}, fmt.Errorf("bannedRace %q: %w", raw, err)
		}
		p.HasBannedRace, p.BannedRace, p.BannedPoint = true, race, point
	}
	return p, nil
}

func buildRestartArea(el restartAreaElement) (restart.Area, error) {
	a := foldAttrs(el.Attrs)
	minZ, maxZ := a.literal("minZ"), a.literal("maxZ")
	if a.err != nil {
		return restart.Area{}, a.err
	}
	nodes := make([]location.Point, len(el.Nodes))
	for i, n := range el.Nodes {
		r := foldAttrs(n.Attrs)
		nodes[i] = location.Point{X: int(r.int32("x")), Y: int(r.int32("y"))}
		if r.err != nil {
			return restart.Area{}, fmt.Errorf("node: %w", r.err)
		}
	}
	races := make(map[player.Race]string, len(el.Restarts))
	for _, e := range el.Restarts {
		r := foldAttrs(e.Attrs)
		raw, zone := r.str("race"), r.str("zone")
		if r.err != nil {
			return restart.Area{}, fmt.Errorf("restart: %w", r.err)
		}
		race, err := restart.ParseRace(raw)
		if err != nil {
			return restart.Area{}, err
		}
		races[race] = zone
	}
	return restart.NewArea(nodes, int(minZ), int(maxZ), races)
}

// parseMapTile parses a map value as the server's restart.ParsePointValue
// does.
func parseMapTile(raw string) (MapTile, error) {
	x, y, ok := strings.Cut(raw, ";")
	if !ok {
		return MapTile{}, fmt.Errorf("map %q must be formatted x;y", raw)
	}
	xn, err := strconv.Atoi(x)
	if err != nil {
		return MapTile{}, fmt.Errorf("map %q: %w", raw, err)
	}
	yn, err := strconv.Atoi(y)
	if err != nil {
		return MapTile{}, fmt.Errorf("map %q: %w", raw, err)
	}
	return MapTile{X: xn, Y: yn}, nil
}
