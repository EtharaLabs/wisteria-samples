#!/usr/bin/env python3
"""Stage 3. Combine the host's judge scores with the deterministic half.

The reward is the weighted sum of the two dimensions at weight 0.5 each, the same
table tests/reward.toml seals, rounded to four places as Reward Kit publishes it.
The judge dimension is the weighted mean of the criteria tests/judge.toml declares.
"""

from __future__ import annotations

import json
import tomllib
from pathlib import Path

REQUEST = Path("/judge/judge-request.json")
SCORES = Path("/judge/judge-scores.json")
OUT = Path("/logs/verifier/reward.json")
RUBRIC = Path("/tests/judge.toml")


def _weights(path: Path) -> dict[str, float]:
    document = tomllib.loads(path.read_text(encoding="utf-8"))
    found: dict[str, float] = {}
    for row in document.get("criterion", []):
        if isinstance(row, dict) and isinstance(row.get("id"), str):
            weight = row.get("weight", 1)
            if type(weight) in (int, float) and not isinstance(weight, bool):
                found[row["id"]] = float(weight)
    return found


def _mean(weights: dict[str, float], scores: dict[str, float]) -> float:
    total = sum(weights.values())
    if total <= 0:
        return 0.0
    return sum(weights[key] * scores.get(key, 0.0) for key in weights) / total


def main() -> int:
    request = json.loads(REQUEST.read_text(encoding="utf-8"))
    scores = json.loads(SCORES.read_text(encoding="utf-8"))
    judged = {
        str(item["id"]): float(item["score"])
        for item in scores.get("items", [])
        if isinstance(item, dict) and isinstance(item.get("score"), int | float)
    }
    compiled = request.get("compiled", {})
    test_output = float(compiled.get("test_output", 0.0))
    judge = _mean(_weights(RUBRIC), judged)
    reward = round((test_output + judge) / 2, 4)
    OUT.write_text(json.dumps({"reward": reward}) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
