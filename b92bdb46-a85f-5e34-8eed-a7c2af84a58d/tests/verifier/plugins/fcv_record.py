"""pytest plugin loaded by the verifier with ``-p fcv_record``; it changes no test.

It records the outcome of every phase of every test (and whether pytest saw an xfail marker) to
the JSON file named by FCV_OUTCOMES, so that a test counts as passed only on an explicit pass.
It also points Python's tempfile module at FCV_TEST_TMP, so the tests' own temporary trees stay
apart from the HOME, XDG_CACHE_HOME and TMPDIR directories the verifier watches for caches.
"""

import json
import os
import tempfile

_OUT = os.environ.get("FCV_OUTCOMES")
_TEST_TMP = os.environ.get("FCV_TEST_TMP")
if _TEST_TMP:
    tempfile.tempdir = _TEST_TMP

_RESULTS: dict[str, dict] = {}


def pytest_runtest_logreport(report):
    entry = _RESULTS.setdefault(
        report.nodeid, {"setup": None, "call": None, "teardown": None, "xfail": False}
    )
    entry[report.when] = report.outcome
    if hasattr(report, "wasxfail"):
        entry["xfail"] = True


def pytest_sessionfinish(session, exitstatus):
    if _OUT:
        with open(_OUT, "w", encoding="utf-8") as handle:
            json.dump(_RESULTS, handle, sort_keys=True)
