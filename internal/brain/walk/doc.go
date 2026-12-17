// Package walk is the walker and the escape breaker of the new brain
// (docs/new-brain.md sections 1, 3 and 4; #1155), the port of botclient's
// walker*.go, water_escape.go, escape.go and swim_budget.go. It is layer 0
// of the feature tree: it sits below every feature and above view, kit and
// facts, and imports botclient only through its exported surface (#1152).
//
// A Walker is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing: GoTo and LeaveWater return the
// packet a decision asks for, and the kernel's one send (the frame pacer and
// the connection's writer) sends it and tells the walker through Sent.
//
// What the kernel calls, by place:
//
//   - BeginDecision before each decision, so the walk wake offers a time
//     only after a decision called GoTo.
//   - Observe in the template slot of every event kind's before list, ahead
//     of World.Apply (Reads names the kinds its switch reads).
//   - Sent in the sent list, after the pacer and the writer.
//   - WakeAt and SpendWake as the walk's wake source.
//   - Escape for the one /unstuck breaker every asking rule shares.
//
// The kernel wires the world the walker reads as it does for any brain
// (World.SetGround and SetWater from the navigation, the door table's
// reporter observing each event); New does none of it, so the walker's tests
// keep that order in their own driver.
//
// What the walker needs from features above it, it takes as Hooks: each is
// optional, and a nil one means the feature is off.
package walk
