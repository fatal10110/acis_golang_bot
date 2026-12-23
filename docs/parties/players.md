# Real players and GMs

Ships in P6, except a GM's `invite me` and `leave` clearing the slot (P1b,
[orders](orders.md#slot-clearing)). A player inviting a bot in its bot party is answered 160
(`network/party.go:55-57`) and the bot never hears of it; the player can whisper instead. A slot
holder in no party gets the invitation, and accepting it clears the slot
([members](members.md#joining)).

## join

A new whisper from any player (D28) to a bot party's leader with a free place: it invites the
whisperer. A full party answers "party is full"; a non-leader "ask <leader>", naming its `join`
slot's leader. A bot with no slot treats `join` as ordinary chat (`chatHeard`). A player in a bot
party is a member like any other (healed and buffed, `support.go` `patients`), outside the band;
one far above lowers everyone's exp by the server's party-level rule, its choice.

- **Routing:** `heard` routes `join` before the authority check, as a craft order goes to
  `heardCraft` (`command.go:151-155`), but never to `askAuthority` (unlike a craft order,
  `craftorder.go:57-66`): no database query.
- **Queue:** the leader queues the player (owned by the brain goroutine beside the slot); the
  [party rule](leader.md#invitations) invites the head ahead of listed members not in the party
  (players first, D28) once no invitation is in flight. A queued player that joined, or was invited
  and refused or declined, leaves the queue; a new session empties it.
- **Free places:** 9 less the members, less every listed bot not in the party (reconnecting, in the
  join hold, between invitations). A `join` when every free place is queued gets "party is full".
  Re-read when the `party` rule picks its invitee: the head is invited only while a place is free,
  else the listed members first, so players never fill a listed member's place into 155s
  (`party/party.go:217-218`, `network/party.go:85-87`).
- **One answer per sender per `InviteRetry`** (30 s from when heard): a queue place or a reply
  whisper; a sooner `join`, or one while queued, is dropped.
- **Replies** are command replies through the reply slot and `ruleCommand`, held only by the chat
  gate (`command.go:252-258`), so `ChatPolicy.PerSender` (10 minutes, `chat.go:23-24,37`) does not
  apply. Plan section 4's per-bot total (`docs/plan.md:343`) applies as its own count: at most
  `JoinReplies` (10, persona default) `join` reply whispers in any hour, in a log that outlives a
  session as `chatLog` does (`chat.go:43-46`, owned by the current session's brain goroutine),
  apart from `ChatPolicy.Total` (5 an hour, `chat.go:25-28,38-39`); past it a `join` gets nothing.
  Today's uncapped command replies go only to a confirmed GM (`command.go:170-173,194-197`); these
  answer any player but a name carrying the bot marker (plan section 4, `docs/plan.md:344`, as
  `answerOrder` skips it, `craftorder.go:190`), as does a player's `invite me` whisper-back; the
  invitation and the claim ignore the marker. Invitations need no cap: the queue and the one in flight bound them.

## Handover to a player

By the server (the bot leader disconnected, the player first in join order) or a bot made leader
([leader](leader.md#handover)): every bot clears its slot (player-led-party rule) and is dropped by
the organizer, out of reach of the old leader's invitations and `unparty`. A new step of P6: today
the leader change (`PartySmallWindowDeleteAll` then `PartySmallWindowAll`, `party/party.go:422-424`)
releases the claim and the bot stays unclaimed (`partyclaim.go:111-121`; claims come only from
accepted invitations, `partyclaim.go:46-48`). P6 acts only for a bot whose `join` or `lead` slot
that very window clears, reached by no invitation answer of its own (no `RequestAnswerJoinParty`
since its last window). It asks its party hook about the new leader, as an invitation would
(`Persona.JoinParty`, accepting as in [server](server.md#the-bot-today), Joining). A bot accepted
stays; every other bot,
Support or Damage, withdraws through the `withdraw` step. A commander or known GM so keeps every
bot; an unconfirmed GM counts as a player and keeps one bot. A bot with no slot keeps today's behavior.

## invite me

**Path:** through the authority check as today (`command.go` `heard`, `askAuthority`). A GM's
verdict takes the GM path. A refused verdict, dropped by `obey` today (`command.go:171-173`), is
still dropped for every other command, but for `invite me` takes the player path (one query, then
none within the 60 s negative cache, plan section 6, `authority.go` `ask`); a failed check counts
as refused. With no authority (`startAuthority` returns nil, `cmd/bots/gm.go:115-124`;
`askAuthority` returns early, `command.go:161-164`), `heard` hands `invite me` to the player path.

**A player's** (D28) acts only on a Support member of a bot party. It looks the player up in the
claim table (a new read-only `PartyClaims` lookup beside `claim`, `partyclaim.go:61-74`): held by
another bot, it stays silent. Else it claims the player at once, clears its slot, leaves and
whispers "invite me" back. The claim is marked pending (the player's name beside it), so
`partyClaimEvent` (`partyclaim.go:117-121`, from `brain.go:424`) keeps it on the
`PartySmallWindowDeleteAll` that answers the bot's own withdrawal (`party/party.go:361`; `:382` on
a disband) and only drops the mark: a second member hearing the same player does not leave too.
Then it is an ordinary claim: the player's invitation keeps it (`partyclaim.go:61-73`), else
`tidyPartyClaim` lapses it `partyInviteTimeout` (15 s) after it was taken (`partyclaim.go:101-108`, out of a party only, so after the withdrawal lands).
To any other bot a player's `invite me` stays ignored (D3).

**A GM's** to any bot of a bot party: it clears its slot, leaves (a leader disperses the party) and
whispers "invite me" back, so the GM leads (D3); a GM's `leave` clears and withdraws. Nobody
re-invites and the member declines its old leader until the organizer drops it.

## A player's party

A bot following the leader of a party that is not its own bot party (`playerLed`: a player's, a
GM's, a room party's; no `join` slot names the leader, so it comes from the party window,
`Party.Members[LeaderID]`) plays by the town and its leader's teleports (#941, owner decisions of
2026-12-01). Bot parties keep their own rules ([members](members.md#events)). One test of being in
a town serves the bot and its leader's place, in sight or last reported (`PartyMemberPosition`):
the town of the travel map whose town zone (`zones/TownZone.xml`) holds the place's ground plan,
else within `storeTownRadius` of the nearest town of the travel map (`townOf`, #974). The zone
carries a town past the circle where it reaches farther (Gludio's west part: its gates stand 4,000
and more from its gatekeeper); the circle still holds where it reaches past the zone, and for a
town with no zone. A town errand keeps its town (`homeTown`, `holdErrandTown`): started with the
leader in one town, it holds the bot in that town while it runs, so a walk that leaves the town's
edge on its way, round by a gate (#894), keeps the errand and holds no follow slot; a boundary
crossing alone flips neither. Its leader leaving that town still drops it (`leashLeft`).

- **Same town** (`leashTown`): no following. The bot runs its own town errands (shop, gear,
  warehouse, trainer, class change, dyes, multisell lists, enchant) and walks to any NPC spawn of
  that town, not only one in sight, never past its edge (`spawnWalk`, read by `pickVisit`,
  `startTrainerWalk`, the merchant and keeper picks). While an errand runs, rule `follow` holds no
  slot (`townErrand`); it takes one again when the errand ends. Only errands whose rules run above
  `follow` count: a Newbie Guide visit or an own gatekeeper trip (rules `newbie` and `travel`,
  below it) the bot started before it joined ends when it joins (`endOwnVisits`), so the turn is
  never held for a rule that cannot run. "No following" is read as no following *while an errand
  runs*: an idle member keeps its slot beside its leader in town. Yielding the turn when idle
  would let rules `spot`, `farm` and `goal` below `follow` take the bot out of town, and holding in
  place would leave it standing wherever its last errand ended, far from a leader about to walk
  out. A trip to another town for a list's
  NPC (`multisellTown`) stays out: it would leave the leader.
- **The leader leaves the town** (`leashLeft`: its place outside the bot's town, in the field or in
  another town, or teleported away and not reported since): the step in flight finishes (an open
  NPC page, a click awaiting its answer, an open trade, a cast, the gear `UseItem`, a supply
  trip's Scroll of Escape; `townStep`), then every town errand's visit drops as a teleport would
  drop it (no NPC shunned; a warehouse request ends unreachable; a supply trip ends with its
  gatekeeper trip, the next one due after `supplyTripGap`, #1092), the errands marked `stays` wait, `pickVisit` picks none, and rule
  `follow` takes the bot after its leader (`playerTownTick`). A leader reported in another town out
  of walking reach is reached by gatekeeper (`tripToLeaderTown`: `planPath`, within
  `Travel.MaxPrice` and the adena carried, as the leader's trip; none found, it walks and plans
  again after a minute). Out of town the bot follows as before: no NPC out of sight.
- **The leader teleports to a town** in the bot's sight (a recall, a restart, a GM's teleport;
  `TeleportToLocation`, shown to every player in sight of the jumper, carries the destination,
  `leaderWatch.landing`): a bot out of town recalls
  `leaderRecallDelay` (2 s) later under rule `leader`, not after `LeaderWait`: a Scroll of Escape
  when it carries one and nothing attacks it (`safeToEscape`) and its own escape town (where the
  scroll lands it: the restart point of its region, `escapeTown`) is the town the leader landed in,
  else `/unstuck` (`chaseRecall`; it lands in the member's own town too, whence the gatekeeper trip
  to the leader's town follows, #1225).
  One `UseItem`, again only `escapeRetry` after the recall cast ended with no teleport; `/unstuck`
  goes through the escape breaker and stops at the server's refusal as before. A leader lying dead
  in sight is sat by (`byLeaderBody`) for its resurrection; its restart is the teleport. In town
  the bot does not recall (it would land in a town again). Landed, or with no recall left, it walks
  to the leader's place once a report after the loss shows it (`leaderReported`), or takes the
  gatekeeper there as above; only with neither does the lost-leader wait and whisper run. A leader
  that teleports out of the bot's sight shows only in its next report (every 12 s): the bot then
  follows it, on foot or by gatekeeper. A leader teleported into the field (a zone teleporter, a
  GM's teleport to a hunting ground) is no recall: a Scroll of Escape would land the bot in a town
  away from it, so the bot follows the next report, else waits as before.
- **The leader jumps by gatekeeper** in its sight: the bot takes the same destination of the same
  gatekeeper and pays its own fee, as a bot party's member does ([members](members.md#events)),
  karma refusing it; no way back is asked of it. Short of the fee, past `MaxPrice`, with karma or
  refused, it stays in the party (owner decision on #941): it whispers its leader
  `Recover.FeeWhisper` ("can't pay that teleport") once through the chat gate, then waits out the
  loss (`LeaderWait`, then `/unstuck` to the nearest town) with no second whisper.

Pacing: the recall is one `UseItem` per `escapeRetry` or the rule's `/unstuck` (escape breaker, 3 in
10 minutes); the whisper passes the chat gate; gatekeeper bypasses are the travel errand's (bypass
gate, `Travel.Gap`); walks are the walker's.

## Tests (brain unit, P6)

- `TestPartyJoinWhisper`: to a leader with room, `RequestJoinParty` with no authority query; full,
  "party is full"; to a member, "ask <leader>"; to a bot with no slot, chat (no invitation or
  query); again within 30 s, nothing; a player answered with chat a minute earlier still answered;
  during a listed member's invitation, no second one: the player goes after that `JoinParty`, before
  the next listed member; that member's `JoinParty` 0 starts its `InviteRetry`, the player's starts
  none and dequeues it; a 164 on the player re-invites 17 s later; every place queued, "party is
  full"; `lead A B`, A in, B out, six players (8 members): "party is full" (9 - 8 - 1 = 0), and B is
  not refused 155; a player queued before B left waits while no place is free, B first; eleven
  `join`s to a full party in an hour: ten replies, the eleventh nothing, chat replies not counted; a
  marked player: invited, never a reply whisper.
- `TestPartyInviteMePlayer`: a refused verdict to a Support member clears, withdraws, whispers and
  claims the player; the player held by another bot: nothing, slot kept; to a Damage member, a
  leader or a bot in no bot party: nothing; any other refused command dropped; no authority: the
  same path, a whispered `stay` still ignored; a second Support member hearing it after the first
  one's `PartySmallWindowDeleteAll`: nothing, slot kept; the claim lapses 15 s after it was taken
  with no invitation.
- `TestPartyHandoverToPlayer`: leadership passing to a player clears every slot; the bot whose claim
  succeeds stays, every other (a Damage member included) leaves; a later `unparty` to it sends
  nothing; the returning bot leader's invitation is refused (160) until the organizer drops it; to a
  commander or a GM confirmed within `knownFor`: slots cleared, no claim, every bot kept; a bot with
  no slot whose player leader changes to another player stays unclaimed, no withdrawal
  (`partyclaim.go:111-121`).
- `TestPlayerPartyLeaderRecall`, `TestPlayerPartyLeaderRecallTwice`, `TestPlayerPartyLeaderBody`:
  the recall after the leader's teleport to a town (scroll, `/unstuck`, standing up first, none to a
  field landing, none in town, none
  after landing, the report followed with no recall left), its pacing, and the dead leader sat by
  until its restart. `TestPlayerPartyGatekeeperTrip`: the same destination with the fee; short of
  it or with karma, kept in the party, one whisper, `/unstuck` past `LeaderWait`.
  `TestPlayerPartyLeaderTown`: the gatekeeper to the leader's town out of sight, errands dropped;
  `TestPlayerPartyLeaderTownRetry`: no plan again before a minute when none was found.
  `TestPlayerPartyTripRefused`: the leader's trip refused keeps the bot in the party with one
  whisper; a refused trip to the leader's town is only shunned. `TestPlayerPartyOwnVisits`: a
  Newbie Guide visit or own trip ends on joining, the leader's trip goes on.
  `TestPlayerPartyTownVisit`, `TestPlayerPartyTownErrand`: spawns of the leader's town only, none
  with the leader out of town; no follow slot on an errand; the step in flight finishing before the
  drop. `TestPlayerPartyTownEdge` (#974): the leader in Gludio 2,900 from its town point, a merchant
  3,900 from it, a lap out by the west gate and back by the south gate: with the town zone the
  errand runs the whole way and reaches the merchant, with the circle alone the bot follows, never
  more than one `shop`/`follow` flip. `TestPlayerPartyErrandTown`: past the town's edge on an
  errand the town holds; the leader gone drops the errand; with none, out of town as before.
  Live: `TestLivePlayerPartyRecall` (the GM leads, teleports in sight, the bot reads its
  scroll within 30 s and lands in the village, still in the party).
