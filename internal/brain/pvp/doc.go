// Package pvp is the PvP guards feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157): the port of botclient's
// pvp_world.go, pvp_layer.go, pvp_area.go and pvp_sighted.go, then of
// pvp_guards.go, pvp_breakoff.go, pvp_karma.go, pvp_summon.go, pvp_counters.go
// and the cast order of pvp_layer.go, then of pvp_ground.go, pvp_cpstock.go, the
// mix table of pvp_gear.go and the row table of pvp_layer.go. It is the world
// model of the players in sight (the opponent records, the owners of the
// summons, the collision radii, the war marks, the duel), MayFight's fight
// rule with the rule that matched (docs/pvp/targets.md), the arenas, the
// area and pole bystander rule, the PvP layer's record of the bot's casts,
// and the sighted buff, then the guards against accidental karma, the CP potions,
// the cures and the break-off, PK mode, the avoid list and the karma ground, the
// summons' stand-in, the counters and the PvP cast order combat runs against a
// player (PvPCast), and the last third: the duel's ground (DuelGround, DuelHeld,
// DuelGroundStop), the CP stock (CPShort, CPLack) and the mix table and the PvP
// row table the gear model and the engage estimate weigh by (MixRows, PvPRows).
// It is layer 1 of the feature tree after combat, spots and usemeter, and imports
// botclient only through its exported surface (#1152).
//
// A Pvp is owned by the brain's goroutine, like the world it reads. It starts
// no goroutine. The only frames it asks for are the pole wielder's walk (PoleReposition, one
// MoveBackwardToLocation, held until the bot reached the last stand point or a
// swing time passed, through the kernel's frame pacer) and the sighted buff
// (SightedBuff, one cast through combat's CastOn, bound by the cast timeout,
// the skill's reuse and the frame pacer); the kernel's one send sends them.
//
// What it needs from features above it and from the modes (the olympiad, the
// duels, the siege, the arena trip, player hunting and partypvp) it takes as
// Hooks: a nil one is that feature off, with the answer the comment on the field
// gives. What the features above read of it is
// exported: the fight rule (Fight, FightKind), the duel (Duel, InDuel,
// DuelFoe, DuelFoeOf), the arenas (SameArena, InArena), the bystander rule
// (Bystander, RadiusOf), the opponent records (Opponent) and the owners
// (OwnerName), the CP stock, the aggro discs, the mix and the row table.
//
// Every exported method is safe on a nil receiver and answers as a feature
// that is off.
package pvp
