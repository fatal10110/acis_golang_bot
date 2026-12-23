# Party-matching rooms (#438)

A partyless support bot volunteers for the party-matching rooms (Alt+L) opened near it: it asks to
enter a room, or accepts a room leader's invitation into one, then waits there for the leader's
party invitation, which it answers as any invitation. Entering a room is not entering the party: the leader still invites
(`RequestJoinParty`). The bot never invites anyone here, so D29 (a bot invites only its assigned
bots and the players who whisper `join`) is untouched.

Code: `internal/botclient/partymatch.go`, rule `rooms`. Server:
`internal/gameserver/network/partymatch.go`, `partymatch/partymatch.go`,
`network/clientpackets/partymatch.go`, `network/serverpackets/partymatch.go`.

## Who volunteers

A bot whose persona sets `RoomPolicy.Join` (on in `DefaultPersona`, so the `support` preset; off in
`TownPersona`), plays `RoleSupport` or is stranded ([stranding](#stranding), #946: any role, the
`farmer` and `pvp` presets included), has a `JoinParty` hook, and runs in a process with a claim
table (`PartyClaims`, every `bots` run). It must be alive, out of combat, in no party, without a
party slot (a bot party's members join their organizer's party), without an open invitation, holding
no other claim, and on no errand or trip (`onErrand`).

## Steps

1. **List** every `ListEvery` (default 2 min, plus up to half again at random; the first one a
   random part of it after the bot may first volunteer, at once for a stranded bot): `RequestListPartyWaiting` (`0x6f`: `Auto`
   1, `Location` -2 NearMe, `LevelMode` 0 LevelsMine). The server puts the bot on its waiting list
   and answers `PartyMatchList` (`0x96`) with the rooms whose leader stands in the bot's world
   region, whose level range holds its level and that are not full.
2. **Pick** the first room, not the bot's, that has a place and fits its level, whose leader is not
   in the bot's retry list nor leads a party the bot left as stranding it ([stranding](#stranding)),
   and either:
   - whose leader is a GM the bot knows (`Authority.knowsName`: a commander or a GM a database check
     confirmed, in sight or a known sender), and fewer bots of the process asked to enter it than
     the room has free places (`MaxMembers - Members` of the bot's list; `PartyClaims.claimRoom`), or
   - whose leader is a player (no name with the bot marker: bot parties are the organizer's) the bot
     claims in the claim table (one bot per leader, as for invitations).
3. **Join**: `RequestJoinPartyRoom` (`0x71`: room id, -2, 0). Entering answers `PartyMatchDetail`
   (`0x97`) and takes the bot off the waiting list; a refusal (full, level, no such room) is system
   message 1413; a bot off the waiting list hears nothing. A bot that entered a GM's room counts
   among its members and no longer among the bots asking to enter it.
4. **Wait** `Wait` (default 2 min) for the leader's `AskJoinParty`; rule `prompt` answers it through
   the persona's `JoinParty`, whose claim the bot already holds. The claim's 15 s lapse
   (`tidyPartyClaim`) skips the room join's leader while it waits.
5. **Leave**: a list with no room to pick, or an unanswered list (5 s), ends in
   `RequestExitPartyMatchingWaitingRoom` (`d0:0017`, no body, no answer). A refusal also exits; a
   wait that runs out leaves the room (`RequestWithdrawPartyRoom`, `d0:0003`: room id, an unused
   int). Both give the claim back and put the leader in the retry list for `Retry` (default 15 min);
   the next list waits a whole `ListEvery`. A room closed on the bot (`ExClosePartyRoom`, `fe:000f`)
   ends in an exit too, as the server may have put it back on the waiting list.
   A bot in the room that joins a party its leader does not lead (it took another invitation)
   withdraws too: the server takes a room member out only when it leaves its party.

## Room invitations

A room leader may invite the bot into its room (`RequestAskJoinPartyRoom`, `d0:0014`): the server
sends the bot `ExAskJoinPartyRoom` (`fe:0034`, the requester's name), which holds the bot's one
request slot (shared with party, trade, duel and friend requests) for 15 s
(`request.RequestTimeout`). Rule `prompt` answers it with `AnswerJoinPartyRoom` (`d0:0015`, int32
1 accepts, 0 declines), so no fight holds it past its lapse:

1. **Decide** once per invitation: accept when the bot may volunteer (as above, apart from the list
   cadence and list turn), keeps no store, asked to enter no room and is in none, did not leave the
   requester's party as stranding it ([stranding](#stranding)), and the persona's `JoinParty`
   accepts the requester. A known GM passes through `Authority.Hooks` and takes no
   claim; a player is claimed for the bot, so a player's room still gets one bot. Decline otherwise.
2. **Re-list**: the server enters an accepting bot only while it is on the waiting list
   (`partymatch` `JoinNotWaiting`, silent), so a bot off it sends `RequestListPartyWaiting` first,
   taking a list turn; the rule picks nothing from that list's answer.
3. **Answer** 1 on the next tick. With no list turn within 10 s of the invitation
   (`roomInviteLast`), the bot declines and gives the claim back: an invitation left to lapse
   would keep the slot busy for the leader's party invitation.
4. **Wait** as after a join, with the requester as the room's leader. A refusal (1413: full, or a
   level out of range) puts the requester in the retry list and exits the waiting list.

## Stranding

A room names no spot: `PartyMatchList` carries only the region its leader opened it in, and the bot
lists only its own region's rooms (NearMe), so where a party hunts is known only once its leader
moves there (#933, after #915; code `internal/botclient/partystrand.go`).

- **Stranded.** A bot in no party is stranded where it stands while it holds no spot and is on no
  trip and its latest spot pick found none of its level in walking reach and no trip its adena pays
  (`noSpotNone`, `noSpotRoute` when every far walk was unsafe) or none on the map that fits it
  (`noSpotUnfit`); `Status.Stranded`. It gets out through a party (#946, owner decision): it
  volunteers for the rooms whatever its role and lists at once, and the organizer gives it first to a
  bot party whose leader is above it ([composition](composition.md#grouping)), a `pvp` bot too
  (#957). With no party it
  stays in town, alive, its reason on the panel (`no_spot`). A `town` bot weighs 0 and opens no
  room (`Rooms.Join` false), yet the organizer carries it all the same (#1045): it gives the stranded
  bot to a leader and the leader invites it, in its farming spell (its town spell, `PartyCall`, holds it out).
- **Carried.** A bot that joins a party stranded (on the party window that puts it in one) is
  carried until that party ends (a leader change resets the party windows, `PartySmallWindowDeleteAll`
  then `PartySmallWindowAll`; a party back within 2 s keeps the carry): the stay rule below never takes it out, its bot leader's gatekeeper
  trip asks it the fee only, not the way back, and a bot leader carrying one (`carrying`) has the
  fee handed to it before the jump (#970, owner decision; the gatekeeper takes each member's own
  fee, `gatekeeper.go` `Teleport`): the leader plans its trip as any leader, and before it walks to
  the gatekeeper it calls the fare of each carried member whose adena is short of the path's fees,
  a debt on the claim table (`PartyClaims.fares`; no whisper, D29). A bot of the party with adena to
  spare past the path's fees and its own way back from the landing (`wayBack`), the leader first in
  practice, takes it (rule `fare`, ahead of `leader` and `follow`), walks within 100 of the member
  and hands the missing adena over by one trade: one adena row, its confirm first (walking back
  within 100 of a member that stands past the trade's range by then: the server cancels no trade
  for a move, but refuses a confirm out of range); the member
  accepts only its giver's request, offers nothing, takes adena only and confirms after it (both
  within the server's 150, `network/trade.go` `handleTradeDone`). Once every carried member holds the
  fees the party jumps together. A giver hands the debts over one after another, so a debt nobody
  takes in 15 s while no giver holds one unsettled (the wait restarts at each settled fare), a
  refused or unsettled trade, or a call not paid in 2 min a debt ends the trip: for 10 min the leader plans none and takes the far walk to a spot
  of the band on a route safe for its lowest member (`claimFar`), else farms what is in reach.
  Pacing: one trade request per debt (the server's request slot, 15 s, bounds its answer), one add
  and one confirm a side, at most one call per 10 min after a failure. The carry and each carried
  bot's adena are shared through the process's claim
  table (`PartyClaims.carried`, by character name) for the leader to read, and reaches the organizer
  as `Status.Carried` (in the party, #957), which keeps a carried `pvp` member in its bot party.
  While carried a bot starts no hunt, own challenge, duel, arena trip or siege, and answers every
  duel no: its PvP rules would pull it away from the party leading it out (#957). It still fights
  back. A room's leader level is
  not in `PartyMatchList`; the room's range, which the server enforces, is the player's band.
- **Stay.** A living member of any party below its leader's level (by the party window) and not carried, whose
  leader is no GM it knows, leaves the party once the leader stands, in sight or at its last
  `PartyMemberPosition`, where the member would be stranded (#1225): its walk home ends at the
  travel-map town nearest the leader, and a death there restarts it at the town of that place's
  restart point (`escapeTown`), and either town with no spot of its level within
  `max(MaxTravel, Wander)` and no way back to one (`wayBack`) its adena pays strands it. A bot party member
  clears its slot as `left`; any other withdraws (`RequestWithdrawParty`, one per party left, under
  the frame bucket). It joins that leader again neither by room nor by invitation (room or party)
  for 15 min (`partyStrandHold`). A member on its leader's gatekeeper trip is checked at the landing
  instead ([members](members.md#events)). A member by the same travel-map town as its leader stays:
  it is already there, and leaving would only churn through the local rooms.
- **Head back.** A member whose party ended (dispersed, withdrawn, dismissed) and that stands where
  no spot of its level that fits it by the model lies within `max(MaxTravel, Wander)` (a spot it
  fails, as in Rune, does not count) plans its way back at once, while it still carries the fare:
  the trip its spot pick would take (`planTrip`, else a pre-nuke mystic's `starterTrip`, else
  `lowerTrip`, #1425), ahead of the errands that run before rule `spot` and could spend the fare.
  It waits 2 s after the party's end (a leader change resets the windows too), and while dead,
  fighting, in a bot party's join hold, or within the trip gap; with no trip, its spot pick goes on
  as any solo bot's, and it logs whether the fare or the model refuses (no spot on the map fits it).

## Pacing

The server limits none of these packets beyond the connection's frame flood gate
(`network/client_dispatch.go`). The bot's limits are operational constants, not persona defaults
(D6): `ListEvery` is at least 30 s (`roomListMin`) per bot, the bots of one process list at most
once per 500 ms together (`roomListGap`, `PartyClaims.listTurn`), one join per list and per leader
per `Retry` (at least 2 min, `roomRetryMin`), one exit per list or refusal and one withdrawal per
room; per invitation at most one list (under the same turn) and one answer; everything under the
frame bucket.

## Decisions

- **A GM's room fills, a player's room gets one bot** (owner, #845). A room whose leader is a GM
  the bot knows takes volunteers of the process up to its free places, counted across the process;
  the free places come from each bot's latest list, so a join past them is the server's to refuse
  (1413). A player's room keeps one bot per leader (`docs/plan.md` section 3). A GM out of sight
  who never whispered the bot looks like a player and gets one bot; a GM fill needs the swarm's
  `-commanders` or `-gm-dsn`.
- **Room invitations follow `JoinParty`** (owner, #845), plus the volunteer conditions. A room
  invitation is not a bot invite, so D29 is untouched.
- **Rooms that list bot parties** (the other direction: a bot leader opening a room) stay out of
  scope.
