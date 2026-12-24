package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilGuards: the guards', the break-off's and the karma's exported methods
// on a nil Pvp (TestNilReceivers calls them all; this holds their off answers).
func TestNilGuards(t *testing.T) {
	var p *Pvp
	if a, ok := p.GuardRule(t0); ok || a.Kind() != botclient.ActHold {
		t.Error("a nil Pvp stops a fight")
	}
	if p.SwingHeld(foeID, t0) || p.SelectPending(foeID, t0) || p.MeleeInRange(foeID, t0) || p.PvPFoe(t0) {
		t.Error("a nil Pvp holds a swing or fights a player")
	}
	if !p.GuardWake(botclient.CharInfo{}, t0).IsZero() || !p.EdgeCross(t0).IsZero() {
		t.Error("a nil Pvp wakes the brain")
	}
	if p.Avoided(foeName, t0) || p.PkAllowedNow(t0) || p.PkVictimID(t0) != 0 || p.FirstSummon(foeID, t0) != 0 {
		t.Error("a nil Pvp avoids, hunts or stands in")
	}
	if p.KarmaArea(Point{}, Point{X: 1}) != nil || p.KarmaLine(Point{}, Point{X: 1}) {
		t.Error("a nil Pvp keeps karma ground")
	}
	if a, ok := p.PvPCast(foeID, []botclient.Step{{Skill: windStrike}}, false, t0); ok || a.Kind() != botclient.ActHold {
		t.Error("a nil Pvp casts")
	}
	if _, _, ok := p.Fighters(foeID); ok || p.Status() != nil {
		t.Error("a nil Pvp has fighters or a status")
	}
	p.Wire()
	p.PkStart(foeID, t0)
	p.KarmaTick(t0)
	p.KarmaEvent(botclient.Die{}, t0)
	p.KarmaWalkFailed(1)
	p.PkFightBack(foeID, t0)
	p.CastCool(botclient.MagicSkillUse{}, t0)
	p.GuardSent(Action{}, t0)
	p.FightSent(Action{}, t0)
	p.InterruptSent(Action{}, t0)
	p.CureSent(Action{}, t0)
	p.InterruptsDue(t0)
}

// TestWire: Wire sets the hooks the second and the last third own and none of the
// others, and a hook a test set before it is replaced by the package's own.
func TestWire(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{DuelGround: func(Point, Point, time.Time) bool { return true }})
	r.p.Wire()
	h := r.p.Hooks()
	for name, set := range map[string]bool{
		"PkVictim": h.PkVictim != nil, "PkAllowed": h.PkAllowed != nil, "SummonPays": h.SummonPays != nil, "FirstSummon": h.FirstSummon != nil,
		"PetHealSeen": h.PetHealSeen != nil, "RootCast": h.RootCast != nil, "RootSeen": h.RootSeen != nil, "RootResisted": h.RootResisted != nil,
		"GuardClicked": h.GuardClicked != nil, "InterruptEnded": h.InterruptEnded != nil, "DuelDecided": h.DuelDecided != nil,
		"DamageHeld": h.DamageHeld != nil, "DuelGround": h.DuelGround != nil, "DuelHeld": h.DuelHeld != nil,
		"DuelGroundStop": h.DuelGroundStop != nil, "GearSeen": h.GearSeen != nil, "Event": h.Event != nil,
	} {
		if !set {
			t.Errorf("Wire left %s unset", name)
		}
	}
	// Hooks of another feature (the modes, partypvp, spots) are left alone.
	for name, set := range map[string]bool{
		"InOlympiad": h.InOlympiad != nil, "OlympiadFoe": h.OlympiadFoe != nil, "PartyDuelLive": h.PartyDuelLive != nil,
		"SameField": h.SameField != nil, "SiegeAlly": h.SiegeAlly != nil, "SiegeFoe": h.SiegeFoe != nil, "CombatZone": h.CombatZone != nil,
		"DuelRefused": h.DuelRefused != nil, "UnableToDuel": h.UnableToDuel != nil, "WhisperDropped": h.WhisperDropped != nil,
		"PartyStrike": h.PartyStrike != nil, "HealSeen": h.HealSeen != nil, "BuffedAt": h.BuffedAt != nil,
		"FieldHolds": h.FieldHolds != nil, "FieldSeen": h.FieldSeen != nil, "SiegeDied": h.SiegeDied != nil, "ArenaActive": h.ArenaActive != nil, "ArenaEnd": h.ArenaEnd != nil,
		"ArenaDied": h.ArenaDied != nil, "PartyFight": h.PartyFight != nil, "PartySleep": h.PartySleep != nil, "Sleeps": h.Sleeps != nil,
		"KarmaLifted": h.KarmaLifted != nil, "Forget": h.Forget != nil, "ForgetPet": h.ForgetPet != nil, "ForgetAll": h.ForgetAll != nil,
	} {
		if set {
			t.Errorf("Wire set %s, a hook of another feature", name)
		}
	}
}
