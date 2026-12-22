package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// The PvP counters and the panel's PvP view (docs/pvp/modes.md "Panel and
// metrics (X12)"). The brain goroutine keeps them; they change nothing the bot
// sends.

// label is the result's metric label: won, lost, tie, "" for none.
func (r DuelResult) label() string {
	switch r {
	case DuelWon:
		return "won"
	case DuelLost:
		return "lost"
	case DuelTie:
		return "tie"
	}
	return ""
}

// ofDuel is the panel's result of r (botclient.DuelResult).
func ofDuel(r DuelResult) botclient.DuelResult {
	switch r {
	case DuelWon:
		return botclient.DuelWon
	case DuelLost:
		return botclient.DuelLost
	case DuelTie:
		return botclient.DuelTie
	}
	return botclient.DuelNoResult
}

// Status is the panel's PvP view of the bot: the modes its persona plays, its PvP
// and PK kill counts as the server last sent them, its duels this run and its
// last duel's result: the status feature's Hooks.PvP. Off: nil.
func (p *Pvp) Status() *botclient.PvPStatus {
	if p == nil {
		return nil
	}
	s := &p.w.Self
	v := &botclient.PvPStatus{Modes: p.p.PvP, PvPKills: s.PvPKills, PKKills: s.PKKills, LastDuel: ofDuel(p.duel.Result)}
	if p.duels != nil {
		v.Duels = p.duels()
	}
	return v
}

// FightSent counts the bot's first attack on a player, a damage cast under way at
// now, by its record's kind (bot_pvp_fights_total): the sent hook "fightSent",
// after "guardSent" (whose castDamage it reads). A record counts once per fight:
// a new duel with the same player counts again (duelWindow clears the record's
// fight). Off: nothing.
func (p *Pvp) FightSent(a Action, now time.Time) {
	if p == nil || a.Kind() != botclient.ActAttack && (a.Kind() != botclient.ActCast || !p.guard.castDamage) {
		return
	}
	r := p.opponents[a.Object()]
	o := p.w.Object(a.Object())
	if r == nil || r.fight.kind != FightNone || o == nil || o.Kind != botclient.KindPlayer {
		return
	}
	k := p.Kind(a.Object(), o, now)
	if k < FightDuel || k == FightUnfought {
		return
	}
	r.fight.kind = k
	p.metrics.PvPFight(k.String())
}

// deathCounted counts the bot's death to the player called killer, or to its
// summon, by the killer's kind (bot_pvp_deaths_total): the kind of the fight the
// bot started on it, else its record's kind. A hunted flagged player or a PK
// victim fighting back stays flagged or pk, though rule 6 now calls it fight
// back. A killer out of sight, one whose record holds no kind, or one whose kind
// is a past duel's counts as unfought: the bot did not fight it under any rule.
func (p *Pvp) deathCounted(killer string) {
	if killer == "" {
		return
	}
	k := FightUnfought
	if r := p.opponents[p.playerNamed(killer)]; r != nil {
		switch {
		case r.fight.kind > FightDuel:
			k = r.fight.kind
		case r.Kind > FightDuel:
			k = r.Kind
		}
	}
	p.metrics.PvPDeath(k.String())
}

// duelCounted counts the result of the bot's duel (bot_duels_total) and keeps it
// in the run's tally: Hooks.DuelDecided.
func (p *Pvp) duelCounted(r DuelResult) {
	p.metrics.Duel(r.label())
	if p.duels == nil || p.setDuels == nil {
		return
	}
	t := p.duels()
	switch r {
	case DuelWon:
		t.Won++
	case DuelLost:
		t.Lost++
	case DuelTie:
		t.Tie++
	}
	p.setDuels(t)
}

// InterruptSent counts an interrupt cast sent on opponent a.Object()
// (bot_pvp_interrupts_total cast) and waits for its outcome until the landing
// time of the cast it answers: the sent hook "interruptSent" on a cast. Off:
// nothing.
func (p *Pvp) InterruptSent(a Action, _ time.Time) {
	if p == nil || a.Kind() != botclient.ActCast || !a.Interrupts() {
		return
	}
	p.metrics.PvPInterrupt(botmetrics.InterruptCast)
	if r := p.opponents[a.Object()]; r != nil {
		r.fight.interrupting = r.LastCast.Lands
	}
}

// interruptEnded counts the outcome of r's interrupt waiting at now, on r's
// MagicSkillCanceled: landed before the landing time, too late after:
// Hooks.InterruptEnded.
func (p *Pvp) interruptEnded(r *Opponent, now time.Time) {
	if r.fight.interrupting.IsZero() {
		return
	}
	res := botmetrics.InterruptLanded
	if !now.Before(r.fight.interrupting) {
		res = botmetrics.InterruptTooLate
	}
	r.fight.interrupting = time.Time{}
	p.metrics.PvPInterrupt(res)
}

// InterruptsDue counts as too late every interrupt whose landing time passed by
// now with no cancel: the call at the top of a wake. An opponent gone from sight
// before it counts neither outcome. Off: nothing.
func (p *Pvp) InterruptsDue(now time.Time) {
	if p == nil {
		return
	}
	for _, r := range p.opponents {
		if t := r.fight.interrupting; !t.IsZero() && !now.Before(t) {
			r.fight.interrupting = time.Time{}
			p.metrics.PvPInterrupt(botmetrics.InterruptTooLate)
		}
	}
}
