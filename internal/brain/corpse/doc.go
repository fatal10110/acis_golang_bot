// Package corpse is the corpse-casts feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; docs/servitors.md section 6; #1157), the port of
// botclient's corpse.go: the corpses of the monsters the bot's kit may cast on
// while their window lasts, and rule "corpse", which casts the row's corpse
// summon, its corpse drain or Corpse Burst on the nearest one that falls in
// reach. It is layer 4 of the feature tree, after combat, spoil and pvp, and
// imports botclient only through its exported surface (#1152).
//
// A Corpse is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing itself: the rule returns the one frame
// it asks for and the kernel's one send (the frame pacer and the writer) sends
// it, then tells combat through CastSent. What bounds each sender: the select
// and the cast take the connection's frame bucket, and a cast waits for its
// MagicSkillUse or combat's castTimeout, then the skill's own reuse (20 s), so
// at most one corpse cast is in flight; no new limit.
//
// It has no Hooks and the entry sets none on the features below it: what it
// reads goes down, to combat (Attackers, CastReady, CastPending, LastCast,
// CastReach, CastAnswered), spoil (Spoiled, which leaves a spoiled corpse to
// the sweep), pvp (Bystander and RadiusOf) and view (SkillData and
// SummonFrom, the one function of the corpse summon's pick). The kit's corpse
// casts are botclient's CorpseKit.
package corpse
