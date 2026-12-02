#!/usr/bin/env python3
"""Project-side helpers for lanewright runs (the lanewright plugin owns the mailbox and run state).

  stopcheck [PATH...]   print lanewright's STOP banner and exit 3 when a path lies in a lane or
                        review worktree of a stopping run; nothing and exit 0 otherwise
  logwait --file LOG --pattern RE [--count N] [--pid P] [--tail N] [--run R] [--wait S]
                        wait until N lines of LOG match RE, the writer P exits, run R stops or
                        S seconds pass; print one JSON object

The run state is $LW_STATE (default <primary checkout>-worktrees/.lanewright), where
`lw profile --write` puts the resolved profile; its `cli` is the lanewright CLI stopcheck runs.
"""

import argparse
import glob
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

REPO = os.environ.get("BOT_REPO", "/home/zorg/workspace/acis_golang_bot")
STATE = Path(os.environ.get("LW_STATE", REPO.rstrip("/") + "-worktrees/.lanewright"))
# Shared build outputs of the agent tools (godecl) live beside the run state.
TOOLS = STATE.parent / ".tools"
POLL = float(os.environ.get("LW_TOOLS_POLL", "3"))
MAX_WAIT = 570
LOG_LINE_MAX = 400


def stop_banner(paths):
    """lanewright's '### STOP ...' banner when a path is in a stopping run's lane worktree, else ''."""
    if not glob.glob(str(STATE / "*" / "STOP")):
        return ""  # no run is stopping: skip starting node
    try:
        cli = json.loads((STATE / "profile.json").read_text())["cli"]
        r = subprocess.run(["node", cli, "--state", str(STATE), "stopcheck", *map(str, paths)],
                           capture_output=True, text=True, timeout=30)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
        return ""
    return r.stdout.strip() if r.returncode == 3 else ""


def cmd_stopcheck(a):
    banner = stop_banner(a.paths or [os.getcwd()])
    if banner:
        print(banner)
        sys.exit(3)


def pid_alive(pid):
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    try:  # an exited child its parent has not reaped yet is a zombie: not alive
        stat = Path(f"/proc/{pid}/stat").read_text()
        return stat[stat.rindex(")") + 2:][:1] != "Z"
    except (OSError, ValueError):
        return True


def out(obj):
    json.dump(obj, sys.stdout, ensure_ascii=False)
    sys.stdout.write("\n")


def cmd_logwait(a):
    """Wait (up to --wait seconds) until --count lines of a log match --pattern; return at once.

    Replaces `timeout N tail -f LOG | grep -m1 PAT`, which holds the full N seconds: tail only
    notices the closed pipe on its next write, and a finished test writes nothing more.
    """
    try:
        pat = re.compile(a.pattern)
    except re.error as e:
        out({"error": f"bad pattern: {e}"})
        return
    if a.count < 1 or a.tail < 0:
        out({"error": "--count must be at least 1 and --tail at least 0"})
        return
    if a.run and not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,63}", a.run):
        out({"error": f"bad run: {a.run!r}"})
        return
    path = Path(a.file)
    deadline = time.time() + max(0.0, min(a.wait, MAX_WAIT))
    offset, partial, hits, tail = 0, b"", [], []

    def line_text(raw):
        t = raw.decode("utf-8", "replace").rstrip("\r")
        return t if len(t) <= LOG_LINE_MAX else t[:LOG_LINE_MAX] + "..."

    def scan(final=False):
        nonlocal offset, partial
        try:
            with open(path, "rb") as f:
                f.seek(offset)
                chunk = f.read()
        except FileNotFoundError:
            return
        offset += len(chunk)
        lines = (partial + chunk).split(b"\n")
        partial = lines.pop()
        if final and partial:
            lines.append(partial)
            partial = b""
        for raw in lines:
            t = line_text(raw)
            if a.tail:
                tail.append(t)
                del tail[:-a.tail]
            if len(hits) < a.count and pat.search(t):
                hits.append(t)

    def result(**kw):
        res = {"matched": len(hits) >= a.count, "lines": hits, "file": str(path), "exists": path.exists()}
        if a.tail:
            res["tail"] = tail
        res.update(kw)
        out(res)

    while True:
        scan()
        if len(hits) >= a.count:
            return result(timeout=False)
        if a.pid and not pid_alive(a.pid):
            scan(final=True)
            return result(timeout=False, exited=True)
        if a.run and (STATE / a.run / "STOP").exists():
            return result(timeout=False, stop=True)
        if time.time() >= deadline:
            return result(timeout=True)
        time.sleep(POLL)


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="cmd", required=True)
    s = sub.add_parser("stopcheck", help="print the STOP banner (exit 3) for a path in a stopping lane worktree")
    s.add_argument("paths", nargs="*")
    s.set_defaults(fn=cmd_stopcheck)
    s = sub.add_parser("logwait", help="wait on a background command's log")
    s.add_argument("--file", required=True, help="the log a background command writes")
    s.add_argument("--pattern", required=True, help="Python regex, searched in each line")
    s.add_argument("--count", type=int, default=1, help="matching lines to wait for")
    s.add_argument("--pid", type=int, help="also return when this process has exited")
    s.add_argument("--tail", type=int, default=0, help="also print the log's last N lines")
    s.add_argument("--run", help="return at once when this lanewright run is stopping")
    s.add_argument("--wait", type=float, default=270)
    s.set_defaults(fn=cmd_logwait)
    a = p.parse_args(argv)
    a.fn(a)


if __name__ == "__main__":
    main()
