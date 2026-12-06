#!/usr/bin/env bash
# Verifier entry point, run as root: stage 1 of the declared two-stage judge
# (tests/judge/stages.json). It calls no judge and needs no network. The fail-closed reward
# {"reward": 0.0} is in /logs/verifier/reward.json before grading starts, and the EXIT trap leaves
# it on every path. The last step writes /logs/verifier/judge-request.json; the host judges that
# request, and tests/combine.sh folds its scores into the reward with Reward Kit's arithmetic.
#
# Order, with no step able to read the answers it grades:
#   1. /tests is made root-owned, with the reference note and the rubric readable by root alone.
#   2. The solver's note is taken as root, before any process of the sandbox identity exists:
#      the first of /logs/artifacts/app/diagnosis.md and /app/diagnosis.md that is a regular
#      file, opened without following a symbolic link; over 65,536 bytes counts as no note.
#   3. graded.py runs under a minimal environment, so no judge key reaches it, and builds and
#      tests the submission as the unprivileged sandbox identity 20002.
#   4. tests/request.py writes the judge request: the sealed pins, prompt and criteria, the taken
#      note beside the reference note, the six controls, and the tests half over test_output.py.
set -uo pipefail
umask 022

V=/logs/verifier
LOG=$V/test-sh.log
REWARD_JSON=/logs/verifier/reward.json
REWARD_DETAILS=$V/reward-details.json
REQUEST_JSON=$V/judge-request.json
FAIL_CLOSED='{"reward": 0.0}'
PUBLISHED=0
SANDBOX_UID=20002
SANDBOX_GID=20002
REWARDKIT_VERSION=0.2.4
NOTE_CAP=65536
G=/var/lib/grade
PRIV=$G/private
WORK=/work

mkdir -p "$V"
chown 0:0 "$V" 2>/dev/null
chmod 0755 "$V" 2>/dev/null
rm -f "$LOG" "$REWARD_JSON" "$REWARD_DETAILS" "$REQUEST_JSON" "$V/judge_unavailable"
: >>"$LOG"

say() { echo "$(date -u +%FT%TZ) $*" >>"$LOG"; }

# The carrier is replaced by rename, so a reward file exists at every moment once the first one
# is written.
fail_closed() {
  { printf '%s\n' "$FAIL_CLOSED" >"$REWARD_JSON.part" && mv -fT "$REWARD_JSON.part" "$REWARD_JSON"; } \
    || printf '%s\n' "$FAIL_CLOSED" >"$REWARD_JSON"
  chmod 0644 "$REWARD_JSON" 2>/dev/null
  return 0
}
fail_closed

# Ends every process of the sandbox identity: kill(-1) from that uid reaches its own processes
# and none of root's.
kill_sandbox() {
  local _attempt
  for _attempt in 1 2 3; do
    setpriv --reuid="$SANDBOX_UID" --regid="$SANDBOX_GID" --clear-groups -- \
      python3 -c 'import os, signal; os.kill(-1, signal.SIGKILL)' >/dev/null 2>&1
  done
  return 0
}
trap 'kill_sandbox; [ "$PUBLISHED" = 1 ] || fail_closed' EXIT

if [ "$(id -u)" != "0" ]; then
  say "verifier: must run as root to isolate the submission; the fail-closed zero stands"
  exit 1
fi

# The grader's own files: root-owned, and the note and the rubric out of the sandbox's reach.
chown -R 0:0 /tests 2>/dev/null
chmod -R go-w /tests 2>/dev/null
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
chmod 0644 "$V/note.json" 2>/dev/null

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
chmod 0644 "$V/report.json" "$V/ctrf.json" 2>/dev/null

# Reward Kit must be the pinned release, since the tests half is its weighted mean over
# tests/test_output.py; anything else leaves the fail-closed zero and no judge request.
if ! python3 -c "import importlib.metadata as m, sys; v = m.version('harbor-rewardkit'); sys.exit(0 if v == '$REWARDKIT_VERSION' else v)" >>"$LOG" 2>&1; then
  say "rewardkit: not the pinned $REWARDKIT_VERSION; no judge request is written"
  exit 1
fi

# 4. Write the judge request. The host answers it; this step does not.
say "request: start"
python3 -B /tests/request.py "$PRIV/diagnosis.md" "$REQUEST_JSON" >>"$LOG" 2>&1
request_rc=$?
say "request: exit $request_rc"
if [ "$request_rc" -ne 0 ]; then
  rm -f "$REQUEST_JSON"
  say "request: the judge request was not written"
  fail_closed
  exit 1
fi
chmod 0644 "$REQUEST_JSON" 2>/dev/null
fail_closed
PUBLISHED=1
say "stage 1 wrote the judge request; the host judges it"
exit 0
