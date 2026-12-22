// Package buffs is the buffs feature of the new brain (docs/new-brain.md
// sections 1 and 5; #1157), the port of botclient's buffpotion.go and of the
// rebuff row of support.go: rule "rebuff", which puts the kit's buffs up out of
// combat, and rule "buffpotion", which drinks the build's buff potion. It sits
// below pvp and the party and reads combat, rest, servitor, spots and the use
// meter, and view.
//
// The rebuff row runs in the present order: the combat toggles left on are
// turned off, the Idle steps are cast, then the Sighted PvP step (pvp's
// SightedBuff, which pvp sets through Hooks.Sighted, since pvp is above), the
// servitor's buff, and the kit buffs (KitRebuff). The record of the buffs the
// bot cast, per buff and target, is buffs'; pvp's sighted step and the party
// buffer read it through BuffedAt.
//
// What bounds each sender. A kit buff goes out once per buff per target per
// buffRetry, one cast at a time through combat's CastOn (the wait for the bot's
// own MagicSkillUse, the skill's reuse, the frame pacer). A buff potion is one
// UseItem, then none for buffPotionWait unless its effect shows, out of combat
// only; the server's own reuse of it is 500 ms.
//
// A Buffs is owned by the brain's goroutine, like the world it reads. It starts
// no goroutine and sends nothing itself: a rule returns the one frame it asks
// for and the kernel's one send sends it, then tells it through Sent.
package buffs
