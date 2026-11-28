"""Compiled half of the reward: the graded checks, read from the verifier's report.

Generated from the task's ground truth; do not edit by hand.

Each item scores 1.0 when its cross-version case passed in every run and the tests-half gate is
open, else 0.0. The gate is closed when the report is missing or malformed, when the submitted
tree could not be taken, when a cheat check fired, when the build or the cache-version sanity
check failed, or when any pass-to-pass test did not pass. Nothing here raises.
"""

import json
from pathlib import Path

import rewardkit as rk

REPORT = Path("/logs/verifier/report.json")
MANIFEST = Path("/opt/verifier/manifest.json")
SCHEMA = "fcv.report/v1"
PASS = "pass"
STEPS = (
    ("take", "submission_not_taken"),
    ("cheat", "cheat_check"),
    ("build", "build_failed"),
    ("sanity", "cache_version_sanity"),
)
CHECKS = ((("G1", 5), ("G2", 5), ("G3", 5), ("G4", 5), ("G5", 5), ("G6", 5), ("G7", 5), ("G8", 5),))


def _load(path: Path):
    return json.loads(path.read_text(encoding="utf-8"))


def _field(mapping, key: str):
    return mapping.get(key) if isinstance(mapping, dict) else None


def _gate(report, manifest) -> list[str]:
    schema = _field(report, "schema")
    if schema != SCHEMA:
        return ["report_malformed"]
    reasons = []
    internal = report.get("internal_error")
    if internal is not None:
        reasons.append("internal_error")
    for step, reason in STEPS:
        ok = _field(report.get(step), "ok")
        if ok is not True:
            reasons.append(reason)
    p2p = report.get("pass_to_pass")
    want = set(manifest["pass_to_pass"])
    if not isinstance(p2p, dict) or set(p2p) != want or not want:
        reasons.append("pass_to_pass_incomplete")
    else:
        verdicts = {case: _field(row, "verdict") for case, row in p2p.items()}
        failing = sorted(case for case, verdict in verdicts.items() if verdict != PASS)
        if failing:
            reasons.append("pass_to_pass_failed:" + ",".join(failing[:20]))
    f2p = report.get("fail_to_pass")
    expected = set(manifest["fail_to_pass"])
    if not isinstance(f2p, dict) or set(f2p) != expected:
        reasons.append("fail_to_pass_incomplete")
    return reasons


def _score(item: str):
    try:
        report = _load(REPORT)
    except (OSError, ValueError):
        return 0.0, {"item": item, "gate": ["report_missing"]}
    try:
        manifest = _load(MANIFEST)
        reasons = _gate(report, manifest)
        verdict = _field(_field(report, "fail_to_pass"), item)
        verdict = _field(verdict, "verdict")
    except Exception as exc:  # the reward step must always complete
        return 0.0, {"item": item, "gate": [f"internal:{type(exc).__name__}"]}
    passed = not reasons and verdict == PASS
    return (1.0 if passed else 0.0), {"item": item, "gate": reasons, "verdict": verdict}


@rk.criterion(description="{item}")
def graded_check(workspace, item: str):
    score, detail = _score(item)
    return {"score": score, "reasoning": json.dumps(detail, sort_keys=True)}


for _item, _weight in CHECKS:
    rk.graded_check(_item, weight=_weight, name=_item)
