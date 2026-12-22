package botclient

import "time"

// What the new brain's loot package takes from kept code that stays
// unexported here (docs/new-brain.md section 6): when the bot last wrote its
// ground-pile line, which the Bot keeps across sessions. Accessors, no logic.

// GroundLogged returns the groundLogged of a botLink.
//
// groundLogged is when the bot last wrote its ground-pile line
// (groundLogTick): the next session's brain spaces its line from it.
func (b *botLink) GroundLogged() time.Time { return b.groundLogged }

// SetGroundLogged sets the groundLogged of a botLink.
func (b *botLink) SetGroundLogged(val time.Time) { b.groundLogged = val }
