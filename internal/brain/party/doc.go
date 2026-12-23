// Package party is the party feature of the new brain (docs/new-brain.md sections
// 1, 4 and 5; #1162), the port of botclient's partylead.go, partyslot.go,
// partyplayers.go, partycall.go and the command channel's rule of channel.go.
// This base holds the lead side, with no entry yet: the party's one value, its
// dependencies and hooks, and
//
//   - the lead: rule "party" (Rule) sends a lead bot's invitations one at a time
//     and its oustings, and runs a join bot's handover to its players; the
//     handler "partyLead" (LeadEvent) ends the invitation in flight on its
//     answer or refusal and notes who left (docs/parties/leader.md);
//   - the slot: what the panel's lead and join set (SetSlot), the clearing of it
//     (ClearSlot, Unparty, ClearJoin) with the leaving of its party, the
//     player-led-party rule (SlotEvent) and the spot given back on a join
//     (SpotJoin) (docs/parties/orders.md, members.md);
//   - the players: a player's whispered join and invite me (HeardJoin, InviteMe)
//     and the handover of a bot party to a player (docs/parties/players.md);
//   - the call: why the preset holds the bot out of its farming phase (Call), and
//     the leader's carry trip (CarryTrip), which status publishes;
//   - the channel: rule "channel" (ChannelRule) keeps the bot's command channel
//     known.
//
// follow.go and spots.go fix the shape of the other two sides, which party-follow
// and party-spots fill in files of their own.
//
// What bounds each sender: one RequestJoinParty in flight (LeadPolicy.InviteWait,
// or its answer), one RequestOustPartyMember per decision, one
// RequestChangePartyLeader per LeadPolicy.HandoverWait for at most HandoverFor,
// the channel's asks ChannelAskGap, ChannelRetry and ChannelRefresh apart, the
// join replies LeadPolicy.JoinReplies an hour and the chat gate; every frame goes
// through the kernel's pacer (Deps.Allow) and its one send, and the server gates
// none of them beyond the frame limits. No new frame, no new limit.
//
// A Party is owned by the brain's goroutine, like the world it reads. It starts no
// goroutine and sends nothing itself: a rule returns the one frame it asks for and
// the kernel's one send sends it. Every exported method is nil-safe: a nil *Party
// is the party off (docs/new-brain.md section 1).
package party
