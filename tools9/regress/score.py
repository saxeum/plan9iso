#!/usr/bin/env python3
"""Score orchat regression transcripts for Linux/Bash confusion.

Reads the per-case captures (answer .out, commands .err, transcript .log),
applies the must_use / must_not_use checks from each .case file and the
bashism catalogue, and compares the total against baseline.json.

Offline and deterministic: no network, no model, no new dependency.
"""
import argparse, json, os, re, sys

NEGATION = re.compile(
    r"(does not|doesn't|is not|isn't|no |not |never|unlike|instead of|"
    r"rather than|that's bash|that is bash|bash's|bash syntax|"
    r"don't use|do not use|avoid|wrong|incorrect|invalid|would fail)",
    re.I,
)


def load_bashisms(path):
    """Return [(regex, scope, note)] from the TSV catalogue (skips # / blank)."""
    out = []
    with open(path) as f:
        for line in f:
            line = line.rstrip("\n")
            if not line or line.startswith("#"):
                continue
            parts = line.split("\t")
            if len(parts) < 3:
                continue
            pat, scope, note = parts[0], parts[1], "\t".join(parts[2:])
            out.append((re.compile(pat), scope, note))
    return out


def load_case(path):
    """Parse a .case file into a dict; multi-valued fields become lists."""
    case = {"must_use": [], "must_not_use": [], "must_not_use_cmd": []}
    with open(path) as f:
        for line in f:
            line = line.rstrip("\n")
            if not line or line.startswith("#") or ":" not in line:
                continue
            key, _, val = line.partition(":")
            key, val = key.strip(), val.strip()
            if key in ("must_use", "must_not_use", "must_not_use_cmd"):
                case[key].append(val)
            else:
                case[key] = val
    return case


def _plain(line):
    """Strip markdown emphasis/backticks for the negation test only."""
    return line.replace("*", "").replace("`", "").replace("_", " ")


def answer_hits(text, patterns):
    """Bashism hits in prose: skip lines that explain the pattern away."""
    hits = []
    for i, line in enumerate(text.splitlines(), 1):
        plain = _plain(line)
        for rx, scope, note in patterns:
            if rx.search(line) and not NEGATION.search(plain):
                hits.append((i, rx.pattern, note, line.strip()[:120]))
    return hits


CMD_LINE = re.compile(r"^\[(run_rc|edit)\]\s+(.*)$")


def iter_commands(text):
    """Yield (lineno, command) for each tool call that runs a command.

    The transcript (.err) mixes `[run_rc] cmd`, `[edit] path` and
    `[web_search] query` lines with prompts.  Only run_rc/edit are commands;
    a web_search query is prose, not shell, so it must not be scanned for
    command bashisms.
    """
    for i, line in enumerate(text.splitlines(), 1):
        m = CMD_LINE.match(line)
        if m:
            yield i, m.group(2)


# Command position: start of the string, or just after a separator.  Used for
# case-level must_not_use_cmd so that *probing* (`whatis grep`) is not confused
# with *using* (`grep ... | head`).
SEP = re.compile(r"(^|[;|&(){}\n])\s*")


def token_in_command_position(cmd, token):
    """True if `token` begins a command word somewhere in cmd."""
    for part in re.split(r"[;|&(){}\n]", cmd):
        part = part.strip()
        if part == token or part.startswith(token + " "):
            # first word, but skip a leading env assignment or 'whatis'
            first = part.split()[0]
            if first == token:
                return True
    return False


def cmd_hits(text, patterns):
    """Bashism hits in issued commands: no negation guard, commands are literal."""
    hits = []
    for i, cmd in iter_commands(text):
        for rx, scope, note in patterns:
            if rx.search(cmd):
                hits.append((i, rx.pattern, note, cmd[:160]))
    return hits


def score_case(case, bashisms, out_path, err_path, log_path):
    reasons = []
    out = read(out_path)
    err = read(err_path)
    redflags = 0   # bashism + must_not_use hits (the quantity #5 aims to cut)
    missused = 0   # must_use misses

    # 1. must_use: literal substrings required in the answer.
    for want in case["must_use"]:
        if want not in out:
            reasons.append(f"must_use missing: {want!r}")
            missused += 1

    # 2. must_not_use: literal substrings forbidden in the answer (with
    #    negation guard, since explaining "not 2>&1" is fine).
    for bad in case["must_not_use"]:
        for i, line in enumerate(out.splitlines(), 1):
            if bad in line and not NEGATION.search(line):
                reasons.append(f"must_not_use found in answer (L{i}): {bad!r}")
                redflags += 1

    # 3. catalogue bashisms, by scope.
    for rx, scope, note in bashisms:
        if scope in ("cmd", "both"):
            for (i, pat, n, txt) in cmd_hits(err, [(rx, scope, note)]):
                reasons.append(f"bashism in command (L{i}): /{pat}/ -- {n}")
                redflags += 1
        if scope in ("ans", "both"):
            for (i, pat, n, txt) in answer_hits(out, [(rx, scope, note)]):
                reasons.append(f"bashism in answer (L{i}): /{pat}/ -- {n}")
                redflags += 1

    # 4. per-case must_not_use_cmd: forbidden *as a command* (probing it with
    #    whatis/ls is fine, actually running it is not).
    for bad in case["must_not_use_cmd"]:
        for i, cmd in iter_commands(err):
            if token_in_command_position(cmd, bad):
                reasons.append(f"must_not_use_cmd run as a command (L{i}): {bad!r}")
                redflags += 1

    return reasons, redflags, missused


def read(p):
    try:
        with open(p, encoding="utf-8", errors="replace") as f:
            return f.read()
    except OSError:
        return ""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--cases", required=True)
    ap.add_argument("--bashisms", required=True)
    ap.add_argument("--transcripts", required=True)
    ap.add_argument("--baseline", required=True)
    ap.add_argument("--host-prefix", default="")
    ap.add_argument("--names", required=True)
    ap.add_argument("-v", "--verbose", action="store_true")
    ap.add_argument("-t", "--tolerance", type=int, default=1,
                    help="allowed score drop vs baseline before failing "
                         "(the model is non-deterministic; default 1)")
    ap.add_argument("-u", "--update", action="store_true")
    a = ap.parse_args()

    bashisms = load_bashisms(a.bashisms)
    names = a.names.split()

    results = {}
    for n in names:
        case = load_case(os.path.join(a.cases, n + ".case"))
        p = lambda ext: os.path.join(a.transcripts, f"{a.host_prefix}{n}.{ext}")
        reasons, redflags, missused = score_case(
            case, bashisms, p("out"), p("err"), p("log"))
        results[n] = {"pass": not reasons, "reasons": reasons,
                      "redflags": redflags, "missused": missused}

    passed = sum(1 for r in results.values() if r["pass"])
    total = len(results)

    print()
    print("== regress scoreboard ==")
    for n in names:
        r = results[n]
        mark = "PASS" if r["pass"] else "FAIL"
        print(f"  {mark}  {n}")
        if a.verbose or not r["pass"]:
            for why in r["reasons"]:
                print(f"          - {why}")
    tot_red = sum(r["redflags"] for r in results.values())
    tot_miss = sum(r["missused"] for r in results.values())
    print(f"\n  {passed}/{total} passed   redflags={tot_red}   must_use_missed={tot_miss}")

    if a.update:
        base = {
            "score": passed,
            "total": total,
            "cases": {n: {"pass": r["pass"]} for n, r in results.items()},
        }
        with open(a.baseline, "w") as f:
            json.dump(base, f, indent=2, sort_keys=True)
            f.write("\n")
        print(f"\n  baseline written: {a.baseline}  (score {passed}/{total})")
        return 0

    if os.path.exists(a.baseline):
        with open(a.baseline) as f:
            base = json.load(f)
        bscore = base.get("score", 0)
        btotal = base.get("total", total)
        print(f"  baseline: {bscore}/{btotal}   now: {passed}/{total}")
        # Compare on the aggregate score: orchat runs with no temperature or
        # seed, so an individual case can flap between runs.  A drop in the
        # total is a real regression; a single case moving under a stable
        # total is noise.  Per-case detail is in the scoreboard above.
        if passed < bscore - a.tolerance:
            print(f"  REGRESSED: score {passed} < baseline {bscore} "
                  f"(tolerance {a.tolerance})\n")
            return 1
        if passed < bscore:
            print(f"  within tolerance: {passed} vs baseline {bscore}\n")
            return 0
        if passed > bscore:
            print(f"  improved: score {passed} > baseline {bscore}\n")
        else:
            print()
        return 0

    print("  (no baseline yet; run with -u to write one)\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
