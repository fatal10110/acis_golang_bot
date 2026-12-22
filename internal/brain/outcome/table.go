package outcome

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// feedEvery is the stay time between two feeds of a stay to the spot table (a
// death and the stay's end feed at once), so the table hears of a survivor's
// hours while it farms (botclient's tableFeedEvery).
const feedEvery = 5 * time.Minute

// exposure is the minutes the stay has run at now.
func (st *stay) exposure(now time.Time) float64 {
	m := st.rec.Minutes
	if st.running() {
		m += max(now.Sub(st.since).Minutes(), 0)
	}
	return m
}

// Dying notes, before the world applies the Die, whether it is the bot's own
// death to a monster: the Die clears the attackers its killer is read from. A
// death to a player (killer), to nothing that attacked it (a fall, the water,
// whatever the bot had targeted) and one it entered the world with are not.
// Only a stay feeding the spot table counts it.
func (o *Outcome) Dying(e botclient.Die, now time.Time) {
	if !o.active() {
		return
	}
	s, st := &o.w.Self, &o.stay
	if !st.open || o.cfg.SpotTable == nil || e.ObjectID != s.ObjectID || s.Dead || o.enteredDie() {
		return
	}
	st.monsterDied = o.killer(now) == "" && o.attackerNPC(now) != 0
}

// killer is the name of the player who killed the bot at now: the hardest
// hitter of its attackers table that is a player, or a summon's owner by the
// pvp's table; "" when no player hit it (botclient's killer).
func (o *Outcome) killer(now time.Time) string {
	var (
		name   string
		damage int64
	)
	for id, a := range o.w.Attackers {
		ob := o.w.Object(id)
		if ob == nil || !o.w.Attacking(id, now) {
			continue
		}
		n := ob.Name
		switch {
		case ob.Summon:
			n = ""
			if o.hooks.SummonOwner != nil {
				n = o.hooks.SummonOwner(id)
			}
		case ob.Kind != botclient.KindPlayer:
			n = ""
		}
		if n != "" && (name == "" || a.Damage > damage || a.Damage == damage && n < name) {
			name, damage = n, a.Damage
		}
	}
	return name
}

// attackerNPC is the template id of the hardest hitting NPC that attacked the
// bot at now; 0 when none did (botclient's attackerNPC, which reads only the
// world).
func (o *Outcome) attackerNPC(now time.Time) int32 {
	var (
		best   *botclient.Object
		damage int64
	)
	for id, a := range o.w.Attackers {
		ob := o.w.Object(id)
		if ob == nil || ob.Kind == botclient.KindPlayer || ob.Summon || ob.NPCID == 0 || !o.w.Attacking(id, now) {
			continue
		}
		if best == nil || a.Damage > damage || a.Damage == damage && ob.NPCID < best.NPCID {
			best, damage = ob, a.Damage
		}
	}
	if best == nil {
		return 0
	}
	return best.NPCID
}

// feed feeds the stay's hours since its last feed, and its monster deaths, to
// the spot table at now: when feedEvery of them are due, when force is set (a
// death, a pause, the stay's end) or when the bot has joined a party (the hours
// before were solo, and the stay feeds nothing more). Nothing for a stay that
// was in a party, nor for an earning spot's: a bot under a death penalty farms
// there by a looser survival bound (earnMargin), which would raise the rates of
// the healthy bots' band.
func (o *Outcome) feed(now time.Time, force bool) {
	t, st := o.cfg.SpotTable, &o.stay
	if t == nil || !st.open || st.grouped || st.rec.Earning {
		return
	}
	if o.w.Party.In() {
		st.grouped, st.deaths, force = true, 0, true
	}
	hours := st.exposure(now) - st.fedMin
	if !force && hours < feedEvery.Minutes() || hours <= 0 && st.deaths == 0 {
		return
	}
	hours = max(hours, 0)
	s := &o.w.Self
	t.Feed(st.idx, s.Level, o.p.Role, hours/60, float64(st.deaths), now)
	st.fedMin += hours
	st.deaths = 0
}
