package pvp

import (
	"maps"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The bot's duel (docs/pvp/server-duels.md, docs/pvp/wire.md "World model
// (X4)"): the state the duel's packets and system messages move along. The
// duel's rule (answering a challenge, the fight of a started duel) is the duels
// feature's, which reads this state; the fight rule's rule 1 is in fight.go.

// Duel timing (docs/pvp/server-duels.md): a challenge stays open
// duelAskOpen; a duel counts down 5 s (a party duel 35 s, duel/state.go) and
// ends 2 minutes after it begins, its countdown included (duel/duel.go Begin,
// endsAt), so one still open past duelLimit from its countdown lost its
// ExDuelEnd; the end messages come with ExDuelEnd in one step (network/duel.go
// endDuel), so a duel over for duelOverLimit lost it too.
const (
	duelAskOpen   = 15 * time.Second
	duelLimit     = 5*time.Second + 2*time.Minute + 30*time.Second
	duelOverLimit = 5 * time.Second
)

// msgResisted is system message 139: the target resisted the bot's effect.
const msgResisted = 139

// Duel is the bot's duel at now, a copy: the zero Duel for a feature that is
// off. A duel dropped as stale (a challenge unanswered for duelAskOpen, a duel
// past duelLimit or over for duelOverLimit) is gone.
func (p *Pvp) Duel(now time.Time) Duel {
	if p == nil {
		return Duel{}
	}
	d := *p.live(now)
	d.Foes = maps.Clone(d.Foes)
	return d
}

// DuelRef is the live duel record at now, which the duels feature writes (the
// foes, the bot's defeat, the foe it picked); nil for a feature that is off.
func (p *Pvp) DuelRef(now time.Time) *Duel {
	if p == nil {
		return nil
	}
	return p.live(now)
}

// Asked is the duel challenge open for an answer: when it came, when the PvP
// reaction to it is due and whether it is a party duel's. The zero time is no
// challenge. Off: none.
func (p *Pvp) Asked() (at, due time.Time, party bool) {
	if p == nil {
		return time.Time{}, time.Time{}, false
	}
	return p.asked.at, p.asked.due, p.asked.party
}

func (p *Pvp) live(now time.Time) *Duel {
	d := &p.duel
	age := now.Sub(d.Since)
	if d.Phase == DuelAsked && age > duelAskOpen || d.Phase == DuelOver && age > duelOverLimit ||
		d.Phase >= DuelCountdown && age > duelLimit {
		*d = Duel{Result: d.Result}
	}
	return d
}

// InDuel reports whether the bot is in a duel at now, from the countdown to
// its end. Off: no.
func (p *Pvp) InDuel(now time.Time) bool { return p != nil && p.live(now).Phase >= DuelCountdown }

// DuelFoe is the duel opponent the bot may attack at now, 0 outside the
// fight: only while fighting, from FightFrom, is the opponent attackable
// without force (duel/state.go SameActive). In a party duel it is the foe the
// duels feature picked while that one stays live. Off: 0.
func (p *Pvp) DuelFoe(now time.Time) int32 {
	if p == nil {
		return 0
	}
	d := p.live(now)
	if d.Phase != DuelFighting || now.Before(d.FightFrom) || d.Party && !p.partyDuelLive(d.Opponent, now) {
		return 0
	}
	return d.Opponent
}

// DuelFoeOf reports whether id is on the other side of the bot's duel at now,
// from the countdown to its end: the opponent, or in a party duel any foe a
// duel window named, defeated or not. Off: no.
func (p *Pvp) DuelFoeOf(id int32, now time.Time) bool {
	if p == nil || id == 0 || !p.InDuel(now) {
		return false
	}
	_, foe := p.duel.Foes[id]
	return foe || id == p.DuelOpponent(now)
}

// DuelOpponent is the object id of the bot's duel opponent at now, by its duel
// window or else by its name; 0 outside a duel or out of sight. Off: 0.
func (p *Pvp) DuelOpponent(now time.Time) int32 {
	if p == nil {
		return 0
	}
	d := p.live(now)
	if d.Phase < DuelCountdown {
		return 0
	}
	if d.Opponent != 0 {
		return d.Opponent
	}
	return p.playerNamed(d.Name)
}

// playerNamed is the object id of the player in sight called name, 0 for none.
func (p *Pvp) playerNamed(name string) int32 {
	if name == "" {
		return 0
	}
	for id, o := range p.w.Objects {
		if o.Kind == botclient.KindPlayer && o.Name == name {
			return id
		}
	}
	return 0
}

// over ends the fighting of a duel that is on: nobody is fought until its
// ExDuelEnd.
func (d *Duel) over(now time.Time) {
	if d.Phase >= DuelCountdown {
		d.Phase, d.Since = DuelOver, now
	}
}

// duelAsked keeps a challenge ExDuelAskStart brings at now and reports when
// the PvP reaction to it is due.
func (p *Pvp) duelAsked(e botclient.ExDuelAskStart, now time.Time) time.Time {
	due := p.react(now)
	p.asked = duelAsk{at: now, due: due, party: e.Party}
	if d := p.live(now); d.Phase == DuelIdle {
		*d = Duel{Phase: DuelAsked, Name: e.Requester, Since: now, Result: d.Result, Party: e.Party}
	}
	return due
}

// duelMessage moves the duel along a system message: the countdown from an
// acceptance, the result, the end of a challenge refused, and the damage the
// bot dealt its target (35).
func (p *Pvp) duelMessage(e botclient.SystemMessage, now time.Time) time.Time {
	d := p.live(now)
	switch e.ID {
	case botclient.MsgYouDidS1Dmg:
		p.dealt(e.Number)
		return time.Time{}
	case msgResisted:
		if p.hooks.RootResisted != nil {
			p.hooks.RootResisted()
		}
		p.resisted()
		return time.Time{}
	case botclient.MsgS1AcceptedYourDuel, botclient.MsgYouAcceptedS1Duel:
		*d = Duel{Phase: DuelCountdown, Name: e.Text[0], Since: now}
	case botclient.MsgS1AcceptedYourPartyDuel, botclient.MsgYouAcceptedS1PartyDuel:
		*d = Duel{Phase: DuelCountdown, Name: e.Text[0], Since: now, Party: true, Result: d.Result}
	case botclient.MsgTransportedToDuelSite:
		// A member's first word of its party's duel: only the leaders see the
		// challenge and the acceptance (network/duel.go beginDuel).
		if d.Phase < DuelCountdown {
			*d = Duel{Phase: DuelCountdown, Since: now, Party: true, Result: d.Result}
		}
	case botclient.MsgS1WonTheDuel, botclient.MsgS1PartyWonTheDuel:
		d.Result = DuelLost
		if e.Text[0] == p.w.Self.Name || e.ID == botclient.MsgS1PartyWonTheDuel && view.PartyMateNamed(p.w, e.Text[0]) {
			d.Result = DuelWon
		}
		p.duelDecided(d.Result)
		d.over(now)
	case botclient.MsgDuelEndedInTie:
		d.Result = DuelTie
		p.duelDecided(d.Result)
		d.over(now)
	case botclient.MsgOtherPartyIsFrozen:
		// In a party duel the frozen one is the defeated player the bot last
		// clicked, its side still fighting: the server answers a click on any
		// frozen duellist so, a mate of its own side too (network/duel.go
		// refuseFrozenDuellist).
		if d.Party && d.Phase >= DuelCountdown {
			if id := p.guardClicked(); id != 0 && id == d.Opponent {
				if _, ok := d.Foes[id]; ok {
					d.Foes[id] = true
				}
				d.Opponent = 0
			}
			return p.react(now)
		}
		d.over(now)
	case botclient.MsgS1WithdrewS2Won, botclient.MsgS1PartyWithdrewS2Won:
		d.over(now)
	case botclient.MsgEnteredCombatZone, botclient.MsgLeftCombatZone:
		// In a match they are the stadium's (olympiad_match.go
		// stadiumCombatNotice), not a siege's.
		if !p.inOlympiad(now) && p.hooks.CombatZone != nil {
			p.hooks.CombatZone(e.ID == botclient.MsgEnteredCombatZone, now)
		}
		return time.Time{}
	case botclient.MsgUnableToRequestDuel:
		if p.hooks.UnableToDuel != nil {
			p.hooks.UnableToDuel(now)
		}
		return p.unasked(d, now, false)
	case botclient.MsgS1DeclinedYourDuel, botclient.MsgS1IsBusyTryLater, botclient.MsgNoOpponentForDuel,
		botclient.MsgOpposingPartyDeclined, botclient.MsgChallengedNotInParty, botclient.MsgOpposingPartyUnableToDuel:
		return p.unasked(d, now, true)
	default:
		if e.ID >= botclient.MsgS1CannotDuelPrivateStore && e.ID <= botclient.MsgS1CannotReceiveDuelTooFar {
			return p.unasked(d, now, true)
		}
		return time.Time{}
	}
	return p.react(now)
}

func (p *Pvp) duelDecided(r DuelResult) {
	if p.hooks.DuelDecided != nil {
		p.hooks.DuelDecided(r)
	}
}

func (p *Pvp) guardClicked() int32 {
	if p.hooks.GuardClicked == nil {
		return 0
	}
	return p.hooks.GuardClicked()
}

// unasked drops a challenge refused or declined at now, and reports when the
// PvP reaction to it is due: zero with no challenge open, as 153 also answers
// other requests. A decline or refusal (held) of the bot's own challenge holds
// its own challenges of that player declineHold, and every bot's of the
// process with Challenges set.
func (p *Pvp) unasked(d *Duel, now time.Time, held bool) time.Time {
	if d.Phase != DuelAsked {
		return time.Time{}
	}
	if held && d.Challenged {
		if p.hooks.DuelRefused != nil {
			p.hooks.DuelRefused(d.Name, now)
		}
		p.cfg.Challenges.Hold(d.Name, now)
	}
	*d = Duel{Result: d.Result}
	return p.react(now)
}

// duelWindow keeps the duel opponent's vitals from its ExDuelUpdateUserInfo;
// the first one of a started duel names the opponent and starts the fight (a
// fresh layer record of it) at the PvP reaction delay. In a party duel every
// window names a foe, and one at 1 HP a defeated one; the foe the bot fights
// is picked as it fights (by the duels feature).
func (p *Pvp) duelWindow(e botclient.ExDuelUpdateUserInfo, now time.Time) time.Time {
	r := p.opponents[e.ObjectID]
	if r != nil {
		r.HP, r.MaxHP, r.CP, r.MaxCP, r.SeenAt = e.HP, e.MaxHP, e.CP, e.MaxCP, now
	}
	d := p.live(now)
	if d.Party && d.Phase >= DuelCountdown && d.Phase < DuelOver && e.ObjectID != p.w.Self.ObjectID {
		if d.Foes == nil {
			d.Foes = make(map[int32]bool)
		}
		// The latest window decides: its HP is truncated, so a live foe at
		// 1.x HP shows 1 until its next one.
		d.Foes[e.ObjectID] = d.Phase == DuelFighting && e.MaxHP > 0 && e.HP <= 1
	}
	// The server also sends the window in the countdown, on every CP or HP
	// gauge change (network/duel.go sendDuelVitals): only a started duel
	// fights, and ExDuelStart always comes before its first window.
	if d.Phase != DuelStarted || e.ObjectID == p.w.Self.ObjectID {
		return time.Time{}
	}
	if d.Party {
		d.Phase, d.FightFrom = DuelFighting, p.react(now)
		return d.FightFrom
	}
	d.Phase, d.Name, d.Opponent = DuelFighting, e.Name, e.ObjectID
	if r != nil {
		// A new fight: the resists and landings of an earlier one with this
		// player do not count (docs/pvp/layer.md "PvP order").
		r.fight = layerFight{}
	}
	d.FightFrom = p.react(now)
	return d.FightFrom
}

// dealt takes damage the bot dealt off its target's record: CP first, then HP,
// as the server takes a playable's damage (character_stats.go).
func (p *Pvp) dealt(damage int32) {
	r := p.opponents[p.w.Target]
	if r == nil || damage <= 0 {
		return
	}
	cp := min(r.CP, damage)
	r.CP -= cp
	r.HP = max(r.HP-(damage-cp), 0)
}
