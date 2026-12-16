#!/usr/bin/env python3
"""Check one Lighthouse JSON report against the site's budgets.

usage: lighthouse_budget.py REPORT mobile|desktop preview|live [--quiet]
Prints one line of scores. Exits 1 and lists what failed if a budget is missed.
"""

import json
import sys
from pathlib import Path

# Budgets. Raise them as the page gets better; never lower them to pass.
SCORE = {
    "mobile": {"performance": 90, "accessibility": 100, "best-practices": 100, "seo": 100},
    "desktop": {"performance": 95, "accessibility": 100, "best-practices": 100, "seo": 100},
}
LIMITS = {  # audit id: (largest allowed numericValue, unit for the message)
    "mobile": {"largest-contentful-paint": (2500, "ms"), "cumulative-layout-shift": (0.1, ""),
               "total-blocking-time": (200, "ms"), "total-byte-weight": (1_500_000, "bytes")},
    "desktop": {"largest-contentful-paint": (1200, "ms"), "cumulative-layout-shift": (0.1, ""),
                "total-blocking-time": (100, "ms"), "total-byte-weight": (1_500_000, "bytes")},
}


def main() -> None:
    args = [a for a in sys.argv[1:] if a != "--quiet"]
    quiet = "--quiet" in sys.argv
    if len(args) != 3 or args[1] not in SCORE or args[2] not in ("preview", "live"):
        raise SystemExit(__doc__)
    path, form, mode = Path(args[0]), args[1], args[2]
    if not path.exists():
        print(f"{form}: Lighthouse did not write a report", file=sys.stderr)
        sys.exit(1)
    report = json.loads(path.read_text())
    if report.get("runtimeError"):
        print(f"{form}: Lighthouse failed: {report['runtimeError'].get('message')}", file=sys.stderr)
        sys.exit(1)
    cats, audits = report["categories"], report["audits"]
    failed = []

    scores = {}
    for cat, need in SCORE[form].items():
        if cat == "seo" and mode == "preview":
            # The preview's noindex is deliberate; every other SEO audit must still pass.
            for ref in cats["seo"]["auditRefs"]:
                a = audits[ref["id"]]
                if ref["weight"] and ref["id"] != "is-crawlable" and a["score"] is not None and a["score"] < 1:
                    failed.append(f"SEO: {a['title']}")
            scores["seo"] = "ok" if not any(f.startswith("SEO") for f in failed) else "fail"
            continue
        got = round((cats[cat]["score"] or 0) * 100)
        scores[cat] = got
        if got < need:
            failed.append(f"{cats[cat]['title']} {got} < {need}")

    for audit, (limit, unit) in LIMITS[form].items():
        value = audits[audit]["numericValue"]
        if value > limit:
            failed.append(f"{audits[audit]['title']} {audits[audit]['displayValue']} (limit {limit}{' ' + unit if unit else ''})")

    if not quiet or not failed:
        print(f"Lighthouse {form}: " + ", ".join(f"{k} {v}" for k, v in scores.items())
              + f", LCP {audits['largest-contentful-paint']['displayValue']}, {audits['total-byte-weight']['displayValue']}")
    if failed:
        if not quiet:
            for f in failed:
                print(f"  over budget: {f}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
