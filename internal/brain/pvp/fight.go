package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Fight reports whether the bot may fight o (object id) at now by MayFight's
// rules (docs/pvp/targets.md): combat's Hooks.Fight. It records the rule that
// matched in the player's opponent record (Kind). Off: no.
func (p *Pvp) Fight(id int32, o *botclient.Object, now time.Time) bool {
	return p != nil && p.Kind(id, o, now) != FightNone
}

// Kind is the rule that lets the bot fight o (object id) at now, FightNone
// when none does (docs/pvp/targets.md "MayFight"). A player's record keeps
// the kind, or FightUnfought for an attacker refused: the fight counter reads
// it. Off: none.
func (p *Pvp) Kind(id int32, o *botclient.Object, now time.Time) FightKind {
	if p == nil {
		return FightNone
	}
	k := p.rule(id, o, now)
	if r := p.opponents[id]; r != nil && o.Kind == botclient.KindPlayer {
		switch {
		case k != FightNone:
			r.Kind = k
		case p.w.Attacking(id, now):
			r.Kind = FightUnfought
		}
	}
	return k
}

// SightedFoe reports whether the bot may fight player id at now by MayFight's
// rules, without recording the rule on its opponent record: seeing it is not
// fighting it. Off: no.
func (p *Pvp) SightedFoe(id int32, now time.Time) bool {
	if p == nil {
		return false
	}
	o := p.w.Object(id)
	return o != nil && o.Kind == botclient.KindPlayer && !o.Dead && p.rule(id, o, now) != FightNone && !p.combat.Blacklisted(id, now)
}

// rule applies MayFight's rules to o at now.
func (p *Pvp) rule(id int32, o *botclient.Object, now time.Time) FightKind {
	// Rule 0: in an Olympiad match only the drawn opponent, any class, a bot
	// too, and only while fighting (docs/pvp/olympiad.md).
	if p.inOlympiad(now) {
		if o.Kind == botclient.KindPlayer && id == p.olympiadFoe(now) && id != 0 {
			return FightOlympiad
		}
		return FightNone
	}
	// Rule 1: from the countdown to the end only the duel opponent, and only
	// while fighting, even a clan mate or a party member.
	if p.InDuel(now) {
		if o.Kind == botclient.KindPlayer && (id == p.DuelFoe(now) || p.partyDuelLive(id, now)) {
			return FightDuel
		}
		return FightNone
	}
	if o.Kind == botclient.KindNPC {
		if o.Summon {
			if p.maySummon(id, o, now) {
				return FightNPC
			}
			return FightNone
		}
		if o.Attackable {
			return FightNPC
		}
		return FightNone
	}
	// Rule 2: never a party member or a command channel mate, in an arena too
	// (character_social.go SocialWithoutForce).
	if o.Kind != botclient.KindPlayer || view.PartyMate(p.w, id) || p.w.Channel.Mate(id) {
		return FightNone
	}
	// Rule 3: in the bot's arena anyone else, clan mates, allies and bots
	// included (D38; character_social.go SocialWithoutForce).
	if p.SameArena(id, now) {
		return FightArena
	}
	// Rule 4.
	if p.clanMate(id) {
		return FightNone
	}
	attacking := p.w.Attacking(id, now)
	// Rule 5: a bot only once it hit the bot first (D38).
	if p.markers.Marks(o.Name) && !attacking {
		return FightNone
	}
	// Rule 3b: in the running battlefield the bot stands in
	// (docs/pvp/siege.md), never one of the bot's side or showing Ally; one
	// hitting it, no flag being possible there; and taking part, the other
	// side's players inside it by arenaEdge.
	if p.sameField(id, now) && !p.siegeAlly(id) {
		if attacking {
			return FightBack
		}
		if p.siegeFoe(id, now) {
			return FightSiege
		}
	}
	// Rule 6.
	if p.p.PvP.FightFlagged && botclient.Flagged(o) {
		if attacking {
			return FightBack
		}
		return FightFlagged
	}
	// Rule 6b: a mutual-war enemy (docs/pvp/war.md, D40), attacked by force.
	if p.p.PvP.FightWar && p.AtWar(id) {
		if attacking {
			return FightBack
		}
		return FightWar
	}
	// Rule 7: PK mode (docs/pvp/karma.md): its victim, or a clean attacker of
	// a karma bot with the limits passing.
	if p.p.PvP.ForceAttack && (p.pkVictim(id, now) ||
		clean(o) && attacking && p.w.Self.Karma > 0 && p.pkAllowed(now)) {
		return FightPK
	}
	return FightNone
}

// friend reports whether player id is the bot's party member or command
// channel mate (rule 2), or its clan mate or ally (rule 4).
func (p *Pvp) friend(id int32) bool {
	return view.PartyMate(p.w, id) || p.w.Channel.Mate(id) || p.clanMate(id)
}

// clanMate reports whether player id is the bot's clan mate or ally by its
// record: an equal non-zero clan or alliance id.
func (p *Pvp) clanMate(id int32) bool {
	r := p.opponents[id]
	return r != nil && (r.ClanID != 0 && r.ClanID == p.w.Clan.ID || r.AllyID != 0 && r.AllyID == p.w.Self.AllyID)
}

// maySummon reports whether the bot may fight summon id itself at now
// (docs/pvp/targets.md "Summons and pets"): only with its owner out of sight
// or refused, or when killing it first pays off (summonPays), never a party
// member's, clan mate's or ally's, and only while the summon's own flag or
// karma (its owner's, refreshed by RelationChanged) lets the bot attack it
// without force, whatever its NPCInfo's attackable flag said, or in its arena
// while its owner is seen inside it by arenaEdge (the server credits the
// summon's death by its owner's zone). A flag of 2 is the flag guard's.
func (p *Pvp) maySummon(id int32, o *botclient.Object, now time.Time) bool {
	name := p.owners[id]
	if name != "" && view.PartyMateNamed(p.w, name) {
		return false
	}
	if owner := p.playerNamed(name); owner != 0 {
		if p.friend(owner) {
			return false
		}
		if oo := p.w.Object(owner); !oo.Dead && p.rule(owner, oo, now) != FightNone && !p.summonPays(id, owner, now) {
			return false
		}
	}
	if own := p.arenaAt(p.w.Self.Position(now)); own.Arena != 0 {
		oo := p.w.Object(p.playerNamed(name))
		if oo == nil {
			return false
		}
		at := p.arenaAt(oo.Position(now))
		return at.Arena == own.Arena && at.Edge > arenaEdge
	}
	return p.p.PvP.FightFlagged && (o.Karma > 0 || o.PvPFlag != 0)
}

// SummonOwner is the object id of summon id's owner when in sight and fightable
// at now: the one fought in the summon's stead. Off: 0.
func (p *Pvp) SummonOwner(id int32, now time.Time) int32 {
	if p == nil {
		return 0
	}
	o := p.w.Object(id)
	if o == nil || !o.Summon {
		return 0
	}
	owner := p.playerNamed(p.owners[id])
	if owner == 0 || !p.combat.MayFight(owner, now) {
		return 0
	}
	return owner
}

// OwnerName is the name of summon id's owner as its NPCInfo titled it, "" for
// a creature that is no summon in sight. Off: "".
func (p *Pvp) OwnerName(id int32) string {
	if p == nil {
		return ""
	}
	return p.owners[id]
}

// Owners are the owners' names of the summons in sight by the summons' object
// ids: the caller must not change it. Off: none.
func (p *Pvp) Owners() map[int32]string {
	if p == nil {
		return nil
	}
	return p.owners
}

// StandIn is whom attacker id is fought as at now (docs/pvp/targets.md
// "Summons and pets"): an owner's summon worth killing first stands in for
// its owner (the guards' FirstSummon), a summon's owner in sight that the bot
// may fight stands in for the summon otherwise, and anyone else is itself:
// combat's Hooks.StandIn. Off: id.
func (p *Pvp) StandIn(id int32, now time.Time) int32 {
	if p == nil {
		return id
	}
	if s := p.firstSummon(id, now); s != 0 {
		return s
	}
	if owner := p.SummonOwner(id, now); owner != 0 && !p.combat.MayFight(id, now) {
		return owner
	}
	return id
}

// SupportAllowed reports whether the bot may heal or buff player o (object id)
// at now (docs/pvp/guards.md "Duel support"): in its duel never the opponent
// and never a flagged or karma player, SupportFlagged counting as off (a flag
// cancels the duel), and in a fighting party duel no member of its own side
// defeated at 1 HP by the party window (the server refuses a click on a frozen
// duellist, network/duel.go refuseFrozenDuellist); in a PvP zone everyone, as
// nothing flags it there (character_pvpflag.go skillTargetFlagsPvP); else the
// policy's MaySupport: combat's Hooks.SupportAllowed. Off: only a player with no
// flag and no karma, for a nil Pvp has no persona to ask (it fails closed: a
// caller with pvp off asks the persona's PvPPolicy.MaySupport itself).
func (p *Pvp) SupportAllowed(id int32, o *botclient.Object, now time.Time) bool {
	if p == nil {
		return o != nil && clean(o)
	}
	if p.InDuel(now) {
		if d := p.live(now); d.Party && d.Phase == DuelFighting {
			if m, ok := p.w.Party.Members[id]; ok && m.MaxHP > 0 && m.HP <= 1 {
				return false
			}
		}
		return !p.DuelFoeOf(id, now) && clean(o)
	}
	if p.InArena(now) {
		return true
	}
	return p.p.PvP.MaySupport(o)
}

// clean reports whether o has neither a PvP flag nor karma.
func clean(o *botclient.Object) bool { return o.PvPFlag == 0 && o.Karma == 0 }

// guarded reports whether o is a player or summon the guards watch.
func guarded(o *botclient.Object) bool {
	return o != nil && (o.Kind == botclient.KindPlayer || o.Summon)
}
