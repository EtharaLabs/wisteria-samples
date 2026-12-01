#!/usr/bin/env python3
"""Stage 1. Write the judge request. No network and no judge call.

The request copies the sealed pins, the sealed prompt, and the sealed criterion
wording. The delimited output the host judges contains the solver note and the
reference note read from /tests/reference/diagnosis.md, the same file the judged
channel reads today. The compiled score is the deterministic half.
"""

from __future__ import annotations

import json
import sys
import tomllib
from pathlib import Path

REFERENCE = Path("/tests/reference/diagnosis.md")
STAGES = Path("/tests/judge/stages.json")
PROMPT = Path("/tests/judge/prompt.md")
RUBRIC = Path("/tests/judge.toml")
GATE = Path("/tests/.gate/judge.toml")
CONTROLS = (
    ("control-1", "pass"),
    ("control-2", "pass"),
    ("control-3", "pass"),
    ("control-4", "fail"),
    ("control-5", "fail"),
    ("control-6", "fail"),
)
RELATIONS = (
    "discriminator-mirror",
    "discriminator-source",
    "discriminator-pending",
    "all-passtopass",
    "exactly-once-both-topologies",
    "constraint-flow_control",
    "constraint-not_recreated",
    "constraint-duplicate_refused",
    "constraint-stored_unchanged",
    "discriminator-inflight",
)

_SHORT = {"\b": "\\b", "\t": "\\t", "\n": "\\n", "\f": "\\f", "\r": "\\r", '"': '\\"', "\\": "\\\\"}


def _string(value: str) -> str:
    out = ['"']
    for character in value:
        escaped = _SHORT.get(character)
        if escaped is not None:
            out.append(escaped)
        elif ord(character) <= 0x1F:
            out.append(f"\\u{ord(character):04x}")
        else:
            out.append(character)
    out.append('"')
    return "".join(out)


def _float(value: float) -> str:
    if value == 0.0:
        return "0"
    rendered = repr(value)
    sign = ""
    if rendered.startswith("-"):
        sign, rendered = "-", rendered[1:]
    mantissa, separator, exponent_text = rendered.partition("e")
    exponent = int(exponent_text) if separator else 0
    whole, point, fraction = mantissa.partition(".")
    digits = whole + fraction if point else whole
    leading = len(digits) - len(digits.lstrip("0"))
    digits = digits.lstrip("0").rstrip("0")
    position = len(whole) + exponent - leading
    if 0 < position <= 20:
        if len(digits) <= position:
            return sign + digits + ("0" * (position - len(digits)))
        return sign + digits[:position] + "." + digits[position:]
    if -6 < position <= 0:
        return sign + "0." + ("0" * -position) + digits
    power = position - 1
    head = digits[0] if len(digits) == 1 else f"{digits[0]}.{digits[1:]}"
    return f"{sign}{head}e{'+' if power >= 0 else ''}{power}"


def _render(value: object) -> str:
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, str):
        return _string(value)
    if isinstance(value, int) and not isinstance(value, bool):
        return _float(float(value))
    if isinstance(value, float):
        return _float(value)
    if isinstance(value, list):
        return "[" + ",".join(_render(item) for item in value) + "]"
    if isinstance(value, dict):
        keys = sorted(value, key=lambda key: key.encode("utf-16-be"))
        return "{" + ",".join(f"{_string(key)}:{_render(value[key])}" for key in keys) + "}"
    raise TypeError(type(value).__name__)


def _criteria(path: Path) -> list[tuple[str, str]]:
    document = tomllib.loads(path.read_text(encoding="utf-8"))
    rows = []
    for row in document.get("criterion", []):
        if isinstance(row, dict) and isinstance(row.get("id"), str):
            rows.append((row["id"], str(row.get("description", ""))))
    return rows


def _compiled() -> float:
    import test_output

    gate = test_output.gate_holds()
    held = [bool(test_output.relation_holds(name) and gate) for name in RELATIONS]
    return sum(held) / len(held)


def main(argv: list[str]) -> int:
    note_path, out_path = Path(argv[1]), Path(argv[2])
    stages = json.loads(STAGES.read_text(encoding="utf-8"))
    reference = REFERENCE.read_text(encoding="utf-8")
    solver = note_path.read_text(encoding="utf-8") if note_path.is_file() else ""
    output = f"SOLVER NOTE:\n{solver}\nREFERENCE NOTE:\n{reference}"
    fail = "No cause is identified."
    controls = [
        {
            "caseId": case,
            "output": reference if label == "pass" else fail,
            "referenceLabel": label,
        }
        for case, label in CONTROLS
    ]
    items = [
        {"controls": controls, "criterion": text, "id": name}
        for name, text in (*_criteria(RUBRIC), *_criteria(GATE))
    ]
    pins = {
        "model": stages["model"],
        "passLabel": stages["passLabel"],
        "provider": stages["provider"],
        "seed": stages["seed"],
        "temperature": stages["temperature"],
        "trials": stages["trials"],
    }
    body = {
        **pins,
        "compiled": {"test_output": _compiled()},
        "items": items,
        "output": output,
        "prompt": PROMPT.read_text(encoding="utf-8"),
        "schemaVersion": "trinity.judge-request/v1",
    }
    out_path.write_bytes(_render(body).encode() + b"\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
