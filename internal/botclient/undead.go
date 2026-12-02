package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// Skill ids of the undead-only attacks the rows cast (Step.Undead; #975,
// #978): each of datapack target UNDEAD, which the server refuses on any
// other living target (handler/target/cast_rejection.go
// undeadCastRejection), and the Cleric line's self buffs the solo healer
// keeps up (data/xml/skills, data/xml/classes).
const (
	skillHolyStrike      int32 = 49
	skillMightOfHeaven   int32 = 1028
	skillDisruptUndead   int32 = 1031
	skillBerserkerSpirit int32 = 1062
)

// disruptUndead is Disrupt Undead on an undead target of the leader's
// (rows CL EO SO and their second professions): the oracles' and clerics'
// undead nuke from 20, ahead of Wind Strike, cast at its reuse.
var disruptUndead = Step{Skill: skillDisruptUndead, Target: TargetLeaderTarget, Undead: true}

// indexUndead are the NPC templates whose race is undead
// (datapack.NPC.Undead).
func indexUndead(npcs map[int32]datapack.NPC) map[int32]bool {
	out := make(map[int32]bool)
	for id, n := range npcs {
		if n.Undead {
			out[id] = true
		}
	}
	return out
}

// undeadOf reports whether NPC template npcID is undead; false for one the
// map lacks or without a map.
func (m *TravelMap) undeadOf(npcID int32) bool {
	return m != nil && m.undead[npcID]
}

// undeadSpot reports whether at least half of s's monsters by spawn count
// are undead.
func (m *TravelMap) undeadSpot(s *datapack.Spot) bool {
	var undead, all int
	for _, mob := range s.Monsters {
		all += mob.Count
		if m.undeadOf(mob.NPCID) {
			undead += mob.Count
		}
	}
	return all > 0 && 2*undead >= all
}

// undeadSpots are the cands that are undead spots (undeadSpot) when the
// bot hunts undead: its row prefers them (ClassKit.UndeadSpots) and it is
// in no party (owner decision on #975 and #978: a solo Cleric or Bishop
// prefers the undead spots of its level in reach). Nil otherwise.
func (b *Brain) undeadSpots(cands []spotCand) map[int]bool {
	if !b.build().Kit.UndeadSpots || b.world.Party.In() {
		return nil
	}
	out := make(map[int]bool)
	for _, c := range cands {
		if b.cfg.Travel.undeadSpot(&b.cfg.Spots.spots[c.i]) {
			out[c.i] = true
		}
	}
	return out
}
