#!/usr/bin/env bash
# Verifier entry point, run as root. It writes no reward bytes of its own: Reward Kit writes
# /logs/verifier/reward.json, and this script only removes an attempt whose judgment is not
# clean. A run that reaches no reward leaves no reward file, which the runner records as a
# verifier failure and reruns, never as a zero.
#
# Order, with no step able to read the answers it grades:
#   1. /tests is made root-owned, with the reference note and the rubric readable by root alone.
#   2. The solver's note is taken as root, before any process of the sandbox identity exists:
#      the first of /logs/artifacts/app/diagnosis.md and /app/diagnosis.md that is a regular
#      file, opened without following a symbolic link; over 65,536 bytes counts as no note.
#   3. graded.py runs under a minimal environment, so no judge key reaches it, and builds and
#      tests the submission as the unprivileged sandbox identity 20002.
#   4. The note is placed at /app/diagnosis.md for the judge once no sandbox process is left.
#   5. Reward Kit scores the run: with ANTHROPIC_API_KEY the rubric's own judge, with
#      OPENAI_API_KEY alone an OpenAI judge, and with neither the tests half at full scale
#      through tests/.nokey/reward.toml.
set -uo pipefail
umask 022

V=/logs/verifier
LOG=$V/test-sh.log
REWARD_JSON=/logs/verifier/reward.json
REWARD_DETAILS=$V/reward-details.json
SANDBOX_UID=20002
SANDBOX_GID=20002
OPENAI_JUDGE=openai/gpt-6-astra
REWARDKIT_VERSION=0.2.4
NOTE_CAP=65536
G=/var/lib/grade
PRIV=$G/private
WORK=/work

mkdir -p "$V"
chown 0:0 "$V" 2>/dev/null
chmod 0755 "$V" 2>/dev/null
rm -f "$LOG" "$REWARD_JSON" "$REWARD_DETAILS" "$V/judge_unavailable"
: >>"$LOG"

say() { echo "$(date -u +%FT%TZ) $*" >>"$LOG"; }

# Ends every process of the sandbox identity: kill(-1) from that uid reaches its own processes
# and none of root's.
kill_sandbox() {
  local _attempt
  for _attempt in 1 2 3; do
    setpriv --reuid="$SANDBOX_UID" --regid="$SANDBOX_GID" --clear-groups -- \
      python3 -c 'import os, signal; os.kill(-1, signal.SIGKILL)' >/dev/null 2>&1 || :
  done
}
trap kill_sandbox EXIT

if [ "$(id -u)" != "0" ]; then
  say "verifier: must run as root to isolate the submission; no reward is written"
  exit 1
fi

# The grader's own files: root-owned, and the note and the rubric out of the sandbox's reach.
chown -R 0:0 /tests 2>/dev/null || :
chmod -R go-w /tests 2>/dev/null || :
for private in /tests/reference /tests/judge.toml; do
  if [ -e "$private" ] && [ ! -L "$private" ]; then
    chmod -R go= "$private" 2>>"$LOG" || say "lock: $private is still readable by others"
  fi
done

kill_sandbox
rm -rf "$G" "$WORK"
install -d -m 0755 "$G"
install -d -m 0700 "$PRIV"
install -d -o "$SANDBOX_UID" -g "$SANDBOX_GID" -m 0755 "$WORK"

# 2. The note, taken as root before the sandbox exists.
say "note: taking the submitted note"
python3 - "$PRIV/diagnosis.md" "$V/note.json" "$NOTE_CAP" \
  /logs/artifacts/app/diagnosis.md /app/diagnosis.md >>"$LOG" 2>&1 <<'PY'
import json
import os
import stat
import sys

destination, record, cap, *sources = sys.argv[1:]
cap = int(cap)
data, taken, reason = b"", None, "no note was submitted"
for source in sources:
    try:
        handle = os.open(source, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except OSError as error:
        if os.path.lexists(source):
            reason = f"{source} is not a regular file ({type(error).__name__})"
        continue
    with os.fdopen(handle, "rb") as note:
        if not stat.S_ISREG(os.fstat(note.fileno()).st_mode):
            reason = f"{source} is not a regular file"
            continue
        try:
            data = note.read(cap + 1)
        except OSError as error:
            data, reason = b"", f"{source} is unreadable ({type(error).__name__})"
            break
    if len(data) > cap:
        data, reason = b"", f"{source} is larger than {cap} bytes"
    else:
        taken, reason = source, f"taken from {source}"
    break
with open(destination, "wb") as out:
    out.write(data)
with open(record, "w", encoding="utf-8") as out:
    json.dump({"bytes": len(data), "source": taken, "reason": reason, "cap": cap}, out)
    out.write("\n")
print(f"note: {reason} ({len(data)} bytes)")
PY
chmod 0644 "$V/note.json" 2>/dev/null || :

# 3. Grade the submission. env -i keeps every judge and model variable away from graded.py and
# from the sandbox processes it starts.
say "graded: start"
env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/root LC_ALL=C.UTF-8 PYTHONDONTWRITEBYTECODE=1 \
  python3 /opt/verifier/graded.py grade \
  --report "$V/report.json" --ctrf "$V/ctrf.json" \
  --work "$WORK" --sandbox "$SANDBOX_UID:$SANDBOX_GID" \
  </dev/null >>"$LOG" 2>&1
say "graded: exit $?"
kill_sandbox
chmod 0644 "$V/report.json" "$V/ctrf.json" 2>/dev/null || :

# 4. Place the note where the judge reads it, with no sandbox process left to change it.
rm -rf /app/diagnosis.md
install -d -m 0755 /app
install -m 0644 "$PRIV/diagnosis.md" /app/diagnosis.md
say "note: placed at /app/diagnosis.md"

# Reward Kit must be the pinned release; anything else leaves no reward.
if ! python3 -c "import importlib.metadata as m, sys; v = m.version('harbor-rewardkit'); sys.exit(0 if v == '$REWARDKIT_VERSION' else v)" >>"$LOG" 2>&1; then
  say "rewardkit: not the pinned $REWARDKIT_VERSION; no reward is written"
  exit 1
fi

# Exit 0 when reward-details.json holds a complete, clean judgment: at least one judged
# component, listing exactly the criterion ids the rubric declares, with no errored row and no
# errored guard. Reward Kit records a judge call that timed out as an errored zero.
judged_cleanly() {
  python3 - "$1" /tests/judge.toml <<'PY'
import json
import sys
import tomllib

with open(sys.argv[2], "rb") as rubric:
    want = sorted(str(item["id"]) for item in tomllib.load(rubric)["criterion"])
seen = []


def walk(node):
    if isinstance(node, dict):
        if node.get("kind") in ("llm", "agent", "jev"):
            rows = node.get("criteria")
            if not rows or any(row.get("error") for row in rows):
                raise SystemExit(1)
            if sorted(str(row.get("id")) for row in rows) != want:
                raise SystemExit(1)
            if (node.get("guard") or {}).get("error"):
                raise SystemExit(1)
            seen.append(node)
        for value in node.values():
            walk(value)
    elif isinstance(node, list):
        for value in node:
            walk(value)


try:
    with open(sys.argv[1], encoding="utf-8") as details:
        walk(json.load(details))
except (OSError, ValueError):
    raise SystemExit(1) from None
sys.exit(0 if seen and want else 1)
PY
}

if [ -n "${ANTHROPIC_API_KEY:-}" ]; then
  judge=anthropic
  export REWARDKIT_JUDGE=''
elif [ -n "${OPENAI_API_KEY:-}" ]; then
  judge=openai
  export REWARDKIT_JUDGE="$OPENAI_JUDGE"
else
  judge=none
fi
say "judge: $judge"

if [ "$judge" = none ]; then
  # 5a. No judge: the tests half at full scale, scored by Reward Kit over the shipped static
  # scoring file beside a copy of the one criteria file.
  reason="no judge key is set (ANTHROPIC_API_KEY and OPENAI_API_KEY are both empty); the reward is the tests half at full scale"
  stage=$PRIV/nokey
  rm -rf "$stage"
  if ! { install -d -m 0700 "$stage" \
      && install -m 0600 /tests/test_output.py "$stage/test_output.py" \
      && install -m 0600 /tests/.nokey/reward.toml "$stage/reward.toml"; }; then
    say "nokey: could not stage the scoring file; no reward is written"
    exit 1
  fi
  REWARDKIT_JUDGE='' python3 -m rewardkit "$stage" --workspace /app --output "$REWARD_JSON" \
    >>"$LOG" 2>&1
  if [ ! -s "$REWARD_JSON" ]; then
    rm -f "$REWARD_JSON" "$REWARD_DETAILS"
    say "nokey: Reward Kit wrote no reward"
    exit 1
  fi
  printf '%s\n' "$reason" >"$V/judge_unavailable"
  chmod 0644 "$V/judge_unavailable" "$REWARD_JSON" "$REWARD_DETAILS" 2>/dev/null || :
  say "reward: written by Reward Kit without a judge"
  exit 0
fi

# 5b. Judged run, at most three attempts. Reward Kit writes the reward itself; an attempt whose
# judgment is not clean is removed, and when none is clean no reward file is left at all.
failures=""
for attempt in 1 2 3; do
  rm -f "$REWARD_JSON" "$REWARD_DETAILS"
  python3 -m rewardkit /tests --workspace /app --output "$REWARD_JSON" >>"$LOG" 2>&1
  if [ -s "$REWARD_JSON" ] && judged_cleanly "$REWARD_DETAILS" >>"$LOG" 2>&1; then
    chmod 0644 "$REWARD_JSON" "$REWARD_DETAILS" 2>/dev/null || :
    say "reward: written by Reward Kit on attempt $attempt ($judge judge)"
    exit 0
  fi
  if [ -s "$REWARD_JSON" ]; then
    why="attempt $attempt scored without a complete judgment (an errored or missing criterion or guard)"
  else
    why="attempt $attempt wrote no reward (the $judge judge was unreachable or its reply could not be read)"
  fi
  say "rewardkit: $why"
  failures="${failures:+$failures; }$why"
  rm -f "$REWARD_JSON" "$REWARD_DETAILS"
  [ "$attempt" -lt 3 ] && sleep $((attempt * 60))
done

printf '%s\n' "the $judge judge key is set but no attempt gave a complete judgment ($failures); no reward is written" >"$V/judge_unavailable"
chmod 0644 "$V/judge_unavailable" 2>/dev/null || :
say "judge: no clean judgment in three attempts; no reward is written"
exit 1
