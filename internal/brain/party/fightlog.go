package party

// What the death record of a bot of a bot party says of the fight it died in
// (#1738): two nights' logs named who died in a party and when, but not how many
// monsters were on the party, whom they hit, where the others stood or what the
// healer did.

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The bounds of the record: the monsters on the party it follows, and the casters
// whose last cast it keeps (a party's window and the bot). The oldest makes room.
const (
	foesMax  = 16
	castsMax = 9
)

// partyFoe is a monster that hit the bot or a mate: whom it last hit, its first
// hit on the party and its latest.
type partyFoe struct {
	id, on      int32
	since, last time.Time
}

// partyCast is the last cast of the bot or a mate the bot saw.
type partyCast struct {
	caster, target, skill int32
	at                    time.Time
}

// fightLog is what the bot saw of its party's fight this life. Owned by the brain
// loop; a zero entry is free.
type fightLog struct {
	foes  [foesMax]partyFoe
	casts [castsMax]partyCast
}

// noteFight records, at now, what attacker did to target: skill 0 for an attack. A
// cast of the bot or a mate becomes its last one, a monster's hit or cast on either
// makes it one on the party. In no party: nothing.
func (p *Party) noteFight(attacker, target, skill int32, now time.Time) {
	if !p.active() || !p.w.Party.In() {
		return
	}
	ours := func(id int32) bool { return id == p.w.Self.ObjectID || view.PartyMate(p.w, id) }
	switch {
	case ours(attacker):
		if skill != 0 {
			p.fight.cast(partyCast{caster: attacker, target: target, skill: skill, at: now})
		}
	case ours(target) && p.w.Monster(attacker):
		p.fight.hit(attacker, target, now)
	}
}

// cast keeps c as its caster's last cast.
func (l *fightLog) cast(c partyCast) {
	free := 0
	for i, have := range l.casts {
		if have.caster == c.caster {
			free = i
			break
		}
		if have.at.Before(l.casts[free].at) {
			free = i
		}
	}
	l.casts[free] = c
}

// hit records monster id hitting on at now. A monster silent for AttackerWindow
// starts anew.
func (l *fightLog) hit(id, on int32, now time.Time) {
	free := 0
	for i, have := range l.foes {
		if have.id == id {
			if now.Sub(have.last) > botclient.AttackerWindow {
				l.foes[i].since = now
			}
			l.foes[i].on, l.foes[i].last = on, now
			return
		}
		if have.last.Before(l.foes[free].last) {
			free = i
		}
	}
	l.foes[free] = partyFoe{id: id, on: on, since: now, last: now}
}

// fightAttrs is what the death record of the bot at now says of the fight:
//
//   - attackers: the monsters hitting the bot;
//   - party_foes: the monsters that hit the party within AttackerWindow and still
//     stand, the longest on it first, each as whom it last hit and how long since
//     its first hit on the party ("43@-12s,self@-3s");
//   - mates: each member of the party window, by object id: its class, HP and MP in
//     percent, its distance (-1 unknown) and how old that position is, and the last
//     cast the bot saw of it, as skill>target@-ago;
//   - self_cast: the bot's own last cast.
//
// A target reads "self" for the bot, "own" for the caster, a mate's class, "foe"
// for a monster, else "other". The log ends with the life.
func (p *Party) fightAttrs(now time.Time) []any {
	w := p.w
	label := func(id, caster int32) string {
		switch m := w.Party.Members[id]; {
		case id == w.Self.ObjectID:
			return "self"
		case id == caster:
			return "own"
		case m != nil:
			return strconv.Itoa(int(m.ClassID))
		case w.Monster(id):
			return "foe"
		}
		return "other"
	}
	lastCast := func(id int32) string {
		for _, c := range p.fight.casts {
			if c.caster == id && !c.at.IsZero() {
				return fmt.Sprintf("%d>%s@-%s", c.skill, label(c.target, id), sinceWhole(c.at, now))
			}
		}
		return ""
	}

	attackers := 0
	for id := range w.Attackers {
		if w.Attacking(id, now) && w.Monster(id) {
			attackers++
		}
	}

	var foes []partyFoe
	for _, f := range p.fight.foes {
		if f.id != 0 && now.Sub(f.last) <= botclient.AttackerWindow && w.Monster(f.id) {
			foes = append(foes, f)
		}
	}
	slices.SortFunc(foes, func(a, b partyFoe) int { return cmp.Or(a.since.Compare(b.since), cmp.Compare(a.id, b.id)) })
	on := make([]string, len(foes))
	for i, f := range foes {
		on[i] = label(f.on, 0) + "@-" + sinceWhole(f.since, now)
	}

	ids := make([]int32, 0, len(w.Party.Members))
	for id := range w.Party.Members {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	mates := make([]string, len(ids))
	for i, id := range ids {
		m := w.Party.Members[id]
		dist, age := -1, ""
		if at, seen, ok := p.mateAt(id, now); ok {
			dist, age = int(math.Sqrt(float64(sqDist(w.Self.Position(now), at)))), "0s"
			if !seen {
				age = sinceWhole(m.PosAt, now)
			}
		}
		mates[i] = fmt.Sprintf("%d hp=%d mp=%d dist=%d age=%s cast=%s",
			m.ClassID, percent(m.HP, m.MaxHP), percent(m.MP, m.MaxMP), dist, age, lastCast(id))
	}

	attrs := []any{
		"attackers", attackers, "party_foes", strings.Join(on, ","),
		"mates", strings.Join(mates, "|"), "self_cast", lastCast(w.Self.ObjectID),
	}
	p.fight = fightLog{}
	return attrs
}

// percent is v of full in percent, -1 for no full.
func percent(v, full int32) int64 {
	if full <= 0 {
		return -1
	}
	return int64(v) * 100 / int64(full)
}
