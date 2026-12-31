package death

import (
	"fmt"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Death trail bounds (#853): what the death record and the stand-and-die line
// read beyond the world, each a fixed ring so a long life costs nothing more.
const (
	// hpTrailLen is how many of the bot's last HP values the death record
	// lists (hp_trail): enough to tell a damage-over-time drain's even steps
	// from a burst or a single drop.
	hpTrailLen = 5
	// zSampleEvery is the least time between two samples of the bot's Z, and
	// zTrailLen how many it keeps: zTrailLen*zSampleEvery covers zDropWindow.
	zSampleEvery = 500 * time.Millisecond
	zTrailLen    = 12
	// zDropWindow is how far back the death record looks for the highest Z the
	// bot stood at (z_drop): a fall's whole drop.
	zDropWindow = 5 * time.Second
	// trailAgoRound is the precision of the times the records give.
	trailAgoRound = 100 * time.Millisecond
	// standDieTicks is how many decisions in a row the bot takes no rule, in
	// combat with its HP falling, before the stand-and-die line, and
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

// standStreak counts the decisions in a row that sent nothing while the bot
// was in combat and its HP never rose (StandDie).
type standStreak struct {
	ticks int
	// fromHP is the HP at the streak's first decision, lastHP at its latest.
	fromHP, lastHP int32
	// next is the earliest time of the next line.
	next time.Time
}

// trail is the bot's recent HP, Z, rule and idle-in-combat streak, what its
// death record (Died) and the stand-and-die line read (#853). Owned by the
// brain loop.
type trail struct {
	hp     [hpTrailLen]hpSample
	hpN    int
	z      [zTrailLen]zSample
	zN     int
	rule   string
	ruleAt time.Time
	// walkRule is the last rule taken this life that says what the bot was on: none
	// of notWalks.
	walkRule   string
	walkRuleAt time.Time
	stand      standStreak
}

// Observe is the handler "trail", after the world applied an event: it samples
// the bot's HP when it changed since the last sample and its Z at most every
// zSampleEvery. A dead bot's HP 0 and corpse Z start no new life's trail (the
// death record reset it). Off: nothing.
func (d *Death) Observe(now time.Time) {
	if d == nil || d.w.Self.Dead {
		return
	}
	s, t := &d.w.Self, &d.trail
	if t.hpN == 0 || t.hp[(t.hpN-1)%hpTrailLen].hp != s.HP {
		t.hp[t.hpN%hpTrailLen] = hpSample{at: now, hp: s.HP}
		t.hpN++
	}
	if t.zN == 0 || now.Sub(t.z[(t.zN-1)%zTrailLen].at) >= zSampleEvery {
		t.z[t.zN%zTrailLen] = zSample{at: now, z: s.Position(now).Z}
		t.zN++
	}
}

// Ruled is the call "trailRuled" after a decision: it records the rule that
// held at now, none for a decision that matched no rule. Off: nothing.
func (d *Death) Ruled(name string, now time.Time) {
	if d != nil && name != "" {
		d.trail.rule, d.trail.ruleAt = name, now
		if !notWalks[name] {
			d.trail.walkRule, d.trail.walkRuleAt = name, now
		}
	}
}

// reset forgets the life just ended, the rule it last took aside: a new life
// starts its trail empty.
func (t *trail) reset() {
	*t = trail{rule: t.rule, ruleAt: t.ruleAt, stand: standStreak{next: t.stand.next}}
}

// hpTrail is the HP samples oldest first, each as hp@-ago before now
// ("412@-9.8s,120@-0.3s"); "" for none.
func (t *trail) hpTrail(now time.Time) string {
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

// zDrop is how far below the highest Z sampled within zDropWindow of now the
// bot stands at z; 0 when it stands no lower.
func (t *trail) zDrop(z int32, now time.Time) int32 {
	top := z
	for i := max(t.zN-zTrailLen, 0); i < t.zN; i++ {
		if s := t.z[i%zTrailLen]; now.Sub(s.at) <= zDropWindow {
			top = max(top, s.z)
		}
	}
	return top - z
}

// notWalks are the rules that answer a fight, a heal, a mate or a message: they
// take a turn of any walk, so they say nothing of which walk it was (#1732).
var notWalks = map[string]bool{
	"dead": true, "prompt": true, "command": true, "critical": true, "escape": true, "guard": true,
	"heal": true, "servitor": true, "raise": true, "leave": true, "duel": true, "olympiad": true,
	"party buff": true, "outnumbered": true, "sweep": true, "corpse": true, "party fight": true,
	"chat": true, "announce": true, "party": true, "channel": true, "shots": true, "overweight": true,
	"combat rebuff": true, "attacked": true,
}

// walkRuleAgo is how long before now walkRule ran; "" for none.
func (t *trail) walkRuleAgo(now time.Time) string {
	if t.walkRule == "" {
		return ""
	}
	return agoOf(t.walkRuleAt, now)
}

// lastRuleAgo is how long before now the last rule ran; "" for none.
func (t *trail) lastRuleAgo(now time.Time) string {
	if t.rule == "" {
		return ""
	}
	return agoOf(t.ruleAt, now)
}

// agoOf is how long before now at was, to trailAgoRound ("9.8s").
func agoOf(at, now time.Time) string {
	return now.Sub(at).Round(trailAgoRound).String()
}

// StandDie is the call "standDieCheck" after a decision: it counts the
// decision at now, rule name's action a, toward the stand-and-die streak
// (#853): standDieTicks decisions in a row that send nothing while in combat,
// HP never rising and ending below where it started, write one INFO line, at
// most one per standDieEvery. A decision sends nothing when it matched no rule,
// or held (ActHold) with no creature attacking the bot: rule "attacked" holds
// a bot in combat with no one left to fight, which is how a bot draining under
// a poison stands. Off: nothing.
func (d *Death) StandDie(name string, a Action, now time.Time) {
	if d == nil {
		return
	}
	s, st := &d.w.Self, &d.trail.stand
	attackers := 0
	for id := range d.w.Attackers {
		if d.w.Attacking(id, now) {
			attackers++
		}
	}
	idle := a.Kind() == botclient.ActHold && (name == "" || attackers == 0)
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
	d.info("bot: standing in combat",
		"character", s.Name, "char_level", s.Level,
		"rule", name, "hp", s.HP, "max_hp", s.MaxHP, "hp_from", st.fromHP, "ticks", st.ticks,
		"attackers", attackers, "target", d.w.Target, "debuffs", d.debuffs(now),
		"x", p.X, "y", p.Y, "z", p.Z,
		"last_rule", d.trail.rule, "last_rule_ago", d.trail.lastRuleAgo(now))
}
