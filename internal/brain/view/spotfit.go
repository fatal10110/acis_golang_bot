package view

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the spot fit and the spot value read of the party and the bot's class
// (docs/new-brain.md section 6: "first needed by spots").

// The class ids and skills of a healer row (rowHeals).
const (
	classHumanMystic    int32 = 10
	classElvenMystic    int32 = 25
	classDarkMystic     int32 = 38
	classCleric         int32 = 15
	classBishop         int32 = 16
	classProphet        int32 = 17
	classElvenOracle    int32 = 29
	classElvenElder     int32 = 30
	classShillienOracle int32 = 42
	classShillienElder  int32 = 43
	classOrcShaman      int32 = 50
	classWarcryer       int32 = 52

	skillHeal       int32 = 1011
	skillBattleHeal int32 = 1015
)

// RowHeals reports a skill list holding the heal of classID's row: 1011 Heal,
// 1015 Battle Heal or 1027 Group Heal for a human, elven or dark mystic, a
// Cleric, Elven Oracle or Shillien Oracle and the professions after them,
// 1229 Chant of Life for an Orc Shaman or Warcryer. No other row heals a
// party: an orc mystic's 1090 Life Drain heals only itself. It replaces
// rowHeals.
func RowHeals(classID int32, skills map[int32]botclient.KnownSkill) bool {
	known := func(id int32) bool { _, ok := skills[id]; return ok }
	switch classID {
	case classHumanMystic, classElvenMystic, classDarkMystic,
		classCleric, classBishop, classProphet, classElvenOracle, classElvenElder,
		classShillienOracle, classShillienElder:
		return known(skillHeal) || known(skillBattleHeal) || known(botclient.SkillGroupHeal)
	case classOrcShaman, classWarcryer:
		return known(botclient.SkillChantLife)
	}
	return false
}

// ClassBuffs are the Support kit buffs class's line puts on other members at
// level (CompileBuild's pick, its Replaces rule aside): what a buffer of that
// class casts on its party, for a bot that cannot read the member's persona. A
// buff tied to the caster's weapon is left out, as the member's weapon is not
// known. It replaces classBuffs.
func ClassBuffs(class, level int32) []botclient.Buff {
	line, _, ok := botclient.ProfessionKit(class)
	if base, isBase := datapack.BaseClass(class); !ok && isBase {
		line = botclient.LineKits[base]
	}
	var out []botclient.Buff
	for _, bf := range line.Buffs {
		memberBuff := !bf.Self && bf.Cubic == 0
		if bf.From <= level && (bf.Role == botclient.RoleNone || bf.Role == botclient.RoleSupport) && memberBuff && len(bf.Weapons) == 0 {
			out = append(out, bf.FromTable())
		}
	}
	return out
}

// MateRestrained reports whether bot member m of the party the bot leads (slot
// is its lead slot) is under restraint as the leader can tell it from the
// member's class, its persona and order unread: a Healer row or a class whose
// kit buffs other members (ClassBuffs), whose kit has no Spoil step (a spoiler
// hits), while the bot's own Persona.Party.Restrain, the persona default,
// stands for the member's. A member the hunt of the demand party the bot leads
// marks a non-hitter (PartyHunt.NonHitters, its own order's NonHitter, DH5) is
// under restraint whatever its class. It replaces Brain.mateRestrained.
func MateRestrained(p *botclient.Persona, slot botclient.Command, m *botclient.PartyMate) bool {
	if !p.Party.Restrain {
		return false
	}
	if slot.Hunt != nil && slices.Contains(slot.Hunt.NonHitters, m.Name) {
		return true
	}
	kit, _, ok := botclient.ProfessionKit(m.ClassID)
	if base, isBase := datapack.BaseClass(m.ClassID); !ok && isBase {
		kit = botclient.LineKits[base]
	}
	if slices.ContainsFunc(kit.Rotation, func(st botclient.Step) bool { return st.Spoil }) {
		return false
	}
	row, ok := charmodel.ClassRow(m.ClassID, false)
	return ok && row.Archetype() == charmodel.Healer || len(ClassBuffs(m.ClassID, m.Level)) > 0
}

// ShareLevel is the level whose drop share the bot's spot values take (the
// spot worth, the hunt value, the earn rate): the server pays a kill's drops
// and spoil by its highest attacker's level (HighestAttackerLevel), and a
// member under restraint never attacks a monster it outlevels by more than
// restraintGap (D59). So while the bot leads its bot party it is the highest
// level among the bot, unless its own order marks it a non-hitter, and its
// members not under restraint (MateRestrained), a player member counting as a
// hitter; the bot's own level when that leaves none and for a bot leading no
// bot party: a solo value is unchanged. It replaces Brain.shareLevel.
func ShareLevel(w *botclient.World, p *botclient.Persona, slot botclient.Command) int {
	own := int(w.Self.Level)
	if !LeadsBotParty(w, slot) {
		return own
	}
	hi := 0
	if !slot.NonHitter || !p.Party.Restrain {
		hi = own
	}
	for _, m := range w.Party.Members {
		if !slotNames(slot, m.Name) || !MateRestrained(p, slot, m) {
			hi = max(hi, int(m.Level))
		}
	}
	if hi == 0 {
		return own
	}
	return hi
}
