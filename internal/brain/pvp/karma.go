package pvp

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Death and karma (docs/pvp/karma.md, X11, D39): the avoid list, PK mode (MayFight
// rule 7) and the karma state. The arena return loop is the arena trip's: the
// arena deaths of the last arenaDeathWindow are counted here and the trip told
// through Hooks.ArenaActive, ArenaEnd and ArenaDied.
//
// arenaDeaths is the arena death within arenaDeathWindow that ends an arena
// trip, avoidAfterDeath how long a player who killed the bot in the open world
// is neither hunted nor challenged, pkEvery and pkCap PK mode's limits (one PK
// per pkEvery, none at pkCap PK kills: one under the server's
// MinimumPKRequiredToDrop of 5, players.properties, so the bot's items never
// drop), karmaClear the margin a karma bot keeps from every town polygon and
// guard spawn (the guards' 450 see range, model/actor/npc/ai_config.go, plus a
// margin).
const (
	arenaDeaths      = 5
	arenaDeathWindow = time.Hour
	avoidAfterDeath  = 30 * time.Minute
	pkEvery          = time.Hour
	pkCap            = 4
	karmaClear       = 600
	// karmaSlack widens karmaClear by about a geodata cell's diagonal: the
	// walker's avoid set tests column centres, so a line it lets through passes
	// at least karmaClear from the ground kept.
	karmaSlack = 16
	// karmaBucket is the side of the grid the guard spawns are bucketed in, over
	// twice the margin, so a point's guards lie in its own bucket or one next to
	// it.
	karmaBucket = 2048
	// karmaStep is the spacing a flee line is sampled at against the margin: a
	// geodata cell.
	karmaStep = 16
)

// karmaState is the death and karma memory, owned by the brain goroutine: the
// arena deaths of the last arenaDeathWindow, the killers avoided (by name) until
// when, PK mode's victim and when its PK began (the PK clock), whether the bot
// had karma at the last decision, the spots whose walk failed under karma, and
// the karma margin's ground (built on first use).
type karmaState struct {
	arenaDeaths []time.Time
	avoid       kit.Holds[string]
	victim      int32
	lastPK      time.Time
	had         bool
	failed      []int
	keep        *karmaKeep
}

// KarmaEvent keeps the death and karma memory with ev at now, before the World
// applies it: the bot's own death reads the attackers table the World clears on
// it. It is the handler "karma" of a Die and a DeleteObject, in the dying slot.
// Off: nothing.
func (p *Pvp) KarmaEvent(ev botclient.Event, now time.Time) {
	if p == nil {
		return
	}
	k := &p.karma
	switch e := ev.(type) {
	case botclient.Die:
		switch e.ObjectID {
		case p.w.Self.ObjectID:
			p.diedPvP(now)
		case k.victim:
			k.victim = 0
		}
	case botclient.DeleteObject:
		if e.ObjectID == k.victim {
			k.victim = 0
		}
	}
}

// diedPvP keeps the bot's own death at now (docs/pvp/karma.md "By fight"): none
// in a duel or for a bot that entered the world dead; else a death to a player
// counted by its kind (deathCounted), and in an arena the arena death
// (arenaDied), in the open world the player who killed it avoided for
// avoidAfterDeath.
func (p *Pvp) diedPvP(now time.Time) {
	k := &p.karma
	k.victim = 0
	if p.enteredDie != nil && p.enteredDie() || p.InDuel(now) {
		return
	}
	name := p.killer(now)
	p.deathCounted(name)
	if p.hooks.SiegeDied != nil {
		p.hooks.SiegeDied()
	}
	if p.InArena(now) {
		p.arenaDied(now)
		return
	}
	if name == "" {
		return
	}
	k.avoid.Prune(now)
	k.avoid.Set(name, now.Add(avoidAfterDeath))
}

// killer is the name of the player who killed the bot at now: the hardest hitter
// of its attackers table that is a player, or a summon's owner by its title; ""
// when no player hit it.
func (p *Pvp) killer(now time.Time) string {
	var (
		name   string
		damage int64
	)
	for id, a := range p.w.Attackers {
		o := p.w.Object(id)
		if o == nil || !p.w.Attacking(id, now) {
			continue
		}
		n := o.Name
		switch {
		case o.Summon:
			n = p.owners[id]
		case o.Kind != botclient.KindPlayer:
			n = ""
		}
		if n != "" && (name == "" || a.Damage > damage || a.Damage == damage && n < name) {
			name, damage = n, a.Damage
		}
	}
	return name
}

// Avoided reports whether the player named name killed the bot within
// avoidAfterDeath of now: neither hunted nor challenged (fighting back stays).
// Off: no.
func (p *Pvp) Avoided(name string, now time.Time) bool {
	return p != nil && p.karma.avoid.Held(name, now)
}

// arenaDied keeps an arena death at now on an arena trip: the first
// arenaDeaths-1 within arenaDeathWindow keep the trip, so the bot walks back
// from its restart; the arenaDeaths-th ends it, and the spot rule sends the bot
// to its spot.
func (p *Pvp) arenaDied(now time.Time) {
	k := &p.karma
	if p.hooks.ArenaActive == nil || !p.hooks.ArenaActive() {
		return
	}
	k.arenaDeaths = slices.DeleteFunc(k.arenaDeaths, func(at time.Time) bool { return now.Sub(at) >= arenaDeathWindow })
	k.arenaDeaths = append(k.arenaDeaths, now)
	if len(k.arenaDeaths) >= arenaDeaths {
		if p.hooks.ArenaEnd != nil {
			p.hooks.ArenaEnd(now)
		}
		return
	}
	if p.hooks.ArenaDied != nil {
		p.hooks.ArenaDied()
	}
}

// pkAllowedNow reports whether PK mode's limits pass at now (docs/pvp/karma.md
// "PK mode"): under pkCap PK kills (UserInfo) and pkEvery since the bot's last
// PK: Hooks.PkAllowed.
func (p *Pvp) pkAllowedNow(now time.Time) bool {
	k := &p.karma
	return p.w.Self.PKKills < pkCap && (k.lastPK.IsZero() || now.Sub(k.lastPK) >= pkEvery)
}

// pkVictimNow reports whether player id is PK mode's victim at now: the one its
// last PK began on, within pkEvery of it: Hooks.PkVictim.
func (p *Pvp) pkVictimNow(id int32, now time.Time) bool {
	k := &p.karma
	return id != 0 && id == k.victim && now.Sub(k.lastPK) < pkEvery
}

// PkStart makes player id PK mode's victim at now and restarts the PK clock: the
// fight that may end in the PK (the hunt's, which playerhunting starts). Off:
// nothing.
func (p *Pvp) PkStart(id int32, now time.Time) {
	if p != nil {
		p.karma.victim, p.karma.lastPK = id, now
	}
}

// PkVictimID is PK mode's victim while its PK is under way at now, 0 for none
// (the hunt's). Off: 0.
func (p *Pvp) PkVictimID(now time.Time) int32 {
	if p == nil || !p.pkVictimNow(p.karma.victim, now) {
		return 0
	}
	return p.karma.victim
}

// PkAllowedNow is PkAllowed for the features above (the hunt's pick). Off: no.
func (p *Pvp) PkAllowedNow(now time.Time) bool { return p != nil && p.pkAllowedNow(now) }

// pkFightBack starts the PK of a clean attacker rule 7 lets the bot fight at now
// (a karma bot's, docs/pvp/karma.md "With karma"): the PK clock restarts as the
// bot answers it, unless the attacker is the victim of a PK within pkEvery (a
// victim past it is a new PK): combat's Hooks.PkFightBack. Off: nothing.
func (p *Pvp) PkFightBack(id int32, now time.Time) {
	if p == nil {
		return
	}
	o := p.w.Object(id)
	if o == nil || o.Kind != botclient.KindPlayer || p.pkVictimNow(id, now) || p.rule(id, o, now) != FightPK {
		return
	}
	p.PkStart(id, now)
}

// pkSkill reports whether the bot's skill may go on a clean player under a forced
// attack (docs/pvp/karma.md "PK mode"): a direct-damage skill (IsDamage) that is
// not isDebuff, which the server refuses on a clean player even with ctrl
// (data/xml/skill.go), and lands no effect, so no control, Hold or Int stun,
// slow or DOT. One with no datapack entry may not.
func (p *Pvp) pkSkill(skill int32) bool {
	s, ok := p.skillData(skill)
	return ok && isDamageTypes[s.Type] && !s.Debuff && len(s.Effects) == 0
}

// pkSteps are the steps of rot the bot plays on a clean player it attacks by
// force: its self and sustain steps, and the attacks pkSkill allows.
func (p *Pvp) pkSteps(rot []botclient.Step) []botclient.Step {
	return slices.DeleteFunc(slices.Clone(rot), func(st botclient.Step) bool {
		return st.Rank() == combat.RankAttack && !p.pkSkill(st.Skill)
	})
}

// KarmaTick keeps the karma state at the decision at now (docs/pvp/karma.md "With
// karma"): karma ends an arena trip under way outside its arena (a karma bot in
// an arena is everyone's target); once karma is back to 0 the spots the walk
// failed under karma are no longer avoided, and a spot the bot fell back to is
// left, so it picks its own again. It is the call "karmaTick". Off: nothing.
func (p *Pvp) KarmaTick(now time.Time) {
	if p == nil {
		return
	}
	k, has := &p.karma, p.w.Self.Karma > 0
	if has && p.hooks.ArenaActive != nil && p.hooks.ArenaActive() && !p.InArena(now) && p.hooks.ArenaEnd != nil {
		p.hooks.ArenaEnd(now)
	}
	if k.had && !has && len(k.failed) > 0 {
		if p.hooks.KarmaLifted != nil {
			p.hooks.KarmaLifted(k.failed)
		}
		k.failed = nil
	}
	k.had = has
}

// KarmaWalkFailed keeps spot, whose walk just failed, while the bot has karma:
// no karma route reaches it (KarmaArea). It is the spots' Hooks.KarmaWalkFailed.
// Off: nothing.
func (p *Pvp) KarmaWalkFailed(spot int) {
	if p == nil {
		return
	}
	if k := &p.karma; p.w.Self.Karma > 0 && !slices.Contains(k.failed, spot) {
		k.failed = append(k.failed, spot)
	}
}

// karmaGround is the karma margin's ground of the travel map, nil without one,
// built on first use.
func (p *Pvp) karmaGround() *karmaKeep {
	k := &p.karma
	if k.keep == nil && p.travel() != nil {
		k.keep = newKarmaKeep(p.travel().Zones().Towns, p.travel().Guards())
	}
	return k.keep
}

// KarmaArea is the ground a walk from from to dest keeps out of at karma above 0
// (docs/pvp/karma.md "With karma"), for the walker's avoid set: within karmaClear
// of a town polygon or guard spawn, but the margins from or dest already lie in,
// which the walk must leave or enter. nil without karma or a travel map. Off:
// nil.
func (p *Pvp) KarmaArea(from, dest Point) func(x, y int) bool {
	if p == nil || p.w.Self.Karma <= 0 {
		return nil
	}
	k := p.karmaGround()
	if k == nil || k.empty() {
		return nil
	}
	skip := append(k.within(from), k.within(dest)...)
	return func(x, y int) bool { return k.near(Point{X: int32(x), Y: int32(y)}, skip) }
}

// KarmaLine reports whether the straight line from from to to enters the karma
// margin at karma above 0, but the margins from already lies in: a flee heading
// the bot skips like a blocked one (combat's Hooks.KarmaLine). Off: no.
func (p *Pvp) KarmaLine(from, to Point) bool {
	if p == nil || p.w.Self.Karma <= 0 {
		return false
	}
	k := p.karmaGround()
	if k == nil || k.empty() {
		return false
	}
	skip := k.within(from)
	dx, dy := float64(to.X-from.X), float64(to.Y-from.Y)
	n := int(math.Hypot(dx, dy) / karmaStep)
	for i := 1; i <= n+1; i++ {
		f := min(float64(i)/float64(n+1), 1)
		pt := Point{X: from.X + int32(math.Round(dx*f)), Y: from.Y + int32(math.Round(dy*f))}
		if k.near(pt, skip) {
			return true
		}
	}
	return false
}

// karmaKeep is the ground a karma bot keeps karmaClear from: the town polygons
// (X2) and the guard spawns, each with its box grown by the margin, the guards
// bucketed by karmaBucket. An area's id is its town's index, or the towns' count
// plus its guard's index.
type karmaKeep struct {
	towns  []datapack.Zone
	boxes  [][4]float64
	guards []Point
	bucket map[[2]int32][]int
}

// newKarmaKeep is the karma margin's ground of towns and guards.
func newKarmaKeep(towns []datapack.Zone, guards []Point) *karmaKeep {
	k := &karmaKeep{towns: towns, guards: guards, bucket: make(map[[2]int32][]int)}
	r := float64(karmaClear + karmaSlack)
	for _, z := range towns {
		x1, x2, y1, y2 := z.Form.Bounds()
		k.boxes = append(k.boxes, [4]float64{float64(x1) - r, float64(y1) - r, float64(x2) + r, float64(y2) + r})
	}
	for i, g := range guards {
		key := karmaBucketOf(g)
		k.bucket[key] = append(k.bucket[key], i)
	}
	return k
}

// karmaBucketOf is pt's karma bucket.
func karmaBucketOf(pt Point) [2]int32 {
	return [2]int32{int32(math.Floor(float64(pt.X) / karmaBucket)), int32(math.Floor(float64(pt.Y) / karmaBucket))}
}

// townDist is the plane distance from pt to z's edge, negative inside it (the
// polygon's heights counted).
func townDist(z datapack.Zone, pt Point) float64 {
	if z.Contains(pt.X, pt.Y, z.MinZ()) || z.Contains(pt.X, pt.Y, z.MaxZ()) {
		return -zoneEdge(z, pt)
	}
	return zoneEdge(z, pt)
}

// empty reports whether k keeps nothing.
func (k *karmaKeep) empty() bool { return len(k.towns) == 0 && len(k.guards) == 0 }

// visit calls f with the id of every area whose margin holds pt, until f
// returns false.
func (k *karmaKeep) visit(pt Point, f func(id int) bool) {
	r := float64(karmaClear + karmaSlack)
	x, y := float64(pt.X), float64(pt.Y)
	for i, z := range k.towns {
		bx := k.boxes[i]
		if x < bx[0] || x > bx[2] || y < bx[1] || y > bx[3] || townDist(z, pt) > r {
			continue
		}
		if !f(i) {
			return
		}
	}
	c := karmaBucketOf(pt)
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for _, i := range k.bucket[[2]int32{c[0] + dx, c[1] + dy}] {
				g := k.guards[i]
				if math.Hypot(x-float64(g.X), y-float64(g.Y)) > r {
					continue
				}
				if !f(len(k.towns) + i) {
					return
				}
			}
		}
	}
}

// within is the ids of the areas whose margin holds pt.
func (k *karmaKeep) within(pt Point) []int {
	var ids []int
	k.visit(pt, func(id int) bool {
		ids = append(ids, id)
		return true
	})
	return ids
}

// near reports whether pt lies in the margin of an area not in skip.
func (k *karmaKeep) near(pt Point, skip []int) bool {
	found := false
	k.visit(pt, func(id int) bool {
		found = !slices.Contains(skip, id)
		return !found
	})
	return found
}
