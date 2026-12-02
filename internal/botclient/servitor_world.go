package botclient

import (
	"math"
	"time"
)

// Servitor is the bot's own servitor as its owner-only packets tell it
// (PetInfo, PetStatusUpdate, SetSummonRemainTime, PetDelete; docs/servitors.md
// section 1). The server shows it to its owner with these alone, never as an
// NPCInfo, so it is not among World.Objects. The brain goroutine owns it with
// the rest of the World.
type Servitor struct {
	ObjectID int32
	// TemplateID is its NPC template id.
	TemplateID int32
	Level      int32
	// Pos is where the last PetInfo, PetStatusUpdate, swing or walk start
	// (MoveToLocation) put it; Position is where it is at a moment.
	Pos Point
	// Speed is the move speed its walks go at (PetInfo).
	Speed                  int32
	HP, MaxHP, MP, MaxMP   int32
	PAtk, PDef, MAtk, MDef int32
	PAtkSpd                int32
	CollisionRadius        float64
	AbnormalMask           int32
	InCombat, Dead         bool
	// Remaining and Lifetime are the last lifetime bar's remaining and
	// whole lifetime, zero before the first.
	Remaining, Lifetime time.Duration
	// Target is the object it last swung at or walked to (Attack, its
	// chase MoveToLocation, MoveToPawn), 0 for none or once it walks back
	// to the bot; no pet packet carries it. Struck is Target once the
	// servitor swung at it, 0 before (ServitorLead).
	Target, Struck int32
	// AttackedBy is the last creature that swung at the servitor, at
	// AttackedAt (the guard, ruleServitor).
	AttackedBy int32
	AttackedAt time.Time
	// walk is its walk from Pos (MoveToLocation), nil while it stands at
	// Pos.
	walk *motion
}

// summonFollowOffset is how far from its owner a summon stops following
// (ai/summon.go summonFollowOffset).
const summonFollowOffset = 70

// Position is where the servitor is at now: along its walk, else at Pos.
func (s *Servitor) Position(now time.Time) Point {
	if s.walk != nil {
		return s.walk.at(now)
	}
	return s.Pos
}

// placed puts the servitor at p, reported at now: a walk under way carries
// on toward its end from p.
func (s *Servitor) placed(p Point, now time.Time) {
	s.Pos = p
	if s.walk == nil || !s.walk.moving(now) {
		s.walk = nil
		return
	}
	walk := stopAt(p).moveTo(now, p, s.walk.to, s.Speed)
	s.walk = &walk
}

// applyServitor applies one of the servitor's own packets. A pet's (summon
// type 2) are ignored: the bot keeps servitors only (Brain.petEvent logs
// them). PetDelete is the removal; a dead servitor stays until its corpse
// goes.
func (w *World) applyServitor(ev Event, now time.Time) {
	switch e := ev.(type) {
	case PetInfo:
		if e.SummonType != SummonServitor {
			return
		}
		s := w.Servitor
		if s == nil || s.ObjectID != e.ObjectID {
			s = &Servitor{ObjectID: e.ObjectID}
			w.Servitor = s
		}
		s.TemplateID, s.Level, s.Speed = e.TemplateID, e.Level, e.MoveSpeed
		s.placed(e.Pos, now)
		s.HP, s.MaxHP, s.MP, s.MaxMP = e.CurHP, e.MaxHP, e.CurMP, e.MaxMP
		s.PAtk, s.PDef, s.MAtk, s.MDef = e.PAtk, e.PDef, e.MAtk, e.MDef
		s.PAtkSpd, s.CollisionRadius, s.AbnormalMask = e.PAtkSpd, e.CollisionRadius, e.AbnormalMask
		s.InCombat, s.Dead = e.InCombat, e.Dead
	case PetStatusUpdate:
		if s := w.servitor(e.SummonType, e.ObjectID); s != nil {
			s.placed(e.Pos, now)
			s.Level = e.Level
			s.HP, s.MaxHP, s.MP, s.MaxMP = e.CurHP, e.MaxHP, e.CurMP, e.MaxMP
		}
	case PetDelete:
		if w.servitor(e.SummonType, e.ObjectID) != nil {
			w.Servitor = nil
		}
	case SetSummonRemainTime:
		// Only a servitor has a lifetime (summon_events.go LifetimeShown).
		if s := w.Servitor; s != nil {
			s.Remaining, s.Lifetime = e.Remaining, e.Total
		}
	}
}

// servitor returns the bot's servitor when it is the summon of the given
// type and object id, else nil.
func (w *World) servitor(summonType, id int32) *Servitor {
	if s := w.Servitor; s != nil && summonType == SummonServitor && s.ObjectID == id {
		return s
	}
	return nil
}

// servitorAttack takes the servitor's target from its own swing, and its
// place: the server stops an attacker before it swings and Pos is where it
// stands (applyAttack). Another's swing at the servitor names its attacker.
func (w *World) servitorAttack(e Attack, now time.Time) {
	s := w.Servitor
	if s == nil || len(e.Hits) == 0 {
		return
	}
	if e.AttackerID != s.ObjectID {
		for _, h := range e.Hits {
			if h.TargetID == s.ObjectID {
				s.AttackedBy, s.AttackedAt = e.AttackerID, now
			}
		}
		return
	}
	s.Target, s.Pos, s.walk = e.Hits[0].TargetID, e.Pos, nil
	s.Struck = s.Target
}

// servitorWalks follows the servitor's walk e at now. A summon follows its
// owner and chases its target with plain MoveToLocations, never a
// MoveToPawn (move/controller.go MaybeStartFriendlyFollow,
// maybeStartFollow), each toward the position the server held the one it
// walks to at; so a walk is told by where it ends. One ending at the bot
// is the follow (ai/summon.go: after the summon, a stop, a lost target or
// a fight): no target, even when the server dropped the target with no
// Die. One ending at the bot's target, nearer it than the bot, is the
// chase the attack order (22) sent it on (summon/command.go resolveAttack
// gives it its owner's target): that target, the order's answer. Near is
// within the follow offset and both footprints, a margin for the bot's
// estimate of where the server held either. Any other walk (a pathfinding
// leg) keeps the target.
func (w *World) servitorWalks(e MoveToLocation, now time.Time) {
	s := w.Servitor
	if s == nil || s.ObjectID != e.ObjectID {
		return
	}
	s.Pos = e.Origin
	walk := stopAt(e.Origin).moveTo(now, e.Origin, e.Dest, s.Speed)
	s.walk = &walk
	near := summonFollowOffset + s.CollisionRadius + w.Self.CollisionRadius
	toOwner := pointSeg(e.Dest, w.Self.Position(now), w.Self.move.to)
	toTarget := math.Inf(1)
	if t := w.Target; w.monster(t) {
		o := w.Objects[t]
		toTarget = pointSeg(e.Dest, o.Position(now), o.move.to)
	}
	switch {
	case toTarget <= near && toTarget <= toOwner:
		if s.Target != w.Target {
			s.Target, s.Struck = w.Target, 0
		}
	case toOwner <= near:
		s.Target, s.Struck = 0, 0
	}
}

// servitorStopped stands the servitor at pos: the server sends StopMove of
// a summon that stops short of its walk's end (network/summon_events.go,
// event.Stopped), so its walk ends there.
func (w *World) servitorStopped(id int32, pos Point) {
	if s := w.Servitor; s != nil && s.ObjectID == id {
		s.Pos, s.walk = pos, nil
	}
}

// servitorPlaced corrects the servitor's place to pos (ValidateLocation,
// network/summon_events.go event.PositionCorrected): a walk under way
// carries on from there.
func (w *World) servitorPlaced(id int32, pos Point, now time.Time) {
	if s := w.Servitor; s != nil && s.ObjectID == id {
		s.placed(pos, now)
	}
}

// servitorTargets takes the servitor's target from its MoveToPawn toward an
// object, which a summon sends only on a refused cast (ai/summon.go); its
// follow is a MoveToLocation (World.servitorWalks). Toward the bot: no
// target.
func (w *World) servitorTargets(mover, target int32) {
	if s := w.Servitor; s != nil && s.ObjectID == mover {
		s.Target = target
		if target == w.Self.ObjectID {
			s.Target = 0
		}
		if s.Struck != s.Target {
			s.Struck = 0
		}
	}
}

// servitorCombat follows the servitor's combat stance.
func (w *World) servitorCombat(id int32, on bool) {
	if s := w.Servitor; s != nil && s.ObjectID == id {
		s.InCombat = on
	}
}

// servitorDie marks the servitor dead, or drops its target when the target
// dies. The server sends no PetDelete on death, only when the corpse goes.
func (w *World) servitorDie(id int32) {
	s := w.Servitor
	switch {
	case s == nil:
	case s.ObjectID == id:
		s.Dead, s.Target, s.Struck, s.InCombat = true, 0, 0, false
	case s.Target == id:
		s.Target, s.Struck = 0, 0
	}
}

// servitorTargetGone drops the servitor's target when it leaves sight.
func (w *World) servitorTargetGone(id int32) {
	if s := w.Servitor; s != nil && s.Target == id {
		s.Target, s.Struck = 0, 0
	}
}

// petEvent logs, once a session, a pet's window: the bot keeps servitors
// only, so a pet's packets change nothing (World.applyServitor).
func (b *Brain) petEvent(ev Event) {
	if p, ok := ev.(PetInfo); ok && p.SummonType != SummonServitor && !b.petLogged {
		b.petLogged = true
		b.log.Info("pet ignored: the bot keeps servitors only", "summonType", p.SummonType, "npc", p.TemplateID)
	}
}
