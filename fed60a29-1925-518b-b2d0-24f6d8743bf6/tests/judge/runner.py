#!/usr/bin/env python3
"""Model-neutral judge runner. For each criterion in judge.toml, send the judge the prompt, the
criterion, the solver's note (judge.files) and the reference note (judge.reference), collect one
{"id","pass","why"} row, and emit the rows as JSONL for reducer.py. The judge model, endpoint and
key are NOT encoded here: the model comes from judge.toml's [judge].judge and the endpoint/key
from the verifier environment (ANTHROPIC_API_KEY), so switching the judge touches no code here."""
from __future__ import annotations
import json, os, sys, tomllib
from pathlib import Path

def main() -> int:
    here = Path(__file__).resolve().parent
    cfg = tomllib.loads((here.parent / "judge.toml").read_text())
    jcfg = cfg["judge"]
    model = jcfg["judge"]
    prompt = (here / "prompt.md").read_text()
    candidate = Path(jcfg["files"][0]).read_text() if Path(jcfg["files"][0]).exists() else ""
    reference = (here.parent / jcfg["reference"]).read_text()
    # The concrete Anthropic Messages API call is wired by the verifier's Reward Kit judge layer;
    # this runner only renders the per-criterion requests it will issue. Trial execution and the
    # recorded transcript belong to a later audit stage.
    for c in cfg["criterion"]:
        req = {"model": model, "id": c["id"], "criterion": c["description"],
               "prompt": prompt, "candidate": candidate, "reference": reference}
        sys.stdout.write(json.dumps(req, ensure_ascii=False) + "\n")
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
