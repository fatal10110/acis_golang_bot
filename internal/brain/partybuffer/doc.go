// Package partybuffer is the party buffer of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1162), the port of botclient's party_buffer.go and of
// the assist plan of support.go. A bot party's buffers stay with their party so
// its buffs never lapse (#949, docs/parties/members.md "Buffers"): a buffer
// member holds its own errands out of town (Stays), the leader and the pulling
// members hold fresh pulls while a buffer is behind or a buff of one is due
// (SlotBuffsDue, BuffHold, which party calls), the buffer walks to a due member
// out of its reach (rule "buff reach", BuffReach) and renews between swings in a
// long fight (rule "combat rebuff", CombatRebuff).
//
// It also keeps the assist plan, the creature the party leader last attacked
// (LeaderHit, AssistTarget, Target, Drop, the plan's own alarm Due and Spend),
// and the facts of the buffer that the features below read through their hooks:
// BuffsMembers and AssistTarget (combat), BuffsMembers, RebuffCost and
// LeaderEngaged (rest), BuffsMissing and BuffsLapsed (status), MateAt (buffs),
// DropPlans and Target (orders). The record of the buffs lapsed, the one handler
// before Apply (LapseEvent), counts them on the bot's metrics.
//
// What bounds each sender. A cast is combat's CastOn through the buffs' step
// (Buffs.KitRebuff): one at a time, the skill's reuse, the frame pacer, and each
// buff on each target at most every buffRetry (Buffs.BuffedAt). A walk is the
// walker's GoTo, one segment per decision through the pacer, toward a member
// out of reach, and a walk that ends unreachable holds the next for buffRetry.
// No new frame, no new limit.
//
// Row "assist" and the defended target are party's (the play table gives the
// row to the party feature): this package keeps the plan and party's row reads
// it through Target and AssistTarget.
//
// A PartyBuffer is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing itself: a rule returns the one frame it
// asks for and the kernel's one send sends it.
package partybuffer
