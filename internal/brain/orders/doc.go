// Package orders is the panel orders feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157), the port of botclient's command.go and of the
// orders half of mailbox.go: the commands a GM whispers to the bot or the
// control panel gives it (stay, go, follow, assist, leave, logout, lead, join,
// unparty and the whispered invite me, craft, join, duel and abandon), the
// authority's check of a whisper, the standing order that survives a
// reconnect, and the rules "command" and "stay" that send what an order asks.
// It is layer 1 of the feature tree, after view, combat, spots and chat, and
// imports botclient only through its exported surface (#1152).
//
// An Orders is owned by the brain's goroutine, like the world it reads: the
// mail arm, the verdict arm, the event arm, the wake and the send hooks all run
// there. It starts no goroutine. The authority's database check runs on its
// own worker and answers on the verdicts channel the kernel owns.
//
// Pacing: the orders send three frames, each through the kernel's one send
// (the frame pacer and the writer). A whisper (Say2 Tell) keeps the chat gate
// (chatGap), because whispers have no server gate of their own (acis_golang
// network/chat.go chatTell, which echoes the line to the sender as "->Name");
// the party withdrawal (RequestWithdrawParty) and the stop of a walk
// (MoveBackwardToLocation) have no gate but the connection's frame bucket. A
// withdrawal is sent only from a party: the server answers none from a bot in
// no party (network/partymatch.go withdrawParty). The reply waits in a single
// slot, so a command sends at most one whisper and one withdrawal.
//
// What the orders need from features above them, they take as Hooks: each is a
// fact or a call of the feature that owns it, and a nil one is that feature
// off, which answers as the present brain does with the feature off. What the
// features above read of the orders are the exported methods (Followed,
// Assisted, Following, Staying, Whispered, Standing, Withdrawing, Replying) and
// what they write is Reply and Withdraw.
//
// Every exported method is safe on a nil receiver and answers as a feature that
// is off.
package orders
