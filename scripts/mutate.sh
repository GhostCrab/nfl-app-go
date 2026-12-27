#!/usr/bin/env bash
# Show that a test guards a rule: run the tests against one literal mutation of
# a file, without touching the file itself.
#
#   scripts/mutate.sh <file> <old> <new> [package ...]
#   MUTATE_RUN='TestSetPick' scripts/mutate.sh mcpserver/set_pick.go 'if false {' 'if true {'
#   scripts/mutate.sh -f <mutations file>              every mutation a ticket listed
#   scripts/mutate.sh -f <mutations file> <text> ...   only those whose label contains a text
#   scripts/mutate.sh --applies <mutations file> ...   only check each one still applies
#
# <old> must occur exactly once in <file>. Packages default to the file's own
# directory; name others when the guarding tests live elsewhere (for example a
# models change tested from ./mcpserver/). MUTATE_RUN narrows go test -run.
# A mutated .go file reaches go test through -overlay, so the working tree never
# changes. Any other file (a template, which tests read from disk where -overlay
# doesn't reach) is mutated in place and restored when its run ends, even on
# Ctrl-C. Such a file must have no unstaged changes, so `git checkout -- <file>`
# restores it if a run is killed outright. In -f mode these run one at a time,
# after the .go mutations, so no other run sees the edit; -f checks them all
# first and exits 64, naming the files to stage, before it runs any test.
#
# To switch off a branch, write `if cond && false {`. A plain `if false {` can
# leave cond's variables unused, which does not build.
#
# Prints one verdict for the rule the mutation breaks:
#   guarded        a test failed with the rule broken (the first to fail is listed). Exit 0.
#   unguarded      every test passed with the rule broken: add a test, or record
#                  why no test can catch it. Exit 1.
#   did not build  the mutation broke compilation, which is inconclusive: reword
#                  it so it compiles. Exit 2.
#   not applied    <old> is missing from <file> or occurs more than once. Exit 64.
#
# A mutations file (<ticket>.mutations beside the ticket) holds one mutation per
# line, fields separated by tabs: label, file, old, new, then optional packages
# separated by spaces. In old and new, \n is a newline, \t a tab and \\ a
# backslash. Blank lines and lines starting with # are skipped, except
# "# run: TestA|TestB": the tests -f runs, when MUTATE_RUN isn't set. Name every
# test that guards a rule in the file; the others only slow it down.
#   -f         runs MUTATE_JOBS mutations at once (default 4), prints one verdict
#              per label in file order, then a count of guarded rules, and exits
#              1 unless every rule is guarded.
#   --applies  runs no tests. It names each mutation that is not applied and
#              exits 1 if there is one. scripts/check.sh runs it on every ticket.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

usage() { awk 'NR > 1 && /^set /{exit} NR > 1' "$0"; exit 64; }
case "${1:-}" in
  -f) [[ $# -ge 2 ]] || usage ;;
  --applies) [[ $# -ge 2 ]] || usage ;;
  *) [[ $# -ge 3 ]] || usage ;;
esac

# One Python program does the work for every mode. In -f mode the mutation text
# never passes through a command line, where Git Bash started from a Windows
# program would glob-expand it (a lone "{" is mangled).
exec python - "$@" <<'EOF'
import concurrent.futures, json, os, re, signal, subprocess, sys, tempfile

# A terminated run still restores a file mutated in place (see in_place).
signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))

def source(file, old):
    """Returns (file contents, None) when old occurs exactly once, else (None, why not)."""
    try:
        with open(file, encoding="utf-8", newline="") as f:
            original = f.read()
    except FileNotFoundError:
        return None, f"{file} does not exist"
    count = original.count(old)
    if count != 1:
        return None, f"<old> occurs {count} times in {file}; it must occur exactly once"
    return original, None

def write(path, text):
    # Literal, byte-preserving write (line endings untouched).
    with open(path, "w", encoding="utf-8", newline="") as f:
        f.write(text)

def go_test(pkgs, *flags):
    # One failing test is enough to call the rule guarded.
    return subprocess.run(["go", "test", *flags, "-count=1", "-failfast", "-run", os.environ.get("MUTATE_RUN", "."), *pkgs],
                          capture_output=True, text=True, encoding="utf-8", errors="replace")

def in_place(file):
    return not file.endswith(".go")

def needs_staging(file):
    """Whether a file mutated in place is untracked or has unstaged changes."""
    return subprocess.run(["git", "diff", "--quiet", "--", file]).returncode != 0 or \
        subprocess.run(["git", "ls-files", "--error-unmatch", file], capture_output=True).returncode != 0

def mutate(file, old, new, pkgs):
    """Run the tests against the mutated file. Returns (verdict, detail lines)."""
    original, problem = source(file, old)
    if problem:
        return "not applied", [problem]
    pkgs = pkgs or ["./" + os.path.dirname(file) + "/"]
    if in_place(file):
        if needs_staging(file):
            return "not applied", [f"{file} is mutated in place, so it must be tracked with no unstaged changes: stage it first"]
        try:
            write(file, original.replace(old, new, 1))
            run = go_test(pkgs)
        finally:
            write(file, original)
    else:
        with tempfile.TemporaryDirectory() as tmp:
            mutated = os.path.join(tmp, os.path.basename(file))
            write(mutated, original.replace(old, new, 1))
            overlay = os.path.join(tmp, "overlay.json")
            with open(overlay, "w", encoding="utf-8") as f:
                json.dump({"Replace": {os.path.abspath(file): mutated}}, f)
            run = go_test(pkgs, "-overlay", overlay)
    lines = (run.stdout + run.stderr).splitlines()
    if any(re.search(r"\[(build|setup) failed\]", l) or l.startswith("# ") for l in lines):
        detail = [l for l in lines if not re.match(r"(ok|FAIL|---|=== )", l)][:10]
        if any("declared and not used" in l for l in detail):
            detail.insert(0, "hint: keep the variable used, e.g. `if cond && false {` instead of `if false {`")
        return "did not build", detail
    if run.returncode != 0:
        return "guarded", [l for l in lines if re.match(r"\s*--- FAIL", l)]
    return "unguarded", []

def unescape(s):
    return re.sub(r"\\(.)", lambda m: {"n": "\n", "t": "\t"}.get(m.group(1), m.group(1)), s)

def mutations(path):
    """The mutations a file lists, as (label, file, old, new, packages)."""
    found = []
    for n, line in enumerate(open(path, encoding="utf-8").read().splitlines(), 1):
        if not line.strip() or line.startswith("#"):
            continue
        fields = line.split("\t")
        if len(fields) not in (4, 5):
            sys.exit(f"{path}:{n}: found {len(fields)} tab-separated fields; want label, file, old, new and optional packages. "
                     "Write a tab inside old or new as \\t, never a literal tab")
        pkgs = fields[4].split() if len(fields) == 5 else []
        found.append((fields[0], fields[1], unescape(fields[2]), unescape(fields[3]), pkgs))
    return found

def named_tests(path):
    """The tests a mutations file names on its "# run:" line, or None."""
    found = re.search(r"^# run: *(\S+)", open(path, encoding="utf-8").read(), re.M)
    return found and found.group(1)

args = sys.argv[1:]
if args[0] == "--applies":
    stale = 0
    for path in args[1:]:
        for label, file, old, _, _ in mutations(path):
            _, problem = source(file, old)
            if problem:
                print(f"{path}: {label}: not applied: {problem}")
                stale += 1
    sys.exit(1 if stale else 0)

if args[0] != "-f":
    verdict, detail = mutate(args[0], args[1], args[2], args[3:])
    print(verdict, *detail, sep="\n")
    sys.exit({"guarded": 0, "unguarded": 1, "did not build": 2}.get(verdict, 64))

listed, failed = mutations(args[1]), 0
if args[2:]:
    listed = [m for m in listed if any(text in m[0] for text in args[2:])]
    if not listed:
        sys.exit(f"no label in {args[1]} contains: " + ", ".join(args[2:]))
unstaged = [f for f in dict.fromkeys(m[1] for m in listed) if in_place(f) and os.path.exists(f) and needs_staging(f)]
if unstaged:
    print("no tests run: these files are mutated in place, so stage them first: " + " ".join(unstaged))
    sys.exit(64)
if named_tests(args[1]):
    os.environ.setdefault("MUTATE_RUN", named_tests(args[1]))
width = max((len(label) for label, *_ in listed), default=0)
# .go mutations run in parallel through -overlay. In-place ones run afterwards,
# one at a time, since every concurrent test run would read the edited file.
overlaid = [m for m in listed if not in_place(m[1])]
with concurrent.futures.ThreadPoolExecutor(int(os.environ.get("MUTATE_JOBS", "4"))) as pool:
    results = dict(zip(map(id, overlaid), pool.map(lambda m: mutate(*m[1:]), overlaid)))
for m in listed:
    label = m[0]
    verdict, detail = results[id(m)] if id(m) in results else mutate(*m[1:])
    print(f"{label:<{width}}  {verdict}", flush=True)
    if verdict != "guarded":
        print("".join("    " + l + "\n" for l in detail[:5]), end="", flush=True)
        failed += 1
print(f"{len(listed) - failed} of {len(listed)} rules guarded.")
sys.exit(1 if failed else 0)
EOF
