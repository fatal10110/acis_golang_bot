package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// metered puts a metrics registry on the rig's pvp and returns what it counted so
// far.
func metered(r *rig) func() *botmetrics.Snapshot {
	reg := botmetrics.NewRegistry()
	r.p.metrics = reg.NewBot()
	return func() *botmetrics.Snapshot { return reg.Collect(time.Unix(0, 0)) }
}

// TestFightSent: the first attack, or damage cast, on a player counts the fight
// by its kind, once per fight; a monster, a heal and a fight no rule allows count
// none.
func TestFightSent(t *testing.T) {
	r := guardRig(t, zones{})
	count := metered(r)
	attack := send(botclient.ActAttack, foeID, 0)
	r.p.GuardSent(attack, t0)
	r.p.FightSent(attack, t0)
	rec := r.p.Opponent(foeID)
	if rec.fight.kind != FightFlagged {
		t.Fatalf("the fight is kind %v, want flagged", rec.fight.kind)
	}
	r.p.FightSent(attack, t0)
	if got := count().PvPFights["flagged"]; got != 1 {
		t.Errorf("flagged fights counted %d, want 1 (once per fight)", got)
	}
	rec.fight = layerFight{}
	r.p.FightSent(attack, t0)
	if got := count().PvPFights["flagged"]; got != 2 {
		t.Errorf("a new fight with the same player counted %d, want 2", got)
	}

	// A heal cast is no damage step: nothing counts.
	r2 := guardRig(t, zones{})
	heal := send(botclient.ActCast, foeID, healSkill)
	r2.p.GuardSent(heal, t0)
	r2.p.FightSent(heal, t0)
	if r2.p.Opponent(foeID).fight.kind != FightNone {
		t.Error("a heal counted a fight")
	}
	// A damage cast does.
	nuke := send(botclient.ActCast, foeID, windStrike)
	r2.p.GuardSent(nuke, t0)
	r2.p.FightSent(nuke, t0)
	if r2.p.Opponent(foeID).fight.kind != FightFlagged {
		t.Errorf("a damage cast counted kind %v, want flagged", r2.p.Opponent(foeID).fight.kind)
	}
	// A monster counts nothing.
	r2.mob(mobID, Point{X: 30})
	r2.p.FightSent(send(botclient.ActAttack, mobID, 0), t0)
}

// TestDuelCounted: a duel's result is kept in the run's tally and the panel's
// view.
func TestDuelCounted(t *testing.T) {
	r := guardRig(t, zones{})
	count := metered(r)
	var tally botclient.DuelTally
	r.p.duels = func() botclient.DuelTally { return tally }
	r.p.setDuels = func(v botclient.DuelTally) { tally = v }
	for _, res := range []DuelResult{DuelWon, DuelWon, DuelLost, DuelTie, DuelNoResult} {
		r.p.duelCounted(res)
	}
	if want := (botclient.DuelTally{Won: 2, Lost: 1, Tie: 1}); tally != want {
		t.Errorf("tally %+v, want %+v", tally, want)
	}
	if d := count().Duels; d["won"] != 2 || d["lost"] != 1 || d["tie"] != 1 {
		t.Errorf("duel metrics %v", d)
	}
	r.p.duel.Result = DuelLost
	r.w.Self.PvPKills, r.w.Self.PKKills = 7, 2
	s := r.p.Status()
	if s == nil || s.Duels != tally || s.LastDuel != botclient.DuelLost || s.PvPKills != 7 || s.PKKills != 2 || s.Modes != r.persona.PvP {
		t.Errorf("status %+v", s)
	}
	if got := DuelResult(9).label(); got != "" {
		t.Errorf("label %q for no result", got)
	}
}

// TestDeathCounted: the death is counted by the killer's fight kind, a past
// duel's counting as unfought.
func TestDeathCounted(t *testing.T) {
	tests := []struct {
		name   string
		kind   FightKind // the record's
		fought FightKind // the fight's, at the bot's first attack
		killer string
		want   string
	}{
		{"a flagged player it never hit", FightFlagged, FightNone, foeName, "flagged"},
		{"a fight it started", FightBack, FightPK, foeName, "pk"},
		{"a past duel's", FightDuel, FightNone, foeName, "unfought"},
		{"a killer out of sight", FightFlagged, FightNone, "nobody", "unfought"},
		{"nobody", FightFlagged, FightNone, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := guardRig(t, zones{})
			count := metered(r)
			rec := r.p.Opponent(foeID)
			rec.Kind, rec.fight.kind = tt.kind, tt.fought
			r.p.deathCounted(tt.killer)
			deaths := count().PvPDeaths
			total := uint64(0)
			for _, n := range deaths {
				total += n
			}
			switch {
			case tt.want == "" && total != 0:
				t.Errorf("counted %v for nobody", deaths)
			case tt.want != "" && (total != 1 || deaths[tt.want] != 1):
				t.Errorf("counted %v, want one %s", deaths, tt.want)
			}
		})
	}
}

// TestSummonPays: a summon is fought before its owner when it healed the owner
// lately, or when both hit the bot and the summon's streak is over the factor of
// the owner's.
func TestSummonPays(t *testing.T) {
	r := guardRig(t, zones{})
	r.summon(summonID, foeName, Point{X: 30}, 1, 0)
	if r.p.summonPaysOff(summonID, foeID, t0) {
		t.Fatal("a summon that hit nobody pays")
	}
	hit := func(id int32, damage int32) {
		r.feed(botclient.Attack{AttackerID: id, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: damage}}}, t0)
	}
	hit(foeID, 10)
	hit(summonID, 15)
	if r.p.summonPaysOff(summonID, foeID, t0) {
		t.Error("a summon under twice its owner's damage pays")
	}
	// Once it is the bot's target the owner's damage alone is the bar: 15 against
	// 10 is no flip untargeted and a pay targeted.
	r.w.Target = summonID
	if !r.p.summonPaysOff(summonID, foeID, t0) {
		t.Error("the targeted summon over its owner's damage does not pay")
	}
	r.w.Target = 0
	hit(summonID, 10)
	if !r.p.summonPaysOff(summonID, foeID, t0) {
		t.Error("a summon over twice its owner's damage does not pay")
	}
	r.w.Target = summonID
	if !r.p.summonPaysOff(summonID, foeID, t0) {
		t.Error("the targeted summon over twice its owner's damage does not pay")
	}
	hit(foeID, 20) // the owner at 30 against the summon's 25
	if r.p.summonPaysOff(summonID, foeID, t0) {
		t.Error("the targeted summon under its owner's damage pays")
	}

	// A pet's heal on its owner pays for a minute.
	r2 := guardRig(t, zones{})
	r2.summon(summonID, foeName, Point{X: 30}, 1, 0)
	r2.feed(botclient.MagicSkillUse{CasterID: summonID, TargetID: foeID, SkillID: healSkill, Level: 1}, t0)
	r2.p.petHealSeen(botclient.MagicSkillUse{CasterID: summonID, TargetID: foeID, SkillID: healSkill, Level: 1}, t0)
	if !r2.p.summonPaysOff(summonID, foeID, t0.Add(enemyHealerFor)) || r2.p.summonPaysOff(summonID, foeID, t0.Add(enemyHealerFor+time.Second)) {
		t.Error("a heal on the owner does not pay for exactly a minute")
	}
	// The summon's leaving sight forgets it.
	r2.feed(botclient.DeleteObject{ObjectID: summonID}, t0)
	if len(r2.p.petHeals) != 0 {
		t.Error("a summon gone from sight keeps its heal")
	}
}

// TestFirstSummon: an owner in sight and fightable stands in for its paying
// summon.
func TestFirstSummon(t *testing.T) {
	r := guardRig(t, zones{})
	r.p.hooks.SummonPays = func(id, owner int32, _ time.Time) bool { return id == summonID && owner == foeID }
	r.summon(summonID, foeName, Point{X: 30}, 1, 0)
	if got := r.p.FirstSummon(foeID, t0); got != summonID {
		t.Errorf("first summon %d, want %d", got, summonID)
	}
	if got := r.p.FirstSummon(thirdID, t0); got != 0 {
		t.Errorf("first summon of a player not in sight %d", got)
	}
}
