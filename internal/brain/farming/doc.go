// Package farming is the farming feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157), the port of botclient's farm.go: rule "farm",
// which a bot that arrived at its spot and stands out of combat answers with
// the creature it attacks, and farmTarget, which names it (the attackers it
// may fight first, then its target while it is a farm target, then the nearest
// farm target) and which spots reads as Hooks.FarmTarget. With no farm target
// the bot idles at the spot until Persona.Spots.Idle has run out and then
// moves on and avoids the spot for AvoidFor. It is layer 1 of the feature
// tree, after spots, servitor, pvp and death.
//
// A Farming is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing itself: the rule returns the one frame
// it asks for and the kernel's one send (the frame pacer and the writer) sends
// it. What bounds the sender: the select and the attack are combat's Fight,
// one frame per decision through the frame bucket, and the stand-up of a bot
// that sat down idling is the sit/stand toggle every feature shares, bound by
// its settle window.
//
// It owns the idle stretch (idleSince and idleSeen of the present spotVisit):
// spots tells it when the bot arrived at a spot (Arrived: the stretch ends)
// and when it gave it up (Left: the stretch and its last decision are
// forgotten), through spots' Hooks, which the entry sets. What it reads of the
// features around it goes down: spots (Farm, Spot, MoveOn), combat
// (Attackers, MayFight, Restrained, Fight), servitor (UpkeepBlocks,
// FreshPull), pvp (Duel) and death (Shuns). What it needs from the party it
// takes as Hooks.Gathering, whose off answer is false.
//
// Every exported method is safe on a nil receiver and answers as a farming
// that is off.
package farming
