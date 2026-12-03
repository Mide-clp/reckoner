#!/usr/bin/env python3
"""Refuse to publish a secret. Searches every commit (this repo has no remote, so the whole history is what
would be pushed) and, when given, the files of a directory (gzip read through), for:
  - the exact values of the keys in the hackathon key folder and in .env, and
  - shapes that are secrets whatever their value: a Solana keypair (a JSON array of 64 numbers),
    a CoinGecko key header with a value, a PEM private key, an RPC URL carrying api-key=.
Prints only file names and commit ids, never a value. Exit 1 on a hit.
Carried from crypto-research-harness scripts/check-no-secrets.py; the key source and the shape checks are new.
Usage: scripts/check-no-secrets.py [DIR ...]"""
import gzip
import pathlib
import re
import subprocess
import sys

import os

root = pathlib.Path(__file__).resolve().parent.parent
env = root / ".env"
env_lines = []
if env.is_file():
    env_lines = [l for l in env.read_text(errors="ignore").splitlines() if l.strip() and not l.lstrip().startswith("#")]
env_vars = {}
for line in env_lines:
    k, _, v = line.partition("=")
    env_vars[k.strip()] = v.strip().strip('"')

# the keys folders this copy may use: KEYS_DIR (environment or .env, relative
# to the repo), the repo's own data/keys, and the hackathon's shared .keys
# when this repo sits in it
dirs = [root / "data" / "keys", root / "secrets", root.parent.parent / ".keys"]
kd = os.environ.get("KEYS_DIR") or env_vars.get("KEYS_DIR")
if kd:
    dirs.insert(0, (root / kd).resolve())
vals = {}
for d in dirs:
    if d.is_dir():
        for f in d.iterdir():
            if f.is_file() and f.suffix != ".md":
                v = f.read_text(errors="ignore").strip()
                if len(v) >= 12:
                    vals[f.name] = v
for k, v in env_vars.items():
    if len(v) >= 12 and any(w in k.upper() for w in ("KEY", "TOKEN", "SECRET", "PASSWORD")) and not v.startswith("http"):
        vals[".env " + k.strip()] = v

shapes = {
    "solana keypair": re.compile(r"\[\s*(?:\d{1,3}\s*,\s*){63}\d{1,3}\s*\]"),
    "coingecko key header": re.compile(r"x-cg-(?:pro|demo)-api-key[\"']?\s*[:=]\s*[\"']?[A-Za-z0-9-]{12,}", re.I),
    "private key block": re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----"),
    "keyed RPC URL": re.compile(r"api-key=[A-Za-z0-9-]{12,}"),
}


def hits(text, shaped=True):
    out = [name for name, v in vals.items() if v in text]
    if shaped:
        out += [name for name, rx in shapes.items() if rx.search(text)]
    return out


found = {}
# whole history: every added line. The platform subtree's squash commits
# carry the platform's own test fixtures (fake keys in URLs); only exact
# values are searched there.
p = subprocess.Popen(["git", "-C", str(root), "log", "-p", "--all", "--format=commit %H %s"], stdout=subprocess.PIPE)
cur, commits, vendored = None, 0, False
for raw in p.stdout:
    line = raw.decode(errors="ignore")
    if line.startswith("commit "):
        parts = line.split(" ", 2)
        cur, commits = parts[1][:8], commits + 1
        vendored = len(parts) > 2 and parts[2].startswith("Squashed 'platform/'")
        continue
    if line.startswith("+") and not line.startswith("+++"):
        for name in hits(line, shaped=not vendored):
            found.setdefault(name, set()).add("commit " + cur)
if p.wait() != 0:
    sys.exit("git log failed")

files = 0
for d in sys.argv[1:]:
    for f in sorted(pathlib.Path(d).rglob("*")):
        if not f.is_file():
            continue
        b = f.read_bytes()
        if f.suffix == ".gz":
            b = gzip.decompress(b)
        files += 1
        for name in hits(b.decode(errors="ignore")):
            found.setdefault(name, set()).add(str(f))

print(f"checked {len(vals)} secret values and {len(shapes)} secret shapes across {commits} commits and {files} files")
if found:
    for name, where in sorted(found.items()):
        print(f"SECRET FOUND: {name} in {', '.join(sorted(where))}")
    sys.exit(1)
print("no secrets found")
