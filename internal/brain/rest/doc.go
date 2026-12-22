// Package rest is the rest feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157, #1370), the port of botclient's rest_levels.go,
// rest_party.go, rest_causes.go and the rule "rest" of rules.go: out of combat
// with HP or MP low the bot sits until the resources it sat for are back, then
// stands, by the build's thresholds. It is layer 1 of the feature tree, after
// view, combat and spots, and imports botclient only through its exported
// surface (#1152).
//
// A Rest is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing itself: Rule returns the one frame a
// decision asks for, the sit/stand toggle (RequestActionUse id 0, the server's
// requestChangeWaitType) or combat's sit-down cast, and the kernel's one send
// (the frame pacer and the writer) sends it. It is bound by the settle window
// of the toggle (kit.ToggleSettle, one toggle in flight: a second would undo
// the first), which it takes from the kernel and shares with every feature
// that stands the bot up.
//
// What it needs from features above it, it takes as Hooks: each is a fact of
// the feature that owns it, and a nil one is that feature being off, which
// answers as the present brain does with the feature's mode off. What the
// features above read of it is Withheld, Resting and Keep.
//
// Every exported method is safe on a nil receiver and answers as a feature
// that is off.
package rest
