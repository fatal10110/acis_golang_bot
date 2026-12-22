// Package combat is the engagement and casting half of the combat feature of
// the new brain (docs/new-brain.md sections 1, 4 and 5; #1157), the port of
// botclient's engage.go, cast_sight.go, rotation.go, finisher.go,
// restraint.go, undead.go and the castOn of support.go, with the helpers of
// combat_rules.go they call. It is layer 1 of the feature tree, after view,
// walk and errand: it imports botclient only through its exported surface
// (#1152), and facts, kit, view and walk below it.
//
// A Combat is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing: its methods return the packet a
// decision asks for, and the kernel's one send (the frame pacer and the
// writer) sends it and tells Combat through the sent hooks (AttackSent,
// CastSent, MoveSent). Every cast and attack it asks for is bound by the
// frame pacer (gateNone), the wait for the bot's own MagicSkillUse
// (castTimeout), the skill's reuse (World.HoldSkill) and, for a refused
// cast, castRefusedHold.
//
// What it needs from features above it, it takes as Hooks: each is a fact of
// the feature that owns it, and a nil one is that feature being off, which
// answers as the present brain does with the feature's mode off. The
// rules of the feature (critical, heal, outnumbered, attacked), the fight and
// the flee are the second half of the feature (hunter-combat-b), written in
// this package after this one.
//
// Every exported method is safe on a nil receiver and answers as a feature
// that is off.
package combat
