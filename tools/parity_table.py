#!/usr/bin/env python3
"""Prints the README's parity table from conformance-kit result files.

usage: parity_table.py GO_RESULTS.json REFERENCE.json[=suite,suite,...] ...

GO_RESULTS is the file `bin/kit run --adapter onerender-go` writes. Each
REFERENCE is a results file of the reference .NET library; a `=suite,...` suffix
takes only those suites from it, and a suite named by a later file replaces the
same suite from an earlier one.

A results file lists only the cases that did not pass, plus per-suite counts, so
the reference's passes that Go misses are the cases Go fails and the reference
does not. Exits 1 when any such case is not a recorded deviation, or when Go
has a failure of its own. Standard library only.
"""
import json
import sys


def load(path):
    with open(path) as f:
        return json.load(f)


def nonpass(data, suites=None):
    """Maps suite to {case id: status} for the cases that did not pass."""
    out = {}
    for c in data["cases"]:
        if suites is None or c["suite"] in suites:
            out.setdefault(c["suite"], {})[c["id"]] = c["status"]
    for u in data.get("unsupported", []):
        if suites is None or u["suite"] in suites:
            for i in u.get("cases", []):
                out.setdefault(u["suite"], {})[i] = "unsupported"
    return out


def main(argv):
    if len(argv) < 3:
        sys.exit(__doc__)
    gdata = load(argv[1])
    gcount = gdata["counts"]
    gnon = nonpass(gdata)
    rcount, rnon = {}, {}
    for spec in argv[2:]:
        path, _, names = spec.partition("=")
        data = load(path)
        want = set(names.split(",")) if names else None
        for s, c in data["counts"].items():
            if want is None or s in want:
                rcount[s] = c
        for s in (want or set(data["counts"])):
            if s in data["counts"]:
                rnon[s] = nonpass(data, {s}).get(s, {})
    head = ("Suite", "Cases", "Reference passes", "Go passes", "Of the reference's passes: Go passes",
            "Go records a deviation", "Go unrecorded")
    print("| " + " | ".join(head) + " |")
    print("|---|--:|--:|--:|--:|--:|--:|")
    tot = [0] * 6
    for suite in sorted(gcount):
        total = sum(gcount[suite].values())
        gp = gcount[suite].get("pass", 0)
        rp = rcount.get(suite, {}).get("pass", 0)
        miss = [i for i in gnon.get(suite, {}) if i not in rnon.get(suite, {})]
        dev = sum(1 for i in miss if gnon[suite][i] == "deviation")
        bad = len(miss) - dev
        row = [total, rp, gp, rp - len(miss), dev, bad]
        tot = [a + b for a, b in zip(tot, row)]
        print("| %s | " % suite + " | ".join(str(x) for x in row) + " |")
    print("| **Total** | " + " | ".join("**%d**" % x for x in tot) + " |")
    sys.exit(1 if tot[5] else 0)


if __name__ == "__main__":
    main(sys.argv)
