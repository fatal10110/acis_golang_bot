package botclient

import "time"

// What the new brain's crafting package takes from kept code that stays unexported here
// (docs/new-brain/crafting.md, #1164): the chat log's cap, the craft order's words, the
// crafter's last cycle end the Bot keeps across sessions and the cap of the craft order
// lines. Wrappers and names, no logic of their own.

// CraftCommandCap is how many craft order lines (an order's answers and a finished GM
// order's announcements) wait to be said at most, and how many orders of one clan may be
// open from a leader or a GM at once (craftCommandCap).
const CraftCommandCap = craftCommandCap

// CraftMaxCount bounds the count of a craft order (craftMaxCount).
const CraftMaxCount = craftMaxCount

// Full reports whether p's Total of lines the bot said is reached at now (full): a craft
// order's answer and announcement count in it.
func (l *ChatLog) Full(now time.Time, p *ChatPolicy) bool { return l.full(now, p) }

// Count counts a line the bot said at now in p's Total (count): a craft order's answer or
// announcement, which is no reply to a sender.
func (l *ChatLog) Count(now time.Time, p *ChatPolicy) { l.count(now, p) }

// Item returns the item name a craft order names, "" for a command that is no craft order
// or one that names none (command.item).
func (c command) Item() string { return c.item }

// Count returns the count a craft order names, 0 for one out of 1 to the order cap
// (command.count, parseCraft).
func (c command) Count() int64 { return c.count }

// CraftEnded is what the crafter keeps of its last cycle across sessions (craftEnded): how
// it ended, and until when a tripped breaker holds the next check. The Bot keeps it in its
// link (botLink.Crafter, SetCrafter).
type CraftEnded = craftEnded

// NewCraftEnded is the cycle end last with a hold on the next check until holdUntil, the
// zero time for none.
func NewCraftEnded(last CraftCycleEnd, holdUntil time.Time) CraftEnded {
	return craftEnded{last: last, holdUntil: holdUntil}
}

// Last returns how the last cycle ended.
func (e craftEnded) Last() CraftCycleEnd { return e.last }

// HoldUntil returns until when a tripped breaker holds the next check, the zero time for
// none.
func (e craftEnded) HoldUntil() time.Time { return e.holdUntil }
