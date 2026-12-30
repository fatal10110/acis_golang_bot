# Live e2e runbook

The e2e scenarios (`internal/e2e`, `cmd/bots/ui_live_test.go`) run real bots against the live
server from the owner's machine (#107). They never run in CI, never touch the server's database,
and never edit the server's config: a scenario the server cannot satisfy is recorded on the issue.

## Owner prerequisites

- **Login server:** `AutoCreateAccounts = True` (the first login of an `e2e` account creates it),
  `MaximumOnlineUsers` headroom for 8 more characters per test process (2 scenarios of 4).
- **GM characters:** at least one existing account whose character has access level 7, created
  over the protocol and promoted once by the owner: the root GMs. A run that pins no GM file
  mints the GMs its scenarios use (owner decision on #367, "GM pool" below), so the pool has no
  size limit; the harness promotes only the GMs it mints, and only through a root GM.
- **Config files** in `.e2e/` at the root of the primary checkout (gitignored; dir 0700, files
  0600, refused when readable by others):
  - `secret`: the HMAC secret the `e2e` account passwords derive from (strong, as persistent mode
    wants it);
  - `gm`, `gm2`, `gm3`, ...: the owner's GMs, one GM file each, three `key=value` lines,
    `account=`, `password=` and `character=`: the roots of minting, or the pinned pool. The
    harness keeps a lock file next to each (`gm.lock`, ...).
  - `minted-<prefix>` (`minted-e2e`): written by the harness, the accounts it minted for the
    prefix, one name a line, never a password; refused like the others when readable by others.
    Its lock file (`minted-e2e.lock`) is the mint lock, and each minted GM has a lock file of its
    own (`e2emint1.lock`, ...).
- **Allowlist:** set `BOT_E2E_ALLOWLISTED=1` only when the source address is on
  `AcceptFilterAllowlist` of both servers; otherwise logins are paced by the bot's login gate.

## Configuration

Environment variables only, each a value or a path, never a secret:

| Variable | Meaning | Default |
| --- | --- | --- |
| `BOT_E2E_LOGIN` | login server `host:port` | none: every scenario skips |
| `BOT_E2E_SECRET_FILE` | secret file | `.e2e/secret` of the primary checkout |
| `BOT_E2E_GM_FILE` | GM file, or a list of them (`:` between, `;` on Windows): pins the run's GM pool, which then never mints | unset: the run mints its GMs, rooted in every `gm`, `gm2`, ... of the primary checkout's `.e2e/` |
| `BOT_E2E_PREFIX` | account prefix; refused when it overlaps `hz` or the owner's `bots ui` panel prefix | `e2e` |
| `BOT_E2E_ALLOWLISTED` | `1`: no login spacing | unset |
| `BOT_E2E_DATAPACK` | local datapack XML directory (the panel's `town` preset): the server's own, `aCis_datapack/data/xml` of the server checkout, whose custom spawns (the class master, `spawnlist/custom_classmaster.xml`) the upstream datapack lacks (#1026) | none |
| `BOT_E2E_ALLOW_LOGINFAIL` | `1`: run the wrong-password scenario | unset |
| `BOT_E2E_GEODATA` | geodata region directory the caches were built from (docs/home.md, section 3) | none: every whole-bot scenario skips |
| `BOT_E2E_GEOENGINE` | local copy of the server's `geoengine.properties` | none |
| `BOT_E2E_GEODATA_CACHE` | geodata cache of `bots geopack` | none |
| `BOT_E2E_NAV_CACHE` | nav cache of `bots navbuild` (also needs `BOT_E2E_DATAPACK` for `doors.xml`) | none |
| `BOT_E2E_SOAK` | soak length | `16m` (past the 15 min idle timeout) |
| `BOT_E2E_RECORD` | directory the login scenario records fixtures into (the clan scenario into its `clan` subdirectory) | a temporary one |
| `BOT_REQUIRE_E2E` | `1`: a scenario whose config is missing fails instead of skipping | unset |

Every scenario that runs a whole bot (and the panel scenario) walks on the navigation (D13a): it
maps the two caches once per test process and skips without them, or fails under
`BOT_REQUIRE_E2E=1`. Build both caches outside the worktree, never in it.

The default files are found through git (`git rev-parse --git-common-dir`), so a run from a
linked worktree reads the primary checkout's `.e2e/`.

## Running

```bash
BOT_E2E_LOGIN=l2-login.iterharbor.com:2106 BOT_E2E_DATAPACK=/path/to/acis_golang/aCis_datapack/data/xml make e2e-live
BOT_E2E_LOGIN=l2-login.iterharbor.com:2106 make e2e-live-loginfail   # alone: it trips the breaker
```

One group at a time: `go test -count=1 -v -run '^TestLiveRecall' ./internal/e2e/` with the same
variables and `BOT_REQUIRE_E2E=1`.

`make e2e-live` runs in parallel:

- **Scenarios:** inside a test process, every scenario but the soak (it counts the process's
  goroutines) and the wrong-password one calls `t.Parallel`, and at most 2 run at once
  (`e2e.MaxScenarios`, `-parallel 2`). Scenarios that share ground take a group lock and run one
  at a time: the farmers on the newbie spots (farm, spots, arrows), and the bots sent to
  the village's grocer, stores, trainers and merchants. Each scenario logs in accounts of its own
  (an account group no other scenario uses): a login to an account already in game evicts that
  session.
- **GM pool:** each scenario that needs a GM leases one from the pool through a lock on its lock
  file, held until the GM logs out, so two scenarios of one process, of two processes or of two
  runs never share a GM. The kernel drops the lock of a process that dies, so a killed run never
  blocks a later one. A leased GM may carry karma from an earlier scenario's kills, and a karma GM
  never flags a bot that hits it and is a hunt target of the `pvp` persona (#569), so `EnterGM`
  sends `//set karma 0` right after login, while the GM has no target (the server then sets the
  GM's own karma, `admin_set.go`), and fails unless the server answers that it set the GM's karma
  to 0. A GM scenario logs the karma its GM entered with.
  - **Minting** (no `BOT_E2E_GM_FILE`, #367): the pool is the GMs minted for the prefix
    (`.e2e/minted-<prefix>`). With every one held, the scenario mints the next instead of
    waiting: account `<prefix>mint<N>` (`e2emint1`, `e2emint2`, ...; no scenario may use the
    account group `mint`, and a root GM file's account is never minted), its password derived from the secret like every `e2e` account's, logs in once
    (the login server creates the account) and creates its character `<prefix>mint<N>Bot`, which
    then logs out; a root GM (a free one of `.e2e/gm*`, leased like a pool GM for the few
    seconds it takes) sends `//set access <prefix>mint<N>Bot 7`, which the server stores for the
    character out of the world ahead of its next login (`admin_access.go`,
    `admin_offline.go`), so the GM's next login is a GM's and needs no relog. Then the name is
    recorded and the scenario plays the new GM. One mint runs at a time over every process (the
    mint lock); a scenario that finds the lock held waits for a GM another frees or for its own
    turn to mint, at most 2 minutes. A mint that fails records nothing; the next one mints the
    same `N` again and adopts the character already made. Minted GMs stay on the server and in
    the record, and later runs lease them before minting any more. Minting adds two logins (the
    new account's and the root's) through the run's login gate and breaker.
  - **Pinned** (`BOT_E2E_GM_FILE`): the pool is the listed files and never mints. With every GM
    held, the scenario waits for one at most 2 minutes, on a bound of the pool's own, apart from
    its deadline, then fails with `GM pool exhausted` (#250). A pinned run whose pool holds fewer
    GMs than the scenarios it keeps open at once (`-parallel`, at most 2) says so as it starts.
- **Packages:** `./internal/e2e/` and `./cmd/bots/` are separate test processes, each with its own
  login gate. They run at the same time only with `BOT_E2E_ALLOWLISTED=1`: two spaced gates
  dialing at once would burst the accept filter.

### Parallel runs

Live runs may run at the same time, as real bot runs do (several agents, or an agent and the
owner's own bots). Each concurrent run needs:

- **GMs:** the second login of an account drops the first, so two runs never share a GM session.
  Runs of this harness lease GMs through the per-GM locks and mint more when every one is held,
  so they share the pool with no pin: run the related GM scenarios in one invocation with
  `-parallel 2` (a test process keeps at most 2 scenarios open, `e2e.MaxScenarios`; a third
  waits for a scenario, not for a GM). A run of an older harness that cannot mint still pins its
  own GM files (`BOT_E2E_GM_FILE=.e2e/gm2`, or a list), and with one GM pinned runs its GM
  scenarios one at a time (`-parallel 1`).
- **Its own lock** when the run goes through `scripts/agent-tools/heavy`: `heavy` puts every e2e
  run (an argument naming `internal/e2e`, an `e2e-live` target or a `TestLive` scenario) on the
  e2e lock with a 60m timeout, never on the unit-test and lint lock, so live runs queue behind each
  other only. A run that may go in parallel (its own GMs and prefix) sets a `HEAVY_LOCK` of its
  own (`HEAVY_LOCK=/tmp/acis-bot-live-gm2.lock`).
- **Its own scenarios or its own prefix:** two runs of the same scenario at once log in the same
  `e2e` accounts and drop each other; give one of them another `BOT_E2E_PREFIX`.
- **Headroom:** each scenario keeps its cap of 4 characters online and a test process keeps at
  most 2 scenarios open, so the login server's `MaximumOnlineUsers` needs 8 more per concurrent
  test process.

Every scenario tolerates other players and bots around it: another run may play in the same town
at the same time. A scenario asserts only on its own characters, the monsters it spawned and the
packets about them (the bot's own inventory, a skill cast on the bot, a GM seeing the bot), never
on a global count, on who else is in sight, or on the absence of everyone else.

A crowded town is safe for an idle scenario character too (#743). The server aborts a connection
whose outbound backlog passes 2 MiB (`outboundHighWater`, gameserver `network/conn.go`), which
Gludin's broadcasts fill within minutes for a client that does not read. So each `e2e.Client` (a
GM's included) reads its connection all the time on a reader goroutine of its own, joined by
`Close`, not only inside `Await`. It keeps the unread events in a bounded inbox (4096) that `Await`
consumes in arrival order. A full inbox drops its oldest broadcast about others and keeps the
session's end, the answers to the character's own requests and its own moves and teleports.
`Close` logs the count of dropped events (`dropped_events`) when it is not zero.

## Safety envelope

Operational limits, not persona defaults; unit-tested with a fake target (`internal/e2e`):

- **Login pacing and the credential breaker:** every harness login of a test process passes one
  `botclient.LoginGate`, spaced under the accept filter unless allowlisted. The panel scenario's
  bots log in through the panel's own gate and breaker; the scenario first checks the panel's
  first account through the run's gate. The first refused credential halts every later login of
  the process and leaves the marker `halted` next to the secret file (account and reason, never a
  password). While the marker exists every scenario fails before it logs in, checked when the
  process opens the run, again before each scenario and before each harness login, so a test
  process running beside the one that tripped stops at its next login: the login server
  counts failed logins per address over all accounts for at least an hour, only a good login of
  the same account takes one back, and 3 ban the address (`LoginTryBeforeBan`). After a refusal,
  fix the secret file, then delete `.e2e/halted`. The wrong password is sent at most once a run,
  only with `BOT_E2E_ALLOW_LOGINFAIL=1`, after a good login of the same account, and leaves no
  marker: the next good login of that account takes its failure back.
- **Cap:** at most 4 characters of a scenario online at once, the GM's and a panel's bots
  included, and at most 2 scenarios of a test process open at once; every scenario logs its
  characters out in cleanup.
- **GM commands** (`e2e.Scope`) touch only the scenario's characters and the monsters it spawned:
  `teleport X Y Z`, `teleportto|recall|kick NAME`, `kill|res|heal|cancel [NAME]`, `set level N`,
  `set sp N` (at most 100000), `set class ID` (a player class, 0 to 118), `skill set` and `give ID [COUNT]` (at most 10000) on a targeted run
  character, `hide` (the GM's own invisibility), `set karma 0` with no target (the GM's own karma), `set karma N` (at most 1000) on a targeted run character, `spawn ID`, `delete` and `para` (paralysis) on a spawned monster. The forms
  that reach others (`kick all`, `recall party|clan`, a radius) and every server-wide command
  (announce, shutdown, reload) are refused before anything is sent. `set access` is refused to
  every scenario GM; a root GM promoting a minted one may send only `set access NAME 7`, NAME a
  character of the minted namespace (`<prefix>mint<N>Bot`), never another level (a ban is one
  below 0) and nothing else. The GM targets only run
  objects, so a command that falls back on its target cannot reach anyone else.
- **Pacing:** every frame a scenario sends passes the bot's pacer (`botclient.ConnPacer`); GM
  commands are also spaced like dialog clicks.

## What a run creates and leaves behind

- Accounts `<prefix><group><n>` (`e2ea1`, `e2ec1`-`e2ec6`, `e2er1`, `e2ew1`-`e2ew2`, `e2es1`,
  `e2ept1`, `e2esw1`-`e2esw3`, `e2ewh1`-`e2ewh2`, `e2ewl1`-`e2ewl2`, `e2efo1`, `e2efb1`, `e2esu1`-`e2esu3`,
  `e2erv1`-`e2erv3`, `e2ef1`, `e2ek1`, `e2en1`-`e2en2`, `e2em1`, `e2etw1`, `e2eg1`, `e2etd1`-`e2etd2`,
  `e2est1`-`e2est3`, `e2ems1`, `e2ech1`-`e2ech2`, `e2et1`, `e2egw1`, `e2egb1`-`e2egb2`, `e2ear1`,
  `e2epn1`, `e2ewm1`, `e2ewr1`, `e2ews1`, `e2evm1`-`e2evm3`, `e2eearn1`) and
  the panel's `<prefix>p1`, `<prefix>p2`, each with one character whose name carries the bot
  marker. They stay on the server; later runs adopt the same characters.
- The valuables scenarios' buyer `<prefix>vb1` (`e2evb1`), no GM, with one human fighter whose
  name does **not** carry the bot marker, so the merchant answers it: the first of the fixed
  candidates `buyerNames` (`internal/e2e/valuables_buyer_test.go`) the server accepts; the
  scenario fails before it logs in when the marker marks one (`checkUnmarkedNames`). It destroys the valuables it bought
  when the scenario ends and keeps the adena it was given. `e2evm2`, the warehouse scenario's
  merchant, ends each run carrying one Sword of Watershadow and one Tears of Eva; the next run's
  scripted login destroys that Tears (and any second sword) before its bot logs in.
- The chat scenario's speaker `<prefix>ch3` (`e2ech3`), no GM, with one human fighter whose name
  does **not** carry the bot marker, so the bot under test answers its whispers: the first of the
  fixed candidates `speakerNames` (`internal/e2e/chat_speaker_test.go`) the server accepts, checked
  like the buyer's. Every GM, minted or pinned, carries the marker, so no GM can be the speaker
  (#485).
- The minted GMs `<prefix>mint<N>` (`e2emint1`, ...), each with one character `<prefix>mint<N>Bot` of
  access level 7, recorded in `.e2e/minted-<prefix>`; later runs lease them again. They stay
  until the owner retires them (`//set access <name> 0` from a GM, then delete the record's
  line).
- Characters end where the scenario left them (a recalled bot next to the GM, a killed one in a
  village); nothing is restored but the level below.
- `TestLiveFarmFight` sets its farmer to level 5 and runs it with every item but adena, potions
  and shots marked as junk: each run the farmer drops all its unequipped loot at its spot, where it
  lies until the server clears it, so the farmer's inventory never fills up across runs. The GM then
  gives it Power Strike, 10 Healing Potions, 500 no-grade soulshots and 3 Stems (a gift waits while
  the inventory is full); what it did not use stays with it. Other farmers keep their loot and the
  levels they gained, but `TestLiveNavPickUpObstacle`, whose level 5 farmer drops its junk the
  same way; `TestLiveSpots` sets its first farmer back to level 1 at the end, as
  `TestLiveFarmStarters` and `TestLiveSpotSpread` do theirs (`runFresh`: a character a failed
  cleanup left above the scenario's level is set back to 1, then logs out and enters again, so its
  new brain claims a spot for level 1, #268), and `TestLiveSupplyTrip` sets its farmer to level 6 at the start (#258: past level 14 in its
  Squire's gear, every Talking Island spot that fit it was an aggressive pack that killed it).
- `TestLiveEarn`'s orc mystic `e2eearn1` keeps its death penalty, level and loot between runs:
  each run lifts a penalty above level 1 with Scrolls: Recovery, has it die to a GM-spawned
  Lizardman with karma until the penalty is level 1 (a death with karma always raises it, the GM's
  `//kill` never does), sets its karma back to 0 and its level to 5, and destroys its adena, its
  healing potions and any Scroll: Recovery of its level (a run that failed before the read leaves
  one, and the bot reads it on entry; the potions an earlier run's supply trip bought make spots fit
  it at penalty 1 by the HP they restore, so it would farm one rather than earn, #812). Only this scenario plays the account, so no other meets the penalty. The run ends with the penalty
  lifted to 0 (the bot buys and reads a Scroll: Recovery, #583) and the adena left over; the next
  run seeds them all again.
- `TestLiveArrows` makes the GM visible (`//hide` toggled off, it logs in invisible and no monster
  fights an invisible player) and lets the GM land the first hit on a spawned wolf (`gmProvoke`),
  which then fights the GM: the datapack's monsters of the Warrior AI attack nobody on sight.
- The M4 scenarios seed with `give` only: adena for purchases, trades and the town bot's gatekeeper
  hop (Gludin, 18000), Stems (1864) for the merchant visit's sale and the trade, and Steel Powder
  (1664), loot no NPC shop sells, for the stores. The
  merchant bot `e2em1` spends all its adena on Lesser Healing Potions each run, the town bot
  `e2etw1` all but 19000, and both keep what they bought; the town bot ends in another town, the
  Newbie Guide's bot `e2eg1` at level 8 with the newbie buffs. The buyers keep what they
  bought and the adena they did not spend. `TestLiveChatReplies` has its speaker say one line on the
  shout and one on the trade channel ("e2e test line, please ignore"), which other players in
  the region see.
- `TestLiveTrainer` sets its mystic to level 1 with no SP at the start and the end (the server
  takes away the skills a lower level does not allow), and in between to levels 10 and 15 with
  20000 SP; it ends next to the village's trainers. The GM gives a Spellbook: Heal only when the
  trainer asks for one; learning takes it.
- The gear scenarios (`TestLiveGearWear`, `TestLiveGearBuy`, `TestLiveArrows`) first enter each of
  their characters alone and strip it to its starting set: every weapon, armor and jewelry piece
  and every arrow an earlier run left it, worn or not, is destroyed (`RequestDestroyItem`, sent by
  the harness only: the server refuses to drop the starting weapons, and drops would litter the
  village), and a starting piece it lost is given by the GM and worn again. The buyer of
  `TestLiveGearBuy` starts from a GM-given Short Sword, Shirt and Pants instead, as the starting
  set cannot be sold. For the buying scenarios the GM then tops the character's adena up to 30000
  (gives of at most 10000) and recalls it next to its first merchant, so that its bot logs in with
  something to buy in reach (a bot that finds nothing to buy holds its shop errand off for five minutes);
  `TestLiveGearWear`'s GM gives the pieces instead. The bots keep what they bought and the adena
  left, until the next strip.
  Every strip also lifts the death penalty earlier runs left the character, so a scenario judges
  the same character every run: it logs the level from the entry `EtcStatusUpdate`, the GM gives
  as many Scrolls: Recovery of the character's level band as it lacks, and the character reads
  one per 10 s reuse until the server reports the penalty lifted (SystemMessage 1917). A scroll
  the server refuses or never answers fails setup, naming the level.
  The kit farms (`TestLiveBuildFighters`, `TestLiveBuildMystics`, `TestLiveBuildMixed`) lift it with
  the bot running
  instead (#812): once the farmer is at the kit level, the GM tops it up to one Scroll: Recovery
  of its band per penalty level and the bot reads them itself until its status shows level 0. A
  death to a monster raises the penalty on the server's chance roll even without karma, so these
  characters gather it across runs.
  `TestLiveArrows` ends with the GM visible at the Talking Island newbie spots.
- `TestLiveFarmFight`'s GM tops the farmer's soulshots up to 500 rather than giving 500 every
  run: its pinned character keeps them, and they weigh 4 each.
- Monsters the GM spawned are deleted in cleanup; one a bot killed is gone already. A `//spawn`
  never respawns.
- The GM's commands land in the server's GM audit log.
- `BOT_E2E_RECORD` fixtures, when set; the panel's temporary data directory is removed.

## Scenarios

| Scenario | Needs | Covers |
| --- | --- | --- |
| `TestLiveLoginEnterLogout` | login | #4 login-enter-logout, #7 recorded frames decode, #8 world model |
| `TestLiveLogoutRefusedInCombat` | GM | #4 refused logout, #12 AccountInUse after a dropped socket |
| `TestLiveWrongPassword` | `BOT_E2E_ALLOW_LOGINFAIL=1` | #4 wrong password, the breaker |
| `TestLiveCharacterClasses` | login | #10 races and classes, CharCreateFail 2, relogin by name |
| `TestLivePinning` | login | #92 known name, adoption, the refusals |
| `TestLiveReconnectAfterKick` | GM | #12 reconnect after `//kick` |
| `TestLiveRecallReappear` | GM | #11 `//recall` reappear |
| `TestLiveKilledBotRevivesInVillage` | GM | #11 revive in the village |
| `TestLiveSoak` | login | #9 soak past the idle timeout, #14 flat metrics |
| `TestLivePanelBots` | datapack | #94, #96, #89 panel create, despawn, respawn, restart |
| `TestLivePartyGMInviteLeave` | GM | #17 GM invite, GM leads; #19 whispered `leave` |
| `TestLivePartySwarmOneJoins` | login | #72 a player invites two bots of one swarm, one joins |
| `TestLiveWhisperCommands` | GM | #19 `invite me`, `follow`; a non-commander's `follow` ignored |
| `TestLiveWhisperLookup` | GM | #19 commands through the access level check (a counting stand-in for the database): a non-GM's three `invite me` checked once and never answered, the GM's checked once and answered |
| `TestLiveFollow` | GM | #18 follow from out of sight, settle, walk and run; #148 the GM leaves the bot's sight by teleport |
| `TestLiveFollowAcrossBand` | GM | #141 follow out of sight across Talking Island's band of refused cells (acis_golang#5412), on the bot's own route (#159) |
| `TestLiveFollowLedge` | GM | #147 follow out of sight over the ledges past that band, on the bot's own route |
| `TestLiveSupport` | GM | #22 buffs, heal under 60 %, assist after the leader's hit, renewal |
| `TestLiveRecoverVillageRestart` | GM | #24 village restart after `ResurrectWait`, back to the GM |
| `TestLiveRecoverLeaderLogout` | GM | #24 leader logout: `LeaderWait`, `/unstuck`, town |
| `TestLivePlayerPartyRecall` | GM | #941 the GM leads a bot out of town and teleports in its sight: the bot reads its Scroll of Escape within 30 s, lands in the village, stays in the party |
| `TestLiveFarmFight` | GM, datapack | #20 melee and Power Strike kills of a GM-spawned monster, #23 potion and auto soulshots, #29 loot pickup and junk drop |
| `TestLiveSpots` | GM, datapack | #27 two farmers claim fitting spots within the cap, #38 an outleveled farmer leaves its spot for good |
| `TestLiveEarn` | GM, datapack | #530 the earning mode (#527): a level 5 orc mystic under a death penalty a monster gave it with karma, and no adena and no healing potion, claims an earning spot and picks up adena; #583 the pickup pays a Scroll: Recovery: the bot buys it in Orc Village, reads it, its death penalty lifts 1 -> 0 (msg 1917) and `Status.Earning` turns false |
| `TestLiveFarmStarters` | GM, datapack | #133 a level 1 elf, dark elf and orc farmer each claim a spot of their own newbie zone and kill a monster there |
| `TestLiveMerchantBuySell` | GM, datapack | #31 a merchant visit buys potions and sells junk: potion, adena and stem counts from the bot's inventory packets |
| `TestLiveMerchantBuySellHunterSupplies`, `TestLiveMerchantBuySellNewBrain` | GM, datapack | #1160 `TestLiveMerchantBuySell` for the hunter with supplies (`botclient.HunterSuppliesPersona`) on the present brain and on the new one (`internal/brain`), an account each; a fresh account's starter junk makes a sell visit due at the first decision, and when that runs at the login point, before the recall to the grocer, no merchant is in reach and the search sets the shop's five-minute retry gap; until #1451 the recall did not end it and a fresh account waited out the gap on either brain (3 of 6, 2026-12-23), now the recall, a loading-screen teleport, ends the gap of a failed search (not at the landing of a supply trip that goes on); a used account, its junk sold, plays the scenario in 8 s |
| `TestLiveTownErrands` | GM, datapack | #33 the town persona's errand cycle, a merchant visit then a gatekeeper hop; #32 the hop's teleport, the bot seen by the GM at the destination |
| `TestLiveTownErrandsHunterTown`, `TestLiveTownErrandsNewBrain` | GM, datapack | #1161 `TestLiveTownErrands` for the hunter with the town errands (`botclient.HunterTownPersona`) on the present brain and on the new one, an account each; the persona has no town policy, so the scenario gives it the town persona's (`Town`, idle drift), shortened as the original is |
| `TestLiveTownIdle` | GM, datapack | #567 a town bot logged out in the field walks to its nearest town, Talking Island village, on its idle drift and drifts around the town point there, never back to its login point |
| `TestLiveNewbieGuideBuffs` | GM, datapack | #32 a level 8 bot asks the Newbie Guide and gets its buffs |
| `TestLiveNewbieGuideBuffsHunterTown`, `TestLiveNewbieGuideBuffsNewBrain` | GM, datapack | #1161 `TestLiveNewbieGuideBuffs` for the hunter with the town errands on both brains, over the arm's persona with `partyPersona`'s cut |
| `TestLiveTradeFromBot` | GM | #34, #82 a second client buys a bot's stems by trade; short of the price the bot cancels, never confirms |
| `TestLiveTradeFromBotHunterTown`, `TestLiveTradeFromBotNewBrain` | GM | #1163 `TestLiveTradeFromBot` for the hunter with the town errands on both brains, the trade feature and the trade policy added to the preset's persona: the bot's answer, add, confirm and cancel of the trade |
| `TestLiveTradeFromBotHunterMarket`, `TestLiveTradeFromBotMarketNewBrain` | GM | #1163 `TestLiveTradeFromBot` for the hunter at the market (`botclient.HunterMarketPersona`) on both brains, an account of the group `tdm` each: the persona has the trade, the scenario sets the stems' price |
| `TestLiveStoreSale` | GM, datapack | #35 a second client buys out a bot's private store, which closes sold out |
| `TestLiveStoreClosesOnFollow` | GM, datapack | #77 a GM's `follow` closes the bot's open store, and the bot follows |
| `TestLiveMerchantSwarm` | GM, datapack | #111 a merchant-preset bot with loot in town opens its store, seen by the GM |
| `TestLiveChatReplies` | GM | #36 one whispered reply after the delay; none to a repeat sender, a marked name, shout or trade |
| `TestLiveTrainer` | GM, datapack | #21 a level 10 mystic visits its class trainer (the spellbook when asked), #39 Heal's level offered from level 14 learned after the level-up to 15 |
| `TestLiveTrainerHunterTown`, `TestLiveTrainerNewBrain` | GM, datapack | #1161 `TestLiveTrainer` for the hunter with the town errands on both brains, in the account group `tr` (`tn` is `TestLiveTownStuck`'s); the persona's table pins Heal for the mystic, which the Damage role's kit does not learn |
| `TestLiveMysticStart` | GM, datapack | #134 a low level human mystic at its start point (a level up after the recall starts its errand there, #241), whose legs and /unstuck recall the server keeps there (acis_golang#5412), gives its trainer walk up within minutes and stays off it |
| `TestLiveMysticStartHunterTown`, `TestLiveMysticStartNewBrain` | GM, datapack | #1161 `TestLiveMysticStart` for the hunter with the town errands on both brains; Heal pinned in `LearnSkills` as in the trainer arms |
| `TestLiveGradePenalty` | GM, datapack | #436 a level 1 fighter that logs in wearing D-grade boots over its starting set is held by the grade penalty (skill 4267 in its SkillList), takes the boots off, and its snapshot shows the penalty gone and its load |
| `TestLiveGradePenaltyHunterTown`, `TestLiveGradePenaltyNewBrain` | GM, datapack | #1161 `TestLiveGradePenalty` for the hunter with the town errands on both brains |
| `TestLiveGearWear` | GM, datapack | #79 shield, necklace and two rings worn, a better ring for the lesser, a two-handed sword worn and the shield taken off |
| `TestLiveGearWearHunterTown`, `TestLiveGearWearNewBrain` | GM, datapack | #1161 `TestLiveGearWear` for the hunter with the town errands on both brains |
| `TestLiveGearBuy` | GM, datapack | #40 a better piece bought and worn, the old one sold; #79 a rogue's table buys and wears a dagger |
| `TestLiveGearBuyHunterTown`, `TestLiveGearBuyNewBrain` | GM, datapack | #1161 `TestLiveGearBuy` for the hunter with the town errands on both brains, its supplies off (`suppliesOff`): a Damage role's use meter has it spend the 30000 adena on shots at the grocer before any gear |
| `TestLiveArrows` | GM, datapack | #85, #102 an archer's table wielding a sword buys a bow and its arrows, wears the bow, and shoots without NotEnoughArrows |
| `TestLiveArrowsHunterTown`, `TestLiveArrowsNewBrain` | GM, datapack | #1161 `TestLiveArrows` for the hunter with the town errands on both brains: the buying half only (the bow and its arrows bought, the bow worn only with arrows), its supplies off; the shooting half (the wolf, the shots) waits on the assist order, which is the party feature's (`ErrNoPartyFeature`) |
| `TestLiveShotsByGrade` | GM, datapack | #169 a level 20 fighter with a no-grade Falchion, its shots and a D Saber but no D shots keeps the Falchion, no-grade shots on and spent; given D shots past its minimum it wears the Saber, D shots on and spent, no-grade ones off |
| `TestLiveShadowRental` | GM, datapack | #891 a level 46 fighter with Expertise C and seeded adena rents a C shadow weapon from Graham (30084) in Giran, list 319463002, and wears it; the Short Sword it replaced stays carried |
| `TestLiveShadowRentalHunterTown`, `TestLiveShadowRentalNewBrain` | GM, datapack | #1161 `TestLiveShadowRental` for the hunter with the town errands on both brains, playing the preset's Damage role: the gear model values a worn or rentable shadow weapon as the weapon it is (#1479), so it rents the better one over a listed permanent weapon |
| `TestLiveDualExchange` | GM, datapack | #891 a level 46 Gladiator with Expertise C, two GM-given Crimson Swords and 54 Crystal D exchanges them at a Giran blacksmith (list 1001) for Crimson Sword*Crimson Sword and wears it |
| `TestLiveDualExchangeHunterTown`, `TestLiveDualExchangeNewBrain` | GM, datapack | #1161 `TestLiveDualExchange` for the hunter with the town errands on both brains |
| `TestLiveTownPrep` | GM, datapack | #170, #182 a farmer logged in next to the grocer with adena buys shots, Lesser Healing Potions and two Scrolls of Escape before it claims a spot, under 45 % load, and keeps the scrolls |
| `TestLiveTownPrepHunterSupplies`, `TestLiveTownPrepNewBrain` | GM, datapack | #1160 `TestLiveTownPrep` for the hunter with supplies on the present brain and on the new one, an account each |
| `TestLiveSupplyTrip` | GM, datapack | #175, #182, #251, #258 a level 6 farmer whose shots run out within ten minutes reads a Scroll of Escape at its starter spot (a walk or a death home fails), lands in the village, restocks its shots and scrolls before it leaves, and farms a spot again |
| `TestLiveSupplyTripHunterSupplies`, `TestLiveSupplyTripNewBrain` | GM, datapack | #1160 `TestLiveSupplyTrip` for the hunter with supplies on the present brain and on the new one, an account each; the arms played 150 to 170 s, the test 3.5 to 8.5 minutes with its waits (measured 2026-12-23) |
| `TestLiveBuffPotion` | GM, datapack | #176 a fighter drinks a Potion of Alacrity at its spot; one hasted (Haste given by the GM, of the potion's stack type and order) drinks none |
| `TestLiveStoreBuy` | GM, datapack | #177 a bot buys the shots it wants from a second client's sell store at the listed price, not a Scroll of Escape listed over its price cap |
| `TestLiveStoreBuyHunterMarket`, `TestLiveStoreBuyMarketNewBrain` | GM, datapack | #1163 `TestLiveStoreBuy` for the hunter at the market on both brains: the buyer plays the arm's persona with its supplies on; the three arms run one at a time (`openGroundStore`) |
| `TestLiveMarketGearHunterMarket`, `TestLiveMarketGearMarketNewBrain` | GM, datapack | #1163 `TestLiveMarketGear` (the zero arm is the unchanged `TestLiveMarketGear`) with the customer the hunter at the market on both brains: it reads the board, buys the C-grade shield at the present brain's workshop store and wears it; the three arms run one at a time (`marketGludin`) |
| `TestLiveMarketWorkshopHunterMarket`, `TestLiveMarketWorkshopMarketNewBrain` | GM, datapack | #1163 `TestLiveMarketWorkshop` (the zero arm is the unchanged test) with the customer the hunter at the market on both brains: it buys the shirt at the workshop's sell store, sells it the textures at its buy store and orders its gaiters at its workshop; one at a time (`marketTI`) |
| `TestLiveClassChangeDyes` | GM, datapack, class master | #178 a new fighter becomes a Warrior at the class master at 20 and a Gladiator at 40; #179 it buys and draws its two Warrior symbols in Gludin, then removes them and draws its three Gladiator symbols, each draw answered by its HennaInfo, dye InventoryUpdate and SymbolAdded before the next; fails if the master (shown as 31228 "Hasha", #343) is not at its Talking Island spawn |
| `TestLiveClassChangeDyesHunterTown`, `TestLiveClassChangeDyesNewBrain` | GM, datapack, class master | #1161 `TestLiveClassChangeDyes` for the hunter with the town errands on both brains, a new character each run |
| `TestLiveEnchantSafeHunterTown`, `TestLiveEnchantSafeNewBrain` | GM, datapack | #1161 `TestLiveEnchantSafe` (#181: a level 20 fighter wears a D saber and enchants it to the safe +3 with four scrolls, one a visit) for the hunter with the town errands on both brains |
| `TestLiveClanWarehouseHunterTown`, `TestLiveClanWarehouseNewBrain` | GM | #1161 `TestLiveClanWarehouse` (#186: the bot founds a clan, deposits skins at a warehouse keeper and takes them back) for the hunter with the town errands on both brains: the warehouse package needs the persona's `Warehouse.Want` and the clan id of its status, not the clan member feature, which the persona lacks |
| `TestLiveSevenSignsJoinHunterTown`, `TestLiveSevenSignsJoinNewBrain` | GM, datapack, class master | #1161 `TestLiveSevenSignsJoin` (X18: a member named in `Persona.SevenSigns` signs up with Dusk and is let into a catacomb) for the hunter with the town errands on both brains, the member named by the scenario (the preset names none); skipped outside the Competition period, as the original is |
| `TestLiveNavPickUpObstacle` | GM, datapack | #239 a level 5 farmer kills wolves the GM spawns and paralyses (a spawned monster wanders) at a measured site, recalled to its spot before each one, until it turns to a drop where the straight walk from where it stands fails: its kill spot for the first drop, the drop before for each next one (no site closes every drop spot: a scatter step blocked at once leaves the item on the corpse); it walks to a `StandPickUp` stand point, picks the item up from there, and the item reaches its inventory |
| `TestLiveLongLines` | GM | #502 the GM stands where the server held the bot in each of the 11 long-line desyncs of the 2026-11-25 home run and clicks the bot's target, twice: the server walks straight to the click exactly where the bot's `CanMove` opens the line (all 11) |
| `TestLiveValuablesTradeSale`, `...NewBrain` | GM, datapack | #402 a merchant-preset mystic given a Sword of Watershadow says a Trade line the unmarked buyer hears; the buyer's offer gets a counter, the counter an agreement and the merchant's TradeRequest, which the buyer accepts and pays: settled at that price (both inventories); private links at Rolfe only, the sword never worn |
| `TestLiveValuablesWarehouse`, `...NewBrain` | GM, datapack | #402 with `RoundGap` lowered, the merchant (its cap off, so what earlier runs left goes in too) deposits the unsold sword at Rolfe after its round (30 adena a row), the GM gives it Tears of Eva, and its next round withdraws the sword at Rolfe before one Trade line naming both; no `_DepositP`/`_WithdrawP` names Rant |
| `TestLiveValuablesRelease`, `...NewBrain` | GM, datapack | #402 with `HoldRows` 1, a round with both valuables releases them: no deposit, the store lists only released valuables at their floor, and the buyer buys them there at the listed prices (what earlier runs left listed too) |
| `TestLivePvPDuel`, `...HunterPvP`, `...PvPNewBrain` | GM, datapack | #420 (X5) GM, client, `pvp` bot on open ground west of Gludin: the bot accepts the client's duel and fights it, the duel ends without a death (a death before `ExDuelEnd`, a hit leaving under 0.5 HP, is the server's own case: #1527, the duel is played once more) and both get their CP, HP and MP back |
| `TestLivePvPChallenge`, `...HunterPvP`, `...PvPNewBrain` | GM, datapack | the client whispers `duel` to the `pvp` bot, which challenges it (the client reads the ask naming the bot; a refusal reads on the bot's watch), the client accepts, the duel starts and ends with no death (the #1527 case ends the scenario as passed) |
| `TestLivePvPOwnChallengeHunterPvP`, `...PvPNewBrain` | GM, datapack, geodata | #1520 the bot of the hunter at the PvP modes holds a level 1 to 3 spot of no monster at `pvpGround` (`pvpOwnSpot`, so `roams` holds), wears the Falchion, and is healed; the client, which logs in at `pvpGround` in the bot's sight, is first recalled to Gludin's town and healed there before the bot starts, then recalled into its sight and never whispers (no 1927 on the bot's watch before that recall): the bot's own `challenge` row asks it (the client reads the ask naming the bot; a refusal reads on the bot's watch), the client accepts, the duel starts and ends with no death (the #1527 case ends the scenario as passed). No zero arm: the scenario is new |
| `TestLivePvPHunt`, `...HunterPvP`, `...PvPNewBrain` | GM, datapack | the GM gives the `pvp` bot a Falchion (68) and waits until it is worn, then sets the client's karma: the bot's rule `hunt` hits the client, which never attacked |
| `TestLivePvPFightBack`, `...HunterPvP`, `...PvPNewBrain` | GM, datapack | #420 (X4) GM, client, `pvp` bot: the client force-attacks the bot, which fights back; the client stops, its flag runs out, and the bot leaves it be |
| `TestLivePvPArena`, `...HunterPvP`, `...PvPNewBrain` | GM, datapack | #420 (X4b, X5, X11) GM, client, two `pvp` fighter bots sent on their arena trip into the Gludin arena: a bot that dies there keeps its experience, restarts in Gludin village and walks back into the arena |
| `TestLivePvPHealer`, `...HunterPvP`, `...PvPNewBrain` | GM, datapack, class master | #420 (X9, M11) GM, client, an M11 bot party of a `farmer` leader and a `support` Cleric (`SupportFlagged`): the GM attacks the leader and the client heals the GM (flagging itself); the leader fights back and targets the client, and the Cleric heals the flagged leader |
| `TestLiveStrandedCarry` | GM, datapack | #956 (part), #957, #1045 a broke level 4 human mystic (Damage, 1,000 adena, fresh) recalled to Gludio and logged in again is stranded (`Status.Stranded`); it joins the bot party of a fresh level 29 fighter, 25 levels above it, with no class master errand (the invitation under a refusal check), reads `Status.Carried`, not `Stranded`. Gludio has no spot of level 10 or under within 57,000 and no jump under 1,000 adena reaches one: the GM gives the leader 100,000 adena, the leader hands the mystic the fare it lacks by a trade inside the party (#970; the trade request under a refusal check, a settled `SendTradeDone` on the mystic within 4 minutes), the leader's status reads `CarryTrip` on the way (#1045), the party jumps, and within 12 minutes the mystic stands within 2,000 of its leader, which holds a spot of the band 10,000 or more from Gludio; it farms there carried for 2 minutes, never dying on the way |
| `TestLiveStrandedCarryHunterMarket`, `TestLiveStrandedCarryMarketNewBrain` | GM, datapack | #1162, #1163 `TestLiveStrandedCarry` for the hunter at the market on both brains: the mystic and its leader play the arm's persona (the leader's fare hand-over is a trade) |
| `TestLiveDemandParty` | GM, datapack | #1060 (DH7, part) a Gludio workshop (where the escape from the Turek lands, #1077) without the Soulshot D recipe wants its scroll (1804), so the demand ledger lists it with a hunt worth; a level 27 Scavenger farming a lower spot 24,000 from the Turek with no wanted item (adena alone) and a level 30 Cleric of no spot registry are formed into a demand party on the Turek War Hound by the organizer (demand parties on, a 0 margin, a 30,000 reach, the workshop at weight 0), the Scavenger leading and receiving, the Cleric its non-hitter; the GM grants the Scavenger the scroll, it marks its want claim found and the party ends on the find; the Scavenger then takes its sale trip and sells the scroll to the workshop, which learns recipe 20 |
| `TestLiveDemandPartyHunterMarket`, `TestLiveDemandPartyMarketNewBrain` | GM, datapack | #1163 `TestLiveDemandParty` with the healer the hunter at the market on both brains; the workshop and the Scavenger stay the present brain's (the scroll sale is the recipe project's) |
| `TestLiveDemandScrollShots` | GM, datapack | #1060 (DH7, part) the find's road to the customer: a level 27 Scavenger farming a spot below its level east of Gludin (the party scenario holds the Turek order) is granted the scroll by the GM, marks its claim found and takes its sale trip to Gludin, where it sells the scroll to the workshop by the scroll sale; the workshop learns recipe 20, is given a Crystal D and 3 Soul Ore and logged in again (its town spell crafts at its start), crafts Soulshots D and lists them, and a level 25 customer wielding a Saber buys them at its sell store |
| `TestLiveDemandScrollShotsHunterMarket`, `TestLiveDemandScrollShotsMarketNewBrain` | GM, datapack | #1163 `TestLiveDemandScrollShots` with the customer the hunter at the market on both brains: its demand of Soulshots D and its buy at the workshop's store; the workshop and the Scavenger stay the present brain's |

The scenarios of the hunter with the town errands (#1161; `hunter-town`, `botclient.HunterTownPersona`) are
the `...HunterTown` (present brain) and `...NewBrain` (new brain) rows above: one function per scenario over an
arm (`supplyArm`, `armTownPresent` and `armTownNewBrain` in `internal/e2e/town_arms_live_test.go`; the account
group beside the arm's one-character suffix, at most 14 characters with the seven digits of a fresh account), the
original test unchanged on its own persona. What the arms change beside the persona, and why:

- The Damage role's use meter sizes the shots, potions and scrolls the hunter buys, so a scenario about another
  purchase (`TestLiveGearBuy`, `TestLiveArrows`) runs the arms with `suppliesOff`; the supplies' own scenarios
  are the hunter-supplies ones above.
- The preset has no town policy and names no Seven Signs members, so `TestLiveTownErrands` gives the arm the town
  persona's `Town` and idle drift, and `TestLiveSevenSignsJoin` names its member, as it does for the default one.
- The Damage role's kit does not learn Heal (the Support role's), so `TestLiveTrainer` and `TestLiveMysticStart`
  pin it in the arm's `LearnSkills`.
- The assist order is the party feature's, which the preset lacks: the `TestLiveArrows` arms play the buying half
  (the bow and its arrows bought, the bow worn only with arrows) and leave out the wolf, the shots and the assist
  order; the shooting half waits on the party feature.

Not played on the preset, each with its reason: `TestLiveTownIdle` and `TestLiveTownStuck` (the town persona's idle
drift and town hops with no travel to a spot: the preset has neither unless a policy is given, and the
`TestLiveTownErrands` arms cover the hop); `TestLiveMarketGear` (the market arms below play it) and the valuables, store, trade, market, crafting,
workshop, party, duel, arena and siege scenarios (features the preset lacks); `TestLiveWeightOverload` and
`TestLiveShotsByGrade` (the supplies' and shots' scenarios, not the town errands').

The scenarios of the hunter in a party (#1162; `hunter-party`, `botclient.HunterPartyPersona`) are the
`...HunterParty` (present brain) and `...NewBrain` (new brain) functions of the party scenarios, built as the town
arms are (`armPartyPresent` and `armPartyNewBrain`, `internal/e2e/party_arms_live_test.go`; the account group beside
the arm's suffix, `bpf` and `bpfh`, `bpfn`), the original test unchanged on its own persona:

| Scenarios (`TestLive` and the suffixes `HunterParty`, `NewBrain`) | Needs | What it holds |
| --- | --- | --- |
| `BotPartyForms` | GM, datapack | #392 a leader and two mystics form a bot party and farm: the members follow the leader to its spot and each is paid exp |
| `BotPartyRaise`, `BotPartyScrollRaise` | GM, datapack (Raise: class master); GM | #392, #943 a Cleric (a new character each run) or a member holding a Scroll of Resurrection raises the leader the GM killed, before its restart |
| `BotPartyPlayers`, `PlayerPartyRecall`, `PartySwarmOneJoins` | GM; GM, datapack; login | the bots take a player's `join`, a GM's `invite me` out of the bot party, a player's party and its recall by Scroll of Escape (#941), and two bots of one swarm share the claims (#72); `PlayerPartyRecall` plays the group `ppr` on the arms, `pr` is the rooms' |
| `BotPartyCrossTown` | GM, datapack | a Gludio healer joins a Gludin leader by invitation and takes the gatekeeper to it, the slot kept |
| `PartyRoomJoin`, `PartyRoomInvite`, `PartyRoomGMFill` | GM | #438, #845 the party rooms: the bot lists the rooms and joins one, accepts a room invitation, two bots of one process fill a GM's room |
| `PartyGMInviteLeave`, `WhisperCommands` | GM | #17, #19 a GM's invitation, `leave`, `invite me` and `follow` |
| `Follow`, `FollowAcrossBand`, `FollowLedge`, `FollowMovingLeader` | GM | #18, #141, #147, #306 following a leader in and out of sight |
| `BotPartyMixedNewLeader`, `BotPartyMixedPresentLeader` | GM, datapack | #1091 one bot party of both brains (accounts `mxa`, `mxb`): the leader on one brain and its two members on the other and the first, the claims between them one table, formed in the organizer's order, farming |

What the arms change beside the persona, and why:

- The members and followers play the Support role as `partyPersona` does (`supplyArm.member`) and the leader the
  Damage role as `bpLeaderPersona` does (`supplyArm.leader`): the persona is the same on both brains, the role is
  the scenario's. The scenarios' own tuning (the Cleric's class change build, `ResurrectWait`, the rooms' list
  interval, the follow distances) follows it.
- The supplies are off (`suppliesOff`) and the errands are cut as `partyPersona` cuts them: the subject is the
  party, not the shop.
- A scenario with no datapack runs the arm's bot with no spots and no travel map, as the zero arm does.
- The three room scenarios run one at a time (the group `partyRooms`: the rooms are one list on the server), and
  so do the three arms of `TestLiveSupport` (`supportField`: `GMClient.Spawn` takes any orc of its npc id in
  reach, so two arms would fight for one). The whisper scenario's arms take the account group `wp` (`wh` is the
  clan warehouse's: a second login evicts the first).
- `TestLiveBotPartyLeaderDeath` and `TestLiveSupport` have arms too and gate nothing: #1375 fails on main at its
  last step on the present brain, #950 is flaky beside other party scenarios.

Not played on the preset, each with its reason: `TestLiveStrandedCarry` (the carry waits on the fares: the hunter at
the market below plays it), `TestLiveStoreClosesOnFollow` (the store), the demand, the PvP and the workshop party
scenarios (features the preset lacks; the demand scenarios are the market arms' below).

The scenarios of the hunter at the market (#1163; `hunter-market`, `botclient.HunterMarketPersona`: the hunter in a
party and the market and the trade) are the `...HunterMarket` (present brain) and `...MarketNewBrain` (new brain)
functions of the market scenarios, built as the party arms are (`armMarketPresent` and `armMarketNewBrain`,
`internal/e2e/market_arms_live_test.go`; the account group beside the arm's suffix, `h` and `n`: `tdm` for the trade,
`sb`, `mkg`, `mkw`, `dhp`, `dhs`, and `sc` + a role letter for the carry), the original test unchanged on its own
persona:

| Scenarios (`TestLive` and the suffixes `HunterMarket`, `MarketNewBrain`) | Which bot plays the arm | What it holds |
| --- | --- | --- |
| `TradeFromBot` | the trading hunter | #34, #82 a second client buys its stems by trade: the bot's accept, offer, add, confirm and cancel |
| `StoreBuy` | the buyer | #177 the bot buys the shots it wants from a second client's store at the listed price, not the scroll over its cap |
| `MarketGear` | the customer | #799 a level 40 fighter reads the board, buys the C-grade shield at a present-brain workshop's store and wears it; the arms' customer plays branch 1 of its class (a Warrior line, which wears a shield: an unpinned account could draw the Rogue and Hawkeye line, whose gear plan asks for a bow, #1507) |
| `MarketWorkshop` | the customer | a level 15 fighter buys a shirt at the workshop's sell store, sells it textures at its buy store and orders its gaiters at its workshop |
| `StrandedCarry` | the mystic and its leader | #956, #1045 the stranded mystic is carried by the leader, which hands it its fare by a trade (the party's fares of #1162) |
| `DemandParty` | the healer | #1060 the healer takes part in the demand party the Scavenger leads |
| `DemandScrollShots` | the customer | #1060 the customer demands Soulshots D and buys them at the workshop's store |

What the market arms change beside the persona, and why:

- A customer plays the arm's persona cut by `customerPersona` (no supplies, trainers, Newbie buffs or class change:
  `supplyArm.customer`), not `partyPersona`'s cut: a customer wears what it buys, so its gear errand stays. The zero
  arm's is `DefaultPersona`'s, as it was.
- The buyer of `StoreBuy` keeps its supplies on (it wants shots and a scroll for its trip), and the three arms run
  one at a time (`openGroundStore`: a seller's store opens on `openGround` and a buyer takes any store in sight).
  The market scenarios share their locks (`marketGludin`, `marketTI`): their arms run one at a time too.
- The mystic and the leader of `StrandedCarry` play `supplyArm.leader` (Damage, as `bpLeaderPersona`), their
  accounts fresh each run (the group `sc`, a role letter and the suffix: at most four characters).
- The workshop of these arms' scenarios stays the present brain's `WorkshopPersona` (the workshop is on the new brain
  since #1524; the arms of the workshop's own scenarios, below, play it there). The gear and workshop scenarios play
  the same workshop account on the three arms, which run one at a time; the demand scenarios give the workshop, the Scavenger and the customer an account each per arm (the
  arms share no character: a Scavenger ends its run on its farming spot, and the next arm would start from what it
  left). The strip of a Scavenger ends in town (`runScavengerOn`, `stripEnd.at`) and leaves by `Client.Leave`, which asks
  for the logout again after the attack stance: a character that logs in on its old spot is hit there, and the server
  refuses a logout in the stance.
- `DemandParty` and `DemandScrollShots` play the healer and the customer on the arm. The Scavenger, the party's
  leader and the seller of the scroll, stays the zero arm's on these arms, on the present brain; the new brain's
  Scavenger (the scroll sale of `internal/brain/project`, which seats it as the organizer's receiver by
  `Status.Sells`) plays them in the arms of the workshop's lane, below (`armDemandNewBrain`).

A scenario that fails on the new brain stays as an arm and gates nothing (as the party arms' `LeaderDeath` and `Support`
do). The market arms' customer plays branch 1 of its class (`BrainConfig.Branch`, `marketCustomerOn`; the zero arm
unpinned, as it was): an account of no pin draws the Rogue and Hawkeye line from the hash of the account and the
role (`CompileBuild`), whose gear plan asks for a bow and no shield, which is that line's gear and not a difference
of the brains (#1507 was filed on that reading).

Every scenario that waited for these ports (#1163, #1164) plays on the new brain now: the store's, the valuables' and
the CP store's below (store-live's section), and the workshop's below.

The workshop, the recipe project and the scroll sale (#1163, #1164; `docs/new-brain/live-workshop.md`) play on the new
brain with no persona of their own: the arm (`armWorkshopNewBrain`, suffix `n`, `internal/e2e/workshop_arms_live_test.go`)
is the new brain's session over the scenario's own persona (`workshopPersona`, `projectFarmerPersona`,
`saleFarmerPersona`), each scenario a function over an arm with the zero arm's test unchanged; the farmer's account is
the group beside the suffix, the workshop's the group's (the arms run one at a time):

| Scenarios | Needs | What |
| --- | --- | --- |
| `TestLiveMarketWorkshopWorkshopNewBrain` | GM, datapack | #1164 `TestLiveMarketWorkshop` with the workshop on the new brain and the customer the zero arm's, on the present brain (account suffix `w`): its sell, buy and workshop stores in turn |
| `TestLiveMarketWorkshopAllNewBrain` | GM, datapack | #1163, #1164 the same with the customer the hunter at the market on the new brain too |
| `TestLiveMarketProjectNewBrain` | GM, datapack | #1163, #1164 `TestLiveMarketProject` with the farmer and the workshop on the new brain: the project from scroll to worn shirt (a deposit, the hand-over, the claim, the order); about twenty minutes |
| `TestLiveMarketScrollSaleNewBrain` | GM, datapack | #1163, #1164 `TestLiveMarketScrollSale` on the new brain: the Tower Shield scroll sold to the workshop for adena by trade |
| `TestLiveMarketCountSaleNewBrain` | GM, datapack | #1697 (#1595) one customer sale of several units, only on the new brain (the present brain's claim takes one): a farmer given five Coarse Bone Powder takes a supply trip to town and hands three to a gaiters workshop that wants three, in one trade for three times the price; about eight minutes |
| `TestLiveWorkshopCrystalCNewBrain` | GM, datapack | #1164 `TestLiveWorkshopCrystalC` on the new brain: the swords exchanged, the dual crystallized into Crystal C (`giranCrystal` keeps the arms apart) |
| `TestLiveDemandPartyScavengerNewBrain` | GM, datapack | #1163, #1164 `TestLiveDemandParty` with the Scavenger (the leader and the scroll's seller) and the healer on the new brain (`armDemandNewBrain`, suffix `s`: the hunter at the market's persona), the workshop the zero arm's, on the present brain |
| `TestLiveDemandScrollShotsScavengerNewBrain` | GM, datapack | #1163, #1164 `TestLiveDemandScrollShots` with the Scavenger and the customer on the new brain (`armDemandNewBrain`) |

The crafter and the clan member (#1164; `botclient.HunterCraftPersona`: the hunter with the town errands and the clan
member's and the crafting's two features, `docs/new-brain/live-craft.md`) play three scenarios on both brains, each a
function over an arm with the zero arm's test unchanged, an account of the scenario's group beside the arm's suffix
(`h`, `n`) each:

| Scenarios | Needs | What |
| --- | --- | --- |
| `TestLiveCrafterHunterCraft`, `TestLiveCrafterNewBrain` | GM | #1164 `TestLiveCrafter` with the crafter of the arm's persona (cut as `partyPersona` is, the cycle's checks a minute apart): the steel craft from the clan warehouse's materials and the order delivered |
| `TestLiveCrystallizeHunterCraft`, `TestLiveCrystallizeNewBrain` | GM | #1164 `TestLiveCrystallize` with the crafter of the arm's persona: the Saber crystallized, the Soulshots D crafted and deposited |
| `TestLiveClanMemberHunterCraft`, `TestLiveClanMemberNewBrain` | GM, datapack | #1164 `TestLiveClanMember` with the crafter and the member of the arm's persona (the leader a scripted client): the member's visit, the order, the delivery and the withdrawal; the three arms run one at a time (`newbieSpots`) |

The store's, the valuables' and the CP store's scenarios (part of #1164; `docs/new-brain/live-store.md`) play the scenario's
own persona on the new brain, with no persona of the arm's: with every feature ported `brain.Session` takes
`DefaultPersona()` and the scenarios' cuts of it (`TestNewAcceptsTheStoreLivePersonas`). Each is a function over an arm
(`armStoreNewBrain`, suffix `n`, `internal/e2e/store_arms_live_test.go`) with the zero arm's test unchanged, the account
group beside the suffix (`stn`, `msn`, `vmn`, `bssn`, `pcsn`):

| Scenarios (`TestLive` and the suffix `NewBrain`) | Needs | What |
| --- | --- | --- |
| `StoreSale` | GM, datapack | #35 a client buys out the bot's sell store (steel powder) at the listed prices; the store closes sold out |
| `StoreClosesOnFollow` | GM, datapack | #77 the GM, the bot's commander, whispers `follow` to a bot in its store: the store closes and the bot follows the GM |
| `MerchantSwarm` | GM, datapack | #111 the merchant preset's bot (DefaultPersona, Damage role, spots, valuables, ad board) opens its store in Talking Island with loot |
| `ValuablesTradeSale`, `ValuablesWarehouse`, `ValuablesRelease` | GM, datapack | the valuables rows above, the merchant on the new brain |
| `BuyStoreSale` | GM, datapack | #792 a bot carrying Animal Skins sells them to a client's buy store, one `RequestPrivateStoreSell` |
| `PvPCPStore` | GM, datapack | #612 the buyer with `CPStock` 10 buys 2 Greater CP Potions and 2 CP Potions at a client's sell store |

The arms differ from the zero arm in the session only. `TestLiveBuyStoreSale` and `TestLivePvPCPStore` take
`openGroundStore` (their client's store stands on `openGround`, where a bot buys or sells at any store in sight), which the
zero arms gain as a harness lock; the store, follow, swarm and valuables scenarios hold `townNPCs` as before.

The scenarios of the hunter at the PvP modes (part of #1164; `botclient.HunterPvPPersona`, no preset: the hunter in a
party and the duels, the Olympiad, the party's PvP, the arena, the siege and the player hunting) are the
`...HunterPvP` (present brain) and `...PvPNewBrain` (new brain) functions of the PvP scenarios, built as the party arms
are (`armPvPPresent` and `armPvPNewBrain`, `internal/e2e/pvp_arms_live_test.go`; the bot's account group beside the
arm's suffix, `pvdh`, `pvdn`, ...), the original test unchanged on its own persona:

| Scenarios (`TestLive` and the suffixes `HunterPvP`, `PvPNewBrain`) | The rows it plays | What it holds |
| --- | --- | --- |
| `PvPDuel` | `duel` | #420 (X5) the client challenges the bot, which accepts and fights it; the duel ends without a death and both get their CP, HP and MP back |
| `PvPChallenge` | `challenge` | the client whispers `duel` to the bot, which challenges it (the client reads the ask naming the bot), the client accepts, the duel starts and ends without a death: the bot-challenges-client direction |
| `PvPHunt` | `hunt` | the GM gives the bot a Falchion (68, a sword, no grade, `Gear.Equip` on for the scenario) and waits until it is worn, so the engage estimate passes (below level 20 the reference opponent is bare: ratio about 10.8 against the margin 2.0); it then sets the client's karma, and the bot hunts it (rule `hunt`, a hit on the client, which never attacked); the karma is taken off again |
| `PvPFightBack` | the fight rules | #420 (X4) the client force-attacks the bot, which fights back; its flag runs out and the bot leaves it be |
| `PvPArena` | `arena`, `arena fight`, `arena leave` | #420 (X4b, X5, X11) two bots on their arena trip into the Gludin arena: a bot that dies there keeps its experience, restarts in Gludin village and walks back in |
| `PvPHealer` | `party fight`, `party buff` | #420 (X9) the party's PvP: a leader and a Cleric (`SupportFlagged`) attacked by the GM; the leader turns on the enemy healer and the Cleric heals the flagged leader |
| `OlympiadRegister` | `olympiad`, `olympiad wait`, `olympiad entry` | a third-profession bot takes noblesse, registers at the manager (1503) and unregisters after its wait (1505); inside the competition window only |

What the PvP arms change beside the persona, and why:

- The bot plays the arm's leader persona (`supplyArm.pvp`: the arm's persona cut as `partyPersona` is, in the Damage
  role, the supplies off) with the scenario's own PvP policy (`pvpScenarioPolicy`, the pvp preset's modes as the
  scenarios had them; a persona default, D6). The healer's leader is `supplyArm.leader`, its Cleric `supplyArm.member`
  with the scenario's class change build and `SupportFlagged`; the Olympiad's bot is the arm's base persona with the
  scenario's cuts.
- The client is the scenario's own account on every arm (the group of the zero arm, number 2): the candidate names of
  `pvpNames` are few (a character name is taken once server-wide), so the three arms and the challenge scenario share
  the duel's, fight back's and healer's clients, which run one at a time (`pvpField`, with the class master's lock
  `townNPCs` taken first by the healer). The arena scenario's arms run one at a time too (`pvpArena`); each arm's client
  there is its own.
- The Olympiad scenario takes `townNPCs` and checks the window again once it has it.

Not played, each with its reason:

- `TestLivePvPSiege` stays skipped (`siegeUnsafe`: the GM filter has no `//siege`, #735 waits on #5).
- `TestLivePvPCPStore`: its buyer's CP buy is the market errand, which the PvP persona has no part for; it plays on the
  store arms below, the scenario's own persona on the new brain.
- The lane ran every arm of the duel, challenge, fight back, arena and healer scenarios on the documented stack, each
  passing, the zero arms too; the Olympiad arms did not run (outside the window, 18:00 to 23:30 UTC, they skip).
- The healer's Cleric is a fresh account each run (`freshAccount` adds seven digits): its group is `pc` and the
  suffix on the arms (`pvpClericGroup`), because `pvhc` and the suffix make an account name of 15 characters, which
  the login refuses (14 at most).

CharCreateFail 2 is exercised on the run that creates `e2ec6`'s character; later runs adopt it.

### Refusal checks

A wait polls a condition until its deadline, and on its own never looks at what the server
answered. A step that sends one request the server may refuse (a buy, an item use, a learn, a
teleport) waits with `untilServed` and a `RefusalCheck` over the bot's `Watch` instead of
`until`: the check names the step's packet (opcode and target) and the answers that refuse it
(the SystemMessage ids the server's handler refuses it with, and ActionFailed when the handler
answers a refusal with it), and the scenario fails as soon as such an answer is read within 3 s
after the packet, with the refusal and the last packets and events around it, instead of waiting
out its deadline (#248). The check is opt-in per step: count ActionFailed only where the server
answers no successful step with it and the scenario tolerates no failed try, since a dialog
click, a move or an interrupted cast also end with one. `TestLiveStoreBuy`, `TestLiveTownPrep`
and `TestLiveSupplyTrip` check their buys and the scroll read.

### Step deadlines

Every waiting step of a live scenario has a deadline of its own, short of the scenario's: a step
that is overdue fails at once, naming the step, how long it waited, what it still misses and the
last packets it saw, instead of waiting out the scenario's context (#366: a support bot that never
buffed its leader waited out 12 minutes). The wait helpers (`until`, `untilServed`, `waitFor`,
`watchUntil`) all run through `runStep` (`internal/e2e/helpers_refusal_live_test.go`, over
`awaitStep` in `internal/e2e/step.go`) and give a step `stepBound`, seven minutes (the five a bot holds its next merchant visit off after one,
`shopRetry`, plus the walk and the visit), unless it names its
own deadline through the `...By` form of the helper (`untilBy`, `untilServedBy`, `waitForBy`,
`watchUntilBy`). A deadline is a time, so a step may count it from an event of the run (the support
bot's renewal is due a minute past four minutes after its first Might on the leader) rather than
from when it starts waiting. A step that takes stepNote (10 s) or more logs how long it took and how
far its deadline was, so a run's log shows each slow step's margin.

A step that may take longer than `stepBound` names its deadline with the reason at its call site:
the farm fight (`TestLiveFarmFight`, 25 minutes: a passing run took 19m50s), the trip home of
`TestLiveSupplyTrip` (15 minutes: the shots run out after about ten), the visits and the delivery
of `TestLiveClanMember` (the walk to town and the supply-trip gap), the gear purchases of
`TestLiveGearBuy` and `TestLiveArrows`, the walks of `TestLiveSpotSpread`, `TestLiveMysticStart`,
`TestLiveTrainer` and the follow and nav scenarios. `TestLiveSupport` bounds each of its steps:
the leader's buffs are overdue two minutes after the invitation. Observation windows
(`TestLivePackSpot`, `TestLivePackRisk`, `TestLiveSoak`) wait out their window on purpose, and a
scenario whose own deadline is within `stepBound` needs no step deadline. A raw `Watch.Await` on the
scenario's context gets a sub-context of its own (`awaitDeath`, the login `UserInfo` of `runWatched`,
the guide's buff of `TestLiveNewbieGuideBuffs`, the restart teleport of
`TestLiveRecoverVillageRestart`), and each leg of `TestLiveNavFacts` is overdue once its walk at speed
plus `EntryTimeout` has passed.

No scenario covers #28, a monster another player fights skipped: #138 dropped that rule, and a
farmer may take such a monster.
