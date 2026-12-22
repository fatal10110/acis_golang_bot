package nav

import (
	"errors"
	"slices"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/model/location"
)

// abstractBudget caps the abstract nodes one distance or route query
// expands; a route's door-aware and door-open searches share it.
const abstractBudget = 1 << 18

// anode is one abstract node the search reached; index 0 is the goal. h is
// its bound on the cost to the goal.
type anode struct {
	id     int32
	g, h   int32
	parent int32
	closed bool
}

// Distance returns the abstract-graph distance from a to b in step costs
// (tenths of a cell), for ranking destinations: the cheapest way over the
// entrance nodes of their SCC, every door open, with the legs inside the
// first and last cluster taken as straight lines and nothing refined
// (docs/navigation.md, "Distances for ranking"). Cells of one cluster
// answer their straight-line distance. a and b must be SameSCC, else it is
// ErrUnreachable.
func (h *Hierarchy) Distance(a, b Member) (int, error) {
	return h.distance(a, b, nil)
}

// distance is Distance under the door state closed (nil: every door open).
func (h *Hierarchy) distance(a, b Member, closed func(door int) bool) (int, error) {
	if !h.SameSCC(a, b) {
		return 0, ErrUnreachable
	}
	s := getScratch()
	defer putScratch(s)
	sp := sameSpan(a)
	cost, _, err := h.abstractSearch(s, a, b, &sp, closed, abstractBudget, &seating{})
	return int(cost), err
}

// abstractSearch runs A* over the entrance nodes of the SCCs of span sp
// from a's cell to b's, expanding at most budget nodes, and leaves the node
// path, first node first, in s.apath. It returns the cost and the nodes it
// expanded. Cells of one cluster answer their straight-line distance and an
// empty path, unless seat seats an end: a route between two ends of one
// cluster is seated only once its free search spent the cap (sameCluster),
// and then runs over the entrance nodes as between two clusters.
func (h *Hierarchy) abstractSearch(s *scratch, a, b Member, sp *span, closed func(door int) bool, budget int, seat *seating) (int32, int, error) {
	s.apath = s.apath[:0]
	if a.res.cluster == b.res.cluster && seat.starts == nil && seat.goals == nil {
		return heuristic(a.cell, b.cell), 0, nil
	}
	g := h.graph
	s.anodes = append(s.anodes[:0], anode{id: -1, g: -1, parent: -1})
	s.open = s.open[:0]
	s.aindex.reset()
	goal := func(id int) bool {
		return sp.goal(g.nodeSCC(id)) && allows(seat.goals, int32(id))
	}
	var bounds goalBounds
	bounds.reset(g)
	if bounds.k > 0 {
		first, end := g.clusterNodes(int(b.res.cluster))
		for m := first; m < end; m++ {
			if goal(m) {
				bounds.add(g, m, heuristic(g.nodeRep(m), b.cell))
			}
		}
	}
	relax := func(id int32, ng int32, parent int32) {
		var idx int32
		var seen bool
		if id >= 0 {
			idx, seen = s.aindex.getOrPut(uint64(id), int32(len(s.anodes)))
		}
		switch {
		case id < 0:
			idx = 0
			if n := &s.anodes[0]; n.g >= 0 && ng >= n.g {
				return
			}
			s.anodes[0].g, s.anodes[0].parent = ng, parent
		case !seen:
			hv, ok := heuristic(g.nodeRep(int(id)), b.cell), true
			if bounds.k > 0 {
				hv, ok = bounds.bound(g, int(id), hv)
			}
			// A node that reaches no goal node is closed at once.
			s.anodes = append(s.anodes, anode{id: id, g: ng, parent: parent, h: hv, closed: !ok})
			if !ok {
				return
			}
		default:
			if n := &s.anodes[idx]; n.closed || ng >= n.g {
				return
			}
			s.anodes[idx].g, s.anodes[idx].parent = ng, parent
		}
		s.push(openItem{f: ng + s.anodes[idx].h, g: ng, idx: idx})
	}
	first, end := g.clusterNodes(int(a.res.cluster))
	for n := first; n < end; n++ {
		if sp.start(g.nodeSCC(n)) && allows(seat.starts, int32(n)) {
			relax(int32(n), heuristic(a.cell, g.nodeRep(n)), -1)
		}
	}
	expanded := 0
	for len(s.open) > 0 {
		it := s.pop()
		n := &s.anodes[it.idx]
		if n.closed || it.g != n.g {
			continue
		}
		if it.idx == 0 {
			for i := n.parent; i > 0; i = s.anodes[i].parent {
				s.apath = append(s.apath, s.anodes[i].id)
			}
			slices.Reverse(s.apath)
			return n.g, expanded, nil
		}
		if expanded >= budget {
			return 0, expanded, ErrBudget
		}
		expanded++
		n.closed = true
		id, gv := n.id, n.g
		rep := g.nodeRep(int(id))
		if g.nodeCluster(int(id)) == b.res.cluster && goal(int(id)) {
			relax(-1, gv+heuristic(rep, b.cell), it.idx)
		}
		lo, hi := g.nodeEdges(int(id))
		for i := lo; i < hi; i++ {
			e := g.edge(i)
			if !sp.has(g.nodeSCC(e.to)) {
				continue
			}
			if c, ok := g.edgeCost(e, closed); ok {
				relax(int32(e.to), gv+int32(c), it.idx)
			}
		}
	}
	return 0, expanded, ErrUnreachable
}

// Route plans a ground route from from to to across clusters, as
// Planner.Route does inside one, for the default consumers: it refuses a
// destination not SameSCC with the start (ErrUnreachable), so a route never
// enters ground it cannot leave, such as a pit. Between clusters it searches
// the abstract graph of their SCC, then refines the legs between the
// entrance nodes it chose with the cell search and string-pulls the whole
// path (docs/navigation.md, "Routes"). A goal within the segment cap whose
// straight segment from the start passes what the string-pull's first
// candidate must pass (Planner.straight) is that one segment, with no search
// (#565): a follower re-plans every couple of seconds, mostly over open
// ground a few hundred units long.
//
// closed is the door state (nil: every door taken as open), such as the
// door table's: an abstract edge whose path crosses a closed door costs its
// door-free way, and the cell legs read p's engine, where the door table
// toggles the doors. Only when that search finds no way does a second one
// run with every door open, over the static engine; if it finds a way the
// answer is ErrDoor, never ErrUnreachable (docs/navigation.md, "Doors in the
// hierarchy"). The two share one budget: p.Budget cells and abstractBudget
// abstract nodes. A goal that no entrance node reaches inside its cluster,
// or the start of two ends of one cluster that reaches none, is checked
// over the static engine before its leg's free search floods the budget
// away (lastLeg, firstLeg): a way there is ErrDoor too (#649).
//
// Two ends of one cluster keep the free cell search, up to the cluster's
// columns; past them the route is seated and runs over the entrance nodes
// as between two clusters (sameCluster, #648). Two ends of neighbouring
// clusters, at most a cluster side apart along either axis, try the free
// cell search first, capped at sameClusterCap, and fall back to the
// hierarchy when it finds no route (nearRoute, #640). Either way, a route
// between two such ends in the open whose cell path leaves covered ground
// then looks for a cheaper way round it (roundRoute, #893).
func (h *Hierarchy) Route(p *Planner, from, to location.Location, closed func(door int) bool) ([]location.Location, error) {
	return h.route(p, from, to, closed, false)
}

// route is Route, and RouteOneWay when oneWay is set.
func (h *Hierarchy) route(p *Planner, from, to location.Location, closed func(door int) bool, oneWay bool) ([]location.Location, error) {
	// The abstract graph holds no wet cell, so its legs keep out of water
	// too: a swim is the cell planner's (docs/navigation.md, "Swimming").
	// Its legs weigh covered ground as the graph's costs do.
	dry := p.withCovered(h.graph.covered)
	dry.Swim = 0
	p = &dry
	s := getScratch()
	defer putScratch(s)
	start, ok := p.Locate(from)
	if !ok {
		return nil, ErrNotWalkable
	}
	goal, ok := p.Locate(to)
	if !ok {
		return nil, ErrNotWalkable
	}
	if !p.clickable(goal, &s.layers) {
		return nil, ErrUnclickable
	}
	if h.static.Water.wet(start.X, start.Y, start.Z) || h.static.Water.wet(goal.X, goal.Y, goal.Z) {
		return nil, ErrWater
	}
	ma, err := h.Locate(start, nil)
	if err != nil {
		return nil, ErrNotWalkable
	}
	mb, err := h.Locate(goal, nil)
	if err != nil {
		return nil, ErrNotWalkable
	}
	from.Z, to.Z = int(start.Z), int(goal.Z)
	q := routeQuery{a: ma, b: mb, start: start, goal: goal, from: from, to: to}
	switch {
	case h.SameSCC(ma, mb):
		q.span = sameSpan(ma)
	case !oneWay:
		return nil, ErrUnreachable
	default:
		if q.span, ok = h.oneWaySpan(s, ma, mb); !ok {
			return nil, ErrUnreachable
		}
	}
	if !h.searchOnly && p.straight(s, from, to) {
		return []location.Location{from, to}, nil
	}
	b := routeBudget{cells: p.Budget, nodes: abstractBudget}
	route, ok := h.nearRoute(s, p, &q, &b)
	if !ok {
		var err error
		if route, err = h.search(s, p, &q, closed, &b); err != nil {
			return nil, h.searchFailed(s, p, &q, &b, err)
		}
	}
	route = slices.Clone(route)
	if round, ok := h.roundRoute(s, p, &q, &b); ok {
		return slices.Clone(round), nil
	}
	return route, nil
}

// searchFailed is Route's answer when its search under the door state ended
// in err: unless err is ErrUnreachable, err; else ErrDoor when a search with
// every door open finds a way, ErrBudget when it runs out, ErrUnreachable
// otherwise.
func (h *Hierarchy) searchFailed(s *scratch, p *Planner, q *routeQuery, b *routeBudget, err error) error {
	if !errors.Is(err, ErrUnreachable) {
		return err
	}
	open := h.openPlanner(p)
	q.seat = seating{} // seated under the door state closed
	switch _, err := h.search(s, &open, q, nil, b); {
	case err == nil:
		return ErrDoor
	case errors.Is(err, ErrBudget):
		return ErrBudget
	}
	return ErrUnreachable
}

// routeQuery is one Route's endpoints: the members, their cells, and the
// world points snapped to their floors; and the SCCs its abstract search
// may use.
type routeQuery struct {
	a, b        Member
	start, goal Cell
	from, to    location.Location
	span        span
	seat        seating
}

// routeBudget is what is left of one Route's budget.
type routeBudget struct {
	cells, nodes int
}

// search is one search of Route under the door state closed: the abstract
// path, then its legs refined over p's engine, keeping out of p.Avoid, and
// string-pulled, in s.route.
// It replans up to maxReplans times with the failing cell edge avoided, and
// spends from b. When the first or last leg finds that its endpoint and
// entrance node do not join inside their cluster, it seats that end on the
// nodes that do (seating) and searches again.
func (h *Hierarchy) search(s *scratch, p *Planner, q *routeQuery, closed func(door int) bool, b *routeBudget) ([]location.Location, error) {
	for {
		route, err := h.searchSeated(s, p, q, closed, b)
		if !errors.Is(err, errReseat) {
			return route, err
		}
		// An end not seated was checked on one node only, and the abstract
		// search may now take another: its first or last leg checks that
		// one inside the cluster too, and seats the end when it fails.
		if q.seat.starts == nil {
			q.seat.startDone = false
		}
		if q.seat.goals == nil {
			q.seat.goalDone = false
		}
	}
}

// errReseat asks search to run again: an end of q was seated.
var errReseat = errors.New("nav: route end seated")

func (h *Hierarchy) searchSeated(s *scratch, p *Planner, q *routeQuery, closed func(door int) bool, b *routeBudget) ([]location.Location, error) {
	_, used, err := h.abstractSearch(s, q.a, q.b, &q.span, closed, b.nodes, &q.seat)
	b.nodes -= used
	if err != nil {
		return nil, err
	}
	s.waypoints = append(s.waypoints[:0], q.start)
	for _, n := range s.apath {
		// A representative in an avoided column is left out: the leg
		// searches around it from the waypoint before to the one after.
		if c := h.graph.nodeRep(int(n)); c != s.waypoints[len(s.waypoints)-1] && !p.Avoid.has(c) {
			s.waypoints = append(s.waypoints, c)
		}
	}
	if q.goal != s.waypoints[len(s.waypoints)-1] || len(s.waypoints) == 1 {
		s.waypoints = append(s.waypoints, q.goal)
	}
	var avoid map[edgeKey]struct{}
	s.farEnd = s.work + farWork
	for range maxReplans + 1 {
		s.path = s.path[:0]
		legs := len(s.waypoints) - 1
		for i := range legs {
			a, c := s.waypoints[i], s.waypoints[i+1]
			var cells []Cell
			var used int
			var err error
			switch {
			case i == 0 && legs > 1 && !q.seat.startDone && h.clusterBox(a).has(c):
				cells, used, err = h.firstLeg(s, p, q, a, c, b.cells, avoid)
			case i == legs-1 && legs > 1 && !q.seat.goalDone && h.clusterBox(c).has(a):
				cells, used, err = h.lastLeg(s, p, q, a, c, b.cells, avoid)
			case i > 0 && i < legs-1, i == 0 && legs > 1 && h.clusterBox(a).has(c), i == legs-1 && legs > 1 && h.clusterBox(c).has(a):
				// An end already checked inside its cluster searches the box
				// as a middle leg does: the first or last leg found a way
				// to its node there, or the node is one it seated on. An end
				// that reached no node is checked too: middleLeg finds no
				// way in the box and searches anywhere.
				cells, used, err = h.middleLeg(s, p, a, c, b.cells, avoid)
			case legs == 1 && avoid == nil && !q.seat.startDone && q.a.res.cluster == q.b.res.cluster:
				cells, used, err = h.sameCluster(s, p, q, a, c, b.cells)
			default:
				cells, used, err = p.search(s, a, c, b.cells, avoid, anywhere)
			}
			b.cells -= used
			if err != nil {
				return nil, err
			}
			if len(s.path) > 0 {
				cells = cells[1:]
			}
			s.path = append(s.path, cells...)
		}
		bad, ok := p.pull(s, s.path, q.from, q.to)
		if ok {
			return s.route, nil
		}
		if avoid == nil {
			avoid = make(map[edgeKey]struct{}, maxReplans)
		}
		avoid[bad] = struct{}{}
	}
	return nil, ErrUnreachable
}

// seating narrows a route's abstract search to the entrance nodes its start
// reaches, and those reaching its goal, inside their clusters. Without it
// the search takes every node of the endpoint's SCC in its cluster as joined
// to the endpoint by a straight line; for a node joined only by a way out
// of the cluster and back, the leg's cell search floods until the budget
// runs out (#256).
type seating struct {
	// starts and goals are the nodes the search may start and end on,
	// sorted; nil allows every node.
	starts, goals []int32
	// startDone and goalDone record that the first or last leg was checked
	// inside its cluster.
	startDone, goalDone bool
}

// allows reports whether node n is in nodes; nil allows every node.
func allows(nodes []int32, n int32) bool {
	if nodes == nil {
		return true
	}
	_, ok := slices.BinarySearch(nodes, n)
	return ok
}

// firstLeg refines the leg from the start to the first entrance node inside
// the start's cluster. It looks for a leg without a drop first: the abstract
// search joins the start to its cluster's nodes by a straight line, which
// does not see a drop off the band the start stands on (#504). When none
// joins them there, the search has flooded everything the start reaches in
// the cluster, so the nodes it reached are the ones the start may seat on:
// it seats the start there and answers errReseat. Only a start that reaches
// no node without a drop looks again with drops, and seats the same way; a
// start that reaches no node at all keeps the free search.
//
// For two ends of one cluster (sameCluster), c is the goal. A start that
// reaches no node there may stand behind a closed door: unless the route
// avoids a column or an edge, the leg's search runs once more over the
// static engine, every door open, and a way found there answers ErrDoor
// (#649). The goal's seating is not checked: under the door state it was
// never tried.
func (h *Hierarchy) firstLeg(s *scratch, p *Planner, q *routeQuery, a, c Cell, budget int, avoid map[edgeKey]struct{}) ([]Cell, int, error) {
	q.seat.startDone = true
	box := h.clusterBox(a)
	used := 0
	for _, dry := range [2]bool{true, false} {
		lp := *p
		lp.noDrops = dry
		cells, n, err := lp.search(s, a, c, budget-used, avoid, box)
		used += n
		if !errors.Is(err, ErrUnreachable) {
			return cells, used, err
		}
		if starts := h.seats(s, q.a, q.span.start); len(starts) > 0 {
			q.seat.starts = starts
			return nil, used, errReseat
		}
	}
	if q.a.res.cluster == q.b.res.cluster && h.doorCheck(p, avoid) {
		open := h.openPlanner(p)
		_, n, err := open.search(s, a, c, budget-used, nil, box)
		used += n
		if err == nil {
			return nil, used, ErrDoor
		}
	}
	cells, more, err := p.search(s, a, c, budget-used, avoid, anywhere)
	return cells, used + more, err
}

// lastLeg is firstLeg for the leg from the last entrance node to the goal:
// when they do not join inside the goal's cluster, without a drop and then
// with drops, it walks back from the goal over the cluster to the nodes that
// reach it and seats the goal there.
//
// A goal no node reaches may stand behind a closed door, where the free
// search would flood until the budget runs out. Unless the route avoids a
// column or an edge, the leg checks the static engine, every door open,
// before it falls back: the same search inside the box, then the seating.
// Either way found answers ErrDoor (#649); neither keeps the fall back.
func (h *Hierarchy) lastLeg(s *scratch, p *Planner, q *routeQuery, c, goal Cell, budget int, avoid map[edgeKey]struct{}) ([]Cell, int, error) {
	q.seat.goalDone = true
	box := h.clusterBox(goal)
	used := 0
	for _, dry := range [2]bool{true, false} {
		lp := *p
		lp.noDrops = dry
		cells, n, err := lp.search(s, c, goal, budget-used, avoid, box)
		used += n
		if !errors.Is(err, ErrUnreachable) {
			return cells, used, err
		}
		used += lp.reachers(s, goal, box)
		if goals := h.seats(s, q.b, q.span.goal); len(goals) > 0 {
			q.seat.goals = goals
			return nil, used, errReseat
		}
	}
	if h.doorCheck(p, avoid) {
		open := h.openPlanner(p)
		_, n, err := open.search(s, c, goal, budget-used, nil, box)
		used += n
		if err == nil {
			return nil, used, ErrDoor
		}
		used += open.reachers(s, goal, box)
		if len(h.seats(s, q.b, q.span.goal)) > 0 {
			return nil, used, ErrDoor
		}
	}
	cells, more, err := p.search(s, c, goal, budget-used, avoid, anywhere)
	return cells, used + more, err
}

// doorCheck reports whether a leg that found no seat checks the static
// engine for a closed door (firstLeg, lastLeg): only when p reads another
// engine than the static one, and neither p nor the route avoids anything,
// so that a way the static engine finds is cut by a door alone.
func (h *Hierarchy) doorCheck(p *Planner, avoid map[edgeKey]struct{}) bool {
	return p.Engine != h.static.Engine && p.Avoid.Len() == 0 && len(avoid) == 0
}

// openPlanner is p over the static engine, every door open.
func (h *Hierarchy) openPlanner(p *Planner) Planner {
	open := *p
	open.Engine = h.static.Engine
	return open
}

// sameClusterCap is the cells the free search of a route between two ends
// of one cluster may expand before the route is seated: the cluster's
// columns, ClusterCells squared (#648).
func (h *Hierarchy) sameClusterCap() int {
	if h.sameCap > 0 {
		return h.sameCap
	}
	size := h.graph.key.ClusterCells
	return size * size
}

// sameCluster refines a route between two ends of one cluster, whose
// abstract search answered no node (#648, docs/structure.md "Routes"). The
// free cell search runs first, as before, but with at most sameClusterCap
// cells: a route it finds is the route it always was. Once the cap is
// spent, the route is planned as between two clusters: firstLeg searches
// the cluster's box from the start to the goal, and finds the goal there or
// seats the start on the entrance nodes it reaches (errReseat), after which
// the abstract search runs between seats, the goal seated by lastLeg. The
// cap is charged to budget, so a budget at or under the cap is the free
// search alone, as before.
func (h *Hierarchy) sameCluster(s *scratch, p *Planner, q *routeQuery, start, goal Cell, budget int) ([]Cell, int, error) {
	limit := h.sameClusterCap()
	if budget <= limit {
		return p.search(s, start, goal, budget, nil, anywhere)
	}
	cells, used, err := p.search(s, start, goal, limit, nil, anywhere)
	if !errors.Is(err, ErrBudget) {
		return cells, used, err
	}
	cells, more, err := h.firstLeg(s, p, q, start, goal, budget-used, nil)
	return cells, used + more, err
}

// nearRoute plans a route between two ends of neighbouring clusters, at
// most a cluster side apart along either axis, by the free cell search
// alone, with at most sameClusterCap cells charged to b, as sameCluster
// does for two ends of one cluster (#640). The abstract search joins an end
// to its cluster's entrance nodes by straight lines, blind to the covered
// ground between them, so between near ends it picks crossings whose legs
// cut through a building the free search goes round. It reports false,
// leaving the route to the hierarchy, when the ends are not near, or the
// search ends without a route or the route does not pull.
func (h *Hierarchy) nearRoute(s *scratch, p *Planner, q *routeQuery, b *routeBudget) ([]location.Location, bool) {
	size := h.graph.key.ClusterCells
	if q.a.res.cluster == q.b.res.cluster || max(abs(q.start.X-q.goal.X), abs(q.start.Y-q.goal.Y)) > size {
		return nil, false
	}
	cells, used, err := p.search(s, q.start, q.goal, min(h.sameClusterCap(), b.cells), nil, anywhere)
	b.cells -= used
	if err != nil {
		return nil, false
	}
	s.path = append(s.path[:0], cells...) // for roundRoute
	s.farEnd = s.work + farWork
	if _, ok := p.pull(s, cells, q.from, q.to); !ok {
		return nil, false
	}
	return s.route, true
}

// The cells the outdoor pass of a route may expand (roundRoute): roundArea
// times the square of the ends' line in cells, at most roundCap. On the
// owner's data every way round it found took at most 4.8 times the square
// of the line (100,937 cells at most), while the passes that ran out at
// 1<<18 cells, finding none, had spent a median 14.5 times it (#893,
// docs/navigation.md "Covered ground").
const (
	roundArea = 8
	roundCap  = 1 << 18
)

// roundRoute looks for a way round the covered ground a near route's cell
// path, in s.path, passes under (#893). A route between two ends at most a
// cluster side apart on each axis, through nearRoute or sameCluster, finds a
// way round a building only inside their free search's cap or inside a
// cluster's box: the weighted search's straight-line estimate does not see
// the covered weight, so a way round that leaves the ends' clusters (the
// Orc village's west hall, 3.8 times the line) is never reached and the box
// search takes the building. When both ends lie in the open and the path
// leaves covered ground, an outdoor pass refuses every step out of it and
// keeps only a path cheaper than the one found, as the covered weight
// prices it: what the uncapped weighted search would find when its best way
// has no covered cell. It expands at most roundArea times the square of the
// line and at most roundCap cells, charged to b, and reports false, keeping
// the route found, when it finds nothing cheaper or its path does not pull.
func (h *Hierarchy) roundRoute(s *scratch, p *Planner, q *routeQuery, b *routeBudget) ([]location.Location, bool) {
	size := h.graph.key.ClusterCells
	if p.coveredCost() == 0 || max(abs(q.start.X-q.goal.X), abs(q.start.Y-q.goal.Y)) > size {
		return nil, false
	}
	var buf [block.MaxLayers]block.Cell
	if p.isCovered(q.start, &buf) || p.isCovered(q.goal, &buf) {
		return nil, false
	}
	cost, covered := p.pathCost(s, s.path)
	if covered == 0 {
		return nil, false
	}
	line := int(heuristic(q.start, q.goal) / costCardinal)
	lp := *p
	lp.outdoor, lp.costBound = true, cost
	cells, used, err := lp.search(s, q.start, q.goal, min(roundArea*line*line, roundCap, b.cells), nil, anywhere)
	b.cells -= used
	if err != nil {
		return nil, false
	}
	s.farEnd = s.work + farWork
	if _, ok := p.pull(s, cells, q.from, q.to); !ok {
		return nil, false
	}
	return s.route, true
}

// seats returns the nodes of m's cluster whose representative the last
// flood reached (s.index) and whose SCC in reports true.
func (h *Hierarchy) seats(s *scratch, m Member, in func(scc int32) bool) []int32 {
	g := h.graph
	first, end := g.clusterNodes(int(m.res.cluster))
	var nodes []int32
	for n := first; n < end; n++ {
		if _, ok := s.index.get(cellKey(g.nodeRep(n))); ok && in(g.nodeSCC(n)) {
			nodes = append(nodes, int32(n))
		}
	}
	return nodes
}

// middleLeg refines a leg between two entrance nodes inside the clusters
// holding them, where the build costed the abstract edge it stands for
// (HPA* refinement): an edge inside a cluster is the cheapest path inside
// it, and an edge between two clusters is one crossing. Only when the box
// does not join them (an edge avoided after a failed pull, or a waypoint
// left out in an avoided column) does it search anywhere.
func (h *Hierarchy) middleLeg(s *scratch, p *Planner, a, c Cell, budget int, avoid map[edgeKey]struct{}) ([]Cell, int, error) {
	ba, bc := h.clusterBox(a), h.clusterBox(c)
	box := cellBox{min(ba.x0, bc.x0), min(ba.y0, bc.y0), max(ba.x1, bc.x1), max(ba.y1, bc.y1)}
	cells, used, err := p.search(s, a, c, budget, avoid, box)
	if !errors.Is(err, ErrUnreachable) {
		return cells, used, err
	}
	cells, more, err := p.search(s, a, c, budget-used, avoid, anywhere)
	return cells, used + more, err
}

// clusterBox is the box of the cluster holding c.
func (h *Hierarchy) clusterBox(c Cell) cellBox {
	size := h.graph.key.ClusterCells
	x0, y0 := floorDiv(c.X, size)*size, floorDiv(c.Y, size)*size
	return cellBox{x0, y0, x0 + size, y0 + size}
}
