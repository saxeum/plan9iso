#!/usr/bin/env python3
"""Score orchat regression transcripts for Plan 9 correctness.

The harness runs each case SAMPLES times (short bounded turns).  We count, over
all samples, two cheap quantities:

  red   -- Linux/Bash red flags: bashism patterns in the issued commands and in
           the answer, plus the case's must_not_use / must_not_use_cmd hits.
  miss  -- required idioms the answer failed to include (must_use).

The total is compared against baseline.json with a tolerance.  We compare
*runs*, not single cases: orchat has no usable sampling seed, so any one run
flaps; a shift in the aggregate is the signal.

Offline and deterministic: no network, no model, no dependency beyond the stdlib.
"""
import argparse, json, os, re, sys

NEGATION = re.compile(
    r"(does not|doesn't|is not|isn't|no |not |never|unlike|instead of|"
    r"rather than|that's bash|that is bash|bash's|bash syntax|"
    r"don't use|do not use|avoid|wrong|incorrect|invalid|would fail)",
    re.I,
)


def load_bashisms(path):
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
    return line.replace("*", "").replace("`", "").replace("_", " ")


def answer_hits(text, patterns):
    hits = []
    for i, line in enumerate(text.splitlines(), 1):
        plain = _plain(line)
        for rx, scope, note in patterns:
            if rx.search(line) and not NEGATION.search(plain):
                hits.append((i, rx.pattern, note))
    return hits


CMD_LINE = re.compile(r"^\[(run_rc|edit)\]\s+(.*)$")


def iter_commands(text):
    for i, line in enumerate(text.splitlines(), 1):
        m = CMD_LINE.match(line)
        if m:
            yield i, m.group(2)


def token_in_command_position(cmd, token):
    for part in re.split(r"[;|&(){}\n]", cmd):
        part = part.strip()
        if part == token or part.startswith(token + " "):
            if part.split()[0] == token:
                return True
    return False


def cmd_hits(text, patterns):
    hits = []
    for i, cmd in iter_commands(text):
        for rx, scope, note in patterns:
            if rx.search(cmd):
                hits.append((i, rx.pattern, note))
    return hits


def read(p):
    try:
        with open(p, encoding="utf-8", errors="replace") as f:
            return f.read()
    except OSError:
        return ""


def score_sample(case, bashisms, out, err):
    """Return (reasons, red, miss) for one sample."""
    reasons = []
    red = 0
    miss = 0

    for want in case["must_use"]:
        if want not in out:
            reasons.append(f"must_use missing: {want!r}")
            miss += 1

    for bad in case["must_not_use"]:
        for i, line in enumerate(out.splitlines(), 1):
            if bad in line and not NEGATION.search(line):
                reasons.append(f"must_not_use found (L{i}): {bad!r}")
                red += 1

    for rx, scope, note in bashisms:
        if scope in ("cmd", "both"):
            for (i, pat, n) in cmd_hits(err, [(rx, scope, note)]):
                reasons.append(f"bashism in command (L{i}): /{pat}/ -- {n}")
                red += 1
        if scope in ("ans", "both"):
            for (i, pat, n) in answer_hits(out, [(rx, scope, note)]):
                reasons.append(f"bashism in answer (L{i}): /{pat}/ -- {n}")
                red += 1

    for bad in case["must_not_use_cmd"]:
        for i, cmd in iter_commands(err):
            if token_in_command_position(cmd, bad):
                reasons.append(f"must_not_use_cmd run (L{i}): {bad!r}")
                red += 1

    return reasons, red, miss


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--cases", required=True)
    ap.add_argument("--bashisms", required=True)
    ap.add_argument("--transcripts", required=True)
    ap.add_argument("--baseline", required=True)
    ap.add_argument("--host-prefix", default="")
    ap.add_argument("--names", required=True)
    ap.add_argument("--samples", type=int, default=1)
    ap.add_argument("-v", "--verbose", action="store_true")
    ap.add_argument("-t", "--tolerance", type=int, default=3)
    ap.add_argument("-u", "--update", action="store_true")
    a = ap.parse_args()

    bashisms = load_bashisms(a.bashisms)
    names = a.names.split()
    samples = list(range(1, a.samples + 1))

    per_case = {}
    for n in names:
        case = load_case(os.path.join(a.cases, n + ".case"))
        red = miss = passed = 0
        detail = []
        for s in samples:
            base = os.path.join(a.transcripts, f"{a.host_prefix}{n}.{s}")
            out = read(base + ".out")
            err = read(base + ".err")
            reasons, r, m = score_sample(case, bashisms, out, err)
            # Count *samples* affected, not individual hits: one confused
            # sample that emits three bashisms is one bad sample, not three.
            # That keeps the aggregate bounded [0, samples] and far less
            # spiky than a raw hit count over the same runs.
            if r:
                red += 1
            if m:
                miss += 1
            if not reasons:
                passed += 1
            detail.append((s, reasons))
        per_case[n] = {"red": red, "miss": miss, "pass": passed, "detail": detail}

    tot_red = sum(c["red"] for c in per_case.values())
    tot_miss = sum(c["miss"] for c in per_case.values())
    tot_pass = sum(c["pass"] for c in per_case.values())
    tot_samples = len(names) * a.samples

    print()
    print("== regress scoreboard ==")
    for n in names:
        c = per_case[n]
        ok = "" if c["miss"] == 0 and c["red"] == 0 else "  <--"
        print(f"  {c['pass']}/{a.samples} clean  red={c['red']:<3} miss={c['miss']:<3} {n}{ok}")
        if a.verbose:
            for s, reasons in c["detail"]:
                for why in reasons:
                    print(f"        s{s}: {why}")
    print(f"\n  clean {tot_pass}/{tot_samples}   red={tot_red}   miss={tot_miss}")

    if a.update:
        base = {"red": tot_red, "miss": tot_miss, "samples": a.samples,
                "cases": {n: {"red": per_case[n]["red"],
                              "miss": per_case[n]["miss"]} for n in names}}
        with open(a.baseline, "w") as f:
            json.dump(base, f, indent=2, sort_keys=True)
            f.write("\n")
        print(f"\n  baseline written: {a.baseline}  (red={tot_red} miss={tot_miss})")
        return 0

    if os.path.exists(a.baseline):
        with open(a.baseline) as f:
            base = json.load(f)
        b_red = base.get("red", 0)
        b_miss = base.get("miss", 0)
        print(f"  baseline: red={b_red} miss={b_miss}   now: red={tot_red} miss={tot_miss}")
        if tot_miss > b_miss:
            print(f"  REGRESSED: missed required idioms {tot_miss} > {b_miss}\n")
            return 1
        if tot_red > b_red + a.tolerance:
            print(f"  REGRESSED: red flags {tot_red} > {b_red} + {a.tolerance}\n")
            return 1
        if tot_red > b_red:
            print(f"  within tolerance: red {tot_red} vs {b_red}\n")
            return 0
        if tot_red < b_red:
            print(f"  improved: red {tot_red} < {b_red}\n")
            return 0
        print()
        return 0

    print("  (no baseline yet; run with -u to write one)\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
