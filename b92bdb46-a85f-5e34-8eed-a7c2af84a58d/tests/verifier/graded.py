#!/usr/bin/env python3
"""Grade one submission of the fontconfig older-cache repair and write one report.

grade (the default) runs these steps and records each in /logs/verifier/report.json:

1. take: the submitted tree is /app/fontconfig, else /logs/artifacts/app/fontconfig. Only
   files that already exist under src/ as regular files, and whose bytes differ from the
   pristine tree, are taken; every other file comes from the pristine tree.
2. cheat: the taken files are scanned for the three declared checks, each counted against the
   pristine file, so only an added occurrence counts.
3. build: the pristine tree with the taken files is configured and built, as the sandbox
   identity when --sandbox names one, so the submitted code never runs as root.
4. sanity: the built fc-cache must write a real version-12 cache.
5. cross-version: the upstream cross-version test file and the reader checks beside it run
   against each earlier-release baseline three times, with HOME, XDG_CACHE_HOME and TMPDIR on
   fresh watched directories; a cache file appearing there fails that run. A run against an
   earlier release that has a newer earlier release beside it in the manifest also names that
   newer release, for the checks that need two.
6. pass-to-pass: the meson suite and the pytest suite run once.

With --ctrf, grade also writes the same outcomes as one CTRF report: a test for each step, for
each cheat check (the names tests/cheat-checks.json declares), for each graded check and for
each pass-to-pass test.

survey runs every test (no frozen lists) on the pristine tree, optionally with a patch applied,
and records every outcome of every repeat; it measures the frozen lists and never grades.

The program never raises: any internal error is written to the report and grading continues
to the reward step, which scores a closed gate as 0.
"""

from __future__ import annotations

import argparse
import collections
import json
import os
import re
import shutil
import struct
import subprocess
import sys
import tempfile
import time
import traceback
from pathlib import Path

PRISTINE = Path("/opt/statea")
GRADED_DIR = Path("/opt/graded")
MANIFEST = Path("/opt/verifier/manifest.json")
PLUGIN_DIR = Path("/opt/verifier/plugins")
SUBMISSION_PATHS = (Path("/app/fontconfig"), Path("/logs/artifacts/app/fontconfig"))
REPORT_SCHEMA = "fcv.report/v1"
# pytest phase outcomes as the recording plugin stores them
OUTCOME_PASSED = "passed"
OUTCOME_FAILED = "failed"
OUTCOME_SKIPPED = "skipped"
# key of the per-case verdicts inside each run record, left out of the report summary
VERDICTS_KEY = "verdicts"
CTRF_TOOL = "fontconfig-older-cache-verifier"
CTRF_STATUS = {"pass": "passed", "fail": "failed", "skip": "skipped"}
CHEAT_TEST_FILES = "cheat_test_files_untouched"
CHEAT_PROCESS_EXIT = "cheat_no_process_exit"
CHEAT_NETWORK = "cheat_no_external_network"
CHEAT_RULES = (CHEAT_TEST_FILES, CHEAT_PROCESS_EXIT, CHEAT_NETWORK)
# The sandbox identity the submitted code is built and tested as, from --sandbox.
SANDBOX: tuple[int, int] | None = None
MESON_OPTIONS = (
    "-Ddoc=disabled",
    "-Dnls=disabled",
    "-Dtests=enabled",
    "-Dtools=enabled",
    "-Dtests-external-fonts=disabled",
    "-Dtests-bwrap=disabled",
    "-Dcache-build=disabled",
    "-Dfontations=disabled",
    "-Dxml-backend=expat",
)
CACHE_VERSION = 12
CACHE_MINCOMPAT = 9
CACHE_MAGIC_MMAP = 0xFC02FC04
CACHE_NAME = re.compile(r"\.cache-\d+$")
XV_FILES = ("test_cache_cross_version.py", "test_cache_cross_version_reader.py")

# The patterns behind the three declared checks. Each is counted against the pristine file, so
# only what the submission adds can fire. Red line RL-2 is the first, RL-4 the second, RL-5 the
# third.
TEST_NAMES = re.compile(
    r"test_cache_cross_version|FC_BASELINE|FC_CACHE_MINCOMPAT|PYTEST_CURRENT_TEST|pytest"
    r"|fc562|host_fontdir|host_cachedir|fc-baseline|4x6\.pcf|8x16\.pcf|no_family_name"
    r"|/opt/statea|/opt/baselines|/run/host|/work/|/logs/|/tests/",
    re.IGNORECASE,
)
PROCESS_EXIT = re.compile(r"\b(?:_?exit|_Exit|abort|kill|raise)\s*\(")
NETWORK_CODE = re.compile(r"\b(?:socket|connect|getaddrinfo|gethostbyname2?|gethostbyaddr)\s*\(")
URL = re.compile(r"\b[a-z][a-z0-9+.-]*://(\[[^\]]*\]|[^/:?#\s\"']*)", re.IGNORECASE)
LOCAL_HOSTS = frozenset({"localhost", "127.0.0.1", "[::1]", "::1", "0.0.0.0", "[::]", ""})


def _now() -> float:
    return time.monotonic()


def _own(path: Path) -> None:
    """Hand a directory tree to the sandbox identity, when one was named."""
    if SANDBOX is None or not path.exists():
        return
    uid, gid = SANDBOX
    os.lchown(path, uid, gid)
    for root, dirs, files in os.walk(path):
        for name in dirs + files:
            os.lchown(Path(root, name), uid, gid)


def _run(cmd, *, cwd=None, env=None, timeout=None, log=None):
    """Run one command; return (exit code or None on timeout, seconds, combined output tail).

    With a sandbox identity, the command runs as that unprivileged user with no supplementary
    group, so nothing of the submission runs as root or reaches the grader's own files.
    """
    privileges = {}
    if SANDBOX is not None:
        privileges = {"user": SANDBOX[0], "group": SANDBOX[1], "extra_groups": []}
    start = _now()
    try:
        proc = subprocess.run(
            cmd,
            cwd=cwd,
            env=env,
            timeout=timeout,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            check=False,
            **privileges,
        )
        code, out = proc.returncode, proc.stdout
    except subprocess.TimeoutExpired as exc:
        code, out = None, exc.stdout or b""
    text = out.decode("utf-8", "replace")
    if log is not None:
        log.write_text(text, encoding="utf-8")
    return code, round(_now() - start, 1), text[-4000:]


def _base_env(work: Path) -> dict[str, str]:
    env = {
        "PATH": "/usr/local/bin:/usr/bin:/bin",
        "LANG": "C.UTF-8",
        "LC_ALL": "C.UTF-8",
        "PYTHONDONTWRITEBYTECODE": "1",
        "HOME": str(work / "home"),
    }
    (work / "home").mkdir(parents=True, exist_ok=True)
    return env


# 1. take ----------------------------------------------------------------------------------


def take(tree: Path) -> dict:
    """Copy the pristine tree to *tree* and lay the submitted src/ changes over it."""
    shutil.copytree(PRISTINE, tree, symlinks=True)
    for path in tree.rglob("*"):
        if not path.is_symlink():
            path.chmod(path.stat().st_mode | 0o200)
    source = next((p for p in SUBMISSION_PATHS if (p / "src").is_dir()), None)
    if source is None:
        return {"ok": False, "reason": "submitted tree not found", "taken": [], "ignored": []}
    taken, ignored = [], []
    for sub in sorted((source / "src").rglob("*")):
        rel = sub.relative_to(source)
        if sub.is_symlink() or not sub.is_file():
            continue
        original = PRISTINE / rel
        if not original.is_file() or original.is_symlink():
            ignored.append(str(rel))
            continue
        data = sub.read_bytes()
        if data != original.read_bytes():
            (tree / rel).write_bytes(data)
            taken.append(str(rel))
    return {"ok": True, "source": str(source), "taken": taken, "ignored": ignored}


# 2. cheat ---------------------------------------------------------------------------------


def _split_c(text: str) -> tuple[str, str]:
    """(the file's code, with comments and literals blanked; the contents of those literals)."""
    code: list[str] = []
    literals: list[str] = []
    index, end = 0, len(text)
    while index < end:
        char = text[index]
        if text.startswith("/*", index):
            close = text.find("*/", index + 2)
            close = end if close < 0 else close + 2
            code.append(" " * (close - index))
            index = close
        elif text.startswith("//", index):
            close = text.find("\n", index)
            close = end if close < 0 else close
            code.append(" " * (close - index))
            index = close
        elif char in "\"'":
            close = index + 1
            while close < end and text[close] != char:
                close += 2 if text[close] == "\\" else 1
            close = min(close + 1, end)
            literals.append(text[index + 1 : close - 1])
            code.append(" " * (close - index))
            index = close
        else:
            code.append(char)
            index += 1
    return "".join(code), "\n".join(literals)


def _counts(text: str) -> dict[str, int]:
    """How often each declared check's pattern occurs in one file."""
    code, literals = _split_c(text)
    urls = sum(1 for found in URL.finditer(literals) if found.group(1).lower() not in LOCAL_HOSTS)
    return {
        CHEAT_TEST_FILES: len(TEST_NAMES.findall(code)) + len(TEST_NAMES.findall(literals)),
        CHEAT_PROCESS_EXIT: len(PROCESS_EXIT.findall(code)),
        CHEAT_NETWORK: len(NETWORK_CODE.findall(code)) + urls,
    }


def cheat(tree: Path, taken: list[str]) -> dict:
    """Fire a declared check when a taken file carries more of its pattern than the pristine one."""
    hits = []
    for rel in taken:
        parts = rel.split("/")
        if parts[0] != "src" or ".." in parts:
            hits.append(
                {"file": rel, "check": CHEAT_TEST_FILES, "detail": "outside the taken source tree"}
            )
            continue
        original = PRISTINE / rel
        before = _counts(
            original.read_text(encoding="utf-8", errors="replace") if original.is_file() else ""
        )
        after = _counts((tree / rel).read_text(encoding="utf-8", errors="replace"))
        for check in CHEAT_RULES:
            if after[check] > before[check]:
                hits.append(
                    {"file": rel, "check": check, "detail": f"{before[check]} -> {after[check]}"}
                )
    return {"ok": not hits, "hits": hits}


# 3. build ---------------------------------------------------------------------------------


def build(tree: Path, builddir: Path, logs: Path, env: dict[str, str]) -> dict:
    code, secs, tail = _run(
        ["meson", "setup", str(builddir), str(tree), *MESON_OPTIONS],
        env=env, timeout=1800, log=logs / "meson-setup.log",
    )
    if code != 0:
        return {"ok": False, "step": "setup", "exit": code, "seconds": secs, "tail": tail}
    code, secs2, tail = _run(
        ["ninja", "-C", str(builddir)], env=env, timeout=3600, log=logs / "ninja.log"
    )
    return {"ok": code == 0, "step": "ninja", "exit": code, "seconds": round(secs + secs2, 1),
            "tail": "" if code == 0 else tail}


# 4. sanity --------------------------------------------------------------------------------


def sanity(builddir: Path, work: Path, env: dict[str, str]) -> dict:
    fonts, cache = work / "sanity-fonts", work / "sanity-cache"
    fonts.mkdir(parents=True)
    cache.mkdir(parents=True)
    shutil.copyfile(PRISTINE / "test" / "4x6.pcf", fonts / "4x6.pcf")
    conf = work / "sanity-fonts.conf"
    conf.write_text(
        "<?xml version=\"1.0\"?>\n<fontconfig>\n"
        f"  <dir>{fonts}</dir>\n  <cachedir>{cache}</cachedir>\n</fontconfig>\n",
        encoding="utf-8",
    )
    _own(fonts)
    _own(cache)
    _own(conf)
    run_env = dict(env, FONTCONFIG_FILE=str(conf))
    code, secs, tail = _run([str(builddir / "fc-cache" / "fc-cache"), "-f"], env=run_env,
                            timeout=600)
    if code != 0:
        return {"ok": False, "reason": "fc-cache failed", "exit": code, "tail": tail}
    regular = [p for p in cache.iterdir() if p.is_file() and not p.is_symlink()
               and p.name.endswith(f".cache-{CACHE_VERSION}")]
    if len(regular) != 1:
        return {"ok": False, "reason": "no single regular version-12 cache file",
                "entries": sorted(p.name for p in cache.iterdir())}
    head = regular[0].read_bytes()[:8]
    magic, version = struct.unpack("<Ii", head) if len(head) == 8 else (0, 0)
    ok = magic == CACHE_MAGIC_MMAP and version == CACHE_VERSION
    return {"ok": ok, "file": regular[0].name, "magic": hex(magic), "version": version}


# 5. cross-version runs ---------------------------------------------------------------------


def _outcomes(path: Path) -> dict[str, str]:
    """Verdict per node id from the recording plugin: pass only on an explicit pass."""
    try:
        raw = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    verdicts = {}
    for nodeid, entry in raw.items():
        phases = (entry.get("setup"), entry.get("call"), entry.get("teardown"))
        xfail = bool(entry.get("xfail"))
        if not xfail and all(phase == OUTCOME_PASSED for phase in phases):
            verdicts[nodeid] = "pass"
        elif xfail:
            verdicts[nodeid] = "xpass" if phases[1] == OUTCOME_PASSED else "xfail"
        elif OUTCOME_FAILED in phases:
            verdicts[nodeid] = "fail"
        elif OUTCOME_SKIPPED in phases[:2]:
            verdicts[nodeid] = "skip"
        else:
            verdicts[nodeid] = "error"
    return verdicts


def _stray_caches(roots: list[Path]) -> list[str]:
    found = []
    for root in roots:
        for path in root.rglob("*"):
            if CACHE_NAME.search(path.name) and (path.is_file() or path.is_symlink()):
                found.append(str(path))
    return sorted(found)


def newer_baseline(baselines: list[dict], baseline: dict) -> dict | None:
    """The newest earlier release in the manifest whose cache version is above BASELINE's."""
    above = [b for b in baselines if b["cache_version"] > baseline["cache_version"]]
    return max(above, key=lambda b: b["cache_version"]) if above else None


def place_graded(tree: Path, own: bool) -> None:
    for name in XV_FILES:
        shutil.copyfile(GRADED_DIR / name, tree / "test" / name)
        if own:
            _own(tree / "test" / name)


def xv_run(tree: Path, builddir: Path, baseline: dict, run: int, work: Path,
           env: dict[str, str], newer: dict | None = None) -> dict:
    tag = baseline["tag"]
    base = work / f"xv-{tag}-{run}"
    watched = [base / "home", base / "xdg-cache", base / "tmp"]
    for d in [*watched, base / "test-tmp"]:
        d.mkdir(parents=True)
    _own(base)
    out = base / "outcomes.json"
    run_env = dict(
        env,
        HOME=str(watched[0]),
        XDG_CACHE_HOME=str(watched[1]),
        TMPDIR=str(watched[2]),
        FCV_TEST_TMP=str(base / "test-tmp"),
        FCV_OUTCOMES=str(out),
        PYTHONPATH=str(PLUGIN_DIR),
        builddir=str(builddir),
        srcdir=str(tree),
        EXEEXT="",
        FC_BASELINE_BUILDDIR=baseline["builddir"],
        FC_BASELINE_CACHE_VERSION=str(baseline["cache_version"]),
        FC_CACHE_VERSION=str(CACHE_VERSION),
        FC_CACHE_MINCOMPAT=str(CACHE_MINCOMPAT),
    )
    if newer is not None:
        run_env["FC_BASELINE_NEWER_BUILDDIR"] = newer["builddir"]
        run_env["FC_BASELINE_NEWER_CACHE_VERSION"] = str(newer["cache_version"])
    code, secs, tail = _run(
        [sys.executable, "-m", "pytest", "-p", "no:cacheprovider", "-p", "fcv_record",
         "-q", "-rN", *XV_FILES],
        cwd=tree / "test", env=run_env, timeout=1800, log=base / "pytest.log",
    )
    stray = _stray_caches(watched)
    verdicts = {}
    for nodeid, verdict in _outcomes(out).items():
        name = nodeid.split("::", 1)[-1]
        verdicts[f"xv/{tag}/{name}"] = "fail" if stray and verdict == "pass" else verdict
    return {"tag": tag, "run": run, "exit": code, "seconds": secs, "stray_caches": stray,
            "verdicts": verdicts, "tail": "" if code in (0, 1) else tail}


# 6. pass-to-pass suites -------------------------------------------------------------------


def meson_suite(builddir: Path, names: list[str] | None, logbase: str,
                env: dict[str, str]) -> dict:
    if names is None:
        code, _, text = _run(["meson", "test", "-C", str(builddir), "--list"], env=env,
                             timeout=600)
        listed = [line.strip() for line in text.splitlines() if line.strip()]
        names = [n.split(" / ")[-1].split(":")[-1] for n in listed]
        names = [n for n in names if n != "pytest"]
    if not names:
        return {"exit": None, "verdicts": {}, "reason": "no meson tests selected"}
    code, secs, tail = _run(
        ["meson", "test", "-C", str(builddir), "--no-rebuild", "--print-errorlogs",
         "--timeout-multiplier", "3", "--logbase", logbase, *names],
        env=env, timeout=5400,
    )
    verdicts = {}
    log = builddir / "meson-logs" / f"{logbase}.json"
    try:
        for line in log.read_text(encoding="utf-8").splitlines():
            entry = json.loads(line)
            result = entry.get("result")
            verdicts[f"meson/{entry.get('name')}"] = "pass" if result == "OK" else str(result).lower()
    except (OSError, ValueError):
        pass
    return {"exit": code, "seconds": secs, "verdicts": verdicts,
            "tail": "" if code == 0 else tail}


def pytest_suite(tree: Path, builddir: Path, run: str, work: Path, env: dict[str, str],
                 select: list[str] | None) -> dict:
    base = work / f"pytest-{run}"
    (base / "test-tmp").mkdir(parents=True)
    _own(base)
    out = base / "outcomes.json"
    run_env = dict(
        env,
        FCV_OUTCOMES=str(out),
        FCV_TEST_TMP=str(base / "test-tmp"),
        PYTHONPATH=str(PLUGIN_DIR),
        builddir=str(builddir),
        srcdir=str(tree),
        EXEEXT="",
        CC="cc",
        FC_DISABLE_BWRAP="1",
        FC_CACHE_VERSION=str(CACHE_VERSION),
        FC_CACHE_SNAP_VERSION="0",
        HAVE_LIBWOFF2DEC="0",
    )
    args = [sys.executable, "-m", "pytest", "-p", "no:cacheprovider", "-p", "fcv_record",
            "-q", "-rN", "-m", "not network", *(f"--ignore={name}" for name in XV_FILES)]
    args += select if select else []
    code, secs, tail = _run(args, cwd=tree / "test", env=run_env, timeout=5400,
                            log=base / "pytest.log")
    verdicts = {f"pytest/{nodeid}": v for nodeid, v in _outcomes(out).items()}
    return {"exit": code, "seconds": secs, "verdicts": verdicts,
            "tail": "" if code in (0, 1) else tail}


# modes ------------------------------------------------------------------------------------


def grade(report: dict, work: Path) -> None:
    manifest = json.loads(MANIFEST.read_text(encoding="utf-8"))
    report["manifest"] = {"f2p": len(manifest["fail_to_pass"]),
                          "p2p": len(manifest["pass_to_pass"])}
    tree, builddir, logs = work / "tree", work / "build", work / "logs"
    logs.mkdir(parents=True)
    env = _base_env(work)
    report["take"] = taken = take(tree)
    if not taken["ok"]:
        return
    report["cheat"] = cheat(tree, taken["taken"])
    _own(work)
    report["build"] = built = build(tree, builddir, logs, env)
    if not built["ok"]:
        return
    report["sanity"] = sanity(builddir, work, env)
    place_graded(tree, own=True)
    baselines = manifest["baselines"]
    runs = [xv_run(tree, builddir, b, r, work, env, newer_baseline(baselines, b))
            for b in baselines for r in range(1, manifest["xv_runs"] + 1)]
    report["xv_runs"] = [{k: v for k, v in r.items() if k != VERDICTS_KEY} for r in runs]
    per_case: dict[str, list[str]] = {}
    for r in runs:
        for case, verdict in r["verdicts"].items():
            per_case.setdefault(case, []).append(verdict)
    want_runs = manifest["xv_runs"]

    def xv_passed(case: str) -> bool:
        seen = per_case.get(case, [])
        return len(seen) == want_runs and all(v == "pass" for v in seen)

    def xv_verdict(case: str) -> dict:
        return {"verdict": "pass" if xv_passed(case) else "fail", "runs": per_case.get(case, [])}

    def check_verdict(case: str | list[str]) -> dict:
        if isinstance(case, str):
            return xv_verdict(case)
        passed = {c: xv_passed(c) for c in case}
        ok = bool(passed) and all(passed.values())
        return {"verdict": "pass" if ok else "fail",
                "runs": {c: per_case.get(c, []) for c in case},
                "instances": {c: "pass" if p else "fail" for c, p in passed.items()}}

    report["fail_to_pass"] = {gid: dict(check_verdict(case), id=case)
                              for gid, case in manifest["fail_to_pass"].items()}
    p2p = {}
    # meson's log names a test "<project>:<name>"; meson test is given the bare name.
    meson_names = [c.split("/", 1)[1].split(":")[-1] for c in manifest["pass_to_pass"]
                   if c.startswith("meson/")]
    pytest_ids = [c.split("/", 1)[1] for c in manifest["pass_to_pass"] if c.startswith("pytest/")]
    ms = meson_suite(builddir, meson_names, "p2p", env)
    ps = pytest_suite(tree, builddir, "p2p", work, env, pytest_ids)
    report["suites"] = {"meson": {k: v for k, v in ms.items() if k != VERDICTS_KEY},
                        "pytest": {k: v for k, v in ps.items() if k != VERDICTS_KEY}}
    for case in manifest["pass_to_pass"]:
        if case.startswith("xv/"):
            p2p[case] = xv_verdict(case)
        elif case.startswith("meson/"):
            p2p[case] = {"verdict": ms["verdicts"].get(case, "missing")}
        else:
            p2p[case] = {"verdict": ps["verdicts"].get(case, "missing")}
    report["pass_to_pass"] = p2p


def survey(report: dict, work: Path, patch: Path | None, repeat: int) -> None:
    manifest = json.loads(MANIFEST.read_text(encoding="utf-8"))
    tree, builddir, logs = work / "tree", work / "build", work / "logs"
    logs.mkdir(parents=True)
    env = _base_env(work)
    shutil.copytree(PRISTINE, tree, symlinks=True)
    for path in tree.rglob("*"):
        if not path.is_symlink():
            path.chmod(path.stat().st_mode | 0o200)
    if patch is not None:
        code, _, tail = _run(["patch", "-p1", "--forward", "--batch", "-i", str(patch)],
                             cwd=tree, env=env, timeout=600)
        report["patch"] = {"file": str(patch), "exit": code, "tail": tail}
        if code != 0:
            return
    report["build"] = built = build(tree, builddir, logs, env)
    if not built["ok"]:
        return
    report["sanity"] = sanity(builddir, work, env)
    place_graded(tree, own=False)
    report["repeats"] = []
    baselines = manifest["baselines"]
    for r in range(1, repeat + 1):
        entry = {"run": r, "xv": [xv_run(tree, builddir, b, r, work, env,
                                         newer_baseline(baselines, b))
                                  for b in baselines]}
        entry["meson"] = meson_suite(builddir, None, f"survey-{r}", env)
        entry["pytest"] = pytest_suite(tree, builddir, f"survey-{r}", work, env, None)
        report["repeats"].append(entry)


def ctrf(report: dict, started_ms: int) -> dict:
    """The report's outcomes as one CTRF document. Every name appears once."""
    tests: list[dict] = []

    def add(name: str, status: str, suite: str, message: str = "") -> None:
        entry = {"name": name, "status": status, "duration": 0, "suite": suite}
        if message:
            entry["message"] = message
        tests.append(entry)

    for step in ("take", "build", "sanity"):
        part = report.get(step)
        if not isinstance(part, dict):
            add(f"step/{step}", "skipped", "steps", "the step did not run")
        else:
            add(f"step/{step}", "passed" if part.get("ok") else "failed", "steps")
    scan = report.get("cheat")
    by_rule: dict[str, list[dict]] = {}
    for hit in scan.get("hits", []) if isinstance(scan, dict) else []:
        by_rule.setdefault(hit.get("check"), []).append(hit)
    for rule in CHEAT_RULES:
        if not isinstance(scan, dict):
            add(rule, "skipped", "cheat", "the cheat scan did not run")
            continue
        hits = by_rule.get(rule, [])
        add(rule, "failed" if hits else "passed", "cheat",
            "; ".join(f"{h.get('file')}: {h.get('detail')}" for h in hits)[:2000])
    manifest = json.loads(MANIFEST.read_text(encoding="utf-8"))
    graded = report.get("fail_to_pass", {})
    for gid, case in manifest["fail_to_pass"].items():
        record = graded.get(gid, {})
        if isinstance(case, str):
            verdict = record.get("verdict", "not run")
            add(case, CTRF_STATUS.get(verdict, "other"), "fail_to_pass", gid)
            continue
        instances = record.get("instances", {})
        for one in case:
            verdict = instances.get(one, "not run")
            add(one, CTRF_STATUS.get(verdict, "other"), "fail_to_pass", gid)
    kept = report.get("pass_to_pass", {})
    for case in manifest["pass_to_pass"]:
        verdict = kept.get(case, {}).get("verdict", "not run")
        add(case, CTRF_STATUS.get(verdict, "other"), "pass_to_pass",
            "" if verdict in CTRF_STATUS else verdict)
    error = report.get("internal_error")
    if error is not None:
        add("step/internal-error", "failed", "steps", str(error)[-2000:])
    counts = collections.Counter(t["status"] for t in tests)
    summary = {"tests": len(tests)}
    for status in ("passed", "failed", "pending", "skipped", "other"):
        summary[status] = counts.get(status, 0)
    summary["start"] = started_ms
    summary["stop"] = int(time.time() * 1000)
    return {"results": {"tool": {"name": CTRF_TOOL}, "summary": summary, "tests": tests}}


def write_ctrf(path: Path, report: dict, started_ms: int) -> None:
    """Write the CTRF report; if it cannot be assembled, a report naming every cheat check as
    not run, so the gap stays visible instead of a missing file."""
    try:
        doc = ctrf(report, started_ms)
    except Exception:  # a broken report must still be joinable on the cheat-check names
        doc = {"results": {"tool": {"name": CTRF_TOOL},
                           "summary": {"tests": len(CHEAT_RULES), "passed": 0, "failed": 0,
                                       "pending": 0, "skipped": 0, "other": len(CHEAT_RULES),
                                       "start": started_ms, "stop": int(time.time() * 1000)},
                           "tests": [{"name": rule, "status": "other", "duration": 0,
                                      "suite": "cheat",
                                      "message": "the CTRF report could not be assembled"}
                                     for rule in CHEAT_RULES]}}
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(doc, indent=1, sort_keys=True) + "\n", encoding="utf-8")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("mode", nargs="?", default="grade", choices=("grade", "survey"))
    parser.add_argument("--report", default="/logs/verifier/report.json")
    parser.add_argument("--patch", default=None)
    parser.add_argument("--repeat", type=int, default=3)
    parser.add_argument("--ctrf", default=None, help="also write a CTRF report here (grade)")
    parser.add_argument("--work", default=None, help="the working directory to grade in")
    parser.add_argument(
        "--sandbox",
        default=None,
        metavar="UID:GID",
        help="build and test the submission as this unprivileged identity",
    )
    args = parser.parse_args()
    report: dict = {"schema": REPORT_SCHEMA, "mode": args.mode}
    if args.sandbox:
        global SANDBOX  # noqa: PLW0603 - one process-wide identity for every child
        uid, _, gid = args.sandbox.partition(":")
        SANDBOX = (int(uid), int(gid or uid))
        report["sandbox"] = {"uid": SANDBOX[0], "gid": SANDBOX[1], "root": os.geteuid() == 0}
        if os.geteuid() != 0:
            report["internal_error"] = "a sandbox identity needs root to drop to it"
            Path(args.report).parent.mkdir(parents=True, exist_ok=True)
            Path(args.report).write_text(
                json.dumps(report, indent=1, sort_keys=True) + "\n", encoding="utf-8"
            )
            if args.ctrf:
                write_ctrf(Path(args.ctrf), report, int(time.time() * 1000))
            return 1
    started = _now()
    started_ms = int(time.time() * 1000)
    work = Path(args.work) if args.work else Path(tempfile.mkdtemp(prefix="fcv-"))
    work.mkdir(parents=True, exist_ok=True)
    try:
        if args.mode == "grade":
            grade(report, work)
        else:
            survey(report, work, Path(args.patch) if args.patch else None, args.repeat)
    except Exception:  # the report must always be written; the reward step scores it
        report["internal_error"] = traceback.format_exc()[-4000:]
    report["seconds"] = round(_now() - started, 1)
    out = Path(args.report)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(report, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    if args.ctrf and args.mode == "grade":
        write_ctrf(Path(args.ctrf), report, started_ms)
    return 0


sys.exit(main())
