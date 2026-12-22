package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// TestOpponentRecord: what a player in sight gets in its record from
// CharInfo, RelationChanged and StatusUpdate.
func TestOpponentRecord(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	t1, t2, t3 := at(time.Second), at(2*time.Second), at(3*time.Second)
	r.feed(botclient.CharInfo{ObjectID: thirdID, Name: "scout", ClassID: 7, RHand: bowItem, PvPFlag: 2, ClanID: 5, AllyID: 6, Abnormal: 0x40, CP: 300, MaxCP: 400, CollisionRadius: 8}, t1)
	rec := r.p.Opponent(thirdID)
	if rec == nil {
		t.Fatal("no record on sight")
	}
	if rec.Tier != 1 || rec.Archetype != charmodel.Archer || rec.ClanID != 5 || rec.AllyID != 6 || rec.Abnormal != 0x40 || rec.CP != 300 || rec.MaxCP != 400 || !rec.SeenAt.Equal(t1) {
		t.Errorf("record %+v, want tier 1 archer, clan 5, ally 6, mask 0x40, CP 300/400 seen at %v", *rec, t1)
	}
	if got, ok := r.p.Archetype(thirdID); !ok || got != charmodel.Archer {
		t.Errorf("Archetype = %v %v, want an archer", got, ok)
	}
	if _, ok := r.p.Archetype(mobID); ok {
		t.Error("a creature with no record has an archetype")
	}
	if got := r.p.RadiusOf(thirdID); got != 8 {
		t.Errorf("RadiusOf = %v, want the decoded 8", got)
	}
	if got := r.p.RadiusOf(selfID); got != r.w.Self.CollisionRadius {
		t.Errorf("RadiusOf the bot = %v, want its own %v", got, r.w.Self.CollisionRadius)
	}
	if !rec.FlagBlinkAt.Equal(t1) {
		t.Errorf("blink at %v on a first sight blinking, want %v", rec.FlagBlinkAt, t1)
	}
	r.feed(botclient.CharInfo{ObjectID: thirdID, Name: "scout", ClassID: 7, PvPFlag: 2}, t2)
	if !rec.FlagBlinkAt.Equal(t1) {
		t.Errorf("blink moved to %v while still blinking", rec.FlagBlinkAt)
	}
	if row, _ := charmodel.ClassRow(7, false); rec.Archetype != row.Archetype() {
		t.Errorf("archetype %v without the bow, want %v", rec.Archetype, row.Archetype())
	}
	r.feed(botclient.RelationChanged{ObjectID: thirdID, PvPFlag: 1}, t2)
	if !rec.FlagBlinkAt.IsZero() {
		t.Error("blink kept once the flag is steady")
	}
	r.feed(botclient.RelationChanged{ObjectID: thirdID, PvPFlag: 2}, t3)
	if !rec.FlagBlinkAt.Equal(t3) {
		t.Errorf("blink at %v on turning to 2, want %v", rec.FlagBlinkAt, t3)
	}
	r.feed(botclient.StatusUpdate{ObjectID: thirdID, Set: botclient.StatusHP | botclient.StatusMaxHP, HP: 500, MaxHP: 1000}, t3)
	if rec.HP != 500 || rec.MaxHP != 1000 || !rec.SeenAt.Equal(t3) {
		t.Errorf("record HP %d/%d seen %v, want 500/1000 at %v", rec.HP, rec.MaxHP, rec.SeenAt, t3)
	}
	for _, tc := range []struct {
		class int32
		tier  int
	}{{0, 0}, {1, 1}, {2, 2}, {88, 3}} {
		if got := classTier(tc.class); got != tc.tier {
			t.Errorf("classTier(%d) = %d, want %d", tc.class, got, tc.tier)
		}
	}
	// The bot's own CharInfo is no opponent.
	r.feed(botclient.CharInfo{ObjectID: selfID, Name: "bot7"}, t3)
	if r.p.Opponent(selfID) != nil {
		t.Error("the bot has an opponent record of itself")
	}
}

// TestCharInfoWake: a player the bot fights whose flag or mask changed is
// reacted to within the PvP reaction delay; others are not.
func TestCharInfoWake(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, PvPFlag: 1, Pos: Point{X: 30}}, t0)
	if due := r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, PvPFlag: 1, Pos: Point{X: 30}}, at(time.Second)); !due.IsZero() {
		t.Errorf("an unchanged CharInfo woke the bot at %v", due)
	}
	r.w.Target = foeID
	if due := r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, PvPFlag: 1, Abnormal: 0x40, Pos: Point{X: 30}}, at(2*time.Second)); !inReaction(due, at(2*time.Second)) {
		t.Errorf("a changed mask of the bot's target woke the bot at %v", due)
	}
	r.feed(botclient.CharInfo{ObjectID: thirdID, Name: "third", Pos: Point{X: 30}}, t0)
	if due := r.feed(botclient.CharInfo{ObjectID: thirdID, Name: "third", Abnormal: 0x40, Pos: Point{X: 30}}, at(time.Second)); !due.IsZero() {
		t.Errorf("a changed mask of a player the bot does not fight woke the bot at %v", due)
	}
}

// TestRootSeenSeesTheMaskBefore: the guards' root hook is told of a CharInfo
// before the record takes its mask.
func TestRootSeenSeesTheMaskBefore(t *testing.T) {
	var before []int32
	var seen []int32
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{RootSeen: func(_ int32, rec *Opponent, abnormal int32, _ time.Time) {
		before, seen = append(before, rec.Abnormal), append(seen, abnormal)
	}})
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Abnormal: 0x200}, t0)
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Abnormal: 0}, at(time.Second))
	if len(before) != 2 || before[0] != 0 || before[1] != 0x200 || seen[0] != 0x200 || seen[1] != 0 {
		t.Errorf("root hook saw masks before %v and now %v, want [0 512] and [512 0]", before, seen)
	}
}

// TestWarMark: a RelationChanged with mutual war marks the player, a war's
// end clears every mark, and a CharInfo that shows it in another clan ends
// its own.
func TestWarMark(t *testing.T) {
	war := botclient.RelationChanged{ObjectID: foeID, Relation: mutualWar}
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 9}, t0)
	r.feed(war, t0)
	if !r.p.AtWar(foeID) || r.p.Opponent(foeID).Relation != mutualWar || r.p.Opponent(foeID).WarClan != 9 {
		t.Fatalf("record %+v after a war's relation, want the mark under clan 9", *r.p.Opponent(foeID))
	}
	r.feed(botclient.SystemMessage{ID: botclient.MsgWarAgainstS1Stopped}, at(time.Second))
	if r.p.AtWar(foeID) {
		t.Error("the mark outlived the war")
	}
	r.feed(war, at(2*time.Second))
	r.feed(botclient.SystemMessage{ID: botclient.MsgClanS1DecidedToStopWar}, at(3*time.Second))
	if r.p.AtWar(foeID) {
		t.Error("the mark outlived the war its clan ended")
	}
	r.feed(war, at(4*time.Second))
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 9}, at(5*time.Second))
	if !r.p.AtWar(foeID) {
		t.Error("a CharInfo in the same clan ended the mark")
	}
	r.p.Opponent(foeID).Kind = FightWar
	r.w.Target = foeID
	r.persona.PvP.FightWar = true
	if due := r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 10}, at(6*time.Second)); r.p.AtWar(foeID) || !inReaction(due, at(6*time.Second)) && !due.IsZero() {
		t.Errorf("a CharInfo in another clan: at war %v, woke at %v", r.p.AtWar(foeID), due)
	}
	if r.p.AtWar(0) || r.p.AtWar(thirdID) {
		t.Error("a player with no record is at war")
	}
}

// TestWarMarkEndsWithTheClan: the bot's own clan changing ends every war
// mark on the event that changes it.
func TestWarMarkEndsWithTheClan(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightWar: true}, zones{}, Hooks{})
	r.w.Clan.ID = 7
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClanID: 9, Pos: Point{X: 30}}, t0)
	r.feed(botclient.RelationChanged{ObjectID: foeID, Relation: mutualWar}, t0)
	if got := r.kind(foeID, t0); got != FightWar {
		t.Fatalf("kind = %d, want a war enemy", got)
	}
	r.w.Clan.ID = 0
	r.feed(botclient.StopMove{ObjectID: foeID, Pos: Point{X: 30}}, at(time.Second))
	if r.p.AtWar(foeID) || r.kind(foeID, at(time.Second)) != FightNone {
		t.Error("the mark outlived the bot's clan")
	}
}

// TestSightKept: summons' owners and radii are kept from NPCInfo, dropped on
// DeleteObject, and everything goes with the bot's own warp behind a loading
// screen, not with a correction in place.
func TestSightKept(t *testing.T) {
	var forgot, pets []int32
	all := 0
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{
		Forget:    func(id int32) { forgot = append(forgot, id) },
		ForgetPet: func(id int32) { pets = append(pets, id) },
		ForgetAll: func() { all++ },
	})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.summon(summonID, foeName, Point{X: 30}, 0, 0)
	r.mob(mobID, Point{X: 30})
	if r.p.OwnerName(summonID) != foeName || r.p.Owners()[summonID] != foeName || r.p.RadiusOf(summonID) != 9 {
		t.Errorf("owner %q radius %v of the summon", r.p.OwnerName(summonID), r.p.RadiusOf(summonID))
	}
	if len(pets) != 1 || pets[0] != mobID {
		t.Errorf("non-summon NPCInfo told the pets of %v, want the monster", pets)
	}
	// A summon's NPCInfo that is none now drops its owner.
	r.feed(botclient.NPCInfo{ObjectID: summonID, NPCID: 20001, Attackable: true, Pos: Point{X: 30}}, t0)
	if r.p.OwnerName(summonID) != "" {
		t.Error("the owner outlived the summon")
	}
	r.summon(summonID, foeName, Point{X: 30}, 0, 0)
	r.feed(botclient.DeleteObject{ObjectID: foeID}, t0)
	r.feed(botclient.DeleteObject{ObjectID: summonID}, t0)
	if r.p.Opponent(foeID) != nil || r.p.RadiusOf(foeID) != 0 || r.p.OwnerName(summonID) != "" || len(forgot) != 2 {
		t.Errorf("a deleted object stays: record %v, radius %v, owner %q, forgotten %v", r.p.Opponent(foeID), r.p.RadiusOf(foeID), r.p.OwnerName(summonID), forgot)
	}
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 10}, Fast: true}, at(time.Second))
	if r.p.Opponent(foeID) == nil || all != 0 {
		t.Error("a correction in place cleared the sight")
	}
	r.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 5000}}, at(2*time.Second))
	if len(r.p.Opponents()) != 0 || len(r.p.Owners()) != 0 || r.p.RadiusOf(foeID) != 0 || all != 1 {
		t.Errorf("a warp behind a loading screen left %d records, %d owners", len(r.p.Opponents()), len(r.p.Owners()))
	}
}

// TestCastSeen: a player's cast is its record's last cast and wakes the bot
// when it is at or by a player the bot fights; an offensive one at the bot
// counts as a hit.
func TestCastSeen(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 1, 0)
	r.player(thirdID, "third", Point{X: 30}, 0, 0)
	cast := func(caster, target int32) botclient.MagicSkillUse {
		return botclient.MagicSkillUse{CasterID: caster, TargetID: target, SkillID: windStrike, Level: 1, HitTime: 4 * time.Second}
	}
	if due := r.feed(cast(thirdID, thirdID), at(time.Second)); !due.IsZero() {
		t.Errorf("a cast of a player the bot does not fight woke the bot at %v", due)
	}
	due := r.feed(cast(foeID, selfID), at(2*time.Second))
	if !inReaction(due, at(2*time.Second)) {
		t.Errorf("a flagged player's cast at the bot woke it at %v, want a reaction", due)
	}
	if c := r.p.Opponent(foeID).LastCast; c.Skill != windStrike || c.Target != selfID || !c.At.Equal(at(2*time.Second)) || !c.Lands.Equal(at(6*time.Second)) {
		t.Errorf("last cast %+v, want %d at the bot landing at %v", c, windStrike, at(6*time.Second))
	}
	if !r.w.Attacking(foeID, at(2*time.Second)) {
		t.Error("an offensive cast at the bot did not count as a hit")
	}
	// A cast at a party member by a player wakes the bot.
	r.w.Party = botclient.Party{LeaderID: thirdID + 1, Members: map[int32]*botclient.PartyMate{thirdID + 1: {}}}
	r.feed(botclient.CharInfo{ObjectID: thirdID + 1, Name: "mate", Pos: Point{X: 30}}, at(3*time.Second))
	if due := r.feed(cast(thirdID, thirdID+1), at(3*time.Second)); !inReaction(due, at(3*time.Second)) {
		t.Errorf("a player's cast at a party member woke the bot at %v", due)
	}
	// A cast whose caster is gone from sight is none of the model's.
	if due := r.feed(cast(thirdID+7, selfID), at(4*time.Second)); !due.IsZero() {
		t.Errorf("a cast of a creature out of sight woke the bot at %v", due)
	}
	// A summon's cast goes to the guards' pet heal.
	var pet []int32
	r.p.Hooks().PetHealSeen = func(e botclient.MagicSkillUse, _ time.Time) { pet = append(pet, e.CasterID) }
	r.summon(summonID, foeName, Point{X: 30}, 1, 0)
	r.feed(cast(summonID, foeID), at(5*time.Second))
	r.feed(cast(thirdID, foeID), at(5*time.Second))
	if len(pet) != 1 || pet[0] != summonID {
		t.Errorf("pet heal seen for %v, want the summon alone", pet)
	}
}

// TestCastSeenHeals: the enemy healer the party's rule finds wakes the bot,
// by the cast and by the launch.
func TestCastSeenHeals(t *testing.T) {
	var cast []int32
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{HealSeen: func(caster, _, _ int32, targets []int32, _ time.Time) bool {
		cast = append(cast, targets...)
		return caster == foeID
	}})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.player(thirdID, "third", Point{X: 30}, 0, 0)
	if due := r.feed(botclient.MagicSkillUse{CasterID: foeID, TargetID: thirdID, SkillID: healSkill, Level: 1}, t0); !inReaction(due, t0) {
		t.Errorf("an enemy healer's cast woke the bot at %v", due)
	}
	if due := r.feed(botclient.MagicSkillUse{CasterID: thirdID, TargetID: foeID, SkillID: healSkill, Level: 1}, t0); !due.IsZero() {
		t.Errorf("another player's cast woke the bot at %v", due)
	}
	if due := r.feed(botclient.MagicSkillLaunched{CasterID: foeID, SkillID: healSkill, Level: 1, Targets: []int32{thirdID}}, t0); !inReaction(due, t0) {
		t.Errorf("a launch marking the enemy healer woke the bot at %v", due)
	}
	if due := r.feed(botclient.MagicSkillLaunched{CasterID: mobID, SkillID: healSkill, Level: 1, Targets: []int32{thirdID}}, t0); !due.IsZero() {
		t.Errorf("a launch of a creature out of sight woke the bot at %v", due)
	}
	if len(cast) != 3 || cast[0] != thirdID || cast[1] != foeID || cast[2] != thirdID {
		t.Errorf("heal seen for the targets %v, want each cast's target and the launch's, none for a creature out of sight", cast)
	}
}

// TestPartyHits: an Attack on a party member by a player is a reaction; the
// bot's own hit by one is not told by the party's rule.
func TestPartyHits(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{PartyStrike: func(attacker, target int32, _ time.Time) bool { return attacker == foeID && target == thirdID }})
	if due := r.feed(botclient.Attack{AttackerID: foeID, Hits: []botclient.AttackHit{{TargetID: selfID}, {TargetID: thirdID}}}, t0); !inReaction(due, t0) {
		t.Errorf("a hit on a member woke the bot at %v", due)
	}
	if due := r.feed(botclient.Attack{AttackerID: foeID, Hits: []botclient.AttackHit{{TargetID: selfID}}}, t0); !due.IsZero() {
		t.Errorf("a hit on the bot woke it at %v", due)
	}
	bare := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	if due := bare.feed(botclient.Attack{AttackerID: foeID, Hits: []botclient.AttackHit{{TargetID: thirdID}}}, t0); !due.IsZero() {
		t.Errorf("a hit with no party rule woke the bot at %v", due)
	}
}

// TestMoveOfAFoe: a player the bot fights moving wakes the bot, another does
// not.
func TestMoveOfAFoe(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 1, 0)
	r.player(thirdID, "third", Point{X: 30}, 0, 0)
	r.w.Target = foeID
	if due := r.feed(botclient.MoveToLocation{ObjectID: foeID, Dest: Point{X: 100}, Origin: Point{X: 30}}, t0); !inReaction(due, t0) {
		t.Errorf("a move of the target woke the bot at %v", due)
	}
	if due := r.feed(botclient.MoveToLocation{ObjectID: thirdID, Dest: Point{X: 100}, Origin: Point{X: 30}}, t0); !due.IsZero() {
		t.Errorf("a move of another player woke the bot at %v", due)
	}
}

// TestWakeSources: the reaction is due at the earliest of the model's own and
// every source added, and the event hook runs first.
func TestWakeSources(t *testing.T) {
	var order []string
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{Event: func(botclient.Event, time.Time) { order = append(order, "event") }})
	r.p.AddWake(func(botclient.Event, time.Time) time.Time { order = append(order, "late"); return at(time.Hour) })
	r.p.AddWake(func(botclient.Event, time.Time) time.Time {
		order = append(order, "soon")
		return at(50 * time.Millisecond)
	})
	r.p.AddWake(func(botclient.Event, time.Time) time.Time { return time.Time{} })
	if due := r.feed(botclient.StopMove{ObjectID: foeID}, t0); !due.Equal(at(50 * time.Millisecond)) {
		t.Errorf("reaction at %v, want the earliest source's %v", due, at(50*time.Millisecond))
	}
	if len(order) != 3 || order[0] != "event" {
		t.Errorf("calls %v, want the event hook first, then each source", order)
	}
	// A reaction of the model's own that is earlier than every source wins.
	due := r.feed(botclient.ExDuelEnd{}, at(time.Second))
	if !inReaction(due, at(time.Second)) && !due.Equal(at(50*time.Millisecond)) {
		t.Errorf("reaction at %v", due)
	}
}

// TestWhisperDropped: the bot's own auto-attack start drops the whispered
// duel waiting, another's does not.
func TestWhisperDropped(t *testing.T) {
	dropped := 0
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{WhisperDropped: func() { dropped++ }})
	r.feed(botclient.AutoAttackStart{ObjectID: foeID}, t0)
	r.feed(botclient.AutoAttackStart{ObjectID: selfID}, t0)
	if dropped != 1 {
		t.Errorf("whisper dropped %d times, want once", dropped)
	}
}
