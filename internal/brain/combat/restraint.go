package combat

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// restraintGap is how far above a monster's level a bot under restraint may
// stand and still hit it: one whose level + restraintGap is below the bot's is
// left to the party's hitters (D59). The server pays a monster's drops by its
// highest attacker's level (HighestAttackerLevel, as dropShare reads it), and
// records an attacker for a physical hit or an offensive cast, root and sleep
// included, never for a heal or a buff (server npc/hostile.go RecordAttacker,
// called from cast/effects.go).
const restraintGap = 5

// UnderRestraint reports whether the bot is under restraint (D59,
// Persona.Party.Restrain): in its own bot party, either its party order marks
// it a non-hitter (Command.NonHitter), or it is a member not leading that is
// the party's healer (SelfHealer) or a buffer (BuffsMembers) and no spoiler:
// Spoil records its caster, so a spoiler is a hitter. Off: no.
func (c *Combat) UnderRestraint() bool {
	if c == nil || !c.p.Party.Restrain || !view.InBotParty(c.w, c.slot()) {
		return false
	}
	if c.slot().NonHitter {
		return true
	}
	if view.Leading(c.w) || slices.ContainsFunc(c.kitOf().Rotation, func(st botclient.Step) bool { return st.Spoil }) {
		return false
	}
	return c.hooks.SelfHealer != nil && c.hooks.SelfHealer() || c.hooks.BuffsMembers != nil && c.hooks.BuffsMembers()
}

// Restrained reports whether restraint holds the bot's offensive casts and
// hits off id: id is a monster whose level + restraintGap is below the bot's
// while it is under restraint. A monster of a template the travel map lacks
// (level 0) or a player never is. Off: no.
func (c *Combat) Restrained(id int32) bool {
	if c == nil || !c.w.Monster(id) {
		return false
	}
	lvl := c.travel.LevelOf(c.w.Objects[id].NPCID)
	return lvl > 0 && int32(lvl)+restraintGap < c.w.Self.Level && c.UnderRestraint()
}
