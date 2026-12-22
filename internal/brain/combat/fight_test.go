package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// meleeFight is a rig on no geodata with a monster in swing range targeted, and
// the hooks.
func meleeFight(t *testing.T, kit botclient.ClassKit, hooks Hooks) *rig {
	t.Helper()
	r := newRig(t, nil, Point{}, &botclient.Persona{BlacklistFor: time.Minute, BlacklistAfter: 3}, travelMap(), hooks)
	r.build = kitWith(kit)
	r.build.Thresholds = thresholds
	r.mob(mobID, Point{X: 30})
	r.w.Target = mobID
	return r
}

// TestFight: the fight's branches.
func TestFight(t *testing.T) {
	now := at(time.Second)
	t.Run("a target it is not selecting is selected, once its select is answered", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		r.w.Target = 0
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActSelect || a.Object() != mobID {
			t.Errorf("= %v on %d, want the select", a.Kind(), a.Object())
		}
		r = meleeFight(t, botclient.ClassKit{}, Hooks{SelectPending: func(int32, time.Time) bool { return true }})
		r.w.Target = 0
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v with a select pending, want nothing", a.Kind())
		}
	})
	t.Run("the selected target is clicked once, then left to the server", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		a := r.c.Fight(mobID, now)
		if a.Kind() != botclient.ActAttack || a.Object() != mobID {
			t.Fatalf("= %v on %d, want the attack", a.Kind(), a.Object())
		}
		if _, ok := mustDecode(t, a).(botwire.ClientAction); !ok {
			t.Errorf("frame %#v, want a plain click", mustDecode(t, a))
		}
		r.send(a, now)
		if a := r.c.Fight(mobID, now.Add(time.Second)); a.Kind() != botclient.ActHold {
			t.Errorf("= %v after the click, want nothing", a.Kind())
		}
	})
	t.Run("stuck engaged for stuckAfter: a side step", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		r.send(attackAction(mobID, Point{}, false), now)
		if a := r.c.Fight(mobID, now.Add(stuckAfter-time.Millisecond)); a.Kind() != botclient.ActHold {
			t.Errorf("= %v before stuckAfter, want nothing", a.Kind())
		}
		if a := r.c.Fight(mobID, now.Add(stuckAfter)); a.Kind() != botclient.ActMove {
			t.Errorf("= %v at stuckAfter, want the side step", a.Kind())
		}
	})
	t.Run("a player not attackable without force takes the forced attack", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		r.w.Apply(botclient.CharInfo{ObjectID: strangerID, Name: "Stranger", Pos: Point{X: 30}}, t0)
		r.w.Target = strangerID
		a := r.c.Fight(strangerID, now)
		if _, ok := mustDecode(t, a).(botwire.ClientAttackRequest); !ok {
			t.Errorf("frame %#v, want a forced attack", mustDecode(t, a))
		}
	})
	t.Run("restraint leaves a low monster alone", func(t *testing.T) {
		p := &botclient.Persona{BlacklistFor: time.Minute}
		p.Party.Restrain = true
		r := newRig(t, nil, Point{}, p, travelMap(), Hooks{
			Slot: func() botclient.Command {
				return botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead", NonHitter: true}
			},
		})
		r.build = kitWith(botclient.ClassKit{})
		r.w.Self.Level = 50
		r.mob(mobID, Point{X: 30})
		r.w.Target = mobID
		r.w.Apply(botclient.PartySmallWindowAll{LeaderID: mateID, Members: []botclient.PartyMember{{ObjectID: mateID, Name: "Lead"}}}, t0)
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v on a restrained monster, want nothing", a.Kind())
		}
	})
	t.Run("the guards: pole, swing", func(t *testing.T) {
		moved := moveAction(Point{X: 5}, Point{})
		r := meleeFight(t, botclient.ClassKit{}, Hooks{
			PoleHeld:       func(int32, time.Time) bool { return true },
			PoleReposition: func(int32, time.Time) Action { return moved },
		})
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActMove {
			t.Errorf("= %v with a pole held, want its reposition", a.Kind())
		}
		r = meleeFight(t, botclient.ClassKit{}, Hooks{PoleHeld: func(int32, time.Time) bool { return true }})
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v with a pole held and no reposition, want nothing", a.Kind())
		}
		r = meleeFight(t, botclient.ClassKit{}, Hooks{SwingHeld: func(int32, time.Time) bool { return true }})
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v with the swing held, want nothing", a.Kind())
		}
	})
	t.Run("the servitor goes first, and holds the hate for its lead", func(t *testing.T) {
		order := botclient.Action{}
		order.SetKind(botclient.ActServitorAttack)
		r := meleeFight(t, botclient.ClassKit{}, Hooks{ServitorOrder: func(int32, time.Time) (Action, bool) { return order, true }})
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActServitorAttack {
			t.Errorf("= %v, want the servitor's order", a.Kind())
		}
		r = meleeFight(t, botclient.ClassKit{ServitorLead: true}, Hooks{ServitorLeading: func(int32, time.Time) bool { return true }})
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v while the servitor leads, want nothing", a.Kind())
		}
	})
	t.Run("a cast in flight holds the fight", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		r.send(castAction(windStrike, mobID, false, false), t0)
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v, want nothing", a.Kind())
		}
	})
	t.Run("the rotation casts, the PvP layer over it against a player", func(t *testing.T) {
		kit := botclient.ClassKit{Rotation: []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}}}
		r := meleeFight(t, kit, Hooks{})
		r.know(windStrike)
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActCast || a.Skill() != windStrike {
			t.Errorf("= %v skill %d, want the nuke", a.Kind(), a.Skill())
		}
		var asked int32
		pvp := func(id int32, _ []botclient.Step, _ bool, _ time.Time) (Action, bool) {
			asked = id
			return castAction(shortNuke, id, false, false), true
		}
		r = meleeFight(t, kit, Hooks{PvPCast: pvp, PkFightBack: func(id int32, _ time.Time) { asked = -id }})
		r.know(windStrike)
		r.w.Apply(botclient.CharInfo{ObjectID: strangerID, Name: "Stranger", Pos: Point{X: 30}, PvPFlag: 1}, t0)
		r.w.Target = strangerID
		if a := r.c.Fight(strangerID, now); a.Skill() != shortNuke || asked != strangerID {
			t.Errorf("= skill %d asked %d, want the PvP cast on the player", a.Skill(), asked)
		}
		r.w.Target = mobID
		asked = 0
		if a := r.c.Fight(mobID, now); a.Skill() != windStrike || asked != -mobID {
			t.Errorf("= skill %d asked %d, want the rotation on a monster", a.Skill(), asked)
		}
	})
	t.Run("a caster that knows its nukes holds when melee is not allowed", func(t *testing.T) {
		kit := botclient.ClassKit{Rotation: []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}}, Melee: botclient.MeleeUnderReserve}
		r := meleeFight(t, kit, Hooks{})
		r.know(windStrike)
		r.w.HoldSkill(windStrike, at(time.Hour))
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v, want nothing", a.Kind())
		}
	})
	t.Run("the MP rest the gap holds off keeps the rotation to a monster on the bot", func(t *testing.T) {
		kit := botclient.ClassKit{Rotation: []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}}}
		r := meleeFight(t, kit, Hooks{RestWithheld: func(time.Time) bool { return true }})
		r.know(windStrike)
		if a := r.c.Fight(mobID, now); a.Kind() == botclient.ActCast {
			t.Error("cast with the rest withheld and no attacker")
		}
	})
	t.Run("Ultimate Defense: no chase, a swing only in reach", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		r.w.Buffs = botclient.Buffs{botclient.SkillUltimateDefense: time.Time{}}
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v, want nothing", a.Kind())
		}
		r = meleeFight(t, botclient.ClassKit{}, Hooks{MeleeInRange: func(int32, time.Time) bool { return true }})
		r.w.Buffs = botclient.Buffs{botclient.SkillUltimateDefense: time.Time{}}
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActAttack {
			t.Errorf("= %v in reach, want the attack", a.Kind())
		}
	})
	t.Run("a target out of attempts is blacklisted", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		for i := range 3 {
			r.c.attempt(mobID, at(time.Duration(i)*time.Second))
		}
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold || !r.c.Blacklisted(mobID, now) {
			t.Errorf("= %v blacklisted %v, want nothing and a blacklist", a.Kind(), r.c.Blacklisted(mobID, now))
		}
	})
	t.Run("a target it stopped being allowed to fight is disengaged from", func(t *testing.T) {
		r := meleeFight(t, botclient.ClassKit{}, Hooks{})
		r.send(attackAction(mobID, Point{}, false), t0)
		r.w.Objects[mobID].Attackable = false
		r.mob(mob2ID, Point{X: 40})
		if a := r.c.Fight(mob2ID, now); a.Kind() != botclient.ActMove {
			t.Errorf("= %v, want the disengage step", a.Kind())
		}
	})
}

func mustDecode(t *testing.T, a Action) botwire.ClientPacket {
	t.Helper()
	p, err := botwire.DecodeClientPacket(a.Payload())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const strangerID = int32(0x10000020)
