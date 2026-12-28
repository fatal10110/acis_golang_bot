package siege

import (
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Action and Point are botclient's, named here for the signatures.
type (
	Action = botclient.Action
	Point  = botclient.Point
)

// The siege's figures, copies of botclient's (pvp_siege.go).
//
// siegeLength is the server's SiegeLength (siege.properties, 120 minutes): a
// battlefield the bot saw running is blocked that long at most, its end being
// invisible from outside (model/zone/siege.go). siegeCastles are the castle ids the
// lists are asked for (SiegeZone.xml castleId 1-9). siegeListWait is how long the
// last list request waits for its answer. siegeDeaths is SiegeDeaths: the fifth
// death in a siege sends the bot back to its spot. siegeMargin is how far past the
// polygon's edge a walk out ends, siegeDepth how far inside it a walk in does,
// siegeArrive how close to either point the walk ends. siegeClear is how far other
// walks keep from a running battlefield they do not end in (Area): past a geodata
// cell's diagonal, so a segment between two columns kept out never clips the
// polygon, and short of siegeMargin less siegeArrive, so a bot that walked out
// stands clear of it. siegePocket is how far from a walk's end just outside a
// battlefield the ground outside it stays open: twice siegeClear.
const (
	siegeLength   = 120 * time.Minute
	siegeCastles  = 9
	siegeListWait = 5 * time.Second
	siegeDeaths   = 5
	siegeMargin   = 300
	siegeDepth    = 400
	siegeArrive   = 100
	siegeClear    = 100
	siegePocket   = 2 * siegeClear
)

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the Siege mode is read when a rule runs.
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map's siege zones.
	Cfg *botclient.BrainConfig
	// Walker answers the kernel's walker when a rule runs, nil while none was built:
	// the rows that walk then find no way ("siege leave" holds one turn per exit, then stuck). The always part builds the value before
	// the kernel's walker may exist (it registers what an always part may not), so the
	// walker is looked up, not taken.
	Walker func() *walk.Walker
	// Pvp holds the relation of the players in sight and the duel, and gives the
	// reaction time of an event; Combat plays the fight; Spots gives the spot back;
	// Party says whether a party carries the bot. Each nil is that feature off: no
	// relation, no duel, no fight, no spot to give, none carried.
	Pvp    *pvp.Pvp
	Combat *combat.Combat
	Spots  *spots.Spots
	Party  *party.Party
	// InOlympiad reports whether a match has been called for the bot (olympiad): nil
	// is none.
	InOlympiad func(now time.Time) bool
	// Build is the kernel's build fact (the stand levels); nil is the empty build.
	Build func() facts.Build
	// Stand is the brain's one sit/stand toggle, nil for none.
	Stand *kit.SitStand
	Log   *slog.Logger
}

// state is the bot's siege memory. fields are the battlefields (1-based, the travel
// map's Sieges) a 283 showed running, each with when its block lapses at the latest:
// two sieges may run at once, and a 283 in one keeps the other's block. leaving is
// the battlefield the bot walks out of, one it does not fight in (0 for none),
// entering the walk into its castle's; to is that walk's end and tried how many of
// its candidate points (exits, entries) went unreachable; stuck is the battlefield
// whose exits all went unreachable, latched until the bot stands outside it, takes a
// loading-screen teleport or that field's siege ends, so the walk out is not planned
// again every decide. side is the bot's own siege state (UserInfo); asked counts the
// list requests sent since it last changed, askedAt the last one's time, answered the
// answers read; castle is the castle id whose list holds the bot's clan, 0 while
// unknown; deaths count its deaths in the siege; quit is set when it takes no part in
// this siege after all (no castle found, no way in, siegeDeaths deaths).
type state struct {
	fields   map[int]time.Time
	leaving  int
	entering bool
	to       Point
	tried    int
	stuck    int
	side     botwire.SiegeSide
	asked    int
	askedAt  time.Time
	answered int
	castle   int32
	deaths   int
	quit     bool
}

// Siege is the siege of one bot, owned by the brain's goroutine.
type Siege struct {
	d Deps
	s state
}

// New returns the siege of a bot. A Deps with no world, persona or configuration
// is a siege that matches nothing.
func New(d Deps) *Siege { return &Siege{d: d} }

// on reports whether the siege has what it reads.
func (g *Siege) on() bool {
	return g != nil && g.d.World != nil && g.d.Persona != nil && g.d.Cfg != nil
}

// info logs a line of the siege, none without a log.
func (g *Siege) info(msg string, args ...any) {
	if g.d.Log != nil {
		g.d.Log.Info(msg, args...)
	}
}

// zones are the travel map's siege polygons, none without a travel map.
func (g *Siege) zones() []datapack.Zone {
	if !g.on() || g.d.Cfg.Travel == nil {
		return nil
	}
	return g.d.Cfg.Travel.Zones().Sieges
}

// fieldZone is battlefield i (1-based) of the travel map.
func (g *Siege) fieldZone(i int) datapack.Zone { return g.zones()[i-1] }

// siegeAt is the travel map's siege polygon holding p (1-based, 0 for none).
func (g *Siege) siegeAt(p Point) int {
	for i, z := range g.zones() {
		if z.Contains(p.X, p.Y, p.Z) {
			return i + 1
		}
	}
	return 0
}

func (g *Siege) arenaAt(p Point) int {
	a, _ := g.d.Pvp.ArenaAt(p)
	return a
}

func (g *Siege) inDuel(now time.Time) bool { return g.d.Pvp.InDuel(now) }

func (g *Siege) inOlympiad(now time.Time) bool { return g.d.InOlympiad != nil && g.d.InOlympiad(now) }

// Wake keeps the siege memory with ev at now (after the World applied it) and reports
// when the PvP reaction to it is due: the source pvp's world model takes (AddWake).
// The bot's own siege state comes from its UserInfo, the castle from the list
// answers, and the bot's own loading-screen teleport starts the walks afresh. Off:
// zero.
func (g *Siege) Wake(ev botclient.Event, now time.Time) time.Time {
	if !g.on() {
		return time.Time{}
	}
	s := &g.s
	switch e := ev.(type) {
	case botclient.UserInfo:
		side := e.SiegeSide()
		if side == s.side {
			return time.Time{}
		}
		g.info("siege: own state", "side", side, "was", s.side)
		if f := g.castleField(); side == botwire.SiegeNone && f != 0 {
			// Its siege ended (siege/lifecycle.go clears the states at the end): the
			// battlefield is open again.
			g.ended(f)
		}
		g.s = state{fields: s.fields, leaving: s.leaving, to: s.to, tried: s.tried, stuck: s.stuck, side: side}
		return g.d.Pvp.React(now)
	case botclient.SiegeAttackerList:
		if g.listed(e.CastleID, e.Clans, botwire.SiegeAttacker) {
			return g.d.Pvp.React(now)
		}
	case botclient.SiegeDefenderList:
		if g.listed(e.CastleID, e.Clans, botwire.SiegeDefender) {
			return g.d.Pvp.React(now)
		}
	case botclient.TeleportToLocation:
		if !e.Fast && e.ObjectID == g.d.World.Self.ObjectID {
			g.Teleported()
		}
	}
	return time.Time{}
}

// listed reads a list answer of castle for side and reports whether it found the bot's
// clan there: an attacker in the attacker list, a defender in the defender list as its
// owner or an approved defender (a clan waiting for approval takes no part).
func (g *Siege) listed(castle int32, clans []botwire.SiegeClan, side botwire.SiegeSide) bool {
	s, clan := &g.s, g.d.World.Clan.ID
	if s.side != side || s.castle != 0 || s.quit || castle < 1 || castle > siegeCastles {
		return false
	}
	s.answered++
	for _, c := range clans {
		if clan != 0 && c.ClanID == clan && c.Side != botwire.SiegeDefenderPending {
			s.castle = castle
			g.info("siege: own castle", "castle", castle, "side", side)
			return true
		}
	}
	return false
}

// Sent records a list request that went out at now (the sent hook "siegeSent"). Off:
// nothing.
func (g *Siege) Sent(a Action, now time.Time) {
	if g != nil && a.Kind() == botclient.ActSiegeList {
		g.s.asked++
		g.s.askedAt = now
	}
}

// Teleported starts the siege walks afresh after the bot's own loading-screen teleport
// (a restart, a banishment): from there each picks its point again. Off: nothing.
func (g *Siege) Teleported() {
	if g == nil {
		return
	}
	s := &g.s
	s.leaving, s.entering, s.to, s.tried, s.stuck = 0, false, Point{}, 0, 0
}

// Died keeps a death while the bot takes part in a siege: the siegeDeaths-th sends it
// back to its spot (docs/pvp/siege.md "Deaths"); the first ones keep it in, it walks
// back from its village restart. Pvp's Hooks.SiegeDied. Off: nothing.
func (g *Siege) Died() {
	if !g.on() {
		return
	}
	s := &g.s
	if !g.siegeOn() || s.castle == 0 {
		return
	}
	if s.deaths++; s.deaths >= siegeDeaths {
		g.info("siege: deaths", "deaths", s.deaths)
		s.quit = true
	}
}

// CombatZone reads a 283 (entered a combat zone) or 284 (left it) outside an Olympiad
// match by where the bot stands (docs/pvp/siege.md "Telling 283 and 284 apart"): inside
// an arena polygon it is the arena's; inside a siege polygon a 283 means that siege
// runs (blocked from now until siegeLength at most), a 284 while the bot does not walk
// out of it that it ended (the zone turned off around the bot, model/zone/siege.go
// replay); elsewhere it is logged and ignored. A 284 at the edge of the battlefield the
// bot walks out of keeps the block: the siege still runs. Each battlefield is kept
// apart: a 283 in one leaves another's block. Pvp's Hooks.CombatZone. Off: nothing.
func (g *Siege) CombatZone(entered bool, now time.Time) {
	if !g.on() || g.d.Cfg.Travel == nil {
		return
	}
	p := g.d.World.Self.Position(now)
	if g.arenaAt(p) != 0 {
		return
	}
	s, i := &g.s, g.siegeAt(p)
	switch {
	case entered && i != 0:
		if _, ok := s.fields[i]; !ok {
			g.info("siege: battlefield running", "field", i, "residence", g.fieldZone(i).ResidenceID)
		}
		if s.fields == nil {
			s.fields = make(map[int]time.Time)
		}
		s.fields[i] = now.Add(siegeLength)
	case entered:
		g.info("siege: combat zone notice outside every arena and battlefield", "at", p)
	case i != 0 && s.leaving != i:
		if _, ok := s.fields[i]; ok {
			g.info("siege: battlefield ended", "field", i)
			g.ended(i)
		}
	}
}

// ended forgets battlefield f's siege: open again for spots, duels and walks.
func (g *Siege) ended(f int) {
	s := &g.s
	delete(s.fields, f)
	if s.stuck == f {
		s.stuck = 0
	}
}

// running are the battlefields the bot saw running at now, in travel map order: each
// block lapses siegeLength after the last 283 inside it.
func (g *Siege) running(now time.Time) []int {
	s := &g.s
	if len(s.fields) == 0 || g.d.Cfg.Travel == nil {
		return nil
	}
	var fs []int
	for f := 1; f <= len(g.zones()); f++ {
		until, ok := s.fields[f]
		switch {
		case !ok:
		case !now.Before(until):
			g.info("siege: battlefield block lapsed", "field", f)
			g.ended(f)
		default:
			fs = append(fs, f)
		}
	}
	return fs
}

// isRunning reports whether battlefield f runs at now.
func (g *Siege) isRunning(f int, now time.Time) bool {
	return f != 0 && slices.Contains(g.running(now), f)
}

// Blocks reports whether p lies in a battlefield the bot saw running at now and does
// not fight in: no spot, duel or walk in there. Spots' Hooks.SiegeBlocks. Off: no.
func (g *Siege) Blocks(p Point, now time.Time) bool {
	if !g.on() {
		return false
	}
	for _, f := range g.running(now) {
		if !g.takesPart(f) && g.fieldZone(f).Contains(p.X, p.Y, p.Z) {
			return true
		}
	}
	return false
}

// FieldSeen reports whether pos lies in the zone of a siege the bot saw run, wherever
// it stands (the duel ground forbids it; pvp's Hooks.FieldSeen). Off: no.
func (g *Siege) FieldSeen(pos Point, _ time.Time) bool {
	if !g.on() {
		return false
	}
	zs := g.zones()
	for i := range g.s.fields {
		if i > 0 && i <= len(zs) && zs[i-1].Contains(pos.X, pos.Y, pos.Z) {
			return true
		}
	}
	return false
}

// FieldHolds reports whether pos lies in the running battlefield the bot stands in
// (the flag guard's "both in a battlefield": no karma there; pvp's Hooks.FieldHolds).
// Off: no.
func (g *Siege) FieldHolds(pos Point, now time.Time) bool {
	if !g.on() {
		return false
	}
	f := g.battlefield(now)
	return f != 0 && g.fieldZone(f).Contains(pos.X, pos.Y, pos.Z)
}

// Area is the ground a walk from from to dest keeps out of at now (docs/pvp/siege.md
// "Not taking part"), for the walker's avoid set: within siegeClear of a running
// battlefield the bot does not fight in, but those from or dest lie in, which the walk
// must leave ("siege leave"'s walk out) or enter. An end just outside one keeps it out
// but for the ground outside it within siegePocket of that end, so the walk still
// starts or ends there without crossing it. A battlefield is read flat, as zoneDist
// reads it: the planner's area callback carries no height. nil when no such
// battlefield runs. The walker's late hook SiegeArea. Off: nil.
func (g *Siege) Area(from, dest Point, now time.Time) func(x, y int) bool {
	if !g.on() {
		return nil
	}
	type keep struct {
		z                      datapack.Zone
		minX, minY, maxX, maxY int32
	}
	var ks []keep
	for _, f := range g.running(now) {
		z := g.fieldZone(f)
		if g.takesPart(f) || zoneDist(z, from) < 0 || zoneDist(z, dest) < 0 {
			continue
		}
		x1, x2, y1, y2 := z.Form.Bounds()
		ks = append(ks, keep{z: z, minX: int32(x1) - siegeClear, minY: int32(y1) - siegeClear, maxX: int32(x2) + siegeClear, maxY: int32(y2) + siegeClear})
	}
	if len(ks) == 0 {
		return nil
	}
	return func(x, y int) bool {
		p := Point{X: int32(x), Y: int32(y)}
		for _, k := range ks {
			if p.X < k.minX || p.X > k.maxX || p.Y < k.minY || p.Y > k.maxY {
				continue
			}
			if d := zoneDist(k.z, p); d < siegeClear && (d <= 0 || (botclient.Dist2D(p, from) > siegePocket && botclient.Dist2D(p, dest) > siegePocket)) {
				return true
			}
		}
		return false
	}
}

// battlefield is the running battlefield the bot stands in at now, 0 for none: anyone
// attacks anyone there without force but its own side, with no flag and no karma
// (model/zone/siege.go setBattlefieldHolds).
func (g *Siege) battlefield(now time.Time) int {
	p := g.d.World.Self.Position(now)
	for _, f := range g.running(now) {
		if g.fieldZone(f).Contains(p.X, p.Y, p.Z) {
			return f
		}
	}
	return 0
}

// SameField reports whether player id stands in the running battlefield the bot stands
// in at now (combat's and pvp's Hooks.SameField). Off: no.
func (g *Siege) SameField(id int32, now time.Time) bool {
	if !g.on() {
		return false
	}
	o := g.d.World.Object(id)
	if o == nil || o.Kind != botclient.KindPlayer {
		return false
	}
	f := g.battlefield(now)
	if f == 0 {
		return false
	}
	p := o.Position(now)
	return g.fieldZone(f).Contains(p.X, p.Y, p.Z)
}

// InSiege is siegeOn for the walker (walk.Hooks.InSiege).
func (g *Siege) InSiege() bool { return g.siegeOn() }

// siegeOn reports whether the bot takes part in its clan's siege, wherever it stands:
// Siege mode on, a siege state of its own, and not quit.
func (g *Siege) siegeOn() bool {
	return g.on() && g.d.Persona.PvP.Siege && g.s.side != botwire.SiegeNone && !g.s.quit && g.d.Cfg.Travel != nil
}

// takesPart reports whether the bot fights in battlefield f (1-based): it takes part
// and f is its castle's. A clan hall's siege is left only.
func (g *Siege) takesPart(f int) bool {
	c := g.s.castle
	return g.siegeOn() && c != 0 && f != 0 && g.fieldZone(f).ResidenceID == int(c)
}

// castleField is the battlefield of the castle the bot fights for, 0 when none is
// known.
func (g *Siege) castleField() int {
	c := g.s.castle
	if c == 0 {
		return 0
	}
	for i, z := range g.zones() {
		if z.ResidenceID == int(c) {
			return i + 1
		}
	}
	return 0
}

// SiegeFoe reports whether player id is a siege target at now (docs/pvp/siege.md
// "Taking part"): the bot takes part in the battlefield it stands in, and id, inside
// it by pvp.ArenaEdge, shows InSiege on the other side, never Ally. The side is read
// from the Attacker bit against the bot's own: the server resends a player's relation
// when its own state changes, not the observer's (network/relations.go
// broadcastRelations), so Ally and Enemy may still show the bot's state before the
// siege. Pvp's Hooks.SiegeFoe. Off: no.
func (g *Siege) SiegeFoe(id int32, now time.Time) bool {
	if !g.on() {
		return false
	}
	f := g.battlefield(now)
	r, o := g.d.Pvp.Opponent(id), g.d.World.Object(id)
	if f == 0 || r == nil || o == nil || !g.takesPart(f) {
		return false
	}
	rel := r.Relation
	if rel&botwire.RelationInSiege == 0 || rel&botwire.RelationAlly != 0 {
		return false
	}
	if attacker := rel&botwire.RelationAttacker != 0; attacker == (g.s.side == botwire.SiegeAttacker) {
		return false
	}
	z, p := g.fieldZone(f), o.Position(now)
	return z.Contains(p.X, p.Y, p.Z) && pvp.ZoneEdge(z, p) >= pvp.ArenaEdge
}

// SiegeAlly reports whether player id shows Ally or the bot's own side in a siege:
// never fought there, even when it hits (it needs force to). Combat's and pvp's
// Hooks.SiegeAlly. Off: no.
func (g *Siege) SiegeAlly(id int32) bool {
	if !g.on() {
		return false
	}
	r := g.d.Pvp.Opponent(id)
	s := &g.s
	if r == nil || r.Relation&botwire.RelationInSiege == 0 {
		return false
	}
	if r.Relation&botwire.RelationAlly != 0 {
		return true
	}
	return s.side != botwire.SiegeNone && (r.Relation&botwire.RelationAttacker != 0) == (s.side == botwire.SiegeAttacker)
}

// goTo walks to dest by the kernel's walker, a walk that is unreachable when none was
// built.
func (g *Siege) goTo(dest Point, arrive int32, now time.Time) (Action, walk.Status) {
	var w *walk.Walker
	if g.d.Walker != nil {
		w = g.d.Walker()
	}
	if w == nil {
		return Action{}, walk.Unreachable
	}
	return w.GoTo(dest, arrive, walk.Place, now)
}

// LeaveRule walks the bot out of a running battlefield it does not fight in (rule
// "siege leave", docs/pvp/siege.md "Not taking part"), every bot, by the nearest point
// outside (exits), the next one when the walker answers one unreachable. It goes after
// "attacked": an attacker that hits it on the way is fought back (MayFight rule 3b).
// Walks are the walker's (the frame pacer). Off: no match.
func (g *Siege) LeaveRule(now time.Time) (Action, bool) {
	if !g.on() {
		return Action{}, false
	}
	s, self := &g.s, &g.d.World.Self
	f := g.battlefield(now)
	if f != 0 && g.takesPart(f) || g.siegeOn() && s.castle == 0 {
		// It fights here, or its lists are still out: a defender's castle holds it from
		// the start (BanishForeigners spares the owner's clan), and the 283 comes ahead
		// of its siege state.
		s.leaving, s.to = 0, Point{}
		return Action{}, false
	}
	inside := f != 0
	if s.stuck != f {
		s.stuck = 0
	}
	if s.stuck != 0 {
		// No way out of this battlefield: the later rules run.
		return Action{}, false
	}
	if inside && s.leaving != f {
		s.leaving, s.to, s.tried = 0, Point{}, 0
	}
	if !inside && s.leaving == 0 || !g.isRunning(max(f, s.leaving), now) || self.Dead || g.inOlympiad(now) || g.inDuel(now) {
		s.leaving = 0
		return Action{}, false
	}
	if s.leaving == 0 {
		s.leaving = f
		g.info("siege: leaving a running battlefield", "field", f)
	}
	if view.Immobile(g.d.World, now) {
		return Action{}, true
	}
	if s.to == (Point{}) {
		exits := exits(g.fieldZone(s.leaving), self.Position(now))
		if s.tried >= len(exits) {
			g.info("siege: no way out of the battlefield", "field", s.leaving)
			s.leaving, s.stuck = 0, f
			return Action{}, false
		}
		s.to = exits[s.tried]
	}
	a, st := g.goTo(s.to, siegeArrive, now)
	switch st {
	case walk.Walking:
		return a, true
	case walk.Unreachable:
		s.to, s.tried = Point{}, s.tried+1
		return Action{}, true
	}
	s.leaving, s.to = 0, Point{}
	return Action{}, false
}

// Rule is the siege errand (rule "siege", docs/pvp/siege.md "Taking part"): with Siege
// mode on and a siege state of its own the bot asks its side's list for each castle,
// one request per bypass gap (the bypass gate), at most siegeCastles per siege state
// change, until one holds its clan; then it walks into that castle's battlefield on
// foot (the castle towns' gatekeepers refuse a trip there while the siege runs) and
// holds every later rule inside it while it takes part ("siege fight" fights). No list
// holding its clan, or no way in, and it takes no part. A bot its party carries (#957)
// takes none either: its party leads it. Off: no match.
func (g *Siege) Rule(now time.Time) (Action, bool) {
	if !g.on() {
		return Action{}, false
	}
	s, self := &g.s, &g.d.World.Self
	if !g.siegeOn() || g.d.Party.Carried() || self.Dead || g.inOlympiad(now) || g.inDuel(now) {
		return Action{}, false
	}
	if s.castle == 0 {
		if s.asked < siegeCastles {
			return g.listAction(int32(s.asked + 1)), true
		}
		if s.answered < s.asked && now.Sub(s.askedAt) < siegeListWait {
			return Action{}, false
		}
		g.info("siege: own clan in no castle's list", "side", s.side, "answered", s.answered)
		s.quit = true
		return Action{}, false
	}
	f := g.castleField()
	if f == 0 {
		g.info("siege: no battlefield for the castle", "castle", s.castle)
		s.quit = true
		return Action{}, false
	}
	z, p := g.fieldZone(f), self.Position(now)
	if z.Contains(p.X, p.Y, p.Z) && pvp.ZoneEdge(z, p) >= pvp.ArenaEdge && (!s.entering || pvp.ZoneEdge(z, p) >= siegeDepth/2) {
		s.entering, s.to = false, Point{}
		return Action{}, true
	}
	if !s.entering {
		s.entering, s.to, s.tried = true, Point{}, 0
		g.d.Spots.Leave()
		g.info("siege: walking into the battlefield", "castle", s.castle)
	}
	if view.Immobile(g.d.World, now) {
		return Action{}, true
	}
	if s.to == (Point{}) {
		entries := entries(z, p)
		if s.tried >= len(entries) {
			g.info("siege: no way into the battlefield", "castle", s.castle)
			s.quit, s.entering = true, false
			return Action{}, false
		}
		s.to = entries[s.tried]
	}
	a, st := g.goTo(s.to, siegeArrive, now)
	switch st {
	case walk.Walking:
		return a, true
	case walk.Unreachable:
		s.to, s.tried = Point{}, s.tried+1
		return Action{}, true
	}
	s.entering, s.to = false, Point{}
	return Action{}, true
}

// listAction asks the list of castle for the bot's side.
func (g *Siege) listAction(castle int32) Action {
	payload := botwire.EncodeRequestSiegeAttackerList(castle)
	if g.s.side == botwire.SiegeDefender {
		payload = botwire.EncodeRequestSiegeDefenderList(castle)
	}
	var a Action
	a.SetKind(botclient.ActSiegeList)
	a.SetPayload(payload)
	return a
}

// FightRule attacks siege targets (rule "siege fight", docs/pvp/siege.md "Taking
// part"): inside its castle's battlefield, with no attacker (the attacked rule's) and
// out of combat stance, it keeps its target while it stays one, or picks the nearest
// player SiegeFoe accepts, of any tier, like an arena target. No door, tower, flag or
// NPC; a siege guard only when it hits (the attacked rule). Off: no match.
func (g *Siege) FightRule(now time.Time) (Action, bool) {
	if !g.on() {
		return Action{}, false
	}
	s := &g.d.World.Self
	f := g.battlefield(now)
	if f == 0 || !g.takesPart(f) || s.InCombat || g.inDuel(now) || len(g.d.Combat.Attackers(now)) > 0 || !g.aboveStand() {
		return Action{}, false
	}
	id := g.d.World.Target
	if !g.target(id, now) {
		id = view.NearestPlayer(g.d.World, now, func(id int32, _ *botclient.Object) bool { return g.target(id, now) })
	}
	if id == 0 {
		return Action{}, false
	}
	if s.Sitting {
		return g.toggle(now), true
	}
	return g.d.Combat.Fight(id, now), true
}

// target reports whether player id is one the bot fights in its siege at now: MayFight
// lets it by rule 3b's siege target.
func (g *Siege) target(id int32, now time.Time) bool {
	o := g.d.World.Object(id)
	return o != nil && o.Kind == botclient.KindPlayer && g.d.Combat.MayFight(id, now) && g.d.Pvp.Kind(id, o, now) == pvp.FightSiege
}

// aboveStand reports whether the bot's HP and MP are at least its stand levels
// (Thresholds.StandHP, StandMP).
func (g *Siege) aboveStand() bool {
	s := &g.d.World.Self
	var t botclient.Thresholds
	if g.d.Build != nil {
		t = g.d.Build().Thresholds
	}
	return !below(s.HP, s.MaxHP, t.StandHP) && !below(s.MP, s.MaxMP, t.StandMP)
}

// below reports whether cur is under pct percent of maxV; never for an unknown maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// toggle is the sit/stand toggle, or nothing while an earlier one waits for the
// server's ChangeWaitType.
func (g *Siege) toggle(now time.Time) Action {
	if g.d.Stand == nil {
		return Action{}
	}
	return g.d.Stand.Action(now)
}

// zoneDist is the plane distance from p to z's edge, negative inside z.
func zoneDist(z datapack.Zone, p Point) float64 {
	if z.Contains(p.X, p.Y, z.MinZ()) || z.Contains(p.X, p.Y, z.MaxZ()) {
		return -pvp.ZoneEdge(z, p)
	}
	return pvp.ZoneEdge(z, p)
}

// exits are the points siegeMargin outside zone z nearest p, one per edge of its
// polygon (or box), the nearest first: where a walk out of the battlefield ends.
func exits(z datapack.Zone, p Point) []Point { return edgePoints(z, p, siegeMargin, false) }

// entries are the points siegeDepth inside zone z nearest p, one per edge, the nearest
// first: where a walk into the battlefield ends.
func entries(z datapack.Zone, p Point) []Point { return edgePoints(z, p, siegeDepth, true) }

// edgePoints projects p on each edge of z and steps d along the edge's normal, inward
// or outward, keeping the points on the wanted side of z at p's height (clamped into
// z's band), the nearest p first.
func edgePoints(z datapack.Zone, p Point, d float64, inward bool) []Point {
	var xs, ys []float64
	for _, v := range z.Ring {
		xs, ys = append(xs, float64(v.X)), append(ys, float64(v.Y))
	}
	h := max(z.MinZ(), min(z.MaxZ(), p.Z))
	px, py := float64(p.X), float64(p.Y)
	type cand struct {
		at Point
		d  float64
	}
	var cands []cand
	for i := range xs {
		j := (i + 1) % len(xs)
		ex, ey := xs[j]-xs[i], ys[j]-ys[i]
		l := math.Hypot(ex, ey)
		if l == 0 {
			continue
		}
		t := max(0, min(1, ((px-xs[i])*ex+(py-ys[i])*ey)/(l*l)))
		qx, qy := xs[i]+t*ex, ys[i]+t*ey
		nx, ny := ey/l, -ex/l
		for _, sign := range [...]float64{1, -1} {
			at := Point{X: int32(math.Round(qx + sign*d*nx)), Y: int32(math.Round(qy + sign*d*ny)), Z: p.Z}
			if z.Contains(at.X, at.Y, h) == inward {
				cands = append(cands, cand{at, math.Hypot(qx-px, qy-py)})
				break
			}
		}
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		switch {
		case a.d < b.d:
			return -1
		case a.d > b.d:
			return 1
		}
		return 0
	})
	out := make([]Point, len(cands))
	for i, c := range cands {
		out[i] = c.at
	}
	return out
}
