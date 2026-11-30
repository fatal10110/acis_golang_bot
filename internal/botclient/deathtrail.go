package botclient

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Death trail bounds (#853): what the death record and the stand-and-die
// line read beyond the World, each a fixed ring so a long life costs
// nothing more.
const (
	// hpTrailLen is how many of the bot's last HP values the death record
	// lists (hp_trail): enough to tell a damage-over-time drain's even steps
	// from a burst or a single drop.
	hpTrailLen = 5
	// zSampleEvery is the least time between two samples of the bot's Z,
	// and zTrailLen how many it keeps: zTrailLen*zSampleEvery covers
	// zDropWindow.
	zSampleEvery = 500 * time.Millisecond
	zTrailLen    = 12
	// zDropWindow is how far back the death record looks for the highest Z
	// the bot stood at (z_drop): a fall's whole drop.
	zDropWindow = 5 * time.Second
	// trailAgoRound is the precision of the times the records give.
	trailAgoRound = 100 * time.Millisecond
	// standDieTicks is how many decisions in a row the bot takes no rule,
	// in combat with its HP falling, before the stand-and-die line, and
	// standDieEvery the least time between two such lines of one bot: the
	// line's flood bound.
	standDieTicks = 5
	standDieEvery = 30 * time.Second
)

// hpSample is the bot's HP as first seen at at.
type hpSample struct {
	at time.Time
	hp int32
}

// zSample is the bot's Z at at.
type zSample struct {
	at time.Time
	z  int32
}

// standStreak counts the decisions in a row that sent nothing while the
// bot was in combat and its HP never rose (Brain.standDieCheck).
type standStreak struct {
	ticks int
	// fromHP is the HP at the streak's first decision, lastHP at its
	// latest.
	fromHP, lastHP int32
	// next is the earliest time of the next line.
	next time.Time
}

// deathTrail is the bot's recent HP, Z, rule and idle-in-combat streak,
// what its death record (deathLog) and the stand-and-die line read (#853).
// Owned by the brain loop.
type deathTrail struct {
	hp     [hpTrailLen]hpSample
	hpN    int
	z      [zTrailLen]zSample
	zN     int
	rule   string
	ruleAt time.Time
	stand  standStreak
}

// observe samples s at now after an event: its HP when it changed since the
// last sample, its Z at most every zSampleEvery.
func (t *deathTrail) observe(s *SelfState, now time.Time) {
	if t.hpN == 0 || t.hp[(t.hpN-1)%hpTrailLen].hp != s.HP {
		t.hp[t.hpN%hpTrailLen] = hpSample{at: now, hp: s.HP}
		t.hpN++
	}
	if t.zN == 0 || now.Sub(t.z[(t.zN-1)%zTrailLen].at) >= zSampleEvery {
		t.z[t.zN%zTrailLen] = zSample{at: now, z: s.Position(now).Z}
		t.zN++
	}
}

// ruled records the decision at now that matched rule name.
func (t *deathTrail) ruled(name string, now time.Time) {
	if name != "" {
		t.rule, t.ruleAt = name, now
	}
}

// reset forgets the life just ended, the rule it last took aside: a new
// life starts its trail empty.
func (t *deathTrail) reset() {
	*t = deathTrail{rule: t.rule, ruleAt: t.ruleAt, stand: standStreak{next: t.stand.next}}
}

// hpTrail is the HP samples oldest first, each as hp@-ago before now
// ("412@-9.8s,120@-0.3s"); "" for none.
func (t *deathTrail) hpTrail(now time.Time) string {
	var b strings.Builder
	for i := max(t.hpN-hpTrailLen, 0); i < t.hpN; i++ {
		s := t.hp[i%hpTrailLen]
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%d@-%s", s.hp, agoOf(s.at, now))
	}
	return b.String()
}

// zDrop is how far below the highest Z sampled within zDropWindow of now
// the bot stands at z; 0 when it stands no lower.
func (t *deathTrail) zDrop(z int32, now time.Time) int32 {
	top := z
	for i := max(t.zN-zTrailLen, 0); i < t.zN; i++ {
		if s := t.z[i%zTrailLen]; now.Sub(s.at) <= zDropWindow {
			top = max(top, s.z)
		}
	}
	return top - z
}

// lastRuleAgo is how long before now the last rule ran; "" for none.
func (t *deathTrail) lastRuleAgo(now time.Time) string {
	if t.rule == "" {
		return ""
	}
	return agoOf(t.ruleAt, now)
}

// agoOf is how long before now at was, to trailAgoRound ("9.8s").
func agoOf(at, now time.Time) string {
	return now.Sub(at).Round(trailAgoRound).String()
}

// lastHit is the creature that last hit the bot this life (World.hitBy),
// kept past attackerWindow and its leaving the World (#853).
type lastHit struct {
	id int32
	// npc is its NPC template id, 0 for a player or one not in sight.
	npc int32
	at  time.Time
}

// ago is how long before now the last hit landed; "" for none.
func (h lastHit) ago(now time.Time) string {
	if h.id == 0 {
		return ""
	}
	return agoOf(h.at, now)
}

// debuffs are the bot's own poison and bleed effects at now (dotKind), as
// skill:KIND in skill order ("4082:POISON"); "" with none or no travel map.
func (b *Brain) debuffs(now time.Time) string {
	var out []string
	for _, skill := range slices.Sorted(maps.Keys(b.world.Buffs)) {
		end := b.world.Buffs[skill]
		if !end.IsZero() && !now.Before(end) {
			continue
		}
		s, ok := b.skillAt(skill, b.world.BuffLevels[skill])
		if !ok {
			continue
		}
		if kind := dotKind(s); kind != "" {
			out = append(out, strconv.Itoa(int(skill))+":"+kind)
		}
	}
	return strings.Join(out, ",")
}

// standDieCheck counts the decision at now, rule name's action a, toward
// the stand-and-die streak (#853): standDieTicks decisions in a row that
// send nothing while in combat, HP never rising and ending below where it
// started, write one INFO line, at most one per standDieEvery. A decision
// sends nothing when it matched no rule, or held (actHold) with no creature
// attacking the bot: rule "attacked" holds a bot in combat with no one left
// to fight, which is how a bot draining under a poison stands.
func (b *Brain) standDieCheck(name string, a Action, now time.Time) {
	s, st := &b.world.Self, &b.trail.stand
	attackers := 0
	for id := range b.world.Attackers {
		if b.world.attacking(id, now) {
			attackers++
		}
	}
	idle := a.kind == actHold && (name == "" || attackers == 0)
	if !idle || !s.InCombat || s.Dead {
		*st = standStreak{next: st.next}
		return
	}
	if st.ticks == 0 || s.HP > st.lastHP {
		st.ticks, st.fromHP = 0, s.HP
	}
	st.ticks++
	st.lastHP = s.HP
	if st.ticks < standDieTicks || s.HP >= st.fromHP || now.Before(st.next) {
		return
	}
	st.next = now.Add(standDieEvery)
	p := s.Position(now)
	b.log.Info("bot: standing in combat",
		"character", s.Name, "char_level", s.Level,
		"rule", name, "hp", s.HP, "max_hp", s.MaxHP, "hp_from", st.fromHP, "ticks", st.ticks,
		"attackers", attackers, "target", b.world.Target, "debuffs", b.debuffs(now),
		"x", p.X, "y", p.Y, "z", p.Z,
		"last_rule", b.trail.rule, "last_rule_ago", b.trail.lastRuleAgo(now))
}
