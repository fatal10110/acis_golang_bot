package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the new brain's death package takes from kept code that stays
// unexported here (docs/new-brain.md section 6): readers of the creature that
// last hit the bot and the negate kind of a skill. Wrappers, no logic of their
// own.

// ID is the object id of the creature that last hit the bot this life, 0 for
// none.
func (h lastHit) ID() int32 { return h.id }

// NPC is its NPC template id, 0 for a player or one not in sight.
func (h lastHit) NPC() int32 { return h.npc }

// Ago is how long before now the hit landed, to the precision the death
// records give ("9.8s"); "" for no hit.
func (h lastHit) Ago(now time.Time) string { return h.ago(now) }

// DotKind is the negate kind of s, POISON or BLEED, or "" for neither
// (dotKind).
func DotKind(s datapack.Skill) string { return dotKind(s) }
