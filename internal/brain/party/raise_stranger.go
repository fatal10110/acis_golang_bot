package party

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The raise of a stranger, a dead player in no party of the bot's (#1604,
// docs/parties/members.md, "Events"). A dead player may decline an offer, which
// the server tells the raiser nothing of (network/dlganswer.go), or be away,
// which leaves it open (1513 to every later raise), so the bot's own count of
// its raises at a corpse is what bounds them.
const (
	// strangerCasts and strangerReads are how many raises a bot sends at one
	// stranger's corpse: by its own skill, and by a scroll, which costs adena.
	strangerCasts = 2
	strangerReads = 1
	// scrollsKept is how many resurrection scrolls a bot keeps for its party: it
	// reads one on a stranger only while it carries more.
	scrollsKept int32 = 1
	// foughtFor is how long after a blow between the party and a player the bot
	// takes that player for one it fights.
	foughtFor = 10 * time.Minute
)

// FoughtHit remembers, at now, a player who traded a blow or a skill (skill, 0
// for an attack) with the bot or a member of its party, or whose summon did:
// attacker on target (the handler "mateHit" of Attack and MagicSkillUse). Such
// a player is never raised as a stranger (strangers). A raise is no blow. Off:
// nothing.
func (p *Party) FoughtHit(attacker, target, skill int32, now time.Time) {
	p.noteFight(attacker, target, skill, now)
	if !p.fights() || isRaise(skill) {
		return
	}
	ours := func(id int32) bool { return id == p.w.Self.ObjectID || view.PartyMate(p.w, id) }
	var other int32
	switch {
	case ours(attacker) && !ours(target):
		other = target
	case ours(target) && !ours(attacker):
		other = attacker
	default:
		return
	}
	o := p.w.Object(other)
	if o != nil && o.Summon {
		name := p.pvp.OwnerName(other)
		o = nil
		for id, owner := range p.w.Objects {
			if owner.Kind == botclient.KindPlayer && name != "" && owner.Name == name {
				other, o = id, owner
				break
			}
		}
	}
	if o == nil || o.Kind != botclient.KindPlayer {
		return
	}
	r := &p.follow.raise
	if r.fought == nil {
		r.fought = make(map[int32]time.Time)
	}
	maps.DeleteFunc(r.fought, func(_ int32, t time.Time) bool { return !now.Before(t) })
	r.fought[other] = now.Add(foughtFor)
}

// strangerMarks forgets what the bot holds against a player seen alive, and
// marks a corpse seen with a PvP flag or karma: a flag that lapses while its
// owner lies dead does not make the corpse one to raise, so a foe the party
// killed stays dead to it.
func (p *Party) strangerMarks() {
	r := &p.follow.raise
	for id, o := range p.w.Objects {
		switch {
		case !o.Dead:
			delete(r.tries, id)
			delete(r.flagged, id)
		case o.PvPFlag != 0 || o.Karma != 0:
			if r.flagged == nil {
				r.flagged = make(map[int32]bool)
			}
			r.flagged[id] = true
		}
	}
}

// strangerCorpse reports whether id is a dead player in sight who is no member
// of the bot's party.
func (p *Party) strangerCorpse(id int32) bool {
	o := p.w.Object(id)
	_, member := p.w.Party.Members[id]
	return o != nil && o.Kind == botclient.KindPlayer && o.Dead && !member
}

// strangerWalking reports whether the bot is still on the server's walk to a
// stranger's corpse for the raise it asked last. The server sends no
// MagicSkillUse for a raise out of cast range until it walked the bot there
// (magic_skill.go walkToCastTarget), which from BystanderReach away outlasts
// the cast timeout; the turn is held meanwhile (Raise), so nothing replaces the
// parked cast and no second try is spent. The walk is over with the
// MagicSkillUse, the server's answer to the raise (RaiseProposed) or another
// cast, in combat or with an attacker, a cast timeout past its modeled end, and
// at the latest a cast timeout past the time the reach takes at the bot's pace. A
// member of the bot's party that dies ends the hold too (Raise).
func (p *Party) strangerWalking(now time.Time) bool {
	s := &p.w.Self
	skill, object, at := p.follow.d.Combat.LastCast()
	if at.IsZero() || !isRaise(skill) || !p.strangerCorpse(object) || p.follow.raise.cut[object] {
		return false
	}
	if s.InCombat || !view.SafeToEscape(p.w, now) {
		return false
	}
	speed := s.WalkSpeed
	if s.Running {
		speed = s.RunSpeed
	}
	if speed <= 0 {
		return false
	}
	run := time.Duration(p.p.Recover.BystanderReach) * time.Second / time.Duration(speed)
	return now.Before(s.Arrival().Add(combat.CastTimeout)) && now.Sub(at) < run+combat.CastTimeout
}

// strangers are the corpses of strangers the bot may raise at now, the nearest
// first. None while the bot is in combat or in a duel, in a combat zone (an
// arena, a siege, the Olympiad), or where raiseWalkBar bars a walk: a member's
// gatekeeper trip after its leader, a town errand of a member of a player's
// party, low HP or an attacker (a solo bot or a leader on its own trip does
// raise a stranger on its way). A corpse is one within Recover.BystanderReach, so a raise
// never takes the bot farther, of a player with no PvP flag and no karma, now
// or when it was seen dead: such a player every PvP policy lets the bot
// support, and a raise of any other would flag it (server
// character_pvpflag.go, skillTargetFlagsPvP). Neither the bot nor its party
// fights it (foe), and it is not one the bot leaves alone (RaiseProposed), has
// raised its bound of times, or that lies beside a deadly monster.
func (p *Party) strangers(now time.Time) []int32 {
	s := &p.w.Self
	reach := int64(p.p.Recover.BystanderReach)
	if reach <= 0 || s.InCombat || p.death.InCombatZone() || p.pvp.InDuel(now) || p.raiseWalkBar(now) != "" {
		return nil
	}
	bound := strangerReads
	if p.knowsRaise() {
		bound = strangerCasts
	}
	r := &p.follow.raise
	from := s.Position(now)
	type corpse struct {
		id   int32
		dist int64
	}
	var found []corpse
	for id, o := range p.w.Objects {
		if !p.strangerCorpse(id) || r.flagged[id] {
			continue
		}
		at := o.Position(now)
		d := horizontal2(from, at)
		if d > reach*reach || now.Before(r.held[id]) || r.tries[id] >= bound || p.foe(id, now) || p.deadlyAt(at, now) {
			continue
		}
		found = append(found, corpse{id, d})
	}
	slices.SortFunc(found, func(a, b corpse) int { return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.id, b.id)) })
	ids := make([]int32, len(found))
	for i, c := range found {
		ids[i] = c.id
	}
	return ids
}

// foe reports whether the bot or its party fights player id at now: blows were
// traded (FoughtHit), a war enemy, or one the PvP rules let the bot fight while
// it has been in sight.
func (p *Party) foe(id int32, now time.Time) bool {
	if now.Before(p.follow.raise.fought[id]) || p.pvp.AtWar(id) {
		return true
	}
	o := p.pvp.Opponent(id)
	return o != nil && o.Kind != pvp.FightNone
}

// strangerMeans is how the bot raises a stranger at now: as it raises a member
// (raiseMeans), but by a scroll only with one more than scrollsKept carried, and
// only by the Scroll of Resurrection it buys: the Blessed one, looted, is its
// party's.
func (p *Party) strangerMeans(now time.Time) (skill int32, scroll botclient.Item) {
	if p.knowsRaise() {
		return p.raiseMeans(now)
	}
	it, ok := p.w.Inventory.ByTemplate(scrollResurrection)
	if !ok || !p.sparesScroll() || now.Before(p.w.SkillReadyAt()[skillScrollResurrection]) {
		return 0, botclient.Item{}
	}
	return skillScrollResurrection, it
}

// sparesScroll reports whether the bot carries a Scroll of Resurrection it may
// read on a stranger: more than scrollsKept scrolls, either kind.
func (p *Party) sparesScroll() bool {
	plain := view.Carried(p.w, scrollResurrection)
	return plain > 0 && plain+view.Carried(p.w, scrollBlessedResurrection) > scrollsKept
}

// raiseStranger raises the nearest corpse of strangers, claimed (RaiseClaims)
// so one bot of the process raises it, by the server's own walk into cast range:
// a corpse the bot would have to walk round to (raiseNeedsWalk) is left, as a
// route to it may run far. One cast at a time, then the skill's reuse, and no
// more than the bound a corpse.
func (p *Party) raiseStranger(now time.Time) (Action, bool) {
	s := &p.w.Self
	ids := p.strangers(now)
	if len(ids) == 0 || s.Casting(now) || p.follow.d.Combat.CastPending(now) {
		return Action{}, false
	}
	skill, scroll := p.strangerMeans(now)
	if skill == 0 {
		reason := "last_scroll"
		if p.knowsRaise() || p.sparesScroll() {
			reason = p.noRaiseReason()
		}
		p.raiseWhy(ids, reason, now)
		return Action{}, false
	}
	waits := false
	for _, id := range ids {
		if p.packHold(id, 0, strangerPackWait, now) {
			waits = true
			continue
		}
		if p.raiseNeedsWalk(id, skill, now) {
			p.raiseWhy([]int32{id}, "blocked", now)
			continue
		}
		if !p.cfg.Raises.Claim(id, s.ObjectID, now) {
			p.raiseWhy([]int32{id}, "claimed", now)
			continue
		}
		p.raiseWhy([]int32{id}, "raising", now)
		return p.raiseCast(id, skill, scroll, now), true
	}
	return Action{}, waits && !p.death.MustLeave(now)
}
