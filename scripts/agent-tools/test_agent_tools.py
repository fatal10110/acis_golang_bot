"""Tests for the token-saving lane tools: lane_tools.py (lanewright stop check, logwait) and
look.py. The lanewright CLI is replaced by a fake that answers stopcheck."""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import textwrap
import threading
import time
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
LT = HERE / "lane_tools.py"
LOOK = HERE / "look.py"

# Stands in for lanewright's `lw --state S stopcheck PATH...`: exit 3 with the banner when a path
# is under a worktree listed in S/<run>/stopping.txt.
FAKE_LW = textwrap.dedent('''\
    import fs from "node:fs";
    import path from "node:path";
    const argv = process.argv.slice(2);
    const state = argv[argv.indexOf("--state") + 1];
    const paths = argv.slice(argv.indexOf("stopcheck") + 1).map((p) => path.resolve(p));
    for (const run of fs.readdirSync(state)) {
      const list = path.join(state, run, "stopping.txt");
      if (!fs.existsSync(list)) continue;
      for (const wt of fs.readFileSync(list, "utf8").split("\\n").filter(Boolean)) {
        if (paths.some((p) => p === wt || p.startsWith(wt + "/"))) {
          console.log(`### STOP: run ${run} is stopping.`);
          process.exit(3);
        }
      }
    }
''')


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.state = self.tmp / "wt" / ".lanewright"
        self.state.mkdir(parents=True)
        self.env = dict(os.environ, LW_STATE=str(self.state), LW_TOOLS_POLL="0.05")

    def tearDown(self):
        shutil.rmtree(self.tmp)

    def run_py(self, script, *args, check=True):
        r = subprocess.run([sys.executable, str(script), *map(str, args)], capture_output=True, text=True, env=self.env)
        if check and r.returncode:
            self.fail(f"{script.name} {args}: rc={r.returncode} {r.stderr}")
        return r

    def lt(self, *args):
        r = self.run_py(LT, *args)
        return json.loads(r.stdout)

    def stop(self, run, *worktrees):
        """Mark run as stopping for the fake CLI, and write the resolved profile pointing at it."""
        if not shutil.which("node"):
            self.skipTest("no node: the lanewright CLI needs it")
        cli = self.tmp / "lw.mjs"
        cli.write_text(FAKE_LW)
        (self.state / "profile.json").write_text(json.dumps({"cli": str(cli), "state": str(self.state)}))
        rd = self.state / run
        rd.mkdir(exist_ok=True)
        (rd / "STOP").touch()
        (rd / "stopping.txt").write_text("".join(f"{w}\n" for w in worktrees))


class StopCheck(Base):
    def test_no_stopping_run_prints_nothing(self):
        r = self.run_py(LT, "stopcheck", self.tmp)
        self.assertEqual((r.returncode, r.stdout), (0, ""))

    def test_banner_for_a_path_in_a_stopping_lane_worktree(self):
        wt = self.tmp / "wt" / "wf-a"
        self.stop("r", wt)
        r = self.run_py(LT, "stopcheck", wt / "internal" / "x.go", check=False)
        self.assertEqual(r.returncode, 3)
        self.assertIn("run r is stopping", r.stdout)
        self.assertEqual(self.run_py(LT, "stopcheck", self.tmp / "elsewhere").returncode, 0)

    def test_missing_profile_is_no_stop(self):
        (self.state / "r").mkdir()
        (self.state / "r" / "STOP").touch()
        self.assertEqual(self.run_py(LT, "stopcheck", self.tmp).returncode, 0)

    def test_heavy_refuses_in_a_stopping_worktree(self):
        wt = self.tmp / "wt" / "wf-a"
        wt.mkdir(parents=True)
        self.stop("r", wt)
        r = subprocess.run([str(HERE / "heavy"), "true"], cwd=wt, capture_output=True, text=True, env=self.env)
        self.assertEqual(r.returncode, 75)
        self.assertIn("### STOP", r.stdout)

    def test_look_prints_stop_first(self):
        wt = self.tmp / "wt" / "wf-a"
        wt.mkdir(parents=True)
        (wt / "f.txt").write_text("x\n")
        self.stop("r", wt)
        out = self.run_py(LOOK, "--root", wt, "f.txt:1-1").stdout
        self.assertTrue(out.startswith("### STOP"), out)


class LogWait(Base):
    def test_returns_when_the_line_lands(self):
        log = self.tmp / "live.log"
        log.write_text("=== RUN TestX\nok  \tpk")  # a line still being written does not match yet

        def later():
            time.sleep(0.3)
            with open(log, "a") as f:
                f.write("g\t1.0s\n")
        t = threading.Thread(target=later)
        t.start()
        start = time.time()
        got = self.lt("logwait", "--file", log, "--pattern", r"^ok\s+pkg\s", "--wait", "20")
        t.join()
        self.assertLess(time.time() - start, 10)
        self.assertEqual((got["matched"], got["timeout"]), (True, False))
        self.assertEqual(got["lines"], ["ok  \tpkg\t1.0s"])

    def test_counts_and_tails(self):
        log = self.tmp / "live.log"
        log.write_text("a\n--- PASS: A (1s)\nb\n--- FAIL: B (2s)\nc\n")
        got = self.lt("logwait", "--file", log, "--pattern", r"^--- (PASS|FAIL)", "--count", "2", "--tail", "2", "--wait", "0")
        self.assertTrue(got["matched"])
        self.assertEqual(got["lines"], ["--- PASS: A (1s)", "--- FAIL: B (2s)"])
        self.assertEqual(got["tail"], ["--- FAIL: B (2s)", "c"])

    def test_times_out_and_waits_for_a_missing_file(self):
        got = self.lt("logwait", "--file", self.tmp / "none.log", "--pattern", "ok", "--wait", "0.2")
        self.assertEqual((got["matched"], got["timeout"], got["exists"]), (False, True, False))

    def test_returns_when_the_writer_exits(self):
        log = self.tmp / "live.log"
        proc = subprocess.Popen([sys.executable, "-c", f"open({str(log)!r}, 'w').write('panic: boom')"])
        got = self.lt("logwait", "--file", log, "--pattern", r"^ok\s", "--pid", proc.pid, "--tail", "5", "--wait", "20")
        proc.wait()
        self.assertEqual((got["matched"], got.get("exited"), got["timeout"]), (False, True, False))
        self.assertEqual(got["tail"], ["panic: boom"])

    def test_stops_with_the_run(self):
        (self.state / "r").mkdir()
        (self.state / "r" / "STOP").touch()
        got = self.lt("logwait", "--run", "r", "--file", self.tmp / "x.log", "--pattern", "ok", "--wait", "20")
        self.assertTrue(got["stop"])

    def test_rejects_a_bad_run_name(self):
        got = self.lt("logwait", "--run", "../x", "--file", self.tmp / "x.log", "--pattern", "ok", "--wait", "0")
        self.assertIn("error", got)


class LookTool(Base):
    def test_batches_ranges_go_and_rg(self):
        src = self.tmp / "src"
        src.mkdir()
        (src / "a.go").write_text("package a\n\n// T is a thing.\ntype T struct{ n int }\n\n// Get returns n.\nfunc (t *T) Get() int {\n\treturn t.n\n}\n\nfunc Free() {}\n")
        if not shutil.which("go"):
            self.skipTest("no go toolchain")
        out = self.run_py(LOOK, "--root", src, "a.go:3-4", "go:.:T.Get,T", "rg:.:Free", "rgl:.:return").stdout
        self.assertIn("4\ttype T struct{ n int }", out)
        self.assertIn("6\t// Get returns n.", out)
        self.assertIn("a.go:11:func Free() {}", out)
        self.assertRegex(out, r"a\.go:2")
        self.assertNotIn("### STOP", out)

    def test_a_failed_godecl_build_costs_only_its_spec(self):
        src = self.tmp / "src"
        src.mkdir()
        (src / "a.go").write_text("package a\n\nfunc Free() {}\n")
        bin_dir = self.tmp / "bin"  # rg but no go: the godecl build cannot run
        bin_dir.mkdir()
        (bin_dir / "rg").symlink_to(shutil.which("rg"))
        self.env["PATH"] = str(bin_dir)
        r = self.run_py(LOOK, "--root", src, "go:.:Free", "rg:.:Free", "a.go:3-3")
        self.assertIn("error: godecl build failed", r.stdout)
        self.assertIn("a.go:3:func Free() {}", r.stdout)
        self.assertIn("3\tfunc Free() {}", r.stdout)

    def test_caps_long_output(self):
        f = self.tmp / "big.txt"
        f.write_text("\n".join(f"line {i}" for i in range(1, 400)))
        out = self.run_py(LOOK, f"{f}:1-399", "--max", "20").stdout
        self.assertIn("20\tline 20", out)
        self.assertNotIn("21\tline 21", out)
        self.assertIn("more lines cut", out)


if __name__ == "__main__":
    unittest.main()
