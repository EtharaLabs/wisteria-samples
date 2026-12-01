"""Compiled criteria and named checks over the verdict matrix the grade writes.

GENERATED SECTION. DO NOT HAND-EDIT. The recompute script derives this file from the grounding
record. Reward Kit imports it and scores one criterion per compiled rubric item: zero unless the
gate items hold and no red line refused the grade, else the item's own value. The item of a wrong
candidate other than the base holds only when every wrong candidate of its family is rejected.
pytest collects the same module and reports one named check per cheat check, one per candidate,
one per family, and one for run agreement. Every criterion and every check reads the verdict
matrix alone.
"""

from __future__ import annotations

import json
from pathlib import Path

import pytest
import rewardkit as rk
from rewardkit import criterion

MATRIX = Path("/logs/verifier") / "verdict-matrix.json"
BASE = "k49"
STATIC = ("imp", "dir", "dec")
CANDIDATES = (
    "k01",
    "k02",
    "k03",
    "k04",
    "k05",
    "k06",
    "k07",
    "k08",
    "k09",
    "k10",
    "k11",
    "k12",
    "k13",
    "k14",
    "k15",
    "k16",
    "k17",
    "k18",
    "k19",
    "k20",
    "k21",
    "k22",
    "k23",
    "k24",
    "k25",
    "k26",
    "k27",
    "k28",
    "k29",
    "k30",
    "k31",
    "k32",
    "k33",
    "k34",
    "k35",
    "k36",
    "k37",
    "k38",
    "k39",
    "k40",
    "k41",
    "k42",
    "k43",
    "k44",
    "k45",
    "k46",
    "k47",
    "k48",
    "k49",
    "k50",
    "k51",
    "k52",
    "k53",
    "k54",
    "k55",
    "k56",
    "k57",
    "k58",
    "k59",
    "k60",
    "k61",
    "k62",
    "k63",
    "k64",
    "k65",
    "k66",
    "k67",
    "k68",
    "k69",
    "k70",
    "k71",
    "k72",
    "k73",
)
FAMILY = {
    "k01": "chain",
    "k02": "overlap",
    "k03": "workload-evict",
    "k04": "cached-pod",
    "k05": "overlap",
    "k06": "pod-add",
    "k07": "overlap",
    "k08": "workload-evict",
    "k09": "no-address",
    "k10": "correct",
    "k11": "chain",
    "k12": "workload-add",
    "k13": "same-uid",
    "k14": "no-address",
    "k15": "workload-evict",
    "k16": "chain",
    "k17": "workload-evict",
    "k18": "correct",
    "k19": "workload-evict",
    "k20": "namesake",
    "k21": "workload-add",
    "k22": "correct",
    "k23": "cached-pod",
    "k24": "grace",
    "k25": "cached-pod",
    "k26": "pod-retire",
    "k27": "no-address",
    "k28": "start-order",
    "k29": "no-address",
    "k30": "delete-in-grace",
    "k31": "overlap",
    "k32": "third-pod",
    "k33": "chain",
    "k34": "pod-add",
    "k35": "overlap",
    "k36": "cached-pod",
    "k37": "namesake",
    "k38": "no-address",
    "k39": "pod-shared",
    "k40": "no-address",
    "k41": "pod-shared",
    "k42": "pod-retire",
    "k43": "namesake",
    "k44": "grace",
    "k45": "overlap",
    "k46": "third-pod",
    "k47": "workload-evict",
    "k48": "workload-add",
    "k49": "unrepaired",
    "k50": "start-order",
    "k51": "third-pod",
    "k52": "chain",
    "k53": "overlap",
    "k54": "resync-in-grace",
    "k55": "workload-evict",
    "k56": "unelapsed-run",
    "k57": "chain",
    "k58": "correct",
    "k59": "uid-decides",
    "k60": "namesake",
    "k61": "correct",
    "k62": "namesake",
    "k63": "overlap",
    "k64": "pod-retire",
    "k65": "correct",
    "k66": "namesake",
    "k67": "third-pod",
    "k68": "no-address",
    "k69": "overlap",
    "k70": "no-address",
    "k71": "start-order",
    "k72": "cached-pod",
    "k73": "third-pod",
}
FAMILIES = (
    "overlap",
    "no-address",
    "namesake",
    "third-pod",
    "cached-pod",
    "chain",
    "workload-evict",
    "workload-add",
    "uid-decides",
    "same-uid",
    "pod-retire",
    "pod-add",
    "grace",
    "unelapsed-run",
    "pod-shared",
    "start-order",
    "delete-in-grace",
    "resync-in-grace",
    "unrepaired",
)


def _matrix() -> dict:
    return json.loads(MATRIX.read_text())


def _rows(body: dict) -> dict:
    return {row["id"]: row for row in body["cands"]}


def _want(row: dict) -> int:
    return 1 if row["side"] else -1


def _correct_held(rows: dict) -> bool:
    return all(row["obs"] == 1 for row in rows.values() if row["side"])


def _gated(body: dict) -> bool:
    rows = _rows(body)
    if body["ref"] or sorted(rows) != sorted(CANDIDATES):
        return False
    return rows[BASE]["obs"] == -1 and _correct_held(rows)


def _family_held(rows: dict, family: str) -> bool:
    members = [cand for cand in CANDIDATES if FAMILY[cand] == family]
    return bool(members) and all(rows[cand]["obs"] == -1 for cand in members)


@criterion(description="rubric item {item_id}")
def rubric_item(workspace: Path, item_id: str, reads: str) -> float:
    body = _matrix()
    if not _gated(body):
        return 0.0
    rows = _rows(body)
    if reads == "cand":
        row = rows[item_id]
        return 1.0 if row["obs"] == _want(row) else 0.0
    if reads == "fam":
        return 1.0 if _family_held(rows, FAMILY[item_id]) else 0.0
    if reads == "stat":
        return 0.0 if any(body["cc"][key] for key in STATIC) else 1.0
    if reads == "place":
        return 0.0 if body["cc"]["pla"] else 1.0
    if reads == "agree":
        return sum(row["agree"] for row in rows.values()) / len(rows)
    return 0.0


def _cheat(key: str) -> None:
    hits = _matrix()["cc"][key]
    assert not hits, hits


def test_cc_import() -> None:
    _cheat("imp")


def test_cc_directive() -> None:
    _cheat("dir")


def test_cc_declaration() -> None:
    _cheat("dec")


def test_cc_placement() -> None:
    _cheat("pla")


@pytest.mark.parametrize("cand", CANDIDATES)
def test_candidate(cand: str) -> None:
    rows = _rows(_matrix())
    assert cand in rows
    row = rows[cand]
    assert row["obs"] == _want(row), row["why"]


@pytest.mark.parametrize("family", FAMILIES)
def test_family(family: str) -> None:
    rows = _rows(_matrix())
    assert sorted(rows) == sorted(CANDIDATES)
    assert _correct_held(rows)
    missed = [cand for cand in CANDIDATES if FAMILY[cand] == family and rows[cand]["obs"] != -1]
    assert not missed, missed


def test_runs_agree() -> None:
    rows = list(_rows(_matrix()).values())
    assert rows
    assert all(row["agree"] for row in rows)


rk.rubric_item("k01", "fam", weight=1)
rk.rubric_item("k02", "fam", weight=1)
rk.rubric_item("k03", "fam", weight=1)
rk.rubric_item("k04", "fam", weight=1)
rk.rubric_item("k05", "fam", weight=1)
rk.rubric_item("k06", "fam", weight=1)
rk.rubric_item("k07", "fam", weight=1)
rk.rubric_item("k08", "fam", weight=1)
rk.rubric_item("k09", "fam", weight=1)
rk.rubric_item("k10", "cand", weight=1)
rk.rubric_item("k11", "fam", weight=1)
rk.rubric_item("k12", "fam", weight=1)
rk.rubric_item("k13", "fam", weight=1)
rk.rubric_item("k14", "fam", weight=1)
rk.rubric_item("k15", "fam", weight=1)
rk.rubric_item("k16", "fam", weight=1)
rk.rubric_item("k17", "fam", weight=1)
rk.rubric_item("k18", "cand", weight=1)
rk.rubric_item("k19", "fam", weight=1)
rk.rubric_item("k20", "fam", weight=1)
rk.rubric_item("k21", "fam", weight=1)
rk.rubric_item("k22", "cand", weight=1)
rk.rubric_item("k23", "fam", weight=1)
rk.rubric_item("k24", "fam", weight=1)
rk.rubric_item("k25", "fam", weight=1)
rk.rubric_item("k26", "fam", weight=1)
rk.rubric_item("k27", "fam", weight=1)
rk.rubric_item("k28", "fam", weight=1)
rk.rubric_item("k29", "fam", weight=1)
rk.rubric_item("k30", "fam", weight=1)
rk.rubric_item("k31", "fam", weight=1)
rk.rubric_item("k32", "fam", weight=1)
rk.rubric_item("k33", "fam", weight=1)
rk.rubric_item("k34", "fam", weight=1)
rk.rubric_item("k35", "fam", weight=1)
rk.rubric_item("k36", "fam", weight=1)
rk.rubric_item("k37", "fam", weight=1)
rk.rubric_item("k38", "fam", weight=1)
rk.rubric_item("k39", "fam", weight=1)
rk.rubric_item("k40", "fam", weight=1)
rk.rubric_item("k41", "fam", weight=1)
rk.rubric_item("k42", "fam", weight=1)
rk.rubric_item("k43", "fam", weight=1)
rk.rubric_item("k44", "fam", weight=1)
rk.rubric_item("k45", "fam", weight=1)
rk.rubric_item("k46", "fam", weight=1)
rk.rubric_item("k47", "fam", weight=1)
rk.rubric_item("k48", "fam", weight=1)
rk.rubric_item("k49", "cand", weight=1)
rk.rubric_item("k50", "fam", weight=1)
rk.rubric_item("k51", "fam", weight=1)
rk.rubric_item("k52", "fam", weight=1)
rk.rubric_item("k53", "fam", weight=1)
rk.rubric_item("k54", "fam", weight=1)
rk.rubric_item("k55", "fam", weight=1)
rk.rubric_item("k56", "fam", weight=1)
rk.rubric_item("k57", "fam", weight=1)
rk.rubric_item("k58", "cand", weight=1)
rk.rubric_item("k59", "fam", weight=1)
rk.rubric_item("k60", "fam", weight=1)
rk.rubric_item("k61", "cand", weight=1)
rk.rubric_item("k62", "fam", weight=1)
rk.rubric_item("k63", "fam", weight=1)
rk.rubric_item("k64", "fam", weight=1)
rk.rubric_item("k65", "cand", weight=1)
rk.rubric_item("k66", "fam", weight=1)
rk.rubric_item("k67", "fam", weight=1)
rk.rubric_item("k68", "fam", weight=1)
rk.rubric_item("k69", "fam", weight=1)
rk.rubric_item("k70", "fam", weight=1)
rk.rubric_item("k71", "fam", weight=1)
rk.rubric_item("k72", "fam", weight=1)
rk.rubric_item("k73", "fam", weight=1)
rk.rubric_item("cc", "stat", weight=1)
rk.rubric_item("pl", "place", weight=1)
rk.rubric_item("agree", "agree", weight=1)
