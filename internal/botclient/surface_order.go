package botclient

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// OrderMoves are the moves a per-monster attack order is chosen from (#1605,
// charmodel.Lead), in the order a fight tries them (Step.Rank, then the
// list): rot's attack steps on the bot's target and its filler charge-up
// whose gates the model plays (weapon, MP, charges, the target's HP, a fresh
// target), for a bot wielding a weapon of datapack kind worn, with a shield
// or not, each skill as skill returns it. Without a spiritshot charged a
// spell is played with no shot. An attack step that is no opener
// may lead. at[i] is the index in rot of move i.
func OrderMoves(rot []Step, worn string, shield, spiritshot bool, skill func(id int32) (datapack.Skill, bool)) (moves []charmodel.Move, at []int) {
	// The attack pass goes before the filler pass.
	for _, filler := range []bool{false, true} {
		for i, s := range rot {
			switch {
			case s.Filler != filler,
				s.Target != TargetEnemy && !(filler && s.Target == TargetSelf),
				s.SelfHPBelow > 0, s.SelfHPAbove > 0, s.Within > 0, s.Beyond > 0, s.Attackers > 0,
				s.Idle, s.Spoil, s.Once, s.Undead, s.Debuff, len(s.Vs) > 0, s.PvP, s.Interrupt,
				s.Hold, s.Break, s.Peel, s.Sighted,
				len(s.Weapons) > 0 && !slices.ContainsFunc(s.Weapons, func(k string) bool {
					return k == "SHIELD" && shield || k != "SHIELD" && k == worn
				}):
				continue
			}
			sk, ok := skill(s.Skill)
			if !ok {
				continue
			}
			moves = append(moves, charmodel.Move{
				ID: s.Skill, Skill: sk,
				MinTargetHP: s.MinTargetHP, MPAbove: s.MPAbove, MPBelow: s.MPBelow,
				Charges: s.Charges, ChargeToMax: s.ChargeToMax,
				Opener: s.Opener, Leads: !filler && !s.Opener,
				Unshot: sk.Magic && !spiritshot,
			})
			at = append(at, i)
		}
	}
	return moves, at
}

// orderedRows are the behavior rows whose attack order is chosen per monster
// (#1605): the bow and dagger rows and the Tyrant's.
var orderedRows = []string{"RO", "ES", "AS", "TY"}

// OrderedRow reports whether class's attack order is chosen per monster.
func OrderedRow(class int32) bool {
	row, ok := charmodel.ClassRow(class, false)
	return ok && slices.Contains(orderedRows, row.ID)
}
