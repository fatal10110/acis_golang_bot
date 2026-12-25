# Loot: the wanted first, and the counters (#1550, part of #1548)

Notes of the `loot-wanted-first` lane. The new brain's loot only (`internal/brain/loot`); the present brain
(`internal/botclient/loot.go`) is untouched and clicks the oldest item first, held by the present-brain rows of
`TestSpecLootTakesScrollFirst` and `TestSpecLootFetchesScrollAfterTheFight`. There is no persona switch: the package
is the new brain's, and a switch would only keep the order the present brain has.

## Why

The server rolls every ordinary drop category 100 times a kill (`RateDropItems` 100), so a corpse leaves several
stacks, and keeps each for the killer and the killer's party for 15 s (`regularLootProtection`,
`killreward/droproll.go`). The queue clicked them oldest first, one click every 3 s, so ten stacks outlast the
protection. No drop-only grade-C recipe reached a bag in the fleet's life (#1548): the queue is one candidate, the
party's loot rule the other, and nothing counted either.

## The counters

Each item is counted once per event (`count.go`): **dropped** (a drop of a creature the bot fought, or a mate hit, counted
when it falls, queued or not), **queued** (the bot put it in its queue: an own drop, or a ground item the policy takes),
**picked** (its own `GetItem`), **timed_out** (a clicked head `next` gave up after `Loot.Timeout`) and **left** (it
left the ground without the bot's pickup: a stranger's `GetItem`, a `DeleteObject`, the warp, or still lying at the session's
end) or **mate** (a party member's `GetItem`: the party has it, nobody lost it). An item is picked, taken by a mate or left once:
its record goes with it. The counts are per bot: in a party every member that fought the monster, or whose mate did, counts
the drop (dropped, queued), so one scroll a party of five picks up reads dropped=5 queued=5 in the fleet, picked=1 and mate=4;
left is what nobody of the party took. In the metrics: `loot_total`, `loot_scrolls_total` (the recipe scrolls of
`TravelMap.Recipes`) and `loot_wanted_total` (the wanted items, scrolls among them), each keyed by the six events
(`bot_` prefix on the panel). A drop that is dropped and not queued is left to the party's loot rule or the radius, which
is what tells the two causes apart. Once a session, `End` (the kernel's end call) writes one line with the scrolls', the
wanted and all counts when the session met a scroll or a wanted item.

## The order

`wanted` (`wanted.go`): a recipe scroll of the travel map, or an item `Hooks.KeeperTakes` names (a party workshop's
crafting items, an order a receiver takes). `enqueue` ranks a recipe scroll first, then the other wanted items, then the rest, oldest first among equals, and behind
a head already clicked (a workshop's keeper takes every ingredient, so a scroll that fell last still stands first of ten) (`Failed` pairs the server's answers with the head). Every entry into the
queue goes through it: a kill's drop, a ground item due, an item passed over for a claim, an item the party gives back.
It queues no item the policy did not take: a scroll on the ground under `GroundFit` is still left (#1391 stays open).

A wanted head's `Loot.Timeout` runs from its first click or, when later, from the last blow the bot exchanged
(`clockFrom`): the fight that held the loot rule off (the rule waits while an attacker is left) does not use up the
time the bot had for the click, and the item is fetched after it. Another head's time runs as before.

## The walk

`walkClear`: where an item needs a walk, whether the bot's own (the pickup is closed from where it stands) or the server's
(a click on an item out of `pickupStand`, which starts a walk even on open ground), the straight line to it must
pass no live attackable monster with an aggro range and a level over the bot's plus `SpotPolicy.AggroAboveOf`, within that
range (the bound the far walk to a spot keeps, `spots/far.go` `routeSafe`). Else the item is left where it lies, a wanted one set aside (`holdBack`) and queued again (`requeueAside`) once the way is clear, within `Loot.Radius`, without holding the queue meanwhile. The
walker's route bends round the geodata; the line is a check of what the walk comes near. A template without a level or a
travel map blocks nothing.

## Pacing, and why the 3 s click stays

`lootRetry` (3 s) is the bot's own choice, not a server limit. The server has no pickup flood gate
(`network/floodprotector.go`: character select, server bypass, manufacture, multisell, dice, chats, hero voice, manor,
social, drop item, subclass); the client's packet cap is 160 a second, 80 averaged over 5 s, two floods a minute
(`network/clientstats.go`); the pickup lock after a success is 200 ms and one deferred pickup is kept
(`network/pickup.go`). `Failed` pairs each `ActionFailed` with the last click and retires the head on an answer within
`pickupStand`, so a faster re-click would only matter while walking or held, where it replaces the one deferred pickup.
Nothing here asks for more clicks: the frame bucket and the `frames` send limit still bound every frame.

## The item's lifetime

A ground item lies `AutoDestroyItemTime` 600 s on the live server (`server.properties`, the server's default; the lane
note said 1000 s), equipable items and 57, 5575, 6673 never (`AutoDestroyEquipableItemTime` 0,
`AutoDestroySpecialItemTime`). No constant here depends on it.
