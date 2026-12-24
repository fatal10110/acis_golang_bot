#!/usr/bin/env python3
"""Sets the mtime of every tracked file of git checkouts from its content.

    stable-mtimes.py <checkout>...

go test reuses a cached result when the files the test opened have the size
and mtime they had, and go list reuses a directory's cached imports the same
way: neither reads the content. A checkout gives every file a new mtime, so on
a CI machine no test that reads a file of the checkout was ever reused. Here
the mtime follows the file's blob id: it is the same on every checkout of the
same content, and another one as soon as the content changes. A constant date
would not do: an edit that keeps a file's size would pass for no edit.

Directories get one date for all: go hashes a directory by its entries' names,
sizes and mtimes. .git gets it too, for the tests that list the checkout's
root; a later git status that takes the index lock dates it anew, so the job
sets GIT_OPTIONAL_LOCKS=0. The script runs right after the checkout, before
anything edits a tracked file: the ids are the index's, not read from the files.
"""

import os
import subprocess
import sys

DIR_NS = 1_000_000_000 * 10**9  # 2001-09-09, well past go's 2 s cut-off
SPAN = 2**29  # seconds, 17 years: every file's date is in the past


def blob_ns(blob):
    """The date of a blob id, in nanoseconds: about 59 bits of the id."""
    return DIR_NS + int(blob[:8], 16) % SPAN * 10**9 + int(blob[8:16], 16) % 10**9


def stamp(root):
    """Dates the tracked files of the checkout root and their directories."""
    out = subprocess.run(
        ["git", "-C", root, "ls-files", "--stage", "-z"], check=True, stdout=subprocess.PIPE
    ).stdout
    files, dirs = 0, {"", ".git"}
    for entry in filter(None, out.split(b"\0")):
        meta, path = entry.split(b"\t", 1)
        path = os.fsdecode(path)
        ns = blob_ns(meta.split()[1].decode())
        try:
            os.utime(os.path.join(root, path), ns=(ns, ns), follow_symlinks=False)
        except FileNotFoundError:
            continue  # outside a sparse checkout
        files += 1
        while path := os.path.dirname(path):
            dirs.add(path)
    for d in dirs:
        os.utime(os.path.join(root, d), ns=(DIR_NS, DIR_NS))
    print(f"{root}: {files} files, {len(dirs)} directories")
    return files


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit("usage: stable-mtimes.py <checkout>...")
    for checkout in sys.argv[1:]:
        if not stamp(checkout):
            sys.exit(f"stable-mtimes.py: {checkout} has no tracked files")
