"""Write the advisory review's record beside the reward, never into it.

test.sh calls this with the review's state and the reason for it. The record states the weight
the shipped reward table gives the review and, when the review answered, the scores it gave.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

LOGS = Path("/logs/verifier")
REVIEW = LOGS / "judge"


def main(argv: list[str]) -> int:
    state, reason = argv[1], argv[2]
    judged = REVIEW / "judged.json"
    record: dict[str, object] = {
        "schema": "k8sattributes-testgen-review/v1",
        "state": state,
        "reason": reason,
        "weight_in_reward": 0.0,
        "reward": json.loads((LOGS / "reward.json").read_text())["reward"],
        "judged": json.loads(judged.read_text()) if judged.is_file() else None,
    }
    (REVIEW / "record.json").write_text(json.dumps(record, indent=2, sort_keys=True) + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
