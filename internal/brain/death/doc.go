// Package death is the death feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157), the port of botclient's death.go,
// deathbreaker.go, deathlog.go, deathtrail.go and the rule "dead" of rules.go:
// what a dead bot does (answer a resurrection offer, wait for one while a
// party member lives to raise it, restart at the village by its persona's
// death policy), the records of its death and its revival, the trail of the
// life the record reads, the repeated-death breaker the spots are claimed by,
// and the watch on the party leader the bot follows (rule "leader", whose row
// the party feature supplies). It is layer 1 of the feature tree, after view,
// combat, spots, orders and pvp.
//
// A Death is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine; the one frame a decision asks for comes back from Rule
// or Leader, and the kernel's one send (the frame pacer and the writer) sends
// it and runs the hooks of a sent frame (RestartSent, DlgAnswerSent,
// EscapeSent, ScrollSent). Pacing: a restart is spaced by restartRetry and the
// frame bucket, a resurrection answer goes once per offer, /unstuck is bound
// by the walker's one breaker (three asks in ten minutes, none after a landing
// the bot asked), escapeRetry and the server's petition refusal, the leader
// whisper goes once per loss through the chat gate (Deps.Allow), and a
// sit/stand toggle is bound by the toggle's settle window the kernel shares.
//
// What it needs from the party it takes as Hooks: each is a fact of the feature
// that owns it, and a nil one is that feature off, with its answer in Hooks.
// What the features above read of it is Shuns (farming), Watch and its
// writers (party, supplytrip), Bars and Broke (spots, which the entry hands
// them as Hooks.DeathBars and Hooks.DeathsBroke) and ResetWatch (orders'
// Hooks.DropWatch, which the entry sets). Trip comes before death in the layer
// order and cannot read it: death sets trip's Hooks.LeaderTeleported from
// Watch().Teleported (in the entry once the trip feature is on main, else in
// trip's, whichever lands second).
//
// Every exported method is safe on a nil receiver and answers as a feature
// that is off.
package death
