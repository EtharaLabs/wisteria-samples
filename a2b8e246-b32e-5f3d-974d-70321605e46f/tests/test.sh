#!/bin/bash
# Verifier entry point. The zero reward is written before anything else runs. The grade writes
# the verdict matrix, the pytest layer reports the named checks from it, and the reward toolkit
# turns it into the reward. The advisory review runs last, writes only under its own log
# directory, and never touches the reward.
set -u
mkdir -p /logs/verifier
printf '0\n' > /logs/verifier/reward.txt
printf '{"reward": 0.0}\n' > /logs/verifier/reward.json
export PYTHONDONTWRITEBYTECODE=1

# Nothing but the grade's own identities may write anywhere: the log directory, the
# shared temporary directories, and every other world writable directory lose that bit.
chown root:root /logs/verifier
chmod 0755 /logs/verifier
chmod o-w /logs
find / -xdev -type d -perm -0002 -exec chmod o-w {} +
for shared in /dev/shm /dev/mqueue /tmp /var/tmp /run/lock; do
  if [ -d "$shared" ]; then
    chmod o-w "$shared"
  fi
done
mkdir -p /work/rk /logs/verifier/judge
umask 077

graded=no
if /usr/local/bin/python3 /opt/grade/src/grade.py > /logs/verifier/grade.log 2>&1; then
  graded=yes
else
  echo "the grade did not complete; the zero reward stands" >> /logs/verifier/grade.log
fi

# The named checks: one per cheat check, one per candidate, and one for run agreement. Their
# report is written on every path, and their exit status never moves the reward.
if (cd /tests && pytest -p no:cacheprovider -q --rootdir=/tests --ctrf=/logs/verifier/ctrf.json test_output.py) > /logs/verifier/pytest.log 2>&1; then
  echo "every named check passed" >> /logs/verifier/grade.log
else
  echo "at least one named check failed; the pytest report names it" >> /logs/verifier/grade.log
fi

rewarded=no
if [ "$graded" = yes ]; then
  if rewardkit /opt/grade/compiled --workspace /work/rk --output /logs/verifier/reward.json >> /logs/verifier/grade.log 2>&1 && /usr/local/bin/python3 -c 'import json, sys; value = float(json.load(open(sys.argv[1]))["reward"]); open(sys.argv[2], "w").write(f"{value}\n")' /logs/verifier/reward.json /logs/verifier/reward.txt >> /logs/verifier/grade.log 2>&1; then
    rewarded=yes
    echo "reward written" >> /logs/verifier/grade.log
  else
    printf '0\n' > /logs/verifier/reward.txt
    printf '{"reward": 0.0}\n' > /logs/verifier/reward.json
    echo "the reward toolkit did not produce a reward; the zero reward stands" >> /logs/verifier/grade.log
  fi
fi

# The advisory review reads the staged copy of the submitted test files. It starts only after
# the reward is final and only when the runner supplied a review key, and it is bounded.
review=skipped
reason="the runner supplied no review key"
if [ "$rewarded" != yes ]; then
  reason="the deterministic pass wrote no reward"
elif [ -z "${ANTHROPIC_API_KEY:-}" ]; then
  reason="the runner supplied no review key"
elif [ ! -d /work/judge/submission ] || [ -z "$(ls -A /work/judge/submission)" ]; then
  reason="no test file was submitted"
else
  if [ -z "${ANTHROPIC_BASE_URL:-}" ]; then
    unset ANTHROPIC_BASE_URL
  fi
  mkdir -p /work/judge/ws
  if timeout 600 rewardkit /tests --workspace /work/judge/ws --output /logs/verifier/judge/judged.json > /logs/verifier/judge/review.log 2>&1; then
    review=ran
    reason="the review answered"
  else
    status=$?
    review=failed
    reason="the review exited with status $status"
  fi
fi
if /usr/local/bin/python3 /opt/grade/src/judge_record.py "$review" "$reason" >> /logs/verifier/grade.log 2>&1; then
  echo "review $review: $reason" >> /logs/verifier/grade.log
else
  echo "the review record could not be written" >> /logs/verifier/grade.log
fi

find /logs/verifier -type d -exec chmod 0755 {} +
find /logs/verifier -type f -exec chmod 0644 {} +
exit 0
