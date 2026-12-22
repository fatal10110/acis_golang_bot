package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Keep keeps the PvP world model with ev, received at now after the World
// applied it, and reports when the PvP reaction to it is due: zero for an
// event the PvP reaction does not cover, else the earliest of its own time and
// each wake source's (AddWake). It is the handler of the template's slot "pvp"
// (docs/new-brain.md section 4). Off: zero.
func (p *Pvp) Keep(ev botclient.Event, now time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	if p.hooks.Event != nil {
		p.hooks.Event(ev, now)
	}
	at := p.keep(ev, now)
	for _, wake := range p.wakes {
		if w := wake(ev, now); !w.IsZero() && (at.IsZero() || w.Before(at)) {
			at = w
		}
	}
	return at
}

// keep keeps the world model with ev and reports when its own reaction is
// due.
func (p *Pvp) keep(ev botclient.Event, now time.Time) time.Time {
	self := p.w.Self.ObjectID
	if p.w.Clan.ID != p.clan {
		// The bot joined, left or changed its clan (UserInfo, JoinPledge,
		// PledgeShowMemberListAll or DeleteAll): its wars are not the marks'
		// (docs/pvp/war.md "Staleness").
		p.clan = p.w.Clan.ID
		p.warClear()
	}
	switch e := ev.(type) {
	case botclient.CharInfo:
		p.radii[e.ObjectID] = e.CollisionRadius
		if p.charInfo(e, now) {
			return p.react(now)
		}
	case botclient.NPCInfo:
		p.radii[e.ObjectID] = e.CollisionRadius
		if e.Summon {
			p.owners[e.ObjectID] = e.Title
		} else {
			delete(p.owners, e.ObjectID)
			delete(p.petHeals, e.ObjectID)
			if p.hooks.ForgetPet != nil {
				p.hooks.ForgetPet(e.ObjectID)
			}
		}
	case botclient.RelationChanged:
		if r := p.opponents[e.ObjectID]; r != nil {
			r.blink(uint8(e.PvPFlag), now)
			r.Relation, r.War, r.WarClan = e.Relation, e.MutualWar(), r.ClanID
		}
	case botclient.StatusUpdate:
		if r := p.opponents[e.ObjectID]; r != nil {
			if e.Set&botclient.StatusHP != 0 {
				r.HP, r.SeenAt = e.HP, now
			}
			if e.Set&botclient.StatusMaxHP != 0 {
				r.MaxHP = e.MaxHP
			}
		}
	case botclient.AutoAttackStart:
		if e.ObjectID == self && p.hooks.WhisperDropped != nil {
			// A whispered duel waiting for its reaction is dropped: the bot
			// cannot duel in combat stance.
			p.hooks.WhisperDropped()
		}
	case botclient.DeleteObject:
		delete(p.opponents, e.ObjectID)
		delete(p.owners, e.ObjectID)
		delete(p.petHeals, e.ObjectID)
		delete(p.radii, e.ObjectID)
		if p.hooks.Forget != nil {
			p.hooks.Forget(e.ObjectID)
		}
	case botclient.TeleportToLocation:
		if e.ObjectID == self && !e.Fast {
			clear(p.opponents)
			clear(p.owners)
			clear(p.petHeals)
			clear(p.radii)
			if p.hooks.ForgetAll != nil {
				p.hooks.ForgetAll()
			}
		}
	case botclient.Attack:
		// A player's or summon's hit on a party member is due a reaction (one
		// on the bot wakes it as before, salient).
		due := false
		for _, h := range e.Hits {
			due = p.partyStrike(e.AttackerID, h.TargetID, now) || due
		}
		if due {
			return p.react(now)
		}
	case botclient.MoveToLocation:
		if e.ObjectID != self && p.fights(e.ObjectID, now) {
			return p.react(now)
		}
	case botclient.MagicSkillUse:
		return p.castSeen(e, now)
	case botclient.MagicSkillLaunched:
		// The enemy healer from a player's cast landing on e's targets.
		o := p.w.Object(e.CasterID)
		if o != nil && o.Kind == botclient.KindPlayer && p.healSeen(e.CasterID, e.SkillID, e.Level, e.Targets, now) {
			return p.react(now)
		}
	case botclient.MagicSkillCanceled:
		if r := p.opponents[e.CasterID]; r != nil {
			if p.hooks.InterruptEnded != nil {
				p.hooks.InterruptEnded(r, now)
			}
			r.LastCast = CastSeen{}
		}
		if e.CasterID == self {
			p.castCanceled(now)
		}
		if e.CasterID == self || p.fights(e.CasterID, now) {
			return p.react(now)
		}
	case botclient.SystemMessage:
		if e.ID == botclient.MsgClanS1DecidedToStopWar || e.ID == botclient.MsgWarAgainstS1Stopped {
			// A war ended: which one the text names, not which players were
			// in it (docs/pvp/war.md "Staleness").
			p.warClear()
			return time.Time{}
		}
		return p.duelMessage(e, now)
	case botclient.ExDuelAskStart:
		return p.duelAsked(e, now)
	case botclient.ExDuelReady:
		if d := p.live(now); d.Phase < DuelCountdown {
			*d = Duel{Phase: DuelCountdown, Name: d.Name, Since: now, Result: d.Result, Party: e.Party}
		} else {
			d.Party = d.Party || e.Party
		}
		return p.react(now)
	case botclient.ExDuelStart:
		if d := p.live(now); d.Phase == DuelCountdown {
			d.Phase = DuelStarted
		}
		return p.react(now)
	case botclient.ExDuelUpdateUserInfo:
		return p.duelWindow(e, now)
	case botclient.ExDuelEnd:
		p.duel = Duel{Result: p.duel.Result}
		return p.react(now)
	}
	return time.Time{}
}

func (p *Pvp) partyStrike(attacker, target int32, now time.Time) bool {
	return p.hooks.PartyStrike != nil && p.hooks.PartyStrike(attacker, target, now)
}

func (p *Pvp) healSeen(caster, skill, level int32, targets []int32, now time.Time) bool {
	return p.hooks.HealSeen != nil && p.hooks.HealSeen(caster, skill, level, targets, now)
}

// charInfo keeps the opponent record of e's player, and reports whether it is
// a player the bot fights whose abnormal mask or flag changed.
func (p *Pvp) charInfo(e botclient.CharInfo, now time.Time) bool {
	if e.ObjectID == p.w.Self.ObjectID {
		return false
	}
	r := p.opponents[e.ObjectID]
	seen := r != nil
	if !seen {
		r = &Opponent{}
		p.opponents[e.ObjectID] = r
	}
	changed := seen && (r.Abnormal != e.Abnormal || r.flag != uint8(e.PvPFlag))
	if r.War && e.ClanID != r.WarClan {
		// It left, was dismissed from or changed its clan: the server sends
		// only this CharInfo (network/clan.go sendLeftClan), no
		// RelationChanged (docs/pvp/war.md "The enemy leaves its clan").
		r.War, changed = false, true
	}
	_, bow := p.travel().ArrowsOf(e.RHand)
	if row, ok := charmodel.ClassRow(e.ClassID, bow); ok {
		r.Archetype, r.Row = row.Archetype(), row
		if p.p.PvP.GearWeight > 0 && p.hooks.GearSeen != nil {
			p.hooks.GearSeen(e, row, now)
		}
	}
	r.Tier = classTier(e.ClassID)
	if p.hooks.RootSeen != nil {
		p.hooks.RootSeen(e.ObjectID, r, e.Abnormal, now)
	}
	r.ClanID, r.AllyID, r.Abnormal = e.ClanID, e.AllyID, e.Abnormal
	r.CP, r.MaxCP, r.SeenAt = e.CP, e.MaxCP, now
	r.blink(uint8(e.PvPFlag), now)
	return changed && p.fights(e.ObjectID, now)
}

// warClear clears every war mark until a new RelationChanged sets it again.
func (p *Pvp) warClear() {
	for _, r := range p.opponents {
		r.War = false
	}
}

// AtWar reports whether player id carries the war mark: a mutual-war enemy.
// Off: no.
func (p *Pvp) AtWar(id int32) bool {
	if p == nil {
		return false
	}
	r := p.opponents[id]
	return r != nil && r.War
}

// blink keeps flag as the record's flag state: one turning to 2 (blinking, the
// flag about to end) sets FlagBlinkAt, any other state clears it.
func (r *Opponent) blink(flag uint8, now time.Time) {
	switch {
	case flag != 2:
		r.FlagBlinkAt = time.Time{}
	case r.flag != 2:
		r.FlagBlinkAt = now
	}
	r.flag = flag
}

// classTier is class id's profession tier: 0 for a base class, 1 to 3 for the
// first to third profession, the depth of its parent chain (the profession
// table, datapack.ClassParent). An id the table does not hold is 0.
func classTier(id int32) int {
	tier := 0
	for {
		parent, ok := datapack.ClassParent(id)
		if !ok || parent < 0 {
			return tier
		}
		tier++
		id = parent
	}
}

// castSeen records e as its caster's last cast, counts an offensive cast of a
// player or summon at the bot as a hit (the server lets it reach the bot only
// from one that may attack it, as every Attack), keeps the party's hits and
// the enemy healer, and reports when the PvP reaction to it is due: a cast by
// or at a player the bot fights, by a player at a party member, or one marking
// the enemy healer.
func (p *Pvp) castSeen(e botclient.MagicSkillUse, now time.Time) time.Time {
	self := p.w.Self.ObjectID
	offensive := p.travel().Offensive(e.SkillID, e.Level)
	if offensive {
		p.partyStrike(e.CasterID, e.TargetID, now)
	}
	if e.CasterID == self {
		p.ownCast(e, now)
		return time.Time{}
	}
	if r := p.opponents[e.CasterID]; r != nil {
		r.LastCast = CastSeen{Skill: e.SkillID, Level: e.Level, Target: e.TargetID, At: now, Lands: now.Add(e.HitTime)}
	}
	o := p.w.Object(e.CasterID)
	if o == nil {
		return time.Time{}
	}
	player := o.Kind == botclient.KindPlayer
	if e.TargetID == self && (player || o.Summon) && offensive {
		p.w.HitBy(e.CasterID, 0, now)
	}
	if o.Summon && p.hooks.PetHealSeen != nil {
		p.hooks.PetHealSeen(e, now)
	}
	healer := player && p.healSeen(e.CasterID, e.SkillID, e.Level, []int32{e.TargetID}, now)
	_, member := p.w.Party.Members[e.TargetID]
	if p.fights(e.CasterID, now) || p.fights(e.TargetID, now) || player && member || healer {
		return p.react(now)
	}
	return time.Time{}
}

// ownCast keeps the bot's own cast e at now: a root's landing, which a later
// CharInfo confirms (the guards' RootCast), and the PvP layer's record of it
// (layerCast), both at the player it was cast at (castTarget).
func (p *Pvp) ownCast(e botclient.MagicSkillUse, now time.Time) {
	e.TargetID = p.castTarget(e)
	if p.hooks.RootCast != nil {
		p.hooks.RootCast(e, now)
	}
	p.layerCast(e, now)
}

// castTarget is the object the bot's own cast e is at: its MagicSkillUse
// target, but for an offensive aura skill (Seal of Binding), whose
// MagicSkillUse names the caster (server handler/target/target_handlers_area.go:
// every aura handler's FinalTarget), the bot's selected target, the one it
// cast the step at.
func (p *Pvp) castTarget(e botclient.MagicSkillUse) int32 {
	if e.TargetID != e.CasterID {
		return e.TargetID
	}
	s, ok := view.SkillAt(p.travel(), e.SkillID, e.Level)
	if !ok || !s.Offensive || !containsAura(s.Target) {
		return e.TargetID
	}
	return p.w.Target
}

// fights reports whether id is a player the bot fights at now: its duel
// opponent, one hitting it, its target while it may fight it, or another
// player in its arena.
func (p *Pvp) fights(id int32, now time.Time) bool {
	o := p.w.Object(id)
	if o == nil || o.Kind != botclient.KindPlayer {
		return false
	}
	return p.DuelFoeOf(id, now) || p.w.Attacking(id, now) ||
		id == p.w.Target && p.combat.MayFight(id, now) || p.SameArena(id, now)
}
