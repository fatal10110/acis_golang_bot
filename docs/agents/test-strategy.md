# Test strategy

The bot has two test tiers: fast, deterministic unit tests that run everywhere, and e2e scenarios
that drive real bots against a real server stack. The plan's "Test strategy (bot repository)"
section is the source; this guide turns it into rules.

## Tier 1: unit tests (every PR, CI)

Table-driven, no shared fixtures (except the builders and named prefixes of the brain spec suite),
no network, no wall clock, no build tags.

- **Codecs.** Round trips for every encoder and decoder, plus recorded fixtures: payloads captured
  by the `-record <dir>` tap during e2e runs (the first payload per opcode, after decryption). A
  fixture test asserts the decoder consumes exactly `len(payload)` and that the fields are sane;
  ids, coordinates and times vary between recordings, so do not pin them.
- **Crypt.** Fixed vectors. Where the server-side half is the natural oracle (login key pair,
  login crypt), copy it as a test helper or freeze its output as vectors. The only server code a
  test may import is the server's shared module (D62).
- **Brain.** Events and an injected clock in, packets out. A new test of a brain decision is a
  spec ("The brain spec suite" below). One table row per rule of the decision list it touches.
- **Process-wide registries and limiters** (spot registry, store registry, login rate limiter,
  credential breaker): their contracts under concurrency, driving the concurrent callers directly
  (PR CI runs them under `-race`; locally only when the owner asks).
- **Datapack tests.** A test of the shipped datapack skips without `BOT_DATAPACK_XML`
  (`<server>/aCis_datapack/data/xml`, an absolute path; the loaders read `data/html` beside it).
  PR CI sets it to the datapack of the pinned release (`internal/serverpin`), so these tests and
  the generated files they check gate every PR. Locally, set it when the change touches what they
  read, and rewrite a stale generated file with the test's `-update-*` flag.
  Such a test reads its binary's shared load (`shippedDatapack`, `shippedSpots` for the spots,
  whose neighbours `Datapack.Spots()` works out on every call, or another value made by
  `datapacktest.Once`) and never writes it; `datapack.Load` of its own costs tens of seconds under
  `-race`, so it takes a private copy only when it must write. The package's `TestMain`
  (`datapacktest.Main`) fails the binary on a write to a shared value.
- **Navigation fixtures.** A `nav.Build` takes time in the number of clusters it builds, tens of
  milliseconds each and about 11 times that under `-race`: a fixture builds the few clusters its
  specs walk on, once per test binary where its tests run one after another (`flatNav`,
  `splitNav`). CI deals `internal/botclient`'s tests out over six processes on three machines
  (`GOTEST_SHARD` and `GOTEST_RUNNER`, `.github/workflows/go.yml`), and a process that passes 600 s
  there wants a cheaper fixture before another shard, as every shard builds its own fixtures again.
  `FixtureFlatNav` builds once per list of places, and
  a fixture shared like that is only read.
- **Cached results.** CI reuses the result of a package's tests while its code, its dependencies
  and the files its tests opened are the same (`.github/scripts/stable-mtimes.py` dates the files by
  their content). Go sees only what the test process itself opens: a test that learns something
  from another process (`go list ./...`) also walks the directories that process reads.
- **Fuzz targets** for decoders of server frames: a decoder consumes exactly `len(payload)` and
  a malformed frame is a decode error, never a panic or an allocation without bound. The bot logs
  and skips such a frame in the world, and ends the attempt with `errDecode` before it (D45).

## The brain spec suite

The specs test the brain from outside: events in, frames out. They hold for any brain that plays
the same features, which the white-box tests do not (`docs/composition.md` section 1, BT1 to BT5).

**Where a new brain test goes.** In `internal/botclient/spec_<feature>_test.go`, package
`botclient_test`, in a function named `TestSpec...`. `-run '^TestSpec'` runs the suite alone.

- A spec drives a `botclient.Driver` (`driver_test.go`), one method per arm of `Brain.Run`, through
  the helpers of `spec_test.go`: `newSpec`, `specConfig`, `enter`, `feed`, `next` and `want`. The
  driver keeps `Run`'s order; `OffSchedule` lifts it for one arm, and a spec that uses it says why.
- The shared fixtures are the event builders (`spec_builders_test.go`) and the named prefixes
  (`spec_prefixes_test.go`), and no others. A history many specs need is a named prefix, written
  once: seated, at the trainer's page, in a party behind a leader.
- What the external package cannot reach (game data, what other bots claimed, the value of an
  unexported name) goes through `export_<feature>_test.go`. `TestSeamList` fails on any other test
  file of package `botclient` that exports a name (`driver_test.go` excepted), and prints the
  list's size under `-v`. A claim another
  bot makes can also be made by a second driver that plays that bot.

**What a spec may assert.**

| White-box habit | In a spec |
| --- | --- |
| write the world, or apply an event past `handle` | feed the events through `Events` (`feed`, `enter`) |
| write the configuration after construction | pass it at construction |
| write a feature's state, or a plain field of the brain | play the history that leads there; a named prefix where many specs need it |
| call `decide` | `Wake` at `Due` (`next`, `want`, `PlayUntil`) |
| check the rule and the `Action` | check the rule `Wake` returned and the decoded frame (`botwire.DecodeClientPacket`) |
| check a field of the brain | check what the field causes: the next frames, `Status`, a counter, a log record |

Take the rule from `Wake` (or `Sent.Rule`), not from `Status.Rule`, which is published at most once
a second.

- **What is not on the wire.** Select, talk and one attack are the same `Action` frame, and the
  marks an action carries (`walk`, `opens`, `interrupts`, `learn`) are not sent. A spec asserts
  these through what they cause, or not at all; the white-box test that does assert them stays.
- **Time and chance.** A spec asserts what is sent and a bound on when. It never asserts an instant,
  or an outcome that comes from the brain's random source. It turns such a choice off by
  configuration, or asserts that the outcome is one of the allowed ones (the draws below).
- **A state no events reach** is not arranged, and its white-box test stays. Deleting the code it
  covers is a separate PR.
- **No hidden test.** A spec is not skipped by a tag.

**The white-box tests stay.** A white-box test (package `botclient`) is for what a spec cannot
assert. A test with no brain (the world model, pure functions, the registries) or of one component
(the walker, the gates) stays beside its code. A feature that gets specs keeps its white-box tests.
One may go earlier, test by test: the PR maps each of its assertions to a spec's assertion, or
names it as given up and why. A PR that adds a feature's specs states the five numbers of
`docs/composition.md` section 1, BT5.

**Worked example:** `internal/botclient/spec_first_test.go`, a session's entry and first decision
(`TestSpecFirstDecision`) and the decision after the server's answer
(`TestSpecFirstDecisionToFightBack`). How a session starts and ends: `spec_session_test.go`.

### What the brain draws from its random source

Choices, which a spec must not assert. Those it can turn off or fix:

| Choice | Drawn in | How a spec fixes it |
| --- | --- | --- |
| whether an idle bot drifts, turns, emotes or sits, and where it drifts | `ruleIdle`, `driftPoint` | `Persona.IdleChance = 0`, as `specConfig` does; set it again on a preset that raises it (`TownPersona`) |
| which emote | `ruleIdle` | one `Persona.Emotes`, or none |
| which chat reply | `chatHeard` | one `Persona.Chat.Replies`, or none |
| which destination among a gatekeeper's farm places | `planHop` | a `TravelMap` with one destination |
| a sell store's markup | `storePrice` | `Persona.Store.MinMarkup == MaxMarkup` |
| a buy store's markup | `buyManageList` | `Persona.Workshop.BuyMarkupMin == BuyMarkupMax` |
| a product store's markup | `productRows` | `Persona.Workshop.ProductMarkupMin == ProductMarkupMax` |

Those no configuration fixes, where a spec asserts an allowed outcome:

| Choice | Drawn in | Allowed outcomes |
| --- | --- | --- |
| the heading of the step that drops an attack | `disengage` | a short step in any direction, or a move to where it stands |
| the side of the step round a stuck attack | `sideStep` | a step to either side of the line to the target (any direction with no target), or a move to where it stands |
| the flee heading when the threat gives none (unknown, or on the bot) | `fleePoint` | any direction |
| the slot behind the leader: its angle and radius | `ruleFollow` | within 60 degrees of straight behind, `MinDist` to `MaxDist` away (`MinDist == MaxDist` fixes the radius) |

Draws that only pick a time, which a spec bounds and never turns into an instant:

- the tick and the reaction delays (`BrainConfig.Tick`, `TickJitter`, `ReactMin`, `ReactMax`,
  `PvPReactMin`, `PvPReactMax`; zero means the default, so they cannot be switched off);
- the chat, follow and assist delays (`chatDelay`, `followDelay`, `mateHit`, `leaderHit`);
- the gaps between craft, crystallize and market orders, and the waits of the craft cycle and the
  party match rooms;
- the lengths of farm, town, hunt and store spells (`spell`, `storeDeadline`) and the jitter of an
  arena trip (`arenaArm`).

The draws of the `Bot`, the login gate and character creation (seeding, retry backoff, a new
character's class and looks) are not the brain's. A spec's `Bot` is seeded by `newSpec`.

## Tier 2: e2e scenarios (local and nightly, not gated by PR CI)

Real bots against a real server: the live server (`docs/e2e-live.md`, #107) today, the published
server stack (a pinned server release, non-interactive registration, config bundle, geodata subset:
the plan's server prerequisites P1-P4, #5) once it exists, both through the same harness.

- **Harness.** Package `internal/e2e`: the target (`e2e.Live`), its safety envelope (the bot's
  login gate and credential breaker, at most 4 e2e characters of a scenario online and 2
  scenarios of a process open, a GM per scenario from the locked GM pool, the GM command filter,
  the bot's pacer) and the scenarios, its `*_live_test.go` files; M6 panel scenarios live in
  `cmd/bots/ui_live_test.go`. No build tag hides them.
- **Target.** Environment variables that point at files only, never a secret: `BOT_E2E_LOGIN`,
  `BOT_E2E_SECRET_FILE`, `BOT_E2E_GM_FILE` (both default to the primary checkout's gitignored
  `.e2e/`; unset, the GM file's `gm`, `gm2`, ... are the roots of the GMs the run mints, #367;
  a list pins the pool, which then never mints), `BOT_E2E_PREFIX` (default `e2e`; refused when it overlaps `hz` or the owner's panel
  prefix), `BOT_E2E_ALLOWLISTED`, `BOT_E2E_DATAPACK`, `BOT_E2E_ALLOW_LOGINFAIL`.
- **Server config:** `AutoCreateAccounts = True`, `MaximumOnlineUsers` headroom for 8 more
  characters per test process, and at least one existing GM character (access level 7), the root
  that promotes the GMs the harness mints.
- **Seeding** goes through GM commands only, never the database (no DSN, tunnel or SQL):
  `//teleport`, `//teleportto`, `//recall`, `//kick`, `//kill`, `//spawn` and `//delete` on the
  run's own characters and monsters (`e2e.Scope`). **Assertions** use the packets the bot or the
  GM client receives: CharSelectInfo slot count, UserInfo, Die, Revive, TeleportToLocation,
  CharInfo, AutoAttackStart.
- **Time** is real, with a deadline per scenario. Scenarios spawn their own monsters (a `//spawn`
  never respawns) and delete them in cleanup.
- **Gating.** A scenario skips when its config is missing (each declares what it needs: login,
  GM, datapack), and fails instead of skipping when `BOT_REQUIRE_E2E=1` is set; agents set it
  whenever they claim a scenario ran. Run them with `make e2e-live`: scenarios run in parallel
  (`t.Parallel` first, before `e2e.Live`; scenarios sharing ground take a group lock with
  `alone`; each scenario logs in an account group of its own), and the packages too when
  allowlisted. A scenario asserts only on its own
  characters, its spawned monsters and packets about them. A refused credential leaves `.e2e/halted`, which fails every later
  run until the owner fixes the secret and deletes it; the wrong-password scenario trips the
  breaker without the marker and runs alone (`make e2e-live-loginfail`).
- **Live debug loop** (#250). A live run costs minutes; keep the loop short:
  - Run every scenario still failing in a round in one invocation (`-run '^(TestA|TestB)$'`),
    not one after another.
  - Pin no GM (`BOT_E2E_GM_FILE` unset): the run mints a GM for each GM scenario it runs at once,
    so run the related GM scenarios in one invocation with `-parallel 2`. A pinned run needs as
    many GMs as GM scenarios it runs at once, or runs them one at a time (`-parallel 1`): a
    scenario left without a GM fails with `GM pool exhausted` after the pool's 2-minute bound.
  - Reproduce a live failure from its recorded frames (`BOT_E2E_RECORD`, `botclient.NewRecorder`)
    in a unit test before rerunning live, and keep the test.
  - Seed the smallest setup that triggers the behavior (a few shots, not thousands).
  - Give the step under test a refusal check (`untilServed`, `docs/e2e-live.md` "Refusal
    checks") so a refused request fails at once instead of at the deadline.
- One shared stack per machine; never bring up a second one next to it.
- The nightly run against the server's `main` files a protocol-drift issue on failure.

## Fakes vs. real types

Replace a fake with the real type only when both hold:

1. A real, already-existing type satisfies the same method set the fake stands in for (check with
   `gopls` or `rg` before converting).
2. Building the real type is not disproportionate to the behavior under test.

Keep a double when it is a sanctioned infrastructure seam where determinism is the point (clock,
timer, RNG source, a scripted connection that replays recorded frames), or when it serves a pure
codec or crypt test. When a fake duplicates real logic, delete the fake and call the real type: a
fake that reimplements a rule drifts silently.

## Checklist before writing any test

1. A codec, crypt primitive, or pure function? Tier 1, table-driven, with fixtures or vectors.
2. A brain rule or persona behavior? Tier 1, a spec of the brain spec suite; a white-box test
   only for what a spec cannot assert.
3. Something only a real server can show (login, visibility, party, trade, store, death, teleport)?
   An e2e scenario, plus tier-1 coverage of the bot's own decision logic around it.
