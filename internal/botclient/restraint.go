package botclient

import "slices"

// restraintGap is how far above a monster's level a bot under restraint
// may stand and still hit it: one whose level + restraintGap is below the
// bot's is left to the party's hitters (D59). The server pays a monster's
// drops by its highest attacker's level (HighestAttackerLevel, as dropShare
// reads it), and records an attacker for a physical hit or an offensive
// cast, root and sleep included, never for a heal or a buff (server
// npc/hostile.go RecordAttacker, called from cast/effects.go).
const restraintGap = 5

// underRestraint reports whether the bot is under restraint (D59,
// Persona.Party.Restrain): in its own bot party (inBotParty), either its
// party order marks it a non-hitter (Command.NonHitter), or it is a member
// not leading that is the party's healer (selfHealer) or a buffer
// (buffsMembers) and no spoiler: Spoil records its caster, so a spoiler is
// a hitter.
func (b *Brain) underRestraint() bool {
	if !b.persona.Party.Restrain || !b.inBotParty() {
		return false
	}
	if b.cfg.link.party.NonHitter {
		return true
	}
	if b.leading() || slices.ContainsFunc(b.build().Kit.Rotation, func(st Step) bool { return st.Spoil }) {
		return false
	}
	return b.selfHealer() || b.buffsMembers()
}

// restrained reports whether restraint holds the bot's offensive casts and
// hits off id: id is a monster whose level + restraintGap is below the
// bot's while it is under restraint. A monster of a template the travel map
// lacks (level 0) or a player never is.
func (b *Brain) restrained(id int32) bool {
	if !b.world.monster(id) {
		return false
	}
	lvl := b.cfg.Travel.levelOf(b.world.Objects[id].NPCID)
	return lvl > 0 && int32(lvl)+restraintGap < b.world.Self.Level && b.underRestraint()
}
