package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// bystanderRig is a bot with a flagged foe (foeID) at x 40, the target of its
// Wild Sweep (AREA, radius 150), every radius 9.
func bystanderRig(t *testing.T, z zones, hooks Hooks) *rig {
	t.Helper()
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, z, hooks)
	r.player(foeID, foeName, Point{X: 40}, 1, 0)
	return r
}

// TestAreaBystander: an area step waits while one whose death could be a PK,
// or whose hit could cancel the bot's duel, stands in its reach (docs/pvp/
// guards.md "Area hits and bystanders").
func TestAreaBystander(t *testing.T) {
	tests := []struct {
		name  string
		zones zones
		setup func(r *rig)
		held  bool
	}{
		{"a flagged bystander 165 beyond the target", zones{}, func(r *rig) { r.player(thirdID, "x", Point{X: 205}, 1, 0) }, true},
		{"175 beyond", zones{}, func(r *rig) { r.player(thirdID, "x", Point{X: 215}, 1, 0) }, false},
		{"the bystander with karma", zones{}, func(r *rig) { r.player(thirdID, "x", Point{X: 205}, 1, 20) }, false},
		{"a clean bystander", zones{}, func(r *rig) { r.player(thirdID, "x", Point{X: 205}, 0, 0) }, false},
		{"a dead bystander", zones{}, func(r *rig) { r.player(thirdID, "x", Point{X: 205}, 1, 0); r.w.Object(thirdID).Dead = true }, false},
		{"a flagged party member", zones{}, func(r *rig) {
			r.player(thirdID, "x", Point{X: 205}, 1, 0)
			r.w.Party = botclient.Party{LeaderID: thirdID, Members: map[int32]*botclient.PartyMate{thirdID: {}}}
		}, false},
		{"a flagged clan mate", zones{}, func(r *rig) {
			r.w.Clan.ID = 7
			r.feed(botclient.CharInfo{ObjectID: thirdID, Name: "x", ClanID: 7, PvPFlag: 1, Pos: Point{X: 205}, CollisionRadius: 9}, t0)
		}, false},
		{"a flagged karma-free summon", zones{}, func(r *rig) { r.summon(summonID, "nobody", Point{X: 205}, 1, 0) }, true},
		{"a summon with karma", zones{}, func(r *rig) { r.summon(summonID, "nobody", Point{X: 205}, 1, 5) }, false},
		{"a clean summon", zones{}, func(r *rig) { r.summon(summonID, "nobody", Point{X: 205}, 0, 0) }, false},
		{"a monster", zones{}, func(r *rig) { r.mob(mobID, Point{X: 205}) }, false},
		{"a bystander with a wide body", zones{}, func(r *rig) {
			r.feed(botclient.CharInfo{ObjectID: thirdID, Name: "x", PvPFlag: 1, Pos: Point{X: 209}, CollisionRadius: 11}, t0)
		}, true},
		{"in an arena, a clean player well inside", arena, func(r *rig) { r.player(thirdID, "x", Point{X: 205}, 0, 0) }, false},
		{"in an arena, a player in the edge band", arena, func(r *rig) { r.player(thirdID, "x", Point{X: 1950}, 0, 0) }, false},
		{"in an arena, a clean player outside it", arena, func(r *rig) {
			r.player(foeID, foeName, Point{X: 1000}, 0, 0)
			r.player(thirdID, "x", Point{X: 1000, Y: 3000}, 0, 0)
		}, false},
		{"in an arena, a summon of an owner outside it", arena, func(r *rig) {
			r.player(thirdID, "owner", Point{X: 3000}, 0, 0)
			r.summon(summonID, "owner", Point{X: 205}, 0, 0)
		}, true},
		{"in an arena, a summon of an owner inside it", arena, func(r *rig) {
			r.player(thirdID, "owner", Point{X: 300}, 0, 0)
			r.summon(summonID, "owner", Point{X: 205}, 0, 0)
		}, false},
		{"in an arena, a summon whose owner is out of sight", arena, func(r *rig) { r.summon(summonID, "owner", Point{X: 205}, 0, 0) }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := bystanderRig(t, tt.zones, Hooks{})
			tt.setup(r)
			if got := r.p.areaHeld(foeID, wildSweep, t0); got != tt.held {
				t.Errorf("areaHeld = %v, want %v", got, tt.held)
			}
			if got := r.p.StepHeld(foeID, wildSweep, t0); got != tt.held {
				t.Errorf("StepHeld = %v, want %v", got, tt.held)
			}
		})
	}
}

// TestAreaBystanderArena: in an arena a karma-free player in reach of the area
// hit is held unless the bot's arena has him at least arenaEdge inside, or he
// is a party member. The target stands at x 1900 (100 from the edge at 2000),
// the bystanders within Wild Sweep's reach of it (159 and their own radius).
func TestAreaBystanderArena(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		held  bool
	}{
		{"a clean player well inside", func(r *rig) { r.player(thirdID, "x", Point{X: 1750}, 0, 0) }, false},
		{"a clean player 151 from the edge", func(r *rig) { r.player(thirdID, "x", Point{X: 1849}, 0, 0) }, false},
		{"a clean player in the edge band", func(r *rig) { r.player(thirdID, "x", Point{X: 1950}, 0, 0) }, true},
		{"a clean player 149 from the edge", func(r *rig) { r.player(thirdID, "x", Point{X: 1851}, 0, 0) }, true},
		{"a clean player on the edge band's border", func(r *rig) { r.player(thirdID, "x", Point{X: 1850}, 0, 0) }, false},
		{"a clean player outside the arena", func(r *rig) { r.player(thirdID, "x", Point{X: 2050}, 0, 0) }, true},
		{"a party member in the edge band", func(r *rig) {
			r.player(thirdID, "x", Point{X: 1950}, 0, 0)
			r.w.Party = botclient.Party{LeaderID: thirdID, Members: map[int32]*botclient.PartyMate{thirdID: {}}}
		}, false},
		{"a party member outside the arena", func(r *rig) {
			r.player(thirdID, "x", Point{X: 2050}, 0, 0)
			r.w.Party = botclient.Party{LeaderID: thirdID, Members: map[int32]*botclient.PartyMate{thirdID: {}}}
		}, false},
		{"a player with karma in the edge band", func(r *rig) { r.player(thirdID, "x", Point{X: 1950}, 0, 20) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, arena, Hooks{})
			r.player(foeID, foeName, Point{X: 1900}, 1, 0)
			tt.setup(r)
			if got := r.p.areaHeld(foeID, wildSweep, t0); got != tt.held {
				t.Errorf("areaHeld = %v, want %v", got, tt.held)
			}
		})
	}
}

// TestAreaInADuel: in a duel any player but the opponent, any summon and any
// attackable NPC in reach holds an area step, offensive or not.
func TestAreaInADuel(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(r *rig)
		held  bool
	}{
		{"a clean player", func(r *rig) { r.player(thirdID, "x", Point{X: 205}, 0, 0) }, true},
		{"a clean summon", func(r *rig) { r.summon(summonID, "nobody", Point{X: 205}, 0, 0) }, true},
		{"an attackable monster", func(r *rig) { r.mob(mobID, Point{X: 205}) }, true},
		{"a monster that is not attackable", func(r *rig) {
			r.feed(botclient.NPCInfo{ObjectID: mobID, NPCID: 20001, Pos: Point{X: 205}, CollisionRadius: 9}, t0)
		}, false},
		{"nobody", func(*rig) {}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
			r.player(foeID, foeName, Point{X: 40}, 0, 0)
			now := r.duelFighting()
			tt.setup(r)
			if got := r.p.areaHeld(foeID, wildSweep, now); got != tt.held {
				t.Errorf("areaHeld = %v, want %v", got, tt.held)
			}
			// The opponent itself is the target and never a bystander.
			if r.p.Bystander(foeID, Point{X: 40}, 1, nil, now) {
				t.Error("the target is its own bystander")
			}
		})
	}
}

// TestAreaSkills: an area step is only a skill with an area; outside a duel
// only a damage one; a skill with no entry of the map is none.
func TestAreaSkills(t *testing.T) {
	r := bystanderRig(t, zones{}, Hooks{})
	r.player(thirdID, "x", Point{X: 205}, 1, 0)
	r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: windStrike, Level: 1}, {ID: wildSweep, Level: 1}}}, t0)
	if !r.p.areaHeld(foeID, wildSweep, t0) {
		t.Error("an area damage step is not held")
	}
	if r.p.areaHeld(foeID, windStrike, t0) || r.p.areaHeld(foeID, 9999, t0) {
		t.Error("a single-target or unknown skill is an area step")
	}
	if _, _, ok := r.p.areaReach(healSkill, t0); ok {
		t.Error("a heal has an area")
	}
}

// TestPoleHeld: a pole swing waits while a bystander stands in the 120° cone
// out to its range, a swing at a monster hits no player.
func TestPoleHeld(t *testing.T) {
	tests := []struct {
		name  string
		pole  bool
		setup func(r *rig)
		held  bool
	}{
		{"a flagged player in the cone", true, func(r *rig) { r.player(thirdID, "x", Point{X: 70, Y: 5}, 1, 0) }, true},
		{"beyond the pole's reach", true, func(r *rig) { r.player(thirdID, "x", Point{X: 95, Y: 5}, 1, 0) }, false},
		{"behind the bot", true, func(r *rig) { r.player(thirdID, "x", Point{X: -30}, 1, 0) }, false},
		{"off to the side of the cone", true, func(r *rig) { r.player(thirdID, "x", Point{X: 10, Y: 60}, 1, 0) }, false},
		{"a clean player", true, func(r *rig) { r.player(thirdID, "x", Point{X: 70, Y: 5}, 0, 0) }, false},
		{"no pole", false, func(r *rig) { r.player(thirdID, "x", Point{X: 70, Y: 5}, 1, 0) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := bystanderRig(t, zones{}, Hooks{})
			if tt.pole {
				r.wield(1, poleItem, rhand)
			}
			tt.setup(r)
			if got := r.p.PoleHeld(foeID, t0); got != tt.held {
				t.Errorf("PoleHeld = %v, want %v", got, tt.held)
			}
		})
	}

	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.wield(1, poleItem, rhand)
	r.mob(mobID, Point{X: 40})
	r.player(thirdID, "x", Point{X: 70, Y: 5}, 1, 0)
	if r.p.PoleHeld(mobID, t0) {
		t.Error("a swing at a monster outside a duel is held for a bystander")
	}
	if r.p.PoleHeld(99, t0) {
		t.Error("a swing at nobody is held")
	}
}

// TestStepHeld: the guards' answers around the area rule: a damage step the
// guards' hook holds, a step out of range while the duel follow holds the bot,
// and the pole's rule for a step the server follows with a swing.
func TestStepHeld(t *testing.T) {
	held := false
	followed := false
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{
		DamageHeld: func(int32, int32, time.Time) bool { return held },
		DuelHeld:   func(int32, time.Time) bool { return followed },
	})
	r.player(foeID, foeName, Point{X: 700}, 1, 0)
	if r.p.StepHeld(foeID, windStrike, t0) {
		t.Error("a damage step is held with the guards off")
	}
	held = true
	if !r.p.StepHeld(foeID, windStrike, t0) {
		t.Error("a damage step the guards hold is not held")
	}
	if r.p.StepHeld(foeID, healSkill, t0) {
		t.Error("a heal is a damage step")
	}
	held = false
	followed = true
	if !r.p.StepHeld(foeID, windStrike, t0) {
		t.Error("a step out of range is not held while the duel follow holds the bot")
	}
	r.player(foeID, foeName, Point{X: 300}, 1, 0)
	if r.p.StepHeld(foeID, windStrike, t0) {
		t.Error("a step in range is held by the duel follow")
	}
	if !r.p.CastInRange(foeID, windStrike, t0) || !r.p.CastInRange(foeID, deflect, t0) {
		t.Error("a cast in range, or one with no approach, is out of range")
	}
	r.player(foeID, foeName, Point{X: 800}, 1, 0)
	if r.p.CastInRange(foeID, windStrike, t0) {
		t.Error("a cast of range 600 reaches 800")
	}
	if !r.p.CastInRange(foeID, deflect, t0) {
		t.Error("a cast with no approach needs a range")
	}
}

// TestStepHeldPole: a step the server follows with a swing is held by the
// pole's bystander rule, a damage step with no swing is not.
func TestStepHeldPole(t *testing.T) {
	tests := []struct {
		name      string
		pole      bool
		bystander bool
		skill     int32
		held      bool
	}{
		{"a swung step, a pole and a flagged bystander in the cone", true, true, slamSkill, true},
		{"a swung step with no pole", false, true, slamSkill, false},
		{"a swung step, no bystander", true, false, slamSkill, false},
		{"a skill with no swing, a pole and a bystander", true, true, windStrike, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := bystanderRig(t, zones{}, Hooks{})
			if tt.pole {
				r.wield(1, poleItem, rhand)
			}
			if tt.bystander {
				r.player(thirdID, "x", Point{X: 70, Y: 5}, 1, 0)
			}
			if got := r.p.StepHeld(foeID, tt.skill, t0); got != tt.held {
				t.Errorf("StepHeld = %v, want %v", got, tt.held)
			}
		})
	}
}

// TestPoleRepositionPaced: a stand point goes out only once the bot reached
// the last or a swing time passed; one that was reached, or a bot that never
// moved, gets a new one at once.
func TestPoleRepositionPaced(t *testing.T) {
	setup := func() *rig {
		r := bystanderRig(t, zones{}, Hooks{})
		r.wield(1, poleItem, rhand)
		r.player(thirdID, "x", Point{X: 60, Y: 60}, 1, 0)
		if a := r.p.PoleReposition(foeID, t0); a.Kind() != botclient.ActMove {
			t.Fatalf("first reposition = %v, want a move", a.Kind())
		}
		return r
	}
	r := setup()
	sw := r.w.SwingLength()
	// The bot walks away along -x for longer than a swing.
	r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Origin: Point{}, Dest: Point{X: -30000}}, t0)
	if a := r.p.PoleReposition(foeID, at(sw-time.Millisecond)); a.Kind() == botclient.ActMove {
		t.Error("a second walk within a swing of the first, while the bot still walks")
	}
	if a := r.p.PoleReposition(foeID, at(sw)); a.Kind() != botclient.ActMove {
		t.Errorf("reposition after a swing time = %v, want a move", a.Kind())
	}
	// A bot that stopped (never moved) gets the next point at once.
	r = setup()
	if a := r.p.PoleReposition(foeID, at(time.Millisecond)); a.Kind() != botclient.ActMove {
		t.Errorf("reposition of a stopped bot = %v, want a move", a.Kind())
	}
}

// TestPoleReposition: a pole wielder whose swing would reach a bystander
// walks to a stand point with none in its cone toward the target; it holds
// while Ultimate Defense holds the bot or for a target out of sight.
func TestPoleReposition(t *testing.T) {
	r := bystanderRig(t, zones{}, Hooks{})
	r.wield(1, poleItem, rhand)
	r.player(thirdID, "x", Point{X: 60, Y: 60}, 1, 0)
	if !r.p.PoleHeld(foeID, t0) {
		t.Fatal("the bystander is not in the cone")
	}
	a := r.p.PoleReposition(foeID, t0)
	if a.Kind() != botclient.ActMove {
		t.Fatalf("reposition = %v, want a move", a.Kind())
	}
	st := r.p.stand
	if st.target != foeID || !st.sent.Equal(t0) || st.at == (Point{}) {
		t.Errorf("stand %+v, want a point for %d sent now", st, foeID)
	}
	if r.p.coneHit(foeID, st.at, Point{X: 40}, t0) {
		t.Errorf("the stand point %v still has a bystander in the cone", st.at)
	}
	if got := r.p.PoleReposition(99, t0); got.Kind() == botclient.ActMove {
		t.Error("a walk for a target out of sight")
	}
	r.w.Buffs = botclient.Buffs{botclient.SkillUltimateDefense: time.Time{}}
	if got := r.p.PoleReposition(foeID, t0); got.Kind() == botclient.ActMove {
		t.Error("a walk while Ultimate Defense holds the bot")
	}
}
