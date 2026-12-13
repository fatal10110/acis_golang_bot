package botclient

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// A bot party's buffers stay with their party so its buffs never lapse
// (#949, docs/parties/members.md "Buffers"): a buffer member holds its own
// errands out of town (bufferStays), the leader and the pulling members hold
// fresh pulls while a buffer is behind or a buff of one is due (botsBehind,
// slotBuffsDue), the buffer walks to a due member out of its reach
// (ruleBuffReach) and renews between swings in a long fight
// (ruleCombatRebuff). Pacing: casts are rule rebuff's (one at a time,
// castReady, buffRetry), walks the walker's; no new packet.

// buffLapseWindow is how far back Status.BuffsLapsed counts lapsed buffs.
const buffLapseWindow = time.Hour

// memberBuff reports whether kit buff bf goes on members other than the
// caster: neither a Self buff nor a cubic summon.
func memberBuff(bf Buff) bool { return !bf.Self && bf.Cubic == 0 }

// classBuffs are the Support kit buffs class's line puts on other members
// at level (CompileBuild's pick, its Replaces rule aside): what a buffer of
// that class casts on its party, for a bot that cannot read the member's
// persona. A buff tied to the caster's weapon is left out, as the member's
// weapon is not known.
func classBuffs(class, level int32) []Buff {
	line, _, ok := professionKit(class)
	if base, isBase := datapack.BaseClass(class); !ok && isBase {
		line = lineKits[base]
	}
	var out []Buff
	for _, bf := range line.Buffs {
		if bf.From <= level && (bf.Role == RoleNone || bf.Role == RoleSupport) && memberBuff(bf) && len(bf.Weapons) == 0 {
			out = append(out, bf.fromTable())
		}
	}
	return out
}

// bufferMate reports whether party mate m is a living buffer: its class
// puts a buff on other members at its level (classBuffs).
func bufferMate(m *PartyMate) bool {
	return m.HP > 0 && len(classBuffs(m.ClassID, m.Level)) > 0
}

// buffsMembers reports whether the bot's kit puts a buff on other members
// (memberBuff): the bot is a buffer.
func (b *Brain) buffsMembers() bool {
	return slices.ContainsFunc(b.build().Kit.Buffs, memberBuff)
}

// slotBuffsDue lists the (member, skill) pairs where a buff of a living
// buffer member of the bot party slot names (classBuffs) is due at now
// (buffDue: missing, or ending within RebuffBefore), on the bot or on a
// living bot member of the slot: the party then waits for the buffer before
// a fresh pull (gathering, pullGathering, buffHold). A buff for other
// classes (Buff.Members) is due only on those.
func (b *Brain) slotBuffsDue(slot Command, now time.Time) []buffKey {
	var kit []Buff
	for _, m := range b.world.Party.Members {
		if slotNames(slot, m.Name) && bufferMate(m) {
			kit = append(kit, classBuffs(m.ClassID, m.Level)...)
		}
	}
	var out []buffKey
	add := func(id, class int32) {
		for _, bf := range kit {
			k := buffKey{target: id, skill: bf.Skill}
			if (len(bf.Members) == 0 || slices.Contains(bf.Members, class)) && !slices.Contains(out, k) && b.buffDue(id, bf.Skill, now) {
				out = append(out, k)
			}
		}
	}
	if len(kit) == 0 {
		return nil
	}
	s := &b.world.Self
	add(s.ObjectID, s.ClassID)
	for id, m := range b.world.Party.Members {
		if slotNames(slot, m.Name) && m.HP > 0 {
			add(id, m.ClassID)
		}
	}
	return out
}

// buffHold reports whether a due (member, skill) pair holds the party's
// fresh pulls at now: each pair at most GatherWait from when it fell due,
// on a clock of its own in since, which drops the pairs no longer due. A
// buff that never lands (one the buffer has not learned, AutoLearnSkills
// off) so ends only its own hold, never a later strip's (#949).
func (b *Brain) buffHold(due []buffKey, since *map[buffKey]time.Time, now time.Time) bool {
	maps.DeleteFunc(*since, func(k buffKey, _ time.Time) bool { return !slices.Contains(due, k) })
	if len(due) == 0 {
		return false
	}
	if *since == nil {
		*since = map[buffKey]time.Time{}
	}
	wait, hold := b.persona.Lead.withDefaults().GatherWait, false
	for _, k := range due {
		t, ok := (*since)[k]
		if !ok {
			t = now
			(*since)[k] = t
		}
		hold = hold || now.Sub(t) < wait
	}
	return hold
}

// bufferStays reports whether the bot is a buffer staying with its bot
// party at now, so it starts none of the errands marked stays (rules.go):
// a join member of its bot party, not leading, whose kit puts a buff on
// other members, on no errand already (one under way finishes), out of town
// while its leader is out of town too (in sight, else where it was last
// reported; a leader never reported counts as out of town). In town its
// errands cost the party no buff.
func (b *Brain) bufferStays(now time.Time) bool {
	l := b.cfg.link
	if l == nil || l.party.Kind != CommandJoin || !b.inBotParty() || b.leading() || b.onErrand() || b.inTown(now) || !b.buffsMembers() {
		return false
	}
	at, _, ok := b.mateAt(b.world.Party.LeaderID, now)
	return !ok || !b.townAt(at)
}

// townAt reports whether at lies in a town (townOf, as inTown): in a town
// zone of the travel map, or within storeTownRadius of one of its towns.
func (b *Brain) townAt(at Point) bool {
	_, ok := b.townOf(at)
	return ok
}

// mateAt is where party member id stands at now: in sight (seen), else where
// PartyMemberPosition last reported it; ok false for neither.
func (b *Brain) mateAt(id int32, now time.Time) (at Point, seen, ok bool) {
	if o := b.world.Objects[id]; o != nil {
		return o.Position(now), true, true
	}
	if m := b.world.Party.Members[id]; m != nil && !m.PosAt.IsZero() {
		return m.Pos, false, true
	}
	return Point{}, false, false
}

// buffWalk is a buffer's walk toward a party member out of its buffs'
// reach (ruleBuffReach).
type buffWalk struct {
	// id is the member walked to, 0 for none; anchor where it stood when
	// the walk set out, re-anchored once it moved past Follow.Repath.
	id     int32
	anchor Point
	// heldUntil holds the next walk after one ended unreachable.
	heldUntil time.Time
}

// buffWalkArrive is how near a member the buffer walks: inside
// partyBuffReach with room for the member's own steps.
const buffWalkArrive = partyBuffReach / 2

// ruleBuffReach walks a buffer member of its bot party toward a living
// member whose kit buff is due but out of its reach (buffReachTarget): out
// of combat, not leading, under no order, on no errand or party trip. Rule
// "rebuff" casts once the member is in reach. A walk that ends unreachable
// holds the next for buffRetry.
func (b *Brain) ruleBuffReach(now time.Time) (Action, bool) {
	s, o, v := &b.world.Self, &b.orders, &b.buffWalk
	if s.InCombat || now.Before(v.heldUntil) || b.leading() || !b.inBotParty() || o.stay || o.follow != 0 || o.assist != 0 ||
		b.partyTrip() || b.onErrand() || b.restWithheld(now) {
		v.id = 0
		return Action{}, false
	}
	id, at, ok := b.buffReachTarget(now)
	if !ok {
		v.id = 0
		return Action{}, false
	}
	if s.Sitting {
		return b.toggle(now), true
	}
	repath := int64(b.persona.Follow.Repath)
	if v.id != id || dist2(v.anchor, at) > repath*repath {
		v.id, v.anchor = id, at
	}
	a, st := b.goTo(v.anchor, buffWalkArrive, walkPlace, now)
	switch st {
	case walkUnreachable:
		v.id, v.heldUntil = 0, now.Add(buffRetry)
		return Action{}, false
	case walkArrived:
		return Action{}, false
	}
	return a, true
}

// buffReachTarget is the first living member of the bot's party, by object
// id, within GatherRange plus partyBuffReach of the bot (a member farther
// is behind: the leader's gather brings it in) on whom a kit buff of the
// bot is due that rule "rebuff" cannot cast from where the bot stands: a
// Party buff with the member past partyBuffReach, or any buff with the
// member out of sight; at is where it stands (mateAt). A buff the bot could
// not cast now (castReady, buffRetry, a held party skill) walks nowhere.
func (b *Brain) buffReachTarget(now time.Time) (id int32, at Point, ok bool) {
	s := &b.world.Self
	kit := b.build().Kit.Buffs
	if !slices.ContainsFunc(kit, memberBuff) {
		return 0, Point{}, false
	}
	weapon, held, from := b.buffWeapon(kit), b.partySkillHeld(now), s.Position(now)
	far := int64(b.persona.Lead.withDefaults().GatherRange) + partyBuffReach
	for _, k := range slices.Sorted(maps.Keys(b.world.Party.Members)) {
		m := b.world.Party.Members[k]
		pos, seen, known := b.mateAt(k, now)
		if m.HP <= 0 || !known || dist2(from, pos) > far*far || seen && !b.maySupport(k, now) {
			continue
		}
		near := seen && dist2(from, pos) <= partyBuffReach*partyBuffReach
		for _, bf := range kit {
			if !b.kitBuffFor(bf, k, weapon, m.ClassID) || near || seen && !bf.Party || bf.Party && held {
				continue
			}
			on := k
			if bf.Party {
				on = s.ObjectID
			}
			if b.kitBuffDue(k, bf, now) && b.castReady(bf.Skill, now) && now.Sub(b.buffedAt[buffKey{on, bf.Skill}]) >= buffRetry {
				return k, pos, true
			}
		}
	}
	return 0, Point{}, false
}

// kitBuffFor reports whether kit buff bf goes on patient id of class at
// all, the bot wielding weapon: a Self buff, a cubic summon and a non-Party
// buff of a caster-centred datapack target only on the bot, and only a buff
// that fits (Buff.fits).
func (b *Brain) kitBuffFor(bf Buff, id int32, weapon string, class int32) bool {
	if id != b.world.Self.ObjectID {
		sk, known := b.skillData(bf.Skill)
		if !memberBuff(bf) || !bf.Party && known && casterCentered(sk.Target) {
			return false
		}
	}
	return bf.fits(weapon, class)
}

// ruleCombatRebuff renews a buffer's kit buffs between swings in a long
// fight (#949): a bot of a party whose kit puts a buff on other members, in
// combat with nothing hitting it, no cast in flight, standing and with MP
// at or above SitMP (the heals' reserve), puts up a kit buff due on a
// patient as rule "rebuff" would (kitRebuff). Toggles, Idle steps and
// servitor buffs wait for the fight's end.
func (b *Brain) ruleCombatRebuff(now time.Time) (Action, bool) {
	s, bd := &b.world.Self, b.build()
	if !s.InCombat || s.Sitting || !b.world.Party.In() || !slices.ContainsFunc(bd.Kit.Buffs, memberBuff) ||
		s.Casting(now) || b.castPending(now) || below(s.MP, s.MaxMP, bd.Thresholds.SitMP) || len(b.attackers(now)) > 0 {
		return Action{}, false
	}
	return b.kitRebuff(bd.Kit.Buffs, now)
}

// rebuffCost is the MP one round of a buffer's rebuffs takes: every buff of
// kit it knows, due or not, once for each patient at now it goes on (a Party
// buff once), at what the server charges a cast: mpInitialConsume and
// mpConsume, and for a dance or song its nextDanceCost for each one of the
// round, all of them up. The server's MP consume rates are not read. A cubic
// summon is left out: it goes by its own cycle (cubicDue). Not ok with a buff
// it knows that the datapack does not hold.
func (b *Brain) rebuffCost(kit []Buff, now time.Time) (mp int, ok bool) {
	weapon := b.buffWeapon(kit)
	patients := b.patients(now)
	dances, perDance := 0, 0
	for _, bf := range kit {
		if _, known := b.world.Skills[bf.Skill]; !known || bf.Cubic != 0 {
			continue
		}
		casts := 0
		for _, id := range patients {
			if b.kitBuffFor(bf, id, weapon, b.classOf(id)) {
				casts++
			}
		}
		if bf.Party {
			casts = min(casts, 1)
		}
		if casts == 0 {
			continue
		}
		sk, held := b.skillData(bf.Skill)
		if !held {
			return 0, false
		}
		mp += casts * (sk.MPInitialConsume + sk.MPConsume)
		if sk.Dance {
			dances += casts
			perDance += casts * sk.NextDanceCost
		}
	}
	return mp + dances*perDance, true
}

// buffsMissing are the kit buffs of a buffer in a party missing at now on
// each patient, the bot included, by name (Status.BuffsMissing): those it
// knows and the stack rule finds no effect for (buffDueWithin, no
// RebuffBefore). Nil for
// a bot in no party or that is no buffer.
func (b *Brain) buffsMissing(now time.Time) map[string][]int32 {
	p, s := &b.world.Party, &b.world.Self
	kit := b.build().Kit.Buffs
	if !p.In() || !slices.ContainsFunc(kit, memberBuff) {
		return nil
	}
	weapon := b.buffWeapon(kit)
	out := make(map[string][]int32)
	add := func(id int32, name string, class int32) {
		for _, bf := range kit {
			if _, known := b.world.Skills[bf.Skill]; known && bf.Cubic == 0 && b.kitBuffFor(bf, id, weapon, class) && b.buffDueWithin(id, bf.Skill, 0, now) {
				out[name] = append(out[name], bf.Skill)
			}
		}
	}
	add(s.ObjectID, s.Name, s.ClassID)
	for id, m := range p.Members {
		if m.HP > 0 {
			add(id, m.Name, m.ClassID)
		}
	}
	return out
}

// buffLapseEvent counts the kit buffs a party member's PartySpelled drops,
// before Apply replaces its list: each kit buff of the bot's that went on
// the member (kitBuffFor) and that its last list held and this one does
// not lapsed (expired, or stripped by a death). Each counts on the bot's
// metrics and in its window of the last buffLapseWindow (Status.BuffsLapsed).
func (b *Brain) buffLapseEvent(ev Event, now time.Time) {
	e, ok := ev.(PartySpelled)
	if !ok || e.Kind != partySpelledPlayer {
		return
	}
	m := b.world.Party.Members[e.ObjectID]
	if m == nil || m.Buffs == nil {
		return
	}
	kit := b.build().Kit.Buffs
	weapon := b.buffWeapon(kit)
	for _, bf := range kit {
		if _, had := m.Buffs[bf.Skill]; !had || !b.kitBuffFor(bf, e.ObjectID, weapon, m.ClassID) ||
			slices.ContainsFunc(e.Effects, func(x Effect) bool { return x.SkillID == bf.Skill }) {
			continue
		}
		b.buffLapses = append(b.lapsesWithin(now), now)
		b.metrics.BuffLapsed()
	}
}

// lapsesWithin are the bot's lapse times within buffLapseWindow of now,
// dropping the older ones.
func (b *Brain) lapsesWithin(now time.Time) []time.Time {
	i := 0
	for i < len(b.buffLapses) && now.Sub(b.buffLapses[i]) >= buffLapseWindow {
		i++
	}
	b.buffLapses = b.buffLapses[i:]
	return b.buffLapses
}
