# The send guard (NB9c, #1154)

The guard is the `Sender` `Bot.play` puts between a session's brain and the connection
(`internal/botclient/guard.go`). It is the operational safety of whichever brain plays, not a
feature of either: both brains write through it, and neither knows it is there beyond the error
a `Send` can return.

## Two lines

| | Count line | Stop line |
| --- | --- | --- |
| A reuse gate (emote, chat, bypass and the siege lists, drop, craft, multisell) | a gap under 80 % of the pacer's | a gap under 50 % of the pacer's |
| The frame bucket | the 13th frame of a burst at one instant (a bucket of `frameBurst+2`, refilled a frame in 160 ms) | the 25th |
| A frame past it | counted (`send_limit_breaches_total`), logged once a limit, written | dropped; counted as a stop (`send_limit_stops_total`) and not as a breach, since it did not go out; the guard stops |

| Limit | Pacer gap | Count line | Stop line | Server's gap |
| --- | --- | --- | --- | --- |
| emote | 3 s | 2.4 s | 1.5 s | 2 s |
| chat | 3 s | 2.4 s | 1.5 s | 0 |
| bypass, siege lists | 500 ms | 400 ms | 250 ms | 100 ms |
| drop | 2 s | 1.6 s | 1 s | 1 s |
| craft, crystallize, workshop order | 500 ms | 400 ms | 250 ms | 300 ms |
| multisell | 500 ms | 400 ms | 250 ms | 100 ms |
| frames | 5 a second, burst 10 | 6.25 a second, 12 | 24 at once | 160 a second |

## Why the stop line is where it is

- The brain checks a gate just before the write and stamps it just after (`WriteInstant`), and
  the guard reads its instant between the two. Two frames of a gate the pacer spaced a gap apart
  therefore reach the guard at least a gap apart, whatever a stalled pass took, and a late flush
  of a stalled pass cannot shorten it (#1383 was the pacer stamping at the decision instant).
  A gap under half of the pacer's is a fault of the brain, not jitter of the bot's clock.
- What is left for the margin is the bucket's refill, the clock's resolution and an isolated
  slip. The count line's 20 % holds that (0 breaches for every limit in the 23 h 50 min home run
  of 2026-12-22 and the 92 min recipe night of 2026-12-25; the runs before are read from their
  logs, or not at all). The 30 % of a gap between the lines (900 ms of an emote's 3 s, 150 ms of
  a bypass's 500 ms) is what keeps a counted frame from ending a bot: it is orders of magnitude
  above the clock's resolution.
- The server's gaps are no line for the stop. Only the flood of frames kicks (160 a second, or
  80 a second over 5 seconds, three floods in a minute); a gated frame sent too early is refused
  silently. The stop is the backstop of the brain's own pacing, far from the kick: the bucket
  stops a burst of 25 frames where the server tolerates 400 in 5 seconds.

## The stop

- The frame past the stop line is not written. The guard counts the stop once
  (`send_limit_stops_total`, by limit; a bot's guard stops once), logs it once at Error, and
  holds `ErrSendLimit` (wrapped with the limit, the opcode and the gap) as its end: every later
  `Send` returns it and writes nothing, counts nothing and logs nothing. That includes the
  brain's `Logout` at shutdown and the frames its releases send: the character is left as after
  a dropped connection (the server takes it out), because a bot that flooded is not trusted with
  one more frame.
- Both brains wrap the error of a `Send` and end the session with it (`Brain.send`,
  `brain/run.go` `send`); `play` also returns the guard's error when the brain returned another
  (a brain that did not pass it on, a lost connection that followed), and the stop wins over a
  panic of the same session (the panic is logged and counted, the connection closed and the
  reader joined, and the bot does not redial: `after` takes a `panicError` first).
- `afterSession` stops the bot on it, as on `ErrCommandedLogout`, before any abort count and
  whatever the session's length: no redial, no abort, no reset of the abort count. `Run` returns
  the error, which is `Status.Err` of the stopped bot. A bot that is not persistent returns it
  unwrapped too.
- A panel bot ends in its own case of `Supervisor.ended`, next to the commanded logout's: offline
  (`Online` false) with `err.Error()` as its stop reason, which names the limit, the opcode and
  the stop line, so the panel's table and the bot's page show it and `Out` does not count it as a
  bot that should be running. No timer is armed, so nothing restarts it by itself; a panel
  restart does not log it back in either (only a bot marked online is), and a person's spawn
  does. It is logged at Error ("bot ended", then "stays offline: send guard stop; a person may
  spawn it"), as the guard and the session log it; `bots swarm` logs "bot stopped" at Error too.
  The count shows in `send_limit_stops_total` (`/debug/vars`, the panel's dashboard JSON) and as
  the dashboard's "Send guard stops" stat. There is no state of its own: the commanded logout has
  none either.
- One bot's stop touches no other: the guard is one session's and its counters are the bot's.

## Proof

`guard_stop_test.go` (each threshold to the nanosecond, the bucket, the final state at one instant and an hour on, one bot),
`session_guard_stop_test.go` (`Run`, no redial, no abort, status, counter, the stop against a panic),
`spec_session_test.go` (`sessionEnds`: the row "the send guard's stop", on both brains) and
`spec_guard_stop_test.go` (nothing written after the stop).
