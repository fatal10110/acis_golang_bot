# The members and keeping the party together

A bot with a `join` slot ([orders](orders.md)). Joining ships in P1a, the join hold and the spot
release in P1c, trips and errands in P2b, the raise in P3.

## Joining

`rulePrompt` (`rules.go:584-587`) accepts an invitation from the leader its `join` slot names before
the persona's `JoinParty`, so the claim table neither limits nor records it (D29). It declines one
from any bot leader a `join` slot of this run named other than the current one, slot set or not
(names kept beside the slot in `botLink`, owned by the brain goroutine). Every bot leader that can
invite it is one it knows (each listed bot gets its `join` first). A new run knows no leader; its
old leader's invitation goes to the persona, which can only put it back where the organizer
re-orders.

The bot marker plays no part: `botnames.Marks` (`names.go:66-79`) is a case-insensitive suffix or
prefix match that takes a player named Talbot for a bot (default `Bot` suffix, `names.go:51`). Every
other invitation goes to the persona and the claim table as today, and accepting it clears the
slot, `join` or `lead` (players first, D28; [orders](orders.md#slot-clearing)). The persona declines
one, a party match room's included, while an errand is under way (`onErrand`; the named leader's
`join` is no such invitation: it is accepted, #1092).

On joining any party it does not lead, a bot gives back its spot or beside count (`leaveSpot`,
`spots.go:601-610`), which fixes today's member keeping an unused spot. Play is follow, assist,
heals and buffs, plus the defence and pull below.

Every member picks up loot under every rule, finders keepers included (`LeaveFindersKeepers`, off by
default; owner decision on #940). It queues the drops of a monster it hit or that hit it, and, while
in a party, of a monster a mate or a mate's servitor or pet hit or cast at (`mateFought`,
`loot.go`), each for `lootFoughtFor` (1 minute) after the last blow. A mate's summon is known by its
NPCInfo title, which the server sets to the owner's character name (`mateSummon`, #955). The server
gives a kill's drops to its top damage dealer, a summon's damage counting as its owner's, and any
member of that dealer's party may take them ([server](server.md), Drops); the wire names neither the
dealer nor the drop's owner, so a drop of a monster a mate hit whose top dealer was outside the
party is refused with `ActionFailed`, which retires it (`lootFailed`, #709). The bots of one process
share `GroundClaims`, so no two of them walk to one item; another process's bot is left to the
server, which gives the item to the first pickup.

In a party that seats a workshop (finders keepers, #1008), a bot member leaves the crafting-related
drops on the ground for the workshop: every recipe scroll and every ingredient of a recipe in
`recipes.xml` (`craftItem`, `partyloot.go`; a product no recipe takes is not one). The workshop
holds a keeper lease on `GroundClaims` while it is in a finders keepers party; a member sets those
items aside (`keptForKeeper`) while the workshop is in sight, alive and within its loot radius of the
item, and the workshop picks them up, its mates' kills included; with the workshop dead, away or out
of sight the member picks the item up and hands it over later. An item that
would take the workshop past the half-speed band (`loadFits`), or that it has no slot for, it gives up
(`GroundClaims.leave`) and its mates pick it up as before. Every other drop keeps the rule above. What a
member gained of those items while the workshop was its mate (a spoiler's sweep, an item picked up
before the workshop came in range, one the workshop gave up), its own supplies aside (the shots of
every grade and its restock targets, which `recipes.xml` also takes as ingredients), it hands to the workshop when the party
ends or the workshop leaves: rule `craftgive` walks within 100 of it and trades them over at price 0,
the workshop accepting only that member's request, taking crafting items only and confirming after
it. At most 2 trade requests a hand-over, each bounded by the server's request expiry, and 2 minutes
in all. A hand-over that does not settle (#1020) sets what the member still owes aside: no merchant,
store, half-speed stash or valuables round takes it (`craftAside` in `keeps`), and on a later town
visit where that workshop has a board listing the member posts it as a board hand-over at price 0
naming that workshop alone (`postCraftHandover`, [crafter market](../crafter-market.md) section
7.4). The workshop claims it in its town spell and takes exactly those rows by trade. The keep ends
when the rows are handed, after 2 posts, or 2 hours after the failed trade (one workshop hunt and
town spell; a live post runs on to the board's TTLs), and the items go back to the member's own
policy. The keep is by template: units of a kept template the member gains past what it owes stay
kept with them until the keep ends, which the same bounds hold.

Members also start fights (`party_pull.go`):

- **Defending a mate** (#939). Every member, whatever its role, attacks a monster it sees hitting or
  casting at a party mate in sight, the leader included, after the persona's assist delay
  (`AssistMin` to `AssistMax`, 0.5-1.5 s; `AssistMax` 0 never). The hit is kept apart from the bot's
  own attackers (`World.Attackers` stays the bot's), for the same `attackerWindow` (10 s); one
  monster at a time. Order: the bot's own attacker (rule `attacked`) > defending a mate > the
  leader's assist (both rule `assist`) > a fresh pull. A Support member's heal and buff rules run
  ahead of all of it. A player hitting a mate stays under the PvP policy (party PvP,
  `docs/pvp/party.md`); the defence starts nothing for one.
- **Pulling** (#938, owner decision 2026-12-01). A Damage member with `Party.Pull` on (the default;
  off is assist-only play) attacks the monster nearest it within `Party.PullRange` (600: the follow
  slot's 350 plus a 250 leash, inside `GatherRange` 1200 and the server's 1500 party range) of the
  leader, in a new rule `pull` between `leader` and `follow`. It pulls only out of combat, with no
  assist or defence pending, in no duel and on no party trip, following its party leader under no
  order, with that leader in sight and alive, and at its follow slot (not walking to it, the leader
  not moved past `Follow.Repath`, no farther than `MaxDist` plus `Repath`); a pull it started goes
  on to the same monster. A member of a bot party holds its fresh pulls while a bot of its slot is
  farther than `GatherRange` from the leader, for at most `GatherWait`: the leader's own gather
  hold, measured by the member from the leader's position (the member cannot read the leader's
  flag). Pacing is `b.fight`'s: one selection or attack per decision through the frame pacer; no
  new packet.
- **Joining from a rest** (#976, owner decision 2026-12-02). A member of a bot party seated by rule
  `rest` stands once its leader engages (an attack or cast on a creature the member may fight, the
  assist plan `leaderHit` keeps, within `attackerWindow`), with its HP and MP above their sit
  levels (`SitHP`, `max(SitMP, MPReserve)` for a kit that casts its attacks); then it assists. Under
  a sit level, in a player's party, or with assist off (`AssistMax` 0) it rests on. Rule `rest`
  itself holds the seat per resource: HP sat for waits for `StandHP`, MP sat for for `StandMP`. One
  stand toggle, paced by `toggleSettle`; no new packet.

### Joining from another town

A healer the organizer seats with a leader of another town (#995,
[composition](composition.md#grouping)) joins from where it stands: the server's invitation asks
no distance (`network/party.go` `requestJoinParty`). In the party, a `join` member of its bot party
whose leader is out of sight and out of its walking reach (`onFoot` to the leader's
`PartyMemberPosition`), by a town other than its own and out of that reach too, takes the gatekeeper
trip there
(`tripToBotLeader`, `partytravel.go`): `planPath` to that town within `storeTownRadius`, the fares
within `Travel.MaxPrice` and the adena carried, as the leader's gatekeeper trip
(`travelTrip.follow`): rules `leader` and `follow` leave it to rule `travel`, and once landed rule
`follow` walks it to its leader. It plans none while its leader is lost (a teleport rule `leader`
answers), while carried (#946: its leader takes it), on a supply or arena trip, or within
`Travel.Gap` of its last trip but the next teleport of its path. A gatekeeper trip of its own
(planned before it joined: a member claims no spot) ends once it is in the party, in its leader's
town as in another, as a player's party member's does (`endOwnVisits`): `endJoinTrip`, ahead of
the rules each turn and ahead of the answer to its leader's gatekeeper jump, so that jump is
followed (#1024); its leader's trip, a supply trip and an arena trip go on.

On the new brain (#1720) the walking reach ends at `Spots.MaxTravel` in a straight line whatever
the navigation knows: a leader or a member off it is not on foot from farther, so a leader
reported there still has the trip to its town (and with no teleport landing there the member walks
on), while a member itself off the navigation has no start for a trip. A leader off the
navigation costs no member its party: where the trip cannot be planned or leaves no way back, the
member stays and searches again a minute later. Three more holds, each for
the party's sake, since a leave is not taken back:

- A dead member plans no trip and does not leave: the party may raise it, and a trip planned dead
  is ended by the restart, whose `Travel.Gap` it would then wait out.
- While the leader lies dead (`HP` 0 in the party window) a member that finds no trip stays, and
  searches again a minute later; a trip it can pay goes on, to raise it. A plan dropped for want
  of the way back is no trip, so `Travel.Gap` does not hold that search. A recall that failed is
  forgotten by then, so a later search may read another scroll.
- Once the leader stood up, nothing is planned until its place is reported anew (every 12 s,
  `network/party_channel.go`): a wiped party restarts seconds apart, and the report is still the
  corpse's. Night 8 had 11 members leave within 5 s of their own restart while the leader, dead
  beside them, restarted within a second of them; night 7 had 7.

The trip search walks to a gatekeeper at most `Spots.MaxTravel` in a straight line, so a member
farther than that from every gatekeeper finds no path at any adena: the largest cause found in the
home runs of 2026-12-30 and 31 (#1720). On the new brain such a member that carries a Scroll of
Escape, and gets to its leader's town from where the scroll lands it (in walking reach of it, or by
gatekeeper for fares that, with its way back, its adena pays), reads one scroll instead of leaving
(`leader_recall.go`; rule `follow` stands it up, reads it and holds while it casts) and takes the
trip from there. It reads none while attacked, and it never asks `/unstuck` (D29). Still out of
reach 30 s after the cast, it leaves. The present brain leaves at once.

The travel map's towns are gatekeeper spawns, and some only send their players out: no teleport
lands within `storeTownRadius` of Kurfa or of Teranu Mardui (#1720). On the new brain, a leader
nearest such a town takes the member to the town with a landing nearest the leader from which the
walk to the leader plans (`leader_town.go`), and rule `follow` walks it from there. The fare, karma
and recall rules are those of any such trip, and the way back is counted from the leader's town,
where the member ends up. It takes none in that town's cell, or once its walk to the leader is at
most `Spots.MaxTravel` longer than that town's, which holds it to that walk. That hold applies at
any speed, so it also keeps a member that restarted in such a town after dying near its leader
while the leader's last report is still the spot (the Monastery of Silence restarts in Rune, the
largest group of the leaves counted on #1720) and runs too slowly to reach the leader from the
landed town in time: one fast enough takes the trip there. From elsewhere it does not pay for a walk it would
not finish before the organizer drops it: a walk from that town, with the way to its gatekeeper
when one is in reach, longer than `BehindFor` at its speed leaves it with no trip
(`town_not_reached`). The present brain leaves for such a leader.

No trip its adena pays, a fare that leaves its way back from there to
a spot of its level unpaid (`wayBack`, #915), karma, or the server's refusal (no teleport within
the wait) take it out of the party cleanly: slot cleared (`left`), withdrawal, no whisper or
`/unstuck`, as the [gatekeeper trip](#events) member does. The new brain's line
`party trip: leaving the party` names which in `reason`: `no_gatekeeper_in_reach` (with
`gatekeeper_distance`), `fare` (the path's fares in `fee`, over the adena or `Travel.MaxPrice`),
`town_not_reached` (no teleport lands in the leader's town, and no town short of it is worth the
trip), `gatekeeper_shunned`, `no_way`, `karma`
or `no_trips`; `recalled` says it had read its scroll. The trip's packets are rule `travel`'s
(talk, the list, the destination's link), paced as every gatekeeper trip's; `BehindFor` (10 min)
bounds the trip and the walk to the leader.

## Events

| Event | What the bots do |
| --- | --- |
| A member dies | A member with Resurrection (Cleric, Elven Oracle, Shillien Oracle, from 20) casts it on a dead member in sight, out of combat or breaking a fight off (below), the leader first, in any party, a player's included (rule `raise` after `heal`; 1016 joins their learn tables, P3; #943). A member with no raise skill reads a Scroll of Resurrection it carries instead (737, then a looted Blessed one, 3936; the corpse selected first); from level 20 it keeps 2 x 737 (`Supply.RaiseScrolls`), bought only while in a party, in a shop visit due anyway, from the adena its supplies leave. A corpse in sight but out of cast range is walked to: the server walks a cast or scroll asked without shift to `castRange` (`network/magic_skill.go` `walkToCastTarget`), in a straight line that it drops with `SystemMessage` 748 where the geodata closes it (`targeting.go` `onPlayerArrivedBlocked`). So on the new brain (the present one still only asks) a raiser with that line closed, the corpse out of cast range or sight, walks its own routed way first and casts once the line opens or it is in range and sight; so does one whose raise in flight drew 748 (`walk_cut`, after the cast timeout). It sets out under the gates of the walk out of sight (below). On the new brain no raiser raises a corpse with an aggressive monster it could not take on it (over its level plus `AggroAboveOf`, the corpse in its aggro range), in reach, on an open line or by its own walk: it logs `danger` and gives up a claim it holds. With no route it leaves the corpse alone for a minute and gives up its claim (`no_route`) (#1277). A fallen member out of sight (its party row at HP 0, its corpse gone from the known list) is walked back to by a raiser that could raise now (the skill ready with MP over `SitMP`, or a scroll): it walks to the member's last `PartyMemberPosition` (the server reports every member's, the dead included, every 12 s, `party_channel.go` `sendPartyPositions`), through the walker, one move a decision, and raises it once it is in sight again. A raiser in the combat stance breaks its fight off for a raise, and for the walk, only while nothing hits it and its HP is 50 % or over (a hit breaks a cast, `InterruptOnDamage`; its own life comes first, so with an attacker or less HP it logs `in_combat` and the fight rules and the heal go on, #1277). It walks only where it is safe: nothing hitting it, HP at 50 % or over, no gatekeeper trip or town errand, the corpse within 20000 (about 2.5 minutes of running, inside the dead bot's wait; farther ones lie in another region or town and log `too_far`) and claimed by it (`RaiseClaims`); it stops where it arrives with no corpse in sight (the next report corrects the position) or where no route leads on, then leaves that corpse alone until its report changes or a minute passes, and gives up its claim so another raiser of the process may try. Why a raiser did not raise is one INFO record a change of reason (`bot: raise held`: `in_combat`, `mp`, `reuse`, `claimed`, `raising`, `walking`, `walk_cut`, `unsafe`, `danger`, `trip`, `too_far`, `no_route`, `not_found`, `pack`). On the new brain a raiser waits before it raises a corpse in sight into a pack (#1701): the live monsters whose aggro range covers the corpse number 2 or more, one more for each living member of the raiser's party within 900 of it, the raiser included where the dead one is its member. It logs `pack`, holds its turn (unless rule `leave` takes it) and sends nothing, at most 20 s for a member and 10 s for a stranger from when it first saw the pack, then raises anyway: monsters that live there do not leave. One bot of the process raises a corpse (`RaiseClaims`, renewed while it walks and casts, 30 s past); a raise the server answers `ResHasAlreadyBeenProposed` (1513: another raiser's offer is open) leaves that corpse alone for a minute. Mass Resurrection (1254) raises clan and alliance corpses only and is not used. The dead bot accepts (`AcceptResurrection`) within `ResurrectWait` (5 min in a party), and waits it out only while a member of its party lives whose party row shows HP (it cannot see a member's scrolls, so any living member may raise it): with none alive it restarts at once. Each restart writes one INFO record `bot: restart` with its `reason` (`no_raiser`, `wait_elapsed`, `no_wait`, `no_party`), the seconds it lay dead, and the party's rows as class/level/up|down, and each resurrection received writes `bot: resurrected` with the reviver and the seconds dead (#1277): the home run counts the share of deaths ending in a resurrection, where a member able to raise was alive, from them. Unraised, it restarts in the village and follows the leader's reported position back. Its death strips its effects (`StopOnDeath`, then an empty `PartySpelled`), so every kit buff is due on it again: once raised in reach, or back in reach after its walk, a buffer heals it first while it is under the heal's HP, then rebuffs it in kit order, and the leader starts no fresh pull meanwhile ([buffers](#buffers)). |
| A raised bot gets clear (the new brain, #1701) | A bot raised in the field, one with karma or in a combat zone apart, is overrun while the live monsters in its sight that hit it, or whose aggro range covers it, number 2 or more, one more for each living member of its party within 900. Overrun within 5 min of the raise, it sets out under rule `leave`, after `raise` (it raises first what it can) and ahead of every fight rule: it reads a Scroll of Escape it carries, standing up first (damage does not break the 20 s cast, `InterruptOnDamage` stops magic casts only), else, or when the scroll took it nowhere for 30 s or its cast was cut, walks to the nearest town. Once set out it goes on until it is 2000 from where it rose, teleports, arrives in the town it walks to, or finds no way there, whatever the monsters do, and holds every later rule. It walks only while a run can end the fight (`FleeOutrun`): with an attacker as fast as it on it, it does not set out on foot and a walk under way gives the turn to the fight rules. While the recall runs, every rule from `escape` down (`guard`, `heal`, `servitor` and `raise` included) and the combat heal and flee hold; a recall whose cast was cut (`MagicSkillCanceled`: a stun, sleep or paralysis) ends at once, and the bot walks or fights. Not overrun, it rests and plays on where it lies. One INFO record `bot: leaving after the raise` (`means` `scroll` or `walk`, `monsters`, `members_near`, `raised_s`, HP, MP, `party`). The dead bot answers an offer as before. |
| The leader dies | Members sit by the body as today (`byLeaderBody`), and a raiser raises it, walking back to it first if it left sight. A raiser's rule `raise` goes before the sit. Unraised (no member alive, or `ResurrectWait` out), the leader restarts in the village (a teleport) and logs its reason as any restart. |
| A bot dies outside a party (the new brain, #1604) | It waits `Recover.BystanderWait` (60 s, from its death) while a living player character, a bot or not, is within `Recover.BystanderReach` (1500) of it; the player who killed it (the `player` of `bot: died`, a summon's owner by its title) does not count, flagged and karma players do. An offer is accepted as in a party. With nobody in reach it restarts at once (`no_party`); it restarts early once nobody living is left in reach (`bystander_gone`), else when the wait is over (`bystander_elapsed`); those two records carry the bystander wait as `wait_s`. A wait or reach of 0 waits none. A death with karma, or in a combat zone (the server's 283 to 284: an arena, a running siege's battlefield, an Olympiad stadium), is left as it was. Once its restart went out it holds back no retry for a player who comes into reach. |
| A player lies dead who is in no party of the bot's (the new brain, #1604) | With no member of its own party dead, rule `raise` raises the nearest such corpse within `BystanderReach`, with a raise skill or a scroll as for a member, claimed (`RaiseClaims`). Only a corpse with no PvP flag and no karma, now or at any time it was seen dead: a non-offensive skill on any other flags the caster outside a PvP zone (`character_pvpflag.go` `skillTargetFlagsPvP`). Never one the bot or its party fights: a blow or a skill traded with the bot or a member within 10 min (a raise is none; a summon's counts as its owner's), a war enemy, or a player a PvP rule let the bot fight while it was in sight. None while the bot is in the combat stance, in a duel, in a combat zone, on a member's gatekeeper trip after its leader or a town errand of a member of a player's party (a solo bot or a leader on its own trip does raise on its way), under half HP or attacked, beside a deadly monster, or where it would have to walk a route round (the server walks a straight line or the bot leaves the corpse, `blocked`). The server tells a raiser nothing of a declined offer and keeps an unanswered one open (1513), so a bot casts at one corpse 2 times at most, and reads 1 scroll at most, until it sees the player alive again; other bots count their own. The server sends no `MagicSkillUse` until it walked the raiser into cast range, up to about 11 s from `BystanderReach`: the turn is held for that walk and no second try is spent, until the cast, 1513, 748, combat or an attacker, a member of the bot's party dying (it is raised first), or the reach run at the bot's pace. A scroll (2000 adena) is read on a stranger only with 2 or more carried (737 and 3936), only a 737: one stays for the party. `bot: raise held` carries `stranger: true`, with `blocked` and `last_scroll` beside the member's reasons. |
| The leader teleports away (a restart, its supply trip) | The member skips `ruleLeader`'s wait, whisper and `/unstuck`, and starts its own supply trip when it has a Scroll of Escape and nothing attacks it, else walks to the leader's last reported position. `supplyDue` (`supplytrip.go:322-324`) needs a spot farmed, held or beside (`farming()`, `spots.go:229`), and reached, so P2b adds a trip cause, the bot leader's teleport, for a `join` member with no spot, skipping that test; the trip is today's. The gather gate holds the leader at its next spot. On the new brain a member out of town whose own scroll goes where its leader landed (that town, or one of the restart places of the member's region) reads it at once under rule `leave`, under attack or not (a gatekeeper trip, karma and a combat zone apart), and starts no supply trip for it ([member deaths](../party-member-deaths.md), #1732). A member of a player's party recalls under rule `leader` instead ([players](players.md#a-players-party), #941). |
| The leader teleports by gatekeeper (#397) | A member that saw the jump from a gatekeeper to one of its destinations takes the same destination of the same gatekeeper and pays its own fee, under rule `travel`, skipping the answer above; short of the fee (or past `MaxPrice`, or with karma), short of the fee plus its way back from a landing with no spot of its level within Wander to a town that has one (`wayBack`, #915; a member carried since it joined stranded is asked the fee only, which a bot of its party hands it by trade before the jump, [stranding](rooms.md#stranding), #946, #970), or refused, it leaves the party cleanly: slot cleared (`left`), withdrawal, no whisper or `/unstuck`. The leader gathers it before and regroups it after ([gatekeeper trip](spots.md#gatekeeper-trip)). A member of a player's party takes the trip the same way but never leaves over it ([players](players.md#a-players-party), #941). |
| The leader walks where the member is stranded (#933) | A member below its leader's level, not carried (#946), whose leader stands where the nearest town has no spot of the member's level and no way back its adena pays leaves the party cleanly: slot cleared (`left`), withdrawal, no whisper or `/unstuck`; once its party ends it heads back while it carries the fare ([rooms, stranding](rooms.md#stranding)). |
| A member runs low on its own | P2b reads `supplyDue`'s own causes (`supplytrip.go:19-33`: a consumable running out, potions gone, load, gear) for a `join` bot in its bot party within `GatherRange` (1200) of its leader's reported position (`Party.Members`, `follow.go:154-161`) instead of at a reached spot. `supplyCheck`, `supplyTripGap` and the trip are today's. It keeps its slot and follows back by the window's positions; the gather gate waits for it at most `GatherWait`, not beyond `FarAway`; a trip that keeps it out of party range past `BehindFor` drops it as fallen behind. |
| A member falls behind | Out of the 1500 party range for `BehindFor` (10 min): dropped, ousted, the pair banned for `RePairAfter` (30 min) ([organizer](organizer.md#breaks-and-drops)). On the new brain a member's unclaimed board sale holds it 2 min at most past that range ([market](../new-brain/market.md), "A member away from its leader", #1720). |
| A member logs out | The server takes it out (a party of two disperses). Its slot stays with its `Bot`; the leader re-invites it, `InviteRetry` after it left at the earliest; a new run gets the slot from the organizer, which keeps its place for `LeaderGone`. |
| The leader logs out | The server hands the party to the first other member. A bot made leader of bots leaves, dispersing it; the members keep their slot in the join hold until re-invited. A party a player now leads is the player's ([players](players.md#handover-to-a-player)). After `LeaderGone` the organizer frees the members that kept their slot. |

## Buffers

A buffer is a member whose kit puts a buff on other members (a kit buff neither `Self` nor a cubic;
#949, owner report 2026-12-01: buffers always set and renew buffs). Another bot cannot read its
persona, so the leader and the pulling members take a bot member of the slot for a buffer when its
class's Support kit at its level (`classBuffs`) has such a buff; a Damage persona of such a class
costs at most one `GatherWait`.

- **It stays.** A `join` buffer of its bot party, not leading, skips the errands that would walk it
  away from the party (`stays` rows: train, gear, market, shop, shadow, exchange, dyes, warehouse, and the Newbie Guide
  and Seven Signs visits, `pickVisit` walks within reach)
  while it and its leader are out of town; in town, or once its leader is, it takes them. One under
  way finishes. The class change (D15), the supply trip (consumables, potions, load) and the death
  penalty's Scroll: Recovery are not held. "The leader waits" (resting) is not read: a member cannot
  see the leader's hold.
- **No unbuffed pulls.** The gather gate holds for a buffer farther than `partyBuffReach` (1000, the
  chants' radius) from the leader, not only `GatherRange`, still not beyond `FarAway`; and while a
  buff a living buffer of the slot casts is due (`buffDue`: missing, or under `RebuffBefore`) on the
  leader or a living bot member of the slot, the leader picks no fresh farm target and a Damage
  member starts no fresh pull (`pullGathering`, #938). Each hold lasts at most `GatherWait` on a
  clock of its own, and each due (member, buff) pair on its own (`buffHold`), so a buff that never
  lands (unlearned with `AutoLearnSkills` off, refused) ends only its own hold, never a later death's
  or town restart's.
- **It reaches due members.** Out of combat, a `join` buffer not leading, under no order and on no
  errand or party trip, walks toward the first member (by object id) on whom a kit buff is due but
  out of reach: a Party buff past `partyBuffReach`, or any buff with the member out of sight (its
  `PartyMemberPosition` report), within `GatherRange` plus `partyBuffReach` (2200) of it; a member
  farther is behind, and the gather brings it in. The walk (rule `buff reach`, after `rebuff`) ends
  `partyBuffReach`/2 from the member, re-aims when it moved past `Follow.Repath`, and an unreachable
  one holds the next for `buffRetry`; rule `rebuff` casts once the member is in reach.
- **Long fights.** In combat a buffer in a party renews kit buffs between swings (rule `combat
  rebuff`, ahead of `attacked`): only while nothing hits it, no cast is in flight, it stands, and its
  MP is at or above `SitMP` (the heals' reserve). Toggles, Idle steps and servitor buffs wait for the
  fight's end. Rule `heal` still runs first.
- **Panel and metric.** Each buffer publishes the kit buffs it knows that are missing on each member
  (by stack type: `buffDue` with no `RebuffBefore`) and the kit buffs it put on members that lapsed
  (its last list held the buff, the next does not: expiry or a death) within the last hour; the
  panel's party view merges them (`missing_buffs` per bot, `buffs_lapsed_hour` per party) and the
  snapshot counts `party_buffs_lapsed_total`. Two buffers of one kit count a lapse twice.

Pacing: the casts are rule `rebuff`'s (one at a time, `castReady`, `buffRetry` per buff and target,
the frame pacer); the walks are the walker's. No new packet.

## Restraint

D59 (#1057). The server pays a monster's drops by its highest attacker's level
(`HighestAttackerLevel`). An attacker is recorded for a physical hit or an offensive cast, root and
sleep included, and never for a heal or a buff (server `npc/hostile.go` `RecordAttacker`, called
from `cast/effects.go`). A bot under restraint therefore casts nothing offensive at a monster whose
level + 5 is below its own, so the party's drop share follows its hitters.

- **Who.** A bot in its own bot party (`inBotParty`) is under restraint when its party order marks
  it a non-hitter (`Order.NonHitter`, carried to the brain as `Command.NonHitter` on a `lead` or a
  `join`). It is also under restraint when it is a member, not the leader, that is the party's
  healer (a Healer row whose kit heals) or a [buffer](#buffers). A spoiler is a hitter (Spoil
  records its caster), so a kit with a Spoil step is not restrained by its role. A solo bot and a
  member of a player's party are never restrained.
- **What.** Toward such a monster the bot sends no nuke, drain, Spoil, root, sleep or swing, and no
  servitor order (`fight` sends nothing; the servitor guard leaves it alone too, since the server
  records the servitor as its attacker). The assist and the pull leave the monster alone, and the
  farm rule takes it neither as a target nor as a hardest hitter, so a non-hitter leader at a spot of
  only such monsters idles out and moves on instead of stalling. Rule 5
  fights only the attackers it is not restrained from. An outnumbered bot neither roots nor sleeps
  the other attacker and fights the first attacker it is not restrained from; with none, it flees.
  `ruleCritical` keeps its heals but drops its drain step. A monster whose template the travel map
  lacks (level 0) is never restrained.
- **Persona.** `party_restraint` (`Persona.Party.Restrain`), on by default (D6). Restraint only
  holds sends back, so no pacing changes.

## Errands in a bot party

Today's party gate (`trainer.go:469-477` `startTrainerWalk`; `visit.go:89-106` `pickVisit`, from
`classchange.go:212`, `dyes.go:217`) would cost a bot party its D15 class change, 1016 and 1011. P2b
lifts it for a bot in its own bot party (`lead` and leading, or `join` in the named leader's party):
both read `b.world.Party.In() && !b.inBotParty()`; the `orders.follow` gate stays. The errand rules
run before `leader` and `follow` (`rules.go:494-507`). Members follow a walking leader by the
window's positions (`follow.go:154-161`) and take their own errands in town; a member walks within
the rule's reach (8000: `TrainerReach`, `rules.go:239`; `Reach`, `classchange.go:83`, `dyes.go:77`)
and back, under the gather gate and `BehindFor`. A buffer's own errands wait for town
([buffers](#buffers)). A member of a player's party walks to an NPC out of sight only in the town
its leader stands in ([players](players.md#a-players-party), #941).
A `join` member drinks its build's buff potion (`ruleBuffPotion`) beside its leader, within
`partyBuffReach` (1000) of it, since it holds no spot to drink at (#1092).
A trainer errand that has not got its trainer's skill list `trainerErrandFor` (5 min) after it
started, its shuns between tries counted in, gives up until the next level with an INFO line; a
carry party holds none: its leader while it farms no spot yet, nor a member it carries (#1049).

## Join hold

A dispersed bot party leaves members partyless and `watchLeader` marks the leader lost
(`death.go:199-223`): `ruleLeader` would hold `LeaderWait` (5 min, `death.go:164`), whisper and
`/unstuck` (`death.go:287-317`). P1c makes a `join` bot skip all three for any loss of its bot
leader (`byLeaderBody` stays), and since today's hold (`death.go:293-298`) is the only stop for a
partyless bot (`ruleFollow` passes with `followed()` 0, `follow.go:97-103`, `command.go:277-286`,
then `newbie`, `travel`, `spot`, `farm`, `rules.go:506-511`; positions are reset with `Party`,
`party.go:259-260`), adds the **join hold** in `ruleLeader` after `byLeaderBody`: while the bot
holds a `join` slot in no party (or, from P1d, runs a [handover](leader.md#handover)) it returns
`Action{}, true`, claiming nothing; the rules before `leader` (`rules.go:475-505`: `attacked`,
`heal`, `rest`, `rebuff`, the errands) still run, so a due errand walks it within its reach as in
its party. It covers a member between invitations too. It ends
with the organizer's `unparty`, or `JoinWait` (6 minutes: `LeaderGone` plus two `PartyTick`s, a
persona default) after the bot found itself partyless with the slot set: the brain clears its slot
(`PartyLeft` `timeout`). Its one real case is a pin whose leader is gone
([organizer](organizer.md#pinned-parties)); for an auto party it bounds an organizer bug, since a
supervisor restart cancels and joins every run (`supervisor.go:279-298` `shutdown`), a lost
`unparty` is resent by the `Sent` rule, and the auto switch off sends `unparty`.

## Clearing from no party

Every clear of a slot while the bot is in no party ends the join hold and resets the leader watch
(`leaderWatch{}`): an `unparty`, the `JoinWait` clear, or any [slot clear](orders.md#slot-clearing).
Else, the dispersal having set `lost` and `JoinWait` passing `LeaderWait`, the bot would whisper its
old leader and `/unstuck` at once; freed, it plays its persona where it stands. So no bot of a bot
party whispers another (`docs/plan.md:343-344`): while the slot is set `ruleLeader` skips the
lost-leader branch for the named leader, and a clear inside the party ends with the withdrawal
or the dropped `withdraw` flag, each resetting the watch
([orders](orders.md#withdrawal-and-reply-in-order)), or leaves the bot under a player. A bot with no slot keeps today's behavior.

## The fight in a death record (#1738; new brain only)

For a bot of a bot party, its leader or a join member seated in it, the new brain's `bot: died` line
adds (one line a death, no packet; `brain/party/fightlog.go`, through death's `MemberWalk` hook):

| Field | Holds |
| --- | --- |
| `attackers` | the monsters hitting the bot |
| `party_foes` | the monsters that hit the bot or a mate within the attacker window and still stand, the longest on the party first, each as whom it last hit and how long since its first hit (`43@-12s,self@-3s`) |
| `mates` | each member of the party window, `\|` between them: class, `hp` and `mp` in percent, `dist` (-1 unknown), `age` of that position (`0s`: in sight), `cast` the last cast the bot saw of it as `skill>target@-ago` |
| `self_cast` | the bot's own last cast |

A target reads `self` (the dead bot), `own` (the caster), a mate's class, `foe` or `other`. The
record follows at most 16 monsters and ends with the life. `walk_rule` and `walk_rule_ago`
(docs/new-brain/party-follow.md, #1732) are on every line, a leader's and a lone bot's too
(docs/town-bot-deaths.md, #1690).

What it cannot say: only deaths write it, so it gives no rate of the fights that ended well with a
member low or far; a cast of a mate out of sight never arrives. Why these fields:
docs/unfamiliar-spot-deaths.md, "A party's deaths at its own spot".

## The line of a member left behind (#1720; new brain only)

A join member whose slot an `unparty` takes while it is out of range of its bot leader logs one
line, `party: unparty out of range of the bot leader` (`brain/party/behindlog.go`). Nothing else
changes: no packet, no rule. The `unparty` order names no reason, so the line is also written when a
party breaks or is dissolved with a member out of range: the organizer's drops as behind are the
lines with `behind_for` of `BehindFor` (10 min) or more, give or take the 12 s age of the leader's
report. A member that leaves on its own (`party trip: leaving the party`) writes none. One pushed out of
the server's window keeps the leader's last place; `dist` then may be in range.

The range is the organizer's 1500 in 3D. The counters run from the last decision that found the
member in the party and within it of the leader's last known place, or else from the decision that
first found the join slot, up to the last decision before the `unparty`. A reconnect starts them anew.

| Field | Holds |
| --- | --- |
| `behind_for`, `join_age`, `was_in_range` | how long out of range, how long since the slot named the leader, whether it was ever in range since |
| `dist_join`, `dist_min`, `dist` | 3D distance to the leader: the first known since the join, the least since last in range, the latest; -1 unknown |
| `leader_pos_age` | how old the leader's place was (`0s`: in sight), `""` never known |
| `leader_moves`, `leader_moved` | times the leader got farther than 1500 from where the last count left it, and the sum of those distances |
| `rules` | time by the rule that held (`follow=9m2s travel=40s none=3s`); these add up to `behind_for`; past 8 rules, `other` |
| `errands` | time by errand under way, as `rules` |
| `dead_for`, `fight_for`, `rest_for`, `unseated_for` | dead; attacking or attacked; seated or resting; not in the bot party's window. They overlap `rules` |
| `stood_for` | alive, not resting, in one place from a decision to the next |
| `route_for`, `stuck_for` | under rule `follow`: its walk to the slot under way, or ended unreachable |
| `cut_for` | on the way off cut off ground |
| `walk_failed` | why the walker's last walk, of any rule, ended unreachable; `""` when it did not |
| `trip_held`, `trip_held_for` | the return of `tripToBotLeader` that held the trip longest while the leader was farther than `Spots.MaxTravel`, and for how long (`triphold.go`); `""` and `0s` when it never was, or every decision then planned or left. One of `dead`, `no_map`, `unseated`, `on_leader_trip`, `on_own_trip`, `supply_trip`, `arena_trip`, `carried`, `leader_lost`, `no_report`, `stale_place`, `on_foot`, `no_town`, `same_town` (the town nearest the leader is nearest the member too), `town_on_foot`, `no_walker`, `off_nav`, `leader_off_nav`, `walk_on`, `recall`, `gap`, `leader_dead` |
| `trips`, `trip_dists` | gatekeeper trips after or to its leader that ended, and the distance before and after each (`52000>31000`; past 4, the last entry is the latest). An unchanged distance is a trip that did not land |

## Tests (brain unit: events and an injected clock in, packets out)

- `TestPartyJoinAssignedLeader` (P1a): the `join` leader's `AskJoinParty` is accepted while the
  claim table holds that leader for another bot, the table unchanged; a leader an earlier `join` of
  this run named is declined, slot set or none; a player's goes to the persona, also `Talbot` or
  `Abbot`, slot or none.
- `TestPartyJoinReleasesSpot` (P1c): a member holding a spot joins: held drops; one beside: its
  beside count drops.
- `TestPartyMemberLeaderLost` (P1c, on P1a's `unparty` and P1b's clears): a dispersed `join`
  member, no spot, no errand due, a fitting spot free, a monster in sight: no whisper, `/unstuck`,
  claim, move or attack, rule `leader`; attacked, it fights back; it accepts the returning leader and follows; at
  `JoinWait` it clears (`timeout`) and plays its persona, no whisper or `/unstuck` then or 10
  minutes after; likewise after `unparty`, a panel `leave` (nil) or `follow` and a GM's `leave` in
  the hold, each at least `LeaderWait` after the dispersal; a bot with no slot behaves as today.
- `TestPartyLeaderTeleported` (P2b): a member of a teleporting bot leader: no whisper or `/unstuck`;
  no spot, a Scroll of Escape, no attacker: supply trip; no scroll: walks to the last
  `PartyMemberPosition`; a bot with no `join` slot and no spot: no trip.
- `TestPartyTripMember` (#397): a member of a leader jumping by gatekeeper walks to it, talks, sends
  the same destination's link under rule `travel`, no recall, whisper or `/unstuck`; landed, it
  follows with slot and party kept. `TestPartyTripMemberLeaves`: short of the fee, past `MaxPrice`,
  with karma or refused: slot cleared `left`, withdrawal, no whisper, `/unstuck` or recall after.
  `TestPartyTripMemberOther`: a recall in the field, a landing at no destination, the leader out of
  sight, no slot: no trip.
- `TestPartyBotLeaderTown` (#995): a `join` member whose leader is reported by another town out of
  its walking reach takes the trip there under rule `travel`, landed it keeps its slot and takes
  no trip again; short of the fare, with no way back, past `MaxPrice` or with karma: slot cleared
  `left`; a leader by its own town, in sight or in its walking reach by another town, a lost
  leader or a carried member: no trip. `TestPartyBotLeaderTownOwnTrip`: its own trip still
  on ends, and `Travel.Gap` later it takes the trip. `TestPartyBotLeaderTownRefused`: refused, slot cleared
  `left`, withdrawal, no whisper or `/unstuck`. `TestStatusPaidTowns`: `Status.PaidTowns` holds the
  town whose fare and way back the adena pays, none short of either, past `MaxPrice` or with
  karma.
- `TestStrandedRecall`, `TestStrandedRecallGate`, `TestStrandedRecallSteps`, `TestWhyNoTrip`
  (#1720, `internal/brain/party`): a member out of every gatekeeper's reach reads one Scroll of
  Escape, holds while it casts and takes the trip from where it lands; no scroll, no fare or way
  back from there, or karma: it leaves; attacked or on a trip: no read; still out of reach after the
  cast: it leaves; each reason of the leave line.
- `TestTripPastAPlaceOffTheNavigation`, `TestTripKeepsTheLeadersPlaceOutOfThePlaceTable`,
  `TestTripToBotLeaderDead`, `TestTripWhileTheLeaderLiesDead`, `TestTripAfterTheLeaderStoodUp`,
  `TestBehindHold` (#1720, `internal/brain/party`), and the specs of
  `spec_party_trip_holds_test.go`: the holds above and the line's `trip_held`.
- `TestPartyMemberSupply` (P2b): a Damage and a Support member, no spot, within 1200 of the leader,
  potions gone (or a consumable out, or load past `ReturnLoad`): a trip at the next `supplyCheck`,
  slot and party kept, following after; beyond 1200, within `supplyTripGap`, or no slot and no
  spot: none.
- `TestPartyErrandWalks` (P2b): a `join` member, trainer due, none in sight: walks to the nearest
  within `TrainerReach`, learns, follows again; at 20 to a class master out of sight, with dyes due
  to a dye maker; a `lead` leader likewise, members following; a bot in a player's party or told to
  follow: none out of sight.
- `TestPartyRaise` (P3, #943): a level-20 Cleric member out of combat, the leader dead in sight,
  selects it and casts 1016, in its bot party or a player's; not in combat; a level-19 Elven Mystic
  never (`classes/elvenMystic.xml:266-267,362`). `TestRaiseScroll`: a member with no raise skill
  reads 737 (else 3936) on a selected corpse, out of cast range too; not in combat, nor on a corpse
  already offered. `TestRaiseClaims`: of two raisers one casts. `TestRaiseScrollWants`: 2 x 737 from
  20 with no raise skill, in a party, riding a visit due anyway.
