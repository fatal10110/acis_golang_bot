package pvp

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Pvp on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var p *Pvp
	v := reflect.ValueOf(p)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Pvp panicked: %v", name, r)
				}
			}()
			if m.Type().IsVariadic() {
				m.CallSlice(args)
				return
			}
			m.Call(args)
		}()
	}

	o := &botclient.Object{Kind: botclient.KindPlayer}
	if p.Fight(foeID, o, t0) || p.Kind(foeID, o, t0) != FightNone || p.SightedFoe(foeID, t0) || p.SameArena(foeID, t0) ||
		p.InArena(t0) || p.InDuel(t0) || p.DuelFoeOf(foeID, t0) || p.AtWar(foeID) || p.LongCastHeld(windStrike, t0) ||
		p.StepHeld(foeID, windStrike, t0) || p.PoleHeld(foeID, t0) || p.Bystander(foeID, Point{}, 1000, nil, t0) {
		t.Error("a nil Pvp answers as a pvp that is on")
	}
	if p.CPHeld() != 0 || p.CPShort() != 0 || p.CPLack() != 0 || p.MixVersion() != 0 || p.MixRows() != nil || p.MixShares(nil, 20) != nil ||
		len(p.PvPRows()) != 0 || p.AggroDiscs(t0) != nil || p.DuelHeld(foeID, t0) || p.DuelGroundStop(foeID, true, t0) {
		t.Error("a nil Pvp answers the last third as a pvp that is on")
	}
	if !p.DuelGround(Point{}, Point{X: 1}, t0) {
		t.Error("a nil Pvp holds a step on the duel's ground")
	}
	if p.StandIn(foeID, t0) != foeID {
		t.Error("a nil Pvp stands in for an attacker")
	}
	if !p.MoveOK(Point{}, Point{X: 1}, t0) || !p.CastInRange(foeID, windStrike, t0) {
		t.Error("a nil Pvp refuses a step or a cast")
	}
	if p.DuelFoe(t0) != 0 || p.DuelOpponent(t0) != 0 || p.SummonOwner(summonID, t0) != 0 || p.OwnerName(summonID) != "" ||
		p.RadiusOf(foeID) != 0 || p.Opponent(foeID) != nil || p.Opponents() != nil || p.Owners() != nil || p.DuelRef(t0) != nil {
		t.Error("a nil Pvp holds a world")
	}
	if d := p.Duel(t0); d.Phase != DuelIdle || d.Foes != nil {
		t.Errorf("a nil Pvp is in a duel: %+v", d)
	}
	if at, due, party := p.Asked(); !at.IsZero() || !due.IsZero() || party {
		t.Error("a nil Pvp has a challenge open")
	}
	if got, ok := p.Archetype(foeID); ok || got != 0 {
		t.Error("a nil Pvp knows an archetype")
	}
	if a, ok := p.SightedBuff([]botclient.Step{{Sighted: true}}, t0); ok || a.Kind() != botclient.ActHold {
		t.Error("a nil Pvp buffs")
	}
	if a := p.PoleReposition(foeID, t0); a.Kind() != botclient.ActHold {
		t.Error("a nil Pvp repositions")
	}
	if p.Hooks() != nil {
		t.Error("a nil Pvp has hooks")
	}
	if due := p.Keep(botclient.ExDuelEnd{}, t0); !due.IsZero() {
		t.Error("a nil Pvp reacts")
	}
	p.AddWake(func(botclient.Event, time.Time) time.Time { return t0 })
	if !p.SupportAllowed(foeID, o, t0) {
		t.Error("a nil Pvp refuses a clean player support")
	}
	flagged := &botclient.Object{PvPFlag: 1}
	karma := &botclient.Object{Karma: 5}
	if p.SupportAllowed(foeID, flagged, t0) || p.SupportAllowed(foeID, karma, t0) || p.SupportAllowed(foeID, nil, t0) {
		t.Error("a nil Pvp supports a flagged or karma player, or nobody")
	}
}

// TestHooksOff: every hook nil is the feature of the hook off, with the answer
// its comment gives, and the model keeps working.
func TestHooksOff(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true, FightWar: true, ForceAttack: true}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 1, 0)
	r.summon(summonID, foeName, Point{X: 30}, 1, 0)
	for _, ev := range []botclient.Event{
		botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 3, PvPFlag: 1, Abnormal: 0x200},
		botclient.RelationChanged{ObjectID: foeID, Relation: mutualWar},
		botclient.MagicSkillUse{CasterID: summonID, TargetID: selfID, SkillID: windStrike, Level: 1},
		botclient.MagicSkillUse{CasterID: foeID, TargetID: selfID, SkillID: healSkill, Level: 1},
		botclient.MagicSkillLaunched{CasterID: foeID, SkillID: healSkill, Level: 1, Targets: []int32{selfID}},
		botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: rootSkill, Level: 1},
		botclient.MagicSkillCanceled{CasterID: foeID},
		botclient.Attack{AttackerID: foeID, Hits: []botclient.AttackHit{{TargetID: thirdID}}},
		botclient.AutoAttackStart{ObjectID: selfID},
		botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone},
		botclient.SystemMessage{ID: botclient.MsgUnableToRequestDuel},
		botclient.SystemMessage{ID: msgResisted},
		botclient.ExDuelAskStart{Requester: foeName},
		botclient.SystemMessage{ID: botclient.MsgS1WonTheDuel, Text: [2]string{foeName}},
		botclient.DeleteObject{ObjectID: summonID},
		botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 9000}},
	} {
		r.feed(ev, t0)
	}
	if r.p.StepHeld(foeID, windStrike, t0) || r.p.StandIn(foeID, t0) != foeID || !r.p.MoveOK(Point{}, Point{X: 5}, t0) {
		t.Error("a hook off is a guard on")
	}
}
