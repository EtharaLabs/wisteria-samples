#!/usr/bin/env python3
"""Model-neutral reducer: fold per-criterion yes/no judgments into the judge channel's
weighted mean. Reads judgment rows {"id","pass"} and the criterion weights from judge.toml;
writes the channel score in [0,1]. No model call, no network, no clock, no randomness."""
from __future__ import annotations
import json, sys, tomllib
from pathlib import Path

def main() -> int:
    here = Path(__file__).resolve().parent
    judge_toml = here.parent / "judge.toml"
    weights = {c["id"]: int(c["weight"]) for c in tomllib.loads(judge_toml.read_text())["criterion"]}
    passed: dict[str, bool] = {}
    for line in sys.stdin.read().splitlines():
        line = line.strip()
        if not line:
            continue
        row = json.loads(line)
        passed[str(row["id"])] = bool(row["pass"])
    missing = [cid for cid in weights if cid not in passed]
    if missing:
        json.dump({"score": 0.0, "reason": f"missing judgments: {missing}"}, sys.stdout)
        return 0
    num = sum(weights[cid] for cid, ok in passed.items() if ok and cid in weights)
    den = sum(weights.values())
    json.dump({"score": (num / den) if den else 0.0}, sys.stdout)
    sys.stdout.write("\n")
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
